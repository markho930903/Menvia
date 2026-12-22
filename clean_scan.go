package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"github.com/markho930903/Menvia/internal/mac"
)

var cleanModules = []string{
	"junk",
	"leftovers",
	"launch",
	"developer",
	"browser",
	"snapshots",
	"trash_misc",
	"maintenance",
}

type CleanItem struct {
	ID          string
	Category    string
	Name        string
	Path        string
	Target      string
	ExcludeKey  string
	Risk        string // "safe" | "review" | "caution"
	Confidence  string // "high" | "low" | ""
	Scope       string // "user" | "system"
	Action      string // "trash" | "remove" | "snapshot" | "empty_trash" | "maintenance"
	ReasonKey   string
	Label       string
	Program     string
	LaunchState string // "broken" | "orphaned" | "active" | "disabled"
	Size        int64
	ModTime     int64
	Count       int
	Running     bool
	Pro         bool
	Privileged  bool
	CanToggle   bool
	Old         bool
	identity    fileStamp
	owners      []string
	trash       *trashSnapshot
}

type CleanCategory struct {
	ID         string
	Status     string // "unscanned" | "pending" | "scanning" | "done" | "error"
	Error      string
	Count      int
	Skipped    int
	TotalBytes int64
	SafeBytes  int64
	Items      []CleanItem
	Truncated  bool
	NeedFDA    bool
	ScannedAt  int64
}

type CleanReport struct {
	Generation       uint64
	Phase            string // "" | "扫描中" | "完成" | "已取消" | "失败"
	Current          string
	Error            string
	ScannedAt        int64
	DoneModules      int
	TotalModules     int
	SkippedProtected int
	NeedFDA          bool
	TotalBytes       int64
	SafeBytes        int64
	Categories       []CleanCategory
}

type cleanEnv struct {
	home           string
	systemLib      string
	tmpDir         string
	varTmpDir      string
	darwinCacheDir string
	appRoots       []string
	watchDirs      []string
	now            func() time.Time
	uid            int
	maxWalkFiles   int
	runningIDs     func() ([]string, error)
	inspectPlists  func([]string) (map[string]mac.PlistMeta, error)
	brokenAliases  func([]string) ([]string, error)
	bundleSignings func([]string) (map[string]mac.BundleSigning, error)
	runCmd         func(ctx context.Context, name string, args ...string) ([]byte, error)
	mdfind         func(ctx context.Context) []string
	fdaProbe       func(home string) bool
}

func darwinUserCacheDir() string {
	if out, err := exec.Command("/usr/bin/getconf", "DARWIN_USER_CACHE_DIR").Output(); err == nil {
		if dir := strings.TrimSpace(string(out)); dir != "" {
			return filepath.Clean(dir)
		}
	}
	tmp := filepath.Clean(os.TempDir())
	return filepath.Join(filepath.Dir(tmp), "C")
}

func defaultCleanEnv() cleanEnv {
	home, _ := os.UserHomeDir()
	return cleanEnv{
		home:           home,
		systemLib:      "/Library",
		tmpDir:         "/private/tmp",
		varTmpDir:      "/private/var/tmp",
		darwinCacheDir: darwinUserCacheDir(),
		appRoots: []string{
			"/Applications",
			filepath.Join(home, "Applications"),
			"/System/Applications",
			"/System/Library/CoreServices",
			"/System/Cryptexes/App/System/Applications",
		},
		watchDirs: []string{
			"/Applications",
			filepath.Join(home, "Applications"),
		},
		now:            time.Now,
		uid:            os.Getuid(),
		maxWalkFiles:   50000,
		runningIDs:     mac.RunningIDs,
		inspectPlists:  mac.InspectPlists,
		brokenAliases:  mac.BrokenAliases,
		bundleSignings: mac.BundleSignings,
		runCmd: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
		mdfind:   defaultMdfindApps,
		fdaProbe: defaultFDAProbe,
	}
}

func defaultMdfindApps(ctx context.Context) []string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "/usr/bin/mdfind", "-onlyin", "/", "kMDItemContentType == 'com.apple.application-bundle'").Output()
	if err != nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimSpace(line)
		if p == "" || !strings.HasSuffix(p, ".app") || strings.Contains(p, "/.Trash/") ||
			strings.Contains(p, "/CoreSimulator/") || strings.HasPrefix(p, "/Volumes/") {
			continue
		}
		paths = append(paths, p)
	}
	return paths
}

func defaultFDAProbe(home string) bool {
	if home == "" {
		return false
	}
	need := false
	for _, rel := range []string{"Library/Safari", "Library/Mail"} {
		p := filepath.Join(home, rel)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if _, err := os.ReadDir(p); os.IsPermission(err) {
			need = true
		}
	}
	return need
}

func makeCleanItemID(category, action, target string) string {
	sum := sha256.Sum256([]byte(category + "|" + action + "|" + target))
	return hex.EncodeToString(sum[:12])
}

func cleanItem(category, name, path, target, excludeKey, risk, scope, action, reasonKey string, size int64) CleanItem {
	idTarget := target
	if idTarget == "" {
		idTarget = path
	}
	// Only reversible, low-risk files are eligible for the default selection.
	if risk == "safe" && (action != "trash" || category == "launch") {
		risk = "review"
	}
	item := CleanItem{
		ID:         makeCleanItemID(category, action, idTarget),
		Category:   category,
		Name:       name,
		Path:       path,
		Target:     target,
		ExcludeKey: excludeKey,
		Risk:       risk,
		Scope:      scope,
		Action:     action,
		ReasonKey:  reasonKey,
		Size:       size,
	}
	if action == "trash" || action == "remove" {
		item.identity = stampPath(path)
	}
	return item
}

func safePathSize(ctx context.Context, root string, maxFiles int) (size int64, count int, skipped int, truncated bool) {
	// Reject symlinked intermediate folders before traversing a cache.
	parent := filepath.Dir(root)
	if resolved, err := filepath.EvalSymlinks(parent); err != nil || resolved != parent {
		return 0, 0, 1, false
	}
	fi, err := os.Lstat(root)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !localPath(root) {
		return 0, 0, 1, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Flags&0x40000000 != 0 {
		return 0, 0, 1, false
	}
	if !fi.IsDir() {
		if fi.Mode().IsRegular() {
			return fi.Size(), 1, 0, false
		}
		return 0, 0, 1, false
	}
	volume := st.Dev
	seen := map[[2]uint64]bool{}
	walked := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			skipped++
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			skipped++
			return nil
		}
		info, err := d.Info()
		if err != nil {
			skipped++
			return nil
		}
		fst, ok := info.Sys().(*syscall.Stat_t)
		if !ok || fst.Dev != volume || fst.Flags&0x40000000 != 0 {
			skipped++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		walked++
		if maxFiles > 0 && walked > maxFiles {
			truncated = true
			return filepath.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			skipped++
			return nil
		}
		if fst.Nlink > 1 {
			k := [2]uint64{uint64(fst.Dev), fst.Ino}
			if seen[k] {
				return nil
			}
			seen[k] = true
		}
		size += info.Size()
		count++
		return nil
	})
	return size, count, skipped, truncated
}

type installedIndex struct {
	appPaths   map[string]bool
	bundleIDs  map[string]bool
	runningIDs map[string]bool
	names      map[string]bool
	nameOwners map[string][]string
	idPrefixes map[string]bool
	vendors    map[string]bool
	appGroups  map[string]bool
	teamIDs    map[string]bool
	launchBins []string
	launchIDs  map[string]bool
}

func normalizeAppName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSuffix(s, ".app")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var reverseDNSPattern = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9]*(\.[A-Za-z0-9][-A-Za-z0-9_]*)+$`)

func isReverseDNS(name string) bool {
	if !reverseDNSPattern.MatchString(name) {
		return false
	}
	lower := strings.ToLower(name)
	for _, ext := range []string{".log", ".txt", ".db", ".sqlite", ".sqlite3", ".json", ".xml", ".tmp", ".bak", ".dmg", ".pkg", ".zip", ".bin", ".dat", ".xip"} {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	parts := strings.Split(lower, ".")
	if len(parts) < 2 {
		return false
	}
	// Require typical TLD-like prefix or 3+ segments to avoid matching "foo.bar" filenames.
	if len(parts) >= 3 {
		return true
	}
	return slices.Contains([]string{"com", "org", "net", "io", "dev", "app", "co", "ai", "ru", "cn", "jp", "de", "uk", "edu", "gov", "local", "me"}, parts[0])
}

func addBundleToIndex(idx *installedIndex, id, name, appPath string) {
	if id != "" {
		lower := strings.ToLower(id)
		idx.bundleIDs[lower] = true
		parts := strings.Split(lower, ".")
		if len(parts) >= 2 {
			idx.idPrefixes[parts[0]+"."+parts[1]] = true
			if parts[1] != "" && len(parts[1]) > 2 {
				idx.vendors[parts[1]] = true
			}
		}
	}
	for _, n := range []string{name, strings.TrimSuffix(filepath.Base(appPath), ".app")} {
		if norm := normalizeAppName(n); len(norm) >= 2 {
			idx.names[norm] = true
			if id != "" && idx.nameOwners != nil && !slices.Contains(idx.nameOwners[norm], id) {
				idx.nameOwners[norm] = append(idx.nameOwners[norm], id)
			}
		}
	}
}

func collectBundlesInApp(root string, depth int, plists *[]string, bundleApps *[]string) {
	if depth > 2 {
		return
	}
	for _, sub := range []string{
		"Contents/Applications",
		"Contents/Helpers",
		"Contents/Library/LoginItems",
		"Contents/PlugIns",
		"Contents/XPCServices",
	} {
		entries, err := os.ReadDir(filepath.Join(root, sub))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".app") && !strings.HasSuffix(name, ".appex") {
				continue
			}
			child := filepath.Join(root, sub, name)
			infoPlist := filepath.Join(child, "Contents", "Info.plist")
			if _, err := os.Stat(infoPlist); err == nil {
				*plists = append(*plists, infoPlist)
				*bundleApps = append(*bundleApps, child)
			}
			if strings.HasSuffix(name, ".app") {
				collectBundlesInApp(child, depth+1, plists, bundleApps)
			}
		}
	}
}

func runningBundleIDs(env cleanEnv) map[string]bool {
	ids := map[string]bool{}
	if env.runningIDs != nil {
		running, _ := env.runningIDs()
		for _, id := range running {
			if id != "" {
				ids[strings.ToLower(id)] = true
			}
		}
	}
	return ids
}

func buildInstalledIndex(ctx context.Context, env cleanEnv) installedIndex {
	idx := installedIndex{
		appPaths:   map[string]bool{},
		bundleIDs:  map[string]bool{},
		nameOwners: map[string][]string{},
		names:      map[string]bool{},
		idPrefixes: map[string]bool{},
		vendors:    map[string]bool{},
		appGroups:  map[string]bool{},
		teamIDs:    map[string]bool{},
		launchIDs:  map[string]bool{},
	}
	seenApps := map[string]bool{}
	var topApps []string
	var plistPaths []string
	var allBundlePaths []string

	recordApp := func(appPath string) {
		appPath = filepath.Clean(appPath)
		if ctx.Err() != nil || seenApps[appPath] {
			return
		}
		if fi, err := os.Lstat(appPath); err != nil || !fi.IsDir() {
			return
		}
		seenApps[appPath] = true
		idx.appPaths[appPath] = true
		if resolved, err := filepath.EvalSymlinks(appPath); err == nil {
			idx.appPaths[resolved] = true
		}
		infoPlist := filepath.Join(appPath, "Contents", "Info.plist")
		if _, err := os.Stat(infoPlist); err == nil {
			plistPaths = append(plistPaths, infoPlist)
			allBundlePaths = append(allBundlePaths, appPath)
		}
		if !strings.HasPrefix(appPath, "/System/") {
			topApps = append(topApps, appPath)
		}
		collectBundlesInApp(appPath, 0, &plistPaths, &allBundlePaths)
	}

	var scanRoot func(dir string, depth int)
	scanRoot = func(dir string, depth int) {
		if depth > 2 || ctx.Err() != nil {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if strings.HasSuffix(e.Name(), ".app") {
				recordApp(p)
				continue
			}
			if e.IsDir() && depth < 2 {
				scanRoot(p, depth+1)
			}
		}
	}
	for _, root := range env.appRoots {
		scanRoot(root, 0)
	}
	if env.mdfind != nil {
		for _, p := range env.mdfind(ctx) {
			recordApp(p)
		}
	}

	if env.inspectPlists != nil && len(plistPaths) > 0 {
		for i := 0; i < len(plistPaths) && ctx.Err() == nil; i += 300 {
			end := min(len(plistPaths), i+300)
			if metas, err := env.inspectPlists(plistPaths[i:end]); err == nil {
				for _, p := range plistPaths[i:end] {
					meta := metas[p]
					appDir := filepath.Dir(filepath.Dir(p))
					name := meta.DisplayName
					if name == "" {
						name = meta.BundleName
					}
					addBundleToIndex(&idx, meta.BundleID, name, appDir)
				}
			}
		}
	}
	for _, appPath := range allBundlePaths {
		if norm := normalizeAppName(filepath.Base(appPath)); len(norm) >= 2 {
			idx.names[norm] = true
		}
	}
	idx.runningIDs = runningBundleIDs(env)
	for id := range idx.runningIDs {
		addBundleToIndex(&idx, id, "", "")
	}
	if env.bundleSignings != nil && len(topApps) > 0 {
		for i := 0; i < len(topApps) && ctx.Err() == nil; i += 200 {
			end := min(len(topApps), i+200)
			if signs, err := env.bundleSignings(topApps[i:end]); err == nil {
				for _, s := range signs {
					if s.TeamID != "" {
						idx.teamIDs[strings.ToLower(s.TeamID)] = true
					}
					for _, g := range s.AppGroups {
						idx.appGroups[strings.ToLower(g)] = true
					}
				}
			}
		}
	}
	// Record existing non-broken LaunchAgents/Daemons so active daemons' support dirs are not treated as leftovers.
	var launchPaths []string
	for _, dir := range launchDirs(env) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".plist") && !isProtectedID(strings.TrimSuffix(e.Name(), ".plist")) {
				launchPaths = append(launchPaths, filepath.Join(dir, e.Name()))
			}
		}
	}
	if env.inspectPlists != nil && len(launchPaths) > 0 {
		if metas, err := env.inspectPlists(launchPaths); err == nil {
			for _, meta := range metas {
				prog := plistProgram(meta)
				if prog != "" && filepath.IsAbs(prog) {
					if _, err := os.Stat(prog); err == nil {
						idx.launchBins = append(idx.launchBins, prog)
						if len(meta.AssociatedBundleIdentifiers) == 0 && meta.Label != "" {
							idx.launchIDs[strings.ToLower(meta.Label)] = true
						}
					}
				}
			}
		}
	}
	return idx
}

func (idx installedIndex) hasBundle(id string) bool {
	lower := strings.ToLower(id)
	if idx.bundleIDs[lower] || idx.launchIDs[lower] {
		return true
	}
	// Check if id is a helper/sub-bundle of an installed bundle ID (e.g. com.foo.App.Helper -> com.foo.App).
	for cur := lower; strings.Count(cur, ".") >= 2; {
		dot := strings.LastIndexByte(cur, '.')
		if dot <= 0 {
			break
		}
		cur = cur[:dot]
		if idx.bundleIDs[cur] {
			return true
		}
	}
	return false
}

// A helper's cache may still be in use by its parent application.
func (idx installedIndex) cacheOwners(name string) []string {
	if !isReverseDNS(name) {
		return idx.nameOwners[normalizeAppName(name)]
	}
	owners := []string{name}
	for id := strings.ToLower(name); strings.Count(id, ".") >= 2; {
		id = id[:strings.LastIndexByte(id, '.')]
		if idx.bundleIDs[id] {
			owners = append(owners, id)
		}
	}
	return owners
}

func (idx installedIndex) isRunning(ids ...string) bool {
	for _, id := range ids {
		if id != "" && idx.runningIDs[strings.ToLower(id)] {
			return true
		}
	}
	return false
}

func (idx installedIndex) hasLaunchBinaryInside(p string) bool {
	prefix := p + "/"
	for _, bin := range idx.launchBins {
		if bin == p || strings.HasPrefix(bin, prefix) {
			return true
		}
	}
	return false
}

func plistProgram(meta mac.PlistMeta) string {
	if meta.Program != "" {
		return meta.Program
	}
	if len(meta.ProgramArguments) > 0 {
		return meta.ProgramArguments[0]
	}
	return ""
}

func launchDirs(env cleanEnv) []string {
	var dirs []string
	if env.home != "" {
		dirs = append(dirs, filepath.Join(env.home, "Library", "LaunchAgents"))
	}
	if env.systemLib != "" {
		dirs = append(dirs,
			filepath.Join(env.systemLib, "LaunchAgents"),
			filepath.Join(env.systemLib, "LaunchDaemons"),
		)
	}
	return dirs
}

func addCategoryItem(cat *CleanCategory, item CleanItem) {
	if item.Action == "remove" || item.Action == "trash" {
		parent := filepath.Dir(item.Path)
		resolved, err := filepath.EvalSymlinks(parent)
		if item.identity.Ino == 0 || err != nil || resolved != parent || !localPath(parent) {
			cat.Skipped++
			return
		}
	}
	cat.Items = append(cat.Items, item)
	cat.Count++
	if item.Size > 0 {
		cat.TotalBytes += item.Size
		if item.Risk == "safe" && !item.Running {
			cat.SafeBytes += item.Size
		}
	}
}

// A bounded walk can understate a folder's size. Keep the estimate but
// require review before moving the entire folder.
func (cat *CleanCategory) measure(ctx context.Context, path string, limit int, risk string) (int64, string) {
	size, _, skipped, truncated := safePathSize(ctx, path, limit)
	cat.Skipped += skipped
	cat.Truncated = cat.Truncated || truncated
	if risk == "safe" && (truncated || skipped > 0) {
		risk = "review"
	}
	return size, risk
}

func sortCategoryItems(items []CleanItem) {
	riskRank := func(r string) int {
		switch r {
		case "safe":
			return 0
		case "review":
			return 1
		default:
			return 2
		}
	}
	slices.SortFunc(items, func(a, b CleanItem) int {
		if a.Running != b.Running {
			if a.Running {
				return 1
			}
			return -1
		}
		if ra, rb := riskRank(a.Risk), riskRank(b.Risk); ra != rb {
			return ra - rb
		}
		if a.Size != b.Size {
			if a.Size > b.Size {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
}

var (
	browserOwnedCacheEntries = map[string]bool{
		"com.apple.safari":                   true,
		"com.google.chrome":                  true,
		"google":                             true,
		"com.google.chrome.canary":           true,
		"com.microsoft.edgemac":              true,
		"microsoft edge":                     true,
		"company.thebrowser.browser":         true,
		"arc":                                true,
		"com.brave.browser":                  true,
		"bravesoftware":                      true,
		"org.mozilla.firefox":                true,
		"firefox":                            true,
		"com.tinyspeck.slackmacgap":          true,
		"ru.keepcoder.telegram":              true,
		"com.tencent.xinwechat":              true,
		"com.apple.quicklook.thumbnailcache": true,
	}
	developerOwnedCacheEntries = map[string]bool{
		"com.apple.dt.xcode": true,
		"homebrew":           true,
		"pip":                true,
		"uv":                 true,
		"pnpm":               true,
		"yarn":               true,
		"go-build":           true,
		"cocoapods":          true,
		"npm":                true,
	}
)

func scanJunk(ctx context.Context, env cleanEnv, idx installedIndex, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "junk", Status: "done"}
	needFDA := false
	now := env.now()

	scanChildren := func(dir, scope, action, reasonKey string, pro, privileged, isCache bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
			return
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || isProtectedSegment(name) {
				continue
			}
			lower := strings.ToLower(name)
			if isCache && (browserOwnedCacheEntries[lower] || developerOwnedCacheEntries[lower]) {
				continue
			}
			if !isCache && name == "DiagnosticReports" {
				continue
			}
			// Both logs and caches for uninstalled apps belong to leftovers.
			if filepath.Base(dir) != "DiagnosticReports" && isReverseDNS(name) && !idx.hasBundle(name) {
				continue
			}
			p := filepath.Join(dir, name)
			if isExcluded(excl, p) {
				continue
			}
			fi, err := os.Lstat(p)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 {
				cat.Skipped++
				continue
			}
			size, risk := cat.measure(ctx, p, 20000, "safe")
			if size == 0 {
				continue
			}
			item := cleanItem("junk", name, p, p, p, risk, scope, action, reasonKey, size)
			item.Pro = pro
			item.Privileged = privileged
			item.owners = idx.cacheOwners(name)
			item.Running = idx.isRunning(item.owners...)
			addCategoryItem(&cat, item)
		}
	}

	if env.home != "" {
		scanChildren(filepath.Join(env.home, "Library", "Caches"), "user", "trash", "应用缓存", false, false, true)
		scanChildren(filepath.Join(env.home, "Library", "Logs"), "user", "trash", "应用日志", false, false, false)
		scanChildren(filepath.Join(env.home, "Library", "Logs", "DiagnosticReports"), "user", "trash", "崩溃与诊断报告", false, false, false)
	}
	if env.systemLib != "" {
		scanChildren(filepath.Join(env.systemLib, "Caches"), "system", "remove", "系统缓存", true, true, true)
		scanChildren(filepath.Join(env.systemLib, "Logs"), "system", "remove", "系统日志", true, true, false)
		scanChildren(filepath.Join(env.systemLib, "Logs", "DiagnosticReports"), "system", "remove", "崩溃与诊断报告", true, true, false)
	}

	scanTemp := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
			return
		}
		cutoff := now.Add(-7 * 24 * time.Hour)
		for _, e := range entries {
			if ctx.Err() != nil {
				return
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "menvia-") || isProtectedSegment(name) {
				continue
			}
			p := filepath.Join(dir, name)
			if isExcluded(excl, p) {
				continue
			}
			fi, err := os.Lstat(p)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || (!fi.IsDir() && !fi.Mode().IsRegular()) {
				continue
			}
			if !fi.ModTime().Before(cutoff) || !staleTemp(ctx, p, cutoff) {
				continue
			}
			st, ok := fi.Sys().(*syscall.Stat_t)
			if !ok {
				continue
			}
			size, risk := cat.measure(ctx, p, 10000, "safe")
			if size == 0 {
				continue
			}
			isUserOwned := st.Uid == uint32(env.uid)
			scope, action, pro, priv := "system", "remove", true, true
			if isUserOwned {
				scope, action, pro, priv = "user", "trash", false, false
			}
			item := cleanItem("junk", name, p, p, p, risk, scope, action, "陈旧临时文件", size)
			item.Pro = pro
			item.Privileged = priv
			addCategoryItem(&cat, item)
		}
	}
	if env.tmpDir != "" {
		scanTemp(env.tmpDir)
	}
	if env.varTmpDir != "" {
		scanTemp(env.varTmpDir)
	}

	// QuickLook thumbnail cache (uses qlmanage -r cache when executed).
	if !excl["ql_cache"] {
		var qlSize int64
		var qlPath string
		for _, cand := range []string{
			filepath.Join(env.darwinCacheDir, "com.apple.QuickLook.thumbnailcache"),
			filepath.Join(env.home, "Library", "Caches", "com.apple.QuickLook.thumbnailcache"),
		} {
			if cand == "" || cand == "com.apple.QuickLook.thumbnailcache" {
				continue
			}
			if fi, err := os.Lstat(cand); err == nil && fi.Mode()&os.ModeSymlink == 0 {
				sz, _ := cat.measure(ctx, cand, 10000, "review")
				if sz > 0 {
					qlSize += sz
					if qlPath == "" {
						qlPath = cand
					}
				}
			} else if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
		}
		if qlSize > 0 {
			item := cleanItem("junk", "QuickLook 缩略图缓存", qlPath, "ql_cache", "ql_cache", "safe", "user", "maintenance", "QuickLook 缩略图", qlSize)
			addCategoryItem(&cat, item)
		}
	}

	sortCategoryItems(cat.Items)
	if len(cat.Items) > 200 {
		cat.Items = cat.Items[:200]
		cat.Truncated = true
	}
	return cat, needFDA
}

func leftoverBundleStem(name, mode string) (string, bool) {
	switch mode {
	case "exact":
		if isReverseDNS(name) {
			return name, true
		}
	case "plist":
		if strings.HasSuffix(name, ".plist") {
			stem := strings.TrimSuffix(name, ".plist")
			if isReverseDNS(stem) {
				return stem, true
			}
		}
	case "byhost":
		if strings.HasSuffix(name, ".plist") {
			stem := strings.TrimSuffix(name, ".plist")
			// ByHost plists look like com.vendor.App.<HOST-UUID>.plist
			if dot := strings.LastIndexByte(stem, '.'); dot > 0 {
				id := stem[:dot]
				if isReverseDNS(id) {
					return id, true
				}
			}
		}
	case "savedState":
		if strings.HasSuffix(name, ".savedState") {
			stem := strings.TrimSuffix(name, ".savedState")
			if isReverseDNS(stem) {
				return stem, true
			}
		}
	case "binarycookies":
		if strings.HasSuffix(name, ".binarycookies") {
			stem := strings.TrimSuffix(name, ".binarycookies")
			if isReverseDNS(stem) {
				return stem, true
			}
		}
	case "httpstorage":
		stem := strings.TrimSuffix(name, ".binarycookies")
		if isReverseDNS(stem) {
			return stem, true
		}
	case "receipt":
		for _, ext := range []string{".plist", ".bom"} {
			if strings.HasSuffix(name, ext) {
				stem := strings.TrimSuffix(name, ext)
				if isReverseDNS(stem) {
					return stem, true
				}
			}
		}
	}
	return "", false
}

var nonAppSupportSkip = map[string]bool{
	"cef": true, "crashpad": true, "sentry": true, "oracle": true, "java": true,
	"fileprovider": true, "callhistorydb": true, "callhistorytransactions": true,
	"differentialprivacy": true, "facetime": true, "ilifemediabrowser": true,
	"dock": true, "icdd": true, "ubiquity": true, "cloudkit": true, "accountsd": true,
	"application support": true,
}

func groupContainerMatchesInstalled(entry string, idx installedIndex) bool {
	lower := strings.ToLower(entry)
	if idx.appGroups[lower] {
		return true
	}
	inner := lower
	if len(lower) > 11 && lower[10] == '.' {
		isTeam := true
		for i := range 10 {
			c := lower[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
				isTeam = false
				break
			}
		}
		if isTeam {
			team := lower[:10]
			if idx.teamIDs[team] {
				return true
			}
			inner = lower[11:]
		}
	}
	inner = strings.TrimPrefix(inner, "group.")
	if idx.hasBundle(inner) {
		return true
	}
	parts := strings.Split(inner, ".")
	if len(parts) >= 2 && idx.idPrefixes[parts[0]+"."+parts[1]] {
		return true
	}
	return false
}

func appSupportMatchesInstalled(entry string, idx installedIndex) bool {
	norm := normalizeAppName(entry)
	if len(norm) < 2 || nonAppSupportSkip[strings.ToLower(entry)] {
		return true
	}
	if idx.names[norm] || idx.vendors[norm] {
		return true
	}
	for name := range idx.names {
		if len(norm) >= 4 && (strings.Contains(name, norm) || strings.Contains(norm, name)) {
			return true
		}
	}
	return false
}

func scanLeftovers(ctx context.Context, env cleanEnv, idx installedIndex, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "leftovers", Status: "done"}
	needFDA := false

	type scanDirSpec struct {
		rel  string
		mode string
	}
	userSpecs := []scanDirSpec{
		{"Caches", "exact"},
		{"Application Support", "appSupport"},
		{"Preferences", "plist"},
		{"Preferences/ByHost", "byhost"},
		{"HTTPStorages", "httpstorage"},
		{"Saved Application State", "savedState"},
		{"WebKit", "exact"},
		{"Cookies", "binarycookies"},
		{"Containers", "exact"},
		{"Group Containers", "group"},
		{"Application Scripts", "exact"},
		{"Logs", "exact"},
	}
	sysSpecs := []scanDirSpec{
		{"Caches", "exact"},
		{"Application Support", "appSupport"},
		{"Preferences", "plist"},
		{"HTTPStorages", "httpstorage"},
		{"Saved Application State", "savedState"},
		{"WebKit", "exact"},
		{"Containers", "exact"},
		{"Group Containers", "group"},
		{"Application Scripts", "exact"},
		{"Logs", "exact"},
		{"Receipts", "receipt"},
	}

	scanLib := func(libDir, scope, action string, privileged bool, specs []scanDirSpec) {
		if libDir == "" {
			return
		}
		for _, spec := range specs {
			if ctx.Err() != nil {
				return
			}
			dir := filepath.Join(libDir, spec.rel)
			entries, err := os.ReadDir(dir)
			if err != nil {
				if os.IsPermission(err) {
					cat.Skipped++
					needFDA = true
				}
				continue
			}
			for _, e := range entries {
				if ctx.Err() != nil {
					return
				}
				name := e.Name()
				if strings.HasPrefix(name, ".") || isProtectedSegment(name) {
					continue
				}
				p := filepath.Join(dir, name)
				if isExcluded(excl, p) {
					continue
				}
				if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink != 0 {
					cat.Skipped++
					continue
				}
				if idx.hasLaunchBinaryInside(p) {
					continue
				}

				conf := "high"
				risk := "review"
				reason := "精确匹配已卸载应用"
				switch spec.mode {
				case "appSupport":
					if isReverseDNS(name) {
						if isProtectedID(name) || idx.hasBundle(name) {
							continue
						}
					} else {
						if !e.IsDir() || appSupportMatchesInstalled(name, idx) {
							continue
						}
						conf = "low"
						risk = "caution"
						reason = "疑似共享或厂商残留"
					}
				case "group":
					if !e.IsDir() || groupContainerMatchesInstalled(name, idx) {
						continue
					}
					conf = "low"
					risk = "caution"
					reason = "疑似共享或厂商残留"
				default:
					stem, ok := leftoverBundleStem(name, spec.mode)
					if !ok || isProtectedID(stem) || idx.hasBundle(stem) {
						continue
					}
				}

				size, risk := cat.measure(ctx, p, 20000, risk)
				item := cleanItem("leftovers", name, p, p, p, risk, scope, action, reason, size)
				item.Confidence = conf
				if stem, ok := leftoverBundleStem(name, spec.mode); ok {
					item.owners = []string{stem}
				} else if isReverseDNS(name) {
					item.owners = []string{name}
				}
				item.Pro = true
				item.Privileged = privileged
				addCategoryItem(&cat, item)
			}
		}
	}

	if env.home != "" {
		scanLib(filepath.Join(env.home, "Library"), "user", "trash", false, userSpecs)
	}
	scanLib(env.systemLib, "system", "remove", true, sysSpecs)

	slices.SortFunc(cat.Items, func(a, b CleanItem) int {
		if a.Confidence != b.Confidence {
			if a.Confidence == "high" {
				return -1
			}
			return 1
		}
		if a.Size != b.Size {
			if a.Size > b.Size {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(cat.Items) > 200 {
		cat.Items = cat.Items[:200]
		cat.Truncated = true
	}
	return cat, needFDA
}

func parseDisabledServices(out []byte) map[string]bool {
	res := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, "=>")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		key = strings.Trim(key, `"`)
		val := strings.TrimSpace(line[idx+2:])
		if key == "" {
			continue
		}
		switch val {
		case "disabled", "true":
			res[key] = true
		case "enabled", "false":
			res[key] = false
		}
	}
	return res
}

func isInterpreterBin(p string) bool {
	switch p {
	case "/bin/sh", "/bin/bash", "/bin/zsh", "/usr/bin/env", "/usr/bin/osascript", "/usr/bin/python3":
		return true
	}
	return false
}

func scanLaunch(ctx context.Context, env cleanEnv, idx installedIndex, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "launch", Status: "done"}
	needFDA := false

	type dirSpec struct {
		dir        string
		scope      string
		action     string
		privileged bool
		domain     string
	}
	var specs []dirSpec
	if env.home != "" {
		specs = append(specs, dirSpec{
			dir: filepath.Join(env.home, "Library", "LaunchAgents"), scope: "user", action: "trash",
			privileged: false, domain: "gui/" + strconv.Itoa(env.uid),
		})
	}
	if env.systemLib != "" {
		specs = append(specs,
			dirSpec{
				dir: filepath.Join(env.systemLib, "LaunchAgents"), scope: "system", action: "remove",
				privileged: true, domain: "gui/" + strconv.Itoa(env.uid),
			},
			dirSpec{
				dir: filepath.Join(env.systemLib, "LaunchDaemons"), scope: "system", action: "remove",
				privileged: true, domain: "system",
			},
		)
	}

	userDisabled := map[string]bool{}
	sysDisabled := map[string]bool{}
	if env.runCmd != nil {
		if out, err := env.runCmd(ctx, "/bin/launchctl", "print-disabled", "gui/"+strconv.Itoa(env.uid)); err == nil {
			userDisabled = parseDisabledServices(out)
		}
		if out, err := env.runCmd(ctx, "/bin/launchctl", "print-disabled", "system"); err == nil {
			sysDisabled = parseDisabledServices(out)
		}
	}

	type rawEntry struct {
		path string
		spec dirSpec
		size int64
	}
	var pending []rawEntry
	var plistPaths []string

	for _, sp := range specs {
		entries, err := os.ReadDir(sp.dir)
		if err != nil {
			if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return cat, needFDA
			}
			name := e.Name()
			if !strings.HasSuffix(name, ".plist") {
				continue
			}
			stem := strings.TrimSuffix(name, ".plist")
			if isProtectedID(stem) {
				continue
			}
			p := filepath.Join(sp.dir, name)
			if isExcluded(excl, p) {
				continue
			}
			fi, err := os.Lstat(p)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				cat.Skipped++
				continue
			}
			pending = append(pending, rawEntry{path: p, spec: sp, size: fi.Size()})
			plistPaths = append(plistPaths, p)
		}
	}

	metas := map[string]mac.PlistMeta{}
	if env.inspectPlists != nil && len(plistPaths) > 0 {
		if m, err := env.inspectPlists(plistPaths); err == nil {
			metas = m
		}
	}

	for _, entry := range pending {
		meta := metas[entry.path]
		label := meta.Label
		if label == "" {
			label = strings.TrimSuffix(filepath.Base(entry.path), ".plist")
		}
		if isProtectedID(label) {
			continue
		}
		prog := plistProgram(meta)
		state := "active"
		risk := "caution"
		reason := "第三方后台代理"
		canToggle := false

		missingProg := false
		if prog != "" && filepath.IsAbs(prog) && !isInterpreterBin(prog) {
			if _, err := os.Stat(prog); os.IsNotExist(err) {
				missingProg = true
			}
		}

		if missingProg {
			state = "broken"
			risk = "safe"
			reason = "指向的程序已不存在"
		} else if len(meta.AssociatedBundleIdentifiers) > 0 {
			anyInstalled := false
			for _, bid := range meta.AssociatedBundleIdentifiers {
				if isProtectedID(bid) || idx.hasBundle(bid) {
					anyInstalled = true
					break
				}
			}
			if !anyInstalled {
				state = "orphaned"
				risk = "review"
				reason = "关联应用已卸载"
			}
		}

		if state == "active" {
			disabled := meta.Disabled
			if entry.spec.domain == "system" {
				if v, ok := sysDisabled[label]; ok {
					disabled = v
				}
			} else if v, ok := userDisabled[label]; ok {
				disabled = v
			}
			if disabled {
				state = "disabled"
				reason = "已停用的后台代理"
			}
			canToggle = isValidSystemLabel(label)
		}

		item := cleanItem("launch", label, entry.path, entry.path, entry.path, risk, entry.spec.scope, entry.spec.action, reason, entry.size)
		item.Label = label
		item.Program = prog
		item.LaunchState = state
		item.CanToggle = canToggle
		item.Pro = true
		item.Privileged = entry.spec.privileged
		addCategoryItem(&cat, item)
	}

	sortCategoryItems(cat.Items)
	return cat, needFDA
}

func scanDeveloper(ctx context.Context, env cleanEnv, idx installedIndex, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "developer", Status: "done"}
	if env.home == "" {
		return cat, false
	}
	type devSpec struct {
		name   string
		rel    string
		risk   string
		owners []string
	}
	xcode := []string{"com.apple.dt.Xcode", "com.apple.iphonesimulator"}
	specs := []devSpec{
		{"Xcode DerivedData", "Library/Developer/Xcode/DerivedData", "safe", xcode},
		{"Xcode Archives", "Library/Developer/Xcode/Archives", "review", xcode},
		{"Xcode iOS DeviceSupport", "Library/Developer/Xcode/iOS DeviceSupport", "review", xcode},
		{"Xcode watchOS DeviceSupport", "Library/Developer/Xcode/watchOS DeviceSupport", "review", xcode},
		{"Xcode tvOS DeviceSupport", "Library/Developer/Xcode/tvOS DeviceSupport", "review", xcode},
		{"Xcode visionOS DeviceSupport", "Library/Developer/Xcode/visionOS DeviceSupport", "review", xcode},
		{"Xcode 缓存", "Library/Caches/com.apple.dt.Xcode", "safe", xcode},
		{"模拟器缓存", "Library/Developer/CoreSimulator/Caches", "safe", xcode},
		{"Homebrew 缓存", "Library/Caches/Homebrew", "safe", nil},
		{"npm 缓存", ".npm/_cacache", "safe", nil},
		{"pnpm 缓存", "Library/Caches/pnpm", "safe", nil},
		{"pnpm Store", "Library/pnpm/store", "review", nil},
		{"Yarn 缓存", "Library/Caches/Yarn", "safe", nil},
		{"Bun 缓存", ".bun/install/cache", "safe", nil},
		{"pip 缓存", "Library/Caches/pip", "safe", nil},
		{"uv 缓存", "Library/Caches/uv", "safe", nil},
		{"Go 构建缓存", "Library/Caches/go-build", "safe", nil},
		{"Go 模块下载缓存", "go/pkg/mod/cache", "review", nil},
		{"Cargo 注册表缓存", ".cargo/registry/cache", "review", nil},
		{"Cargo Git 检出缓存", ".cargo/git/checkouts", "review", nil},
		{"CocoaPods 缓存", "Library/Caches/CocoaPods", "safe", nil},
		{"Gradle 缓存", ".gradle/caches", "review", nil},
		{"Maven 本地仓库缓存", ".m2/repository", "review", nil},
	}

	needFDA := false
	for _, sp := range specs {
		if ctx.Err() != nil {
			return cat, needFDA
		}
		p := filepath.Join(env.home, sp.rel)
		if sp.rel == ".npm/_cacache" && isExcluded(excl, filepath.Join(env.home, ".npm")) {
			continue
		}
		if isExcluded(excl, p) {
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
			continue
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			cat.Skipped++
			continue
		}
		size, risk := cat.measure(ctx, p, 80000, sp.risk)
		if size == 0 {
			continue
		}
		item := cleanItem("developer", sp.name, p, p, p, risk, "user", "trash", "开发构建与包缓存", size)
		item.Pro = true
		item.owners = sp.owners
		item.Running = idx.isRunning(sp.owners...)
		addCategoryItem(&cat, item)
	}
	sortCategoryItems(cat.Items)
	return cat, needFDA
}

func scanBrowser(ctx context.Context, env cleanEnv, idx installedIndex, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "browser", Status: "done"}
	if env.home == "" {
		return cat, false
	}
	type bSpec struct {
		name   string
		rel    string
		risk   string
		reason string
		owners []string
	}
	specs := []bSpec{
		{"Safari 缓存", "Library/Caches/com.apple.Safari", "safe", "浏览器缓存", []string{"com.apple.Safari"}},
		{"Safari 容器缓存", "Library/Containers/com.apple.Safari/Data/Library/Caches", "safe", "浏览器缓存", []string{"com.apple.Safari"}},
		{"Chrome 缓存", "Library/Caches/Google/Chrome", "safe", "浏览器缓存", []string{"com.google.Chrome"}},
		{"Chrome Canary 缓存", "Library/Caches/Google/Chrome Canary", "safe", "浏览器缓存", []string{"com.google.Chrome.Canary"}},
		{"Edge 缓存", "Library/Caches/Microsoft Edge", "safe", "浏览器缓存", []string{"com.microsoft.edgemac"}},
		{"Arc 缓存", "Library/Caches/Arc", "safe", "浏览器缓存", []string{"company.thebrowser.Browser"}},
		{"Arc 容器缓存", "Library/Caches/company.thebrowser.Browser", "safe", "浏览器缓存", []string{"company.thebrowser.Browser"}},
		{"Brave 缓存", "Library/Caches/BraveSoftware/Brave-Browser", "safe", "浏览器缓存", []string{"com.brave.Browser"}},
		{"Firefox 缓存", "Library/Caches/Firefox", "safe", "浏览器缓存", []string{"org.mozilla.firefox"}},
		{"邮件离线附件", "Library/Containers/com.apple.mail/Data/Library/Mail Downloads", "review", "邮件离线附件", []string{"com.apple.mail"}},
		{"邮件下载缓存", "Library/Mail Downloads", "review", "邮件离线附件", []string{"com.apple.mail"}},
		{"Slack 缓存", "Library/Application Support/Slack/Cache", "review", "通讯应用缓存", []string{"com.tinyspeck.slackmacgap"}},
		{"Slack Code Cache", "Library/Application Support/Slack/Code Cache", "review", "通讯应用缓存", []string{"com.tinyspeck.slackmacgap"}},
		{"Slack 容器缓存", "Library/Containers/com.tinyspeck.slackmacgap/Data/Library/Caches", "review", "通讯应用缓存", []string{"com.tinyspeck.slackmacgap"}},
		{"Telegram 缓存", "Library/Containers/ru.keepcoder.Telegram/Data/Library/Caches", "review", "通讯应用缓存", []string{"ru.keepcoder.Telegram"}},
		{"微信容器缓存", "Library/Containers/com.tencent.xinWeChat/Data/Library/Caches", "review", "通讯应用缓存", []string{"com.tencent.xinWeChat"}},
	}

	needFDA := false
	for _, sp := range specs {
		if ctx.Err() != nil {
			return cat, needFDA
		}
		p := filepath.Join(env.home, sp.rel)
		if isExcluded(excl, p) {
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			if os.IsPermission(err) {
				cat.Skipped++
				needFDA = true
			}
			continue
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			cat.Skipped++
			continue
		}
		size, risk := cat.measure(ctx, p, 50000, sp.risk)
		if size == 0 {
			continue
		}
		item := cleanItem("browser", sp.name, p, p, p, risk, "user", "trash", sp.reason, size)
		item.Pro = true
		item.owners = sp.owners
		item.Running = idx.isRunning(sp.owners...)
		addCategoryItem(&cat, item)
	}
	sortCategoryItems(cat.Items)
	return cat, needFDA
}

var snapshotLinePattern = regexp.MustCompile(`com\.apple\.TimeMachine\.(\d{4}-\d{2}-\d{2}-\d{6})\.local`)

func scanSnapshots(ctx context.Context, env cleanEnv, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "snapshots", Status: "done"}
	if env.runCmd == nil {
		cat.Status, cat.Error = "error", "系统命令不可用"
		return cat, false
	}
	out, err := env.runCmd(ctx, "/usr/bin/tmutil", "listlocalsnapshots", "/")
	if err != nil {
		cat.Status, cat.Error = "error", "无法读取本地快照，请重新扫描"
		return cat, false
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		m := snapshotLinePattern.FindStringSubmatch(line)
		if len(m) != 2 {
			continue
		}
		stamp := m[1]
		if seen[stamp] || excl["snapshot:"+stamp] {
			continue
		}
		seen[stamp] = true
		item := cleanItem("snapshots", "com.apple.TimeMachine."+stamp+".local", "", stamp, "snapshot:"+stamp, "caution", "system", "snapshot", "本地时间机器快照", -1)
		item.Pro = true
		item.Privileged = true
		addCategoryItem(&cat, item)
	}
	return cat, false
}

var bundleDirExts = map[string]bool{
	".app": true, ".photoslibrary": true, ".bundle": true, ".framework": true,
	".xcodeproj": true, ".xcworkspace": true, ".playground": true, ".kext": true,
	".plugin": true, ".appex": true,
}

func scanTrashMisc(ctx context.Context, env cleanEnv, excl map[string]bool) (CleanCategory, bool) {
	cat := CleanCategory{ID: "trash_misc", Status: "done"}
	if env.home == "" {
		return cat, false
	}
	needFDA := false
	now := env.now()

	// 1. User Trash (~/.Trash)
	trashDir := filepath.Join(env.home, ".Trash")
	if snapshot, err := readTrash(ctx, trashDir); err == nil {
		if snapshot.count > 0 {
			item := cleanItem("trash_misc", "系统废纸篓", trashDir, trashDir, "", "review", "user", "empty_trash", "废纸篓现有内容", snapshot.total)
			item.trash = snapshot
			item.Count = snapshot.count
			addCategoryItem(&cat, item)
		}
	} else if _, statErr := os.Lstat(trashDir); !os.IsNotExist(statErr) {
		cat.Skipped++
		needFDA = os.IsPermission(err) || os.IsPermission(statErr)
	}

	// 2. ~/Downloads installers (.dmg / .pkg / .xip)
	downloadsDir := filepath.Join(env.home, "Downloads")
	if entries, err := os.ReadDir(downloadsDir); err == nil {
		oldCutoff := now.Add(-7 * 24 * time.Hour)
		for _, e := range entries {
			if ctx.Err() != nil {
				return cat, needFDA
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".dmg" && ext != ".pkg" && ext != ".xip" {
				continue
			}
			p := filepath.Join(downloadsDir, name)
			if isExcluded(excl, p) {
				continue
			}
			fi, err := os.Lstat(p)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				continue
			}
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Flags&0x40000000 != 0 {
				continue
			}
			item := cleanItem("trash_misc", name, p, p, p, "review", "user", "trash", "下载目录安装包", fi.Size())
			item.ModTime = fi.ModTime().Unix()
			item.Old = fi.ModTime().Before(oldCutoff)
			addCategoryItem(&cat, item)
		}
	}

	// 3. .DS_Store and broken aliases/symlinks in Desktop / Documents / Downloads
	walked := 0
	dsCount := 0
	brokenCount := 0
	var aliasCandidates []string
	maxWalk := env.maxWalkFiles
	if maxWalk <= 0 {
		maxWalk = 50000
	}
	for _, sub := range []string{"Desktop", "Documents", "Downloads"} {
		root := filepath.Join(env.home, sub)
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			if os.IsPermission(err) {
				cat.Skipped++
			}
			continue
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			continue
		}
		volume := st.Dev
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if os.IsPermission(err) {
					cat.Skipped++
				}
				return nil
			}
			walked++
			if walked > maxWalk {
				cat.Truncated = true
				return filepath.SkipAll
			}
			name := d.Name()
			if d.IsDir() && p != root {
				if name == ".git" || name == "node_modules" || name == ".Trash" || bundleDirExts[strings.ToLower(filepath.Ext(name))] {
					return filepath.SkipDir
				}
			}
			if d.Type()&os.ModeSymlink != 0 {
				if !isExcluded(excl, p) {
					if _, statErr := os.Stat(p); os.IsNotExist(statErr) {
						if brokenCount < 100 {
							brokenCount++
							item := cleanItem("trash_misc", name, p, p, p, "review", "user", "trash", "失效的替身或链接", 0)
							addCategoryItem(&cat, item)
						} else {
							cat.Truncated = true
						}
					}
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			fst, ok := fi.Sys().(*syscall.Stat_t)
			if !ok || fst.Dev != volume || fst.Flags&0x40000000 != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !fi.Mode().IsRegular() {
				return nil
			}
			if name == ".DS_Store" {
				if !isExcluded(excl, p) {
					if dsCount < 100 {
						dsCount++
						item := cleanItem("trash_misc", filepath.Join(filepath.Base(filepath.Dir(p)), ".DS_Store"), p, p, p, "review", "user", "trash", "目录视图元数据", fi.Size())
						addCategoryItem(&cat, item)
					} else {
						cat.Truncated = true
					}
				}
				return nil
			}
			if brokenCount < 100 && !isExcluded(excl, p) && len(aliasCandidates) < 10000 {
				// Finder aliases are regular files carrying com.apple.FinderInfo or bookmark payloads.
				var xattrBuf [32]byte
				if n, err := unix.Getxattr(p, "com.apple.FinderInfo", xattrBuf[:]); err == nil && n >= 10 && xattrBuf[8]&0x80 != 0 {
					aliasCandidates = append(aliasCandidates, p)
				}
			}
			return nil
		})
	}
	if env.brokenAliases != nil && len(aliasCandidates) > 0 {
		for i := 0; i < len(aliasCandidates) && ctx.Err() == nil; i += 500 {
			end := min(len(aliasCandidates), i+500)
			if broken, err := env.brokenAliases(aliasCandidates[i:end]); err == nil {
				for _, p := range broken {
					if brokenCount >= 100 {
						cat.Truncated = true
						break
					}
					brokenCount++
					sz := int64(0)
					if fi, err := os.Lstat(p); err == nil {
						sz = fi.Size()
					}
					item := cleanItem("trash_misc", filepath.Base(p), p, p, p, "review", "user", "trash", "失效的替身或链接", sz)
					addCategoryItem(&cat, item)
				}
			}
		}
	}

	sortCategoryItems(cat.Items)
	return cat, needFDA
}

func scanMaintenance() CleanCategory {
	cat := CleanCategory{ID: "maintenance", Status: "done"}
	items := []struct {
		name, target, reason, scope string
		priv                        bool
	}{
		{"刷新 DNS 缓存", "flush_dns", "清除系统域名解析缓存", "system", true},
		{"清理系统字体缓存", "clear_font_cache", "重置损坏或陈旧的字体缓存", "system", true},
		{"重建启动服务索引", "rebuild_launch_services", "修复「打开方式」重复项", "user", false},
	}
	for _, m := range items {
		item := cleanItem("maintenance", m.name, "", m.target, "", "caution", m.scope, "maintenance", m.reason, -1)
		item.Pro = true
		item.Privileged = m.priv
		addCategoryItem(&cat, item)
	}
	return cat
}

func findLeftoversForBundle(ctx context.Context, env cleanEnv, bundleID string, exclusions map[string]bool) (int, int64) {
	if isProtectedID(bundleID) {
		return 0, 0
	}
	paths := relatedFilesWithSystem(bundleID, env.home, env.systemLib)
	count := 0
	var total int64
	for _, p := range paths {
		if isExcluded(exclusions, p) {
			continue
		}
		sz, _, _, _ := safePathSize(ctx, p, 20000)
		count++
		total += sz
	}
	return count, total
}
