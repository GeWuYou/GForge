// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"context"
	"fmt"
	"io"
	"log/slog"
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
	App      *app.App
	Broker   *realtime.Broker
	MCP      MCPMessageHandler
	Security *SecurityPolicy
}

const maxMCPBodyBytes = 4 << 20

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
	r.Use(jsonRecoveryMiddleware(), SecurityMiddleware(policy))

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

	// Internal loopback IPC endpoint used by CLI invocations to wake Studio SSE clients.
	r.POST("/api/v1/daemon/notify", makeDaemonNotifyHandler(opts))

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

func makeDaemonNotifyHandler(opts Options) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Topics []string `json:"topics"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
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
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxMCPBodyBytes))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": err.Error()})
			return
		}
		respJSON, isNotif, _, negotiated, _ := mcp.HandleMessage(c.Request.Context(), raw)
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
