package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	instIDStr := r.URL.Query().Get("instrument_id")
	query := `SELECT ` + db.TestItemSelectCols + ` FROM test_items`
	var args []any
	if instIDStr != "" {
		id, err := strconv.ParseInt(instIDStr, 10, 64)
		if err == nil {
			query += ` WHERE instrument_id = ?`
			args = append(args, id)
		}
	}
	query += ` ORDER BY id ASC`

	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, db.ScanTestItem)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var req model.TestItem
	if err := decodeJSON(r, &req); err != nil || req.InstrumentID <= 0 || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写完整的仪器、项目代码与名称")
		return
	}
	if req.DataType == "" {
		req.DataType = model.DataTypeQuantitative
	}
	if len(req.QualOptions) == 0 {
		req.QualOptions = []string{"阴性", "阳性"}
	}
	if len(req.SemiLevels) == 0 {
		req.SemiLevels = []string{"-", "±", "1+", "2+", "3+", "4+"}
	}
	if req.Rules.R1_2s.Level == "" {
		req.Rules = model.DefaultRuleConfig()
	}
	if req.CutoffValue <= 0 {
		req.CutoffValue = 1.0
	}
	qualJSON, _ := json.Marshal(req.QualOptions)
	semiJSON, _ := json.Marshal(req.SemiLevels)
	rulesJSON, _ := json.Marshal(req.Rules)
	crossInt := 0
	if req.IncludeCrossLevel {
		crossInt = 1
	}

	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO test_items(instrument_id, code, name, unit, data_type, allowed_cv, tea_percent,
			qual_options_json, semi_levels_json, semi_tolerance, cutoff_value, rules_json, include_cross_level, active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
		req.InstrumentID, strings.TrimSpace(req.Code), strings.TrimSpace(req.Name), req.Unit, string(req.DataType),
		req.AllowedCV, req.TEaPercent, string(qualJSON), string(semiJSON), req.SemiTolerance, req.CutoffValue, string(rulesJSON), crossInt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.ID, _ = res.LastInsertId()
	req.Active = true
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req model.TestItem
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	qualJSON, _ := json.Marshal(req.QualOptions)
	semiJSON, _ := json.Marshal(req.SemiLevels)
	rulesJSON, _ := json.Marshal(req.Rules)

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	if req.CutoffValue <= 0 {
		req.CutoffValue = 1.0
	}
	_, err = tx.ExecContext(r.Context(), `
		UPDATE test_items
		SET instrument_id=?, code=?, name=?, unit=?, data_type=?, allowed_cv=?, tea_percent=?,
		    qual_options_json=?, semi_levels_json=?, semi_tolerance=?, cutoff_value=?, rules_json=?, include_cross_level=?, active=?
		WHERE id=?`,
		req.InstrumentID, strings.TrimSpace(req.Code), strings.TrimSpace(req.Name), req.Unit, string(req.DataType),
		req.AllowedCV, req.TEaPercent, string(qualJSON), string(semiJSON), req.SemiTolerance, req.CutoffValue, string(rulesJSON), req.IncludeCrossLevel, req.Active, id,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := db.ReevaluateItemTx(r.Context(), tx, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM test_items WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListTEaPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, analyzer.CommonTEaPresets())
}

// --- QC Lots ---

func needsTargetSD(dt model.DataType, expectedVal string) bool {
	if dt == model.DataTypePCRCt && strings.TrimSpace(expectedVal) != "" {
		return false
	}
	return dt.IsNumeric()
}

func (s *Server) handleListLots(w http.ResponseWriter, r *http.Request) {
	itemIDStr := r.URL.Query().Get("test_item_id")
	query := db.QCLotSelectSQL
	var args []any
	if itemIDStr != "" {
		id, err := strconv.ParseInt(itemIDStr, 10, 64)
		if err == nil {
			query += ` WHERE test_item_id = ?`
			args = append(args, id)
		}
	}
	query += ` ORDER BY level_order ASC, start_date ASC, id ASC`

	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, db.ScanQCLot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateLot(w http.ResponseWriter, r *http.Request) {
	var req model.QCLot
	if err := decodeJSON(r, &req); err != nil || req.TestItemID <= 0 || strings.TrimSpace(req.LevelName) == "" || strings.TrimSpace(req.LotNo) == "" {
		writeError(w, http.StatusBadRequest, "请填写项目、水平名称与批号")
		return
	}
	var dataType string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT data_type FROM test_items WHERE id=?`, req.TestItemID).Scan(&dataType); err != nil {
		writeError(w, http.StatusBadRequest, "关联检验项目不存在")
		return
	}
	if needsTargetSD(model.DataType(dataType), req.ExpectedValue) && req.TargetSD <= 0 {
		writeError(w, http.StatusBadRequest, "定量/S/CO/Ct 阳性批号的标准差 (SD) 必须大于 0")
		return
	}
	levelName := strings.TrimSpace(req.LevelName)
	// 若同项目已存在同名水平，复用其 level_order；否则自动取 MAX(level_order)+1，彻底避免不同水平合并
	if req.LevelOrder <= 0 {
		var existingOrder int
		err := s.Store.DB.QueryRowContext(r.Context(), `SELECT level_order FROM qc_lots WHERE test_item_id=? AND level_name=? LIMIT 1`, req.TestItemID, levelName).Scan(&existingOrder)
		if err == nil && existingOrder > 0 {
			req.LevelOrder = existingOrder
		} else {
			var maxOrder int
			_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(MAX(level_order), 0) FROM qc_lots WHERE test_item_id=?`, req.TestItemID).Scan(&maxOrder)
			req.LevelOrder = maxOrder + 1
		}
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO qc_lots(test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, start_date, expiry_date, opened_at, open_stability_days, is_provisional, is_third_party, manufacturer, active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.TestItemID, levelName, req.LevelOrder, strings.TrimSpace(req.LotNo),
		req.TargetMean, req.TargetSD, strings.TrimSpace(req.ExpectedValue), req.StartDate, req.ExpiryDate,
		strings.TrimSpace(req.OpenedAt), max(0, req.OpenStabilityDays), req.IsProvisional, req.IsThirdParty, strings.TrimSpace(req.Manufacturer), req.Active,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateLot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req model.QCLot
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var itemID int64
	var dataType string
	var oldMean, oldSD float64
	if err := tx.QueryRowContext(r.Context(), `
		SELECT l.test_item_id, t.data_type, l.target_mean, l.target_sd
		FROM qc_lots l JOIN test_items t ON l.test_item_id = t.id
		WHERE l.id=?`, id).Scan(&itemID, &dataType, &oldMean, &oldSD); err != nil {
		writeError(w, http.StatusNotFound, "质控批号不存在")
		return
	}
	if needsTargetSD(model.DataType(dataType), req.ExpectedValue) && req.TargetSD <= 0 {
		writeError(w, http.StatusBadRequest, "定量/S/CO/Ct 阳性批号的标准差 (SD) 必须大于 0")
		return
	}

	_, err = tx.ExecContext(r.Context(), `
		UPDATE qc_lots SET level_name=?, level_order=?, lot_no=?, target_mean=?, target_sd=?, expected_value=?, start_date=?, expiry_date=?, opened_at=?, open_stability_days=?, is_provisional=?, is_third_party=?, manufacturer=?, active=?
		WHERE id=?`,
		strings.TrimSpace(req.LevelName), req.LevelOrder, strings.TrimSpace(req.LotNo),
		req.TargetMean, req.TargetSD, strings.TrimSpace(req.ExpectedValue), req.StartDate, req.ExpiryDate,
		strings.TrimSpace(req.OpenedAt), max(0, req.OpenStabilityDays), req.IsProvisional, req.IsThirdParty, strings.TrimSpace(req.Manufacturer), req.Active, id,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if model.DataType(dataType).IsNumeric() && (oldMean != req.TargetMean || oldSD != req.TargetSD) {
		_, _ = tx.ExecContext(r.Context(), `
			INSERT INTO qc_lot_target_history(qc_lot_id, old_mean, old_sd, new_mean, new_sd, source_desc, changed_by)
			VALUES (?, ?, ?, ?, ?, '批号编辑变更靶值', '系统设置')`,
			id, oldMean, oldSD, req.TargetMean, req.TargetSD)
	}
	if err := db.ReevaluateItemTx(r.Context(), tx, itemID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteLot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM qc_lots WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCumulativeTarget(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT id, numeric_value, status, excluded_from_stats
		FROM qc_records WHERE qc_lot_id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	recs, err := db.CollectRows(rows, func(rs db.RowScanner) (model.QCRecord, error) {
		var rec model.QCRecord
		var num sql.NullFloat64
		var excl int
		if err := rs.Scan(&rec.ID, &num, &rec.Status, &excl); err != nil {
			return rec, err
		}
		if num.Valid {
			v := num.Float64
			rec.NumericValue = &v
		}
		rec.ExcludedFromStats = excl != 0
		return rec, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	res, err := analyzer.CalculateCumulativeTarget(recs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleApplyTarget(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req struct {
		TargetMean float64 `json:"target_mean"`
		TargetSD   float64 `json:"target_sd"`
		SourceDesc string  `json:"source_desc"`
		ChangedBy  string  `json:"changed_by"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := s.Store.ApplyLotTarget(r.Context(), id, req.TargetMean, req.TargetSD, req.ChangedBy, req.SourceDesc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLotTargetHistory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	hist, err := s.Store.QueryLotTargetHistory(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, hist)
}

// --- QC Events (定标/换试剂/保养标记) ---

func (s *Server) handleListQCEvents(w http.ResponseWriter, r *http.Request) {
	instIDStr := r.URL.Query().Get("instrument_id")
	itemIDStr := r.URL.Query().Get("test_item_id")
	query := `SELECT id, instrument_id, test_item_id, event_date, event_type, note, operator_name FROM qc_events WHERE 1=1`
	var args []any
	if instIDStr != "" {
		if id, err := strconv.ParseInt(instIDStr, 10, 64); err == nil {
			query += ` AND instrument_id = ?`
			args = append(args, id)
		}
	}
	if itemIDStr != "" {
		if id, err := strconv.ParseInt(itemIDStr, 10, 64); err == nil {
			query += ` AND (test_item_id IS NULL OR test_item_id = ?)`
			args = append(args, id)
		}
	}
	query += ` ORDER BY event_date DESC, id DESC`

	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (model.QCEvent, error) {
		var ev model.QCEvent
		var itemID sql.NullInt64
		if err := rs.Scan(&ev.ID, &ev.InstrumentID, &itemID, &ev.EventDate, &ev.EventType, &ev.Note, &ev.OperatorName); err != nil {
			return ev, err
		}
		if itemID.Valid {
			v := itemID.Int64
			ev.TestItemID = &v
		}
		return ev, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateQCEvent(w http.ResponseWriter, r *http.Request) {
	var req model.QCEvent
	if err := decodeJSON(r, &req); err != nil || req.InstrumentID <= 0 || req.EventDate == "" || strings.TrimSpace(req.EventType) == "" {
		writeError(w, http.StatusBadRequest, "请填写仪器、事件日期和事件类型")
		return
	}
	var itemArg any
	if req.TestItemID != nil && *req.TestItemID > 0 {
		itemArg = *req.TestItemID
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO qc_events(instrument_id, test_item_id, event_date, event_type, note, operator_name)
		VALUES (?, ?, ?, ?, ?, ?)`,
		req.InstrumentID, itemArg, req.EventDate, strings.TrimSpace(req.EventType), req.Note, req.OperatorName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleDeleteQCEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM qc_events WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
