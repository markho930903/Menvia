package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
	"os"
	"sync"
	"time"
)

// macOS host_statistics64 returns a count in 32-bit words. The VM prefix
// through internal_page_count is stable since HOST_VM_INFO64 revision 1.
type vmInfo struct {
	Free, Active, Inactive, Wired                uint32
	Counters                                     [9]uint64
	Purgeable, Speculative                       uint32
	Compression                                  [4]uint64
	Compressed, Throttled, FileBacked, Anonymous uint32
	Tail                                         [64]uint64
}
type sample struct {
	CPU                          float64
	RAM, Used, Compressed, Wired float64 // GiB
	Disk, Free                   float64 // decimal GB
	Pressure                     string
}
type meter struct {
	mu          sync.Mutex
	host        uint32
	ticks       func(uint32, int32, *[4]uint32, *uint32) int32
	vm          func(uint32, int32, *vmInfo, *uint32) int32
	prev        [4]uint32
	at, checked time.Time
	pressureAt  time.Time
	diskAt      time.Time
	pressure    string
	diskTotal   int64
	diskFree    int64
	cpu         float64
	ram         float64
	pageGiB     float64
	last        sample
	sampleAt    time.Time
}

func newMeter() *meter {
	h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		panic(err)
	}
	var hostSelf func() uint32
	purego.RegisterLibFunc(&hostSelf, h, "mach_host_self")
	m := &meter{host: hostSelf(), cpu: -1}
	purego.RegisterLibFunc(&m.ticks, h, "host_statistics")
	purego.RegisterLibFunc(&m.vm, h, "host_statistics64")
	m.sampleCPU(time.Now())
	return m
}
func usage(old, now [4]uint32) float64 {
	var total uint64
	for i := range old {
		total += uint64(now[i] - old[i])
	}
	if total == 0 {
		return -1
	}
	return 100 * (1 - float64(now[2]-old[2])/float64(total))
}

// macOS can return cached counters. Keep a recent reading through a
// duplicate sample without treating stale values as a fresh baseline.
func (m *meter) sampleCPU(now time.Time) {
	if now.Sub(m.checked) < 350*time.Millisecond {
		return
	}
	m.checked = now
	age := now.Sub(m.at)
	if age >= 4*time.Second {
		m.cpu = -1
	}
	var ticks [4]uint32
	n := uint32(4)
	if m.ticks(m.host, 3, &ticks, &n) != 0 || n != 4 {
		return
	}
	if !m.at.IsZero() && age < 10*time.Second {
		if ticks == m.prev {
			return
		}
		m.cpu = usage(m.prev, ticks)
	}
	m.prev = ticks
	m.at = now
}
func (m *meter) read() sample {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if now.Sub(m.sampleAt) < 250*time.Millisecond {
		return m.last
	}
	var s sample
	m.sampleCPU(now)
	s.CPU = m.cpu
	const gib = 1 << 30
	if m.ram == 0 {
		mem, _ := unix.SysctlUint64("hw.memsize")
		m.ram = float64(mem) / gib
	}
	if m.pageGiB == 0 {
		m.pageGiB = float64(os.Getpagesize()) / gib
	}
	s.RAM = m.ram
	if now.Sub(m.pressureAt) >= 500*time.Millisecond {
		level, _ := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
		switch level {
		case 1:
			m.pressure = "正常"
		case 2:
			m.pressure = "偏高"
		case 4:
			m.pressure = "高"
		default:
			m.pressure = "未知"
		}
		m.pressureAt = now
	}
	s.Pressure = m.pressure
	var v vmInfo
	n := uint32(36 + 128)
	if m.vm(m.host, 4, &v, &n) == 0 && n >= 36 {
		pg := m.pageGiB
		s.Compressed = float64(v.Compressed) * pg
		s.Wired = float64(v.Wired) * pg
		s.Used = s.Compressed + s.Wired + max(0, float64(v.Anonymous)-float64(v.Purgeable))*pg
	}
	if now.Sub(m.diskAt) >= 5*time.Second {
		if total, free, ok := dataVolumeSpace(); ok {
			m.diskTotal, m.diskFree = total, free
		}
		m.diskAt = now
	}
	if m.diskTotal > 0 {
		s.Disk = float64(m.diskTotal) / 1e9
		s.Free = float64(m.diskFree) / 1e9
	}
	m.last, m.sampleAt = s, now
	return s
}

func dataVolumeSpace() (total, free int64, ok bool) {
	var disk unix.Statfs_t
	if unix.Statfs("/System/Volumes/Data", &disk) != nil || disk.Bsize == 0 || disk.Blocks == 0 || disk.Bavail > disk.Blocks {
		return 0, 0, false
	}
	return int64(disk.Blocks) * int64(disk.Bsize), int64(disk.Bavail) * int64(disk.Bsize), true
}
func (s sample) label(mode string) string {
	switch mode {
	case "cpu":
		if s.CPU >= 0 {
			return fmt.Sprintf(" %.0f%%", s.CPU)
		}
	case "memory":
		if s.Used > 0 {
			return fmt.Sprintf(" %.1fG", s.Used)
		}
	case "disk":
		if s.Disk > 0 {
			return fmt.Sprintf(" %.0fG", s.Free)
		}
	}
	return ""
}
