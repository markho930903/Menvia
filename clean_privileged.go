package main

import (
	"context"
	"errors"
	"fmt"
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
)

const maxPrivilegedOps = 500

var (
	errAdminCanceled = errors.New("已取消管理员授权")
	privLabelPattern = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,256}$`)
	snapshotPattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}$`)
)

type PrivilegedOp struct {
	ID             string
	Kind           string
	Path           string
	Label          string
	Snapshot       string
	Identity       fileStamp
	Owners         []string
	MissingProgram string
}

type PrivilegedManifest struct {
	Version int
	UID     int
	Ops     []PrivilegedOp
}

type PrivilegedEntry struct {
	ID    string
	OK    bool
	Error string
}

type PrivilegedResult struct {
	Entries []PrivilegedEntry
}

type privPrefixRule struct {
	dir        string
	directOnly bool
	exts       []string
}

type privPolicy struct {
	rules         []privPrefixRule
	daemonsDir    string
	denyExact     []string
	denyPrefixes  []string
	allowNonLocal bool
}

func defaultPrivPolicy() privPolicy {
	return privPolicy{
		rules: []privPrefixRule{
			{dir: "/Library/Caches"},
			{dir: "/Library/Logs"},
			{dir: "/private/tmp"},
			{dir: "/private/var/tmp"},
			{dir: "/Library/Application Support"},
			{dir: "/Library/HTTPStorages"},
			{dir: "/Library/WebKit"},
			{dir: "/Library/Containers"},
			{dir: "/Library/Group Containers"},
			{dir: "/Library/Application Scripts"},
			{dir: "/Library/Preferences", directOnly: true, exts: []string{".plist"}},
			{dir: "/Library/LaunchAgents", directOnly: true, exts: []string{".plist"}},
			{dir: "/Library/LaunchDaemons", directOnly: true, exts: []string{".plist"}},
			{dir: "/Library/Receipts", directOnly: true, exts: []string{".bom", ".plist", ".pkg"}},
			{dir: "/Library/Saved Application State", directOnly: true, exts: []string{".savedstate"}},
		},
		daemonsDir: "/Library/LaunchDaemons",
		denyExact: []string{
			"/System", "/usr", "/bin", "/sbin", "/Applications", "/Users", "/Library",
			"/Library/Apple", "/Library/Keychains", "/Library/Security", "/Library/Extensions",
			"/Library/Application Support/Apple", "/Library/Application Support/com.apple.TCC",
		},
		denyPrefixes: []string{
			"/System/", "/usr/", "/bin/", "/sbin/", "/Applications/", "/Users/",
			"/Library/Apple/", "/Library/Keychains/", "/Library/Security/", "/Library/Extensions/",
			"/Library/Application Support/Apple/", "/Library/Application Support/com.apple.TCC/",
		},
	}
}

func isProtectedID(id string) bool {
	if id == "" || len(id) > 256 {
		return true
	}
	lower := strings.ToLower(id)
	return lower == "local.menvia.desktop" ||
		strings.HasPrefix(lower, "local.menvia.desktop.") ||
		strings.HasPrefix(lower, "com.apple.") ||
		strings.HasPrefix(lower, "group.com.apple.") ||
		strings.HasPrefix(lower, "systemgroup.com.apple.")
}

func isProtectedSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return true
	}
	lower := strings.ToLower(seg)
	switch lower {
	case "menvia", "apple", "crashreporter", "systemconfiguration", ".globalpreferences",
		"clouddocs", "addressbook", "mobilesync", "syncservices", "knowledge", "coredata", "metadata":
		return true
	}
	return isProtectedID(lower) ||
		strings.HasPrefix(lower, ".globalpreferences") ||
		strings.HasPrefix(lower, "com.apple.") ||
		strings.HasPrefix(lower, "group.com.apple.") ||
		strings.HasPrefix(lower, "systemgroup.com.apple.") ||
		strings.HasPrefix(lower, "local.menvia.desktop")
}

func isAllowedPrivilegedRemovePath(p string, policy privPolicy) bool {
	if p == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return false
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return false
	}
	if slices.Contains(policy.denyExact, p) {
		return false
	}
	for _, dp := range policy.denyPrefixes {
		if strings.HasPrefix(p, dp) {
			return false
		}
	}
	var matched *privPrefixRule
	for i := range policy.rules {
		r := &policy.rules[i]
		if p != r.dir && strings.HasPrefix(p, r.dir+"/") {
			matched = r
			break
		}
	}
	if matched == nil {
		return false
	}
	evalDir, err := filepath.EvalSymlinks(matched.dir)
	if err != nil || evalDir != matched.dir {
		return false
	}
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil || evalParent != filepath.Dir(p) {
		return false
	}
	if evalParent != evalDir && !strings.HasPrefix(evalParent, evalDir+"/") {
		return false
	}
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || st.Flags&0x40000000 != 0 {
		return false
	}
	if !policy.allowNonLocal {
		var vol unix.Statfs_t
		if err := unix.Statfs(p, &vol); err != nil || vol.Flags&unix.MNT_LOCAL == 0 {
			return false
		}
	}
	base := filepath.Base(p)
	targetEval := filepath.Join(evalParent, base)
	rel, err := filepath.Rel(evalDir, targetEval)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return false
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) > 1 && !(filepath.Base(matched.dir) == "Logs" && len(parts) == 2 && parts[0] == "DiagnosticReports") {
		return false
	}
	if isProtectedSegment(parts[0]) || isProtectedSegment(base) {
		return false
	}
	if matched.directOnly && (evalParent != evalDir || (!fi.Mode().IsRegular() && !strings.HasSuffix(base, ".savedState"))) {
		return false
	}
	if len(matched.exts) > 0 && !slices.Contains(matched.exts, strings.ToLower(filepath.Ext(base))) {
		return false
	}
	return true
}

func isValidSystemDaemonPlist(p string, policy privPolicy) bool {
	if policy.daemonsDir == "" || filepath.Dir(p) != policy.daemonsDir {
		return false
	}
	if strings.ToLower(filepath.Ext(p)) != ".plist" || isProtectedSegment(filepath.Base(p)) {
		return false
	}
	return isAllowedPrivilegedRemovePath(p, policy)
}

func isValidSystemLabel(label string) bool {
	return privLabelPattern.MatchString(label) && !isProtectedID(label)
}

func isIgnorableBootoutErr(out []byte, err error) bool {
	if err == nil {
		return true
	}
	msg := strings.ToLower(string(out))
	if strings.Contains(msg, "could not find") || strings.Contains(msg, "no such process") || strings.Contains(msg, "not loaded") {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		return code == 3 || code == 113
	}
	return false
}

func runSystemCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

type commandRunner func(name string, args ...string) ([]byte, error)

func withServiceUnloaded(domain, path string, run commandRunner, change func() error) error {
	before := stampPath(path)
	if !before.Mode.IsRegular() || before.Ino == 0 {
		return errCleanChanged
	}
	out, err := run("/bin/launchctl", "bootout", domain, path)
	if !isIgnorableBootoutErr(out, err) {
		return fmt.Errorf("launchctl bootout: %w", err)
	}
	if before != stampPath(path) {
		return errCleanChanged
	}
	changeErr := change()
	if changeErr != nil && err == nil && before == stampPath(path) {
		// Only restore a service this operation actually unloaded.
		_, restoreErr := run("/bin/launchctl", "bootstrap", domain, path)
		return errors.Join(changeErr, restoreErr)
	}
	return changeErr
}

func setServiceEnabled(domain, path, label string, enabled bool, run commandRunner) error {
	service := domain + "/" + label
	if !enabled {
		return withServiceUnloaded(domain, path, run, func() error {
			_, err := run("/bin/launchctl", "disable", service)
			return err
		})
	}
	if _, err := run("/bin/launchctl", "enable", service); err != nil {
		return err
	}
	if _, err := run("/bin/launchctl", "bootstrap", domain, path); err != nil {
		_, rollbackErr := run("/bin/launchctl", "disable", service)
		return errors.Join(err, rollbackErr)
	}
	return nil
}

func removePrivileged(op PrivilegedOp, uid int, policy privPolicy, run commandRunner) error {
	if !isAllowedPrivilegedRemovePath(op.Path, policy) {
		return errors.New("受保护或不受支持的系统路径")
	}
	parent := filepath.Dir(op.Path)
	parentID := stampPath(parent)
	root, err := openCleanRoot(parent, parentID)
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(op.Path)
	fi, err := root.Lstat(name)
	if err != nil || !op.Identity.matches(fi) || parentID.Dev != op.Identity.Dev {
		return errCleanChanged
	}
	if parent == "/private/tmp" || parent == "/private/var/tmp" {
		if !staleTemp(context.Background(), op.Path, time.Now().Add(-7*24*time.Hour)) {
			return errCleanChanged
		}
	}
	if op.MissingProgram != "" {
		if _, err := os.Stat(op.MissingProgram); !os.IsNotExist(err) {
			return errCleanChanged
		}
	}
	remove := func() error { return removeChild(root, name, op.Identity, parentID.Dev, nil) }
	switch parent {
	case policy.daemonsDir:
		return withServiceUnloaded("system", op.Path, run, remove)
	case "/Library/LaunchAgents":
		if uid <= 0 {
			return errCleanChanged
		}
		return withServiceUnloaded("gui/"+strconv.Itoa(uid), op.Path, run, remove)
	default:
		return remove()
	}
}

func executePrivilegedManifest(m PrivilegedManifest, policy privPolicy, runCmd commandRunner) PrivilegedResult {
	if runCmd == nil {
		runCmd = runSystemCommand
	}
	limit := min(len(m.Ops), maxPrivilegedOps)
	res := PrivilegedResult{Entries: make([]PrivilegedEntry, 0, limit)}
	for _, op := range m.Ops[:limit] {
		entry := PrivilegedEntry{ID: op.ID, OK: true}
		var err error
		switch op.Kind {
		case "remove_path":
			err = removePrivileged(op, m.UID, policy, runCmd)
		case "disable_system_service", "enable_system_service":
			if !isValidSystemLabel(op.Label) || !isValidSystemDaemonPlist(op.Path, policy) || op.Identity.Ino == 0 || op.Identity != stampPath(op.Path) {
				err = errors.New("无效的系统服务标识")
			} else {
				err = setServiceEnabled("system", op.Path, op.Label, op.Kind == "enable_system_service", runCmd)
			}
		case "delete_local_snapshot":
			if !snapshotPattern.MatchString(op.Snapshot) {
				err = errors.New("无效的快照标识")
			} else {
				_, err = runCmd("/usr/bin/tmutil", "deletelocalsnapshots", op.Snapshot)
			}
		case "flush_dns":
			if _, cmdErr := runCmd("/usr/bin/dscacheutil", "-flushcache"); cmdErr != nil {
				err = cmdErr
			} else {
				_, err = runCmd("/usr/bin/killall", "-HUP", "mDNSResponder")
			}
		case "clear_font_cache":
			if _, cmdErr := runCmd("/usr/bin/atsutil", "databases", "-remove"); cmdErr != nil {
				err = cmdErr
			} else {
				_, _ = runCmd("/usr/bin/atsutil", "server", "-shutdown")
				_, _ = runCmd("/usr/bin/atsutil", "server", "-ping")
			}
		default:
			err = errors.New("未知的系统清理操作")
		}
		if err != nil {
			entry.OK = false
			entry.Error = err.Error()
		}
		res.Entries = append(res.Entries, entry)
	}
	return res
}
