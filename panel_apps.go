package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func panelGroupName(name string) string {
	if name == "收纳" {
		return tr("收纳")
	}
	return name
}

func (p *panelView) menuAction(action, group string) {
	p.perform(func() error { return p.control.MenuAction(action, group) })
}

func (p *panelView) restore() { p.menuAction("restore", "") }

func (p *panelView) statusText() string {
	if n := p.remaining.Get(); n > 0 {
		key := tr("{0} 秒后收起")
		if p.preview.Get() {
			key = tr("{0} 秒后恢复")
		}
		return strings.Replace(key, "{0}", fmt.Sprint(n), 1)
	}
	return ""
}

func (p *panelView) switchToggle() ui.Element {
	return ui.Button("").Label(tr("收纳开关")).Role(ui.RoleSwitch).Checked(p.switchOn.Get).
		Tooltip(func() string {
			if p.switchOn.Get() {
				return tr("点击关闭收纳并恢复图标")
			}
			return tr("点击开启收纳，新增应用自动折叠")
		}).
		Disabled(p.busy.Get).
		Style(s.Width(36), s.Height(20), s.Padding(0), s.BorderWidth(0), s.Radius(10),
			s.Background(s.Transparent), s.NoShrink(true)).
		OnClick(func() { p.menuAction("switch", "") }).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			on := p.switchOn.Get()
			track := s.LightDark(s.Hex("#20363d").Alpha(0.18), s.Hex("#ffffff").Alpha(0.22))
			if on {
				track = pPrimaryBg
			}
			painter.Fill(r, track, r.H/2)
			if painter.Preferences().HighContrast {
				painter.Border(r, s.Palette.BorderStrong, 1, r.H/2)
			} else if !on {
				painter.Border(r, pBorder, 1, r.H/2)
			}
			knobX := r.X + 2
			if on {
				knobX = r.X + r.W - 18
			}
			knob := ui.Rect{X: knobX, Y: r.Y + 2, W: 16, H: 16}
			painter.Shadow(knob, 8, 0, 1, 2, 0, s.Hex("#000000").Alpha(0.18))
			painter.Fill(knob, s.Hex("#ffffff"), 8)
		})
}

func (p *panelView) summary() {
	ui.Column().Style(s.Gap(8), s.Padding(10, 13), s.Radius(14), s.Background(pAccentSoft),
		s.BorderWidth(1), s.BorderColor(pBorder), panelContrast, s.Justify(s.Center),
	).Draw(p.drawSummary).Children(func() {
		title := s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
		ui.Dynamic(func() {
			if p.loading.Get() {
				ui.Row().Style(s.Height(55), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(s.Width(14), s.Height(14))
					ui.Text(tr("正在读取…")).Style(s.FontSize(13))
				})
				return
			}
			if len(p.apps.Get()) == 0 {
				welcome := len(p.pins.Get()) == 0
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.When(welcome, s.Margin(12, 0, 0, 0))).Children(func() {
					ui.Text(tr("先选一个不常用的图标")).Style(title, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
					p.switchToggle()
				})
				ui.Dynamic(func() {
					if p.switchOn.Get() {
						ui.Text(tr("收纳已开启，添加应用后将自动折叠")).Style(s.FontSize(12), s.TextColor(pAccentInk))
					} else if welcome {
						ui.Text(tr("添加你想收纳的菜单栏图标")).Style(s.FontSize(12), s.TextColor(pMuted))
					}
				})
				ui.Row().Style(s.Gap(6), s.When(welcome, s.Margin(6, 0, 12, 0))).Children(func() {
					panelButton(tr("试收起一个图标"), glyphFolder, panelPrimary).OnClick(func() { p.navigate("menu") })
					ui.Button(tr("查看系统状态")).Style(panelSecondary).OnClick(func() { p.navigate("overview") })
				})
				return
			}
			ui.Show(func() bool { return p.remaining.Get() > 0 }, func() {
				ui.Text(p.statusText).Style(title)
			})
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				p.switchToggle()
				// The countdown ticks should only update the text, not
				// rebuild a button that the user is about to press.
				ui.Dynamic(func() {
					folded := len(p.owned.Get()) > 0
					if p.preview.Get() || (folded && p.delay.Get() == 0) {
						panelButton(tr("全部恢复"), glyphRestore, panelPrimary).Disabled(p.busy.Get).OnClick(p.restore)
						return
					}
					if folded {
						panelButton(tr("暂时展开"), glyphClock, panelPrimary).Disabled(p.busy.Get).
							Tooltip(func() string {
								return strings.Replace(tr("{0} 秒后收起"), "{0}", fmt.Sprint(p.delay.Get()), 1)
							}).
							OnClick(func() { p.menuAction("peek", "") })
					} else {
						ui.Show(func() bool { return p.remaining.Get() == 0 && p.warning.Get() == "" }, func() {
							label := func() string {
								if p.switchOn.Get() {
									return tr("收纳已开启")
								}
								return tr("图标已展开")
							}
							ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
						})
						panelButton(tr("全部折叠"), glyphFold, panelPrimary).Disabled(p.busy.Get).
							OnClick(func() { p.menuAction("fold", "") })
					}
					ui.Show(func() bool { return folded || p.needsRestore.Get() || p.remaining.Get() > 0 || p.warning.Get() != "" }, func() {
						panelButton(tr("全部恢复"), glyphRestore, panelSecondary).Disabled(p.busy.Get).OnClick(p.restore)
					})
				})
			})
		})
	})
	ui.Show(func() bool { return p.warning.Get() != "" }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(5, 9), s.Radius(9),
			s.Background(s.LightDark(s.Hex("#fff1db"), s.Hex("#473829"))),
			s.TextColor(s.LightDark(s.Hex("#804116"), s.Hex("#ffd3a1"))),
		).Children(func() {
			panelIcon(glyphWarning, 15)
			warning := func() string { return tr(p.warning.Get()) }
			ui.Text(warning).Role(ui.RoleAlert).Tooltip(warning).Style(s.FontSize(12), s.MaxLines(2), s.MinWidth(0), s.Grow(1))
			ui.Show(func() bool { return len(p.apps.Get()) == 0 }, func() {
				ui.Button(tr("全部恢复")).Style(panelSecondary).Disabled(p.busy.Get).OnClick(p.restore)
			})
		})
	})
}

// Groups, pins and manual scenes scroll together. Keep the summary and
// the tools outside this viewport, including when the list grows.
func (p *panelView) appBrowser() {
	scroll := ui.ScrollView().Label(tr("收纳图标与快捷入口")).Busy(p.loading.Get).Style(
		s.Grow(1), s.MinHeight(0), s.Padding(6, 16), s.Gap(8),
		s.When(p.loading.Get, s.Height(panelHeight)),
	).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 10, ThumbWidth: 4}).ScrollbarInsets(s.Pad(3, 2))
	panelScrollEdges(scroll)
	scroll.Children(func() {
		p.pinnedScene()
		ui.Dynamic(func() {
			// Layout groups have nonempty names. Only pins have no group.
			for items := slices.Concat(p.apps.Get(), p.pins.Get()); len(items) > 0; {
				n := 1
				for n < len(items) && items[n].group == items[0].group {
					n++
				}
				p.appGroup(items[:n])
				items = items[n:]
			}
		})
		p.manualScenes()
	})
}

func (p *panelView) appGroup(group []panelItem) {
	grid, button := collectedGrid, p.appButton
	if group[0].path != "" {
		grid, button = panelGrid, p.pinButton
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		p.groupHeader(group)
		ui.Box().Style(grid).Children(func() {
			for _, item := range group {
				button(item)
			}
		})
	})
}

func (p *panelView) pinButton(item panelItem) {
	ui.Button("").Label(item.name).Tooltip(item.name + " · " + tr("打开应用")).Style(panelTile).
		Disabled(p.busy.Get).OnClick(func() { p.showApp(item) }).Children(func() {
		panelAppIcon(item.name, item.image)
		ui.Text(item.name).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
		panelIcon(glyphOpen, 12).Style(s.TextColor(pMuted))
	})
}

func panelScrollEdges(scroll ui.Element) {
	state := ui.NewScrollState()
	scroll.TrackScroll(state)
	ctx := ui.Current()
	ui.Watch(func() [2]bool {
		if ctx.Preferences().HighContrast {
			return [2]bool{}
		}
		return [2]bool{state.Y() > 1, state.MaxY()-state.Y() > 1}
	}, func(more, _ [2]bool) {
		if !more[0] && !more[1] {
			scroll.Mask()
			return
		}
		ink := s.Hex("#000000")
		top, bottom := ink, ink
		if more[0] {
			top = s.Transparent
		}
		if more[1] {
			bottom = s.Transparent
		}
		scroll.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: top, At: 0}, {Color: ink, At: .065}, {Color: ink, At: .935}, {Color: bottom, At: 1},
		}}})
	})
}

var (
	collectedGrid = s.Of(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(4))
	panelGrid     = s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(4))
)

func sectionTitle(icon *ui.SVG, title string, count int, action func()) {
	ui.Row().Style(s.Align(s.Center), s.Height(23), s.Gap(5), s.Padding(0, 2), s.TextColor(pMuted)).Children(func() {
		panelIcon(icon, 13)
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		ui.Text(fmt.Sprint(count)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.FontWeight(s.Medium),
			s.Padding(1, 5), s.Radius(6), s.Background(pPill))
		ui.Spacer()
		if action != nil {
			action()
		}
	})
}

func (p *panelView) groupHeader(group []panelItem) {
	if group[0].path != "" {
		sectionTitle(glyphPin, tr("固定应用"), len(group), func() {
			ui.Button(tr("管理")).Style(panelQuiet, s.FontSize(11.5), s.Height(23), s.Padding(0, 5), s.TextColor(pAccentInk)).
				OnClick(func() { p.navigate("apps") })
		})
		return
	}
	name := group[0].group
	sectionTitle(glyphFolder, panelGroupName(name), len(group), func() {
		ui.Button(func() string {
			folded := p.owned.Get()
			for _, item := range group {
				if !slices.Contains(folded, item.id) {
					return tr("折叠分组")
				}
			}
			return tr("展开分组")
		}).Style(panelQuiet, s.FontSize(11.5), s.Height(23), s.TextColor(pAccentInk), s.Padding(0, 5)).
			// A group toggle cancels the automatic restore of a trial hide.
			Disabled(func() bool { return p.busy.Get() || p.preview.Get() }).
			OnClick(func() { p.menuAction("group", name) })
	})
}

func panelAppIcon(name string, image *ui.Bitmap) {
	if image != nil {
		ui.Image(image).Style(s.Width(23), s.Height(23), s.NoShrink(true))
		return
	}
	r, _ := utf8.DecodeRuneInString(name)
	ui.Box().Style(s.Width(21), s.Height(21), s.Margin(0, 1), s.Radius(6), s.Background(pAccentSoft),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(strings.ToUpper(string(r))).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pAccentInk))
	})
}

var panelTile = s.Of(panelQuiet, s.MinWidth(0), s.Height(34), s.Padding(0, 7), s.Gap(7), s.Radius(9), s.BorderWidth(1), s.BorderColor(pTileEdge), panelContrast,
	s.FontSize(12.5), s.Background(pSurface), s.Hover(s.Background(pAccentSoft)), s.Pressed(s.Background(pPillHover)))

func (p *panelView) uncollect(item panelItem) {
	ctx := ui.Current()
	p.performThen(func() error {
		return p.control.menu.uncollect(item.id)
	}, func() {
		// Update the group and its count immediately.
		p.apps.Set(slices.DeleteFunc(slices.Clone(p.apps.Peek()), func(app panelItem) bool {
			return app.id == item.id
		}))
		ctx.Toast(strings.Replace(tr("已取消收纳「{0}」"), "{0}", item.name, 1))
	})
}

func (p *panelView) appButton(item panelItem) {
	menu := func(m *ui.Menu) {
		busy := p.busy.Peek()
		m.Item(tr("展开并打开原菜单")).Disabled(busy).OnClick(func() { p.openMenu(item) })
		m.Item(tr("打开应用")).Disabled(busy).OnClick(func() { p.showApp(item) })
		if slices.Contains(p.visible.Peek(), item.id) {
			if slices.Contains(p.repairable.Peek(), item.id) {
				m.Item(tr("临时修复并折叠")).Subtitle(tr("补充失效的菜单栏关联，恢复时撤销。")).Disabled(busy).OnClick(func() { p.menuAction("repair", item.id) })
			}
			m.Item(tr("重试折叠")).Disabled(busy).OnClick(func() { p.menuAction("retry", item.id) })
		}
		m.Separator()
		m.Item(tr("取消收纳")).Subtitle(tr("移出分组并恢复菜单栏图标")).Disabled(busy).OnClick(func() { p.uncollect(item) })
	}
	ui.Box().Style(s.MinWidth(0), s.NoShrink(true)).PopoverMenu(menu).Children(func() {
		p.appTarget(item)
		label := item.name + " · " + tr("更多操作")
		ui.Button("").Label(label).Tooltip(label).Disabled(p.busy.Get).Style(
			panelQuiet, s.Position(s.Absolute), s.Top(1), s.Right(2), s.Width(26), s.Height(24),
			s.Radius(7), s.Padding(0), s.TextColor(pMuted),
			s.Hover(s.Background(pPillHover), s.TextColor(pAccentInk)),
		).PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
			Children(func() { panelIcon(glyphMore, 15) })
	})
}

func (p *panelView) appTarget(item panelItem) {
	managed := func() bool { return slices.Contains(p.owned.Get(), item.id) }
	visible := func() bool { return slices.Contains(p.visible.Get(), item.id) }
	state := func() string {
		switch {
		case item.stopped:
			return tr("未运行")
		case visible():
			return tr("仍可见")
		case slices.Contains(p.folded.Get(), item.id):
			return tr("已折叠")
		case !managed():
			return tr("已展开")
		case p.checking.Get():
			return tr("正在核对图标")
		default:
			return tr("未验证")
		}
	}
	// Reserve the upper corners for status and the independent menu
	// button. The full lower line is available for the application name.
	ui.Button("").Label(item.name).Tooltip(func() string {
		action := tr("显示并激活应用")
		if p.menuFirst.Get() && !item.stopped {
			action = tr("展开并打开原菜单")
		}
		return item.name + " · " + state() + "\n" + action
	}).Style(panelTile, s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Height(49), s.Padding(2, 5), s.Gap(2), s.FontSize(11.5), s.FontWeight(s.Medium),
	).Disabled(p.busy.Get).OnClick(func() {
		if p.menuFirst.Peek() && !item.stopped {
			p.openMenu(item)
		} else {
			p.showApp(item)
		}
	}).Children(func() {
		panelAppIcon(item.name, item.image)
		ui.Text(item.name).Style(s.SingleLine(true), s.MinWidth(0), s.Width(s.Fill), s.TextAlign(s.Center))
		corner := s.Of(s.Position(s.Absolute), s.Top(7), s.Left(8))
		ui.Show(visible, func() {
			panelIcon(glyphWarning, 14).Style(corner, s.TextColor(s.LightDark(s.Hex("#9c4f08"), s.Hex("#ffd3a1"))))
		})
		ui.Show(func() bool { return !item.stopped && len(p.owned.Get()) > 0 && !managed() }, func() {
			panelIcon(glyphVisible, 13).Style(corner, s.TextColor(pAccent))
		})
		if item.stopped {
			ui.Show(func() bool { return !visible() }, func() {
				panelIcon(glyphOpen, 13).Style(corner, s.TextColor(pMuted))
			})
		}
	})
}
