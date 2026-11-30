package main

import (
	"math"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

const (
	dashQuotaHeadY float32 = 356
	dashQuotaRow0  float32 = 380
	dashQuotaStep  float32 = 22
	dashQuotaRows  int     = 5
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

func dashQuotaRow(i int) float32 { return dashQuotaRow0 + float32(i)*dashQuotaStep }

// paintDashQuota shows live Codex / Antigravity / TeamoRouter quota in three
// roomy columns. It reuses the snapshots already fetched by loadData, so no
// extra network calls are made.
func (w *calendarWidget) paintDashQuota(p gui.Painter) {
	r := geometry.Rect(dashQuotaX, dashQuotaY, dashQuotaW, dashQuotaH)
	p.FillRoundRect(r, 10, graphics.RGB(29, 34, 46))
	p.DrawRoundRect(r, 10, 1, graphics.RGB(48, 55, 73))

	for _, sx := range []float32{dashQuotaX + 120, dashQuotaX + 240} {
		p.DrawLine(geometry.Point{X: sx, Y: dashQuotaY + 12},
			geometry.Point{X: sx, Y: dashQuotaY + dashQuotaH - 12}, 1, graphics.RGB(48, 55, 73))
	}

	w.paintDashCodexQuota(p, dashQuotaX+10, 110)
	w.paintDashAntiQuota(p, dashQuotaX+130, 110)
	w.paintDashTeamoQuota(p, dashQuotaX+250, 84)
}

func dashQuotaHeader(p gui.Painter, textStr string, x, width float32) {
	text(p, textStr, x, dashQuotaHeadY, width, 16, 9,
		typography.FontWeightSemibold, graphics.RGB(214, 222, 238), typography.TextAlignBegin)
}

func (w *calendarWidget) paintDashCodexQuota(p gui.Painter, x, width float32) {
	c := w.model.data.Codex
	heading := "CODEX"
	if c != nil && c.Plan != "" {
		heading += "  " + strings.ToUpper(c.Plan)
	}
	dashQuotaHeader(p, heading, x, width)

	if c == nil || !c.Available || c.Error != "" {
		msg := "unavailable"
		if c != nil && c.Error != "" {
			msg = c.Error
		}
		text(p, "STATUS", x, dashQuotaRow(0), 44, 16, 8,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		text(p, msg, x, dashQuotaRow(1), width, 16, 8.5,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
		return
	}

	window := func(label string, win *CodexWindow, row int) {
		if win == nil {
			return
		}
		y := dashQuotaRow(row)
		remaining := (100 - win.UsedPercent) / 100
		col := quotaColor(remaining)
		text(p, label, x, y, 42, 16, 8,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		dashQuotaBar(p, x+44, y+6, width-70, 5, remaining)
		text(p, itoa(int(math.Round(remaining*100)))+"%", x+width-26, y, 26, 16, 9,
			typography.FontWeightSemibold, col, typography.TextAlignEnd)
	}

	row := 0
	if c.Primary != nil {
		window(strings.Trim(windowSpan(c.Primary), "()"), c.Primary, row)
		row++
	}
	if c.Secondary != nil {
		window(strings.Trim(windowSpan(c.Secondary), "()"), c.Secondary, row)
		row++
	}
	if c.Credits != "" {
		text(p, "CREDITS  "+c.Credits, x, dashQuotaRow(row), width, 16, 8.5,
			typography.FontWeightSemibold, moneyColor(c.Credits), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashAntiQuota(p gui.Painter, x, width float32) {
	dashQuotaHeader(p, "ANTIGRAVITY", x, width)
	a := w.model.data.Anti
	if a == nil || !a.Available || a.Error != "" {
		msg := "not running"
		if a != nil && a.Error != "" {
			msg = a.Error
		}
		text(p, msg, x, dashQuotaRow(0), width, 16, 8.5,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
		return
	}
	if len(a.Groups) == 0 {
		text(p, "no groups", x, dashQuotaRow(0), width, 16, 8.5,
			typography.FontWeightRegular, graphics.RGB(180, 190, 210), typography.TextAlignBegin)
		return
	}

	for i, g := range a.Groups {
		if i >= dashQuotaRows {
			break
		}
		y := dashQuotaRow(i)
		text(p, antiGroupName(g.Name), x, y, 42, 16, 8,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		fx := x + 44
		for _, b := range g.Buckets {
			if fx+30 > x+width {
				break
			}
			s := b.Label + " " + itoa(int(math.Round(b.Remaining*100))) + "%"
			text(p, s, fx, y, 30, 16, 8,
				typography.FontWeightSemibold, quotaColor(b.Remaining), typography.TextAlignBegin)
			fx += 30
		}
	}
	if len(a.Groups) > dashQuotaRows {
		text(p, "+"+itoa(len(a.Groups)-dashQuotaRows)+" more", x, dashQuotaRow(dashQuotaRows-1),
			width, 16, 7.5, typography.FontWeightRegular,
			graphics.RGB(126, 136, 158), typography.TextAlignEnd)
	}
}

func (w *calendarWidget) paintDashTeamoQuota(p gui.Painter, x, width float32) {
	dashQuotaHeader(p, "TEAMOROUTER", x, width)
	bal := w.model.data.Balance
	text(p, bal, x, dashQuotaRow(0)-2, width, 22, 15,
		typography.FontWeightBold, moneyColor(bal), typography.TextAlignBegin)
	text(p, "可用余额", x, dashQuotaRow(1)+2, width, 16, 8,
		typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)

	today := w.model.data.TodayKey
	if q, ok := w.model.data.QuotaDays[today]; ok {
		text(p, "今日用量", x, dashQuotaRow(2), 52, 16, 8,
			typography.FontWeightMedium, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		text(p, itoa(int(math.Round(q.Usage*100)))+"%", x+54, dashQuotaRow(2), width-54, 16, 9,
			typography.FontWeightSemibold, quotaColor(1-q.Usage), typography.TextAlignEnd)
		text(p, "额度快照", x, dashQuotaRow(3), width, 16, 8,
			typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
		text(p, today, x, dashQuotaRow(4), width, 16, 8,
			typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
	}
}
