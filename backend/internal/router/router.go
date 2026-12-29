// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/handler"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/webui"
)

// MCPMessageHandler handles a single JSON-RPC 2.0 MCP message over Streamable HTTP.
type MCPMessageHandler interface {
	HandleMessage(ctx context.Context, raw []byte) (respJSON []byte, isNotification bool, method string, negotiatedVersion string, parseErr bool)
}

// Options configures the GForge Studio Gin router.
type Options struct {
	App             *app.App
	Broker          *realtime.Broker
	MCP             MCPMessageHandler
	Security        *SecurityPolicy
	RequestShutdown func()
}

const (
	maxAPIBodyBytes    = 32 << 20
	maxPackUploadBytes = 64 << 20
	maxMCPBodyBytes    = 4 << 20
)

// New builds the Gin engine serving OpenAPI /api/v1/*, binary blob streaming,
// loopback /api/v1/daemon/notify, Streamable HTTP /mcp, and the embedded React SPA.
func New(opts Options) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.ContextWithFallback = true
	policy := DefaultSecurityPolicy()
	if opts.Security != nil {
		policy = *opts.Security
	}
	r.Use(jsonRecoveryMiddleware(), SecurityMiddleware(policy), bodyLimitMiddleware())

	if opts.App != nil {
		strict := handler.New(opts.App, opts.Broker)
		strictHandler := generated.NewStrictHandlerWithOptions(strict, nil, generated.StrictGinServerOptions{
			RequestErrorHandlerFunc: func(c *gin.Context, err error) {
				handler.WriteRequestBindError(c, err, http.StatusBadRequest)
			},
			HandlerErrorFunc: func(c *gin.Context, err error) {
				handler.WriteAPIError(c, err)
			},
			ResponseErrorHandlerFunc: func(c *gin.Context, err error) {
				handler.WriteAPIError(c, err)
			},
		})
		generated.RegisterHandlersWithOptions(r, strictHandler, generated.GinServerOptions{
			ErrorHandler: func(c *gin.Context, err error, statusCode int) {
				handler.WriteRequestBindError(c, err, statusCode)
			},
		})

		// Binary media streaming endpoints with ETag & HTTP Range support (zero inline base64).
		r.GET("/api/v1/workspaces/:slug/blobs/head/*relPath", handler.MakeGitHeadBlobHandler(opts.App))
		r.GET("/api/v1/workspaces/:slug/blobs/:ref", handler.MakeBlobHandler(opts.App))
	}

	// Internal loopback IPC endpoints used by CLI invocations to wake Studio SSE clients or stop the daemon gracefully.
	r.POST("/api/v1/daemon/notify", makeDaemonNotifyHandler(opts))
	if opts.RequestShutdown != nil {
		r.POST("/api/v1/daemon/shutdown", makeDaemonShutdownHandler(opts.RequestShutdown))
	}

	if opts.MCP != nil {
		r.POST("/mcp", makeMCPHandler(opts.MCP))
	}

	spa := webui.NewHandler()
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{
				"code":    "not_found",
				"message": "endpoint not found",
			})
			return
		}
		spa.ServeHTTP(c.Writer, c.Request)
	})
	return r
}

func jsonRecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		method, reqPath := "", ""
		if c.Request != nil {
			method = c.Request.Method
			if c.Request.URL != nil {
				reqPath = c.Request.URL.Path
			}
		}
		slog.Error("panic recovered", "method", method, "path", reqPath, "panic", fmt.Sprint(recovered))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"code":    "internal_error",
			"message": "internal server error",
		})
	})
}

func bodyLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		var limit int64
		reqPath := c.Request.URL.Path
		switch {
		case reqPath == "/mcp":
			limit = maxMCPBodyBytes
		case strings.HasSuffix(reqPath, "/packs/import/upload") || strings.HasSuffix(reqPath, "/packs/merge/upload"):
			limit = maxPackUploadBytes
		case strings.HasPrefix(reqPath, "/api/v1/"):
			limit = maxAPIBodyBytes
		}
		if limit > 0 && c.Request.Body != nil {
			if c.Request.ContentLength > limit {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
					"code":    "payload_too_large",
					"message": fmt.Sprintf("request body exceeds %d byte limit", limit),
				})
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

func makeDaemonShutdownHandler(requestShutdown func()) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isLoopbackRemoteAddr(c.Request.RemoteAddr) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "forbidden_origin",
				"message": "daemon shutdown is restricted to loopback clients",
			})
			return
		}
		requestShutdown()
		c.JSON(http.StatusOK, gin.H{"stopping": true})
	}
}

func isLoopbackRemoteAddr(remoteAddr string) bool {
	trimmed := strings.TrimSpace(remoteAddr)
	if trimmed == "" {
		// Direct in-process httptest/Gin calls without RemoteAddr default to loopback.
		return true
	}
	host := trimmed
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func makeDaemonNotifyHandler(opts Options) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Topics []string `json:"topics"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{
					"code":    "payload_too_large",
					"message": "request body exceeds maximum allowed size",
				})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": "invalid notify payload"})
			return
		}
		if len(body.Topics) > 0 {
			topics := make([]realtime.Topic, 0, len(body.Topics))
			syncWorkspaces := false
			for _, t := range body.Topics {
				topic := realtime.Topic(t)
				if topic == realtime.TopicWorkspace {
					syncWorkspaces = true
				}
				topics = append(topics, topic)
			}
			if syncWorkspaces && opts.App != nil {
				opts.App.SyncWorkspaceWatchers(c.Request.Context())
			}
			if opts.Broker != nil {
				opts.Broker.Publish(topics...)
			}
		}
		c.JSON(http.StatusOK, gin.H{"notified": true})
	}
}

func makeMCPHandler(mcp MCPMessageHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		mediaType, _, mediaErr := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if mediaErr != nil || !strings.EqualFold(mediaType, "application/json") {
			c.JSON(http.StatusUnsupportedMediaType, gin.H{
				"code":    "unsupported_media_type",
				"message": "Content-Type must be application/json",
			})
			return
		}
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{
					"code":    "payload_too_large",
					"message": fmt.Sprintf("MCP request body exceeds %d byte limit", maxMCPBodyBytes),
				})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": err.Error()})
			return
		}
		ctx := app.WithStrictSlugLookup(c.Request.Context())
		respJSON, isNotif, _, negotiated, _ := mcp.HandleMessage(ctx, raw)
		if negotiated != "" {
			c.Header("MCP-Protocol-Version", negotiated)
		}
		if isNotif || len(respJSON) == 0 {
			c.Status(http.StatusAccepted)
			return
		}
		c.Data(http.StatusOK, "application/json; charset=utf-8", respJSON)
	}
}
