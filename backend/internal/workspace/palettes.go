// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/schemas"
)

var validPaletteIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Validator holds compiled embedded canonical JSON Schemas for GForge v1 documents.
type Validator struct {
	workspace      *jsonschema.Schema
	biomeTheme     *jsonschema.Schema
	feedback       *jsonschema.Schema
	pluginManifest *jsonschema.Schema
	uiChrome       *jsonschema.Schema
	spriteSheet    *jsonschema.Schema
}

var (
	defaultValidatorOnce sync.Once
	defaultValidatorInst *Validator
	defaultValidatorErr  error
)

// NewValidator compiles (and caches) all embedded v1 JSON Schemas.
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
		"files/biome-theme.v1.schema.json",
		"files/palette-feedback.v1.schema.json",
		"files/plugin-manifest.v1.schema.json",
		"files/ui-chrome.v1.schema.json",
		"files/sprite-sheet.v1.schema.json",
	}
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

	ws, err := c.Compile(urls["files/workspace.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile workspace schema: %w", err)
	}
	bt, err := c.Compile(urls["files/biome-theme.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile biome-theme schema: %w", err)
	}
	fb, err := c.Compile(urls["files/palette-feedback.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile palette-feedback schema: %w", err)
	}
	pm, err := c.Compile(urls["files/plugin-manifest.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile plugin-manifest schema: %w", err)
	}
	uc, err := c.Compile(urls["files/ui-chrome.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile ui-chrome schema: %w", err)
	}
	ss, err := c.Compile(urls["files/sprite-sheet.v1.schema.json"])
	if err != nil {
		return nil, fmt.Errorf("compile sprite-sheet schema: %w", err)
	}
	return &Validator{
		workspace:      ws,
		biomeTheme:     bt,
		feedback:       fb,
		pluginManifest: pm,
		uiChrome:       uc,
		spriteSheet:    ss,
	}, nil
}

// ValidateWorkspace validates a workspace configuration value against workspace.v1.schema.json.
func (v *Validator) ValidateWorkspace(val any) error {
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

// PaletteFileInfo summarizes a valid biome theme JSON file discovered inside a workspace.
type PaletteFileInfo struct {
	ID           string
	Name         string
	StyleProfile string
	BiomeCount   int
	FilePath     string
	Spec         palette.BiomeThemeSpec
}

// WrittenArtifact describes a compiled export file persisted to disk with its SHA-256 digest.
type WrittenArtifact struct {
	Target  string `json:"target"`
	BiomeID string `json:"biomeId,omitempty"`
	PlateID string `json:"plateId,omitempty"`
	State   string `json:"state,omitempty"`
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Bytes   int    `json:"bytes"`
}

// ListPalettes scans the workspace palettes directory for valid biome theme JSON files.
func ListPalettes(root string) ([]PaletteFileInfo, error) {
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(palettesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []PaletteFileInfo{}, nil
		}
		return nil, fmt.Errorf("read palettes dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, err
	}
	out := make([]PaletteFileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".feedback.json") {
			continue
		}
		fullPath, err := ResolveSafePath(root, filepath.Join(palettesDir, name))
		if err != nil {
			return nil, err
		}
		spec, err := readAndValidatePalette(fullPath, validator)
		if err != nil {
			return nil, err
		}
		out = append(out, PaletteFileInfo{
			ID:           spec.ID,
			Name:         spec.Name,
			StyleProfile: spec.StyleProfile,
			BiomeCount:   len(spec.Biomes),
			FilePath:     fullPath,
			Spec:         spec,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// LoadPalette reads and schema-validates a single biome theme spec by ID.
func LoadPalette(root, id string) (palette.BiomeThemeSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return palette.BiomeThemeSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid palette id %q", id), nil)
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, id+".json"))
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	spec, err := readAndValidatePalette(filePath, validator)
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	return spec, filePath, nil
}

// SavePalette validates and atomically writes a biome theme spec to <palettes>/<spec.ID>.json.
func SavePalette(root string, spec palette.BiomeThemeSpec) (string, error) {
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateBiomeTheme(spec); err != nil {
		return "", err
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal palette %q: %w", spec.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write palette %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// LoadFeedback reads and schema-validates <palettes>/<paletteID>.feedback.json.
func LoadFeedback(root, paletteID string) (palette.Feedback, error) {
	if !validPaletteIDPattern.MatchString(paletteID) {
		return palette.Feedback{}, domain.InvalidInputError(fmt.Sprintf("invalid palette id %q", paletteID), nil)
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return palette.Feedback{}, err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, paletteID+".feedback.json"))
	if err != nil {
		return palette.Feedback{}, err
	}
	// #nosec G304 -- filePath is strictly jailed within root via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return palette.Feedback{}, domain.NotFoundError("palette feedback not found", map[string]string{"paletteId": paletteID})
		}
		return palette.Feedback{}, fmt.Errorf("read feedback: %w", err)
	}
	validator, err := NewValidator()
	if err != nil {
		return palette.Feedback{}, err
	}
	if err := validator.ValidateFeedback(raw); err != nil {
		return palette.Feedback{}, err
	}
	var fb palette.Feedback
	if err := json.Unmarshal(raw, &fb); err != nil {
		return palette.Feedback{}, domain.InvalidInputError(fmt.Sprintf("unmarshal feedback: %v", err), nil)
	}
	return fb, nil
}

// SaveFeedback validates and atomically writes <palettes>/<fb.PaletteID>.feedback.json.
func SaveFeedback(root string, fb palette.Feedback) (string, error) {
	if fb.SchemaVersion == 0 {
		fb.SchemaVersion = 1
	}
	if fb.UpdatedAt == "" {
		fb.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateFeedback(fb); err != nil {
		return "", err
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, fb.PaletteID+".feedback.json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(fb, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal feedback: %w", err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write feedback: %w", err)
	}
	return filePath, nil
}

// WriteExports atomically persists compiled palette export artifacts inside root/outDir
// and updates <root>/SOURCE.md with deterministic SHA-256 provenance entries.
func WriteExports(root, outDir string, artifacts []palette.ExportArtifact) ([]WrittenArtifact, string, error) {
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		cfg, err := LoadConfig(root)
		if err != nil {
			return nil, "", err
		}
		targetDir = cfg.Paths.Exports
	}
	absOutDir, err := ResolveSafePath(root, targetDir)
	if err != nil {
		return nil, "", err
	}

	written := make([]WrittenArtifact, 0, len(artifacts))
	for _, art := range artifacts {
		destPath, err := ResolveSafePath(root, filepath.Join(absOutDir, filepath.FromSlash(art.RelPath)))
		if err != nil {
			return nil, "", err
		}
		if err := AtomicWriteFile(destPath, art.Data, 0o600); err != nil {
			return nil, "", fmt.Errorf("write export %q: %w", art.RelPath, err)
		}
		written = append(written, WrittenArtifact{
			Target:  art.Target,
			BiomeID: art.BiomeID,
			Path:    destPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
	}
	provPath, err := UpdateProvenance(root, "palette-exports", artifacts)
	if err != nil {
		return nil, "", err
	}
	return written, provPath, nil
}

func resolvePalettesDir(root string) (string, error) {
	cfg, err := LoadConfig(root)
	if err != nil {
		return "", err
	}
	return ResolveSafePath(root, cfg.Paths.Palettes)
}

func readAndValidatePalette(filePath string, validator *Validator) (palette.BiomeThemeSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return palette.BiomeThemeSpec{}, domain.NotFoundError("palette file not found", map[string]string{"path": filePath})
		}
		return palette.BiomeThemeSpec{}, fmt.Errorf("read palette: %w", err)
	}
	if err := validator.ValidateBiomeTheme(raw); err != nil {
		return palette.BiomeThemeSpec{}, err
	}
	var spec palette.BiomeThemeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return palette.BiomeThemeSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal palette: %v", err), nil)
	}
	return spec, nil
}
