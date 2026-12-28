package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"image/png"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const appVersion = "0.1.3"

//go:embed frontend/dist/index.html
var page string

type Preferences struct {
	Mode       string
	Pins       []string
	Appearance Appearance
}
type Control struct {
	// AppKit main thread only. A window may finish loading after a tray click.
	window, panel   *mygo.Window
	dashboardWanted bool
	dashboardReady  bool
	dashboardView   string
	done            chan struct{}
	wake            chan struct{}
	menuPush        chan struct{}
	tools           utility
	auto            automationEngine
	tele            telemetry
	scan            storageScan
	clean           *cleanEngine
	menu            *menuEngine
	license         *licenseEngine
	appReady        atomic.Bool
	traySwitching   atomic.Bool
	mu              sync.Mutex
	appsMu          sync.Mutex
	appsAt          time.Time
	appsCache       []string
	file            string
	sceneMode       string
	prefs           Preferences
	meter           *meter
	tray            *mygo.Tray
}

func (c *Control) Stats() sample { return c.meter.read() }
func (c *Control) Settings() Preferences {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.prefs
	if c.sceneMode != "" {
		p.Mode = c.sceneMode
	}
	p.Pins = slices.Clone(p.Pins)
	return p
}
func (c *Control) Save(mode string, pins []string) error {
	if !slices.Contains(modes, mode) || len(pins) > 6 {
		return errors.New("请检查显示模式和快捷入口数量")
	}
	for i, p := range pins {
		if !validApp(p) || slices.Contains(pins[:i], p) {
			return errors.New("无效的应用入口")
		}
	}
	if !isFreeMode(mode) {
		if err := c.requirePro(); err != nil {
			return err
		}
	}
	return c.savePreferences(mode, pins)
}
func (c *Control) notifyWake() {
	if c.wake == nil {
		return
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}
func (c *Control) notifyMenuChanged() {
	c.notifyWake()
	if c.menuPush == nil {
		return
	}
	select {
	case c.menuPush <- struct{}{}:
	default:
	}
}
func (c *Control) currentMode() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sceneMode != "" {
		return c.sceneMode
	}
	return c.prefs.Mode
}
func (c *Control) savePreferences(mode string, pins []string) error {
	c.mu.Lock()
	// Pin edits must not persist a temporary mode across restarts.
	keepOverride := c.sceneMode != "" && mode == c.sceneMode && !slices.Equal(c.prefs.Pins, pins)
	if keepOverride {
		mode = c.prefs.Mode
	}
	prefs := c.prefs
	prefs.Mode, prefs.Pins = mode, slices.Clone(pins)
	if c.file != "" {
		if err := writeJSON(c.file, prefs); err != nil {
			c.mu.Unlock()
			return err
		}
	}
	if !keepOverride {
		c.sceneMode = ""
	}
	c.prefs = prefs
	c.mu.Unlock()
	c.notifyWake()
	return nil
}

var roots = []string{"/Applications", "/System/Applications", "/System/Applications/Utilities", filepath.Join(os.Getenv("HOME"), "Applications")}

func validApp(p string) bool {
	return filepath.Clean(p) == p && slices.Contains(roots, filepath.Dir(p)) && strings.HasSuffix(p, ".app") && !strings.HasPrefix(filepath.Base(p), ".")
}
func discoverApps(appRoots []string) []string {
	apps := []string{}
	for _, dir := range appRoots {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() && validApp(p) {
				apps = append(apps, p)
			}
		}
	}
	sort.Slice(apps, func(i, j int) bool {
		return strings.ToLower(filepath.Base(apps[i])) < strings.ToLower(filepath.Base(apps[j]))
	})
	return apps
}

func (c *Control) Apps() []string {
	c.appsMu.Lock()
	defer c.appsMu.Unlock()
	if time.Since(c.appsAt) < 10*time.Second {
		return slices.Clone(c.appsCache)
	}
	c.appsCache = discoverApps(roots)
	c.appsAt = time.Now()
	return slices.Clone(c.appsCache)
}
func (c *Control) invalidateAppsCache() {
	c.appsMu.Lock()
	c.appsAt = time.Time{}
	c.appsCache = nil
	c.appsMu.Unlock()
}
func (c *Control) Open(target string) error {
	switch target {
	case "purchase":
		if c.license == nil || !configuredStore() {
			return errors.New("购买页面暂不可用")
		}
		target = purchaseURL
	case "access":
		target = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
	case "login":
		target = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"
	case "activity":
		target = "/System/Applications/Utilities/Activity Monitor.app"
	case "storage":
		target = "x-apple.systempreferences:com.apple.settings.Storage"
	case "bar":
		target = "x-apple.systempreferences:com.apple.ControlCenter-Settings.extension"
	case "files":
		target = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
	default:
		if !validApp(target) || !slices.Contains(c.Settings().Pins, target) {
			return errors.New("请先添加应用")
		}
		info, err := os.Lstat(target)
		if err != nil || !info.IsDir() {
			return errors.New("未找到应用，请重新添加")
		}
	}
	return exec.Command("/usr/bin/open", target).Run()
}
func (c *Control) Quit() { mygo.App.Quit() }

func (c *Control) Diagnostics() string {
	st, _ := c.MenuState()
	lic := c.License()
	prefs := c.Settings()
	rules := c.Automations()
	issue := st.Issue
	if issue == "" {
		issue = "none"
	}
	source := st.Source
	if source == "" {
		source = "unknown"
	}
	c.menu.mu.Lock()
	linkCount := c.menu.linkCountLocked()
	c.menu.mu.Unlock()
	return fmt.Sprintf(
		"Menvia %s (darwin)\nSource: %s\nIssue: %s\nAccessibility: %t\nManaged: %d\nFolded: %d\nStillVisible: %d\nRepairable: %d\nLinks: %d\nTier: %s\nMode: %s\nActiveScene: %d\nSwitchOn: %t",
		appVersion, source, issue, st.Trusted, len(st.Managed), len(st.Folded), len(st.StillVisible), len(st.Repairable), linkCount, lic.Tier, prefs.Mode, rules.Active, st.SwitchOn,
	)
}

//go:embed brand/tray-on.svg
var trayOnSVG []byte

//go:embed brand/tray-off.svg
var trayOffSVG []byte

func renderTraySVG(src []byte) []byte {
	img := ui.MustParseSVG(src).Image(56, 36, nil)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

var (
	trayOnPNG  = sync.OnceValue(func() []byte { return renderTraySVG(trayOnSVG) })
	trayOffPNG = sync.OnceValue(func() []byte { return renderTraySVG(trayOffSVG) })
)

// macOS tints the 28x18 pt template using its alpha channel.
func trayIcon(on bool) []byte {
	if on {
		return trayOnPNG()
	}
	return trayOffPNG()
}

func icon() []byte { return trayIcon(false) }

func trayToolTip(active bool, owned, remaining int, preview bool) string {
	switch {
	case active && preview:
		return tr("Menvia · 正在试收起 · 左键面板 · 右键恢复")
	case active && remaining > 0:
		return tr("Menvia · 暂时展开中 · 左键面板 · 右键关闭")
	case active && owned > 0:
		return strings.Replace(tr("Menvia · 收纳已开启（已折叠 {0}）· 左键面板 · 右键关闭"), "{0}", fmt.Sprint(owned), 1)
	case active:
		return tr("Menvia · 收纳已开启（添加后自动折叠）· 左键面板 · 右键关闭")
	default:
		return tr("Menvia · 收纳已关闭 · 左键面板 · 右键开启")
	}
}

var views = []string{"overview", "menu", "resource", "storage", "network", "energy", "apps", "tools", "auto", "settings", "clean"}

func (c *Control) Dashboard(view string) {
	if view != "license" && !slices.Contains(views, view) {
		view = "overview"
	}
	mygo.App.WhenReady(func() { c.showDashboard(view) })
}

func dashboardOptions(appearance Appearance) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:                "Menvia",
		Width:                1040,
		Height:               714,
		MinWidth:             812,
		MinHeight:            570,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		Transparent:          true,
		Vibrancy:             appearance.vibrancy(),
		BackgroundColor:      "light-dark(#f5f5f3, #151820)",
		Hidden:               true,
	}
}

func (c *Control) showDashboard(view string) {
	c.dashboardWanted = true
	c.dashboardView = view
	if c.panel != nil {
		c.panel.Close()
	}
	if c.window != nil {
		if c.dashboardReady {
			c.presentDashboard(c.window, true)
		}
		return
	}
	appearance := c.Settings().Appearance
	w := mygo.NewWindow(dashboardOptions(appearance))
	c.window = w
	c.dashboardReady = false
	w.OnClosed(func() {
		if c.window == w {
			c.window = nil
			c.dashboardWanted = false
			c.dashboardReady = false
		}
	})
	w.OnReadyToShow(func() {
		if c.window != w {
			return
		}
		c.dashboardReady = true
		if c.dashboardWanted {
			c.presentDashboard(w, c.dashboardView != view)
		}
	})
	w.Page().LoadHTML(surface(view, appearance, mygo.Theme.Preferences().ReduceTransparency), "")
}

func (c *Control) presentDashboard(w *mygo.Window, navigate bool) {
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	if navigate {
		view := c.dashboardView
		go func() {
			_, _ = w.Page().Eval(`window.dispatchEvent(new CustomEvent('navigate',{detail:'` + view + `'}))`)
		}()
	}
}

func (c *Control) togglePanel() {
	if c.panel != nil {
		c.panel.Close()
		return
	}
	// A tray NSPopover activates the whole process. Order out the dashboard
	// before AppKit brings windows forward, keeping its in-progress edits.
	c.dashboardWanted = false
	if c.window != nil && c.window.IsVisible() && !c.window.IsMinimized() {
		c.window.Hide()
	}
	w := c.newPanel(c.tray, true)
	c.panel = w
	w.OnClosed(func() {
		if c.panel == w {
			c.panel = nil
		}
	})
	w.Show()
}
func (c *Control) firstRun() bool {
	// Existing preferences indicate a returning user, including login launches.
	path := filepath.Join(c.menu.dir, "welcome.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		return false
	}
	fresh := true
	for _, name := range []string{"layout.json", "preferences.json", "rules.json"} {
		if _, err := os.Stat(filepath.Join(c.menu.dir, name)); !os.IsNotExist(err) {
			fresh = false
		}
	}
	return writeJSON(path, true) == nil && fresh
}
func (c *Control) sendCleanNotification(id, title, body string) {
	if !c.appReady.Load() || !mygo.NotificationsSupported() {
		return
	}
	go func() {
		_ = mygo.NewNotification(mygo.NotificationOptions{
			ID:    id,
			Title: title,
			Body:  body,
		}).Show()
	}()
}

func (c *Control) openCleanFromNotification() {
	c.Dashboard("clean")
	mygo.App.WhenReady(func() {
		if c.window != nil && c.dashboardReady {
			w := c.window
			go func() {
				_, _ = w.Page().Eval(`window.dispatchEvent(new CustomEvent('clean-refresh'))`)
			}()
		}
	})
}

func (c *Control) toggleTraySwitch() {
	if !c.traySwitching.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.traySwitching.Store(false)
		if err := c.menu.run("switch", ""); err != nil {
			c.Dashboard("menu")
		}
	}()
}

func (c *Control) ready() {
	c.appReady.Store(true)
	if c.clean != nil {
		c.clean.notifSupported = mygo.NotificationsSupported
		c.clean.notifier = c.sendCleanNotification
		c.clean.syncReminders(c.allowPro())
	}
	mygo.App.OnNotificationClick(func(id string) {
		if strings.HasPrefix(id, "clean:") {
			c.openCleanFromNotification()
		}
	})
	active, owned, rem, prev := c.menu.traySummary()
	var err error
	c.tray, err = mygo.NewTray(mygo.TrayOptions{
		ID:             "Menvia",
		Icon:           trayIcon(active),
		IconIsTemplate: true,
		ToolTip:        trayToolTip(active, owned, rem, prev),
	})
	if err != nil {
		log.Fatal(err)
	}
	c.tray.OnClick(c.togglePanel)
	c.tray.OnRightClick(c.toggleTraySwitch)
	mygo.App.OnLocaleChanged(func(string) {
		c.notifyWake()
		if c.panel != nil {
			c.panel.Close()
		}
	})
	go func() {
		for {
			select {
			case <-c.done:
				return
			case <-c.menuPush:
				if !c.appReady.Load() {
					continue
				}
				mygo.RunOnMain(func() {
					if c.window != nil && c.dashboardReady {
						w := c.window
						go func() {
							_, _ = w.Page().Eval(`window.dispatchEvent(new CustomEvent('menu-refresh'))`)
						}()
					}
				})
			}
		}
	}()
	if c.menu.layout.Shortcut {
		if !c.allowPro() {
			c.menu.layout.Shortcut = false
		} else if e := c.registerShortcut(); e != nil {
			c.menu.layout.Shortcut = false
			c.menu.warning = "快捷键不可用，请在菜单栏页重新设置"
		}
	}
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		close(c.done)
		if c.license != nil {
			c.license.flushTrialClock()
		}
		c.scan.stop()
		if c.clean != nil {
			c.clean.stop()
		}
		_ = c.Awake(0)
		c.menu.end()
		c.tray.Destroy()
	})
	fresh := c.firstRun()
	if slices.Contains(os.Args, "--window") || c.menu.warning != "" {
		c.Dashboard("menu")
	} else if fresh {
		c.togglePanel()
	}
	go c.background()
}
func (s Snapshot) title(mode string) string {
	switch mode {
	case "gpu":
		if s.Sensors.GPU >= 0 {
			return fmt.Sprintf(" %.0f%%", s.Sensors.GPU)
		}
	case "temperature":
		if s.Sensors.Temperature > 0 {
			return fmt.Sprintf(" %.0f°C", s.Sensors.Temperature)
		}
	case "network":
		if s.Down >= 1e6 {
			return fmt.Sprintf(" ↓%.1fM/s", s.Down/1e6)
		}
		return fmt.Sprintf(" ↓%.0fK/s", s.Down/1e3)
	case "cpu_net":
		net := fmt.Sprintf("↓%.0fK/s", s.Down/1e3)
		if s.Down >= 1e6 {
			net = fmt.Sprintf("↓%.1fM/s", s.Down/1e6)
		}
		if s.Stats.CPU >= 0 {
			return fmt.Sprintf(" %.0f%% %s", s.Stats.CPU, net)
		}
		return " " + net
	case "battery":
		if s.Sensors.Battery && s.Sensors.Level >= 0 {
			return fmt.Sprintf(" %d%%", s.Sensors.Level)
		}
	default:
		return s.Stats.label(mode)
	}
	return ""
}
func wantsSensors(mode string, rules []Automation) bool {
	switch mode {
	case "network", "cpu_net", "gpu", "temperature", "battery":
		return true
	}
	return slices.ContainsFunc(rules, func(r Automation) bool {
		return r.Enabled && (r.When == "battery" || r.When == "power" || r.When == "low")
	})
}
func (c *Control) background() {
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	resetTimer := func(d time.Duration) <-chan time.Time {
		if timer == nil {
			timer = time.NewTimer(d)
			return timer.C
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(d)
		return timer.C
	}
	last := ""
	lastTrayKnown := false
	lastTrayActive := false
	lastTip := ""
	hasInitPro := false
	lastPro := false
	for {
		lic := c.License()
		if !hasInitPro || lic.Pro != lastPro {
			hasInitPro = true
			lastPro = lic.Pro
			if c.clean != nil {
				c.clean.syncReminders(lic.Pro)
			}
		}
		var cleanWait time.Duration
		var hasCleanWait bool
		if c.clean != nil {
			cleanWait, hasCleanWait = c.clean.checkPeriodic(lic.Pro, time.Now())
		}
		mode := c.currentMode()
		var hasAuto, wantsSensorRule, wantsStatRule, timed bool
		if lic.Pro {
			hasAuto, wantsSensorRule, wantsStatRule, timed = c.autoBackgroundNeeds()
		}
		needMenuSync := c.menu.foldSwitchNeedsSync()
		if needMenuSync {
			if err := c.menu.reconcileFoldSwitch(); err != nil {
				c.menu.mu.Lock()
				c.menu.warning = err.Error()
				c.menu.mu.Unlock()
			}
			c.menu.requestCheckPeriodic(15 * time.Second)
		}
		needPoll := mode != "icon" || hasAuto || timed
		title := ""
		if needPoll {
			var s Snapshot
			if wantsSensors(mode, nil) || wantsSensorRule {
				s = c.snapshot(mode == "temperature")
			} else if mode != "icon" || wantsStatRule {
				s.Stats = c.Stats()
			}
			title = s.title(mode)
			if hasAuto || timed {
				c.checkAutomation(s)
				if nextMode := c.currentMode(); nextMode != mode {
					mode = nextMode
					title = s.title(mode)
				}
			}
		}
		if c.tray != nil {
			select {
			case <-c.done:
				return
			default:
			}
			if title != last {
				c.tray.SetTitle(title)
				last = title
			}
			active, owned, rem, prev := c.menu.traySummary()
			if !lastTrayKnown || active != lastTrayActive {
				_ = c.tray.SetIcon(trayIcon(active), true)
				lastTrayActive = active
				lastTrayKnown = true
			}
			tip := trayToolTip(active, owned, rem, prev)
			if tip != lastTip {
				c.tray.SetToolTip(tip)
				lastTip = tip
			}
		}
		if needPoll || needMenuSync {
			ch := resetTimer(2 * time.Second)
			select {
			case <-c.done:
				return
			case <-c.wake:
			case <-ch:
			}
			continue
		}
		var idleWait time.Duration
		hasIdleWait := false
		if lic.Tier == "trial" && lic.TrialEnd > 0 {
			idleWait = min(trialCheckpoint, max(time.Second, time.Until(time.Unix(lic.TrialEnd, 0))))
			hasIdleWait = true
		}
		if hasCleanWait && (!hasIdleWait || cleanWait < idleWait) {
			idleWait = cleanWait
			hasIdleWait = true
		}
		if hasIdleWait {
			ch := resetTimer(idleWait)
			select {
			case <-c.done:
				return
			case <-c.wake:
			case <-ch:
			}
			continue
		}
		select {
		case <-c.done:
			return
		case <-c.wake:
		}
	}
}
func configure(dir string) *Control {
	c := &Control{
		file:     filepath.Join(dir, "preferences.json"),
		meter:    newMeter(),
		prefs:    Preferences{Mode: "icon", Pins: []string{}, Appearance: defaultAppearance},
		menu:     newMenu(dir, systemMenu{}),
		clean:    newCleanEngine(dir),
		done:     make(chan struct{}),
		wake:     make(chan struct{}, 1),
		menuPush: make(chan struct{}, 1),
	}
	c.menu.onChange = c.notifyMenuChanged
	if licensePublicKey != "" {
		var backup commercialStore
		if base, err := os.UserConfigDir(); err == nil && filepath.Clean(dir) == filepath.Join(base, "Menvia") {
			backup = keychainStore{account: "trial-ledger-v1"}
		}
		c.license = newLicenseWithStore(dir, backup)
	}
	c.tools.load(filepath.Join(dir, "clips.json"))
	if b, e := os.ReadFile(c.file); e == nil {
		var p Preferences
		if json.Unmarshal(b, &p) == nil && len(p.Pins) <= 6 && slices.Contains(modes, p.Mode) {
			if !p.Appearance.valid() {
				p.Appearance = defaultAppearance
			}
			c.prefs = p
		}
	}
	if b, e := os.ReadFile(filepath.Join(dir, "rules.json")); e == nil {
		var rules []Automation
		if json.Unmarshal(b, &rules) == nil && checkRules(rules) == nil {
			c.auto.rules = rules
			c.auto.matched = make([]bool, len(rules))
		}
	}
	return c
}
func start() {
	if len(os.Args) >= 2 && os.Args[1] == "--privileged-clean" {
		if len(os.Args) != 4 {
			os.Exit(1)
		}
		os.Exit(runPrivilegedClean(os.Args[2], os.Args[3]))
	}
	base, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(base, "Menvia")
	if len(os.Args) == 2 && os.Args[1] == "--restore-on-eof" {
		restoreOnEOF(dir)
		return
	}
	mygo.App.SetName("Menvia")
	mygo.App.SetLanguages(languages...)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	c := configure(dir)
	c.License() // Apply any expired trial before restoring the user's startup choices.
	if err := c.menu.startSession(); err != nil {
		c.menu.warning = err.Error()
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(_ []string, _ string) { c.Dashboard("menu") })
	// MyGo maps this event to applicationShouldHandleReopen, separate from
	// the ordinary focus notifications generated when a popover opens.
	mygo.App.OnActivate(func(visible bool) {
		if c.panel == nil && (!visible || c.window != nil && c.window.IsMinimized()) {
			c.Dashboard("menu")
		}
	})
	mygo.Bind(c)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() { <-stop; mygo.App.Quit() }()
	mygo.App.WhenReady(c.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
