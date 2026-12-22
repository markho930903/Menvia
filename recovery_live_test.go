package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/markho930903/Menvia/internal/mac"
)

// The test binary stands in for the bundled helper, using the same entry
// point but a temporary directory, never the user's real recovery journal.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--restore-on-eof" {
		if dir := os.Getenv("MENVIA_TEST_JOURNAL"); dir != "" && os.Getenv("MENVIA_TEST_PROBE") == "yes" {
			restoreOnEOF(dir)
		}
		return
	}
	os.Exit(m.Run())
}
func TestLiveGuardian(t *testing.T) {
	if os.Getenv("MENVIA_TEST_PROBE") != "yes" {
		t.Skip("temporary menu probe required")
	}
	const id = "local.menvia.probe"
	dir := t.TempDir()
	t.Setenv("MENVIA_TEST_JOURNAL", dir)
	m := newMenu(dir, systemMenu{})
	m.layout.Groups[0].IDs = []string{id}
	expect := func(hidden bool) {
		for range 18 {
			b, e := exec.Command(os.Getenv("MENVIA_AX_PROBE")).Output()
			if e != nil {
				t.Fatal(e)
			}
			state := strings.TrimSpace(string(b))
			if (hidden && state == "hidden") || (!hidden && (state == "pressed" || state == "visible")) {
				return
			}
			time.Sleep(180 * time.Millisecond)
		}
		t.Fatalf("expected hidden %v", hidden)
	}
	expect(false)
	defer func() {
		if m.guard != nil {
			m.guard.Close()
		}
		state, e := mac.ReadMenu()
		if e != nil {
			t.Fatal(e)
		}
		for _, a := range state.Apps {
			if a.ID == id && !a.Allowed {
				if e := mac.SetMenu(map[string]bool{id: true}); e != nil {
					t.Error(e)
				}
			}
		}
	}()
	// Exercise only the disposable probe, including its startup group and
	// the same reveal action used by the dashboard and the native panel.
	m.layout.StartupGroups = []string{m.layout.Groups[0].Name}
	if e := m.startSession(); e != nil {
		t.Fatal(e)
	}
	expect(true)
	if e := m.run("restore", ""); e != nil {
		t.Fatal(e)
	}
	expect(false)
	if e := m.run("preview", id); e != nil {
		t.Fatal(e)
	}
	expect(true)
	if e := m.open(id); e != nil {
		t.Fatal(e)
	}
	expect(false)
	if e := m.run("restore", ""); e != nil {
		t.Fatal(e)
	}
	t.Log("startup, restore, preview and original menu passed")
	if e := m.run("fold", ""); e != nil {
		t.Fatal(e)
	}
	expect(true)
	if m.guard == nil {
		t.Fatal("no guard")
	}
	if _, e := os.Stat(m.journal()); e != nil {
		t.Fatal(e)
	}
	// Lose the parent endpoint with no graceful restore, just as in a crash.
	if e := m.guard.Close(); e != nil {
		t.Fatal(e)
	}
	m.guard = nil
	expect(false)
	for range 20 {
		if _, e := os.Stat(m.journal()); os.IsNotExist(e) {
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatal("journal remained after helper recovery")
}
