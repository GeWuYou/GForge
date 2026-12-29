// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package router builds the Gin HTTP engine with configurable loopback or bearer security guards,
// OpenAPI strict handlers, SSE streaming, binary blob streaming, Streamable HTTP MCP, and SPA fallback.
package router

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/daemon"
)

// SecurityPolicyMode controls whether the router enforces strict loopback-only access
// or allows remote/LAN access guarded by Bearer token + allowed Origin list.
type SecurityPolicyMode string

const (
	// SecurityModeLoopback is the default zero-login local-first daemon policy.
	SecurityModeLoopback SecurityPolicyMode = "loopback"
	// SecurityModeBearer allows remote/LAN access when Authorization: Bearer matches BearerToken.
	SecurityModeBearer SecurityPolicyMode = "bearer"
)

// SecurityPolicy configures HTTP request host/origin/auth enforcement.
type SecurityPolicy struct {
	Mode           SecurityPolicyMode
	BearerToken    string
	AllowedOrigins []string
}

// DefaultSecurityPolicy returns strict loopback-only protection.
func DefaultSecurityPolicy() SecurityPolicy {
	return SecurityPolicy{Mode: SecurityModeLoopback}
}

// LocalSecurityMiddleware guards a loopback Studio daemon against DNS rebinding and
// cross-origin mutation requests without requiring logins.
func LocalSecurityMiddleware() gin.HandlerFunc {
	return SecurityMiddleware(DefaultSecurityPolicy())
}

// SecurityMiddleware enforces either strict loopback protection (default) or Bearer-token remote auth.
func SecurityMiddleware(policy SecurityPolicy) gin.HandlerFunc {
	if policy.Mode == "" {
		policy.Mode = SecurityModeLoopback
	}
	return func(c *gin.Context) {
		if policy.Mode == SecurityModeBearer {
			handleBearerSecurity(c, policy)
			return
		}

		if !isAllowedLocalHost(c.Request.Host) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "forbidden_host",
				"message": "non-loopback Host header rejected by local security policy",
			})
			return
		}
		if c.Request.Method == http.MethodGet && isSensitiveReadPath(c.Request.URL.Path) && !isAllowedSensitiveReadFetchSite(c.Request) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "forbidden_origin",
				"message": "cross-site read of sensitive endpoint rejected by local security policy",
			})
			return
		}
		if isMutatingMethod(c.Request.Method) && !isAllowedMutationOrigin(c.Request) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "forbidden_origin",
				"message": "cross-origin mutation request rejected by local security policy",
			})
			return
		}
		c.Next()
	}
}

func handleBearerSecurity(c *gin.Context, policy SecurityPolicy) {
	origin := strings.TrimSpace(c.Request.Header.Get("Origin"))
	originAllowed := isAllowedRemoteOrigin(c.Request, policy.AllowedOrigins)
	if c.Request.Method == http.MethodOptions && origin != "" {
		handleBearerPreflight(c, origin, originAllowed)
		return
	}
	if origin != "" && originAllowed {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Vary", "Origin")
	}
	if !authorizeBearerRequest(c.Request, policy) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    "unauthorized",
			"message": "valid Authorization: Bearer token required by remote security policy",
		})
		return
	}
	if isMutatingMethod(c.Request.Method) && !originAllowed {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code":    "forbidden_origin",
			"message": "cross-origin mutation request rejected by security policy",
		})
		return
	}
	c.Next()
}

func handleBearerPreflight(c *gin.Context, origin string, allowed bool) {
	if !allowed {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code":    "forbidden_origin",
			"message": "cross-origin preflight request rejected by security policy",
		})
		return
	}
	c.Header("Access-Control-Allow-Origin", origin)
	c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, If-Match, If-None-Match, X-GForge-Client")
	c.Header("Vary", "Origin")
	c.AbortWithStatus(http.StatusNoContent)
}

func authorizeBearerRequest(r *http.Request, policy SecurityPolicy) bool {
	expected := strings.TrimSpace(policy.BearerToken)
	if expected == "" {
		return false
	}
	// Allow health probe without token for process supervision once Bearer mode is validly configured.
	if r.Method == http.MethodGet && r.URL.Path == "/api/v1/health" {
		return true
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authz, "Bearer ") {
		return false
	}
	provided := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func isAllowedRemoteOrigin(r *http.Request, allowed []string) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), origin) || strings.TrimSpace(a) == "*" {
			return true
		}
	}
	return false
}

func isAllowedLocalHost(hostHeader string) bool {
	h := strings.TrimSpace(hostHeader)
	if h == "" {
		return false
	}
	host := h
	if parsedHost, _, err := net.SplitHostPort(h); err == nil {
		host = parsedHost
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isSensitiveReadPath(reqPath string) bool {
	return reqPath == "/api/v1/doctor" ||
		reqPath == "/api/v1/plugins" ||
		strings.Contains(reqPath, "/blobs/")
}

func isAllowedSensitiveReadFetchSite(r *http.Request) bool {
	secFetch := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	return secFetch == "" || secFetch == "same-origin" || secFetch == "none"
}

func isAllowedMutationOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !isAllowedLocalHost(u.Host) {
			return false
		}
		return strings.EqualFold(u.Host, strings.TrimSpace(r.Host))
	}
	secFetch := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	if secFetch != "" && secFetch != "same-origin" && secFetch != "none" {
		return false
	}
	// Allow explicit non-browser local clients (CLI/MCP/curl) and same-origin requests.
	if strings.TrimSpace(r.Header.Get(daemon.HeaderClient)) != "" {
		return true
	}
	return secFetch == "" || secFetch == "same-origin" || secFetch == "none"
}
