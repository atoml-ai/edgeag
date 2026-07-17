package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSQLite(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "storage-test-*")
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

	// 测试插入会话
	session := &Session{
		ID:          "test-session-1",
		WorkspaceID: "workspace-1",
		Model:       "gpt-4",
		MaxTurns:    30,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	_, err = db.Exec(
		"INSERT INTO sessions (id, workspace_id, model, max_turns, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		session.ID, session.WorkspaceID, session.Model, session.MaxTurns, session.CreatedAt, session.UpdatedAt,
	)
	if err != nil {
		t.Fatalf("failed to insert session: %v", err)
	}

	// 测试查询会话
	var retrievedSession Session
	err = db.QueryRow(
		"SELECT id, workspace_id, model, max_turns, created_at, updated_at FROM sessions WHERE id = ?",
		session.ID,
	).Scan(&retrievedSession.ID, &retrievedSession.WorkspaceID, &retrievedSession.Model, &retrievedSession.MaxTurns, &retrievedSession.CreatedAt, &retrievedSession.UpdatedAt)
	if err != nil {
		t.Fatalf("failed to query session: %v", err)
	}

	if retrievedSession.ID != session.ID {
		t.Errorf("expected session ID %s, got %s", session.ID, retrievedSession.ID)
	}

	// 测试插入消息
	_, err = db.Exec(
		"INSERT INTO messages (session_id, role, content, timestamp) VALUES (?, ?, ?, ?)",
		session.ID, "user", "Hello", time.Now(),
	)
	if err != nil {
		t.Fatalf("failed to insert message: %v", err)
	}

	// 测试查询消息
	var content string
	err = db.QueryRow(
		"SELECT content FROM messages WHERE session_id = ? LIMIT 1",
		session.ID,
	).Scan(&content)
	if err != nil {
		t.Fatalf("failed to query message: %v", err)
	}

	if content != "Hello" {
		t.Errorf("expected message content 'Hello', got '%s'", content)
	}

	t.Log("SQLite test passed")
}
