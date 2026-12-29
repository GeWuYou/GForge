// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
)

// FormatCISARIF formats a CIReport as a SARIF 2.1.0 JSON document.
func FormatCISARIF(report CIReport, toolVersion string) ([]byte, error) {
	if strings.TrimSpace(toolVersion) == "" {
		toolVersion = "dev"
	}
	ruleMap := make(map[string]map[string]any)
	results := make([]map[string]any, 0, len(report.Findings))
	for _, f := range report.Findings {
		ruleID := firstNonEmpty(f.RuleID, "GFORGE_CI")
		if _, ok := ruleMap[ruleID]; !ok {
			ruleMap[ruleID] = map[string]any{
				"id":               ruleID,
				"shortDescription": map[string]any{"text": ruleID},
			}
		}
		level := "warning"
		if f.Severity == "error" {
			level = "error"
		}
		uri := f.Path
		if uri == "" {
			uri = "gforge.toml"
		}
		results = append(results, map[string]any{
			"ruleId":  ruleID,
			"level":   level,
			"message": map[string]any{"text": f.Message},
			"locations": []map[string]any{
				{
					"physicalLocation": map[string]any{
						"artifactLocation": map[string]any{"uri": uri},
					},
				},
			},
		})
	}

	ruleIDs := make([]string, 0, len(ruleMap))
	for k := range ruleMap {
		ruleIDs = append(ruleIDs, k)
	}
	sort.Strings(ruleIDs)
	rules := make([]map[string]any, 0, len(ruleIDs))
	for _, k := range ruleIDs {
		rules = append(rules, ruleMap[k])
	}

	doc := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]any{
			{
				"tool": map[string]any{
					"driver": map[string]any{
						"name":           "GForge",
						"version":        toolVersion,
						"informationUri": "https://github.com/GeWuYou/GForge",
						"rules":          rules,
					},
				},
				"results": results,
			},
		},
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

type junitTestSuites struct {
	XMLName xml.Name         `xml:"testsuites"`
	Tests   int              `xml:"tests,attr"`
	Failed  int              `xml:"failures,attr"`
	Suites  []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	Name      string          `xml:"name,attr"`
	Tests     int             `xml:"tests,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	TimeSec   string          `xml:"time,attr"`
	TestCases []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	ClassName string        `xml:"classname,attr"`
	Name      string        `xml:"name,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
}

type junitFailure struct {
	Type    string `xml:"type,attr"`
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// FormatCIJUnit formats a CIReport as a JUnit XML document.
func FormatCIJUnit(report CIReport) ([]byte, error) {
	cases := make([]junitTestCase, 0, max(1, len(report.Findings)))
	failures := 0
	for _, f := range report.Findings {
		name := firstNonEmpty(f.TargetID, f.Path, f.RuleID)
		tc := junitTestCase{
			ClassName: "gforge." + firstNonEmpty(f.Domain, "workspace"),
			Name:      fmt.Sprintf("%s:%s", f.RuleID, name),
		}
		if f.Severity == "error" {
			failures++
			tc.Failure = &junitFailure{
				Type:    f.RuleID,
				Message: f.Message,
				Body:    fmt.Sprintf("path=%s target=%s: %s", f.Path, f.TargetID, f.Message),
			}
		}
		cases = append(cases, tc)
	}
	if len(cases) == 0 {
		cases = append(cases, junitTestCase{
			ClassName: "gforge.workspace",
			Name:      fmt.Sprintf("%s (%d assets)", report.WorkspaceSlug, report.AssetsChecked),
		})
	}
	doc := junitTestSuites{
		Tests:  len(cases),
		Failed: failures,
		Suites: []junitTestSuite{
			{
				Name:      "gforge-ci:" + report.WorkspaceSlug,
				Tests:     len(cases),
				Failures:  failures,
				Errors:    0,
				TimeSec:   fmt.Sprintf("%.3f", float64(report.DurationMs)/1000.0),
				TestCases: cases,
			},
		},
	}
	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(raw, '\n')...), nil
}

// FormatCIGitHub formats a CIReport as GitHub Actions workflow annotations.
func FormatCIGitHub(report CIReport) string {
	if len(report.Findings) == 0 {
		return fmt.Sprintf("::notice title=GForge CI::Workspace %s passed (%d asset(s) checked)\n", report.WorkspaceSlug, report.AssetsChecked)
	}
	var b strings.Builder
	for _, f := range report.Findings {
		cmd := "warning"
		if f.Severity == "error" {
			cmd = "error"
		}
		file := escapeGitHubParam(firstNonEmpty(f.Path, "gforge.toml"))
		title := escapeGitHubParam(fmt.Sprintf("%s (%s)", f.RuleID, firstNonEmpty(f.Domain, "workspace")))
		msg := escapeGitHubData(f.Message)
		fmt.Fprintf(&b, "::%s file=%s,title=%s::%s\n", cmd, file, title, msg)
	}
	return b.String()
}

func escapeGitHubParam(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}

func escapeGitHubData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}
