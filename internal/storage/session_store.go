package storage

import (
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// SessionStore 会话存储
type SessionStore struct {
	db *sql.DB
	mu sync.RWMutex
}

// NewSessionStore 创建会话存储
func NewSessionStore(db *sql.DB) *SessionStore {
	return &SessionStore{db: db}
}

// Create 创建会话
func (s *SessionStore) Create(session *Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		"INSERT INTO sessions (id, workspace_id, model, max_turns, metadata, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		session.ID, session.WorkspaceID, session.Model, session.MaxTurns, session.Metadata, session.CreatedAt, session.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// Get 获取会话
func (s *SessionStore) Get(id string) (*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var session Session
	err := s.db.QueryRow(
		"SELECT id, workspace_id, model, max_turns, metadata, created_at, updated_at FROM sessions WHERE id = ?",
		id,
	).Scan(&session.ID, &session.WorkspaceID, &session.Model, &session.MaxTurns, &session.Metadata, &session.CreatedAt, &session.UpdatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("session %s not found", id)
		}
		return nil, fmt.Errorf("query session: %w", err)
	}
	return &session, nil
}

// Update 更新会话
func (s *SessionStore) Update(session *Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	session.UpdatedAt = time.Now()
	_, err := s.db.Exec(
		"UPDATE sessions SET workspace_id = ?, model = ?, max_turns = ?, metadata = ?, updated_at = ? WHERE id = ?",
		session.WorkspaceID, session.Model, session.MaxTurns, session.Metadata, session.UpdatedAt, session.ID,
	)
	if err != nil {
		return fmt.Errorf("update session: %w", err)
	}
	return nil
}

// Delete 删除会话
func (s *SessionStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// List 列出会话
func (s *SessionStore) List() ([]*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query("SELECT id, workspace_id, model, max_turns, metadata, created_at, updated_at FROM sessions ORDER BY created_at DESC")
	if err != nil {
		return nil, fmt.Errorf("query sessions: %w", err)
	}
	defer rows.Close()

	var sessions []*Session
	for rows.Next() {
		var session Session
		if err := rows.Scan(&session.ID, &session.WorkspaceID, &session.Model, &session.MaxTurns, &session.Metadata, &session.CreatedAt, &session.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, &session)
	}
	return sessions, nil
}

// AddMessage 添加消息
func (s *SessionStore) AddMessage(message *Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		"INSERT INTO messages (session_id, role, content, tool_calls, reasoning_content, timestamp) VALUES (?, ?, ?, ?, ?, ?)",
		message.SessionID, message.Role, message.Content, message.ToolCalls, message.ReasoningContent, message.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}
	return nil
}

// GetMessages 获取会话消息
func (s *SessionStore) GetMessages(sessionID string) ([]*Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(
		"SELECT id, session_id, role, content, tool_calls, reasoning_content, timestamp FROM messages WHERE session_id = ? ORDER BY timestamp",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var messages []*Message
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.SessionID, &message.Role, &message.Content, &message.ToolCalls, &message.ReasoningContent, &message.Timestamp); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, &message)
	}
	return messages, nil
}

// SaveToolConfig 保存工具配置
func (s *SessionStore) SaveToolConfig(config *ToolConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		"INSERT OR REPLACE INTO tool_configs (session_id, tool_name, enabled, config) VALUES (?, ?, ?, ?)",
		config.SessionID, config.ToolName, config.Enabled, config.Config,
	)
	if err != nil {
		return fmt.Errorf("insert tool config: %w", err)
	}
	return nil
}

// GetToolConfigs 获取工具配置
func (s *SessionStore) GetToolConfigs(sessionID string) ([]*ToolConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(
		"SELECT id, session_id, tool_name, enabled, config FROM tool_configs WHERE session_id = ?",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("query tool configs: %w", err)
	}
	defer rows.Close()

	var configs []*ToolConfig
	for rows.Next() {
		var config ToolConfig
		if err := rows.Scan(&config.ID, &config.SessionID, &config.ToolName, &config.Enabled, &config.Config); err != nil {
			return nil, fmt.Errorf("scan tool config: %w", err)
		}
		configs = append(configs, &config)
	}
	return configs, nil
}
