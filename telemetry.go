package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/markho930903/Menvia/internal/mac"
)

var (
	selfUID = os.Getuid()
	selfPID = os.Getpid()
)

type Point struct {
	At                                      int64
	CPU, Memory, GPU, Temp, Down, Up, Watts float64
	Level                                   int
}
type Snapshot struct {
	Stats          sample
	Sensors        mac.Telemetry
	Down, Up       float64
	Received, Sent uint64
	History        []Point
	Sequence       uint64
	Since          int64
	Warning        string
}
type telemetry struct {
	mu              sync.Mutex
	last            time.Time
	data            Snapshot
	withTemperature bool
}

func delta(now, then uint64) uint64 {
	if now < then {
		return 0
	}
	return now - then
}
func (c *Control) Snapshot() Snapshot      { return c.snapshot(true) }
func (c *Control) QuickSnapshot() Snapshot { return c.snapshot(false) }

// If the caller missed a whole window (including a sleep reset), send the full history.
func (c *Control) SnapshotSince(withTemperature bool, after uint64) Snapshot {
	v := c.snapshot(withTemperature)
	if after > 0 && after < v.Sequence && v.Sequence-after < uint64(len(v.History)) {
		v.History = v.History[len(v.History)-int(v.Sequence-after):]
	}
	return v
}

func (c *Control) snapshot(withTemperature bool) Snapshot {
	t := &c.tele
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if now.Sub(t.last) < 900*time.Millisecond {
		// A newly opened resource view may need temperature before the next tick.
		v := t.data
		if withTemperature && !t.withTemperature {
			if sensors, err := mac.Sensors(true); err == nil {
				v.Sensors.Temperature, v.Sensors.Sensor = sensors.Temperature, sensors.Sensor
				v.History = slices.Clone(v.History)
				v.History[len(v.History)-1].Temp = sensors.Temperature
				t.data, t.withTemperature = v, true
			} else {
				v.Warning = err.Error()
			}
		}
		v.History = slices.Clip(v.History)
		return v
	}
	sensor, e := mac.Sensors(withTemperature)
	base := c.Stats()
	v := Snapshot{Sequence: t.data.Sequence + 1, Stats: base, Sensors: sensor, History: t.data.History, Received: t.data.Received, Sent: t.data.Sent, Since: t.data.Since}
	if e != nil {
		v.Warning = e.Error()
		v.Sensors.GPU = -1
		v.Sensors.Temperature = -1
	}
	if t.last.IsZero() || now.Sub(t.last) > 10*time.Second {
		v.History = nil
		v.Received = 0
		v.Sent = 0
		v.Since = now.Unix()
	} else if now.Sub(t.last) <= 15*time.Second && sensor.Network == t.data.Sensors.Network && sensor.Network != "" {
		rx, tx := delta(sensor.RX, t.data.Sensors.RX), delta(sensor.TX, t.data.Sensors.TX)
		v.Received += rx
		v.Sent += tx
		interval := now.Sub(t.last).Seconds()
		v.Down = float64(rx) / interval
		v.Up = float64(tx) / interval
	}
	// Append past published slices so concurrent IPC and panel readers keep their old points.
	v.History = append(v.History, Point{now.Unix(), base.CPU, base.Used, v.Sensors.GPU, v.Sensors.Temperature, v.Down, v.Up, v.Sensors.Watts, v.Sensors.Level})
	if len(v.History) > 300 {
		v.History = v.History[1:]
	}
	t.last, t.data, t.withTemperature = now, v, withTemperature
	v.History = slices.Clip(v.History)
	return v
}

type Process struct {
	Name    string
	PID     int
	CPU     float64
	RSS     int64
	CanQuit bool
}

func nextToken(b []byte) (tok, rest []byte, ok bool) {
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	if i == len(b) {
		return nil, nil, false
	}
	j := i
	for j < len(b) && b[j] != ' ' && b[j] != '\t' {
		j++
	}
	return b[i:j], b[j:], true
}

func (c *Control) Processes() ([]Process, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/bin/ps", "-A", "-o", "pid=,uid=,pcpu=,rss=,comm=").Output()
	if err != nil {
		return nil, err
	}
	rows := make([]Process, 0, 256)
	rem := b
	for len(rem) > 0 {
		var line []byte
		if idx := bytes.IndexByte(rem, '\n'); idx >= 0 {
			line = rem[:idx]
			rem = rem[idx+1:]
		} else {
			line = rem
			rem = nil
		}
		f0, r0, ok0 := nextToken(line)
		f1, r1, ok1 := nextToken(r0)
		f2, r2, ok2 := nextToken(r1)
		f3, r3, ok3 := nextToken(r2)
		if !ok0 || !ok1 || !ok2 || !ok3 {
			continue
		}
		comm := bytes.TrimSpace(r3)
		if len(comm) == 0 {
			continue
		}
		pid, _ := strconv.Atoi(string(f0))
		uid, err := strconv.Atoi(string(f1))
		if err != nil {
			uid = -1
		}
		cpu, _ := strconv.ParseFloat(string(f2), 64)
		rss, _ := strconv.ParseInt(string(f3), 10, 64)
		if math.IsNaN(cpu) || math.IsInf(cpu, 0) {
			continue
		}
		canQuit := pid > 1 && pid != selfPID && uid == selfUID
		rows = append(rows, Process{filepath.Base(string(comm)), pid, cpu, rss * 1024, canQuit})
	}
	return rows, nil
}

func (c *Control) QuitProcess(pid int) error {
	if pid <= 1 || pid == os.Getpid() {
		return errors.New("不支持结束此系统或当前进程")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/bin/ps", "-p", strconv.Itoa(pid), "-o", "uid=,comm=").Output()
	if err != nil {
		return errors.New("进程已退出或不可访问")
	}
	fields := strings.Fields(strings.TrimSpace(string(b)))
	if len(fields) < 2 {
		return errors.New("进程已退出或不可访问")
	}
	uid, err := strconv.Atoi(fields[0])
	if err != nil || uid != os.Getuid() {
		return errors.New("仅允许温和结束当前用户的进程")
	}
	name := filepath.Base(strings.Join(fields[1:], " "))
	ok, err := confirm("请求结束此进程？", fmt.Sprintf("%s (PID %d)\n%s", name, pid, tr("未保存的数据可能会丢失。")), "结束进程")
	if !ok || err != nil {
		return err
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return errors.New("系统未允许结束该进程")
	}
	return nil
}

var gatewayPattern = regexp.MustCompile("(?m)gateway: +([0-9.]+)")
var pingPattern = regexp.MustCompile("time[=<]([0-9.]+)")

func (c *Control) Latency() (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/sbin/route", "-n", "get", "default").Output()
	m := gatewayPattern.FindSubmatch(b)
	if err != nil || len(m) < 2 {
		return 0, errors.New("未找到 IPv4 默认网关")
	}
	raw, _ := exec.CommandContext(ctx, "/sbin/ping", "-n", "-c", "1", "-W", "1500", string(m[1])).Output()
	match := pingPattern.FindSubmatch(raw)
	if len(match) < 2 {
		return 0, errors.New("网关未响应 ICMP 请求")
	}
	return strconv.ParseFloat(string(match[1]), 64)
}
