package main

import (
	"math"
	"testing"
)

func TestClamp01(t *testing.T) {
	cases := map[float64]float64{-1: 0, 0: 0, 0.4: 0.4, 1: 1, 2: 1}
	for in, want := range cases {
		if got := clamp01(in); math.Abs(got-want) > 1e-9 {
			t.Errorf("clamp01(%v)=%v, want %v", in, got, want)
		}
	}
	if got := clamp01(math.NaN()); got != 0 {
		t.Errorf("clamp01(NaN)=%v, want 0", got)
	}
}

func TestDayQuotaFromData(t *testing.T) {
	d := &AppData{
		TodayKey: "2026-11-30",
		Codex: &CodexUsage{
			Available: true,
			Primary:   &CodexWindow{UsedPercent: 60},
			Secondary: &CodexWindow{UsedPercent: 20},
		},
		Anti: &AntiQuota{
			Available: true,
			Groups: []AntiGroup{{
				Buckets: []AntiBucket{{Remaining: 0.1}, {Remaining: 0.8}},
			}},
		},
		Months: []MonthData{{
			Days: []DayData{{Key: "2026-11-30", Cost: 10}},
		}},
	}
	q := dayQuotaFromData(d)
	if math.Abs(q.Codex-0.6) > 1e-9 {
		t.Errorf("Codex usage=%v, want 0.6 (worst window)", q.Codex)
	}
	if math.Abs(q.Anti-0.9) > 1e-9 {
		t.Errorf("Anti usage=%v, want 0.9 (worst bucket)", q.Anti)
	}
	if math.Abs(q.Teamo-0.5) > 1e-9 {
		t.Errorf("Teamo usage=%v, want 0.5 ($10 of $20)", q.Teamo)
	}
	want := (0.6 + 0.9 + 0.5) / 3
	if math.Abs(q.Usage-want) > 1e-9 {
		t.Errorf("Usage=%v, want mean %v", q.Usage, want)
	}
	t.Logf("codex=%.2f anti=%.2f teamo=%.2f usage=%.2f", q.Codex, q.Anti, q.Teamo, q.Usage)
}

func TestDayQuotaIgnoresUnavailableServices(t *testing.T) {
	d := &AppData{
		TodayKey: "2026-11-30",
		Codex:    &CodexUsage{Error: "not logged in"},
		Anti:     &AntiQuota{Available: false},
		Months: []MonthData{{
			Days: []DayData{{Key: "2026-11-30", Cost: 40}},
		}},
	}
	q := dayQuotaFromData(d)
	if q.Codex != 0 || q.Anti != 0 {
		t.Errorf("unavailable services must not contribute: codex=%v anti=%v", q.Codex, q.Anti)
	}
	if math.Abs(q.Teamo-1) > 1e-9 || math.Abs(q.Usage-1/3.0) > 1e-9 {
		t.Errorf("teamo should clamp to 1 and mean to 1/3: teamo=%v usage=%v", q.Teamo, q.Usage)
	}
}

func TestQuotaColorFromUsage(t *testing.T) {
	// Light usage should be green, heavy usage red, matching the cell ramp.
	light := quotaColor(1 - 0.1)
	heavy := quotaColor(1 - 0.9)
	lr, lg, _, _ := light.RGBA()
	hr, hg, _, _ := heavy.RGBA()
	if lg <= lr {
		t.Errorf("light usage should be green, got R=%d G=%d", lr>>8, lg>>8)
	}
	if hr <= hg {
		t.Errorf("heavy usage should be red, got R=%d G=%d", hr>>8, hg>>8)
	}
}
