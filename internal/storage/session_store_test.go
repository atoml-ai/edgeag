package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSessionStore(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "session-store-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")

	// 初始化数据库
	db, err := Init(dbPath)
	if err != nil {
		t.Fatalf("failed to init database: %v", err)
	}
	defer func() {
		if globalDB != nil {
			globalDB.Close()
			globalDB = nil
			globalOnce = sync.Once{}
		}
	}()

	// 执行迁移
	migrator := NewMigrator(db)
	if err := migrator.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	store := NewSessionStore(db)

	// 测试创建会话
	session := &Session{
		ID:          "session-1",
		WorkspaceID: "workspace-1",
		Model:       "gpt-4",
		MaxTurns:    30,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := store.Create(session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	// 测试获取会话
	retrieved, err := store.Get("session-1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}

	if retrieved.ID != session.ID {
		t.Errorf("expected session ID %s, got %s", session.ID, retrieved.ID)
	}

	// 测试更新会话
	retrieved.Model = "gpt-4-turbo"
	if err := store.Update(retrieved); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	updated, err := store.Get("session-1")
	if err != nil {
		t.Fatalf("failed to get updated session: %v", err)
	}

	if updated.Model != "gpt-4-turbo" {
		t.Errorf("expected model gpt-4-turbo, got %s", updated.Model)
	}

	// 测试添加消息
	message := &Message{
		SessionID: "session-1",
		Role:      "user",
		Content:   "Hello",
		Timestamp: time.Now(),
	}

	if err := store.AddMessage(message); err != nil {
		t.Fatalf("failed to add message: %v", err)
	}

	// 测试获取消息
	messages, err := store.GetMessages("session-1")
	if err != nil {
		t.Fatalf("failed to get messages: %v", err)
	}

	if len(messages) != 1 {
		t.Errorf("expected 1 message, got %d", len(messages))
	}

	if messages[0].Content != "Hello" {
		t.Errorf("expected message content 'Hello', got '%s'", messages[0].Content)
	}

	// 测试保存工具配置
	toolConfig := &ToolConfig{
		SessionID: "session-1",
		ToolName:  "bash",
		Enabled:   true,
		Config:    `{"timeout": 30}`,
	}

	if err := store.SaveToolConfig(toolConfig); err != nil {
		t.Fatalf("failed to save tool config: %v", err)
	}

	// 测试获取工具配置
	configs, err := store.GetToolConfigs("session-1")
	if err != nil {
		t.Fatalf("failed to get tool configs: %v", err)
	}

	if len(configs) != 1 {
		t.Errorf("expected 1 tool config, got %d", len(configs))
	}

	// 测试删除会话
	if err := store.Delete("session-1"); err != nil {
		t.Fatalf("failed to delete session: %v", err)
	}

	_, err = store.Get("session-1")
	if err == nil {
		t.Error("expected error when getting deleted session")
	}

	t.Log("SessionStore test passed")
}
