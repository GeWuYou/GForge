// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package router builds the Gin HTTP engine with local loopback security guards,
// OpenAPI strict handlers, SSE streaming, Streamable HTTP MCP, and embedded SPA fallback.
package router

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/daemon"
)

// LocalSecurityMiddleware guards a loopback Studio daemon against DNS rebinding and
// cross-origin mutation requests from arbitrary browser tabs without requiring logins.
func LocalSecurityMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isAllowedLocalHost(c.Request.Host) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "forbidden_host",
				"message": "non-loopback Host header rejected by local security policy",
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

func isAllowedMutationOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !isAllowedLocalHost(u.Host) {
			return false
		}
		return true
	}
	secFetch := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	if secFetch != "" && secFetch != "same-origin" && secFetch != "same-site" && secFetch != "none" {
		return false
	}
	// Allow explicit non-browser local clients (CLI/MCP/curl) and same-origin requests.
	if strings.TrimSpace(r.Header.Get(daemon.HeaderClient)) != "" {
		return true
	}
	return secFetch == "" || secFetch == "same-origin" || secFetch == "none"
}
