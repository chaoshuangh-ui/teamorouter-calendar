package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// ---- dashboard hit actions ----
const (
	hitDashRange  = 30
	hitDashBarMin = 1000 // 1000 + day index
	dashMaxDays   = 31
)

// ---- dashboard layout (design space) ----
const (
	dashKeyX, dashKeyY     float32 = 28, 98
	dashKeyW, dashKeyH     float32 = 344, 26
	dashRangeX, dashRangeY float32 = 28, 130
	dashRangeW, dashRangeH float32 = 344, 26

	dashCardTop, dashCardH float32 = 164, 58
	dashCardGap            float32 = 6
	dashCardCount                  = 4
	dashCardW                      = (344 - 3*dashCardGap) / dashCardCount

	dashTitleY    float32 = 230
	dashSubtitleY float32 = 250

	dashChartX, dashChartY float32 = 28, 276
	dashChartW, dashChartH float32 = 344, 122
	dashPlotLeftPad        float32 = 34
	dashPlotRightPad       float32 = 10
	dashPlotTopPad         float32 = 14
	dashPlotBottomPad      float32 = 30
	dashDotPitch           float32 = 6

	dashQuotaX, dashQuotaY float32 = 28, 404
	dashQuotaW, dashQuotaH float32 = 344, 58
)

// dashRangeNames are cycled by clicking the date-range pill. Index 1 (last 15
// days) is the initial selection because it matches the usual "15 至 30" view.
var dashRangeNames = [4]string{"近 7 天", "近 15 天", "近 30 天", "本月"}

var dashFamilyOrder = []string{"Claude", "GPT", "Gemini", "Kimi", "DeepSeek", "Other"}

var dashFamilyColors = map[string]graphics.Color{
	"Claude":   graphics.RGB(198, 104, 72),
	"GPT":      graphics.RGB(58, 62, 72),
	"Gemini":   graphics.RGB(48, 130, 246),
	"Kimi":     graphics.RGB(142, 94, 214),
	"DeepSeek": graphics.RGB(32, 150, 150),
	"Other":    graphics.RGB(120, 128, 142),
}

var dashCardColors = [4]graphics.Color{
	graphics.RGB(232, 150, 84),
	graphics.RGB(96, 160, 240),
	graphics.RGB(158, 124, 238),
	graphics.RGB(72, 182, 160),
}

// modelFamily collapses the many concrete model names into the legend groups.
func modelFamily(name string) string {
	m := strings.ToLower(name)
	switch {
	case strings.Contains(m, "claude"):
		return "Claude"
	case strings.Contains(m, "gpt"), strings.Contains(m, "openai"):
		return "GPT"
	case strings.Contains(m, "gemini"):
		return "Gemini"
	case strings.Contains(m, "kimi"), strings.Contains(m, "moonshot"):
		return "Kimi"
	case strings.Contains(m, "deepseek"):
		return "DeepSeek"
	default:
		return "Other"
	}
}

// dashNiceMax picks a readable ceiling. A 10M floor keeps bars visible on
// quiet days; the scale grows through 100M and beyond when usage spikes.
func dashNiceMax(v int64) int64 {
	steps := []int64{
		10_000_000, 25_000_000, 50_000_000, 100_000_000,
		200_000_000, 500_000_000, 1_000_000_000,
	}
	for _, s := range steps {
		if v <= s {
			return s
		}
	}
	return ((v + 499_999_999) / 500_000_000) * 500_000_000
}

// maskedAPIKey never returns the full secret: only a short prefix and suffix
// remain visible in the read-only filter box.
func maskedAPIKey() string {
	b, err := os.ReadFile(keyPath)
	if err != nil {
		return "未配置"
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "未配置"
	}
	r := []rune(s)
	if len(r) <= 8 {
		return "••••"
	}
	return string(r[:3]) + "••••••••" + string(r[len(r)-4:])
}

type dashFamily struct {
	Name  string
	Color graphics.Color
	Total int64
}

type dashDay struct {
	Key                            string
	Label                          string
	In, Out, CacheRead, CacheWrite int64
	Total                          int64
	Families                       map[string]int64
}

type dashData struct {
	Days                           []dashDay
	From, To                       string
	In, Out, CacheRead, CacheWrite int64
	MaxDaily                       int64
	YMax                           int64
	Families                       []dashFamily
	PeakDate                       string
	AvgDaily                       int64
}

func dashStart(today time.Time, idx int) time.Time {
	switch idx {
	case 0:
		return today.AddDate(0, 0, -6)
	case 2:
		return today.AddDate(0, 0, -29)
	case 3:
		return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.Local)
	default:
		return today.AddDate(0, 0, -14)
	}
}

// buildDashData flattens the monthly aggregates into the contiguous date
// range selected by the user. Days with no TeamoRouter traffic are kept as
// zero columns so the X axis stays evenly spaced.
func buildDashData(d *AppData, idx int) dashData {
	today := time.Now().In(time.Local)
	out := dashData{From: dashStart(today, idx).Format("2006-01-02"), To: today.Format("2006-01-02")}
	if d == nil {
		out.YMax = dashNiceMax(0)
		return out
	}

	byKey := map[string]*DayData{}
	for i := range d.Months {
		for j := range d.Months[i].Days {
			dd := &d.Months[i].Days[j]
			byKey[dd.Key] = dd
		}
	}

	familyTotals := map[string]int64{}
	for day := dashStart(today, idx); !day.After(today); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		row := dashDay{Key: key, Label: day.Format("01-02"), Families: map[string]int64{}}
		if dd := byKey[key]; dd != nil {
			row.In, row.Out = dd.In, dd.Out
			row.CacheRead, row.CacheWrite = dd.CacheRead, dd.CacheWrite
			row.Total = dd.In + dd.Out + dd.CacheRead + dd.CacheWrite + dd.ReasoningTotal()
			for _, mo := range dd.Models {
				f := modelFamily(mo.Name)
				row.Families[f] += mo.Tokens
				familyTotals[f] += mo.Tokens
			}
		}
		out.Days = append(out.Days, row)
		out.In += row.In
		out.Out += row.Out
		out.CacheRead += row.CacheRead
		out.CacheWrite += row.CacheWrite
		if row.Total > out.MaxDaily {
			out.MaxDaily = row.Total
			out.PeakDate = row.Label
		}
	}

	out.YMax = dashNiceMax(out.MaxDaily)
	if n := len(out.Days); n > 0 {
		out.AvgDaily = (out.In + out.Out + out.CacheRead + out.CacheWrite) / int64(n)
	}
	for _, name := range dashFamilyOrder {
		if v := familyTotals[name]; v > 0 {
			out.Families = append(out.Families, dashFamily{Name: name, Color: dashFamilyColors[name], Total: v})
		}
	}
	if len(out.Families) == 0 {
		for _, name := range dashFamilyOrder[:5] {
			out.Families = append(out.Families, dashFamily{Name: name, Color: dashFamilyColors[name]})
		}
	}
	return out
}

// ReasoningTotal sums the reasoning component of a day's models, which is not
// stored directly on DayData. It is included in the stacked-bar height but not
// in the four headline cards (the spec asks for exactly those four fields).
func (d DayData) ReasoningTotal() int64 {
	var n int64
	for _, mo := range d.Models {
		n += mo.Reasoning
	}
	return n
}

func dashFormatLabel(idx int) string {
	return fmt.Sprintf("%s 至 %s · %s", dashShortDate(dashStart(time.Now(), idx)), time.Now().Format("2006-01-02"), dashRangeNames[idx])
}

func dashShortDate(t time.Time) string { return t.Format("2006-01-02") }

func dashAxisLabel(v int64) string {
	if v == 0 {
		return "0"
	}
	m := float64(v) / 1e6
	if m >= 10 {
		return fmt.Sprintf("%.0fM", m)
	}
	return fmt.Sprintf("%.1fM", m)
}

func dashHitTest(w *calendarWidget, dp geometry.Point) int {
	if pointInRect(dp, dashRangeX, dashRangeY, dashRangeW, dashRangeH) {
		return hitDashRange
	}
	for i, r := range w.dashBars {
		if pointInRect(dp, r.X, r.Y, r.Width, r.Height) {
			return hitDashBarMin + i
		}
	}
	return hitNone
}

func (w *calendarWidget) paintDashHeader(p gui.Painter) {
	p.FillEllipse(geometry.Point{X: contentX + 4, Y: 34}, 3.5, 3.5, graphics.RGB(139, 124, 255))
	text(p, "TEAMOROUTER", contentX+16, 24, 120, 20, 9,
		typography.FontWeightSemibold, graphics.RGB(126, 135, 155), typography.TextAlignBegin)
	w.paintTabs(p)
	text(p, "TOKEN ANALYTICS", contentX, 44, 280, 32, 21,
		typography.FontWeightSemibold, graphics.RGB(242, 244, 248), typography.TextAlignBegin)
	w.paintLock(p)
	w.paintZoomControls(p)
	p.DrawLine(geometry.Point{X: contentX, Y: 90}, geometry.Point{X: 372, Y: 90}, 1, graphics.RGBA(54, 60, 78, 255))
}

func (w *calendarWidget) paintDashboard(p gui.Painter) {
	m := w.model
	d := buildDashData(m.data, m.dashRange)
	w.dashBars = w.dashBars[:0]

	// Top filter bar: masked key + clickable date range.
	p.FillRoundRect(geometry.Rect(dashKeyX, dashKeyY, dashKeyW, dashKeyH), 8, graphics.RGB(30, 35, 47))
	text(p, "KEY", dashKeyX+10, dashKeyY, 30, dashKeyH, 8,
		typography.FontWeightSemibold, graphics.RGB(126, 135, 155), typography.TextAlignBegin)
	text(p, maskedAPIKey(), dashKeyX+44, dashKeyY, dashKeyW-56, dashKeyH, 10,
		typography.FontWeightRegular, graphics.RGB(206, 214, 230), typography.TextAlignBegin)

	rangeBg := graphics.RGB(30, 35, 47)
	if w.hover == hitDashRange {
		rangeBg = graphics.RGB(46, 53, 71)
	}
	p.FillRoundRect(geometry.Rect(dashRangeX, dashRangeY, dashRangeW, dashRangeH), 8, rangeBg)
	text(p, dashFormatLabel(m.dashRange), dashRangeX+10, dashRangeY, dashRangeW-20, dashRangeH, 10,
		typography.FontWeightMedium, graphics.RGB(214, 222, 238), typography.TextAlignBegin)
	text(p, "‹  ›", dashRangeX+dashRangeW-40, dashRangeY, 30, dashRangeH, 12,
		typography.FontWeightSemibold, graphics.RGB(139, 124, 255), typography.TextAlignCenter)

	// Four headline metric cards.
	cards := []struct {
		label, cn string
		value     int64
	}{
		{"PROMPT", "输入 Tokens", d.In},
		{"COMPLETION", "输出 Tokens", d.Out},
		{"CACHE READ", "缓存读取", d.CacheRead},
		{"CACHE WRITE", "缓存写入", d.CacheWrite},
	}
	for i, c := range cards {
		x := dashKeyX + float32(i)*(dashCardW+dashCardGap)
		p.FillRoundRect(geometry.Rect(x, dashCardTop, dashCardW, dashCardH), 9, graphics.RGB(29, 34, 46))
		p.DrawRoundRect(geometry.Rect(x, dashCardTop, dashCardW, dashCardH), 9, 1, graphics.RGB(48, 55, 73))
		p.FillRect(geometry.Rect(x+8, dashCardTop+7, 14, 2), dashCardColors[i])
		text(p, c.label, x+7, dashCardTop+10, dashCardW-14, 11, 7.5,
			typography.FontWeightSemibold, graphics.RGB(140, 150, 172), typography.TextAlignBegin)
		text(p, formatTokens(c.value), x+7, dashCardTop+23, dashCardW-14, 21, 17,
			typography.FontWeightBold, graphics.RGB(244, 246, 252), typography.TextAlignBegin)
		text(p, c.cn, x+7, dashCardTop+44, dashCardW-14, 10, 7.5,
			typography.FontWeightRegular, graphics.RGB(116, 126, 148), typography.TextAlignBegin)
	}

	// Chart heading and legend.
	text(p, "TOKEN 用量", dashKeyX, dashTitleY, 170, 18, 13,
		typography.FontWeightBold, graphics.RGB(244, 246, 252), typography.TextAlignBegin)
	text(p, "按模型拆分的每日 token 用量", dashKeyX, dashSubtitleY, 170, 14, 8,
		typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
	w.paintDashLegend(p, d)

	w.paintDashChart(p, d)
	w.paintDashQuota(p)
	w.paintDashFooter(p, d)
}

func (w *calendarWidget) paintDashLegend(p gui.Painter, d dashData) {
	// Up to three legends per row, anchored to the chart's right edge.
	perRow := 3
	for i, f := range d.Families {
		if i >= 6 {
			break
		}
		col, row := i%perRow, i/perRow
		x := 200 + float32(col)*60
		y := dashTitleY + float32(row)*17
		p.FillRect(geometry.Rect(x, y+5, 7, 7), f.Color)
		text(p, f.Name, x+11, y, 48, 16, 8,
			typography.FontWeightMedium, graphics.RGB(166, 176, 196), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashChart(p gui.Painter, d dashData) {
	px, py, pw, ph := dashChartX, dashChartY, dashChartW, dashChartH
	p.FillRoundRect(geometry.Rect(px, py, pw, ph), 10, graphics.RGB(238, 241, 246))
	p.DrawRoundRect(geometry.Rect(px, py, pw, ph), 10, 1, graphics.RGB(214, 220, 230))

	left := px + dashPlotLeftPad
	right := px + pw - dashPlotRightPad
	top := py + dashPlotTopPad
	bottom := py + ph - dashPlotBottomPad
	plotW := right - left
	plotH := bottom - top

	// Fine light-grey dot grid across the whole plot area.
	for gy := top; gy <= bottom; gy += 10 {
		for gx := left; gx <= right; gx += 10 {
			p.FillRect(geometry.Rect(gx, gy, 1.2, 1.2), graphics.RGB(202, 208, 218))
		}
	}

	// Y ticks: 0, 25%, 50%, 75%, 100% of the chosen ceiling.
	for i := 0; i <= 4; i++ {
		y := bottom - plotH*float32(i)/4
		p.DrawLine(geometry.Point{X: left, Y: y}, geometry.Point{X: right, Y: y}, 1, graphics.RGB(212, 218, 228))
		label := dashAxisLabel(int64(float64(d.YMax) * float64(i) / 4))
		text(p, label, px+2, y-6, dashPlotLeftPad-5, 12, 7.5,
			typography.FontWeightRegular, graphics.RGB(108, 118, 134), typography.TextAlignEnd)
	}

	n := len(d.Days)
	if n == 0 {
		return
	}
	colW := plotW / float32(n)
	dot := float32(6)
	if colW*0.55 < dot {
		dot = colW * 0.55
	}
	rows := int(plotH / dashDotPitch)
	if rows < 1 {
		rows = 1
	}

	for i, day := range d.Days {
		cx := left + colW*(float32(i)+0.5)
		w.dashBars = append(w.dashBars, geometry.Rectangle{X: cx - colW/2, Y: top, Width: colW, Height: plotH})

		if w.hover == hitDashBarMin+i {
			p.FillRect(geometry.Rect(cx-colW/2, top, colW, plotH),
				graphics.RGB(226, 231, 239))
		}
		if day.Total <= 0 || d.YMax <= 0 {
			continue
		}
		dots := int(math.Ceil(float64(day.Total) / float64(d.YMax) * float64(rows)))
		if dots > rows {
			dots = rows
		}
		if dots < 1 {
			dots = 1
		}

		// Cumulative tokens by legend group decide each dot's colour.
		type seg struct {
			end   float64
			color graphics.Color
		}
		segs := make([]seg, 0, len(dashFamilyOrder))
		var acc int64
		for _, name := range dashFamilyOrder {
			v := day.Families[name]
			if v <= 0 {
				continue
			}
			acc += v
			segs = append(segs, seg{end: float64(acc), color: dashFamilyColors[name]})
		}
		for r := 0; r < dots; r++ {
			v := float64(r+1) / float64(rows) * float64(d.YMax)
			col := segs[len(segs)-1].color
			for _, s := range segs {
				if v <= s.end {
					col = s.color
					break
				}
			}
			y := bottom - float32(r+1)*dashDotPitch + 1
			p.FillRect(geometry.Rect(cx-dot/2, y, dot, dot), col)
		}
	}

	// X labels: every day for short ranges, every third day for 30 days.
	labelStep := 1
	if n > 18 {
		labelStep = 3
	}
	for i, day := range d.Days {
		if i%labelStep != 0 && i != n-1 {
			continue
		}
		label := day.Label[3:] // day-of-month only
		if labelStep == 1 && colW > 18 {
			label = day.Label
		}
		cx := left + colW*(float32(i)+0.5)
		text(p, label, cx-colW/2, bottom+3, colW, 13, 7.5,
			typography.FontWeightRegular, graphics.RGB(108, 118, 134), typography.TextAlignCenter)
	}

	w.paintDashTooltip(p, d)
}

func (w *calendarWidget) paintDashTooltip(p gui.Painter, d dashData) {
	idx := -1
	if w.dashTip >= 0 && w.dashTip < len(d.Days) {
		idx = w.dashTip
	} else if w.hover >= hitDashBarMin && w.hover-hitDashBarMin < len(d.Days) {
		idx = w.hover - hitDashBarMin
	}
	if idx < 0 {
		return
	}
	day := d.Days[idx]
	const tw, th float32 = 148, 64
	px := dashChartX + dashPlotLeftPad + float32(idx)*(dashChartW-dashPlotLeftPad-dashPlotRightPad)/float32(len(d.Days)) + 8
	py := dashChartY + 34
	if px+tw > dashChartX+dashChartW-8 {
		px -= tw + 16
	}
	if px < dashChartX+8 {
		px = dashChartX + 8
	}
	p.FillRoundRect(geometry.Rect(px, py, tw, th), 7, graphics.RGB(24, 28, 38))
	p.DrawRoundRect(geometry.Rect(px, py, tw, th), 7, 1, graphics.RGB(64, 72, 92))
	text(p, day.Key, px+9, py+5, tw-18, 13, 9,
		typography.FontWeightSemibold, graphics.RGB(232, 238, 248), typography.TextAlignBegin)
	text(p, "总计 "+formatTokens(day.Total), px+9, py+19, tw-18, 13, 9,
		typography.FontWeightBold, graphics.RGB(244, 246, 252), typography.TextAlignBegin)
	// Top two contributing groups.
	pairs := make([]dashPair, 0, len(dashFamilyOrder))
	for _, name := range dashFamilyOrder {
		if v := day.Families[name]; v > 0 {
			pairs = append(pairs, dashPair{name, v})
		}
	}
	sortPairs(pairs)
	for i, pr := range pairs {
		if i >= 2 {
			break
		}
		y := py + 36 + float32(i)*13
		p.FillRect(geometry.Rect(px+10, y+3, 6, 6), dashFamilyColors[pr.name])
		text(p, pr.name, px+21, y, 60, 12, 8,
			typography.FontWeightRegular, graphics.RGB(186, 196, 214), typography.TextAlignBegin)
		text(p, formatTokens(pr.v), px+88, y, tw-96, 12, 8,
			typography.FontWeightMedium, graphics.RGB(232, 238, 248), typography.TextAlignEnd)
	}
}

type dashPair struct {
	name string
	v    int64
}

func sortPairs(ps []dashPair) {
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && ps[j].v > ps[j-1].v; j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}

func (w *calendarWidget) paintDashFooter(p gui.Painter, d dashData) {
	summary := fmt.Sprintf("峰值 %s (%s)  ·  日均 %s", formatTokens(d.MaxDaily), d.PeakDate, formatTokens(d.AvgDaily))
	text(p, summary, dashKeyX, 466, 344, 14, 8.5,
		typography.FontWeightMedium, graphics.RGB(146, 156, 178), typography.TextAlignBegin)
	text(p, "点击日期范围切换预设 · 点击柱体查看详情", dashKeyX, 484, 344, 12, 7.5,
		typography.FontWeightRegular, graphics.RGB(100, 110, 132), typography.TextAlignBegin)
}
