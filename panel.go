package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
	"github.com/markho930903/Menvia/internal/mac"
)

const panelWidth, panelHeight, panelMinHeight = 400, 568, 420

var (
	pCanvas       = s.LightDark(s.Hex("#f1f3f2"), s.Hex("#171c27"))
	pInk          = s.LightDark(s.Hex("#1b2b32"), s.Hex("#f0f3fb"))
	pMuted        = s.LightDark(s.Hex("#54656c"), s.Hex("#b2bdcf"))
	pSurface      = s.LightDark(s.Hex("#ffffff").Alpha(0.78), s.Hex("#232834").Alpha(0.84))
	pSurfaceHover = s.LightDark(s.Hex("#ffffff"), s.Hex("#303747"))
	pPill         = s.LightDark(s.Hex("#20363d").Alpha(0.055), s.Hex("#ffffff").Alpha(0.08))
	pPillHover    = s.LightDark(s.Hex("#20363d").Alpha(0.10), s.Hex("#ffffff").Alpha(0.14))
	pBorder       = s.LightDark(s.Hex("#20363d").Alpha(0.09), s.Hex("#ffffff").Alpha(0.09))
	pTileEdge     = s.LightDark(s.Hex("#20363d").Alpha(.085), s.Hex("#ffffff").Alpha(.065))
	pAccent       = s.LightDark(s.Hex("#24647b"), s.Hex("#83acff"))
	pAccentSoft   = s.LightDark(s.Hex("#e3eef0"), s.Hex("#283e65"))
	pAccentInk    = s.LightDark(s.Hex("#235667"), s.Hex("#9ebeff"))
	pPrimaryBg    = s.LightDark(s.Hex("#1e3841"), s.Hex("#275fdc"))
	pPrimaryHover = s.LightDark(s.Hex("#2e505b"), s.Hex("#1b50c8"))
	pPrimaryText  = s.Hex("#ffffff")
	pChartBg      = s.LightDark(s.Hex("#e4f0ef"), s.Hex("#273958"))
	pChartHover   = s.LightDark(s.Hex("#d6eae8"), s.Hex("#30456b"))
	pChartPressed = s.LightDark(s.Hex("#cae1df"), s.Hex("#1e324d"))
	pChartLine    = s.LightDark(s.Hex("#19796f"), s.Hex("#90baff"))
	pChartLabel   = s.LightDark(s.Hex("#38635f"), s.Hex("#c6d6f0"))
	pChartText    = s.LightDark(s.Hex("#173d3b"), pInk)
)

// The native popover never loads the dashboard's WebView. Reuse the same
// artwork at 2x panel resolution, only for the light status banner.
//
//go:embed frontend/src/alpine.webp
var panelBackdrop []byte

var panelPhoto = sync.OnceValues(func() (*ui.Bitmap, error) {
	return ui.DecodeBitmapScaled(panelBackdrop, panelWidth*2)
})

func drawWelcome(p *ui.Painter, r ui.Rect) {
	if p.Theme().Dark || p.Preferences().HighContrast || p.Preferences().ReduceTransparency {
		return
	}
	img, err := panelPhoto()
	if err != nil {
		return
	}
	p.Clip(r, 14, func() {
		// Keep the peak above the controls in the shallow, configured banner.
		photo := r
		if height := r.W / 3; height > r.H {
			photo.Y -= (height - r.H) * .12
			photo.H = height
		}
		p.Image(img, photo, ui.Cover)
		p.FillGradient(r, ui.LinearGradient{
			From: s.Hex("#fff8ee").Alpha(.97), To: s.Hex("#fff8ee").Alpha(0),
			Start: .33, End: .83, Angle: 90,
		}, 14)
	})
}

// Use the dashboard's layered hills in dark mode. The left edge stays
// quiet behind the status text, including in languages with long labels.
var panelNight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 80">
  <defs>
    <linearGradient id="sky" x2="0" y2="1">
      <stop stop-color="#273a62"/><stop offset=".74" stop-color="#7495c8"/><stop offset="1" stop-color="#e0bbc0"/>
    </linearGradient>
    <linearGradient id="hill" x2=".5" y2="1">
      <stop stop-color="#659ad4"/><stop offset="1" stop-color="#2a487b"/>
    </linearGradient>
  </defs>
  <path fill="url(#sky)" d="M0 0H220V80H0Z"/>
  <circle cx="151" cy="26" r="10" fill="#dceaff" opacity=".12"/>
  <circle cx="151" cy="26" r="7.5" fill="#f3f3df"/>
  <g fill="#e3f2ff" opacity=".8">
    <circle cx="89" cy="17" r=".9"/><circle cx="120" cy="27" r=".7"/>
    <circle cx="176" cy="12" r=".8"/><circle cx="202" cy="23" r="1"/>
  </g>
  <path fill="#7892c1" d="M0 52C42 52 71 25 104 39S168 60 220 27V80H0Z"/>
  <path fill="url(#hill)" d="M0 44C68 49 85 77 141 52S192 31 220 38V80H0Z"/>
  <path fill="#263f72" d="M0 51C63 29 110 58 135 65S186 53 220 46V80H0Z"/>
  <path fill="#192d51" d="M40 80C98 62 119 75 154 71S200 54 220 56V80Z"/>
</svg>`))

func (p *panelView) drawSummary(painter *ui.Painter, r ui.Rect) {
	if !painter.Theme().Dark || len(p.apps.Get()) == 0 {
		drawWelcome(painter, r)
		return
	}
	if painter.Preferences().HighContrast || painter.Preferences().ReduceTransparency {
		return
	}
	painter.Clip(r, 14, func() {
		art := r
		art.W = r.H * 220 / 80
		art.X += r.W - art.W
		painter.Image(panelNight, art, ui.Contain)
		painter.FillGradient(r, ui.LinearGradient{
			From: pAccentSoft, To: pAccentSoft.Alpha(0), Angle: 90, Start: .5, End: .8,
		}, 0)
	})
}

var (
	panelIconMu    sync.Mutex
	panelIconCache = map[string]*ui.Bitmap{}
)

// Collected apps use their registered bundle ID. Pins use the selected path.
type panelItem struct {
	id, path    string
	name, group string
	image       *ui.Bitmap
	stopped     bool
}

type panelView struct {
	control                            *Control
	navigate                           func(string)
	openMenu                           func(panelItem)
	showApp                            func(panelItem)
	sample                             *ui.Signal[*Snapshot]
	apps, pins                         *ui.Signal[[]panelItem]
	busy, loading                      *ui.Signal[bool]
	delay                              *ui.Signal[int]
	warning                            *ui.Signal[string]
	owned, folded, visible, repairable *ui.Signal[[]string]
	checking                           *ui.Signal[bool]
	remaining                          *ui.Signal[int]
	preview                            *ui.Signal[bool]
	switchOn                           *ui.Signal[bool]
	menuFirst                          *ui.Signal[bool]
	needsRestore                       *ui.Signal[bool]
	scenes                             *ui.Signal[*RulesState]
	awakeLeft                          *ui.Signal[int]
	color                              *ui.Signal[string]
	tier                               *ui.Signal[string]
	cleanReminder                      *ui.Signal[*CleanReminder]
}

func (c *Control) newPanel(tray *mygo.Tray, hidden bool) *mygo.Window {
	return mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: tray, Placement: mygo.PlacementBottom, Focusable: true, Shadow: true, Popover: true, Hidden: hidden,
		Width: panelWidth, Height: panelHeight, FitContent: true,
		MinWidth: panelWidth, MaxWidth: panelWidth, MinHeight: panelMinHeight, MaxHeight: panelHeight,
		Content: ui.View(func() {
			p := newPanelView(c)
			p.render()
			p.listen()
		}),
	})
}

func newPanelView(c *Control) *panelView {
	p := &panelView{
		control: c, navigate: c.Dashboard,
		sample: ui.NewSignal(&Snapshot{Stats: sample{CPU: -1}}),
		apps:   ui.NewSignalFunc([]panelItem{}, slices.Equal[[]panelItem]),
		pins:   ui.NewSignalFunc([]panelItem{}, slices.Equal[[]panelItem]),
		busy:   ui.NewSignal(false), loading: ui.NewSignal(true), delay: ui.NewSignal(15),
		warning:    ui.NewSignal(""),
		owned:      ui.NewSignalFunc([]string{}, slices.Equal[[]string]),
		folded:     ui.NewSignalFunc([]string{}, slices.Equal[[]string]),
		visible:    ui.NewSignalFunc([]string{}, slices.Equal[[]string]),
		repairable: ui.NewSignalFunc([]string{}, slices.Equal[[]string]),
		checking:   ui.NewSignal(false), remaining: ui.NewSignal(0),
		preview: ui.NewSignal(false), switchOn: ui.NewSignal(false), menuFirst: ui.NewSignal(true), needsRestore: ui.NewSignal(false), scenes: ui.NewSignal(&RulesState{}),
		awakeLeft: ui.NewSignal(0), color: ui.NewSignal(""), tier: ui.NewSignal(c.License().Tier),
		cleanReminder: ui.NewSignal[*CleanReminder](nil),
	}
	p.showApp = func(item panelItem) {
		p.perform(func() error {
			if item.path != "" {
				return c.Open(item.path)
			}
			return c.menu.activateApp(item.id)
		})
	}
	p.openMenu = func(item panelItem) {
		p.perform(func() error { return c.OpenOriginal(item.id) })
	}
	return p
}

// Snapshot the cache before crossing the bridge. Another flyout may close
// or evict old icons while this batch is resolving. Never cache running state.
func resolvePanelItems(items []panelItem, byID bool, done <-chan struct{}) []panelItem {
	if len(items) == 0 {
		return items
	}
	panelIconMu.Lock()
	icons := maps.Clone(panelIconCache)
	panelIconMu.Unlock()
	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = item.path
		if byID {
			keys[i] = item.id
		}
	}
	for start := 0; start < len(keys); start += 32 {
		select {
		case <-done:
			return nil
		default:
		}
		end := min(start+32, len(keys))
		apps, err := mac.PanelApps(keys[start:end], byID, slices.Collect(maps.Keys(icons)))
		if err != nil || len(apps) != end-start {
			continue
		}
		for i, app := range apps {
			select {
			case <-done:
				return nil
			default:
			}
			item := &items[start+i]
			if app.Name != "" {
				item.name = app.Name
			}
			item.stopped = byID && !app.Running && app.Path != ""
			item.image = icons[app.Path]
			if item.image != nil || app.Path == "" {
				continue
			}
			data, ok := strings.CutPrefix(app.Icon, "data:image/png;base64,")
			if !ok {
				continue
			}
			raw, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				continue
			}
			image, err := ui.DecodeBitmap(raw)
			if err != nil {
				continue
			}
			item.image = image
			icons[app.Path] = image
			panelIconMu.Lock()
			if len(panelIconCache) >= 128 {
				clear(panelIconCache)
			}
			panelIconCache[app.Path] = image
			panelIconMu.Unlock()
		}
	}
	return items
}

func panelItems(layout Layout, done <-chan struct{}) []panelItem {
	var items []panelItem
	for _, group := range layout.Groups {
		for _, id := range group.IDs {
			items = append(items, panelItem{id: id, name: id, group: group.Name})
		}
	}
	return resolvePanelItems(items, true, done)
}

func panelPins(paths []string, done <-chan struct{}) []panelItem {
	items := make([]panelItem, 0, len(paths))
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		items = append(items, panelItem{path: path, name: name})
	}
	return resolvePanelItems(items, false, done)
}

// The popover owns its worker. Poll only the in-memory layout, resolving
// icons on a layout or pin change rather than reading the whole system registry.
func (p *panelView) listen() {
	ctx := ui.Current()
	done := make(chan struct{})
	ui.OnCleanup(func() { close(done) })
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var previous Layout
		var previousPins []string
		for n := 0; ; n++ {
			state := p.state()
			groupsChanged := n == 0 || !slices.EqualFunc(previous.Groups, state.menu.Layout.Groups, func(a, b Group) bool {
				return a.Name == b.Name && slices.Equal(a.IDs, b.IDs)
			})
			refreshItems := groupsChanged || (n%3 == 0 && len(state.menu.Layout.ids()) > 0)
			var items, pins []panelItem
			if refreshItems {
				items = panelItems(state.menu.Layout, done)
				if groupsChanged {
					previous = state.menu.Layout
				}
			}
			paths := p.control.Settings().Pins
			pinsChanged := !slices.Equal(previousPins, paths)
			if pinsChanged {
				pins = panelPins(paths, done)
				previousPins = paths
			}
			select {
			case <-done:
				return
			default:
			}
			// Publish one consistent list before the flyout fits itself to
			// the rows. A slow system sample should not hold up the controls.
			ctx.Post(func() {
				p.update(state)
				if refreshItems {
					p.apps.Set(items)
				}
				if pinsChanged {
					p.pins.Set(pins)
				}
				p.loading.Set(false)
			})
			if n%2 == 0 {
				v := p.control.QuickSnapshot()
				ctx.Post(func() { p.sample.Set(&v) })
			}
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
}

type panelState struct {
	menu     MenuStatus
	rules    RulesState
	tools    ToolStatus
	tier     string
	reminder *CleanReminder
}

func sameCleanReminder(a, b *CleanReminder) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (p *panelView) state() panelState {
	m := p.control.menu
	m.mu.Lock()
	v := m.status(mac.Registry{})
	m.mu.Unlock()
	var rem *CleanReminder
	if p.control.clean != nil {
		rem = p.control.clean.pendingReminder()
	}
	return panelState{
		menu:     v,
		rules:    p.control.Automations(),
		tools:    p.control.ToolStatus(),
		tier:     p.control.License().Tier,
		reminder: rem,
	}
}

func (p *panelView) update(st panelState) {
	p.owned.Set(st.menu.Managed)
	p.folded.Set(st.menu.Folded)
	p.visible.Set(st.menu.StillVisible)
	p.repairable.Set(st.menu.Repairable)
	p.checking.Set(st.menu.Checking)
	p.remaining.Set(st.menu.Remaining)
	p.delay.Set(st.menu.Layout.Delay)
	p.preview.Set(st.menu.Preview != "")
	p.switchOn.Set(st.menu.SwitchOn)
	p.menuFirst.Set(st.menu.Layout.Click != "app")
	p.needsRestore.Set(st.menu.NeedsRestore)
	warning := st.menu.Warning
	if warning == "" {
		warning = st.rules.Error
	}
	if warning == "" && len(st.menu.StillVisible) > 0 {
		warning = "部分图标仍可见，请在对应应用的更多操作中重试。"
	}
	p.warning.Set(warning)
	old := p.scenes.Peek()
	if old.Active != st.rules.Active || !slices.Equal(old.Rules, st.rules.Rules) {
		p.scenes.Set(&st.rules)
	}
	awakeLeft := 0
	if st.tools.AwakeUntil > 0 {
		if rem := int(time.Until(time.Unix(st.tools.AwakeUntil, 0)).Seconds()); rem > 0 {
			awakeLeft = rem
		}
	}
	p.awakeLeft.Set(awakeLeft)
	p.color.Set(st.tools.Color)
	p.tier.Set(st.tier)
	if !sameCleanReminder(p.cleanReminder.Peek(), st.reminder) {
		p.cleanReminder.Set(st.reminder)
	}
}

func (p *panelView) perform(action func() error) {
	p.performThen(action, nil)
}

func (p *panelView) performThen(action func() error, success func()) {
	if p.busy.Peek() {
		return
	}
	p.busy.Set(true)
	ctx := ui.Current()
	go func() {
		err := action()
		state := p.state()
		ctx.Post(func() {
			p.busy.Set(false)
			p.update(state)
			if err != nil {
				ctx.Toast(tr(err.Error()))
			} else if success != nil {
				success()
			}
		})
	}()
}

// Shared sizing and feedback keep the different kinds of native buttons
// consistent, including the pressed state supplied by the system theme.
var (
	panelContrast = s.When(func() bool { return ui.Current().Preferences().HighContrast },
		s.BorderColor(s.Palette.BorderStrong))
	panelQuiet = s.Of(
		s.Height(28), s.Padding(0, 9), s.Gap(5), s.Radius(9), s.BorderWidth(0),
		s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(pInk),
		s.Background(s.Transparent), s.Hover(s.Background(pPill)), s.Pressed(s.Background(pPillHover)),
	)
	panelPrimary = s.Of(panelQuiet, s.Background(pPrimaryBg), s.TextColor(pPrimaryText),
		s.Hover(s.Background(pPrimaryHover)), s.Pressed(s.Background(s.Hex("#142d39"))))
	panelSecondary = s.Of(panelQuiet, s.Background(pSurface), s.TextColor(pAccentInk),
		s.BorderWidth(1), s.BorderColor(pBorder), panelContrast, s.Hover(s.Background(pSurfaceHover)),
		s.Pressed(s.Background(pAccentSoft)))
)

func panelIcon(glyph *ui.SVG, size float32) ui.Element {
	return ui.Icon(glyph).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

func panelButton(label string, glyph *ui.SVG, style s.Attr) ui.Element {
	return ui.Button("").Label(label).Style(style).Children(func() {
		panelIcon(glyph, 14)
		ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0))
	})
}

//go:embed brand/icon.svg
var brandSVG []byte

var panelLogo = ui.MustParseSVG(brandSVG)

func (p *panelView) header() {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(28)).Children(func() {
		ui.Image(panelLogo).Style(s.Width(27), s.Height(27), s.Margin(0, 2, 0, 0), s.NoShrink(true))
		ui.Text("Menvia").Style(s.FontSize(17), s.LetterSpacing(-.45), s.FontWeight(s.Bold))
		ui.Show(func() bool {
			t := p.tier.Get()
			return t != "" && t != "local"
		}, func() {
			ui.Button(func() string {
				switch p.tier.Get() {
				case "pro":
					return "Pro"
				case "trial":
					return tr("试用中")
				default:
					return tr("免费版")
				}
			}).Style(panelQuiet, s.Height(20), s.FontSize(11), s.Padding(0, 7), s.Radius(6),
				s.Background(pAccentSoft), s.TextColor(pAccentInk)).OnClick(func() { p.navigate("license") })
		})
		ui.Spacer()
		iconButton := func(label string, glyph *ui.SVG) ui.Element {
			return ui.Button("").Label(label).Tooltip(label).Style(panelQuiet, s.Width(28), s.Padding(0),
				s.Radius(14), s.Background(pPill), s.Hover(s.Background(pPillHover)), s.Pressed(s.Background(pAccentSoft)),
			).Children(func() { panelIcon(glyph, 17) })
		}
		iconButton(tr("设置"), glyphSettings).KeyShortcuts(ui.Cmd, ui.KeyComma).OnClick(func() { p.navigate("settings") })
		iconButton(tr("更多操作"), glyphMore).PopoverMenuButton(func(m *ui.Menu) {
			m.Item(tr("配置分组")).OnClick(func() { p.navigate("menu") })
			m.Item(tr("固定应用")).OnClick(func() { p.navigate("apps") })
			m.Item(tr("深度清理…")).OnClick(func() { p.navigate("clean") })
			m.Separator()
			m.Item(tr("恢复全部图标")).Disabled(p.busy.Peek()).OnClick(p.restore)
			m.Item(tr("退出 Menvia")).Danger().OnClick(p.control.Quit)
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
	})
}

func (p *panelView) cleanBanner() {
	ui.Show(func() bool { return p.cleanReminder.Get() != nil }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(5, 9), s.Radius(10),
			s.Background(pAccentSoft), s.BorderWidth(1), s.BorderColor(pBorder), panelContrast).Children(func() {
			label := func() string {
				rem := p.cleanReminder.Get()
				if rem == nil {
					return ""
				}
				if rem.Kind == "uninstall" {
					msg := strings.Replace(tr("发现 {0} 项可清理残留"), "{0}", fmt.Sprint(rem.Count), 1)
					if rem.AppName != "" {
						return rem.AppName + " · " + msg
					}
					return msg
				}
				return tr("已到定期清理提醒时间")
			}
			ui.Button("").Label(label).Style(panelQuiet, s.Height(24), s.Padding(0, 4), s.Gap(6),
				s.Grow(1), s.MinWidth(0), s.Justify(s.Start), s.TextColor(pAccentInk)).
				OnClick(func() { p.navigate("clean") }).Children(func() {
				panelIcon(glyphClean, 14).Style(s.TextColor(pAccentInk))
				ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			})
			ui.Button("").Label(tr("忽略")).Tooltip(tr("忽略")).Style(panelQuiet, s.Width(22), s.Height(22), s.Padding(0), s.Radius(6)).
				Disabled(p.busy.Get).OnClick(func() { p.perform(p.control.DismissCleanReminder) }).Children(func() {
				panelIcon(glyphClose, 12).Style(s.TextColor(pMuted))
			})
		})
	})
}

func (p *panelView) render() {
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Cmd, key, func() { p.navigate(views[i]) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { p.navigate("settings") })
	// AppKit owns the popover material. Only the canvas follows the
	// transparency slider; text, icons and controls retain their contrast.
	appearance := p.control.Settings().Appearance
	alpha := float32(1)
	if appearance.Material != "solid" {
		alpha -= float32(appearance.Transparency) / 100
	}
	ctx := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(13, 0, 11, 0),
		s.TextColor(pInk), s.Background(pCanvas.Alpha(alpha)),
		s.When(func() bool { return ctx.Preferences().ReduceTransparency || ctx.Preferences().HighContrast }, s.Background(pCanvas)),
	).Children(func() {
		ui.Column().Style(s.Padding(0, 16), s.Gap(10), s.NoShrink(true)).Children(func() {
			p.header()
			p.summary()
			p.cleanBanner()
		})
		p.appBrowser()
		ui.Column().Style(s.Padding(0, 16), s.Gap(9), s.NoShrink(true)).Children(func() {
			p.activeTools()
			p.quickTools()
			p.systemStatus()
			ui.Row().Style(s.Align(s.Center), s.Height(30)).Children(func() {
				panelButton(tr("打开主窗口"), glyphWindow, s.Of(panelQuiet, s.Height(30), s.FontWeight(s.Semibold), s.Background(pPill), s.Hover(s.Background(pPillHover)))).
					KeyShortcuts(ui.Cmd, ui.Key2).OnClick(func() { p.navigate("menu") })
				ui.Spacer()
				panelButton(tr("系统状态"), glyphActivity, s.Of(panelQuiet, s.TextColor(pAccentInk))).
					KeyShortcuts(ui.Cmd, ui.Key1).OnClick(func() { p.navigate("overview") })
			})
		})
	})
}
