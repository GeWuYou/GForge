// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const (
	maxTypographyFontBytes = 32 << 20
	maxTypographyL10nBytes = 16 << 20
)

// ImportTypographyL10nInput configures CSV/JSON localization table import into a typography spec.
type ImportTypographyL10nInput struct {
	Path          string
	Filename      string
	ContentBase64 string
	RawText       string
	Replace       bool
}

// ImportTypographyL10nResult summarizes imported locale counts and the updated typography detail.
type ImportTypographyL10nResult struct {
	Detail          TypographyDetail `json:"detail"`
	ImportedLocales int              `json:"importedLocales"`
	ImportedKeys    int              `json:"importedKeys"`
}

// SubsetTypographyInput configures automatic glyph subsetting and optional spec persistence.
type SubsetTypographyInput struct {
	Apply        bool
	AtlasMode    string
	MultiPage    *bool
	MaxAtlasSize *int
}

// SubsetTypographyResult returns the computed SubsetPlan and optional updated TypographyDetail.
type SubsetTypographyResult struct {
	Plan   typography.SubsetPlan `json:"plan"`
	Detail *TypographyDetail     `json:"detail,omitempty"`
}

// ImportTypographyL10n parses a CSV or JSON localization table, merges it into the target
// typography spec, saves the spec, and returns the refreshed detail with import statistics.
func (a *App) ImportTypographyL10n(ctx context.Context, slugOrPath, id string, in ImportTypographyL10nInput) (ImportTypographyL10nResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ImportTypographyL10nResult{}, err
	}
	spec, _, err := workspace.LoadTypography(ws.Path, id)
	if err != nil {
		return ImportTypographyL10nResult{}, err
	}
	raw, filename, err := loadL10nPayload(ctx, ws.Path, in)
	if err != nil {
		return ImportTypographyL10nResult{}, err
	}
	parsed, err := typography.ParseLocalizationTable(filename, raw)
	if err != nil {
		return ImportTypographyL10nResult{}, err
	}
	uniqueKeys := make(map[string]struct{})
	for _, loc := range parsed {
		for k := range loc.Strings {
			uniqueKeys[k] = struct{}{}
		}
	}
	spec.Locales = typography.MergeLocaleStrings(spec.Locales, parsed, in.Replace)
	detail, err := a.SaveTypography(ctx, ws.Slug, spec.ID, spec)
	if err != nil {
		return ImportTypographyL10nResult{}, err
	}
	return ImportTypographyL10nResult{
		Detail:          detail,
		ImportedLocales: len(parsed),
		ImportedKeys:    len(uniqueKeys),
	}, nil
}

// ComputeTypographySubset computes the minimal glyph subset across the spec's charsets, locales,
// external localization tables, and fallback font chain. When Apply is true, it persists the
// subset and optional atlas settings back into the typography spec.
func (a *App) ComputeTypographySubset(ctx context.Context, slugOrPath, id string, in SubsetTypographyInput) (SubsetTypographyResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SubsetTypographyResult{}, err
	}
	spec, _, err := workspace.LoadTypography(ws.Path, id)
	if err != nil {
		return SubsetTypographyResult{}, err
	}
	fontChain, _, err := loadTypographyFontChain(ws.Path, spec)
	if err != nil {
		return SubsetTypographyResult{}, err
	}
	extraTables, err := loadTypographyExternalL10n(ws.Path, spec)
	if err != nil {
		return SubsetTypographyResult{}, err
	}
	plan := typography.ComputeFontSubset(spec, extraTables, fontChain)
	res := SubsetTypographyResult{Plan: plan}
	if !in.Apply {
		return res, nil
	}

	if plan.SubsetRunes != "" {
		spec.AvailableGlyphs = plan.SubsetRunes
		spec.CustomGlyphs = plan.SubsetRunes
	}
	if strings.TrimSpace(in.AtlasMode) != "" {
		mode, mErr := typography.NormalizeAtlasMode(in.AtlasMode)
		if mErr != nil {
			return SubsetTypographyResult{}, mErr
		}
		spec.AtlasMode = mode
	}
	if in.MultiPage != nil {
		spec.MultiPage = *in.MultiPage
	}
	if in.MaxAtlasSize != nil && *in.MaxAtlasSize > 0 {
		if *in.MaxAtlasSize < 256 || *in.MaxAtlasSize > 4096 {
			return SubsetTypographyResult{}, domain.InvalidInputError("maxAtlasSize must be between 256 and 4096", nil)
		}
		spec.MaxAtlasSize = *in.MaxAtlasSize
	}
	detail, err := a.SaveTypography(ctx, ws.Slug, spec.ID, spec)
	if err != nil {
		return SubsetTypographyResult{}, err
	}
	res.Detail = &detail
	return res, nil
}

func prepareTypographyEvaluation(wsRoot string, spec typography.TypographySpec) (typography.TypographySpec, [][]byte, string, error) {
	fontChain, primaryPath, err := loadTypographyFontChain(wsRoot, spec)
	if err != nil {
		return spec, nil, "", err
	}
	extraTables, err := loadTypographyExternalL10n(wsRoot, spec)
	if err != nil {
		return spec, nil, "", err
	}
	effective := spec
	if len(extraTables) > 0 {
		effective.Locales = typography.MergeLocaleStrings(spec.Locales, extraTables, false)
	}
	return effective, fontChain, primaryPath, nil
}

func compileTypographyInWorkspace(ctx context.Context, wsRoot string, spec typography.TypographySpec, targets []string) ([]typography.ExportArtifact, error) {
	effectiveSpec, fontChain, primaryFontPath, err := prepareTypographyEvaluation(wsRoot, spec)
	if err != nil {
		return nil, err
	}
	mode, err := typography.NormalizeAtlasMode(effectiveSpec.AtlasMode)
	if err != nil {
		return nil, err
	}
	if mode == typography.AtlasModeMSDF || mode == typography.AtlasModeMTSDF {
		if atlas, usedExt, extErr := adapters.GenerateMSDFAtlasExternal(ctx, effectiveSpec, primaryFontPath); extErr == nil && usedExt {
			return typography.CompileExportsFromAtlas(effectiveSpec, targets, atlas)
		}
	}
	return typography.CompileExportsWithFontChain(effectiveSpec, targets, fontChain)
}

func loadTypographyFontChain(wsRoot string, spec typography.TypographySpec) ([][]byte, string, error) {
	primaryRaw := strings.TrimSpace(spec.FontPath)
	hasFallbacks := false
	for _, fb := range spec.FallbackFontPaths {
		if strings.TrimSpace(fb) != "" {
			hasFallbacks = true
			break
		}
	}
	if primaryRaw == "" && !hasFallbacks {
		return nil, "", nil
	}

	chain := make([][]byte, 0, 1+len(spec.FallbackFontPaths))
	primaryAbs := ""
	if primaryRaw != "" {
		data, abs, err := readJailedTypographyFile(wsRoot, spec.ID, primaryRaw, maxTypographyFontBytes, "fontPath")
		if err != nil {
			return nil, "", err
		}
		primaryAbs = abs
		chain = append(chain, data)
	} else {
		// Preserve slot 0 so fallback font indices align with FallbackFontPaths.
		chain = append(chain, nil)
	}
	for _, fb := range spec.FallbackFontPaths {
		trimmed := strings.TrimSpace(fb)
		if trimmed == "" {
			continue
		}
		data, _, err := readJailedTypographyFile(wsRoot, spec.ID, trimmed, maxTypographyFontBytes, "fallbackFontPath")
		if err != nil {
			return nil, "", err
		}
		chain = append(chain, data)
	}
	return chain, primaryAbs, nil
}

func loadTypographyExternalL10n(wsRoot string, spec typography.TypographySpec) ([]typography.LocaleStrings, error) {
	if len(spec.LocalizationTablePaths) == 0 {
		return nil, nil
	}
	var merged []typography.LocaleStrings
	for _, rawPath := range spec.LocalizationTablePaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}
		data, abs, err := readJailedTypographyFile(wsRoot, spec.ID, trimmed, maxTypographyL10nBytes, "localizationTablePath")
		if err != nil {
			return nil, err
		}
		parsed, err := typography.ParseLocalizationTable(filepath.Base(abs), data)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("localizationTablePath %q: %v", trimmed, err), nil)
		}
		merged = typography.MergeLocaleStrings(merged, parsed, false)
	}
	return merged, nil
}

func readJailedTypographyFile(wsRoot, specID, rawPath string, maxBytes int64, fieldLabel string) ([]byte, string, error) {
	candidates := []string{rawPath}
	if typoDir, err := workspace.ResolveTypographyDir(wsRoot); err == nil {
		candidates = append(candidates, filepath.Join(typoDir, rawPath), filepath.Join(typoDir, specID, rawPath))
	}
	for _, cand := range candidates {
		safe, err := workspace.ResolveSafePath(wsRoot, cand)
		if err != nil {
			continue
		}
		info, sErr := os.Stat(safe) //nolint:gosec // G703: safe is strictly jailed inside wsRoot via ResolveSafePath
		if sErr != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxBytes {
			continue
		}
		// #nosec G304,G703 -- safe is strictly jailed inside wsRoot.
		if data, rErr := os.ReadFile(safe); rErr == nil && len(data) > 0 {
			return data, safe, nil
		}
	}
	return nil, "", domain.InvalidInputError(fmt.Sprintf("typography %s %q could not be loaded", fieldLabel, rawPath), nil)
}

func loadL10nPayload(ctx context.Context, wsPath string, in ImportTypographyL10nInput) ([]byte, string, error) {
	filename := strings.TrimSpace(in.Filename)
	if b64 := strings.TrimSpace(in.ContentBase64); b64 != "" {
		if comma := strings.Index(b64, ","); strings.HasPrefix(b64, "data:") && comma > 0 {
			b64 = strings.TrimSpace(b64[comma+1:])
		}
		if len(b64) > base64.StdEncoding.EncodedLen(maxTypographyL10nBytes)+4 {
			return nil, "", domain.InvalidInputError("localization payload exceeds 16 MiB limit", nil)
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, "", domain.InvalidInputError("invalid base64 localization payload", nil)
		}
		if len(decoded) > maxTypographyL10nBytes {
			return nil, "", domain.InvalidInputError("decoded localization payload exceeds 16 MiB limit", nil)
		}
		return decoded, filename, nil
	}
	if strings.TrimSpace(in.RawText) != "" {
		if int64(len(in.RawText)) > maxTypographyL10nBytes {
			return nil, "", domain.InvalidInputError("localization text exceeds 16 MiB limit", nil)
		}
		return []byte(in.RawText), filename, nil
	}
	if strings.TrimSpace(in.Path) == "" {
		return nil, "", domain.InvalidInputError("localization import requires path, rawText, or contentBase64", nil)
	}
	safe, err := resolveWorkspaceOrLocalPath(ctx, wsPath, in.Path)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(safe)
	if err != nil || info.IsDir() {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("localization file %q not found", in.Path), nil)
	}
	if info.Size() > maxTypographyL10nBytes {
		return nil, "", domain.InvalidInputError("localization file exceeds 16 MiB limit", nil)
	}
	// #nosec G304 -- safe is resolved through resolveWorkspaceOrLocalPath (jailed in HTTP/MCP).
	data, err := os.ReadFile(safe)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read localization file %q: %v", in.Path, err), nil)
	}
	if filename == "" {
		filename = filepath.Base(safe)
	}
	return data, filename, nil
}
