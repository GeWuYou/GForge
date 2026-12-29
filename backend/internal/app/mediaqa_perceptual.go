// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func auditVfxManifestInWorkspace(wsPath string, manifest mediaqa.VfxPreviewManifest, images map[string][]byte) (mediaqa.VfxAuditReport, error) {
	hasPerceptual := false
	for _, sp := range manifest.Specimens {
		if strings.TrimSpace(sp.GoldenPath) != "" {
			hasPerceptual = true
			break
		}
	}
	if !hasPerceptual {
		return mediaqa.AuditVfxManifest(manifest, images)
	}

	report, err := mediaqa.AuditVfxManifest(manifest, images)
	if err != nil {
		return mediaqa.VfxAuditReport{}, err
	}
	for i, sp := range manifest.Specimens {
		gPath := strings.TrimSpace(sp.GoldenPath)
		if gPath == "" || i >= len(report.Specimens) {
			continue
		}
		rawActual := images[sp.Key]
		if len(rawActual) == 0 {
			rawActual = images[sp.Path]
		}
		actualImg := decodeBoundedPNGImage(rawActual)
		goldenImg := loadWorkspaceGoldenImage(wsPath, manifest.ID, gPath)
		if goldenImg == nil {
			f := mediaqa.VfxGateFinding{
				Gate:        mediaqa.GateVFXPerceptual,
				SpecimenKey: sp.Key,
				Severity:    mediaqa.StatusFail,
				Passed:      false,
				Message:     fmt.Sprintf("declared goldenPath %q is missing or unreadable", gPath),
			}
			report.Specimens[i].Passed = false
			report.Specimens[i].Findings = append(report.Specimens[i].Findings, f)
			report.Specimens[i].Failures = append(report.Specimens[i].Failures, f)
			continue
		}
		if actualImg == nil {
			continue
		}
		sr := mediaqa.AuditSpecimenPNGWithGolden(actualImg, goldenImg, sp, manifest.BackgroundRGB, rawActual)
		report.Specimens[i] = sr
	}

	// Recompute aggregate counts after perceptual evaluations.
	report.Findings = nil
	report.PassCount = 0
	report.FailCount = 0
	report.AdvisoryCount = 0
	for _, sr := range report.Specimens {
		report.Findings = append(report.Findings, sr.Findings...)
		for _, f := range sr.Findings {
			if !f.Passed {
				report.FailCount++
			} else if f.Severity == mediaqa.StatusWarn {
				report.AdvisoryCount++
				report.PassCount++
			} else {
				report.PassCount++
			}
		}
	}
	report.Passed = report.FailCount == 0
	return report, nil
}

func decodeBoundedPNGImage(raw []byte) image.Image {
	if len(raw) == 0 {
		return nil
	}
	if _, err := domain.ValidatePNGConfigBytes(raw); err != nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return img
}

func loadWorkspaceGoldenImage(wsRoot, manifestID, goldenPath string) image.Image {
	candidates := []string{goldenPath}
	if vfxDir, err := workspace.ResolveVfxDir(wsRoot); err == nil {
		candidates = append(candidates, filepath.Join(vfxDir, manifestID, goldenPath), filepath.Join(vfxDir, goldenPath))
	}
	for _, cand := range candidates {
		safe, err := workspace.ResolveSafePath(wsRoot, cand)
		if err != nil {
			continue
		}
		// #nosec G304 -- safe is strictly jailed inside wsRoot.
		raw, rErr := os.ReadFile(safe)
		if rErr != nil {
			continue
		}
		if img := decodeBoundedPNGImage(raw); img != nil {
			return img
		}
	}
	return nil
}
