package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cleanFixture(t *testing.T) *cleanEngine {
	t.Helper()
	ce := newCleanEngine(t.TempDir())
	ce.env, _ = makeFakeEnv(t)
	ce.ask = func(string, string, string) (bool, error) { return true, nil }
	ce.trash = func(string) error { t.Fatal("unexpected trash operation"); return nil }
	ce.runPrivileged = func(context.Context, []PrivilegedOp, string) (PrivilegedResult, error) {
		t.Fatal("unexpected privileged operation")
		return PrivilegedResult{}, nil
	}
	return ce
}

func fixtureFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func runFixtureItem(t *testing.T, ce *cleanEngine, cat CleanCategory) CleanRunResult {
	t.Helper()
	if len(cat.Items) != 1 {
		t.Fatalf("expected one %s item, got %d", cat.ID, len(cat.Items))
	}
	ce.report = CleanReport{Phase: "完成", Categories: []CleanCategory{cat}}
	res, err := ce.runClean([]string{cat.Items[0].ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestTrashSnapshotRejectsChanges(t *testing.T) {
	for _, change := range []string{"unavailable", "redirected", "replaced", "new entry", "same name", "nested write"} {
		t.Run(change, func(t *testing.T) {
			ce := cleanFixture(t)
			dir := filepath.Join(ce.env.home, ".Trash")
			child := filepath.Join(dir, "original")
			other := filepath.Join(ce.env.home, "Documents", "unrelated")
			fixtureFile(t, child, "old")
			nested := filepath.Join(dir, "folder", "document")
			fixtureFile(t, nested, "initial")
			fixtureFile(t, other, "keep")
			cat, _ := scanTrashMisc(t.Context(), ce.env, nil)
			ce.ask = func(string, string, string) (bool, error) {
				switch change {
				case "nested write":
					fixtureFile(t, nested, "new contents")
				case "new entry":
					fixtureFile(t, filepath.Join(dir, "new"), "keep")
				case "same name":
					if err := os.Remove(child); err != nil {
						t.Fatal(err)
					}
					fixtureFile(t, child, "replacement")
				default:
					if err := os.Rename(dir, dir+".old"); err != nil {
						t.Fatal(err)
					}
					if change == "redirected" {
						if err := os.Symlink(filepath.Dir(other), dir); err != nil {
							t.Fatal(err)
						}
					}
					if change == "replaced" {
						fixtureFile(t, child, "replacement")
					}
				}
				return true, nil
			}
			res := runFixtureItem(t, ce, cat)
			if res.FailedCount != 1 || res.RemovedCount != 0 {
				t.Fatalf("unexpected result %+v", res)
			}
			if _, err := os.Stat(other); err != nil {
				t.Fatal(err)
			}
			if change == "new entry" || change == "replaced" || change == "same name" {
				if _, err := os.Stat(child); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestCleanRechecksOwnersAndCachePaths(t *testing.T) {
	for _, name := range []string{"Chrome", "Safari", "Xcode"} {
		t.Run(name, func(t *testing.T) {
			ce := cleanFixture(t)
			rel := map[string]string{"Chrome": "Google/Chrome", "Safari": "com.apple.Safari", "Xcode": "com.apple.dt.Xcode"}[name]
			path := filepath.Join(ce.env.home, "Library/Caches", rel)
			fixtureFile(t, filepath.Join(path, "data"), "cache")
			cat, _ := scanBrowser(t.Context(), ce.env, installedIndex{}, nil)
			if name == "Xcode" {
				cat, _ = scanDeveloper(t.Context(), ce.env, installedIndex{}, nil)
			}
			if name == "Chrome" {
				res := runFixtureItem(t, ce, cat)
				if res.FailedCount != 1 || res.TrashedCount != 0 {
					t.Fatal(res)
				}
				return
			}
			ce.trash = func(p string) error {
				if p != path {
					t.Fatal(p)
				}
				return nil
			}
			if res := runFixtureItem(t, ce, cat); res.TrashedCount != 1 {
				t.Fatal(res)
			}
			wrong := filepath.Join(ce.env.home, "Documents", filepath.Base(path))
			fixtureFile(t, wrong, "personal")
			if verifyUserCleanItem(cleanItem(cat.ID, name, wrong, wrong, wrong, "safe", "user", "trash", "", 8), ce.env) {
				t.Fatal("exception escaped exact cache directory")
			}
		})
	}
}

func TestCleanOldDirectoryAndLogOwnership(t *testing.T) {
	ce := cleanFixture(t)
	path := filepath.Join(ce.env.tmpDir, "old")
	child := filepath.Join(path, "current")
	fixtureFile(t, child, "cache")
	old := ce.env.now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(child, ce.env.now(), ce.env.now()); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(ce.env.home, "Library/Logs/com.example.Removed")
	fixtureFile(t, filepath.Join(log, "data"), "12345")
	junk, _ := scanJunk(t.Context(), ce.env, installedIndex{}, nil)
	left, _ := scanLeftovers(t.Context(), ce.env, installedIndex{}, nil)
	if len(junk.Items) != 0 || len(left.Items) != 1 || left.TotalBytes != 5 {
		t.Fatalf("junk=%+v leftovers=%+v", junk, left)
	}
	if err := os.Chtimes(child, old, old); err != nil {
		t.Fatal(err)
	}
	junk, _ = scanJunk(t.Context(), ce.env, installedIndex{}, nil)
	if err := os.Chtimes(child, ce.env.now(), ce.env.now()); err != nil {
		t.Fatal(err)
	}
	if res := runFixtureItem(t, ce, junk); res.FailedCount != 1 {
		t.Fatal(res)
	}
}

func TestIgnorePathMigration(t *testing.T) {
	ce := cleanFixture(t)
	path := filepath.Join(ce.env.home, "Downloads", "private.dmg")
	fixtureFile(t, path, "test")
	cat, _ := scanTrashMisc(t.Context(), ce.env, nil)
	ce.report.Categories = []CleanCategory{cat}
	if err := ce.ignoreItem(cat.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		data, err := os.ReadFile(ce.file)
		if err != nil || strings.Contains(string(data), path) || !strings.Contains(string(data), exclusionKey(path)) {
			t.Fatal("ignore list must persist only the digest", err)
		}
		after := newCleanEngine(ce.dir)
		scan, _ := scanTrashMisc(t.Context(), ce.env, after.exclusionSetLocked())
		if len(scan.Items) != 0 {
			t.Fatal("ignored entry returned")
		}
		if err := after.restoreIgnore(after.state().Settings.Exclusions[0]); err != nil {
			t.Fatal(err)
		}
		if len(after.store.Exclusions) != 0 {
			t.Fatal("restore failed")
		}
	}
	check()
	if err := writeJSON(ce.file, cleanStore{Exclusions: []string{path}}); err != nil {
		t.Fatal(err)
	}
	reloaded := newCleanEngine(ce.dir)
	reloaded.env = ce.env
	ce = reloaded
	check()
}

func TestAdminCancelAndFailedBootout(t *testing.T) {
	ce := cleanFixture(t)
	agent := filepath.Join(ce.env.systemLib, "LaunchAgents/org.example.demo.plist")
	fixtureFile(t, agent, "test")
	cat, _ := scanLaunch(t.Context(), ce.env, installedIndex{}, nil)
	ce.report = CleanReport{Phase: "完成", Categories: []CleanCategory{cat}}
	ce.env.runCmd = func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("command before authorization")
		return nil, nil
	}
	ce.runPrivileged = func(context.Context, []PrivilegedOp, string) (PrivilegedResult, error) {
		return PrivilegedResult{}, errAdminCanceled
	}
	if res, err := ce.runClean([]string{cat.Items[0].ID}, nil); !res.Canceled || !errors.Is(err, errAdminCanceled) {
		t.Fatal(res, err)
	}
	dir := filepath.Join(ce.env.systemLib, "LaunchDaemons")
	daemon := filepath.Join(dir, "org.example.demo.plist")
	fixtureFile(t, daemon, "test")
	policy := privPolicy{daemonsDir: dir, rules: []privPrefixRule{{dir: dir, directOnly: true, exts: []string{".plist"}}}}
	op := PrivilegedOp{ID: "test", Kind: "remove_path", Path: daemon, Identity: stampPath(daemon)}
	result := executePrivilegedManifest(PrivilegedManifest{Ops: []PrivilegedOp{op}}, policy, func(string, ...string) ([]byte, error) { return nil, errors.New("bootout failed") })
	if result.Entries[0].OK {
		t.Fatal("removed after bootout failure")
	}
	if _, err := os.Stat(daemon); err != nil {
		t.Fatal(err)
	}
	var commands []string
	err := withServiceUnloaded("system", daemon, func(_ string, args ...string) ([]byte, error) {
		commands = append(commands, args[0])
		return nil, nil
	}, func() error { return errors.New("remove failed") })
	if err == nil || strings.Join(commands, ",") != "bootout,bootstrap" {
		t.Fatal(err, commands)
	}
}

func TestPrivilegedTransport(t *testing.T) {
	m := PrivilegedManifest{Version: 2, UID: 501, Ops: []PrivilegedOp{{ID: "one", Kind: "flush_dns"}}}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if _, err := decodeManifest(raw, digest, 501); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeManifest(append(raw, ' '), digest, 501); err == nil {
		t.Fatal("accepted changed data")
	}
	if _, err := decodeManifest(raw, digest, 502); err == nil {
		t.Fatal("accepted wrong UID")
	}
	if _, err := checkedResult(m.Ops, []byte("{}")); err == nil {
		t.Fatal("accepted missing results")
	}
	dir, err := os.MkdirTemp("/private/tmp", "menvia-clean-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	addr := &net.UnixAddr{Name: filepath.Join(dir, "test"), Net: "unix"}
	listener, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	for _, conn := range []*net.UnixConn{client, server} {
		if uid, err := peerUID(conn); err != nil || uid != os.Getuid() {
			t.Fatalf("credential mismatch %d %v", uid, err)
		}
	}
}

func TestTrashSnapshotNestedRemoval(t *testing.T) {
	ce := cleanFixture(t)
	dir := filepath.Join(ce.env.home, ".Trash")
	keep := filepath.Join(ce.env.home, "Documents", "outside")
	fixtureFile(t, keep, "keep")
	fixtureFile(t, filepath.Join(dir, "folder", "nested", "document"), "delete")
	if err := os.Symlink(keep, filepath.Join(dir, "folder", "link")); err != nil {
		t.Fatal(err)
	}
	cat, _ := scanTrashMisc(t.Context(), ce.env, nil)
	res := runFixtureItem(t, ce, cat)
	if res.RemovedCount != 1 || res.RemovedBytes != 6 {
		t.Fatal(res)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal(err)
	}
}
