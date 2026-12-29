// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package enginekits

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	defaultBridgeTimeout = 3 * time.Second
	maxBridgeRespBytes   = 4096
)

// HotReloadEvent is the JSON payload POSTed to a local game editor's loopback hot-reload bridge.
type HotReloadEvent struct {
	WorkspaceSlug string   `json:"workspaceSlug"`
	Event         string   `json:"event"`
	Artifacts     []string `json:"artifacts,omitempty"`
	Timestamp     string   `json:"timestamp"`
}

// ValidateBridgeURL strictly validates that rawURL is an http or https URL targeting a
// loopback host (127.0.0.1, localhost, or [::1]) without embedded credentials to prevent SSRF.
func ValidateBridgeURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, domain.InvalidInputError("hot-reload bridge URL is required", nil)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("invalid bridge URL: %v", err), nil)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, domain.InvalidInputError(fmt.Sprintf("bridge URL scheme %q is not allowed (expected http or https)", u.Scheme), nil)
	}
	if u.User != nil {
		return nil, domain.InvalidInputError("bridge URL must not contain userinfo credentials", nil)
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, domain.InvalidInputError("bridge URL must include a loopback host", nil)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("bridge URL host %q is rejected: only loopback hosts (127.0.0.1, localhost, [::1]) are permitted", host), nil)
	}
	if portStr := u.Port(); portStr != "" {
		port, pErr := strconv.Atoi(portStr)
		if pErr != nil || port < 1 || port > 65535 {
			return nil, domain.InvalidInputError(fmt.Sprintf("invalid bridge URL port %q", portStr), nil)
		}
	}
	return u, nil
}

// NotifyHotReload sends a JSON POST hot-reload notification to a strictly validated loopback bridgeURL.
func NotifyHotReload(ctx context.Context, bridgeURL string, ev HotReloadEvent, client *http.Client) error {
	u, err := ValidateBridgeURL(bridgeURL)
	if err != nil {
		return err
	}
	if strings.TrimSpace(ev.Event) == "" {
		ev.Event = "export.completed"
	}
	if strings.TrimSpace(ev.Timestamp) == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}

	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal hot-reload event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build hot-reload request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GForge-HotReload/1.0")

	cli := client
	if cli == nil {
		cli = &http.Client{
			Timeout: defaultBridgeTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return domain.InvalidInputError("hot-reload bridge redirects are disallowed", nil)
			},
		}
	}

	resp, err := cli.Do(req) //nolint:gosec // G704: bridge URL strictly verified loopback-only via ValidateBridgeURL
	if err != nil {
		return fmt.Errorf("send hot-reload notification to %s: %w", u.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBridgeRespBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hot-reload bridge returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
