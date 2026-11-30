package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
)

// DayQuota is one day's recorded service usage. Each value is 0..1: the
// fraction of that service's quota which had already been consumed when the
// snapshot was taken. Usage is the equal-weight mean of the three.
type DayQuota struct {
	Codex float64 `json:"codex"`
	Anti  float64 `json:"anti"`
	Teamo float64 `json:"teamo"`
	Usage float64 `json:"usage"`
}

type quotaStore struct {
	Days map[string]DayQuota `json:"days"`
}

func quotaHistoryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "TeamoRouterCalendar", "quota_history.json")
}

func loadQuotaHistory() quotaStore {
	out := quotaStore{Days: map[string]DayQuota{}}
	path := quotaHistoryPath()
	if path == "" {
		return out
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	if out.Days == nil {
		out.Days = map[string]DayQuota{}
	}
	return out
}

func saveQuotaHistory(s quotaStore) {
	path := quotaHistoryPath()
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// dayQuotaFromData derives today's used fractions from the live snapshots.
// Codex and Antigravity expose remaining fractions, so their used part is
// 1 - remaining. TeamoRouter has no cap, so its spend is normalised against
// the same high reference used by the balance colour ramp.
func dayQuotaFromData(d *AppData) DayQuota {
	q := DayQuota{}
	if c := d.Codex; c != nil && c.Available && c.Error == "" {
		if c.Primary != nil {
			q.Codex = math.Max(q.Codex, c.Primary.UsedPercent/100)
		}
		if c.Secondary != nil {
			q.Codex = math.Max(q.Codex, c.Secondary.UsedPercent/100)
		}
	}
	if a := d.Anti; a != nil && a.Available && a.Error == "" {
		for _, g := range a.Groups {
			for _, b := range g.Buckets {
				q.Anti = math.Max(q.Anti, 1-b.Remaining)
			}
		}
	}
	for _, mo := range d.Months {
		for _, dd := range mo.Days {
			if dd.Key == d.TodayKey {
				q.Teamo = dd.Cost / quotaMoneyHigh
			}
		}
	}
	q.Codex = clamp01(q.Codex)
	q.Anti = clamp01(q.Anti)
	q.Teamo = clamp01(q.Teamo)
	// Usage-based combination: how much of each service was consumed, averaged
	// so no single service dominates the cell colour.
	q.Usage = clamp01((q.Codex + q.Anti + q.Teamo) / 3)
	return q
}

// recordQuota stores today's snapshot and returns the whole history so the
// painter can colour past days with the usage recorded at the time.
func recordQuota(d *AppData) map[string]DayQuota {
	if d == nil || d.TodayKey == "" {
		return nil
	}
	s := loadQuotaHistory()
	s.Days[d.TodayKey] = dayQuotaFromData(d)
	saveQuotaHistory(s)
	return s.Days
}
