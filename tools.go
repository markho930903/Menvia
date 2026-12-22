package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/markho930903/Menvia/internal/mac"
)

const (
	freeClipLimit = 5
	proClipLimit  = 20
)

type utility struct {
	mu         sync.Mutex
	file       string
	keep       bool
	legacy     bool
	clips      []string
	generation uint64
	awake      *exec.Cmd
	end        time.Time
}

func (u *utility) load(file string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var doc clipStore
	if json.Unmarshal(b, &doc) == nil && doc.Keep {
		u.keep = true
	} else {
		// Preserve a previous build's collection, but require explicit consent for new writes.
		u.legacy = true
		if json.Unmarshal(b, &doc.Clips) != nil {
			return
		}
	}
	saved := doc.Clips
	var clean []string
	for _, s := range saved {
		if strings.TrimSpace(s) != "" && len(s) <= 65536 && !slices.Contains(clean, s) {
			clean = append(clean, s)
			if len(clean) == proClipLimit {
				break
			}
		}
	}
	u.clips = clean
}

type clipStore struct {
	Keep  bool
	Clips []string
}

func (c *Control) KeepClips(keep bool) error {
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	before, legacy := u.keep, u.legacy
	if before && !keep {
		u.legacy = true
	}
	u.keep = keep
	if err := u.persistLocked(); err != nil {
		u.keep, u.legacy = before, legacy
		return err
	}
	u.legacy = false
	return nil
}
func (u *utility) persistLocked() error {
	if u.file == "" {
		return nil
	}
	if !u.keep {
		if !u.legacy {
			return nil
		}
		if err := os.Remove(u.file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeJSON(u.file, clipStore{true, u.clips})
}

type ToolsState struct {
	Clips        []string
	Keep, Legacy bool
	AwakeUntil   int64
	Color        string
}

// Status polling must never repeatedly serialize up to 20 clipboard entries.
type ToolStatus struct {
	AwakeUntil int64
	Color      string
}

func (c *Control) ToolStatus() ToolStatus {
	u := &c.tools
	u.mu.Lock()
	end := u.end
	u.mu.Unlock()
	return ToolStatus{end.Unix(), mac.LastColor()}
}
func (c *Control) Tools() ToolsState {
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	return ToolsState{slices.Clone(u.clips), u.keep, u.legacy, u.end.Unix(), mac.LastColor()}
}
func (c *Control) saveClipText(v string) error {
	if strings.TrimSpace(v) == "" || len(v) > 65536 {
		return errors.New("没有可保存的普通文本，已忽略隐私标记和过长内容")
	}
	pro := c.allowPro()
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.legacy {
		return errors.New("请先选择是否保留已有收藏")
	}
	exists := slices.Contains(u.clips, v)
	if !exists && !pro && len(u.clips) >= freeClipLimit {
		return errors.New(proPrompt)
	}
	limit := proClipLimit
	if !pro {
		limit = max(freeClipLimit, len(u.clips))
	}
	next := append([]string{v}, slices.DeleteFunc(slices.Clone(u.clips), func(x string) bool { return x == v })...)
	next = next[:min(len(next), limit)]
	prev := u.clips
	u.clips = next
	if err := u.persistLocked(); err != nil {
		u.clips = prev
		return err
	}
	return nil
}
func (c *Control) CaptureText() error {
	v, e := mac.Clipboard()
	if e != nil {
		return e
	}
	return c.saveClipText(v)
}
func (c *Control) AddClip(text string) error {
	return c.saveClipText(text)
}
func (c *Control) RemoveClip(index int) error {
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.legacy {
		return errors.New("请先选择是否保留已有收藏")
	}
	if index < 0 || index >= len(u.clips) {
		return errors.New("未找到该文本片段")
	}
	prev := slices.Clone(u.clips)
	u.clips = slices.Delete(u.clips, index, index+1)
	if err := u.persistLocked(); err != nil {
		u.clips = prev
		return err
	}
	return nil
}
func (c *Control) ClearClips() error {
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	prev := u.clips
	u.clips = nil
	if err := u.persistLocked(); err != nil {
		u.clips = prev
		return err
	}
	u.legacy = false
	clear(prev)
	return nil
}
func (c *Control) CopyText(text string) error {
	if len(text) > 300000 {
		return errors.New("文本过长")
	}
	mygo.Clipboard.WriteText(text)
	return nil
}
func (c *Control) PickColor() { mac.ShowColor() }
func (c *Control) Awake(minutes int) error {
	if minutes < 0 || minutes > 720 {
		return errors.New("请选择 0 到 720 分钟")
	}
	u := &c.tools
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.setAwake(time.Duration(minutes) * time.Minute)
}
func (u *utility) setAwake(d time.Duration) error {
	// Keep the existing assertion if the replacement cannot be started.
	var cmd *exec.Cmd
	if d > 0 {
		cmd = exec.Command("/usr/bin/caffeinate", "-di", "-t", strconv.Itoa(int((d+time.Second-1)/time.Second)), "-w", strconv.Itoa(os.Getpid()))
		if err := cmd.Start(); err != nil {
			return err
		}
	}
	u.generation++
	if u.awake != nil {
		_ = u.awake.Process.Signal(os.Interrupt)
	}
	u.awake = cmd
	u.end = time.Time{}
	if cmd == nil {
		return nil
	}
	u.end = time.Now().Add(d)
	go func() {
		_ = cmd.Wait()
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.awake == cmd {
			u.awake = nil
			u.end = time.Time{}
		}
	}()
	return nil
}

type Automation struct {
	Enabled            bool
	When, Mode, Menu   string
	Name               string `json:"Name,omitempty"`
	Group              string `json:"Group,omitempty"`
	Revert             bool   `json:"Revert,omitempty"`
	Pinned             bool   `json:"Pinned,omitempty"`
	Minutes, Threshold int
}

var modes = []string{"icon", "cpu", "memory", "disk", "network", "cpu_net", "gpu", "temperature", "battery"}

func checkRules(rules []Automation) error {
	if len(rules) > 16 {
		return errors.New("最多 16 条规则")
	}
	pinned := false
	for _, r := range rules {
		if r.Pinned {
			if pinned || r.When != "manual" {
				return errors.New("只能置顶一个手动场景")
			}
			pinned = true
		}
		if !slices.Contains([]string{"focus", "power", "battery", "cpu", "memory", "low", "manual"}, r.When) ||
			!slices.Contains(modes, r.Mode) ||
			!slices.Contains([]string{"none", "fold", "restore"}, r.Menu) ||
			len([]rune(r.Group)) > 20 || len([]rune(r.Name)) > 40 ||
			r.Threshold < 0 || r.Threshold > 100 || r.Minutes < 0 || r.Minutes > 720 {
			return errors.New("规则设置无效")
		}
	}
	return nil
}
func (c *Control) SaveRules(rules []Automation) error {
	if e := checkRules(rules); e != nil {
		return e
	}
	pro := c.allowPro()
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil {
		return errors.New("请先结束当前场景")
	}
	if !pro {
		// Downgrade must never block disabling or deleting existing rules.
		for _, r := range rules {
			if slices.Contains(a.rules, r) {
				continue
			}
			r.Enabled = !r.Enabled
			if !r.Enabled || !slices.Contains(a.rules, r) {
				return errors.New(proPrompt)
			}
		}
	}
	if c.menu != nil && c.menu.dir != "" {
		if e := writeJSON(filepath.Join(c.menu.dir, "rules.json"), rules); e != nil {
			return e
		}
	}
	matched := make([]bool, len(rules))
	for i, r := range rules {
		if i < len(a.rules) && a.rules[i] == r {
			matched[i] = a.matched[i]
		}
	}
	a.matched = matched
	a.rules = slices.Clone(rules)
	a.err = ""
	c.notifyWake()
	return nil
}
func focusActive() (bool, error) {
	home, _ := os.UserHomeDir()
	b, e := os.ReadFile(filepath.Join(home, "Library/DoNotDisturb/DB/Assertions.json"))
	if e != nil {
		return false, errors.New("无法读取专注模式状态")
	}
	var v struct {
		Data []struct{ StoreAssertionRecords []json.RawMessage }
	}
	if json.Unmarshal(b, &v) != nil || len(v.Data) == 0 {
		return false, errors.New("系统专注模式数据不可用")
	}
	for _, a := range v.Data {
		if len(a.StoreAssertionRecords) > 0 {
			return true, nil
		}
	}
	return false, nil
}
func matches(r Automation, s Snapshot, focus bool) bool {
	if !r.Enabled {
		return false
	}
	switch r.When {
	case "power":
		return s.Sensors.AC
	case "battery":
		return s.Sensors.Battery && !s.Sensors.AC
	case "focus":
		return focus
	case "cpu":
		return s.Stats.CPU >= float64(r.Threshold)
	case "memory":
		return s.Stats.Pressure == "偏高" || s.Stats.Pressure == "高"
	case "low":
		return s.Sensors.Battery && s.Sensors.Level >= 0 && s.Sensors.Level <= r.Threshold && !s.Sensors.AC
	}
	return false
}
func (c *Control) Login(v string) (string, error) {
	if v == "get" {
		return mac.Login(nil)
	}
	if v != "on" && v != "off" {
		return "", errors.New("登录设置无效")
	}
	yes := v == "on"
	return mac.Login(&yes)
}

type LoginItem struct{ Name, Path string }

func (c *Control) LoginItems() ([]LoginItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	script := `const items = Application('System Events').loginItems(); JSON.stringify(items.map(i=>({Name:i.name(),Path:i.path()||""})))`
	b, e := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script).Output()
	if e != nil {
		return nil, errors.New("无法读取登录项。可改用「系统设置 → 通用 → 登录项与扩展」")
	}
	var rows []LoginItem
	e = json.Unmarshal(b, &rows)
	return rows, e
}
func (c *Control) ChangeLogin(path string, add bool) error {
	if !validApp(path) {
		return errors.New("只支持应用程序目录中的应用")
	}
	action := "移除登录项"
	if add {
		action = "添加登录项"
	}
	yes, err := confirm(action, path, action)
	if err != nil || !yes {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	script := `function run(args){const se=Application("System Events"),p=args[0];let row=se.loginItems().find(i=>i.path()===p);if(args[1]==="true"){if(!row)se.loginItems.push(se.LoginItem({path:p,hidden:false}))}else if(row)se.delete(row)}`
	if exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script, path, strconv.FormatBool(add)).Run() != nil {
		return errors.New("系统未允许更改，请在系统登录项中操作")
	}
	return nil
}
