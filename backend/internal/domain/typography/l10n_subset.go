// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/GeWuYou/GForge/internal/domain"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// FontSubsetBucket reports the subset glyphs resolved from one font in a fallback chain.
type FontSubsetBucket struct {
	FontIndex  int      `json:"fontIndex"`
	FontLabel  string   `json:"fontLabel,omitempty"`
	GlyphCount int      `json:"glyphCount"`
	Runes      []string `json:"runes,omitempty"`
}

// SubsetPlan summarizes automatic font subsetting across target charsets, locales, and font chains.
type SubsetPlan struct {
	TypographyID     string             `json:"typographyId"`
	SubsetRunes      string             `json:"subsetRunes"`
	UnicodeRanges    []string           `json:"unicodeRanges"`
	CoveredByFont    []FontSubsetBucket `json:"coveredByFont"`
	MissingRunes     []string           `json:"missingRunes,omitempty"`
	TotalFontGlyphs  int                `json:"totalFontGlyphs"`
	SubsetGlyphCount int                `json:"subsetGlyphCount"`
	ReductionPct     float64            `json:"reductionPct"`
}

// ParseLocalizationTable parses an RFC 4180 CSV (`key,en,zh-CN,...`) or JSON
// (`{"en":{"k":"v"}}` or `{"locales":[...]}`) localization table into normalized LocaleStrings.
func ParseLocalizationTable(filename string, raw []byte) ([]LocaleStrings, error) {
	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(cleaned)
	if len(trimmed) == 0 {
		return nil, domain.InvalidInputError("localization table is empty", nil)
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	isJSON := ext == ".json" || (ext != ".csv" && (trimmed[0] == '{' || trimmed[0] == '['))
	var (
		locales []LocaleStrings
		err     error
	)
	if isJSON {
		locales, err = parseLocalizationJSON(trimmed)
	} else {
		locales, err = parseLocalizationCSV(trimmed)
	}
	if err != nil {
		return nil, err
	}
	for i := range locales {
		normalizeLocaleDefaults(&locales[i])
	}
	return locales, nil
}

func parseLocalizationCSV(raw []byte) ([]LocaleStrings, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("parse localization CSV header: %v", err), nil)
	}
	if len(header) < 2 {
		return nil, domain.InvalidInputError("localization CSV requires a key column and at least one locale column", nil)
	}

	localeCols := make([]int, 0, len(header)-1)
	locales := make([]LocaleStrings, 0, len(header)-1)
	seen := make(map[string]int, len(header)-1)
	for i := 1; i < len(header); i++ {
		code := strings.TrimSpace(header[i])
		if code == "" {
			continue
		}
		if _, dup := seen[code]; dup {
			return nil, domain.InvalidInputError(fmt.Sprintf("duplicate locale column %q in CSV", code), nil)
		}
		seen[code] = len(locales)
		localeCols = append(localeCols, i)
		locales = append(locales, LocaleStrings{
			Locale:  code,
			Strings: make(map[string]string),
		})
	}
	if len(locales) == 0 {
		return nil, domain.InvalidInputError("localization CSV header has no locale columns", nil)
	}

	for {
		rec, rErr := r.Read()
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("parse localization CSV row: %v", rErr), nil)
		}
		if len(rec) == 0 {
			continue
		}
		key := strings.TrimSpace(rec[0])
		if key == "" {
			continue
		}
		for idx, col := range localeCols {
			if col < len(rec) {
				locales[idx].Strings[key] = rec[col]
			}
		}
	}
	return locales, nil
}

func parseLocalizationJSON(raw []byte) ([]LocaleStrings, error) {
	if raw[0] == '[' {
		var list []LocaleStrings
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("parse localization JSON array: %v", err), nil)
		}
		return validateParsedLocales(list)
	}

	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawObj); err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("parse localization JSON: %v", err), nil)
	}
	if locRaw, ok := rawObj["locales"]; ok && len(rawObj) == 1 {
		var list []LocaleStrings
		if err := json.Unmarshal(locRaw, &list); err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("parse localization JSON locales: %v", err), nil)
		}
		return validateParsedLocales(list)
	}

	codes := make([]string, 0, len(rawObj))
	for k := range rawObj {
		codes = append(codes, k)
	}
	sort.Strings(codes)
	out := make([]LocaleStrings, 0, len(codes))
	for _, code := range codes {
		var strMap map[string]string
		if err := json.Unmarshal(rawObj[code], &strMap); err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("parse localization JSON locale %q: %v", code, err), nil)
		}
		if strMap == nil {
			strMap = make(map[string]string)
		}
		out = append(out, LocaleStrings{
			Locale:  strings.TrimSpace(code),
			Strings: strMap,
		})
	}
	return validateParsedLocales(out)
}

func validateParsedLocales(list []LocaleStrings) ([]LocaleStrings, error) {
	if len(list) == 0 {
		return nil, domain.InvalidInputError("localization table contains no locales", nil)
	}
	for i := range list {
		list[i].Locale = strings.TrimSpace(list[i].Locale)
		if list[i].Locale == "" {
			return nil, domain.InvalidInputError("localization entry has empty locale code", nil)
		}
		if list[i].Strings == nil {
			list[i].Strings = make(map[string]string)
		}
	}
	return list, nil
}

func normalizeLocaleDefaults(loc *LocaleStrings) {
	if loc.Strings == nil {
		loc.Strings = make(map[string]string)
	}
	if !loc.RTL && isRTLLocale(loc.Locale) {
		loc.RTL = true
	}
	if loc.ExpansionFactor <= 0 {
		loc.ExpansionFactor = resolveExpansionFactor(*loc)
	}
	if loc.LineHeightMult <= 0 {
		loc.LineHeightMult = resolveLineHeightMult(*loc)
	}
}

func isRTLLocale(locale string) bool {
	low := strings.ToLower(strings.TrimSpace(locale))
	for _, prefix := range []string{"ar", "he", "fa", "ur"} {
		if low == prefix || strings.HasPrefix(low, prefix+"-") || strings.HasPrefix(low, prefix+"_") {
			return true
		}
	}
	return false
}

// MergeLocaleStrings merges incoming locale tables into base without mutating inputs.
// When replace is true, incoming replaces the entire base locale slice.
// When replace is false, incoming keys overwrite or append per matching locale and new locales are appended.
func MergeLocaleStrings(base, incoming []LocaleStrings, replace bool) []LocaleStrings {
	if replace {
		return cloneLocales(incoming)
	}
	out := cloneLocales(base)
	indexByCode := make(map[string]int, len(out))
	for i, loc := range out {
		indexByCode[strings.ToLower(strings.TrimSpace(loc.Locale))] = i
	}
	for _, inc := range incoming {
		key := strings.ToLower(strings.TrimSpace(inc.Locale))
		if key == "" {
			continue
		}
		idx, exists := indexByCode[key]
		if !exists {
			copied := cloneLocale(inc)
			normalizeLocaleDefaults(&copied)
			indexByCode[key] = len(out)
			out = append(out, copied)
			continue
		}
		target := &out[idx]
		if inc.Label != "" {
			target.Label = inc.Label
		}
		if inc.RTL {
			target.RTL = true
		}
		if inc.ExpansionFactor > 0 {
			target.ExpansionFactor = inc.ExpansionFactor
		}
		if inc.LineHeightMult > 0 {
			target.LineHeightMult = inc.LineHeightMult
		}
		maps.Copy(target.Strings, inc.Strings)
		normalizeLocaleDefaults(target)
	}
	return out
}

func cloneLocales(src []LocaleStrings) []LocaleStrings {
	out := make([]LocaleStrings, len(src))
	for i, loc := range src {
		out[i] = cloneLocale(loc)
		normalizeLocaleDefaults(&out[i])
	}
	return out
}

func cloneLocale(src LocaleStrings) LocaleStrings {
	dst := src
	dst.Strings = make(map[string]string, len(src.Strings))
	maps.Copy(dst.Strings, src.Strings)
	return dst
}

// ComputeFontSubset determines the minimal deterministic glyph subset required by spec
// (targetCharsets + customGlyphs + spec locales + extraTables) and attributes coverage across fontChain.
func ComputeFontSubset(spec TypographySpec, extraTables []LocaleStrings, fontChain [][]byte) SubsetPlan {
	runeSet := make(map[rune]bool)
	for _, cs := range spec.TargetCharsets {
		for _, r := range CharsetRunes(cs, spec.CustomGlyphs) {
			runeSet[r] = true
		}
	}
	for _, r := range spec.CustomGlyphs {
		runeSet[r] = true
	}
	collectLocaleRunes(spec.Locales, runeSet)
	collectLocaleRunes(extraTables, runeSet)
	if len(runeSet) == 0 {
		for _, r := range sortedAvailableRunes(spec) {
			runeSet[r] = true
		}
	}

	subsetRunes := make([]rune, 0, len(runeSet))
	for r := range runeSet {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		subsetRunes = append(subsetRunes, r)
	}
	slices.Sort(subsetRunes)

	parsed, totalGlyphs := parseFontChain(fontChain)
	buckets, missing := attributeSubsetToFontChain(spec, subsetRunes, parsed)
	if totalGlyphs == 0 {
		totalGlyphs = max(len(dedupeRunes(spec.AvailableGlyphs)), len(subsetRunes))
	}

	reduction := 0.0
	if totalGlyphs > 0 && len(subsetRunes) <= totalGlyphs {
		reduction = round2(float64(totalGlyphs-len(subsetRunes)) * 100.0 / float64(totalGlyphs))
	}

	return SubsetPlan{
		TypographyID:     spec.ID,
		SubsetRunes:      string(subsetRunes),
		UnicodeRanges:    formatUnicodeRanges(subsetRunes),
		CoveredByFont:    buckets,
		MissingRunes:     missing,
		TotalFontGlyphs:  totalGlyphs,
		SubsetGlyphCount: len(subsetRunes),
		ReductionPct:     reduction,
	}
}

func parseFontChain(fontChain [][]byte) ([]*opentype.Font, int) {
	parsed := make([]*opentype.Font, len(fontChain))
	totalGlyphs := 0
	for i, raw := range fontChain {
		if len(raw) == 0 {
			continue
		}
		if f, err := opentype.Parse(raw); err == nil {
			parsed[i] = f
			totalGlyphs += f.NumGlyphs()
		}
	}
	return parsed, totalGlyphs
}

func fontLabelForIndex(spec TypographySpec, idx int) string {
	if idx == 0 {
		if p := strings.TrimSpace(spec.FontPath); p != "" {
			return filepath.ToSlash(p)
		}
		return "primary"
	}
	fbIdx := idx - 1
	if fbIdx >= 0 && fbIdx < len(spec.FallbackFontPaths) {
		return filepath.ToSlash(strings.TrimSpace(spec.FallbackFontPaths[fbIdx]))
	}
	return fmt.Sprintf("fallback-%d", idx)
}

func attributeSubsetToFontChain(spec TypographySpec, runes []rune, parsed []*opentype.Font) ([]FontSubsetBucket, []string) {
	hasAnyFont := false
	for _, f := range parsed {
		if f != nil {
			hasAnyFont = true
			break
		}
	}
	if !hasAnyFont {
		return attributeSubsetWithoutFonts(spec, runes)
	}

	buckets := make([]FontSubsetBucket, len(parsed))
	for i := range parsed {
		buckets[i] = FontSubsetBucket{
			FontIndex: i,
			FontLabel: fontLabelForIndex(spec, i),
		}
	}

	var idxBuf sfnt.Buffer
	var missing []string
	for _, r := range runes {
		matched := -1
		for i, f := range parsed {
			if f == nil {
				continue
			}
			if unicode.IsSpace(r) {
				matched = i
				break
			}
			if gi, err := f.GlyphIndex(&idxBuf, r); err == nil && gi != 0 {
				matched = i
				break
			}
		}
		if matched >= 0 {
			buckets[matched].GlyphCount++
			buckets[matched].Runes = append(buckets[matched].Runes, string(r))
		} else {
			missing = append(missing, string(r))
		}
	}
	return buckets, missing
}

func attributeSubsetWithoutFonts(spec TypographySpec, runes []rune) ([]FontSubsetBucket, []string) {
	avail := make(map[rune]bool)
	for _, r := range spec.AvailableGlyphs {
		avail[r] = true
	}
	checkAvail := len(avail) > 0
	bucket := FontSubsetBucket{FontIndex: 0, FontLabel: fontLabelForIndex(spec, 0)}
	var missing []string
	for _, r := range runes {
		if !checkAvail || unicode.IsSpace(r) || avail[r] {
			bucket.GlyphCount++
			bucket.Runes = append(bucket.Runes, string(r))
		} else {
			missing = append(missing, string(r))
		}
	}
	return []FontSubsetBucket{bucket}, missing
}

func formatUnicodeRanges(sortedRunes []rune) []string {
	if len(sortedRunes) == 0 {
		return []string{}
	}
	ranges := make([]string, 0, 8)
	start := sortedRunes[0]
	prev := sortedRunes[0]
	emit := func(a, b rune) {
		if a == b {
			ranges = append(ranges, fmt.Sprintf("U+%04X", a))
			return
		}
		ranges = append(ranges, fmt.Sprintf("U+%04X-%04X", a, b))
	}
	for _, r := range sortedRunes[1:] {
		if r == prev+1 {
			prev = r
			continue
		}
		emit(start, prev)
		start = r
		prev = r
	}
	emit(start, prev)
	return ranges
}
