package main

import (
	"testing"
	"time"
)

func TestMergeAntiTelemetrySnapshotsAddsToday(t *testing.T) {
	out := map[string]ServiceUsage{
		"2026-11-30": {In: 100, CacheRead: 200},
	}
	cumByConv := map[string]map[string]antiCum{
		"conv-1": {"2026-11-30": {In: 100, CacheRead: 200}},
	}
	latestDayByConv := map[string]string{"conv-1": "2026-11-30"}
	latest := map[string]antiTelemetrySnapshot{
		"conv-1": {
			day:     "2026-12-01",
			savedAt: time.Date(2026, 12, 1, 7, 44, 57, 0, time.UTC),
			parts:   antiCum{In: 160, Out: 20, CacheRead: 320},
			model:   "Gemini 4 Hydrogen (Medium)",
		},
	}
	mergeAntiTelemetrySnapshots(out, latest, cumByConv, latestDayByConv)

	got := out["2026-12-01"]
	if want := int64(200); got.Total() != want {
		t.Fatalf("today total = %d, want %d", got.Total(), want)
	}
	if got.In != 60 || got.Out != 20 || got.CacheRead != 120 {
		t.Fatalf("today components = %+v, want In=60 Out=20 CacheRead=120", got)
	}
	if len(got.Models) != 1 || got.Models[0].Name != "Gemini 4 Hydrogen (Medium)" || got.Models[0].Tokens != 200 {
		t.Fatalf("today models = %+v", got.Models)
	}
	if out["2026-11-30"].Total() != 300 {
		t.Fatalf("previous day changed: %+v", out["2026-11-30"])
	}
}

func TestMergeAntiTelemetrySnapshotsNoDoubleCount(t *testing.T) {
	out := map[string]ServiceUsage{
		"2026-12-01": {In: 60, Out: 20, CacheRead: 120},
	}
	cumByConv := map[string]map[string]antiCum{
		"conv-1": {
			"2026-11-30": {In: 100, CacheRead: 200},
			"2026-12-01": {In: 160, Out: 20, CacheRead: 320},
		},
	}
	latestDayByConv := map[string]string{"conv-1": "2026-12-01"}
	latest := map[string]antiTelemetrySnapshot{
		"conv-1": {
			day:     "2026-12-01",
			savedAt: time.Date(2026, 12, 1, 7, 44, 57, 0, time.UTC),
			parts:   antiCum{In: 160, Out: 20, CacheRead: 320},
		},
	}
	mergeAntiTelemetrySnapshots(out, latest, cumByConv, latestDayByConv)
	if want := int64(200); out["2026-12-01"].Total() != want {
		t.Fatalf("today total = %d, want %d (cache already caught up)", out["2026-12-01"].Total(), want)
	}
}

func TestMergeAntiTelemetrySnapshotsIgnoresStale(t *testing.T) {
	out := map[string]ServiceUsage{}
	cumByConv := map[string]map[string]antiCum{
		"conv-1": {"2026-12-01": {In: 500}},
	}
	latestDayByConv := map[string]string{"conv-1": "2026-12-01"}
	latest := map[string]antiTelemetrySnapshot{
		"conv-1": {
			day:     "2026-11-30",
			savedAt: time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC),
			parts:   antiCum{In: 100},
		},
	}
	mergeAntiTelemetrySnapshots(out, latest, cumByConv, latestDayByConv)
	if len(out) != 0 {
		t.Fatalf("stale snapshot should be ignored, got %+v", out)
	}
}
