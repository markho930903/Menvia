package main

import (
	"bytes"
	"encoding/json"
	"github.com/markho930903/Menvia/internal/mac"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRuleEdges(t *testing.T) {
	dir := t.TempDir()
	c := configure(dir)
	r := Automation{Enabled: true, When: "cpu", Threshold: 70, Mode: "network", Menu: "none"}
	if err := c.SaveRules([]Automation{r}); err != nil {
		t.Fatal(err)
	}
	c.checkAutomation(Snapshot{Stats: sample{CPU: 81}})
	if c.Settings().Mode != "network" {
		t.Fatal("rule did not execute")
	}
	c.Save("icon", nil)
	c.checkAutomation(Snapshot{Stats: sample{CPU: -1}})
	c.checkAutomation(Snapshot{Stats: sample{CPU: 80}})
	if c.Settings().Mode != "icon" {
		t.Fatal("duplicate firing")
	}
	c.checkAutomation(Snapshot{Stats: sample{CPU: 12}})
	c.checkAutomation(Snapshot{Stats: sample{CPU: 75}})
	if c.Settings().Mode != "network" {
		t.Fatal("missed second threshold")
	}
	if len(configure(dir).Automations().Rules) != 1 {
		t.Fatal("restore rules")
	}
	if !matches(Automation{Enabled: true, When: "focus"}, Snapshot{}, true) {
		t.Fatal("focus")
	}
	if matches(Automation{Enabled: true, When: "low", Threshold: 50}, Snapshot{Sensors: mac.Telemetry{Battery: true, Level: 20, AC: true}}, false) {
		t.Fatal("charging")
	}
}
func TestSafeApplicationPaths(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"Caches/demo.app", "Caches/demo.app.extra", "Logs/demo.app", "Application Support/demo.app"} {
		os.MkdirAll(filepath.Join(dir, "Library", d), 0700)
	}
	if e := os.Symlink(filepath.Join(dir, "Library/Caches"), filepath.Join(dir, "Library/WebKit")); e != nil {
		t.Fatal(e)
	}
	real, _ := filepath.EvalSymlinks(dir)
	got := relatedFiles("demo.app", real)
	if len(got) != 3 || slices.Contains(got, filepath.Join(real, "Library/WebKit/demo.app")) {
		t.Fatal(got)
	}
	for _, id := range []string{"../bad", "com.apple.Finder", "", "local.menvia.desktop"} {
		if len(relatedFiles(id, real)) > 0 {
			t.Fatal(id)
		}
	}
	if userApp("/System/Applications/Notes.app") || userApp("/Applications/Menvia.app") || userApp("/tmp/A.app") {
		t.Fatal("unsafe uninstall")
	}
}
func TestLiveResources(t *testing.T) {
	c := configure(t.TempDir())
	first := c.Snapshot()
	time.Sleep(1020 * time.Millisecond)
	next := c.Snapshot()
	if len(first.History) != 1 || len(next.History) != 2 || next.Sensors.GPU > 100 {
		t.Fatal("invalid history")
	}
	if delta(0, 100) != 0 || delta(100, 20) != 80 {
		t.Fatal("counter reset")
	}
	for deadline := time.Now().Add(4 * time.Second); next.Stats.CPU < 0 && time.Now().Before(deadline); {
		time.Sleep(time.Second)
		next = c.Snapshot()
	}
	if next.Stats.CPU < 0 || next.Stats.CPU > 100 {
		t.Fatal("no usable CPU sample", next.Stats.CPU)
	}
	processes, e := c.Processes()
	if e != nil || len(processes) == 0 {
		t.Fatal(e)
	}
	if c.Awake(-2) == nil || c.Awake(721) == nil {
		t.Fatal("timeout validation")
	}
	if e := c.Awake(1); e != nil {
		t.Fatal(e)
	}
	if e := c.Awake(0); e != nil {
		t.Fatal(e)
	}
	if c.tools.awake != nil {
		t.Fatal("caffeinate still running")
	}
}
func TestLayoutMoves(t *testing.T) {
	dir := t.TempDir()
	f := &mockMenu{map[string]bool{"test.a": true, "test.b": true}, false}
	c := &Control{menu: newMenu(dir, f)}
	x := Layout{Delay: 10, Groups: []Group{{"A", []string{"test.a", "test.b"}}}}
	if e := c.SaveLayout(x); e != nil {
		t.Fatal(e)
	}
	if e := c.MenuAction("fold", ""); e != nil {
		t.Fatal(e)
	}
	x.Groups[0].IDs = []string{"test.b"}
	if e := c.SaveLayout(x); e != nil || !f.allowed["test.a"] || f.allowed["test.b"] {
		t.Fatal(e)
	}
	c.menu.end()
	if !f.allowed["test.b"] {
		t.Fatal("exit")
	}
	y := newMenu(dir, f)
	if !slices.Equal(y.layout.ids(), []string{"test.b"}) {
		t.Fatal("layout not persisted")
	}
}

func TestSamplingNeeds(t *testing.T) {
	for _, mode := range modes {
		if wantsSensors(mode, nil) != slices.Contains([]string{"gpu", "temperature", "battery", "network", "cpu_net"}, mode) {
			t.Fatal(mode)
		}
	}
	for _, when := range []string{"manual", "power", "battery", "cpu", "focus", "memory", "low"} {
		r := Automation{When: when}
		if wantsSensors("icon", []Automation{r}) {
			t.Fatal("disabled", when)
		}
		r.Enabled = true
		if wantsSensors("cpu", []Automation{r}) != slices.Contains([]string{"power", "battery", "low"}, when) {
			t.Fatal(when)
		}
	}
}

func TestToolStatusExcludesClips(t *testing.T) {
	c := configure(t.TempDir())
	c.tools.clips = []string{"fixture"}
	if b, err := json.Marshal(c.ToolStatus()); err != nil || bytes.Contains(b, []byte("fixture")) || bytes.Contains(b, []byte("Clips")) {
		t.Fatalf("unexpected status %s, %v", b, err)
	}
}

func TestSettingsSnapshot(t *testing.T) {
	c := configure(t.TempDir())
	path := "/Applications/Example.app"
	if err := c.Save("cpu", []string{path}); err != nil {
		t.Fatal(err)
	}
	c.Settings().Pins[0] = "changed"
	if c.Settings().Pins[0] != path {
		t.Fatal("shared settings backing array")
	}
}
