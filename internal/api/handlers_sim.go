package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
	"lis-iqc/internal/simulator"
	"lis-iqc/internal/westgard"
)

func (s *Server) handleInitFramework(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.InitDefaultFramework(r.Context()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) isSimulatorDisabled(ctx context.Context) bool {
	if s.DisableSimulator {
		return true
	}
	var val string
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key='disable_simulator'`).Scan(&val)
	return val == "1"
}

func (s *Server) handleGetSimulatorPolicy(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"disable_simulator": s.isSimulatorDisabled(r.Context())})
}

func (s *Server) handleSetSimulatorPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisableSimulator bool `json:"disable_simulator"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	v := "0"
	if req.DisableSimulator {
		v = "1"
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO app_settings(key, value) VALUES ('disable_simulator', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"disable_simulator": req.DisableSimulator})
}

func (s *Server) handleSimulatorPreview(w http.ResponseWriter, r *http.Request) {
	if s.isSimulatorDisabled(r.Context()) {
		writeError(w, http.StatusForbidden, "生产环境已禁用模拟数据生成")
		return
	}
	var req simulator.GenerateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	if req.InstrumentID <= 0 && req.TestItemID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择目标仪器或项目")
		return
	}

	ctx := r.Context()
	query := `SELECT ` + db.TestItemSelectCols + ` FROM test_items WHERE active = 1`
	var args []any
	if req.TestItemID > 0 {
		query += ` AND id = ?`
		args = append(args, req.TestItemID)
	} else {
		query += ` AND instrument_id = ?`
		args = append(args, req.InstrumentID)
	}
	query += ` ORDER BY id ASC`

	rows, err := s.Store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var items []model.TestItem
	for rows.Next() {
		if it, err := db.ScanTestItem(rows); err == nil {
			items = append(items, it)
		}
	}
	_ = rows.Close()

	if len(items) == 0 {
		writeError(w, http.StatusBadRequest, "所选仪器下暂无在用检验项目")
		return
	}

	bundles := make([]simulator.TargetItemBundle, 0, len(items))
	var skippedNoLot []string
	for _, it := range items {
		allLots, err := s.Store.QueryLotsByItem(ctx, it.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		var lots []model.QCLot
		for _, l := range allLots {
			if l.Active {
				lots = append(lots, l)
			}
		}
		if len(lots) > 0 {
			bundles = append(bundles, simulator.TargetItemBundle{Item: it, Lots: lots})
		} else {
			skippedNoLot = append(skippedNoLot, fmt.Sprintf("%s · %s", it.Code, it.Name))
		}
	}
	if len(bundles) == 0 {
		writeError(w, http.StatusBadRequest, "所选项目暂无在用质控品批号，请先维护批号与靶值")
		return
	}

	existingKeys := make(map[string]bool)
	if req.SkipExisting {
		recRows, err := s.Store.DB.QueryContext(ctx, `
			SELECT qc_lot_id, measured_at, batch_no FROM qc_records
			WHERE measured_at >= ? AND measured_at <= ?`, req.StartDate, req.EndDate)
		if err == nil {
			for recRows.Next() {
				var lid int64
				var dt string
				var b int
				if err := recRows.Scan(&lid, &dt, &b); err == nil {
					existingKeys[fmt.Sprintf("%d|%s|%d", lid, dt, b)] = true
				}
			}
			_ = recRows.Close()
		}
	}

	preview, err := simulator.Generate(req, bundles, existingKeys)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM qc_records`).Scan(&preview.ExistingRecordCount)
	preview.SkippedNoLotItems = skippedNoLot

	// 对预览生成的数据结合库内前置历史窗口执行内存 Westgard 判读，确保所见即所得
	evalByID := make(map[int64]westgard.EvalResult)
	recsByItem := make(map[int64][]simulator.GeneratedRecord)
	for _, gr := range preview.Records {
		recsByItem[gr.TestItemID] = append(recsByItem[gr.TestItemID], gr)
	}

	chartBundles := make([]simulator.PreviewChartBundle, 0, len(bundles))
	for _, b := range bundles {
		itemRecs := recsByItem[b.Item.ID]
		lotMeta := make(map[int64]westgard.LotMeta)
		for _, l := range b.Lots {
			lotMeta[l.ID] = westgard.LotMeta{
				ID:            l.ID,
				LevelName:     l.LevelName,
				LevelOrder:    l.LevelOrder,
				TargetMean:    l.TargetMean,
				TargetSD:      l.TargetSD,
				ExpectedValue: l.ExpectedValue,
			}
		}
		var qcRecs []model.QCRecord
		// 取 StartDate 之前最近 24 条在用点作为前置窗口，防止跨月边界规则在预览与入库后不一致
		if histRows, hErr := s.Store.DB.QueryContext(ctx, `
			SELECT qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, excluded_from_stats
			FROM (
				SELECT qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, excluded_from_stats, id
				FROM qc_records
				WHERE test_item_id = ? AND measured_at < ?
				ORDER BY measured_at DESC, batch_no DESC, id DESC
				LIMIT 24
			) ORDER BY measured_at ASC, batch_no ASC, id ASC`, b.Item.ID, req.StartDate); hErr == nil {
			var idx int64 = 1
			for histRows.Next() {
				var hr model.QCRecord
				var numVal *float64
				var runType string
				var excl int
				if err := histRows.Scan(&hr.QCLotID, &hr.MeasuredAt, &hr.BatchNo, &runType, &hr.RawValue, &numVal, &excl); err == nil {
					hr.ID = -1000000 - idx
					hr.TestItemID = b.Item.ID
					hr.RunType = model.RunType(runType)
					hr.NumericValue = numVal
					hr.ExcludedFromStats = excl != 0
					qcRecs = append(qcRecs, hr)
					idx++
				}
			}
			_ = histRows.Close()
		}
		for _, gr := range itemRecs {
			qcRecs = append(qcRecs, model.QCRecord{
				ID:                gr.ID,
				TestItemID:        gr.TestItemID,
				QCLotID:           gr.QCLotID,
				MeasuredAt:        gr.MeasuredAt,
				BatchNo:           gr.BatchNo,
				RunType:           model.RunType(gr.RunType),
				RawValue:          gr.RawValue,
				NumericValue:      gr.NumericValue,
				ExcludedFromStats: gr.ExcludedFromStats,
			})
		}
		if evals, err := westgard.EvaluateItem(b.Item, lotMeta, qcRecs); err == nil {
			for _, ev := range evals {
				evalByID[ev.RecordID] = ev
			}
		}
		// 填充判读状态
		for i := range itemRecs {
			if ev, ok := evalByID[itemRecs[i].ID]; ok {
				itemRecs[i].ZScore = ev.ZScore
				itemRecs[i].Status = ev.Status
				itemRecs[i].ViolatedRules = ev.ViolatedRules
			}
		}
		chartBundles = append(chartBundles, simulator.PreviewChartBundle{
			Item:    b.Item,
			Lots:    b.Lots,
			Records: itemRecs,
		})
	}

	for i := range preview.Records {
		if ev, ok := evalByID[preview.Records[i].ID]; ok {
			preview.Records[i].ZScore = ev.ZScore
			preview.Records[i].Status = ev.Status
			preview.Records[i].ViolatedRules = ev.ViolatedRules
		}
	}
	preview.ChartBundles = chartBundles

	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleSimulatorCommit(w http.ResponseWriter, r *http.Request) {
	if s.isSimulatorDisabled(r.Context()) {
		writeError(w, http.StatusForbidden, "生产环境已禁用模拟数据生成")
		return
	}
	var req struct {
		Records        []simulator.GeneratedRecord `json:"records"`
		AutoResolveOOC bool                        `json:"auto_resolve_ooc"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.Records) == 0 {
		writeError(w, http.StatusBadRequest, "没有可写入的模拟记录")
		return
	}

	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	minDates := make(map[int64]string)
	insertedIDs := make([]int64, 0, len(req.Records))
	inserted := 0
	for _, rec := range req.Records {
		var numArg any
		if rec.NumericValue != nil {
			numArg = *rec.NumericValue
		}
		note := strings.TrimSpace(rec.Note)
		if note == "" {
			note = "[模拟]"
		} else if !strings.Contains(note, "[模拟]") {
			note = "[模拟] " + note
		}
		res, err := tx.ExecContext(r.Context(), `
			INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, excluded_from_stats, operator_name, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.TestItemID, rec.QCLotID, rec.MeasuredAt, rec.BatchNo, rec.RunType, rec.RawValue, numArg, rec.ExcludedFromStats, rec.OperatorName, note,
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			insertedIDs = append(insertedIDs, id)
		}
		if prev, ok := minDates[rec.TestItemID]; !ok || rec.MeasuredAt < prev {
			minDates[rec.TestItemID] = rec.MeasuredAt
		}
		inserted++
	}

	for itemID, fromDate := range minDates {
		if err := db.ReevaluateItemFromTx(r.Context(), tx, itemID, fromDate); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if req.AutoResolveOOC && len(insertedIDs) > 0 {
		const chunkSize = 500
		for i := 0; i < len(insertedIDs); i += chunkSize {
			end := min(i+chunkSize, len(insertedIDs))
			chunk := insertedIDs[i:end]
			placeholders := strings.TrimRight(strings.Repeat("?,", len(chunk)), ",")
			args := make([]any, 0, len(chunk))
			for _, id := range chunk {
				args = append(args, id)
			}
			query := fmt.Sprintf(`
				UPDATE out_of_control_events
				SET status = 'reviewed',
				    error_type = CASE WHEN error_type = '' THEN 'random' ELSE error_type END,
				    cause_category = CASE WHEN cause_category = '' THEN '试剂/定标波动' ELSE cause_category END,
				    cause_detail = '[模拟] 自动演练失控处置',
				    corrective_action = '[模拟] 已复测确认在控，恢复常规检测',
				    handler_name = COALESCE((SELECT operator_name FROM qc_records WHERE id = qc_record_id), '系统'),
				    reviewer_name = '系统',
				    reviewed_at = datetime('now','localtime'),
				    updated_at = datetime('now','localtime')
				WHERE status = 'pending' AND qc_record_id IN (%s)`, placeholders)
			if _, err := tx.ExecContext(r.Context(), query, args...); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"inserted": inserted})
}
