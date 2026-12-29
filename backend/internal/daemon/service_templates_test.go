// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"strings"
	"testing"
)

func TestCrossPlatformServiceTemplates(t *testing.T) {
	paths := ResolvePaths("/tmp/gforge-data", "/tmp/gforge-state")

	plist := RenderLaunchdPlist("/usr/local/bin/gforge", paths, 4173)
	for _, want := range []string{
		"<string>" + LaunchdLabel + "</string>",
		"<string>/usr/local/bin/gforge</string>",
		"<string>--foreground</string>",
		"<string>4173</string>",
		"GFORGE_MANAGED_SERVICE",
		"<string>launchd</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Fatalf("launchd plist missing %q:\n%s", want, plist)
		}
	}

	winXML := RenderWindowsTaskXML(`C:\Tools\gforge.exe`, paths, 4173)
	for _, want := range []string{
		"<Command>C:\\Tools\\gforge.exe</Command>",
		"daemon run --foreground --host 127.0.0.1 --port 4173",
		"<LogonTrigger>",
	} {
		if !strings.Contains(winXML, want) {
			t.Fatalf("windows task xml missing %q:\n%s", want, winXML)
		}
	}

	args := BuildWindowsTaskCreateArgs(`C:\Temp\gforge-task.xml`)
	if len(args) != 6 || args[0] != "/Create" || args[2] != WindowsTaskName {
		t.Fatalf("unexpected schtasks args: %v", args)
	}
}
