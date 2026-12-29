// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

const (
	latinExtSample = "ÄÖÜäöüßÉÈÊËéèêëÁÀÂÃáàâãÑñÇçÓÒÔÕóòôõÚÙÛúùû¡¿"
	cjkCommonBase  = "开始继续设置保存返回确认取消退出音量画质语言关卡背包任务生命法力攻击防御暴击商店金币经验等级胜利失败暂停提示警告"
)

var placeholderRE = regexp.MustCompile(`\{\{[^{}]+\}\}|\{[A-Za-z0-9_.:-]+\}|%(?:\d+\$)?[+#0 -]*\d*(?:\.\d+)?[sdifuxXeEgGvq]`)

// CharsetRunes returns the deterministic deduplicated rune slice for a named charset bucket.
func CharsetRunes(name, customGlyphs string) []rune {
	var raw string
	switch strings.ToLower(strings.TrimSpace(name)) {
	case CharsetASCII:
		var sb strings.Builder
		for r := rune(32); r <= 126; r++ {
			sb.WriteRune(r)
		}
		raw = sb.String()
	case CharsetLatinExt:
		raw = latinExtSample
	case CharsetCJKCommon:
		raw = cjkCommonBase
	case CharsetCustom:
		raw = customGlyphs
	default:
		raw = customGlyphs
	}
	return dedupeRunes(raw)
}

// ExtractPlaceholders extracts sorted placeholder tokens ({var}, {{var}}, %s, %d, %1$s) from s.
func ExtractPlaceholders(s string) []string {
	matches := placeholderRE.FindAllString(s, -1)
	if len(matches) == 0 {
		return nil
	}
	sort.Strings(matches)
	return matches
}

// AuditTypography executes TYP001-TYP004 checks on spec using declared AvailableGlyphs.
func AuditTypography(spec TypographySpec) AuditReport {
	return AuditTypographyWithFont(spec, nil)
}

// AuditTypographyWithFont executes TYP001-TYP004 checks on spec. When fontBytes is non-empty,
// TYP001 verifies real font cmap glyph presence via GlyphIndex != 0 instead of trusting AvailableGlyphs.
func AuditTypographyWithFont(spec TypographySpec, fontBytes []byte) AuditReport {
	glyphAudit := auditGlyphCoverage(spec, fontBytes)
	locAudit := auditLocaleStrings(spec)
	findings := buildTypographyFindings(
		glyphAudit.coveragePct, glyphAudit.requiredCount, glyphAudit.coveredCount,
		locAudit.overflowCount, locAudit.missingKeys, locAudit.mismatches,
	)

	passCount, failCount := 0, 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}

	return AuditReport{
		TypographyID:          spec.ID,
		Passed:                failCount == 0,
		GlyphCoveragePct:      glyphAudit.coveragePct,
		RequiredGlyphCount:    glyphAudit.requiredCount,
		CoveredGlyphCount:     glyphAudit.coveredCount,
		MissingGlyphs:         glyphAudit.missingAll,
		CharsetBreakdown:      glyphAudit.breakdown,
		MissingKeys:           locAudit.missingKeys,
		PlaceholderMismatches: locAudit.mismatches,
		Overflows:             locAudit.overflows,
		OverflowCount:         locAudit.overflowCount,
		PassCount:             passCount,
		FailCount:             failCount,
		Findings:              findings,
	}
}

type glyphCoverageResult struct {
	coveragePct   float64
	requiredCount int
	coveredCount  int
	missingAll    []string
	breakdown     []CharsetCoverage
}

func auditGlyphCoverage(spec TypographySpec, fontBytes []byte) glyphCoverageResult {
	var parsed *opentype.Font
	var idxBuf sfnt.Buffer
	if len(fontBytes) > 0 {
		if f, err := opentype.Parse(fontBytes); err == nil {
			parsed = f
		}
	}
	availSet := make(map[rune]bool)
	if parsed == nil {
		for _, r := range spec.AvailableGlyphs {
			availSet[r] = true
		}
	}
	hasRune := func(r rune) bool {
		if parsed != nil {
			if unicode.IsSpace(r) {
				return true
			}
			gi, err := parsed.GlyphIndex(&idxBuf, r)
			return err == nil && gi != 0
		}
		return availSet[r]
	}

	charsets := spec.TargetCharsets
	if len(charsets) == 0 {
		charsets = []string{CharsetASCII}
	}

	reqTotalMap := make(map[rune]bool)
	breakdown := make([]CharsetCoverage, 0, len(charsets))
	for _, cs := range charsets {
		runes := CharsetRunes(cs, spec.CustomGlyphs)
		covered, missing := countRuneCoverage(runes, hasRune, reqTotalMap, 32)
		pct := 100.0
		if len(runes) > 0 {
			pct = round2(float64(covered) * 100.0 / float64(len(runes)))
		}
		breakdown = append(breakdown, CharsetCoverage{
			Charset:      cs,
			Required:     len(runes),
			Covered:      covered,
			CoveragePct:  pct,
			MissingRunes: missing,
		})
	}
	collectLocaleRunes(spec.Locales, reqTotalMap)

	allReq := make([]rune, 0, len(reqTotalMap))
	for r := range reqTotalMap {
		allReq = append(allReq, r)
	}
	slices.Sort(allReq)
	coveredTotal, missingAll := countRuneCoverage(allReq, hasRune, nil, 64)
	covPct := 100.0
	if len(allReq) > 0 {
		covPct = round2(float64(coveredTotal) * 100.0 / float64(len(allReq)))
	}
	return glyphCoverageResult{
		coveragePct:   covPct,
		requiredCount: len(allReq),
		coveredCount:  coveredTotal,
		missingAll:    missingAll,
		breakdown:     breakdown,
	}
}

func countRuneCoverage(runes []rune, hasRune func(rune) bool, trackReq map[rune]bool, maxMissing int) (int, []string) {
	covered := 0
	var missing []string
	for _, r := range runes {
		if trackReq != nil {
			trackReq[r] = true
		}
		if hasRune(r) {
			covered++
		} else if len(missing) < maxMissing {
			missing = append(missing, string(r))
		}
	}
	return covered, missing
}

func collectLocaleRunes(locales []LocaleStrings, reqTotalMap map[rune]bool) {
	for _, loc := range locales {
		for _, text := range loc.Strings {
			for _, r := range text {
				if !unicode.IsSpace(r) {
					reqTotalMap[r] = true
				}
			}
		}
	}
}

type localeAuditResult struct {
	missingKeys   map[string][]string
	mismatches    []PlaceholderMismatch
	overflows     []OverflowSimulation
	overflowCount int
}

func auditLocaleStrings(spec TypographySpec) localeAuditResult {
	baseSize := max(8, spec.BaseSizePx)
	boxWidth := max(40, spec.BoxBudgetWidthPx)
	boxLines := max(1, spec.BoxBudgetLines)

	res := localeAuditResult{
		missingKeys: make(map[string][]string),
		mismatches:  make([]PlaceholderMismatch, 0),
		overflows:   make([]OverflowSimulation, 0),
	}
	baseLocale := findBaseLocale(spec.Locales)
	var baseKeys []string
	if baseLocale != nil {
		baseKeys = sortedMapKeys(baseLocale.Strings)
	}

	for _, loc := range spec.Locales {
		if baseLocale != nil && loc.Locale != baseLocale.Locale {
			checkLocaleParity(baseLocale, baseKeys, loc, &res)
		}
		expFactor := resolveExpansionFactor(loc)
		lhMult := resolveLineHeightMult(loc)
		for _, k := range sortedMapKeys(loc.Strings) {
			sim := simulateBoxOverflow(loc, k, loc.Strings[k], baseSize, spec.LetterSpacingPx, boxWidth, boxLines, expFactor, lhMult)
			if sim.Overflows {
				res.overflowCount++
			}
			res.overflows = append(res.overflows, sim)
		}
	}
	return res
}

func findBaseLocale(locales []LocaleStrings) *LocaleStrings {
	for i := range locales {
		low := strings.ToLower(locales[i].Locale)
		if low == "en" || strings.HasPrefix(low, "en-") {
			return &locales[i]
		}
	}
	if len(locales) > 0 {
		return &locales[0]
	}
	return nil
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func checkLocaleParity(baseLocale *LocaleStrings, baseKeys []string, loc LocaleStrings, res *localeAuditResult) {
	var locMissing []string
	for _, k := range baseKeys {
		val, ok := loc.Strings[k]
		if !ok || strings.TrimSpace(val) == "" {
			locMissing = append(locMissing, k)
			continue
		}
		expPH := ExtractPlaceholders(baseLocale.Strings[k])
		actPH := ExtractPlaceholders(val)
		if !slices.Equal(expPH, actPH) {
			res.mismatches = append(res.mismatches, PlaceholderMismatch{
				Locale:   loc.Locale,
				Key:      k,
				Expected: expPH,
				Actual:   actPH,
			})
		}
	}
	if len(locMissing) > 0 {
		res.missingKeys[loc.Locale] = locMissing
	}
}

func buildTypographyFindings(
	covPct float64,
	reqCount, covCount, overflowCount int,
	missingKeys map[string][]string,
	mismatches []PlaceholderMismatch,
) []GateFinding {
	totalMissingKeys := 0
	for _, ks := range missingKeys {
		totalMissingKeys += len(ks)
	}

	typ001Pass := covPct >= 100.0
	typ001Msg := fmt.Sprintf("glyph coverage %.2f%% (%d/%d required glyphs)", covPct, covCount, reqCount)

	typ002Pass := overflowCount == 0
	typ002Msg := "all localized strings fit within box width & line budgets"
	if !typ002Pass {
		typ002Msg = fmt.Sprintf("%d localized string(s) overflow box budget under expansion/line-height simulation", overflowCount)
	}

	typ003Pass := totalMissingKeys == 0
	typ003Msg := "zero missing localization keys across locales"
	if !typ003Pass {
		typ003Msg = fmt.Sprintf("%d missing localization key(s) across %d locale(s)", totalMissingKeys, len(missingKeys))
	}

	typ004Pass := len(mismatches) == 0
	typ004Msg := "all locale placeholders match base locale tokens"
	if !typ004Pass {
		typ004Msg = fmt.Sprintf("%d placeholder token parity mismatch(es) detected", len(mismatches))
	}

	return []GateFinding{
		{Gate: GateTYP001, Passed: typ001Pass, Severity: "error", Metric: covPct, Threshold: 100.0, Message: typ001Msg},
		{Gate: GateTYP002, Passed: typ002Pass, Severity: "error", Metric: float64(overflowCount), Threshold: 0, Message: typ002Msg},
		{Gate: GateTYP003, Passed: typ003Pass, Severity: "error", Metric: float64(totalMissingKeys), Threshold: 0, Message: typ003Msg},
		{Gate: GateTYP004, Passed: typ004Pass, Severity: "error", Metric: float64(len(mismatches)), Threshold: 0, Message: typ004Msg},
	}
}

func resolveExpansionFactor(loc LocaleStrings) float64 {
	if loc.ExpansionFactor > 0 {
		return loc.ExpansionFactor
	}
	lower := strings.ToLower(strings.TrimSpace(loc.Locale))
	if strings.HasPrefix(lower, "de") {
		return 1.35 // +35% German expansion heuristic
	}
	return 1.0
}

func resolveLineHeightMult(loc LocaleStrings) float64 {
	if loc.LineHeightMult > 0 {
		return loc.LineHeightMult
	}
	lower := strings.ToLower(strings.TrimSpace(loc.Locale))
	if strings.HasPrefix(lower, "zh") || strings.HasPrefix(lower, "ja") || strings.HasPrefix(lower, "ko") {
		return 1.45 // CJK vertical clearance multiplier
	}
	return 1.0
}

func simulateBoxOverflow(
	loc LocaleStrings,
	key, text string,
	baseSizePx int,
	letterSpacingPx float64,
	boxWidthPx, boxLines int,
	expansionFactor, lineHeightMult float64,
) OverflowSimulation {
	// Measure approximate glyph advance width: CJK/fullwidth ~1.0em, Latin ~0.58em, narrow ~0.35em.
	rawWidth := 0.0
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			rawWidth += float64(baseSizePx) * 1.0
		case r == ' ' || r == 'i' || r == 'l' || r == 'I' || r == '.' || r == ',' || r == '!':
			rawWidth += float64(baseSizePx) * 0.36
		default:
			rawWidth += float64(baseSizePx) * 0.58
		}
		rawWidth += letterSpacingPx
	}
	estWidth := round2(rawWidth * expansionFactor)
	budgetTotal := float64(boxWidthPx * boxLines)
	estLines := max(1, int(math.Ceil(estWidth/float64(boxWidthPx))))
	overflowPx := round2(math.Max(0, estWidth-budgetTotal))
	// Account for CJK tall line height reducing usable vertical slots when multi-line.
	effectiveMaxLines := boxLines
	if lineHeightMult > 1.35 && boxLines > 1 {
		effectiveMaxLines = max(1, int(math.Floor(float64(boxLines)*1.35/lineHeightMult)))
	}
	overflows := overflowPx > 0 || estLines > effectiveMaxLines

	return OverflowSimulation{
		Locale:           loc.Locale,
		Key:              key,
		Text:             text,
		RTL:              loc.RTL,
		ExpansionFactor:  expansionFactor,
		LineHeightMult:   lineHeightMult,
		EstimatedWidthPx: estWidth,
		EstimatedLines:   estLines,
		OverflowPx:       overflowPx,
		Overflows:        overflows,
	}
}

func dedupeRunes(s string) []rune {
	seen := make(map[rune]bool)
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
