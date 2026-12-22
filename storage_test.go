package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestStorage(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "Library/Caches/Example"), 0700)
	for k, v := range map[string]string{"a": "hello", "b": "hello", "c": "world", "Library/Caches/Example/x": "cache", "tiny": "a"} {
		if e := os.WriteFile(filepath.Join(d, k), []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if os.Link(filepath.Join(d, "a"), filepath.Join(d, "hard")) != nil {
		t.Fatal("link")
	}
	os.Symlink(d, filepath.Join(d, "loop"))
	var r ScanReport
	scanTree(context.Background(), d, true, func(v ScanReport) { r = v })
	if r.Total != 21 || r.Count != 5 || len(r.Duplicates) != 1 || r.Reclaimable != 5 || len(r.Cache) != 1 || r.Cache[0].Size != 5 || r.Hashed != 4 || r.Skipped != 2 {
		t.Fatalf("%+v", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	scanTree(ctx, d, true, func(v ScanReport) { r = v })
	if r.Phase != "已取消" {
		t.Fatal("missing cancellation")
	}
}
func TestReplacement(t *testing.T) {
	var s storageScan
	d := t.TempDir()
	target, _ := filepath.EvalSymlinks(t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.start(d, false); s.status() }()
	}
	wg.Wait()
	if e := s.start(target, false); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100 && s.status().Phase != "完成"; i++ {
		time.Sleep(time.Millisecond)
	}
	if s.status().Root != target || s.status().Phase != "完成" {
		t.Fatal(s.status())
	}
}

func TestBoundedRanking(t *testing.T) {
	sizes := map[string]int64{}
	var sets []Duplicates
	for i := range 1000 {
		name := strconv.Itoa(i)
		sizes[name] = int64(i)
		sets = append(sets, Duplicates{Files: []string{name}, Size: int64(i)})
		if len(sets) == 256 {
			sets = topDuplicates(sets)
		}
	}
	rows := summarize(sizes)
	sets = topDuplicates(sets)
	if len(rows) != 100 || len(sets) != 100 {
		t.Fatal(len(rows), len(sets))
	}
	for i, r := range rows {
		if r.Size != int64(999-i) || sets[i].Size != r.Size {
			t.Fatal(i, r, sets[i])
		}
	}
}

func BenchmarkDirectorySummary(b *testing.B) {
	sizes := make(map[string]int64, 100000)
	for i := range 100000 {
		sizes[strconv.Itoa(i)] = int64(i)
	}
	b.Run("full-sort", func(b *testing.B) {
		for b.Loop() {
			var rows []FileRow
			for name, size := range sizes {
				rows = append(rows, FileRow{name, size})
			}
			_ = top(rows, 100)
		}
	})
	b.Run("bounded", func(b *testing.B) {
		for b.Loop() {
			_ = summarize(sizes)
		}
	})
}

func TestTrashScanItemsSafety(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(d, "a.txt")
	b := filepath.Join(d, "b.txt")
	if err := os.WriteFile(a, []byte("duplicate-data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("duplicate-data"), 0600); err != nil {
		t.Fatal(err)
	}
	var s storageScan
	scanTree(context.Background(), d, true, func(r ScanReport) {
		s.mu.Lock()
		s.report = r
		s.mu.Unlock()
	})
	confirmYes := func(int, int64, []string) (bool, error) { return true, nil }
	// Deleting all copies in a duplicate group must be rejected.
	if _, err := s.trash([]string{a, b}, confirmYes, os.Remove); err == nil {
		t.Fatal("allowed trashing every copy in a duplicate group")
	}
	// Path outside scan results must be rejected.
	if _, err := s.trash([]string{filepath.Join(d, "unknown.txt")}, confirmYes, os.Remove); err == nil {
		t.Fatal("allowed trashing unknown path")
	}
	// Keeping one copy and trashing the extra copy succeeds and updates report.
	moved, err := s.trash([]string{b}, confirmYes, os.Remove)
	if err != nil || moved != 1 {
		t.Fatalf("expected 1 moved item, got %d, %v", moved, err)
	}
	st := s.status()
	if len(st.Duplicates) != 0 || st.Reclaimable != 0 {
		t.Fatalf("duplicates not updated after trash: %+v", st)
	}
}

func TestStorageLargeDuplicatePrehash(t *testing.T) {
	d := t.TempDir()
	const size = 96 * 1024
	base := make([]byte, size)
	for i := range base {
		base[i] = byte(i%251 + 1)
	}
	dup := make([]byte, size)
	copy(dup, base)
	diffHead := make([]byte, size)
	copy(diffHead, base)
	diffHead[0] ^= 0xff
	diffTail := make([]byte, size)
	copy(diffTail, base)
	diffTail[size-1] ^= 0xff
	for name, data := range map[string][]byte{
		"a.bin":    base,
		"b.bin":    dup,
		"head.bin": diffHead,
		"tail.bin": diffTail,
	} {
		if err := os.WriteFile(filepath.Join(d, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var r ScanReport
	scanTree(context.Background(), d, true, func(v ScanReport) { r = v })
	if r.Phase != "完成" || r.Count != 4 || r.Total != 4*size {
		t.Fatalf("unexpected scan summary: %+v", r)
	}
	if len(r.Duplicates) != 1 || len(r.Duplicates[0].Files) != 2 || r.Reclaimable != size {
		t.Fatalf("unexpected duplicates: %+v", r.Duplicates)
	}
	// Only the two matching candidates should proceed to full SHA-256 hashing.
	if r.Hashed != 2 {
		t.Fatalf("expected 2 full hashes after partial prehash filter, got %d", r.Hashed)
	}
}

func TestStorageLastCopyAfterConfirmation(t *testing.T) {
	for _, change := range []string{"cache folder", "removed", "edited", "target replaced", "concurrent"} {
		t.Run(change, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, "Caches", "group")
			a, b := filepath.Join(dir, "one"), filepath.Join(dir, "two")
			fixtureFile(t, a, "copy")
			fixtureFile(t, b, "copy")
			var scan storageScan
			scanTree(t.Context(), root, true, func(r ScanReport) { scan.report = r })
			selected := b
			if change == "cache folder" {
				selected = dir
			}
			ask := func(int, int64, []string) (bool, error) {
				switch change {
				case "edited":
					fixtureFile(t, a, "edit")
				case "removed":
					return true, os.Remove(a)
				case "target replaced":
					if err := os.Remove(b); err != nil {
						t.Fatal(err)
					}
					fixtureFile(t, b, "new!")
				case "concurrent":
					if _, err := scan.trash([]string{a}, nil, nil); err == nil {
						t.Fatal("parallel trash allowed")
					}
					if err := scan.start(root, true); err == nil {
						t.Fatal("parallel scan allowed")
					}
					return false, nil
				}
				return true, nil
			}
			n, err := scan.trash([]string{selected}, ask, func(string) error { t.Fatal("unexpected move"); return nil })
			if n != 0 || (err == nil && change != "concurrent") {
				t.Fatal(n, err)
			}
		})
	}
}

func TestStorageDuplicateBatch(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 102 {
		fixtureFile(t, filepath.Join(root, strconv.Itoa(i)), "same")
	}
	var scan storageScan
	scanTree(t.Context(), root, true, func(r ScanReport) { scan.report = r })
	paths := scan.report.Duplicates[0].Files
	ask := func(int, int64, []string) (bool, error) { return true, nil }
	for _, batch := range [][]string{paths[1:101], paths[101:]} {
		if n, err := scan.trash(batch, ask, os.Remove); err != nil || n != len(batch) {
			t.Fatal(n, err)
		}
	}
	if _, err := os.Stat(paths[0]); err != nil {
		t.Fatal(err)
	}
	if scan.report.Reclaimable != 0 || len(scan.report.Duplicates) != 0 {
		t.Fatal("stale report")
	}
}
