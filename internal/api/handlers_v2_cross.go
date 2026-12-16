package api

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"lis-iqc/internal/analyzer"
	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
	"lis-iqc/internal/qcengine"
)

type CrossCompareInput struct {
	Code      string `query:"code"`
	StartDate string `query:"start_date"`
	EndDate   string `query:"end_date"`
}

type CrossCompareInstrumentSeries struct {
	InstrumentID   int64            `json:"instrument_id"`
	InstrumentName string           `json:"instrument_name"`
	TestItemID     int64            `json:"test_item_id"`
	TestItemName   string           `json:"test_item_name"`
	LotStats       []model.LotStats `json:"lot_stats"`
	Records        []model.QCRecord `json:"records"`
}

type CrossCompareResponse struct {
	Body struct {
		Code           string                         `json:"code"`
		AvailableCodes []string                       `json:"available_codes"`
		Instruments    []CrossCompareInstrumentSeries `json:"instruments"`
	}
}

func (s *Server) v2CrossInstrumentCompare(ctx context.Context, in *CrossCompareInput) (*CrossCompareResponse, error) {
	codeRows, err := s.Store.DB.QueryContext(ctx, `
		SELECT upper(t.code) AS c
		FROM test_items t
		JOIN instruments i ON t.instrument_id = i.id
		WHERE t.active = 1 AND i.active = 1
		GROUP BY upper(t.code)
		HAVING COUNT(DISTINCT i.id) >= 2
		ORDER BY c ASC`)
	if err != nil {
		return nil, huma.Error500InternalServerError("查询跨仪器项目失败", err)
	}
	defer codeRows.Close()
	codes := make([]string, 0)
	for codeRows.Next() {
		var c string
		if codeRows.Scan(&c) == nil {
			codes = append(codes, c)
		}
	}

	targetCode := strings.ToUpper(strings.TrimSpace(in.Code))
	if targetCode == "" && len(codes) > 0 {
		targetCode = codes[0]
	}

	series := make([]CrossCompareInstrumentSeries, 0)
	if targetCode != "" {
		itemRows, err := s.Store.DB.QueryContext(ctx, `
			SELECT t.id, t.instrument_id, t.code, t.name, t.unit, t.data_type, t.allowed_cv, t.tea_percent,
			       t.qual_options_json, t.semi_levels_json, t.semi_tolerance, t.rules_json, t.include_cross_level, t.active,
			       i.name
			FROM test_items t
			JOIN instruments i ON t.instrument_id = i.id
			WHERE t.active = 1 AND i.active = 1 AND upper(t.code) = ?
			ORDER BY i.id ASC`, targetCode)
		if err != nil {
			return nil, huma.Error500InternalServerError("查询仪器项目失败", err)
		}
		type itemHit struct {
			instName string
			item     model.TestItem
		}
		var hits []itemHit
		for itemRows.Next() {
			var it model.TestItem
			var qualJSON, semiJSON, rulesJSON, instName string
			var crossInt, activeInt int
			if err := itemRows.Scan(
				&it.ID, &it.InstrumentID, &it.Code, &it.Name, &it.Unit, &it.DataType, &it.AllowedCV, &it.TEaPercent,
				&qualJSON, &semiJSON, &it.SemiTolerance, &rulesJSON, &crossInt, &activeInt, &instName,
			); err == nil {
				it.IncludeCrossLevel = crossInt != 0
				it.Active = activeInt != 0
				it.Rules = model.DefaultRuleConfig()
				hits = append(hits, itemHit{instName: instName, item: it})
			}
		}
		_ = itemRows.Close()

		for i := range hits {
			if loaded, lErr := s.loadItemByID(ctx, hits[i].item.ID); lErr == nil {
				hits[i].item = loaded
			}
		}

		for _, h := range hits {
			lots, _ := s.Store.QueryLotsByItem(ctx, h.item.ID)
			recs, _ := s.Store.QueryRecordsByItem(ctx, h.item.ID, in.StartDate, in.EndDate)
			stats := make([]model.LotStats, 0, len(lots))
			for _, l := range lots {
				st := analyzer.ComputeLotStats(h.item, l, recs)
				if st.TotalCount == 0 && !l.Active {
					continue
				}
				stats = append(stats, st)
			}
			series = append(series, CrossCompareInstrumentSeries{
				InstrumentID:   h.item.InstrumentID,
				InstrumentName: h.instName,
				TestItemID:     h.item.ID,
				TestItemName:   h.item.Name,
				LotStats:       stats,
				Records:        recs,
			})
		}
	}

	resp := &CrossCompareResponse{}
	resp.Body.Code = targetCode
	resp.Body.AvailableCodes = codes
	resp.Body.Instruments = series
	return resp, nil
}

func (s *Server) loadItemByID(ctx context.Context, itemID int64) (model.TestItem, error) {
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.TestItem{}, err
	}
	defer func() { _ = tx.Rollback() }()
	return db.LoadTestItemTx(ctx, tx, itemID)
}

type LongTermMUInput struct {
	ID     int64   `path:"id"`
	Months int     `query:"months" default:"6"`
	UCal   float64 `query:"u_cal" default:"0"`
}

type MonthlyTrendPoint struct {
	Month       string   `json:"month"`
	LevelName   string   `json:"level_name"`
	ValidCount  int      `json:"valid_count"`
	CVPercent   *float64 `json:"cv_percent"`
	BiasPercent *float64 `json:"bias_percent"`
	Sigma       *float64 `json:"sigma"`
}

type LongTermMULevel struct {
	QCLotID        int64   `json:"qc_lot_id"`
	LevelName      string  `json:"level_name"`
	LotNo          string  `json:"lot_no"`
	ValidCount     int     `json:"valid_count"`
	MonthsCovered  int     `json:"months_covered"`
	URwPercent     float64 `json:"u_rw_percent"`
	UBiasPercent   float64 `json:"u_bias_percent"`
	UCalPercent    float64 `json:"u_cal_percent"`
	CombinedU      float64 `json:"combined_u"`
	ExpandedU      float64 `json:"expanded_u"`
	CoverageFactor float64 `json:"coverage_factor"`
}

type LongTermMUResponse struct {
	Body struct {
		TestItemID    int64               `json:"test_item_id"`
		MonthsWindow  int                 `json:"months_window"`
		Levels        []LongTermMULevel   `json:"levels"`
		MonthlyTrends []MonthlyTrendPoint `json:"monthly_trends"`
	}
}

func (s *Server) v2ItemLongTermMU(ctx context.Context, in *LongTermMUInput) (*LongTermMUResponse, error) {
	months := in.Months
	if months <= 0 || months > 24 {
		months = 6
	}
	item, err := s.loadItemByID(ctx, in.ID)
	if err != nil {
		return nil, huma.Error404NotFound("项目不存在")
	}
	now := time.Now()
	startDate := now.AddDate(0, -(months - 1), 0).Format("2006-01") + "-01"
	endDate := now.Format("2006-01-02")

	lots, _ := s.Store.QueryLotsByItem(ctx, in.ID)
	recs, _ := s.Store.QueryRecordsByItem(ctx, in.ID, startDate, endDate)

	// 1. 按在用水平计算 ISO/TS 20914 长期测量不确定度 U = 2 * sqrt(u_Rw^2 + u_bias^2 + u_cal^2)
	levels := make([]LongTermMULevel, 0)
	for _, l := range lots {
		if !l.Active {
			continue
		}
		st := analyzer.ComputeLotStats(item, l, recs)
		if st.CVPercent == nil || st.ValidCount < 2 {
			continue
		}
		monthSet := make(map[string]struct{})
		for _, r := range recs {
			if r.QCLotID == l.ID && !r.ExcludedFromStats && len(r.MeasuredAt) >= 7 {
				monthSet[r.MeasuredAt[:7]] = struct{}{}
			}
		}
		bias := 0.0
		if st.BiasPercent != nil {
			bias = *st.BiasPercent
		}
		// 长期中间精密度 u_Rw = CV%, 偏倚分量与校准品不确定度按标准合成
		mu := qcengine.ComputeMU(*st.CVPercent, bias, 2.0)
		uc := math.Sqrt(mu.UcPercent*mu.UcPercent + in.UCal*in.UCal)
		levels = append(levels, LongTermMULevel{
			QCLotID:        l.ID,
			LevelName:      l.LevelName,
			LotNo:          l.LotNo,
			ValidCount:     st.ValidCount,
			MonthsCovered:  len(monthSet),
			URwPercent:     mu.URwPercent,
			UBiasPercent:   mu.UBiasPercent,
			UCalPercent:    math.Round(in.UCal*100) / 100,
			CombinedU:      math.Round(uc*100) / 100,
			ExpandedU:      math.Round(2.0*uc*100) / 100,
			CoverageFactor: 2.0,
		})
	}

	// 2. 按月 + 水平聚合近 N 个月 CV% 与 Sigma 变化趋势
	type mlKey struct {
		month string
		lotID int64
	}
	byMonthLot := make(map[mlKey][]model.QCRecord)
	lotByID := make(map[int64]model.QCLot)
	for _, l := range lots {
		lotByID[l.ID] = l
	}
	for _, r := range recs {
		if len(r.MeasuredAt) >= 7 {
			k := mlKey{month: r.MeasuredAt[:7], lotID: r.QCLotID}
			byMonthLot[k] = append(byMonthLot[k], r)
		}
	}
	keys := make([]mlKey, 0, len(byMonthLot))
	for k := range byMonthLot {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b mlKey) int {
		if c := strings.Compare(a.month, b.month); c != 0 {
			return c
		}
		if a.lotID < b.lotID {
			return -1
		}
		return 1
	})

	trends := make([]MonthlyTrendPoint, 0, len(keys))
	for _, k := range keys {
		l, ok := lotByID[k.lotID]
		if !ok {
			continue
		}
		st := analyzer.ComputeLotStats(item, l, byMonthLot[k])
		if st.ValidCount < 2 {
			continue
		}
		trends = append(trends, MonthlyTrendPoint{
			Month:       k.month,
			LevelName:   l.LevelName,
			ValidCount:  st.ValidCount,
			CVPercent:   st.CVPercent,
			BiasPercent: st.BiasPercent,
			Sigma:       st.Sigma,
		})
	}

	resp := &LongTermMUResponse{}
	resp.Body.TestItemID = in.ID
	resp.Body.MonthsWindow = months
	resp.Body.Levels = levels
	resp.Body.MonthlyTrends = trends
	return resp, nil
}
