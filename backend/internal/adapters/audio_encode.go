// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported compressed OGG audio codecs for ffmpeg transcoding.
const (
	OggCodecVorbis = "vorbis"
	OggCodecOpus   = "opus"
)

// EncodeWAVToOGG transcodes 16-bit PCM WAV bytes to a compressed OGG container
// (Vorbis or Opus) via probed ffmpeg over stdin/stdout pipes.
// Returns a clear structured domain error if ffmpeg is missing from PATH.
func EncodeWAVToOGG(ctx context.Context, wavBytes []byte, codec string, quality float64) ([]byte, error) {
	if len(wavBytes) == 0 {
		return nil, domain.InvalidInputError("cannot encode empty WAV payload to OGG", nil)
	}
	normCodec := strings.ToLower(strings.TrimSpace(codec))
	if normCodec == "" {
		normCodec = OggCodecVorbis
	}
	if normCodec != OggCodecVorbis && normCodec != OggCodecOpus {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("unsupported OGG codec %q (expected: vorbis|opus)", codec),
			map[string]string{"codec": codec},
		)
	}

	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, domain.NewAppError(
			"tool_missing",
			"compressed .ogg audio export requires 'ffmpeg' on PATH (install ffmpeg or export uncompressed WAV)",
			"",
			map[string]string{"tool": "ffmpeg"},
			domain.ErrInvalidInput,
		)
	}

	args := buildFFmpegOggArgs(normCodec, quality)
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	cmd.Stdin = bytes.NewReader(wavBytes)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("ffmpeg %s .ogg encode failed: %s", normCodec, strings.TrimSpace(stderr.String())),
			map[string]string{"codec": normCodec},
		)
	}
	if stdout.Len() == 0 {
		return nil, domain.InvalidInputError("ffmpeg produced empty .ogg output", map[string]string{"codec": normCodec})
	}
	return stdout.Bytes(), nil
}

func buildFFmpegOggArgs(codec string, quality float64) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-f", "wav", "-i", "pipe:0",
	}
	if codec == OggCodecOpus {
		bitrateKbps := 96
		if quality > 0 && quality <= 1 {
			bitrateKbps = max(32, min(256, int(32+quality*160)))
		}
		args = append(args, "-c:a", "libopus", "-b:a", fmt.Sprintf("%dk", bitrateKbps), "-f", "ogg", "pipe:1")
		return args
	}
	qVal := 5.0
	if quality > 0 && quality <= 1 {
		qVal = quality * 10.0
	} else if quality > 1 && quality <= 10 {
		qVal = quality
	}
	args = append(args, "-c:a", "libvorbis", "-q:a", strconv.FormatFloat(qVal, 'f', 1, 64), "-f", "ogg", "pipe:1")
	return args
}

// ProbeMSDFAtlasGen reports whether the optional msdf-atlas-gen CLI is installed on PATH.
func ProbeMSDFAtlasGen() (string, bool) {
	p, err := exec.LookPath("msdf-atlas-gen")
	if err != nil || strings.TrimSpace(p) == "" {
		return "", false
	}
	return p, true
}
