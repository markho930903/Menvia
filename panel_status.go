package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panelView) systemStatus() {
	ui.Row().Style(s.Padding(4), s.Gap(4), s.Background(pSurface), s.Radius(14),
		s.BorderWidth(1), s.BorderColor(pBorder), panelContrast).Children(func() {
		p.chart()
		ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0)).Children(func() {
			metric := func(id string, icon *ui.SVG, label string, format func(*Snapshot) string) {
				value := func() string {
					v := p.sample.Get()
					if v.Stats.RAM == 0 {
						return "—"
					}
					return format(v)
				}
				ui.Button("").Label(label).Description(value).Style(panelQuiet, s.FontSize(11.5), s.Height(24),
					s.Gap(5), s.Padding(0, 7), s.Radius(7), s.MinWidth(0),
				).OnClick(func() { p.navigate(id) }).Children(func() {
					panelIcon(icon, 14).Style(s.TextColor(pMuted))
					ui.Text(label).Style(s.TextColor(pMuted), s.SingleLine(true))
					ui.Spacer()
					ui.Text(value).Style(s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
				})
			}
			metric("resource", glyphMemory, tr("内存"), func(v *Snapshot) string {
				return fmt.Sprintf("%.1f / %.0f GiB", v.Stats.Used, v.Stats.RAM)
			})
			metric("network", glyphNetwork, tr("网络"), func(v *Snapshot) string {
				return "↓ " + panelRate(v.Down) + "   ↑ " + panelRate(v.Up)
			})
			metric("storage", glyphDisk, tr("可用空间"), func(v *Snapshot) string {
				return fmt.Sprintf("%.1f GB", v.Stats.Free)
			})
			metric("energy", glyphPower, tr("电源"), func(v *Snapshot) string {
				if !v.Sensors.Battery {
					return tr("外接电源")
				}
				if v.Sensors.Level < 0 {
					return "—"
				}
				return fmt.Sprintf("%d%%", v.Sensors.Level)
			})
		})
	})
}

func panelRate(n float64) string {
	for _, unit := range []string{"B/s", "KB/s", "MB/s", "GB/s"} {
		if n < 999.5 || unit == "GB/s" {
			if n >= 100 || n == 0 {
				return fmt.Sprintf("%.0f %s", n, unit)
			}
			return fmt.Sprintf("%.1f %s", n, unit)
		}
		n /= 1000
	}
	return "—"
}

func (p *panelView) chart() {
	value := func() string {
		cpu := p.sample.Get().Stats.CPU
		if cpu < 0 {
			return "—"
		}
		return fmt.Sprintf("%.0f%%", cpu)
	}
	label := tr("CPU 使用率")
	ui.Button("").Label(label).Description(value).Style(panelQuiet,
		s.Direction(s.Vertical), s.Align(s.Stretch), s.MinWidth(0), s.Width(107), s.Height(96),
		s.Radius(10), s.Background(pChartBg), s.Hover(s.Background(pChartHover)),
		s.Pressed(s.Background(pChartPressed)), s.Padding(9, 7, 8, 7), s.Gap(2),
	).OnClick(func() { p.navigate("resource") }).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(pChartLabel), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(pChartText))
		ui.Box().Style(s.Grow(1)).Draw(func(painter *ui.Painter, r ui.Rect) {
			// Leave room for the end marker at both extremes.
			r.X += 3
			r.W -= 7
			guide := pChartLine.Alpha(.13)
			painter.Line(r.X, r.Y+r.H*.5, r.X+r.W, r.Y+r.H*.5, 1, guide)
			h := p.sample.Get().History
			h = h[max(0, len(h)-30):]
			start := 0
			for i, a := range h {
				if a.CPU < 0 {
					start = i + 1
				}
			}
			h = h[start:]
			if len(h) == 0 {
				return
			}
			var curve ui.Path
			var x, y float32
			step := r.W / float32(max(1, len(h)-1))
			for i, a := range h {
				v := float32(min(100, max(0, a.CPU)))
				previousY := y
				x = r.X + r.W - float32(len(h)-1-i)*step
				y = r.Y + 4 + max(1, r.H-8)*(1-v/100)
				if i == 0 {
					curve.MoveTo(x, y)
				} else {
					mid := x - step/2
					curve.CubeTo(mid, previousY, mid, y, x, y)
				}
			}
			if len(h) > 1 {
				area := curve
				area.LineTo(x, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
				painter.FillPathGradient(&area, ui.LinearGradient{
					From:  pChartLine.Alpha(0.28),
					To:    pChartLine.Alpha(0.01),
					Angle: 180,
				})
				painter.StrokePath(&curve, 1.65, pChartLine)
			}
			var halo ui.Path
			halo.Circle(x, y, 4)
			painter.FillPath(&halo, pChartLine.Alpha(0.25))
			var dot ui.Path
			dot.Circle(x, y, 2.1)
			painter.FillPath(&dot, pChartLine)
		})
	})
}
