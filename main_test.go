package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUsage(t *testing.T) {
	if v := usage([4]uint32{0, 0, 100, 0}, [4]uint32{10, 15, 175, 0}); v != 25 {
		t.Fatal(v)
	}
	if v := usage([4]uint32{0xfffffffe, 0, 0, 0}, [4]uint32{1, 0, 3, 0}); v != 50 {
		t.Fatal(v)
	}
}
func TestMetrics(t *testing.T) {
	m := newMeter()
	s := m.read()
	for deadline := time.Now().Add(4 * time.Second); s.CPU < 0 && time.Now().Before(deadline); {
		time.Sleep(400 * time.Millisecond)
		s = m.read()
	}
	t.Logf("%+v", s)
	if s.CPU < 0 || s.CPU > 100 || s.RAM <= 0 || s.Used <= 0 || s.Used > s.RAM*1.05 || s.Disk <= 0 || s.Free > s.Disk {
		t.Fatal(s)
	}
}
func TestPrefs(t *testing.T) {
	c := &Control{file: filepath.Join(t.TempDir(), "prefs.json")}
	if c.Save("icon", []string{"/tmp/test.app"}) == nil || c.Save("none", nil) == nil || c.Save("icon", []string{"/Applications/../Test.app"}) == nil {
		t.Fatal("bad settings accepted")
	}
	if err := c.Save("cpu", []string{"/Applications/Example.app"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(c.file)
	var p Preferences
	if err != nil || json.Unmarshal(data, &p) != nil || p.Mode != "cpu" || len(p.Pins) != 1 {
		t.Fatal("settings did not roundtrip")
	}
}

func TestCachedCPUReadings(t *testing.T) {
	ticks := [4]uint32{10, 10, 80, 0}
	m := meter{cpu: -1, ticks: func(_ uint32, _ int32, out *[4]uint32, _ *uint32) int32 { *out = ticks; return 0 }}
	now := time.Now()
	m.sampleCPU(now)
	if m.cpu != -1 {
		t.Fatal("first sample needs a baseline")
	}
	ticks = [4]uint32{25, 20, 155, 0}
	m.sampleCPU(now.Add(time.Second))
	m.sampleCPU(now.Add(2 * time.Second))
	if m.cpu != 25 || !m.at.Equal(now.Add(time.Second)) {
		t.Fatal("cached counters replaced valid reading", m.cpu)
	}
	m.sampleCPU(now.Add(6 * time.Second))
	if m.cpu != -1 {
		t.Fatal("stale CPU value")
	}
	ticks[0] += 100
	m.sampleCPU(now.Add(20 * time.Second))
	if m.cpu != -1 {
		t.Fatal("used pre-sleep baseline")
	}
	ticks[0] += 100
	m.sampleCPU(now.Add(21 * time.Second))
	if m.cpu != 100 {
		t.Fatal("missing new sample")
	}
}

func TestMeterReadCache(t *testing.T) {
	vmCalls := 0
	m := meter{
		cpu: -1,
		ticks: func(_ uint32, _ int32, out *[4]uint32, _ *uint32) int32 {
			*out = [4]uint32{1, 2, 3, 4}
			return 0
		},
		vm: func(_ uint32, _ int32, _ *vmInfo, _ *uint32) int32 {
			vmCalls++
			return 0
		},
	}
	first := m.read()
	second := m.read()
	if vmCalls != 1 || first != second {
		t.Fatalf("meter read was not reused: calls=%d first=%+v second=%+v", vmCalls, first, second)
	}
}

func TestBackgroundWakeAndExit(t *testing.T) {
	c := configure(t.TempDir())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.background()
	}()
	// Ensure notifyWake never blocks even when buffered channel is saturated.
	c.notifyWake()
	c.notifyWake()
	c.notifyWake()
	if err := c.Save("icon", nil); err != nil {
		t.Fatal(err)
	}
	close(c.done)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("background loop did not exit promptly")
	}
}

func TestTraySwitchIconsValid(t *testing.T) {
	for name, src := range map[string][]byte{"on": trayOnSVG, "off": trayOffSVG} {
		doc := ui.MustParseSVG(src)
		if u := doc.Unsupported(); len(u) != 0 {
			t.Fatalf("tray %s SVG has unsupported features: %v", name, u)
		}
	}
	onPNG := trayIcon(true)
	offPNG := trayIcon(false)
	if bytes.Equal(onPNG, offPNG) {
		t.Fatal("tray on and off icons must differ")
	}
	for name, raw := range map[string][]byte{"on": onPNG, "off": offPNG} {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("tray %s PNG decode failed: %v", name, err)
		}
		if img.Bounds().Dx() != 56 || img.Bounds().Dy() != 36 {
			t.Fatalf("tray %s PNG size = %dx%d, want 56x36", name, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
	tips := []string{
		trayToolTip(false, 0, 0, false),
		trayToolTip(true, 0, 0, false),
		trayToolTip(true, 3, 0, false),
		trayToolTip(true, 2, 10, false),
		trayToolTip(true, 1, 15, true),
	}
	seen := map[string]bool{}
	for _, tip := range tips {
		if tip == "" || seen[tip] {
			t.Fatalf("invalid or duplicate tooltip: %q in %v", tip, tips)
		}
		seen[tip] = true
	}
}

func TestVersionConsistency(t *testing.T) {
	plist, err := os.ReadFile("Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	wantTag := "<key>CFBundleShortVersionString</key><string>" + appVersion + "</string>"
	if !strings.Contains(string(plist), wantTag) {
		t.Fatalf("Info.plist does not match appVersion %s", appVersion)
	}
	pkgBytes, err := os.ReadFile("frontend/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(pkgBytes, &pkg); err != nil || pkg.Version != appVersion {
		t.Fatalf("frontend/package.json version = %q, want %q (err=%v)", pkg.Version, appVersion, err)
	}
	c := configure(t.TempDir())
	diag := c.Diagnostics()
	if !strings.Contains(diag, "Menvia "+appVersion+" ") || !strings.Contains(diag, "SwitchOn: false") {
		t.Fatalf("unexpected diagnostics: %s", diag)
	}
}
