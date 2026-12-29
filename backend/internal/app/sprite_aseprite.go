// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const maxAsepriteUploadBytes = 32 << 20

// ImportAsepriteInput configures native pure-Go .aseprite / .ase binary ingestion.
type ImportAsepriteInput struct {
	ID             string
	Path           string
	DataBase64     string
	RawBytes       []byte
	Filename       string
	BleedPx        *int
	AnchorMode     string
	CreateDelivery bool
}

// UpdateSpriteMetaInput updates non-pixel sprite metadata (boxes, pivot, FPS, animations,
// frameDurationsMs, frameEvents) without altering sprite PNG pixel buffers.
type UpdateSpriteMetaInput struct {
	AnchorXRatio     *float64
	BottomPadRatio   *float64
	AnchorMode       string
	FPS              *float64
	Animations       map[string]int
	FrameDurationsMs map[string]int
	FrameEvents      *[]sprite.FrameEvent
	Hitboxes         *[]sprite.BoxRegion
	Hurtboxes        *[]sprite.BoxRegion
	Colliders        *[]sprite.BoxRegion
}

// ImportAsepriteSprite parses a native .aseprite / .ase binary file in pure Go, composites visible
// layers per frame into an aligned RGBA sprite sheet with tags, per-frame durationMs, and slices,
// persists it into the workspace, runs layer/walk audits, and publishes SSE updates.
func (a *App) ImportAsepriteSprite(ctx context.Context, slugOrPath string, in ImportAsepriteInput) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	raw, srcName, err := readAsepriteBytes(ctx, ws.Path, in)
	if err != nil {
		return SpriteDetail{}, err
	}
	id := normalizeSpriteID(in.ID, "")
	if id == "" && srcName != "" {
		base := strings.TrimSuffix(filepath.Base(srcName), filepath.Ext(srcName))
		id = normalizeSpriteID(base, "")
	}
	if id == "" {
		id = "aseprite-sprite"
	}

	doc, err := sprite.ParseAseprite(raw)
	if err != nil {
		return SpriteDetail{}, err
	}
	bleed := 0
	if in.BleedPx != nil && *in.BleedPx > 0 {
		bleed = *in.BleedPx
	}
	sheet, meta, err := sprite.AsepriteToSpriteSheet(doc, sprite.AsepriteImportOptions{
		BleedPx:    bleed,
		AnchorMode: strings.TrimSpace(in.AnchorMode),
	})
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, err := sprite.EncodePNG(sheet)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("encode aseprite sheet png: %v", err), nil)
	}
	pngPath, _, err := workspace.SaveSprite(ws.Path, id, pngBytes, meta)
	if err != nil {
		return SpriteDetail{}, err
	}

	detail, err := a.buildSpriteDetail(ctx, ws, id, pngBytes, meta, pngPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	a.recordSpriteAudit(ctx, ws.Slug, SpriteAuditResult{
		ID:         id,
		Passed:     spriteAuditPassed(detail.LayerAudit, detail.WalkAudit),
		LayerAudit: detail.LayerAudit,
		WalkAudit:  detail.WalkAudit,
	})

	topics := []realtime.Topic{realtime.TopicSprite, realtime.TopicWorkspace}
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainSprite,
			TargetID:      id,
			Title:         fmt.Sprintf("Aseprite Import: %s", id),
			Summary:       fmt.Sprintf("%d frame(s), %d tag(s), %dx%d sheet", len(doc.Frames), len(doc.Tags), meta.Cols, meta.Rows),
			ArtifactPaths: []string{pngPath},
		}); dErr == nil {
			detail.Delivery = &deliv
			topics = append(topics, realtime.TopicDelivery)
		}
	}
	a.PublishTopics(ctx, topics...)
	return detail, nil
}

// UpdateSpriteMeta persists edits to hitboxes, hurtboxes, colliders, pivot, FPS, animations,
// frameDurationsMs, and frameEvents cleanly without mutating the underlying PNG pixels.
func (a *App) UpdateSpriteMeta(ctx context.Context, slugOrPath, id string, in UpdateSpriteMetaInput) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, meta, _, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return SpriteDetail{}, err
	}
	if err := applySpriteMetaPatch(&meta, in); err != nil {
		return SpriteDetail{}, err
	}
	pngPath, _, err := workspace.SaveSprite(ws.Path, id, pngBytes, meta)
	if err != nil {
		return SpriteDetail{}, err
	}
	detail, err := a.buildSpriteDetail(ctx, ws, id, pngBytes, meta, pngPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	a.PublishTopics(ctx, realtime.TopicSprite)
	return detail, nil
}

func applySpriteMetaPatch(meta *sprite.SheetMeta, in UpdateSpriteMetaInput) error {
	if err := applySpriteMetaScalars(meta, in); err != nil {
		return err
	}
	if err := applySpriteMetaMaps(meta, in); err != nil {
		return err
	}
	if in.FrameEvents != nil {
		meta.FrameEvents = append([]sprite.FrameEvent(nil), (*in.FrameEvents)...)
	}
	if in.Hitboxes != nil {
		meta.Hitboxes = append([]sprite.BoxRegion(nil), (*in.Hitboxes)...)
	}
	if in.Hurtboxes != nil {
		meta.Hurtboxes = append([]sprite.BoxRegion(nil), (*in.Hurtboxes)...)
	}
	if in.Colliders != nil {
		meta.Colliders = append([]sprite.BoxRegion(nil), (*in.Colliders)...)
	}
	return nil
}

func applySpriteMetaScalars(meta *sprite.SheetMeta, in UpdateSpriteMetaInput) error {
	if in.AnchorXRatio != nil {
		if *in.AnchorXRatio < 0 || *in.AnchorXRatio > 1 {
			return domain.InvalidInputError("anchorXRatio must be within [0, 1]", nil)
		}
		meta.AnchorXRatio = *in.AnchorXRatio
	}
	if in.BottomPadRatio != nil {
		if *in.BottomPadRatio < 0 {
			return domain.InvalidInputError("bottomPadRatio must be >= 0", nil)
		}
		meta.BottomPadRatio = *in.BottomPadRatio
	}
	if am := strings.TrimSpace(in.AnchorMode); am != "" {
		if am != sprite.AnchorModeFoot && am != sprite.AnchorModeCenter {
			return domain.InvalidInputError("anchorMode must be 'foot' or 'center'", nil)
		}
		meta.AnchorMode = am
	}
	if in.FPS != nil {
		if *in.FPS < 0 {
			return domain.InvalidInputError("fps must be >= 0", nil)
		}
		meta.FPS = *in.FPS
	}
	return nil
}

func applySpriteMetaMaps(meta *sprite.SheetMeta, in UpdateSpriteMetaInput) error {
	if in.Animations != nil {
		cp := make(map[string]int, len(in.Animations))
		for k, v := range in.Animations {
			if v < 0 || v >= meta.Rows {
				return domain.InvalidInputError(fmt.Sprintf("animation %q row %d out of range [0, %d)", k, v, meta.Rows), nil)
			}
			cp[k] = v
		}
		meta.Animations = cp
	}
	if in.FrameDurationsMs != nil {
		cp := make(map[string]int, len(in.FrameDurationsMs))
		for k, v := range in.FrameDurationsMs {
			if v < 1 {
				return domain.InvalidInputError(fmt.Sprintf("frame duration for %q must be >= 1ms", k), nil)
			}
			cp[k] = v
		}
		meta.FrameDurationsMs = cp
	}
	return nil
}

func readAsepriteBytes(ctx context.Context, wsPath string, in ImportAsepriteInput) ([]byte, string, error) {
	if len(in.RawBytes) > 0 {
		if len(in.RawBytes) > maxAsepriteUploadBytes {
			return nil, "", domain.InvalidInputError("aseprite file exceeds 32 MiB limit", nil)
		}
		return in.RawBytes, in.Filename, nil
	}
	if strings.TrimSpace(in.DataBase64) != "" {
		payload := strings.TrimSpace(in.DataBase64)
		if comma := strings.Index(payload, ","); strings.HasPrefix(payload, "data:") && comma > 0 {
			payload = payload[comma+1:]
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
		if err != nil {
			return nil, "", domain.InvalidInputError("invalid base64 aseprite payload", nil)
		}
		if len(decoded) > maxAsepriteUploadBytes {
			return nil, "", domain.InvalidInputError("aseprite file exceeds 32 MiB limit", nil)
		}
		return decoded, in.Filename, nil
	}
	rawPath := strings.TrimSpace(in.Path)
	if rawPath == "" {
		return nil, "", domain.InvalidInputError("aseprite import requires path, dataBase64, or multipart file upload", nil)
	}
	safePath, err := resolveWorkspaceOrLocalPath(ctx, wsPath, rawPath)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(safePath)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read aseprite file %q: %v", rawPath, err), nil)
	}
	if info.Size() > maxAsepriteUploadBytes {
		return nil, "", domain.InvalidInputError("aseprite file exceeds 32 MiB limit", nil)
	}
	// #nosec G304 -- safePath is validated via jailPathForContext.
	data, err := os.ReadFile(safePath)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read aseprite file %q: %v", rawPath, err), nil)
	}
	return data, filepath.Base(safePath), nil
}
