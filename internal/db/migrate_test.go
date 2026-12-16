package db

import (
	"context"
	"database/sql"
	"testing"
)

func TestEnsureLegacyIsProvisionalColumn(t *testing.T) {
	rawDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rawDB.Close() }()

	if _, err := rawDB.Exec(`
		CREATE TABLE qc_lots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			test_item_id INTEGER NOT NULL,
			level_name TEXT NOT NULL,
			level_order INTEGER NOT NULL DEFAULT 1,
			lot_no TEXT NOT NULL,
			target_mean REAL NOT NULL DEFAULT 0,
			target_sd REAL NOT NULL DEFAULT 0,
			expected_value TEXT NOT NULL DEFAULT '',
			start_date TEXT NOT NULL DEFAULT '',
			expiry_date TEXT NOT NULL DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1,
			is_third_party INTEGER NOT NULL DEFAULT 1,
			manufacturer TEXT NOT NULL DEFAULT '',
			opened_at TEXT NOT NULL DEFAULT '',
			open_stability_days INTEGER NOT NULL DEFAULT 0
		)`); err != nil {
		t.Fatal(err)
	}

	// 首次执行应自动补齐 is_provisional，第二次执行应幂等无报错
	for i := range 2 {
		if err := ensureLegacyColumns(rawDB); err != nil {
			t.Fatalf("run %d ensureLegacyColumns failed: %v", i+1, err)
		}
	}

	s := &Store{DB: rawDB}
	if _, err := s.QueryLotsByItem(context.Background(), 1); err != nil {
		t.Fatalf("QueryLotsByItem after ensureLegacyColumns failed: %v", err)
	}
}
