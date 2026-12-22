package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sceneName(state *RulesState, i int) string {
	if name := state.Rules[i].Name; name != "" {
		return name
	}
	return tr("手动场景") + " " + fmt.Sprint(i+1)
}

func (p *panelView) manualScenes() {
	ui.Dynamic(func() {
		state := p.scenes.Get()
		var manual []int
		for i, rule := range state.Rules {
			if rule.When == "manual" && !rule.Pinned && i+1 != state.Active {
				manual = append(manual, i)
			}
		}
		if len(manual) == 0 {
			return
		}
		ui.Column().Style(s.Gap(3)).Children(func() {
			sectionTitle(glyphScenes, tr("手动场景"), len(manual), nil)
			ui.Box().Style(panelGrid).Children(func() {
				for _, i := range manual {
					p.sceneButton(state, i, glyphPlay)
				}
			})
		})
	})
}

func (p *panelView) sceneButton(state *RulesState, i int, glyph *ui.SVG) {
	panelButton(sceneName(state, i), glyph, s.Of(panelTile, s.Justify(s.Start))).
		TooltipTruncated().Disabled(p.busy.Get).OnClick(func() {
		if tier := p.tier.Peek(); tier == "free" || tier == "expired" {
			p.navigate("license")
			return
		}
		p.perform(func() error {
			if state.Active > 0 {
				return p.control.SwitchRule(i)
			}
			return p.control.RunRule(i)
		})
	})
}

func (p *panelView) pinnedScene() {
	ui.Dynamic(func() {
		state := p.scenes.Get()
		for i, r := range state.Rules {
			if r.Pinned && r.When == "manual" && i+1 != state.Active {
				p.sceneButton(state, i, glyphPin)
				return
			}
		}
	})
}

// Keep the two contextual actions within reach even when a long list of
// apps or scene shortcuts is scrolled.
func (p *panelView) activeTools() {
	ctx := ui.Current()
	ui.Dynamic(func() {
		state := p.scenes.Get()
		active := state.Active > 0 && state.Active <= len(state.Rules)
		color := p.color.Get()
		hasColor := strings.HasPrefix(color, "#")
		if !active && !hasColor {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(28), s.Margin(5, 0, 0, 0)).Children(func() {
			if active {
				panelIcon(glyphScenes, 15).Style(s.TextColor(pAccent))
				ui.Text(sceneName(state, state.Active-1)).Style(s.FontSize(12), s.FontWeight(s.Medium),
					s.MinWidth(0), s.Grow(1), s.SingleLine(true)).TooltipTruncated()
				ui.Button(tr("结束场景")).Style(panelQuiet, s.Background(pAccentSoft),
					s.TextColor(pAccentInk)).Disabled(p.busy.Get).OnClick(func() { p.perform(p.control.StopScene) })
			}
			if hasColor {
				ui.Button("").Label(color).Tooltip(tr("复制色值")).Style(panelSecondary).OnClick(func() {
					if err := p.control.CopyText(color); err != nil {
						ctx.Toast(tr(err.Error()))
						return
					}
					ctx.Toast(tr("颜色已复制"))
				}).Children(func() {
					if col, err := s.ParseHex(color); err == nil {
						ui.Box().Style(s.Width(12), s.Height(12), s.Radius(4), s.Background(col),
							s.BorderWidth(1), s.BorderColor(pBorder))
					}
					ui.Text(color).Style(s.FontFeatures("tnum"))
					panelIcon(glyphCopy, 12).Style(s.TextColor(pMuted))
				})
			}
		})
	})
}

func (p *panelView) quickTools() {
	awake := func() bool { return p.awakeLeft.Get() > 0 }
	awakeTitle := func() string {
		if sec := p.awakeLeft.Get(); sec > 0 {
			return strings.Replace(tr("{0} 分钟"), "{0}", fmt.Sprint((sec+59)/60), 1)
		}
		return tr("防休眠")
	}
	ui.Row().Role(ui.RoleToolbar).Label(tr("常用操作")).FocusGroup(ui.Horizontal).
		Style(s.Align(s.Center), s.Gap(3), s.Height(49)).Children(func() {
		tool := func(label string, icon *ui.SVG, tint s.Color, title func() string) ui.Element {
			return ui.Button("").Label(label).Style(panelQuiet, s.Direction(s.Vertical), s.Gap(4),
				s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(49), s.Padding(0, 1),
			).Children(func() {
				panelIcon(icon, 18).Style(s.TextColor(tint))
				ui.Text(title).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.SingleLine(true))
			})
		}
		divider := func() { ui.Box().Style(s.Width(1), s.Height(25), s.Background(pBorder)) }
		tool(tr("场景"), glyphScenes, s.LightDark(s.Hex("#7660a3"), s.Hex("#c7b5ff")), func() string { return tr("场景") }).
			OnClick(func() { p.navigate("auto") })
		divider()
		tool(tr("防止休眠"), glyphAwake, s.LightDark(s.Hex("#a55b2b"), s.Hex("#ffbd8b")), awakeTitle).
			Role(ui.RoleToggleButton).Checked(awake).
			Style(s.When(awake, s.Background(pAccentSoft), s.TextColor(pAccentInk))).
			Tooltip(func() string {
				if awake() {
					return awakeTitle() + " · " + tr("允许休眠")
				}
				return strings.Replace(tr("唤醒 {0} 分钟"), "{0}", "60", 1)
			}).Disabled(p.busy.Get).OnClick(func() {
			minutes := 60
			if p.awakeLeft.Peek() > 0 {
				minutes = 0
			}
			p.perform(func() error { return p.control.Awake(minutes) })
		})
		divider()
		tool(tr("取色"), glyphPick, s.LightDark(s.Hex("#187b72"), s.Hex("#70d7c3")), func() string { return tr("取色") }).
			Disabled(p.busy.Get).OnClick(p.control.PickColor)
		divider()
		tool(tr("工具箱"), glyphTools, pAccent, func() string { return tr("工具箱") }).
			OnClick(func() { p.navigate("tools") })
	})
}
