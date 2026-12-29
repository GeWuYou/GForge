// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"io"
	"sync"
	"sync/atomic"
)

// MaxObserveStatCacheEntries caps the process-wide observe file stat LRU cache.
const MaxObserveStatCacheEntries = 16384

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

type lruStatItem struct {
	key   statCacheKey
	entry statCacheEntry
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
	mu      sync.Mutex
	maxSize int
	order   *list.List
	entries map[statCacheKey]*list.Element
	hits    atomic.Int64
	misses  atomic.Int64
}

var (
	defaultObserveStatCache = newObserveStatCacheStore(MaxObserveStatCacheEntries)
	hashBufPool             = sync.Pool{
		New: func() any {
			buf := make([]byte, 32*1024)
			return &buf
		},
	}
)

func newObserveStatCacheStore(maxSize int) *observeStatCacheStore {
	if maxSize <= 0 {
		maxSize = MaxObserveStatCacheEntries
	}
	return &observeStatCacheStore{
		maxSize: maxSize,
		order:   list.New(),
		entries: make(map[statCacheKey]*list.Element),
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

// ObserveStatCacheLen returns the current number of entries stored in the bounded LRU stat cache.
func ObserveStatCacheLen() int {
	defaultObserveStatCache.mu.Lock()
	defer defaultObserveStatCache.mu.Unlock()
	return len(defaultObserveStatCache.entries)
}

func (c *observeStatCacheStore) reset() {
	c.mu.Lock()
	c.order.Init()
	clear(c.entries)
	c.mu.Unlock()
	c.hits.Store(0)
	c.misses.Store(0)
}

func (c *observeStatCacheStore) lookup(key statCacheKey, opts statInspectOpts) (statCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.entries[key]
	if !ok {
		return statCacheEntry{}, false
	}
	item, _ := elem.Value.(*lruStatItem)
	if item == nil {
		return statCacheEntry{}, false
	}
	if opts.wantDims && !item.entry.dimsChecked {
		return statCacheEntry{}, false
	}
	if opts.wantWAV && !item.entry.wavChecked {
		return statCacheEntry{}, false
	}
	c.order.MoveToFront(elem)
	return item.entry, true
}

func (c *observeStatCacheStore) store(key statCacheKey, update statCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.entries[key]; ok {
		if item, ok := elem.Value.(*lruStatItem); ok && item != nil {
			item.entry = mergeStatCacheEntry(item.entry, update)
			c.order.MoveToFront(elem)
			return
		}
	}
	elem := c.order.PushFront(&lruStatItem{key: key, entry: update})
	c.entries[key] = elem
	c.evictOverflowLocked()
}

func mergeStatCacheEntry(existing, update statCacheEntry) statCacheEntry {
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
	return update
}

func (c *observeStatCacheStore) evictOverflowLocked() {
	for len(c.entries) > c.maxSize {
		oldest := c.order.Back()
		if oldest == nil {
			return
		}
		c.order.Remove(oldest)
		if oldItem, ok := oldest.Value.(*lruStatItem); ok {
			delete(c.entries, oldItem.key)
		}
	}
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
	f, err := wfs.Open(rel)
	if err != nil {
		return statInspectResult{}, err
	}
	defer func() { _ = f.Close() }()

	shaHex, byteSize, err := streamSHA256(f)
	if err != nil {
		return statInspectResult{}, err
	}
	entry := statCacheEntry{sha256: shaHex}

	if opts.wantDims {
		entry.dimsChecked = true
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr == nil {
			if imgCfg, _, decErr := image.DecodeConfig(f); decErr == nil {
				entry.hasDims = true
				entry.width = imgCfg.Width
				entry.height = imgCfg.Height
			}
		}
	}
	if opts.wantWAV {
		entry.wavChecked = true
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr == nil {
			if m, ok := analyzeWAVMetricsReader(f); ok {
				entry.wavMetrics = cloneMetricsMap(m)
			}
		}
	}
	if byteSize == info.Size() {
		defaultObserveStatCache.store(key, entry)
	}
	return statInspectResult{
		size:       byteSize,
		sha256:     entry.sha256,
		width:      entry.width,
		height:     entry.height,
		hasDims:    entry.hasDims,
		wavMetrics: cloneMetricsMap(entry.wavMetrics),
	}, nil
}

func streamSHA256(r io.Reader) (string, int64, error) {
	h := sha256.New()
	bufPtr, _ := hashBufPool.Get().(*[]byte)
	defer hashBufPool.Put(bufPtr)
	n, err := io.CopyBuffer(h, r, *bufPtr)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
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
