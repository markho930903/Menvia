package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestIssueVerifyAndWebhookFulfillment(t *testing.T) {
	seed, err := hex.DecodeString("c32e0943bc12529802192d2edf2f54672ed365971fd6f22d89f18fae04f3c3c1")
	if err != nil {
		t.Fatal(err)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)

	lic, code, err := issueLicense(priv, "MV-2026-1001", 1, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyLicense(pub, "CODE="+code); err != nil {
		t.Fatal(err)
	}
	verified, err := verifyLicense(pub, code)
	if err != nil || verified.Order != lic.Order || verified.Major != 1 {
		t.Fatalf("offline verify failed: %+v, %v", verified, err)
	}

	const secret = "test-webhook-secret"
	handler := newFulfillmentHandler(priv, secret, fulfillmentPolicy{StoreID: 41, VariantID: 32, Major: 2})

	// Missing or invalid signature must be rejected with 401.
	badReq := httptest.NewRequest(http.MethodPost, "/issue", bytes.NewBufferString(`{"order":"MV-BAD"}`))
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing signature, got %d", badRec.Code)
	}

	// Lemon Squeezy style payload with valid HMAC-SHA256 signature.
	payload := []byte(`{"data":{"type":"orders","id":"9981","attributes":{"order_number":2026042,"status":"paid","store_id":41,"test_mode":false,"refunded":false,"total":1199,"first_order_item":{"variant_id":32}}},"meta":{"event_name":"order_created","custom_data":{"major":99,"order":"untrusted"}}}`)
	for _, bad := range [][2]string{
		{"order_created", "order_refunded"},
		{"order_created", "subscription_created"},
		{"paid", "pending"},
		{"paid", "refunded"},
		{"orders", "customers"},
		{"1199", "0"},
		{"false", "true"},
		{"refunded\":false", "refunded\":true"},
		{"refunded\":false", "refunded\":false,\"refunded_amount\":2"},
		{"41", "70"},
		{"32", "20"},
		{"test_mode", "omitted"},
	} {
		body := strings.Replace(string(payload), bad[0], bad[1], 1)
		if body == string(payload) {
			t.Fatal("fixture did not change", bad[0])
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(body))
		req := httptest.NewRequest(http.MethodPost, "/issue", strings.NewReader(body))
		req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "MENVIA1-") {
			t.Fatalf("accepted %v, status %d", bad, rec.Code)
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/issue", bytes.NewReader(payload))
	req.Header.Set("X-Signature", sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Order    string `json:"order"`
		Major    int    `json:"major"`
		Filename string `json:"filename"`
		Code     string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Order != "2026042" || resp.Major != 2 || resp.Filename != "Menvia-Pro-2026042.menvia-license" {
		t.Fatalf("unexpected fulfillment response: %+v", resp)
	}
	verified, err = verifyLicense(pub, resp.Code)
	if err != nil || verified.Order != "2026042" || verified.Major != 2 {
		t.Fatalf("webhook issued invalid license: %+v, %v", verified, err)
	}
}

func TestHelpHidesEnvironmentSecrets(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "-help")
	cmd.Env = append(cmd.Environ(), "MENVIA_PRIVATE_KEY=private-test-value", "MENVIA_WEBHOOK_SECRET=webhook-test-value")
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("-webhook-secret")) {
		t.Fatalf("help failed: %v", err)
	}
	if bytes.Contains(out, []byte("private-test-value")) || bytes.Contains(out, []byte("webhook-test-value")) {
		t.Fatal("flag defaults leaked a secret")
	}
}
