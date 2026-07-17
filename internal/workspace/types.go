package workspace

import (
	"time"
)

// WorkspaceConfig 工作目录配置
type WorkspaceConfig struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Description string    `json:"description,omitempty"`
	GitRepo     string    `json:"git_repo,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GitInfo Git 信息
type GitInfo struct {
	Branch      string `json:"branch"`
	IsDirty     bool   `json:"is_dirty"`
	RemoteURL   string `json:"remote_url,omitempty"`
	HeadCommit  string `json:"head_commit,omitempty"`
}
