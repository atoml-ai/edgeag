package main

import (
	"log"
	"os"
	"strings"

	"github.com/atoml-ai/edgeag/internal/config"
	"github.com/atoml-ai/edgeag/internal/handler"
	"github.com/atoml-ai/edgeag/internal/workspace"

	"github.com/gin-gonic/gin"
)

// AI Assistant 是 edgeag 的 HTTP 服务入口：centag 的瘦 Agent 客户端。
//
// 通过 OpenAI 协议调用 centag /v1/chat/completions，本地执行工具与 Agent Loop。
// 策略（proxy_mode / pipeline）由 centag 集中管理，本服务透传策略头。
//
// 配置优先级：环境变量 > YAML(~/.edgeag/config.yaml) > 默认值
//
// 常用环境变量：
//   - CENTAG_URL：centag 地址（兼容 PROXYCLAW_URL）
//   - CENTAG_PROXY_MODE / CENTAG_PIPELINE_ID：默认策略
//   - EDGEAG_PORT / AI_ASSISTANT_PORT：监听端口，默认 20070
//   - EDGEAG_MODE / AI_ASSISTANT_MODE：gin 模式
//   - EDGEAG_AGENT_TIMEOUT / EDGEAG_TOOL_TIMEOUT：超时（秒）
//   - STATIC_PATH：前端静态目录
func main() {
	cfgPath := config.DefaultConfigPath()
	cfgManager := config.NewManager(cfgPath)
	if err := cfgManager.Load(); err != nil {
		log.Fatalf("load config: %v", err)
	}
	cfg := cfgManager.Get()

	port := firstEnv("EDGEAG_PORT", "AI_ASSISTANT_PORT")
	if port == "" {
		port = "20070"
	}
	mode := firstEnv("EDGEAG_MODE", "AI_ASSISTANT_MODE")
	if mode == "" {
		mode = "release"
	}

	r := setupRouter(cfg, cfgManager, mode)

	handler.GetLogger().Printf("[edgeag] config_path=%s (env > yaml > defaults)", cfgPath)
	handler.GetLogger().Printf("[edgeag] starting on :%s centag=%s proxy_mode=%s model=%s llm_timeout=%s agent_timeout=%s tool_timeout=%s",
		port, cfg.Centag.URL, cfg.Centag.ProxyMode, cfg.Agent.DefaultModel,
		cfg.Centag.Timeout, cfg.Agent.Timeout, cfg.Tools.Timeout)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func detectStaticDir() string {
	if v := os.Getenv("STATIC_PATH"); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v
		}
	}
	for _, candidate := range []string{"./web/static", "./static", "./bin/static"} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func setupRouter(cfg *config.Config, cfgManager *config.Manager, mode string) *gin.Engine {
	gin.SetMode(mode)
	r := gin.Default()

	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	h := handler.NewPCAgentHandler()
	h.SetConfig(cfg)
	h.SetAllowWriteTools(true)

	configHandler := handler.NewConfigHandler(cfgManager)

	workspaceStore := workspace.NewStore("./workspaces.json")
	if err := workspaceStore.Load(); err != nil {
		handler.GetLogger().Printf("[edgeag] failed to load workspaces from file: %v", err)
	}
	workspaceHandler := handler.NewWorkspaceHandler(workspaceStore)

	r.GET("/healthz", h.Healthz)

	api := r.Group("/api/v1/pc-agent")
	{
		api.GET("/sessions", h.ListSessions)
		api.POST("/sessions", h.CreateSession)
		api.DELETE("/sessions/:id", h.DeleteSession)
		api.POST("/prompt", h.Prompt)
		api.GET("/events/:id", h.Events)
		api.POST("/sessions/:id/confirm", h.ConfirmTool)

		api.GET("/config", configHandler.GetConfig)
		api.PUT("/config", configHandler.UpdateConfig)
		api.POST("/config/reset", configHandler.ResetConfig)

		api.GET("/workspaces", workspaceHandler.ListWorkspaces)
		api.GET("/workspaces/:id", workspaceHandler.GetWorkspace)
		api.POST("/workspaces", workspaceHandler.CreateWorkspace)
		api.PUT("/workspaces/:id", workspaceHandler.UpdateWorkspace)
		api.DELETE("/workspaces/:id", workspaceHandler.DeleteWorkspace)
		api.GET("/workspaces/:id/files", workspaceHandler.GetWorkspaceFiles)
	}

	if staticDir := detectStaticDir(); staticDir != "" {
		r.Static("/static", staticDir)

		r.GET("/", func(c *gin.Context) {
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.File(staticDir + "/index.html")
		})

		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/healthz") {
				c.Next()
				return
			}
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.File(staticDir + "/index.html")
		})

		handler.GetLogger().Printf("[edgeag] serving static files from: %s", staticDir)
	}

	return r
}
