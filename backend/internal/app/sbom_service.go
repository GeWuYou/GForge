// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// Supported asset SBOM export formats.
const (
	SbomFormatCycloneDX = "cyclonedx"
	SbomFormatSPDX      = "spdx"
	SbomFormatJSON      = "json"
)

// SbomAssetEntry describes one workspace asset's identity, digest, license, and AI-provenance metadata.
type SbomAssetEntry struct {
	Domain      string   `json:"domain"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	SHA256      string   `json:"sha256,omitempty"`
	LicenseSPDX string   `json:"licenseSpdx,omitempty"`
	Origin      string   `json:"origin,omitempty"`
	Author      string   `json:"author,omitempty"`
	Model       string   `json:"model,omitempty"`
	SourceURLs  []string `json:"sourceUrls,omitempty"`
	Notes       string   `json:"notes,omitempty"`
}

// WorkspaceSbomReport bundles asset compliance counts and the generated SBOM document.
type WorkspaceSbomReport struct {
	WorkspaceSlug            string           `json:"workspaceSlug"`
	Format                   string           `json:"format"`
	GeneratedAt              time.Time        `json:"generatedAt"`
	AssetCount               int              `json:"assetCount"`
	LicensedCount            int              `json:"licensedCount"`
	UnlicensedCount          int              `json:"unlicensedCount"`
	AIDisclosedCount         int              `json:"aiDisclosedCount"`
	MissingAIDisclosureCount int              `json:"missingAiDisclosureCount"`
	LicenseBreakdown         map[string]int   `json:"licenseBreakdown"`
	OriginBreakdown          map[string]int   `json:"originBreakdown"`
	Entries                  []SbomAssetEntry `json:"entries"`
	Document                 map[string]any   `json:"document"`
}

// ExportWorkspaceSbom inventories workspace assets with licensing & AI provenance metadata
// and renders a CycloneDX 1.5, SPDX 2.3, or GForge JSON asset SBOM document.
func (a *App) ExportWorkspaceSbom(ctx context.Context, slugOrPath, format string) (WorkspaceSbomReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return WorkspaceSbomReport{}, err
	}
	normFmt := strings.ToLower(strings.TrimSpace(format))
	if normFmt == "" {
		normFmt = SbomFormatCycloneDX
	}
	switch normFmt {
	case SbomFormatCycloneDX, SbomFormatSPDX, SbomFormatJSON:
	default:
		return WorkspaceSbomReport{}, domain.InvalidInputError(
			fmt.Sprintf("unsupported sbom format %q (expected: cyclonedx|spdx|json)", format),
			map[string]string{"format": format},
		)
	}

	entries := collectManagedSbomEntries(ws.Path)
	now := time.Now().UTC()
	rep := buildSbomSummary(ws.Slug, normFmt, now, entries)

	switch normFmt {
	case SbomFormatCycloneDX:
		rep.Document = buildCycloneDX15Document(ws.Slug, ws.Name, a.build.Version, now, entries)
	case SbomFormatSPDX:
		rep.Document = buildSPDX23Document(ws.Slug, ws.Name, a.build.Version, now, entries)
	default:
		rep.Document = map[string]any{
			"schemaVersion":   1,
			"format":          SbomFormatJSON,
			"workspaceSlug":   ws.Slug,
			"workspaceName":   ws.Name,
			"generatedAt":     now.Format(time.RFC3339),
			"tool":            "gforge",
			"toolVersion":     a.build.Version,
			"assetCount":      rep.AssetCount,
			"licensedCount":   rep.LicensedCount,
			"unlicensedCount": rep.UnlicensedCount,
			"entries":         entries,
		}
	}
	return rep, nil
}

func buildSbomSummary(slug, format string, now time.Time, entries []SbomAssetEntry) WorkspaceSbomReport {
	licBreak := make(map[string]int)
	orgBreak := make(map[string]int)
	licensed, unlicensed, aiDisclosed, missingAI := 0, 0, 0, 0
	for _, e := range entries {
		if lic := strings.TrimSpace(e.LicenseSPDX); lic != "" {
			licensed++
			licBreak[lic]++
		} else {
			unlicensed++
			licBreak["UNLICENSED"]++
		}
		if org := strings.TrimSpace(e.Origin); org != "" {
			aiDisclosed++
			orgBreak[org]++
		} else {
			missingAI++
			orgBreak["undisclosed"]++
		}
	}
	return WorkspaceSbomReport{
		WorkspaceSlug:            slug,
		Format:                   format,
		GeneratedAt:              now,
		AssetCount:               len(entries),
		LicensedCount:            licensed,
		UnlicensedCount:          unlicensed,
		AIDisclosedCount:         aiDisclosed,
		MissingAIDisclosureCount: missingAI,
		LicenseBreakdown:         licBreak,
		OriginBreakdown:          orgBreak,
		Entries:                  entries,
	}
}

func collectManagedSbomEntries(wsPath string) []SbomAssetEntry {
	wfs := workspace.NewLocalFS(wsPath)
	relOf := func(p string) string {
		if r, err := wfs.Rel(p); err == nil && r != "" {
			return filepath.ToSlash(r)
		}
		return filepath.ToSlash(p)
	}
	entries := make([]SbomAssetEntry, 0)
	entries = append(entries, collectPaletteAndUISbomEntries(wsPath, relOf)...)
	entries = append(entries, collectSpriteAudioPortraitSbomEntries(wsPath, relOf)...)
	entries = append(entries, collectP2AndMediaSbomEntries(wsPath, relOf)...)

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Domain != entries[j].Domain {
			return entries[i].Domain < entries[j].Domain
		}
		return entries[i].ID < entries[j].ID
	})
	return entries
}

func makeSbomEntry(dom, id, name, relPath string, spec any, prov *domain.ProvenanceMeta) SbomAssetEntry {
	entry := SbomAssetEntry{
		Domain: dom,
		ID:     id,
		Name:   firstNonEmpty(name, id),
		Path:   relPath,
		SHA256: specSHA256(spec),
	}
	if prov != nil {
		entry.LicenseSPDX = strings.TrimSpace(prov.LicenseSPDX)
		entry.Origin = strings.TrimSpace(prov.Origin)
		entry.Author = strings.TrimSpace(prov.Author)
		entry.Model = strings.TrimSpace(prov.Model)
		if len(prov.SourceURLs) > 0 {
			entry.SourceURLs = append([]string(nil), prov.SourceURLs...)
		}
		entry.Notes = strings.TrimSpace(prov.Notes)
	}
	return entry
}

func specSHA256(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func collectPaletteAndUISbomEntries(wsPath string, relOf func(string) string) []SbomAssetEntry {
	var out []SbomAssetEntry
	if files, err := workspace.ListPalettes(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainPalette, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	if files, err := workspace.ListUIChromes(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainUIChrome, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	return out
}

func collectSpriteAudioPortraitSbomEntries(wsPath string, relOf func(string) string) []SbomAssetEntry {
	var out []SbomAssetEntry
	if files, err := workspace.ListSprites(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainSprite, f.ID, f.ID, relOf(f.FilePath), f.Meta, f.Meta.Provenance))
		}
	}
	if files, err := workspace.ListAudioPacks(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainAudio, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	if files, err := workspace.ListPortraits(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainPortrait, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	return out
}

func collectP2AndMediaSbomEntries(wsPath string, relOf func(string) string) []SbomAssetEntry {
	var out []SbomAssetEntry
	if files, err := workspace.ListTilesets(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainTileset, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	if files, err := workspace.ListTypography(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainTypography, f.ID, f.Name, relOf(f.FilePath), f.Spec, f.Spec.Provenance))
		}
	}
	if files, _, err := workspace.ListVfxManifestsWithWarnings(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainMediaQA, f.ID, f.Name, relOf(f.FilePath), f.Manifest, f.Manifest.Provenance))
		}
	}
	if files, _, err := workspace.ListTrailerManifestsWithWarnings(wsPath); err == nil {
		for _, f := range files {
			out = append(out, makeSbomEntry(DomainMediaQA, f.ID, f.Name, relOf(f.FilePath), f.Manifest, f.Manifest.Provenance))
		}
	}
	return out
}

func buildCycloneDX15Document(slug, name, toolVersion string, now time.Time, entries []SbomAssetEntry) map[string]any {
	components := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		comp := map[string]any{
			"type":    "data",
			"bom-ref": fmt.Sprintf("gforge:%s:%s", e.Domain, e.ID),
			"name":    e.Name,
			"group":   e.Domain,
			"version": "1",
		}
		if e.SHA256 != "" {
			comp["hashes"] = []map[string]any{
				{"alg": "SHA-256", "content": e.SHA256},
			}
		}
		if e.LicenseSPDX != "" {
			comp["licenses"] = []map[string]any{
				{"license": map[string]any{"id": e.LicenseSPDX}},
			}
		}
		if e.Author != "" {
			comp["author"] = e.Author
		}
		props := []map[string]string{
			{"name": "gforge:domain", "value": e.Domain},
			{"name": "gforge:path", "value": e.Path},
		}
		if e.Origin != "" {
			props = append(props, map[string]string{"name": "gforge:ai:origin", "value": e.Origin})
		}
		if e.Model != "" {
			props = append(props, map[string]string{"name": "gforge:ai:model", "value": e.Model})
		}
		if e.Notes != "" {
			props = append(props, map[string]string{"name": "gforge:provenance:notes", "value": e.Notes})
		}
		comp["properties"] = props
		if len(e.SourceURLs) > 0 {
			extRefs := make([]map[string]string, 0, len(e.SourceURLs))
			for _, u := range e.SourceURLs {
				extRefs = append(extRefs, map[string]string{"type": "other", "url": u})
			}
			comp["externalReferences"] = extRefs
		}
		components = append(components, comp)
	}
	return map[string]any{
		"bomFormat":   "CycloneDX",
		"specVersion": "1.5",
		"version":     1,
		"metadata": map[string]any{
			"timestamp": now.Format(time.RFC3339),
			"tools": []map[string]any{
				{"vendor": "GeWuYou", "name": "gforge", "version": firstNonEmpty(toolVersion, "dev")},
			},
			"component": map[string]any{
				"type":    "application",
				"bom-ref": "gforge:workspace:" + slug,
				"name":    firstNonEmpty(name, slug),
			},
		},
		"components": components,
	}
}

func buildSPDX23Document(slug, name, toolVersion string, now time.Time, entries []SbomAssetEntry) map[string]any {
	pkgs := make([]map[string]any, 0, len(entries))
	rels := make([]map[string]string, 0, len(entries))
	for i, e := range entries {
		spdxID := fmt.Sprintf("SPDXRef-Asset-%d-%s", i+1, sanitizeSPDXID(e.Domain+"-"+e.ID))
		lic := e.LicenseSPDX
		if lic == "" {
			lic = "NOASSERTION"
		}
		pkg := map[string]any{
			"SPDXID":           spdxID,
			"name":             e.Name,
			"downloadLocation": "NOASSERTION",
			"filesAnalyzed":    false,
			"licenseConcluded": lic,
			"licenseDeclared":  lic,
			"copyrightText":    "NOASSERTION",
			"comment":          buildSPDXProvenanceComment(e),
		}
		if e.Author != "" {
			pkg["originator"] = "Person: " + e.Author
		}
		if e.SHA256 != "" {
			pkg["checksums"] = []map[string]string{
				{"algorithm": "SHA256", "checksumValue": e.SHA256},
			}
		}
		pkgs = append(pkgs, pkg)
		rels = append(rels, map[string]string{
			"spdxElementId":      "SPDXRef-DOCUMENT",
			"relationshipType":   "DESCRIBES",
			"relatedSpdxElement": spdxID,
		})
	}
	return map[string]any{
		"spdxVersion":       "SPDX-2.3",
		"dataLicense":       "CC0-1.0",
		"SPDXID":            "SPDXRef-DOCUMENT",
		"name":              firstNonEmpty(name, slug) + "-assets",
		"documentNamespace": fmt.Sprintf("https://gforge.local/spdx/%s/%d", slug, now.Unix()),
		"creationInfo": map[string]any{
			"created":  now.Format(time.RFC3339),
			"creators": []string{"Tool: gforge-" + firstNonEmpty(toolVersion, "dev")},
		},
		"packages":      pkgs,
		"relationships": rels,
	}
}

func buildSPDXProvenanceComment(e SbomAssetEntry) string {
	parts := []string{"domain=" + e.Domain, "path=" + e.Path}
	if e.Origin != "" {
		parts = append(parts, "origin="+e.Origin)
	}
	if e.Model != "" {
		parts = append(parts, "model="+e.Model)
	}
	if e.Notes != "" {
		parts = append(parts, "notes="+e.Notes)
	}
	return strings.Join(parts, "; ")
}

func sanitizeSPDXID(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('-')
		}
	}
	out := strings.Trim(sb.String(), "-")
	if out == "" {
		return "asset"
	}
	return out
}
