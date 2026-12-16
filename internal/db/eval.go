package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/model"
	"lis-iqc/internal/westgard"
)

// ReevaluateItemTx 在同一事务内对指定项目全量重跑规则并同步 out_of_control_events（用于修改规则或批号靶值）。
func ReevaluateItemTx(ctx context.Context, tx *sql.Tx, itemID int64) error {
	return reevaluateItemTx(ctx, tx, itemID, "")
}

// ReevaluateItemFromTx 采用按水平前置 24 点滑动窗口的 O(1) 增量重算，避免拉取多年全历史记录。
func ReevaluateItemFromTx(ctx context.Context, tx *sql.Tx, itemID int64, fromDate string) error {
	return reevaluateItemTx(ctx, tx, itemID, fromDate)
}

func reevaluateItemTx(ctx context.Context, tx *sql.Tx, itemID int64, fromDate string) error {
	item, err := LoadTestItemTx(ctx, tx, itemID)
	if err != nil {
		return fmt.Errorf("load test item %d: %w", itemID, err)
	}

	lotRows, err := tx.QueryContext(ctx, `
		SELECT id, level_name, level_order, target_mean, target_sd, expected_value
		FROM qc_lots WHERE test_item_id = ?`, itemID)
	if err != nil {
		return fmt.Errorf("query lots: %w", err)
	}
	lots := make(map[int64]westgard.LotMeta)
	for lotRows.Next() {
		var lm westgard.LotMeta
		if err := lotRows.Scan(&lm.ID, &lm.LevelName, &lm.LevelOrder, &lm.TargetMean, &lm.TargetSD, &lm.ExpectedValue); err != nil {
			_ = lotRows.Close()
			return fmt.Errorf("scan lot: %w", err)
		}
		lots[lm.ID] = lm
	}
	_ = lotRows.Close()

	var recQuery string
	var recArgs []any
	if fromDate == "" {
		recQuery = `
		SELECT id, test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value,
		       z_score, status, violated_rules_json, evidence_json, excluded_from_stats, operator_name, reagent_lot_no, note, created_at
		FROM qc_records WHERE test_item_id = ?
		ORDER BY measured_at ASC, batch_no ASC, id ASC`
		recArgs = []any{itemID}
	} else {
		recQuery = `
		WITH pre_win AS (
			SELECT id, test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value,
			       z_score, status, violated_rules_json, evidence_json, excluded_from_stats, operator_name, reagent_lot_no, note, created_at,
			       ROW_NUMBER() OVER (PARTITION BY qc_lot_id ORDER BY measured_at DESC, batch_no DESC, id DESC) AS rn
			FROM qc_records
			WHERE test_item_id = ? AND measured_at < ? AND excluded_from_stats = 0
		)
		SELECT id, test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value,
		       z_score, status, violated_rules_json, evidence_json, excluded_from_stats, operator_name, reagent_lot_no, note, created_at
		FROM pre_win WHERE rn <= 24
		UNION ALL
		SELECT id, test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value,
		       z_score, status, violated_rules_json, evidence_json, excluded_from_stats, operator_name, reagent_lot_no, note, created_at
		FROM qc_records
		WHERE test_item_id = ? AND measured_at >= ?
		ORDER BY measured_at ASC, batch_no ASC, id ASC`
		recArgs = []any{itemID, fromDate, itemID, fromDate}
	}
	recRows, err := tx.QueryContext(ctx, recQuery, recArgs...)
	if err != nil {
		return fmt.Errorf("query records: %w", err)
	}
	var records []model.QCRecord
	recMap := make(map[int64]model.QCRecord)
	for recRows.Next() {
		r, err := ScanQCRecord(recRows, false)
		if err != nil {
			_ = recRows.Close()
			return fmt.Errorf("scan record: %w", err)
		}
		records = append(records, r)
		recMap[r.ID] = r
	}
	_ = recRows.Close()

	if len(records) == 0 {
		return nil
	}

	results, err := westgard.EvaluateItem(item, lots, records)
	if err != nil {
		return fmt.Errorf("evaluate item %d: %w", itemID, err)
	}

	// ISO 15189 记录控制：已锁定定稿的月报所属月份，严禁被后续规则/靶值调整追溯改写历史状态
	lockedMonths := make(map[string]bool)
	lmRows, lmErr := tx.QueryContext(ctx, `
		SELECT month FROM monthly_report_snapshots
		WHERE status = 'locked' AND (instrument_id = 0 OR instrument_id = ?)`, item.InstrumentID)
	if lmErr == nil {
		for lmRows.Next() {
			var m string
			if lmRows.Scan(&m) == nil {
				lockedMonths[m] = true
			}
		}
		_ = lmRows.Close()
	}

	// 更新目标区间及之后记录的状态、z分数、触发规则和证据点（跳过前置只读窗口与已锁定月份）
	for _, res := range results {
		rec := recMap[res.RecordID]
		if fromDate != "" && rec.MeasuredAt < fromDate {
			continue
		}
		if len(rec.MeasuredAt) >= 7 && lockedMonths[rec.MeasuredAt[:7]] {
			continue
		}
		rulesBytes, _ := json.Marshal(res.ViolatedRules)
		evBytes, _ := json.Marshal(res.Evidence)
		var zArg any
		if res.ZScore != nil {
			zArg = *res.ZScore
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE qc_records SET z_score = ?, status = ?, violated_rules_json = ?, evidence_json = ? WHERE id = ?`,
			zArg, string(res.Status), string(rulesBytes), string(evBytes), res.RecordID,
		); err != nil {
			return fmt.Errorf("update record %d: %w", res.RecordID, err)
		}

		rec.ZScore = res.ZScore
		rec.Status = res.Status
		rec.ViolatedRules = res.ViolatedRules
		rec.Evidence = res.Evidence
		recMap[res.RecordID] = rec
	}

	// 同步失控事件表（仅处理目标区间及之后记录）
	for _, res := range results {
		rec := recMap[res.RecordID]
		if fromDate != "" && rec.MeasuredAt < fromDate {
			continue
		}
		if len(rec.MeasuredAt) >= 7 && lockedMonths[rec.MeasuredAt[:7]] {
			continue
		}
		if res.Status == model.StatusOutOfControl {
			var peers []model.QCRecord
			for _, orig := range records {
				other := recMap[orig.ID]
				if other.ExcludedFromStats {
					continue
				}
				if other.MeasuredAt == rec.MeasuredAt && other.BatchNo == rec.BatchNo {
					peers = append(peers, other)
				}
			}
			diag := analyzer.DiagnoseOutOfControl(item, rec, peers)
			diagJSON, _ := json.Marshal(diag)

			exclInt := 0
			if rec.ExcludedFromStats {
				exclInt = 1
			}
			var existingID int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM out_of_control_events WHERE qc_record_id = ?`, rec.ID).Scan(&existingID)
			if errors.Is(err, sql.ErrNoRows) {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO out_of_control_events(qc_record_id, error_type, auto_diagnosis_json, excluded_from_stats, status)
					VALUES (?, ?, ?, ?, 'pending')`,
					rec.ID, diag.ErrorType, string(diagJSON), exclInt,
				); err != nil {
					return fmt.Errorf("insert ooc event: %w", err)
				}
			} else if err == nil {
				if _, err := tx.ExecContext(ctx, `
					UPDATE out_of_control_events SET error_type = ?, auto_diagnosis_json = ?, excluded_from_stats = ?, updated_at = datetime('now','localtime')
					WHERE id = ?`,
					diag.ErrorType, string(diagJSON), exclInt, existingID,
				); err != nil {
					return fmt.Errorf("update ooc event: %w", err)
				}
			} else {
				return fmt.Errorf("check ooc event: %w", err)
			}
		} else {
			// 记录已恢复在控（含修正前序记录后重算恢复），同步移除关联失控事件以保证台账与统计一致
			if _, err := tx.ExecContext(ctx, `DELETE FROM out_of_control_events WHERE qc_record_id = ?`, rec.ID); err != nil {
				return fmt.Errorf("cleanup resolved ooc event: %w", err)
			}
		}
	}

	return nil
}

// LoadTestItemTx 在事务中加载 TestItem 完整配置。
func LoadTestItemTx(ctx context.Context, tx *sql.Tx, itemID int64) (model.TestItem, error) {
	row := tx.QueryRowContext(ctx, `SELECT `+TestItemSelectCols+` FROM test_items WHERE id = ?`, itemID)
	return ScanTestItem(row)
}
