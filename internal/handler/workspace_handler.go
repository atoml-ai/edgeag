package handler

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"github.com/atoml-ai/edgeag/internal/workspace"
)

// WorkspaceHandler 工作目录 HTTP 处理器
type WorkspaceHandler struct {
	store *workspace.Store
}

// NewWorkspaceHandler 创建工作目录处理器
func NewWorkspaceHandler(store *workspace.Store) *WorkspaceHandler {
	return &WorkspaceHandler{store: store}
}

// CreateWorkspaceRequest 创建工作目录请求
type CreateWorkspaceRequest struct {
	Name        string `json:"name" binding:"required"`
	Path        string `json:"path" binding:"required"`
	Description string `json:"description,omitempty"`
	GitRepo     string `json:"git_repo,omitempty"`
}

// UpdateWorkspaceRequest 更新工作目录请求
type UpdateWorkspaceRequest struct {
	Name        string `json:"name,omitempty"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description,omitempty"`
	GitRepo     string `json:"git_repo,omitempty"`
}

// ListWorkspaces 列出所有工作目录
// GET /api/v1/pc-agent/workspaces
func (h *WorkspaceHandler) ListWorkspaces(c *gin.Context) {
	workspaces := h.store.List()
	c.JSON(http.StatusOK, gin.H{"workspaces": workspaces})
}

// GetWorkspace 获取工作目录
// GET /api/v1/pc-agent/workspaces/:id
func (h *WorkspaceHandler) GetWorkspace(c *gin.Context) {
	id := c.Param("id")
	workspace, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, workspace)
}

// CreateWorkspace 添加工作目录
// POST /api/v1/pc-agent/workspaces
func (h *WorkspaceHandler) CreateWorkspace(c *gin.Context) {
	var req CreateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 检查路径是否存在
	if _, err := filepath.Abs(req.Path); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}

	config := &workspace.WorkspaceConfig{
		ID:          filepath.Base(req.Path),
		Name:        req.Name,
		Path:        req.Path,
		Description: req.Description,
		GitRepo:     req.GitRepo,
	}

	if err := h.store.Create(config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, config)
}

// UpdateWorkspace 更新工作目录
// PUT /api/v1/pc-agent/workspaces/:id
func (h *WorkspaceHandler) UpdateWorkspace(c *gin.Context) {
	id := c.Param("id")

	existing, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	var req UpdateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Path != "" {
		existing.Path = req.Path
	}
	if req.Description != "" {
		existing.Description = req.Description
	}
	if req.GitRepo != "" {
		existing.GitRepo = req.GitRepo
	}

	if err := h.store.Update(existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, existing)
}

// DeleteWorkspace 删除工作目录
// DELETE /api/v1/pc-agent/workspaces/:id
func (h *WorkspaceHandler) DeleteWorkspace(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.Delete(id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "workspace deleted"})
}

// GetWorkspaceFiles 获取工作目录文件列表
// GET /api/v1/pc-agent/workspaces/:id/files
func (h *WorkspaceHandler) GetWorkspaceFiles(c *gin.Context) {
	id := c.Param("id")

	config, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	scanner := workspace.NewScanner()
	files, err := scanner.Scan(config.Path)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"files": files})
}
