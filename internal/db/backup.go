package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AutoBackupConfig 自动静默备份配置。
type AutoBackupConfig struct {
	Enabled bool   `json:"enabled"`
	Dir     string `json:"dir"`
	Keep    int    `json:"keep"`
}

// GetAutoBackupConfig 读取自动备份配置。
func (s *Store) GetAutoBackupConfig(ctx context.Context) AutoBackupConfig {
	cfg := AutoBackupConfig{Enabled: true, Dir: "./backups", Keep: 30}
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM app_settings WHERE key IN ('auto_backup_enabled','auto_backup_dir','auto_backup_keep')`)
	if err != nil {
		return cfg
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil {
			switch k {
			case "auto_backup_enabled":
				cfg.Enabled = v == "1"
			case "auto_backup_dir":
				if strings.TrimSpace(v) != "" {
					cfg.Dir = v
				}
			case "auto_backup_keep":
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					cfg.Keep = n
				}
			}
		}
	}
	if strings.TrimSpace(s.BackupDirOverride) != "" {
		cfg.Dir = strings.TrimSpace(s.BackupDirOverride)
	}
	return cfg
}

// SaveAutoBackupConfig 保存自动备份配置。
func (s *Store) SaveAutoBackupConfig(ctx context.Context, cfg AutoBackupConfig) error {
	if strings.TrimSpace(cfg.Dir) == "" {
		cfg.Dir = "./backups"
	}
	if cfg.Keep <= 0 {
		cfg.Keep = 30
	}
	enabledVal := "0"
	if cfg.Enabled {
		enabledVal = "1"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	pairs := [][2]string{
		{"auto_backup_enabled", enabledVal},
		{"auto_backup_dir", strings.TrimSpace(cfg.Dir)},
		{"auto_backup_keep", strconv.Itoa(cfg.Keep)},
	}
	for _, p := range pairs {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO app_settings(key, value) VALUES (?, ?)`, p[0], p[1]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RunAutoBackup 执行静默自动备份，并清理超出保留份数的旧备份文件。
func (s *Store) RunAutoBackup(ctx context.Context, force bool) (string, error) {
	if strings.Contains(s.Path, ":memory:") {
		return "", nil
	}
	cfg := s.GetAutoBackupConfig(ctx)
	if !cfg.Enabled && !force {
		return "", nil
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir backup dir: %w", err)
	}
	filename := fmt.Sprintf("lis-iqc-auto-%s.db", time.Now().Format("20060102"))
	if force {
		filename = fmt.Sprintf("lis-iqc-auto-%s.db", time.Now().Format("20060102-150405"))
	}
	dest := filepath.Join(cfg.Dir, filename)
	if !force {
		if _, err := os.Stat(dest); err == nil {
			return dest, nil // 今日已备份
		}
	}
	if err := s.BackupTo(ctx, dest); err != nil {
		return "", err
	}

	// 清理超出 Keep 份数的旧自动备份
	entries, err := os.ReadDir(cfg.Dir)
	if err == nil {
		var autoFiles []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "lis-iqc-auto-") && strings.HasSuffix(e.Name(), ".db") {
				autoFiles = append(autoFiles, e.Name())
			}
		}
		slices.Sort(autoFiles)
		if len(autoFiles) > cfg.Keep {
			for _, old := range autoFiles[:len(autoFiles)-cfg.Keep] {
				_ = os.Remove(filepath.Join(cfg.Dir, old))
			}
		}
	}
	return dest, nil
}

// AutoBackupFile 自动备份文件元数据。
type AutoBackupFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

// ListAutoBackups 列出最近 10 份自动备份文件（按时间倒序）。
func (s *Store) ListAutoBackups(ctx context.Context) []AutoBackupFile {
	cfg := s.GetAutoBackupConfig(ctx)
	entries, err := os.ReadDir(cfg.Dir)
	if err != nil {
		return []AutoBackupFile{}
	}
	var out []AutoBackupFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "lis-iqc-auto-") || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, AutoBackupFile{
				Name:    e.Name(),
				Size:    info.Size(),
				ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
			})
		}
	}
	slices.SortFunc(out, func(a, b AutoBackupFile) int {
		return strings.Compare(b.Name, a.Name)
	})
	if len(out) > 10 {
		out = out[:10]
	}
	if out == nil {
		out = []AutoBackupFile{}
	}
	return out
}

// ResolveAutoBackupPath 校验并解析安全的自动备份文件绝对路径，防止路径穿越。
func (s *Store) ResolveAutoBackupPath(ctx context.Context, name string) (string, error) {
	base := filepath.Base(strings.TrimSpace(name))
	if base != name || !strings.HasPrefix(base, "lis-iqc-auto-") || !strings.HasSuffix(base, ".db") {
		return "", fmt.Errorf("无效的自动备份文件名")
	}
	cfg := s.GetAutoBackupConfig(ctx)
	full := filepath.Join(cfg.Dir, base)
	if _, err := os.Stat(full); err != nil {
		return "", fmt.Errorf("备份文件不存在")
	}
	return full, nil
}

// NextDailyBackupDelay 计算距离下一次每日自动备份时刻（本地时间 hour:00:00）的等待时长。
func NextDailyBackupDelay(now time.Time, hour int) time.Duration {
	if hour < 0 || hour > 23 {
		hour = 2
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(now)
}

// StartDailyBackupLoop 在后台每日定时触发静默自动备份，随 ctx 取消优雅退出。
func (s *Store) StartDailyBackupLoop(ctx context.Context, hour int, onResult func(dest string, err error)) {
	for {
		delay := NextDailyBackupDelay(time.Now(), hour)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		bCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		dest, err := s.RunAutoBackup(bCtx, false)
		cancel()
		if onResult != nil {
			onResult(dest, err)
		}
	}
}
