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

// loadAntiDaily reads the rollup cache already maintained by the local
// Antigravity plugin. Subagent conversations are skipped because their tokens
// are already included in the parent conversation's totals.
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
	for _, entry := range cache.Scopes.Local {
		if entry.Record.Subagent || entry.Record.ParentID != "" {
			continue
		}
		for day, d := range entry.Record.Days {
			u := ServiceUsage{In: d.Input, Out: d.Output, CacheRead: d.CacheRead, CacheWrite: d.CacheWrite}
			for name, m := range d.Models {
				u.Models = append(u.Models, ModelUsage{Name: name, Tokens: m.Total})
			}
			v := out[day]
			mergeServiceUsage(&v, u)
			out[day] = v
		}
	}
	return out
}
