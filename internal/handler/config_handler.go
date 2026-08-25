package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/atoml-ai/edgeag/internal/config"
)

// ConfigHandler 配置 HTTP 处理器
type ConfigHandler struct {
	manager *config.Manager
}

// NewConfigHandler 创建配置处理器
func NewConfigHandler(manager *config.Manager) *ConfigHandler {
	return &ConfigHandler{manager: manager}
}

// GetConfig 获取配置
// GET /api/v1/pc-agent/config
func (h *ConfigHandler) GetConfig(c *gin.Context) {
	config := h.manager.Get()
	if config == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "config not loaded"})
		return
	}
	c.JSON(http.StatusOK, config)
}

// UpdateConfig 更新配置
// PUT /api/v1/pc-agent/config
func (h *ConfigHandler) UpdateConfig(c *gin.Context) {
	var config config.Config
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.manager.Update(&config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, h.manager.Get())
}

// ResetConfig 重置配置
// POST /api/v1/pc-agent/config/reset
func (h *ConfigHandler) ResetConfig(c *gin.Context) {
	defaultConfig := config.DefaultConfig()
	if err := h.manager.Update(defaultConfig); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, h.manager.Get())
}

// GetProxyClawConfig 获取 ProxyClaw 配置
// GET /api/v1/pc-agent/config/proxyclaw
func (h *ConfigHandler) GetProxyClawConfig(c *gin.Context) {
	proxyclaw := h.manager.GetProxyClaw()
	if proxyclaw == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxyclaw config not found"})
		return
	}
	c.JSON(http.StatusOK, proxyclaw)
}

// UpdateProxyClawConfig 更新 ProxyClaw 配置
// PUT /api/v1/pc-agent/config/proxyclaw
func (h *ConfigHandler) UpdateProxyClawConfig(c *gin.Context) {
	var proxyclaw config.ProxyClawConfig
	if err := c.ShouldBindJSON(&proxyclaw); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	config := h.manager.Get()
	if config == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "config not loaded"})
		return
	}

	config.Centag = proxyclaw
	if err := h.manager.Update(config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, h.manager.GetCentag())
}
