// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
)

func (rt *Runtime) runVfx(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("vfx requires a subcommand: list|show|sample|audit")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runVfxList(ctx, rest)
	case "show":
		return rt.runVfxShow(ctx, rest)
	case "sample":
		return rt.runVfxSample(ctx, rest)
	case "audit":
		return rt.runVfxAudit(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "vfx", rest)
	case "rename":
		return rt.runLabRename(ctx, "vfx", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "vfx", rest)
	case "tag":
		return rt.runLabTag(ctx, "vfx", rest)
	default:
		return fmt.Errorf("unknown vfx subcommand %q", sub)
	}
}

func (rt *Runtime) runVfxList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("vfx list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var list app.MediaQAList
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/media-qa", url.PathEscape(ws)), nil, &list)
	} else {
		list, err = rt.App.ListMediaQA(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, list)
	}
	for _, v := range list.VfxManifests {
		_, _ = fmt.Fprintf(rt.Stdout, "  [vfx]     %-22s specimens=%d audit=%v  %s\n",
			v.ID, v.SpecimenCount, v.AuditPassed, v.StudioURL)
	}
	for _, t := range list.TrailerManifests {
		_, _ = fmt.Fprintf(rt.Stdout, "  [trailer] %-22s deliverables=%d  %s\n",
			t.ID, t.DeliverableCount, t.StudioURL)
	}
	return nil
}

func (rt *Runtime) runVfxShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("vfx show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "vfx show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.VfxManifestDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/media-qa/vfx/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetVfxManifest(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "VFX Manifest %s (%s) — %d specimens, audit passed=%v\nStudio: %s\n",
		detail.Manifest.ID, detail.Manifest.Name, len(detail.Manifest.Specimens), detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runVfxSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("vfx sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-vfx-preview", "VFX preview manifest ID")
	nameFlag := fs.String("name", "Starter VFX Craft Preview", "VFX preview manifest display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.VfxManifestDetail
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/media-qa/vfx/sample", url.PathEscape(ws)), map[string]any{
			"id":   *idFlag,
			"name": *nameFlag,
		}, &detail)
	} else {
		detail, err = rt.App.CreateSampleVfxManifest(ctx, ws, *idFlag, *nameFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample VFX manifest %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Manifest.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runVfxAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("vfx audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	bgRGBFlag := fs.String("bg-rgb", "18,22,30", "standalone specimen backdrop RGB (R,G,B)")
	catFlag := fs.String("category", mediaqa.CategoryUnit, "standalone specimen category: unit|structure|vfx|icon")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "vfx audit requires <id|preview_manifest.json|specimen.png>")
	if err != nil {
		return err
	}

	target := pos[0]
	if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
		return rt.runStandaloneVfxAudit(target, *bgRGBFlag, *catFlag, *jsonFlag, *noFailFlag)
	}

	ws := defaultWorkspaceArg(*wsFlag)
	var report mediaqa.VfxAuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/media-qa/vfx/%s/audit", url.PathEscape(ws), url.PathEscape(target)), nil, &report)
	} else {
		report, err = rt.App.AuditVfxManifest(ctx, ws, target)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "VFX Audit %s: passed=%v (pass=%d, fail=%d, advisory=%d)\n",
			report.ManifestID, report.Passed, report.PassCount, report.FailCount, report.AdvisoryCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "vfx")
}

func (rt *Runtime) runStandaloneVfxAudit(target, bgStr, category string, jsonOut, noFail bool) error {
	if strings.HasSuffix(strings.ToLower(target), ".png") {
		return rt.runStandaloneVfxPNGAudit(target, bgStr, category, jsonOut, noFail)
	}
	raw, err := os.ReadFile(target) //nolint:gosec // G304: explicit standalone CLI manifest path
	if err != nil {
		return err
	}
	var manifest mediaqa.VfxPreviewManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("parse vfx preview manifest: %w", err)
	}
	images := loadStandaloneVfxImages(filepath.Dir(target), manifest)
	report, err := mediaqa.AuditVfxManifest(manifest, images)
	if err != nil {
		return err
	}
	if jsonOut {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
		return auditExitError(report.Passed, noFail, "vfx")
	}
	if _, err := fmt.Fprintf(rt.Stdout, "VFX Manifest Audit %s: passed=%v (pass=%d, fail=%d, advisory=%d)\n",
		report.ManifestID, report.Passed, report.PassCount, report.FailCount, report.AdvisoryCount); err != nil {
		return err
	}
	return auditExitError(report.Passed, noFail, "vfx")
}

func (rt *Runtime) runStandaloneVfxPNGAudit(target, bgStr, category string, jsonOut, noFail bool) error {
	bgRGB, err := parseRGBTriplet(bgStr)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(target) //nolint:gosec // G304: explicit standalone CLI PNG path
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("decode %s: %w", target, err)
	}
	base := filepath.Base(target)
	key := strings.TrimSuffix(base, filepath.Ext(base))
	rep := mediaqa.AuditSpecimenPNG(img, mediaqa.VfxSpecimenSpec{
		Key:      key,
		Name:     key,
		Category: category,
		Path:     target,
	}, bgRGB, raw)
	if jsonOut {
		if err := writeJSON(rt.Stdout, rep); err != nil {
			return err
		}
		return auditExitError(rep.Passed, noFail, "vfx")
	}
	if _, err := fmt.Fprintf(rt.Stdout, "VFX Specimen %s: passed=%v (failures=%d, advisories=%d)\n",
		rep.Key, rep.Passed, len(rep.Failures), len(rep.Advisories)); err != nil {
		return err
	}
	return auditExitError(rep.Passed, noFail, "vfx")
}

func loadStandaloneVfxImages(baseDir string, manifest mediaqa.VfxPreviewManifest) map[string][]byte {
	images := make(map[string][]byte, len(manifest.Specimens))
	for _, spec := range manifest.Specimens {
		candidates := []string{
			filepath.Join(baseDir, manifest.ID, filepath.FromSlash(spec.Path)),
			filepath.Join(baseDir, filepath.FromSlash(spec.Path)),
		}
		for _, cand := range candidates {
			// #nosec G304 -- cand resolves companion specimen referenced by explicit CLI manifest.
			if b, err := os.ReadFile(cand); err == nil && len(b) > 0 {
				images[spec.Key] = b
				break
			}
		}
	}
	return images
}
