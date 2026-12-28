// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"image"
	"sync"
	"sync/atomic"
)

const maxObserveStatCacheEntries = 4096

type statCacheKey struct {
	absPath     string
	size        int64
	modUnixNano int64
}

type statCacheEntry struct {
	sha256      string
	width       int
	height      int
	hasDims     bool
	dimsChecked bool
	wavMetrics  map[string]any
	wavChecked  bool
}

type statInspectOpts struct {
	wantDims bool
	wantWAV  bool
}

type statInspectResult struct {
	size       int64
	sha256     string
	width      int
	height     int
	hasDims    bool
	wavMetrics map[string]any
}

type observeStatCacheStore struct {
	mu      sync.RWMutex
	entries map[statCacheKey]statCacheEntry
	hits    atomic.Int64
	misses  atomic.Int64
}

var defaultObserveStatCache = newObserveStatCacheStore()

func newObserveStatCacheStore() *observeStatCacheStore {
	return &observeStatCacheStore{
		entries: make(map[statCacheKey]statCacheEntry),
	}
}

// ResetObserveStatCache clears the process-wide observe file stat cache and resets hit/miss counters.
func ResetObserveStatCache() {
	defaultObserveStatCache.reset()
}

// ObserveStatCacheStats returns cumulative (hits, misses) for the observe file stat cache.
func ObserveStatCacheStats() (hits, misses int64) {
	return defaultObserveStatCache.hits.Load(), defaultObserveStatCache.misses.Load()
}

func (c *observeStatCacheStore) reset() {
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
	c.hits.Store(0)
	c.misses.Store(0)
}

func (c *observeStatCacheStore) lookup(key statCacheKey, opts statInspectOpts) (statCacheEntry, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return statCacheEntry{}, false
	}
	if opts.wantDims && !entry.dimsChecked {
		return statCacheEntry{}, false
	}
	if opts.wantWAV && !entry.wavChecked {
		return statCacheEntry{}, false
	}
	return entry, true
}

func (c *observeStatCacheStore) store(key statCacheKey, update statCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.entries[key]; ok {
		if !update.dimsChecked && existing.dimsChecked {
			update.dimsChecked = true
			update.hasDims = existing.hasDims
			update.width = existing.width
			update.height = existing.height
		}
		if !update.wavChecked && existing.wavChecked {
			update.wavChecked = true
			update.wavMetrics = existing.wavMetrics
		}
	} else if len(c.entries) >= maxObserveStatCacheEntries {
		clear(c.entries)
	}
	c.entries[key] = update
}

func inspectObservedFile(wfs FS, rel string, opts statInspectOpts) (statInspectResult, error) {
	info, err := wfs.Stat(rel)
	if err != nil {
		return statInspectResult{}, err
	}
	absPath, err := wfs.Resolve(rel)
	if err != nil {
		return statInspectResult{}, err
	}
	key := statCacheKey{
		absPath:     absPath,
		size:        info.Size(),
		modUnixNano: info.ModTime().UnixNano(),
	}
	if entry, ok := defaultObserveStatCache.lookup(key, opts); ok {
		defaultObserveStatCache.hits.Add(1)
		return statInspectResult{
			size:       info.Size(),
			sha256:     entry.sha256,
			width:      entry.width,
			height:     entry.height,
			hasDims:    entry.hasDims,
			wavMetrics: cloneMetricsMap(entry.wavMetrics),
		}, nil
	}

	defaultObserveStatCache.misses.Add(1)
	raw, err := wfs.ReadFile(rel)
	if err != nil {
		return statInspectResult{}, err
	}
	entry := statCacheEntry{
		sha256: hashBytesHex(raw),
	}
	if opts.wantDims {
		entry.dimsChecked = true
		if imgCfg, _, decErr := image.DecodeConfig(bytes.NewReader(raw)); decErr == nil {
			entry.hasDims = true
			entry.width = imgCfg.Width
			entry.height = imgCfg.Height
		}
	}
	if opts.wantWAV {
		entry.wavChecked = true
		if m, ok := analyzeWAVMetrics(raw); ok {
			entry.wavMetrics = cloneMetricsMap(m)
		}
	}
	if int64(len(raw)) == info.Size() {
		defaultObserveStatCache.store(key, entry)
	}
	return statInspectResult{
		size:       int64(len(raw)),
		sha256:     entry.sha256,
		width:      entry.width,
		height:     entry.height,
		hasDims:    entry.hasDims,
		wavMetrics: cloneMetricsMap(entry.wavMetrics),
	}, nil
}

func cloneMetricsMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = cloneMetricValue(v)
	}
	return out
}

func cloneMetricValue(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		return cloneMetricsMap(typed)
	case []float64:
		cp := make([]float64, len(typed))
		copy(cp, typed)
		return cp
	case []string:
		cp := make([]string, len(typed))
		copy(cp, typed)
		return cp
	case []any:
		cp := make([]any, len(typed))
		for i, elem := range typed {
			cp[i] = cloneMetricValue(elem)
		}
		return cp
	default:
		return v
	}
}
