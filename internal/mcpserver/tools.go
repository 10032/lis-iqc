package mcpserver

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
	"lis-iqc/internal/qcengine"
)

func (q *qcMCP) registerTools(srv *mcp.Server) {
	// 1. get_dashboard_status
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_dashboard_status",
		Description: "获取科室今日质控总览：各仪器日清进度、待处理失控数、效期/开瓶到期预警及满20次暂定靶提醒",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		today := time.Now().Format("2006-01-02")
		var instCnt, itemCnt, todayCnt, todayOOC, pendingOOC int
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM instruments WHERE active=1`).Scan(&instCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM test_items WHERE active=1`).Scan(&itemCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at=?`, today).Scan(&todayCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at=? AND status='out_of_control'`, today).Scan(&todayOOC)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM out_of_control_events WHERE status != 'reviewed'`).Scan(&pendingOOC)

		rows, err := q.store.DB.QueryContext(ctx, `
			SELECT i.id, i.name, COUNT(DISTINCT l.id), COUNT(DISTINCT CASE WHEN r.id IS NOT NULL THEN l.id END)
			FROM instruments i
			LEFT JOIN test_items t ON t.instrument_id=i.id AND t.active=1
			LEFT JOIN qc_lots l ON l.test_item_id=t.id AND l.active=1
			LEFT JOIN qc_records r ON r.qc_lot_id=l.id AND r.measured_at=?
			WHERE i.active=1 GROUP BY i.id ORDER BY i.id ASC`, today)
		prog := make([]map[string]any, 0)
		if err == nil {
			for rows.Next() {
				var id int64
				var name string
				var total, done int
				if rows.Scan(&id, &name, &total, &done) == nil {
					prog = append(prog, map[string]any{
						"instrument_id": id, "instrument_name": name, "total_lots": total, "done_lots": done,
					})
				}
			}
			_ = rows.Close()
		}
		return nil, map[string]any{
			"date": today, "instrument_count": instCnt, "item_count": itemCnt,
			"today_count": todayCnt, "today_ooc_count": todayOOC, "pending_ooc_count": pendingOOC,
			"instrument_progress": prog,
		}, nil
	})

	// 2. get_workbench_pending
	type pendingIn struct {
		InstrumentID int64  `json:"instrument_id" jsonschema:"仪器 ID"`
		Date         string `json:"date,omitempty" jsonschema:"查询日期 YYYY-MM-DD，默认为今日"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_workbench_pending",
		Description: "查询指定仪器在目标日期尚未录入质控的项目与水平清单",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pendingIn) (*mcp.CallToolResult, any, error) {
		d := strings.TrimSpace(in.Date)
		if d == "" {
			d = time.Now().Format("2006-01-02")
		}
		rows, err := q.store.DB.QueryContext(ctx, `
			SELECT t.id, t.code, t.name, l.id, l.level_name, l.lot_no
			FROM test_items t
			JOIN qc_lots l ON l.test_item_id = t.id
			WHERE t.instrument_id = ? AND t.active = 1 AND l.active = 1
			  AND NOT EXISTS (SELECT 1 FROM qc_records r WHERE r.qc_lot_id = l.id AND r.measured_at = ?)
			ORDER BY t.id ASC, l.level_order ASC`, in.InstrumentID, d)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		missing := make([]map[string]any, 0)
		for rows.Next() {
			var tid, lid int64
			var code, name, lvl, lot string
			if rows.Scan(&tid, &code, &name, &lid, &lvl, &lot) == nil {
				missing = append(missing, map[string]any{
					"test_item_id": tid, "code": code, "name": name, "qc_lot_id": lid, "level_name": lvl, "lot_no": lot,
				})
			}
		}
		return nil, map[string]any{"date": d, "instrument_id": in.InstrumentID, "pending_count": len(missing), "pending": missing}, nil
	})

	// 3. list_records
	type listRecIn struct {
		TestItemID int64  `json:"test_item_id" jsonschema:"检验项目 ID"`
		StartDate  string `json:"start_date,omitempty" jsonschema:"起始日期 YYYY-MM-DD"`
		EndDate    string `json:"end_date,omitempty" jsonschema:"结束日期 YYYY-MM-DD"`
		OnlyAbnormal bool `json:"only_abnormal,omitempty" jsonschema:"是否仅返回警告/失控记录"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_records",
		Description: "检索指定检验项目的历史质控记录、Z-score 及 Westgard 触发状态",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listRecIn) (*mcp.CallToolResult, any, error) {
		recs, err := q.store.QueryRecordsByItem(ctx, in.TestItemID, in.StartDate, in.EndDate)
		if err != nil {
			return nil, nil, err
		}
		if in.OnlyAbnormal {
			filtered := make([]model.QCRecord, 0)
			for _, r := range recs {
				if r.Status != model.StatusInControl {
					filtered = append(filtered, r)
				}
			}
			recs = filtered
		}
		if len(recs) > 200 {
			recs = recs[len(recs)-200:]
		}
		return nil, map[string]any{"count": len(recs), "records": recs}, nil
	})

	// 4. list_qc_events
	type listEvIn struct {
		InstrumentID int64 `json:"instrument_id" jsonschema:"仪器 ID"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_qc_events",
		Description: "查询仪器校准、更换试剂批号、维护保养等质量事件记录",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listEvIn) (*mcp.CallToolResult, any, error) {
		rows, err := q.store.DB.QueryContext(ctx, `
			SELECT id, instrument_id, test_item_id, event_date, event_type, note, operator_name
			FROM qc_events WHERE instrument_id=? ORDER BY event_date DESC, id DESC LIMIT 50`, in.InstrumentID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]model.QCEvent, 0)
		for rows.Next() {
			var ev model.QCEvent
			if rows.Scan(&ev.ID, &ev.InstrumentID, &ev.TestItemID, &ev.EventDate, &ev.EventType, &ev.Note, &ev.OperatorName) == nil {
				out = append(out, ev)
			}
		}
		return nil, map[string]any{"events": out}, nil
	})

	// 5. analyze_item_performance
	type analyzeIn struct {
		TestItemID int64  `json:"test_item_id" jsonschema:"检验项目 ID"`
		StartDate  string `json:"start_date,omitempty" jsonschema:"起始日期 YYYY-MM-DD"`
		EndDate    string `json:"end_date,omitempty" jsonschema:"结束日期 YYYY-MM-DD"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "analyze_item_performance",
		Description: "分析检验项目各在用批号的均值、SD、CV%、Bias%、Sigma 度量与推荐 Westgard 规则方案",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in analyzeIn) (*mcp.CallToolResult, any, error) {
		it, err := q.loadItem(ctx, in.TestItemID)
		if err != nil {
			return nil, nil, err
		}
		lots, _ := q.store.QueryLotsByItem(ctx, in.TestItemID)
		recs, _ := q.store.QueryRecordsByItem(ctx, in.TestItemID, in.StartDate, in.EndDate)
		byLot := make(map[int64][]model.QCRecord)
		for _, r := range recs {
			byLot[r.QCLotID] = append(byLot[r.QCLotID], r)
		}
		results := make([]map[string]any, 0)
		for _, l := range lots {
			if !l.Active && len(byLot[l.ID]) == 0 {
				continue
			}
			st := analyzer.ComputeLotStats(it, l, byLot[l.ID])
			var sigmaRec any
			if st.Sigma != nil {
				sigmaRec = qcengine.RecommendBySigma(*st.Sigma)
			}
			results = append(results, map[string]any{"stats": st, "sigma_recommendation": sigmaRec})
		}
		return nil, map[string]any{"item": it, "levels": results}, nil
	})

	// 6. detect_ewma_shift
	type ewmaIn struct {
		TestItemID int64   `json:"test_item_id" jsonschema:"检验项目 ID"`
		Lambda     float64 `json:"lambda,omitempty" jsonschema:"平滑系数 0.05~0.5，默认 0.2"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "detect_ewma_shift",
		Description: "对检验项目执行 EWMA 指数加权移动平均微偏移探测，捕捉尚未触发 1-2s 的微小系统漂移",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ewmaIn) (*mcp.CallToolResult, any, error) {
		lambda := in.Lambda
		if lambda <= 0 || lambda > 1 {
			lambda = 0.2
		}
		lots, _ := q.store.QueryLotsByItem(ctx, in.TestItemID)
		recs, _ := q.store.QueryRecordsByItem(ctx, in.TestItemID, "", "")
		out := make([]map[string]any, 0)
		for _, l := range lots {
			if !l.Active || l.TargetSD <= 0 {
				continue
			}
			var pts []qcengine.RecordPoint
			for _, r := range recs {
				if r.QCLotID != l.ID || r.ExcludedFromStats || r.NumericValue == nil {
					continue
				}
				pts = append(pts, qcengine.RecordPoint{
					RecordID: r.ID, LotID: l.ID, MeasuredAt: r.MeasuredAt, BatchNo: r.BatchNo,
					ZScore: (*r.NumericValue - l.TargetMean) / l.TargetSD,
				})
			}
			ewmaPts := qcengine.ComputeEWMA(pts, lambda, 2.7)
			if len(ewmaPts) > 30 {
				ewmaPts = ewmaPts[len(ewmaPts)-30:]
			}
			alerts := 0
			for _, p := range ewmaPts {
				if p.Alert {
					alerts++
				}
			}
			out = append(out, map[string]any{
				"level_name": l.LevelName, "lot_no": l.LotNo, "recent_alert_count": alerts, "recent_points": ewmaPts,
			})
		}
		return nil, map[string]any{"test_item_id": in.TestItemID, "lambda": lambda, "levels": out}, nil
	})

	// 7. evaluate_long_term_mu
	type muIn struct {
		TestItemID int64   `json:"test_item_id" jsonschema:"检验项目 ID"`
		Months     int     `json:"months,omitempty" jsonschema:"统计近几个月，默认 6"`
		UCal       float64 `json:"ucal,omitempty" jsonschema:"校准品不确定度 (%)，默认 0"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "evaluate_long_term_mu",
		Description: "按 ISO/TS 20914 评估项目长期室内不精密度 uRw 与扩展测量不确定度 U (k=2)",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in muIn) (*mcp.CallToolResult, any, error) {
		months := in.Months
		if months <= 0 {
			months = 6
		}
		startDate := time.Now().AddDate(0, -months, 0).Format("2006-01-02")
		it, err := q.loadItem(ctx, in.TestItemID)
		if err != nil {
			return nil, nil, err
		}
		lots, _ := q.store.QueryLotsByItem(ctx, in.TestItemID)
		recs, _ := q.store.QueryRecordsByItem(ctx, in.TestItemID, startDate, "")
		byLot := make(map[int64][]model.QCRecord)
		for _, r := range recs {
			byLot[r.QCLotID] = append(byLot[r.QCLotID], r)
		}
		levels := make([]map[string]any, 0)
		for _, l := range lots {
			if !l.Active && len(byLot[l.ID]) == 0 {
				continue
			}
			st := analyzer.ComputeLotStats(it, l, byLot[l.ID])
			if st.CVPercent == nil {
				continue
			}
			uc := math.Sqrt((*st.CVPercent)*(*st.CVPercent) + in.UCal*in.UCal)
			levels = append(levels, map[string]any{
				"level_name": l.LevelName, "lot_no": l.LotNo, "valid_count": st.ValidCount,
				"u_rw_percent": *st.CVPercent, "u_cal_percent": in.UCal,
				"combined_u": math.Round(uc*100) / 100, "expanded_u": math.Round(2*uc*100) / 100,
			})
		}
		return nil, map[string]any{"test_item_id": in.TestItemID, "months_window": months, "levels": levels}, nil
	})

	// 8. compare_cross_instruments
	type crossIn struct {
		Code      string `json:"code" jsonschema:"检验项目代码，如 GLU、ALT"`
		StartDate string `json:"start_date,omitempty" jsonschema:"起始日期 YYYY-MM-DD"`
		EndDate   string `json:"end_date,omitempty" jsonschema:"结束日期 YYYY-MM-DD"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "compare_cross_instruments",
		Description: "按项目代码跨仪器比对同项目在不同分析仪间的均值、CV%、Bias% 一致性",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in crossIn) (*mcp.CallToolResult, any, error) {
		code := strings.ToUpper(strings.TrimSpace(in.Code))
		rows, err := q.store.DB.QueryContext(ctx, `
			SELECT t.id, t.instrument_id, t.code, t.name, t.unit, t.data_type, t.allowed_cv, t.tea_percent,
			       t.qual_options_json, t.semi_levels_json, t.semi_tolerance, t.rules_json, t.include_cross_level, t.active, i.name
			FROM test_items t JOIN instruments i ON t.instrument_id=i.id
			WHERE t.active=1 AND i.active=1 AND upper(t.code)=? ORDER BY i.id ASC`, code)
		if err != nil {
			return nil, nil, err
		}
		type hit struct {
			instName string
			item     model.TestItem
		}
		var hits []hit
		for rows.Next() {
			var it model.TestItem
			var qj, sj, rj, iname string
			var cInt, aInt int
			if rows.Scan(&it.ID, &it.InstrumentID, &it.Code, &it.Name, &it.Unit, &it.DataType, &it.AllowedCV, &it.TEaPercent,
				&qj, &sj, &it.SemiTolerance, &rj, &cInt, &aInt, &iname) == nil {
				hits = append(hits, hit{instName: iname, item: it})
			}
		}
		_ = rows.Close()
		series := make([]map[string]any, 0, len(hits))
		for _, h := range hits {
			lots, _ := q.store.QueryLotsByItem(ctx, h.item.ID)
			recs, _ := q.store.QueryRecordsByItem(ctx, h.item.ID, in.StartDate, in.EndDate)
			byLot := make(map[int64][]model.QCRecord)
			for _, r := range recs {
				byLot[r.QCLotID] = append(byLot[r.QCLotID], r)
			}
			var ls []model.LotStats
			for _, l := range lots {
				if l.Active || len(byLot[l.ID]) > 0 {
					ls = append(ls, analyzer.ComputeLotStats(h.item, l, byLot[l.ID]))
				}
			}
			series = append(series, map[string]any{"instrument_name": h.instName, "test_item_id": h.item.ID, "lot_stats": ls})
		}
		return nil, map[string]any{"code": code, "instruments": series}, nil
	})

	// 9. compare_lot_crossover
	type crossLotIn struct {
		OldLotID int64 `json:"old_lot_id" jsonschema:"旧批号 ID"`
		NewLotID int64 `json:"new_lot_id" jsonschema:"新批号 ID"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "compare_lot_crossover",
		Description: "对同项目新旧两个质控批号执行平行比对（Welch t 检验 + F 检验）",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in crossLotIn) (*mcp.CallToolResult, any, error) {
		loadVals := func(lotID int64) ([]float64, error) {
			rows, err := q.store.DB.QueryContext(ctx, `
				SELECT numeric_value FROM qc_records WHERE qc_lot_id=? AND excluded_from_stats=0 AND numeric_value IS NOT NULL ORDER BY measured_at ASC, id ASC`, lotID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var vals []float64
			for rows.Next() {
				var v float64
				if rows.Scan(&v) == nil {
					vals = append(vals, v)
				}
			}
			return vals, nil
		}
		oldVals, err := loadVals(in.OldLotID)
		if err != nil {
			return nil, nil, err
		}
		newVals, err := loadVals(in.NewLotID)
		if err != nil {
			return nil, nil, err
		}
		return nil, qcengine.ParallelLotCompare(oldVals, newVals), nil
	})

	// 10. submit_qc_records (write)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "submit_qc_records",
		Description: "【写操作】提交一条或多条室内质控测定值，实时返回 Westgard 多规则判读结果与异常证据链",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in db.BatchInsertInput) (*mcp.CallToolResult, any, error) {
		if err := q.requireScope("write"); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.OperatorName) == "" {
			in.OperatorName = "AI-MCP"
		}
		recs, err := q.store.BatchInsertRecords(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"inserted": len(recs), "records": recs}, nil
	})

	// 11. calculate_grubbs_target (read; apply=true requires admin)
	type grubbsIn struct {
		QCLotID int64 `json:"qc_lot_id" jsonschema:"质控批号 ID"`
		Apply   bool  `json:"apply,omitempty" jsonschema:"是否直接将试算靶值应用转正（需 admin 权限）"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "calculate_grubbs_target",
		Description: "使用 Grubbs 检验剔除离群值后试算暂定批号累积靶值与 SD；设置 apply=true 可直接转正定靶",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in grubbsIn) (*mcp.CallToolResult, any, error) {
		rows, err := q.store.DB.QueryContext(ctx, `
			SELECT numeric_value FROM qc_records WHERE qc_lot_id=? AND excluded_from_stats=0 AND numeric_value IS NOT NULL ORDER BY measured_at ASC, id ASC`, in.QCLotID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		var vals []float64
		for rows.Next() {
			var v float64
			if rows.Scan(&v) == nil {
				vals = append(vals, v)
			}
		}
		res := qcengine.GrubbsOutliers(vals, 0.05)
		if in.Apply {
			if err := q.requireScope("admin"); err != nil {
				return nil, nil, err
			}
			if res.CleanCount < 2 || res.SD <= 0 {
				return nil, nil, fmt.Errorf("有效记录不足，无法直接定靶")
			}
			if err := q.store.ApplyLotTarget(ctx, in.QCLotID, res.Mean, res.SD, "AI-MCP", "Grubbs 剔除离群值一键转正"); err != nil {
				return nil, nil, err
			}
		}
		return nil, map[string]any{"applied": in.Apply, "grubbs": res}, nil
	})

	// 12. log_instrument_event (write)
	type logEvIn struct {
		InstrumentID int64  `json:"instrument_id" jsonschema:"仪器 ID"`
		TestItemID   *int64 `json:"test_item_id,omitempty" jsonschema:"关联项目 ID（可选）"`
		EventDate    string `json:"event_date" jsonschema:"事件日期 YYYY-MM-DD"`
		EventType    string `json:"event_type" jsonschema:"事件类型：校准 / 换试剂 / 维护 / 质控品换批"`
		Note         string `json:"note" jsonschema:"事件说明"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "log_instrument_event",
		Description: "【写操作】登记仪器校准、更换试剂批号或维护保养事件，用于 L-J 图时间轴标记",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in logEvIn) (*mcp.CallToolResult, any, error) {
		if err := q.requireScope("write"); err != nil {
			return nil, nil, err
		}
		res, err := q.store.DB.ExecContext(ctx, `
			INSERT INTO qc_events(instrument_id, test_item_id, event_date, event_type, note, operator_name)
			VALUES (?, ?, ?, ?, ?, 'AI-MCP')`,
			in.InstrumentID, in.TestItemID, strings.TrimSpace(in.EventDate), strings.TrimSpace(in.EventType), strings.TrimSpace(in.Note))
		if err != nil {
			return nil, nil, err
		}
		id, _ := res.LastInsertId()
		return nil, map[string]any{"id": id, "ok": true}, nil
	})

	// 13. handle_ooc_and_retest (read list if action=list, write if handle/retest)
	type oocToolIn struct {
		Action              string `json:"action" jsonschema:"动作：list（查询失控与诊断）/ handle（填写处理与患者影响）/ retest（补录复测）"`
		Status              string `json:"status,omitempty" jsonschema:"当 action 为 list 时可选过滤 pending / handled / reviewed"`
		EventID             int64  `json:"event_id,omitempty" jsonschema:"当 action 为 handle 或 retest 时必填失控事件 ID"`
		CauseCategory       string `json:"cause_category,omitempty" jsonschema:"失控原因分类"`
		CauseDetail         string `json:"cause_detail,omitempty" jsonschema:"原因详情"`
		CorrectiveAction    string `json:"corrective_action,omitempty" jsonschema:"纠正与预防措施"`
		PatientImpactScope  string `json:"patient_impact_scope,omitempty" jsonschema:"患者结果影响范围"`
		PatientImpactAction string `json:"patient_impact_action,omitempty" jsonschema:"患者样本处置措施"`
		ExcludedFromStats   bool   `json:"excluded_from_stats,omitempty" jsonschema:"是否从统计剔除"`
		RetestRawValue      string `json:"retest_raw_value,omitempty" jsonschema:"当 action 为 retest 时必填复测值"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "handle_ooc_and_retest",
		Description: "查询失控事件与离线自动诊断建议，或提交原因措施/患者影响 Look-back/补录复测值",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in oocToolIn) (*mcp.CallToolResult, any, error) {
		switch in.Action {
		case "list", "":
			sqlStr := db.OOCEventSelectSQL + ` WHERE 1=1`
			var args []any
			if in.Status != "" {
				sqlStr += ` AND e.status = ?`
				args = append(args, in.Status)
			}
			sqlStr += ` ORDER BY r.measured_at DESC, e.id DESC LIMIT 50`
			rows, err := q.store.DB.QueryContext(ctx, sqlStr, args...)
			if err != nil {
				return nil, nil, err
			}
			defer rows.Close()
			evs := make([]model.OutOfControlEvent, 0)
			for rows.Next() {
				if ev, err := db.ScanOOCEvent(rows); err == nil {
					evs = append(evs, ev)
				}
			}
			return nil, map[string]any{"events": evs}, nil
		case "handle":
			if err := q.requireScope("write"); err != nil {
				return nil, nil, err
			}
			if err := q.store.HandleOOCEvent(ctx, in.EventID, db.HandleOOCInput{
				CauseCategory: in.CauseCategory, CauseDetail: in.CauseDetail, CorrectiveAction: in.CorrectiveAction,
				PatientImpactScope: in.PatientImpactScope, PatientImpactAction: in.PatientImpactAction,
				ExcludedFromStats: in.ExcludedFromStats, HandlerName: "AI-MCP",
			}); err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{"ok": true, "event_id": in.EventID}, nil
		case "retest":
			if err := q.requireScope("write"); err != nil {
				return nil, nil, err
			}
			rec, err := q.store.RetestOOCEvent(ctx, in.EventID, in.RetestRawValue, "AI-MCP", "MCP 补录复测")
			if err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{"ok": true, "retest_record": rec}, nil
		default:
			return nil, nil, fmt.Errorf("未知 action: %s", in.Action)
		}
	})

	// 14. generate_monthly_report
	type reportIn struct {
		InstrumentID int64  `json:"instrument_id" jsonschema:"仪器 ID"`
		Month        string `json:"month" jsonschema:"月份 YYYY-MM"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "generate_monthly_report",
		Description: "生成指定仪器在目标月份的质控统计汇总表与文字版月度质量分析总结",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in reportIn) (*mcp.CallToolResult, any, error) {
		sum, err := q.store.BuildMonthlySummary(ctx, in.InstrumentID, in.Month)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{
			"month": sum.Month, "instrument_name": sum.InstrumentName, "stats": sum.Stats, "narrative": sum.Narrative,
		}, nil
	})
}

func (q *qcMCP) loadItem(ctx context.Context, itemID int64) (model.TestItem, error) {
	row := q.store.DB.QueryRowContext(ctx, `SELECT `+db.TestItemSelectCols+` FROM test_items WHERE id = ?`, itemID)
	return db.ScanTestItem(row)
}
