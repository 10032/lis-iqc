package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store 封装 SQLite 数据库连接与路径。
type Store struct {
	DB                *sql.DB
	Path              string
	BackupDirOverride string
	mu                sync.RWMutex
}

// RLock 获取数据库读锁，避免备份恢复替换连接时并发读取。
func (s *Store) RLock() { s.mu.RLock() }

// RUnlock 释放数据库读锁。
func (s *Store) RUnlock() { s.mu.RUnlock() }

// Open 打开或初始化 SQLite 数据库并执行 Schema 迁移。
func Open(path string) (*Store, error) {
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	// 单机 SQLite 限制最大连接为 1，避免并发写锁竞争
	sqlDB.SetMaxOpenConns(1)

	if _, err := sqlDB.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("enable foreign_keys: %w", err)
	}
	if !strings.Contains(path, ":memory:") {
		if _, err := sqlDB.Exec("PRAGMA journal_mode = WAL; PRAGMA synchronous = NORMAL; PRAGMA busy_timeout = 5000; PRAGMA temp_store = MEMORY; PRAGMA cache_size = -16000; PRAGMA mmap_size = 67108864;"); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("configure wal: %w", err)
		}
	}

	if err := migrate(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	if err := ensureDefaults(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("seed defaults: %w", err)
	}

	return &Store{DB: sqlDB, Path: path}, nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	if s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// BackupTo 将当前数据库一致性快照写入目标文件。
func (s *Store) BackupTo(ctx context.Context, destPath string) error {
	if strings.Contains(s.Path, ":memory:") {
		return fmt.Errorf("内存数据库不支持文件备份")
	}
	_ = os.Remove(destPath)
	escaped := strings.ReplaceAll(destPath, "'", "''")
	if _, err := s.DB.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s';", escaped)); err != nil {
		return fmt.Errorf("vacuum into backup: %w", err)
	}
	return nil
}

// RestoreFrom 从备份文件恢复（先校验 SQLite 头，再替换并重新打开连接）。
func (s *Store) RestoreFrom(src io.Reader) error {
	if strings.Contains(s.Path, ":memory:") {
		return fmt.Errorf("内存数据库不支持文件恢复")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tmpPath := s.Path + ".restore.tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp restore file: %w", err)
	}
	if _, err := io.Copy(f, src); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp restore file: %w", err)
	}
	_ = f.Close()

	// 校验是否为合法的本软件 SQLite 库
	testDB, err := sql.Open("sqlite", tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("无效的数据库文件: %w", err)
	}
	var cnt int
	err = testDB.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='qc_records'").Scan(&cnt)
	_ = testDB.Close()
	if err != nil || cnt == 0 {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("备份文件缺少核心表结构，已取消恢复")
	}

	if err := s.DB.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close current db: %w", err)
	}
	_ = os.Remove(s.Path + "-wal")
	_ = os.Remove(s.Path + "-shm")
	if err := os.Rename(tmpPath, s.Path); err != nil {
		return fmt.Errorf("replace db file: %w", err)
	}

	newStore, err := Open(s.Path)
	if err != nil {
		return fmt.Errorf("reopen restored db: %w", err)
	}
	s.DB = newStore.DB
	return nil
}

var migrateMu sync.Mutex

func migrate(db *sql.DB) error {
	migrateMu.Lock()
	defer migrateMu.Unlock()

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return ensureLegacyColumns(db)
}

// ensureLegacyColumns 幂等补齐早期版本数据库可能缺失的列（如早期直接改在 001_init.sql 中的 is_provisional）。
func ensureLegacyColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(qc_lots)`)
	if err != nil {
		return fmt.Errorf("inspect qc_lots columns: %w", err)
	}
	hasProvisional := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil && name == "is_provisional" {
			hasProvisional = true
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasProvisional {
		if _, err := db.Exec(`ALTER TABLE qc_lots ADD COLUMN is_provisional INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add missing is_provisional column: %w", err)
		}
	}
	return nil
}

func ensureDefaults(db *sql.DB) error {
	var cnt int
	if err := db.QueryRow("SELECT count(*) FROM operators").Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		_, err := db.Exec(`INSERT INTO operators(name, role, pin, active) VALUES
			('张检验', 'inspector', '', 1),
			('王组长', 'reviewer', '', 1)`)
		if err != nil {
			return err
		}
	}

	var hashCnt int
	if err := db.QueryRow("SELECT count(*) FROM app_settings WHERE key='settings_password_hash'").Scan(&hashCnt); err != nil {
		return err
	}
	if hashCnt == 0 {
		sum := sha256.Sum256([]byte("123456"))
		defaultHash := hex.EncodeToString(sum[:])
		if _, err := db.Exec(`INSERT INTO app_settings(key, value) VALUES
			('settings_password_hash', ?),
			('settings_password_changed', '0'),
			('auto_backup_enabled', '1'),
			('auto_backup_dir', './backups'),
			('auto_backup_keep', '30'),
			('hospital_name', ''),
			('department_name', '临床检验科')`, defaultHash); err != nil {
			return err
		}
	}
	return nil
}
