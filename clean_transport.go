package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"github.com/markho930903/Menvia/internal/mac"
)

const maxManifestBytes = 1 << 20

// The peer UID comes from the kernel. Only the authorized helper can receive
// the selection. The helper uses the requesting user's UID for the GUI domain.
func peerUID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Xucred
	var readErr error
	if err = raw.Control(func(fd uintptr) {
		cred, readErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if readErr != nil {
		return 0, readErr
	}
	return int(cred.Uid), nil
}

func decodeManifest(data []byte, digest string, uid int) (PrivilegedManifest, error) {
	var m PrivilegedManifest
	if len(data) > maxManifestBytes || fmt.Sprintf("%x", sha256.Sum256(data)) != digest ||
		json.Unmarshal(data, &m) != nil || m.Version != 2 || m.UID != uid || uid <= 0 || len(m.Ops) == 0 || len(m.Ops) > maxPrivilegedOps {
		return PrivilegedManifest{}, errCleanChanged
	}
	seen := map[string]bool{}
	for _, op := range m.Ops {
		if op.ID == "" || seen[op.ID] {
			return PrivilegedManifest{}, errCleanChanged
		}
		seen[op.ID] = true
	}
	return m, nil
}

func runPrivilegedClean(socket, digest string) int {
	if os.Geteuid() != 0 || !filepath.IsAbs(socket) || len(digest) != 64 {
		return 1
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return 1
	}
	defer conn.Close()
	uid, err := peerUID(conn)
	if err != nil {
		return 1
	}
	if conn.SetReadDeadline(time.Now().Add(30*time.Second)) != nil {
		return 1
	}
	data, err := io.ReadAll(io.LimitReader(conn, maxManifestBytes+1))
	if err != nil {
		return 1
	}
	manifest, err := decodeManifest(data, digest, uid)
	if err != nil {
		return 1
	}
	result := executePrivilegedManifest(manifest, defaultPrivPolicy(), runSystemCommand)
	if json.NewEncoder(os.Stdout).Encode(result) != nil {
		return 1
	}
	return 0
}

func sendSelection(listener *net.UnixListener, data []byte, ops []PrivilegedOp) error {
	conn, err := listener.AcceptUnix()
	if err != nil {
		return err
	}
	defer conn.Close()
	uid, err := peerUID(conn)
	if err != nil || uid != 0 {
		return errCleanChanged
	}
	// Check again in the user's session after the admin dialog has closed.
	var owners []string
	for _, op := range ops {
		owners = append(owners, op.Owners...)
	}
	if err := checkRunningOwners(owners, mac.RunningIDs); err != nil {
		return err
	}
	if err := conn.SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return err
	}
	_, err = io.Copy(conn, bytes.NewReader(data))
	return err
}

func checkedResult(ops []PrivilegedOp, raw []byte) (PrivilegedResult, error) {
	var res PrivilegedResult
	missing := errors.New("系统未返回操作结果")
	if json.Unmarshal(raw, &res) != nil || len(res.Entries) != len(ops) {
		return PrivilegedResult{}, missing
	}
	for i, op := range ops {
		entry := res.Entries[i]
		if entry.ID != op.ID || entry.OK != (entry.Error == "") {
			return PrivilegedResult{}, missing
		}
	}
	return res, nil
}

func invokePrivilegedClean(ctx context.Context, ops []PrivilegedOp, prompt string) (PrivilegedResult, error) {
	if len(ops) == 0 {
		return PrivilegedResult{}, nil
	}
	if len(ops) > maxPrivilegedOps {
		return PrivilegedResult{}, errors.New("单次系统清理项目过多")
	}
	exe, err := os.Executable()
	if err != nil {
		return PrivilegedResult{}, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return PrivilegedResult{}, err
	}
	data, err := json.Marshal(PrivilegedManifest{Version: 2, UID: os.Getuid(), Ops: ops})
	if err != nil {
		return PrivilegedResult{}, err
	}
	if len(data) > maxManifestBytes {
		return PrivilegedResult{}, errors.New("单次系统清理项目过多")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	// Keep the socket path short enough for Darwin sockaddr_un.
	dir, err := os.MkdirTemp("/private/tmp", "menvia-clean-")
	if err != nil {
		return PrivilegedResult{}, err
	}
	defer os.Remove(dir)
	socket := filepath.Join(dir, "request")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return PrivilegedResult{}, err
	}
	sent := make(chan error, 1)
	go func() { sent <- sendSelection(listener, data, ops) }()
	script := `on run argv
   set helper to quoted form of (item 1 of argv)
   set requestSocket to quoted form of (item 2 of argv)
   set requestDigest to quoted form of (item 3 of argv)
   return do shell script (helper & " --privileged-clean " & requestSocket & " " & requestDigest) with administrator privileges with prompt (item 4 of argv)
 end run`
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script, exe, socket, digest, prompt)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	listener.Close()
	sendErr := <-sent
	if err != nil {
		msg := strings.ToLower(stderr.String())
		if strings.Contains(msg, "user canceled") || strings.Contains(msg, "-128") {
			return PrivilegedResult{}, errAdminCanceled
		}
		if sendErr != nil && !errors.Is(sendErr, net.ErrClosed) {
			return PrivilegedResult{}, sendErr
		}
		return PrivilegedResult{}, errors.New("管理员授权或系统执行失败")
	}
	if sendErr != nil {
		return PrivilegedResult{}, sendErr
	}
	return checkedResult(ops, out)
}
