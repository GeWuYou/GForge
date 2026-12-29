// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package graph indexes cross-domain asset dependency edges across managed specs,
// observed assets, provenance ledgers (SOURCE.md), and manifests to detect broken
// references, stale downstream exports, and orphan files.
package graph

import (
	"fmt"
	"strings"
)

// Supported cross-domain edge relation labels.
const (
	RelPaletteToUIChrome = "palette->uichrome"
	RelAsepriteToSprite  = "aseprite->sprite"
	RelSampleToAudioCue  = "sample->audio_cue"
	RelVfxToAudioBeat    = "vfx->audio_beat"
	RelSpecToExport      = "spec->export"
	RelExportToSourceMD  = "export->source_md"
	RelManifestToMedia   = "manifest->media"
	RelFontToTypography  = "font->typography"
	RelL10nToTypography  = "l10n->typography"
	RelSourceToRecipe    = "source->recipe"
	RelPaletteToRecipe   = "palette->recipe"
)

// Node represents one asset, spec, source file, manifest, or export in the workspace graph.
type Node struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	Domain   string         `json:"domain"`
	Name     string         `json:"name"`
	Path     string         `json:"path,omitempty"`
	SHA256   string         `json:"sha256,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Edge represents a directed dependency from one asset/source node to another.
type Edge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
	Broken   bool   `json:"broken,omitempty"`
	Stale    bool   `json:"stale,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Issue summarizes one broken reference or stale downstream export found in the graph.
type Issue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // error | warning
	Domain   string `json:"domain"`
	SourceID string `json:"sourceId,omitempty"`
	TargetID string `json:"targetId,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

// Stats summarizes graph counts.
type Stats struct {
	NodeCount   int `json:"nodeCount"`
	EdgeCount   int `json:"edgeCount"`
	BrokenCount int `json:"brokenCount"`
	StaleCount  int `json:"staleCount"`
	OrphanCount int `json:"orphanCount"`
}

// Report is the complete cross-domain dependency graph and diagnostic report for a workspace.
type Report struct {
	WorkspaceSlug string   `json:"workspaceSlug"`
	Nodes         []Node   `json:"nodes"`
	Edges         []Edge   `json:"edges"`
	BrokenRefs    []Issue  `json:"brokenRefs"`
	StaleExports  []Issue  `json:"staleExports"`
	OrphanFiles   []string `json:"orphanFiles"`
	Stats         Stats    `json:"stats"`
}

// ToDOT formats the dependency graph as Graphviz DOT text.
func (r Report) ToDOT() string {
	var b strings.Builder
	b.WriteString("digraph gforge_assets {\n")
	b.WriteString("  rankdir=LR;\n")
	for _, n := range r.Nodes {
		label := n.Name
		if label == "" {
			label = n.ID
		}
		fmt.Fprintf(&b, "  %q [label=%q];\n", n.ID, fmt.Sprintf("%s (%s)", label, n.Domain))
	}
	for _, e := range r.Edges {
		style := ""
		if e.Broken {
			style = ", color=\"red\", style=\"dashed\""
		} else if e.Stale {
			style = ", color=\"orange\", style=\"bold\""
		}
		fmt.Fprintf(&b, "  %q -> %q [label=%q%s];\n", e.From, e.To, e.Relation, style)
	}
	b.WriteString("}\n")
	return b.String()
}
