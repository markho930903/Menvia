package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/markho930903/Menvia/internal/licensecode"
	"github.com/markho930903/Menvia/internal/mac"
)

const (
	currentMajor    = 1
	trialDuration   = 14 * 24 * time.Hour
	trialCheckpoint = 5 * time.Minute
	proPrompt       = "此功能需要 Pro 许可或开启 14 天免费试用"
)

// Local builds are fully enabled. Only explicitly keyed builds offer a trial.
var licensePublicKey string

// Optional storefront metadata belongs to the release build, never to a
// client-supplied IPC argument. Checking a license does not contact the store.
var purchaseURL, purchasePrice string

func configuredStore() bool {
	u, err := url.Parse(purchaseURL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		strings.TrimSpace(purchasePrice) != "" && len([]rune(purchasePrice)) <= 64 &&
		!strings.ContainsAny(purchasePrice, "\r\n")
}

type SignedLicense struct {
	Order     string
	Product   string
	Edition   string
	Major     int
	IssuedAt  string
	Signature string
}

type commercialRecord struct {
	TrialStart       int64          `json:"TrialStart,omitempty"`
	TrialEnd         int64          `json:"TrialEnd,omitempty"`
	MaxSeen          int64          `json:"MaxSeen,omitempty"`
	Reverted         bool           `json:"Reverted,omitempty"`
	License          *SignedLicense `json:"License,omitempty"`
	LicenseUpdatedAt int64          `json:"LicenseUpdatedAt,omitempty"`
}

type commercialStore interface {
	load() ([]byte, error)
	save([]byte) error
}

type keychainStore struct{ account string }

func (k keychainStore) load() ([]byte, error) {
	v, err := mac.ReadKeychain(k.account)
	if err != nil || strings.TrimSpace(v) == "" {
		return nil, err
	}
	return []byte(v), nil
}

func (k keychainStore) save(data []byte) error {
	return mac.WriteKeychain(k.account, string(data))
}

func sanitizeCommercialRecord(rec commercialRecord) commercialRecord {
	if rec.License != nil && verifySignedLicense(*rec.License) != nil {
		rec.License = nil
	}
	return rec
}

// mergeCommercialRecords combines file and backup (Keychain) ledgers monotonically
// so deleting commercial.json cannot reset a used trial or defeat clock-rollback detection.
func mergeCommercialRecords(primary, backup commercialRecord) commercialRecord {
	primary = sanitizeCommercialRecord(primary)
	backup = sanitizeCommercialRecord(backup)
	merged := primary
	if backup.TrialStart > 0 && (merged.TrialStart == 0 || backup.TrialStart < merged.TrialStart) {
		merged.TrialStart = backup.TrialStart
		if backup.TrialEnd > backup.TrialStart {
			merged.TrialEnd = backup.TrialEnd
		} else {
			merged.TrialEnd = backup.TrialStart + int64(trialDuration.Seconds())
		}
	}
	if merged.TrialStart > 0 && (merged.TrialEnd <= merged.TrialStart || merged.TrialEnd > merged.TrialStart+int64(trialDuration.Seconds())) {
		merged.TrialEnd = merged.TrialStart + int64(trialDuration.Seconds())
	}
	if backup.MaxSeen > merged.MaxSeen {
		merged.MaxSeen = backup.MaxSeen
	}
	merged.Reverted = merged.Reverted || backup.Reverted
	switch {
	case backup.LicenseUpdatedAt > primary.LicenseUpdatedAt:
		merged.License = backup.License
		merged.LicenseUpdatedAt = backup.LicenseUpdatedAt
	case primary.LicenseUpdatedAt == 0 && backup.LicenseUpdatedAt == 0 && merged.License == nil && backup.License != nil:
		merged.License = backup.License
	}
	return merged
}

type LicenseStatus struct {
	Tier       string
	Pro        bool
	CanTrial   bool
	ClockIssue bool
	TrialEnd   int64
	DaysLeft   int
	Order      string
	Major      int
	Price      string `json:",omitempty"`
}

type licenseEngine struct {
	mu           sync.Mutex
	file         string
	backup       commercialStore
	record       commercialRecord
	persistedMax int64
	now          func() time.Time
}

func newLicense(dir string) *licenseEngine {
	return newLicenseWithStore(dir, nil)
}

func newLicenseWithStore(dir string, backup commercialStore) *licenseEngine {
	l := &licenseEngine{
		file:   filepath.Join(dir, "commercial.json"),
		backup: backup,
		now:    time.Now,
	}
	var fileRec, backupRec commercialRecord
	if b, err := os.ReadFile(l.file); err == nil {
		_ = json.Unmarshal(b, &fileRec)
	}
	if backup != nil {
		if b, err := backup.load(); err == nil && len(b) > 0 {
			_ = json.Unmarshal(b, &backupRec)
		}
	}
	l.record = mergeCommercialRecords(fileRec, backupRec)
	l.persistedMax = l.record.MaxSeen
	return l
}

func (l *licenseEngine) persistLocked() error {
	if err := writeJSON(l.file, l.record); err != nil {
		return err
	}
	l.persistedMax = l.record.MaxSeen
	if l.backup != nil {
		if b, err := json.Marshal(l.record); err == nil {
			_ = l.backup.save(b)
		}
	}
	return nil
}

func licensePayload(s SignedLicense) []byte {
	return fmt.Appendf(nil, "menvia:v1:%s:%s:%s:%d:%s", s.Order, s.Product, s.Edition, s.Major, s.IssuedAt)
}

func verifySignedLicense(s SignedLicense) error {
	s.Order = strings.TrimSpace(s.Order)
	if s.Order == "" || len(s.Order) > 64 || strings.ContainsAny(s.Order, ":\n\r") {
		return errors.New("许可文件无效或签名校验失败")
	}
	if s.Product != "Menvia" || s.Edition != "Pro" {
		return errors.New("许可文件无效或签名校验失败")
	}
	if s.Major < currentMajor {
		return errors.New("此许可仅适用于旧大版本，请升级许可")
	}
	if _, err := time.Parse(time.RFC3339, s.IssuedAt); err != nil {
		return errors.New("许可文件无效或签名校验失败")
	}
	pub, err := hex.DecodeString(strings.TrimSpace(licensePublicKey))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("许可公钥配置无效")
	}
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(s.Signature))
	if err != nil {
		sig, err = base64.StdEncoding.DecodeString(strings.TrimSpace(s.Signature))
	}
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("许可文件无效或签名校验失败")
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), licensePayload(s), sig) {
		return errors.New("许可文件无效或签名校验失败")
	}
	return nil
}

func parseLicenseText(raw string) (SignedLicense, error) {
	var lic SignedLicense
	if err := licensecode.Decode(raw, &lic); err != nil {
		return SignedLicense{}, errors.New("许可文件无效或签名校验失败")
	}
	lic.Order = strings.TrimSpace(lic.Order)
	lic.Signature = strings.TrimSpace(lic.Signature)
	if err := verifySignedLicense(lic); err != nil {
		return SignedLicense{}, err
	}
	return lic, nil
}

// evaluate inspects current state under lock and reports whether trial just expired.
func (l *licenseEngine) evaluate() (st LicenseStatus, justExpired bool) {
	now := l.now().Unix()
	rec := &l.record
	clockRollback := rec.MaxSeen > 0 && now+300 < rec.MaxSeen
	if !clockRollback && now > rec.MaxSeen {
		rec.MaxSeen = now
	}
	if rec.License != nil && verifySignedLicense(*rec.License) == nil {
		return LicenseStatus{
			Tier:  "pro",
			Pro:   true,
			Order: rec.License.Order,
			Major: rec.License.Major,
		}, false
	}
	if rec.TrialStart == 0 || rec.TrialEnd <= rec.TrialStart {
		return LicenseStatus{
			Tier:     "free",
			Pro:      false,
			CanTrial: true,
		}, false
	}
	if clockRollback {
		return LicenseStatus{
			Tier:       "free",
			Pro:        false,
			ClockIssue: true,
			TrialEnd:   rec.TrialEnd,
		}, false
	}
	if now < rec.TrialEnd {
		if rec.MaxSeen-l.persistedMax >= int64(trialCheckpoint/time.Second) {
			_ = l.persistLocked()
		}
		rem := rec.TrialEnd - now
		days := int((rem + 86399) / 86400)
		return LicenseStatus{
			Tier:     "trial",
			Pro:      true,
			TrialEnd: rec.TrialEnd,
			DaysLeft: max(1, days),
		}, false
	}
	if !rec.Reverted {
		rec.Reverted = true
		_ = l.persistLocked()
		justExpired = true
	}
	return LicenseStatus{
		Tier:     "expired",
		Pro:      false,
		TrialEnd: rec.TrialEnd,
	}, justExpired
}

func (l *licenseEngine) flushTrialClock() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.record.TrialStart > 0 && l.record.License == nil && !l.record.Reverted {
		l.record.MaxSeen = max(l.record.MaxSeen, l.now().Unix())
		if l.record.MaxSeen > l.persistedMax {
			_ = l.persistLocked()
		}
	}
}

func (l *licenseEngine) status() (LicenseStatus, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.evaluate()
}

func (l *licenseEngine) startTrial() (LicenseStatus, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st, _ := l.evaluate()
	if st.Tier == "pro" {
		return st, nil
	}
	if !st.CanTrial {
		return st, errors.New("本机已使用过 14 天免费试用")
	}
	now := l.now().Unix()
	prev := l.record
	l.record.TrialStart = now
	l.record.TrialEnd = now + int64(trialDuration.Seconds())
	l.record.MaxSeen = max(l.record.MaxSeen, now)
	l.record.Reverted = false
	if err := l.persistLocked(); err != nil {
		l.record = prev
		return LicenseStatus{}, err
	}
	out, _ := l.evaluate()
	return out, nil
}

func (l *licenseEngine) activate(raw string) (LicenseStatus, error) {
	lic, err := parseLicenseText(raw)
	if err != nil {
		return LicenseStatus{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.record
	l.record.License = &lic
	l.record.LicenseUpdatedAt = max(l.now().UnixNano(), l.record.LicenseUpdatedAt+1)
	if err := l.persistLocked(); err != nil {
		l.record = prev
		return LicenseStatus{}, err
	}
	out, _ := l.evaluate()
	return out, nil
}

func (l *licenseEngine) clearLicense() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.record
	l.record.License = nil
	l.record.LicenseUpdatedAt = max(l.now().UnixNano(), l.record.LicenseUpdatedAt+1)
	if err := l.persistLocked(); err != nil {
		l.record = prev
		return err
	}
	return nil
}

func isFreeMode(mode string) bool {
	return mode == "icon" || mode == "cpu" || mode == "memory"
}

// revertToFree gracefully downgrades active Pro state without deleting saved groups or rules.
func (c *Control) revertToFree() {
	c.stopScenesForDowngrade()
	if c.clean != nil {
		c.clean.syncReminders(false)
	}
	if c.menu != nil {
		c.menu.saveMu.Lock()
		c.menu.mu.Lock()
		c.menu.stopTimer()
		wasRegistered := c.menu.layout.Shortcut
		if wasRegistered {
			c.menu.layout.Shortcut = false
			_ = writeJSON(filepath.Join(c.menu.dir, "layout.json"), c.menu.layout)
		}
		if len(c.menu.owned) > 0 || len(c.menu.links) > 0 {
			if err := c.menu.apply(nil); err != nil {
				c.menu.warning = err.Error()
			}
		}
		c.menu.mu.Unlock()
		if wasRegistered {
			mygo.GlobalShortcut.Unregister(shortcut)
		}
		c.menu.saveMu.Unlock()
	}
	p := c.Settings()
	if !isFreeMode(p.Mode) {
		_ = c.savePreferences("icon", p.Pins)
	}
	c.notifyWake()
}

func (c *Control) License() LicenseStatus {
	if c.license == nil {
		return LicenseStatus{Tier: "local", Pro: true, Major: currentMajor}
	}
	st, expired := c.license.status()
	if expired {
		c.revertToFree()
	}
	if st.Tier != "pro" && configuredStore() {
		st.Price = purchasePrice
	}
	return st
}

func (c *Control) allowPro() bool {
	return c.License().Pro
}

func (c *Control) requirePro() error {
	if c.allowPro() {
		return nil
	}
	return errors.New(proPrompt)
}

func (c *Control) StartTrial() (LicenseStatus, error) {
	if c.license == nil {
		return c.License(), nil
	}
	if st := c.License(); !st.CanTrial && !st.Pro {
		return st, errors.New("本机已使用过 14 天免费试用")
	}
	st, err := c.license.startTrial()
	if err == nil {
		c.notifyWake()
	}
	return st, err
}

func (c *Control) ActivateLicense(raw string) (LicenseStatus, error) {
	if c.license == nil {
		return c.License(), nil
	}
	st, err := c.license.activate(raw)
	if err == nil {
		c.notifyWake()
	}
	return st, err
}

func (c *Control) ImportLicenseFile() (LicenseStatus, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   tr("导入 Menvia 许可文件"),
		Message: tr("选择离线签发的 .menvia-license 或 JSON 许可文件。"),
	})
	if err != nil {
		return LicenseStatus{}, err
	}
	if len(paths) == 0 {
		return c.License(), nil
	}
	info, err := os.Stat(paths[0])
	if err != nil || info.IsDir() || info.Size() > 32768 {
		return LicenseStatus{}, errors.New("许可文件无效或签名校验失败")
	}
	b, err := os.ReadFile(paths[0])
	if err != nil {
		return LicenseStatus{}, err
	}
	return c.ActivateLicense(string(b))
}

func (c *Control) RemoveLicense() (LicenseStatus, error) {
	if c.license == nil {
		return c.License(), nil
	}
	if err := c.license.clearLicense(); err != nil {
		return LicenseStatus{}, err
	}
	st := c.License()
	if !st.Pro {
		c.revertToFree()
	}
	c.notifyWake()
	return st, nil
}
