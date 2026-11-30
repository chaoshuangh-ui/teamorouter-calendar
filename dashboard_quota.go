package main

import (
	"math"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// dashQuotaBar draws a slim remaining-quota track using the same deep-teal →
// yellow → red ramp as the old popup, so colour meaning stays consistent.
func dashQuotaBar(p gui.Painter, x, y, w, h float32, remaining float64) {
	p.FillRoundRect(geometry.Rect(x, y, w, h), h/2, graphics.RGB(46, 52, 68))
	f := clamp01(remaining)
	if f <= 0 {
		return
	}
	p.FillRoundRect(geometry.Rect(x, y, w*float32(f), h), h/2, graphics.ColorOf(quotaColor(f)))
}

// paintDashQuota adds a compact three-column quota strip under the chart:
// Codex windows, Antigravity groups and the TeamoRouter balance. It reuses the
// live snapshots already fetched by loadData, so no extra network calls.
func (w *calendarWidget) paintDashQuota(p gui.Painter) {
	r := geometry.Rect(dashQuotaX, dashQuotaY, dashQuotaW, dashQuotaH)
	p.FillRoundRect(r, 9, graphics.RGB(29, 34, 46))
	p.DrawRoundRect(r, 9, 1, graphics.RGB(48, 55, 73))

	for _, sx := range []float32{dashQuotaX + 120, dashQuotaX + 240} {
		p.DrawLine(geometry.Point{X: sx, Y: dashQuotaY + 10},
			geometry.Point{X: sx, Y: dashQuotaY + dashQuotaH - 10}, 1, graphics.RGB(48, 55, 73))
	}

	w.paintDashCodexQuota(p, dashQuotaX+10, 110)
	w.paintDashAntiQuota(p, dashQuotaX+130, 110)
	w.paintDashTeamoQuota(p, dashQuotaX+250, 84)
}

func (w *calendarWidget) paintDashCodexQuota(p gui.Painter, x, width float32) {
	headY, row1, row2 := dashQuotaY+8, dashQuotaY+26, dashQuotaY+41
	c := w.model.data.Codex
	heading := "CODEX"
	if c != nil && c.Plan != "" {
		heading += " " + strings.ToUpper(c.Plan)
	}
	text(p, heading, x, headY, width, 14, 8,
		typography.FontWeightSemibold, graphics.RGB(214, 222, 238), typography.TextAlignBegin)

	if c == nil || !c.Available || c.Error != "" {
		msg := "unavailable"
		if c != nil && c.Error != "" {
			msg = c.Error
		}
		text(p, msg, x, row1, width, 14, 8,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
		return
	}

	window := func(label string, win *CodexWindow, y float32) {
		if win == nil {
			return
		}
		remaining := (100 - win.UsedPercent) / 100
		col := quotaColor(remaining)
		text(p, label, x, y, 24, 14, 7.5,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		dashQuotaBar(p, x+26, y+5, width-62, 4, remaining)
		text(p, itoa(int(math.Round(remaining*100)))+"%", x+width-32, y, 30, 14, 8,
			typography.FontWeightSemibold, col, typography.TextAlignEnd)
	}

	if c.Primary != nil {
		window(strings.Trim(windowSpan(c.Primary), "()"), c.Primary, row1)
	}
	if c.Secondary != nil {
		window(strings.Trim(windowSpan(c.Secondary), "()"), c.Secondary, row2)
	} else if c.Credits != "" {
		text(p, "CR "+c.Credits, x, row2, width, 14, 8,
			typography.FontWeightSemibold, moneyColor(c.Credits), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashAntiQuota(p gui.Painter, x, width float32) {
	headY, row1 := dashQuotaY+8, dashQuotaY+26
	text(p, "ANTIGRAVITY", x, headY, width, 14, 8,
		typography.FontWeightSemibold, graphics.RGB(214, 222, 238), typography.TextAlignBegin)

	a := w.model.data.Anti
	if a == nil || !a.Available || a.Error != "" {
		msg := "not running"
		if a != nil && a.Error != "" {
			msg = a.Error
		}
		text(p, msg, x, row1, width, 14, 8,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
		return
	}

	for i, g := range a.Groups {
		if i >= 2 {
			break
		}
		y := row1 + float32(i)*15
		text(p, antiGroupName(g.Name), x, y, 52, 14, 7.5,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		// Fixed-width slots keep both windows visible; measuring each fragment
		// with textWidth during paint can collapse to zero in this context.
		fx := x + 50
		for _, b := range g.Buckets {
			if fx+30 > x+width {
				break
			}
			s := b.Label + " " + itoa(int(math.Round(b.Remaining*100))) + "%"
			text(p, s, fx, y, 30, 14, 7.5,
				typography.FontWeightSemibold, quotaColor(b.Remaining), typography.TextAlignBegin)
			fx += 30
		}
	}
	if len(a.Groups) == 0 {
		text(p, "no groups", x, row1, width, 14, 8,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashTeamoQuota(p gui.Painter, x, width float32) {
	headY, row1, row2 := dashQuotaY+8, dashQuotaY+26, dashQuotaY+41
	text(p, "TEAMOROUTER", x, headY, width, 14, 8,
		typography.FontWeightSemibold, graphics.RGB(214, 222, 238), typography.TextAlignBegin)
	bal := w.model.data.Balance
	text(p, bal, x, row1, width, 18, 12,
		typography.FontWeightBold, moneyColor(bal), typography.TextAlignBegin)
	text(p, "可用余额", x, row2, width, 14, 7.5,
		typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
}
