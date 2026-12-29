// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package recipe implements a pure-Go non-destructive image transform DAG with Kahn topological
// ordering, per-node SHA-256 content digests, and deterministic image/color/audit operators.
package recipe

import (
	"context"
	"image"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported pure-Go non-destructive recipe graph operations.
const (
	OpSourceImage     = "source_image"
	OpChromaKey       = "chroma_key"
	OpCropTrim        = "crop_trim"
	OpResizeNearest   = "resize_nearest"
	OpResizeBilinear  = "resize_bilinear"
	OpOutline         = "outline"
	OpPaletteRemap    = "palette_remap"
	OpColorAdjust     = "color_adjust"
	OpComposite       = "composite"
	OpFlipMirror      = "flip_mirror"
	OpSpritesheetGrid = "spritesheet_grid"
	OpAuditLayers     = "audit_layers"
)

// RecipeNode defines one pure transform operator inside a RecipeGraphSpec.
//
//nolint:revive // Preserve canonical RecipeNode name matching JSON schema & OpenAPI DTOs.
type RecipeNode struct {
	ID     string         `json:"id"`
	Op     string         `json:"op"`
	Label  string         `json:"label,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// RecipeEdge connects an upstream node output port to a downstream node input port.
//
//nolint:revive // Preserve canonical RecipeEdge name matching JSON schema & OpenAPI DTOs.
type RecipeEdge struct {
	From     string `json:"from"`
	FromPort string `json:"fromPort,omitempty"`
	To       string `json:"to"`
	ToPort   string `json:"toPort,omitempty"`
}

// RecipeOutput declares a named output artifact materialized from a target node.
//
//nolint:revive // Preserve canonical RecipeOutput name matching JSON schema & OpenAPI DTOs.
type RecipeOutput struct {
	NodeID string `json:"nodeId"`
	Name   string `json:"name"`
	Format string `json:"format,omitempty"` // png (default) | json
}

// RecipeGraphSpec is the canonical disk-persisted v1 non-destructive transform DAG specification.
//
//nolint:revive // Preserve canonical RecipeGraphSpec name matching JSON schema & OpenAPI DTOs.
type RecipeGraphSpec struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description,omitempty"`
	Nodes         []RecipeNode           `json:"nodes"`
	Edges         []RecipeEdge           `json:"edges"`
	Outputs       []RecipeOutput         `json:"outputs"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
}

// ExecutionEnv supplies read-only external asset loaders to ExecuteGraph so recipe execution
// remains strictly non-destructive and independent of host filesystem layout.
type ExecutionEnv struct {
	// LoadImage loads a read-only source image by workspace-relative path and returns (img, sha256Digest, err).
	LoadImage func(ctx context.Context, relPath string) (image.Image, string, error)
	// LoadPalette resolves an optional palette ID into a list of #RRGGBB hex colors.
	LoadPalette func(ctx context.Context, paletteID string) ([]string, error)
}

// ExecuteOptions controls targeted subgraph evaluation and dry-run planning.
type ExecuteOptions struct {
	TargetNodeID string `json:"targetNodeId,omitempty"`
	DryRun       bool   `json:"dryRun,omitempty"`
}

// NodeExecutionResult records deterministic execution metadata and optional encoded output for one node.
type NodeExecutionResult struct {
	NodeID     string         `json:"nodeId"`
	Op         string         `json:"op"`
	Digest     string         `json:"digest"`
	Width      int            `json:"width,omitempty"`
	Height     int            `json:"height,omitempty"`
	Skipped    bool           `json:"skipped,omitempty"`
	PNGBytes   []byte         `json:"-"`
	ReportJSON []byte         `json:"-"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

// GraphOutputArtifact represents one materialized non-destructive output artifact.
type GraphOutputArtifact struct {
	Name     string `json:"name"`
	NodeID   string `json:"nodeId"`
	Format   string `json:"format"`
	SHA256   string `json:"sha256"`
	ByteSize int    `json:"byteSize"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Data     []byte `json:"-"`
}

// ExecutionReport summarizes deterministic execution of a RecipeGraphSpec.
type ExecutionReport struct {
	RecipeID         string                `json:"recipeId"`
	TargetNodeID     string                `json:"targetNodeId,omitempty"`
	DryRun           bool                  `json:"dryRun"`
	TopologicalOrder []string              `json:"topologicalOrder"`
	NodeResults      []NodeExecutionResult `json:"nodeResults"`
	Outputs          []GraphOutputArtifact `json:"outputs"`
	Passed           bool                  `json:"passed"`
}

// IsValidOp reports whether op is one of the 12 supported pure-Go recipe transform ops.
func IsValidOp(op string) bool {
	switch op {
	case OpSourceImage, OpChromaKey, OpCropTrim, OpResizeNearest, OpResizeBilinear,
		OpOutline, OpPaletteRemap, OpColorAdjust, OpComposite, OpFlipMirror,
		OpSpritesheetGrid, OpAuditLayers:
		return true
	default:
		return false
	}
}

// SampleRecipeGraph constructs a schema-valid starter non-destructive sprite cleanup recipe graph.
func SampleRecipeGraph(id, name string) RecipeGraphSpec {
	if strings.TrimSpace(id) == "" {
		id = "starter-sprite-cleanup"
	}
	if strings.TrimSpace(name) == "" {
		name = "Starter Sprite Cleanup Pipeline"
	}
	return RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		Description:   "Non-destructive chroma-key, tight trim, pixel outline, and S1-S5 layer integrity audit.",
		Nodes: []RecipeNode{
			{
				ID:     "src",
				Op:     OpSourceImage,
				Label:  "Source Raw Sprite",
				Params: map[string]any{"path": "assets/raw/character.png"},
			},
			{
				ID:     "key",
				Op:     OpChromaKey,
				Label:  "Chroma Key & Despill",
				Params: map[string]any{"keyColor": "green", "keyLow": 24, "keyHigh": 88, "despillStrength": 0.7, "alphaBleed": 2},
			},
			{
				ID:     "trim",
				Op:     OpCropTrim,
				Label:  "Tight Trim",
				Params: map[string]any{"alphaCutoff": 16, "padding": 2},
			},
			{
				ID:     "outline",
				Op:     OpOutline,
				Label:  "Dark Silhouette Outline",
				Params: map[string]any{"color": "#1E1B24", "thickness": 1},
			},
			{
				ID:     "audit",
				Op:     OpAuditLayers,
				Label:  "Layer Integrity QA",
				Params: map[string]any{"checkDarkHalo": false},
			},
		},
		Edges: []RecipeEdge{
			{From: "src", To: "key"},
			{From: "key", To: "trim"},
			{From: "trim", To: "outline"},
			{From: "outline", To: "audit"},
		},
		Outputs: []RecipeOutput{
			{NodeID: "outline", Name: "sprite_clean.png", Format: "png"},
			{NodeID: "audit", Name: "layer_audit.json", Format: "json"},
		},
	}
}
