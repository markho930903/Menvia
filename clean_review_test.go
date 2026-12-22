package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/markho930903/Menvia/internal/mac"
)

func waitCleanReport(t *testing.T, ce *cleanEngine, phase string) CleanReport {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := ce.state().Report
		if r.Phase == phase {
			return r
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s: %+v", phase, ce.state().Report)
	return CleanReport{}
}

func TestCleanFocusedScan(t *testing.T) {
	ce := cleanFixture(t)
	ce.env.mdfind = func(context.Context) []string { t.Error("unnecessary app index"); return nil }
	npm := filepath.Join(ce.env.home, ".npm")
	fixtureFile(t, filepath.Join(npm, "_cacache/data"), "cache")
	fixtureFile(t, filepath.Join(npm, "local/bin/tool"), "keep")
	fixtureFile(t, filepath.Join(ce.env.home, "Library/Caches/Google/Chrome/data"), "busy")
	probe := true
	ce.env.fdaProbe = func(string) bool { return probe }
	scan := func(id string) CleanReport {
		t.Helper()
		if err := ce.startScan(id); err != nil {
			t.Fatal(err)
		}
		return waitCleanReport(t, ce, "完成")
	}
	dev := slices.Index(cleanModules, "developer")
	browser := slices.Index(cleanModules, "browser")
	r := scan("developer")
	if r.NeedFDA || r.SafeBytes != 5 || r.TotalBytes != 5 || r.Categories[browser].Status != "unscanned" || r.Categories[dev].ScannedAt == 0 {
		t.Fatal(r)
	}
	it := r.Categories[dev].Items[0]
	if it.Path != filepath.Join(npm, "_cacache") {
		t.Fatal(it)
	}
	r = scan("browser")
	if !r.NeedFDA || r.TotalBytes != 9 || r.SafeBytes != 5 || !r.Categories[browser].Items[0].Running || r.Categories[dev].Items[0].ID != it.ID {
		t.Fatal(r)
	}
	probe = false
	if scan("browser").NeedFDA {
		t.Fatal("stale permission warning after rescan")
	}
	r = scan("developer")
	if r.Categories[dev].Items[0].ID == it.ID {
		t.Fatal("reused previous scan ID")
	}
	if _, err := ce.runClean([]string{it.ID}, nil); err == nil {
		t.Fatal("stale selection accepted")
	}
	ce.store.Exclusions = []string{exclusionKey(npm)}
	if len(scan("developer").Categories[dev].Items) != 0 {
		t.Fatal("ignored npm root was scanned")
	}
}

func TestCleanCancelAndRetrySnapshot(t *testing.T) {
	ce := cleanFixture(t)
	started := make(chan struct{})
	ce.env.runCmd = func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return []byte("com.apple.TimeMachine.2026-12-16-091500.local"), nil
	}
	if err := ce.startScan("snapshots"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("scan never started")
	}
	ce.stopScan()
	r := waitCleanReport(t, ce, "已取消")
	index := slices.Index(cleanModules, "snapshots")
	if r.DoneModules != 0 || r.Categories[index].Status != "unscanned" || r.Categories[index].Count != 0 {
		t.Fatal(r)
	}
	ce.env.runCmd = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("failed") }
	if err := ce.startScan("snapshots"); err != nil {
		t.Fatal(err)
	}
	c := waitCleanReport(t, ce, "完成").Categories[index]
	if c.Status != "error" || c.Error == "" {
		t.Fatal(c)
	}
}

func TestCleanReviewPolicy(t *testing.T) {
	ce := cleanFixture(t)
	app := filepath.Join(ce.env.appRoots[0], "Demo.app/Contents/Info.plist")
	fixtureFile(t, app, "plist")
	ce.env.inspectPlists = func([]string) (map[string]mac.PlistMeta, error) {
		return map[string]mac.PlistMeta{app: {BundleID: "com.google.Chrome", DisplayName: "Demo Browser"}}, nil
	}
	path := filepath.Join(ce.env.home, "Library/Caches/Demo Browser")
	fixtureFile(t, filepath.Join(path, "one"), "a")
	fixtureFile(t, filepath.Join(path, "two"), "b")
	fixtureFile(t, filepath.Join(ce.env.systemLib, "Caches/shared/data"), "c")
	idx := buildInstalledIndex(t.Context(), ce.env)
	if !idx.isRunning(idx.cacheOwners("com.google.Chrome.Helper")...) {
		t.Fatal("running parent did not protect helper cache")
	}
	cat, _ := scanJunk(t.Context(), ce.env, idx, nil)
	if cat.Count != 2 || cat.SafeBytes != 0 || cat.Items[0].Risk != "review" || !cat.Items[1].Running {
		t.Fatal(cat)
	}
	if _, risk := cat.measure(t.Context(), path, 2, "safe"); risk != "review" || !cat.Truncated {
		t.Fatal("partial size was eligible for automatic selection")
	}
	maintenance := scanMaintenance().Items[2]
	if res := runFixtureItem(t, ce, CleanCategory{ID: "maintenance", Items: []CleanItem{maintenance}}); res.FailedCount != 1 || res.MaintenanceCount != 0 {
		t.Fatal(res)
	}
}

func TestCleanOverlappingTargetsAndDisclosure(t *testing.T) {
	ce := cleanFixture(t)
	path := filepath.Join(ce.env.home, "Library/Containers/com.example.App")
	child := filepath.Join(path, "Data/Library/Caches")
	fixtureFile(t, filepath.Join(child, "file"), "a")
	a := cleanItem("leftovers", "App", path, path, path, "review", "user", "trash", "", 1)
	b := cleanItem("browser", "Cache", child, child, child, "review", "user", "trash", "", 1)
	ce.report = CleanReport{Phase: "完成", Categories: []CleanCategory{{Items: []CleanItem{a, b}}}}
	for _, ids := range [][]string{{a.ID, b.ID}, {b.ID, a.ID}} {
		if _, err := ce.runClean(ids, nil); !errors.Is(err, errCleanChanged) {
			t.Fatal(err)
		}
	}
	detail := summarizeCleanSelection([]CleanItem{a}, []CleanItem{{Action: "snapshot", Name: "snapshot", Size: -1, Privileged: true}, {Action: "empty_trash", Path: "/Trash", Size: 12}, scanMaintenance().Items[2]})
	for _, label := range []string{tr("永久清空原有废纸篓"), tr("本地时间机器快照"), tr("需管理员授权"), tr("系统维护任务"), tr("可从废纸篓还原")} {
		if !strings.Contains(detail, label) {
			t.Fatal(detail)
		}
	}
}

func TestCleanNestedResultsPreferCache(t *testing.T) {
	parent := CleanCategory{ID: "leftovers", Items: []CleanItem{{Path: "/Containers/Example", Size: 100}}}
	child := CleanCategory{ID: "browser", Items: []CleanItem{{Path: "/Containers/Example/Cache", Size: 15}}}
	for _, pair := range [][2]CleanCategory{{parent, child}, {child, parent}} {
		r := cloneReport(CleanReport{Categories: pair[:]})
		mergeCleanCategory(&r, r.Categories[1])
		recomputeReportTotals(&r)
		if r.TotalBytes != 15 {
			t.Fatal(r)
		}
	}
}

func TestCleanTrashSnapshotExpiresAfterMove(t *testing.T) {
	ce := cleanFixture(t)
	old := filepath.Join(ce.env.home, ".Trash/old")
	fixtureFile(t, old, "old")
	fixtureFile(t, filepath.Join(ce.env.home, "Downloads/demo.dmg"), "installer")
	cat, _ := scanTrashMisc(t.Context(), ce.env, nil)
	if len(cat.Items) != 2 {
		t.Fatal(cat)
	}
	ce.report = CleanReport{Phase: "完成", Categories: []CleanCategory{cat}}
	ce.trash = func(string) error { return nil }
	for _, it := range cat.Items {
		if it.Action == "trash" {
			if _, err := ce.runClean([]string{it.ID}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	if ce.state().Report.Categories[0].Count != 0 {
		t.Fatal("stale trash action retained")
	}
}
