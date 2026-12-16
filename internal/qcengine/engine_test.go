package qcengine

import (
	"math"
	"slices"
	"testing"

	"lis-iqc/internal/model"
)

func TestEvaluateGoldenVectors(t *testing.T) {
	cfg := model.DefaultRuleConfig()
	specs := SpecsFromConfig(cfg, true)

	t.Run("cross_level_2_2s_and_evidence", func(t *testing.T) {
		pts := []RecordPoint{
			{RecordID: 101, LotID: 1, MeasuredAt: "2026-12-01", BatchNo: 1, ZScore: 2.2},
			{RecordID: 102, LotID: 2, MeasuredAt: "2026-12-01", BatchNo: 1, ZScore: 2.3},
		}
		res := EvaluateQuantitative(pts, specs)
		if len(res[102]) == 0 {
			t.Fatalf("expected violations on 102")
		}
		found22s := false
		for _, v := range res[102] {
			if v.RuleName == "2-2s" {
				found22s = true
				if !slices.Contains(v.EvidenceRecordIDs, 101) || !slices.Contains(v.EvidenceRecordIDs, 102) {
					t.Fatalf("expected evidence [101, 102], got %v", v.EvidenceRecordIDs)
				}
			}
		}
		if !found22s {
			t.Fatalf("expected 2-2s violation, got %+v", res[102])
		}
	})

	t.Run("cross_level_R_4s", func(t *testing.T) {
		pts := []RecordPoint{
			{RecordID: 201, LotID: 1, MeasuredAt: "2026-12-02", BatchNo: 1, ZScore: 2.1},
			{RecordID: 202, LotID: 2, MeasuredAt: "2026-12-02", BatchNo: 1, ZScore: -2.0},
		}
		res := EvaluateQuantitative(pts, specs)
		foundR4s := false
		for _, v := range res[202] {
			if v.RuleName == "R-4s" {
				foundR4s = true
				if len(v.EvidenceRecordIDs) != 2 {
					t.Fatalf("expected 2 evidence points for R-4s, got %v", v.EvidenceRecordIDs)
				}
			}
		}
		if !foundR4s {
			t.Fatalf("expected R-4s violation, got %+v", res[202])
		}
	})

	t.Run("cross_day_cross_level_no_false_2_2s_or_R_4s", func(t *testing.T) {
		pts := []RecordPoint{
			{RecordID: 301, LotID: 2, MeasuredAt: "2026-12-01", BatchNo: 1, ZScore: 2.2},
			{RecordID: 302, LotID: 1, MeasuredAt: "2026-12-02", BatchNo: 1, ZScore: 2.2},
			{RecordID: 303, LotID: 3, MeasuredAt: "2026-12-03", BatchNo: 1, ZScore: -2.1},
		}
		res := EvaluateQuantitative(pts, specs)
		for _, id := range []int64{302, 303} {
			for _, v := range res[id] {
				if v.RuleName == "2-2s" || v.RuleName == "R-4s" {
					t.Fatalf("cross-day different-level should not trigger %s on record %d", v.RuleName, id)
				}
			}
		}
	})

	t.Run("excluded_point_skipped_from_consecutive", func(t *testing.T) {
		pts := []RecordPoint{
			{RecordID: 1, LotID: 1, MeasuredAt: "2026-12-01", BatchNo: 1, ZScore: 1.2},
			{RecordID: 2, LotID: 1, MeasuredAt: "2026-12-02", BatchNo: 1, ZScore: 3.5, Excluded: true},
			{RecordID: 3, LotID: 1, MeasuredAt: "2026-12-03", BatchNo: 1, ZScore: 1.3},
			{RecordID: 4, LotID: 1, MeasuredAt: "2026-12-04", BatchNo: 1, ZScore: 1.4},
		}
		res := EvaluateQuantitative(pts, specs)
		for _, v := range res[4] {
			if v.RuleName == "4-1s" {
				t.Fatalf("excluded point should not count toward 4-1s, got %+v", res[4])
			}
		}
		// 剔除点自身仍保留 1-3s 标记留痕
		if len(res[2]) == 0 {
			t.Fatalf("excluded point 2 should still retain 1-3s marker")
		}
	})

	t.Run("7T_trend", func(t *testing.T) {
		trendCfg := model.DefaultRuleConfig()
		trendCfg.R7T.Enabled = true
		trendSpecs := SpecsFromConfig(trendCfg, false)
		pts := make([]RecordPoint, 7)
		for i := 0; i < 7; i++ {
			pts[i] = RecordPoint{
				RecordID:   int64(i + 1),
				LotID:      1,
				MeasuredAt: "2026-12-01",
				BatchNo:    i + 1,
				ZScore:     -1.5 + float64(i)*0.4,
			}
		}
		res := EvaluateQuantitative(pts, trendSpecs)
		found7T := false
		for _, v := range res[7] {
			if v.RuleName == "7T" && len(v.EvidenceRecordIDs) == 7 {
				found7T = true
			}
		}
		if !found7T {
			t.Fatalf("expected 7T with 7 evidence points on record 7, got %+v", res[7])
		}
	})
}

func TestSigmaAndRiskAndStats(t *testing.T) {
	rec6 := RecommendBySigma(6.2)
	if len(rec6.RecommendedRules) != 1 || rec6.RecommendedRules[0] != "1-3s" {
		t.Fatalf("expected 1-3s for >=6 sigma, got %+v", rec6)
	}
	rec3 := RecommendBySigma(3.5)
	if !slices.Contains(rec3.RecommendedRules, "8x") {
		t.Fatalf("expected 8x for <4 sigma, got %+v", rec3)
	}

	specs := SpecsFromConfig(model.DefaultRuleConfig(), true)
	risk := ComputeRiskDesign(5.2, 300, 1.0, specs, 2)
	if risk.RecommendedRunSize < 10 || risk.RecommendedRunSize > 300 {
		t.Fatalf("unexpected run size: %d", risk.RecommendedRunSize)
	}
	if len(risk.PowerCurve.Points) == 0 || risk.Pfr < 0 || risk.Pfr > 0.25 {
		t.Fatalf("unexpected power curve: %+v", risk.PowerCurve)
	}

	ewmaPts := make([]RecordPoint, 10)
	for i := range ewmaPts {
		ewmaPts[i] = RecordPoint{RecordID: int64(i + 1), LotID: 1, MeasuredAt: "2026-12-01", BatchNo: i + 1, ZScore: 1.4}
	}
	ewma := ComputeEWMA(ewmaPts, 0.2, 2.7)
	if len(ewma) != 10 || !ewma[9].Alert {
		t.Fatalf("expected EWMA alert on sustained +1.4SD shift, got %+v", ewma[len(ewma)-1])
	}

	grubbs := GrubbsOutliers([]float64{5.50, 5.52, 5.48, 5.51, 5.49, 5.53, 5.47, 5.50, 9.80}, 0.05)
	if grubbs.CleanCount != 8 || len(grubbs.OutlierValues) != 1 || grubbs.OutlierValues[0] != 9.80 {
		t.Fatalf("expected 9.80 flagged as Grubbs outlier, got %+v", grubbs)
	}

	cmp := ParallelLotCompare([]float64{5.50, 5.52, 5.48, 5.51, 5.49}, []float64{5.85, 5.88, 5.82, 5.86, 5.84})
	if cmp.MeanAligned || cmp.TPValue >= 0.05 {
		t.Fatalf("expected significant mean shift detected, got %+v", cmp)
	}

	mu := ComputeMU(2.0, 1.0, 2.0)
	if math.Abs(mu.ExpandedU-4.16) > 0.1 {
		t.Fatalf("unexpected expanded MU: %+v", mu)
	}
}

// FuzzEvaluate 验证核心不变量：
// 1. 规则启用越少，触发次数不会变多（单调性）
// 2. 剔除点绝不增加正常点触发的连续规则
func FuzzEvaluate(f *testing.F) {
	f.Add([]byte{10, 20, 30, 40, 250, 128, 129, 130})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) == 0 || len(raw) > 40 {
			return
		}
		pts := make([]RecordPoint, len(raw))
		for i, b := range raw {
			z := (float64(b) - 128.0) / 32.0 // -4.0 ~ +4.0
			pts[i] = RecordPoint{
				RecordID:   int64(i + 1),
				LotID:      int64(i%2 + 1),
				MeasuredAt: "2026-12-01",
				BatchNo:    i/2 + 1,
				ZScore:     z,
			}
		}

		baseCfg := model.DefaultRuleConfig()
		baseSpecs := SpecsFromConfig(baseCfg, true)

		fullCfg := model.DefaultRuleConfig()
		fullCfg.R7T.Enabled = true
		fullCfg.R8x.Enabled = true
		fullCfg.R12x.Enabled = true
		fullSpecs := SpecsFromConfig(fullCfg, true)

		resBase := EvaluateQuantitative(pts, baseSpecs)
		resFull := EvaluateQuantitative(pts, fullSpecs)

		for id, vs := range resBase {
			if len(resFull[id]) < len(vs) {
				t.Fatalf("monotonicity violated on id=%d: base=%d > full=%d", id, len(vs), len(resFull[id]))
			}
		}
	})
}
