package analyzer

import (
	"strings"
	"testing"

	"lis-iqc/internal/model"
)

func TestDiagnoseOutOfControl(t *testing.T) {
	t.Parallel()
	zPos := 3.4
	zPeerPos := 2.3
	item := model.TestItem{ID: 1, DataType: model.DataTypeQuantitative}

	t.Run("random_single_level", func(t *testing.T) {
		t.Parallel()
		rec := model.QCRecord{ID: 1, QCLotID: 1, ZScore: &zPos, ViolatedRules: []string{"1-3s"}}
		diag := DiagnoseOutOfControl(item, rec, nil)
		if diag.ErrorType != "random" {
			t.Errorf("got %s, want random", diag.ErrorType)
		}
		if !strings.Contains(diag.ScopeHint, "单个水平") {
			t.Errorf("unexpected scope hint: %s", diag.ScopeHint)
		}
	})

	t.Run("systematic_multi_level_same_direction", func(t *testing.T) {
		t.Parallel()
		rec := model.QCRecord{ID: 1, QCLotID: 1, ZScore: &zPos, ViolatedRules: []string{"2-2s", "4-1s"}}
		peer := model.QCRecord{ID: 2, QCLotID: 2, ZScore: &zPeerPos, Status: model.StatusOutOfControl}
		diag := DiagnoseOutOfControl(item, rec, []model.QCRecord{peer})
		if diag.ErrorType != "systematic" {
			t.Errorf("got %s, want systematic", diag.ErrorType)
		}
		if !strings.Contains(diag.ScopeHint, "多水平呈同向偏移") {
			t.Errorf("unexpected scope hint: %s", diag.ScopeHint)
		}
	})
}

func TestComputeLotStatsAndNarrative(t *testing.T) {
	t.Parallel()
	item := model.TestItem{
		ID:         1,
		Code:       "GLU",
		Name:       "葡萄糖",
		Unit:       "mmol/L",
		DataType:   model.DataTypeQuantitative,
		AllowedCV:  2.5,
		TEaPercent: 7.0,
	}
	lot := model.QCLot{
		ID:         1,
		LevelName:  "水平1",
		LotNo:      "LOT2026A",
		TargetMean: 5.50,
		TargetSD:   0.11,
	}
	vals := []float64{5.48, 5.52, 5.50, 5.54, 5.46, 5.89}
	recs := []model.QCRecord{
		{ID: 1, NumericValue: &vals[0], Status: model.StatusInControl},
		{ID: 2, NumericValue: &vals[1], Status: model.StatusInControl},
		{ID: 3, NumericValue: &vals[2], Status: model.StatusInControl},
		{ID: 4, NumericValue: &vals[3], Status: model.StatusInControl},
		{ID: 5, NumericValue: &vals[4], Status: model.StatusInControl},
		{ID: 6, NumericValue: &vals[5], Status: model.StatusOutOfControl, ExcludedFromStats: true},
	}

	st := ComputeLotStats(item, lot, recs)
	if st.TotalCount != 6 || st.ExcludedCount != 1 || st.ValidCount != 5 {
		t.Fatalf("unexpected counts: %+v", st)
	}
	if st.Mean == nil || *st.Mean != 5.5 {
		t.Errorf("Mean = %v, want 5.5", st.Mean)
	}
	if st.Sigma == nil || *st.Sigma < 6 {
		t.Errorf("expected high sigma >= 6, got %v", st.Sigma)
	}
	if st.CVPass == nil || !*st.CVPass {
		t.Errorf("expected CVPass true, got %v", st.CVPass)
	}

	narrative := BuildMonthlyNarrative("2026-11", "AU5800", []model.LotStats{st}, nil)
	if !strings.Contains(narrative, "2026-11") || !strings.Contains(narrative, "AU5800") {
		t.Errorf("unexpected narrative: %s", narrative)
	}

	cum, err := CalculateCumulativeTarget(recs)
	if err != nil {
		t.Fatalf("CalculateCumulativeTarget error: %v", err)
	}
	if cum.Count != 5 || cum.Mean != 5.5 {
		t.Errorf("unexpected cumulative target: %+v", cum)
	}
}
