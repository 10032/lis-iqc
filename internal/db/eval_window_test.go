package db

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestWindowedReevaluateConsistency(t *testing.T) {
	t.Parallel()
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	_, err = store.DB.ExecContext(ctx, `
		INSERT INTO sections(id, name) VALUES (1, '生化组');
		INSERT INTO instruments(id, section_id, name) VALUES (1, 1, 'AU5800');
		INSERT INTO test_items(id, instrument_id, code, name, data_type) VALUES (1, 1, 'GLU', '葡萄糖', 'quantitative');
		INSERT INTO qc_lots(id, test_item_id, level_name, level_order, lot_no, target_mean, target_sd, active)
		VALUES (1, 1, '水平1', 1, 'L1', 5.0, 0.2, 1);
	`)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// 连续写入 45 天在控数据（略微正偏触发或接近 10x 边界）
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	entries := make([]BatchRecordEntry, 0)
	for i := range 45 {
		d := base.AddDate(0, 0, i).Format("2006-01-02")
		val := 5.05
		if i%2 == 0 {
			val = 4.95
		}
		if i >= 35 {
			val = 5.10 // 最后 10 天连续同侧，触发 10x
		}
		_, err := store.BatchInsertRecords(ctx, BatchInsertInput{
			MeasuredAt:   d,
			BatchNo:      1,
			RunType:      "routine",
			OperatorName: "测试",
			Entries:      []BatchRecordEntry{{TestItemID: 1, QCLotID: 1, RawValue: fmt.Sprintf("%.2f", val)}},
		})
		if err != nil {
			t.Fatalf("insert day %d: %v", i, err)
		}
	}
	_ = entries

	// 记录第 45 天（下标 44）在局部窗口重算后的状态
	fromDate := base.AddDate(0, 0, 35).Format("2006-01-02")
	tx, err := store.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if err := ReevaluateItemFromTx(ctx, tx, 1, fromDate); err != nil {
		t.Fatalf("ReevaluateItemFromTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	winRecs, err := store.QueryRecordsByItem(ctx, 1, "", "")
	if err != nil {
		t.Fatalf("query after window: %v", err)
	}

	// 再跑一次全量 ReevaluateItemTx 对比每条记录状态与规则完全一致
	tx2, err := store.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	if err := ReevaluateItemTx(ctx, tx2, 1); err != nil {
		t.Fatalf("ReevaluateItemTx: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit2: %v", err)
	}
	fullRecs, err := store.QueryRecordsByItem(ctx, 1, "", "")
	if err != nil {
		t.Fatalf("query after full: %v", err)
	}

	if len(winRecs) != len(fullRecs) || len(winRecs) != 45 {
		t.Fatalf("count mismatch win=%d full=%d", len(winRecs), len(fullRecs))
	}
	for i := range winRecs {
		if winRecs[i].Status != fullRecs[i].Status || fmt.Sprint(winRecs[i].ViolatedRules) != fmt.Sprint(fullRecs[i].ViolatedRules) {
			t.Fatalf("day %d mismatch: win=(%s %v) full=(%s %v)", i, winRecs[i].Status, winRecs[i].ViolatedRules, fullRecs[i].Status, fullRecs[i].ViolatedRules)
		}
	}
}
