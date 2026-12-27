// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"context"
	"io"
	"net/http"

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
	App    *app.App
	Broker *realtime.Broker
	MCP    MCPMessageHandler
}

const maxMCPBodyBytes = 4 << 20

// New builds the Gin engine serving OpenAPI /api/v1/*, loopback /api/v1/daemon/notify,
// Streamable HTTP /mcp, and the embedded React SPA.
func New(opts Options) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.ContextWithFallback = true
	r.Use(gin.Recovery(), LocalSecurityMiddleware())

	strict := handler.New(opts.App, opts.Broker)
	generated.RegisterHandlers(r, generated.NewStrictHandler(strict, nil))

	// Internal loopback IPC endpoint used by CLI invocations to wake Studio SSE clients.
	r.POST("/api/v1/daemon/notify", func(c *gin.Context) {
		var body struct {
			Topics []string `json:"topics"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": "invalid notify payload"})
			return
		}
		if opts.Broker != nil && len(body.Topics) > 0 {
			topics := make([]realtime.Topic, 0, len(body.Topics))
			for _, t := range body.Topics {
				topics = append(topics, realtime.Topic(t))
			}
			opts.Broker.Publish(topics...)
		}
		c.JSON(http.StatusOK, gin.H{"notified": true})
	})

	if opts.MCP != nil {
		r.POST("/mcp", func(c *gin.Context) {
			raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxMCPBodyBytes))
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": err.Error()})
				return
			}
			respJSON, isNotif, _, negotiated, _ := opts.MCP.HandleMessage(c.Request.Context(), raw)
			if negotiated != "" {
				c.Header("MCP-Protocol-Version", negotiated)
			}
			if isNotif || len(respJSON) == 0 {
				c.Status(http.StatusAccepted)
				return
			}
			c.Data(http.StatusOK, "application/json; charset=utf-8", respJSON)
		})
	}

	spa := webui.NewHandler()
	r.NoRoute(func(c *gin.Context) {
		spa.ServeHTTP(c.Writer, c.Request)
	})
	return r
}
