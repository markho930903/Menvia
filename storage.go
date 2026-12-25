package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

type FileRow struct {
	Path string
	Size int64
}
type Duplicates struct {
	Files  []string
	Size   int64
	digest [32]byte
}
type ScanReport struct {
	Root, Phase, Error        string
	Count, Skipped, Hashed    int
	Total, Reclaimable        int64
	Largest, Directory, Cache []FileRow
	Duplicates                []Duplicates
	// Keep the safety metadata for groups beyond the UI's top 100 as well.
	groups     []Duplicates
	identities map[string]fileStamp
}
type storageScan struct {
	mu     sync.Mutex
	report ScanReport
	cancel context.CancelFunc
	gen    uint64
	moving bool
}

func (s *storageScan) status() ScanReport { s.mu.Lock(); defer s.mu.Unlock(); return s.report }
func (s *storageScan) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
func (s *storageScan) start(root string, full bool) error {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() || !filepath.IsAbs(root) {
		return errors.New("请选择有效的本地文件夹")
	}
	var volume unix.Statfs_t
	if err := unix.Statfs(root, &volume); err != nil {
		return err
	}
	if volume.Flags&unix.MNT_LOCAL == 0 || st.Sys().(*syscall.Stat_t).Flags&0x40000000 != 0 {
		return errors.New("请选择有效的本地文件夹")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.moving {
		return errors.New("正在执行清理，请稍候")
	}
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.gen++
	gen := s.gen
	s.report = ScanReport{Root: root, Phase: "扫描中"}
	go scanTree(ctx, root, full, func(r ScanReport) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.gen == gen {
			s.report = r
		}
	})
	return nil
}
func top(rows []FileRow, n int) []FileRow {
	slices.SortFunc(rows, func(a, b FileRow) int {
		if a.Size > b.Size {
			return -1
		}
		if a.Size < b.Size {
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	return rows[:min(n, len(rows))]
}
func summarize(sizes map[string]int64) []FileRow {
	var rows []FileRow
	for name, v := range sizes {
		if len(rows) >= 100 && (v < rows[99].Size || v == rows[99].Size && name >= rows[99].Path) {
			continue
		}
		rows = append(rows, FileRow{name, v})
		if len(rows) == 100 || len(rows) == 256 {
			rows = top(rows, 100)
		}
	}
	return top(rows, 100)
}

type candidate struct {
	path     string
	identity fileStamp
}

func makeCandidate(path string, fi fs.FileInfo) candidate {
	return candidate{path, stamp(fi)}
}

func fileHash(ctx context.Context, x candidate, buf []byte) ([32]byte, error) {
	var zero [32]byte
	f, e := os.OpenFile(x.path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return zero, e
	}
	defer f.Close()
	valid := func() bool {
		fi, err := f.Stat()
		return err == nil && fi.Mode().IsRegular() && x.identity.matches(fi)
	}
	if !valid() {
		return zero, errors.New("文件已变化")
	}
	h := sha256.New()
	for {
		if e = ctx.Err(); e != nil {
			return zero, e
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return zero, err
		}
	}
	if !valid() {
		return zero, errors.New("文件已变化")
	}
	h.Sum(zero[:0])
	return zero, nil
}
func filePartialHash(ctx context.Context, x candidate, buf []byte) ([32]byte, error) {
	var zero [32]byte
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	f, e := os.OpenFile(x.path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return zero, e
	}
	defer f.Close()
	valid := func() bool {
		fi, err := f.Stat()
		return err == nil && fi.Mode().IsRegular() && x.identity.matches(fi)
	}
	if !valid() {
		return zero, errors.New("文件已变化")
	}
	const chunk = 4096
	h := sha256.New()
	n, err := io.ReadFull(f, buf[:chunk])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return zero, err
	}
	h.Write(buf[:n])
	if x.identity.Size > chunk {
		off := max(int64(chunk), x.identity.Size-chunk)
		n2, err2 := f.ReadAt(buf[chunk:chunk*2], off)
		if n2 > 0 {
			h.Write(buf[chunk : chunk+n2])
		}
		if err2 != nil && err2 != io.EOF {
			return zero, err2
		}
	}
	if !valid() {
		return zero, errors.New("文件已变化")
	}
	h.Sum(zero[:0])
	return zero, nil
}
func scanTree(ctx context.Context, root string, full bool, publish func(ScanReport)) {
	r := ScanReport{Root: root, Phase: "扫描中"}
	dir, cache := map[string]int64{}, map[string]int64{}
	sizes := map[int64][]candidate{}
	seen := map[[2]uint64]bool{}
	last := time.Now()
	rootPrefix := root
	if !strings.HasSuffix(rootPrefix, string(os.PathSeparator)) {
		rootPrefix += string(os.PathSeparator)
	}
	rootBase := filepath.Base(root)
	baseIsCache := rootBase == "Caches" || rootBase == ".cache"
	info, err := os.Stat(root)
	if err != nil {
		r.Error = err.Error()
		r.Phase = "失败"
		publish(r)
		return
	}
	volume := info.Sys().(*syscall.Stat_t).Dev
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e != nil {
			if p == root {
				return e
			}
			r.Skipped++
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			r.Skipped++
			return nil
		}
		fi, e := d.Info()
		if e != nil {
			r.Skipped++
			return nil
		}
		st := fi.Sys().(*syscall.Stat_t)
		if st.Dev != volume || st.Flags&0x40000000 != 0 {
			r.Skipped++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		// UF_DATALESS indicates a cloud placeholder. Do not trigger downloads.
		if !fi.Mode().IsRegular() {
			r.Skipped++
			return nil
		}
		if st.Nlink > 1 {
			k := [2]uint64{uint64(st.Dev), st.Ino}
			if seen[k] {
				r.Skipped++
				return nil
			}
			seen[k] = true
		}
		r.Count++
		v := fi.Size()
		r.Total += v
		rel := strings.TrimPrefix(p, rootPrefix)
		var first string
		if sep := strings.IndexByte(rel, os.PathSeparator); sep >= 0 {
			first = rootPrefix + rel[:sep]
		} else {
			first = p
		}
		dir[first] += v
		if !baseIsCache {
			rest := rel
			offset := 0
			for {
				sep := strings.IndexByte(rest, os.PathSeparator)
				if sep < 0 {
					break
				}
				part := rest[:sep]
				nextOff := offset + sep + 1
				if part == "Caches" || part == ".cache" || part == "Cache" {
					after := rel[nextOff:]
					if sep2 := strings.IndexByte(after, os.PathSeparator); sep2 >= 0 {
						cache[rootPrefix+rel[:nextOff+sep2]] += v
					} else {
						cache[p] += v
					}
					break
				}
				rest = rest[sep+1:]
				offset = nextOff
			}
		}
		if len(r.Largest) < 100 || v >= r.Largest[99].Size {
			r.Largest = append(r.Largest, FileRow{p, v})
			if len(r.Largest) == 100 || len(r.Largest) >= 240 {
				r.Largest = top(r.Largest, 100)
			}
		}
		if full && v > 0 {
			sizes[v] = append(sizes[v], makeCandidate(p, fi))
		}
		if time.Since(last) > 200*time.Millisecond {
			last = time.Now()
			r.Largest = top(r.Largest, 100)
			publish(r)
			r.Largest = slices.Clone(r.Largest)
		}
		return nil
	})
	r.Largest = top(r.Largest, 100)
	if ctx.Err() != nil {
		r.Phase = "已取消"
		publish(r)
		return
	}
	r.Directory = summarize(dir)
	if baseIsCache {
		r.Cache = r.Directory
	} else {
		r.Cache = summarize(cache)
	}
	if err != nil {
		r.Error = err.Error()
		r.Phase = "失败"
		publish(r)
		return
	}
	identities := make(map[string]fileStamp, len(r.Largest)+len(r.Cache))
	for _, rows := range [][]FileRow{r.Largest, r.Cache} {
		for _, row := range rows {
			identities[row.Path] = stampPath(row.Path)
		}
	}
	if full && ctx.Err() == nil {
		r.Phase = "校验重复文件"
		publish(r)
		var groups [][]candidate
		for _, files := range sizes {
			if len(files) >= 2 {
				groups = append(groups, files)
			}
		}
		if len(groups) > 0 {
			workers := min(4, runtime.NumCPU(), len(groups))
			var (
				hashMu sync.Mutex
				sets   []Duplicates
				wg     sync.WaitGroup
			)
			const partialThreshold = 64 * 1024
			recordProgress := func(hashed, skipped int) {
				hashMu.Lock()
				r.Hashed += hashed
				r.Skipped += skipped
				if time.Since(last) > 200*time.Millisecond {
					last = time.Now()
					publish(r)
				}
				hashMu.Unlock()
			}
			for range workers {
				wg.Go(func() {
					buf := make([]byte, 8192)
					for ctx.Err() == nil {
						hashMu.Lock()
						if len(groups) == 0 {
							hashMu.Unlock()
							return
						}
						files := groups[0]
						groups[0] = nil
						groups = groups[1:]
						hashMu.Unlock()
						size := files[0].identity.Size
						if size > int64(len(buf)) && len(buf) < 256*1024 {
							buf = make([]byte, 256*1024)
						}
						// Keep indices into the size group instead of copying paths and file stamps.
						hashes := map[[32]byte][]int{}
						hashFile := func(i int) {
							sum, err := fileHash(ctx, files[i], buf)
							if err != nil {
								recordProgress(0, 1)
								return
							}
							recordProgress(1, 0)
							hashes[sum] = append(hashes[sum], i)
						}
						if size > partialThreshold {
							partial := map[[32]byte][]int{}
							for i, x := range files {
								if ctx.Err() != nil {
									return
								}
								sum, err := filePartialHash(ctx, x, buf)
								if err != nil {
									recordProgress(0, 1)
									continue
								}
								partial[sum] = append(partial[sum], i)
							}
							for _, matches := range partial {
								if len(matches) < 2 {
									continue
								}
								for _, i := range matches {
									if ctx.Err() != nil {
										return
									}
									hashFile(i)
								}
							}
						} else {
							for i := range files {
								if ctx.Err() != nil {
									return
								}
								hashFile(i)
							}
						}
						var localSets []Duplicates
						var localReclaim int64
						for digest, copies := range hashes {
							if len(copies) < 2 {
								continue
							}
							paths := make([]string, len(copies))
							hashMu.Lock()
							for i, idx := range copies {
								x := files[idx]
								paths[i] = x.path
								identities[x.path] = x.identity
							}
							hashMu.Unlock()
							localSets = append(localSets, Duplicates{Files: paths, Size: size, digest: digest})
							localReclaim += size * int64(len(paths)-1)
						}
						if len(localSets) > 0 {
							hashMu.Lock()
							sets = append(sets, localSets...)
							r.Reclaimable += localReclaim
							hashMu.Unlock()
						}
					}
				})
			}
			wg.Wait()
			if ctx.Err() == nil {
				r.groups = sets
				r.Duplicates = topDuplicates(sets)
			}
		}
	}
	r.Phase = "完成"
	if ctx.Err() != nil {
		r.Phase = "已取消"
		r.groups, r.Duplicates, r.Reclaimable = nil, nil, 0
	} else {
		r.identities = identities
	}
	publish(r)
}
func topDuplicates(sets []Duplicates) []Duplicates {
	slices.SortFunc(sets, func(a, b Duplicates) int {
		if c := cmp.Compare(b.Size, a.Size); c != 0 {
			return c
		}
		return strings.Compare(a.Files[0], b.Files[0])
	})
	// The report retains all groups for last-copy checks, including those outside the UI.
	return slices.Clip(sets[:min(len(sets), 100)])
}
func (c *Control) ChooseScan(kind string, duplicate bool) error {
	if duplicate {
		if err := c.requirePro(); err != nil {
			return err
		}
	}
	var root string
	switch kind {
	case "folder":
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: tr("选择要分析的文件夹"), Directory: true, Message: tr("只读扫描当前目录，不跟随符号链接，不删除文件。")})
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return nil
		}
		root = paths[0]
	case "cache":
		root, _ = os.UserCacheDir()
	default:
		return fmt.Errorf("未知扫描方式")
	}
	return c.scan.start(root, duplicate)
}
func (c *Control) ScanState() ScanReport { return c.scan.status() }
func (c *Control) StopScan()             { c.scan.stop() }
func (c *Control) Reveal(p string) error {
	r := c.scan.status()
	if r.Root == "" {
		return errors.New("尚未选择目录")
	}
	rel, e := filepath.Rel(r.Root, p)
	if e != nil || !filepath.IsLocal(rel) {
		return errors.New("请从扫描结果中选择")
	}
	if _, e = os.Lstat(p); e != nil {
		return e
	}
	mygo.Shell.ShowItemInFolder(p)
	return nil
}

// Selecting a cache directory also selects every file below it.
func coveredBy(paths map[string]bool, path string) bool {
	for {
		if paths[path] {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func (r ScanReport) validateTarget(path string) error {
	rel, err := filepath.Rel(r.Root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return errCleanChanged
	}
	parent := filepath.Dir(path)
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != parent {
		return errCleanChanged
	}
	fi, err := os.Lstat(path)
	if err != nil || (!fi.IsDir() && !fi.Mode().IsRegular()) || !r.identities[path].matches(fi) {
		return errCleanChanged
	}
	return nil
}

func (r ScanReport) validateCopies(targets map[string]bool, verifyContents bool) error {
	var buf []byte
	for _, group := range r.groups {
		touched := false
		for _, path := range group.Files {
			if coveredBy(targets, path) {
				touched = true
				if verifyContents {
					if err := r.validateTarget(path); err != nil {
						return err
					}
				}
			}
		}
		if !touched {
			continue
		}
		kept := false
		for _, path := range group.Files {
			if coveredBy(targets, path) {
				continue
			}
			parent := filepath.Dir(path)
			if resolved, err := filepath.EvalSymlinks(parent); err != nil || resolved != parent {
				continue
			}
			fi, err := os.Lstat(path)
			if err != nil || !fi.Mode().IsRegular() || !r.identities[path].matches(fi) {
				continue
			}
			if verifyContents {
				if buf == nil {
					buf = make([]byte, 256*1024)
				}
				sum, err := fileHash(context.Background(), candidate{path, r.identities[path]}, buf)
				if err != nil || sum != group.digest {
					continue
				}
			}
			kept = true
			break
		}
		if !kept {
			return errors.New("每组重复文件至少需要保留一份原件")
		}
	}
	return nil
}

func (r *ScanReport) forgetMoved(moved map[string]bool) {
	removed := func(path string) bool { return coveredBy(moved, path) }
	removeRows := func(rows []FileRow) []FileRow {
		return slices.DeleteFunc(slices.Clone(rows), func(row FileRow) bool { return removed(row.Path) })
	}
	r.Largest = removeRows(r.Largest)
	r.Cache = removeRows(r.Cache)
	r.Directory = removeRows(r.Directory)
	var groups []Duplicates
	r.Reclaimable = 0
	for _, group := range r.groups {
		group.Files = slices.DeleteFunc(slices.Clone(group.Files), removed)
		if len(group.Files) > 1 {
			groups = append(groups, group)
			r.Reclaimable += group.Size * int64(len(group.Files)-1)
		}
	}
	r.groups = groups
	r.Duplicates = topDuplicates(groups)
}

func (s *storageScan) trash(paths []string, ask func(count int, total int64, sample []string) (bool, error), move func(string) error) (int, error) {
	if len(paths) == 0 || len(paths) > 100 {
		return 0, errors.New("请从扫描结果中选择要移入废纸篓的项目")
	}
	s.mu.Lock()
	r := s.report
	if s.moving || r.Root == "" || r.Phase != "完成" {
		s.mu.Unlock()
		return 0, errors.New("请等待扫描完成后再操作")
	}
	s.moving = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.moving = false
		s.mu.Unlock()
	}()

	known := map[string]int64{}
	for _, rows := range [][]FileRow{r.Largest, r.Cache} {
		for _, row := range rows {
			known[row.Path] = row.Size
		}
	}
	for _, group := range r.Duplicates {
		for _, path := range group.Files {
			known[path] = group.Size
		}
	}
	targets := make([]string, 0, len(paths))
	targetSet := map[string]bool{}
	var totalBytes int64
	for _, path := range paths {
		size, ok := known[path]
		if !ok {
			return 0, errors.New("请从扫描结果中选择")
		}
		if targetSet[path] {
			continue
		}
		if err := r.validateTarget(path); err != nil {
			return 0, err
		}
		targetSet[path] = true
		targets = append(targets, path)
		totalBytes += size
	}
	for _, path := range targets {
		if coveredBy(targetSet, filepath.Dir(path)) {
			return 0, errCleanChanged
		}
	}
	if err := r.validateCopies(targetSet, false); err != nil {
		return 0, err
	}
	ok, err := ask(len(targets), totalBytes, targets[:min(6, len(targets))])
	if !ok || err != nil {
		return 0, err
	}
	if err := r.validateCopies(targetSet, true); err != nil {
		return 0, err
	}
	moved := map[string]bool{}
	for _, path := range targets {
		if err = r.validateTarget(path); err != nil {
			break
		}
		if err = move(path); err != nil {
			break
		}
		moved[path] = true
	}
	if len(moved) > 0 {
		s.mu.Lock()
		s.report.forgetMoved(moved)
		s.mu.Unlock()
	}
	return len(moved), err
}

func (c *Control) TrashScanItems(paths []string) (int, error) {
	return c.scan.trash(paths, func(count int, _ int64, sample []string) (bool, error) {
		detail := strings.Join(sample, "\n")
		if count > len(sample) {
			detail += fmt.Sprintf("\n… (+%d)", count-len(sample))
		}
		return confirm("将选中的文件移到废纸篓？", detail+"\n"+tr("文件将移至系统废纸篓，需要时可在废纸篓中还原。"), "移到废纸篓")
	}, mygo.Shell.TrashItem)
}
