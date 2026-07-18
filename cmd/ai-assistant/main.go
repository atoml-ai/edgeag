package main

import (
	"log"
	"os"
	"strings"

	"edgeag/internal/handler"
	"edgeag/internal/workspace"

	"github.com/gin-gonic/gin"
)

// AI Assistant 是 edgeag 的 HTTP 服务入口，提供 Web 前端和 Agent API。
//
// 它通过 OpenAI 协议（HTTP/SSE）调用 centag 的 /v1/chat/completions 接口
// 获取 LLM 能力，并在本地执行工具调用（bash/read_file/write_file 等），
// 构成完整的 Agent Loop。
//
// 配置（环境变量）：
//   - CENTAG_URL：centag 服务地址，默认 http://127.0.0.1:20060
//   - AI_ASSISTANT_PORT：本服务监听端口，默认 20070
//   - AI_ASSISTANT_MODE：gin 模式，默认 release
//   - STATIC_PATH：前端静态文件目录，默认 ./web/static
func main() {
	baseURL := os.Getenv("CENTAG_URL")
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

	handler.GetLogger().Printf("[edgeag] starting on :%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

// detectStaticDir 检测前端静态文件目录。
// 优先级：STATIC_PATH 环境变量 > ./web/static > ./static > ./bin/static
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

func setupRouter(baseURL, mode string) *gin.Engine {
	gin.SetMode(mode)
	r := gin.Default()

	// CORS 中间件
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
	h.SetAllowWriteTools(true)

	workspaceStore := workspace.NewStore("./workspaces.json")
	if err := workspaceStore.Load(); err != nil {
		handler.GetLogger().Printf("[edgeag] failed to load workspaces from file: %v", err)
	}
	workspaceHandler := handler.NewWorkspaceHandler(workspaceStore)

	// 健康检查
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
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

	// 静态前端页面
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
