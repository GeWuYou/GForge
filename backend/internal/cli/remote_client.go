// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
)

// RemoteClient forwards CLI API requests to a remote GForge server when --server / GFORGE_URL is configured.
type RemoteClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// NewRemoteClient constructs a RemoteClient for baseURL with optional Bearer token.
func NewRemoteClient(baseURL, token string) *RemoteClient {
	return &RemoteClient{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:   strings.TrimSpace(token),
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

// DoJSON issues a JSON HTTP request against the remote GForge server and returns raw response bytes.
func (c *RemoteClient) DoJSON(ctx context.Context, method, path string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	endpoint := c.BaseURL + "/" + strings.TrimLeft(path, "/")
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set(daemon.HeaderClient, "cli")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("remote request %s %s: %w", method, endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("remote %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

// DecodeJSON issues a JSON HTTP request and unmarshals the response body into dst.
func (c *RemoteClient) DecodeJSON(ctx context.Context, method, path string, body any, dst any) error {
	raw, err := c.DoJSON(ctx, method, path, body)
	if err != nil {
		return err
	}
	if dst == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode remote response from %s %s: %w", method, path, err)
	}
	return nil
}

// StreamSSE connects to an SSE endpoint and invokes onEvent until context cancellation or onEvent returns false.
func (c *RemoteClient) StreamSSE(ctx context.Context, path string, onEvent func(event, data string) bool) error {
	endpoint := c.BaseURL + "/" + strings.TrimLeft(path, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set(daemon.HeaderClient, "cli")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	streamClient := &http.Client{Transport: c.HTTP.Transport}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote SSE %s returned HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 16*1024), 1<<20)
	curEvent := "message"
	var dataLines []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(dataLines) > 0 {
				keepGoing := onEvent(curEvent, strings.Join(dataLines, "\n"))
				curEvent = "message"
				dataLines = dataLines[:0]
				if !keepGoing {
					return nil
				}
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			curEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	return scanner.Err()
}

func (rt *Runtime) writeFormattedRawJSON(raw []byte) error {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, bytes.TrimSpace(raw), "", "  "); err == nil {
		pretty.WriteByte('\n')
		_, wErr := rt.Stdout.Write(pretty.Bytes())
		return wErr
	}
	_, wErr := rt.Stdout.Write(append(bytes.TrimRight(raw, "\n"), '\n'))
	return wErr
}
