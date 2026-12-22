package main

import (
	"fmt"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Fixtures supply the same resolved items the panel normally receives
// asynchronously from the native menu service.
func loadedPanel(c *Control) *panelView {
	p := newPanelView(c)
	p.loading.Set(false)
	return p
}

func TestPanelWelcomeAppearance(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(360), s.Height(96), s.Background(pAccentSoft)).Draw(drawWelcome)
	}, 360, 96)
	defer tt.Close()
	// The two ends differ only when the photograph is drawn.
	hasPhoto := func() bool {
		img := tt.Image()
		return img.At(24, 72) != img.At(336, 72)
	}
	if !hasPhoto() {
		t.Fatal("missing native welcome artwork")
	}
	tt.SetDark(true)
	if hasPhoto() {
		t.Fatal("light artwork appeared in dark mode")
	}
	tt.SetDark(false)
	for _, prefs := range []ui.Preferences{{HighContrast: true}, {ReduceTransparency: true}} {
		tt.SetPreferences(prefs)
		if hasPhoto() {
			t.Fatal("expected a plain backdrop with", prefs)
		}
	}
	tt.SetPreferences(ui.Preferences{})
	if !hasPhoto() {
		t.Fatal("artwork did not return after appearance changes")
	}
}

func TestNativePanel(t *testing.T) {
	c := configure(t.TempDir())
	t.Cleanup(func() { _ = c.Awake(0) })
	p := loadedPanel(c)
	var destination string
	p.navigate = func(id string) { destination = id }
	p.sample.Set(&Snapshot{Stats: sample{CPU: 42, RAM: 32, Used: 15.9, Free: 123.4}, Down: 4523000, Up: 89000, History: []Point{{CPU: 10}, {CPU: 32}, {CPU: 23}, {CPU: 42}}})
	p.pins.Set([]panelItem{
		{path: "/Applications/Safari.app", name: "Safari"},
		{path: "/Applications/Notes.app", name: "Notes"},
		{path: "/Applications/Maps.app", name: "Maps"},
		{path: "/Applications/Calendar.app", name: "Calendar"},
		{path: "/Applications/Utilities.app", name: "Utilities"},
		{path: "/Applications/Preview.app", name: "Preview"},
	})
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	if file := os.Getenv("MENVIA_PANEL_PREVIEW"); file != "" {
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct{ key, id string }{{"设置", "settings"}, {"试收起一个图标", "menu"}, {"CPU 使用率", "resource"}, {"内存", "resource"}, {"网络", "network"}, {"可用空间", "storage"}, {"电源", "energy"}, {"打开主窗口", "menu"}, {"查看系统状态", "overview"}, {"场景", "auto"}, {"工具箱", "tools"}} {
		destination = ""
		if err := tt.Click(tr(item.key)); err != nil || destination != item.id {
			t.Fatalf("%s: %v (%s) %v", item.key, err, destination, tt.Texts())
		}
	}
	if !tt.HasText("42%") || !tt.HasText(tr("防止休眠")) || !tt.HasText(tr("取色")) || len(tt.Untracked()) > 0 {
		t.Fatal(tt.Texts(), tt.Untracked())
	}
	for _, item := range p.pins.Peek() {
		if a, ok := tt.AccessNamed(item.name); !ok || a.Bounds.H < 32 || !strings.Contains(a.Description, tr("打开应用")) {
			t.Fatalf("pin %q not fully visible or missing action: %v %q", item.name, a.Bounds, a.Description)
		}
	}
}

func TestGroupedPanel(t *testing.T) {
	c := configure(t.TempDir())
	p := loadedPanel(c)
	p.apps.Set([]panelItem{{id: "test.chat", group: "Chat", name: "Messages"}, {id: "test.cloud", group: "Work", name: "Cloud"}, {id: "test.other", group: "Work", name: "Sync"}})
	p.owned.Set([]string{"test.cloud"})
	p.scenes.Set(&RulesState{
		Rules:  []Automation{{Name: "Presentation", When: "manual"}, {Name: "Deep Focus", When: "manual"}},
		Active: 1,
	})
	p.awakeLeft.Set(1800)
	p.color.Set("#FF855C")
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	if path := os.Getenv("MENVIA_GROUP_PREVIEW"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Chat", "Work", "Cloud", "Messages", "Deep Focus", "#FF855C", tr("全部恢复"), tr("结束场景")} {
		if !tt.HasText(name) {
			t.Fatalf("%s absent: %v", name, tt.Texts())
		}
	}
	if len(tt.Untracked()) > 0 {
		t.Fatalf("untracked signal reads: %v", tt.Untracked())
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("Cloud")
	if _, ok := tt.AccessNamed(tr("搜索应用")); ok || !tt.HasText("Messages") || !tt.HasText("Chat") || tt.HasText("⌘F") {
		t.Fatal("tray should not search or filter groups", tt.Texts())
	}
}

func TestPanelViewport(t *testing.T) {
	p := loadedPanel(configure(t.TempDir()))
	var entries []panelItem
	for i := range 24 {
		name := fmt.Sprintf("Example Studio %02d", i)
		entries = append(entries, panelItem{id: name, name: name, group: "Work"})
	}
	p.apps.Set(entries[:12])
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	visible := func(name string) ui.Rect {
		t.Helper()
		a, ok := tt.AccessNamed(name)
		full, found := tt.Find(name)
		// The accessibility tree recomputes dimensions from clipped edges.
		const epsilon = 0.01
		if !ok || !found || a.Offscreen || a.Bounds.H+epsilon < full.H || a.Bounds.W+epsilon < full.W {
			t.Fatalf("%q clipped: visible %v of %v", name, a.Bounds, full)
		}
		return a.Bounds
	}
	var cols [3]float32
	var rowTop float32
	for i, item := range entries[:12] {
		r := visible(item.name)
		col := i % 3
		if i < 3 {
			cols[col] = r.X
		}
		if col == 0 {
			if i > 0 && r.Y <= rowTop {
				t.Fatalf("expected a new row for %q", item.name)
			}
			rowTop = r.Y
		}
		if r.W < 115 || r.H < 46 || r.X != cols[col] || r.Y != rowTop || (col > 0 && cols[col]-cols[col-1] < 115) {
			t.Fatalf("expected three columns with full-size targets, got %v for %q", r, item.name)
		}
		if a, ok := tt.AccessNamed(item.name); !ok || !strings.Contains(a.Description, item.name) || !strings.Contains(a.Description, tr("展开并打开原菜单")) {
			t.Fatal("missing full app name or action", a)
		}
	}
	fixed := map[string]ui.Rect{}
	for _, label := range []string{"场景", "CPU 使用率", "电源", "打开主窗口", "系统状态"} {
		fixed[tr(label)] = visible(tr(label))
	}
	p.apps.Set(entries)
	tt.Frame()
	tt.Scroll(visible(tr("收纳图标与快捷入口")).Center(), 0, 1000)
	visible(entries[23].name)
	if a, _ := tt.AccessNamed(entries[0].name); !a.Offscreen {
		t.Fatal("the app list did not scroll")
	}
	tt.Scroll(visible(tr("收纳图标与快捷入口")).Center(), 0, -1000)
	visible(entries[0].name)
	for name, before := range fixed {
		if after := visible(name); after != before {
			t.Errorf("scrolling moved %q from %v to %v", name, before, after)
		}
	}
	if len(tt.Untracked()) != 0 {
		t.Error(tt.Untracked())
	}
}

func TestPanelGridActivation(t *testing.T) {
	p := loadedPanel(configure(t.TempDir()))
	p.menuFirst.Set(false) // Existing profiles keep launcher behavior.
	items := []panelItem{
		{id: "test.notes", name: "Notes", group: "Work"},
		{id: "test.magpie", name: "magpie", group: "Work"},
		{id: "test.chat", name: "ChatGPT", group: "Work"},
		{id: "test.long", name: "Studio with a very long name", group: "Work"},
		{id: "test.write", name: "写作", group: "写作工具"},
	}
	pin := panelItem{path: "/Applications/Maps.app", name: "Maps"}
	p.apps.Set(items)
	p.pins.Set([]panelItem{pin})
	var shown []panelItem
	p.showApp = func(item panelItem) { shown = append(shown, item) }
	p.openMenu = func(panelItem) { t.Fatal("unexpected status menu") }
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	for _, i := range []int{1, 2, 3, 4} {
		r, ok := tt.Find(items[i].name)
		if !ok {
			t.Fatal(items[i].name)
		}
		// Click both the icon and the name, away from the menu button.
		tt.ClickAt(ui.Point{X: r.Center().X, Y: r.Y + 15})
		tt.ClickAt(ui.Point{X: r.Center().X, Y: r.Y + r.H - 10})
		if len(shown) != 2*i || shown[2*i-1] != items[i] || shown[2*i-2] != items[i] {
			t.Fatal("wrong activation", shown)
		}
	}
	if err := tt.Focus("magpie"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if len(shown) != 9 || shown[8] != items[1] {
		t.Fatal("keyboard activation", shown)
	}
	p.apps.Set(nil)
	tt.Frame()
	if err := tt.Click(pin.name); err != nil || len(shown) != 10 || shown[9] != pin {
		t.Fatal("pin activation", err, shown)
	}
	p.pins.Set(nil)
	tt.Frame()
	if _, ok := tt.AccessNamed(tr("搜索应用")); ok || !tt.HasText(tr("试收起一个图标")) {
		t.Fatal(tt.Texts())
	}
}

func TestPanelMenuActions(t *testing.T) {
	c := configure(t.TempDir())
	driver := &mockMenu{allowed: map[string]bool{"test.app": true}}
	c.menu.driver = driver
	c.menu.layout.Groups[0].IDs = []string{"test.app"}
	defer c.menu.end()
	p := loadedPanel(c)
	p.apps.Set([]panelItem{{id: "test.app", name: "Example", group: "收纳"}})
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	click := func(label string, visible bool) {
		t.Helper()
		if err := tt.Click(tr(label)); err != nil {
			t.Fatal(err, tt.Texts())
		}
		deadline := time.Now().Add(3 * time.Second)
		for p.busy.Peek() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		if p.busy.Peek() || driver.allowed["test.app"] != visible {
			t.Fatalf("%s did not update the menu: %v", label, tt.Texts())
		}
	}
	click("全部折叠", false)
	if tt.HasText(strings.Replace(tr("已折叠 {0}"), "{0}", "1", 1)) {
		t.Fatal("folded status text should be hidden", tt.Texts())
	}
	click("暂时展开", true)
	if p.remaining.Peek() == 0 || !tt.HasText(tr("全部恢复")) {
		t.Fatal("missing pending countdown or cancel action")
	}
	click("全部恢复", true)
	if p.remaining.Peek() != 0 || !tt.HasText(tr("图标已展开")) {
		t.Fatal("restore did not cancel the countdown or show expanded status", tt.Texts())
	}
	c.menu.layout.Delay = 0
	click("折叠分组", false)
	if tt.HasText(tr("暂时展开")) || !tt.HasText(tr("全部恢复")) {
		t.Fatal("temporary action offered for an indefinite reveal")
	}
	click("展开分组", true)
	if err := c.MenuAction("preview", "test.app"); err != nil {
		t.Fatal(err)
	}
	p.update(p.state())
	tt.Frame()
	if !tt.HasText(strings.Replace(tr("{0} 秒后恢复"), "{0}", fmt.Sprint(p.remaining.Peek()), 1)) || tt.HasText(tr("暂时展开")) {
		t.Fatal("incorrect preview state", tt.Texts())
	}
	if a, ok := tt.AccessNamed(tr("展开分组")); !ok || !a.Disabled {
		t.Fatal("a group action could cancel the preview's automatic restore")
	}
	click("全部恢复", true)
	if a, ok := tt.AccessNamed(tr("折叠分组")); !ok || a.Disabled {
		t.Fatal("group action still disabled after preview")
	}
}

func TestPanelNavigationAndFeedback(t *testing.T) {
	c := configure(t.TempDir())
	var p *panelView
	var destination string
	tt := ui.NewTester(func() {
		p = newPanelView(c)
		p.navigate = func(id string) { destination = id }
		p.render()
	}, panelWidth, panelHeight)
	defer tt.Close()
	if !tt.HasText(tr("正在读取…")) || tt.HasText(tr("试收起一个图标")) {
		t.Fatal("first-run actions flashed before loading finished")
	}
	p.loading.Set(false)
	p.warning.Set("check menu visibility")
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleAlert, "check menu visibility"); !ok || a.Offscreen || !tt.HasText(tr("全部恢复")) {
		t.Fatal("no recovery action with a warning and empty groups", tt.Texts())
	}
	p.warning.Set("")
	p.apps.Set([]panelItem{{id: "work", name: "Example", group: "Work"}})
	p.awakeLeft.Set(61)
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleToggleButton, tr("防止休眠")); !ok || !a.Checked || !strings.Contains(a.Description, tr("允许休眠")) {
		t.Fatal("missing awake state or stop action", a)
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	if destination != "settings" {
		t.Fatal("settings shortcut opened", destination)
	}
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		tt.Key(ui.Cmd, key)
		if destination != views[i] {
			t.Fatalf("shortcut %d opened %q, want %q", i+1, destination, views[i])
		}
	}
	if err := tt.Click(tr("更多操作")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"配置分组", "固定应用", "深度清理…", "恢复全部图标", "退出 Menvia"} {
		if !tt.HasText(tr(name)) {
			t.Fatalf("more menu missing %s: %v", name, tt.Texts())
		}
	}
	if err := tt.Click(tr("固定应用")); err != nil || destination != "apps" {
		t.Fatalf("pin management opened %q: %v", destination, err)
	}
	if len(tt.OwnedWrites())+len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
		t.Fatalf("invalid reactive bindings: %v %v %v", tt.OwnedWrites(), tt.Untracked(), tt.StaticEffects())
	}
}

func TestPanelSummaryContrast(t *testing.T) {
	p := loadedPanel(configure(t.TempDir()))
	p.apps.Set([]panelItem{{id: "test", name: "Example", group: "Work"}})
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(368), s.Height(78), s.Background(pAccentSoft)).Draw(p.drawSummary)
	}, 368, 78)
	defer tt.Close()
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, prefs := range []ui.Preferences{{}, {HighContrast: true}, {ReduceTransparency: true}} {
			tt.SetPreferences(prefs)
			img := tt.Image()
			plain := img.At(24, 60) == img.At(338, 60)
			if plain != (prefs.HighContrast || prefs.ReduceTransparency) {
				t.Errorf("unexpected backdrop in dark=%t, preferences=%+v", dark, prefs)
			}
		}
	}
}

func TestPanelAppActions(t *testing.T) {
	c := configure(t.TempDir())
	c.menu.layout.Click = "app"
	f := &mockMenu{allowed: map[string]bool{"test.app": true, "test.other": true}}
	c.menu.driver = f
	c.menu.layout.Groups[0].IDs = []string{"test.app", "test.other"}
	defer c.menu.end()
	if err := c.menu.run("fold", ""); err != nil {
		t.Fatal(err)
	}
	p := loadedPanel(c)
	list := []panelItem{{id: "test.app", name: "Calendar", group: "收纳"}, {id: "test.other", name: "Mail", group: "收纳"}}
	p.apps.Set(list)
	p.update(p.state())
	var shown, opened []panelItem
	p.showApp = func(item panelItem) { shown = append(shown, item) }
	p.openMenu = func(item panelItem) { opened = append(opened, item) }
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	click("Calendar")
	tt.HoldModifiers(ui.Cmd)
	click("Calendar")
	tt.HoldModifiers(0)
	click("Calendar · " + tr("更多操作"))
	if !tt.HasText(tr("取消收纳")) || !tt.HasText(tr("展开并打开原菜单")) {
		t.Fatal("missing app commands", tt.Texts())
	}
	if path := os.Getenv("MENVIA_ACTIONS_PREVIEW"); path != "" {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	if len(opened) != 0 || !slices.Equal(shown, []panelItem{list[0], list[0]}) || f.allowed["test.app"] {
		t.Fatal("default click should activate the app without revealing it", shown, opened)
	}
	click(tr("展开并打开原菜单"))
	if !slices.Equal(opened, list[:1]) || len(shown) != 2 {
		t.Fatal("original menu and app activation should be independent", shown, opened)
	}
	if err := tt.RightClick("Calendar"); err != nil {
		t.Fatal(err)
	}
	click(tr("取消收纳"))
	for deadline := time.Now().Add(2 * time.Second); p.busy.Peek() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if p.busy.Peek() || !slices.Equal(p.apps.Peek(), list[1:]) || !f.allowed["test.app"] || f.allowed["test.other"] {
		t.Fatal("wrong items after removal", p.apps.Peek(), tt.Texts())
	}
	if _, exists := tt.AccessNamed("Calendar"); exists || !tt.HasText("Mail") || !slices.Equal(newMenu(c.menu.dir, f).layout.ids(), []string{"test.other"}) {
		t.Fatal("stale app list or layout", tt.Texts())
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestPanelCleanReminder(t *testing.T) {
	c := configure(t.TempDir())
	t.Cleanup(func() { _ = c.Awake(0) })
	p := loadedPanel(c)
	var destination string
	p.navigate = func(id string) { destination = id }
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()

	if tt.HasText(tr("已到定期清理提醒时间")) {
		t.Fatal("unexpected clean reminder before any pending item")
	}
	c.clean.mu.Lock()
	c.clean.store.Pending = &CleanReminder{
		Kind:      "uninstall",
		AppName:   "DemoApp",
		BundleID:  "com.example.DemoApp",
		Count:     3,
		Bytes:     2048,
		CreatedAt: 100,
	}
	c.clean.mu.Unlock()
	p.update(p.state())
	tt.Frame()
	bannerLabel := "DemoApp · " + strings.Replace(tr("发现 {0} 项可清理残留"), "{0}", "3", 1)
	if !tt.HasText(bannerLabel) {
		t.Fatalf("expected clean reminder banner, got %v", tt.Texts())
	}
	if err := tt.Click(bannerLabel); err != nil {
		t.Fatal(err)
	}
	if destination != "clean" {
		t.Fatalf("expected navigation to clean, got %q", destination)
	}
	if err := tt.Click(tr("忽略")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); p.busy.Peek() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if c.clean.pendingReminder() != nil {
		t.Fatal("expected dismiss button to clear pending reminder")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestPanelVisibleMenuItem(t *testing.T) {
	m, _ := checkFixture(t)
	c := configure(t.TempDir())
	c.menu = m
	p := loadedPanel(c)
	p.apps.Set([]panelItem{{id: "chat", name: "Chat", group: "收纳"}, {id: "mail", name: "Mail", group: "收纳"}})
	p.update(panelState{menu: awaitCheck(t, m)})
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	if !tt.HasText(tr("部分图标仍可见，请在对应应用的更多操作中重试。")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("Chat · " + tr("更多操作")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(tr("临时修复并折叠")) || !tt.HasText(tr("重试折叠")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click(tr("临时修复并折叠")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); p.busy.Peek() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if p.busy.Peek() || !p.checking.Peek() || len(p.owned.Peek()) != 2 || len(p.visible.Peek()) != 0 {
		t.Fatal(tt.Texts())
	}
}

func TestPanelOriginalMenuAndLaunchFallback(t *testing.T) {
	p := loadedPanel(configure(t.TempDir()))
	p.apps.Set([]panelItem{{id: "sync", name: "Sync", group: "Work"}, {id: "chat", name: "Chat", group: "Work", stopped: true}})
	var actions []string
	p.openMenu = func(item panelItem) { actions = append(actions, "menu "+item.id) }
	p.showApp = func(item panelItem) { actions = append(actions, "launch "+item.id) }
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	for _, label := range []string{"Sync", "Chat", "Sync · " + tr("更多操作"), tr("打开应用")} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	p.menuFirst.Set(false)
	tt.Frame()
	if err := tt.Click("Sync"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(actions, []string{"menu sync", "launch chat", "launch sync", "launch sync"}) {
		t.Fatal(actions)
	}
}

func TestPinnedSceneBeforeLongCollection(t *testing.T) {
	c := configure(t.TempDir())
	p := loadedPanel(c)
	var apps []panelItem
	for i := range 25 {
		name := fmt.Sprintf("Item%d", i)
		apps = append(apps, panelItem{id: name, group: "Group", name: name})
	}
	p.apps.Set(apps)
	p.scenes.Set(&RulesState{Rules: []Automation{{When: "manual", Name: "Pinned", Pinned: true}, {When: "manual", Name: "Other"}}})
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()
	pin, ok := tt.AccessNamed("Pinned")
	item, found := tt.AccessNamed("Item0")
	if !ok || pin.Offscreen || !found || pin.Bounds.Y >= item.Bounds.Y {
		t.Fatalf("pinned scene not before apps: %+v %+v", pin, item)
	}
	var destination string
	p.navigate = func(id string) { destination = id }
	p.tier.Set("free")
	if err := tt.Click("Pinned"); err != nil || destination != "license" {
		t.Fatal(err, destination)
	}
}

func BenchmarkPanelItemsWarm(b *testing.B) {
	// Built-in test identifiers only. Lookup does not change visibility.
	layout := Layout{Groups: []Group{{Name: "Sample", IDs: []string{
		"com.apple.finder", "com.apple.Safari", "com.apple.Notes", "com.apple.TextEdit",
		"com.apple.Preview", "com.apple.mail", "com.apple.iCal", "com.apple.Music",
		"com.apple.Terminal", "com.apple.Maps", "com.apple.Dictionary", "com.apple.systempreferences",
	}}}}
	first := panelItems(layout, nil)
	if len(first) != 12 || first[0].image == nil {
		b.Fatal("invalid benchmark fixture")
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(panelItems(layout, nil)) != 12 {
			b.Fatal("unexpected size")
		}
	}
}

func TestPanelFoldSwitch(t *testing.T) {
	c := configure(t.TempDir())
	f := &mockMenu{allowed: map[string]bool{"test.app": true}}
	c.menu.driver = f
	defer c.menu.end()
	p := loadedPanel(c)
	tt := ui.NewTester(p.render, panelWidth, panelHeight)
	defer tt.Close()

	waitBusy := func() {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); p.busy.Peek() && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		if p.busy.Peek() {
			t.Fatal("panel action timed out")
		}
	}

	// Empty state: toggle switch ON shows auto-fold hint.
	sw, ok := tt.AccessByRole(ui.RoleSwitch, tr("收纳开关"))
	if !ok || sw.Checked {
		t.Fatalf("expected unchecked switch in empty panel, got ok=%v checked=%v", ok, sw.Checked)
	}
	if err := tt.Click(tr("收纳开关")); err != nil {
		t.Fatal(err)
	}
	waitBusy()
	if !p.switchOn.Peek() || !tt.HasText(tr("收纳已开启，添加应用后将自动折叠")) {
		t.Fatalf("expected auto-fold hint with switch on: %v", tt.Texts())
	}

	// Populated state: switch OFF restores icons, switch ON folds them.
	c.menu.layout.Groups[0].IDs = []string{"test.app"}
	p.apps.Set([]panelItem{{id: "test.app", name: "Example", group: "收纳"}})
	tt.Frame()
	if err := tt.Click(tr("收纳开关")); err != nil {
		t.Fatal(err)
	}
	waitBusy()
	if p.switchOn.Peek() || !f.allowed["test.app"] {
		t.Fatalf("expected switch off and app visible: switchOn=%v allowed=%v", p.switchOn.Peek(), f.allowed)
	}
	if err := tt.Click(tr("收纳开关")); err != nil {
		t.Fatal(err)
	}
	waitBusy()
	if !p.switchOn.Peek() {
		t.Fatalf("expected switch on: %v", tt.Texts())
	}
	if sw, ok = tt.AccessByRole(ui.RoleSwitch, tr("收纳开关")); !ok || !sw.Checked {
		t.Fatalf("expected checked switch, got ok=%v checked=%v", ok, sw.Checked)
	}
	if len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
		t.Fatalf("invalid reactive bindings: %v %v", tt.OwnedWrites(), tt.Untracked())
	}
}
