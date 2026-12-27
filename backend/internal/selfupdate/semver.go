// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package selfupdate discovers GitHub Releases, verifies SHA-256 checksums,
// smoke-tests staged binaries, and performs atomic executable self-updates.
package selfupdate

import (
	"strconv"
	"strings"
)

// SemVer represents a parsed semantic version (MAJOR.MINOR.PATCH[-PRERELEASE]).
type SemVer struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

// ParseSemVer parses a semantic version string with an optional leading "v".
func ParseSemVer(raw string) (SemVer, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return SemVer{}, false
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = strings.TrimSpace(s[idx+1:])
		s = s[:idx]
		if pre == "" {
			return SemVer{}, false
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return SemVer{}, false
	}
	maj, ok1 := parseNonNegInt(parts[0])
	minor, ok2 := parseNonNegInt(parts[1])
	pat, ok3 := parseNonNegInt(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return SemVer{}, false
	}
	return SemVer{
		Major:      maj,
		Minor:      minor,
		Patch:      pat,
		Prerelease: pre,
	}, true
}

func parseNonNegInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// String formats the normalized SemVer without a leading "v".
func (v SemVer) String() string {
	base := strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
	if v.Prerelease != "" {
		return base + "-" + v.Prerelease
	}
	return base
}

// NormalizeVersion strips a leading "v" and returns canonical SemVer when valid.
func NormalizeVersion(raw string) string {
	if v, ok := ParseSemVer(raw); ok {
		return v.String()
	}
	return strings.TrimPrefix(strings.TrimSpace(raw), "v")
}

// Compare returns -1 if a < b, 0 if a == b, and +1 if a > b.
func Compare(a, b SemVer) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	if a.Prerelease == b.Prerelease {
		return 0
	}
	if a.Prerelease == "" {
		return 1
	}
	if b.Prerelease == "" {
		return -1
	}
	return comparePrerelease(a.Prerelease, b.Prerelease)
}

func comparePrerelease(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) < n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		if ap[i] == bp[i] {
			continue
		}
		ai, aNum := parseNonNegInt(ap[i])
		bi, bNum := parseNonNegInt(bp[i])
		switch {
		case aNum && bNum:
			return cmpInt(ai, bi)
		case aNum:
			return -1
		case bNum:
			return 1
		case ap[i] < bp[i]:
			return -1
		default:
			return 1
		}
	}
	return cmpInt(len(ap), len(bp))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// IsLocalDevBuild reports whether raw represents an untagged/local development build
// (empty, "dev", non-SemVer, "+local." build metadata, or "-dev" prerelease).
func IsLocalDevBuild(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "dev") {
		return true
	}
	if strings.Contains(s, "+local.") {
		return true
	}
	sv, ok := ParseSemVer(s)
	if !ok {
		return true
	}
	return sv.Prerelease == "dev" || strings.HasPrefix(sv.Prerelease, "dev.")
}

// IsNewer reports whether candidate is strictly newer than current.
// Local dev builds return false.
func IsNewer(current, candidate string) bool {
	if IsLocalDevBuild(current) {
		return false
	}
	cur, okCur := ParseSemVer(current)
	cand, okCand := ParseSemVer(candidate)
	if !okCur || !okCand {
		return false
	}
	return Compare(cand, cur) > 0
}
