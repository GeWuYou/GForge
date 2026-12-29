// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"fmt"
	"strings"
)

const (
	// LaunchdLabel is the macOS LaunchAgent reverse-DNS service label.
	LaunchdLabel = "io.gewuyou.gforge"
	// WindowsTaskName is the Windows Scheduled Task name for the background Studio daemon.
	WindowsTaskName = "GForgeStudioDaemon"
)

// RenderLaunchdPlist renders a macOS ~/Library/LaunchAgents/io.gewuyou.gforge.plist file.
func RenderLaunchdPlist(exePath string, paths Paths, port int) string {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = "gforge"
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>run</string>
    <string>--foreground</string>
    <string>--host</string>
    <string>%s</string>
    <string>--port</string>
    <string>%d</string>
    <string>--data-dir</string>
    <string>%s</string>
    <string>--state-dir</string>
    <string>%s</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>GFORGE_MANAGED_SERVICE</key>
    <string>launchd</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, LaunchdLabel, escapeXML(exe), DefaultHost, port, escapeXML(paths.DataDir), escapeXML(paths.StateDir), escapeXML(paths.LogFile), escapeXML(paths.LogFile))
}

// RenderWindowsTaskXML renders a Windows Scheduled Task XML definition for running GForge Studio at user logon.
func RenderWindowsTaskXML(exePath string, paths Paths, port int) string {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = "gforge.exe"
	}
	args := fmt.Sprintf(`daemon run --foreground --host %s --port %d --data-dir "%s" --state-dir "%s"`,
		DefaultHost, port, paths.DataDir, paths.StateDir)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>GForge Local Studio Daemon</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
    </LogonTrigger>
  </Triggers>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
    </Exec>
  </Actions>
</Task>
`, escapeXML(exe), escapeXML(args))
}

// BuildWindowsTaskCreateArgs returns the schtasks argument slice for importing xmlPath.
func BuildWindowsTaskCreateArgs(xmlPath string) []string {
	return []string{"/Create", "/TN", WindowsTaskName, "/XML", xmlPath, "/F"}
}

func escapeXML(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	).Replace(s)
}
