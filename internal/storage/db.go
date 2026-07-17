package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "github.com/mattn/go-sqlite3"
)

// DBStore 数据库存储实例
type DBStore struct {
	db *sql.DB
}

// NewDBStore 创建数据库存储实例
func NewDBStore(dbPath string) (*DBStore, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	return &DBStore{db: db}, nil
}

// DB 返回底层数据库连接
func (s *DBStore) DB() *sql.DB {
	return s.db
}

// Close 关闭数据库连接
func (s *DBStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

var (
	globalDB   *sql.DB
	globalOnce sync.Once
	globalErr  error
)

// Init 初始化全局数据库连接
func Init(dbPath string) (*sql.DB, error) {
	globalOnce.Do(func() {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			globalErr = fmt.Errorf("create db directory: %w", err)
			return
		}

		db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
		if err != nil {
			globalErr = fmt.Errorf("open database: %w", err)
			return
		}

		if err := db.Ping(); err != nil {
			db.Close()
			globalErr = fmt.Errorf("ping database: %w", err)
			return
		}

		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)

		globalDB = db
	})

	return globalDB, globalErr
}

// GetDB 获取数据库连接
func GetDB() *sql.DB {
	return globalDB
}

// Close 关闭数据库连接
func Close() error {
	if globalDB != nil {
		return globalDB.Close()
	}
	return nil
}

// DefaultDBPath 默认数据库路径
func DefaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".edgeag/data.db"
	}
	return filepath.Join(home, ".ai-assistant", "data.db")
}
