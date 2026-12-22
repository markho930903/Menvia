package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var errCleanChanged = errors.New("文件已变化，请重新扫描")

// A path alone cannot identify the file that the user reviewed.
type fileStamp struct {
	Dev      int32
	Ino      uint64
	Mode     fs.FileMode
	Size     int64
	Modified int64
	Changed  int64
}

func stamp(fi fs.FileInfo) fileStamp {
	st := fi.Sys().(*syscall.Stat_t)
	return fileStamp{st.Dev, st.Ino, fi.Mode(), fi.Size(), fi.ModTime().UnixNano(), st.Ctimespec.Nano()}
}

func stampPath(path string) fileStamp {
	fi, err := os.Lstat(path)
	if err != nil {
		return fileStamp{}
	}
	return stamp(fi)
}

func (s fileStamp) matches(fi fs.FileInfo) bool {
	return fi != nil && s.Ino != 0 && stamp(fi) == s && fi.Sys().(*syscall.Stat_t).Flags&0x40000000 == 0
}

func localPath(path string) bool {
	var vol unix.Statfs_t
	return unix.Statfs(path, &vol) == nil && vol.Flags&unix.MNT_LOCAL != 0
}

// Check the opened directory, not just its name. All subsequent operations use
// one child name relative to a pinned parent, including recursive removal.
func openCleanRoot(path string, expected fileStamp) (*os.Root, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path || !expected.Mode.IsDir() || !localPath(path) {
		return nil, errCleanChanged
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	fi, err := root.Stat(".")
	if err != nil || !expected.matches(fi) {
		root.Close()
		return nil, errCleanChanged
	}
	return root, nil
}

func removeChild(parent *os.Root, name string, expected fileStamp, device int32, reviewed map[string]fileStamp) error {
	if !isValidTrashChildName(name) || expected.Dev != device {
		return errCleanChanged
	}
	fi, err := parent.Lstat(name)
	if err != nil || !expected.matches(fi) {
		return errCleanChanged
	}
	if fi.IsDir() {
		dir, err := parent.OpenRoot(name)
		if err != nil {
			return err
		}
		defer dir.Close()
		opened, err := dir.Stat(".")
		if err != nil || !expected.matches(opened) {
			return errCleanChanged
		}
		entries, err := fs.ReadDir(dir.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child, err := dir.Lstat(entry.Name())
			if err != nil {
				return err
			}
			identity := stamp(child)
			if reviewed != nil && reviewed[filepath.Join(dir.Name(), entry.Name())] != identity {
				return errCleanChanged
			}
			if err := removeChild(dir, entry.Name(), identity, device, reviewed); err != nil {
				return err
			}
		}
		current, err := parent.Lstat(name)
		if err != nil || !os.SameFile(opened, current) {
			return errCleanChanged
		}
	}
	return parent.Remove(name)
}

type trashSnapshot struct {
	root    fileStamp
	entries map[string]fileStamp
	total   int64
	count   int
}

// Record descendants as well as the top-level names: changes to an existing
// file inside a trashed folder do not change the folder's timestamps.
func snapshotTrash(ctx context.Context, root *os.Root, identity fileStamp) (*trashSnapshot, error) {
	snapshot := &trashSnapshot{root: identity, entries: make(map[string]fileStamp)}
	seen := map[uint64]bool{}
	err := fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		st := fi.Sys().(*syscall.Stat_t)
		if st.Dev != identity.Dev || st.Flags&0x40000000 != 0 {
			return errCleanChanged
		}
		snapshot.entries[filepath.Join(root.Name(), rel)] = stamp(fi)
		if filepath.Dir(rel) == "." {
			snapshot.count++
		}
		if fi.Mode().IsRegular() && !seen[st.Ino] {
			if st.Nlink > 1 {
				seen[st.Ino] = true
			}
			snapshot.total += fi.Size()
		}
		return nil
	})
	return snapshot, err
}

func readTrash(ctx context.Context, path string) (*trashSnapshot, error) {
	identity := stampPath(path)
	root, err := openCleanRoot(path, identity)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return snapshotTrash(ctx, root, identity)
}

func (t *trashSnapshot) empty(path string) error {
	if t == nil || len(t.entries) == 0 {
		return errCleanChanged
	}
	root, err := openCleanRoot(path, t.root)
	if err != nil {
		return err
	}
	defer root.Close()
	current, err := snapshotTrash(context.Background(), root, t.root)
	if err != nil {
		return err
	}
	if !maps.Equal(current.entries, t.entries) {
		return errCleanChanged
	}
	for full, expected := range t.entries {
		if filepath.Dir(full) != path {
			continue
		}
		if err := removeChild(root, filepath.Base(full), expected, t.root.Dev, t.entries); err != nil {
			return err
		}
	}
	return nil
}

// A directory mtime does not change when an existing descendant is written.
func staleTemp(ctx context.Context, path string, cutoff time.Time) bool {
	root := stampPath(path)
	count := 0
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 10000 || ctx.Err() != nil {
			return errCleanChanged
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		if st.Dev != root.Dev || st.Flags&0x40000000 != 0 || (!info.IsDir() && !info.Mode().IsRegular()) || !info.ModTime().Before(cutoff) {
			return errCleanChanged
		}
		return nil
	})
	return err == nil
}

func (it CleanItem) validTarget(env cleanEnv) bool {
	fi, err := os.Lstat(it.Path)
	if err != nil || !it.identity.matches(fi) {
		return false
	}
	if it.ReasonKey == "陈旧临时文件" && !staleTemp(context.Background(), it.Path, env.now().Add(-7*24*time.Hour)) {
		return false
	}
	if it.LaunchState == "broken" {
		if _, err := os.Stat(it.Program); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func checkRunningOwners(owners []string, runningIDs func() ([]string, error)) error {
	if len(owners) == 0 {
		return nil
	}
	if runningIDs == nil {
		return errCleanChanged
	}
	ids, err := runningIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		for _, owner := range owners {
			if strings.EqualFold(id, owner) {
				return errors.New("正在运行的应用缓存不可直接清理")
			}
		}
	}
	return nil
}
