package db

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"lis-iqc/internal/model"
)

type BatchRecordEntry struct {
	TestItemID   int64    `json:"test_item_id"`
	QCLotID      int64    `json:"qc_lot_id"`
	RawValue     string   `json:"raw_value"`
	NumericValue *float64 `json:"numeric_value,omitempty"`
	ReagentLotNo string   `json:"reagent_lot_no,omitempty"`
	Note         string   `json:"note,omitempty"`
}

type BatchInsertInput struct {
	MeasuredAt   string             `json:"measured_at"`
	BatchNo      int                `json:"batch_no,omitempty"`
	RunType      string             `json:"run_type,omitempty"`
	OperatorName string             `json:"operator_name,omitempty"`
	ReagentLotNo string             `json:"reagent_lot_no,omitempty"`
	Entries      []BatchRecordEntry `json:"entries"`
}

// BatchInsertRecords 批量写入质控记录并在同事务内重算受影响项目与锁月校验。
func (s *Store) BatchInsertRecords(ctx context.Context, req BatchInsertInput) ([]model.QCRecord, error) {
	if strings.TrimSpace(req.MeasuredAt) == "" || len(req.Entries) == 0 {
		return nil, fmt.Errorf("请填写日期并至少输入一条质控结果")
	}
	if req.BatchNo <= 0 {
		req.BatchNo = 1
	}
	if req.RunType != string(model.RunTypeRetest) {
		req.RunType = string(model.RunTypeRoutine)
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	affectedItems := make(map[int64]bool)
	insertedIDs := make([]int64, 0, len(req.Entries))

	for _, e := range req.Entries {
		raw := strings.TrimSpace(e.RawValue)
		if raw == "" {
			continue
		}
		var instID int64
		if err := tx.QueryRowContext(ctx, `SELECT instrument_id FROM test_items WHERE id = ?`, e.TestItemID).Scan(&instID); err != nil {
			return nil, fmt.Errorf("项目 ID %d 不存在", e.TestItemID)
		}
		if IsMonthLockedTx(ctx, tx, instID, req.MeasuredAt) {
			return nil, fmt.Errorf("日期 %s 所属月份月报已锁定定稿，禁止写入", req.MeasuredAt)
		}

		var numVal any
		if e.NumericValue != nil {
			numVal = *e.NumericValue
		} else if v, err := strconv.ParseFloat(raw, 64); err == nil {
			numVal = v
		}
		reagentLot := strings.TrimSpace(e.ReagentLotNo)
		if reagentLot == "" {
			reagentLot = strings.TrimSpace(req.ReagentLotNo)
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, operator_name, reagent_lot_no, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.TestItemID, e.QCLotID, req.MeasuredAt, req.BatchNo, req.RunType, raw, numVal, strings.TrimSpace(req.OperatorName), reagentLot, e.Note)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		insertedIDs = append(insertedIDs, id)
		affectedItems[e.TestItemID] = true
	}
	if len(insertedIDs) == 0 {
		return nil, fmt.Errorf("未提供有效测定值")
	}

	for itemID := range affectedItems {
		if err := ReevaluateItemFromTx(ctx, tx, itemID, req.MeasuredAt); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	out := make([]model.QCRecord, 0, len(insertedIDs))
	for _, id := range insertedIDs {
		row := s.DB.QueryRowContext(ctx, QCRecordSelectSQL+` WHERE r.id = ?`, id)
		if rec, err := ScanQCRecord(row, true); err == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

// ApplyLotTarget 更新质控批号常规靶值并记录靶值变更履历后重算项目。
func (s *Store) ApplyLotTarget(ctx context.Context, lotID int64, mean, sd float64, changedBy, sourceDesc string) error {
	if sd <= 0 {
		return fmt.Errorf("标准差 (SD) 必须大于 0")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var itemID int64
	var oldMean, oldSD float64
	if err := tx.QueryRowContext(ctx, `SELECT test_item_id, target_mean, target_sd FROM qc_lots WHERE id = ?`, lotID).
		Scan(&itemID, &oldMean, &oldSD); err != nil {
		return fmt.Errorf("质控批号不存在")
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE qc_lots SET target_mean = ?, target_sd = ?, is_provisional = 0 WHERE id = ?`,
		mean, sd, lotID); err != nil {
		return err
	}
	if strings.TrimSpace(sourceDesc) == "" {
		sourceDesc = "确立常规靶值"
	}
	if strings.TrimSpace(changedBy) == "" {
		changedBy = "系统"
	}
	_, _ = tx.ExecContext(ctx, `
		INSERT INTO qc_lot_target_history(qc_lot_id, old_mean, old_sd, new_mean, new_sd, source_desc, changed_by)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		lotID, oldMean, oldSD, mean, sd, sourceDesc, changedBy)

	if err := ReevaluateItemTx(ctx, tx, itemID); err != nil {
		return err
	}
	return tx.Commit()
}

type HandleOOCInput struct {
	CauseCategory       string `json:"cause_category"`
	CauseDetail         string `json:"cause_detail"`
	CorrectiveAction    string `json:"corrective_action"`
	PatientImpactScope  string `json:"patient_impact_scope"`
	PatientImpactAction string `json:"patient_impact_action"`
	RetestRecordID      *int64 `json:"retest_record_id,omitempty"`
	ExcludedFromStats   bool   `json:"excluded_from_stats"`
	HandlerName         string `json:"handler_name"`
}

// HandleOOCEvent 更新失控原因/纠正措施/患者影响评估并同步剔除标记与重算。
func (s *Store) HandleOOCEvent(ctx context.Context, eventID int64, req HandleOOCInput) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var recID, itemID int64
	if err := tx.QueryRowContext(ctx, `
		SELECT e.qc_record_id, r.test_item_id
		FROM out_of_control_events e
		JOIN qc_records r ON e.qc_record_id = r.id
		WHERE e.id = ?`, eventID).Scan(&recID, &itemID); err != nil {
		return fmt.Errorf("失控事件不存在")
	}
	var retestArg any
	if req.RetestRecordID != nil && *req.RetestRecordID > 0 {
		retestArg = *req.RetestRecordID
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE out_of_control_events
		SET cause_category=?, cause_detail=?, corrective_action=?, patient_impact_scope=?, patient_impact_action=?,
		    retest_record_id=?, excluded_from_stats=?, handler_name=?, status='handled', updated_at=datetime('now','localtime')
		WHERE id=?`,
		req.CauseCategory, req.CauseDetail, req.CorrectiveAction, strings.TrimSpace(req.PatientImpactScope), strings.TrimSpace(req.PatientImpactAction),
		retestArg, req.ExcludedFromStats, req.HandlerName, eventID,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE qc_records SET excluded_from_stats=? WHERE id=?`, req.ExcludedFromStats, recID); err != nil {
		return err
	}
	if err := ReevaluateItemTx(ctx, tx, itemID); err != nil {
		return err
	}
	return tx.Commit()
}

// RetestOOCEvent 在失控事件内直接补录复测记录并关联。
func (s *Store) RetestOOCEvent(ctx context.Context, eventID int64, rawValue, operatorName, note string) (model.QCRecord, error) {
	raw := strings.TrimSpace(rawValue)
	if raw == "" {
		return model.QCRecord{}, fmt.Errorf("请填写复测结果")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.QCRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var itemID, lotID int64
	var measuredAt string
	if err := tx.QueryRowContext(ctx, `
		SELECT r.test_item_id, r.qc_lot_id, r.measured_at
		FROM out_of_control_events e
		JOIN qc_records r ON e.qc_record_id = r.id
		WHERE e.id = ?`, eventID).Scan(&itemID, &lotID, &measuredAt); err != nil {
		return model.QCRecord{}, fmt.Errorf("失控事件不存在")
	}
	var maxBatch int
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(batch_no), 1) FROM qc_records WHERE qc_lot_id=? AND measured_at=?`, lotID, measuredAt).Scan(&maxBatch)
	var numArg any
	if v, err := strconv.ParseFloat(raw, 64); err == nil {
		numArg = v
	}
	if strings.TrimSpace(note) == "" {
		note = "失控后复测"
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, operator_name, note)
		VALUES (?, ?, ?, ?, 'retest', ?, ?, ?, ?)`,
		itemID, lotID, measuredAt, maxBatch+1, raw, numArg, strings.TrimSpace(operatorName), note)
	if err != nil {
		return model.QCRecord{}, err
	}
	retestID, _ := res.LastInsertId()
	_, _ = tx.ExecContext(ctx, `UPDATE out_of_control_events SET retest_record_id=?, updated_at=datetime('now','localtime') WHERE id=?`, retestID, eventID)

	if err := ReevaluateItemFromTx(ctx, tx, itemID, measuredAt); err != nil {
		return model.QCRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.QCRecord{}, err
	}
	row := s.DB.QueryRowContext(ctx, QCRecordSelectSQL+` WHERE r.id = ?`, retestID)
	return ScanQCRecord(row, true)
}
