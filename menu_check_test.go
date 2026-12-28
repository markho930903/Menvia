package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/markho930903/Menvia/internal/mac"
)

type checkedMenu struct {
	mockMenu
	observe    func([]string) (map[string]mac.MenuCheck, error)
	links      map[string]string
	failDetach bool
	writes     []string
}

func (f *checkedMenu) check(ids []string) (map[string]mac.MenuCheck, error) { return f.observe(ids) }
func (f *checkedMenu) waitForRestore(ids []string) {
	for _, id := range ids {
		if !f.allowed[id] {
			panic("detaching before switch was restored")
		}
	}
}
func (f *checkedMenu) link(id, original string, add bool) error {
	if add {
		f.links[id] = original
	} else if f.failDetach {
		return errors.New("offline")
	} else if f.links[id] == original {
		delete(f.links, id)
	}
	return nil
}
func (f *checkedMenu) write(changes map[string]bool) error {
	for k := range changes {
		f.writes = append(f.writes, k)
	}
	return f.mockMenu.write(changes)
}
func checkFixture(t *testing.T) (*menuEngine, *checkedMenu) {
	t.Helper()
	f := &checkedMenu{mockMenu: mockMenu{allowed: map[string]bool{"chat": true, "mail": true, "old": false}}, links: map[string]string{}}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		return map[string]mac.MenuCheck{"chat": {Visible: true, StaleURL: "file:///gone"}, "mail": {}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"chat", "mail", "old"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	return m, f
}
func awaitCheck(t *testing.T, m *menuEngine) MenuStatus {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		m.mu.Lock()
		s := m.status(mac.Registry{})
		m.mu.Unlock()
		if !s.Checking {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("check did not complete")
	return MenuStatus{}
}
func TestMenuVerifiedState(t *testing.T) {
	m, f := checkFixture(t)
	s := awaitCheck(t, m)
	if !slices.Equal(s.Folded, []string{"mail"}) || len(s.Managed) != 2 || !slices.Equal(s.StillVisible, []string{"chat"}) || !slices.Equal(s.Repairable, s.StillVisible) {
		t.Fatal(s)
	}
	if data, _ := json.Marshal(s); strings.Contains(string(data), "file:///gone") {
		t.Fatal("leaked recovery path")
	}
	for _, id := range []string{"old", "mail", "local.menvia.desktop", "unknown"} {
		if m.run("repair", id) == nil || m.run("retry", id) == nil {
			t.Fatal("accepted", id)
		}
	}
	f.writes = nil
	if err := m.run("retry", "chat"); err != nil || !slices.Equal(f.writes, []string{"chat", "chat"}) || f.allowed["chat"] {
		t.Fatal(err, f.writes)
	}
	if m.run("retry", "chat") == nil {
		t.Fatal("reused old observation")
	}
	if err := m.run("restore", ""); err != nil || f.allowed["old"] || !f.allowed["chat"] {
		t.Fatal(err, f.allowed)
	}
}
func TestMenuRepairRecovery(t *testing.T) {
	m, f := checkFixture(t)
	awaitCheck(t, m)
	if err := m.run("repair", "chat"); err != nil || f.links["chat"] == "" {
		t.Fatal(err)
	}
	f.failDetach = true
	if err := newMenu(m.dir, f).recover(); err == nil {
		t.Fatal("ignored failed detach")
	}
	if _, err := os.Stat(m.journal()); err != nil {
		t.Fatal("lost journal", err)
	}
	f.failDetach = false
	if err := newMenu(m.dir, f).recover(); err != nil || len(f.links) > 0 || !f.allowed["chat"] || !f.allowed["mail"] || f.allowed["old"] {
		t.Fatal(err, f.allowed, f.links)
	}
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		t.Fatal("journal remained")
	}
}
func TestMenuCheckAfterRestore(t *testing.T) {
	m, f := checkFixture(t)
	start, release := make(chan struct{}), make(chan struct{})
	m.mu.Lock()
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		close(start)
		<-release
		return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
	}
	m.mu.Unlock()
	select {
	case <-start:
	case <-time.After(3 * time.Second):
		t.Fatal("not checked")
	}
	if err := m.run("restore", ""); err != nil {
		t.Fatal(err)
	}
	close(release)
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		m.mu.Lock()
		busy, n := m.verify.busy, len(m.verify.checks)
		m.mu.Unlock()
		if !busy {
			if n != 0 {
				t.Fatal("stale AX result published")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("check still busy")
}

func TestTemporaryLinkAcrossPeek(t *testing.T) {
	m, f := checkFixture(t)
	awaitCheck(t, m)
	if err := m.run("repair", "chat"); err != nil {
		t.Fatal(err)
	}
	if err := m.run("peek", ""); err != nil || f.links["chat"] == "" || !f.allowed["chat"] {
		t.Fatal(err, f.links)
	}
	m.mu.Lock()
	m.stopTimer()
	m.mu.Unlock()
	if err := newMenu(m.dir, f).recover(); err != nil || len(f.links) != 0 || !f.allowed["chat"] {
		t.Fatal("failed restoration during peek", err, f.links)
	}
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		t.Fatal("journal remained after peek")
	}
}

func TestUnverifiedKeepsRestoreAvailable(t *testing.T) {
	m, f := checkFixture(t)
	m.mu.Lock()
	f.observe = func([]string) (map[string]mac.MenuCheck, error) { return nil, errors.New("AX unavailable") }
	m.mu.Unlock()
	s := awaitCheck(t, m)
	if len(s.Managed) != 2 || len(s.Folded)+len(s.StillVisible)+len(s.Repairable) != 0 {
		t.Fatal(s)
	}
	if m.run("repair", "chat") == nil || m.run("retry", "chat") == nil {
		t.Fatal("accepted unverified repair")
	}
	if err := m.run("restore", ""); err != nil || !f.allowed["chat"] || !f.allowed["mail"] || f.allowed["old"] {
		t.Fatal(err, f.allowed)
	}
}

func TestMenuRepairStaleAction(t *testing.T) {
	m, f := checkFixture(t)
	awaitCheck(t, m)
	m.mu.Lock()
	s := m.status(mac.Registry{Source: "preferences", Trusted: false})
	f.observe = func([]string) (map[string]mac.MenuCheck, error) { return nil, nil }
	m.mu.Unlock()
	if len(s.Managed) != 2 || len(s.Folded)+len(s.StillVisible)+len(s.Repairable) != 0 {
		t.Fatal("stale result after permission loss", s)
	}
	if m.run("repair", "chat") == nil || len(f.links) != 0 {
		t.Fatal("accepted stale AX result")
	}
}

func TestMenuRepairRefoldAndUncollect(t *testing.T) {
	m, f := checkFixture(t)
	awaitCheck(t, m)
	if err := m.run("repair", "chat"); err != nil {
		t.Fatal(err)
	}
	if err := m.run("peek", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.run("fold", ""); err != nil || f.links["chat"] == "" || f.allowed["chat"] {
		t.Fatal("did not reuse temporary link", err)
	}
	if err := m.uncollect("chat"); err != nil || !f.allowed["chat"] || len(f.links) != 0 || f.allowed["mail"] {
		t.Fatal("failed to restore only removed item", err)
	}
}

func TestAutoHealLinkAndRecover(t *testing.T) {
	f := &checkedMenu{mockMenu: mockMenu{allowed: map[string]bool{"chat": true}}, links: map[string]string{}}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		if f.links["chat"] != "" {
			return map[string]mac.MenuCheck{"chat": {Visible: false}}, nil
		}
		return map[string]mac.MenuCheck{"chat": {Visible: true, StaleURL: "file:///stale"}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.autoHeal = true
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		linked := f.links["chat"] == "file:///stale"
		folded := m.verify.checks["chat"].Visible == false && len(m.verify.checks) == 1
		busy := m.verify.busy || m.verify.healBusy || m.verify.timer != nil
		m.mu.Unlock()
		if linked && folded && !busy {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if f.links["chat"] != "file:///stale" || m.links["chat"] != "file:///stale" {
		t.Fatalf("auto-heal did not attach and journal link: driver=%v engine=%v", f.links, m.links)
	}
	m.mu.Lock()
	verifiedHidden := len(m.verify.checks) == 1 && !m.verify.checks["chat"].Visible
	m.mu.Unlock()
	if !verifiedHidden {
		t.Fatalf("follow-up check did not verify hidden state after auto-heal: %+v", m.verify.checks)
	}
	if err := m.run("restore", ""); err != nil || !f.allowed["chat"] || len(f.links) != 0 {
		t.Fatalf("restore failed to detach auto-healed link: err=%v allowed=%v links=%v", err, f.allowed, f.links)
	}
}

func TestAutoHealCycleAndBound(t *testing.T) {
	f := &checkedMenu{mockMenu: mockMenu{allowed: map[string]bool{"chat": true}}, links: map[string]string{}}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.autoHeal = true
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		nWrites := len(f.writes)
		busy := m.verify.busy || m.verify.healBusy || m.verify.timer != nil
		m.mu.Unlock()
		if nWrites >= 3 && !busy {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.mu.Lock()
	attempts := m.verify.healed["chat"]
	nWrites := len(f.writes)
	m.mu.Unlock()
	if attempts != 2 || nWrites != 3 || f.allowed["chat"] {
		t.Fatalf("expected exactly 1 fold + 1 cycle (3 writes, attempts=2), got attempts=%d writes=%v allowed=%v", attempts, f.writes, f.allowed)
	}
	// Even after cooldown expires, a stubborn item must NOT cycle infinitely.
	m.mu.Lock()
	m.verify.healCooldown["chat"] = time.Now().Add(-time.Second)
	m.verify.last = time.Now().Add(-time.Minute)
	m.requestCheck()
	m.mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	if len(f.writes) != 3 {
		t.Fatalf("auto-heal exceeded attempt bound: writes=%v", f.writes)
	}
}

func TestAutoHealCycleCancelOnRestore(t *testing.T) {
	f := &checkedMenu{mockMenu: mockMenu{allowed: map[string]bool{"chat": true}}, links: map[string]string{}}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.autoHeal = true
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	// Trigger runAutoHeal directly and restore mid-sleep.
	m.mu.Lock()
	gen := m.verify.generation
	m.verify.healBusy = true
	m.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.runAutoHeal([]healTask{{id: "chat", kind: "cycle"}}, gen)
	}()
	time.Sleep(40 * time.Millisecond)
	if err := m.run("restore", ""); err != nil {
		t.Fatal(err)
	}
	<-done
	if !f.allowed["chat"] {
		t.Fatal("auto-heal re-hid an icon after user restored it")
	}
}

type stackedLinkMenu struct {
	mu            sync.Mutex
	allowed       map[string]bool
	tokens        map[string]string
	attached      map[string][]string
	detachedOrder []string
	failFalseLeft int
	writeCount    int
	observe       func([]string) (map[string]mac.MenuCheck, error)
}

func (f *stackedLinkMenu) read() (mac.Registry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var s mac.Registry
	for k, v := range f.allowed {
		s.Apps = append(s.Apps, mac.App{ID: k, Allowed: v, LinkToken: f.tokens[k]})
	}
	return s, nil
}

func (f *stackedLinkMenu) write(changes map[string]bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range changes {
		if !v && f.failFalseLeft > 0 {
			f.failFalseLeft--
			return errors.New("conflict")
		}
	}
	for k, v := range changes {
		f.allowed[k] = v
		f.writeCount++
	}
	return nil
}

func (f *stackedLinkMenu) writeWithLinks(changes map[string]bool, links map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range changes {
		if !v && f.failFalseLeft > 0 {
			f.failFalseLeft--
			return errors.New("conflict")
		}
	}
	for k, v := range changes {
		f.allowed[k] = v
		f.writeCount++
	}
	for k, tok := range links {
		if f.attached == nil {
			f.attached = map[string][]string{}
		}
		f.attached[k] = append(f.attached[k], tok)
		delete(f.tokens, k)
	}
	return nil
}

func (f *stackedLinkMenu) check(ids []string) (map[string]mac.MenuCheck, error) {
	return f.observe(ids)
}

func (f *stackedLinkMenu) waitForRestore(ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if !f.allowed[id] {
			panic("detaching link before switch was restored")
		}
	}
}

func (f *stackedLinkMenu) link(id, original string, attach bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if attach {
		if f.attached == nil {
			f.attached = map[string][]string{}
		}
		f.attached[id] = append(f.attached[id], original)
		delete(f.tokens, id)
		return nil
	}
	stack := f.attached[id]
	if len(stack) == 0 || stack[len(stack)-1] != original {
		return errors.New("out-of-order link detach")
	}
	f.attached[id] = stack[:len(stack)-1]
	f.detachedOrder = append(f.detachedOrder, original)
	return nil
}

func TestAutoHealCycleDoesNotRaceWithReconcile(t *testing.T) {
	f := &stackedLinkMenu{
		allowed: map[string]bool{"chat": true},
		tokens:  map[string]string{"chat": "file:///stale/helper"},
	}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		f.mu.Lock()
		writes := f.writeCount
		f.mu.Unlock()
		// Visible after initial fold (1 write), hidden once cycle finishes (3 writes).
		return map[string]mac.MenuCheck{"chat": {Visible: writes < 3}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.autoHeal = true
	m.layout.Groups[0].IDs = []string{"chat"}
	// Mirror main.go's background loop: wake immediately on onChange and also poll rapidly.
	reconcileStop := make(chan struct{})
	m.onChange = func() {
		go func() { _ = m.reconcileFoldSwitch() }()
	}
	go func() {
		tk := time.NewTicker(15 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-reconcileStop:
				return
			case <-tk.C:
				_ = m.reconcileFoldSwitch()
			}
		}
	}()
	defer close(reconcileStop)
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		hidden := len(m.verify.checks) == 1 && !m.verify.checks["chat"].Visible
		owned := slices.Contains(m.owned, "chat")
		busy := m.verify.busy || m.verify.healBusy || m.verify.timer != nil || len(m.verify.cycling) > 0
		m.mu.Unlock()
		if hidden && owned && !busy {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.mu.Lock()
	allowed := f.allowed["chat"]
	attached := slices.Clone(f.attached["chat"])
	writes := f.writeCount
	f.mu.Unlock()
	m.mu.Lock()
	owned := slices.Clone(m.owned)
	hidden := len(m.verify.checks) == 1 && !m.verify.checks["chat"].Visible
	m.mu.Unlock()
	if allowed || !slices.Contains(owned, "chat") || !hidden || writes != 3 || !slices.Equal(attached, []string{"file:///stale/helper"}) {
		t.Fatalf("cycle raced with reconcile: allowed=%v owned=%v hidden=%v writes=%d attached=%v", allowed, owned, hidden, writes, attached)
	}
}

func TestRetryFoldCycleDoesNotRaceWithReconcileAndLayoutEdit(t *testing.T) {
	f := &stackedLinkMenu{
		allowed: map[string]bool{"chat": true, "mail": true},
		tokens:  map[string]string{"chat": "file:///stale/helper"},
	}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	awaitCheck(t, m)

	// 1. Concurrent reconcileFoldSwitch during retryFold's 180ms sleep must not drop ownership.
	done := make(chan error, 1)
	go func() { done <- m.run("retry", "chat") }()
	time.Sleep(40 * time.Millisecond)
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("retryFold failed due to concurrent reconcile: %v", err)
	}
	f.mu.Lock()
	chatAllowed := f.allowed["chat"]
	f.mu.Unlock()
	m.mu.Lock()
	chatOwned := slices.Contains(m.owned, "chat")
	m.mu.Unlock()
	if chatAllowed || !chatOwned {
		t.Fatalf("chat lost fold state after retry+reconcile: allowed=%v owned=%v", chatAllowed, chatOwned)
	}

	// 2. Concurrent layout edit adding another app during retryFold must keep chat folded.
	awaitCheck(t, m)
	done = make(chan error, 1)
	go func() { done <- m.run("retry", "chat") }()
	time.Sleep(40 * time.Millisecond)
	next := m.layout
	next.Groups = []Group{{Name: "收纳", IDs: []string{"chat", "mail"}}}
	if err := m.persistLayout(next); err != nil {
		t.Fatalf("persistLayout during cycle failed: %v", err)
	}
	<-done
	f.mu.Lock()
	chatAllowed, mailAllowed := f.allowed["chat"], f.allowed["mail"]
	f.mu.Unlock()
	m.mu.Lock()
	owned := slices.Clone(m.owned)
	m.mu.Unlock()
	if chatAllowed || mailAllowed || !slices.Contains(owned, "chat") || !slices.Contains(owned, "mail") {
		t.Fatalf("layout edit during cycle dropped chat: chatAllowed=%v mailAllowed=%v owned=%v", chatAllowed, mailAllowed, owned)
	}
}

func TestAutoHealCycleWriteFailureRetriesAndReconciles(t *testing.T) {
	// Subcase A: transient CAS failure on the false write succeeds on retry.
	f := &stackedLinkMenu{
		allowed: map[string]bool{"chat": true},
	}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
	}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)

	f.mu.Lock()
	f.failFalseLeft = 1
	f.mu.Unlock()
	m.mu.Lock()
	gen := m.verify.generation
	aborted, err := m.cycleSwitchLocked("chat", gen)
	m.mu.Unlock()
	if aborted || err != nil {
		t.Fatalf("expected transient failure to recover on retry: aborted=%v err=%v", aborted, err)
	}
	f.mu.Lock()
	allowed := f.allowed["chat"]
	f.mu.Unlock()
	if allowed {
		t.Fatal("chat remained allowed after transient cycle retry")
	}

	// Subcase B: persistent failure on all 3 false writes clears seen so reconcile retries later.
	f.mu.Lock()
	f.failFalseLeft = 5
	f.mu.Unlock()
	m.mu.Lock()
	gen = m.verify.generation
	aborted, err = m.cycleSwitchLocked("chat", gen)
	ownedAfterFail := slices.Contains(m.owned, "chat")
	seenAfterFail := m.seen["chat"]
	m.mu.Unlock()
	if aborted || err == nil || ownedAfterFail || seenAfterFail {
		t.Fatalf("persistent cycle failure was not reconciled for retry: aborted=%v err=%v owned=%v seen=%v", aborted, err, ownedAfterFail, seenAfterFail)
	}
	// Clear failure + backoff -> reconcileFoldSwitch re-folds chat automatically.
	f.mu.Lock()
	f.failFalseLeft = 0
	f.mu.Unlock()
	m.mu.Lock()
	delete(m.reconcileRetry, "chat")
	m.mu.Unlock()
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatalf("reconcile after persistent cycle failure failed: %v", err)
	}
	f.mu.Lock()
	allowed = f.allowed["chat"]
	f.mu.Unlock()
	if allowed || !slices.Contains(m.owned, "chat") {
		t.Fatalf("reconcile did not re-fold chat: allowed=%v owned=%v", allowed, m.owned)
	}
}

func TestAutoHealStackedLinksEscalateToCycleAndDetachLIFO(t *testing.T) {
	firstTok := "file:///stale/tessera"
	secondTok := "bin:file:///Applications/Demo.app/Contents/MacOS/Demo|loc:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	f := &stackedLinkMenu{
		allowed: map[string]bool{"chat": true},
		tokens:  map[string]string{"chat": firstTok},
	}
	f.observe = func([]string) (map[string]mac.MenuCheck, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		// After initial fold (1 write, 1 link): still visible, offers second bin: link.
		if len(f.attached["chat"]) < 2 {
			return map[string]mac.MenuCheck{"chat": {Visible: true, StaleURL: secondTok}}, nil
		}
		// After second link attached, still visible until cycle runs (3 writes).
		if f.writeCount < 3 {
			return map[string]mac.MenuCheck{"chat": {Visible: true}}, nil
		}
		return map[string]mac.MenuCheck{"chat": {Visible: false}}, nil
	}
	dir := t.TempDir()
	m := newMenu(dir, f)
	m.autoHeal = true
	m.layout.Groups[0].IDs = []string{"chat"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.end)

	// Must attach second link AND escalate immediately to cycle (without 30s cooldown)
	// and verify hidden within ~4s.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		hidden := len(m.verify.checks) == 1 && !m.verify.checks["chat"].Visible
		busy := m.verify.busy || m.verify.healBusy || m.verify.timer != nil || len(m.verify.cycling) > 0
		m.mu.Unlock()
		if hidden && !busy {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.mu.Lock()
	attached := slices.Clone(f.attached["chat"])
	writes := f.writeCount
	f.mu.Unlock()
	m.mu.Lock()
	hidden := len(m.verify.checks) == 1 && !m.verify.checks["chat"].Visible
	m.mu.Unlock()
	if !hidden || writes != 3 || !slices.Equal(attached, []string{firstTok, secondTok}) {
		t.Fatalf("stacked auto-heal did not link+cycle cleanly: hidden=%v writes=%d attached=%v", hidden, writes, attached)
	}

	// Simulate crash recovery: must detach secondTok FIRST, then firstTok SECOND (LIFO).
	if err := newMenu(dir, f).recover(); err != nil {
		t.Fatalf("recover stacked links failed: %v", err)
	}
	f.mu.Lock()
	detached := slices.Clone(f.detachedOrder)
	remaining := slices.Clone(f.attached["chat"])
	allowed := f.allowed["chat"]
	f.mu.Unlock()
	if !allowed || len(remaining) != 0 || !slices.Equal(detached, []string{secondTok, firstTok}) {
		t.Fatalf("stacked link LIFO detach failed: allowed=%v remaining=%v detached=%v", allowed, remaining, detached)
	}
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		t.Fatalf("journal remained after stacked link recovery: %v", err)
	}
}
