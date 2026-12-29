// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
)

func (rt *Runtime) runTrailer(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("trailer requires a subcommand: list|show|sample|audit|contact-sheet")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runTrailerList(ctx, rest)
	case "show":
		return rt.runTrailerShow(ctx, rest)
	case "sample":
		return rt.runTrailerSample(ctx, rest)
	case "audit":
		return rt.runTrailerAudit(ctx, rest)
	case "contact-sheet":
		return rt.runTrailerContactSheet(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "trailer", rest)
	case "rename":
		return rt.runLabRename(ctx, "trailer", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "trailer", rest)
	case "tag":
		return rt.runLabTag(ctx, "trailer", rest)
	default:
		return fmt.Errorf("unknown trailer subcommand %q", sub)
	}
}

func (rt *Runtime) runTrailerList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("trailer list", rt.JSONOut)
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
		return writeJSON(rt.Stdout, map[string]any{"trailerManifests": list.TrailerManifests})
	}
	for _, t := range list.TrailerManifests {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-22s deliverables=%d fails=%d  %s\n",
			t.ID, t.DeliverableCount, t.FailCount, t.StudioURL)
	}
	return nil
}

func (rt *Runtime) runTrailerShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("trailer show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "trailer show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TrailerManifestDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/media-qa/trailers/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetTrailerManifest(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Trailer Manifest %s (%s) — %d deliverables\nStudio: %s\n",
		detail.Manifest.ID, detail.Manifest.Name, len(detail.Manifest.Deliverables), detail.StudioURL)
	return err
}

func (rt *Runtime) runTrailerSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("trailer sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-trailer", "trailer manifest ID")
	nameFlag := fs.String("name", "Starter Game Trailer", "trailer manifest display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	detail, err := rt.App.CreateSampleTrailerManifest(ctx, defaultWorkspaceArg(*wsFlag), *idFlag, *nameFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample trailer manifest %s -> %s\nStudio: %s\n",
		detail.Manifest.ID, detail.FilePath, detail.StudioURL)
	return err
}

type trailerAuditFlags struct {
	workspace   string
	manifest    string
	file        string
	rawDir      string
	skipVolume  bool
	duration    float64
	durationTol float64
	width       int
	height      int
	fps         float64
	maxMB       float64
	minMeanDB   float64
	maxMeanDB   float64
	maxPeakDB   float64
	minWavPeak  float64
	jsonOut     bool
	noFail      bool
}

func (rt *Runtime) runTrailerAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("trailer audit", rt.JSONOut)
	var fl trailerAuditFlags
	fs.StringVar(&fl.workspace, "workspace", "", "workspace slug or path")
	fs.StringVar(&fl.manifest, "manifest", "", "standalone trailer manifest JSON path")
	fs.StringVar(&fl.file, "file", "", "standalone MP4 deliverable file path")
	fs.StringVar(&fl.rawDir, "raw-dir", "", "optional raw capture directory containing shot_meta.json")
	fs.BoolVar(&fl.skipVolume, "skip-volume", false, "skip ffmpeg volumedetect loudness check")
	fs.Float64Var(&fl.duration, "duration", 0, "expected duration in seconds (standalone --file)")
	fs.Float64Var(&fl.durationTol, "duration-tol", 0.25, "allowed duration drift in seconds")
	fs.IntVar(&fl.width, "width", 0, "expected video width (standalone --file)")
	fs.IntVar(&fl.height, "height", 0, "expected video height (standalone --file)")
	fs.Float64Var(&fl.fps, "fps", 0, "expected frame rate (standalone --file)")
	fs.Float64Var(&fl.maxMB, "max-mb", 0, "maximum deliverable size in MB (standalone --file)")
	fs.Float64Var(&fl.minMeanDB, "min-mean-db", -28.0, "minimum mean audio volume dB")
	fs.Float64Var(&fl.maxMeanDB, "max-mean-db", -10.0, "maximum mean audio volume dB")
	fs.Float64Var(&fl.maxPeakDB, "max-peak-db", -0.1, "maximum audio peak ceiling dB")
	fs.Float64Var(&fl.minWavPeak, "min-wav-peak", mediaqa.DefaultMinWavPeak, "minimum TRL005 raw WAV peak")
	fs.BoolVar(&fl.noFail, "no-fail", false, "exit 0 even when audit gates fail")

	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	fl.jsonOut = *jsonFlag

	if fl.manifest != "" || fl.file != "" || (fl.rawDir != "" && len(pos) == 0) {
		return rt.runStandaloneTrailerAudit(ctx, fl)
	}
	if len(pos) == 0 {
		return errors.New("trailer audit requires <id> or --manifest/--file/--raw-dir")
	}

	ws := defaultWorkspaceArg(fl.workspace)
	checkVol := !fl.skipVolume
	var report mediaqa.TrailerAuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/media-qa/trailers/%s/audit", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"checkVolume": checkVol,
			"durationTol": fl.durationTol,
			"minMeanDb":   fl.minMeanDB,
			"maxMeanDb":   fl.maxMeanDB,
			"maxPeakDb":   fl.maxPeakDB,
			"minWavPeak":  fl.minWavPeak,
			"rawDir":      fl.rawDir,
		}, &report)
	} else {
		report, err = rt.App.AuditTrailerManifest(ctx, ws, pos[0], app.AuditTrailerInput{
			CheckVolume: &checkVol,
			DurationTol: &fl.durationTol,
			MinMeanDB:   &fl.minMeanDB,
			MaxMeanDB:   &fl.maxMeanDB,
			MaxPeakDB:   &fl.maxPeakDB,
			MinWavPeak:  &fl.minWavPeak,
			RawDir:      fl.rawDir,
		})
	}
	if err != nil {
		return err
	}
	return rt.writeTrailerAuditOutput(report, fl.jsonOut, fl.noFail)
}

func (rt *Runtime) runStandaloneTrailerAudit(ctx context.Context, fl trailerAuditFlags) error {
	opts := mediaqa.DeliverableEvalOptions{
		DurationTol: fl.durationTol,
		MinMeanDB:   fl.minMeanDB,
		MaxMeanDB:   fl.maxMeanDB,
		MaxPeakDB:   fl.maxPeakDB,
		CheckVolume: !fl.skipVolume,
	}

	var shots []mediaqa.RawShotMeta
	if strings.TrimSpace(fl.rawDir) != "" {
		loaded, err := app.ScanRawShotMeta(fl.rawDir)
		if err != nil {
			shots = []mediaqa.RawShotMeta{}
		} else {
			shots = loaded
		}
	}

	if fl.manifest != "" {
		report, err := auditStandaloneTrailerManifest(ctx, fl.manifest, shots, opts, fl.minWavPeak)
		if err != nil {
			return err
		}
		return rt.writeTrailerAuditOutput(report, fl.jsonOut, fl.noFail)
	}
	if fl.file != "" {
		report := auditStandaloneTrailerFile(ctx, fl, shots, opts)
		return rt.writeTrailerAuditOutput(report, fl.jsonOut, fl.noFail)
	}

	findings := mediaqa.AuditRawShotMeta(shots, fl.minWavPeak)
	status := mediaqa.StatusPass
	if len(findings) > 0 {
		status = mediaqa.StatusFail
	}
	report := mediaqa.TrailerAuditReport{
		Status:          status,
		Passed:          len(findings) == 0,
		RawShotsChecked: len(shots),
		FailureCount:    len(findings),
		Deliverables:    map[string]mediaqa.ProbedMedia{},
		Findings:        findings,
	}
	return rt.writeTrailerAuditOutput(report, fl.jsonOut, fl.noFail)
}

func auditStandaloneTrailerManifest(
	ctx context.Context,
	manifestPath string,
	shots []mediaqa.RawShotMeta,
	opts mediaqa.DeliverableEvalOptions,
	minWavPeak float64,
) (mediaqa.TrailerAuditReport, error) {
	raw, err := os.ReadFile(manifestPath) //nolint:gosec // G304: explicit standalone CLI manifest path
	if err != nil {
		return mediaqa.TrailerAuditReport{}, err
	}
	var manifest mediaqa.TrailerManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return mediaqa.TrailerAuditReport{}, fmt.Errorf("parse trailer manifest: %w", err)
	}
	baseDir := filepath.Dir(manifestPath)
	probed := make(map[string]mediaqa.ProbedMedia, len(manifest.Deliverables))
	for variant, spec := range manifest.Deliverables {
		p := spec.Path
		if !filepath.IsAbs(p) {
			p = filepath.Join(baseDir, filepath.FromSlash(p))
		}
		if pm, pErr := adapters.ProbeMedia(ctx, p, opts.CheckVolume); pErr == nil {
			probed[variant] = pm
		}
	}
	if shots == nil && strings.TrimSpace(manifest.RawDir) != "" {
		rawDir := manifest.RawDir
		if !filepath.IsAbs(rawDir) {
			rawDir = filepath.Join(baseDir, filepath.FromSlash(rawDir))
		}
		loaded, _ := app.ScanRawShotMeta(rawDir)
		shots = loaded
	}
	return mediaqa.EvaluateTrailerManifest(manifest, probed, shots, opts, minWavPeak), nil
}

func auditStandaloneTrailerFile(
	ctx context.Context,
	fl trailerAuditFlags,
	shots []mediaqa.RawShotMeta,
	opts mediaqa.DeliverableEvalOptions,
) mediaqa.TrailerAuditReport {
	if fl.width > 0 {
		w := fl.width
		opts.ExpectedWidth = &w
	}
	if fl.height > 0 {
		h := fl.height
		opts.ExpectedHeight = &h
	}
	if fl.fps > 0 {
		f := fl.fps
		opts.ExpectedFPS = &f
	}
	if fl.duration > 0 {
		d := fl.duration
		opts.ExpectedDuration = &d
	}
	if fl.maxMB > 0 {
		m := fl.maxMB
		opts.MaxMB = &m
	}
	name := strings.TrimSuffix(filepath.Base(fl.file), filepath.Ext(fl.file))
	probedMap := make(map[string]mediaqa.ProbedMedia)
	var findings []mediaqa.TrailerFinding

	pm, err := adapters.ProbeMedia(ctx, fl.file, opts.CheckVolume)
	if err != nil {
		findings = append(findings, mediaqa.TrailerFinding{
			Gate:    mediaqa.GateTRL001,
			Target:  name,
			Status:  mediaqa.StatusFail,
			Message: err.Error(),
		})
	} else {
		probedMap[name] = pm
		findings = append(findings, mediaqa.EvaluateDeliverable(name, pm, opts)...)
	}
	if shots != nil {
		findings = append(findings, mediaqa.AuditRawShotMeta(shots, fl.minWavPeak)...)
	}
	status := mediaqa.StatusPass
	if len(findings) > 0 {
		status = mediaqa.StatusFail
	}
	return mediaqa.TrailerAuditReport{
		Status:              status,
		Passed:              len(findings) == 0,
		DeliverablesChecked: len(probedMap),
		RawShotsChecked:     len(shots),
		FailureCount:        len(findings),
		Deliverables:        probedMap,
		Findings:            findings,
	}
}

func (rt *Runtime) writeTrailerAuditOutput(report mediaqa.TrailerAuditReport, jsonOut, noFail bool) error {
	if jsonOut {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Trailer Audit: status=%s deliverables=%d rawShots=%d failures=%d\n",
			report.Status, report.DeliverablesChecked, report.RawShotsChecked, report.FailureCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, noFail, "trailer")
}

func (rt *Runtime) runTrailerContactSheet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("trailer contact-sheet", rt.JSONOut)
	outFlag := fs.String("out", "", "output PNG path")
	colsFlag := fs.Int("cols", 4, "tile grid columns")
	rowsFlag := fs.Int("rows", 3, "tile grid rows")
	pos, err := requirePositionals(fs, args, 1, "trailer contact-sheet requires <video.mp4> --out <sheet.png>")
	if err != nil {
		return err
	}
	if strings.TrimSpace(*outFlag) == "" {
		return errors.New("trailer contact-sheet requires --out <sheet.png>")
	}
	if err := adapters.GenerateContactSheet(ctx, pos[0], *outFlag, *colsFlag, *rowsFlag); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{
			"video": pos[0],
			"out":   *outFlag,
			"cols":  *colsFlag,
			"rows":  *rowsFlag,
		})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Wrote %dx%d contact sheet -> %s\n", *colsFlag, *rowsFlag, *outFlag)
	return err
}
