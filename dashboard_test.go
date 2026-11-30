package main

import (
	"testing"
	"time"
)

func TestModelFamily(t *testing.T) {
	cases := map[string]string{
		"Claude Opus 5.5":   "Claude",
		"GPT 6.1 Sol":       "GPT",
		"Gemini 3.8 Flash":  "Gemini",
		"Kimi K2":           "Kimi",
		"DeepSeek V4 Flash": "DeepSeek",
		"moonshot-v1":       "Kimi",
		"mystery-model":     "Other",
	}
	for in, want := range cases {
		if got := modelFamily(in); got != want {
			t.Errorf("modelFamily(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestDashNiceMax(t *testing.T) {
	cases := map[int64]int64{
		0:           10_000_000,
		5_000_000:   10_000_000,
		11_000_000:  25_000_000,
		60_000_000:  100_000_000,
		250_000_000: 500_000_000,
	}
	for in, want := range cases {
		if got := dashNiceMax(in); got != want {
			t.Errorf("dashNiceMax(%d)=%d, want %d", in, got, want)
		}
	}
}

func TestBuildDashData(t *testing.T) {
	today := time.Now().In(time.Local)
	dayKey := func(offset int) string { return today.AddDate(0, 0, -offset).Format("2006-01-02") }
	d := &AppData{ServiceDays: map[string]*ServiceDay{
		dayKey(0): {
			Teamo: ServiceUsage{
				In: 100, Out: 200, CacheRead: 300, CacheWrite: 400,
				Models: []ModelUsage{{Name: "Claude Opus 5.5", Tokens: 1000}},
			},
			Codex: ServiceUsage{
				In: 50, Out: 100, CacheRead: 150,
				Models: []ModelUsage{{Name: "Codex", Tokens: 300}},
			},
			Anti: ServiceUsage{
				In: 25, Out: 50, CacheRead: 75,
				Models: []ModelUsage{{Name: "Gemini 3.8 Flash", Tokens: 150}},
			},
		},
		dayKey(1): {
			Teamo: ServiceUsage{In: 10, Out: 20, CacheRead: 30, CacheWrite: 40},
			Anti:  ServiceUsage{In: 5, Out: 10, CacheRead: 15},
		},
	}}

	got := buildDashData(d, 0) // last 7 days
	if len(got.Days) != 7 {
		t.Fatalf("7-day range produced %d days, want 7", len(got.Days))
	}
	if got.In != 190 || got.Out != 380 || got.CacheRead != 570 || got.CacheWrite != 440 {
		t.Errorf("totals = (%d,%d,%d,%d), want (190,380,570,440)",
			got.In, got.Out, got.CacheRead, got.CacheWrite)
	}
	if len(got.Services) != 3 {
		t.Errorf("services = %d, want 3; got %+v", len(got.Services), got.Services)
	}
	if len(got.Days[6].Services) != 3 || got.Days[6].Total != 1450 {
		t.Errorf("today split=%v total=%d, want 3 services / 1450", got.Days[6].Services, got.Days[6].Total)
	}
	if got.MaxDaily != 1450 || got.YMax != 10_000_000 {
		t.Errorf("MaxDaily=%d YMax=%d, want 1450 / 10M", got.MaxDaily, got.YMax)
	}
	if got.Days[0].Key != dayKey(6) || got.Days[6].Key != dayKey(0) {
		t.Errorf("range endpoints = %s..%s, want %s..%s",
			got.Days[0].Key, got.Days[6].Key, dayKey(6), dayKey(0))
	}

	month := buildDashData(d, 1)
	if len(month.Days) != 30 {
		t.Errorf("30-day range produced %d days, want 30", len(month.Days))
	}
}

// The tallest possible tooltip (three services plus two model families) must
// still fit inside the chart. A regression here paints rows outside the box.
func TestDashTooltipFitsChart(t *testing.T) {
	th := dashTooltipHeight(3, 2)
	top := dashChartY + 28
	if top+th > dashChartY+dashChartH-6 {
		t.Errorf("tooltip spans %.0f..%.0f, chart ends at %.0f", top, top+th, dashChartY+dashChartH)
	}
}

func TestMergeServiceUsage(t *testing.T) {
	var u ServiceUsage
	mergeServiceUsage(&u, ServiceUsage{
		In: 10, Out: 20,
		Models: []ModelUsage{{Name: "Codex", Tokens: 30}},
	})
	mergeServiceUsage(&u, ServiceUsage{
		In: 5, Out: 7,
		Models: []ModelUsage{{Name: "Codex", Tokens: 12}},
	})
	if u.Total() != 42 || len(u.Models) != 1 || u.Models[0].Tokens != 42 {
		t.Errorf("merged = %+v models=%+v, want total 42 in one Codex row", u, u.Models)
	}
}

func TestBuildDashDataEmpty(t *testing.T) {
	got := buildDashData(nil, 1)
	if len(got.Days) != 0 || got.YMax <= 0 {
		t.Errorf("empty data should still have a positive Y ceiling: days=%d ymax=%d", len(got.Days), got.YMax)
	}
}
