package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
	"lis-iqc/internal/qcengine"
	"lis-iqc/internal/report"
)

func (s *Server) registerV2Routes() {
	cfg := huma.DefaultConfig("LIS-IQC V2 Clinical Quality API", "2.0.0")
	cfg.OpenAPIPath = "/api/v2/openapi"
	cfg.DocsPath = "/api/v2/docs"
	cfg.SchemasPath = "/api/v2/schemas"
	hapi := humago.New(s.Mux, cfg)

	huma.Get(hapi, "/api/v2/analysis/findings", s.v2AnalysisFindings)
	huma.Get(hapi, "/api/v2/items/{id}/ewma", s.v2ItemEWMA)
	huma.Get(hapi, "/api/v2/items/{id}/long-term-mu", s.v2ItemLongTermMU)
	huma.Get(hapi, "/api/v2/items/cross-compare", s.v2CrossInstrumentCompare)
	huma.Post(hapi, "/api/v2/items/{id}/risk-design", s.v2ItemRiskDesign)
	huma.Post(hapi, "/api/v2/lots/parallel-compare", s.v2ParallelCompare)
	huma.Get(hapi, "/api/v2/lots/{id}/grubbs-target", s.v2GrubbsTarget)
	huma.Get(hapi, "/api/v2/reports/snapshots", s.v2ListReportSnapshots)
	huma.Post(hapi, "/api/v2/reports/snapshots/draft", s.v2CreateOrRefreshDraft)
	huma.Post(hapi, "/api/v2/reports/snapshots/{id}/lock", s.v2LockReportSnapshot)
	huma.Get(hapi, "/api/v2/ooc-events/{id}/report", s.v2SingleOOCReport)
	s.registerV2PublicRoutes(hapi)
}

type FindingsInput struct {
	StartDate    string `query:"start_date"`
	EndDate      string `query:"end_date"`
	InstrumentID int64  `query:"instrument_id"`
	TestItemID   int64  `query:"test_item_id"`
	Limit        int    `query:"limit" default:"50"`
}

type FindingsResponse struct {
	Body struct {
		StartDate   string           `json:"start_date"`
		EndDate     string           `json:"end_date"`
		Findings    []report.Finding `json:"findings"`
		TopFindings []report.Finding `json:"top_findings"`
		Suggestions []string         `json:"suggestions"`
	}
}

func (s *Server) v2AnalysisFindings(ctx context.Context, in *FindingsInput) (*FindingsResponse, error) {
	now := time.Now()
	endDate := in.EndDate
	if endDate == "" {
		endDate = now.Format("2006-01-02")
	}
	startDate := in.StartDate
	if startDate == "" {
		startDate = now.Format("2006-01") + "-01"
	}

	ds, err := s.buildAnalysisDataset(ctx, startDate, endDate, in.InstrumentID, in.TestItemID)
	if err != nil {
		return nil, huma.Error500InternalServerError("构建分析数据集失败", err)
	}
	findings := report.Analyze(ds)
	if findings == nil {
		findings = []report.Finding{}
	}
	top := report.TopFindings(findings, 5)
	if top == nil {
		top = []report.Finding{}
	}
	sugs := report.UniqueSuggestions(findings)
	if sugs == nil {
		sugs = []string{}
	}
	if in.Limit > 0 && len(findings) > in.Limit {
		findings = findings[:in.Limit]
	}

	resp := &FindingsResponse{}
	resp.Body.StartDate = startDate
	resp.Body.EndDate = endDate
	resp.Body.Findings = findings
	resp.Body.TopFindings = top
	resp.Body.Suggestions = sugs
	return resp, nil
}


type ItemEWMAInput struct {
	ID        int64   `path:"id"`
	StartDate string  `query:"start_date"`
	EndDate   string  `query:"end_date"`
	Lambda    float64 `query:"lambda" default:"0.2"`
	L         float64 `query:"l" default:"2.7"`
}

type LevelEWMA struct {
	QCLotID   int64                `json:"qc_lot_id"`
	LevelName string               `json:"level_name"`
	LotNo     string               `json:"lot_no"`
	Points    []qcengine.EWMAPoint `json:"points"`
}

type ItemEWMAResponse struct {
	Body struct {
		TestItemID int64       `json:"test_item_id"`
		Levels     []LevelEWMA `json:"levels"`
	}
}

func (s *Server) v2ItemEWMA(ctx context.Context, in *ItemEWMAInput) (*ItemEWMAResponse, error) {
	query := `
		SELECT r.id, r.qc_lot_id, r.measured_at, r.batch_no, r.z_score, r.excluded_from_stats, l.level_name, l.lot_no
		FROM qc_records r
		JOIN qc_lots l ON r.qc_lot_id = l.id
		WHERE r.test_item_id = ? AND r.z_score IS NOT NULL`
	args := []any{in.ID}
	if in.StartDate != "" {
		query += ` AND r.measured_at >= ?`
		args = append(args, in.StartDate)
	}
	if in.EndDate != "" {
		query += ` AND r.measured_at <= ?`
		args = append(args, in.EndDate)
	}
	query += ` ORDER BY r.measured_at ASC, r.batch_no ASC, r.id ASC`

	rows, err := s.Store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询记录失败", err)
	}
	defer rows.Close()

	type lotBuf struct {
		lotID int64
		level string
		lotNo string
		pts   []qcengine.RecordPoint
	}
	order := make([]int64, 0)
	byLot := make(map[int64]*lotBuf)
	for rows.Next() {
		var id, lotID int64
		var dt, lvl, lotNo string
		var batch, excl int
		var z float64
		if err := rows.Scan(&id, &lotID, &dt, &batch, &z, &excl, &lvl, &lotNo); err != nil {
			continue
		}
		if _, ok := byLot[lotID]; !ok {
			byLot[lotID] = &lotBuf{lotID: lotID, level: lvl, lotNo: lotNo}
			order = append(order, lotID)
		}
		byLot[lotID].pts = append(byLot[lotID].pts, qcengine.RecordPoint{
			RecordID:   id,
			LotID:      lotID,
			MeasuredAt: dt,
			BatchNo:    batch,
			ZScore:     z,
			Excluded:   excl != 0,
		})
	}

	levels := make([]LevelEWMA, 0, len(order))
	for _, lid := range order {
		b := byLot[lid]
		levels = append(levels, LevelEWMA{
			QCLotID:   b.lotID,
			LevelName: b.level,
			LotNo:     b.lotNo,
			Points:    qcengine.ComputeEWMA(b.pts, in.Lambda, in.L),
		})
	}

	resp := &ItemEWMAResponse{}
	resp.Body.TestItemID = in.ID
	resp.Body.Levels = levels
	return resp, nil
}

type RiskDesignInput struct {
	ID   int64 `path:"id"`
	Body struct {
		DailyPatientCount int     `json:"daily_patient_count"`
		TargetMaxENuf     float64 `json:"target_max_enuf"`
		SigmaOverride     float64 `json:"sigma_override,omitempty"`
	}
}

type RiskDesignResponse struct {
	Body qcengine.RiskDesignResult
}

func (s *Server) v2ItemRiskDesign(ctx context.Context, in *RiskDesignInput) (*RiskDesignResponse, error) {
	tx, err := s.Store.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, huma.Error500InternalServerError("开启事务失败", err)
	}
	item, err := db.LoadTestItemTx(ctx, tx, in.ID)
	_ = tx.Rollback()
	if err != nil {
		return nil, huma.Error404NotFound("项目不存在")
	}

	daily := in.Body.DailyPatientCount
	target := in.Body.TargetMaxENuf
	if daily <= 0 || target <= 0 {
		var savedDaily int
		var savedTarget float64
		if err := s.Store.DB.QueryRowContext(ctx, `SELECT daily_patient_count, target_max_enuf FROM qc_risk_configs WHERE test_item_id = ?`, in.ID).Scan(&savedDaily, &savedTarget); err == nil {
			if daily <= 0 {
				daily = savedDaily
			}
			if target <= 0 {
				target = savedTarget
			}
		}
	}
	if daily <= 0 {
		daily = 200
	}
	if target <= 0 {
		target = 1.0
	}
	_, _ = s.Store.DB.ExecContext(ctx, `
		INSERT INTO qc_risk_configs(test_item_id, daily_patient_count, target_max_enuf, updated_at)
		VALUES (?, ?, ?, datetime('now','localtime'))
		ON CONFLICT(test_item_id) DO UPDATE SET daily_patient_count=excluded.daily_patient_count, target_max_enuf=excluded.target_max_enuf, updated_at=datetime('now','localtime')`,
		in.ID, daily, target)

	sigma := in.Body.SigmaOverride
	nLevels := 0
	lots, _ := s.Store.QueryLotsByItem(ctx, in.ID)
	for _, l := range lots {
		if l.Active {
			nLevels++
		}
	}
	if nLevels == 0 {
		nLevels = 2
	}
	if sigma <= 0 {
		recs, _ := s.Store.QueryRecordsByItem(ctx, in.ID, "", "")
		minSig := 99.0
		for _, l := range lots {
			if !l.Active {
				continue
			}
			st := analyzer.ComputeLotStats(item, l, recs)
			if st.Sigma != nil && *st.Sigma < minSig {
				minSig = *st.Sigma
			}
		}
		if minSig < 90.0 {
			sigma = minSig
		} else {
			sigma = 5.0
		}
	}

	specs := qcengine.SpecsFromConfig(item.Rules, item.IncludeCrossLevel)
	res := qcengine.ComputeRiskDesign(sigma, daily, target, specs, nLevels)
	return &RiskDesignResponse{Body: res}, nil
}

type ParallelCompareInput struct {
	Body struct {
		OldLotID  int64     `json:"old_lot_id,omitempty"`
		NewLotID  int64     `json:"new_lot_id,omitempty"`
		OldValues []float64 `json:"old_values,omitempty"`
		NewValues []float64 `json:"new_values,omitempty"`
	}
}

type ParallelCompareResponse struct {
	Body qcengine.LotCompareResult
}

func (s *Server) v2ParallelCompare(ctx context.Context, in *ParallelCompareInput) (*ParallelCompareResponse, error) {
	oldVals := in.Body.OldValues
	newVals := in.Body.NewValues

	loadLotVals := func(lotID int64) []float64 {
		rows, err := s.Store.DB.QueryContext(ctx, `
			SELECT numeric_value FROM qc_records
			WHERE qc_lot_id = ? AND numeric_value IS NOT NULL AND excluded_from_stats = 0
			ORDER BY measured_at DESC, id DESC LIMIT 20`, lotID)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var vals []float64
		for rows.Next() {
			var v float64
			if rows.Scan(&v) == nil {
				vals = append(vals, v)
			}
		}
		return vals
	}
	if len(oldVals) == 0 && in.Body.OldLotID > 0 {
		oldVals = loadLotVals(in.Body.OldLotID)
	}
	if len(newVals) == 0 && in.Body.NewLotID > 0 {
		newVals = loadLotVals(in.Body.NewLotID)
	}
	res := qcengine.ParallelLotCompare(oldVals, newVals)
	return &ParallelCompareResponse{Body: res}, nil
}

type GrubbsTargetInput struct {
	ID    int64   `path:"id"`
	Alpha float64 `query:"alpha" default:"0.05"`
}

type GrubbsTargetResponse struct {
	Body qcengine.GrubbsResult
}

func (s *Server) v2GrubbsTarget(ctx context.Context, in *GrubbsTargetInput) (*GrubbsTargetResponse, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `
		SELECT numeric_value FROM qc_records
		WHERE qc_lot_id = ? AND numeric_value IS NOT NULL AND excluded_from_stats = 0
		ORDER BY measured_at ASC, batch_no ASC, id ASC`, in.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询批号数据失败", err)
	}
	defer rows.Close()
	var vals []float64
	for rows.Next() {
		var v float64
		if rows.Scan(&v) == nil {
			vals = append(vals, v)
		}
	}
	if len(vals) < 3 {
		return nil, huma.Error400BadRequest("该批号有效数值记录不足 3 条，无法执行 Grubbs 离群值检验")
	}
	return &GrubbsTargetResponse{Body: qcengine.GrubbsOutliers(vals, in.Alpha)}, nil
}

type ReportSnapshot struct {
	ID             int64                 `json:"id"`
	InstrumentID   int64                 `json:"instrument_id"`
	InstrumentName string                `json:"instrument_name"`
	Month          string                `json:"month"`
	Status         string                `json:"status"`
	LockedBy       string                `json:"locked_by"`
	LockedAt       string                `json:"locked_at"`
	UpdatedAt      string                `json:"updated_at"`
	Payload        ReportSnapshotPayload `json:"payload"`
}

type LotMURow struct {
	TestItemCode string  `json:"test_item_code"`
	TestItemName string  `json:"test_item_name"`
	LevelName    string  `json:"level_name"`
	CVPercent    float64 `json:"cv_percent"`
	BiasPercent  float64 `json:"bias_percent"`
	ExpandedU    float64 `json:"expanded_u"`
}

type ReportSnapshotPayload struct {
	Summary     string           `json:"summary"`
	Findings    []report.Finding `json:"findings"`
	Suggestions []string         `json:"suggestions"`
	MUList      []LotMURow       `json:"mu_list"`
}

type ListSnapshotsInput struct {
	InstrumentID int64  `query:"instrument_id"`
	Month        string `query:"month"`
}

type ListSnapshotsResponse struct {
	Body []ReportSnapshot
}

func (s *Server) v2ListReportSnapshots(ctx context.Context, in *ListSnapshotsInput) (*ListSnapshotsResponse, error) {
	query := `
		SELECT ms.id, ms.instrument_id, COALESCE(i.name, '全科室汇总'), ms.month, ms.status,
		       ms.payload_json, ms.locked_by, ms.locked_at, ms.updated_at
		FROM monthly_report_snapshots ms
		LEFT JOIN instruments i ON ms.instrument_id = i.id
		WHERE 1=1`
	var args []any
	if in.InstrumentID > 0 {
		query += ` AND ms.instrument_id = ?`
		args = append(args, in.InstrumentID)
	}
	if in.Month != "" {
		query += ` AND ms.month = ?`
		args = append(args, in.Month)
	}
	query += ` ORDER BY ms.month DESC, ms.instrument_id ASC`

	rows, err := s.Store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询快照失败", err)
	}
	defer rows.Close()

	out := make([]ReportSnapshot, 0)
	for rows.Next() {
		var sn ReportSnapshot
		var rawPayload string
		if err := rows.Scan(&sn.ID, &sn.InstrumentID, &sn.InstrumentName, &sn.Month, &sn.Status, &rawPayload, &sn.LockedBy, &sn.LockedAt, &sn.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal([]byte(rawPayload), &sn.Payload)
		out = append(out, sn)
	}
	return &ListSnapshotsResponse{Body: out}, nil
}

type DraftSnapshotInput struct {
	Body struct {
		InstrumentID int64  `json:"instrument_id"`
		Month        string `json:"month"`
	}
}

type SnapshotResponse struct {
	Body ReportSnapshot
}

func (s *Server) v2CreateOrRefreshDraft(ctx context.Context, in *DraftSnapshotInput) (*SnapshotResponse, error) {
	month := in.Body.Month
	if len(month) != 7 {
		month = time.Now().Format("2006-01")
	}
	sn, err := s.generateOrLoadSnapshot(ctx, in.Body.InstrumentID, month, false)
	if err != nil {
		return nil, huma.Error500InternalServerError("生成月报草稿失败", err)
	}
	return &SnapshotResponse{Body: sn}, nil
}

type LockSnapshotInput struct {
	ID   int64 `path:"id"`
	Body struct {
		ReviewerName string `json:"reviewer_name"`
		ReviewerPin  string `json:"reviewer_pin,omitempty"`
	}
}

func (s *Server) v2LockReportSnapshot(ctx context.Context, in *LockSnapshotInput) (*SnapshotResponse, error) {
	reviewer := in.Body.ReviewerName
	if reviewer == "" {
		reviewer = "审核组长"
	}
	if err := s.Store.VerifyReviewerPin(ctx, reviewer, in.Body.ReviewerPin); err != nil {
		return nil, huma.Error403Forbidden(err.Error())
	}
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	if _, err := s.Store.DB.ExecContext(ctx, `
		UPDATE monthly_report_snapshots
		SET status = 'locked', locked_by = ?, locked_at = ?, updated_at = ?
		WHERE id = ?`, reviewer, nowStr, nowStr, in.ID); err != nil {
		return nil, huma.Error500InternalServerError("锁定月报失败", err)
	}
	var sn ReportSnapshot
	var rawPayload string
	err := s.Store.DB.QueryRowContext(ctx, `
		SELECT ms.id, ms.instrument_id, COALESCE(i.name, '全科室汇总'), ms.month, ms.status,
		       ms.payload_json, ms.locked_by, ms.locked_at, ms.updated_at
		FROM monthly_report_snapshots ms
		LEFT JOIN instruments i ON ms.instrument_id = i.id
		WHERE ms.id = ?`, in.ID).Scan(&sn.ID, &sn.InstrumentID, &sn.InstrumentName, &sn.Month, &sn.Status, &rawPayload, &sn.LockedBy, &sn.LockedAt, &sn.UpdatedAt)
	if err != nil {
		return nil, huma.Error404NotFound("快照不存在")
	}
	_ = json.Unmarshal([]byte(rawPayload), &sn.Payload)
	return &SnapshotResponse{Body: sn}, nil
}

// EnsureLastMonthDraftSnapshots 启动时自动检查上个月是否存在快照，若无且有记录则自动生成草稿。
func (s *Server) EnsureLastMonthDraftSnapshots(ctx context.Context) {
	lastMonth := time.Now().AddDate(0, -1, 0).Format("2006-01")
	var cnt int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at LIKE ?`, lastMonth+"%").Scan(&cnt); err != nil || cnt == 0 {
		return
	}
	var existing int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM monthly_report_snapshots WHERE month = ? AND instrument_id = 0`, lastMonth).Scan(&existing); err == nil && existing == 0 {
		_, _ = s.generateOrLoadSnapshot(ctx, 0, lastMonth, false)
	}
}

func (s *Server) generateOrLoadSnapshot(ctx context.Context, instID int64, month string, forceOverwriteLocked bool) (ReportSnapshot, error) {
	var existing ReportSnapshot
	var raw string
	err := s.Store.DB.QueryRowContext(ctx, `
		SELECT ms.id, ms.instrument_id, COALESCE(i.name, '全科室汇总'), ms.month, ms.status,
		       ms.payload_json, ms.locked_by, ms.locked_at, ms.updated_at
		FROM monthly_report_snapshots ms
		LEFT JOIN instruments i ON ms.instrument_id = i.id
		WHERE ms.instrument_id = ? AND ms.month = ?`, instID, month).Scan(
		&existing.ID, &existing.InstrumentID, &existing.InstrumentName, &existing.Month, &existing.Status,
		&raw, &existing.LockedBy, &existing.LockedAt, &existing.UpdatedAt,
	)
	if err == nil && existing.Status == "locked" && !forceOverwriteLocked {
		_ = json.Unmarshal([]byte(raw), &existing.Payload)
		return existing, nil
	}

	startDate := month + "-01"
	tStart, _ := time.Parse("2006-01-02", startDate)
	endDate := tStart.AddDate(0, 1, -1).Format("2006-01-02")

	ds, err := s.buildAnalysisDataset(ctx, startDate, endDate, instID, 0)
	if err != nil {
		return ReportSnapshot{}, err
	}
	findings := report.Analyze(ds)
	totalRecs, oocCnt, closedCnt := 0, 0, 0
	var muList []LotMURow
	instName := "全科室汇总"
	for _, b := range ds.Bundles {
		if instID > 0 {
			instName = b.Instrument.Name
		}
		totalRecs += len(b.Records)
		for _, ev := range b.OOCEvents {
			oocCnt++
			if ev.Status == model.EventReviewed {
				closedCnt++
			}
		}
		for _, st := range b.LotStats {
			if st.CVPercent != nil {
				bias := 0.0
				if st.BiasPercent != nil {
					bias = *st.BiasPercent
				}
				mu := qcengine.ComputeMU(*st.CVPercent, bias, 2.0)
				muList = append(muList, LotMURow{
					TestItemCode: b.Item.Code,
					TestItemName: b.Item.Name,
					LevelName:    st.LevelName,
					CVPercent:    *st.CVPercent,
					BiasPercent:  bias,
					ExpandedU:    mu.ExpandedU,
				})
			}
		}
	}

	payload := ReportSnapshotPayload{
		Summary:     report.RenderMonthlySummary(instName, month, totalRecs, oocCnt, closedCnt, findings),
		Findings:    findings,
		Suggestions: report.UniqueSuggestions(findings),
		MUList:      muList,
	}
	if payload.Findings == nil {
		payload.Findings = []report.Finding{}
	}
	if payload.Suggestions == nil {
		payload.Suggestions = []string{}
	}
	if payload.MUList == nil {
		payload.MUList = []LotMURow{}
	}
	pBytes, _ := json.Marshal(payload)

	nowStr := time.Now().Format("2006-01-02 15:04:05")
	_, err = s.Store.DB.ExecContext(ctx, `
		INSERT INTO monthly_report_snapshots(instrument_id, month, status, payload_json, updated_at)
		VALUES (?, ?, 'draft', ?, ?)
		ON CONFLICT(instrument_id, month) DO UPDATE SET payload_json = excluded.payload_json, updated_at = excluded.updated_at
		WHERE monthly_report_snapshots.status != 'locked'`,
		instID, month, string(pBytes), nowStr)
	if err != nil {
		return ReportSnapshot{}, err
	}

	var sn ReportSnapshot
	var rawOut string
	err = s.Store.DB.QueryRowContext(ctx, `
		SELECT ms.id, ms.instrument_id, COALESCE(i.name, '全科室汇总'), ms.month, ms.status,
		       ms.payload_json, ms.locked_by, ms.locked_at, ms.updated_at
		FROM monthly_report_snapshots ms
		LEFT JOIN instruments i ON ms.instrument_id = i.id
		WHERE ms.instrument_id = ? AND ms.month = ?`, instID, month).Scan(
		&sn.ID, &sn.InstrumentID, &sn.InstrumentName, &sn.Month, &sn.Status,
		&rawOut, &sn.LockedBy, &sn.LockedAt, &sn.UpdatedAt,
	)
	if err != nil {
		return ReportSnapshot{}, err
	}
	_ = json.Unmarshal([]byte(rawOut), &sn.Payload)
	return sn, nil
}

type SingleOOCReportInput struct {
	ID int64 `path:"id"`
}

type SingleOOCReportResponse struct {
	Body struct {
		Hospital      model.HospitalSettings  `json:"hospital"`
		Event         model.OutOfControlEvent `json:"event"`
		Record        model.QCRecord          `json:"record"`
		RecentRecords []model.QCRecord        `json:"recent_records"`
		Lots          []model.QCLot           `json:"lots"`
	}
}

func (s *Server) v2SingleOOCReport(ctx context.Context, in *SingleOOCReportInput) (*SingleOOCReportResponse, error) {
	ev, err := db.ScanOOCEvent(s.Store.DB.QueryRowContext(ctx, db.OOCEventSelectSQL+` WHERE e.id = ?`, in.ID))
	if err != nil {
		return nil, huma.Error404NotFound("失控事件不存在")
	}

	recs, _ := s.Store.QueryRecordsByItem(ctx, ev.TestItemID, "", "")
	var targetRec model.QCRecord
	for _, r := range recs {
		if r.ID == ev.QCRecordID {
			targetRec = r
			break
		}
	}
	lotRecs := make([]model.QCRecord, 0, len(recs))
	for _, r := range recs {
		if targetRec.QCLotID == 0 || r.QCLotID == targetRec.QCLotID {
			lotRecs = append(lotRecs, r)
		}
	}
	targetIdx := -1
	for i, r := range lotRecs {
		if r.ID == ev.QCRecordID {
			targetIdx = i
			break
		}
	}
	if len(lotRecs) > 25 {
		if targetIdx >= 0 {
			start := targetIdx - 15
			if start < 0 {
				start = 0
			}
			end := start + 25
			if end > len(lotRecs) {
				end = len(lotRecs)
				start = max(0, end-25)
			}
			lotRecs = lotRecs[start:end]
		} else {
			lotRecs = lotRecs[len(lotRecs)-25:]
		}
	}
	lots, _ := s.Store.QueryLotsByItem(ctx, ev.TestItemID)

	resp := &SingleOOCReportResponse{}
	resp.Body.Hospital = s.loadHospitalSettings(ctx)
	resp.Body.Event = ev
	resp.Body.Record = targetRec
	resp.Body.RecentRecords = lotRecs
	resp.Body.Lots = lots
	return resp, nil
}

func (s *Server) buildAnalysisDataset(ctx context.Context, startDate, endDate string, instFilter, itemFilter int64) (*report.Dataset, error) {
	ds := &report.Dataset{
		StartDate: startDate,
		EndDate:   endDate,
		NowDate:   time.Now().Format("2006-01-02"),
	}

	instQuery := `SELECT i.id, i.section_id, s.name, i.name, i.model, i.serial_no, i.active FROM instruments i JOIN sections s ON i.section_id = s.id WHERE i.active = 1`
	var instArgs []any
	if instFilter > 0 {
		instQuery += ` AND i.id = ?`
		instArgs = append(instArgs, instFilter)
	}
	instRows, err := s.Store.DB.QueryContext(ctx, instQuery, instArgs...)
	if err != nil {
		return nil, err
	}
	defer instRows.Close()

	var insts []model.Instrument
	for instRows.Next() {
		var inst model.Instrument
		var act int
		if err := instRows.Scan(&inst.ID, &inst.SectionID, &inst.SectionName, &inst.Name, &inst.Model, &inst.SerialNo, &act); err == nil {
			inst.Active = act != 0
			insts = append(insts, inst)
		}
	}

	for _, inst := range insts {
		itemQuery := `SELECT id FROM test_items WHERE instrument_id = ? AND active = 1`
		itemArgs := []any{inst.ID}
		if itemFilter > 0 {
			itemQuery += ` AND id = ?`
			itemArgs = append(itemArgs, itemFilter)
		}
		itRows, err := s.Store.DB.QueryContext(ctx, itemQuery, itemArgs...)
		if err != nil {
			continue
		}
		var itemIDs []int64
		for itRows.Next() {
			var id int64
			if itRows.Scan(&id) == nil {
				itemIDs = append(itemIDs, id)
			}
		}
		_ = itRows.Close()

		for _, itemID := range itemIDs {
			tx, err := s.Store.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
			if err != nil {
				continue
			}
			it, err := db.LoadTestItemTx(ctx, tx, itemID)
			_ = tx.Rollback()
			if err != nil {
				continue
			}
			lots, _ := s.Store.QueryLotsByItem(ctx, itemID)
			recs, _ := s.Store.QueryRecordsByItem(ctx, itemID, startDate, endDate)
			oocs, _ := s.queryOOCEventsByItem(ctx, itemID, startDate, endDate)
			stats := make([]model.LotStats, 0, len(lots))
			for _, l := range lots {
				st := analyzer.ComputeLotStats(it, l, recs)
				if st.TotalCount == 0 && !l.Active {
					continue
				}
				stats = append(stats, st)
			}

			ds.Bundles = append(ds.Bundles, report.ItemBundle{
				Instrument: inst,
				Item:       it,
				Lots:       lots,
				Records:    recs,
				OOCEvents:  oocs,
				LotStats:   stats,
			})
		}
	}
	return ds, nil
}

func (s *Server) queryOOCEventsByItem(ctx context.Context, itemID int64, startDate, endDate string) ([]model.OutOfControlEvent, error) {
	q := `
		SELECT e.id, e.qc_record_id, e.status, r.measured_at
		FROM out_of_control_events e
		JOIN qc_records r ON e.qc_record_id = r.id
		WHERE r.test_item_id = ?`
	args := []any{itemID}
	if startDate != "" {
		q += ` AND r.measured_at >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		q += ` AND r.measured_at <= ?`
		args = append(args, endDate)
	}
	rows, err := s.Store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.OutOfControlEvent
	for rows.Next() {
		var ev model.OutOfControlEvent
		if rows.Scan(&ev.ID, &ev.QCRecordID, &ev.Status, &ev.MeasuredAt) == nil {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *Server) loadHospitalSettings(ctx context.Context) model.HospitalSettings {
	hs := model.HospitalSettings{DepartmentName: "临床检验科"}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT key, value FROM app_settings WHERE key IN ('hospital_name','department_name')`)
	if err != nil {
		return hs
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			switch k {
			case "hospital_name":
				hs.HospitalName = v
			case "department_name":
				if v != "" {
					hs.DepartmentName = v
				}
			}
		}
	}
	return hs
}
