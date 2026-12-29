// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
)

// Image decompression safety caps guarding against memory-exhaustion image bombs.
const (
	MaxImageDimension = 16384
	MaxImagePixels    = int64(64 * 1024 * 1024)
)

// ValidateImageDimensions enforces positive dimensions within MaxImageDimension and MaxImagePixels.
func ValidateImageDimensions(w, h int) error {
	if w <= 0 || h <= 0 {
		return InvalidInputError(fmt.Sprintf("image dimensions %dx%d must be positive", w, h), nil)
	}
	if w > MaxImageDimension || h > MaxImageDimension {
		return InvalidInputError(fmt.Sprintf("image dimensions %dx%d exceed maximum %dpx side cap", w, h, MaxImageDimension), nil)
	}
	if int64(w)*int64(h) > MaxImagePixels {
		return InvalidInputError(fmt.Sprintf("image pixel count %d (%dx%d) exceeds %d pixel decompression cap", int64(w)*int64(h), w, h, MaxImagePixels), nil)
	}
	return nil
}

// ValidateImageConfigBytes inspects image headers via image.DecodeConfig before full pixel decoding.
func ValidateImageConfigBytes(data []byte) (image.Config, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, "", InvalidInputError(fmt.Sprintf("decode image config failed: %v", err), nil)
	}
	if err := ValidateImageDimensions(cfg.Width, cfg.Height); err != nil {
		return image.Config{}, "", err
	}
	return cfg, format, nil
}

// ValidatePNGConfigBytes inspects PNG IHDR dimensions via png.DecodeConfig before full pixel decoding.
func ValidatePNGConfigBytes(data []byte) (image.Config, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, InvalidInputError(fmt.Sprintf("decode png config failed: %v", err), nil)
	}
	if err := ValidateImageDimensions(cfg.Width, cfg.Height); err != nil {
		return image.Config{}, err
	}
	return cfg, nil
}
