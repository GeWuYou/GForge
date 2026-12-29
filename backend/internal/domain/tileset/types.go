// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package tileset implements pure-Go autotile bitmask QA (47-tile blob and 16-tile Wang),
// seam/edge-bleed and power-of-two atlas checks, sample generation, and Godot/Unity exports.
package tileset

import "github.com/GeWuYou/GForge/internal/domain"

// Supported autotile layout modes.
const (
	ModeBlob47 = "blob47"
	ModeWang16 = "wang16"
)

// Supported tileset export targets.
const (
	TargetGodot = "godot"
	TargetUnity = "unity"
)

// Tileset QA gate identifiers.
const (
	GateTIL001 = "TIL001" // Bitmask completeness (47-tile blob / 16-tile Wang)
	GateTIL002 = "TIL002" // Tile dimensions & power-of-two atlas bounds
	GateTIL003 = "TIL003" // Seam continuity & edge-bleed margin/extrusion guard
	GateTIL004 = "TIL004" // Duplicate bitmask / cell coordinate collision check
)

// TileSlot describes one tile cell inside a tileset atlas.
type TileSlot struct {
	Bitmask     int     `json:"bitmask"`
	Col         int     `json:"col"`
	Row         int     `json:"row"`
	Label       string  `json:"label,omitempty"`
	Present     bool    `json:"present"`
	EdgeBleedPx float64 `json:"edgeBleedPx,omitempty"`
	SeamDeltaE  float64 `json:"seamDeltaE,omitempty"`
}

// TilesetSpec is the canonical disk-persisted v1 tileset & autotile specification.
//
//nolint:revive // Preserve canonical TilesetSpec name matching OpenAPI schema.
type TilesetSpec struct {
	SchemaVersion  int                    `json:"schemaVersion"`
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	AutotileMode   string                 `json:"autotileMode"` // blob47 | wang16
	TileWidth      int                    `json:"tileWidth"`
	TileHeight     int                    `json:"tileHeight"`
	AtlasWidth     int                    `json:"atlasWidth"`
	AtlasHeight    int                    `json:"atlasHeight"`
	MarginPx       int                    `json:"marginPx,omitempty"`
	SpacingPx      int                    `json:"spacingPx,omitempty"`
	ExtrudePx      int                    `json:"extrudePx,omitempty"`
	TexturePath    string                 `json:"texturePath,omitempty"`
	GodotResPrefix string                 `json:"godotResPrefix,omitempty"`
	Provenance     *domain.ProvenanceMeta `json:"provenance,omitempty"`
	Tiles          []TileSlot             `json:"tiles"`
}

// GateFinding reports one TIL001-TIL004 audit check result.
type GateFinding struct {
	Gate      string  `json:"gate"`
	Passed    bool    `json:"passed"`
	Severity  string  `json:"severity"` // error | warning
	Metric    float64 `json:"metric"`
	Threshold float64 `json:"threshold"`
	Message   string  `json:"message"`
}

// AuditReport summarizes tileset completeness, atlas POT/grid alignment, seam bleed, and collisions.
type AuditReport struct {
	TilesetID       string        `json:"tilesetId"`
	AutotileMode    string        `json:"autotileMode"`
	Passed          bool          `json:"passed"`
	ExpectedSlots   int           `json:"expectedSlots"`
	PresentSlots    int           `json:"presentSlots"`
	CoveragePct     float64       `json:"coveragePct"`
	MissingBitmasks []int         `json:"missingBitmasks"`
	AtlasIsPOT      bool          `json:"atlasIsPot"`
	MaxEdgeBleedPx  float64       `json:"maxEdgeBleedPx"`
	MaxSeamDeltaE   float64       `json:"maxSeamDeltaE"`
	PassCount       int           `json:"passCount"`
	FailCount       int           `json:"failCount"`
	Findings        []GateFinding `json:"findings"`
}

// ExportArtifact represents one deterministically compiled tileset export file.
type ExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}
