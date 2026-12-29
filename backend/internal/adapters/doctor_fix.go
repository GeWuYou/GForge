// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DoctorFixStatus values for remediation items.
const (
	FixStatusPlanned = "planned"
	FixStatusApplied = "applied"
	FixStatusManual  = "manual"
	FixStatusOK      = "ok"
	FixStatusFailed  = "failed"
)

// DoctorFixItem describes one planned or applied environment/workspace remediation step.
type DoctorFixItem struct {
	ID             string `json:"id"`
	Category       string `json:"category"` // tool | workspace
	Target         string `json:"target"`
	Status         string `json:"status"`
	Action         string `json:"action"`
	SafeAutoFix    bool   `json:"safeAutoFix"`
	InstallCommand string `json:"installCommand,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

// DoctorFixPlan aggregates safe workspace repairs and OS-specific install commands for missing tools.
type DoctorFixPlan struct {
	OS            string          `json:"os"`
	Arch          string          `json:"arch"`
	Applied       bool            `json:"applied"`
	WorkspacePath string          `json:"workspacePath,omitempty"`
	AutoFixCount  int             `json:"autoFixCount"`
	ManualCount   int             `json:"manualCount"`
	AppliedCount  int             `json:"appliedCount"`
	Items         []DoctorFixItem `json:"items"`
	CheckedAt     time.Time       `json:"checkedAt"`
}

// InstallHintForTool returns an OS-appropriate non-destructive installation command for an optional tool.
func InstallHintForTool(toolName, goos string) string {
	name := strings.ToLower(strings.TrimSpace(toolName))
	switch goos {
	case "darwin":
		switch name {
		case "godot":
			return "brew install --cask godot"
		case "aseprite":
			return "brew install --cask aseprite  # or purchase/build from aseprite.org"
		case "blender":
			return "brew install --cask blender"
		case "ffmpeg", "ffprobe":
			return "brew install ffmpeg"
		case "resvg":
			return "brew install resvg"
		case "msdf-atlas-gen":
			return "Install msdf-atlas-gen from github.com/Chlumsky/msdf-atlas-gen/releases"
		case "python3":
			return "brew install python"
		case "dotnet":
			return "brew install --cask dotnet-sdk"
		}
	case "windows":
		switch name {
		case "godot":
			return "winget install GodotEngine.GodotEngine"
		case "aseprite":
			return "scoop install extras/aseprite  # or purchase/build from aseprite.org"
		case "blender":
			return "winget install BlenderFoundation.Blender"
		case "ffmpeg", "ffprobe":
			return "winget install Gyan.FFmpeg"
		case "resvg":
			return "cargo install resvg  # or download binary from github.com/linebender/resvg/releases"
		case "msdf-atlas-gen":
			return "Install msdf-atlas-gen from github.com/Chlumsky/msdf-atlas-gen/releases"
		case "python3":
			return "winget install Python.Python.3.12"
		case "dotnet":
			return "winget install Microsoft.DotNet.SDK.9"
		}
	default: // linux and other unix
		switch name {
		case "godot":
			return "flatpak install flathub org.godotengine.Godot  # or download Godot 4 binary to ~/.local/bin/godot4"
		case "aseprite":
			return "Install Aseprite from aseprite.org/Steam and ensure `aseprite` is on PATH"
		case "blender":
			return "sudo apt-get install -y blender  # or flatpak install flathub org.blender.Blender"
		case "ffmpeg", "ffprobe":
			return "sudo apt-get install -y ffmpeg"
		case "resvg":
			return "cargo install resvg  # or download release binary to ~/.local/bin/resvg"
		case "msdf-atlas-gen":
			return "Install msdf-atlas-gen from github.com/Chlumsky/msdf-atlas-gen/releases"
		case "python3":
			return "sudo apt-get install -y python3"
		case "dotnet":
			return "sudo apt-get install -y dotnet-sdk-9.0  # or https://dot.net/v1/dotnet-install.sh"
		}
	}
	return fmt.Sprintf("Install %s and add it to PATH", name)
}

// PlanDoctorFixes builds a dry-run remediation plan from tool probes and an optional workspace directory.
func PlanDoctorFixes(probes []ToolProbe, workspaceRoot, goos, goarch string) DoctorFixPlan {
	if strings.TrimSpace(goos) == "" {
		goos = runtime.GOOS
	}
	if strings.TrimSpace(goarch) == "" {
		goarch = runtime.GOARCH
	}
	plan := DoctorFixPlan{
		OS:            goos,
		Arch:          goarch,
		Applied:       false,
		WorkspacePath: strings.TrimSpace(workspaceRoot),
		Items:         make([]DoctorFixItem, 0, len(probes)+4),
		CheckedAt:     time.Now().UTC(),
	}

	for _, p := range probes {
		if p.Status == StatusAvailable {
			continue
		}
		plan.ManualCount++
		plan.Items = append(plan.Items, DoctorFixItem{
			ID:             "install-" + p.Name,
			Category:       "tool",
			Target:         p.Name,
			Status:         FixStatusManual,
			Action:         fmt.Sprintf("Install optional external tool %s", p.Name),
			SafeAutoFix:    false,
			InstallCommand: InstallHintForTool(p.Name, goos),
			Notes:          p.Notes,
		})
	}

	if ws := strings.TrimSpace(workspaceRoot); ws != "" {
		for _, relDir := range []string{".gforge", ".gforge/plugins", ".gforge/tilesets", ".gforge/typography"} {
			full := filepath.Join(ws, filepath.FromSlash(relDir))
			if info, err := os.Stat(full); err != nil || !info.IsDir() {
				plan.AutoFixCount++
				plan.Items = append(plan.Items, DoctorFixItem{
					ID:          "mkdir-" + strings.ReplaceAll(strings.TrimPrefix(relDir, "."), "/", "-"),
					Category:    "workspace",
					Target:      relDir,
					Status:      FixStatusPlanned,
					Action:      fmt.Sprintf("Create missing workspace directory %s", relDir),
					SafeAutoFix: true,
					Notes:       "Safe local workspace directory scaffold (does not modify tracked assets).",
				})
			}
		}
	}
	return plan
}

// ApplyDoctorFixes executes only safe auto-fixable workspace repairs in plan, leaving
// external OS package installs as manual guidance.
func ApplyDoctorFixes(plan DoctorFixPlan) DoctorFixPlan {
	plan.Applied = true
	plan.AppliedCount = 0
	ws := strings.TrimSpace(plan.WorkspacePath)
	for i := range plan.Items {
		item := &plan.Items[i]
		if !item.SafeAutoFix || item.Category != "workspace" || ws == "" {
			continue
		}
		if strings.HasPrefix(item.ID, "mkdir-") {
			target := filepath.Join(ws, filepath.FromSlash(item.Target))
			if err := os.MkdirAll(target, 0o750); err != nil {
				item.Status = FixStatusFailed
				item.Notes = err.Error()
				continue
			}
			item.Status = FixStatusApplied
			plan.AppliedCount++
		}
	}
	return plan
}
