package db

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"lis-iqc/internal/model"
)

// RowScanner 抽象 *sql.Row 与 *sql.Rows，统一表行反序列化。
type RowScanner interface {
	Scan(dest ...any) error
}

// CollectRows 统一迭代 *sql.Rows、自动关闭、严格检查每行 Scan 与 rows.Err()。
func CollectRows[T any](rows *sql.Rows, scan func(RowScanner) (T, error)) ([]T, error) {
	defer rows.Close()
	out := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	return out, nil
}

// TestItemSelectCols 统一 test_items 标准查询列清单。
const TestItemSelectCols = `id, instrument_id, code, name, unit, data_type, allowed_cv, tea_percent,
	qual_options_json, semi_levels_json, semi_tolerance, cutoff_value, rules_json, include_cross_level, active`

// ScanTestItem 解析 test_items 标准 15 列。
func ScanTestItem(s RowScanner) (model.TestItem, error) {
	var it model.TestItem
	var qualJSON, semiJSON, rulesJSON string
	var crossInt, activeInt int
	if err := s.Scan(
		&it.ID, &it.InstrumentID, &it.Code, &it.Name, &it.Unit, &it.DataType, &it.AllowedCV, &it.TEaPercent,
		&qualJSON, &semiJSON, &it.SemiTolerance, &it.CutoffValue, &rulesJSON, &crossInt, &activeInt,
	); err != nil {
		return it, err
	}
	it.IncludeCrossLevel = crossInt != 0
	it.Active = activeInt != 0
	_ = json.Unmarshal([]byte(qualJSON), &it.QualOptions)
	_ = json.Unmarshal([]byte(semiJSON), &it.SemiLevels)
	it.Rules = model.DefaultRuleConfig()
	if rulesJSON != "" && rulesJSON != "{}" {
		_ = json.Unmarshal([]byte(rulesJSON), &it.Rules)
	}
	return it, nil
}

// ScanQCLot 解析 qc_lots 标准 16 列。
func ScanQCLot(s RowScanner) (model.QCLot, error) {
	var l model.QCLot
	var prov, thirdParty, active int
	if err := s.Scan(
		&l.ID, &l.TestItemID, &l.LevelName, &l.LevelOrder, &l.LotNo,
		&l.TargetMean, &l.TargetSD, &l.ExpectedValue, &l.StartDate, &l.ExpiryDate,
		&l.OpenedAt, &l.OpenStabilityDays,
		&prov, &thirdParty, &l.Manufacturer, &active,
	); err != nil {
		return l, err
	}
	l.IsProvisional = prov != 0
	l.IsThirdParty = thirdParty != 0
	l.Active = active != 0
	return l, nil
}

// ScanQCRecord 解析 qc_records（withLotMeta=true 时末尾附带 level_name, lot_no）。
func ScanQCRecord(s RowScanner, withLotMeta bool) (model.QCRecord, error) {
	var rec model.QCRecord
	var num, z sql.NullFloat64
	var rulesJSON, evJSON string
	var excl int
	dest := []any{
		&rec.ID, &rec.TestItemID, &rec.QCLotID, &rec.MeasuredAt, &rec.BatchNo, &rec.RunType, &rec.RawValue,
		&num, &z, &rec.Status, &rulesJSON, &evJSON, &excl, &rec.OperatorName, &rec.ReagentLotNo, &rec.Note, &rec.CreatedAt,
	}
	if withLotMeta {
		dest = append(dest, &rec.LevelName, &rec.LotNo)
	}
	if err := s.Scan(dest...); err != nil {
		return rec, err
	}
	if num.Valid {
		v := num.Float64
		rec.NumericValue = &v
	}
	if z.Valid {
		v := z.Float64
		rec.ZScore = &v
	}
	rec.ExcludedFromStats = excl != 0
	_ = json.Unmarshal([]byte(rulesJSON), &rec.ViolatedRules)
	_ = json.Unmarshal([]byte(evJSON), &rec.Evidence)
	return rec, nil
}

// ScanOOCEvent 解析 out_of_control_events 联表标准 26 列。
func ScanOOCEvent(s RowScanner) (model.OutOfControlEvent, error) {
	var ev model.OutOfControlEvent
	var diagJSON, rulesJSON string
	var retestID sql.NullInt64
	var z sql.NullFloat64
	var excl int
	if err := s.Scan(
		&ev.ID, &ev.QCRecordID, &ev.ErrorType, &diagJSON, &ev.CauseCategory, &ev.CauseDetail,
		&ev.CorrectiveAction, &ev.PatientImpactScope, &ev.PatientImpactAction,
		&retestID, &excl, &ev.HandlerName, &ev.ReviewerName,
		&ev.Status, &ev.ReviewedAt, &ev.UpdatedAt,
		&ev.InstrumentName, &ev.TestItemID, &ev.TestItemCode, &ev.TestItemName,
		&ev.LevelName, &ev.LotNo, &ev.MeasuredAt, &ev.RawValue, &z, &rulesJSON,
	); err != nil {
		return ev, err
	}
	ev.ExcludedFromStats = excl != 0
	if retestID.Valid {
		v := retestID.Int64
		ev.RetestRecordID = &v
	}
	if z.Valid {
		v := z.Float64
		ev.ZScore = &v
	}
	_ = json.Unmarshal([]byte(diagJSON), &ev.AutoDiagnosis)
	_ = json.Unmarshal([]byte(rulesJSON), &ev.ViolatedRules)
	return ev, nil
}
