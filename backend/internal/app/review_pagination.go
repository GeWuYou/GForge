// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

const (
	defaultPageSize = 25
	maxPageSize     = 200
)

// ListQueryOptions configures additive search, kind/preset filtering, sorting, pagination, and cache refresh.
type ListQueryOptions struct {
	Query    string
	Kind     string
	Preset   string // all | changed | unreviewed | revise | failed | staged
	Sort     string // name | status | gate | updated | kind | domain
	Order    string // asc | desc
	Page     int
	PageSize int
	Refresh  bool
}

// PageMeta describes pagination bounds, pre-filter preset counts, and pre-kind kind counts for list responses.
type PageMeta struct {
	Total        int            `json:"total"`
	Page         int            `json:"page"`
	PageSize     int            `json:"pageSize"`
	TotalPages   int            `json:"totalPages"`
	PresetCounts map[string]int `json:"presetCounts,omitempty"`
	KindCounts   map[string]int `json:"kindCounts,omitempty"`
}

// ReviewListPage wraps paginated workspace review items and response metadata.
type ReviewListPage struct {
	Reviews []ReviewItem `json:"reviews"`
	PageMeta
}

// ObservedListOptions configures filtering, sorting, and pagination for observed workspace assets.
type ObservedListOptions struct {
	Domain         string
	ReviewStoreURI string
	ListQueryOptions
}

// ObservedCatalogPage wraps paginated observed assets, warnings, and response metadata.
type ObservedCatalogPage struct {
	Assets   []ObservedAssetView `json:"assets"`
	Warnings []string            `json:"warnings,omitempty"`
	PageMeta
}

type observedViewEntry struct {
	view      ObservedAssetView
	updatedAt string
}

func validateListQueryOptions(q ListQueryOptions) error {
	switch strings.TrimSpace(q.Preset) {
	case "", "all", "changed", "unreviewed", "revise", "failed", "staged":
	default:
		return domain.InvalidInputError("unsupported list preset: "+strings.TrimSpace(q.Preset), nil)
	}
	switch strings.TrimSpace(q.Sort) {
	case "", "name", "status", "gate", "updated", "kind", "domain":
	default:
		return domain.InvalidInputError("unsupported list sort field: "+strings.TrimSpace(q.Sort), nil)
	}
	switch strings.TrimSpace(q.Order) {
	case "", "asc", "desc":
	default:
		return domain.InvalidInputError("unsupported list sort order: "+strings.TrimSpace(q.Order), nil)
	}
	return nil
}

// applyReviewListQuery filters, sorts, and paginates domain-scoped review items.
// PresetCounts cover the domain-filtered set before status/changed/failed/preset/search/kind filters.
// KindCounts cover items matching domain/status/changed/failed/preset/search filters before opts.Kind is applied.
func applyReviewListQuery(items []ReviewItem, opts ReviewListOptions) ReviewListPage {
	counts := computeReviewPresetCounts(items)
	stFilter := strings.TrimSpace(opts.Status)
	preset := strings.TrimSpace(opts.Preset)
	kindFilter := strings.TrimSpace(opts.Kind)
	needle := strings.ToLower(strings.TrimSpace(opts.Query))

	kindCounts := make(map[string]int)
	filtered := make([]ReviewItem, 0, len(items))
	for _, it := range items {
		if stFilter != "" && it.Status != stFilter {
			continue
		}
		if opts.ChangedOnly && !isGitChanged(it.GitStatus) {
			continue
		}
		if opts.FailedOnly && !isReviewFailed(it.AuditPassed, it.FailCount) {
			continue
		}
		if !matchesReviewPreset(it, preset) {
			continue
		}
		if needle != "" && !matchesSearchNeedle(needle, it.Name, it.RelPath, it.Kind, it.TargetID, it.Notes) {
			continue
		}
		if k := strings.ToLower(strings.TrimSpace(it.Kind)); k != "" {
			kindCounts[k]++
		}
		if kindFilter != "" && !strings.EqualFold(strings.TrimSpace(it.Kind), kindFilter) {
			continue
		}
		filtered = append(filtered, it)
	}

	sortReviewItems(filtered, strings.TrimSpace(opts.Sort), strings.TrimSpace(opts.Order))
	paged, meta := paginateSlice(filtered, opts.Page, opts.PageSize, counts, kindCounts)
	return ReviewListPage{
		Reviews:  paged,
		PageMeta: meta,
	}
}

// applyObservedListQuery filters, sorts, and paginates domain-scoped observed assets.
// PresetCounts cover the domain-filtered set before preset/search/kind filters.
// KindCounts cover items matching domain/preset/search filters before opts.Kind is applied.
func applyObservedListQuery(entries []observedViewEntry, warnings []string, opts ObservedListOptions) ObservedCatalogPage {
	counts := computeObservedPresetCounts(entries)
	preset := strings.TrimSpace(opts.Preset)
	kindFilter := strings.TrimSpace(opts.Kind)
	needle := strings.ToLower(strings.TrimSpace(opts.Query))

	kindCounts := make(map[string]int)
	filtered := make([]observedViewEntry, 0, len(entries))
	for _, e := range entries {
		if !matchesObservedPreset(e.view, preset) {
			continue
		}
		if needle != "" && !matchesSearchNeedle(needle, e.view.Name, e.view.RelPath, e.view.Kind, e.view.CanonicalID, e.view.ReviewNotes) {
			continue
		}
		if k := strings.ToLower(strings.TrimSpace(e.view.Kind)); k != "" {
			kindCounts[k]++
		}
		if kindFilter != "" && !strings.EqualFold(strings.TrimSpace(e.view.Kind), kindFilter) {
			continue
		}
		filtered = append(filtered, e)
	}

	sortObservedEntries(filtered, strings.TrimSpace(opts.Sort), strings.TrimSpace(opts.Order))
	pagedEntries, meta := paginateSlice(filtered, opts.Page, opts.PageSize, counts, kindCounts)
	assets := make([]ObservedAssetView, len(pagedEntries))
	for i, e := range pagedEntries {
		assets[i] = e.view
	}
	return ObservedCatalogPage{
		Assets:   assets,
		Warnings: warnings,
		PageMeta: meta,
	}
}

func computeReviewPresetCounts(items []ReviewItem) map[string]int {
	counts := map[string]int{
		"all":        len(items),
		"changed":    0,
		"unreviewed": 0,
		"revise":     0,
		"failed":     0,
		"staged":     0,
	}
	for _, it := range items {
		if isGitChanged(it.GitStatus) {
			counts["changed"]++
		}
		if isUnreviewedStatus(it.Status) {
			counts["unreviewed"]++
		}
		if it.Status == palette.FeedbackRevise {
			counts["revise"]++
		}
		if isReviewFailed(it.AuditPassed, it.FailCount) {
			counts["failed"]++
		}
		if isStagedReviewItem(it) {
			counts["staged"]++
		}
	}
	return counts
}

func computeObservedPresetCounts(entries []observedViewEntry) map[string]int {
	counts := map[string]int{
		"all":        len(entries),
		"changed":    0,
		"unreviewed": 0,
		"revise":     0,
		"failed":     0,
		"staged":     0,
	}
	for _, e := range entries {
		a := e.view
		if isGitChanged(a.GitStatus) {
			counts["changed"]++
		}
		if isUnreviewedStatus(a.ReviewStatus) {
			counts["unreviewed"]++
		}
		if a.ReviewStatus == palette.FeedbackRevise {
			counts["revise"]++
		}
		if isObservedFailed(a) {
			counts["failed"]++
		}
		if a.Kind == "staged" {
			counts["staged"]++
		}
	}
	return counts
}

func matchesReviewPreset(it ReviewItem, preset string) bool {
	switch preset {
	case "", "all":
		return true
	case "changed":
		return isGitChanged(it.GitStatus)
	case "unreviewed":
		return isUnreviewedStatus(it.Status)
	case "revise":
		return it.Status == palette.FeedbackRevise
	case "failed":
		return isReviewFailed(it.AuditPassed, it.FailCount)
	case "staged":
		return isStagedReviewItem(it)
	default:
		return true
	}
}

func matchesObservedPreset(a ObservedAssetView, preset string) bool {
	switch preset {
	case "", "all":
		return true
	case "changed":
		return isGitChanged(a.GitStatus)
	case "unreviewed":
		return isUnreviewedStatus(a.ReviewStatus)
	case "revise":
		return a.ReviewStatus == palette.FeedbackRevise
	case "failed":
		return isObservedFailed(a)
	case "staged":
		return a.Kind == "staged"
	default:
		return true
	}
}

func isGitChanged(gitStatus string) bool {
	return gitStatus != "" && gitStatus != "clean"
}

func isUnreviewedStatus(status string) bool {
	return status == "" || status == palette.FeedbackPending
}

func isReviewFailed(auditPassed bool, failCount int) bool {
	return !auditPassed || failCount > 0
}

func isObservedFailed(a ObservedAssetView) bool {
	return (a.AuditPassed != nil && !*a.AuditPassed) || a.FailCount > 0
}

func isStagedReviewItem(it ReviewItem) bool {
	return it.Kind == "staged" || strings.HasPrefix(it.Origin, "staged:") || strings.HasPrefix(it.TargetID, "staged:")
}

func matchesSearchNeedle(needle string, fields ...string) bool {
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

func reviewStatusRank(status string) int {
	switch status {
	case palette.FeedbackRevise:
		return 0
	case "", palette.FeedbackPending:
		return 1
	case palette.FeedbackDropped:
		return 2
	case palette.FeedbackApproved:
		return 3
	default:
		return 1
	}
}

func resolveSortDescending(sortBy, order string) bool {
	if order == "asc" {
		return false
	}
	if order == "desc" {
		return true
	}
	return sortBy == "gate" || sortBy == "updated"
}

func sortReviewItems(items []ReviewItem, sortBy, order string) {
	desc := resolveSortDescending(sortBy, order)
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		cmp := compareReviewItems(a, b, sortBy)
		if cmp == 0 {
			if a.Domain != b.Domain {
				return a.Domain < b.Domain
			}
			return a.TargetID < b.TargetID
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func compareReviewItems(a, b ReviewItem, sortBy string) int {
	switch sortBy {
	case "name":
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "status":
		if ra, rb := reviewStatusRank(a.Status), reviewStatusRank(b.Status); ra != rb {
			return ra - rb
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "gate":
		if a.FailCount != b.FailCount {
			return a.FailCount - b.FailCount
		}
		fa, fb := boolInt(!a.AuditPassed), boolInt(!b.AuditPassed)
		if fa != fb {
			return fa - fb
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "updated":
		return strings.Compare(a.UpdatedAt, b.UpdatedAt)
	case "kind":
		return comparePrimaryThenNameID(a.Kind, b.Kind, a.Name, b.Name, a.TargetID, b.TargetID)
	case "domain":
		return comparePrimaryThenNameID(a.Domain, b.Domain, a.Name, b.Name, a.TargetID, b.TargetID)
	default:
		if a.Domain != b.Domain {
			return strings.Compare(a.Domain, b.Domain)
		}
		return strings.Compare(a.TargetID, b.TargetID)
	}
}

func sortObservedEntries(entries []observedViewEntry, sortBy, order string) {
	desc := resolveSortDescending(sortBy, order)
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		cmp := compareObservedEntries(a, b, sortBy)
		if cmp == 0 {
			if a.view.Domain != b.view.Domain {
				return a.view.Domain < b.view.Domain
			}
			return a.view.CanonicalID < b.view.CanonicalID
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func compareObservedEntries(a, b observedViewEntry, sortBy string) int {
	switch sortBy {
	case "name":
		return strings.Compare(strings.ToLower(a.view.Name), strings.ToLower(b.view.Name))
	case "status":
		if ra, rb := reviewStatusRank(a.view.ReviewStatus), reviewStatusRank(b.view.ReviewStatus); ra != rb {
			return ra - rb
		}
		return strings.Compare(strings.ToLower(a.view.Name), strings.ToLower(b.view.Name))
	case "gate":
		if a.view.FailCount != b.view.FailCount {
			return a.view.FailCount - b.view.FailCount
		}
		fa, fb := boolInt(isObservedFailed(a.view)), boolInt(isObservedFailed(b.view))
		if fa != fb {
			return fa - fb
		}
		return strings.Compare(strings.ToLower(a.view.Name), strings.ToLower(b.view.Name))
	case "updated":
		return strings.Compare(a.updatedAt, b.updatedAt)
	case "kind":
		return comparePrimaryThenNameID(a.view.Kind, b.view.Kind, a.view.Name, b.view.Name, a.view.CanonicalID, b.view.CanonicalID)
	case "domain":
		return comparePrimaryThenNameID(a.view.Domain, b.view.Domain, a.view.Name, b.view.Name, a.view.CanonicalID, b.view.CanonicalID)
	default:
		if a.view.Domain != b.view.Domain {
			return strings.Compare(a.view.Domain, b.view.Domain)
		}
		return strings.Compare(a.view.CanonicalID, b.view.CanonicalID)
	}
}

func comparePrimaryThenNameID(pa, pb, nameA, nameB, idA, idB string) int {
	if c := strings.Compare(strings.ToLower(pa), strings.ToLower(pb)); c != 0 {
		return c
	}
	if c := strings.Compare(strings.ToLower(nameA), strings.ToLower(nameB)); c != 0 {
		return c
	}
	return strings.Compare(idA, idB)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func paginateSlice[T any](items []T, page, pageSize int, counts, kindCounts map[string]int) ([]T, PageMeta) {
	if len(kindCounts) == 0 {
		kindCounts = nil
	}
	total := len(items)
	if page <= 0 && pageSize <= 0 {
		out := items
		if out == nil {
			out = []T{}
		}
		return out, PageMeta{Total: total, Page: 1, PageSize: total, TotalPages: 1, PresetCounts: counts, KindCounts: kindCounts}
	}

	ps := pageSize
	if ps <= 0 {
		ps = defaultPageSize
	}
	if ps > maxPageSize {
		ps = maxPageSize
	}
	totalPages := 1
	if total > 0 {
		totalPages = (total + ps - 1) / ps
	}
	p := min(max(page, 1), totalPages)
	meta := PageMeta{Total: total, Page: p, PageSize: ps, TotalPages: totalPages, PresetCounts: counts, KindCounts: kindCounts}
	start := (p - 1) * ps
	if start >= total {
		return []T{}, meta
	}
	return items[start:min(start+ps, total)], meta
}
