package api

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/db"
	"lis-iqc/internal/importer"
	"lis-iqc/internal/model"
)

type monthlyReportData struct {
	Month          string                    `json:"month"`
	InstrumentID   int64                     `json:"instrument_id"`
	InstrumentName string                    `json:"instrument_name"`
	SectionName    string                    `json:"section_name"`
	Stats          []model.LotStats          `json:"stats"`
	Narrative      string                    `json:"narrative"`
	Events         []model.OutOfControlEvent `json:"events"`
	ItemCharts     []itemChartBundle         `json:"item_charts"`
}

type itemChartBundle struct {
	Item    model.TestItem   `json:"item"`
	Lots    []model.QCLot    `json:"lots"`
	Records []model.QCRecord `json:"records"`
}

func (s *Server) buildMonthlyReport(r *http.Request, instID int64, month string) (monthlyReportData, error) {
	ctx := r.Context()
	var instName, secName string
	err := s.Store.DB.QueryRowContext(ctx, `
		SELECT i.name, s.name FROM instruments i JOIN sections s ON i.section_id = s.id WHERE i.id=?`, instID).Scan(&instName, &secName)
	if err != nil {
		return monthlyReportData{}, fmt.Errorf("未找到仪器")
	}

	items, err := s.Store.QueryActiveItemsByInstrument(ctx, instID)
	if err != nil {
		return monthlyReportData{}, err
	}

	var allStats []model.LotStats
	var charts []itemChartBundle
	startDate := month + "-01"
	endDate := month + "-31"
	for _, it := range items {
		lots, err := s.Store.QueryLotsByItem(ctx, it.ID)
		if err != nil {
			return monthlyReportData{}, err
		}
		recs, err := s.Store.QueryRecordsByItem(ctx, it.ID, startDate, endDate)
		if err != nil {
			return monthlyReportData{}, err
		}
		recsByLot := make(map[int64][]model.QCRecord)
		for _, rec := range recs {
			recsByLot[rec.QCLotID] = append(recsByLot[rec.QCLotID], rec)
		}

		for _, l := range lots {
			lotRecs := recsByLot[l.ID]
			if len(lotRecs) == 0 && !l.Active {
				continue
			}
			allStats = append(allStats, analyzer.ComputeLotStats(it, l, lotRecs))
		}
		charts = append(charts, itemChartBundle{
			Item:    it,
			Lots:    lots,
			Records: recs,
		})
	}

	// 查询当月该仪器失控事件
	evRows, err := s.Store.DB.QueryContext(ctx, db.OOCEventSelectSQL+`
		WHERE t.instrument_id=? AND r.measured_at LIKE ?
		ORDER BY r.measured_at ASC, e.id ASC`, instID, month+"%")
	if err != nil {
		return monthlyReportData{}, err
	}
	defer evRows.Close()
	events := make([]model.OutOfControlEvent, 0)
	for evRows.Next() {
		if ev, err := db.ScanOOCEvent(evRows); err == nil {
			events = append(events, ev)
		}
	}

	if allStats == nil {
		allStats = []model.LotStats{}
	}
	if charts == nil {
		charts = []itemChartBundle{}
	}

	return monthlyReportData{
		Month:          month,
		InstrumentID:   instID,
		InstrumentName: instName,
		SectionName:    secName,
		Stats:          allStats,
		Narrative:      analyzer.BuildMonthlyNarrative(month, instName, allStats, events),
		Events:         events,
		ItemCharts:     charts,
	}, nil
}

func (s *Server) handleMonthlyReport(w http.ResponseWriter, r *http.Request) {
	instID, err := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)
	if err != nil || instID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择仪器")
		return
	}
	month := r.URL.Query().Get("month")
	if len(month) != 7 {
		month = time.Now().Format("2006-01")
	}
	report, err := s.buildMonthlyReport(r, instID, month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func normalizeMonth(m string) string {
	if len(m) == 7 {
		return m
	}
	return time.Now().Format("2006-01")
}

func writeXLSXAttachment(w http.ResponseWriter, rawName string, data []byte) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(rawName)))
	_, _ = w.Write(data)
}

func (s *Server) listActiveInstrumentIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `
		SELECT i.id FROM instruments i JOIN sections s ON i.section_id = s.id
		WHERE i.active=1 ORDER BY s.sort_order ASC, i.id ASC`)
	if err != nil {
		return nil, err
	}
	return db.CollectRows(rows, func(rs db.RowScanner) (int64, error) {
		var id int64
		return id, rs.Scan(&id)
	})
}

func (s *Server) handleExportMonthlyXLSX(w http.ResponseWriter, r *http.Request) {
	instID, err := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)
	if err != nil || instID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择仪器")
		return
	}
	month := normalizeMonth(r.URL.Query().Get("month"))
	report, err := s.buildMonthlyReport(r, instID, month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var allRecs []model.QCRecord
	for _, c := range report.ItemCharts {
		allRecs = append(allRecs, c.Records...)
	}
	xlsxBytes, err := importer.ExportMonthlyXLSX(month, report.InstrumentName, report.Stats, allRecs, report.Events)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeXLSXAttachment(w, fmt.Sprintf("%s_%s_室内质控月报.xlsx", report.InstrumentName, month), xlsxBytes)
}

func (s *Server) handleMonthlyReportAll(w http.ResponseWriter, r *http.Request) {
	month := normalizeMonth(r.URL.Query().Get("month"))
	instIDs, err := s.listActiveInstrumentIDs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	reports := make([]monthlyReportData, 0, len(instIDs))
	for _, id := range instIDs {
		if rep, err := s.buildMonthlyReport(r, id, month); err == nil {
			reports = append(reports, rep)
		}
	}
	writeJSON(w, http.StatusOK, reports)
}

func (s *Server) handleExportAllMonthlyXLSX(w http.ResponseWriter, r *http.Request) {
	month := normalizeMonth(r.URL.Query().Get("month"))
	instIDs, err := s.listActiveInstrumentIDs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	bundles := make([]importer.InstrumentExportBundle, 0, len(instIDs))
	for _, id := range instIDs {
		if rep, err := s.buildMonthlyReport(r, id, month); err == nil {
			bundles = append(bundles, importer.InstrumentExportBundle{
				InstrumentName: rep.InstrumentName,
				SectionName:    rep.SectionName,
				Stats:          rep.Stats,
				Events:         rep.Events,
			})
		}
	}
	xlsxBytes, err := importer.ExportAllMonthlyXLSX(month, bundles)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeXLSXAttachment(w, fmt.Sprintf("全科室_%s_室内质控月报汇总.xlsx", month), xlsxBytes)
}

func (s *Server) handleExportMonthlyZIP(w http.ResponseWriter, r *http.Request) {
	month := normalizeMonth(r.URL.Query().Get("month"))
	instIDs, err := s.listActiveInstrumentIDs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	var allBundles []importer.InstrumentExportBundle
	var allEvents []model.OutOfControlEvent
	for idx, id := range instIDs {
		rep, err := s.buildMonthlyReport(r, id, month)
		if err != nil {
			continue
		}
		allBundles = append(allBundles, importer.InstrumentExportBundle{
			InstrumentName: rep.InstrumentName,
			SectionName:    rep.SectionName,
			Stats:          rep.Stats,
			Events:         rep.Events,
		})
		allEvents = append(allEvents, rep.Events...)

		var allRecs []model.QCRecord
		for _, c := range rep.ItemCharts {
			allRecs = append(allRecs, c.Records...)
		}
		if xBytes, err := importer.ExportMonthlyXLSX(month, rep.InstrumentName, rep.Stats, allRecs, rep.Events); err == nil {
			safeName := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(rep.InstrumentName)
			if fw, err := zw.Create(fmt.Sprintf("%02d_%s_%s_月报.xlsx", idx+1, safeName, month)); err == nil {
				_, _ = fw.Write(xBytes)
			}
		}
	}

	if allXLSX, err := importer.ExportAllMonthlyXLSX(month, allBundles); err == nil {
		if fw, err := zw.Create(fmt.Sprintf("00_全科室_%s_月报汇总.xlsx", month)); err == nil {
			_, _ = fw.Write(allXLSX)
		}
	}

	if fw, err := zw.Create(fmt.Sprintf("失控闭环台账_%s.csv", month)); err == nil {
		_, _ = fw.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{"测定日期", "仪器", "项目", "水平", "测定值", "触发规则", "误差类型", "原因分类", "原因详述", "纠正措施", "患者影响范围", "患者处置结论", "处理人", "审核人", "状态"})
		for _, ev := range allEvents {
			_ = cw.Write([]string{
				ev.MeasuredAt, ev.InstrumentName, ev.TestItemName, ev.LevelName, ev.RawValue,
				strings.Join(ev.ViolatedRules, "/"), ev.ErrorType, ev.CauseCategory, ev.CauseDetail,
				ev.CorrectiveAction, ev.PatientImpactScope, ev.PatientImpactAction, ev.HandlerName, ev.ReviewerName, string(ev.Status),
			})
		}
		cw.Flush()
	}

	if err := zw.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	filename := url.PathEscape(fmt.Sprintf("科室IQC迎检归档_%s.zip", month))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) buildPeriodStats(r *http.Request, instID int64, startDate, endDate string) ([]importer.InstrumentExportBundle, error) {
	ctx := r.Context()
	instQuery := `SELECT i.id, i.name, s.name FROM instruments i JOIN sections s ON i.section_id = s.id WHERE i.active=1`
	var instArgs []any
	if instID > 0 {
		instQuery += ` AND i.id=?`
		instArgs = append(instArgs, instID)
	}
	instQuery += ` ORDER BY s.sort_order ASC, i.id ASC`

	instRows, err := s.Store.DB.QueryContext(ctx, instQuery, instArgs...)
	if err != nil {
		return nil, err
	}
	type instInfo struct {
		id      int64
		name    string
		secName string
	}
	var insts []instInfo
	for instRows.Next() {
		var ii instInfo
		if err := instRows.Scan(&ii.id, &ii.name, &ii.secName); err == nil {
			insts = append(insts, ii)
		}
	}
	_ = instRows.Close()

	bundles := make([]importer.InstrumentExportBundle, 0, len(insts))
	for _, inst := range insts {
		itemRows, err := s.Store.DB.QueryContext(ctx, `
			SELECT id, instrument_id, code, name, unit, data_type, allowed_cv, tea_percent
			FROM test_items WHERE instrument_id=? AND active=1 ORDER BY id ASC`, inst.id)
		if err != nil {
			continue
		}
		var items []model.TestItem
		for itemRows.Next() {
			var it model.TestItem
			if err := itemRows.Scan(&it.ID, &it.InstrumentID, &it.Code, &it.Name, &it.Unit, &it.DataType, &it.AllowedCV, &it.TEaPercent); err == nil {
				items = append(items, it)
			}
		}
		_ = itemRows.Close()

		var instStats []model.LotStats
		for _, it := range items {
			lotRows, _ := s.Store.DB.QueryContext(ctx, `
				SELECT id, test_item_id, level_name, level_order, lot_no, target_mean, target_sd, expected_value, active
				FROM qc_lots WHERE test_item_id=? ORDER BY level_order ASC, id ASC`, it.ID)
			lots := make([]model.QCLot, 0)
			for lotRows.Next() {
				var l model.QCLot
				var act int
				if err := lotRows.Scan(&l.ID, &l.TestItemID, &l.LevelName, &l.LevelOrder, &l.LotNo, &l.TargetMean, &l.TargetSD, &l.ExpectedValue, &act); err == nil {
					l.Active = act != 0
					lots = append(lots, l)
				}
			}
			if lotRows != nil {
				_ = lotRows.Close()
			}

			recRows, _ := s.Store.DB.QueryContext(ctx, `
				SELECT id, qc_lot_id, numeric_value, status, excluded_from_stats
				FROM qc_records WHERE test_item_id=? AND measured_at >= ? AND measured_at <= ?`, it.ID, startDate, endDate)
			recsByLot := make(map[int64][]model.QCRecord)
			for recRows.Next() {
				var rec model.QCRecord
				var num sql.NullFloat64
				var excl int
				if err := recRows.Scan(&rec.ID, &rec.QCLotID, &num, &rec.Status, &excl); err == nil {
					if num.Valid {
						v := num.Float64
						rec.NumericValue = &v
					}
					rec.ExcludedFromStats = excl != 0
					recsByLot[rec.QCLotID] = append(recsByLot[rec.QCLotID], rec)
				}
			}
			if recRows != nil {
				_ = recRows.Close()
			}

			for _, l := range lots {
				if len(recsByLot[l.ID]) == 0 {
					continue
				}
				instStats = append(instStats, analyzer.ComputeLotStats(it, l, recsByLot[l.ID]))
			}
		}
		bundles = append(bundles, importer.InstrumentExportBundle{
			InstrumentName: inst.name,
			SectionName:    inst.secName,
			Stats:          instStats,
		})
	}
	return bundles, nil
}

func (s *Server) handlePeriodReport(w http.ResponseWriter, r *http.Request) {
	instID, _ := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")
	if startDate == "" || endDate == "" {
		writeError(w, http.StatusBadRequest, "请指定起止日期")
		return
	}
	bundles, err := s.buildPeriodStats(r, instID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type periodRow struct {
		SectionName    string `json:"section_name"`
		InstrumentName string `json:"instrument_name"`
		model.LotStats
	}
	out := make([]periodRow, 0)
	for _, b := range bundles {
		for _, st := range b.Stats {
			out = append(out, periodRow{
				SectionName:    b.SectionName,
				InstrumentName: b.InstrumentName,
				LotStats:       st,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"start_date": startDate,
		"end_date":   endDate,
		"rows":       out,
	})
}

func (s *Server) handleExportPeriodXLSX(w http.ResponseWriter, r *http.Request) {
	instID, _ := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")
	if startDate == "" || endDate == "" {
		writeError(w, http.StatusBadRequest, "请指定起止日期")
		return
	}
	bundles, err := s.buildPeriodStats(r, instID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	xlsxBytes, err := importer.ExportAllMonthlyXLSX(startDate+"_"+endDate, bundles)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeXLSXAttachment(w, fmt.Sprintf("长期累积质控统计_%s至%s.xlsx", startDate, endDate), xlsxBytes)
}

type calendarDayCell struct {
	Day    int    `json:"day"`
	Date   string `json:"date"`
	Status string `json:"status"` // in_control | warning | out_of_control | missing
	Count  int    `json:"count"`
}

type calendarItemRow struct {
	TestItemID     int64             `json:"test_item_id"`
	InstrumentID   int64             `json:"instrument_id"`
	InstrumentName string            `json:"instrument_name"`
	SectionName    string            `json:"section_name"`
	Code           string            `json:"code"`
	Name           string            `json:"name"`
	Days           []calendarDayCell `json:"days"`
}

func (s *Server) handleQCMonthlyCalendar(w http.ResponseWriter, r *http.Request) {
	month := normalizeMonth(r.URL.Query().Get("month"))
	tMonth, err := time.Parse("2006-01", month)
	if err != nil {
		writeError(w, http.StatusBadRequest, "月份格式无效")
		return
	}
	daysInMonth := tMonth.AddDate(0, 1, -1).Day()
	instID, _ := strconv.ParseInt(r.URL.Query().Get("instrument_id"), 10, 64)

	itemQuery := `
		SELECT t.id, t.instrument_id, i.name, sec.name, t.code, t.name
		FROM test_items t
		JOIN instruments i ON t.instrument_id = i.id
		JOIN sections sec ON i.section_id = sec.id
		WHERE t.active=1 AND i.active=1`
	var itemArgs []any
	if instID > 0 {
		itemQuery += ` AND t.instrument_id=?`
		itemArgs = append(itemArgs, instID)
	}
	itemQuery += ` ORDER BY sec.sort_order ASC, i.id ASC, t.id ASC`

	iRows, err := s.Store.DB.QueryContext(r.Context(), itemQuery, itemArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items, err := db.CollectRows(iRows, func(rs db.RowScanner) (calendarItemRow, error) {
		var row calendarItemRow
		return row, rs.Scan(&row.TestItemID, &row.InstrumentID, &row.InstrumentName, &row.SectionName, &row.Code, &row.Name)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type cellAgg struct {
		status string
		rank   int
		count  int
	}
	aggMap := make(map[int64]map[int]*cellAgg)
	rankOf := func(st string) int {
		switch st {
		case "out_of_control":
			return 3
		case "warning":
			return 2
		case "in_control":
			return 1
		default:
			return 0
		}
	}

	recQuery := `
		SELECT r.test_item_id, r.measured_at, r.status
		FROM qc_records r
		JOIN test_items t ON r.test_item_id = t.id
		WHERE r.measured_at LIKE ? AND t.active=1`
	recArgs := []any{month + "-%"}
	if instID > 0 {
		recQuery += ` AND t.instrument_id=?`
		recArgs = append(recArgs, instID)
	}
	rRows, err := s.Store.DB.QueryContext(r.Context(), recQuery, recArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type recLight struct {
		itemID int64
		date   string
		status string
	}
	recs, err := db.CollectRows(rRows, func(rs db.RowScanner) (recLight, error) {
		var rl recLight
		return rl, rs.Scan(&rl.itemID, &rl.date, &rl.status)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, rc := range recs {
		if len(rc.date) < 10 {
			continue
		}
		day, dErr := strconv.Atoi(rc.date[8:10])
		if dErr != nil || day < 1 || day > daysInMonth {
			continue
		}
		if aggMap[rc.itemID] == nil {
			aggMap[rc.itemID] = make(map[int]*cellAgg)
		}
		cur := aggMap[rc.itemID][day]
		if cur == nil {
			cur = &cellAgg{status: "in_control", rank: 0}
			aggMap[rc.itemID][day] = cur
		}
		cur.count++
		if rnk := rankOf(rc.status); rnk > cur.rank {
			cur.rank = rnk
			cur.status = rc.status
		}
	}

	for idx := range items {
		days := make([]calendarDayCell, daysInMonth)
		for d := 1; d <= daysInMonth; d++ {
			dateStr := fmt.Sprintf("%s-%02d", month, d)
			cell := calendarDayCell{Day: d, Date: dateStr, Status: "missing", Count: 0}
			if m := aggMap[items[idx].TestItemID]; m != nil {
				if c := m[d]; c != nil {
					cell.Status = c.status
					cell.Count = c.count
				}
			}
			days[d-1] = cell
		}
		items[idx].Days = days
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"month":         month,
		"days_in_month": daysInMonth,
		"rows":          items,
	})
}

// --- 模板化导入 ---

func (s *Server) handleDownloadImportTemplate(w http.ResponseWriter, r *http.Request) {
	data, err := importer.BuildStandardTemplateXLSX()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeXLSXAttachment(w, "室内质控标准导入模板.xlsx", data)
}

func (s *Server) handleListImportTemplates(w http.ResponseWriter, r *http.Request) {
	instIDStr := r.URL.Query().Get("instrument_id")
	query := `SELECT id, name, instrument_id, mapping_json, created_at FROM import_templates`
	var args []any
	if instIDStr != "" {
		if id, err := strconv.ParseInt(instIDStr, 10, 64); err == nil {
			query += ` WHERE instrument_id=?`
			args = append(args, id)
		}
	}
	query += ` ORDER BY id DESC`
	rows, err := s.Store.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (model.ImportTemplate, error) {
		var tpl model.ImportTemplate
		var mJSON string
		if err := rs.Scan(&tpl.ID, &tpl.Name, &tpl.InstrumentID, &mJSON, &tpl.CreatedAt); err != nil {
			return tpl, err
		}
		_ = json.Unmarshal([]byte(mJSON), &tpl.Mapping)
		return tpl, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveImportTemplate(w http.ResponseWriter, r *http.Request) {
	var req model.ImportTemplate
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" || req.InstrumentID <= 0 {
		writeError(w, http.StatusBadRequest, "请填写模板名称和仪器")
		return
	}
	mJSON, _ := json.Marshal(req.Mapping)
	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO import_templates(name, instrument_id, mapping_json) VALUES (?, ?, ?)`,
		strings.TrimSpace(req.Name), req.InstrumentID, string(mJSON))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleDeleteImportTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM import_templates WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	instID, err := strconv.ParseInt(r.FormValue("instrument_id"), 10, 64)
	if err != nil || instID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择目标仪器")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择要上传的 .xlsx 或 .csv 文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	table, err := importer.ParseSpreadsheet(header.Filename, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	mapping := importer.DefaultMapping()
	if mStr := strings.TrimSpace(r.FormValue("mapping_json")); mStr != "" {
		var custom map[string]string
		if err := json.Unmarshal([]byte(mStr), &custom); err == nil {
			mapping = custom
		}
	}

	ctx := r.Context()
	lctx := importer.LookupContext{
		ItemsByCode:   make(map[string]model.TestItem),
		LotsByItemKey: make(map[string]model.QCLot),
		ExistingKeys:  make(map[string]bool),
	}

	itemRows, _ := s.Store.DB.QueryContext(ctx, `SELECT id, code, data_type FROM test_items WHERE instrument_id=? AND active=1`, instID)
	for itemRows.Next() {
		var it model.TestItem
		if err := itemRows.Scan(&it.ID, &it.Code, &it.DataType); err == nil {
			lctx.ItemsByCode[strings.ToUpper(it.Code)] = it
		}
	}
	if itemRows != nil {
		_ = itemRows.Close()
	}

	lotRows, _ := s.Store.DB.QueryContext(ctx, `
		SELECT l.id, l.test_item_id, l.level_name, l.lot_no, l.active
		FROM qc_lots l JOIN test_items t ON l.test_item_id = t.id
		WHERE t.instrument_id=?`, instID)
	for lotRows.Next() {
		var l model.QCLot
		var act int
		if err := lotRows.Scan(&l.ID, &l.TestItemID, &l.LevelName, &l.LotNo, &act); err == nil {
			lctx.LotsByItemKey[fmt.Sprintf("%d|%s|%s", l.TestItemID, l.LevelName, l.LotNo)] = l
			if act != 0 {
				lctx.LotsByItemKey[fmt.Sprintf("%d|%s|", l.TestItemID, l.LevelName)] = l
			}
		}
	}
	if lotRows != nil {
		_ = lotRows.Close()
	}

	recRows, _ := s.Store.DB.QueryContext(ctx, `
		SELECT r.qc_lot_id, r.measured_at, r.batch_no
		FROM qc_records r JOIN test_items t ON r.test_item_id = t.id
		WHERE t.instrument_id=?`, instID)
	for recRows.Next() {
		var lid int64
		var dt string
		var b int
		if err := recRows.Scan(&lid, &dt, &b); err == nil {
			lctx.ExistingKeys[fmt.Sprintf("%d|%s|%d", lid, dt, b)] = true
		}
	}
	if recRows != nil {
		_ = recRows.Close()
	}

	defaultOp := r.FormValue("operator_name")
	preview := importer.MapAndValidate(table, mapping, lctx, defaultOp)

	writeJSON(w, http.StatusOK, map[string]any{
		"headers": table.Headers,
		"mapping": mapping,
		"rows":    preview,
	})
}

func (s *Server) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SkipDuplicates bool                  `json:"skip_duplicates"`
		Rows           []importer.PreviewRow `json:"rows"`
	}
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

	affected := make(map[int64]bool)
	imported := 0
	for _, row := range req.Rows {
		if !row.Valid || (req.SkipDuplicates && row.Duplicate) {
			continue
		}
		var numArg any
		if row.NumericValue != nil {
			numArg = *row.NumericValue
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, operator_name, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.TestItemID, row.QCLotID, row.MeasuredAt, row.BatchNo, row.RunType, row.RawValue, numArg, row.OperatorName, row.Note,
		); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		affected[row.TestItemID] = true
		imported++
	}

	for itemID := range affected {
		if err := db.ReevaluateItemTx(r.Context(), tx, itemID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

// --- 单文件备份与恢复 ---

func (s *Server) handleBackupDownload(w http.ResponseWriter, r *http.Request) {
	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("lis-iqc-backup-%d.db", time.Now().UnixNano()))
	defer func() { _ = os.Remove(tmpFile) }()

	if err := s.Store.BackupTo(r.Context(), tmpFile); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, err := os.ReadFile(tmpFile)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	filename := fmt.Sprintf("lis-iqc-backup-%s.db", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write(data)
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "读取备份文件失败或超出 128MB 上限")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请上传 .db 备份文件")
		return
	}
	defer file.Close()
	if err := s.Store.RestoreFrom(file); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
