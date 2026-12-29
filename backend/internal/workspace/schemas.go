// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/schemas"
)

// Validator holds compiled embedded canonical JSON Schemas for GForge documents.
type Validator struct {
	workspace       *jsonschema.Schema
	workspaceV2     *jsonschema.Schema
	biomeTheme      *jsonschema.Schema
	feedback        *jsonschema.Schema
	pluginManifest  *jsonschema.Schema
	uiChrome        *jsonschema.Schema
	spriteSheet     *jsonschema.Schema
	audioRecipes    *jsonschema.Schema
	portraitRig     *jsonschema.Schema
	vfxPreview      *jsonschema.Schema
	trailerManifest *jsonschema.Schema
	reviewThread    *jsonschema.Schema
	tileset         *jsonschema.Schema
	typography      *jsonschema.Schema
	recipeGraph     *jsonschema.Schema
}

var (
	defaultValidatorOnce sync.Once
	defaultValidatorInst *Validator
	defaultValidatorErr  error
)

// NewValidator compiles (and caches) all embedded JSON Schemas.
func NewValidator() (*Validator, error) {
	defaultValidatorOnce.Do(func() {
		defaultValidatorInst, defaultValidatorErr = compileEmbeddedSchemas()
	})
	return defaultValidatorInst, defaultValidatorErr
}

func compileEmbeddedSchemas() (*Validator, error) {
	c := jsonschema.NewCompiler()
	c.AssertFormat()

	schemaFiles := []string{
		"files/workspace.v1.schema.json",
		"files/workspace.v2.schema.json",
		"files/biome-theme.v1.schema.json",
		"files/palette-feedback.v1.schema.json",
		"files/plugin-manifest.v1.schema.json",
		"files/ui-chrome.v1.schema.json",
		"files/sprite-sheet.v1.schema.json",
		"files/audio-recipes.v1.schema.json",
		"files/portrait-rig.v1.schema.json",
		"files/vfx-preview.v1.schema.json",
		"files/trailer-manifest.v1.schema.json",
		"files/review-thread.v1.schema.json",
		"files/tileset.v1.schema.json",
		"files/typography.v1.schema.json",
		"files/recipe-graph.v1.schema.json",
	}
	compiled := make(map[string]*jsonschema.Schema, len(schemaFiles))
	urls := make(map[string]string, len(schemaFiles))
	for _, f := range schemaFiles {
		raw, err := schemas.Files.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("read embedded schema %s: %w", f, err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("unmarshal embedded schema %s: %w", f, err)
		}
		url := "gforge://schemas/" + filepath.Base(f)
		if err := c.AddResource(url, doc); err != nil {
			return nil, fmt.Errorf("add schema resource %s: %w", f, err)
		}
		urls[f] = url
	}
	for _, f := range schemaFiles {
		sch, err := c.Compile(urls[f])
		if err != nil {
			return nil, fmt.Errorf("compile schema %s: %w", f, err)
		}
		compiled[f] = sch
	}

	return &Validator{
		workspace:       compiled["files/workspace.v1.schema.json"],
		workspaceV2:     compiled["files/workspace.v2.schema.json"],
		biomeTheme:      compiled["files/biome-theme.v1.schema.json"],
		feedback:        compiled["files/palette-feedback.v1.schema.json"],
		pluginManifest:  compiled["files/plugin-manifest.v1.schema.json"],
		uiChrome:        compiled["files/ui-chrome.v1.schema.json"],
		spriteSheet:     compiled["files/sprite-sheet.v1.schema.json"],
		audioRecipes:    compiled["files/audio-recipes.v1.schema.json"],
		portraitRig:     compiled["files/portrait-rig.v1.schema.json"],
		vfxPreview:      compiled["files/vfx-preview.v1.schema.json"],
		trailerManifest: compiled["files/trailer-manifest.v1.schema.json"],
		reviewThread:    compiled["files/review-thread.v1.schema.json"],
		tileset:         compiled["files/tileset.v1.schema.json"],
		typography:      compiled["files/typography.v1.schema.json"],
		recipeGraph:     compiled["files/recipe-graph.v1.schema.json"],
	}, nil
}

// ValidateWorkspace validates a workspace configuration value against workspace.v1 or workspace.v2 schema.
func (v *Validator) ValidateWorkspace(val any) error {
	version := 1
	switch typed := val.(type) {
	case Config:
		if typed.SchemaVersion > 0 {
			version = typed.SchemaVersion
		}
	case *Config:
		if typed != nil && typed.SchemaVersion > 0 {
			version = typed.SchemaVersion
		}
	default:
		if raw, err := json.Marshal(val); err == nil {
			var probe struct {
				SchemaVersion int `json:"schemaVersion"`
			}
			if json.Unmarshal(raw, &probe) == nil && probe.SchemaVersion > 0 {
				version = probe.SchemaVersion
			}
		}
	}
	if version == 2 {
		return validateWithSchema(v.workspaceV2, "workspace.v2", val)
	}
	return validateWithSchema(v.workspace, "workspace.v1", val)
}

// ValidateBiomeTheme validates a biome theme spec against biome-theme.v1.schema.json.
func (v *Validator) ValidateBiomeTheme(val any) error {
	return validateWithSchema(v.biomeTheme, "biome-theme.v1", val)
}

// ValidateFeedback validates a palette feedback value against palette-feedback.v1.schema.json.
func (v *Validator) ValidateFeedback(val any) error {
	return validateWithSchema(v.feedback, "palette-feedback.v1", val)
}

// ValidatePluginManifest validates a plugin manifest value against plugin-manifest.v1.schema.json.
func (v *Validator) ValidatePluginManifest(val any) error {
	return validateWithSchema(v.pluginManifest, "plugin-manifest.v1", val)
}

// ValidateUIChrome validates a UI chrome spec against ui-chrome.v1.schema.json.
func (v *Validator) ValidateUIChrome(val any) error {
	return validateWithSchema(v.uiChrome, "ui-chrome.v1", val)
}

// ValidateSpriteSheet validates a sprite sheet metadata value against sprite-sheet.v1.schema.json.
func (v *Validator) ValidateSpriteSheet(val any) error {
	return validateWithSchema(v.spriteSheet, "sprite-sheet.v1", val)
}

// ValidateAudioPack validates an audio recipe pack against audio-recipes.v1.schema.json.
func (v *Validator) ValidateAudioPack(val any) error {
	return validateWithSchema(v.audioRecipes, "audio-recipes.v1", val)
}

// ValidatePortraitRig validates a portrait rig spec against portrait-rig.v1.schema.json.
func (v *Validator) ValidatePortraitRig(val any) error {
	return validateWithSchema(v.portraitRig, "portrait-rig.v1", val)
}

// ValidateVfxManifest validates a VFX preview manifest against vfx-preview.v1.schema.json.
func (v *Validator) ValidateVfxManifest(val any) error {
	return validateWithSchema(v.vfxPreview, "vfx-preview.v1", val)
}

// ValidateTrailerManifest validates a trailer manifest against trailer-manifest.v1.schema.json.
func (v *Validator) ValidateTrailerManifest(val any) error {
	return validateWithSchema(v.trailerManifest, "trailer-manifest.v1", val)
}

// ValidateReviewThread validates a review thread payload against review-thread.v1.schema.json.
func (v *Validator) ValidateReviewThread(val any) error {
	return validateWithSchema(v.reviewThread, "review-thread.v1", val)
}

// ValidateTileset validates a tileset spec against tileset.v1.schema.json.
func (v *Validator) ValidateTileset(val any) error {
	return validateWithSchema(v.tileset, "tileset.v1", val)
}

// ValidateTypography validates a typography spec against typography.v1.schema.json.
func (v *Validator) ValidateTypography(val any) error {
	return validateWithSchema(v.typography, "typography.v1", val)
}

// ValidateRecipeGraph validates a non-destructive recipe transform graph against recipe-graph.v1.schema.json.
func (v *Validator) ValidateRecipeGraph(val any) error {
	return validateWithSchema(v.recipeGraph, "recipe-graph.v1", val)
}

func validateWithSchema(sch *jsonschema.Schema, label string, val any) error {
	var raw []byte
	switch typed := val.(type) {
	case []byte:
		raw = typed
	default:
		var err error
		raw, err = json.Marshal(val)
		if err != nil {
			return domain.SchemaValidationError(fmt.Sprintf("marshal %s failed", label), err)
		}
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return domain.SchemaValidationError(fmt.Sprintf("invalid json for %s", label), err)
	}
	if err := sch.Validate(inst); err != nil {
		return domain.SchemaValidationError(fmt.Sprintf("%s schema validation failed", label), err)
	}
	return nil
}

// ListEmbeddedSchemas returns the sorted canonical schema names available via ReadEmbeddedSchema.
func ListEmbeddedSchemas() []string {
	return []string{
		"workspace.v1",
		"workspace.v2",
		"biome-theme.v1",
		"palette-feedback.v1",
		"plugin-manifest.v1",
		"ui-chrome.v1",
		"sprite-sheet.v1",
		"audio-recipes.v1",
		"portrait-rig.v1",
		"vfx-preview.v1",
		"trailer-manifest.v1",
		"review-thread.v1",
		"tileset.v1",
		"typography.v1",
		"recipe-graph.v1",
	}
}

// ReadEmbeddedSchema returns the raw JSON Schema bytes for a short name (e.g. "workspace.v2")
// or full filename (e.g. "workspace.v2.schema.json").
func ReadEmbeddedSchema(name string) ([]byte, error) {
	clean := filepath.Base(name)
	if !bytes.HasSuffix([]byte(clean), []byte(".schema.json")) {
		clean += ".schema.json"
	}
	raw, err := schemas.Files.ReadFile("files/" + clean)
	if err != nil {
		return nil, domain.NotFoundError("unknown schema: "+name, map[string]string{"schema": name})
	}
	return raw, nil
}
