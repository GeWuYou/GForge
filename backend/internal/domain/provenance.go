// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package domain

// Asset origin provenance classifications.
const (
	OriginHuman       = "human"
	OriginAIAssisted  = "ai_assisted"
	OriginAIGenerated = "ai_generated"
	OriginThirdParty  = "third_party"
	OriginProcedural  = "procedural"
)

// ProvenanceMeta captures asset licensing and AI-provenance disclosure metadata
// embedded optionally on managed GForge domain specifications.
type ProvenanceMeta struct {
	LicenseSPDX string   `json:"licenseSpdx,omitempty"`
	Origin      string   `json:"origin,omitempty"` // human | ai_assisted | ai_generated | third_party | procedural
	Author      string   `json:"author,omitempty"`
	Model       string   `json:"model,omitempty"`
	SourceURLs  []string `json:"sourceUrls,omitempty"`
	Notes       string   `json:"notes,omitempty"`
}

// IsValidOrigin reports whether origin is one of the canonical asset provenance enums.
func IsValidOrigin(origin string) bool {
	switch origin {
	case OriginHuman, OriginAIAssisted, OriginAIGenerated, OriginThirdParty, OriginProcedural:
		return true
	default:
		return false
	}
}
