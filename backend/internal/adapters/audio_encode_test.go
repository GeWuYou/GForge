// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
)

func TestEncodeWAVToOGGValidationAndMissingFFmpeg(t *testing.T) {
	ctx := context.Background()
	if _, err := EncodeWAVToOGG(ctx, nil, OggCodecVorbis, 0.6); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty WAV, got %v", err)
	}
	if _, err := EncodeWAVToOGG(ctx, []byte("RIFF"), "mp3", 0.6); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for unsupported codec, got %v", err)
	}

	origPath := os.Getenv("PATH")
	t.Setenv("PATH", "")
	_, err := EncodeWAVToOGG(ctx, []byte("RIFFxxxxWAVE"), OggCodecVorbis, 0.6)
	t.Setenv("PATH", origPath)
	if err == nil {
		t.Fatal("expected clear structured error when ffmpeg is missing from PATH")
	}
	var appErr *domain.AppError
	if !errors.As(err, &appErr) || appErr.Code != "tool_missing" || !strings.Contains(appErr.Message, "ffmpeg") {
		t.Fatalf("expected tool_missing AppError mentioning ffmpeg, got %T %v", err, err)
	}
}

func TestBuildFFmpegOggArgs(t *testing.T) {
	vorbisArgs := strings.Join(buildFFmpegOggArgs(OggCodecVorbis, 0.65), " ")
	if !strings.Contains(vorbisArgs, "-c:a libvorbis") || !strings.Contains(vorbisArgs, "-f ogg pipe:1") {
		t.Fatalf("unexpected vorbis ffmpeg args: %s", vorbisArgs)
	}
	opusArgs := strings.Join(buildFFmpegOggArgs(OggCodecOpus, 0.5), " ")
	if !strings.Contains(opusArgs, "-c:a libopus") || !strings.Contains(opusArgs, "-f ogg pipe:1") {
		t.Fatalf("unexpected opus ffmpeg args: %s", opusArgs)
	}
}
