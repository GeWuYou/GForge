// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Command openapi-check validates static OpenAPI 3.0 contract structure and operation invariants.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

type openAPIDoc struct {
	OpenAPI string `yaml:"openapi"`
	Info    struct {
		Title   string `yaml:"title"`
		Version string `yaml:"version"`
	} `yaml:"info"`
	Paths map[string]map[string]operation `yaml:"paths"`
}

type operation struct {
	OperationID string         `yaml:"operationId"`
	Summary     string         `yaml:"summary"`
	Responses   map[string]any `yaml:"responses"`
}

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true,
}

func main() {
	specPath := flag.String("spec", "../openapi/openapi.yaml", "path to openapi.yaml")
	flag.Parse()

	if err := run(*specPath); err != nil {
		fmt.Fprintf(os.Stderr, "openapi-check failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("openapi-check PASSED.")
}

func run(specPath string) error {
	raw, err := os.ReadFile(specPath) //nolint:gosec // G304: explicit CLI -spec flag path
	if err != nil {
		return fmt.Errorf("read %s: %w", specPath, err)
	}
	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse yaml: %w", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.0.") {
		return fmt.Errorf("unsupported openapi version %q", doc.OpenAPI)
	}
	if strings.TrimSpace(doc.Info.Title) == "" || strings.TrimSpace(doc.Info.Version) == "" {
		return fmt.Errorf("info.title and info.version are required")
	}
	if len(doc.Paths) == 0 {
		return fmt.Errorf("paths must not be empty")
	}
	seen := make(map[string]string)
	for route, methods := range doc.Paths {
		if !strings.HasPrefix(route, "/api/v1/") {
			return fmt.Errorf("route %q must begin with /api/v1/", route)
		}
		for method, op := range methods {
			if !httpMethods[strings.ToLower(method)] {
				continue
			}
			id := strings.TrimSpace(op.OperationID)
			if id == "" {
				return fmt.Errorf("%s %s missing operationId", strings.ToUpper(method), route)
			}
			if prev, dup := seen[id]; dup {
				return fmt.Errorf("duplicate operationId %q on %s and %s %s", id, prev, strings.ToUpper(method), route)
			}
			seen[id] = strings.ToUpper(method) + " " + route
			if len(op.Responses) == 0 {
				return fmt.Errorf("%s %s (%s) must declare responses", strings.ToUpper(method), route, id)
			}
		}
	}
	return nil
}
