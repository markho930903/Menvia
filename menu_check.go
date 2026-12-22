package main

import (
	"errors"
	"slices"
	"time"

	"github.com/markho930903/Menvia/internal/mac"
)

type visibilityDriver interface {
	check([]string) (map[string]mac.MenuCheck, error)
	link(string, string, bool) error
	waitForRestore([]string)
}

func (systemMenu) check(ids []string) (map[string]mac.MenuCheck, error) { return mac.CheckMenu(ids) }
func (systemMenu) link(id, original string, attach bool) error {
	return mac.LinkMenu(id, original, attach)
}

// Keep the link through the preference notification. A missing AX grant,
// an unresponsive application or a quit must not block recovery indefinitely.
func (systemMenu) waitForRestore(ids []string) {
	ready := make(chan struct{})
	go func() {
		until := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(until) {
			time.Sleep(300 * time.Millisecond)
			if mac.ButtonsRestored(ids) {
				close(ready)
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(1500 * time.Millisecond):
	}
}

type menuVerification struct {
	generation   uint64
	timer        *time.Timer
	busy         bool
	healBusy     bool
	last         time.Time
	checks       map[string]mac.MenuCheck
	healed       map[string]int
	healCooldown map[string]time.Time
}

type healTask struct {
	id    string
	token string
	kind  string // "link" or "cycle"
}

// Called with mu held. Wait for the system menu animation. AX IPC runs
// outside mu and a late result must never override a restore or a new fold.
func (m *menuEngine) switchesChanged() {
	v := &m.verify
	v.generation++
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	v.checks = nil
	v.last = time.Time{}
	v.healed = nil
	v.healCooldown = nil
	if _, ok := m.driver.(visibilityDriver); !ok || len(m.owned) == 0 || m.closed {
		return
	}
	m.scheduleRecheckLocked()
}

// scheduleRecheckLocked schedules a follow-up AX verification without resetting
// bounded auto-heal attempt counters or cooldowns. Called with mu held.
func (m *menuEngine) scheduleRecheckLocked() {
	v := &m.verify
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	if _, ok := m.driver.(visibilityDriver); !ok || len(m.owned) == 0 || m.closed {
		return
	}
	generation := v.generation
	v.timer = time.AfterFunc(1100*time.Millisecond, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if generation != v.generation {
			return
		}
		v.timer = nil
		m.requestCheck()
	})
}

// requestCheckPeriodic triggers an AX verification from the background loop if
// owned icons exist and enough time has elapsed since the last check.
func (m *menuEngine) requestCheckPeriodic(interval time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.recoveryPending || m.pending != nil || m.preview != "" || len(m.owned) == 0 {
		return
	}
	if !m.verify.last.IsZero() && time.Since(m.verify.last) < interval {
		return
	}
	m.requestCheck()
}

// Also refresh on demand while a menu view is open so app restarts and
// permission changes are noticed. No periodic worker while both views sleep.
func (m *menuEngine) requestCheck() {
	v := &m.verify
	d, ok := m.driver.(visibilityDriver)
	if !ok || m.closed || len(m.owned) == 0 || v.busy || v.timer != nil || (!v.last.IsZero() && time.Since(v.last) < 4*time.Second) {
		return
	}
	v.busy = true
	ids, generation := slices.Clone(m.owned), v.generation
	go func() {
		checks, err := d.check(ids)
		m.mu.Lock()
		defer m.mu.Unlock()
		v.busy = false
		if generation != v.generation {
			m.requestCheck()
			return
		}
		v.last = time.Now()
		if err != nil {
			checks = nil
		}
		v.checks = checks
		if m.autoHeal && !m.closed && !m.recoveryPending && m.pending == nil && m.preview == "" && !v.healBusy && len(checks) > 0 {
			now := time.Now()
			layoutIDs := m.layout.ids()
			var tasks []healTask
			for _, id := range m.owned {
				check, ok := checks[id]
				if !ok {
					continue
				}
				if !check.Visible {
					delete(v.healed, id)
					continue
				}
				if !validID(id) || !slices.Contains(layoutIDs, id) {
					continue
				}
				if v.healCooldown != nil && now.Before(v.healCooldown[id]) {
					continue
				}
				attempts := v.healed[id]
				if v.healed == nil {
					v.healed = make(map[string]int)
				}
				if check.StaleURL != "" && validLinkToken(check.StaleURL) && attempts < 1 {
					v.healed[id] = 1
					tasks = append(tasks, healTask{id: id, token: check.StaleURL, kind: "link"})
				} else if attempts < 2 {
					v.healed[id] = 2
					tasks = append(tasks, healTask{id: id, kind: "cycle"})
				}
			}
			if len(tasks) > 0 {
				v.healBusy = true
				go m.runAutoHeal(tasks, generation)
			}
		}
		m.emitChange()
	}()
}

func (m *menuEngine) runAutoHeal(tasks []healTask, generation uint64) {
	ranAny := false
	defer func() {
		m.mu.Lock()
		m.verify.healBusy = false
		if ranAny && !m.closed && generation == m.verify.generation {
			m.scheduleRecheckLocked()
			m.emitChange()
		}
		m.mu.Unlock()
	}()
	d, ok := m.driver.(visibilityDriver)
	if !ok {
		return
	}
	for _, task := range tasks {
		m.mu.Lock()
		if m.closed || m.recoveryPending || m.pending != nil || m.preview != "" ||
			generation != m.verify.generation || !slices.Contains(m.owned, task.id) ||
			!slices.Contains(m.layout.ids(), task.id) {
			m.mu.Unlock()
			return
		}
		state, err := m.driver.read()
		eligible := err == nil && slices.ContainsFunc(state.Apps, func(a mac.App) bool {
			return a.ID == task.id && !a.HostsTray && !a.Allowed
		})
		if !eligible {
			m.mu.Unlock()
			continue
		}
		if m.verify.healCooldown == nil {
			m.verify.healCooldown = make(map[string]time.Time)
		}
		m.verify.healCooldown[task.id] = time.Now().Add(30 * time.Second)
		if task.kind == "link" {
			if err := m.startGuard(); err != nil {
				m.mu.Unlock()
				continue
			}
			if m.links == nil {
				m.links = make(map[string]string)
			}
			prev, hadPrev := m.links[task.id]
			m.links[task.id] = task.token
			if err := m.record(m.owned); err != nil {
				if hadPrev {
					m.links[task.id] = prev
				} else {
					delete(m.links, task.id)
				}
				m.mu.Unlock()
				continue
			}
			_ = d.link(task.id, task.token, true)
			ranAny = true
			m.mu.Unlock()
			continue
		}
		// "cycle": write true, release mu during the 180ms wait, and re-verify
		// ownership/generation before writing false so a concurrent restore wins.
		if err := m.driver.write(map[string]bool{task.id: true}); err != nil {
			m.mu.Unlock()
			continue
		}
		ranAny = true
		m.mu.Unlock()

		time.Sleep(180 * time.Millisecond)

		m.mu.Lock()
		stillOwned := !m.closed && !m.recoveryPending && m.pending == nil && m.preview == "" &&
			generation == m.verify.generation && slices.Contains(m.owned, task.id) &&
			slices.Contains(m.layout.ids(), task.id)
		if stillOwned {
			state, err = m.driver.read()
			if err == nil && slices.ContainsFunc(state.Apps, func(a mac.App) bool {
				return a.ID == task.id && !a.HostsTray && a.Allowed
			}) {
				_ = m.driver.write(map[string]bool{task.id: false})
			}
		}
		m.mu.Unlock()
	}
}

func (m *menuEngine) verificationStatus(s *MenuStatus) {
	m.requestCheck()
	s.Managed = slices.Clone(m.owned)
	s.Checking = m.verify.timer != nil || (m.verify.busy && m.verify.last.IsZero())
	if s.Source != "" && (!s.Trusted || s.Issue != "") {
		return
	}
	for _, id := range m.owned {
		if check, ok := m.verify.checks[id]; ok {
			if !check.Visible {
				s.Folded = append(s.Folded, id)
				continue
			}
			s.StillVisible = append(s.StillVisible, id)
			if check.StaleURL != "" {
				s.Repairable = append(s.Repairable, id)
			}
		}
	}
}

// Only an explicit retry may cycle a switch. Repair is a separate command
// and requires evidence from both AX and the current registry.
func (m *menuEngine) retryFold(id string, repair bool) error {
	m.mu.Lock()
	d, ok := m.driver.(visibilityDriver)
	check := m.verify.checks[id]
	generation := m.verify.generation
	eligible := ok && !m.closed && !m.recoveryPending && validID(id) && slices.Contains(m.owned, id) && slices.Contains(m.layout.ids(), id) && check.Visible
	m.mu.Unlock()
	if !eligible {
		return errors.New("此图标暂时不可收纳")
	}

	// A menu can stay open while the app quits, permission changes or an
	// automatic restore fires. Check the button again without holding mu.
	fresh, err := d.check([]string{id})
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || generation != m.verify.generation || fresh[id] != check || !slices.Contains(m.layout.ids(), id) {
		return errors.New("菜单栏设置已经变化，请刷新后重试")
	}
	state, err := m.driver.read()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(state.Apps, func(a mac.App) bool { return a.ID == id && !a.HostsTray && !a.Allowed }) {
		return errors.New("菜单栏设置已经变化，请刷新后重试")
	}
	if repair {
		if check.StaleURL == "" {
			return errors.New("此图标暂时不可收纳")
		}
		if m.links == nil {
			m.links = make(map[string]string)
		}
		prev, hadPrev := m.links[id]
		m.links[id] = check.StaleURL
		if err = m.record(m.owned); err != nil {
			if hadPrev {
				m.links[id] = prev
			} else {
				delete(m.links, id)
			}
			return err
		}
		// Even on a sync error the link may already be live. Keep its journal
		// until the switch has been restored and the button can reappear.
		err = d.link(id, check.StaleURL, true)
	} else {
		// Keep the existing journal throughout both writes, including failures.
		// Release mu during the 180ms pause and re-check ownership/generation
		// before writing false so a concurrent restore wins.
		if err = m.driver.write(map[string]bool{id: true}); err == nil {
			m.mu.Unlock()
			time.Sleep(180 * time.Millisecond)
			m.mu.Lock()
			if !m.closed && !m.recoveryPending && m.pending == nil && m.preview == "" &&
				generation == m.verify.generation && slices.Contains(m.owned, id) &&
				slices.Contains(m.layout.ids(), id) {
				err = m.driver.write(map[string]bool{id: false})
			} else {
				return errors.New("菜单栏设置已经变化，请刷新后重试")
			}
		}
	}
	m.switchesChanged()
	m.emitChange()
	return err
}

// MenuBarAgent coalesces consecutive preference notifications. Removing
// the link immediately after enabling the switch can leave the item hidden
// even though the original record has been restored. Wait once per batch.
func (m *menuEngine) restoreLinks(keep, resume []string) error {
	var pending []string
	for id := range m.links {
		if !slices.Contains(keep, id) && !slices.Contains(resume, id) {
			pending = append(pending, id)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	d, ok := m.driver.(visibilityDriver)
	if !ok {
		return errors.New("系统接口暂不可用")
	}
	d.waitForRestore(pending)
	var errs []error
	for _, id := range pending {
		if err := d.link(id, m.links[id], false); err != nil {
			errs = append(errs, err)
		} else {
			delete(m.links, id)
		}
	}
	return errors.Join(errs...)
}
