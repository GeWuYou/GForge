// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

// BuildStepConfig declares one step under [[build.steps]] in gforge.toml.
type BuildStepConfig struct {
	ID          string            `toml:"id" json:"id"`
	Domain      string            `toml:"domain" json:"domain"`
	Action      string            `toml:"action" json:"action"`
	TargetID    string            `toml:"targetId,omitempty" json:"targetId,omitempty"`
	DependsOn   []string          `toml:"dependsOn,omitempty" json:"dependsOn,omitempty"`
	Inputs      []string          `toml:"inputs,omitempty" json:"inputs,omitempty"`
	Outputs     []string          `toml:"outputs,omitempty" json:"outputs,omitempty"`
	Targets     []string          `toml:"targets,omitempty" json:"targets,omitempty"`
	Params      map[string]string `toml:"params,omitempty" json:"params,omitempty"`
	ToolVersion string            `toml:"toolVersion,omitempty" json:"toolVersion,omitempty"`
}

// BuildConfig configures declarative [build] / [[build.steps]] DAG and CAS caching in gforge.toml.
type BuildConfig struct {
	CacheDir  string            `toml:"cacheDir,omitempty" json:"cacheDir,omitempty"`
	RemoteCAS bool              `toml:"remoteCas,omitempty" json:"remoteCas,omitempty"`
	Steps     []BuildStepConfig `toml:"steps,omitempty" json:"steps,omitempty"`
}

// LicensePolicyConfig configures [license_policy] SPDX and AI-provenance disclosure gates in gforge.toml.
type LicensePolicyConfig struct {
	AllowedSPDX         []string `toml:"allowedSpdx,omitempty" json:"allowedSpdx,omitempty"`
	DeniedSPDX          []string `toml:"deniedSpdx,omitempty" json:"deniedSpdx,omitempty"`
	RequireLicense      bool     `toml:"requireLicense,omitempty" json:"requireLicense,omitempty"`
	RequireAIDisclosure bool     `toml:"requireAiDisclosure,omitempty" json:"requireAiDisclosure,omitempty"`
}

// BudgetsConfig configures [budgets] runtime VRAM and audio-bank memory ceilings in gforge.toml.
type BudgetsConfig struct {
	MaxTextureWidth   int     `toml:"maxTextureWidth,omitempty" json:"maxTextureWidth,omitempty"`
	MaxTextureHeight  int     `toml:"maxTextureHeight,omitempty" json:"maxTextureHeight,omitempty"`
	MaxTotalVramMB    float64 `toml:"maxTotalVramMB,omitempty" json:"maxTotalVramMB,omitempty"`
	VRAMFormat        string  `toml:"vramFormat,omitempty" json:"vramFormat,omitempty"`
	MaxAudioBankMB    float64 `toml:"maxAudioBankMB,omitempty" json:"maxAudioBankMB,omitempty"`
	RequirePowerOfTwo bool    `toml:"requirePowerOfTwo,omitempty" json:"requirePowerOfTwo,omitempty"`
}

// BridgeConfig configures optional [bridge] loopback editor hot-reload notifications in gforge.toml.
type BridgeConfig struct {
	HotReloadURL   string `toml:"hotReloadUrl,omitempty" json:"hotReloadUrl,omitempty"`
	NotifyOnExport *bool  `toml:"notifyOnExport,omitempty" json:"notifyOnExport,omitempty"`
	NotifyOnBuild  *bool  `toml:"notifyOnBuild,omitempty" json:"notifyOnBuild,omitempty"`
}
