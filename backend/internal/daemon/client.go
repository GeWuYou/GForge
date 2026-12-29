// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// IPC HTTP header constants identifying local CLI requests to the Studio daemon.
const (
	HeaderClient    = "X-GForge-Client"
	HeaderClientCLI = "cli"
)

const (
	defaultClientTimeout = 2 * time.Second
	maxIPCResponseBytes  = 1 << 20
)

// ClientOption configures a local daemon IPC Client.
type ClientOption func(*Client)

// WithHTTPClient overrides the underlying http.Client.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithTimeout overrides the IPC HTTP timeout.
func WithTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

// HealthInfo decodes /api/v1/health responses.
type HealthInfo struct {
	Status    string    `json:"status"`
	Version   string    `json:"version"`
	GitCommit string    `json:"gitCommit,omitempty"`
	StartedAt time.Time `json:"startedAt"`
}

// RegisterWorkspaceRequest matches the OpenAPI RegisterWorkspaceRequest payload.
type RegisterWorkspaceRequest struct {
	Path          string `json:"path"`
	Slug          string `json:"slug,omitempty"`
	Name          string `json:"name,omitempty"`
	Engine        string `json:"engine,omitempty"`
	InitIfMissing bool   `json:"initIfMissing,omitempty"`
}

// Client communicates with a locally running GForge Studio daemon over loopback HTTP.
type Client struct {
	httpClient *http.Client
}

// NewClient constructs a local CLI-to-daemon HTTP client with a 2-second default timeout.
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: defaultClientTimeout},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Health probes GET /api/v1/health on baseURL and succeeds on HTTP 200.
func (c *Client) Health(ctx context.Context, baseURL string) error {
	_, err := c.HealthDetails(ctx, baseURL)
	return err
}

// HealthDetails probes GET /api/v1/health and decodes the JSON HealthInfo payload.
func (c *Client) HealthDetails(ctx context.Context, baseURL string) (HealthInfo, error) {
	endpoint, err := buildEndpoint(baseURL, "/api/v1/health")
	if err != nil {
		return HealthInfo{}, err
	}
	raw, err := c.doJSON(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return HealthInfo{}, err
	}
	var info HealthInfo
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &info); err != nil {
			return HealthInfo{}, fmt.Errorf("decode health response: %w", err)
		}
	}
	return info, nil
}

// DaemonStatus queries GET /api/v1/daemon/status on baseURL.
func (c *Client) DaemonStatus(ctx context.Context, baseURL string) (Status, error) {
	endpoint, err := buildEndpoint(baseURL, "/api/v1/daemon/status")
	if err != nil {
		return Status{}, err
	}
	raw, err := c.doJSON(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(raw, &st); err != nil {
		return Status{}, fmt.Errorf("decode daemon status: %w", err)
	}
	return st, nil
}

// NotifyTopics pushes topic invalidation notices from a CLI command to the running daemon.
func (c *Client) NotifyTopics(ctx context.Context, baseURL string, topics []string) error {
	if len(topics) == 0 {
		return nil
	}
	endpoint, err := buildEndpoint(baseURL, "/api/v1/daemon/notify")
	if err != nil {
		return err
	}
	payload := struct {
		Topics []string `json:"topics"`
	}{Topics: topics}
	_, err = c.doJSON(ctx, http.MethodPost, endpoint, payload)
	return err
}

// Shutdown requests graceful daemon termination via POST /api/v1/daemon/shutdown (cross-platform including Windows).
func (c *Client) Shutdown(ctx context.Context, baseURL string) error {
	endpoint, err := buildEndpoint(baseURL, "/api/v1/daemon/shutdown")
	if err != nil {
		return err
	}
	_, err = c.doJSON(ctx, http.MethodPost, endpoint, map[string]any{})
	return err
}

// RegisterWorkspace registers or refreshes a local workspace via POST /api/v1/workspaces.
func (c *Client) RegisterWorkspace(ctx context.Context, baseURL string, req RegisterWorkspaceRequest) error {
	if strings.TrimSpace(req.Path) == "" {
		return errors.New("workspace path is required")
	}
	endpoint, err := buildEndpoint(baseURL, "/api/v1/workspaces")
	if err != nil {
		return err
	}
	_, err = c.doJSON(ctx, http.MethodPost, endpoint, req)
	return err
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request JSON: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set(HeaderClient, HeaderClientCLI)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req) //nolint:gosec // G704: local loopback daemon IPC client
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxIPCResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("daemon %s %s returned HTTP %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func buildEndpoint(baseURL, apiPath string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "", errors.New("daemon base URL is empty")
	}
	return base + apiPath, nil
}
