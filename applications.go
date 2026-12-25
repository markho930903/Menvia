package main

import (
	"context"
	"errors"
	"github.com/egoist/mygo"
	"io/fs"
	"github.com/markho930903/Menvia/internal/mac"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

func confirm(title, detail, label string) (bool, error) {
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageWarning, Title: "Menvia", Message: tr(title), Detail: detail, Buttons: []string{tr("取消"), tr(label)}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1}})
	return r.Button == 1, e
}
func userApp(p string) bool {
	if !validApp(p) || strings.HasPrefix(p, "/System/") || filepath.Base(p) == "Menvia.app" {
		return false
	}
	fi, e := os.Lstat(p)
	if e != nil || !fi.IsDir() {
		return false
	}
	resolved, e := filepath.EvalSymlinks(p)
	return e == nil && resolved == p
}

var bundlePattern = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9.]+$`)

func checkExistingPath(p string) bool {
	fi, e := os.Lstat(p)
	if e != nil || fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	resolved, e := filepath.EvalSymlinks(p)
	return e == nil && resolved == p
}

func relatedFiles(id, home string) []string {
	if !bundlePattern.MatchString(id) || !strings.Contains(id, ".") || !validID(id) {
		return nil
	}
	var found []string
	add := func(p string) {
		if checkExistingPath(p) && !slices.Contains(found, p) {
			found = append(found, p)
		}
	}
	for _, rel := range []string{
		"Caches/" + id,
		"Application Support/" + id,
		"Preferences/" + id + ".plist",
		"HTTPStorages/" + id,
		"Saved Application State/" + id + ".savedState",
		"WebKit/" + id,
		"Cookies/" + id + ".binarycookies",
		"Logs/" + id,
		"Containers/" + id,
		"Group Containers/" + id,
		"Application Scripts/" + id,
		"LaunchAgents/" + id + ".plist",
	} {
		add(filepath.Join(home, "Library", rel))
	}
	byHostDir := filepath.Join(home, "Library", "Preferences", "ByHost")
	if entries, err := os.ReadDir(byHostDir); err == nil {
		prefix := id + "."
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".plist") {
				add(filepath.Join(byHostDir, e.Name()))
			}
		}
	}
	groupDir := filepath.Join(home, "Library", "Group Containers")
	if entries, err := os.ReadDir(groupDir); err == nil {
		suffix := "." + id
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), suffix) {
				add(filepath.Join(groupDir, e.Name()))
			}
		}
	}
	return found
}

func relatedFilesWithSystem(id, home, systemLib string) []string {
	found := relatedFiles(id, home)
	if !bundlePattern.MatchString(id) || !strings.Contains(id, ".") || !validID(id) || systemLib == "" {
		return found
	}
	for _, rel := range []string{
		"Caches/" + id,
		"Application Support/" + id,
		"Preferences/" + id + ".plist",
		"HTTPStorages/" + id,
		"Saved Application State/" + id + ".savedState",
		"WebKit/" + id,
		"Logs/" + id,
		"Containers/" + id,
		"Group Containers/" + id,
		"Application Scripts/" + id,
		"LaunchAgents/" + id + ".plist",
		"LaunchDaemons/" + id + ".plist",
		"Receipts/" + id + ".plist",
		"Receipts/" + id + ".bom",
	} {
		p := filepath.Join(systemLib, rel)
		if checkExistingPath(p) && !slices.Contains(found, p) {
			found = append(found, p)
		}
	}
	return found
}

type Details struct {
	App       mac.App
	Files     []string
	Sizes     map[string]int64
	CanRemove bool
}

func pathSize(root string, maxFiles int) int64 {
	fi, err := os.Lstat(root)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return 0
	}
	if !fi.IsDir() {
		return fi.Size()
	}
	var total int64
	seen := 0
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		seen++
		if seen > maxFiles {
			return filepath.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		if info, e := d.Info(); e == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func (c *Control) AppCatalog() []mac.App {
	paths := c.Apps()
	if len(paths) == 0 {
		return []mac.App{}
	}
	if infos, err := mac.AppInfos(paths); err == nil && len(infos) == len(paths) {
		for i, p := range paths {
			if infos[i].Path == "" {
				infos[i].Path = p
			}
			if infos[i].Name == "" {
				infos[i].Name = strings.TrimSuffix(filepath.Base(p), ".app")
			}
		}
		return infos
	}
	out := make([]mac.App, 0, len(paths))
	for _, p := range paths {
		if a, err := mac.AppInfo(p); err == nil {
			if a.Path == "" {
				a.Path = p
			}
			out = append(out, a)
		} else {
			name := strings.TrimSuffix(filepath.Base(p), ".app")
			out = append(out, mac.App{Name: name, Path: p})
		}
	}
	return out
}

func (c *Control) inspectAppMeta(path string) (Details, error) {
	if !validApp(path) {
		return Details{}, errors.New("应用路径无效")
	}
	a, e := mac.AppInfo(path)
	if e != nil {
		return Details{}, e
	}
	home, _ := os.UserHomeDir()
	files := relatedFilesWithSystem(a.ID, home, "/Library")
	return Details{App: a, Files: files, CanRemove: userApp(path) && validID(a.ID) && !a.Running}, nil
}

func (c *Control) InspectApp(path string) (Details, error) {
	d, e := c.inspectAppMeta(path)
	if e != nil {
		return Details{}, e
	}
	totals := make([]int64, len(d.Files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, p := range d.Files {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			totals[i] = pathSize(p, 4000)
		})
	}
	wg.Wait()
	d.Sizes = make(map[string]int64, len(d.Files))
	for i, p := range d.Files {
		d.Sizes[p] = totals[i]
	}
	return d, nil
}
func (c *Control) LocateApp(path, related string) error {
	if !validApp(path) {
		return errors.New("无效入口")
	}
	if related != "" {
		d, e := c.inspectAppMeta(path)
		if e != nil || !slices.Contains(d.Files, related) {
			return errors.New("找不到关联文件")
		}
		path = related
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}
func (c *Control) RemoveApp(path string, related []string) error {
	if len(related) > 0 {
		if err := c.requirePro(); err != nil {
			return err
		}
	}
	d, e := c.inspectAppMeta(path)
	if e != nil {
		return e
	}
	if !d.CanRemove {
		return errors.New("请先退出应用。系统应用、Menvia 和链接不可卸载")
	}
	for i, p := range related {
		if !slices.Contains(d.Files, p) || slices.Contains(related[:i], p) {
			return errors.New("关联文件已变化")
		}
	}
	identities := map[string]fileStamp{path: stampPath(path)}
	var userFiles, sysFiles []string
	for _, p := range related {
		identities[p] = stampPath(p)
		if strings.HasPrefix(p, "/Library/") {
			sysFiles = append(sysFiles, p)
		} else {
			userFiles = append(userFiles, p)
		}
	}
	lines := append([]string{path}, userFiles...)
	detail := strings.Join(lines, "\n")
	if len(sysFiles) > 0 {
		detail += "\n\n" + tr("需要管理员授权直接删除") + ":\n" + strings.Join(sysFiles, "\n")
	}
	ok, e := confirm("将应用和选中的数据移到废纸篓？", detail+"\n"+tr("所选数据可能包含你的偏好和文档。"), "移到废纸篓")
	if !ok || e != nil {
		return e
	}
	fresh, e := c.inspectAppMeta(path)
	if e != nil || !fresh.CanRemove || d.App.ID != fresh.App.ID || identities[path] != stampPath(path) {
		return errors.New("应用状态已变化，请重新检查")
	}
	for _, p := range related {
		if !slices.Contains(fresh.Files, p) || identities[p] != stampPath(p) {
			return errors.New("关联文件已变化")
		}
	}
	if len(sysFiles) > 0 {
		var ops []PrivilegedOp
		for _, p := range sysFiles {
			ops = append(ops, PrivilegedOp{ID: "rm:" + p, Kind: "remove_path", Path: p, Identity: identities[p], Owners: []string{d.App.ID}})
		}
		runner := invokePrivilegedClean
		if c.clean != nil && c.clean.runPrivileged != nil {
			runner = c.clean.runPrivileged
		}
		res, err := runner(context.Background(), ops, tr("Menvia 需要管理员权限以移除系统级应用残留。"))
		if err != nil {
			return err
		}
		if len(res.Entries) != len(ops) {
			return errors.New("系统未返回操作结果")
		}
		for i, entry := range res.Entries {
			if entry.ID != ops[i].ID {
				return errors.New("系统未返回操作结果")
			}
			if !entry.OK {
				return errors.New(entry.Error)
			}
		}
	}
	app, err := mac.AppInfo(path)
	if err != nil || app.Running || app.ID != d.App.ID || identities[path] != stampPath(path) {
		return errors.New("应用状态已变化，请重新检查")
	}
	if e = mygo.Shell.TrashItem(path); e != nil {
		return e
	}
	c.invalidateAppsCache()
	for _, p := range userFiles {
		move := func() error {
			if !checkExistingPath(p) || identities[p] != stampPath(p) {
				return errCleanChanged
			}
			return mygo.Shell.TrashItem(p)
		}
		if strings.Contains(p, "/Library/LaunchAgents/") {
			if !checkExistingPath(p) || identities[p] != stampPath(p) {
				return errCleanChanged
			}
			e = withServiceUnloaded("gui/"+strconv.Itoa(os.Getuid()), p, runSystemCommand, move)
		} else {
			e = move()
		}
		if e != nil {
			return errors.New(tr("应用已移入废纸篓，部分关联文件未移动，请检查 ") + p)
		}
	}
	return nil
}
