package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	maxCleanExclusions = 500
	maxCleanHistory    = 20
	maxCleanBatch      = 500
)

type CleanSettings struct {
	WatchUninstall         bool
	PeriodicEnabled        bool
	PeriodicDays           int
	PeriodicEnabledAt      int64
	LastCleanedAt          int64
	LastRemindedAt         int64
	Exclusions             []string
	NotificationsSupported bool
}

type CleanHistoryEntry struct {
	At               int64
	TrashedCount     int
	TrashedBytes     int64
	RemovedCount     int
	RemovedBytes     int64
	MaintenanceCount int
	FailedCount      int
}

type CleanReminder struct {
	Kind      string
	AppName   string
	BundleID  string
	Count     int
	Bytes     int64
	Days      int
	CreatedAt int64
}

type CleanFailure struct {
	Name  string
	Path  string
	Error string
}

type CleanRunResult struct {
	// Observed data-volume change, never a claim about bytes reclaimed.
	// Omit if either measurement failed. Keep it out of persistent history.
	FreeChange       *int64 `json:",omitempty"`
	At               int64
	TrashedCount     int
	TrashedBytes     int64
	RemovedCount     int
	RemovedBytes     int64
	MaintenanceCount int
	FailedCount      int
	Failures         []CleanFailure
	Canceled         bool
}

type CleanState struct {
	Progress   uint64 `json:",omitempty"`
	Report     CleanReport
	Settings   CleanSettings
	History    []CleanHistoryEntry
	Pending    *CleanReminder
	LastResult *CleanRunResult
}

type cleanStore struct {
	WatchUninstall    bool
	PeriodicEnabled   bool
	PeriodicDays      int
	PeriodicEnabledAt int64
	LastCleanedAt     int64
	LastRemindedAt    int64
	Exclusions        []string
	Pending           *CleanReminder
	History           []CleanHistoryEntry
}

type cleanEngine struct {
	mu              sync.Mutex
	dir             string
	file            string
	env             cleanEnv
	report          CleanReport
	store           cleanStore
	lastResult      *CleanRunResult
	cancel          context.CancelFunc
	gen             uint64
	progress        uint64
	busy            bool
	ask             func(title, detail, label string) (bool, error)
	trash           func(string) error
	runPrivileged   func(context.Context, []PrivilegedOp, string) (PrivilegedResult, error)
	notifier        func(id, title, body string)
	notifSupported  func() bool
	watcher         *uninstallWatcher
	debounce        time.Duration
	exclusionLabels map[string]string
}

func validPeriodicDays(d int) bool {
	return d == 7 || d == 14 || d == 30
}

func newCleanEngine(dir string) *cleanEngine {
	ce := &cleanEngine{
		dir:             dir,
		exclusionLabels: map[string]string{},
		env:             defaultCleanEnv(),
		ask:             confirm,
		trash:           mygo.Shell.TrashItem,
		runPrivileged:   invokePrivilegedClean,
		debounce:        8 * time.Second,
		store:           cleanStore{PeriodicDays: 7},
	}
	if dir != "" {
		ce.file = filepath.Join(dir, "clean.json")
		if b, err := os.ReadFile(ce.file); err == nil {
			var doc cleanStore
			if json.Unmarshal(b, &doc) == nil {
				if !validPeriodicDays(doc.PeriodicDays) {
					doc.PeriodicDays = 7
				}
				if len(doc.Exclusions) > maxCleanExclusions {
					doc.Exclusions = doc.Exclusions[:maxCleanExclusions]
				}
				if len(doc.History) > maxCleanHistory {
					doc.History = doc.History[:maxCleanHistory]
				}
				rawExclusions := slices.Clone(doc.Exclusions)
				ce.store = doc
				// Migrate earlier plaintext paths without discarding the user's choices.
				for i, key := range doc.Exclusions {
					ce.exclusionLabels[exclusionKey(key)] = key
					ce.store.Exclusions[i] = exclusionKey(key)
				}
				if !slices.Equal(rawExclusions, ce.store.Exclusions) {
					_ = ce.persistLocked()
				}
			}
		}
	}
	return ce
}

func (ce *cleanEngine) stop() {
	ce.mu.Lock()
	cancel := ce.cancel
	w := ce.watcher
	ce.watcher = nil
	ce.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if w != nil {
		w.stop()
	}
}

func (ce *cleanEngine) persistLocked() error {
	if ce.file == "" {
		return nil
	}
	return writeJSON(ce.file, ce.store)
}

func exclusionKey(key string) string {
	if !filepath.IsAbs(key) {
		return key
	}
	hash := sha256.Sum256([]byte(filepath.Clean(key)))
	return "path:" + hex.EncodeToString(hash[:])
}

// Each scan owns its lookup map. Remember matched display names in memory only.
func isExcluded(exclusions map[string]bool, path string) bool {
	if len(exclusions) == 0 {
		return false
	}
	if exclusions[path] {
		return true
	}
	if exclusions[exclusionKey(path)] {
		exclusions[path] = true
		return true
	}
	return false
}

func (ce *cleanEngine) exclusionSetLocked() map[string]bool {
	set := make(map[string]bool, len(ce.store.Exclusions))
	for _, x := range ce.store.Exclusions {
		set[x] = true
	}
	return set
}

func (ce *cleanEngine) notificationsAvailable() bool {
	if ce.notifSupported != nil {
		return ce.notifSupported()
	}
	return false
}

func cloneReport(r CleanReport) CleanReport {
	out := r
	if len(r.Categories) > 0 {
		out.Categories = make([]CleanCategory, len(r.Categories))
		for i, c := range r.Categories {
			out.Categories[i] = c
			out.Categories[i].Items = slices.Clone(c.Items)
		}
	}
	return out
}

func recomputeReportTotals(r *CleanReport) {
	r.TotalBytes = 0
	r.SafeBytes = 0
	r.SkippedProtected = 0
	r.NeedFDA = false
	for i := range r.Categories {
		cat := &r.Categories[i]
		r.SkippedProtected += cat.Skipped
		r.NeedFDA = r.NeedFDA || cat.NeedFDA
		cat.Count = len(cat.Items)
		cat.TotalBytes = 0
		cat.SafeBytes = 0
		for _, it := range cat.Items {
			if it.Size > 0 {
				cat.TotalBytes += it.Size
				if it.Risk == "safe" && !it.Running {
					cat.SafeBytes += it.Size
				}
			}
		}
		r.TotalBytes += cat.TotalBytes
		r.SafeBytes += cat.SafeBytes
	}
}

func (ce *cleanEngine) state() CleanState {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	return ce.stateLocked()
}

func (ce *cleanEngine) stateLocked() CleanState {
	var pending *CleanReminder
	if ce.store.Pending != nil {
		p := *ce.store.Pending
		pending = &p
	}
	var last *CleanRunResult
	if ce.lastResult != nil {
		lr := *ce.lastResult
		lr.Failures = slices.Clone(ce.lastResult.Failures)
		last = &lr
	}
	labels := slices.Clone(ce.store.Exclusions)
	for i, key := range labels {
		if label := ce.exclusionLabels[key]; label != "" {
			labels[i] = label
		}
	}
	return CleanState{
		Progress: ce.progress,
		Report:   cloneReport(ce.report),
		Settings: CleanSettings{
			WatchUninstall:         ce.store.WatchUninstall,
			PeriodicEnabled:        ce.store.PeriodicEnabled,
			PeriodicDays:           ce.store.PeriodicDays,
			PeriodicEnabledAt:      ce.store.PeriodicEnabledAt,
			LastCleanedAt:          ce.store.LastCleanedAt,
			LastRemindedAt:         ce.store.LastRemindedAt,
			Exclusions:             labels,
			NotificationsSupported: ce.notificationsAvailable(),
		},
		History:    slices.Clone(ce.store.History),
		Pending:    pending,
		LastResult: last,
	}
}

func (ce *cleanEngine) pendingReminder() *CleanReminder {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	if ce.store.Pending == nil {
		return nil
	}
	p := *ce.store.Pending
	return &p
}

func (ce *cleanEngine) startScan(category string) error {
	if category != "" && !slices.Contains(cleanModules, category) {
		return errors.New("未知清理模块")
	}
	targets := cleanModules
	if category != "" {
		targets = []string{category}
	}
	ce.mu.Lock()
	if ce.busy {
		ce.mu.Unlock()
		return errors.New("正在执行清理，请稍候")
	}
	if ce.cancel != nil {
		ce.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ce.cancel = cancel
	ce.gen++
	ce.progress++
	gen := ce.gen
	excl := ce.exclusionSetLocked()

	// Carry over only completed modules. A canceled walk is never a usable
	// result, including when another single-module scan follows it.
	cats := make([]CleanCategory, len(cleanModules))
	for i, id := range cleanModules {
		cats[i] = CleanCategory{ID: id, Status: "unscanned"}
		if category == "" || category == id {
			cats[i].Status = "pending"
		} else if i < len(ce.report.Categories) {
			prev := ce.report.Categories[i]
			if prev.ID == id && (prev.Status == "done" || prev.Status == "error") {
				cats[i] = prev
			}
		}
	}
	ce.report = CleanReport{Phase: "扫描中", Current: targets[0], TotalModules: len(targets), Categories: cats}
	recomputeReportTotals(&ce.report)
	env := ce.env
	ce.mu.Unlock()

	go ce.runScan(ctx, gen, env, targets, excl)
	return nil
}

func (ce *cleanEngine) runScan(ctx context.Context, gen uint64, env cleanEnv, targets []string, excl map[string]bool) {
	var idx installedIndex
	if ctx.Err() == nil {
		switch targets[0] {
		case "junk", "leftovers", "launch":
			idx = buildInstalledIndex(ctx, env)
		case "browser", "developer":
			// Fixed cache locations need only the running-app protection.
			idx.runningIDs = runningBundleIDs(env)
		}
	}

	update := func(mutate func(*CleanReport)) bool {
		ce.mu.Lock()
		defer ce.mu.Unlock()
		if ce.gen != gen {
			return false
		}
		mutate(&ce.report)
		ce.progress++
		return true
	}

	for done, mod := range targets {
		if ctx.Err() != nil {
			break
		}
		if !update(func(r *CleanReport) {
			r.Current = mod
			for i := range r.Categories {
				if r.Categories[i].ID == mod {
					r.Categories[i].Status = "scanning"
				}
			}
		}) {
			return
		}

		var cat CleanCategory
		var modFDA bool
		switch mod {
		case "junk":
			cat, modFDA = scanJunk(ctx, env, idx, excl)
		case "leftovers":
			cat, modFDA = scanLeftovers(ctx, env, idx, excl)
		case "launch":
			cat, modFDA = scanLaunch(ctx, env, idx, excl)
		case "developer":
			cat, modFDA = scanDeveloper(ctx, env, idx, excl)
		case "browser":
			cat, modFDA = scanBrowser(ctx, env, idx, excl)
		case "snapshots":
			cat, modFDA = scanSnapshots(ctx, env, excl)
		case "trash_misc":
			cat, modFDA = scanTrashMisc(ctx, env, excl)
		case "maintenance":
			cat = scanMaintenance()
		}
		if ctx.Err() != nil {
			break
		}
		cat.NeedFDA = modFDA || (mod == "browser" && env.fdaProbe != nil && env.fdaProbe(env.home))
		cat.ScannedAt = env.now().Unix()
		// A stale UI must not act on a new file at a previously reviewed path.
		for i := range cat.Items {
			it := &cat.Items[i]
			it.ID = makeCleanItemID(mod, strconv.FormatUint(gen, 10), it.ID)
		}

		if !update(func(r *CleanReport) {
			if ctx.Err() != nil {
				return
			}
			mergeCleanCategory(r, cat)
			r.DoneModules = done + 1
			recomputeReportTotals(r)
		}) {
			return
		}
	}

	update(func(r *CleanReport) {
		r.Current = ""
		ce.cancel = nil
		for path := range excl {
			if filepath.IsAbs(path) {
				ce.exclusionLabels[exclusionKey(path)] = path
			}
		}
		if ctx.Err() != nil {
			r.Phase = "已取消"
			for i := range r.Categories {
				if r.Categories[i].Status == "scanning" || r.Categories[i].Status == "pending" {
					r.Categories[i].Status = "unscanned"
				}
			}
		} else {
			r.Phase = "完成"
			r.ScannedAt = env.now().Unix()
			r.Generation = gen
		}
	})
}

// A cache can also be inside a suspected leftover container. Prefer the
// narrower target so neither the size nor the action is counted twice.
func mergeCleanCategory(r *CleanReport, cat CleanCategory) {
	updated := make(map[string]bool, len(cat.Items))
	for _, it := range cat.Items {
		if it.Path != "" {
			updated[it.Path] = true
		}
	}
	parents := map[string]bool{}
	for i := range r.Categories {
		c := &r.Categories[i]
		if c.ID == cat.ID {
			*c = cat
		} else {
			// Rescans can reclassify a path between modules.
			c.Items = slices.DeleteFunc(c.Items, func(it CleanItem) bool { return updated[it.Path] })
		}
		for _, it := range c.Items {
			for p := filepath.Dir(it.Path); p != filepath.Dir(p) && !parents[p]; p = filepath.Dir(p) {
				parents[p] = true
			}
		}
	}
	for i := range r.Categories {
		c := &r.Categories[i]
		c.Items = slices.DeleteFunc(c.Items, func(it CleanItem) bool { return parents[it.Path] })
	}
}

func (ce *cleanEngine) stopScan() {
	ce.mu.Lock()
	cancel := ce.cancel
	ce.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (ce *cleanEngine) findItemLocked(id string) (CleanItem, bool) {
	for _, cat := range ce.report.Categories {
		for _, it := range cat.Items {
			if it.ID == id {
				return it, true
			}
		}
	}
	return CleanItem{}, false
}

func formatBytesShort(n int64) string {
	if n < 0 {
		return "—"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 || v > 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func summarizeCleanSelection(trashItems, directItems []CleanItem) string {
	var parts []string
	appendGroup := func(label string, items []CleanItem) {
		if len(items) == 0 {
			return
		}
		var total int64
		var lines []string
		privileged, known := false, true
		for i, it := range items {
			privileged = privileged || it.Privileged
			known = known && it.Size >= 0
			total += max(it.Size, 0)
			if i < 5 {
				name := it.Path
				if name == "" || it.Action == "maintenance" {
					name = tr(it.Name)
				}
				lines = append(lines, strings.Map(func(r rune) rune {
					if r < ' ' || r == '\u2028' || r == '\u2029' {
						return ' '
					}
					return r
				}, name))
			}
		}
		if len(items) > len(lines) {
			lines = append(lines, fmt.Sprintf("… (+%d)", len(items)-len(lines)))
		}
		header := fmt.Sprintf("%s (%d)", label, len(items))
		if known {
			header += " · " + formatBytesShort(total)
		}
		if privileged {
			header += " · " + tr("需管理员授权")
		}
		parts = append(parts, header+"\n"+strings.Join(lines, "\n"))
	}
	var removal, empty, snapshots, maintenance []CleanItem
	for _, it := range directItems {
		switch it.Action {
		case "empty_trash":
			empty = append(empty, it)
		case "snapshot":
			snapshots = append(snapshots, it)
		case "maintenance":
			maintenance = append(maintenance, it)
		default:
			removal = append(removal, it)
		}
	}
	// Keep irreversible actions visible even when many files are selected.
	appendGroup(tr("永久清空原有废纸篓"), empty)
	appendGroup(tr("永久删除")+" · "+tr("本地时间机器快照"), snapshots)
	appendGroup(tr("永久删除"), removal)
	appendGroup(tr("系统维护任务"), maintenance)
	appendGroup(tr("可从废纸篓还原"), trashItems)
	if len(trashItems) > 0 {
		parts = append(parts, tr("移入废纸篓仍会占用空间，清空后才可能释放。"))
	}
	return strings.Join(parts, "\n\n")
}

func isValidTrashChildName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsRune(name, '/')
}

func verifyUserCleanItem(it CleanItem, env cleanEnv) bool {
	p := it.Path
	if p == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return false
	}
	if isProtectedSegment(filepath.Base(p)) &&
		!(it.Category == "browser" && p == filepath.Join(env.home, "Library/Caches/com.apple.Safari")) &&
		!(it.Category == "developer" && p == filepath.Join(env.home, "Library/Caches/com.apple.dt.Xcode")) {
		return false
	}
	parent := filepath.Dir(p)
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != parent || !localPath(parent) {
		return false
	}
	if !(env.home != "" && strings.HasPrefix(p, env.home+"/")) && parent != env.tmpDir && parent != env.varTmpDir {
		return false
	}
	if !it.validTarget(env) {
		return false
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if it.ReasonKey != "失效的替身或链接" {
			return false
		}
		_, statErr := os.Stat(p)
		return os.IsNotExist(statErr)
	}
	return (fi.IsDir() || fi.Mode().IsRegular()) && localPath(p)
}

func (ce *cleanEngine) runClean(ids []string, allowPro func() error) (CleanRunResult, error) {
	if len(ids) == 0 {
		return CleanRunResult{}, errors.New("请选择要清理的项目")
	}
	if len(ids) > maxCleanBatch {
		return CleanRunResult{}, errors.New("单次清理项目过多")
	}

	ce.mu.Lock()
	if ce.busy {
		ce.mu.Unlock()
		return CleanRunResult{}, errors.New("正在执行清理，请稍候")
	}
	if ce.report.Phase != "完成" {
		ce.mu.Unlock()
		return CleanRunResult{}, errors.New("请等待扫描完成后再操作")
	}
	var selected []CleanItem
	seen := map[string]bool{}
	paths := map[string]bool{}
	needsPro := false
	for _, id := range ids {
		if seen[id] {
			continue
		}
		it, ok := ce.findItemLocked(id)
		if !ok {
			ce.mu.Unlock()
			return CleanRunResult{}, errors.New("所选项目已变化，请重新扫描")
		}
		if it.Path != "" {
			if paths[it.Path] {
				ce.mu.Unlock()
				return CleanRunResult{}, errCleanChanged
			}
			paths[it.Path] = true
		}
		if it.Running {
			ce.mu.Unlock()
			return CleanRunResult{}, errors.New("正在运行的应用缓存不可直接清理")
		}
		if it.Pro {
			needsPro = true
		}
		seen[id] = true
		selected = append(selected, it)
	}
	for path := range paths {
		for parent := filepath.Dir(path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if paths[parent] {
				ce.mu.Unlock()
				return CleanRunResult{}, errCleanChanged
			}
		}
	}
	ask := ce.ask
	trashFn := ce.trash
	privFn := ce.runPrivileged
	env := ce.env
	ce.busy = true
	ce.mu.Unlock()
	defer func() {
		ce.mu.Lock()
		ce.busy = false
		ce.mu.Unlock()
	}()

	if needsPro && allowPro != nil {
		if err := allowPro(); err != nil {
			return CleanRunResult{}, err
		}
	}

	var trashItems, directItems []CleanItem
	for _, it := range selected {
		if it.Action == "trash" {
			trashItems = append(trashItems, it)
		} else {
			directItems = append(directItems, it)
		}
	}
	if ask != nil {
		ok, err := ask("执行深度清理？", summarizeCleanSelection(trashItems, directItems), "确认清理")
		if err != nil {
			return CleanRunResult{}, err
		}
		if !ok {
			return CleanRunResult{Canceled: true}, nil
		}
	}

	// Authorization and privileged work precede every user-space mutation.
	if needsPro && allowPro != nil {
		if err := allowPro(); err != nil {
			return CleanRunResult{}, err
		}
	}
	ctx := context.Background()
	uidDomain := "gui/" + strconv.Itoa(env.uid)
	var privOps []PrivilegedOp
	var privItems []CleanItem
	var owners []string
	for _, it := range selected {
		if !it.Privileged {
			continue
		}
		privItems = append(privItems, it)
		switch it.Action {
		case "remove":
			if !it.validTarget(env) {
				return CleanRunResult{}, errCleanChanged
			}
			owners = append(owners, it.owners...)
			op := PrivilegedOp{ID: it.ID, Kind: "remove_path", Path: it.Path, Identity: it.identity, Owners: it.owners}
			if it.LaunchState == "broken" {
				op.MissingProgram = it.Program
			}
			privOps = append(privOps, op)
		case "snapshot":
			privOps = append(privOps, PrivilegedOp{
				ID: it.ID, Kind: "delete_local_snapshot", Snapshot: it.Target,
			})
		case "maintenance":
			privOps = append(privOps, PrivilegedOp{
				ID: it.ID, Kind: it.Target,
			})
		}
	}

	result := CleanRunResult{At: env.now().Unix()}
	volume, before, measured := dataVolumeSpace()
	succeeded := map[string]bool{}
	recordFail := func(it CleanItem, err error) {
		result.FailedCount++
		result.Failures = append(result.Failures, CleanFailure{
			Name:  it.Name,
			Path:  it.Path,
			Error: err.Error(),
		})
	}

	if len(privOps) > 0 {
		if err := checkRunningOwners(owners, env.runningIDs); err != nil {
			return CleanRunResult{}, err
		}
		if privFn == nil {
			return CleanRunResult{Canceled: true}, errors.New("管理员执行服务不可用")
		}
		privRes, err := privFn(ctx, privOps, tr("Menvia 需要管理员权限以完成系统级深度清理。"))
		if err != nil {
			if errors.Is(err, errAdminCanceled) {
				return CleanRunResult{Canceled: true}, errAdminCanceled
			}
			return CleanRunResult{}, err
		}
		entryByID := make(map[string]PrivilegedEntry, len(privRes.Entries))
		for _, e := range privRes.Entries {
			entryByID[e.ID] = e
		}
		for _, it := range privItems {
			e, ok := entryByID[it.ID]
			if !ok {
				recordFail(it, errors.New("系统未返回操作结果"))
				continue
			}
			if !e.OK {
				recordFail(it, errors.New(e.Error))
				continue
			}
			succeeded[it.ID] = true
			if it.Action == "maintenance" {
				result.MaintenanceCount++
			} else {
				result.RemovedCount++
				if it.Size > 0 {
					result.RemovedBytes += it.Size
				}
			}
		}
	}

	for _, it := range directItems {
		if it.Action != "empty_trash" {
			continue
		}
		if it.Path != filepath.Join(env.home, ".Trash") || it.trash == nil {
			recordFail(it, errCleanChanged)
			continue
		}
		if err := it.trash.empty(it.Path); err != nil {
			recordFail(it, err)
			continue
		}
		succeeded[it.ID] = true
		result.RemovedCount++
		result.RemovedBytes += it.Size
	}

	for _, it := range trashItems {
		if !verifyUserCleanItem(it, env) {
			recordFail(it, errCleanChanged)
			continue
		}
		if err := checkRunningOwners(it.owners, env.runningIDs); err != nil {
			recordFail(it, err)
			continue
		}
		var err error
		if it.Category == "launch" && filepath.Dir(it.Path) == filepath.Join(env.home, "Library/LaunchAgents") {
			err = withServiceUnloaded(uidDomain, it.Path, func(name string, args ...string) ([]byte, error) {
				if env.runCmd == nil {
					return nil, errors.New("系统命令不可用")
				}
				return env.runCmd(ctx, name, args...)
			}, func() error {
				if !verifyUserCleanItem(it, env) {
					return errCleanChanged
				}
				return trashFn(it.Path)
			})
		} else {
			err = trashFn(it.Path)
		}
		if err != nil {
			recordFail(it, err)
			continue
		}
		succeeded[it.ID] = true
		result.TrashedCount++
		if it.Size > 0 {
			result.TrashedBytes += it.Size
		}
	}

	// User-space maintenance runs last.
	for _, it := range directItems {
		if it.Privileged || it.Action != "maintenance" {
			continue
		}
		if env.runCmd == nil {
			recordFail(it, errors.New("系统命令不可用"))
			continue
		}
		var err error
		switch it.Target {
		case "ql_cache":
			_, err = env.runCmd(ctx, "/usr/bin/qlmanage", "-r", "cache")
		case "rebuild_launch_services":
			_, err = env.runCmd(ctx, "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-gc", "-seed", "-r", "-apps", "local,user")
		default:
			err = errors.New("未知维护任务")
		}
		if err != nil {
			recordFail(it, err)
		} else {
			succeeded[it.ID] = true
			result.MaintenanceCount++
		}
	}

	if total, after, ok := dataVolumeSpace(); ok && measured && volume == total {
		change := after - before
		result.FreeChange = &change
	}
	ce.mu.Lock()
	defer ce.mu.Unlock()
	for i := range ce.report.Categories {
		ce.report.Categories[i].Items = slices.DeleteFunc(slices.Clone(ce.report.Categories[i].Items), func(it CleanItem) bool {
			// Moving files invalidates any earlier snapshot of the Trash.
			return succeeded[it.ID] || (result.TrashedCount > 0 && it.Action == "empty_trash")
		})
	}
	recomputeReportTotals(&ce.report)

	entry := CleanHistoryEntry{
		At:               result.At,
		TrashedCount:     result.TrashedCount,
		TrashedBytes:     result.TrashedBytes,
		RemovedCount:     result.RemovedCount,
		RemovedBytes:     result.RemovedBytes,
		MaintenanceCount: result.MaintenanceCount,
		FailedCount:      result.FailedCount,
	}
	if entry.TrashedCount > 0 || entry.RemovedCount > 0 || entry.MaintenanceCount > 0 || entry.FailedCount > 0 {
		ce.store.History = append([]CleanHistoryEntry{entry}, ce.store.History...)
		if len(ce.store.History) > maxCleanHistory {
			ce.store.History = ce.store.History[:maxCleanHistory]
		}
		if entry.TrashedCount+entry.RemovedCount+entry.MaintenanceCount > 0 {
			ce.store.LastCleanedAt = result.At
		}
	}
	if ce.store.Pending != nil {
		switch ce.store.Pending.Kind {
		case "periodic":
			if result.TrashedCount > 0 || result.RemovedCount > 0 || result.MaintenanceCount > 0 {
				ce.store.Pending = nil
			}
		case "uninstall":
			bid := ce.store.Pending.BundleID
			excl := ce.exclusionSetLocked()
			cnt, _ := findLeftoversForBundle(ctx, ce.env, bid, excl)
			if cnt == 0 {
				ce.store.Pending = nil
			}
		}
	}
	lr := result
	lr.Failures = slices.Clone(result.Failures)
	ce.lastResult = &lr
	_ = ce.persistLocked()
	return result, nil
}

func (ce *cleanEngine) toggleLaunchItem(id string, enable bool) error {
	ce.mu.Lock()
	if ce.busy || ce.report.Phase == "扫描中" {
		ce.mu.Unlock()
		return errors.New("扫描或清理正在进行中")
	}
	ce.busy = true
	defer func() {
		ce.mu.Lock()
		ce.busy = false
		ce.mu.Unlock()
	}()
	it, ok := ce.findItemLocked(id)
	ask := ce.ask
	privFn := ce.runPrivileged
	env := ce.env
	ce.mu.Unlock()
	if !ok || it.Category != "launch" || !it.CanToggle || !isValidSystemLabel(it.Label) {
		return errors.New("该项目不支持切换状态")
	}
	if ask != nil {
		title := "停用后台启动项？"
		btn := "停用"
		if enable {
			title = "重新启用后台启动项？"
			btn = "启用"
		}
		yes, err := ask(title, it.Label+"\n"+it.Path, btn)
		if err != nil || !yes {
			return err
		}
	}

	ctx := context.Background()
	if !it.validTarget(env) || !checkExistingPath(it.Path) {
		return errCleanChanged
	}
	if strings.Contains(it.Path, "/LaunchDaemons/") {
		if privFn == nil {
			return errors.New("管理员执行服务不可用")
		}
		kind := "disable_system_service"
		if enable {
			kind = "enable_system_service"
		}
		res, err := privFn(ctx, []PrivilegedOp{{ID: it.ID, Kind: kind, Path: it.Path, Label: it.Label, Identity: it.identity}}, tr("Menvia 需要管理员权限以调整系统后台服务状态。"))
		if err != nil {
			return err
		}
		if len(res.Entries) != 1 || res.Entries[0].ID != it.ID {
			return errors.New("系统未返回操作结果")
		}
		if !res.Entries[0].OK {
			return errors.New(res.Entries[0].Error)
		}
	} else {
		domain := "gui/" + strconv.Itoa(env.uid)
		if env.runCmd == nil {
			return errors.New("系统命令不可用")
		}
		if err := setServiceEnabled(domain, it.Path, it.Label, enable, func(name string, args ...string) ([]byte, error) {
			return env.runCmd(ctx, name, args...)
		}); err != nil {
			return err
		}
	}

	ce.mu.Lock()
	for i := range ce.report.Categories {
		if ce.report.Categories[i].ID != "launch" {
			continue
		}
		for j := range ce.report.Categories[i].Items {
			if ce.report.Categories[i].Items[j].ID == id {
				if enable {
					ce.report.Categories[i].Items[j].LaunchState = "active"
					ce.report.Categories[i].Items[j].ReasonKey = "第三方后台代理"
				} else {
					ce.report.Categories[i].Items[j].LaunchState = "disabled"
					ce.report.Categories[i].Items[j].ReasonKey = "已停用的后台代理"
				}
			}
		}
	}
	ce.mu.Unlock()
	return nil
}

func (ce *cleanEngine) revealItem(id string) error {
	ce.mu.Lock()
	it, ok := ce.findItemLocked(id)
	ce.mu.Unlock()
	if !ok || it.Path == "" {
		return errors.New("找不到目标文件")
	}
	if _, err := os.Lstat(it.Path); err != nil {
		return err
	}
	mygo.Shell.ShowItemInFolder(it.Path)
	return nil
}

func (ce *cleanEngine) ignoreItem(id string) error {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	if ce.busy || ce.report.Phase == "扫描中" {
		return errors.New("扫描或清理正在进行中")
	}
	it, ok := ce.findItemLocked(id)
	if !ok || it.ExcludeKey == "" {
		return errors.New("该项目不支持加入忽略列表")
	}
	prevExcl := slices.Clone(ce.store.Exclusions)
	key := exclusionKey(it.ExcludeKey)
	if !slices.Contains(ce.store.Exclusions, key) {
		if len(ce.store.Exclusions) >= maxCleanExclusions {
			return errors.New("忽略列表已达上限")
		}
		ce.store.Exclusions = append(ce.store.Exclusions, key)
		if err := ce.persistLocked(); err != nil {
			ce.store.Exclusions = prevExcl
			return err
		}
	}
	ce.exclusionLabels[key] = it.ExcludeKey
	for i := range ce.report.Categories {
		ce.report.Categories[i].Items = slices.DeleteFunc(slices.Clone(ce.report.Categories[i].Items), func(x CleanItem) bool {
			return x.ExcludeKey == it.ExcludeKey
		})
	}
	recomputeReportTotals(&ce.report)
	return nil
}

func (ce *cleanEngine) restoreIgnore(key string) error {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	key = exclusionKey(key)
	if ce.busy || ce.report.Phase == "扫描中" {
		return errors.New("扫描或清理正在进行中")
	}
	prev := slices.Clone(ce.store.Exclusions)
	next := slices.DeleteFunc(slices.Clone(ce.store.Exclusions), func(x string) bool { return x == key })
	if len(next) == len(prev) {
		return nil
	}
	ce.store.Exclusions = next
	if err := ce.persistLocked(); err != nil {
		ce.store.Exclusions = prev
		return err
	}
	delete(ce.exclusionLabels, key)
	return nil
}

func (ce *cleanEngine) clearHistory() error {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	prevHist := slices.Clone(ce.store.History)
	ce.store.History = nil
	if err := ce.persistLocked(); err != nil {
		ce.store.History = prevHist
		return err
	}
	ce.lastResult = nil
	return nil
}

func (ce *cleanEngine) dismissReminder() error {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	if ce.store.Pending == nil {
		return nil
	}
	prev := ce.store.Pending
	ce.store.Pending = nil
	if err := ce.persistLocked(); err != nil {
		ce.store.Pending = prev
		return err
	}
	return nil
}

func (ce *cleanEngine) saveSettings(watchUninstall, periodicEnabled bool, periodicDays int, pro bool, requirePro func() error) error {
	if !validPeriodicDays(periodicDays) {
		return errors.New("提醒周期无效")
	}
	ce.mu.Lock()
	enablingWatch := watchUninstall && !ce.store.WatchUninstall
	enablingPeriodic := periodicEnabled && !ce.store.PeriodicEnabled
	ce.mu.Unlock()
	if (enablingWatch || enablingPeriodic) && requirePro != nil {
		if err := requirePro(); err != nil {
			return err
		}
	}

	ce.mu.Lock()
	prev := ce.store
	ce.store.WatchUninstall = watchUninstall
	ce.store.PeriodicEnabled = periodicEnabled
	ce.store.PeriodicDays = periodicDays
	if enablingPeriodic {
		ce.store.PeriodicEnabledAt = ce.env.now().Unix()
	}
	if err := ce.persistLocked(); err != nil {
		ce.store = prev
		ce.mu.Unlock()
		return err
	}
	ce.mu.Unlock()
	ce.syncReminders(pro)
	return nil
}

// Control RPC bindings.
func (c *Control) CleanState() CleanState {
	if c.clean == nil {
		return CleanState{Settings: CleanSettings{PeriodicDays: 7}}
	}
	return c.clean.state()
}

// Only timer polls may skip an unchanged scan. Explicit refreshes always read the full state.
func (c *Control) CleanScanUpdate(progress uint64) *CleanState {
	ce := c.clean
	if ce == nil {
		state := c.CleanState()
		return &state
	}
	ce.mu.Lock()
	defer ce.mu.Unlock()
	if ce.report.Phase == "扫描中" && ce.progress == progress {
		return nil
	}
	state := ce.stateLocked()
	return &state
}

func (c *Control) StartCleanScan(category string) error {
	return c.clean.startScan(category)
}

func (c *Control) StopCleanScan() {
	if c.clean != nil {
		c.clean.stopScan()
	}
}

func (c *Control) RunClean(ids []string) (CleanRunResult, error) {
	return c.clean.runClean(ids, c.requirePro)
}

func (c *Control) ToggleLaunchItem(id string, enable bool) error {
	if err := c.requirePro(); err != nil {
		return err
	}
	return c.clean.toggleLaunchItem(id, enable)
}

func (c *Control) RevealCleanItem(id string) error {
	return c.clean.revealItem(id)
}

func (c *Control) SaveCleanSettings(watchUninstall, periodicEnabled bool, periodicDays int) error {
	err := c.clean.saveSettings(watchUninstall, periodicEnabled, periodicDays, c.allowPro(), c.requirePro)
	if err == nil {
		c.notifyWake()
	}
	return err
}

func (c *Control) IgnoreCleanItem(id string) error {
	return c.clean.ignoreItem(id)
}

func (c *Control) RestoreCleanIgnore(key string) error {
	return c.clean.restoreIgnore(key)
}

func (c *Control) ClearCleanHistory() error {
	return c.clean.clearHistory()
}

func (c *Control) DismissCleanReminder() error {
	return c.clean.dismissReminder()
}
