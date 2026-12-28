package main

import (
	"encoding/json"
	"errors"
	"github.com/markho930903/Menvia/internal/mac"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

type mockMenu struct {
	allowed map[string]bool
	fail    bool
}

func (f mockMenu) read() (mac.Registry, error) {
	var s mac.Registry
	for k, v := range f.allowed {
		s.Apps = append(s.Apps, mac.App{ID: k, Allowed: v})
	}
	return s, nil
}
func (f *mockMenu) write(p map[string]bool) error {
	for k, v := range p {
		f.allowed[k] = v
	}
	if f.fail {
		return errors.New("partial")
	}
	return nil
}

type trayHostMenu struct{ mockMenu }

func (f *trayHostMenu) read() (mac.Registry, error) {
	state, err := f.mockMenu.read()
	for i := range state.Apps {
		state.Apps[i].HostsTray = state.Apps[i].ID == "terminal.host"
	}
	return state, err
}

func TestFoldKeepsTrayHostVisible(t *testing.T) {
	f := &trayHostMenu{mockMenu{allowed: map[string]bool{"terminal.host": true, "chat": true}}}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"terminal.host", "chat"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["terminal.host"] || f.allowed["chat"] || !slices.Equal(m.owned, []string{"chat"}) {
		t.Fatal("fold should take ownership only of the other app", f.allowed, m.owned)
	}
	m.end()
	if !f.allowed["chat"] {
		t.Fatal("quit did not restore the other app")
	}

	f.allowed["terminal.host"] = false
	if err := m.record([]string{"terminal.host"}); err != nil {
		t.Fatal(err)
	}
	if err := newMenu(m.dir, f).recover(); err != nil || !f.allowed["terminal.host"] {
		t.Fatal("failed to recover a host folded by an older version", err)
	}
}

func TestEmptyFoldSwitchSleepsUntilFirstApp(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{"chat": true}}
	m := newMenu(t.TempDir(), f)
	defer m.end()
	c := &Control{menu: m, wake: make(chan struct{}, 1)}
	m.onChange = c.notifyWake
	if err := m.run("switchOn", ""); err != nil || m.foldSwitchNeedsSync() {
		t.Fatal("empty layout should sleep", err)
	}
	select {
	case <-c.wake:
	default:
	}
	layout := Layout{Groups: []Group{{Name: "Chat", IDs: []string{"chat"}}}, Delay: 15}
	if err := c.SaveLayout(layout); err != nil || !m.foldSwitchNeedsSync() || f.allowed["chat"] {
		t.Fatal("first app was not folded", err)
	}
	select {
	case <-c.wake:
	default:
		t.Fatal("saving the first app did not wake the background loop")
	}
}

func TestFoldSwitchHidesStatusItemRegisteredAfterStartup(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{}}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"chat"}
	m.switchOn = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["chat"] {
		t.Fatal("missing status item should not be changed")
	}

	f.allowed["chat"] = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["chat"] || !slices.Equal(m.owned, []string{"chat"}) {
		t.Fatalf("newly registered item was not folded: allowed=%v owned=%v", f.allowed, m.owned)
	}

	f.allowed["chat"] = true // The user manually expanded the item.
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["chat"] {
		t.Fatal("manual expansion was overridden")
	}

	delete(f.allowed, "chat")
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	f.allowed["chat"] = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["chat"] {
		t.Fatal("re-registered item was not folded")
	}
	m.end()
}

func TestMenuRecovery(t *testing.T) {
	f := &mockMenu{map[string]bool{"chat": true, "old": false, "com.apple.test": true}, false}
	dir := t.TempDir()
	m := newMenu(dir, f)
	m.layout.Groups[0].IDs = []string{"chat", "old"}
	if e := m.run("fold", ""); e != nil || f.allowed["chat"] || f.allowed["old"] || !f.allowed["com.apple.test"] {
		t.Fatal(e)
	}
	if e := newMenu(dir, f).recover(); e != nil || !f.allowed["chat"] || f.allowed["old"] {
		t.Fatal(e)
	}
	if _, e := os.Stat(m.journal()); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestFailedSaveRecover(t *testing.T) {
	f := &mockMenu{map[string]bool{"a": true}, true}
	m := newMenu(t.TempDir(), f)
	if m.apply([]string{"a"}) == nil {
		t.Fatal("write failure swallowed")
	}
	f.fail = false
	m.end()
	if !f.allowed["a"] {
		t.Fatal("lost recovery for partial write")
	}
}
func TestMenuPeekAndCancel(t *testing.T) {
	f := &mockMenu{map[string]bool{"a": true, "b": true}, false}
	m := newMenu(t.TempDir(), f)
	m.layout = Layout{Delay: 1, Groups: []Group{{"one", []string{"a"}}, {"two", []string{"b"}}}}
	if m.run("group", "one") != nil || f.allowed["a"] || !f.allowed["b"] {
		t.Fatal("wrong group")
	}
	if m.run("peek", "") != nil {
		t.Fatal("did not show")
	}
	m.mu.Lock()
	shown := f.allowed["a"]
	m.mu.Unlock()
	if !shown {
		t.Fatal("did not reveal")
	}
	time.Sleep(1150 * time.Millisecond)
	m.mu.Lock()
	if f.allowed["a"] || !f.allowed["b"] {
		t.Fatal("bad timer")
	}
	m.mu.Unlock()
	m.run("peek", "")
	m.run("restore", "")
	time.Sleep(1100 * time.Millisecond)
	m.end()
	if !f.allowed["a"] {
		t.Fatal("restore did not cancel timer")
	}
}

func TestIncompleteRegistryKeepsRecovery(t *testing.T) {
	driver := &mockMenu{allowed: map[string]bool{"first": true, "second": true}}
	dir := t.TempDir()
	m := newMenu(dir, driver)
	if err := m.apply([]string{"first", "second"}); err != nil {
		t.Fatal(err)
	}
	delete(driver.allowed, "second")
	if err := m.apply(nil); err == nil || !driver.allowed["first"] {
		t.Fatal("partial recovery reported success or missed visible switch")
	}
	if _, err := os.Stat(m.journal()); err != nil {
		t.Fatal(err)
	}
	driver.allowed["second"] = false
	if err := newMenu(dir, driver).recover(); err != nil || !driver.allowed["second"] {
		t.Fatal("retry failed", err)
	}
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		t.Fatal("journal not cleared")
	}
}

type positionedMenu struct {
	mockMenu
	x map[string]float64
}

func (f *positionedMenu) leftPositions(id string) mac.MenuPositions {
	return mac.MenuPositions{id: {f.x[id], 750 + f.x[id]}}
}
func (f *positionedMenu) setPositions(moves mac.MenuPositions, restore bool) error {
	for key, pair := range moves {
		if restore {
			pair[0], pair[1] = pair[1], pair[0]
		}
		if f.x[key] == pair[0] {
			f.x[key] = pair[1]
		}
	}
	return nil
}

func TestSingleRevealPositions(t *testing.T) {
	for _, action := range []string{"fold", "restore", "recover", "quit"} {
		t.Run(action, func(t *testing.T) {
			f := &positionedMenu{mockMenu{map[string]bool{"a": true, "b": true}, false}, map[string]float64{"a": 20, "b": 40}}
			dir := t.TempDir()
			m := newMenu(dir, f)
			m.layout.Groups[0].IDs = []string{"a", "b"}
			if err := m.run("fold", ""); err != nil {
				t.Fatal(err)
			}
			if err := m.changeSwitches([]string{"b"}, "a", nil); err != nil || f.x["a"] != 770 || f.x["b"] != 40 {
				t.Fatal(err, f.x)
			}
			if err := m.changeSwitches(nil, "b", nil); err != nil || f.x["b"] != 790 {
				t.Fatal(err, f.x)
			}
			f.x["b"] = 123 // The user moved it manually.
			var err error
			switch action {
			case "recover":
				err = newMenu(dir, f).recover()
			case "quit":
				m.end()
			default:
				err = m.run(action, "")
			}
			if err != nil || f.x["a"] != 20 || f.x["b"] != 123 || f.allowed["a"] != (action != "fold") {
				t.Fatal(err, f.x, f.allowed)
			}
			if action != "fold" {
				if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
					t.Fatal("journal remained after restore", err)
				}
			}
		})
	}
}

func TestUncollectDuringReveal(t *testing.T) {
	f := &positionedMenu{mockMenu{map[string]bool{"a": true, "b": true, "c": true}, false}, map[string]float64{"a": 20, "b": 40}}
	m := newMenu(t.TempDir(), f)
	defer m.end()
	m.layout.Groups = []Group{{"A", []string{"a", "b"}}, {"B", []string{"c"}}}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.changeSwitches([]string{"b", "c"}, "a", nil); err != nil {
		t.Fatal(err)
	}
	if err := m.changeSwitches([]string{"c"}, "b", nil); err != nil {
		t.Fatal(err)
	}
	m.scheduleAfter([]string{"a", "b", "c"}, 500*time.Millisecond)
	deadline := m.until
	if err := m.uncollect("a"); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	if m.until != deadline || f.x["a"] != 20 || f.x["b"] != 790 || !f.allowed["a"] || f.allowed["c"] {
		m.mu.Unlock()
		t.Fatal("removing one item disturbed the remaining countdown or positions")
	}
	m.mu.Unlock()
	for {
		m.mu.Lock()
		finished := m.pending == nil
		m.mu.Unlock()
		if finished {
			break
		}
		if time.Since(deadline) > time.Second {
			t.Fatal("countdown did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !f.allowed["a"] || f.allowed["b"] || f.allowed["c"] || f.x["b"] != 40 {
		t.Fatal(f.allowed, f.x)
	}
	if m.activateApp("a") == nil || m.uncollect("a") == nil {
		t.Fatal("stale panel action accepted")
	}
}

func TestUncollectPreviewAndFailure(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{"a": true, "b": true}}
	m := newMenu(t.TempDir(), f)
	defer m.end()
	m.layout.Groups[0].IDs = []string{"a", "b"}
	if err := m.run("preview", "a"); err != nil {
		t.Fatal(err)
	}
	if err := m.uncollect("b"); err != nil || m.preview != "a" || f.allowed["a"] {
		t.Fatal("unrelated removal cancelled the trial", err)
	}
	f.fail = true
	if err := m.uncollect("a"); err == nil || len(m.layout.ids()) != 1 || m.layout.ids()[0] != "a" {
		t.Fatal("failed restore discarded the configured item")
	}
	f.fail = false
	if err := m.uncollect("a"); err != nil || m.pending != nil || !f.allowed["a"] || len(m.layout.ids()) > 0 {
		t.Fatal("last removal did not restore the icon and end the preview", err)
	}
}

func TestPeekDuringSingleReveal(t *testing.T) {
	driver := &mockMenu{allowed: map[string]bool{"a": true, "b": true}}
	m := newMenu(t.TempDir(), driver)
	defer m.end()
	m.layout.Groups[0].IDs = []string{"a", "b"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	previous := slices.Clone(m.owned)
	if err := m.changeSwitches([]string{"b"}, "a", nil); err != nil {
		t.Fatal(err)
	}
	m.schedule(previous)
	if err := m.run("peek", ""); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Equal(m.resume, previous) {
		t.Fatalf("resume=%v, want %v", m.resume, previous)
	}
}

func TestMenuStartupOptInAndRecovery(t *testing.T) {
	c, f := sceneFixture(t)
	m := c.menu
	if m.layout.Click != "menu" || m.startSession() != nil || !f.allowed["a"] {
		t.Fatal("unexpected first launch changes")
	}
	l := m.layout
	l.StartupGroups = []string{"work"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	started := newMenu(m.dir, f)
	if err := started.startSession(); err != nil || f.allowed["a"] || f.allowed["b"] || !f.allowed["c"] || f.allowed["hidden"] {
		t.Fatal("unexpected startup switches", err, f.allowed)
	}
	// Simulate an interrupted session. Recovery must win over auto-fold.
	restarted := newMenu(m.dir, f)
	if err := restarted.startSession(); err != nil || !f.allowed["a"] || !f.allowed["b"] || !f.allowed["c"] || f.allowed["hidden"] {
		t.Fatal("recovery refolded apps", err, f.allowed)
	}
	st, _ := c.MenuState()
	st.Layout.StartupGroups[0] = "chat"
	if m.layout.StartupGroups[0] != "work" {
		t.Fatal("shared startup state")
	}
	for _, bad := range [][]string{{"unknown"}, {"chat", "chat"}} {
		l.StartupGroups = bad
		if c.SaveLayout(l) == nil {
			t.Fatal("accepted invalid groups")
		}
	}
	l.StartupGroups = nil
	l.Click = "unsupported"
	if c.SaveLayout(l) == nil {
		t.Fatal("unsupported default action")
	}
	if err := os.WriteFile(m.dir+"/layout.json", []byte(`{"Groups":[{"Name":"Group","IDs":["a"]}],"Delay":15}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacy := newMenu(m.dir, f)
	if legacy.layout.Click != "app" || legacy.startSession() != nil || !f.allowed["a"] {
		t.Fatal("legacy collection changed")
	}
}
func TestMenuPreviewPreservesOtherGroups(t *testing.T) {
	c, f := sceneFixture(t)
	m := c.menu
	m.layout.Delay = 0
	if err := m.run("group", "chat"); err != nil {
		t.Fatal(err)
	}
	if err := m.run("preview", "a"); err != nil {
		t.Fatal(err)
	}
	if f.allowed["a"] || !f.allowed["b"] || f.allowed["c"] {
		t.Fatal(f.allowed)
	}
	if m.run("group", "work") == nil || m.run("foldOne", "b") == nil {
		t.Fatal("changed other apps during preview")
	}
	if err := m.run("cancelPreview", ""); err != nil || !f.allowed["a"] || f.allowed["c"] {
		t.Fatal(err, f.allowed)
	}
	if m.run("preview", "b") != nil || m.run("foldOne", "b") != nil || f.allowed["b"] || f.allowed["c"] || m.pending != nil {
		t.Fatal("failed to keep a single preview", f.allowed)
	}
	if m.run("preview", "a") != nil || m.uncollect("b") != nil || m.run("cancelPreview", "") != nil || !f.allowed["b"] || !f.allowed["a"] || f.allowed["c"] {
		t.Fatal("removed item refolded", f.allowed)
	}
}

func TestMenuRecoveryBlocksNewWorkUntilRetry(t *testing.T) {
	c, f := sceneFixture(t)
	m := c.menu
	m.layout.StartupGroups = []string{"work"}
	if err := os.WriteFile(m.journal(), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if m.startSession() == nil || !m.recoveryPending || !f.allowed["a"] {
		t.Fatal("ignored recovery failure")
	}
	if m.run("fold", "") == nil || m.run("preview", "a") == nil || m.run("restore", "") == nil {
		t.Fatal("new work accepted during failed recovery")
	}
	if b, err := os.ReadFile(m.journal()); err != nil || string(b) != "damaged" {
		t.Fatal("journal overwritten", err)
	}
	if st, err := c.MenuState(); err != nil || !st.NeedsRestore {
		t.Fatal("missing retry action", err)
	}
	f.allowed["c"] = false
	if err := writeJSON(m.journal(), []string{"c"}); err != nil {
		t.Fatal(err)
	}
	if err := m.run("restore", ""); err != nil || m.recoveryPending || !f.allowed["c"] || !f.allowed["a"] {
		t.Fatal("retry did not restore", err)
	}
	if err := m.run("foldOne", "a"); err != nil || f.allowed["a"] || !f.allowed["b"] || !f.allowed["c"] {
		t.Fatal(err, f.allowed)
	}
}

func TestMenuStartupFailureRestoresPartialWrite(t *testing.T) {
	c, f := sceneFixture(t)
	m := c.menu
	m.layout.StartupGroups = []string{"work"}
	f.fail = true
	if m.startSession() == nil || !f.allowed["a"] || !f.allowed["b"] || !f.allowed["c"] || f.allowed["hidden"] {
		t.Fatal("partial startup was not rolled back")
	}
	f.fail = false
	if err := m.run("restore", ""); err != nil || len(m.owned) != 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.journal()); !os.IsNotExist(err) {
		t.Fatal("startup journal leaked")
	}
}

func TestMenuRestoreAvailableForTemporaryPositionOnly(t *testing.T) {
	f := &positionedMenu{mockMenu{map[string]bool{"a": true}, false}, map[string]float64{"a": 20}}
	m := newMenu(t.TempDir(), f)
	defer m.end()
	m.layout.Groups[0].IDs = []string{"a"}
	if err := m.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.changeSwitches(nil, "a", nil); err != nil {
		t.Fatal(err)
	}
	if len(m.owned) != 0 || !m.status(mac.Registry{}).NeedsRestore {
		t.Fatal("lost position-only restore action")
	}
	if err := m.run("restore", ""); err != nil || m.status(mac.Registry{}).NeedsRestore || f.x["a"] != 20 {
		t.Fatal(err, f.x)
	}
}

func TestFoldSwitchAutoFoldsNewApps(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{"a": true, "b": true, "c": true}}
	c := configure(t.TempDir())
	c.menu = newMenu(c.menu.dir, f)
	defer c.menu.end()
	changed := 0
	c.menu.onChange = func() { changed++ }

	// Turn switch ON while there are no apps yet.
	if err := c.MenuAction("switch", ""); err != nil {
		t.Fatal(err)
	}
	st, err := c.MenuState()
	if err != nil || !st.SwitchOn || !st.Layout.FoldSwitch || changed == 0 {
		t.Fatalf("expected switch on with empty groups: %+v changed=%d err=%v", st, changed, err)
	}

	// Adding "a" with a stale FoldSwitch:false must preserve FoldSwitch:true and auto-fold "a".
	l := st.Layout
	l.FoldSwitch = false
	l.Groups[0].IDs = []string{"a"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	if f.allowed["a"] || !c.menu.layout.FoldSwitch || !c.menu.switchOn {
		t.Fatalf("expected app a auto-folded: allowed=%v foldSwitch=%v switchOn=%v", f.allowed, c.menu.layout.FoldSwitch, c.menu.switchOn)
	}

	// Adding "b" also auto-folds "b".
	st, err = c.MenuState()
	if err != nil {
		t.Fatal(err)
	}
	l = st.Layout
	l.Groups[0].IDs = []string{"a", "b"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	if f.allowed["a"] || f.allowed["b"] {
		t.Fatalf("expected a and b folded: %v", f.allowed)
	}

	// Removing "a" restores "a" while keeping "b" folded and switch ON.
	st, err = c.MenuState()
	if err != nil {
		t.Fatal(err)
	}
	l = st.Layout
	l.Groups[0].IDs = []string{"b"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["a"] || f.allowed["b"] || !c.menu.switchOn {
		t.Fatalf("unexpected state after remove: allowed=%v switchOn=%v", f.allowed, c.menu.switchOn)
	}

	// Moving "b" to a new group keeps it folded without re-triggering unrelated apps.
	st, err = c.MenuState()
	if err != nil {
		t.Fatal(err)
	}
	l = st.Layout
	l.Groups = []Group{{"收纳", nil}, {"Work", []string{"b"}}}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	if f.allowed["b"] || !c.menu.switchOn {
		t.Fatalf("unexpected state after move: allowed=%v switchOn=%v", f.allowed, c.menu.switchOn)
	}

	// Turn switch OFF: restores "b" and clears SwitchOn/FoldSwitch.
	if err := c.MenuAction("switch", ""); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["b"] || c.menu.switchOn || c.menu.layout.FoldSwitch {
		t.Fatalf("expected switch off: allowed=%v switchOn=%v foldSwitch=%v", f.allowed, c.menu.switchOn, c.menu.layout.FoldSwitch)
	}

	// Adding "c" while switch is OFF leaves "c" visible.
	st, err = c.MenuState()
	if err != nil {
		t.Fatal(err)
	}
	l = st.Layout
	l.Groups[1].IDs = []string{"b", "c"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["c"] {
		t.Fatalf("expected c visible while switch off: %v", f.allowed)
	}
}

func TestFoldSwitchPersistsAcrossLaunchAndSkipsOnRecovery(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{"a": true, "b": true}}
	dir := t.TempDir()
	m := newMenu(dir, f)
	m.layout.Groups[0].IDs = []string{"a"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	m.end()
	if !f.allowed["a"] {
		t.Fatal("expected clean exit to restore a")
	}

	// Clean restart auto-folds all configured items because FoldSwitch is persisted.
	restarted := newMenu(dir, f)
	if err := restarted.startSession(); err != nil {
		t.Fatal(err)
	}
	if !restarted.switchOn || f.allowed["a"] {
		t.Fatalf("expected restart with FoldSwitch to fold a: switchOn=%v allowed=%v", restarted.switchOn, f.allowed)
	}

	// Crash restart (restore.json still exists): recovery wins and leaves live switchOn false.
	crashed := newMenu(dir, f)
	if err := crashed.startSession(); err != nil {
		t.Fatal(err)
	}
	if crashed.switchOn || !f.allowed["a"] {
		t.Fatalf("expected recovery launch to restore a and leave switchOff: switchOn=%v allowed=%v", crashed.switchOn, f.allowed)
	}
}

func TestFoldSwitchDuringPeekAndPreview(t *testing.T) {
	f := &mockMenu{allowed: map[string]bool{"a": true, "b": true}}
	m := newMenu(t.TempDir(), f)
	defer m.end()
	m.layout.Delay = 10
	m.layout.Groups[0].IDs = []string{"a"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.run("peek", ""); err != nil {
		t.Fatal(err)
	}
	// Adding "b" during timed peek folds "b" immediately and keeps it in resume.
	next := m.layout
	next.Groups = []Group{{"收纳", []string{"a", "b"}}}
	if err := m.persistLayout(next); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	if f.allowed["b"] || !slices.Contains(m.resume, "b") || m.pending == nil {
		m.mu.Unlock()
		t.Fatalf("expected b folded and in resume during peek: allowed=%v resume=%v pending=%v", f.allowed, m.resume, m.pending != nil)
	}
	m.mu.Unlock()

	// Toggling switch during peek cancels timer and restores all.
	if err := m.run("switch", ""); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	if m.pending != nil || m.switchOn || !f.allowed["a"] || !f.allowed["b"] {
		m.mu.Unlock()
		t.Fatalf("expected switch off to cancel peek and restore all: pending=%v switchOn=%v allowed=%v", m.pending != nil, m.switchOn, f.allowed)
	}
	m.mu.Unlock()

	// Toggling switch during preview cancels preview.
	if err := m.run("preview", "a"); err != nil {
		t.Fatal(err)
	}
	if err := m.run("switch", ""); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	if m.preview != "" || m.pending != nil || !f.allowed["a"] {
		m.mu.Unlock()
		t.Fatalf("expected switch during preview to cancel preview: preview=%q allowed=%v", m.preview, f.allowed)
	}
	m.mu.Unlock()
}

func TestRenameGroupUpdatesStartupAndRules(t *testing.T) {
	c, _ := sceneFixture(t)
	l := c.menu.layout
	l.StartupGroups = []string{"work"}
	if err := c.SaveLayout(l); err != nil {
		t.Fatal(err)
	}
	rule := Automation{Name: "Focus Work", When: "manual", Menu: "fold", Group: "work", Mode: "cpu", Revert: true}
	if err := c.SaveRules([]Automation{rule}); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameGroup("work", ""); err == nil {
		t.Fatal("accepted empty group name")
	}
	if err := c.RenameGroup("work", "chat"); err == nil {
		t.Fatal("accepted duplicate group name")
	}
	if err := c.RenameGroup("work", "123456789012345678901"); err == nil {
		t.Fatal("accepted overlong group name")
	}
	if err := c.RunRule(0); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameGroup("work", "focus"); err == nil {
		t.Fatal("allowed renaming a group referenced by an active scene")
	}
	if err := c.StopScene(); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameGroup("work", " focus "); err != nil {
		t.Fatal(err)
	}
	st, err := c.MenuState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Layout.Groups[0].Name != "focus" || !slices.Equal(st.Layout.StartupGroups, []string{"focus"}) {
		t.Fatalf("layout not updated: %+v", st.Layout)
	}
	if got := c.Automations().Rules[0].Group; got != "focus" {
		t.Fatalf("rule group not updated: %q", got)
	}
	// Reload from disk to verify persistence.
	reloaded := configure(c.menu.dir)
	if reloaded.menu.layout.Groups[0].Name != "focus" || !slices.Equal(reloaded.menu.layout.StartupGroups, []string{"focus"}) || reloaded.auto.rules[0].Group != "focus" {
		t.Fatalf("renamed group not persisted: %+v %+v", reloaded.menu.layout, reloaded.auto.rules)
	}
}

type autoLinkMockMenu struct {
	allowed     map[string]bool
	tokens      map[string]string
	locTokens   map[string]string
	links       map[string]string
	atomicCalls int
	failDetach  bool
}

func (f *autoLinkMockMenu) read() (mac.Registry, error) {
	var s mac.Registry
	for k, v := range f.allowed {
		s.Apps = append(s.Apps, mac.App{ID: k, Allowed: v, LinkToken: f.tokens[k], LocToken: f.locTokens[k]})
	}
	return s, nil
}
func (f *autoLinkMockMenu) write(changes map[string]bool) error {
	for k, v := range changes {
		f.allowed[k] = v
	}
	return nil
}
func (f *autoLinkMockMenu) writeWithLinks(changes map[string]bool, links map[string]string) error {
	f.atomicCalls++
	for k, v := range changes {
		f.allowed[k] = v
	}
	for k, tok := range links {
		if f.links == nil {
			f.links = map[string]string{}
		}
		f.links[k] = tok
		delete(f.tokens, k)
	}
	return nil
}
func (f *autoLinkMockMenu) check(ids []string) (map[string]mac.MenuCheck, error) {
	return map[string]mac.MenuCheck{}, nil
}
func (f *autoLinkMockMenu) waitForRestore(ids []string) {
	for _, id := range ids {
		if !f.allowed[id] {
			panic("detaching link before switch was restored")
		}
	}
}
func (f *autoLinkMockMenu) link(id, original string, attach bool) error {
	if attach {
		if f.links == nil {
			f.links = map[string]string{}
		}
		f.links[id] = original
		delete(f.tokens, id)
		return nil
	}
	if f.failDetach {
		return errors.New("offline")
	}
	if f.links[id] == original {
		delete(f.links, id)
		f.tokens[id] = original
	}
	return nil
}

func TestAutoLinksMissingSelfLocationOnFoldAndRestore(t *testing.T) {
	fileTok := "file:///tmp/gone/app"
	locTok := "loc:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	f := &autoLinkMockMenu{
		allowed: map[string]bool{"fileApp": true, "locApp": true, "plain": true},
		tokens:  map[string]string{"fileApp": fileTok, "locApp": locTok},
		links:   map[string]string{},
	}
	dir := t.TempDir()
	m := newMenu(dir, f)
	m.layout.Delay = 10
	m.layout.Groups[0].IDs = []string{"fileApp", "locApp", "plain"}
	defer m.end()

	// Fold atomically attaches self-location links for both file:/// and loc: tokens.
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	if f.atomicCalls != 1 || f.allowed["fileApp"] || f.allowed["locApp"] || f.allowed["plain"] {
		t.Fatalf("unexpected fold state: atomic=%d allowed=%v", f.atomicCalls, f.allowed)
	}
	if f.links["fileApp"] != fileTok || f.links["locApp"] != locTok || f.links["plain"] != "" {
		t.Fatalf("unexpected attached links: %v", f.links)
	}
	// Journal must persist links.
	b, err := os.ReadFile(m.journal())
	if err != nil || !strings.Contains(string(b), locTok) || !strings.Contains(string(b), fileTok) {
		t.Fatalf("journal missing links: err=%v body=%s", err, b)
	}
	// MenuStatus must never expose LinkToken, LocToken or file:///.
	reg, _ := f.read()
	stJSON, _ := json.Marshal(m.status(reg))
	if strings.Contains(string(stJSON), "LinkToken") || strings.Contains(string(stJSON), "LocToken") || strings.Contains(string(stJSON), "file:///") || strings.Contains(string(stJSON), locTok) {
		t.Fatalf("MenuStatus leaked internal token: %s", stJSON)
	}

	// Peek must keep links attached while temporarily expanded.
	if err := m.run("peek", ""); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["fileApp"] || f.links["fileApp"] != fileTok || f.links["locApp"] != locTok {
		t.Fatalf("peek dropped links early: allowed=%v links=%v", f.allowed, f.links)
	}

	// Uncollect restores and detaches only the removed app.
	if err := m.uncollect("fileApp"); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["fileApp"] || f.links["fileApp"] != "" || f.links["locApp"] != locTok {
		t.Fatalf("uncollect mismatch: allowed=%v links=%v", f.allowed, f.links)
	}

	// Crash recovery restores remaining switches and detaches remaining loc: link.
	m.mu.Lock()
	m.stopTimer()
	m.mu.Unlock()
	if err := newMenu(dir, f).recover(); err != nil {
		t.Fatalf("recover failed: %v", err)
	}
	if !f.allowed["locApp"] || !f.allowed["plain"] || len(f.links) != 0 {
		t.Fatalf("recover mismatch: allowed=%v links=%v", f.allowed, f.links)
	}

	// reconcileFoldSwitch auto-links newly registered app, self-heals overwritten link,
	// and cleans up owned/links when user externally re-enables an app (without re-folding).
	m.layout.Groups[0].IDs = []string{"fileApp", "locApp", "plain"}
	f.allowed = map[string]bool{"plain": true}
	f.tokens = map[string]string{}
	f.links = map[string]string{}
	m.seen = nil
	m.owned = nil
	m.links = nil
	m.switchOn = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	// Newly registered fileApp with missing self-location should be folded + linked.
	f.allowed["fileApp"] = true
	f.tokens["fileApp"] = fileTok
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["fileApp"] || f.links["fileApp"] != fileTok {
		t.Fatalf("reconcile did not auto-link newly registered app: allowed=%v links=%v", f.allowed, f.links)
	}
	// Simulate macOS overwriting menuItemLocations while already folded: reconcile heals it.
	f.tokens["fileApp"] = locTok
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["fileApp"] || f.links["fileApp"] != locTok {
		t.Fatalf("reconcile did not self-heal overwritten link: allowed=%v links=%v", f.allowed, f.links)
	}
	// User manually enables fileApp in System Settings: do NOT re-fold, detach link & drop ownership.
	f.allowed["fileApp"] = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["fileApp"] || f.links["fileApp"] != "" || slices.Contains(m.owned, "fileApp") {
		t.Fatalf("reconcile overrode manual expansion or left stale link: allowed=%v links=%v owned=%v", f.allowed, f.links, m.owned)
	}
}

func TestRecoverValidatesLinkTokens(t *testing.T) {
	locTok := "loc:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name  string
		token string
		ok    bool
	}{
		{"file", "file:///tmp/app", true},
		{"loc", locTok, true},
		{"helperFile", "helper:com.example.helper|file:///tmp/app", true},
		{"helperLoc", "helper:com.example.helper|" + locTok, true},
		{"binFile", "bin:file:///Applications/Demo.app/Contents/MacOS/Demo|file:///tmp/old", true},
		{"binLoc", "bin:file:///Applications/Demo.app/Contents/MacOS/Demo|" + locTok, true},
		{"badPrefix", "http://example.com", false},
		{"shortLoc", "loc:0123", false},
		{"upperLoc", "loc:" + "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF", false},
		{"badHelperApple", "helper:com.apple.test|" + locTok, false},
		{"badHelperBase", "helper:com.example.helper|bad", false},
		{"badBinVolume", "bin:file:///Volumes/X/app|" + locTok, false},
		{"badBinNetwork", "bin:file:///Network/X/app|" + locTok, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &autoLinkMockMenu{
				allowed: map[string]bool{"a": false},
				tokens:  map[string]string{},
				links:   map[string]string{"a": tc.token},
			}
			dir := t.TempDir()
			m := newMenu(dir, f)
			if err := writeJSON(m.journal(), menuRecovery{IDs: []string{"a"}, Links: map[string]string{"a": tc.token}}); err != nil {
				t.Fatal(err)
			}
			err := m.recover()
			if tc.ok && err != nil {
				t.Fatalf("expected valid token %q to recover, got %v", tc.token, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("expected invalid token %q to fail recovery", tc.token)
			}
		})
	}
}

func TestReconcileWriteFailureRollsBack(t *testing.T) {
	f := &autoLinkMockMenu{
		allowed: map[string]bool{"late": true},
		tokens:  map[string]string{"late": "file:///stale"},
		links:   map[string]string{},
	}
	dir := t.TempDir()
	m := newMenu(dir, f)
	m.layout.Groups[0].IDs = []string{"late"}
	m.switchOn = true

	// Simulate a transient write failure (CAS conflict / I/O error) where plist stayed allowed=true.
	failNext := &failingWriteMenu{autoLinkMockMenu: f, failWrite: true}
	m.driver = failNext
	if err := m.reconcileFoldSwitch(); err == nil {
		t.Fatal("expected reconcile write failure")
	}
	if slices.Contains(m.owned, "late") || m.links["late"] != "" || m.seen["late"] {
		t.Fatalf("failed reconcile left stale ownership/link/seen: owned=%v links=%v seen=%v", m.owned, m.links, m.seen)
	}
	// While in backoff, calling reconcile again is a no-op (doesn't hammer plist).
	failNext.failWrite = false
	if err := m.reconcileFoldSwitch(); err != nil || !f.allowed["late"] {
		t.Fatalf("expected backoff to defer retry: err=%v allowed=%v", err, f.allowed)
	}
	// Once backoff expires, it must fold cleanly rather than treating it as externalRestored.
	m.mu.Lock()
	delete(m.reconcileRetry, "late")
	m.mu.Unlock()
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatalf("expected retry after backoff to succeed: %v", err)
	}
	if f.allowed["late"] || !slices.Contains(m.owned, "late") || f.links["late"] != "file:///stale" {
		t.Fatalf("retry did not fold and link app: allowed=%v owned=%v links=%v", f.allowed, m.owned, f.links)
	}
	m.end()
}

type failingWriteMenu struct {
	*autoLinkMockMenu
	failWrite bool
}

func (f *failingWriteMenu) write(changes map[string]bool) error {
	if f.failWrite {
		return errors.New("conflict")
	}
	return f.autoLinkMockMenu.write(changes)
}

func (f *failingWriteMenu) writeWithLinks(changes map[string]bool, links map[string]string) error {
	if f.failWrite {
		return errors.New("conflict")
	}
	return f.autoLinkMockMenu.writeWithLinks(changes, links)
}

func TestReconcileHealsOwnedWithSwitchOff(t *testing.T) {
	locTok := "loc:" + "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	f := &autoLinkMockMenu{
		allowed: map[string]bool{"ownedApp": true, "newApp": true},
		tokens:  map[string]string{},
		links:   map[string]string{},
	}
	m := newMenu(t.TempDir(), f)
	m.layout.Groups[0].IDs = []string{"ownedApp", "newApp"}
	// Fold via group toggle (switchOn stays false).
	m.layout.Groups = append(m.layout.Groups, Group{Name: "Other", IDs: []string{"newApp"}})
	m.layout.Groups[0].IDs = []string{"ownedApp"}
	if err := m.run("group", "收纳"); err != nil {
		t.Fatal(err)
	}
	if m.switchOn || !m.foldSwitchNeedsSync() {
		t.Fatalf("expected switchOn=false with foldSwitchNeedsSync()=true: switchOn=%v", m.switchOn)
	}
	// Simulate macOS overwriting menuItemLocations on ownedApp while switchOn is false.
	f.tokens["ownedApp"] = locTok
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.links["ownedApp"] != locTok || !f.allowed["newApp"] {
		t.Fatalf("expected ownedApp link healed and newApp left untouched: links=%v allowed=%v", f.links, f.allowed)
	}
	m.end()
}

func TestChangeSwitchesWriteFailureRollsBackForReconcile(t *testing.T) {
	f := &autoLinkMockMenu{
		allowed: map[string]bool{"a": true, "b": true},
		tokens:  map[string]string{"b": "file:///stale"},
		links:   map[string]string{},
	}
	failNext := &failingWriteMenu{autoLinkMockMenu: f}
	m := newMenu(t.TempDir(), failNext)
	m.layout.Groups[0].IDs = []string{"a"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	defer m.end()

	// Adding "b" while switchOn is true encounters a CAS conflict (plist unchanged).
	failNext.failWrite = true
	next := m.layout
	next.Groups = []Group{{Name: "收纳", IDs: []string{"a", "b"}}}
	if err := m.persistLayout(next); err == nil {
		t.Fatal("expected persistLayout write failure")
	}
	if slices.Contains(m.owned, "b") || m.links["b"] != "" || m.seen["b"] {
		t.Fatalf("failed changeSwitches left stale state for b: owned=%v links=%v seen=%v", m.owned, m.links, m.seen)
	}
	if !slices.Contains(m.owned, "a") || f.allowed["a"] {
		t.Fatalf("existing folded app a was disturbed: owned=%v allowed=%v", m.owned, f.allowed)
	}

	// Once conflict clears, adding "b" succeeds cleanly.
	failNext.failWrite = false
	if err := m.persistLayout(next); err != nil {
		t.Fatalf("retry persistLayout failed: %v", err)
	}
	if f.allowed["b"] || !slices.Contains(m.owned, "b") || f.links["b"] != "file:///stale" {
		t.Fatalf("b was not folded on retry: allowed=%v owned=%v links=%v", f.allowed, m.owned, f.links)
	}
}

func TestReconcileRefoldsControlCenterRecordReset(t *testing.T) {
	origTok := "file:///tmp/go-build/old/Tessera"
	newChildTok := "file:///tmp/go-build/new/Tessera"
	locInitial := "loc:1111111111111111111111111111111111111111111111111111111111111111"
	locFolded := "loc:2222222222222222222222222222222222222222222222222222222222222222"
	locReset := "loc:3333333333333333333333333333333333333333333333333333333333333333"

	f := &autoLinkMockMenu{
		allowed:   map[string]bool{"ide": true, "plain": true},
		tokens:    map[string]string{"ide": origTok},
		locTokens: map[string]string{"ide": locInitial, "plain": locInitial},
		links:     map[string]string{},
	}
	failNext := &failingWriteMenu{autoLinkMockMenu: f}
	m := newMenu(t.TempDir(), failNext)
	m.layout.Groups[0].IDs = []string{"ide", "plain"}
	if err := m.run("switchOn", ""); err != nil {
		t.Fatal(err)
	}
	defer m.end()

	// Steady-state post-fold read records each app's folded LocToken.
	f.locTokens["ide"] = locFolded
	f.locTokens["plain"] = locFolded
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}

	// MenuStatus must never leak LocToken.
	reg, _ := f.read()
	if stJSON, _ := json.Marshal(m.status(reg)); strings.Contains(string(stJSON), "LocToken") || strings.Contains(string(stJSON), locFolded) {
		t.Fatalf("MenuStatus leaked LocToken: %s", stJSON)
	}

	// 1. Simulate macOS overwriting ide's record when an unbundled child binary
	// registers a status item: isAllowed resets to true and self-location is wiped.
	f.allowed["ide"] = true
	f.tokens["ide"] = newChildTok
	f.locTokens["ide"] = locReset
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["ide"] || !slices.Contains(m.owned, "ide") || f.links["ide"] != newChildTok {
		t.Fatalf("record reset with wiped self-location was not re-folded: allowed=%v owned=%v links=%v", f.allowed, m.owned, f.links)
	}

	// 2. Simulate macOS resetting plain's isAllowed=true while mutating
	// menuItemLocations (self-location still present, so LinkToken is empty,
	// only LocToken changed).
	f.allowed["plain"] = true
	f.locTokens["plain"] = locReset
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["plain"] || !slices.Contains(m.owned, "plain") {
		t.Fatalf("record reset with changed LocToken was not re-folded: allowed=%v owned=%v", f.allowed, m.owned)
	}

	// Record post-refold LocToken for plain.
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}

	// 3. Transient write failure while re-folding a record reset keeps ownership
	// during backoff (never misclassifies as externalRestored) and retries later.
	f.allowed["ide"] = true
	f.tokens["ide"] = newChildTok
	f.locTokens["ide"] = locInitial
	failNext.failWrite = true
	if err := m.reconcileFoldSwitch(); err == nil {
		t.Fatal("expected refold write failure")
	}
	if !slices.Contains(m.owned, "ide") {
		t.Fatalf("failed refold dropped ownership: owned=%v", m.owned)
	}
	failNext.failWrite = false
	// During backoff, reconcile is a no-op and must not drop ownership.
	if err := m.reconcileFoldSwitch(); err != nil || !slices.Contains(m.owned, "ide") {
		t.Fatalf("backoff dropped ownership: err=%v owned=%v", err, m.owned)
	}
	// After backoff expires, ide is re-folded cleanly.
	m.mu.Lock()
	delete(m.reconcileRetry, "ide")
	m.mu.Unlock()
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if f.allowed["ide"] || !slices.Contains(m.owned, "ide") || f.links["ide"] != newChildTok {
		t.Fatalf("ide was not re-folded after backoff: allowed=%v owned=%v links=%v", f.allowed, m.owned, f.links)
	}

	// 4. Genuine manual enable in System Settings changes ONLY isAllowed=true
	// (LinkToken stays empty, LocToken stays identical): must respect user and
	// drop ownership + detach link without re-folding.
	f.locTokens["ide"] = locFolded
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	f.allowed["ide"] = true
	if err := m.reconcileFoldSwitch(); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["ide"] || slices.Contains(m.owned, "ide") || f.links["ide"] != "" {
		t.Fatalf("manual System Settings toggle was overridden: allowed=%v owned=%v links=%v", f.allowed, m.owned, f.links)
	}
}
