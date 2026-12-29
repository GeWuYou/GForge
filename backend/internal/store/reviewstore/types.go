// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package reviewstore provides a pluggable, URI-addressed review persistence layer
// supporting project-scoped local files, repo-tracked files, custom directories/files,
// legacy SQLite bridges, and remote HTTP servers without hardcoded host paths.
package reviewstore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// DefaultURI is the fallback store URI when no CLI flag, env var, workspace config,
// or global user config specifies a custom store.
const DefaultURI = "local://project"

// AnnotationCoords represents normalized or pixel spatial coordinates for pin/rect annotations.
type AnnotationCoords struct {
	X float64  `json:"x"`
	Y float64  `json:"y"`
	W *float64 `json:"w,omitempty"`
	H *float64 `json:"h,omitempty"`
}

// ReviewReply represents one threaded reply on a review annotation.
type ReviewReply struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReviewAnnotation represents a typed spatial, timecode, frame, or biome review annotation.
type ReviewAnnotation struct {
	ID        string            `json:"id"`
	Author    string            `json:"author"`
	Kind      string            `json:"kind"` // pin | rect | timecode | frame | biome
	Coords    *AnnotationCoords `json:"coords,omitempty"`
	RangeMs   []float64         `json:"rangeMs,omitempty"`
	Frame     *int              `json:"frame,omitempty"`
	Biome     string            `json:"biome,omitempty"`
	Body      string            `json:"body"`
	Resolved  bool              `json:"resolved"`
	CreatedAt time.Time         `json:"createdAt"`
	Replies   []ReviewReply     `json:"replies,omitempty"`
}

// ReviewRecord represents a portable, content-addressed human or AI review verdict.
type ReviewRecord struct {
	ProjectID     string             `json:"projectId"`
	Domain        string             `json:"domain"`
	RelAssetID    string             `json:"relAssetId"`
	ContentSHA256 string             `json:"contentSha256,omitempty"`
	Status        string             `json:"status"`
	Notes         string             `json:"notes,omitempty"`
	Origin        string             `json:"origin,omitempty"`
	SubTarget     map[string]any     `json:"subTarget,omitempty"`
	Annotations   []ReviewAnnotation `json:"annotations,omitempty"`
	DetailJSON    string             `json:"detailJson,omitempty"`
	StoreURI      string             `json:"storeUri,omitempty"`
	UpdatedAt     time.Time          `json:"updatedAt"`
}

// ListFilter scopes review queries.
type ListFilter struct {
	ProjectID string
	Domain    string
	Status    string
}

// ReviewStore abstracts review persistence across local, repo, custom-dir, SQLite, and HTTP backends.
type ReviewStore interface {
	URI() string
	Get(ctx context.Context, projectID, domainName, relAssetID string) (ReviewRecord, bool, error)
	List(ctx context.Context, filter ListFilter) ([]ReviewRecord, error)
	Upsert(ctx context.Context, rec ReviewRecord) (ReviewRecord, error)
	BatchUpsert(ctx context.Context, recs []ReviewRecord) ([]ReviewRecord, error)
	Delete(ctx context.Context, projectID, domainName, relAssetID string) error
	ExportAll(ctx context.Context, projectID string) ([]ReviewRecord, error)
	ImportAll(ctx context.Context, recs []ReviewRecord) (int, error)
}

// ResolveInput provides all configuration sources in precedence order for store resolution.
type ResolveInput struct {
	ExplicitURI   string
	WorkspaceURI  string
	GlobalCfgPath string
}

// UserConfig captures optional global defaults in $XDG_CONFIG_HOME/gforge/config.toml.
type UserConfig struct {
	Review struct {
		Store string `toml:"store"`
	} `toml:"review"`
	Preview struct {
		Store string `toml:"store"`
		Mode  string `toml:"mode"`
	} `toml:"preview"`
	Server struct {
		URL   string `toml:"url"`
		Token string `toml:"token"`
	} `toml:"server"`
}

// DefaultUserConfigPath returns $GFORGE_CONFIG or $XDG_CONFIG_HOME/gforge/config.toml.
func DefaultUserConfigPath() string {
	if explicit := strings.TrimSpace(os.Getenv("GFORGE_CONFIG")); explicit != "" {
		return explicit
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "gforge", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".config", "gforge", "config.toml")
}

// LoadUserConfig reads optional user-level defaults; missing files return zero config.
func LoadUserConfig(path string) UserConfig {
	p := strings.TrimSpace(path)
	if p == "" {
		p = DefaultUserConfigPath()
	}
	if p == "" {
		return UserConfig{}
	}
	// #nosec G304 -- user config path comes from XDG_CONFIG_HOME / GFORGE_CONFIG.
	raw, err := os.ReadFile(p)
	if err != nil {
		return UserConfig{}
	}
	var cfg UserConfig
	_, _ = toml.Decode(string(raw), &cfg)
	return cfg
}

// ResolveURI selects the active ReviewStore URI using strict precedence:
// 1) Explicit flag/header  2) GFORGE_REVIEW_STORE env  3) workspace gforge.toml
// 4) user global config.toml  5) DefaultURI ("local://project").
func ResolveURI(in ResolveInput) string {
	if v := strings.TrimSpace(in.ExplicitURI); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GFORGE_REVIEW_STORE")); v != "" {
		return v
	}
	if v := strings.TrimSpace(in.WorkspaceURI); v != "" {
		return v
	}
	if cfg := LoadUserConfig(in.GlobalCfgPath); strings.TrimSpace(cfg.Review.Store) != "" {
		return strings.TrimSpace(cfg.Review.Store)
	}
	return DefaultURI
}

func recordKey(projectID, domainName, relAssetID string) string {
	return strings.TrimSpace(projectID) + "\x00" + strings.TrimSpace(domainName) + "\x00" + strings.TrimSpace(relAssetID)
}
