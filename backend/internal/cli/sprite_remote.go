// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
)

type remoteSpriteDetail struct {
	ID        string `json:"id"`
	FilePath  string `json:"filePath"`
	StudioURL string `json:"studioUrl"`
	Meta      struct {
		Cols       int `json:"cols"`
		Rows       int `json:"rows"`
		CellWidth  int `json:"cellWidth"`
		CellHeight int `json:"cellHeight"`
	} `json:"meta"`
	LayerAudit struct {
		Passed bool `json:"passed"`
	} `json:"layerAudit"`
}

func (rt *Runtime) runRemoteSpriteDetail(ctx context.Context, method, ep string, body any, jsonOut bool, printHuman func(remoteSpriteDetail) error) error {
	raw, err := rt.Remote.DoJSON(ctx, method, ep, body)
	if err != nil {
		return err
	}
	if jsonOut {
		return rt.writeFormattedRawJSON(raw)
	}
	var detail remoteSpriteDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return rt.writeFormattedRawJSON(raw)
	}
	return printHuman(detail)
}

func buildRemoteImportSpriteBody(in app.ImportSpriteInput) (map[string]any, error) {
	body := map[string]any{
		"createDelivery": in.CreateDelivery,
	}
	if in.ID != "" {
		body["id"] = in.ID
	}
	if in.Mode != "" {
		body["mode"] = in.Mode
	}
	if err := attachRemoteImageField(body, in.Path, "dataBase64", "path"); err != nil {
		return nil, err
	}
	if err := attachRemoteImageField(body, in.BlackPath, "blackBase64", "blackPath"); err != nil {
		return nil, err
	}
	if err := attachRemoteImageField(body, in.WhitePath, "whiteBase64", "whitePath"); err != nil {
		return nil, err
	}
	setOptionalImportSpriteParams(body, in)
	return body, nil
}

func setOptionalImportSpriteParams(body map[string]any, in app.ImportSpriteInput) {
	if in.Cols > 0 {
		body["cols"] = in.Cols
	}
	if in.Rows > 0 {
		body["rows"] = in.Rows
	}
	if in.TargetHeight > 0 {
		body["targetHeight"] = in.TargetHeight
	}
	if in.Pad > 0 {
		body["pad"] = in.Pad
	}
	if in.AnchorMode != "" {
		body["anchorMode"] = in.AnchorMode
	}
	if in.KeyColor != "" {
		body["keyColor"] = in.KeyColor
	}
	if in.KeyLow != 0 {
		body["keyLow"] = in.KeyLow
	}
	if in.KeyHigh != 0 {
		body["keyHigh"] = in.KeyHigh
	}
	if in.BleedPx != nil {
		body["bleedPx"] = *in.BleedPx
	}
}

func attachRemoteImageField(body map[string]any, rawPath, b64Key, pathKey string) error {
	if strings.TrimSpace(rawPath) == "" {
		return nil
	}
	b64, relPath, err := resolveRemoteImageArg(rawPath)
	if err != nil {
		return err
	}
	if b64 != "" {
		body[b64Key] = b64
	} else if relPath != "" {
		body[pathKey] = relPath
	}
	return nil
}

func buildRemoteAdjustSpriteBody(offsets map[string][2]int, excluded []string, bleed int) map[string]any {
	body := map[string]any{"bleedPx": bleed}
	if len(offsets) > 0 {
		remoteOffsets := make(map[string][]int, len(offsets))
		for k, v := range offsets {
			remoteOffsets[k] = []int{v[0], v[1]}
		}
		body["offsets"] = remoteOffsets
	}
	if len(excluded) > 0 {
		body["excluded"] = excluded
	}
	return body
}

func buildRemoteMirrorSpriteBody(sourceRow int, targetRow *int, targetName, flipMode string, bleed int) map[string]any {
	body := map[string]any{
		"sourceRow": sourceRow,
		"bleedPx":   bleed,
	}
	if targetRow != nil {
		body["targetRow"] = *targetRow
	}
	if strings.TrimSpace(targetName) != "" {
		body["targetName"] = targetName
	}
	if strings.TrimSpace(flipMode) != "" {
		body["flipMode"] = flipMode
	}
	return body
}
