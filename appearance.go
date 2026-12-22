package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
)

type Appearance struct {
	Material     string
	Transparency int
}

var defaultAppearance = Appearance{Material: "glass", Transparency: 55}

func (a Appearance) valid() bool {
	return (a.Material == "solid" || a.Material == "glass" || a.Material == "clear") &&
		a.Transparency >= 0 && a.Transparency <= 100
}

func (a Appearance) vibrancy() mygo.Vibrancy {
	switch a.Material {
	case "glass":
		return mygo.VibrancyGlass
	case "clear":
		return mygo.VibrancyGlassClear
	default:
		return mygo.VibrancyNone
	}
}

// Keep the window and the first WebKit paint in sync, including on reopen.
func surface(start string, a Appearance, reduced bool) string {
	if !a.valid() {
		a = defaultAppearance
	}
	attrs := fmt.Sprintf(`data-start="%s" data-native data-material="%s" data-transparency="%d" data-reduced="%t" style="--transparency:%d%%"`, start, a.Material, a.Transparency, reduced, a.Transparency)
	return strings.Replace(page, `data-start="overview"`, attrs, 1)
}

// Appearance edits must never commit an active scene's temporary menu mode.
func (c *Control) SetAppearance(a Appearance) error {
	if !a.valid() {
		return errors.New("无效的外观设置")
	}
	c.mu.Lock()
	next := c.prefs
	changed := next.Appearance.Material != a.Material
	next.Appearance = a
	if c.file != "" {
		if err := writeJSON(c.file, next); err != nil {
			c.mu.Unlock()
			return err
		}
	}
	c.prefs = next
	c.mu.Unlock()
	if changed && mygo.App.IsReady() {
		mygo.RunOnMain(func() {
			if c.window != nil {
				c.window.SetVibrancy(c.Settings().Appearance.vibrancy())
			}
		})
	}
	return nil
}
