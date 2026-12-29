// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
)

const maxRemoteUploadBytes = 24 << 20

// RemoteAPIError represents a structured HTTP error returned by a remote GForge server.
type RemoteAPIError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"httpStatus"`
	Method     string `json:"-"`
	Path       string `json:"-"`
}

// Error implements the error interface while preserving HTTP status context for logs and callers.
func (e *RemoteAPIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Method != "" || e.Path != "" {
		if e.Message != "" {
			return fmt.Sprintf("remote %s %s returned HTTP %d (%s): %s", e.Method, e.Path, e.HTTPStatus, e.Code, e.Message)
		}
		return fmt.Sprintf("remote %s %s returned HTTP %d", e.Method, e.Path, e.HTTPStatus)
	}
	if e.Message != "" {
		return fmt.Sprintf("HTTP %d (%s): %s", e.HTTPStatus, e.Code, e.Message)
	}
	return fmt.Sprintf("HTTP %d", e.HTTPStatus)
}

// RemoteClient forwards CLI API requests to a remote GForge server when --server / GFORGE_URL is configured.
type RemoteClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// ValidateRemoteServerURL enforces HTTPS for non-loopback remote servers while permitting
// plaintext http:// strictly on loopback hosts (localhost, 127.0.0.1, [::1]).
func ValidateRemoteServerURL(rawURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if trimmed == "" {
		return "", domain.InvalidInputError("remote server URL is required", nil)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" || strings.TrimSpace(u.Hostname()) == "" {
		return "", domain.InvalidInputError(fmt.Sprintf("invalid remote server URL %q", rawURL), nil)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
		return trimmed, nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return trimmed, nil
		}
		return "", domain.InvalidInputError(
			fmt.Sprintf("insecure http:// remote server %q is only permitted for loopback hosts (localhost, 127.0.0.1, [::1]); use https://", rawURL),
			nil,
		)
	default:
		return "", domain.InvalidInputError(
			fmt.Sprintf("unsupported remote server URL scheme %q (expected https:// or loopback http://)", u.Scheme),
			nil,
		)
	}
}

func isLoopbackHost(host string) bool {
	clean := strings.TrimSpace(strings.Trim(host, "[]"))
	if clean == "" {
		return false
	}
	if strings.EqualFold(clean, "localhost") {
		return true
	}
	ip := net.ParseIP(clean)
	return ip != nil && ip.IsLoopback()
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	schemeA := strings.ToLower(a.Scheme)
	schemeB := strings.ToLower(b.Scheme)
	if schemeA != schemeB {
		return false
	}
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return effectivePort(schemeA, a.Port()) == effectivePort(schemeB, b.Port())
}

func effectivePort(scheme, port string) string {
	if port != "" {
		return port
	}
	if scheme == "https" {
		return "443"
	}
	if scheme == "http" {
		return "80"
	}
	return ""
}

func remoteCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) == 0 {
		return nil
	}
	prev := via[len(via)-1]
	prevScheme := strings.ToLower(prev.URL.Scheme)
	nextScheme := strings.ToLower(req.URL.Scheme)
	if prevScheme == "https" && nextScheme != "https" {
		return domain.InvalidInputError(
			fmt.Sprintf("refusing insecure redirect protocol downgrade from %s to %s", prevScheme, nextScheme),
			nil,
		)
	}
	if nextScheme == "http" && !isLoopbackHost(req.URL.Hostname()) {
		return domain.InvalidInputError(
			fmt.Sprintf("refusing redirect to non-loopback plaintext http host %q", req.URL.Hostname()),
			nil,
		)
	}
	if !sameOrigin(via[0].URL, req.URL) || !sameOrigin(prev.URL, req.URL) {
		req.Header.Del("Authorization")
	}
	return nil
}

// NewRemoteClient constructs a hardened RemoteClient for baseURL with optional Bearer token.
func NewRemoteClient(baseURL, token string) *RemoteClient {
	return &RemoteClient{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:   strings.TrimSpace(token),
		HTTP: &http.Client{
			Timeout:       60 * time.Second,
			CheckRedirect: remoteCheckRedirect,
		},
	}
}

// Validate verifies that the client's BaseURL satisfies transport security requirements.
func (c *RemoteClient) Validate() error {
	if c == nil {
		return domain.InvalidInputError("remote client is nil", nil)
	}
	clean, err := ValidateRemoteServerURL(c.BaseURL)
	if err != nil {
		return err
	}
	c.BaseURL = clean
	return nil
}

func (c *RemoteClient) httpClient() *http.Client {
	if c.HTTP == nil {
		return &http.Client{
			Timeout:       60 * time.Second,
			CheckRedirect: remoteCheckRedirect,
		}
	}
	if c.HTTP.CheckRedirect == nil {
		cp := *c.HTTP
		cp.CheckRedirect = remoteCheckRedirect
		return &cp
	}
	return c.HTTP
}

// DoJSON issues a JSON HTTP request against the remote GForge server and returns raw response bytes.
func (c *RemoteClient) DoJSON(ctx context.Context, method, reqPath string, body any) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	endpoint := c.BaseURL + "/" + strings.TrimLeft(reqPath, "/")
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
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("remote request %s %s: %w", method, endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, parseRemoteAPIError(method, reqPath, resp.StatusCode, raw)
	}
	return raw, nil
}

// DecodeJSON issues a JSON HTTP request and unmarshals the response body into dst.
func (c *RemoteClient) DecodeJSON(ctx context.Context, method, reqPath string, body any, dst any) error {
	raw, err := c.DoJSON(ctx, method, reqPath, body)
	if err != nil {
		return err
	}
	if dst == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode remote response from %s %s: %w", method, reqPath, err)
	}
	return nil
}

// StreamSSE connects to an SSE endpoint and invokes onEvent until context cancellation or onEvent returns false.
func (c *RemoteClient) StreamSSE(ctx context.Context, reqPath string, onEvent func(event, data string) bool) error {
	if err := c.Validate(); err != nil {
		return err
	}
	endpoint := c.BaseURL + "/" + strings.TrimLeft(reqPath, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set(daemon.HeaderClient, "cli")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	baseClient := c.httpClient()
	streamClient := &http.Client{
		Transport:     baseClient.Transport,
		CheckRedirect: baseClient.CheckRedirect,
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return parseRemoteAPIError(http.MethodGet, reqPath, resp.StatusCode, raw)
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

func parseRemoteAPIError(method, reqPath string, statusCode int, raw []byte) *RemoteAPIError {
	var parsed struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}
	code := strings.TrimSpace(parsed.Code)
	if code == "" {
		code = defaultErrorCodeForHTTPStatus(statusCode)
	}
	msg := strings.TrimSpace(parsed.Message)
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
		if msg == "" {
			msg = http.StatusText(statusCode)
		}
	}
	return &RemoteAPIError{
		Code:       code,
		Message:    msg,
		HTTPStatus: statusCode,
		Method:     method,
		Path:       reqPath,
	}
}

// resolveRemoteImageArg prepares a local or remote workspace-relative image path for remote HTTP APIs.
// Local regular files are read and base64-encoded so they can be uploaded safely; non-existent clean
// relative paths are forwarded as workspace-relative paths; missing host-absolute or escaping paths fail clearly.
func resolveRemoteImageArg(rawPath string) (dataBase64 string, remotePath string, err error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", "", nil
	}
	info, statErr := os.Stat(trimmed)
	if statErr == nil {
		if info.IsDir() {
			return "", "", domain.InvalidInputError(fmt.Sprintf("image path %q is a directory", trimmed), nil)
		}
		if info.Size() > maxRemoteUploadBytes {
			return "", "", domain.InvalidInputError(
				fmt.Sprintf("local image %q exceeds %d byte remote upload limit", trimmed, maxRemoteUploadBytes),
				nil,
			)
		}
		raw, readErr := os.ReadFile(trimmed) //nolint:gosec // G304: explicit user CLI input file path
		if readErr != nil {
			return "", "", domain.InvalidInputError(fmt.Sprintf("read local image %q: %v", trimmed, readErr), nil)
		}
		return base64.StdEncoding.EncodeToString(raw), "", nil
	}
	if !os.IsNotExist(statErr) {
		return "", "", domain.InvalidInputError(fmt.Sprintf("inspect local image %q: %v", trimmed, statErr), nil)
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) || (len(trimmed) >= 2 && trimmed[1] == ':') {
		return "", "", domain.InvalidInputError(
			fmt.Sprintf("local file %q not found; host-absolute paths cannot be forwarded to a remote server", trimmed),
			map[string]string{"path": trimmed},
		)
	}
	cleaned := path.Clean(filepath.ToSlash(trimmed))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", "", domain.PathEscapeError(trimmed)
	}
	return "", cleaned, nil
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
