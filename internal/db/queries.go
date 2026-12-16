package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/model"
)

// QCLotSelectSQL 统一的 qc_lots 查询前缀（16 列）。
const QCLotSelectSQL = `
	SELECT id, test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, opened_at, open_stability_days, is_provisional, is_third_party, manufacturer, active
	FROM qc_lots`

// QueryLotsByItem 查询项目下的全部质控批号（按水平顺序和 ID 升序）。
func (s *Store) QueryLotsByItem(ctx context.Context, itemID int64) ([]model.QCLot, error) {
	rows, err := s.DB.QueryContext(ctx, QCLotSelectSQL+` WHERE test_item_id = ? ORDER BY level_order ASC, start_date ASC, id ASC`, itemID)
	if err != nil {
		return nil, err
	}
	return CollectRows(rows, ScanQCLot)
}

// QCRecordSelectSQL 统一的 qc_records 联表查询前缀（配合 ScanQCRecord(..., true) 使用）。
const QCRecordSelectSQL = `
	SELECT r.id, r.test_item_id, r.qc_lot_id, r.measured_at, r.batch_no, r.run_type, r.raw_value, r.numeric_value,
	       r.z_score, r.status, r.violated_rules_json, r.evidence_json, r.excluded_from_stats, r.operator_name, r.reagent_lot_no, r.note, r.created_at,
	       l.level_name, l.lot_no
	FROM qc_records r
	JOIN qc_lots l ON r.qc_lot_id = l.id`

// QueryRecordsByItem 查询项目在日期范围内的全部质控记录（含批号与水平名）。
func (s *Store) QueryRecordsByItem(ctx context.Context, itemID int64, startDate, endDate string) ([]model.QCRecord, error) {
	q := QCRecordSelectSQL + ` WHERE r.test_item_id = ?`
	args := []any{itemID}
	if startDate != "" {
		q += ` AND r.measured_at >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		q += ` AND r.measured_at <= ?`
		args = append(args, endDate)
	}
	q += ` ORDER BY r.measured_at ASC, r.batch_no ASC, r.id ASC`

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return CollectRows(rows, func(r RowScanner) (model.QCRecord, error) {
		return ScanQCRecord(r, true)
	})
}

// QueryActiveItemsByInstrument 查询指定仪器下全部在用检验项目。
func (s *Store) QueryActiveItemsByInstrument(ctx context.Context, instID int64) ([]model.TestItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+TestItemSelectCols+` FROM test_items WHERE instrument_id = ? AND active = 1 ORDER BY id ASC`, instID)
	if err != nil {
		return nil, err
	}
	return CollectRows(rows, ScanTestItem)
}

// OOCEventSelectSQL 统一的 out_of_control_events 联表查询前缀（26 列，配合 ScanOOCEvent 使用）。
const OOCEventSelectSQL = `
	SELECT e.id, e.qc_record_id, e.error_type, e.auto_diagnosis_json, e.cause_category, e.cause_detail,
	       e.corrective_action, e.patient_impact_scope, e.patient_impact_action,
	       e.retest_record_id, e.excluded_from_stats, e.handler_name, e.reviewer_name,
	       e.status, e.reviewed_at, e.updated_at,
	       i.name, t.id, t.code, t.name, l.level_name, l.lot_no, r.measured_at, r.raw_value, r.z_score, r.violated_rules_json
	FROM out_of_control_events e
	JOIN qc_records r ON e.qc_record_id = r.id
	JOIN qc_lots l ON r.qc_lot_id = l.id
	JOIN test_items t ON r.test_item_id = t.id
	JOIN instruments i ON t.instrument_id = i.id`

// IsMonthLockedTx 检查指定仪器在目标月份（YYYY-MM）是否已被月报锁定定稿。
func IsMonthLockedTx(ctx context.Context, tx *sql.Tx, instrumentID int64, measuredAt string) bool {
	if len(measuredAt) < 7 {
		return false
	}
	month := measuredAt[:7]
	var cnt int
	_ = tx.QueryRowContext(ctx, `
		SELECT count(*) FROM monthly_report_snapshots
		WHERE status = 'locked' AND month = ? AND (instrument_id = 0 OR instrument_id = ?)`,
		month, instrumentID).Scan(&cnt)
	return cnt > 0
}

// QueryLotTargetHistory 查询指定批号的靶值确立与变更履历。
func (s *Store) QueryLotTargetHistory(ctx context.Context, lotID int64) ([]model.LotTargetHistory, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, qc_lot_id, old_mean, old_sd, new_mean, new_sd, source_desc, changed_by, changed_at
		FROM qc_lot_target_history WHERE qc_lot_id = ? ORDER BY id DESC`, lotID)
	if err != nil {
		return nil, err
	}
	return CollectRows(rows, func(r RowScanner) (model.LotTargetHistory, error) {
		var h model.LotTargetHistory
		err := r.Scan(&h.ID, &h.QCLotID, &h.OldMean, &h.OldSD, &h.NewMean, &h.NewSD, &h.SourceDesc, &h.ChangedBy, &h.ChangedAt)
		return h, err
	})
}

// ListActiveInstruments 查询全部在用仪器（含所属专业组）。
func (s *Store) ListActiveInstruments(ctx context.Context) ([]model.Instrument, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT i.id, i.section_id, s.name, i.name, i.model, i.serial_no, i.active
		FROM instruments i JOIN sections s ON i.section_id = s.id
		WHERE i.active = 1 ORDER BY s.sort_order ASC, i.id ASC`)
	if err != nil {
		return nil, err
	}
	return CollectRows(rows, func(r RowScanner) (model.Instrument, error) {
		var inst model.Instrument
		err := r.Scan(&inst.ID, &inst.SectionID, &inst.SectionName, &inst.Name, &inst.Model, &inst.SerialNo, &inst.Active)
		return inst, err
	})
}

type MonthlySummary struct {
	Month          string
	InstrumentName string
	Stats          []model.LotStats
	Narrative      string
}

// BuildMonthlySummary 统一构建指定仪器某月的统计汇总与质量分析文字。
func (s *Store) BuildMonthlySummary(ctx context.Context, instID int64, month string) (MonthlySummary, error) {
	var instName string
	if err := s.DB.QueryRowContext(ctx, `SELECT name FROM instruments WHERE id = ?`, instID).Scan(&instName); err != nil {
		return MonthlySummary{}, fmt.Errorf("仪器不存在")
	}
	items, err := s.QueryActiveItemsByInstrument(ctx, instID)
	if err != nil {
		return MonthlySummary{}, err
	}
	startDate, endDate := month+"-01", month+"-31"
	stats := make([]model.LotStats, 0)
	for _, it := range items {
		lots, err := s.QueryLotsByItem(ctx, it.ID)
		if err != nil {
			return MonthlySummary{}, err
		}
		recs, err := s.QueryRecordsByItem(ctx, it.ID, startDate, endDate)
		if err != nil {
			return MonthlySummary{}, err
		}
		byLot := make(map[int64][]model.QCRecord)
		for _, r := range recs {
			byLot[r.QCLotID] = append(byLot[r.QCLotID], r)
		}
		for _, lot := range lots {
			if !lot.Active && len(byLot[lot.ID]) == 0 {
				continue
			}
			stats = append(stats, analyzer.ComputeLotStats(it, lot, byLot[lot.ID]))
		}
	}
	return MonthlySummary{
		Month:          month,
		InstrumentName: instName,
		Stats:          stats,
		Narrative:      analyzer.BuildMonthlyNarrative(month, instName, stats, nil),
	}, nil
}

// VerifyReviewerPin 若开启了复核/锁月 PIN 强校验且操作员配置了 PIN，则必须核验通过。
func (s *Store) VerifyReviewerPin(ctx context.Context, reviewerName, pin string) error {
	var reqPinFlag string
	_ = s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key='require_reviewer_pin'`).Scan(&reqPinFlag)
	if reqPinFlag != "1" {
		return nil
	}
	name := strings.TrimSpace(reviewerName)
	var dbPin string
	err := s.DB.QueryRowContext(ctx, `SELECT pin FROM operators WHERE name = ? AND active = 1 LIMIT 1`, name).Scan(&dbPin)
	if err != nil {
		return nil // 非预设操作员列表人名时保持兼容或按空处理
	}
	if strings.TrimSpace(dbPin) == "" {
		return nil
	}
	if strings.TrimSpace(pin) != strings.TrimSpace(dbPin) {
		return fmt.Errorf("操作员「%s」已开启 PIN 强校验，请输入正确的个人 PIN", name)
	}
	return nil
}
