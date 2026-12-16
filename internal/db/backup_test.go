package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNextDailyBackupDelay(t *testing.T) {
	loc := time.Local
	before := time.Date(2026, 12, 14, 1, 15, 0, 0, loc)
	if got := NextDailyBackupDelay(before, 2); got != 45*time.Minute {
		t.Fatalf("expected 45m before 02:00, got %v", got)
	}

	atOrAfter := time.Date(2026, 12, 14, 2, 0, 0, 0, loc)
	if got := NextDailyBackupDelay(atOrAfter, 2); got != 24*time.Hour {
		t.Fatalf("expected 24h at exact 02:00, got %v", got)
	}
}

func TestBackupDirOverride(t *testing.T) {
	tmp := t.TempDir()
	dbFile := filepath.Join(tmp, "test.db")
	store, err := Open(dbFile)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	overrideDir := filepath.Join(tmp, "custom-backups")
	store.BackupDirOverride = overrideDir

	dest, err := store.RunAutoBackup(context.Background(), false)
	if err != nil {
		t.Fatalf("RunAutoBackup: %v", err)
	}
	if filepath.Dir(dest) != overrideDir {
		t.Fatalf("expected backup in %s, got %s", overrideDir, dest)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}
}
