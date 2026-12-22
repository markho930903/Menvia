package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const testSeedHex = "c32e0943bc12529802192d2edf2f54672ed365971fd6f22d89f18fae04f3c3c1"

func signTestLicense(t *testing.T, order string, major int) string {
	t.Helper()
	seed, err := hex.DecodeString(testSeedHex)
	if err != nil {
		t.Fatal(err)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	lic := SignedLicense{
		Order:    order,
		Product:  "Menvia",
		Edition:  "Pro",
		Major:    major,
		IssuedAt: "2026-12-16T12:00:00Z",
	}
	sig := ed25519.Sign(priv, licensePayload(lic))
	lic.Signature = base64.RawURLEncoding.EncodeToString(sig)
	b, err := json.Marshal(lic)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCommercialLifecycleAndRevert(t *testing.T) {
	previousKey := licensePublicKey
	licensePublicKey = "88d5da75eaa1113aa693b618fb670fefb8dfaf9e745ab7874007cca80b74bd5d"
	defer func() { licensePublicKey = previousKey }()
	dir := t.TempDir()
	driver := &mockMenu{allowed: map[string]bool{"app.one": true, "app.two": true}}
	c := configure(dir)
	c.menu = newMenu(dir, driver)

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c.license.now = func() time.Time { return now }

	// Initial state is Free with trial available.
	st := c.License()
	if st.Tier != "free" || st.Pro || !st.CanTrial {
		t.Fatalf("unexpected initial license state: %+v", st)
	}
	if err := c.Save("gpu", nil); err == nil {
		t.Fatal("expected Pro mode to require trial or license")
	}
	if err := c.Save("cpu", nil); err != nil {
		t.Fatalf("free mode rejected: %v", err)
	}

	// Start 14-day trial.
	st, err := c.StartTrial()
	if err != nil || st.Tier != "trial" || !st.Pro || st.DaysLeft != 14 {
		t.Fatalf("trial start failed: %+v, %v", st, err)
	}
	if err := c.Save("gpu", nil); err != nil {
		t.Fatalf("pro mode rejected during trial: %v", err)
	}
	layout := Layout{
		Delay:  15,
		Groups: []Group{{"收纳", []string{"app.one"}}, {"工作", []string{"app.two"}}},
	}
	if err := c.SaveLayout(layout); err != nil {
		t.Fatalf("multi-group layout rejected during trial: %v", err)
	}
	if err := c.MenuAction("fold", ""); err != nil || driver.allowed["app.one"] || driver.allowed["app.two"] {
		t.Fatalf("fold failed: %v", err)
	}

	// Clock rollback pauses trial privileges without destroying user config.
	now = now.Add(-2 * time.Hour)
	st = c.License()
	if !st.ClockIssue || st.Pro {
		t.Fatalf("expected clock rollback protection, got %+v", st)
	}

	// Restore normal clock -> trial resumes.
	now = now.Add(3 * time.Hour)
	st = c.License()
	if st.ClockIssue || !st.Pro || st.Tier != "trial" {
		t.Fatalf("expected trial to resume, got %+v", st)
	}

	// Advance past 336 hours -> graceful revert restores icons and resets mode to icon, keeping groups.
	now = now.Add(15 * 24 * time.Hour)
	st = c.License()
	if st.Tier != "expired" || st.Pro {
		t.Fatalf("expected expired status, got %+v", st)
	}
	if !driver.allowed["app.one"] || !driver.allowed["app.two"] {
		t.Fatal("expired trial did not restore managed menu bar icons")
	}
	if c.Settings().Mode != "icon" {
		t.Fatalf("expected Pro tray mode to fall back to icon, got %s", c.Settings().Mode)
	}
	if len(c.menu.layout.Groups) != 2 {
		t.Fatal("expired trial should preserve user's saved groups")
	}
	if _, err := c.StartTrial(); err == nil {
		t.Fatal("second trial should be rejected")
	}

	// Tampered or older major version licenses must fail.
	if _, err := c.ActivateLicense(signTestLicense(t, "MV-OLD", 0)); err == nil {
		t.Fatal("major v0 license should be rejected")
	}
	validJSON := signTestLicense(t, "MV-2026-8888", 1)
	if _, err := c.ActivateLicense(validJSON[:len(validJSON)-6] + `AAAA"}`); err == nil {
		t.Fatal("tampered signature should be rejected")
	}

	// Valid Ed25519 license (compact base64url form) unlocks Pro offline.
	compact := base64.RawURLEncoding.EncodeToString([]byte(validJSON))
	st, err = c.ActivateLicense(fmt.Sprintf("  %s \n", compact))
	if err != nil || st.Tier != "pro" || !st.Pro || st.Order != "MV-2026-8888" {
		t.Fatalf("valid license activation failed: %+v, %v", st, err)
	}
	if err := c.Save("cpu_net", nil); err != nil {
		t.Fatalf("pro dual-metric mode failed after activation: %v", err)
	}
}

type memCommercialStore struct {
	data []byte
}

func (m *memCommercialStore) load() ([]byte, error) { return m.data, nil }
func (m *memCommercialStore) save(b []byte) error   { m.data = append([]byte(nil), b...); return nil }

func TestDualStoreAntiResetAndCodePrefixes(t *testing.T) {
	previousKey := licensePublicKey
	licensePublicKey = "88d5da75eaa1113aa693b618fb670fefb8dfaf9e745ab7874007cca80b74bd5d"
	defer func() { licensePublicKey = previousKey }()

	dir := t.TempDir()
	backup := &memCommercialStore{}
	driver := &mockMenu{allowed: map[string]bool{"app.one": true}}
	c := configure(dir)
	c.menu = newMenu(dir, driver)
	c.license = newLicenseWithStore(dir, backup)

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c.license.now = func() time.Time { return now }

	// Free user cannot change custom auto-hide delay away from default 15 / 0.
	if err := c.SaveLayout(Layout{Delay: 30, Groups: []Group{{"收纳", []string{"app.one"}}}}); err == nil {
		t.Fatal("expected custom auto-hide delay to require Pro")
	}
	if err := c.SaveLayout(Layout{Delay: 0, Groups: []Group{{"收纳", []string{"app.one"}}}}); err != nil {
		t.Fatalf("free keep-visible delay rejected: %v", err)
	}

	// Start trial and simulate deleting commercial.json -> backup ledger must prevent reset.
	if _, err := c.StartTrial(); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveLayout(Layout{Delay: 30, Groups: []Group{{"收纳", []string{"app.one"}}}}); err != nil {
		t.Fatalf("trial custom delay rejected: %v", err)
	}
	reloaded := newLicenseWithStore(t.TempDir(), backup)
	reloaded.now = func() time.Time { return now.Add(15 * 24 * time.Hour) }
	st, _ := reloaded.status()
	if st.CanTrial || st.Pro || st.Tier != "expired" {
		t.Fatalf("backup ledger failed to prevent trial reset: %+v", st)
	}

	// Activate with MENVIA1- prefixed compact code, then remove and verify removal persists across dual stores.
	validJSON := signTestLicense(t, "MV-2026-9999", 1)
	prefixed := "MENVIA1-" + base64.RawURLEncoding.EncodeToString([]byte(validJSON))
	if _, err := parseLicenseText("CODE=" + prefixed); err != nil {
		t.Fatal(err)
	}
	st, err := c.ActivateLicense("```" + prefixed + "```")
	if err != nil || st.Tier != "pro" || st.Order != "MV-2026-9999" {
		t.Fatalf("prefixed activation failed: %+v, %v", st, err)
	}
	if _, err := c.RemoveLicense(); err != nil {
		t.Fatal(err)
	}
	afterRemove := newLicenseWithStore(dir, backup)
	afterRemove.now = func() time.Time { return now }
	st, _ = afterRemove.status()
	if st.Tier == "pro" {
		t.Fatalf("removed license resurrected from backup store: %+v", st)
	}
}

func TestTrialClockSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	backup := &memCommercialStore{}
	l := newLicenseWithStore(dir, backup)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	if _, err := l.startTrial(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * 24 * time.Hour)
	if state, _ := l.status(); state.DaysLeft != 4 {
		t.Fatal(state)
	}
	for _, restored := range []*licenseEngine{newLicense(dir), newLicenseWithStore(t.TempDir(), backup)} {
		restored.now = func() time.Time { return now.Add(-8 * 24 * time.Hour) }
		if state, _ := restored.status(); !state.ClockIssue || state.Pro {
			t.Fatal(state)
		}
	}
	now = now.Add(time.Minute)
	l.flushTrialClock()
	if got := newLicense(dir).record.MaxSeen; got != now.Unix() {
		t.Fatal(got)
	}
}

func TestStoreIsOptionalAndCommercialOnly(t *testing.T) {
	prevURL, prevPrice := purchaseURL, purchasePrice
	defer func() { purchaseURL, purchasePrice = prevURL, prevPrice }()
	purchasePrice = "¥68"
	for _, raw := range []string{"", "http://example.org", "file:///tmp/shop", "https://", "https://test@example.org"} {
		purchaseURL = raw
		if configuredStore() {
			t.Fatalf("unexpected store %q", raw)
		}
	}
	purchaseURL = "https://example.org/menvia"
	if !configuredStore() {
		t.Fatal("valid store not detected")
	}
	local := &Control{}
	if local.License().Price != "" || local.Open("purchase") == nil {
		t.Fatal("local build offered checkout")
	}
	c := &Control{license: newLicenseWithStore(t.TempDir(), nil)}
	if st := c.License(); st.Price != purchasePrice || st.Tier != "free" {
		t.Fatal(st)
	}
	if err := c.RunOnce(Automation{When: "manual", Mode: "icon", Menu: "none", Revert: true}); err == nil || err.Error() != proPrompt {
		t.Fatal("one-off skipped commercial requirement")
	}
	purchasePrice = ""
	if configuredStore() || c.License().Price != "" || c.Open("purchase") == nil {
		t.Fatal("offered incomplete checkout")
	}
}
