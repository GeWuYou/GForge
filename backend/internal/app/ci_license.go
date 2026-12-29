// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// Asset license & AI-provenance CI gate rule IDs.
const (
	RuleLIC001 = "LIC001" // Missing SPDX license metadata when requireLicense is enabled
	RuleLIC002 = "LIC002" // Denied or non-allowlisted SPDX license
	RuleLIC003 = "LIC003" // Missing AI-provenance origin disclosure when requireAiDisclosure is enabled
)

func ciCheckLicensePolicy(wsPath string, wantDomain func(string) bool) []CIFinding {
	cfg, err := workspace.LoadConfig(wsPath)
	if err != nil || cfg.LicensePolicy == nil {
		return nil
	}
	pol := cfg.LicensePolicy
	if !pol.RequireLicense && !pol.RequireAIDisclosure && len(pol.AllowedSPDX) == 0 && len(pol.DeniedSPDX) == 0 {
		return nil
	}

	allowed := make(map[string]bool, len(pol.AllowedSPDX))
	for _, s := range pol.AllowedSPDX {
		if clean := strings.ToUpper(strings.TrimSpace(s)); clean != "" {
			allowed[clean] = true
		}
	}
	denied := make(map[string]bool, len(pol.DeniedSPDX))
	for _, s := range pol.DeniedSPDX {
		if clean := strings.ToUpper(strings.TrimSpace(s)); clean != "" {
			denied[clean] = true
		}
	}

	entries := collectManagedSbomEntries(wsPath)
	var out []CIFinding
	for _, e := range entries {
		if !wantDomain(e.Domain) {
			continue
		}
		out = append(out, evaluateEntryLicensePolicy(e, pol, allowed, denied)...)
	}
	return out
}

func evaluateEntryLicensePolicy(
	e SbomAssetEntry,
	pol *workspace.LicensePolicyConfig,
	allowed, denied map[string]bool,
) []CIFinding {
	var findings []CIFinding
	lic := strings.TrimSpace(e.LicenseSPDX)
	licNorm := strings.ToUpper(lic)

	if lic == "" {
		if pol.RequireLicense {
			findings = append(findings, CIFinding{
				RuleID:   RuleLIC001,
				Severity: "error",
				Domain:   e.Domain,
				TargetID: e.ID,
				Path:     e.Path,
				Message:  fmt.Sprintf("asset %s/%s is missing required provenance.licenseSpdx", e.Domain, e.ID),
			})
		}
	} else {
		if denied[licNorm] {
			findings = append(findings, CIFinding{
				RuleID:   RuleLIC002,
				Severity: "error",
				Domain:   e.Domain,
				TargetID: e.ID,
				Path:     e.Path,
				Message:  fmt.Sprintf("asset %s/%s uses denied SPDX license %q", e.Domain, e.ID, lic),
			})
		} else if len(allowed) > 0 && !allowed[licNorm] {
			findings = append(findings, CIFinding{
				RuleID:   RuleLIC002,
				Severity: "error",
				Domain:   e.Domain,
				TargetID: e.ID,
				Path:     e.Path,
				Message:  fmt.Sprintf("asset %s/%s uses unlisted SPDX license %q (not in [license_policy].allowedSpdx)", e.Domain, e.ID, lic),
			})
		}
	}

	origin := strings.TrimSpace(e.Origin)
	if pol.RequireAIDisclosure {
		if origin == "" || !domain.IsValidOrigin(origin) {
			findings = append(findings, CIFinding{
				RuleID:   RuleLIC003,
				Severity: "error",
				Domain:   e.Domain,
				TargetID: e.ID,
				Path:     e.Path,
				Message:  fmt.Sprintf("asset %s/%s is missing required provenance.origin disclosure (human|ai_assisted|ai_generated|third_party|procedural)", e.Domain, e.ID),
			})
		}
	}
	return findings
}
