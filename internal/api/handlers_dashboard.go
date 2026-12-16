package api

import (
	"database/sql"
	"net/http"
	"time"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/model"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().Format("2006-01-02")

	var instCount, itemCount, todayCount, pendingOOC, todayOOC int
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM instruments WHERE active=1`).Scan(&instCount)
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM test_items WHERE active=1`).Scan(&itemCount)
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at=?`, today).Scan(&todayCount)
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at=? AND status='out_of_control'`, today).Scan(&todayOOC)
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM out_of_control_events WHERE status != 'reviewed'`).Scan(&pendingOOC)

	// 效期预警（批号效期或开瓶/复溶效期，已过期或15天内到期）
	rows, err := s.Store.DB.QueryContext(ctx, `
		SELECT l.id, i.name, t.name, l.level_name, l.lot_no, l.expiry_date, l.opened_at, l.open_stability_days
		FROM qc_lots l
		JOIN test_items t ON l.test_item_id = t.id
		JOIN instruments i ON t.instrument_id = i.id
		WHERE l.active=1 AND (l.expiry_date != '' OR (l.opened_at != '' AND l.open_stability_days > 0))
		ORDER BY l.expiry_date ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	alerts := make([]model.ExpiryAlert, 0)
	nowDate, _ := time.Parse("2006-01-02", today)
	for rows.Next() {
		var a model.ExpiryAlert
		var openedAt string
		var openDays int
		if err := rows.Scan(&a.QCLotID, &a.InstrumentName, &a.TestItemName, &a.LevelName, &a.LotNo, &a.ExpiryDate, &openedAt, &openDays); err != nil {
			continue
		}
		var bestExp time.Time
		hasBest := false
		if a.ExpiryDate != "" {
			if expDate, err := time.Parse("2006-01-02", a.ExpiryDate); err == nil {
				bestExp = expDate
				a.AlertReason = "批号效期"
				hasBest = true
			}
		}
		if openedAt != "" && openDays > 0 {
			if openDate, err := time.Parse("2006-01-02", openedAt); err == nil {
				openExp := openDate.AddDate(0, 0, openDays)
				if !hasBest || openExp.Before(bestExp) {
					bestExp = openExp
					a.ExpiryDate = openExp.Format("2006-01-02")
					a.AlertReason = "开瓶效期"
					hasBest = true
				}
			}
		}
		if !hasBest {
			continue
		}
		daysLeft := int(bestExp.Sub(nowDate).Hours() / 24)
		if daysLeft <= 15 {
			a.DaysLeft = daysLeft
			if daysLeft < 0 {
				a.AlertLevel = "expired"
			} else {
				a.AlertLevel = "expiring"
			}
			alerts = append(alerts, a)
		}
	}

	// 各仪器今日日清进度
	progRows, err := s.Store.DB.QueryContext(ctx, `
		SELECT i.id, s.name, i.name,
		       COUNT(DISTINCT l.id) AS total_lots,
		       COUNT(DISTINCT CASE WHEN r.id IS NOT NULL THEN l.id END) AS done_lots,
		       COUNT(DISTINCT CASE WHEN r.status = 'out_of_control' THEN r.id END) AS ooc_cnt
		FROM instruments i
		JOIN sections s ON i.section_id = s.id
		LEFT JOIN test_items t ON t.instrument_id = i.id AND t.active = 1
		LEFT JOIN qc_lots l ON l.test_item_id = t.id AND l.active = 1
		LEFT JOIN qc_records r ON r.qc_lot_id = l.id AND r.measured_at = ?
		WHERE i.active = 1
		GROUP BY i.id
		ORDER BY s.sort_order ASC, i.id ASC`, today)
	type instProgress struct {
		InstrumentID   int64  `json:"instrument_id"`
		SectionName    string `json:"section_name"`
		InstrumentName string `json:"instrument_name"`
		TotalLots      int    `json:"total_lots"`
		DoneLots       int    `json:"done_lots"`
		OOCCount       int    `json:"ooc_count"`
	}
	progList := make([]instProgress, 0)
	if err == nil {
		for progRows.Next() {
			var p instProgress
			if err := progRows.Scan(&p.InstrumentID, &p.SectionName, &p.InstrumentName, &p.TotalLots, &p.DoneLots, &p.OOCCount); err == nil {
				progList = append(progList, p)
			}
		}
		_ = progRows.Close()
	}

	// 20天暂定靶值满期提醒（单条联表查询全部暂定批号有效记录，消除 N+1）
	provReady := make([]model.ProvisionalReadyAlert, 0)
	provRows, err := s.Store.DB.QueryContext(ctx, `
		SELECT l.id, i.name, t.name, l.level_name, l.lot_no, l.target_mean, l.target_sd,
		       r.id, r.numeric_value, r.status, r.excluded_from_stats
		FROM qc_lots l
		JOIN test_items t ON l.test_item_id = t.id
		JOIN instruments i ON t.instrument_id = i.id
		JOIN qc_records r ON r.qc_lot_id = l.id
		WHERE l.active=1 AND l.is_provisional=1 AND t.data_type IN ('quantitative','sco_cutoff','pcr_ct')
		ORDER BY l.id ASC, r.id ASC`)
	if err == nil {
		candMap := make(map[int64]*model.ProvisionalReadyAlert)
		recsMap := make(map[int64][]model.QCRecord)
		var order []int64
		for provRows.Next() {
			var p model.ProvisionalReadyAlert
			var rec model.QCRecord
			var num sql.NullFloat64
			if err := provRows.Scan(
				&p.QCLotID, &p.InstrumentName, &p.TestItemName, &p.LevelName, &p.LotNo, &p.CurrentMean, &p.CurrentSD,
				&rec.ID, &num, &rec.Status, &rec.ExcludedFromStats,
			); err != nil {
				continue
			}
			if num.Valid {
				v := num.Float64
				rec.NumericValue = &v
			}
			if _, ok := candMap[p.QCLotID]; !ok {
				cp := p
				candMap[p.QCLotID] = &cp
				order = append(order, p.QCLotID)
			}
			recsMap[p.QCLotID] = append(recsMap[p.QCLotID], rec)
		}
		_ = provRows.Close()
		for _, lotID := range order {
			if cum, err := analyzer.CalculateCumulativeTarget(recsMap[lotID]); err == nil && cum.Count >= 20 {
				p := *candMap[lotID]
				p.Count = cum.Count
				p.CumulativeMean = cum.Mean
				p.CumulativeSD = cum.SD
				p.CumulativeCV = cum.CV
				provReady = append(provReady, p)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"instrument_count":    instCount,
		"item_count":          itemCount,
		"today_count":         todayCount,
		"today_ooc_count":     todayOOC,
		"pending_ooc_count":   pendingOOC,
		"expiry_alerts":       alerts,
		"instrument_progress": progList,
		"provisional_ready":   provReady,
	})
}

func (s *Server) handleClearDemo(w http.ResponseWriter, r *http.Request) {
	// 清空前强制留存一份自动备份快照，误操作时可从备份列表一键回滚
	backupFile, _ := s.Store.RunAutoBackup(r.Context(), true)
	if err := s.Store.ClearAllData(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup_file": backupFile})
}

// --- Operators ---

