package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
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
