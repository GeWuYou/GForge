// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	trlFPSTolerance     = 0.5
	trlExpectedSampleHz = 48000
	trlMinAudioChannels = 2
)

var chatVariantPrefixes = []string{"wechat", "chat", "mobile"}

// ParseFrameRate parses an ffprobe rational frame-rate string such as "60/1"
// or "30000/1001" into a float rounded to 2 decimal places.
func ParseFrameRate(raw string) float64 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0.0
	}
	if numStr, denStr, ok := strings.Cut(trimmed, "/"); ok {
		num, errNum := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
		den, errDen := strconv.ParseFloat(strings.TrimSpace(denStr), 64)
		if errNum != nil || errDen != nil || den <= 0 {
			return 0.0
		}
		return roundTo(num/den, 2)
	}
	val, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0.0
	}
	return roundTo(val, 2)
}

// DefaultDeliverableEvalOptions returns the canonical TRL001-TRL004 thresholds
// matching audit_trailer.py.
func DefaultDeliverableEvalOptions() DeliverableEvalOptions {
	return DeliverableEvalOptions{
		DurationTol: 0.25,
		MinMeanDB:   -28.0,
		MaxMeanDB:   -10.0,
		MaxPeakDB:   -0.1,
		CheckVolume: true,
	}
}

// IsChatVariant reports whether a deliverable variant name denotes a chat or
// mobile share variant subject to the default 20.0 MB file-size cap.
func IsChatVariant(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range chatVariantPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// EvaluateDeliverable runs TRL001-TRL004 checks on a single probed deliverable
// with exact parity to audit_trailer.py.
func EvaluateDeliverable(name string, probed ProbedMedia, opts DeliverableEvalOptions) []TrailerFinding {
	findings := make([]TrailerFinding, 0)
	findings = append(findings, evalTRL001Video(name, probed.Video, opts)...)
	findings = append(findings, evalTRL002Duration(name, probed.DurationSec, opts)...)
	findings = append(findings, evalTRL003FileSize(name, probed.SizeBytes, probed.SizeMB, opts)...)
	findings = append(findings, evalTRL004Audio(name, probed.Audio, opts)...)
	return findings
}

func evalTRL001Video(name string, video *VideoStreamInfo, opts DeliverableEvalOptions) []TrailerFinding {
	if video == nil {
		return []TrailerFinding{trlFail(GateTRL001, name, "Missing video stream.")}
	}
	var findings []TrailerFinding
	if video.Codec != "h264" {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("Expected h264 video codec, got %q.", video.Codec)))
	}
	if video.PixFmt != "yuv420p" {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("Expected yuv420p pixel format for cross-player compatibility, got %q.", video.PixFmt)))
	}
	if video.Width <= 0 || video.Height <= 0 {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("Invalid video dimensions: %dx%d.", video.Width, video.Height)))
	}
	if opts.ExpectedWidth != nil && video.Width != *opts.ExpectedWidth {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("Width mismatch: expected %d, got %d.", *opts.ExpectedWidth, video.Width)))
	}
	if opts.ExpectedHeight != nil && video.Height != *opts.ExpectedHeight {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("Height mismatch: expected %d, got %d.", *opts.ExpectedHeight, video.Height)))
	}
	if opts.ExpectedFPS != nil && math.Abs(video.FPS-*opts.ExpectedFPS) > trlFPSTolerance {
		findings = append(findings, trlFail(GateTRL001, name,
			fmt.Sprintf("FPS mismatch: expected %g (+/-0.5), got %g.", *opts.ExpectedFPS, video.FPS)))
	}
	return findings
}

func evalTRL002Duration(name string, durationSec float64, opts DeliverableEvalOptions) []TrailerFinding {
	if durationSec <= 0.0 {
		return []TrailerFinding{trlFail(GateTRL002, name,
			fmt.Sprintf("Invalid non-positive duration: %gs.", durationSec))}
	}
	if opts.ExpectedDuration != nil && math.Abs(durationSec-*opts.ExpectedDuration) > opts.DurationTol {
		return []TrailerFinding{trlFail(GateTRL002, name,
			fmt.Sprintf("Duration drift: expected %.2fs (+/-%.2fs), got %.2fs.",
				*opts.ExpectedDuration, opts.DurationTol, durationSec))}
	}
	return nil
}

func evalTRL003FileSize(name string, sizeBytes int64, sizeMB float64, opts DeliverableEvalOptions) []TrailerFinding {
	var findings []TrailerFinding
	if sizeBytes <= 0 {
		findings = append(findings, trlFail(GateTRL003, name, "Deliverable file is empty (0 bytes)."))
	}
	var maxMB *float64
	if opts.MaxMB != nil {
		maxMB = opts.MaxMB
	} else if IsChatVariant(name) {
		capMB := DefaultChatVariantMaxMB
		maxMB = &capMB
	}
	if maxMB != nil && sizeMB > *maxMB {
		findings = append(findings, trlFail(GateTRL003, name,
			fmt.Sprintf("File size %.2f MB exceeds cap %.2f MB.", sizeMB, *maxMB)))
	}
	return findings
}

func evalTRL004Audio(name string, audio *AudioStreamInfo, opts DeliverableEvalOptions) []TrailerFinding {
	if audio == nil {
		return []TrailerFinding{trlFail(GateTRL004, name, "Missing audio stream.")}
	}
	var findings []TrailerFinding
	if audio.Codec != "aac" {
		findings = append(findings, trlFail(GateTRL004, name,
			fmt.Sprintf("Expected aac audio codec, got %q.", audio.Codec)))
	}
	if audio.SampleRate != trlExpectedSampleHz {
		findings = append(findings, trlFail(GateTRL004, name,
			fmt.Sprintf("Expected 48000 Hz audio sample rate, got %d.", audio.SampleRate)))
	}
	if audio.Channels < trlMinAudioChannels {
		findings = append(findings, trlFail(GateTRL004, name,
			fmt.Sprintf("Expected stereo (>=2ch) audio, got %dch.", audio.Channels)))
	}
	if !opts.CheckVolume {
		return findings
	}
	return append(findings, evalTRL004Volume(name, audio, opts)...)
}

func evalTRL004Volume(name string, audio *AudioStreamInfo, opts DeliverableEvalOptions) []TrailerFinding {
	if audio.MeanVolumeDB == nil || audio.MaxVolumeDB == nil {
		return []TrailerFinding{trlFail(GateTRL004, name, "volumedetect did not report mean/max volume.")}
	}
	var findings []TrailerFinding
	meanDB := *audio.MeanVolumeDB
	peakDB := *audio.MaxVolumeDB
	if meanDB < opts.MinMeanDB || meanDB > opts.MaxMeanDB {
		findings = append(findings, trlFail(GateTRL004, name,
			fmt.Sprintf("Mean loudness %.1f dB outside [%.1f, %.1f] dB.", meanDB, opts.MinMeanDB, opts.MaxMeanDB)))
	}
	if peakDB > opts.MaxPeakDB {
		findings = append(findings, trlFail(GateTRL004, name,
			fmt.Sprintf("Audio peak %.1f dB exceeds ceiling %.1f dB (clipping risk).", peakDB, opts.MaxPeakDB)))
	}
	return findings
}

// AuditRawShotMeta evaluates TRL005 against raw shot_meta.json records.
func AuditRawShotMeta(shots []RawShotMeta, minWavPeak float64) []TrailerFinding {
	if minWavPeak <= 0 {
		minWavPeak = DefaultMinWavPeak
	}
	if len(shots) == 0 {
		return []TrailerFinding{trlFail(GateTRL005, "raw_captures", "No shot_meta.json files found.")}
	}

	findings := make([]TrailerFinding, 0)
	for _, shot := range shots {
		locale := shot.Locale
		if locale == "" {
			locale = "unknown"
		}
		shotID := shot.ShotID
		if shotID == "" {
			shotID = "unknown"
		}
		label := locale + "/" + shotID

		if shot.TargetFrames > 0 && shot.CapturedPNGCount < shot.TargetFrames {
			findings = append(findings, trlFail(GateTRL005, label,
				fmt.Sprintf("Captured %d PNG frames < target %d frames.", shot.CapturedPNGCount, shot.TargetFrames)))
		}
		if shot.AllowSilent {
			continue
		}
		if shot.WavSampleRate != trlExpectedSampleHz {
			findings = append(findings, trlFail(GateTRL005, label,
				fmt.Sprintf("Expected 48000 Hz raw SFX WAV, got %d Hz.", shot.WavSampleRate)))
		}
		if shot.WavPeak < minWavPeak {
			findings = append(findings, trlFail(GateTRL005, label,
				fmt.Sprintf("Raw SFX WAV peak %.5f < %.5f (check Dummy driver or muted SFX bus).", shot.WavPeak, minWavPeak)))
		}
	}
	return findings
}

// EvaluateTrailerManifest runs TRL001-TRL005 across all deliverables declared in
// manifest using pre-probed media info and optional raw shot metadata.
func EvaluateTrailerManifest(
	manifest TrailerManifest,
	probed map[string]ProbedMedia,
	shots []RawShotMeta,
	baseOpts DeliverableEvalOptions,
	minWavPeak float64,
) TrailerAuditReport {
	variants := make([]string, 0, len(manifest.Deliverables))
	for k := range manifest.Deliverables {
		variants = append(variants, k)
	}
	slices.Sort(variants)

	findings := make([]TrailerFinding, 0)
	checked := make(map[string]ProbedMedia, len(variants))

	for _, variant := range variants {
		spec := manifest.Deliverables[variant]
		if strings.TrimSpace(spec.Path) == "" {
			findings = append(findings, trlFail(GateTRL001, variant, "Manifest deliverable entry missing 'path'."))
			continue
		}
		media, ok := probed[variant]
		if !ok {
			findings = append(findings, trlFail(GateTRL001, variant,
				fmt.Sprintf("Missing probed media for deliverable %q (%s).", variant, spec.Path)))
			continue
		}
		checked[variant] = media

		opts := baseOpts
		opts.ExpectedWidth = spec.Width
		opts.ExpectedHeight = spec.Height
		opts.ExpectedFPS = spec.FPS
		opts.ExpectedDuration = manifest.TargetDurationSec
		if opts.ExpectedDuration == nil {
			opts.ExpectedDuration = spec.DurationSec
		}
		if opts.MaxMB == nil {
			opts.MaxMB = spec.MaxMB
		}
		findings = append(findings, EvaluateDeliverable(variant, media, opts)...)
	}

	if shots != nil {
		findings = append(findings, AuditRawShotMeta(shots, minWavPeak)...)
	}

	status := StatusPass
	if len(findings) > 0 {
		status = StatusFail
	}
	return TrailerAuditReport{
		ManifestID:          manifest.ID,
		Status:              status,
		Passed:              len(findings) == 0,
		DeliverablesChecked: len(checked),
		RawShotsChecked:     len(shots),
		FailureCount:        len(findings),
		Deliverables:        checked,
		Findings:            findings,
	}
}

func trlFail(gate, target, message string) TrailerFinding {
	return TrailerFinding{
		Gate:    gate,
		Target:  target,
		Status:  StatusFail,
		Message: message,
	}
}
