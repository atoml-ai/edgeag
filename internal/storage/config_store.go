package storage

import (
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// ConfigStore 配置存储
type ConfigStore struct {
	db *sql.DB
	mu sync.RWMutex
}

// NewConfigStore 创建配置存储
func NewConfigStore(db *sql.DB) *ConfigStore {
	return &ConfigStore{db: db}
}

// Set 设置配置
func (s *ConfigStore) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		"INSERT OR REPLACE INTO app_config (key, value, updated_at) VALUES (?, ?, ?)",
		key, value, time.Now(),
	)
	if err != nil {
		return fmt.Errorf("set config: %w", err)
	}
	return nil
}

// Get 获取配置
func (s *ConfigStore) Get(key string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var value string
	err := s.db.QueryRow("SELECT value FROM app_config WHERE key = ?", key).Scan(&value)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("config %s not found", key)
		}
		return "", fmt.Errorf("get config: %w", err)
	}
	return value, nil
}

// GetWithDefault 获取配置（带默认值）
func (s *ConfigStore) GetWithDefault(key, defaultValue string) string {
	value, err := s.Get(key)
	if err != nil {
		return defaultValue
	}
	return value
}

// Delete 删除配置
func (s *ConfigStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM app_config WHERE key = ?", key)
	if err != nil {
		return fmt.Errorf("delete config: %w", err)
	}
	return nil
}

// List 列出所有配置
func (s *ConfigStore) List() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query("SELECT key, value FROM app_config")
	if err != nil {
		return nil, fmt.Errorf("list configs: %w", err)
	}
	defer rows.Close()

	configs := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan config: %w", err)
		}
		configs[key] = value
	}
	return configs, nil
}

// Clear 清空所有配置
func (s *ConfigStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM app_config")
	if err != nil {
		return fmt.Errorf("clear configs: %w", err)
	}
	return nil
}
