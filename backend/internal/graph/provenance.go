// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/GeWuYou/GForge/internal/workspace"
)

var (
	provSectionRe = regexp.MustCompile(`^<!--\s*gforge:provenance:([a-zA-Z0-9_.:-]+):start\s*-->`)
	provRowRe     = regexp.MustCompile(`^\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|\s*` + "`([^`]+)`" + `(?:\s*\|\s*[^|]+?)?\s*\|\s*` + "`([0-9a-fA-F]{64})`" + `\s*\|`)
)

func (b *builder) indexObserved(observed []workspace.ObservedAsset) {
	for _, asset := range observed {
		nodeID := "observed:" + asset.Domain + ":" + asset.CanonicalID
		b.addNode(Node{
			ID:     nodeID,
			Kind:   asset.Kind,
			Domain: asset.Domain,
			Name:   asset.Name,
			Path:   asset.RelPath,
			SHA256: asset.SHA256,
		})
		if asset.Domain == "audio" {
			if cueID, ok := asset.Metadata["cueId"].(string); ok && strings.TrimSpace(cueID) != "" {
				b.audioCueIDs[strings.ToLower(strings.TrimSpace(cueID))] = nodeID
			}
		}
		if manifestRel, ok := asset.Metadata["manifestPath"].(string); ok && strings.TrimSpace(manifestRel) != "" {
			mNodeID := "manifest:" + filepath.ToSlash(strings.TrimSpace(manifestRel))
			b.addNode(Node{ID: mNodeID, Kind: "manifest", Domain: asset.Domain, Name: filepath.Base(manifestRel), Path: manifestRel})
			b.edges = append(b.edges, Edge{From: mNodeID, To: nodeID, Relation: RelManifestToMedia})
		}
		if aseRel, ok := asset.Metadata["asepriteSource"].(string); ok && strings.TrimSpace(aseRel) != "" {
			aseNodeID := "aseprite:" + filepath.ToSlash(strings.TrimSpace(aseRel))
			b.addNode(Node{ID: aseNodeID, Kind: "aseprite", Domain: "sprite", Name: filepath.Base(aseRel), Path: aseRel})
			stale, _ := asset.Metadata["asepriteStale"].(bool)
			_, statErr := b.wfs.Stat(aseRel)
			broken := statErr != nil
			reason := ""
			if broken {
				reason = fmt.Sprintf("aseprite source %q missing", aseRel)
				b.brokenRefs = append(b.brokenRefs, Issue{
					Code: "GRAPH_MISSING_ASEPRITE", Severity: "error", Domain: "sprite",
					SourceID: aseNodeID, TargetID: nodeID, Path: asset.RelPath, Message: reason,
				})
			} else if stale {
				reason = fmt.Sprintf("aseprite source %q is newer than exported sprite %q", aseRel, asset.RelPath)
				b.staleExps = append(b.staleExps, Issue{
					Code: "GRAPH_STALE_ASEPRITE_EXPORT", Severity: "warning", Domain: "sprite",
					SourceID: aseNodeID, TargetID: nodeID, Path: asset.RelPath, Message: reason,
				})
			}
			b.edges = append(b.edges, Edge{
				From: aseNodeID, To: nodeID, Relation: RelAsepriteToSprite,
				Broken: broken, Stale: stale, Reason: reason,
			})
		}
	}
}

func (b *builder) indexProvenance(specFiles map[string]map[string]string) {
	provRel := "SOURCE.md"
	if cfg, err := workspace.LoadConfig(b.root); err == nil && strings.TrimSpace(cfg.Project.Provenance) != "" {
		provRel = filepath.ToSlash(strings.TrimSpace(cfg.Project.Provenance))
	}
	provAbs, err := workspace.ResolveSafePath(b.root, provRel)
	if err != nil {
		return
	}
	raw, err := os.ReadFile(provAbs) //nolint:gosec // G304: jailed within workspace root via ResolveSafePath
	if err != nil {
		return
	}
	provNodeID := "provenance:" + provRel
	b.addNode(Node{ID: provNodeID, Kind: "provenance", Domain: "workspace", Name: filepath.Base(provRel), Path: provRel})

	exportBase := "exports/gforge"
	if cfg, cfgErr := workspace.LoadConfig(b.root); cfgErr == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
		exportBase = filepath.ToSlash(strings.TrimSpace(cfg.Paths.Exports))
	}

	section := ""
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if m := provSectionRe.FindStringSubmatch(trimmed); len(m) == 2 {
			section = m[1]
			continue
		}
		if strings.HasPrefix(trimmed, "<!-- gforge:provenance:") && strings.HasSuffix(trimmed, ":end -->") {
			section = ""
			continue
		}
		if section == "" {
			continue
		}
		row := provRowRe.FindStringSubmatch(trimmed)
		if len(row) != 5 {
			continue
		}
		artRel := filepath.ToSlash(strings.TrimSpace(row[3]))
		wantSHA := strings.ToLower(strings.TrimSpace(row[4]))
		b.indexProvenanceEntry(section, provNodeID, exportBase, artRel, wantSHA, specFiles)
	}
}

func (b *builder) indexProvenanceEntry(
	section, provNodeID, exportBase, artRel, wantSHA string,
	specFiles map[string]map[string]string,
) {
	specNodeID, specID, specAbs, domainName := resolveSpecForProvenanceSection(section, specFiles)
	expAbs, exists := resolveProvenanceArtifact(b.root, exportBase, domainName, specID, artRel)
	expRel := artRel
	if exists {
		expRel = b.relPath(expAbs)
	}
	expNodeID := "export:" + expRel
	b.addNode(Node{ID: expNodeID, Kind: "export", Domain: domainName, Name: filepath.Base(expRel), Path: expRel, SHA256: wantSHA})

	broken := false
	stale := false
	reason := ""
	if !exists {
		broken = true
		reason = fmt.Sprintf("provenance export %q missing on disk", artRel)
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_MISSING_EXPORT", Severity: "error", Domain: domainName,
			SourceID: specNodeID, TargetID: expNodeID, Path: expRel, Message: reason,
		})
	} else {
		stale, reason = b.checkProvenanceExportDrift(specNodeID, specAbs, expNodeID, expAbs, expRel, provNodeID, domainName, wantSHA)
	}

	if specNodeID != "" {
		b.edges = append(b.edges, Edge{
			From: specNodeID, To: expNodeID, Relation: RelSpecToExport,
			Broken: broken, Stale: stale, Reason: reason,
		})
	}
	b.edges = append(b.edges, Edge{
		From: expNodeID, To: provNodeID, Relation: RelExportToSourceMD,
		Broken: broken, Stale: stale, Reason: reason,
	})
}

func (b *builder) checkProvenanceExportDrift(
	specNodeID, specAbs, expNodeID, expAbs, expRel, provNodeID, domainName, wantSHA string,
) (bool, string) {
	stale := false
	reason := ""
	if actualSHA, err := streamFileSHA256(expAbs); err == nil && !strings.EqualFold(actualSHA, wantSHA) {
		stale = true
		reason = fmt.Sprintf("export %q SHA-256 drift vs SOURCE.md", expRel)
		b.staleExps = append(b.staleExps, Issue{
			Code: "GRAPH_PROVENANCE_DRIFT", Severity: "warning", Domain: domainName,
			SourceID: expNodeID, TargetID: provNodeID, Path: expRel, Message: reason,
		})
	}
	if specAbs != "" && isSpecNewerThanExport(specAbs, expAbs) {
		stale = true
		reason = fmt.Sprintf("spec %q modified after export %q", b.relPath(specAbs), expRel)
		b.staleExps = append(b.staleExps, Issue{
			Code: "GRAPH_STALE_EXPORT", Severity: "warning", Domain: domainName,
			SourceID: specNodeID, TargetID: expNodeID, Path: expRel, Message: reason,
		})
	}
	return stale, reason
}

func isSpecNewerThanExport(specAbs, expAbs string) bool {
	specInfo, sErr := os.Stat(specAbs) //nolint:gosec // G703: specAbs comes from jailed workspace loader
	if sErr != nil {
		return false
	}
	expInfo, eErr := os.Stat(expAbs) //nolint:gosec // G703: expAbs comes from ResolveSafePath
	if eErr != nil {
		return false
	}
	return specInfo.ModTime().After(expInfo.ModTime())
}

var provenanceSectionDomains = map[string]string{
	"palette-exports":      "palette",
	"palette-swap":         "palette",
	"uichrome-exports":     "uichrome",
	"sprite-exports":       "sprite",
	"audio-exports":        "audio",
	"audio-engine-exports": "audio",
	"portrait-exports":     "portrait",
	"tileset-exports":      "tileset",
	"typography-exports":   "typography",
	"recipe-exports":       "recipe",
}

func resolveSpecForProvenanceSection(section string, specFiles map[string]map[string]string) (specNodeID, specID, specAbs, domainName string) {
	prefix, id, hasID := strings.Cut(section, ":")
	dom, ok := provenanceSectionDomains[prefix]
	if !ok {
		return "", "", "", "workspace"
	}
	if !hasID || strings.TrimSpace(id) == "" {
		return "", "", "", dom
	}
	cleanID := strings.TrimSpace(id)
	if prefix == "palette-swap" {
		cleanID, _, _ = strings.Cut(cleanID, ":")
	}
	var abs string
	if byID := specFiles[dom]; byID != nil {
		abs = byID[cleanID]
	}
	return dom + ":" + cleanID, cleanID, abs, dom
}

var domainExportSubdirs = map[string]string{
	"palette":    "palettes",
	"uichrome":   "ui-chrome",
	"sprite":     "sprites",
	"audio":      "audio",
	"portrait":   "portraits",
	"tileset":    "tilesets",
	"typography": "typography",
	"recipe":     "recipes",
}

func resolveProvenanceArtifact(root, exportBase, domainName, specID, artRel string) (string, bool) {
	cands := []string{
		filepath.FromSlash(artRel),
		filepath.Join(filepath.FromSlash(exportBase), filepath.FromSlash(artRel)),
	}
	if sub, ok := domainExportSubdirs[domainName]; ok {
		cands = append(cands, filepath.Join(filepath.FromSlash(exportBase), sub, filepath.FromSlash(artRel)))
		if domainName == "audio" && specID != "" {
			cands = append(cands, filepath.Join(filepath.FromSlash(exportBase), sub, specID, filepath.FromSlash(artRel)))
		}
	}
	return resolveExistingCandidate(root, cands...)
}

func (b *builder) detectOrphanFiles() []string {
	exportBase := "exports/gforge"
	if cfg, err := workspace.LoadConfig(b.root); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
		exportBase = filepath.ToSlash(strings.TrimSpace(cfg.Paths.Exports))
	}
	absExports, err := workspace.ResolveSafePath(b.root, exportBase)
	if err != nil {
		return nil
	}
	if info, sErr := os.Stat(absExports); sErr != nil || !info.IsDir() {
		return nil
	}
	var orphans []string
	_ = filepath.WalkDir(absExports, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort orphan walk skips unreadable entries
		}
		if d.IsDir() {
			return nil
		}
		rel := b.relPath(p)
		if _, ok := b.referenced[rel]; !ok {
			orphans = append(orphans, rel)
		}
		return nil
	})
	return orphans
}

func streamFileSHA256(absPath string) (string, error) {
	f, err := os.Open(absPath) //nolint:gosec // G304: jailed within workspace root via ResolveSafePath
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
