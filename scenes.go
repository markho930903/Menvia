package main

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Only one reversible scene owns state at a time. All transitions are serialized
// by auto.mu. Never call License while holding it: expiry also stops a scene.
type automationEngine struct {
	mu        sync.Mutex
	rules     []Automation
	last, err string
	matched   []bool
	active    *scene
}
type scene struct {
	index                    int
	once                     *Automation
	awakeGeneration          uint64
	automatic                bool
	until                    time.Time
	menu                     []iconChange
	priorAwake, startedAwake time.Time
}
type iconChange struct {
	id     string
	folded bool
	manual uint64
}
type RulesState struct {
	Rules       []Automation
	Last, Error string
	Active      int // one-based, zero means none
	Until       int64
	Temporary   bool
}

func (c *Control) Automations() RulesState {
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	out := RulesState{Rules: slices.Clone(a.rules), Last: a.last, Error: a.err}
	if s := a.active; s != nil {
		out.Active = s.index + 1
		if s.once != nil {
			// Expose a display row only while active. Never persist it or
			// change the indices of the user's existing rules.
			out.Rules = append(out.Rules, *s.once)
			out.Active = len(out.Rules)
			out.Temporary = true
		}
		if !s.until.IsZero() {
			out.Until = s.until.Unix()
		}
	}
	return out
}
func (c *Control) autoBackgroundNeeds() (hasAuto, wantsSensorRule, wantsStatRule, timed bool) {
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range a.rules {
		if !r.Enabled || r.When == "manual" {
			continue
		}
		hasAuto = true
		switch r.When {
		case "battery", "power", "low":
			wantsSensorRule = true
		case "cpu", "memory":
			wantsStatRule = true
		}
	}
	timed = a.active != nil && !a.active.until.IsZero()
	return hasAuto, wantsSensorRule, wantsStatRule, timed
}
func (m *menuEngine) startScene(r Automation, s *scene) error {
	if r.Menu == "none" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("应用正在退出")
	}
	if m.pending != nil {
		return errors.New("请先恢复图标，再切换场景")
	}
	ids := m.layout.ids()
	if r.Group != "" {
		n := slices.IndexFunc(m.layout.Groups, func(g Group) bool { return g.Name == r.Group })
		if n < 0 {
			return errors.New("分组已变更")
		}
		ids = m.layout.Groups[n].IDs
	}
	if len(ids) == 0 {
		return errors.New("先把应用加入收纳分组")
	}
	target := slices.Clone(m.owned)
	for _, id := range ids {
		old := slices.Contains(target, id)
		if old == (r.Menu == "fold") {
			continue
		}
		s.menu = append(s.menu, iconChange{id, old, m.manual[id]})
		if old {
			target = slices.DeleteFunc(target, func(v string) bool { return v == id })
		} else {
			target = append(target, id)
		}
	}
	err := m.apply(target)
	if err == nil {
		m.emitChange()
	}
	return err
}
func (m *menuEngine) undoScene(changes []iconChange) error {
	if len(changes) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("应用正在退出")
	}
	ids := m.layout.ids()
	// A pending peek would otherwise reapply an obsolete scene after it ends.
	target := slices.Clone(m.owned)
	if len(m.resume) > 0 {
		target = slices.Clone(m.resume)
	}
	m.stopTimer()
	for _, d := range changes {
		if d.manual != m.manual[d.id] || !slices.Contains(ids, d.id) || slices.Contains(target, d.id) == d.folded {
			continue
		}
		if d.folded {
			target = append(target, d.id)
		} else {
			target = slices.DeleteFunc(target, func(id string) bool { return id == d.id })
		}
	}
	err := m.apply(target)
	if err == nil {
		m.emitChange()
	}
	return err
}
func (c *Control) finishSceneLocked() error {
	a := &c.auto
	s := a.active
	if s == nil {
		return nil
	}
	c.mu.Lock()
	c.sceneMode = ""
	c.mu.Unlock()
	var err error
	if !s.startedAwake.IsZero() {
		u := &c.tools
		u.mu.Lock()
		if u.end.Equal(s.startedAwake) || (u.end.IsZero() && !time.Now().Before(s.startedAwake) && u.generation == s.awakeGeneration) {
			err = u.setAwake(time.Until(s.priorAwake))
		}
		u.mu.Unlock()
	}
	if e := c.menu.undoScene(s.menu); e != nil {
		err = errors.Join(err, e)
	}
	if err != nil {
		a.err = err.Error()
		return err
	}
	a.active = nil
	a.err = ""
	if s.once != nil {
		a.last = time.Now().Format("15:04:05") + " · " + tr("本次场景已结束")
	} else {
		a.last = fmt.Sprintf(tr("%s 已恢复第 %d 条规则"), time.Now().Format("15:04:05"), s.index+1)
	}
	c.notifyWake()
	return nil
}
func (c *Control) beginSceneLocked(i int, automatic bool) error {
	return c.startSceneLocked(c.auto.rules[i], &scene{index: i, automatic: automatic})
}

// A one-off run is explicitly manual and reversible. It can never arm an
// automatic rule, replace a saved setting or consume a saved rule slot.
func (c *Control) RunOnce(r Automation) error {
	if err := c.requirePro(); err != nil {
		return err
	}
	if r.When != "manual" || !r.Revert || r.Enabled || r.Pinned {
		return errors.New("规则设置无效")
	}
	if err := checkRules([]Automation{r}); err != nil {
		return err
	}
	c.auto.mu.Lock()
	defer c.auto.mu.Unlock()
	return c.startSceneLocked(r, &scene{index: -1, once: &r})
}

func (c *Control) startSceneLocked(r Automation, s *scene) error {
	a := &c.auto
	if a.active != nil {
		return errors.New("请先结束当前场景")
	}
	a.active = s
	fail := func(e error) error { return errors.Join(e, c.finishSceneLocked()) }
	if err := c.menu.startScene(r, s); err != nil {
		return fail(err)
	}
	if r.Minutes > 0 {
		u := &c.tools
		u.mu.Lock()
		s.priorAwake = u.end
		err := u.setAwake(time.Duration(r.Minutes) * time.Minute)
		if err == nil {
			s.startedAwake = u.end
			s.awakeGeneration = u.generation
			s.until = u.end
		}
		u.mu.Unlock()
		if err != nil {
			return fail(err)
		}
	}
	if r.Revert {
		c.mu.Lock()
		c.sceneMode = r.Mode
		c.mu.Unlock()
	} else {
		if err := c.savePreferences(r.Mode, c.Settings().Pins); err != nil {
			return fail(err)
		}
		a.active = nil
	}
	a.err = ""
	if s.once != nil {
		a.last = time.Now().Format("15:04:05") + " · " + tr("仅运行一次")
	} else {
		a.last = fmt.Sprintf(tr("%s 已执行第 %d 条规则"), time.Now().Format("15:04:05"), s.index+1)
	}
	c.notifyWake()
	return nil
}
func (c *Control) RunRule(i int) error {
	if err := c.requirePro(); err != nil {
		return err
	}
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	if i < 0 || i >= len(a.rules) {
		return errors.New("找不到该场景")
	}
	return c.beginSceneLocked(i, false)
}
func (c *Control) SwitchRule(i int) error {
	if err := c.requirePro(); err != nil {
		return err
	}
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	if i < 0 || i >= len(a.rules) {
		return errors.New("找不到该场景")
	}
	if a.active != nil {
		if a.active.index == i {
			return nil
		}
		if err := c.finishSceneLocked(); err != nil {
			return err
		}
	}
	return c.beginSceneLocked(i, false)
}
func (c *Control) StopScene() error {
	c.auto.mu.Lock()
	defer c.auto.mu.Unlock()
	return c.finishSceneLocked()
}
func (c *Control) stopScenesForDowngrade() {
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil {
		a.active.menu = nil
		_ = c.finishSceneLocked()
	}
	clear(a.matched)
}
func (c *Control) checkAutomation(v Snapshot) {
	a := &c.auto
	a.mu.Lock()
	defer a.mu.Unlock()
	focus, focusOK := false, true
	if slices.ContainsFunc(a.rules, func(r Automation) bool { return r.Enabled && r.When == "focus" }) {
		var err error
		focus, err = focusActive()
		if err != nil {
			a.err = err.Error()
			focusOK = false
		}
	}
	var starts []int
	for i, r := range a.rules {
		if r.Enabled && ((r.When == "cpu" && v.Stats.CPU < 0) || (r.When == "memory" && v.Stats.Pressure == "未知") || (r.When == "focus" && !focusOK) || ((r.When == "power" || r.When == "battery" || r.When == "low") && v.Warning != "") || (r.When == "low" && v.Sensors.Level < 0)) {
			continue
		}
		on := matches(r, v, focus)
		if on && !a.matched[i] {
			starts = append(starts, i)
		}
		a.matched[i] = on
	}
	if s := a.active; s != nil && ((s.automatic && !a.matched[s.index]) || (!s.until.IsZero() && !time.Now().Before(s.until))) {
		if c.finishSceneLocked() != nil {
			return
		}
	}
	for _, i := range starts {
		if err := c.beginSceneLocked(i, true); err != nil {
			a.err = err.Error()
		}
	}
}
