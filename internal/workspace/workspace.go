package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 工作目录存储
type Store struct {
	mu         sync.RWMutex
	workspaces map[string]*WorkspaceConfig
	filePath   string
}

// NewStore 创建存储
func NewStore(filePath string) *Store {
	return &Store{
		workspaces: make(map[string]*WorkspaceConfig),
		filePath:   filePath,
	}
}

// Load 从文件加载
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read workspace file: %w", err)
	}

	var workspaces []*WorkspaceConfig
	if err := json.Unmarshal(data, &workspaces); err != nil {
		return fmt.Errorf("unmarshal workspaces: %w", err)
	}

	for _, w := range workspaces {
		s.workspaces[w.ID] = w
	}
	return nil
}

// Save 保存到文件
func (s *Store) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	workspaces := make([]*WorkspaceConfig, 0, len(s.workspaces))
	for _, w := range s.workspaces {
		workspaces = append(workspaces, w)
	}

	data, err := json.MarshalIndent(workspaces, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal workspaces: %w", err)
	}

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create workspace directory: %w", err)
	}

	if err := os.WriteFile(s.filePath, data, 0644); err != nil {
		return fmt.Errorf("write workspace file: %w", err)
	}
	return nil
}

// Create 创建工作目录
func (s *Store) Create(config *WorkspaceConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.workspaces[config.ID]; exists {
		return fmt.Errorf("workspace %s already exists", config.ID)
	}

	config.CreatedAt = time.Now()
	config.UpdatedAt = time.Now()
	s.workspaces[config.ID] = config
	return nil
}

// Get 获取工作目录
func (s *Store) Get(id string) (*WorkspaceConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	config, exists := s.workspaces[id]
	if !exists {
		return nil, fmt.Errorf("workspace %s not found", id)
	}
	return config, nil
}

// Update 更新工作目录
func (s *Store) Update(config *WorkspaceConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.workspaces[config.ID]; !exists {
		return fmt.Errorf("workspace %s not found", config.ID)
	}

	config.UpdatedAt = time.Now()
	s.workspaces[config.ID] = config
	return nil
}

// Delete 删除工作目录
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.workspaces[id]; !exists {
		return fmt.Errorf("workspace %s not found", id)
	}

	delete(s.workspaces, id)
	return nil
}

// List 列出所有工作目录
func (s *Store) List() []*WorkspaceConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	workspaces := make([]*WorkspaceConfig, 0, len(s.workspaces))
	for _, w := range s.workspaces {
		workspaces = append(workspaces, w)
	}
	return workspaces
}
