// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Command i18n-snapshot exports canonical backend error and gate message keys to JSON.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/GeWuYou/GForge/internal/domain"
)

func main() {
	outPath := flag.String("out", "../frontend/checks/backend-keys.json", "output JSON file path")
	flag.Parse()

	payload := map[string]any{
		"schemaVersion": 1,
		"messageKeys":   domain.AllMessageKeys(),
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal keys: %v\n", err)
		os.Exit(1)
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o750); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outPath, raw, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *outPath, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", *outPath)
}
