package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func sceneFixture(t *testing.T) (*Control, *mockMenu) {
	t.Helper()
	dir := t.TempDir()
	f := &mockMenu{allowed: map[string]bool{"a": true, "b": true, "c": true, "hidden": false}}
	c := configure(dir)
	c.menu = newMenu(dir, f)
	c.menu.layout.Groups = []Group{{"work", []string{"a", "b", "hidden"}}, {"chat", []string{"c"}}}
	t.Cleanup(func() { c.Awake(0); c.menu.end() })
	return c, f
}
func TestMixedSceneRestoreAndManualPriority(t *testing.T) {
	c, f := sceneFixture(t)
	if e := c.menu.apply([]string{"a"}); e != nil {
		t.Fatal(e)
	}
	r := Automation{Name: "Demo", When: "manual", Menu: "fold", Group: "work", Mode: "network", Revert: true}
	if e := c.SaveRules([]Automation{r}); e != nil {
		t.Fatal(e)
	}
	if e := c.RunRule(0); e != nil {
		t.Fatal(e)
	}
	if f.allowed["a"] || f.allowed["b"] || !f.allowed["c"] || f.allowed["hidden"] || c.Automations().Active != 1 {
		t.Fatal(f.allowed)
	}
	if c.RunRule(0) == nil || c.SaveRules(nil) == nil {
		t.Fatal("running scene can be overwritten")
	}
	if e := c.Save("cpu", nil); e != nil {
		t.Fatal(e)
	}
	if e := c.MenuAction("group", "chat"); e != nil {
		t.Fatal(e)
	}
	if e := c.StopScene(); e != nil {
		t.Fatal(e)
	}
	if f.allowed["a"] || !f.allowed["b"] || f.allowed["c"] || f.allowed["hidden"] || c.Settings().Mode != "cpu" {
		t.Fatal(f.allowed, c.Settings())
	}
	r.Menu = "restore"
	if c.SaveRules([]Automation{r}) != nil || c.RunRule(0) != nil || !f.allowed["a"] {
		t.Fatal("did not reveal")
	}
	if c.MenuAction("restore", "") != nil || c.StopScene() != nil || !f.allowed["a"] || !f.allowed["c"] {
		t.Fatal("manual restore lost")
	}
}
func TestAutomaticSceneAndRetry(t *testing.T) {
	c, f := sceneFixture(t)
	r := Automation{Enabled: true, When: "cpu", Threshold: 80, Menu: "fold", Group: "chat", Mode: "cpu_net", Revert: true}
	if err := c.SaveRules([]Automation{r}); err != nil {
		t.Fatal(err)
	}
	c.checkAutomation(Snapshot{Stats: sample{CPU: 95}})
	if f.allowed["c"] || c.Settings().Mode != "cpu_net" {
		t.Fatal(c.Automations())
	}
	if configure(c.menu.dir).Settings().Mode != "icon" {
		t.Fatal("temporary mode persisted")
	}
	c.checkAutomation(Snapshot{Stats: sample{CPU: -1}})
	if f.allowed["c"] {
		t.Fatal("missing sample ended scene")
	}
	f.fail = true
	c.checkAutomation(Snapshot{Stats: sample{CPU: 10}})
	if c.Automations().Active != 1 || c.Automations().Error == "" {
		t.Fatal("failure discarded")
	}
	f.fail = false
	if err := c.StopScene(); err != nil || !f.allowed["c"] || c.Automations().Active != 0 || c.Settings().Mode != "icon" {
		t.Fatal(err, c.Automations())
	}
}
func TestSceneEndsDuringPeek(t *testing.T) {
	c, f := sceneFixture(t)
	if c.menu.apply([]string{"a"}) != nil {
		t.Fatal("baseline")
	}
	r := Automation{When: "manual", Menu: "fold", Mode: "cpu", Revert: true}
	if c.SaveRules([]Automation{r}) != nil || c.RunRule(0) != nil || c.MenuAction("peek", "") != nil || c.StopScene() != nil {
		t.Fatal("transition failed")
	}
	if c.menu.pending != nil || f.allowed["a"] || !f.allowed["b"] || !f.allowed["c"] {
		t.Fatal(f.allowed)
	}
}
func TestScenePreservesWakeAndManualStop(t *testing.T) {
	c, _ := sceneFixture(t)
	if err := c.Awake(5); err != nil {
		t.Fatal(err)
	}
	before := c.tools.end
	r := Automation{When: "manual", Menu: "none", Mode: "cpu", Revert: true, Minutes: 1}
	if c.SaveRules([]Automation{r}) != nil || c.RunRule(0) != nil {
		t.Fatal("start")
	}
	c.auto.active.until = time.Now().Add(-time.Second)
	c.checkAutomation(Snapshot{})
	if c.Automations().Active != 0 || c.tools.end.Sub(before).Abs() > time.Second {
		t.Fatal(c.tools.end, before)
	}
	if c.RunRule(0) != nil || c.Awake(0) != nil || c.StopScene() != nil || !c.tools.end.IsZero() {
		t.Fatal("manual timer stop lost")
	}
}
func TestPreviewAndFirstRun(t *testing.T) {
	c, f := sceneFixture(t)
	if !c.firstRun() || c.firstRun() {
		t.Fatal("welcome not shown once")
	}
	if c.MenuAction("preview", "unknown") == nil || c.MenuAction("preview", "hidden") == nil {
		t.Fatal("invalid preview accepted")
	}
	if c.MenuAction("preview", "b") != nil || f.allowed["b"] || !f.allowed["a"] || c.menu.preview != "b" || time.Until(c.menu.until) < 14*time.Second {
		t.Fatal("preview")
	}
	if c.MenuAction("restore", "") != nil || !f.allowed["b"] || c.menu.pending != nil {
		t.Fatal("cancel")
	}
	if c.MenuAction("preview", "b") != nil {
		t.Fatal("replay")
	}
	c.menu.mu.Lock()
	c.menu.stopTimer()
	c.menu.scheduleAfter(nil, 10*time.Millisecond)
	c.menu.mu.Unlock()
	deadline := time.Now().Add(time.Second)
	for {
		st, _ := c.MenuState()
		if len(st.Managed) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not restored")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !f.allowed["b"] || f.allowed["hidden"] {
		t.Fatal("preview restored unrelated icons")
	}
}
func TestClipConsentAndErasure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clips.json")
	c := configure(dir)
	if err := c.AddClip("temporary"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("written without consent")
	}
	if c.KeepClips(true) != nil || c.AddClip("permanent") != nil {
		t.Fatal("opt-in failed")
	}
	next := configure(dir)
	if !next.tools.keep || !slices.Equal(next.tools.clips, []string{"permanent", "temporary"}) {
		t.Fatal("opt-in lost")
	}
	if next.KeepClips(false) != nil || len(next.tools.clips) != 2 || len(configure(dir).tools.clips) != 0 {
		t.Fatal("opt-out failed")
	}
	if err := writeJSON(path, []string{"old"}); err != nil {
		t.Fatal(err)
	}
	old := configure(dir)
	if !old.tools.legacy || old.AddClip("more") == nil {
		t.Fatal("legacy write without consent")
	}
	if old.ClearClips() != nil || len(configure(dir).tools.clips) != 0 {
		t.Fatal("legacy clear")
	}
	if old.AddClip("memory") != nil {
		t.Fatal("memory-only")
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if old.KeepClips(true) == nil || old.tools.keep || len(old.tools.clips) != 1 {
		t.Fatal("failed persistence was ignored")
	}
}

func TestSwitchRuleTransition(t *testing.T) {
	c, f := sceneFixture(t)
	rules := []Automation{
		{Name: "Work", When: "manual", Menu: "fold", Group: "work", Mode: "cpu", Revert: true},
		{Name: "Chat", When: "manual", Menu: "fold", Group: "chat", Mode: "network", Revert: true},
	}
	if err := c.SaveRules(rules); err != nil {
		t.Fatal(err)
	}
	if err := c.RunRule(0); err != nil {
		t.Fatal(err)
	}
	if f.allowed["a"] || f.allowed["b"] || !f.allowed["c"] || c.Settings().Mode != "cpu" {
		t.Fatalf("first scene state mismatch: %+v %+v", f.allowed, c.Settings())
	}
	// Switching directly to rule 1 restores rule 0's icons and applies rule 1.
	if err := c.SwitchRule(1); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["a"] || !f.allowed["b"] || f.allowed["c"] || c.Settings().Mode != "network" || c.Automations().Active != 2 {
		t.Fatalf("switched scene state mismatch: %+v %+v %+v", f.allowed, c.Settings(), c.Automations())
	}
	if err := c.StopScene(); err != nil {
		t.Fatal(err)
	}
	if !f.allowed["c"] || c.Settings().Mode != "icon" {
		t.Fatalf("post-stop restore mismatch: %+v %+v", f.allowed, c.Settings())
	}
}

func TestRunOnceDoesNotSaveOrReplaceRules(t *testing.T) {
	c, f := sceneFixture(t)
	stored := Automation{When: "manual", Name: "Work", Group: "work", Menu: "fold", Mode: "cpu", Revert: true, Pinned: true}
	if err := c.SaveRules([]Automation{stored}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(c.menu.dir, "rules.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	once := Automation{When: "manual", Name: "Demo", Group: "chat", Menu: "fold", Mode: "network", Revert: true}
	if err := c.RunOnce(once); err != nil {
		t.Fatal(err)
	}
	s := c.Automations()
	if !s.Temporary || s.Active != 2 || len(s.Rules) != 2 || s.Rules[1] != once || s.Rules[0] != stored || f.allowed["c"] || !f.allowed["a"] || c.Settings().Mode != "network" {
		t.Fatalf("bad temporary state %+v", s)
	}
	s.Rules[1].Name = "overwritten"
	if c.Automations().Rules[1].Name != "Demo" || c.RunOnce(once) == nil || c.SaveRules(nil) == nil {
		t.Fatal("live scene could be overwritten")
	}
	c.checkAutomation(Snapshot{})
	if c.SwitchRule(0) != nil || !f.allowed["c"] || f.allowed["a"] || c.Automations().Temporary {
		t.Fatal("switch failed")
	}
	if c.StopScene() != nil || !f.allowed["a"] || !f.allowed["c"] || c.Settings().Mode != "icon" {
		t.Fatal("scene did not restore")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) || !slices.Equal(c.Automations().Rules, []Automation{stored}) {
		t.Fatal("one-off changed saved rules")
	}
	for _, change := range []func(*Automation){
		func(r *Automation) { r.Revert = false }, func(r *Automation) { r.Enabled = true },
		func(r *Automation) { r.Pinned = true }, func(r *Automation) { r.When = "power" },
		func(r *Automation) { r.Mode = "invalid" }, func(r *Automation) { r.Group = "missing" },
	} {
		invalid := once
		change(&invalid)
		if err := c.RunOnce(invalid); err == nil || c.Automations().Active != 0 {
			t.Fatalf("accepted invalid scene %+v", invalid)
		}
	}
	if c.SaveRules([]Automation{stored, stored}) == nil {
		t.Fatal("two pinned rules")
	}
	stored.When = "battery"
	if c.SaveRules([]Automation{stored}) == nil {
		t.Fatal("pinned auto rule")
	}
}

func TestRunOnceTimerAndManualPriority(t *testing.T) {
	c, f := sceneFixture(t)
	r := Automation{When: "manual", Name: "Demo", Menu: "fold", Mode: "network", Revert: true}
	if err := c.RunOnce(r); err != nil {
		t.Fatal(err)
	}
	if err := c.MenuAction("group", "chat"); err != nil {
		t.Fatal(err)
	}
	if err := c.MenuAction("group", "chat"); err != nil {
		t.Fatal(err)
	}
	c.auto.active.until = time.Now().Add(-time.Second)
	c.checkAutomation(Snapshot{})
	if !f.allowed["a"] || !f.allowed["b"] || f.allowed["c"] || c.Automations().Active != 0 || len(c.Automations().Rules) != 0 || c.currentMode() != "icon" {
		t.Fatal("manual priority or timed restore failed")
	}
	if _, err := os.Stat(filepath.Join(c.menu.dir, "rules.json")); !os.IsNotExist(err) {
		t.Fatal("one-off was persisted")
	}
}
