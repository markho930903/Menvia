package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/markho930903/Menvia/internal/mac"
)

type Group struct {
	Name string
	IDs  []string
}
type Layout struct {
	Groups        []Group
	Delay         int
	Shortcut      bool
	Click         string
	StartupGroups []string
	FoldSwitch    bool `json:",omitempty"`
}
type MenuStatus struct {
	Source, Issue                             string
	Layout                                    Layout
	Apps                                      []mac.App
	Managed, Folded, StillVisible, Repairable []string
	Checking                                  bool
	NeedsRestore                              bool
	SwitchOn                                  bool
	Trusted                                   bool
	Remaining                                 int
	Preview                                   string
	Warning                                   string
}
type menuDriver interface {
	read() (mac.Registry, error)
	write(map[string]bool) error
}
type systemMenu struct{}

func (systemMenu) read() (mac.Registry, error)   { return mac.ReadSwitches() }
func (systemMenu) write(v map[string]bool) error { return mac.SetMenu(v) }

type atomicLinkDriver interface {
	writeWithLinks(map[string]bool, map[string]string) error
}

func (systemMenu) writeWithLinks(changes map[string]bool, links map[string]string) error {
	return mac.SetMenuWithLinks(changes, links)
}

func validBaseLinkToken(token string) bool {
	if strings.HasPrefix(token, "file:///") {
		return true
	}
	hex, ok := strings.CutPrefix(token, "loc:")
	if !ok || len(hex) != 64 {
		return false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func validSafeBinURL(raw string) bool {
	if !strings.HasPrefix(raw, "file:///") || strings.Contains(raw, "|") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Host != "" || !path.IsAbs(u.Path) {
		return false
	}
	return !strings.HasPrefix(u.Path, "/Volumes/") && !strings.HasPrefix(u.Path, "/Network/")
}

func validLinkToken(token string) bool {
	if rest, ok := strings.CutPrefix(token, "helper:"); ok {
		helperID, base, found := strings.Cut(rest, "|")
		return found && validID(helperID) && !strings.HasPrefix(helperID, "com.apple.") &&
			helperID != "local.menvia.desktop" && validBaseLinkToken(base)
	}
	if rest, ok := strings.CutPrefix(token, "bin:"); ok {
		binURL, base, found := strings.Cut(rest, "|")
		return found && validSafeBinURL(binURL) && validBaseLinkToken(base)
	}
	return validBaseLinkToken(token)
}

type positionDriver interface {
	leftPositions(string) mac.MenuPositions
	setPositions(mac.MenuPositions, bool) error
}

func (systemMenu) leftPositions(id string) mac.MenuPositions { return mac.LeftPositions(id) }
func (systemMenu) setPositions(p mac.MenuPositions, restore bool) error {
	return mac.SetPositions(p, restore)
}

type menuRecovery struct {
	IDs        []string
	Positions  mac.MenuPositions
	Links      map[string]string   `json:",omitempty"`
	ExtraLinks map[string][]string `json:",omitempty"`
}

type menuEngine struct {
	saveMu     sync.Mutex
	resume     []string
	mu         sync.Mutex
	dir        string
	driver     menuDriver
	layout     Layout
	owned      []string
	positions  mac.MenuPositions
	links      map[string]string
	extraLinks map[string][]string
	verify     menuVerification
	// A single app may have status items registered by several helpers.
	positionOwners  map[string]string
	preview         string
	manual          map[string]uint64
	pending         *time.Timer
	until           time.Time
	seq             uint64
	warning         string
	recoveryPending bool
	switchOn        bool
	closed          bool
	guard           *os.File
	seen            map[string]bool
	locTokens       map[string]string
	reconcileRetry  map[string]time.Time
	autoHeal        bool
	onChange        func()
}

func (m *menuEngine) emitChange() {
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *menuEngine) traySummary() (active bool, owned int, remaining int, preview bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active = m.switchOn || len(m.owned) > 0
	owned = len(m.owned)
	remaining = max(0, int(time.Until(m.until).Seconds()+.99))
	preview = m.preview != ""
	return active, owned, remaining, preview
}

func (m *menuEngine) saveFoldSwitchLocked(on bool) error {
	prev := m.layout.FoldSwitch
	m.layout.FoldSwitch = on
	if m.dir != "" {
		if err := writeJSON(filepath.Join(m.dir, "layout.json"), m.layout); err != nil {
			m.layout.FoldSwitch = prev
			return err
		}
	}
	return nil
}

func newMenu(dir string, driver menuDriver) *menuEngine {
	_, live := driver.(systemMenu)
	m := &menuEngine{dir: dir, driver: driver, autoHeal: live, layout: Layout{Delay: 15, Click: "menu", Groups: []Group{{"收纳", []string{}}}}}
	var l Layout
	if b, err := os.ReadFile(filepath.Join(dir, "layout.json")); err == nil && json.Unmarshal(b, &l) == nil && validateLayout(l) == nil {
		// Older panels launched the application. Keep that preference for
		// existing collections while sharing the action with the dashboard.
		if l.Click == "" {
			l.Click = "app"
		}
		m.layout = l
	}
	return m
}
func validateLayout(l Layout) error {
	if l.Click != "" && l.Click != "menu" && l.Click != "app" {
		return errors.New("无效的图标操作")
	}
	if len(l.Groups) < 1 || len(l.Groups) > 12 || l.Delay < 0 || l.Delay > 600 {
		return errors.New("分组或收起时间超出范围")
	}
	seen := map[string]bool{}
	names := map[string]bool{}
	for _, g := range l.Groups {
		if strings.TrimSpace(g.Name) == "" || len([]rune(g.Name)) > 20 || names[g.Name] {
			return errors.New("分组名称不能为空、重复或超过 20 字")
		}
		names[g.Name] = true
		for _, id := range g.IDs {
			if !validID(id) || seen[id] {
				return errors.New("图标重复或无效")
			}
			seen[id] = true
		}
	}
	for i, name := range l.StartupGroups {
		if !names[name] || slices.Contains(l.StartupGroups[:i], name) {
			return errors.New("分组已变更")
		}
	}
	return nil
}
func validID(id string) bool {
	return id != "" && id != "local.menvia.desktop" && !strings.HasPrefix(id, "com.apple.") && len(id) <= 256
}
func (l Layout) ids() []string {
	var out []string
	for _, g := range l.Groups {
		out = append(out, g.IDs...)
	}
	return out
}
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".menvia-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func (m *menuEngine) journal() string { return filepath.Join(m.dir, "restore.json") }

// Recovery takes precedence over startup preferences, even if a retry
// succeeds. Never hide an icon again on the same recovery launch.
func (m *menuEngine) startSession() error {
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		if err := m.recover(); err != nil {
			return errors.Join(errors.New(tr("图标恢复未完成，请检查菜单栏权限并重试。")), errors.New(tr(err.Error())))
		}
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.layout.FoldSwitch {
		target := m.layout.ids()
		if len(target) > 0 {
			if err := m.apply(target); err != nil {
				return errors.Join(errors.New(tr("启动时未能收起分组")), err, m.apply(nil))
			}
		}
		m.switchOn = true
		m.emitChange()
		return nil
	}
	var target []string
	for _, g := range m.layout.Groups {
		if slices.Contains(m.layout.StartupGroups, g.Name) {
			target = append(target, g.IDs...)
		}
	}
	if len(target) == 0 {
		return nil
	}
	if err := m.apply(target); err != nil {
		// Partial writes must not leave a silently hidden collection.
		return errors.Join(errors.New(tr("启动时未能收起分组")), err, m.apply(nil))
	}
	// All requested switches may already be off in System Settings.
	// These belong to the user and must not trigger a takeover warning.
	return nil
}
func cloneExtraLinks(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string][]string, len(src))
	for k, v := range src {
		if len(v) > 0 {
			dst[k] = slices.Clone(v)
		}
	}
	if len(dst) == 0 {
		return nil
	}
	return dst
}

func (m *menuEngine) hasLinksLocked() bool {
	if len(m.links) > 0 {
		return true
	}
	for _, extra := range m.extraLinks {
		if len(extra) > 0 {
			return true
		}
	}
	return false
}

func (m *menuEngine) linkCountLocked() int {
	n := len(m.links)
	for _, extra := range m.extraLinks {
		n += len(extra)
	}
	return n
}

func (m *menuEngine) addLinkLocked(id, token string) {
	if m.links == nil {
		m.links = make(map[string]string)
	}
	if existing := m.links[id]; existing == "" {
		m.links[id] = token
		return
	} else if existing == token || slices.Contains(m.extraLinks[id], token) {
		return
	}
	if m.extraLinks == nil {
		m.extraLinks = make(map[string][]string)
	}
	m.extraLinks[id] = append(m.extraLinks[id], token)
}

func (m *menuEngine) replaceLinkLocked(id, token string) {
	if m.links == nil {
		m.links = make(map[string]string)
	}
	m.links[id] = token
	delete(m.extraLinks, id)
}

func (m *menuEngine) record(ids []string) error {
	if len(m.positions) > 0 || m.hasLinksLocked() {
		return writeJSON(m.journal(), menuRecovery{
			IDs:        ids,
			Positions:  m.positions,
			Links:      m.links,
			ExtraLinks: m.extraLinks,
		})
	}
	if len(ids) == 0 {
		if e := os.Remove(m.journal()); e != nil && !os.IsNotExist(e) {
			return e
		}
		return nil
	}
	return writeJSON(m.journal(), ids)
}
func (m *menuEngine) recover() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.recoverLocked()
}
func (m *menuEngine) recoverLocked() (err error) {
	// Do not let a new fold (including an automatic scene) overwrite a
	// journal we could not read or restore. The next restore retries it.
	m.recoveryPending = false
	defer func() { m.recoveryPending = err != nil }()
	b, err := os.ReadFile(m.journal())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	// Older journals and ordinary folds contain only the visibility switches.
	var saved menuRecovery
	if json.Unmarshal(b, &saved.IDs) != nil && (json.Unmarshal(b, &saved) != nil || (len(saved.Positions) == 0 && len(saved.Links) == 0 && len(saved.ExtraLinks) == 0)) {
		return errors.New("恢复记录损坏，请在系统设置中检查菜单栏")
	}
	for _, id := range saved.IDs {
		if !validID(id) {
			return errors.New("恢复记录包含无效条目")
		}
	}
	for id, original := range saved.Links {
		if !validID(id) || !validLinkToken(original) {
			return errors.New("恢复记录包含无效条目")
		}
	}
	for id, extras := range saved.ExtraLinks {
		if !validID(id) {
			return errors.New("恢复记录包含无效条目")
		}
		for _, original := range extras {
			if !validLinkToken(original) {
				return errors.New("恢复记录包含无效条目")
			}
		}
	}
	m.owned, m.positions, m.links, m.extraLinks = saved.IDs, saved.Positions, saved.Links, saved.ExtraLinks
	return m.apply(nil)
}

// Write-ahead journal plus a pipe-watching helper. If the app crashes the
// helper sees EOF and restores only the switches this instance changed.
func (m *menuEngine) startGuard() error {
	if _, live := m.driver.(systemMenu); !live || m.guard != nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	cmd := exec.Command(exe, "--restore-on-eof")
	cmd.Stdin = r
	if err = cmd.Start(); err != nil {
		w.Close()
		return err
	}
	m.guard = w
	go func() { _ = cmd.Wait() }()
	return nil
}
func restoreOnEOF(dir string) {
	_, _ = io.Copy(io.Discard, os.Stdin)
	for i := 0; i < 3; i++ {
		if newMenu(dir, systemMenu{}).recover() == nil {
			return
		}
		time.Sleep(time.Second)
	}
}

// apply is called with the engine locked or before it is published.
// A pre-existing disabled switch is never claimed by Menvia.
func (m *menuEngine) apply(want []string) error {
	return m.applyWithResume(want, nil)
}

func (m *menuEngine) applyWithResume(want, resume []string) error {
	if m.recoveryPending {
		return errors.New("图标恢复未完成，请检查菜单栏权限并重试。")
	}
	err := m.changeSwitches(want, "", resume)
	if m.pending == nil && len(m.positions) > 0 {
		err = errors.Join(err, m.restorePositions())
	}
	return err
}

// foldSwitchNeedsSync reports whether the engine should keep watching for
// newly registered status items or missing links on owned items.
func (m *menuEngine) foldSwitchNeedsSync() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.foldSwitchNeedsSyncLocked()
}

func (m *menuEngine) foldSwitchNeedsSyncLocked() bool {
	if m.closed || m.recoveryPending || m.pending != nil || m.preview != "" {
		return false
	}
	return len(m.owned) > 0 || m.switchOn && slices.ContainsFunc(m.layout.Groups, func(g Group) bool {
		return len(g.IDs) > 0
	})
}

func (m *menuEngine) writeChanges(diff map[string]bool, attach map[string]string) error {
	if len(diff) == 0 && len(attach) == 0 {
		return nil
	}
	if len(attach) > 0 {
		if ad, ok := m.driver.(atomicLinkDriver); ok {
			return ad.writeWithLinks(diff, attach)
		}
	}
	if len(diff) > 0 {
		if err := m.driver.write(diff); err != nil {
			return err
		}
	}
	if len(attach) > 0 {
		d, ok := m.driver.(visibilityDriver)
		if !ok {
			return errors.New("系统接口暂不可用")
		}
		keys := make([]string, 0, len(attach))
		for id := range attach {
			keys = append(keys, id)
		}
		slices.Sort(keys)
		for _, id := range keys {
			if err := d.link(id, attach[id], true); err != nil {
				return err
			}
		}
	}
	return nil
}

// isRecordResetLocked reports whether macOS Control Center overwrote an owned
// app's record (e.g. an unbundled child binary registered a status item under
// its parent IDE/terminal, resetting isAllowed=true and replacing
// menuItemLocations) rather than the user toggling the switch in System
// Settings (which changes only isAllowed and leaves menuItemLocations intact).
func (m *menuEngine) isRecordResetLocked(a mac.App, canLink bool) bool {
	if a.HostsTray {
		return false
	}
	if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
		return true
	}
	prevLoc := m.locTokens[a.ID]
	return a.LocToken != "" && prevLoc != "" && a.LocToken != prevLoc
}

func (m *menuEngine) setLocTokenLocked(id, token string) {
	if token == "" {
		return
	}
	if m.locTokens == nil {
		m.locTokens = make(map[string]string)
	}
	m.locTokens[id] = token
}

// reconcileWriteFailureLocked inspects actual plist state after a failed fold
// write so newly-owned IDs whose write did not land (e.g. CAS conflict) are
// not left in m.owned and later misclassified as externalRestored, while any
// partial write that did land stays journaled for exit recovery.
func (m *menuEngine) reconcileWriteFailureLocked(dropIfAllowed []string, backoffIDs []string, prevLinks map[string]string, prevExtra map[string][]string, attachLinks map[string]string, now time.Time) {
	if m.reconcileRetry == nil {
		m.reconcileRetry = make(map[string]time.Time)
	}
	backoff := now.Add(10 * time.Second)
	for _, id := range dropIfAllowed {
		m.reconcileRetry[id] = backoff
	}
	for _, id := range backoffIDs {
		m.reconcileRetry[id] = backoff
	}
	for id := range attachLinks {
		m.reconcileRetry[id] = backoff
	}
	after, readErr := m.driver.read()
	if readErr != nil {
		return
	}
	actualAllowed := make(map[string]bool, len(after.Apps))
	actualToken := make(map[string]string, len(after.Apps))
	for _, a := range after.Apps {
		if validID(a.ID) {
			actualAllowed[a.ID] = a.Allowed
			actualToken[a.ID] = a.LinkToken
		}
	}
	reconciled := slices.Clone(m.owned)
	for _, id := range dropIfAllowed {
		if allowed, ok := actualAllowed[id]; !ok || allowed {
			reconciled = slices.DeleteFunc(reconciled, func(x string) bool { return x == id })
			delete(m.seen, id)
			delete(m.locTokens, id)
		}
	}
	for id, tok := range attachLinks {
		if actualToken[id] == tok {
			if prev, had := prevLinks[id]; had {
				if m.links == nil {
					m.links = make(map[string]string)
				}
				m.links[id] = prev
			} else {
				delete(m.links, id)
			}
			if prevE, hadE := prevExtra[id]; hadE {
				if m.extraLinks == nil {
					m.extraLinks = make(map[string][]string)
				}
				m.extraLinks[id] = slices.Clone(prevE)
			} else {
				delete(m.extraLinks, id)
			}
		}
	}
	m.owned = reconciled
	_ = m.record(m.owned)
}

// reconcileFoldSwitch catches applications that register their status item
// after the initial startup fold (when switchOn is true), re-folds owned items
// whose Control Center record was overwritten by macOS, and heals missing
// menuItemLocations links on already-owned items (even when folded via group
// or scene with switchOn false).
func (m *menuEngine) reconcileFoldSwitch() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.foldSwitchNeedsSyncLocked() {
		return nil
	}
	state, err := m.driver.read()
	if err != nil {
		return err
	}
	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	now := time.Now()
	_, canLink := m.driver.(visibilityDriver)
	layoutIDs := m.layout.ids()
	current := make(map[string]bool, len(state.Apps))
	changes := make(map[string]bool)
	attachLinks := make(map[string]string)
	externalRestored := make(map[string]bool)
	var prepare []string
	var refolded []string
	for _, a := range state.Apps {
		if !validID(a.ID) {
			continue
		}
		current[a.ID] = true
		if m.verify.cycling[a.ID] {
			m.seen[a.ID] = true
			continue
		}
		owned := slices.Contains(m.owned, a.ID)
		if owned && a.Allowed {
			m.seen[a.ID] = true
			if retryAt, backingOff := m.reconcileRetry[a.ID]; backingOff && now.Before(retryAt) {
				continue
			}
			if slices.Contains(layoutIDs, a.ID) && m.isRecordResetLocked(a, canLink) {
				changes[a.ID] = false
				refolded = append(refolded, a.ID)
				if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
					attachLinks[a.ID] = a.LinkToken
				}
				continue
			}
			externalRestored[a.ID] = true
			continue
		}
		if retryAt, backingOff := m.reconcileRetry[a.ID]; backingOff && now.Before(retryAt) {
			continue
		}
		newlyRegistered := !m.seen[a.ID]
		m.seen[a.ID] = true
		if owned && !a.HostsTray && !a.Allowed && slices.Contains(layoutIDs, a.ID) {
			if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
				attachLinks[a.ID] = a.LinkToken
			} else {
				m.setLocTokenLocked(a.ID, a.LocToken)
			}
			continue
		}
		if !m.switchOn || !newlyRegistered || a.HostsTray || !a.Allowed || !slices.Contains(layoutIDs, a.ID) {
			continue
		}
		changes[a.ID] = false
		if !owned {
			prepare = append(prepare, a.ID)
		}
		if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
			attachLinks[a.ID] = a.LinkToken
		}
	}
	if state.Issue == "" {
		for id := range m.seen {
			if !current[id] {
				delete(m.seen, id)
			}
		}
		for id := range m.locTokens {
			if !current[id] {
				delete(m.locTokens, id)
			}
		}
		for id, retryAt := range m.reconcileRetry {
			if !current[id] || !now.Before(retryAt) {
				delete(m.reconcileRetry, id)
			}
		}
	}
	if len(changes) == 0 && len(attachLinks) == 0 && len(externalRestored) == 0 {
		return nil
	}
	changed := false
	if len(changes) > 0 || len(attachLinks) > 0 {
		if err := m.startGuard(); err != nil {
			return err
		}
		prevOwned := slices.Clone(m.owned)
		prevLinks := maps.Clone(m.links)
		prevExtra := cloneExtraLinks(m.extraLinks)
		next := slices.Clone(m.owned)
		next = append(next, prepare...)
		for id, tok := range attachLinks {
			m.replaceLinkLocked(id, tok)
		}
		if err := m.record(next); err != nil {
			m.links = prevLinks
			m.extraLinks = prevExtra
			return err
		}
		m.owned = next
		changed = true
		if err := m.writeChanges(changes, attachLinks); err != nil {
			m.warning = err.Error()
			m.reconcileWriteFailureLocked(prepare, refolded, prevLinks, prevExtra, attachLinks, now)
			if !slices.Equal(m.owned, prevOwned) || len(attachLinks) > 0 {
				m.switchesChanged()
			}
			return err
		}
		for id := range changes {
			delete(m.reconcileRetry, id)
			delete(m.locTokens, id)
		}
		for id := range attachLinks {
			delete(m.reconcileRetry, id)
			delete(m.locTokens, id)
		}
	}
	var restoreErr error
	if len(externalRestored) > 0 {
		for id := range externalRestored {
			delete(m.locTokens, id)
		}
		nextOwned := slices.DeleteFunc(slices.Clone(m.owned), func(id string) bool {
			return externalRestored[id]
		})
		previousLinks := m.linkCountLocked()
		restoreErr = m.restoreLinks(nextOwned, nil)
		if previousLinks != m.linkCountLocked() || !slices.Equal(m.owned, nextOwned) {
			changed = true
			if err := m.record(nextOwned); err != nil {
				return errors.Join(restoreErr, err)
			}
			m.owned = nextOwned
		}
	} else {
		if err := m.record(m.owned); err != nil {
			m.switchesChanged()
			return err
		}
	}
	if changed {
		m.switchesChanged()
	}
	if restoreErr != nil {
		m.warning = restoreErr.Error()
		m.emitChange()
		return restoreErr
	}
	m.warning = ""
	m.emitChange()
	return nil
}

func (m *menuEngine) restorePositions() error {
	return m.restoreMoves(m.positions)
}

func (m *menuEngine) restoreMoves(moves mac.MenuPositions) error {
	driver, ok := m.driver.(positionDriver)
	if !ok {
		return errors.New("系统接口暂不可用")
	}
	if err := driver.setPositions(moves, true); err != nil {
		return err
	}
	for key := range moves {
		delete(m.positions, key)
		delete(m.positionOwners, key)
	}
	return m.record(m.owned)
}

// Positioning is optional: access to Control Center does not imply access
// to MenuBar. Journal the original offsets before making a temporary change.
func (m *menuEngine) placeLeft(id string) {
	driver, ok := m.driver.(positionDriver)
	if !ok {
		return
	}
	moves := driver.leftPositions(id)
	if len(moves) == 0 {
		return
	}
	previous := maps.Clone(m.positions)
	if m.positions == nil {
		m.positions = make(mac.MenuPositions)
	}
	maps.Copy(m.positions, moves)
	if m.record(m.owned) != nil {
		m.positions = previous
		return
	}
	if m.positionOwners == nil {
		m.positionOwners = make(map[string]string)
	}
	for key := range moves {
		m.positionOwners[key] = id
	}
	// Even if synchronization fails, keep the journal for a partial write.
	_ = driver.setPositions(moves, false)
}

// A timed reveal keeps the temporary link until the icon refolds. The
// journal still owns that link if the process exits during the countdown.
func (m *menuEngine) changeSwitches(want []string, opening string, resume []string) error {
	if m.recoveryPending {
		return errors.New("图标恢复未完成，请检查菜单栏权限并重试。")
	}
	if len(want) == 0 && len(m.owned) == 0 && !m.hasLinksLocked() {
		return nil
	}
	state, err := m.driver.read()
	if err != nil {
		return err
	}
	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	_, canLink := m.driver.(visibilityDriver)
	current := make(map[string]bool, len(state.Apps))
	diff := map[string]bool{}
	attachLinks := map[string]string{}
	var next []string
	var foldedIDs []string
	appLocTokens := make(map[string]string, len(state.Apps))
	prepare := slices.Clone(m.owned)
	missing := make(map[string]bool, len(m.owned))
	for _, id := range m.owned {
		missing[id] = true
	}
	for _, a := range state.Apps {
		if !validID(a.ID) {
			continue
		}
		current[a.ID] = true
		m.seen[a.ID] = true
		if a.LocToken != "" {
			appLocTokens[a.ID] = a.LocToken
		}
		managed := missing[a.ID]
		delete(missing, a.ID)
		target := !a.HostsTray && slices.Contains(want, a.ID)
		switch {
		case managed && a.Allowed && target && (m.verify.cycling[a.ID] || m.isRecordResetLocked(a, canLink)):
			diff[a.ID] = false
			foldedIDs = append(foldedIDs, a.ID)
			next = append(next, a.ID)
			if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
				attachLinks[a.ID] = a.LinkToken
			}
		case managed && a.Allowed: // User switched an icon on outside Menvia.
			continue
		case managed && target:
			next = append(next, a.ID)
			if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
				attachLinks[a.ID] = a.LinkToken
			} else {
				m.setLocTokenLocked(a.ID, a.LocToken)
			}
		case managed:
			diff[a.ID] = true
		case target && a.Allowed:
			diff[a.ID] = false
			foldedIDs = append(foldedIDs, a.ID)
			next = append(next, a.ID)
			prepare = append(prepare, a.ID)
			if canLink && a.LinkToken != "" && validLinkToken(a.LinkToken) {
				attachLinks[a.ID] = a.LinkToken
			}
		}
	}
	if state.Issue == "" {
		for id := range m.seen {
			if !current[id] {
				delete(m.seen, id)
			}
		}
		for id := range m.locTokens {
			if !current[id] {
				delete(m.locTokens, id)
			}
		}
	}
	// A partial registry must not erase the recovery journal. Restore
	// the entries we can see and retry the rest when they reappear.
	for _, id := range m.owned {
		if missing[id] {
			next = append(next, id)
		}
	}
	if len(diff) > 0 || len(attachLinks) > 0 {
		if len(prepare) > len(m.owned) || len(attachLinks) > 0 {
			if err = m.startGuard(); err != nil {
				return err
			}
		}
		prevLinks := maps.Clone(m.links)
		prevExtra := cloneExtraLinks(m.extraLinks)
		for id, tok := range attachLinks {
			m.replaceLinkLocked(id, tok)
		}
		if err = m.record(prepare); err != nil {
			m.links = prevLinks
			m.extraLinks = prevExtra
			return err
		}
		m.owned = prepare
		defer m.switchesChanged()
		if diff[opening] {
			m.placeLeft(opening)
		}
		if err = m.writeChanges(diff, attachLinks); err != nil {
			// Preserve any partial write for recovery on exit, while rolling back
			// untouched fold attempts so reconcileFoldSwitch retries them cleanly.
			m.warning = err.Error()
			if len(foldedIDs) > 0 || len(attachLinks) > 0 {
				m.reconcileWriteFailureLocked(foldedIDs, nil, prevLinks, prevExtra, attachLinks, time.Now())
			}
			return err
		}
		for id, allowed := range diff {
			if allowed || attachLinks[id] != "" {
				delete(m.locTokens, id)
			} else {
				m.setLocTokenLocked(id, appLocTokens[id])
			}
		}
		for id := range attachLinks {
			delete(m.locTokens, id)
		}
	}
	previousLinks := m.linkCountLocked()
	if err = m.restoreLinks(next, resume); err != nil {
		m.warning = err.Error()
		return err
	}
	for id := range m.locTokens {
		if !slices.Contains(next, id) {
			delete(m.locTokens, id)
		}
	}
	if previousLinks != m.linkCountLocked() || !slices.Equal(m.owned, next) {
		if len(diff) == 0 && len(attachLinks) == 0 {
			defer m.switchesChanged()
		}
		if err = m.record(next); err != nil {
			return err
		}
		m.owned = next
	}
	if len(missing) > 0 {
		m.warning = "菜单栏设置已经变化，请刷新后重试"
		return errors.New(m.warning)
	}
	m.warning = ""
	return nil
}
func (m *menuEngine) stopTimer() {
	m.seq++
	m.preview = ""
	m.resume = nil
	if m.pending != nil {
		m.pending.Stop()
		m.pending = nil
	}
	m.until = time.Time{}
}
func (m *menuEngine) run(action string, group string) error {
	if action == "retry" || action == "repair" {
		return m.retryFold(group, action == "repair")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("应用正在退出")
	}
	if (action == "restore" || action == "switch" || action == "switchOff") && m.recoveryPending {
		if err := m.recoverLocked(); err != nil {
			return err
		}
		m.warning = ""
		m.switchOn = false
		err := m.saveFoldSwitchLocked(false)
		m.emitChange()
		return err
	}
	ids := m.layout.ids()
	if action == "switch" {
		if m.preview != "" {
			action = "cancelPreview"
		} else if m.switchOn || len(m.owned) > 0 {
			action = "switchOff"
		} else {
			action = "switchOn"
		}
	} else if action == "toggle" {
		if m.preview != "" {
			action = "cancelPreview"
		} else if len(m.owned) > 0 {
			if m.layout.Delay > 0 {
				action = "peek"
			} else {
				action = "switchOff"
			}
		} else if m.switchOn {
			action = "switchOff"
		} else {
			action = "fold"
		}
	}
	if len(ids) == 0 && action != "restore" && action != "switchOn" && action != "switchOff" {
		return errors.New("先把应用加入收纳分组")
	}
	target := slices.Clone(m.owned)
	switch action {
	case "preview":
		if m.pending != nil || slices.Contains(m.owned, group) || !slices.Contains(ids, group) {
			return errors.New("请先恢复图标，再试收起")
		}
		target = append(target, group)
	case "cancelPreview":
		if m.preview == "" {
			return nil
		}
		target = slices.Clone(m.resume)
	case "foldOne":
		if !slices.Contains(ids, group) || (m.pending != nil && m.preview != group) {
			return errors.New("菜单栏设置已经变化，请刷新后重试")
		}
		if !slices.Contains(target, group) {
			target = append(target, group)
		}
		ids = []string{group}
	case "fold", "switchOn":
		target = ids
	case "restore", "peek", "switchOff":
		target = nil
	case "group":
		if m.preview != "" {
			return errors.New("请先恢复图标，再切换场景")
		}
		found := false
		for _, g := range m.layout.Groups {
			if g.Name != group {
				continue
			}
			found = true
			hide := false
			for _, id := range g.IDs {
				if !slices.Contains(target, id) {
					hide = true
					break
				}
			}
			target = slices.DeleteFunc(target, func(id string) bool { return slices.Contains(g.IDs, id) })
			if hide {
				target = append(target, g.IDs...)
			}
		}
		if !found {
			return errors.New("分组已变更")
		}
	default:
		return errors.New("未知操作")
	}
	prior := slices.Clone(m.owned)
	if action == "peek" && len(m.resume) > 0 {
		prior = slices.Clone(m.resume)
	}
	m.stopTimer()
	var resume []string
	if action == "peek" && m.layout.Delay > 0 {
		resume = prior
	}
	if err := m.applyWithResume(target, resume); err != nil {
		if action == "preview" {
			return errors.Join(err, m.apply(prior))
		}
		return err
	}
	if action == "fold" && len(m.owned) == 0 {
		return errors.New("此图标暂时不可收纳")
	}
	if action == "cancelPreview" {
		m.emitChange()
		return nil
	}
	if action == "preview" || action == "foldOne" {
		if !slices.Contains(m.owned, group) {
			return errors.New("此图标暂时不可收纳")
		}
	}
	var persistErr error
	if action == "switchOn" || action == "fold" {
		m.switchOn = true
		persistErr = m.saveFoldSwitchLocked(true)
	} else if action == "switchOff" || action == "restore" {
		m.switchOn = false
		persistErr = m.saveFoldSwitchLocked(false)
	}
	if action == "preview" {
		m.preview = group
		m.scheduleAfter(prior, 15*time.Second)
	} else if action == "peek" && len(prior) > 0 {
		m.schedule(prior)
	} else {
		if action == "group" {
			for _, g := range m.layout.Groups {
				if g.Name == group {
					ids = g.IDs
				}
			}
		}
		m.markManual(ids)
	}
	m.emitChange()
	return persistErr
}
func (m *menuEngine) markManual(ids []string) {
	if m.manual == nil {
		m.manual = make(map[string]uint64)
	}
	for _, id := range ids {
		m.manual[id]++
	}
}
func (m *menuEngine) schedule(restore []string) {
	if m.layout.Delay == 0 {
		return
	}
	m.scheduleAfter(restore, time.Duration(m.layout.Delay)*time.Second)
}
func (m *menuEngine) scheduleAfter(restore []string, delay time.Duration) {
	m.resume = slices.Clone(restore)
	m.until = time.Now().Add(delay)
	seq := m.seq
	m.pending = time.AfterFunc(delay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.seq != seq || m.closed {
			return
		}
		// The panel can remove an app while the countdown is running.
		restore := m.resume
		m.stopTimer()
		if err := m.apply(restore); err != nil {
			m.warning = err.Error()
		}
		m.emitChange()
	})
}

// Let Launch Services bring the app forward or launch it. This does not
// require accessibility access and leaves the status item folded.
func (m *menuEngine) activateApp(id string) error {
	m.mu.Lock()
	configured := !m.closed && validID(id) && slices.Contains(m.layout.ids(), id)
	m.mu.Unlock()
	if !configured {
		return errors.New("未配置此应用")
	}
	if err := exec.Command("/usr/bin/open", "-b", id).Run(); err != nil {
		return errors.New("无法打开应用，请检查应用是否仍已安装")
	}
	return nil
}

func (m *menuEngine) open(id string) error {
	m.mu.Lock()
	if m.closed || !slices.Contains(m.layout.ids(), id) {
		m.mu.Unlock()
		return errors.New("未配置此应用")
	}
	previous := slices.Clone(m.owned)
	restore := slices.Clone(previous)
	if len(m.resume) > 0 {
		restore = slices.Clone(m.resume)
	}
	revealing := slices.Contains(previous, id)
	if revealing {
		preview := m.preview != ""
		if preview && m.preview != id {
			m.mu.Unlock()
			return errors.New("请先恢复图标，再试收起")
		}
		m.stopTimer()
		target := slices.DeleteFunc(previous, func(k string) bool { return k == id })
		var resume []string
		if !preview && m.layout.Delay > 0 {
			resume = restore
		}
		opening := id
		if preview {
			// A preview ends at the original location. There will be no
			// later refold timer to restore a temporary position.
			opening = ""
		}
		if err := m.changeSwitches(target, opening, resume); err != nil {
			if len(m.positions) > 0 {
				err = errors.Join(err, m.restorePositions())
			}
			m.mu.Unlock()
			return err
		}
		if !preview {
			m.schedule(restore)
		}
		m.emitChange()
	}
	m.mu.Unlock()
	if revealing {
		time.Sleep(350 * time.Millisecond)
	}
	return mac.Press(id)
}
func (m *menuEngine) end() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	m.switchesChanged()
	m.stopTimer()
	if m.recoveryPending {
		_ = m.recoverLocked()
	} else if err := m.apply(nil); err != nil {
		m.warning = err.Error()
	}
	if m.guard != nil {
		_ = m.guard.Close()
		m.guard = nil
	}
}
func (c *Control) MenuState() (MenuStatus, error) {
	m := c.menu
	// Resolve app names and icons outside the mutation lock. Neither
	// folding nor quit should have to wait for the icon catalog.
	if _, live := m.driver.(systemMenu); live {
		v, err := mac.ReadMenu()
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.status(v), err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, err := m.driver.read()
	return m.status(v), err
}
func (m *menuEngine) status(v mac.Registry) MenuStatus {
	groups := make([]Group, len(m.layout.Groups))
	for i, g := range m.layout.Groups {
		groups[i] = Group{Name: g.Name, IDs: slices.Clone(g.IDs)}
	}
	layout := m.layout
	layout.Groups = groups
	layout.StartupGroups = slices.Clone(m.layout.StartupGroups)
	apps := v.Apps
	if slices.ContainsFunc(apps, func(a mac.App) bool { return a.LinkToken != "" || a.LocToken != "" }) {
		apps = slices.Clone(apps)
		for i := range apps {
			apps[i].LinkToken = ""
			apps[i].LocToken = ""
		}
	}
	status := MenuStatus{
		Source: v.Source, Issue: v.Issue, Layout: layout, Apps: apps, Preview: m.preview,
		NeedsRestore: m.recoveryPending || len(m.positions) > 0 || m.hasLinksLocked(),
		SwitchOn:     m.switchOn,
		Trusted:      v.Trusted,
		Remaining:    max(0, int(time.Until(m.until).Seconds()+.99)), Warning: m.warning,
	}
	m.verificationStatus(&status)
	return status
}
func (c *Control) MenuAction(action, group string) error { return c.menu.run(action, group) }
func (c *Control) OpenOriginal(id string) error          { return c.menu.open(id) }
func (c *Control) ActivateCollected(id string) error     { return c.menu.activateApp(id) }

const shortcut = "Command+Option+M"

func (c *Control) registerShortcut() error {
	return mygo.GlobalShortcut.Register(shortcut, func() {
		go func() {
			if e := c.menu.run("toggle", ""); e != nil {
				c.menu.mu.Lock()
				c.menu.warning = e.Error()
				c.menu.mu.Unlock()
			}
		}()
	})
}
func (c *Control) SaveLayout(layout Layout) error {
	if err := validateLayout(layout); err != nil {
		return err
	}
	m := c.menu
	if !c.allowPro() {
		m.mu.Lock()
		existing := m.layout
		m.mu.Unlock()
		if (len(layout.Groups) > 1 && len(layout.Groups) > len(existing.Groups)) ||
			(layout.Shortcut && !existing.Shortcut) ||
			(layout.Delay != 15 && layout.Delay != 0 && layout.Delay != existing.Delay) {
			return errors.New(proPrompt)
		}
	}
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	m.mu.Lock()
	old := m.layout
	m.mu.Unlock()
	if layout.Click == "" {
		layout.Click = old.Click
	}
	register := layout.Shortcut && !old.Shortcut
	// Shortcut registration is synchronous on AppKit. Never wait for the
	// main thread while holding the lock used by the quit callback.
	if register {
		if err := c.registerShortcut(); err != nil {
			return fmt.Errorf(tr("快捷键已被占用 %w"), err)
		}
	}
	err := m.persistLayout(layout)
	if register && err != nil || err == nil && !layout.Shortcut && old.Shortcut {
		mygo.GlobalShortcut.Unregister(shortcut)
	}
	return err
}
func (m *menuEngine) persistLayout(layout Layout) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.persistLayoutLocked(layout)
}

// Edit the latest layout, not the snapshot that was used to draw the panel.
func (m *menuEngine) uncollect(id string) error {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	layout := m.layout
	layout.Groups = slices.Clone(layout.Groups)
	for i, group := range layout.Groups {
		if j := slices.Index(group.IDs, id); j >= 0 {
			layout.Groups[i].IDs = slices.Delete(slices.Clone(group.IDs), j, j+1)
			if err := m.persistLayoutLocked(layout); err != nil {
				return err
			}
			m.markManual([]string{id})
			return nil
		}
	}
	return errors.New("未配置此应用")
}

func (m *menuEngine) persistLayoutLocked(layout Layout) error {
	if m.closed {
		return errors.New("应用正在退出")
	}
	// Never let a stale frontend payload clobber a concurrent tray switch toggle.
	layout.FoldSwitch = m.layout.FoldSwitch
	oldIDs := m.layout.ids()
	keep := layout.ids()
	still := slices.DeleteFunc(slices.Clone(m.owned), func(id string) bool { return !slices.Contains(keep, id) })
	resume := slices.DeleteFunc(slices.Clone(m.resume), func(id string) bool { return !slices.Contains(keep, id) })
	if layout.Delay == 0 {
		resume = nil
	}
	if m.switchOn && m.preview == "" {
		for _, id := range keep {
			if !slices.Contains(oldIDs, id) {
				if !slices.Contains(still, id) {
					still = append(still, id)
				}
				if m.pending != nil && len(resume) > 0 && !slices.Contains(resume, id) {
					resume = append(resume, id)
				}
			}
		}
	}
	if err := m.changeSwitches(still, "", resume); err != nil {
		return err
	}
	removed := mac.MenuPositions{}
	for key, move := range m.positions {
		if !slices.Contains(keep, m.positionOwners[key]) {
			removed[key] = move
		}
	}
	if len(removed) > 0 {
		if err := m.restoreMoves(removed); err != nil {
			return err
		}
	}
	if err := writeJSON(filepath.Join(m.dir, "layout.json"), layout); err != nil {
		return err
	}
	delayChanged := m.layout.Delay != layout.Delay
	m.layout = layout
	if m.preview != "" && slices.Contains(keep, m.preview) {
		// Preserve the baseline for preview expiry even when normal timed
		// reveals are disabled. Never re-hide a removed app.
		m.resume = slices.DeleteFunc(slices.Clone(m.resume), func(id string) bool { return !slices.Contains(keep, id) })
		m.emitChange()
		return nil
	}
	// Removing the last temporarily visible app leaves no work for the timer.
	if !slices.ContainsFunc(resume, func(id string) bool { return !slices.Contains(m.owned, id) }) {
		m.stopTimer()
	} else if delayChanged {
		m.stopTimer()
		m.schedule(resume)
	} else {
		m.resume = resume
	}
	m.emitChange()
	return nil
}

func (c *Control) RenameGroup(oldName, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" || len([]rune(newName)) > 20 {
		return errors.New("分组名称不能为空、重复或超过 20 字")
	}
	if oldName == newName {
		return nil
	}
	// Keep the same lock ordering as scenes.go: auto.mu -> menu.saveMu -> menu.mu.
	c.auto.mu.Lock()
	defer c.auto.mu.Unlock()
	m := c.menu
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("应用正在退出")
	}
	idx := slices.IndexFunc(m.layout.Groups, func(g Group) bool { return g.Name == oldName })
	if idx < 0 {
		return errors.New("分组已变更")
	}
	if slices.ContainsFunc(m.layout.Groups, func(g Group) bool { return g.Name == newName }) {
		return errors.New("分组名称不能为空、重复或超过 20 字")
	}
	if c.auto.active != nil &&
		((c.auto.active.once != nil && c.auto.active.once.Group == oldName) ||
			slices.ContainsFunc(c.auto.rules, func(r Automation) bool { return r.Group == oldName })) {
		return errors.New("请先结束当前场景")
	}
	prevLayout := m.layout
	nextLayout := m.layout
	nextLayout.Groups = slices.Clone(m.layout.Groups)
	nextLayout.Groups[idx].Name = newName
	if len(m.layout.StartupGroups) > 0 {
		nextLayout.StartupGroups = slices.Clone(m.layout.StartupGroups)
		for i, name := range nextLayout.StartupGroups {
			if name == oldName {
				nextLayout.StartupGroups[i] = newName
			}
		}
	}
	rulesChanged := slices.ContainsFunc(c.auto.rules, func(r Automation) bool { return r.Group == oldName })
	var nextRules []Automation
	if rulesChanged {
		nextRules = slices.Clone(c.auto.rules)
		for i, r := range nextRules {
			if r.Group == oldName {
				nextRules[i].Group = newName
			}
		}
	}
	if m.dir != "" {
		if err := writeJSON(filepath.Join(m.dir, "layout.json"), nextLayout); err != nil {
			return err
		}
		if rulesChanged {
			if err := writeJSON(filepath.Join(m.dir, "rules.json"), nextRules); err != nil {
				_ = writeJSON(filepath.Join(m.dir, "layout.json"), prevLayout)
				return err
			}
		}
	}
	m.layout = nextLayout
	if rulesChanged {
		c.auto.rules = nextRules
	}
	m.emitChange()
	c.notifyWake()
	return nil
}
func (c *Control) GrantMenuFile() (bool, error) {
	return mac.ChooseMenuFile(tr("选择控制中心的应用列表"), tr("仅选择 group.com.apple.controlcenter.plist，用于读取和切换菜单栏图标。"))
}

func (c *Control) RequestMenuAccess() (bool, error) { return mac.RequestMenuAccess() }
