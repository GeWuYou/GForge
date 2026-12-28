// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/workspace"
)

const (
	defaultObserveCacheTTL    = 15 * time.Second
	defaultObserveScanTimeout = 30 * time.Second
)

type cachedObserveEntry struct {
	catalog  workspace.ObservedCatalog
	cachedAt time.Time
}

type observeFlight struct {
	done    chan struct{}
	catalog workspace.ObservedCatalog
	err     error
}

type observeCatalogCache struct {
	mu        sync.Mutex
	ttl       time.Duration
	scanFn    func(ctx context.Context, wsPath string) (workspace.ObservedCatalog, error)
	entries   map[string]cachedObserveEntry
	inflight  map[string]*observeFlight
	gen       map[string]uint64
	globalGen uint64
}

func newObserveCatalogCache(
	ttl time.Duration,
	scanFn func(ctx context.Context, wsPath string) (workspace.ObservedCatalog, error),
) *observeCatalogCache {
	if ttl <= 0 {
		ttl = defaultObserveCacheTTL
	}
	if scanFn == nil {
		scanFn = func(ctx context.Context, wsPath string) (workspace.ObservedCatalog, error) {
			return workspace.ObserveWorkspace(ctx, wsPath, "")
		}
	}
	return &observeCatalogCache{
		ttl:      ttl,
		scanFn:   scanFn,
		entries:  make(map[string]cachedObserveEntry),
		inflight: make(map[string]*observeFlight),
		gen:      make(map[string]uint64),
	}
}

func normalizeObserveCacheKey(wsPath string) string {
	trimmed := strings.TrimSpace(wsPath)
	if trimmed == "" {
		return ""
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(trimmed)
}

func (c *observeCatalogCache) Get(ctx context.Context, wsPath, domainFilter string, forceRefresh bool) (workspace.ObservedCatalog, error) {
	key := normalizeObserveCacheKey(wsPath)

	c.mu.Lock()
	if forceRefresh {
		c.gen[key]++
		delete(c.entries, key)
		delete(c.inflight, key)
	} else {
		if entry, ok := c.entries[key]; ok && time.Since(entry.cachedAt) < c.ttl {
			c.mu.Unlock()
			return filterObservedCatalog(entry.catalog, domainFilter), nil
		}
		if flight, ok := c.inflight[key]; ok {
			c.mu.Unlock()
			return waitObserveFlight(ctx, flight, domainFilter)
		}
	}

	startGen := c.gen[key]
	startGlobalGen := c.globalGen
	scanFn := c.scanFn
	flight := &observeFlight{done: make(chan struct{})}
	c.inflight[key] = flight
	c.mu.Unlock()

	go func() {
		scanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultObserveScanTimeout)
		defer cancel()

		cat, err := scanFn(scanCtx, key)

		c.mu.Lock()
		flight.catalog = cat
		flight.err = err
		if err == nil && c.globalGen == startGlobalGen && c.gen[key] == startGen {
			c.entries[key] = cachedObserveEntry{
				catalog:  cat,
				cachedAt: time.Now(),
			}
		}
		if c.inflight[key] == flight {
			delete(c.inflight, key)
		}
		c.mu.Unlock()
		close(flight.done)
	}()

	return waitObserveFlight(ctx, flight, domainFilter)
}

func waitObserveFlight(ctx context.Context, flight *observeFlight, domainFilter string) (workspace.ObservedCatalog, error) {
	select {
	case <-flight.done:
		if flight.err != nil {
			return workspace.ObservedCatalog{}, flight.err
		}
		return filterObservedCatalog(flight.catalog, domainFilter), nil
	case <-ctx.Done():
		return workspace.ObservedCatalog{}, ctx.Err()
	}
}

func filterObservedCatalog(cat workspace.ObservedCatalog, domainFilter string) workspace.ObservedCatalog {
	dom := strings.TrimSpace(domainFilter)
	var assets []workspace.ObservedAsset
	if dom == "" {
		assets = make([]workspace.ObservedAsset, len(cat.Assets))
		copy(assets, cat.Assets)
	} else {
		assets = make([]workspace.ObservedAsset, 0, len(cat.Assets))
		for _, a := range cat.Assets {
			if a.Domain == dom {
				assets = append(assets, a)
			}
		}
	}
	var warnings []string
	if len(cat.Warnings) > 0 {
		warnings = make([]string, len(cat.Warnings))
		copy(warnings, cat.Warnings)
	}
	return workspace.ObservedCatalog{
		Assets:   assets,
		Warnings: warnings,
	}
}

func (c *observeCatalogCache) Invalidate(wsPath string) {
	key := normalizeObserveCacheKey(wsPath)
	c.mu.Lock()
	c.gen[key]++
	delete(c.entries, key)
	delete(c.inflight, key)
	c.mu.Unlock()
}

func (c *observeCatalogCache) InvalidateAll() {
	c.mu.Lock()
	c.globalGen++
	clear(c.entries)
	clear(c.inflight)
	c.mu.Unlock()
}

func (c *observeCatalogCache) setScanFunc(fn func(ctx context.Context, wsPath string) (workspace.ObservedCatalog, error)) {
	c.mu.Lock()
	c.scanFn = fn
	c.globalGen++
	clear(c.entries)
	clear(c.inflight)
	c.mu.Unlock()
}

// InvalidateObserveCache evicts any cached observed catalog for wsPath.
func (a *App) InvalidateObserveCache(wsPath string) {
	if a.observeCache == nil {
		return
	}
	a.observeCache.Invalidate(wsPath)
}

func (a *App) observeWorkspaceCached(ctx context.Context, wsPath, domainFilter string, forceRefresh bool) (workspace.ObservedCatalog, error) {
	if a.observeCache == nil {
		return workspace.ObserveWorkspace(ctx, wsPath, domainFilter)
	}
	return a.observeCache.Get(ctx, wsPath, domainFilter, forceRefresh)
}
