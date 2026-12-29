// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	s3DefaultRegion = "us-east-1"
	s3ServiceName   = "s3"
	emptySHA256Hex  = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// S3Config holds parsed s3:// BlobStore connection parameters.
type S3Config struct {
	URI             string
	Bucket          string
	Prefix          string
	Region          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	PathStyle       bool
	HTTPClient      *http.Client
	NowFunc         func() time.Time
}

// S3Store implements BlobStore over any S3-compatible object store using AWS Signature Version 4.
type S3Store struct {
	cfg    S3Config
	client *http.Client
	nowFn  func() time.Time
}

var _ BlobStore = (*S3Store)(nil)

// ParseS3URI parses `s3://bucket[/prefix][?endpoint=...&region=...&pathStyle=true]` with env fallbacks.
func ParseS3URI(rawURI string, client *http.Client) (S3Config, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil || !strings.EqualFold(u.Scheme, "s3") {
		return S3Config{}, domain.InvalidInputError("invalid s3:// blob store URI", nil)
	}
	bucket := strings.TrimSpace(u.Host)
	if bucket == "" {
		return S3Config{}, domain.InvalidInputError("s3:// URI requires a bucket name", nil)
	}
	q := u.Query()
	region := firstNonEmptyStr(q.Get("region"), os.Getenv("GFORGE_S3_REGION"), os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), s3DefaultRegion)
	endpoint := firstNonEmptyStr(q.Get("endpoint"), os.Getenv("GFORGE_S3_ENDPOINT"), os.Getenv("AWS_ENDPOINT_URL_S3"))
	pathStyle := strings.EqualFold(q.Get("pathStyle"), "true") || strings.EqualFold(q.Get("path_style"), "true") || endpoint != ""
	accessKey := firstNonEmptyStr(os.Getenv("GFORGE_S3_ACCESS_KEY_ID"), os.Getenv("AWS_ACCESS_KEY_ID"))
	secretKey := firstNonEmptyStr(os.Getenv("GFORGE_S3_SECRET_ACCESS_KEY"), os.Getenv("AWS_SECRET_ACCESS_KEY"))
	sessionTok := firstNonEmptyStr(os.Getenv("GFORGE_S3_SESSION_TOKEN"), os.Getenv("AWS_SESSION_TOKEN"))

	return S3Config{
		URI:             strings.TrimSpace(rawURI),
		Bucket:          bucket,
		Prefix:          strings.Trim(u.Path, "/"),
		Region:          region,
		Endpoint:        strings.TrimRight(endpoint, "/"),
		AccessKeyID:     accessKey,
		SecretAccessKey: secretKey,
		SessionToken:    sessionTok,
		PathStyle:       pathStyle,
		HTTPClient:      client,
	}, nil
}

// NewS3Store constructs an S3Store from an explicit S3Config.
func NewS3Store(cfg S3Config) (*S3Store, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, domain.InvalidInputError("s3 bucket is required", nil)
	}
	if strings.TrimSpace(cfg.Region) == "" {
		cfg.Region = s3DefaultRegion
	}
	if strings.TrimSpace(cfg.URI) == "" {
		cfg.URI = "s3://" + cfg.Bucket
		if cfg.Prefix != "" {
			cfg.URI += "/" + strings.Trim(cfg.Prefix, "/")
		}
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	nowFn := cfg.NowFunc
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &S3Store{cfg: cfg, client: client, nowFn: nowFn}, nil
}

// URI returns the logical s3:// store URI.
func (s *S3Store) URI() string { return s.cfg.URI }

// Put uploads a content-addressed blob object via SigV4-signed HTTP PUT.
func (s *S3Store) Put(ctx context.Context, data []byte, filename, mimeType string) (BlobMeta, error) {
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	mt := DetectMIME(filename, mimeType, data)

	req, err := s.newSignedRequest(ctx, http.MethodPut, s.objectKey(shaHex), data, shaHex, mt)
	if err != nil {
		return BlobMeta{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return BlobMeta{}, fmt.Errorf("s3 PUT %s: %w", shaHex, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return BlobMeta{}, fmt.Errorf("s3 PUT %s failed (%d): %s", shaHex, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return BlobMeta{
		SHA256:    shaHex,
		ByteSize:  int64(len(data)),
		MIMEType:  mt,
		Filename:  path.Base(strings.ReplaceAll(filename, "\\", "/")),
		Mode:      "copy",
		StoreURI:  s.cfg.URI,
		CreatedAt: s.nowFn().UTC(),
	}, nil
}

// PutRef is unsupported on S3 object stores.
func (s *S3Store) PutRef(_ context.Context, _, _, _ string) (BlobMeta, error) {
	return BlobMeta{}, domain.InvalidInputError("ref mode is unsupported on s3:// blob stores", nil)
}

// Stat checks object presence and metadata via SigV4-signed HEAD.
func (s *S3Store) Stat(ctx context.Context, shaHex string) (BlobMeta, bool, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return BlobMeta{}, false, nil
	}
	req, err := s.newSignedRequest(ctx, http.MethodHead, s.objectKey(clean), nil, emptySHA256Hex, "")
	if err != nil {
		return BlobMeta{}, false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return BlobMeta{}, false, fmt.Errorf("s3 HEAD %s: %w", clean, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return BlobMeta{}, false, nil
	}
	if resp.StatusCode >= 400 {
		return BlobMeta{}, false, fmt.Errorf("s3 HEAD %s failed (%d)", clean, resp.StatusCode)
	}
	return BlobMeta{
		SHA256:   clean,
		ByteSize: resp.ContentLength,
		MIMEType: resp.Header.Get("Content-Type"),
		Mode:     "copy",
		StoreURI: s.cfg.URI,
	}, true, nil
}

// Open downloads a blob via SigV4-signed GET into a seekable reader, capped at maxHTTPBlobBytes.
func (s *S3Store) Open(ctx context.Context, shaHex string) (io.ReadSeekCloser, BlobMeta, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found", nil)
	}
	req, err := s.newSignedRequest(ctx, http.MethodGet, s.objectKey(clean), nil, emptySHA256Hex, "")
	if err != nil {
		return nil, BlobMeta{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, BlobMeta{}, fmt.Errorf("s3 GET %s: %w", clean, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found: "+clean, nil)
	}
	if resp.StatusCode >= 400 {
		return nil, BlobMeta{}, fmt.Errorf("s3 GET %s failed (%d)", clean, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBlobBytes+1))
	if err != nil {
		return nil, BlobMeta{}, err
	}
	if int64(len(data)) > maxHTTPBlobBytes {
		return nil, BlobMeta{}, domain.InvalidInputError(fmt.Sprintf("s3 blob %s exceeds %d byte limit", clean, maxHTTPBlobBytes), nil)
	}
	mt := resp.Header.Get("Content-Type")
	if mt == "" {
		mt = http.DetectContentType(data)
	}
	return &bytesReadSeekCloser{Reader: bytes.NewReader(data)}, BlobMeta{
		SHA256:   clean,
		ByteSize: int64(len(data)),
		MIMEType: mt,
		Mode:     "copy",
		StoreURI: s.cfg.URI,
	}, nil
}

func (s *S3Store) objectKey(shaHex string) string {
	rel := path.Join(shaHex[:2], shaHex)
	if s.cfg.Prefix != "" {
		return path.Join(s.cfg.Prefix, rel)
	}
	return rel
}

func (s *S3Store) objectURL(key string) (string, error) {
	cleanKey := strings.TrimLeft(key, "/")
	if s.cfg.Endpoint != "" {
		if s.cfg.PathStyle {
			return fmt.Sprintf("%s/%s/%s", s.cfg.Endpoint, s.cfg.Bucket, cleanKey), nil
		}
		eu, err := url.Parse(s.cfg.Endpoint)
		if err != nil {
			return "", err
		}
		eu.Host = s.cfg.Bucket + "." + eu.Host
		eu.Path = "/" + cleanKey
		return eu.String(), nil
	}
	if s.cfg.PathStyle {
		return fmt.Sprintf("https://s3.%s.amazonaws.com/%s/%s", s.cfg.Region, s.cfg.Bucket, cleanKey), nil
	}
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.cfg.Bucket, s.cfg.Region, cleanKey), nil
}

func (s *S3Store) newSignedRequest(ctx context.Context, method, key string, body []byte, payloadSHA256, contentType string) (*http.Request, error) {
	targetURL, err := s.objectURL(key)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, reader)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	now := s.nowFn().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadSHA256)
	if s.cfg.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", s.cfg.SessionToken)
	}

	if s.cfg.AccessKeyID != "" && s.cfg.SecretAccessKey != "" {
		signAWSV4(req, s.cfg.AccessKeyID, s.cfg.SecretAccessKey, s.cfg.Region, s3ServiceName, amzDate, dateStamp, payloadSHA256)
	}
	return req, nil
}

func signAWSV4(req *http.Request, accessKey, secretKey, region, service, amzDate, dateStamp, payloadSHA256 string) {
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	canonicalHeadersMap := map[string]string{
		"host":                 strings.TrimSpace(host),
		"x-amz-content-sha256": payloadSHA256,
		"x-amz-date":           amzDate,
	}
	if tok := req.Header.Get("X-Amz-Security-Token"); tok != "" {
		canonicalHeadersMap["x-amz-security-token"] = strings.TrimSpace(tok)
	}

	headerKeys := make([]string, 0, len(canonicalHeadersMap))
	for k := range canonicalHeadersMap {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var canonHeaders strings.Builder
	for _, k := range headerKeys {
		canonHeaders.WriteString(k)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(canonicalHeadersMap[k])
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonURI := awsEscapePath(req.URL.Path)
	canonQuery := canonicalQueryString(req.URL.Query())
	canonicalReq := strings.Join([]string{
		req.Method,
		canonURI,
		canonQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadSHA256,
	}, "\n")

	canonHash := sha256.Sum256([]byte(canonicalReq))
	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(canonHash[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func awsEscapePath(p string) string {
	if p == "" {
		return "/"
	}
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		segs[i] = awsPercentEncode(seg)
	}
	out := strings.Join(segs, "/")
	if !strings.HasPrefix(out, "/") {
		return "/" + out
	}
	return out
}

func awsPercentEncode(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			sb.WriteByte(c)
		} else {
			_, _ = fmt.Fprintf(&sb, "%%%02X", c)
		}
	}
	return sb.String()
}

func canonicalQueryString(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, awsPercentEncode(k)+"="+awsPercentEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
