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
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/audio"
)

func (rt *Runtime) runAudio(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("audio requires a subcommand: list|show|sample|save|audit|export|render")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runAudioList(ctx, rest)
	case "show":
		return rt.runAudioShow(ctx, rest)
	case "sample":
		return rt.runAudioSample(ctx, rest)
	case "save":
		return rt.runAudioSave(ctx, rest)
	case "audit":
		return rt.runAudioAudit(ctx, rest)
	case "export":
		return rt.runAudioExport(ctx, rest)
	case "render":
		return rt.runAudioRender(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "audio", rest)
	case "rename":
		return rt.runLabRename(ctx, "audio", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "audio", rest)
	case "tag":
		return rt.runLabTag(ctx, "audio", rest)
	default:
		return fmt.Errorf("unknown audio subcommand %q", sub)
	}
}

func (rt *Runtime) runAudioList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.AudioPackSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			AudioPacks []app.AudioPackSummary `json:"audioPacks"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/audio", url.PathEscape(ws)), nil, &resp)
		items = resp.AudioPacks
	} else {
		items, err = rt.App.ListAudioPacks(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"audioPacks": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s cues=%d sr=%dHz audit=%v  %s\n",
			it.ID, it.CueCount, it.SampleRate, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runAudioShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "audio show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.AudioPackDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/audio/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetAudioPack(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Audio Pack %s (%s) — %d cues, %d variants, audit passed=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, len(detail.Spec.Cues), len(detail.Variants), detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runAudioSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-sfx", "audio pack ID")
	nameFlag := fs.String("name", "Starter SFX Pack", "audio pack display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	detail, err := rt.App.CreateSampleAudioPack(ctx, defaultWorkspaceArg(*wsFlag), *idFlag, *nameFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample audio pack %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runAudioSave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional audio pack ID override")
	pos, err := requirePositionals(fs, args, 1, "audio save requires <recipes.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file path argument
	if err != nil {
		return err
	}
	var spec audio.AudioRecipePack
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse audio recipe pack: %w", err)
	}
	id := *idFlag
	if id == "" {
		id = spec.ID
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.AudioPackDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/audio/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SaveAudioPack(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runAudioAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	manifestFlag := fs.String("manifest", "", "optional audio_manifest.json path for standalone WAV audit")
	beatsFlag := fs.String("vfx-beats", "", "optional JSON mapping cueId -> beat peak timestamp (ms)")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "audio audit requires <id-or-audio-dir>")
	if err != nil {
		return err
	}
	beats, err := loadOptionalVfxBeats(*beatsFlag)
	if err != nil {
		return err
	}

	target := pos[0]
	if info, statErr := os.Stat(target); statErr == nil {
		return rt.runStandaloneAudioAudit(target, info.IsDir(), *manifestFlag, beats, *jsonFlag, *noFailFlag)
	}

	ws := defaultWorkspaceArg(*wsFlag)
	var report audio.PackAuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/audio/%s/audit", url.PathEscape(ws), url.PathEscape(target)), map[string]any{"vfxBeats": beats}, &report)
	} else {
		report, err = rt.App.AuditAudioPack(ctx, ws, target, beats)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Audio Audit %s: passed=%v (pass=%d, fail=%d)\n",
			report.PackID, report.Passed, report.PassCount, report.FailCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "audio")
}

func (rt *Runtime) runStandaloneAudioAudit(
	target string,
	isDir bool,
	manifestPath string,
	vfxBeats map[string]float64,
	jsonOut bool,
	noFail bool,
) error {
	wavPaths, err := collectWAVTargets(target, isDir)
	if err != nil {
		return err
	}
	metaByFile := loadAudioManifestMeta(target, isDir, manifestPath)
	results := make([]audio.AuditMetrics, 0, len(wavPaths))
	passCount, failCount := 0, 0
	for _, p := range wavPaths {
		raw, rErr := os.ReadFile(p) //nolint:gosec // G304: explicit standalone CLI target path
		if rErr != nil {
			return rErr
		}
		base := filepath.Base(p)
		cueID := strings.TrimSuffix(base, filepath.Ext(base))
		cat := audio.CategoryImpact
		loop := false
		if m, ok := metaByFile[base]; ok {
			cueID = m.CueID
			cat = m.Category
			loop = m.Loop
		}
		res := audio.AuditWAVBytes(raw, base, cueID, cat, loop, vfxBeats, audio.DefaultAuditPeakCeilingDB)
		results = append(results, res)
		if res.Passed {
			passCount++
		} else {
			failCount++
		}
	}
	report := audio.PackAuditReport{
		PackID:    filepath.Base(filepath.Clean(target)),
		Passed:    failCount == 0 && len(results) > 0,
		PassCount: passCount,
		FailCount: failCount,
		Results:   results,
	}
	if jsonOut {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Standalone Audio Audit: passed=%v (pass=%d, fail=%d)\n",
			report.Passed, report.PassCount, report.FailCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, noFail, "audio")
}

func (rt *Runtime) runAudioExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	outFlag := fs.String("out", "", "optional relative export output directory")
	sourcesFlag := fs.String("sources-dir", "", "optional sample sources directory")
	targetFlag := fs.String("target", "godot", "engine target: godot|unity|unreal|ogg")
	formatFlag := fs.String("format", "wav", "audio container format: wav|ogg|both")
	oggCodecFlag := fs.String("ogg-codec", "vorbis", "compressed OGG codec: vorbis|opus")
	lufsFlag := fs.Float64("target-lufs", 0, "optional LUFS loudness target override (e.g. -16)")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link after export")
	pos, err := requirePositionals(fs, args, 1, "audio export requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportAudioPackResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/audio/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"outDir":         *outFlag,
			"sourcesDir":     *sourcesFlag,
			"target":         *targetFlag,
			"format":         *formatFlag,
			"oggCodec":       *oggCodecFlag,
			"targetLufs":     *lufsFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportAudioPack(ctx, ws, pos[0], app.ExportAudioPackInput{
			OutDir:         *outFlag,
			SourcesDir:     *sourcesFlag,
			Target:         *targetFlag,
			Format:         *formatFlag,
			OggCodec:       *oggCodecFlag,
			TargetLUFS:     *lufsFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d audio artifact(s) to %s (target=%s)\n", len(res.Artifacts), res.OutDir, res.Target)
	return err
}

func (rt *Runtime) runAudioRender(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("audio render", rt.JSONOut)
	outFlag := fs.String("out", "", "output directory for rendered WAV files")
	sourcesFlag := fs.String("sources-dir", "", "optional directory containing WAV/OGG/ZIP sample sources")
	manifestFlag := fs.String("manifest", "", "optional path for audio_manifest.json (default <out>/audio_manifest.json)")
	resPrefixFlag := fs.String("res-prefix", "", "optional override for engine resource prefix")
	shaFlag := fs.String("sha256", "", "optional path to write SHA-256 checksum manifest")
	pos, err := requirePositionals(fs, args, 1, "audio render requires <recipes.json> --out <dir>")
	if err != nil {
		return err
	}
	if strings.TrimSpace(*outFlag) == "" {
		return errors.New("audio render requires --out <dir>")
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI recipes path
	if err != nil {
		return err
	}
	var pack audio.AudioRecipePack
	if err := json.Unmarshal(raw, &pack); err != nil {
		return fmt.Errorf("parse audio recipes %s: %w", pos[0], err)
	}
	if strings.TrimSpace(*resPrefixFlag) != "" {
		pack.ResPrefix = strings.TrimSpace(*resPrefixFlag)
	}
	sourcesDir := strings.TrimSpace(*sourcesFlag)
	if sourcesDir == "" {
		sourcesDir = filepath.Dir(pos[0])
	}
	variants, manifest, err := audio.RenderPack(pack, app.NewSampleLoaderWithFFmpegFallback(ctx, sourcesDir))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outFlag, 0o750); err != nil {
		return fmt.Errorf("create audio output dir: %w", err)
	}
	written, err := writeStandaloneAudioOutputs(*outFlag, *manifestFlag, *shaFlag, variants, manifest)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, written)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Rendered %d WAV variant(s) to %s\n", len(variants), *outFlag)
	return err
}

func writeStandaloneAudioOutputs(
	outDir, manifestPath, shaPath string,
	variants []audio.RenderedVariant,
	manifest audio.AudioManifest,
) (map[string]any, error) {
	files := make([]map[string]any, 0, len(variants))
	shaLines := make([]string, 0, len(variants))
	for _, v := range variants {
		dst := filepath.Join(outDir, v.Filename)
		if err := os.WriteFile(dst, v.WAVBytes, 0o600); err != nil {
			return nil, fmt.Errorf("write %s: %w", dst, err)
		}
		files = append(files, map[string]any{
			"cueId":      v.CueID,
			"filename":   v.Filename,
			"path":       dst,
			"sha256":     v.SHA256,
			"durationMs": v.DurationMs,
			"bytes":      len(v.WAVBytes),
		})
		shaLines = append(shaLines, fmt.Sprintf("%s  %s", v.SHA256, v.Filename))
	}
	mPath := strings.TrimSpace(manifestPath)
	if mPath == "" {
		mPath = filepath.Join(outDir, "audio_manifest.json")
	}
	if err := os.MkdirAll(filepath.Dir(mPath), 0o750); err != nil {
		return nil, err
	}
	mBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	mBytes = append(mBytes, '\n')
	if err := os.WriteFile(mPath, mBytes, 0o600); err != nil {
		return nil, err
	}
	if strings.TrimSpace(shaPath) != "" {
		sort.Strings(shaLines)
		if err := os.MkdirAll(filepath.Dir(shaPath), 0o750); err != nil {
			return nil, err
		}
		if err := os.WriteFile(shaPath, []byte(strings.Join(shaLines, "\n")+"\n"), 0o600); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"outDir":       outDir,
		"manifestPath": mPath,
		"sha256Path":   shaPath,
		"count":        len(variants),
		"variants":     files,
		"manifest":     manifest,
	}, nil
}

func loadOptionalVfxBeats(path string) (map[string]float64, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: explicit CLI --vfx-beats file path
	if err != nil {
		return nil, err
	}
	var beats map[string]float64
	if err := json.Unmarshal(raw, &beats); err != nil {
		return nil, fmt.Errorf("parse --vfx-beats %s: %w", path, err)
	}
	return beats, nil
}

func collectWAVTargets(target string, isDir bool) ([]string, error) {
	if !isDir {
		return []string{target}, nil
	}
	var paths []string
	err := filepath.WalkDir(target, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".wav") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .wav files found in %s", target)
	}
	sort.Strings(paths)
	return paths, nil
}

func loadAudioManifestMeta(target string, isDir bool, manifestPath string) map[string]audio.ManifestCue {
	mPath := strings.TrimSpace(manifestPath)
	if mPath == "" && isDir {
		cand := filepath.Join(target, "audio_manifest.json")
		if _, err := os.Stat(cand); err == nil {
			mPath = cand
		}
	}
	if mPath == "" {
		return nil
	}
	raw, err := os.ReadFile(mPath) //nolint:gosec // G304: explicit CLI manifest path
	if err != nil {
		return nil
	}
	var manifest audio.AudioManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil
	}
	byFile := make(map[string]audio.ManifestCue)
	for _, c := range manifest.Cues {
		for _, v := range c.Variants {
			byFile[filepath.Base(v)] = c
		}
	}
	return byFile
}
