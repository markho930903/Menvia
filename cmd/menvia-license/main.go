// Command menvia-license generates Ed25519 keypairs, signs/verifies offline
// .menvia-license files, and optionally serves a stateless HMAC-authenticated
// webhook endpoint for automated license fulfillment.
package main

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/markho930903/Menvia/internal/licensecode"
)

type signed struct {
	Order     string `json:"Order"`
	Product   string `json:"Product"`
	Edition   string `json:"Edition"`
	Major     int    `json:"Major"`
	IssuedAt  string `json:"IssuedAt"`
	Signature string `json:"Signature"`
}

func payloadBytes(lic signed) []byte {
	return fmt.Appendf(nil, "menvia:v1:%s:%s:%s:%d:%s", lic.Order, lic.Product, lic.Edition, lic.Major, lic.IssuedAt)
}

func parsePrivateKey(hexKey string) (ed25519.PrivateKey, error) {
	rawKey, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || (len(rawKey) != ed25519.PrivateKeySize && len(rawKey) != ed25519.SeedSize) {
		return nil, errors.New("provide valid -key or MENVIA_PRIVATE_KEY (32-byte seed or 64-byte private key hex)")
	}
	if len(rawKey) == ed25519.SeedSize {
		return ed25519.NewKeyFromSeed(rawKey), nil
	}
	return ed25519.PrivateKey(rawKey), nil
}

func parsePublicKey(hexKey string) (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("provide valid -pub (64-char hex Ed25519 public key)")
	}
	return ed25519.PublicKey(raw), nil
}

func issueLicense(priv ed25519.PrivateKey, order string, major int, now time.Time) (signed, string, error) {
	ord := strings.TrimSpace(order)
	if ord == "" || len(ord) > 64 || strings.ContainsAny(ord, ":\n\r") {
		return signed{}, "", errors.New("invalid order identifier")
	}
	if major < 1 {
		major = 1
	}
	lic := signed{
		Order:    ord,
		Product:  "Menvia",
		Edition:  "Pro",
		Major:    major,
		IssuedAt: now.UTC().Truncate(time.Second).Format(time.RFC3339),
	}
	sig := ed25519.Sign(priv, payloadBytes(lic))
	lic.Signature = base64.RawURLEncoding.EncodeToString(sig)
	raw, err := json.Marshal(lic)
	if err != nil {
		return signed{}, "", err
	}
	return lic, "MENVIA1-" + base64.RawURLEncoding.EncodeToString(raw), nil
}

func verifyLicense(pub ed25519.PublicKey, input string) (signed, error) {
	trimmed := strings.TrimSpace(input)
	if b, err := os.ReadFile(trimmed); err == nil {
		trimmed = strings.TrimSpace(string(b))
	}
	var lic signed
	if err := licensecode.Decode(trimmed, &lic); err != nil {
		return signed{}, fmt.Errorf("invalid license: %w", err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(lic.Signature))
	if err != nil {
		sig, err = base64.StdEncoding.DecodeString(strings.TrimSpace(lic.Signature))
	}
	if err != nil || len(sig) != ed25519.SignatureSize {
		return signed{}, errors.New("invalid signature encoding")
	}
	if lic.Product != "Menvia" || lic.Edition != "Pro" || lic.Major < 1 {
		return signed{}, errors.New("unexpected product, edition or major")
	}
	if _, err := time.Parse(time.RFC3339, lic.IssuedAt); err != nil {
		return signed{}, errors.New("invalid IssuedAt timestamp")
	}
	if !ed25519.Verify(pub, payloadBytes(lic), sig) {
		return signed{}, errors.New("signature verification failed")
	}
	return lic, nil
}

var safeFilePart = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// Bind the sale to the configured store, SKU and license version. Checkout
// custom data is customer input even when the webhook has a valid signature.
type fulfillmentPolicy struct {
	StoreID   int64
	VariantID int64
	Major     int
}

func (p fulfillmentPolicy) valid() bool { return p.StoreID > 0 && p.VariantID > 0 && p.Major > 0 }

func (p fulfillmentPolicy) paidOrder(body []byte) (string, error) {
	var req struct {
		Meta struct {
			Event string `json:"event_name"`
			Test  bool   `json:"test_mode"`
		} `json:"meta"`
		Data struct {
			Type       string `json:"type"`
			ID         string `json:"id"`
			Attributes struct {
				StoreID        int64   `json:"store_id"`
				OrderNumber    int64   `json:"order_number"`
				Status         string  `json:"status"`
				Test           *bool   `json:"test_mode"`
				Refunded       *bool   `json:"refunded"`
				RefundedAt     *string `json:"refunded_at"`
				RefundedAmount int64   `json:"refunded_amount"`
				Total          int64   `json:"total"`
				Item           struct {
					VariantID int64 `json:"variant_id"`
					Test      bool  `json:"test_mode"`
				} `json:"first_order_item"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return "", errors.New("invalid order payload")
	}
	a := req.Data.Attributes
	if !p.valid() || req.Meta.Event != "order_created" || req.Meta.Test || req.Data.Type != "orders" ||
		req.Data.ID == "" || a.OrderNumber <= 0 || a.Status != "paid" || a.Total <= 0 ||
		a.Test == nil || *a.Test || a.Refunded == nil || *a.Refunded || a.RefundedAmount != 0 || a.RefundedAt != nil ||
		a.StoreID != p.StoreID || a.Item.Test || a.Item.VariantID != p.VariantID {
		return "", errors.New("ineligible order")
	}
	return strconv.FormatInt(a.OrderNumber, 10), nil
}

func verifyHMACSignature(secret string, body []byte, header string) bool {
	if secret == "" || strings.TrimSpace(header) == "" {
		return false
	}
	sigHex := strings.TrimSpace(header)
	if after, ok := strings.CutPrefix(strings.ToLower(sigHex), "sha256="); ok {
		sigHex = after
	}
	got, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

func newFulfillmentHandler(priv ed25519.PrivateKey, webhookSecret string, policy fulfillmentPolicy) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("POST /issue", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if !verifyHMACSignature(webhookSecret, body, r.Header.Get("X-Signature")) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		order, err := policy.paidOrder(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		lic, code, err := issueLicense(priv, order, policy.Major, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp := map[string]any{
			"order":    lic.Order,
			"major":    lic.Major,
			"filename": "Menvia-Pro-" + safeFilePart.ReplaceAllString(lic.Order, "-") + ".menvia-license",
			"license":  lic,
			"code":     code,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	return mux
}

func main() {
	keygen := flag.Bool("keygen", false, "generate a new Ed25519 private/public keypair in hex")
	privHex := flag.String("key", "", "Ed25519 private key in hex (128 hex chars / 64 bytes, or 64 hex chars / 32-byte seed)")
	pubHex := flag.String("pub", os.Getenv("MENVIA_PUBLIC_KEY"), "Ed25519 public key in hex (for -verify)")
	verifyTarget := flag.String("verify", "", "verify a .menvia-license file path or compact activation code offline")
	serveAddr := flag.String("serve", "", "optional stateless webhook HTTP listen address (e.g. 127.0.0.1:8787)")
	webhookSecret := flag.String("webhook-secret", "", "HMAC-SHA256 webhook secret required by -serve")
	order := flag.String("order", "", "order identifier (e.g. MV-2026-0001)")
	major := flag.Int("major", 1, "licensed major version")
	compact := flag.Bool("compact", false, "also output single-line activation code")
	out := flag.String("out", "", "optional output file path (.menvia-license)")
	storeID := flag.Int64("store-id", 0, "accepted store ID for -serve")
	variantID := flag.Int64("variant-id", 0, "accepted paid variant ID for -serve")
	flag.Parse()
	// Nonempty flag defaults are printed by -help and on invalid arguments.
	if *privHex == "" {
		*privHex = os.Getenv("MENVIA_PRIVATE_KEY")
	}
	if *webhookSecret == "" {
		*webhookSecret = os.Getenv("MENVIA_WEBHOOK_SECRET")
	}

	if *keygen {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("PUBLIC_KEY=%s\nPRIVATE_KEY=%s\n", hex.EncodeToString(pub), hex.EncodeToString(priv))
		return
	}

	if *verifyTarget != "" {
		pub, err := parsePublicKey(*pubHex)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		lic, err := verifyLicense(pub, *verifyTarget)
		if err != nil {
			fmt.Fprintln(os.Stderr, "INVALID:", err)
			os.Exit(1)
		}
		fmt.Printf("VALID order=%s product=%s edition=%s major=%d issued=%s\n", lic.Order, lic.Product, lic.Edition, lic.Major, lic.IssuedAt)
		return
	}

	priv, err := parsePrivateKey(*privHex)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if *serveAddr != "" {
		if strings.TrimSpace(*webhookSecret) == "" {
			fmt.Fprintln(os.Stderr, "-webhook-secret or MENVIA_WEBHOOK_SECRET is required with -serve")
			os.Exit(1)
		}
		policy := fulfillmentPolicy{StoreID: *storeID, VariantID: *variantID, Major: *major}
		if !policy.valid() {
			fmt.Fprintln(os.Stderr, "-serve requires positive -store-id, -variant-id and -major")
			os.Exit(1)
		}
		srv := &http.Server{
			Addr:              *serveAddr,
			Handler:           newFulfillmentHandler(priv, *webhookSecret, policy),
			ReadHeaderTimeout: 5 * time.Second,
		}
		log.Printf("menvia-license webhook listening on %s", *serveAddr)
		log.Fatal(srv.ListenAndServe())
	}

	lic, code, err := issueLicense(priv, *order, *major, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	pretty, err := json.MarshalIndent(lic, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out != "" {
		if err := os.WriteFile(*out, append(pretty, '\n'), 0600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Println(string(pretty))
	if *compact {
		fmt.Println("\nCODE=" + code)
	}
}
