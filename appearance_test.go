package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func TestAppearancePersistence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(`{"Mode":"cpu","Pins":["/Applications/Example.app"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	c := configure(dir)
	legacy := c.Settings()
	if legacy.Appearance != defaultAppearance || legacy.Mode != "cpu" || len(legacy.Pins) != 1 {
		t.Fatal(legacy)
	}
	c.sceneMode = "gpu"
	clear := Appearance{"clear", 100}
	if err := c.SetAppearance(clear); err != nil {
		t.Fatal(err)
	}
	reloaded := configure(dir).Settings()
	if reloaded.Appearance != clear || reloaded.Mode != "cpu" || !slices.Equal(reloaded.Pins, legacy.Pins) || c.Settings().Mode != "gpu" {
		t.Fatalf("appearance affected menu or scene: %+v", reloaded)
	}
	if err := c.Save("icon", nil); err != nil {
		t.Fatal(err)
	}
	if configure(dir).Settings().Appearance != clear {
		t.Fatal("menu preference reset the material")
	}
	for _, bad := range []Appearance{{"invalid", 0}, {"glass", -1}, {"clear", 101}} {
		if c.SetAppearance(bad) == nil || c.Settings().Appearance != clear {
			t.Fatal("invalid settings accepted", bad)
		}
	}
	c.file = dir
	if c.SetAppearance(defaultAppearance) == nil || c.Settings().Appearance != clear {
		t.Fatal("failed write changed the appearance")
	}
}

func TestWindowMaterial(t *testing.T) {
	for name, want := range map[string]mygo.Vibrancy{"solid": mygo.VibrancyNone, "glass": mygo.VibrancyGlass, "clear": mygo.VibrancyGlassClear} {
		a := Appearance{name, 0}
		if !a.valid() || a.vibrancy() != want || !strings.Contains(surface("menu", a, true), `data-start="menu" data-native data-material="`+name+`" data-transparency="0" data-reduced="true"`) {
			t.Fatal("wrong initial material", a)
		}
	}
}
