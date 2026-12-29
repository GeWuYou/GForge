// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
)

const maxAsepriteMultipartBytes int64 = 32 << 20

// ImportAsepriteSprite handles POST /api/v1/workspaces/{slug}/sprites/import-aseprite
// supporting both application/json (path or dataBase64) and multipart/form-data file upload.
func (s *Server) ImportAsepriteSprite(ctx context.Context, req generated.ImportAsepriteSpriteRequestObject) (generated.ImportAsepriteSpriteResponseObject, error) {
	reqCtx := requestContext(ctx)
	var in app.ImportAsepriteInput
	switch {
	case req.MultipartBody != nil:
		parsed, err := readAsepriteMultipart(req.MultipartBody, maxAsepriteMultipartBytes)
		if err != nil {
			return generated.ImportAsepriteSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		in = parsed
	case req.JSONBody != nil:
		b := *req.JSONBody
		in = app.ImportAsepriteInput{
			ID:             derefString(b.ID),
			Path:           derefString(b.Path),
			DataBase64:     derefString(b.DataBase64),
			Filename:       derefString(b.Filename),
			BleedPx:        b.BleedPx,
			CreateDelivery: derefBool(b.CreateDelivery),
		}
		if b.AnchorMode != nil {
			in.AnchorMode = string(*b.AnchorMode)
		}
		if err := s.jailOptionalWorkspacePaths(reqCtx, req.Slug, &in.Path); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return generated.ImportAsepriteSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
			}
			if isBadRequest(err) {
				return generated.ImportAsepriteSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
			}
			return nil, err
		}
	default:
		return generated.ImportAsepriteSprite400JSONResponse{
			BadRequestJSONResponse: badReq(domain.InvalidInputError("aseprite import body is required", nil)),
		}, nil
	}

	detail, err := s.app.ImportAsepriteSprite(reqCtx, req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ImportAsepriteSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ImportAsepriteSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ImportAsepriteSprite200JSONResponse(mapSpriteDetail(detail)), nil
}

// UpdateSpriteMeta handles PATCH /api/v1/workspaces/{slug}/sprites/{id}.
func (s *Server) UpdateSpriteMeta(ctx context.Context, req generated.UpdateSpriteMetaRequestObject) (generated.UpdateSpriteMetaResponseObject, error) {
	if req.Body == nil {
		return generated.UpdateSpriteMeta400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("sprite metadata patch body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, gErr := s.app.GetSprite(reqCtx, req.Slug, req.ID)
		if gErr != nil {
			return nil, gErr
		}
		return cur.Meta, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.UpdateSpriteMeta412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		if errors.Is(err, domain.ErrNotFound) {
			return generated.UpdateSpriteMeta404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}

	in := app.UpdateSpriteMetaInput{
		AnchorXRatio:   float32PtrToFloat64Ptr(req.Body.AnchorXRatio),
		BottomPadRatio: float32PtrToFloat64Ptr(req.Body.BottomPadRatio),
		FPS:            float32PtrToFloat64Ptr(req.Body.Fps),
	}
	if req.Body.AnchorMode != nil {
		in.AnchorMode = string(*req.Body.AnchorMode)
	}
	if req.Body.Animations != nil {
		in.Animations = *req.Body.Animations
	}
	if req.Body.FrameDurationsMs != nil {
		in.FrameDurationsMs = *req.Body.FrameDurationsMs
	}
	if req.Body.FrameEvents != nil {
		ev := unmapFrameEvents(req.Body.FrameEvents)
		in.FrameEvents = &ev
	}
	if req.Body.Hitboxes != nil {
		hb := unmapBoxRegions(req.Body.Hitboxes)
		in.Hitboxes = &hb
	}
	if req.Body.Hurtboxes != nil {
		hb := unmapBoxRegions(req.Body.Hurtboxes)
		in.Hurtboxes = &hb
	}
	if req.Body.Colliders != nil {
		cb := unmapBoxRegions(req.Body.Colliders)
		in.Colliders = &cb
	}

	detail, err := s.app.UpdateSpriteMeta(reqCtx, req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.UpdateSpriteMeta404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.UpdateSpriteMeta400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Meta)
	return generated.UpdateSpriteMeta200JSONResponse(mapSpriteDetail(detail)), nil
}

func readAsepriteMultipart(mr *multipart.Reader, maxBytes int64) (app.ImportAsepriteInput, error) {
	var in app.ImportAsepriteInput
	var gotFile bool
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return app.ImportAsepriteInput{}, domain.InvalidInputError(fmt.Sprintf("read multipart form: %v", err), nil)
		}
		name := strings.TrimSpace(part.FormName())
		switch name {
		case "id":
			raw, _ := io.ReadAll(io.LimitReader(part, 256))
			_ = part.Close()
			in.ID = strings.TrimSpace(string(raw))
		case "anchorMode":
			raw, _ := io.ReadAll(io.LimitReader(part, 64))
			_ = part.Close()
			in.AnchorMode = strings.TrimSpace(string(raw))
		case "bleedPx":
			raw, _ := io.ReadAll(io.LimitReader(part, 32))
			_ = part.Close()
			if v, pErr := strconv.Atoi(strings.TrimSpace(string(raw))); pErr == nil && v >= 0 {
				in.BleedPx = &v
			}
		case "createDelivery":
			raw, _ := io.ReadAll(io.LimitReader(part, 32))
			_ = part.Close()
			in.CreateDelivery = strings.EqualFold(strings.TrimSpace(string(raw)), "true")
		case "file":
			if gotFile {
				_ = part.Close()
				return app.ImportAsepriteInput{}, domain.InvalidInputError("multiple file parts are not permitted", nil)
			}
			data, rErr := io.ReadAll(io.LimitReader(part, maxBytes+1))
			_ = part.Close()
			if rErr != nil {
				return app.ImportAsepriteInput{}, domain.InvalidInputError(fmt.Sprintf("read uploaded aseprite file: %v", rErr), nil)
			}
			if len(data) == 0 {
				return app.ImportAsepriteInput{}, domain.InvalidInputError("uploaded aseprite file is empty", nil)
			}
			if int64(len(data)) > maxBytes {
				return app.ImportAsepriteInput{}, domain.InvalidInputError(fmt.Sprintf("uploaded aseprite file exceeds %d byte limit", maxBytes), nil)
			}
			in.RawBytes = data
			in.Filename = filepath.Base(strings.TrimSpace(part.FileName()))
			gotFile = true
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 4096))
			_ = part.Close()
		}
	}
	if !gotFile || len(in.RawBytes) == 0 {
		return app.ImportAsepriteInput{}, domain.InvalidInputError("multipart field 'file' with a non-empty .aseprite/.ase file is required", nil)
	}
	return in, nil
}

func mapFrameEvents(in []sprite.FrameEvent) *[]generated.SpriteFrameEvent {
	if len(in) == 0 {
		return nil
	}
	out := make([]generated.SpriteFrameEvent, 0, len(in))
	for _, ev := range in {
		item := generated.SpriteFrameEvent{
			Frame: ev.Frame,
			Name:  ev.Name,
			Tag:   ptrString(ev.Tag),
		}
		if len(ev.Payload) > 0 {
			cp := make(map[string]any, len(ev.Payload))
			for k, v := range ev.Payload {
				cp[k] = v
			}
			item.Payload = &cp
		}
		out = append(out, item)
	}
	return &out
}

func unmapFrameEvents(in *[]generated.SpriteFrameEvent) []sprite.FrameEvent {
	if in == nil {
		return nil
	}
	out := make([]sprite.FrameEvent, 0, len(*in))
	for _, ev := range *in {
		item := sprite.FrameEvent{
			Frame: ev.Frame,
			Name:  ev.Name,
			Tag:   derefString(ev.Tag),
		}
		if ev.Payload != nil && len(*ev.Payload) > 0 {
			cp := make(map[string]any, len(*ev.Payload))
			for k, v := range *ev.Payload {
				cp[k] = v
			}
			item.Payload = cp
		}
		out = append(out, item)
	}
	return out
}

func float32PtrToFloat64Ptr(p *float32) *float64 {
	if p == nil {
		return nil
	}
	v := float64(*p)
	return &v
}
