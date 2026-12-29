// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

type unityChromePlate struct {
	PlateID        string  `json:"plateId"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	State          string  `json:"state"`
	TextureFile    string  `json:"textureFile"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	SpriteBorder   [4]int  `json:"spriteBorder"` // left, bottom, right, top (Unity order)
	ContentPadding Margins `json:"contentPadding"`
}

type unityChromeAsset struct {
	SchemaVersion int                `json:"schemaVersion"`
	AssetType     string             `json:"assetType"`
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	RampHex       [7]string          `json:"rampHex"`
	BackdropHex   string             `json:"backdropHex"`
	Plates        []unityChromePlate `json:"plates"`
}

func compileUnityArtifacts(spec ChromeSpec, ramp [7]string) ([]ExportArtifact, error) {
	asset := unityChromeAsset{
		SchemaVersion: 1,
		AssetType:     "GForge.UIChromeThemeScriptableObject",
		ID:            spec.ID,
		Name:          spec.Name,
		RampHex:       ramp,
		BackdropHex:   spec.BackdropHex,
		Plates:        make([]unityChromePlate, 0, len(spec.Plates)*2),
	}
	for _, plate := range spec.Plates {
		for _, state := range plate.States {
			asset.Plates = append(asset.Plates, unityChromePlate{
				PlateID:        plate.ID,
				Name:           plate.Name,
				Kind:           plate.Kind,
				State:          state,
				TextureFile:    fmt.Sprintf("%s_%s.png", plate.ID, state),
				Width:          plate.Width,
				Height:         plate.Height,
				SpriteBorder:   [4]int{plate.Margins.Left, plate.Margins.Bottom, plate.Margins.Right, plate.Margins.Top},
				ContentPadding: plate.ContentMargins,
			})
		}
	}
	raw, err := json.MarshalIndent(asset, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal unity chrome asset: %w", err)
	}
	rel := path.Join(spec.ID, "unity", spec.ID+".uichrome.asset.json")
	return []ExportArtifact{newArtifact(TargetUnity, "all", "all", rel, append(raw, '\n'))}, nil
}

type unrealSlateBrushRow struct {
	Name        string  `json:"Name"`
	PlateID     string  `json:"PlateId"`
	State       string  `json:"State"`
	Kind        string  `json:"Kind"`
	TexturePath string  `json:"TexturePath"`
	ImageSizeX  int     `json:"ImageSizeX"`
	ImageSizeY  int     `json:"ImageSizeY"`
	MarginLeft  float64 `json:"MarginLeft"`
	MarginTop   float64 `json:"MarginTop"`
	MarginRight float64 `json:"MarginRight"`
	MarginBot   float64 `json:"MarginBottom"`
	DrawAs      string  `json:"DrawAs"`
}

func compileUnrealArtifacts(spec ChromeSpec, _ [7]string) ([]ExportArtifact, error) {
	rows := make([]unrealSlateBrushRow, 0, len(spec.Plates)*2)
	for _, plate := range spec.Plates {
		w := float64(max(1, plate.Width))
		h := float64(max(1, plate.Height))
		for _, state := range plate.States {
			rows = append(rows, unrealSlateBrushRow{
				Name:        fmt.Sprintf("%s_%s", plate.ID, state),
				PlateID:     plate.ID,
				State:       state,
				Kind:        plate.Kind,
				TexturePath: fmt.Sprintf("/Game/UI/Chrome/%s/%s_%s", spec.ID, plate.ID, state),
				ImageSizeX:  plate.Width,
				ImageSizeY:  plate.Height,
				MarginLeft:  float64(plate.Margins.Left) / w,
				MarginTop:   float64(plate.Margins.Top) / h,
				MarginRight: float64(plate.Margins.Right) / w,
				MarginBot:   float64(plate.Margins.Bottom) / h,
				DrawAs:      "Box",
			})
		}
	}
	raw, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal unreal slate datatable: %w", err)
	}
	rel := path.Join(spec.ID, "unreal", fmt.Sprintf("DT_%s_SlateChrome.json", spec.ID))
	return []ExportArtifact{newArtifact(TargetUnreal, "all", "all", rel, append(raw, '\n'))}, nil
}

func compileCSSArtifacts(spec ChromeSpec, ramp [7]string) []ExportArtifact {
	var sb strings.Builder
	fmt.Fprintf(&sb, "/* Generated deterministically by GForge — UI Chrome %s (%s) */\n", spec.ID, spec.Name)
	sb.WriteString(":root {\n")
	fmt.Fprintf(&sb, "  --gf-chrome-%s-backdrop: %s;\n", spec.ID, spec.BackdropHex)
	for i, hex := range ramp {
		fmt.Fprintf(&sb, "  --gf-chrome-%s-ramp-%d: %s;\n", spec.ID, i, hex)
	}
	for _, plate := range spec.Plates {
		pKey := strings.ReplaceAll(strings.ToLower(plate.ID), "_", "-")
		fmt.Fprintf(&sb, "  --gf-plate-%s-slice: %dpx %dpx %dpx %dpx;\n",
			pKey, plate.Margins.Top, plate.Margins.Right, plate.Margins.Bottom, plate.Margins.Left)
		fmt.Fprintf(&sb, "  --gf-plate-%s-padding: %dpx %dpx %dpx %dpx;\n",
			pKey, plate.ContentMargins.Top, plate.ContentMargins.Right, plate.ContentMargins.Bottom, plate.ContentMargins.Left)
	}
	sb.WriteString("}\n")
	rel := path.Join(spec.ID, "css", spec.ID+"_chrome.css")
	return []ExportArtifact{newArtifact(TargetCSS, "all", "all", rel, []byte(sb.String()))}
}
