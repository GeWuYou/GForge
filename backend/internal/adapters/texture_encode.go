// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/texture"
)

// KTX2EncodeOptions configures Basis Universal / KTX2 GPU texture transcoding via toktx or basisu.
type KTX2EncodeOptions struct {
	Mode      string // etc1s | uastc
	Mipmaps   bool
	Quality   int // 1..255 (default 128)
	NormalMap bool
}

// ProbeCWebP reports whether cwebp (libwebp) is installed on PATH.
func ProbeCWebP() (string, bool) {
	return lookupOptionalTool("cwebp")
}

// ProbeToktx reports whether toktx (KTX-Software) is installed on PATH.
func ProbeToktx() (string, bool) {
	return lookupOptionalTool("toktx")
}

// ProbeBasisu reports whether basisu (Basis Universal CLI) is installed on PATH.
func ProbeBasisu() (string, bool) {
	return lookupOptionalTool("basisu")
}

func lookupOptionalTool(name string) (string, bool) {
	p, err := exec.LookPath(name)
	if err != nil || strings.TrimSpace(p) == "" {
		return "", false
	}
	return p, true
}

// EncodePNGToWebP encodes PNG bytes into WebP using cwebp when installed on PATH,
// or seamlessly falls back to the pure-Go VP8L lossless WebP encoder.
// Returns the encoded WebP bytes and the encoder tool identifier ("cwebp" or "pure-go-vp8l").
func EncodePNGToWebP(ctx context.Context, pngBytes []byte, quality int, lossless bool) ([]byte, string, error) {
	if len(pngBytes) == 0 {
		return nil, "", domain.InvalidInputError("cannot encode empty PNG payload to WebP", nil)
	}
	if _, err := domain.ValidatePNGConfigBytes(pngBytes); err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("invalid PNG payload for WebP export: %v", err), nil)
	}

	if cwebpBin, ok := ProbeCWebP(); ok {
		out, err := runCWebP(ctx, cwebpBin, pngBytes, quality, lossless)
		if err == nil && len(out) > 0 {
			return out, "cwebp", nil
		}
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("decode PNG for pure-Go WebP fallback: %v", err), nil)
	}
	webpBytes, err := texture.EncodeLosslessWebP(img)
	if err != nil {
		return nil, "", fmt.Errorf("pure-Go WebP encode: %w", err)
	}
	return webpBytes, "pure-go-vp8l", nil
}

func runCWebP(ctx context.Context, bin string, pngBytes []byte, quality int, lossless bool) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "gforge-cwebp-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "in.png")
	outPath := filepath.Join(tmpDir, "out.webp")
	if err := os.WriteFile(inPath, pngBytes, 0o600); err != nil {
		return nil, err
	}
	args := []string{"-quiet"}
	if lossless {
		args = append(args, "-lossless")
	} else {
		q := quality
		if q <= 0 || q > 100 {
			q = 85
		}
		args = append(args, "-q", strconv.Itoa(q))
	}
	args = append(args, inPath, "-o", outPath)

	var stderr bytes.Buffer
	// #nosec G204 -- bin is discovered via exec.LookPath("cwebp") and args are explicit flags + temp paths.
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("cwebp failed: %s", strings.TrimSpace(stderr.String()))
	}
	// #nosec G304 -- outPath is generated inside our private temp dir.
	return os.ReadFile(outPath)
}

// EncodePNGToKTX2 encodes PNG bytes into a Basis Universal KTX2 GPU texture using toktx or basisu.
// Returns an actionable structured "tool_missing" AppError when neither CLI is installed on PATH.
func EncodePNGToKTX2(ctx context.Context, pngBytes []byte, opts KTX2EncodeOptions) ([]byte, string, error) {
	if len(pngBytes) == 0 {
		return nil, "", domain.InvalidInputError("cannot encode empty PNG payload to KTX2", nil)
	}
	if _, err := domain.ValidatePNGConfigBytes(pngBytes); err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("invalid PNG payload for KTX2 export: %v", err), nil)
	}
	mode, err := texture.NormalizeKTX2Mode(opts.Mode)
	if err != nil {
		return nil, "", err
	}
	opts.Mode = mode

	if toktxBin, ok := ProbeToktx(); ok {
		out, encErr := runToktx(ctx, toktxBin, pngBytes, opts)
		if encErr != nil {
			return nil, "", encErr
		}
		return out, "toktx", nil
	}
	if basisuBin, ok := ProbeBasisu(); ok {
		out, encErr := runBasisu(ctx, basisuBin, pngBytes, opts)
		if encErr != nil {
			return nil, "", encErr
		}
		return out, "basisu", nil
	}
	return nil, "", domain.NewAppError(
		"tool_missing",
		"KTX2/Basis Universal texture encoding requires 'toktx' (KTX-Software) or 'basisu' on PATH (install KTX-Software/basisu or pass --estimate-only / --format webp)",
		"",
		map[string]string{"tools": "toktx,basisu", "format": "ktx2"},
		domain.ErrInvalidInput,
	)
}

func runToktx(ctx context.Context, bin string, pngBytes []byte, opts KTX2EncodeOptions) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "gforge-toktx-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "in.png")
	outPath := filepath.Join(tmpDir, "out.ktx2")
	if err := os.WriteFile(inPath, pngBytes, 0o600); err != nil {
		return nil, err
	}
	args := []string{"--t2"}
	if opts.Mode == texture.KTX2ModeUASTC {
		args = append(args, "--uastc", "--zcmp", "5")
	} else {
		args = append(args, "--bcmp")
		if opts.Quality > 0 && opts.Quality <= 255 {
			args = append(args, "--qlevel", strconv.Itoa(opts.Quality))
		}
	}
	if opts.Mipmaps {
		args = append(args, "--genmipmap")
	}
	if opts.NormalMap {
		args = append(args, "--normal_mode")
	}
	args = append(args, outPath, inPath)

	var stderr bytes.Buffer
	// #nosec G204 -- bin is discovered via exec.LookPath("toktx") and args are explicit flags + temp paths.
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("toktx KTX2 encode failed: %s", strings.TrimSpace(stderr.String())),
			map[string]string{"tool": "toktx"},
		)
	}
	// #nosec G304 -- outPath is generated inside our private temp dir.
	out, err := os.ReadFile(outPath)
	if err != nil || len(out) == 0 {
		return nil, domain.InvalidInputError("toktx produced empty KTX2 output", map[string]string{"tool": "toktx"})
	}
	return out, nil
}

func runBasisu(ctx context.Context, bin string, pngBytes []byte, opts KTX2EncodeOptions) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "gforge-basisu-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "in.png")
	outPath := filepath.Join(tmpDir, "out.ktx2")
	if err := os.WriteFile(inPath, pngBytes, 0o600); err != nil {
		return nil, err
	}
	args := []string{"-ktx2"}
	if opts.Mode == texture.KTX2ModeUASTC {
		args = append(args, "-uastc")
	} else if opts.Quality > 0 && opts.Quality <= 255 {
		args = append(args, "-q", strconv.Itoa(opts.Quality))
	}
	if opts.Mipmaps {
		args = append(args, "-mipmap")
	}
	if opts.NormalMap {
		args = append(args, "-normal_map")
	}
	args = append(args, "-file", inPath, "-output_file", outPath)

	var stderr bytes.Buffer
	// #nosec G204 -- bin is discovered via exec.LookPath("basisu") and args are explicit flags + temp paths.
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("basisu KTX2 encode failed: %s", strings.TrimSpace(stderr.String())),
			map[string]string{"tool": "basisu"},
		)
	}
	// #nosec G304 -- outPath is generated inside our private temp dir.
	out, err := os.ReadFile(outPath)
	if err != nil || len(out) == 0 {
		return nil, domain.InvalidInputError("basisu produced empty KTX2 output", map[string]string{"tool": "basisu"})
	}
	return out, nil
}
