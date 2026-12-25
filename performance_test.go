package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func BenchmarkSnapshotFullHistory(b *testing.B) {
	for _, name := range []string{"full", "quick"} {
		b.Run(name, func(b *testing.B) {
			c := &Control{meter: newMeter()}
			c.tele.data.History = make([]Point, 300)
			for b.Loop() {
				c.tele.last = time.Now().Add(-time.Second)
				if s := c.snapshot(name == "full"); len(s.History) != 300 {
					b.Fatal(len(s.History))
				}
			}
		})
	}
}

func BenchmarkCleanPolling(b *testing.B) {
	items := make([]CleanItem, 1000)
	for i := range items {
		items[i] = cleanItem("junk", "Cache", "", strconv.Itoa(i), "", "safe", "user", "trash", "应用缓存", 1024)
	}
	c := &Control{clean: &cleanEngine{progress: 7, report: CleanReport{
		Phase: "扫描中", Current: "developer", DoneModules: 3, TotalModules: 8,
		Categories: []CleanCategory{{ID: "junk", Status: "done", Items: items}},
	}}}
	for _, name := range []string{"full", "unchanged"} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				progress := uint64(7)
				if name == "full" {
					progress = 6
				}
				raw, err := json.Marshal(c.CleanScanUpdate(progress))
				if err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(len(raw)), "wire-B/op")
			}
		})
	}
}

func BenchmarkScanTree(b *testing.B) {
	for _, equal := range []bool{false, true} {
		name := "unique"
		if equal {
			name = "equal-size"
		}
		b.Run(name, func(b *testing.B) {
			root := b.TempDir()
			for i := range 2000 {
				size := i + 1
				if equal {
					size = 32
				}
				if err := os.WriteFile(filepath.Join(root, strconv.Itoa(i)), make([]byte, size), 0600); err != nil {
					b.Fatal(err)
				}
			}
			wantGroups := 0
			if equal {
				wantGroups = 1
			}
			for b.Loop() {
				var report ScanReport
				scanTree(context.Background(), root, true, func(r ScanReport) { report = r })
				if report.Count != 2000 || report.Phase != "完成" || len(report.Duplicates) != wantGroups {
					b.Fatal(report.Count, report.Phase, len(report.Duplicates))
				}
			}
		})
	}
}

func TestSnapshotHistoryIsolation(t *testing.T) {
	c := &Control{meter: newMeter()}
	c.tele.data.History = make([]Point, 300, 320)
	for i := range c.tele.data.History {
		c.tele.data.History[i].At = int64(i)
	}
	c.tele.last = time.Now().Add(-time.Second)
	first := c.QuickSnapshot()
	if len(first.History) != 300 || cap(first.History) != 300 || first.History[0].At != 1 || first.Sensors.Temperature != -1 {
		t.Fatal("invalid sliding window or unexpected sensor read")
	}
	full := c.Snapshot()
	if len(full.History) != 300 || full.History[299].At != first.History[299].At || !c.tele.withTemperature || first.History[299].Temp != -1 {
		t.Fatal("temperature upgrade changed a published point or inserted a second sample")
	}
	c.tele.last = time.Now().Add(-time.Second)
	next := c.QuickSnapshot()
	if next.History[0].At != 2 || first.History[0].At != 1 || full.History[0].At != 1 {
		t.Fatal("history changed after publication")
	}
	c.tele.last = time.Now().Add(-11 * time.Second)
	if resumed := c.QuickSnapshot(); len(resumed.History) != 1 || resumed.Received != 0 || resumed.Sent != 0 {
		t.Fatal("stale counters after sleep")
	}
}

func TestCleanScanUpdate(t *testing.T) {
	ce := cleanFixture(t)
	c := &Control{clean: ce}
	started := make(chan struct{})
	release := make(chan struct{})
	ce.env.runCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		close(started)
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := c.StartCleanScan("snapshots"); err != nil {
		t.Fatal(err)
	}
	defer c.StopCleanScan()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("scan did not start")
	}
	progress := c.CleanState().Progress
	if progress == 0 || c.CleanScanUpdate(progress) != nil || c.CleanScanUpdate(progress-1) == nil {
		t.Fatal("unchanged poll or stale token not handled")
	}
	close(release)
	waitCleanReport(t, ce, "完成")
	if s := c.CleanScanUpdate(progress); s == nil || s.Report.Phase != "完成" || s.Progress == progress {
		t.Fatal("lost final report")
	}
}

func TestSnapshotSince(t *testing.T) {
	c := &Control{}
	c.tele.last = time.Now()
	c.tele.data = Snapshot{Sequence: 500, History: make([]Point, 300)}
	for i := range c.tele.data.History {
		c.tele.data.History[i].At = int64(201 + i)
	}
	for after, count := range map[uint64]int{0: 300, 199: 300, 200: 300, 498: 2, 499: 1, 501: 300} {
		v := c.SnapshotSince(false, after)
		if len(v.History) != count || v.History[0].At != int64(501-count) {
			t.Fatal(after, len(v.History))
		}
	}
	if len(c.QuickSnapshot().History) != 300 {
		t.Fatal("poll truncated cached history")
	}
}

func BenchmarkSnapshotJSON(b *testing.B) {
	for _, after := range []uint64{0, 299} {
		b.Run("after-"+strconv.Itoa(int(after)), func(b *testing.B) {
			c := &Control{}
			c.tele.data = Snapshot{Sequence: 300, History: make([]Point, 300)}
			for i := range c.tele.data.History {
				c.tele.data.History[i] = Point{At: 1700000000 + int64(i)*2, CPU: 25.5, Memory: 12.5, GPU: 15, Temp: -1, Down: 52743, Up: 482, Watts: 8.7, Level: 90}
			}
			for b.Loop() {
				c.tele.last = time.Now()
				raw, err := json.Marshal(c.SnapshotSince(false, after))
				if err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(len(raw)), "wire-B/op")
			}
		})
	}
}

func TestRankingTiesAndHiddenCopies(t *testing.T) {
	sizes := map[string]int64{}
	var rows []FileRow
	var groups []Duplicates
	for i := range 1000 {
		name := strconv.Itoa(i)
		size := int64(i % 4)
		sizes[name] = size
		rows = append(rows, FileRow{name, size})
		groups = append(groups, Duplicates{Files: []string{name, name + "-copy"}, Size: size})
	}
	if !slices.Equal(summarize(sizes), top(rows, 100)) {
		t.Fatal("top 100 tie order changed")
	}
	r := ScanReport{groups: groups, Duplicates: topDuplicates(groups)}
	if len(r.Duplicates) != 100 || len(r.groups[100].Files) != 2 {
		t.Fatal("hidden group lost")
	}
	files := r.groups[100].Files
	if r.validateCopies(map[string]bool{files[0]: true, files[1]: true}, false) == nil {
		t.Fatal("last-copy check skipped hidden group")
	}
}

func TestScanCacheRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Caches")
	fixtureFile(t, filepath.Join(root, "group", "file"), "abcd")
	var r ScanReport
	scanTree(t.Context(), root, false, func(v ScanReport) { r = v })
	if len(r.Cache) != 1 || r.Cache[0].Size != 4 || !slices.Equal(r.Cache, r.Directory) {
		t.Fatal("cache root aggregation", r)
	}
}
