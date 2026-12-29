// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/GeWuYou/GForge/internal/domain"
)

// DeletePalette removes a managed palette spec and optional feedback sidecar from disk.
func DeletePalette(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid palette id %q", id), nil)
	}
	dir, err := resolvePalettesDir(root)
	if err != nil {
		return err
	}
	specPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	if err := removeRequiredFile(specPath, "palette not found: "+id); err != nil {
		return err
	}
	if fbPath, pErr := ResolveSafePath(root, filepath.Join(dir, id+".feedback.json")); pErr == nil {
		_ = os.Remove(fbPath)
	}
	return nil
}

// DeleteUIChrome removes a managed UI chrome spec from disk.
func DeleteUIChrome(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid ui-chrome id %q", id), nil)
	}
	dir, err := resolveUIChromeDir(root)
	if err != nil {
		return err
	}
	specPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	return removeRequiredFile(specPath, "ui-chrome not found: "+id)
}

// DeleteSprite removes a managed sprite PNG and companion *.sheet.json from disk.
func DeleteSprite(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid sprite id %q", id), nil)
	}
	dir, err := resolveSpritesDir(root)
	if err != nil {
		return err
	}
	pngPath, err := ResolveSafePath(root, filepath.Join(dir, id+".png"))
	if err != nil {
		return err
	}
	if err := removeRequiredFile(pngPath, "sprite not found: "+id); err != nil {
		return err
	}
	if metaPath, pErr := ResolveSafePath(root, filepath.Join(dir, id+".sheet.json")); pErr == nil {
		_ = os.Remove(metaPath)
	}
	return nil
}

// DeleteAudioPack removes a managed audio recipe pack from disk.
func DeleteAudioPack(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid audio pack id %q", id), nil)
	}
	dir, err := ResolveAudioDir(root)
	if err != nil {
		return err
	}
	specPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	return removeRequiredFile(specPath, "audio pack not found: "+id)
}

// DeletePortrait removes a managed live portrait rig spec from disk.
func DeletePortrait(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid portrait id %q", id), nil)
	}
	dir, err := ResolvePortraitsDir(root)
	if err != nil {
		return err
	}
	specPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	return removeRequiredFile(specPath, "portrait rig not found: "+id)
}

// DeleteVfxManifest removes a managed VFX preview manifest and its companion specimen directory if present.
func DeleteVfxManifest(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid vfx manifest id %q", id), nil)
	}
	dir, err := ResolveVfxDir(root)
	if err != nil {
		return err
	}
	manifestPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	if err := removeRequiredFile(manifestPath, "vfx manifest not found: "+id); err != nil {
		return err
	}
	if specimenDir, pErr := ResolveSafePath(root, filepath.Join(dir, id)); pErr == nil {
		if info, sErr := os.Stat(specimenDir); sErr == nil && info.IsDir() {
			_ = os.RemoveAll(specimenDir)
		}
	}
	return nil
}

// DeleteTrailerManifest removes a managed trailer deliverable manifest from disk.
func DeleteTrailerManifest(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid trailer manifest id %q", id), nil)
	}
	dir, err := ResolveTrailersDir(root)
	if err != nil {
		return err
	}
	manifestPath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	return removeRequiredFile(manifestPath, "trailer manifest not found: "+id)
}

func removeRequiredFile(absPath, notFoundMsg string) error {
	if err := os.Remove(absPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.NotFoundError(notFoundMsg, map[string]string{"path": absPath})
		}
		return err
	}
	return nil
}
