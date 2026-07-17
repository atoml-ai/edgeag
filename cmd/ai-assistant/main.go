package main

import (
	"log"
	"os"

	"edgeag/internal/handler"
	"edgeag/internal/workspace"

	"github.com/gin-gonic/gin"
)

// AI Assistant 是一个独立应用，验证 ProxyClaw 的标准 OpenAI 兼容代理服务。
//
// 它不依赖 ProxyClaw 的任何内部代码，仅通过 HTTP 调用 ProxyClaw 的
// /v1/chat/completions 接口获取 LLM 能力，并在本地执行工具调用
// （bash/read_file/write_file 等），构成完整的 Agent Loop。
//
// 配置（环境变量）：
//   - PROXYCLAW_URL：ProxyClaw 服务地址，默认 http://127.0.0.1:20060
//   - AI_ASSISTANT_PORT：本服务监听端口，默认 20070
//   - AI_ASSISTANT_MODE：gin 模式，默认 release
func main() {
	baseURL := os.Getenv("PROXYCLAW_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:20060"
	}
	port := os.Getenv("AI_ASSISTANT_PORT")
	if port == "" {
		port = "20070"
	}
	mode := os.Getenv("AI_ASSISTANT_MODE")
	if mode == "" {
		mode = "release"
	}

	r := setupRouter(baseURL, mode)

	handler.GetLogger().Printf("[AI Assistant] starting on :%s, ProxyClaw URL: %s", port, baseURL)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func setupRouter(baseURL, mode string) *gin.Engine {
	gin.SetMode(mode)
	r := gin.Default()

	// CORS 中间件：允许前端从 ProxyClaw 主服务（20060）或其他来源跨域访问本服务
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
	h.SetBaseURL(baseURL)
	// 独立应用默认启用交互式确认（写工具需用户在前端确认）
	h.SetAllowWriteTools(true)

	workspaceStore := workspace.NewStore("./workspaces.json")
	if err := workspaceStore.Load(); err != nil {
		handler.GetLogger().Printf("[AI Assistant] failed to load workspaces from file: %v", err)
	}
	workspaceHandler := handler.NewWorkspaceHandler(workspaceStore)

	// 健康检查
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "proxyclaw_url": baseURL})
	})

	// AI 助手会话管理 API
	api := r.Group("/api/v1/pc-agent")
	{
		api.GET("/sessions", h.ListSessions)
		api.POST("/sessions", h.CreateSession)
		api.DELETE("/sessions/:id", h.DeleteSession)
		api.POST("/prompt", h.Prompt)
		api.GET("/events/:id", h.Events)
		api.POST("/sessions/:id/confirm", h.ConfirmTool)

		api.GET("/workspaces", workspaceHandler.ListWorkspaces)
		api.GET("/workspaces/:id", workspaceHandler.GetWorkspace)
		api.POST("/workspaces", workspaceHandler.CreateWorkspace)
		api.PUT("/workspaces/:id", workspaceHandler.UpdateWorkspace)
		api.DELETE("/workspaces/:id", workspaceHandler.DeleteWorkspace)
		api.GET("/workspaces/:id/files", workspaceHandler.GetWorkspaceFiles)
	}

	// 静态前端页面（可选）
	// r.Static("/ui", "./web")

	return r
}
