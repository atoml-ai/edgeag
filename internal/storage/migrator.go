package storage

import (
	"database/sql"
	"fmt"
)

// Migrator 数据库迁移器
type Migrator struct {
	db *sql.DB
}

// NewMigrator 创建迁移器
func NewMigrator(db *sql.DB) *Migrator {
	return &Migrator{db: db}
}

// Migrate 执行迁移
func (m *Migrator) Migrate() error {
	if err := m.createSessionsTable(); err != nil {
		return fmt.Errorf("create sessions table: %w", err)
	}
	if err := m.createMessagesTable(); err != nil {
		return fmt.Errorf("create messages table: %w", err)
	}
	if err := m.createToolConfigsTable(); err != nil {
		return fmt.Errorf("create tool_configs table: %w", err)
	}
	if err := m.createAppConfigTable(); err != nil {
		return fmt.Errorf("create app_config table: %w", err)
	}
	return nil
}

func (m *Migrator) createSessionsTable() error {
	query := `
	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		workspace_id TEXT,
		model TEXT,
		max_turns INTEGER DEFAULT 30,
		metadata TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`
	_, err := m.db.Exec(query)
	return err
}

func (m *Migrator) createMessagesTable() error {
	query := `
	CREATE TABLE IF NOT EXISTS messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT,
		role TEXT NOT NULL,
		content TEXT,
		tool_calls TEXT,
		reasoning_content TEXT,
		timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);`
	_, err := m.db.Exec(query)
	return err
}

func (m *Migrator) createToolConfigsTable() error {
	query := `
	CREATE TABLE IF NOT EXISTS tool_configs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT,
		tool_name TEXT NOT NULL,
		enabled BOOLEAN DEFAULT 1,
		config TEXT,
		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);`
	_, err := m.db.Exec(query)
	return err
}

func (m *Migrator) createAppConfigTable() error {
	query := `
	CREATE TABLE IF NOT EXISTS app_config (
		key TEXT PRIMARY KEY,
		value TEXT,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`
	_, err := m.db.Exec(query)
	return err
}
