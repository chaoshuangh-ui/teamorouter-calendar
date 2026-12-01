package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	codexSessionsRoot = `C:\Users\32517\.codex\sessions`
	antiUsageCache    = `C:\Users\32517\.gemini\config\obsidian-prism-usage-rollup-cache.json`
	antiTelemetryRoot = `C:\Users\32517\.gemini\antigravity\sidecar_data\obsidian-prism\telemetry\history-v1`
)

// mergeServiceUsage adds token components and folds model rows together by
// name, so a day never ends up with dozens of identical "Codex" entries.
func mergeServiceUsage(dst *ServiceUsage, src ServiceUsage) {
	dst.In += src.In
	dst.Out += src.Out
	dst.CacheRead += src.CacheRead
	dst.CacheWrite += src.CacheWrite
	dst.Reasoning += src.Reasoning
	for _, m := range src.Models {
		found := false
		for i := range dst.Models {
			if dst.Models[i].Name == m.Name {
				dst.Models[i].Tokens += m.Tokens
				dst.Models[i].In += m.In
				dst.Models[i].Out += m.Out
				dst.Models[i].CacheRead += m.CacheRead
				dst.Models[i].CacheWrite += m.CacheWrite
				found = true
				break
			}
		}
		if !found {
			dst.Models = append(dst.Models, m)
		}
	}
	sort.Slice(dst.Models, func(i, j int) bool { return dst.Models[i].Tokens > dst.Models[j].Tokens })
}

// ---- Codex ---------------------------------------------------------------

type codexTokenUsage struct {
	Input      int64 `json:"input_tokens"`
	Cached     int64 `json:"cached_input_tokens"`
	CacheWrite int64 `json:"cache_write_input_tokens"`
	Output     int64 `json:"output_tokens"`
	Reasoning  int64 `json:"reasoning_output_tokens"`
	Total      int64 `json:"total_tokens"`
}

type codexRolloutLine struct {
	Timestamp string `json:"timestamp"`
	Payload   struct {
		Type string `json:"type"`
		Info struct {
			Total codexTokenUsage `json:"total_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

type codexFileCache struct {
	ModTime int64
	Size    int64
	Days    map[string]ServiceUsage
}

var (
	codexCacheMu sync.Mutex
	codexCache   = map[string]codexFileCache{}
)

func cloneCodexDays(src map[string]ServiceUsage) map[string]ServiceUsage {
	out := make(map[string]ServiceUsage, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// parseCodexRollout scans one rollout file. Every token_count event carries a
// running cumulative total; the per-day value is the delta from the previous
// event, attributed to that event's local date. Reasoning tokens are already
// part of Output in Codex's schema, so they are not added again.
func parseCodexRollout(path string, info fs.FileInfo) map[string]ServiceUsage {
	codexCacheMu.Lock()
	cached, ok := codexCache[path]
	if ok && cached.ModTime == info.ModTime().UnixNano() && cached.Size == info.Size() {
		days := cloneCodexDays(cached.Days)
		codexCacheMu.Unlock()
		return days
	}
	codexCacheMu.Unlock()

	days := map[string]ServiceUsage{}
	f, err := os.Open(path)
	if err != nil {
		return days
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	var prev codexTokenUsage
	marker := []byte(`"type":"token_count"`)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, marker) {
			continue
		}
		var rec codexRolloutLine
		if err := json.Unmarshal(line, &rec); err != nil || rec.Payload.Type != "token_count" {
			continue
		}
		ts, err := time.Parse(time.RFC3339, rec.Timestamp)
		if err != nil {
			continue
		}
		day := ts.In(time.Local).Format("2006-01-02")
		cur := rec.Payload.Info.Total
		add := ServiceUsage{}
		if cur.Total >= prev.Total {
			add.In = (cur.Input - cur.Cached) - (prev.Input - prev.Cached)
			add.Out = cur.Output - prev.Output
			add.CacheRead = cur.Cached - prev.Cached
			add.CacheWrite = cur.CacheWrite - prev.CacheWrite
			if add.In < 0 {
				add.In = 0
			}
			if add.Out < 0 {
				add.Out = 0
			}
			if add.CacheRead < 0 {
				add.CacheRead = 0
			}
			if add.CacheWrite < 0 {
				add.CacheWrite = 0
			}
			if add.Total() > 0 {
				add.Models = []ModelUsage{{
					Name: "Codex", Tokens: add.Total(), In: add.In,
					Out: add.Out, CacheRead: add.CacheRead, CacheWrite: add.CacheWrite,
				}}
				v := days[day]
				mergeServiceUsage(&v, add)
				days[day] = v
			}
		}
		prev = cur
	}

	codexCacheMu.Lock()
	codexCache[path] = codexFileCache{ModTime: info.ModTime().UnixNano(), Size: info.Size(), Days: cloneCodexDays(days)}
	codexCacheMu.Unlock()
	return days
}

// loadCodexDaily aggregates recent rollout files. Old sessions are skipped by
// mtime; unchanged files are served from the in-memory cache on the next
// minute-by-minute refresh.
func loadCodexDaily() map[string]ServiceUsage {
	out := map[string]ServiceUsage{}
	cutoff := time.Now().AddDate(0, 0, -35)
	_ = filepath.WalkDir(codexSessionsRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().Before(cutoff) {
			return nil
		}
		for day, u := range parseCodexRollout(path, info) {
			v := out[day]
			mergeServiceUsage(&v, u)
			out[day] = v
		}
		return nil
	})
	return out
}

// ---- Antigravity ---------------------------------------------------------

type antiUsageCacheFile struct {
	Scopes struct {
		Local map[string]struct {
			Record struct {
				Subagent bool   `json:"subagent"`
				ParentID string `json:"parentId"`
				Days     map[string]struct {
					Input      int64 `json:"input"`
					Output     int64 `json:"output"`
					CacheRead  int64 `json:"cacheRead"`
					CacheWrite int64 `json:"cacheWrite"`
					Models     map[string]struct {
						Total int64 `json:"total"`
					} `json:"models"`
				} `json:"days"`
			} `json:"record"`
		} `json:"local"`
	} `json:"scopes"`
}

// antiCum is a running total of one conversation's token components.
type antiCum struct {
	In, Out, CacheRead, CacheWrite int64
}

func (c antiCum) total() int64 { return c.In + c.Out + c.CacheRead + c.CacheWrite }

// antiTelemetryFile is the live per-conversation snapshot kept by the
// Antigravity sidecar. Its counts are cumulative for the conversation, so the
// difference against the rollup cache is usage not yet folded into the cache.
type antiTelemetryFile struct {
	ConversationID string `json:"conversationId"`
	SavedAt        string `json:"savedAt"`
	Metrics        struct {
		LastActiveAt string `json:"lastActiveAt"`
		Model        string `json:"model"`
		Counts       struct {
			Input      int64 `json:"input"`
			Output     int64 `json:"output"`
			CacheRead  int64 `json:"cacheRead"`
			CacheWrite int64 `json:"cacheWrite"`
		} `json:"counts"`
	} `json:"metrics"`
}

// loadAntiDaily reads the rollup cache already maintained by the local
// Antigravity plugin. Subagent conversations are skipped because their tokens
// are already included in the parent conversation's totals. The sidecar's live
// telemetry snapshot is used to cover the gap when the cache lags behind (the
// plugin only refreshes it when it next analyses that conversation).
func loadAntiDaily() map[string]ServiceUsage {
	out := map[string]ServiceUsage{}
	b, err := os.ReadFile(antiUsageCache)
	if err != nil {
		return out
	}
	var cache antiUsageCacheFile
	if err := json.Unmarshal(b, &cache); err != nil {
		return out
	}
	cumByConv := map[string]map[string]antiCum{}
	latestDayByConv := map[string]string{}
	for id, entry := range cache.Scopes.Local {
		if entry.Record.Subagent || entry.Record.ParentID != "" {
			continue
		}
		days := make([]string, 0, len(entry.Record.Days))
		for day := range entry.Record.Days {
			days = append(days, day)
		}
		sort.Strings(days)
		running := antiCum{}
		byDay := map[string]antiCum{}
		for _, day := range days {
			d := entry.Record.Days[day]
			running.In += d.Input
			running.Out += d.Output
			running.CacheRead += d.CacheRead
			running.CacheWrite += d.CacheWrite
			byDay[day] = running
			u := ServiceUsage{In: d.Input, Out: d.Output, CacheRead: d.CacheRead, CacheWrite: d.CacheWrite}
			for name, m := range d.Models {
				u.Models = append(u.Models, ModelUsage{Name: name, Tokens: m.Total})
			}
			v := out[day]
			mergeServiceUsage(&v, u)
			out[day] = v
		}
		cumByConv[id] = byDay
		if len(days) > 0 {
			latestDayByConv[id] = days[len(days)-1]
		}
	}
	applyAntiTelemetry(out, cumByConv, latestDayByConv)
	return out
}

type antiTelemetrySnapshot struct {
	day     string
	savedAt time.Time
	parts   antiCum
	model   string
}

// loadAntiTelemetrySnapshots keeps the newest live snapshot per conversation.
// A conversation can appear under more than one account directory.
func loadAntiTelemetrySnapshots() map[string]antiTelemetrySnapshot {
	latest := map[string]antiTelemetrySnapshot{}
	_ = filepath.WalkDir(antiTelemetryRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".json") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var f antiTelemetryFile
		if json.Unmarshal(b, &f) != nil || f.ConversationID == "" {
			return nil
		}
		saved, err := time.Parse(time.RFC3339Nano, f.SavedAt)
		if err != nil {
			return nil
		}
		active := f.Metrics.LastActiveAt
		if active == "" {
			active = f.SavedAt
		}
		at, err := time.Parse(time.RFC3339Nano, active)
		if err != nil {
			at = saved
		}
		parts := antiCum{
			In:         f.Metrics.Counts.Input,
			Out:        f.Metrics.Counts.Output,
			CacheRead:  f.Metrics.Counts.CacheRead,
			CacheWrite: f.Metrics.Counts.CacheWrite,
		}
		if parts.total() <= 0 {
			return nil
		}
		snap := antiTelemetrySnapshot{day: at.In(time.Local).Format("2006-01-02"), savedAt: saved, parts: parts, model: f.Metrics.Model}
		if prev, ok := latest[f.ConversationID]; !ok || snap.savedAt.After(prev.savedAt) {
			latest[f.ConversationID] = snap
		}
		return nil
	})
	return latest
}

// applyAntiTelemetry adds usage recorded after the rollup cache's last day.
// Only the part above the cache's cumulative total is added, so once the cache
// catches up the delta is 0 and nothing is double-counted.
func applyAntiTelemetry(out map[string]ServiceUsage, cumByConv map[string]map[string]antiCum, latestDayByConv map[string]string) {
	mergeAntiTelemetrySnapshots(out, loadAntiTelemetrySnapshots(), cumByConv, latestDayByConv)
}

func mergeAntiTelemetrySnapshots(out map[string]ServiceUsage, latest map[string]antiTelemetrySnapshot, cumByConv map[string]map[string]antiCum, latestDayByConv map[string]string) {
	for id, snap := range latest {
		if cutoff, ok := latestDayByConv[id]; ok && snap.day < cutoff {
			continue
		}
		cached := antiCum{}
		for day, c := range cumByConv[id] {
			if day <= snap.day && c.total() > cached.total() {
				cached = c
			}
		}
		delta := antiCum{}
		if v := snap.parts.In - cached.In; v > 0 {
			delta.In = v
		}
		if v := snap.parts.Out - cached.Out; v > 0 {
			delta.Out = v
		}
		if v := snap.parts.CacheRead - cached.CacheRead; v > 0 {
			delta.CacheRead = v
		}
		if v := snap.parts.CacheWrite - cached.CacheWrite; v > 0 {
			delta.CacheWrite = v
		}
		if delta.total() <= 0 {
			continue
		}
		u := ServiceUsage{In: delta.In, Out: delta.Out, CacheRead: delta.CacheRead, CacheWrite: delta.CacheWrite}
		if snap.model != "" {
			u.Models = []ModelUsage{{Name: snap.model, Tokens: delta.total()}}
		}
		v := out[snap.day]
		mergeServiceUsage(&v, u)
		out[snap.day] = v
	}
}
