package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

type watchedApp struct {
	Name string
	ID   string
}

type uninstallWatcher struct {
	mu       sync.Mutex
	engine   *cleanEngine
	env      cleanEnv
	debounce time.Duration
	known    map[string]watchedApp
	timers   map[string]*time.Timer
	watchers []*mygo.FileWatcher
	cancel   context.CancelFunc
	stopped  bool
}

func newUninstallWatcher(ce *cleanEngine, env cleanEnv, debounce time.Duration) *uninstallWatcher {
	if debounce <= 0 {
		debounce = 8 * time.Second
	}
	return &uninstallWatcher{
		engine:   ce,
		env:      env,
		debounce: debounce,
		known:    map[string]watchedApp{},
		timers:   map[string]*time.Timer{},
	}
}

func (w *uninstallWatcher) start() {
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.stopped = false
	w.cancel = cancel
	w.mu.Unlock()

	for _, dir := range w.env.watchDirs {
		if dir == "" {
			continue
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		w.seedDir(dir)
		fw, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
			Recursive: false,
			Debounce:  300 * time.Millisecond,
		})
		if err != nil {
			continue
		}
		w.mu.Lock()
		w.watchers = append(w.watchers, fw)
		w.mu.Unlock()
		go func(watchDir string, watcher *mygo.FileWatcher) {
			for {
				events, err := watcher.Next(ctx)
				if err != nil {
					return
				}
				w.processEvents(watchDir, events)
			}
		}(dir, fw)
	}
}

func (w *uninstallWatcher) stop() {
	w.mu.Lock()
	w.stopped = true
	cancel := w.cancel
	w.cancel = nil
	timers := w.timers
	w.timers = map[string]*time.Timer{}
	watchers := w.watchers
	w.watchers = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	for _, t := range timers {
		t.Stop()
	}
	for _, fw := range watchers {
		_ = fw.Close()
	}
}

func (w *uninstallWatcher) inspectApp(appPath string) (watchedApp, bool) {
	infoPlist := filepath.Join(appPath, "Contents", "Info.plist")
	if _, err := os.Stat(infoPlist); err != nil {
		return watchedApp{}, false
	}
	name := strings.TrimSuffix(filepath.Base(appPath), ".app")
	var id string
	if w.env.inspectPlists != nil {
		if metas, err := w.env.inspectPlists([]string{infoPlist}); err == nil {
			if m, ok := metas[infoPlist]; ok {
				id = m.BundleID
				if m.DisplayName != "" {
					name = m.DisplayName
				} else if m.BundleName != "" {
					name = m.BundleName
				}
			}
		}
	}
	if id == "" || isProtectedID(id) {
		return watchedApp{}, false
	}
	return watchedApp{Name: name, ID: id}, true
}

func (w *uninstallWatcher) seedDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var plists []string
	var paths []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".app") {
			continue
		}
		appPath := filepath.Join(dir, e.Name())
		infoPlist := filepath.Join(appPath, "Contents", "Info.plist")
		if _, err := os.Stat(infoPlist); err == nil {
			plists = append(plists, infoPlist)
			paths = append(paths, appPath)
		}
	}
	if len(plists) == 0 || w.env.inspectPlists == nil {
		return
	}
	metas, err := w.env.inspectPlists(plists)
	if err != nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, p := range paths {
		m, ok := metas[plists[i]]
		if !ok || m.BundleID == "" || isProtectedID(m.BundleID) {
			continue
		}
		name := m.DisplayName
		if name == "" {
			name = m.BundleName
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(p), ".app")
		}
		w.known[p] = watchedApp{Name: name, ID: m.BundleID}
	}
}

func (w *uninstallWatcher) cancelTimersForLocked(appPath, bundleID string) {
	if t, ok := w.timers[appPath]; ok {
		t.Stop()
		delete(w.timers, appPath)
	}
	if bundleID != "" {
		for k, t := range w.timers {
			if k == bundleID {
				t.Stop()
				delete(w.timers, k)
			}
		}
	}
}

func (w *uninstallWatcher) processEvents(dir string, events []mygo.FileEvent) {
	for _, ev := range events {
		switch ev.Op {
		case mygo.FileCreate, mygo.FileWrite:
			base := filepath.Base(ev.Path)
			if !strings.HasSuffix(base, ".app") || strings.Contains(ev.Path, "/") {
				continue
			}
			full := filepath.Join(dir, base)
			if app, ok := w.inspectApp(full); ok {
				w.mu.Lock()
				w.known[full] = app
				w.cancelTimersForLocked(full, app.ID)
				w.mu.Unlock()
			}
		case mygo.FileRename:
			oldBase := filepath.Base(ev.OldPath)
			newBase := filepath.Base(ev.Path)
			oldFull := filepath.Join(dir, oldBase)
			newFull := filepath.Join(dir, newBase)
			if strings.HasSuffix(newBase, ".app") && !strings.Contains(ev.Path, "/") {
				if app, ok := w.inspectApp(newFull); ok {
					w.mu.Lock()
					delete(w.known, oldFull)
					w.known[newFull] = app
					w.cancelTimersForLocked(oldFull, app.ID)
					w.cancelTimersForLocked(newFull, app.ID)
					w.mu.Unlock()
					continue
				}
			}
			if strings.HasSuffix(oldBase, ".app") && !strings.Contains(ev.OldPath, "/") {
				w.scheduleRemoved(oldFull)
			}
		case mygo.FileRemove:
			base := filepath.Base(ev.Path)
			if !strings.HasSuffix(base, ".app") || strings.Contains(ev.Path, "/") {
				continue
			}
			w.scheduleRemoved(filepath.Join(dir, base))
		}
	}
}

func (w *uninstallWatcher) scheduleRemoved(appPath string) {
	w.mu.Lock()
	app, ok := w.known[appPath]
	if !ok || isProtectedID(app.ID) {
		w.mu.Unlock()
		return
	}
	delete(w.known, appPath)
	if prev, exists := w.timers[app.ID]; exists {
		prev.Stop()
	}
	w.timers[app.ID] = time.AfterFunc(w.debounce, func() {
		w.mu.Lock()
		if w.stopped {
			w.mu.Unlock()
			return
		}
		delete(w.timers, app.ID)
		w.mu.Unlock()
		w.handleUninstalled(appPath, app)
	})
	w.mu.Unlock()
}

func (w *uninstallWatcher) handleUninstalled(appPath string, app watchedApp) {
	if _, err := os.Stat(appPath); err == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Avoid false alerts during Sparkle/updater swaps or moves to another watched folder.
	checkEnv := w.env
	checkEnv.mdfind = nil
	checkEnv.bundleSignings = nil
	idx := buildInstalledIndex(ctx, checkEnv)
	if idx.hasBundle(app.ID) || idx.isRunning(app.ID) {
		return
	}

	ce := w.engine
	ce.mu.Lock()
	excl := ce.exclusionSetLocked()
	ce.mu.Unlock()

	count, totalBytes := findLeftoversForBundle(ctx, w.env, app.ID, excl)
	if count == 0 {
		return
	}
	now := w.env.now().Unix()
	ce.mu.Lock()
	ce.store.Pending = &CleanReminder{
		Kind:      "uninstall",
		AppName:   app.Name,
		BundleID:  app.ID,
		Count:     count,
		Bytes:     totalBytes,
		CreatedAt: now,
	}
	_ = ce.persistLocked()
	notify := ce.notifier
	ce.mu.Unlock()

	if notify != nil {
		title := tr("发现卸载残留")
		body := strings.Replace(strings.Replace(tr("{0} 已移出，发现 {1} 项关联残留"), "{0}", app.Name, 1), "{1}", fmt.Sprint(count), 1)
		notify("clean:uninstall:"+app.ID, title, body)
	}
}

func (ce *cleanEngine) syncReminders(pro bool) {
	ce.mu.Lock()
	wantWatch := pro && ce.store.WatchUninstall
	cur := ce.watcher
	if wantWatch && cur == nil {
		w := newUninstallWatcher(ce, ce.env, ce.debounce)
		ce.watcher = w
		ce.mu.Unlock()
		w.start()
		return
	}
	if !wantWatch && cur != nil {
		ce.watcher = nil
		ce.mu.Unlock()
		cur.stop()
		return
	}
	ce.mu.Unlock()
}

func (ce *cleanEngine) checkPeriodic(pro bool, now time.Time) (time.Duration, bool) {
	if !pro {
		return 0, false
	}
	ce.mu.Lock()
	if !ce.store.PeriodicEnabled {
		ce.mu.Unlock()
		return 0, false
	}
	days := ce.store.PeriodicDays
	if !validPeriodicDays(days) {
		days = 7
		ce.store.PeriodicDays = 7
	}
	interval := time.Duration(days) * 24 * time.Hour
	base := max(ce.store.LastCleanedAt, ce.store.LastRemindedAt, ce.store.PeriodicEnabledAt)
	if base == 0 {
		base = now.Unix()
		ce.store.PeriodicEnabledAt = base
		_ = ce.persistLocked()
		ce.mu.Unlock()
		return interval, true
	}
	if ce.store.Pending != nil && ce.store.Pending.Kind == "periodic" {
		ce.mu.Unlock()
		return interval, true
	}
	dueAt := time.Unix(base, 0).Add(interval)
	if now.Before(dueAt) {
		rem := max(time.Second, dueAt.Sub(now))
		ce.mu.Unlock()
		return rem, true
	}
	ce.store.Pending = &CleanReminder{
		Kind:      "periodic",
		Days:      days,
		CreatedAt: now.Unix(),
	}
	ce.store.LastRemindedAt = now.Unix()
	_ = ce.persistLocked()
	notify := ce.notifier
	ce.mu.Unlock()

	if notify != nil {
		title := tr("定期清理提醒")
		body := strings.Replace(tr("距上次深度清理已满 {0} 天，可按需扫描整机可清理项"), "{0}", fmt.Sprint(days), 1)
		notify("clean:periodic", title, body)
	}
	return interval, true
}
