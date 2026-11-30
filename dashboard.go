package main

import (
	"fmt"
	"math"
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
	dashLeft               float32 = 28
	dashRangeX, dashRangeY float32 = 28, 98
	dashRangeW, dashRangeH float32 = 344, 28

	dashTitleY    float32 = 138
	dashSubtitleY float32 = 158

	dashChartX, dashChartY float32 = 28, 178
	dashChartW, dashChartH float32 = 344, 160
	dashPlotLeftPad        float32 = 34
	dashPlotRightPad       float32 = 10
	dashPlotTopPad         float32 = 14
	dashPlotBottomPad      float32 = 30
	dashDotPitch           float32 = 6

	dashQuotaX, dashQuotaY float32 = 28, 346
	dashQuotaW, dashQuotaH float32 = 344, 142
)

// dashRangeNames are cycled by clicking the date-range pill. Only the two
// requested presets remain; index 1 (last 30 days) is the default.
var dashRangeNames = [2]string{"近 7 天", "近 30 天"}

// The stacked bars are split by service so each day's three contributions are
// directly visible. Model-family details move to the click tooltip.
var dashServiceOrder = []string{"TeamoRouter", "Codex", "Antigravity"}

var dashServiceColors = map[string]graphics.Color{
	"TeamoRouter": graphics.RGB(198, 104, 72), // terracotta
	"Codex":       graphics.RGB(32, 150, 150), // teal
	"Antigravity": graphics.RGB(48, 130, 246), // bright blue
}

// Model-family colours are only used inside the click tooltip now.
var dashModelColors = map[string]graphics.Color{
	"Claude":   graphics.RGB(198, 104, 72),
	"GPT":      graphics.RGB(58, 62, 72),
	"Gemini":   graphics.RGB(48, 130, 246),
	"Kimi":     graphics.RGB(142, 94, 214),
	"DeepSeek": graphics.RGB(32, 150, 150),
	"Other":    graphics.RGB(120, 128, 142),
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

type dashService struct {
	Name  string
	Color graphics.Color
	Total int64
}

type dashDay struct {
	Key                            string
	Label                          string
	In, Out, CacheRead, CacheWrite int64
	Total                          int64
	Services                       map[string]ServiceUsage
}

type dashData struct {
	Days                           []dashDay
	From, To                       string
	In, Out, CacheRead, CacheWrite int64
	MaxDaily                       int64
	YMax                           int64
	Services                       []dashService
	PeakDate                       string
	AvgDaily                       int64
}

func dashStart(today time.Time, idx int) time.Time {
	if idx <= 0 {
		return today.AddDate(0, 0, -6)
	}
	return today.AddDate(0, 0, -29)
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

	serviceTotals := map[string]int64{}
	var dailySum int64
	for day := dashStart(today, idx); !day.After(today); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		row := dashDay{Key: key, Label: day.Format("01-02"), Services: map[string]ServiceUsage{}}
		if sd := d.ServiceDays[key]; sd != nil {
			perService := []struct {
				name string
				u    ServiceUsage
			}{
				{"TeamoRouter", sd.Teamo},
				{"Codex", sd.Codex},
				{"Antigravity", sd.Anti},
			}
			for _, svc := range perService {
				if svc.u.Total() <= 0 {
					continue
				}
				row.Services[svc.name] = svc.u
				row.In += svc.u.In
				row.Out += svc.u.Out
				row.CacheRead += svc.u.CacheRead
				row.CacheWrite += svc.u.CacheWrite
				row.Total += svc.u.Total()
				serviceTotals[svc.name] += svc.u.Total()
			}
		} else if dd := byKey[key]; dd != nil {
			// Fallback for callers that only supply monthly aggregates.
			u := ServiceUsage{
				In: dd.In, Out: dd.Out, CacheRead: dd.CacheRead,
				CacheWrite: dd.CacheWrite, Reasoning: dd.ReasoningTotal(), Models: dd.Models,
			}
			if u.Total() > 0 {
				row.Services["TeamoRouter"] = u
				row.In, row.Out = u.In, u.Out
				row.CacheRead, row.CacheWrite = u.CacheRead, u.CacheWrite
				row.Total = u.Total()
				serviceTotals["TeamoRouter"] += u.Total()
			}
		}
		out.Days = append(out.Days, row)
		out.In += row.In
		out.Out += row.Out
		out.CacheRead += row.CacheRead
		out.CacheWrite += row.CacheWrite
		dailySum += row.Total
		if row.Total > out.MaxDaily {
			out.MaxDaily = row.Total
			out.PeakDate = row.Label
		}
	}

	out.YMax = dashNiceMax(out.MaxDaily)
	if n := len(out.Days); n > 0 {
		out.AvgDaily = dailySum / int64(n)
	}
	for _, name := range dashServiceOrder {
		if v := serviceTotals[name]; v > 0 {
			out.Services = append(out.Services, dashService{Name: name, Color: dashServiceColors[name], Total: v})
		}
	}
	if len(out.Services) == 0 {
		for _, name := range dashServiceOrder {
			out.Services = append(out.Services, dashService{Name: name, Color: dashServiceColors[name]})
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
	m := w.model
	p.FillEllipse(geometry.Point{X: contentX + 4, Y: 34}, 3.5, 3.5, graphics.RGB(139, 124, 255))
	text(p, "TEAMOROUTER", contentX+16, 24, 120, 20, 9,
		typography.FontWeightSemibold, graphics.RGB(126, 135, 155), typography.TextAlignBegin)
	w.paintTabs(p)
	text(p, "TOKEN ANALYTICS", contentX, 44, 280, 32, 21,
		typography.FontWeightSemibold, graphics.RGB(242, 244, 248), typography.TextAlignBegin)
	if m.refreshing {
		text(p, "刷新中...", 250, 48, 122, 18, 8,
			typography.FontWeightMedium, graphics.RGB(168, 150, 255), typography.TextAlignEnd)
	} else if !m.lastRefresh.IsZero() {
		text(p, "更新 "+m.lastRefresh.Format("15:04:05"), 250, 48, 122, 18, 8,
			typography.FontWeightRegular, graphics.RGB(110, 120, 142), typography.TextAlignEnd)
	}
	w.paintRefresh(p)
	w.paintLock(p)
	w.paintZoomControls(p)
	p.DrawLine(geometry.Point{X: contentX, Y: 90}, geometry.Point{X: 372, Y: 90}, 1, graphics.RGBA(54, 60, 78, 255))
}

func (w *calendarWidget) paintDashboard(p gui.Painter) {
	m := w.model
	d := buildDashData(m.data, m.dashRange)
	w.dashBars = w.dashBars[:0]

	// Clickable date range is the only filter left in the top bar; the API key
	// box and the four metric cards were removed to give the quota strip room.
	rangeBg := graphics.RGB(30, 35, 47)
	if w.hover == hitDashRange {
		rangeBg = graphics.RGB(46, 53, 71)
	}
	p.FillRoundRect(geometry.Rect(dashRangeX, dashRangeY, dashRangeW, dashRangeH), 8, rangeBg)
	text(p, dashFormatLabel(m.dashRange), dashRangeX+10, dashRangeY, dashRangeW-20, dashRangeH, 10,
		typography.FontWeightMedium, graphics.RGB(214, 222, 238), typography.TextAlignBegin)
	text(p, "‹  ›", dashRangeX+dashRangeW-40, dashRangeY, 30, dashRangeH, 12,
		typography.FontWeightSemibold, graphics.RGB(139, 124, 255), typography.TextAlignCenter)

	// Chart heading and legend. Bars are split by service; model families are
	// available in the click tooltip.
	text(p, "TOKEN 用量", dashLeft, dashTitleY, 170, 18, 13,
		typography.FontWeightBold, graphics.RGB(244, 246, 252), typography.TextAlignBegin)
	text(p, "按服务拆分的每日 token 用量", dashLeft, dashSubtitleY, 180, 14, 8,
		typography.FontWeightRegular, graphics.RGB(126, 136, 158), typography.TextAlignBegin)
	w.paintDashLegend(p, d)

	w.paintDashChart(p, d)
	w.paintDashQuota(p)
}

func (w *calendarWidget) paintDashLegend(p gui.Painter, d dashData) {
	// Two rows: the long service names need more than 60px each, so packing
	// three into one line made TeamoRouter and Codex run together.
	for i, s := range d.Services {
		if i >= 3 {
			break
		}
		x := 210 + float32(i%2)*90
		y := dashTitleY + float32(i/2)*18
		p.FillRect(geometry.Rect(x, y+5, 7, 7), s.Color)
		text(p, s.Name, x+11, y, 66, 16, 7.5,
			typography.FontWeightMedium, graphics.RGB(166, 176, 196), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashChart(p gui.Painter, d dashData) {
	px, py, pw, ph := dashChartX, dashChartY, dashChartW, dashChartH
	p.FillRoundRect(geometry.Rect(px, py, pw, ph), 10, graphics.RGB(12, 14, 20))
	p.DrawRoundRect(geometry.Rect(px, py, pw, ph), 10, 1, graphics.RGB(52, 60, 80))

	left := px + dashPlotLeftPad
	right := px + pw - dashPlotRightPad
	top := py + dashPlotTopPad
	bottom := py + ph - dashPlotBottomPad
	plotW := right - left
	plotH := bottom - top

	// Subtle dot grid and guide lines tuned for the near-black background.
	for gy := top; gy <= bottom; gy += 10 {
		for gx := left; gx <= right; gx += 10 {
			p.FillRect(geometry.Rect(gx, gy, 1.2, 1.2), graphics.RGB(48, 55, 72))
		}
	}

	// Y ticks: 0, 25%, 50%, 75%, 100% of the chosen ceiling.
	for i := 0; i <= 4; i++ {
		y := bottom - plotH*float32(i)/4
		p.DrawLine(geometry.Point{X: left, Y: y}, geometry.Point{X: right, Y: y}, 1, graphics.RGB(44, 51, 68))
		label := dashAxisLabel(int64(float64(d.YMax) * float64(i) / 4))
		text(p, label, px+2, y-6, dashPlotLeftPad-5, 12, 7.5,
			typography.FontWeightRegular, graphics.RGB(146, 156, 178), typography.TextAlignEnd)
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
				graphics.RGB(30, 36, 50))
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

		// Allocate dots per service from the bottom up. Every service with a
		// nonzero token count gets at least one dot, so a small TeamoRouter
		// contribution stays visible next to much larger Codex/Antigravity
		// totals instead of disappearing through rounding.
		counts := make(map[string]int, len(dashServiceOrder))
		allocated := 0
		for _, name := range dashServiceOrder {
			u, ok := day.Services[name]
			if !ok || u.Total() <= 0 {
				continue
			}
			c := int(math.Round(float64(u.Total()) / float64(day.Total) * float64(dots)))
			if c < 1 {
				c = 1
			}
			counts[name] = c
			allocated += c
		}
		if len(counts) == 0 {
			continue
		}
		for allocated > dots {
			pick := ""
			for _, name := range dashServiceOrder {
				if counts[name] > 1 && (pick == "" || counts[name] > counts[pick]) {
					pick = name
				}
			}
			if pick == "" {
				break
			}
			counts[pick]--
			allocated--
		}
		for allocated < dots {
			pick := ""
			best := int64(-1)
			for _, name := range dashServiceOrder {
				if v := day.Services[name].Total(); counts[name] > 0 && v > best {
					pick, best = name, v
				}
			}
			if pick == "" {
				break
			}
			counts[pick]++
			allocated++
		}
		r := 0
		for _, name := range dashServiceOrder {
			for i := 0; i < counts[name] && r < dots; i++ {
				y := bottom - float32(r+1)*dashDotPitch + 1
				p.FillRect(geometry.Rect(cx-dot/2, y, dot, dot), dashServiceColors[name])
				r++
			}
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
			typography.FontWeightRegular, graphics.RGB(146, 156, 178), typography.TextAlignCenter)
	}

	w.paintDashTooltip(p, d)
}

// dashTooltipHeight is the height of the click tooltip for the given number of
// service and model rows. Kept separate so the layout can be range-checked.
func dashTooltipHeight(serviceRows, familyRows int) float32 {
	return 61 + float32(serviceRows+familyRows)*13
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

	// Collect the model families first: the box height and every row below the
	// header come from one cursor, so no service or model line can be painted
	// outside the rounded rectangle.
	families := map[string]int64{}
	for _, u := range day.Services {
		for _, mo := range u.Models {
			families[modelFamily(mo.Name)] += mo.Tokens
		}
	}
	pairs := make([]dashPair, 0, len(families))
	for name, v := range families {
		if v > 0 {
			pairs = append(pairs, dashPair{name, v})
		}
	}
	sortPairs(pairs)
	if len(pairs) > 2 {
		pairs = pairs[:2]
	}
	serviceRows := 0
	for _, name := range dashServiceOrder {
		if u, ok := day.Services[name]; ok && u.Total() > 0 {
			serviceRows++
		}
	}

	const tw float32 = 164
	th := dashTooltipHeight(serviceRows, len(pairs))
	px := dashChartX + dashPlotLeftPad + float32(idx)*(dashChartW-dashPlotLeftPad-dashPlotRightPad)/float32(len(d.Days)) + 8
	py := dashChartY + 28
	if px+tw > dashChartX+dashChartW-8 {
		px -= tw + 16
	}
	if px < dashChartX+8 {
		px = dashChartX + 8
	}
	if py+th > dashChartY+dashChartH-6 {
		py = dashChartY + dashChartH - 6 - th
	}

	p.FillRoundRect(geometry.Rect(px, py, tw, th), 7, graphics.RGB(24, 28, 38))
	p.DrawRoundRect(geometry.Rect(px, py, tw, th), 7, 1, graphics.RGB(86, 96, 120))
	text(p, day.Key, px+9, py+5, tw-18, 13, 9,
		typography.FontWeightSemibold, graphics.RGB(232, 238, 248), typography.TextAlignBegin)
	text(p, "总计 "+formatTokens(day.Total), px+9, py+19, tw-18, 13, 9,
		typography.FontWeightBold, graphics.RGB(244, 246, 252), typography.TextAlignBegin)

	// Service split first, then the model families behind those tokens.
	row := py + 34
	for _, name := range dashServiceOrder {
		u, ok := day.Services[name]
		if !ok || u.Total() <= 0 {
			continue
		}
		p.FillRect(geometry.Rect(px+10, row+3, 6, 6), dashServiceColors[name])
		text(p, name, px+21, row, 74, 12, 8,
			typography.FontWeightRegular, graphics.RGB(186, 196, 214), typography.TextAlignBegin)
		text(p, formatTokens(u.Total()), px+96, row, tw-104, 12, 8,
			typography.FontWeightMedium, graphics.RGB(232, 238, 248), typography.TextAlignEnd)
		row += 13
	}

	row += 5
	p.DrawLine(geometry.Point{X: px + 9, Y: row}, geometry.Point{X: px + tw - 9, Y: row},
		1, graphics.RGB(64, 72, 92))
	row += 4
	text(p, "模型", px+9, row, tw-18, 12, 8,
		typography.FontWeightMedium, graphics.RGB(146, 156, 178), typography.TextAlignBegin)
	row += 14
	for _, pr := range pairs {
		p.FillRect(geometry.Rect(px+10, row+3, 6, 6), dashModelColors[pr.name])
		text(p, pr.name, px+21, row, 64, 12, 8,
			typography.FontWeightRegular, graphics.RGB(186, 196, 214), typography.TextAlignBegin)
		text(p, formatTokens(pr.v), px+88, row, tw-96, 12, 8,
			typography.FontWeightMedium, graphics.RGB(232, 238, 248), typography.TextAlignEnd)
		row += 13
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
