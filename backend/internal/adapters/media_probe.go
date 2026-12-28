// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
)

var (
	volumeMeanRe = regexp.MustCompile(`mean_volume:\s*(-?\d+(?:\.\d+)?)\s*dB`)
	volumeMaxRe  = regexp.MustCompile(`max_volume:\s*(-?\d+(?:\.\d+)?)\s*dB`)
)

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  ffprobeFormat   `json:"format"`
}

type ffprobeStream struct {
	CodecType  string `json:"codec_type"`
	CodecName  string `json:"codec_name"`
	PixFmt     string `json:"pix_fmt"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	RFrameRate string `json:"r_frame_rate"`
	SampleRate string `json:"sample_rate"`
	Channels   int    `json:"channels"`
}

type ffprobeFormat struct {
	Duration string `json:"duration"`
}

// ProbeMedia runs ffprobe (and optional ffmpeg volumedetect) on mp4Path and
// returns a structured mediaqa.ProbedMedia snapshot.
func ProbeMedia(ctx context.Context, mp4Path string, checkVolume bool) (mediaqa.ProbedMedia, error) {
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		return mediaqa.ProbedMedia{}, fmt.Errorf("required media tool 'ffprobe' not found on PATH: %w", err)
	}
	info, err := os.Stat(mp4Path)
	if err != nil || info.IsDir() {
		return mediaqa.ProbedMedia{}, fmt.Errorf("deliverable not found: %s", mp4Path)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffprobeBin, "-v", "error", "-show_format", "-show_streams", "-of", "json", mp4Path)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mediaqa.ProbedMedia{}, fmt.Errorf("ffprobe failed for %s: %s: %w", mp4Path, strings.TrimSpace(stderr.String()), err)
	}

	probed, err := ParseFFprobeJSON(stdout.Bytes(), mp4Path, info.Size())
	if err != nil {
		return mediaqa.ProbedMedia{}, err
	}

	if checkVolume && probed.Audio != nil {
		meanDB, maxDB, volErr := probeVolumeDetect(ctx, mp4Path)
		if volErr != nil {
			return mediaqa.ProbedMedia{}, volErr
		}
		probed.Audio.MeanVolumeDB = meanDB
		probed.Audio.MaxVolumeDB = maxDB
	}
	return probed, nil
}

func probeVolumeDetect(ctx context.Context, mp4Path string) (*float64, *float64, error) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, nil, fmt.Errorf("required media tool 'ffmpeg' not found on PATH: %w", err)
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegBin, "-hide_banner", "-i", mp4Path, "-af", "volumedetect", "-f", "null", "-")
	cmd.Stderr = &stderr
	// ffmpeg writes volumedetect stats to stderr; parse even if exit status is non-zero
	// unless stderr carries no stats at all.
	runErr := cmd.Run()
	meanDB, maxDB := ParseVolumeDetect(stderr.String())
	if runErr != nil && meanDB == nil && maxDB == nil {
		return nil, nil, fmt.Errorf("ffmpeg volumedetect failed for %s: %s: %w", mp4Path, strings.TrimSpace(stderr.String()), runErr)
	}
	return meanDB, maxDB, nil
}

// ParseFFprobeJSON converts raw ffprobe JSON output into mediaqa.ProbedMedia.
func ParseFFprobeJSON(raw []byte, filePath string, sizeBytes int64) (mediaqa.ProbedMedia, error) {
	var parsed ffprobeOutput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return mediaqa.ProbedMedia{}, fmt.Errorf("parse ffprobe json: %w", err)
	}

	duration := 0.0
	if parsed.Format.Duration != "" {
		if d, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); err == nil {
			duration = math.Round(d*1000.0) / 1000.0
		}
	}

	probed := mediaqa.ProbedMedia{
		Path:        filePath,
		SizeBytes:   sizeBytes,
		SizeMB:      math.Round((float64(sizeBytes)/(1024.0*1024.0))*100.0) / 100.0,
		DurationSec: duration,
	}

	for _, stream := range parsed.Streams {
		switch stream.CodecType {
		case "video":
			if probed.Video == nil {
				fpsRaw := stream.RFrameRate
				if fpsRaw == "" {
					fpsRaw = "0/1"
				}
				probed.Video = &mediaqa.VideoStreamInfo{
					Codec:  stream.CodecName,
					PixFmt: stream.PixFmt,
					Width:  stream.Width,
					Height: stream.Height,
					FPS:    mediaqa.ParseFrameRate(fpsRaw),
				}
			}
		case "audio":
			if probed.Audio == nil {
				sr, _ := strconv.Atoi(strings.TrimSpace(stream.SampleRate))
				probed.Audio = &mediaqa.AudioStreamInfo{
					Codec:      stream.CodecName,
					SampleRate: sr,
					Channels:   stream.Channels,
				}
			}
		}
	}
	return probed, nil
}

// ParseVolumeDetect extracts mean_volume and max_volume (in dB) from ffmpeg
// volumedetect stderr output.
func ParseVolumeDetect(stderr string) (meanDB *float64, maxDB *float64) {
	if m := volumeMeanRe.FindStringSubmatch(stderr); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			meanDB = &v
		}
	}
	if m := volumeMaxRe.FindStringSubmatch(stderr); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			maxDB = &v
		}
	}
	return meanDB, maxDB
}

// BuildContactSheetFilter builds the ffmpeg Lanczos tile filter string matching
// audit_trailer.py generate_contact_sheet.
func BuildContactSheetFilter(width, height int, durationSec float64, cols, rows int) string {
	if cols <= 0 {
		cols = 4
	}
	if rows <= 0 {
		rows = 3
	}
	duration := math.Max(1.0, durationSec)
	total := max(1, cols*rows)
	fpsSample := float64(total) / duration
	tileW := 480
	if width < height {
		tileW = 270
	}
	return fmt.Sprintf("fps=%.5f,scale=%d:-1:flags=lanczos,tile=%dx%d", fpsSample, tileW, cols, rows)
}

// GenerateContactSheet extracts evenly spaced frames from mp4Path into a
// Lanczos-scaled QA contact-sheet PNG at outPNG.
func GenerateContactSheet(ctx context.Context, mp4Path, outPNG string, cols, rows int) error {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("required media tool 'ffmpeg' not found on PATH: %w", err)
	}
	probed, err := ProbeMedia(ctx, mp4Path, false)
	if err != nil {
		return err
	}

	width, height := 0, 0
	if probed.Video != nil {
		width = probed.Video.Width
		height = probed.Video.Height
	}
	vf := BuildContactSheetFilter(width, height, probed.DurationSec, cols, rows)

	if dir := filepath.Dir(outPNG); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create contact-sheet directory %s: %w", dir, err)
		}
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx,
		ffmpegBin, "-y", "-hide_banner", "-loglevel", "warning",
		"-i", mp4Path,
		"-vf", vf,
		"-frames:v", "1",
		outPNG,
	)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg contact-sheet failed for %s: %s: %w", mp4Path, strings.TrimSpace(stderr.String()), err)
	}
	return nil
}

// DecodeAudioToMonoFloat decodes arbitrary audio container bytes (e.g. .ogg,
// .mp3, .flac, .wav) to mono float64 samples at sampleRate via ffmpeg stdin/stdout.
func DecodeAudioToMonoFloat(ctx context.Context, raw []byte, sampleRate int) ([]float64, error) {
	if len(raw) == 0 {
		return nil, errors.New("audio input bytes are empty")
	}
	if sampleRate <= 0 {
		return nil, fmt.Errorf("invalid target sample rate %d", sampleRate)
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("required media tool 'ffmpeg' not found on PATH: %w", err)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx,
		ffmpegBin, "-hide_banner", "-loglevel", "error",
		"-i", "pipe:0",
		"-ac", "1",
		"-ar", strconv.Itoa(sampleRate),
		"-f", "f32le",
		"pipe:1",
	)
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg audio decode failed: %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	return DecodeFloat32LE(stdout.Bytes())
}

// DecodeFloat32LE converts little-endian IEEE-754 float32 PCM bytes to []float64.
func DecodeFloat32LE(pcm []byte) ([]float64, error) {
	if len(pcm)%4 != 0 {
		return nil, fmt.Errorf("f32le buffer length %d is not a multiple of 4", len(pcm))
	}
	count := len(pcm) / 4
	samples := make([]float64, count)
	for i := range count {
		bits := binary.LittleEndian.Uint32(pcm[i*4 : (i+1)*4])
		samples[i] = float64(math.Float32frombits(bits))
	}
	return samples, nil
}
