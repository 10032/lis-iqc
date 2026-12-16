package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

// handleWorkbenchGet 返回指定仪器在某日期的批量录入工作台矩阵（项目 + 在用批号水平 + 当日已有记录）。
func (s *Server) handleWorkbenchGet(w http.ResponseWriter, r *http.Request) {
	instID, err := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)
	if err != nil || instID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择仪器")
		return
	}
	measuredAt := r.URL.Query().Get("measured_at")
	if measuredAt == "" {
		writeError(w, http.StatusBadRequest, "请指定日期")
		return
	}

	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT t.id, t.code, t.name, t.unit, t.data_type, t.qual_options_json, t.semi_levels_json,
		       l.id, l.level_name, l.level_order, l.lot_no, l.target_mean, l.target_sd, l.expected_value
		FROM test_items t
		JOIN qc_lots l ON l.test_item_id = t.id
		WHERE t.instrument_id = ? AND t.active = 1 AND l.active = 1
		ORDER BY t.id ASC, l.level_order ASC, l.id ASC`, instID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	type workbenchRow struct {
		TestItemID    int64           `json:"test_item_id"`
		Code          string          `json:"code"`
		Name          string          `json:"name"`
		Unit          string          `json:"unit"`
		DataType      model.DataType  `json:"data_type"`
		QualOptions   []string        `json:"qual_options"`
		SemiLevels    []string        `json:"semi_levels"`
		QCLotID       int64           `json:"qc_lot_id"`
		LevelName     string          `json:"level_name"`
		LotNo         string          `json:"lot_no"`
		TargetMean    float64         `json:"target_mean"`
		TargetSD      float64         `json:"target_sd"`
		ExpectedValue string          `json:"expected_value"`
		TodayRecords  []model.QCRecord `json:"today_records"`
	}

	var list []workbenchRow
	lotIdx := make(map[int64]int)
	for rows.Next() {
		var wr workbenchRow
		var qualJSON, semiJSON string
		if err := rows.Scan(
			&wr.TestItemID, &wr.Code, &wr.Name, &wr.Unit, &wr.DataType, &qualJSON, &semiJSON,
			&wr.QCLotID, &wr.LevelName, new(int), &wr.LotNo, &wr.TargetMean, &wr.TargetSD, &wr.ExpectedValue,
		); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = json.Unmarshal([]byte(qualJSON), &wr.QualOptions)
		_ = json.Unmarshal([]byte(semiJSON), &wr.SemiLevels)
		wr.TodayRecords = []model.QCRecord{}
		lotIdx[wr.QCLotID] = len(list)
		list = append(list, wr)
	}

	// 查询当日已有记录
	recRows, err := s.Store.DB.QueryContext(r.Context(), db.QCRecordSelectSQL+`
		JOIN test_items t ON r.test_item_id = t.id
		WHERE t.instrument_id = ? AND r.measured_at = ?
		ORDER BY r.batch_no ASC, r.id ASC`, instID, measuredAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer recRows.Close()
	for recRows.Next() {
		rec, err := db.ScanQCRecord(recRows, true)
		if err != nil {
			continue
		}
		if idx, ok := lotIdx[rec.QCLotID]; ok {
			list[idx].TodayRecords = append(list[idx].TodayRecords, rec)
		}
	}

	if list == nil {
		list = []workbenchRow{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleBatchRecords(w http.ResponseWriter, r *http.Request) {
	var req db.BatchInsertInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	out, err := s.Store.BatchInsertRecords(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := db.QCRecordSelectSQL + ` WHERE 1=1`
	var args []any
	if v := q.Get("test_item_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			query += ` AND r.test_item_id = ?`
			args = append(args, id)
		}
	}
	if v := q.Get("qc_lot_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			query += ` AND r.qc_lot_id = ?`
			args = append(args, id)
		}
	}
	if v := q.Get("start_date"); v != "" {
		query += ` AND r.measured_at >= ?`
		args = append(args, v)
	}
	if v := q.Get("end_date"); v != "" {
		query += ` AND r.measured_at <= ?`
		args = append(args, v)
	}
	query += ` ORDER BY r.measured_at ASC, r.batch_no ASC, r.id ASC`

	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (model.QCRecord, error) {
		return db.ScanQCRecord(rs, true)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUpdateRecord(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req struct {
		MeasuredAt        string   `json:"measured_at"`
		BatchNo           int      `json:"batch_no"`
		RunType           string   `json:"run_type"`
		RawValue          string   `json:"raw_value"`
		NumericValue      *float64 `json:"numeric_value"`
		ExcludedFromStats bool     `json:"excluded_from_stats"`
		OperatorName      string   `json:"operator_name"`
		ReagentLotNo      string   `json:"reagent_lot_no"`
		Note              string   `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	raw := strings.TrimSpace(req.RawValue)
	var numArg any
	if req.NumericValue != nil {
		numArg = *req.NumericValue
	} else if v, err := strconv.ParseFloat(raw, 64); err == nil {
		numArg = v
	}
	if req.BatchNo <= 0 {
		req.BatchNo = 1
	}
	if req.RunType != string(model.RunTypeRetest) {
		req.RunType = string(model.RunTypeRoutine)
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var itemID, instID int64
	var oldDate string
	if err := tx.QueryRowContext(r.Context(), `
		SELECT r.test_item_id, t.instrument_id, r.measured_at
		FROM qc_records r JOIN test_items t ON r.test_item_id = t.id
		WHERE r.id=?`, id).Scan(&itemID, &instID, &oldDate); err != nil {
		writeError(w, http.StatusNotFound, "记录不存在")
		return
	}
	if db.IsMonthLockedTx(r.Context(), tx, instID, oldDate) || db.IsMonthLockedTx(r.Context(), tx, instID, req.MeasuredAt) {
		writeError(w, http.StatusBadRequest, "该记录所属月份月报已锁定定稿，禁止修改历史数据")
		return
	}

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE qc_records
		SET measured_at=?, batch_no=?, run_type=?, raw_value=?, numeric_value=?, excluded_from_stats=?, operator_name=?, reagent_lot_no=?, note=?
		WHERE id=?`,
		req.MeasuredAt, req.BatchNo, req.RunType, raw, numArg, req.ExcludedFromStats, req.OperatorName, strings.TrimSpace(req.ReagentLotNo), req.Note, id,
	); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 同步失控事件上的剔除标记
	_, _ = tx.ExecContext(r.Context(), `UPDATE out_of_control_events SET excluded_from_stats=? WHERE qc_record_id=?`, req.ExcludedFromStats, id)

	fromDate := min(oldDate, req.MeasuredAt)
	if err := db.ReevaluateItemFromTx(r.Context(), tx, itemID, fromDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var itemID, instID int64
	var measuredAt string
	if err := tx.QueryRowContext(r.Context(), `
		SELECT r.test_item_id, t.instrument_id, r.measured_at
		FROM qc_records r JOIN test_items t ON r.test_item_id = t.id
		WHERE r.id=?`, id).Scan(&itemID, &instID, &measuredAt); err != nil {
		writeError(w, http.StatusNotFound, "记录不存在")
		return
	}
	if db.IsMonthLockedTx(r.Context(), tx, instID, measuredAt) {
		writeError(w, http.StatusBadRequest, "该记录所属月份月报已锁定定稿，禁止删除历史数据")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM qc_records WHERE id=?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := db.ReevaluateItemFromTx(r.Context(), tx, itemID, measuredAt); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Out Of Control Events ---

func (s *Server) handleListOOCEvents(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")
	monthFilter := r.URL.Query().Get("month") // YYYY-MM

	query := db.OOCEventSelectSQL + ` WHERE 1=1`
	var args []any
	if statusFilter != "" {
		query += ` AND e.status = ?`
		args = append(args, statusFilter)
	}
	if monthFilter != "" {
		query += ` AND r.measured_at LIKE ?`
		args = append(args, monthFilter+"%")
	}
	query += ` ORDER BY r.measured_at DESC, e.id DESC`

	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, db.ScanOOCEvent)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUpdateOOCEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req db.HandleOOCInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := s.Store.HandleOOCEvent(r.Context(), id, req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReviewOOCEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req struct {
		ReviewerName string `json:"reviewer_name"`
		ReviewerPin  string `json:"reviewer_pin"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.ReviewerName) == "" {
		writeError(w, http.StatusBadRequest, "请指定审核人")
		return
	}
	if err := s.Store.VerifyReviewerPin(r.Context(), req.ReviewerName, req.ReviewerPin); err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `
		UPDATE out_of_control_events
		SET reviewer_name=?, status='reviewed', reviewed_at=datetime('now','localtime'), updated_at=datetime('now','localtime')
		WHERE id=?`, strings.TrimSpace(req.ReviewerName), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleRetestOOCEvent 直接在失控卡片内补录复测值并自动关联。
func (s *Server) handleRetestOOCEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req struct {
		RawValue     string `json:"raw_value"`
		OperatorName string `json:"operator_name"`
		Note         string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	rec, err := s.Store.RetestOOCEvent(r.Context(), id, req.RawValue, req.OperatorName, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

// handleBatchReviewOOCEvents 组长批量审核闭环。
func (s *Server) handleBatchReviewOOCEvents(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs          []int64 `json:"ids"`
		ReviewerName string  `json:"reviewer_name"`
		ReviewerPin  string  `json:"reviewer_pin"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.IDs) == 0 || strings.TrimSpace(req.ReviewerName) == "" {
		writeError(w, http.StatusBadRequest, "请选择失控记录并指定审核人")
		return
	}
	if err := s.Store.VerifyReviewerPin(r.Context(), req.ReviewerName, req.ReviewerPin); err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	reviewed := 0
	for _, eid := range req.IDs {
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE out_of_control_events
			SET reviewer_name=?, status='reviewed', reviewed_at=datetime('now','localtime'), updated_at=datetime('now','localtime')
			WHERE id=?`, strings.TrimSpace(req.ReviewerName), eid); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		reviewed++
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviewed": reviewed})
}
