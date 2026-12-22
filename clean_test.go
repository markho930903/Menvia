package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/markho930903/Menvia/internal/mac"
)

func makeFakeEnv(t *testing.T) (cleanEnv, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "Users", "demo")
	sysLib := filepath.Join(root, "Library")
	tmpDir := filepath.Join(root, "private", "tmp")
	varTmpDir := filepath.Join(root, "private", "var", "tmp")
	darwinCache := filepath.Join(root, "darwinC")
	appsDir := filepath.Join(root, "Applications")
	userAppsDir := filepath.Join(home, "Applications")

	for _, d := range []string{
		home, sysLib, tmpDir, varTmpDir, darwinCache, appsDir, userAppsDir,
		filepath.Join(home, "Library", "Caches"),
		filepath.Join(home, "Library", "Logs", "DiagnosticReports"),
		filepath.Join(home, "Library", "Application Support"),
		filepath.Join(home, "Library", "Preferences", "ByHost"),
		filepath.Join(home, "Library", "HTTPStorages"),
		filepath.Join(home, "Library", "Saved Application State"),
		filepath.Join(home, "Library", "WebKit"),
		filepath.Join(home, "Library", "Cookies"),
		filepath.Join(home, "Library", "Containers"),
		filepath.Join(home, "Library", "Group Containers"),
		filepath.Join(home, "Library", "Application Scripts"),
		filepath.Join(home, "Library", "LaunchAgents"),
		filepath.Join(home, ".Trash"),
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Desktop"),
		filepath.Join(sysLib, "Caches"),
		filepath.Join(sysLib, "Logs", "DiagnosticReports"),
		filepath.Join(sysLib, "Application Support"),
		filepath.Join(sysLib, "Preferences"),
		filepath.Join(sysLib, "LaunchAgents"),
		filepath.Join(sysLib, "LaunchDaemons"),
		filepath.Join(sysLib, "Receipts"),
	} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	env := cleanEnv{
		home:           home,
		systemLib:      sysLib,
		tmpDir:         tmpDir,
		varTmpDir:      varTmpDir,
		darwinCacheDir: darwinCache,
		appRoots:       []string{appsDir, userAppsDir},
		watchDirs:      []string{appsDir, userAppsDir},
		now:            func() time.Time { return now },
		uid:            os.Getuid(),
		maxWalkFiles:   50000,
		runningIDs:     func() ([]string, error) { return []string{"com.google.Chrome"}, nil },
		inspectPlists:  func(paths []string) (map[string]mac.PlistMeta, error) { return map[string]mac.PlistMeta{}, nil },
		brokenAliases:  func(paths []string) ([]string, error) { return nil, nil },
		bundleSignings: func(paths []string) (map[string]mac.BundleSigning, error) { return map[string]mac.BundleSigning{}, nil },
		fdaProbe:       func(string) bool { return false },
	}
	return env, root
}

func TestCleanScannersAllModules(t *testing.T) {
	env, root := makeFakeEnv(t)
	home := env.home
	sysLib := env.systemLib
	now := env.now()

	// Installed app: Chrome (running) and Foo (not running)
	chromePlist := filepath.Join(root, "Applications", "Google Chrome.app", "Contents", "Info.plist")
	fooPlist := filepath.Join(root, "Applications", "Foo.app", "Contents", "Info.plist")
	_ = os.MkdirAll(filepath.Dir(chromePlist), 0700)
	_ = os.MkdirAll(filepath.Dir(fooPlist), 0700)
	_ = os.WriteFile(chromePlist, []byte("plist"), 0600)
	_ = os.WriteFile(fooPlist, []byte("plist"), 0600)

	// Junk: installed app cache, system cache, stale & fresh tmp, QuickLook, hard link & symlink
	_ = os.MkdirAll(filepath.Join(home, "Library", "Caches", "com.example.Foo"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Caches", "com.example.Foo", "a.bin"), []byte("123456"), 0600)
	_ = os.Link(filepath.Join(home, "Library", "Caches", "com.example.Foo", "a.bin"), filepath.Join(home, "Library", "Caches", "com.example.Foo", "hard.bin"))
	_ = os.Symlink(filepath.Join(home, "Library"), filepath.Join(home, "Library", "Caches", "com.example.symlink"))
	_ = os.MkdirAll(filepath.Join(sysLib, "Caches", "com.example.Foo"), 0700)
	_ = os.WriteFile(filepath.Join(sysLib, "Caches", "com.example.Foo", "s.bin"), []byte("1234"), 0600)

	staleTmp := filepath.Join(env.tmpDir, "old.tmp")
	freshTmp := filepath.Join(env.tmpDir, "new.tmp")
	_ = os.WriteFile(staleTmp, []byte("old-tmp"), 0600)
	_ = os.WriteFile(freshTmp, []byte("new-tmp"), 0600)
	_ = os.Chtimes(staleTmp, now.Add(-10*24*time.Hour), now.Add(-10*24*time.Hour))
	_ = os.Chtimes(freshTmp, now.Add(-time.Hour), now.Add(-time.Hour))

	ql := filepath.Join(env.darwinCacheDir, "com.apple.QuickLook.thumbnailcache")
	_ = os.MkdirAll(ql, 0700)
	_ = os.WriteFile(filepath.Join(ql, "thumbnails.data"), []byte("thumb"), 0600)

	// Leftovers: high confidence reverse-DNS + low confidence Group Container + Application Support vendor
	_ = os.MkdirAll(filepath.Join(home, "Library", "Application Support", "com.removed.App"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Application Support", "com.removed.App", "db"), []byte("left"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Library", "Group Containers", "ABC1234567.com.removed.Shared"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Group Containers", "ABC1234567.com.removed.Shared", "g"), []byte("grp"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Library", "Application Support", "OldVendor"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Application Support", "OldVendor", "v"), []byte("vnd"), 0600)
	// Installed Foo app's Application Support should NOT be flagged.
	_ = os.MkdirAll(filepath.Join(home, "Library", "Application Support", "Foo"), 0700)

	// Launch agents & daemons: broken, orphaned, active, disabled
	agentBroken := filepath.Join(home, "Library", "LaunchAgents", "com.broken.agent.plist")
	agentOrphan := filepath.Join(home, "Library", "LaunchAgents", "com.orphan.agent.plist")
	agentActive := filepath.Join(home, "Library", "LaunchAgents", "com.example.active.plist")
	daemonDisabled := filepath.Join(sysLib, "LaunchDaemons", "com.example.daemon.plist")
	existingBin := filepath.Join(root, "helperbin")
	_ = os.WriteFile(existingBin, []byte("bin"), 0700)
	for _, p := range []string{agentBroken, agentOrphan, agentActive, daemonDisabled} {
		_ = os.WriteFile(p, []byte("plist"), 0600)
	}

	// Developer & Browser
	_ = os.MkdirAll(filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "d.bin"), []byte("dd"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Library", "Developer", "Xcode", "Archives"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Developer", "Xcode", "Archives", "a.bin"), []byte("ar"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Library", "Caches", "Google", "Chrome"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Library", "Caches", "Google", "Chrome", "c.bin"), []byte("ch"), 0600)

	// Trash, installers, .DS_Store (with .git & *.app skipped), broken symlink
	_ = os.WriteFile(filepath.Join(home, ".Trash", "oldfile"), []byte("trash"), 0600)
	oldPkg := filepath.Join(home, "Downloads", "Installer.dmg")
	_ = os.WriteFile(oldPkg, []byte("dmgdata"), 0600)
	_ = os.Chtimes(oldPkg, now.Add(-14*24*time.Hour), now.Add(-14*24*time.Hour))
	_ = os.WriteFile(filepath.Join(home, "Desktop", ".DS_Store"), []byte("ds"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Documents", "repo", ".git"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Documents", "repo", ".git", ".DS_Store"), []byte("skip"), 0600)
	_ = os.MkdirAll(filepath.Join(home, "Documents", "My.app"), 0700)
	_ = os.WriteFile(filepath.Join(home, "Documents", "My.app", ".DS_Store"), []byte("skip"), 0600)
	_ = os.Symlink(filepath.Join(root, "does-not-exist"), filepath.Join(home, "Desktop", "broken-link"))

	env.inspectPlists = func(paths []string) (map[string]mac.PlistMeta, error) {
		out := map[string]mac.PlistMeta{}
		for _, p := range paths {
			switch p {
			case chromePlist:
				out[p] = mac.PlistMeta{BundleID: "com.google.Chrome", BundleName: "Google Chrome"}
			case fooPlist:
				out[p] = mac.PlistMeta{BundleID: "com.example.Foo", BundleName: "Foo"}
			case agentBroken:
				out[p] = mac.PlistMeta{Label: "com.broken.agent", Program: filepath.Join(root, "missing-helper")}
			case agentOrphan:
				out[p] = mac.PlistMeta{Label: "com.orphan.agent", Program: existingBin, AssociatedBundleIdentifiers: []string{"com.removed.App"}}
			case agentActive:
				out[p] = mac.PlistMeta{Label: "com.example.active", Program: existingBin}
			case daemonDisabled:
				out[p] = mac.PlistMeta{Label: "com.example.daemon", Program: existingBin, Disabled: true}
			}
		}
		return out, nil
	}
	env.runCmd = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "/usr/bin/tmutil" {
			return []byte("Snapshots for disk /:\ncom.apple.TimeMachine.2026-12-16-091500.local\n"), nil
		}
		if name == "/bin/launchctl" && len(args) >= 2 && args[0] == "print-disabled" && args[1] == "system" {
			return []byte(`"com.example.daemon" => disabled`), nil
		}
		return nil, nil
	}

	idx := buildInstalledIndex(context.Background(), env)
	excl := map[string]bool{}

	junk, _ := scanJunk(context.Background(), env, idx, excl)
	if junk.Count != 4 { // Foo cache (6B deduped hard link), Sys cache, staleTmp, QuickLook
		t.Fatalf("unexpected junk count %d: %+v", junk.Count, junk.Items)
	}
	for _, it := range junk.Items {
		if strings.Contains(it.Path, "new.tmp") || strings.Contains(it.Path, "symlink") {
			t.Fatalf("unexpected junk item: %+v", it)
		}
		if it.Scope == "user" && strings.HasSuffix(it.Path, "com.example.Foo") && it.Size != 6 {
			t.Fatalf("hard link double-counted: %d", it.Size)
		}
	}

	leftovers, _ := scanLeftovers(context.Background(), env, idx, excl)
	if leftovers.Count != 3 {
		t.Fatalf("expected 3 leftovers, got %d: %+v", leftovers.Count, leftovers.Items)
	}
	if leftovers.Items[0].Confidence != "high" || leftovers.Items[1].Confidence != "low" || leftovers.Items[2].Confidence != "low" {
		t.Fatalf("unexpected leftover confidence sorting: %+v", leftovers.Items)
	}

	launch, _ := scanLaunch(context.Background(), env, idx, excl)
	if launch.Count != 4 {
		t.Fatalf("expected 4 launch items, got %d", launch.Count)
	}
	states := map[string]string{}
	for _, it := range launch.Items {
		states[it.Label] = it.LaunchState
	}
	if states["com.broken.agent"] != "broken" || states["com.orphan.agent"] != "orphaned" ||
		states["com.example.active"] != "active" || states["com.example.daemon"] != "disabled" {
		t.Fatalf("unexpected launch states: %+v", states)
	}

	dev, _ := scanDeveloper(context.Background(), env, idx, excl)
	if dev.Count != 2 {
		t.Fatalf("expected 2 developer items, got %d", dev.Count)
	}

	browser, _ := scanBrowser(context.Background(), env, idx, excl)
	if browser.Count != 1 || !browser.Items[0].Running {
		t.Fatalf("expected running Chrome cache item, got %+v", browser.Items)
	}

	snaps, _ := scanSnapshots(context.Background(), env, excl)
	if snaps.Count != 1 || snaps.Items[0].Size != -1 || snaps.Items[0].Target != "2026-12-16-091500" {
		t.Fatalf("unexpected snapshots: %+v", snaps.Items)
	}

	misc, _ := scanTrashMisc(context.Background(), env, excl)
	if misc.Count != 4 { // Trash, Installer.dmg, Desktop/.DS_Store, broken-link
		t.Fatalf("expected 4 trash_misc items, got %d: %+v", misc.Count, misc.Items)
	}
	for _, it := range misc.Items {
		if strings.Contains(it.Path, ".git") || strings.Contains(it.Path, "My.app") {
			t.Fatalf("excluded bundle/git leaked into misc: %+v", it)
		}
		if strings.HasSuffix(it.Path, "Installer.dmg") && !it.Old {
			t.Fatal("expected 14d installer to have Old=true")
		}
	}

	maint := scanMaintenance()
	if maint.Count != 3 || maint.Items[0].Size != -1 {
		t.Fatalf("unexpected maintenance: %+v", maint)
	}
}

func TestPrivilegedPolicyAndExecution(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	caches := filepath.Join(root, "Library/Caches")
	prefs := filepath.Join(root, "Library/Preferences")
	daemons := filepath.Join(root, "Library/LaunchDaemons")
	receipts := filepath.Join(root, "Library/Receipts")
	for _, d := range []string{caches, prefs, daemons, receipts, filepath.Join(root, "System/Library")} {
		_ = os.MkdirAll(d, 0700)
	}

	allowedCache := filepath.Join(caches, "com.example.App")
	_ = os.MkdirAll(allowedCache, 0700)
	_ = os.WriteFile(filepath.Join(allowedCache, "a"), []byte("x"), 0600)
	appleCache := filepath.Join(caches, "com.apple.Safari")
	_ = os.MkdirAll(appleCache, 0700)
	menviaCache := filepath.Join(caches, "local.menvia.desktop")
	_ = os.MkdirAll(menviaCache, 0700)
	badPref := filepath.Join(prefs, "notaplist.txt")
	_ = os.WriteFile(badPref, []byte("x"), 0600)
	goodDaemon := filepath.Join(daemons, "com.example.daemon.plist")
	_ = os.WriteFile(goodDaemon, []byte("plist"), 0600)
	symCache := filepath.Join(caches, "com.example.sym")
	_ = os.Symlink(filepath.Join(root, "System"), symCache)

	policy := privPolicy{
		rules: []privPrefixRule{
			{dir: caches},
			{dir: prefs, directOnly: true, exts: []string{".plist"}},
			{dir: daemons, directOnly: true, exts: []string{".plist"}},
			{dir: receipts, directOnly: true, exts: []string{".bom", ".plist", ".pkg"}},
		},
		daemonsDir:    daemons,
		denyExact:     []string{filepath.Join(root, "System")},
		denyPrefixes:  []string{filepath.Join(root, "System") + "/"},
		allowNonLocal: true,
	}

	for _, bad := range []string{
		caches,
		filepath.Join(root, "System/Library"),
		filepath.Join(caches, "../System"),
		appleCache,
		menviaCache,
		badPref,
		symCache,
	} {
		if isAllowedPrivilegedRemovePath(bad, policy) {
			t.Fatalf("unsafe path allowed: %s", bad)
		}
	}
	if !isAllowedPrivilegedRemovePath(allowedCache, policy) || !isAllowedPrivilegedRemovePath(goodDaemon, policy) {
		t.Fatal("valid paths rejected")
	}

	var calls []string
	res := executePrivilegedManifest(PrivilegedManifest{
		Version: 1,
		Ops: []PrivilegedOp{
			{ID: "1", Kind: "remove_path", Path: allowedCache, Identity: stampPath(allowedCache)},
			{ID: "2", Kind: "remove_path", Path: appleCache, Identity: stampPath(appleCache)},
			{ID: "3", Kind: "disable_system_service", Path: goodDaemon, Identity: stampPath(goodDaemon), Label: "com.example.daemon"},
			{ID: "4", Kind: "enable_system_service", Path: goodDaemon, Identity: stampPath(goodDaemon), Label: "com.example.daemon"},
			{ID: "5", Kind: "delete_local_snapshot", Snapshot: "bad;rm"},
			{ID: "6", Kind: "delete_local_snapshot", Snapshot: "2026-12-16-091500"},
			{ID: "7", Kind: "flush_dns"},
			{ID: "8", Kind: "clear_font_cache"},
		},
	}, policy, func(name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil, nil
	})

	if _, err := os.Stat(allowedCache); !os.IsNotExist(err) {
		t.Fatal("allowedCache was not removed")
	}
	if _, err := os.Stat(appleCache); err != nil {
		t.Fatal("appleCache should not be removed")
	}
	if len(res.Entries) != 8 || !res.Entries[0].OK || res.Entries[1].OK || !res.Entries[2].OK || !res.Entries[3].OK || res.Entries[4].OK || !res.Entries[5].OK || !res.Entries[6].OK || !res.Entries[7].OK {
		t.Fatalf("unexpected privileged execution results: %+v", res.Entries)
	}
	if len(calls) < 7 {
		t.Fatalf("expected system commands, got %v", calls)
	}
}

func TestCleanExecutionOrderingAndSafety(t *testing.T) {
	env, _ := makeFakeEnv(t)
	dir := t.TempDir()
	ce := newCleanEngine(dir)
	ce.env = env
	ce.ask = func(_, _, _ string) (bool, error) { return true, nil }

	trashDir := filepath.Join(env.home, ".Trash")
	oldTrash := filepath.Join(trashDir, "preexisting.txt")
	_ = os.WriteFile(oldTrash, []byte("old-trash"), 0600)

	userFile := filepath.Join(env.home, "Library/Caches/com.example.User/data.bin")
	_ = os.MkdirAll(filepath.Dir(userFile), 0700)
	_ = os.WriteFile(userFile, []byte("user-cache"), 0600)

	brokenLink := filepath.Join(env.home, "Desktop/broken-alias")
	_ = os.Symlink(filepath.Join(env.home, "missing-target"), brokenLink)
	liveTarget := filepath.Join(env.home, "Documents/real.txt")
	_ = os.WriteFile(liveTarget, []byte("real"), 0600)
	liveLink := filepath.Join(env.home, "Desktop/live-symlink")
	_ = os.Symlink(liveTarget, liveLink)

	sysPath := filepath.Join(env.systemLib, "Caches/com.example.Sys")
	_ = os.MkdirAll(sysPath, 0700)

	itUser := cleanItem("junk", "com.example.User", filepath.Dir(userFile), filepath.Dir(userFile), "", "safe", "user", "trash", "应用缓存", 10)
	itBroken := cleanItem("trash_misc", "broken-alias", brokenLink, brokenLink, brokenLink, "review", "user", "trash", "失效的替身或链接", 0)
	itLiveLink := cleanItem("junk", "live-symlink", liveLink, liveLink, liveLink, "safe", "user", "trash", "应用缓存", 0)
	itTrash := cleanItem("trash_misc", "系统废纸篓", trashDir, trashDir, "", "review", "user", "empty_trash", "废纸篓现有内容", 9)
	itTrash.Count = 1
	itTrash.trash, _ = readTrash(t.Context(), trashDir)
	if itTrash.trash == nil {
		t.Fatal("missing trash snapshot")
	}
	itSys := cleanItem("junk", "com.example.Sys", sysPath, sysPath, "", "safe", "system", "remove", "系统缓存", 5)
	itSys.Privileged = true
	itSys.Pro = true

	ce.report = CleanReport{
		Phase: "完成",
		Categories: []CleanCategory{
			{ID: "junk", Status: "done", Items: []CleanItem{itUser, itSys, itLiveLink}},
			{ID: "trash_misc", Status: "done", Items: []CleanItem{itTrash, itBroken}},
		},
	}

	// 1. Admin cancel must abort BEFORE touching user-space files or ~/.Trash.
	ce.runPrivileged = func(context.Context, []PrivilegedOp, string) (PrivilegedResult, error) {
		return PrivilegedResult{}, errAdminCanceled
	}
	res, err := ce.runClean([]string{itUser.ID, itTrash.ID, itSys.ID}, nil)
	if err != errAdminCanceled || !res.Canceled {
		t.Fatalf("expected admin cancel, got %+v %v", res, err)
	}
	if _, err := os.Stat(oldTrash); err != nil {
		t.Fatal("preexisting trash deleted despite admin cancel")
	}
	if _, err := os.Stat(filepath.Dir(userFile)); err != nil {
		t.Fatal("user file touched despite admin cancel")
	}

	// 2. Successful run empties pre-existing Trash BEFORE moving user item into Trash,
	//    allows broken symlink removal, and rejects live symlink even if injected into report.
	var order []string
	ce.runPrivileged = func(_ context.Context, ops []PrivilegedOp, _ string) (PrivilegedResult, error) {
		order = append(order, "priv")
		return PrivilegedResult{Entries: []PrivilegedEntry{{ID: itSys.ID, OK: true}}}, nil
	}
	ce.trash = func(p string) error {
		order = append(order, "trash")
		if _, err := os.Stat(oldTrash); !os.IsNotExist(err) {
			t.Fatal("old trash must be emptied BEFORE trashing new items")
		}
		return os.Rename(p, filepath.Join(trashDir, filepath.Base(p)))
	}
	res, err = ce.runClean([]string{itUser.ID, itBroken.ID, itLiveLink.ID, itTrash.ID, itSys.ID}, nil)
	if err != nil || res.Canceled || res.TrashedCount != 2 || res.RemovedCount != 2 || res.FailedCount != 1 {
		t.Fatalf("unexpected run result: %+v %v", res, err)
	}
	if !slices.Equal(order, []string{"priv", "trash", "trash"}) {
		t.Fatalf("unexpected execution order: %v", order)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "com.example.User")); err != nil {
		t.Fatal("newly trashed item missing from Trash")
	}
	if _, err := os.Lstat(filepath.Join(trashDir, "broken-alias")); err != nil {
		t.Fatal("broken symlink missing from Trash")
	}
	if _, err := os.Stat(liveTarget); err != nil {
		t.Fatal("live symlink target must not be touched")
	}
}

func TestRelatedFilesWithSystem(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	sysLib := filepath.Join(root, "Library")
	for _, p := range []string{
		filepath.Join(home, "Library/Caches/com.example.App"),
		filepath.Join(home, "Library/Cookies"),
		filepath.Join(home, "Library/Preferences/ByHost"),
		filepath.Join(home, "Library/Group Containers/TEAM123456.com.example.App"),
		filepath.Join(sysLib, "Application Support/com.example.App"),
		filepath.Join(sysLib, "Receipts"),
	} {
		_ = os.MkdirAll(p, 0700)
	}
	_ = os.WriteFile(filepath.Join(home, "Library/Cookies/com.example.App.binarycookies"), []byte("c"), 0600)
	_ = os.WriteFile(filepath.Join(home, "Library/Preferences/ByHost/com.example.App.ABC.plist"), []byte("p"), 0600)
	_ = os.WriteFile(filepath.Join(sysLib, "Receipts/com.example.App.plist"), []byte("r"), 0600)

	got := relatedFilesWithSystem("com.example.App", home, sysLib)
	if len(got) != 6 {
		t.Fatalf("expected 6 related paths (user + system), got %d: %v", len(got), got)
	}
}

func TestCleanProGatingAndDowngrade(t *testing.T) {
	previousKey := licensePublicKey
	licensePublicKey = "88d5da75eaa1113aa693b618fb670fefb8dfaf9e745ab7874007cca80b74bd5d"
	defer func() { licensePublicKey = previousKey }()

	dir := t.TempDir()
	c := configure(dir)
	t.Cleanup(c.clean.stop)
	c.clean.env, _ = makeFakeEnv(t)
	c.clean.ask = func(_, _, _ string) (bool, error) { return true, nil }
	c.clean.trash = func(p string) error { return os.RemoveAll(p) }

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	c.license.now = func() time.Time { return now }

	freePath := filepath.Join(c.clean.env.home, "Library/Caches/com.free.app")
	proPath := filepath.Join(c.clean.env.home, "Library/Developer/Xcode/DerivedData")
	_ = os.MkdirAll(freePath, 0700)
	_ = os.MkdirAll(proPath, 0700)

	itFree := cleanItem("junk", "com.free.app", freePath, freePath, freePath, "safe", "user", "trash", "应用缓存", 4)
	itPro := cleanItem("developer", "Xcode DerivedData", proPath, proPath, proPath, "safe", "user", "trash", "开发构建与包缓存", 4)
	itPro.Pro = true
	c.clean.report = CleanReport{
		Phase: "完成",
		Categories: []CleanCategory{
			{ID: "junk", Status: "done", Items: []CleanItem{itFree}},
			{ID: "developer", Status: "done", Items: []CleanItem{itPro}},
		},
	}

	// Free tier: can clean Free items, blocked on Pro items and enabling reminders.
	if _, err := c.RunClean([]string{itPro.ID}); err == nil || err.Error() != proPrompt {
		t.Fatalf("expected Pro prompt for developer item, got %v", err)
	}
	if err := c.SaveCleanSettings(true, false, 7); err == nil || err.Error() != proPrompt {
		t.Fatalf("expected Pro prompt for enabling watch, got %v", err)
	}
	if res, err := c.RunClean([]string{itFree.ID}); err != nil || res.TrashedCount != 1 {
		t.Fatalf("expected Free item clean to succeed, got %+v %v", res, err)
	}

	// Trial allows Pro settings and Pro clean; expiring pauses watcher while keeping clean.json settings.
	if _, err := c.StartTrial(); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveCleanSettings(true, true, 14); err != nil {
		t.Fatal(err)
	}
	if c.clean.watcher == nil {
		t.Fatal("expected uninstall watcher active during trial")
	}

	now = now.Add(15 * 24 * time.Hour)
	st := c.License()
	if st.Pro || st.Tier != "expired" {
		t.Fatalf("expected expired trial, got %+v", st)
	}
	if c.clean.watcher != nil {
		t.Fatal("expected uninstall watcher stopped on downgrade")
	}
	if !c.CleanState().Settings.WatchUninstall || !c.CleanState().Settings.PeriodicEnabled {
		t.Fatal("expected reminder preferences preserved across downgrade")
	}
	// Disabling an enabled toggle remains allowed on downgrade.
	if err := c.SaveCleanSettings(false, false, 14); err != nil {
		t.Fatalf("disabling reminder after downgrade failed: %v", err)
	}
}

func TestCleanPersistenceAndHistoryPrivacy(t *testing.T) {
	dir := t.TempDir()
	ce := newCleanEngine(dir)
	ce.env, _ = makeFakeEnv(t)
	ce.ask = func(_, _, _ string) (bool, error) { return true, nil }
	ce.trash = func(string) error { return nil }

	for i := range 25 {
		p := filepath.Join(ce.env.home, "Library/Caches", "com.secret.UserPath."+string(rune('a'+i)))
		_ = os.MkdirAll(p, 0700)
		it := cleanItem("junk", "secret", p, p, p, "safe", "user", "trash", "应用缓存", 10)
		ce.report = CleanReport{Phase: "完成", Categories: []CleanCategory{{ID: "junk", Status: "done", Items: []CleanItem{it}}}}
		if _, err := ce.runClean([]string{it.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := ce.saveSettings(false, true, 30, true, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "clean.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "com.secret.UserPath") {
		t.Fatal("clean.json must never store cleaned file paths")
	}
	reloaded := newCleanEngine(dir)
	st := reloaded.state()
	if len(st.History) != maxCleanHistory || st.Settings.PeriodicDays != 30 || !st.Settings.PeriodicEnabled {
		t.Fatalf("unexpected reloaded state: %+v", st)
	}
}

func TestCleanRemindersWatcherAndPeriodic(t *testing.T) {
	env, root := makeFakeEnv(t)
	dir := t.TempDir()
	ce := newCleanEngine(dir)
	ce.env = env
	ce.debounce = 40 * time.Millisecond

	notices := make(chan string, 4)
	ce.notifier = func(id, title, body string) {
		notices <- id
	}

	appDir := filepath.Join(root, "Applications", "Demo.app")
	plist := filepath.Join(appDir, "Contents", "Info.plist")
	_ = os.MkdirAll(filepath.Dir(plist), 0700)
	_ = os.WriteFile(plist, []byte("plist"), 0600)
	_ = os.MkdirAll(filepath.Join(env.home, "Library/Caches/com.example.Demo"), 0700)
	_ = os.WriteFile(filepath.Join(env.home, "Library/Caches/com.example.Demo/c.bin"), []byte("1234"), 0600)

	env.inspectPlists = func(paths []string) (map[string]mac.PlistMeta, error) {
		if slices.Contains(paths, plist) {
			return map[string]mac.PlistMeta{plist: {BundleID: "com.example.Demo", BundleName: "Demo"}}, nil
		}
		return map[string]mac.PlistMeta{}, nil
	}
	ce.env = env

	w := newUninstallWatcher(ce, env, 40*time.Millisecond)
	w.seedDir(filepath.Join(root, "Applications"))
	defer w.stop()

	// 1. Remove and recreate within debounce window -> NO reminder.
	_ = os.RemoveAll(appDir)
	w.processEvents(filepath.Join(root, "Applications"), []mygo.FileEvent{{Op: mygo.FileRemove, Path: "Demo.app", IsDir: true}})
	_ = os.MkdirAll(filepath.Dir(plist), 0700)
	_ = os.WriteFile(plist, []byte("plist"), 0600)
	w.processEvents(filepath.Join(root, "Applications"), []mygo.FileEvent{{Op: mygo.FileCreate, Path: "Demo.app", IsDir: true}})
	time.Sleep(80 * time.Millisecond)
	if ce.pendingReminder() != nil {
		t.Fatal("recreated app should cancel uninstall reminder")
	}

	// 2. Real removal -> debounce triggers reminder + notification.
	_ = os.RemoveAll(appDir)
	w.processEvents(filepath.Join(root, "Applications"), []mygo.FileEvent{{Op: mygo.FileRemove, Path: "Demo.app", IsDir: true}})
	for deadline := time.Now().Add(time.Second); ce.pendingReminder() == nil && time.Now().Before(deadline); {
		time.Sleep(15 * time.Millisecond)
	}
	rem := ce.pendingReminder()
	if rem == nil || rem.Kind != "uninstall" || rem.BundleID != "com.example.Demo" || rem.Count != 1 {
		t.Fatalf("expected uninstall reminder, got %+v", rem)
	}
	select {
	case gotID := <-notices:
		if gotID != "clean:uninstall:com.example.Demo" {
			t.Fatalf("unexpected notification ID: %q", gotID)
		}
	case <-time.After(time.Second):
		t.Fatal("expected uninstall notification")
	}
	if err := ce.dismissReminder(); err != nil || ce.pendingReminder() != nil {
		t.Fatalf("dismiss failed: %v", err)
	}

	// 3. Periodic reminder honors interval.
	now := env.now()
	_ = ce.saveSettings(false, true, 7, true, nil)
	if _, has := ce.checkPeriodic(true, now.Add(6*24*time.Hour)); !has || ce.pendingReminder() != nil {
		t.Fatal("periodic reminder fired too early")
	}
	if _, has := ce.checkPeriodic(true, now.Add(7*24*time.Hour)); !has || ce.pendingReminder() == nil || ce.pendingReminder().Kind != "periodic" {
		t.Fatal("periodic reminder did not fire at 7d")
	}
	if b, _ := json.Marshal(ce.pendingReminder()); !strings.Contains(string(b), "periodic") {
		t.Fatal(string(b))
	}
}
