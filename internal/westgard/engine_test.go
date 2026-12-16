package westgard

import (
	"fmt"
	"slices"
	"testing"

	"lis-iqc/internal/model"
)

func allRulesEnabled() model.RuleConfig {
	return model.RuleConfig{
		R1_2s:    model.RuleSetting{Enabled: true, Level: model.StatusWarning},
		R1_3s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R2_2s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		RR_4s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R2of3_2s: model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R3_1s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R4_1s:    model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R7T:      model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R8x:      model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R10x:     model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
		R12x:     model.RuleSetting{Enabled: true, Level: model.StatusOutOfControl},
	}
}

func makeQuantRecords(lotID int64, zValues []float64) []model.QCRecord {
	recs := make([]model.QCRecord, 0, len(zValues))
	for i, z := range zValues {
		val := 100.0 + z*10.0 // mean=100, sd=10
		recs = append(recs, model.QCRecord{
			ID:           int64(i + 1),
			TestItemID:   1,
			QCLotID:      lotID,
			MeasuredAt:   fmt.Sprintf("2026-11-%02d", i+1),
			BatchNo:      1,
			RunType:      model.RunTypeRoutine,
			RawValue:     fmt.Sprintf("%.1f", val),
			NumericValue: &val,
		})
	}
	return recs
}

func TestEvaluateItem_QuantitativeRules(t *testing.T) {
	t.Parallel()
	lots := map[int64]LotMeta{
		1: {ID: 1, LevelName: "L1", LevelOrder: 1, TargetMean: 100, TargetSD: 10},
		2: {ID: 2, LevelName: "L2", LevelOrder: 2, TargetMean: 200, TargetSD: 10},
	}

	tests := []struct {
		name       string
		crossLevel bool
		records    []model.QCRecord
		wantStatus model.QCStatus
		wantRule   string
	}{
		{
			name:       "in_control",
			records:    makeQuantRecords(1, []float64{0.5, -0.8, 1.1}),
			wantStatus: model.StatusInControl,
		},
		{
			name:       "1-2s_warning",
			records:    makeQuantRecords(1, []float64{0.2, 2.3}),
			wantStatus: model.StatusWarning,
			wantRule:   "1-2s",
		},
		{
			name:       "1-3s_out_of_control",
			records:    makeQuantRecords(1, []float64{0.1, -3.2}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "1-3s",
		},
		{
			name:       "2-2s_same_lot",
			records:    makeQuantRecords(1, []float64{2.2, 2.4}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "2-2s",
		},
		{
			name:       "R-4s_same_lot_consecutive",
			records:    makeQuantRecords(1, []float64{2.2, -2.1}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "R-4s",
		},
		{
			name:       "2of3-2s_same_lot",
			records:    makeQuantRecords(1, []float64{2.2, 0.3, 2.3}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "2of3-2s",
		},
		{
			name:       "3-1s_same_lot",
			records:    makeQuantRecords(1, []float64{1.2, 1.4, 1.5}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "3-1s",
		},
		{
			name:       "4-1s_same_lot",
			records:    makeQuantRecords(1, []float64{-1.1, -1.3, -1.2, -1.4}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "4-1s",
		},
		{
			name:       "7T_increasing",
			records:    makeQuantRecords(1, []float64{-0.6, -0.4, -0.2, 0.0, 0.2, 0.4, 0.6}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "7T",
		},
		{
			name:       "8x_same_side",
			records:    makeQuantRecords(1, []float64{0.2, 0.5, 0.1, 0.3, 0.8, 0.4, 0.2, 0.6}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "8x",
		},
		{
			name:       "10x_same_side",
			records:    makeQuantRecords(1, []float64{0.2, 0.5, 0.1, 0.3, 0.8, 0.4, 0.2, 0.6, 0.1, 0.3}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "10x",
		},
		{
			name:       "12x_same_side",
			records:    makeQuantRecords(1, []float64{-0.2, -0.5, -0.1, -0.3, -0.8, -0.4, -0.2, -0.6, -0.1, -0.3, -0.2, -0.4}),
			wantStatus: model.StatusOutOfControl,
			wantRule:   "12x",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			item := model.TestItem{
				ID:                1,
				DataType:          model.DataTypeQuantitative,
				Rules:             allRulesEnabled(),
				IncludeCrossLevel: tc.crossLevel,
			}
			res, err := EvaluateItem(item, lots, tc.records)
			if err != nil {
				t.Fatalf("EvaluateItem error: %v", err)
			}
			last := res[len(res)-1]
			if last.Status != tc.wantStatus {
				t.Errorf("last.Status = %s, want %s (rules: %v)", last.Status, tc.wantStatus, last.ViolatedRules)
			}
			if tc.wantRule != "" && !slices.Contains(last.ViolatedRules, tc.wantRule) {
				t.Errorf("last.ViolatedRules = %v, want contain %s", last.ViolatedRules, tc.wantRule)
			}
		})
	}
}

func TestEvaluateItem_CrossLevelAndExcluded(t *testing.T) {
	t.Parallel()
	lots := map[int64]LotMeta{
		1: {ID: 1, LevelName: "L1", LevelOrder: 1, TargetMean: 100, TargetSD: 10},
		2: {ID: 2, LevelName: "L2", LevelOrder: 2, TargetMean: 200, TargetSD: 10},
	}
	v1 := 122.0 // z = +2.2
	v2 := 179.0 // z = -2.1
	recs := []model.QCRecord{
		{ID: 1, TestItemID: 1, QCLotID: 1, MeasuredAt: "2026-11-01", BatchNo: 1, NumericValue: &v1},
		{ID: 2, TestItemID: 1, QCLotID: 2, MeasuredAt: "2026-11-01", BatchNo: 1, NumericValue: &v2},
	}
	item := model.TestItem{
		ID:                1,
		DataType:          model.DataTypeQuantitative,
		Rules:             model.DefaultRuleConfig(),
		IncludeCrossLevel: true,
	}
	res, err := EvaluateItem(item, lots, recs)
	if err != nil {
		t.Fatalf("EvaluateItem error: %v", err)
	}
	if !slices.Contains(res[1].ViolatedRules, "R-4s") {
		t.Errorf("expected R-4s cross-level violation, got %v", res[1].ViolatedRules)
	}

	// 若第1个点被剔除，再测第2天同水平 +2.2 不应触发 2-2s
	v3 := 122.0
	recs2 := []model.QCRecord{
		{ID: 1, TestItemID: 1, QCLotID: 1, MeasuredAt: "2026-11-01", BatchNo: 1, NumericValue: &v1, ExcludedFromStats: true},
		{ID: 2, TestItemID: 1, QCLotID: 1, MeasuredAt: "2026-11-02", BatchNo: 1, NumericValue: &v3},
	}
	res2, err := EvaluateItem(item, lots, recs2)
	if err != nil {
		t.Fatalf("EvaluateItem error: %v", err)
	}
	if slices.Contains(res2[1].ViolatedRules, "2-2s") {
		t.Errorf("excluded point should not trigger 2-2s on next point, got %v", res2[1].ViolatedRules)
	}
}

func TestEvaluateItem_QualAndSemiQuant(t *testing.T) {
	t.Parallel()
	lots := map[int64]LotMeta{
		10: {ID: 10, LevelName: "阴性质控", ExpectedValue: "阴性"},
		11: {ID: 11, LevelName: "弱阳性质控", ExpectedValue: "1+"},
	}
	qualItem := model.TestItem{ID: 2, DataType: model.DataTypeQualitative}
	qRes, err := EvaluateItem(qualItem, lots, []model.QCRecord{
		{ID: 1, QCLotID: 10, MeasuredAt: "2026-11-01", RawValue: "阴性"},
		{ID: 2, QCLotID: 10, MeasuredAt: "2026-11-02", RawValue: "阳性"},
	})
	if err != nil {
		t.Fatalf("qual error: %v", err)
	}
	if qRes[0].Status != model.StatusInControl || qRes[1].Status != model.StatusOutOfControl {
		t.Errorf("unexpected qual statuses: %v, %v", qRes[0].Status, qRes[1].Status)
	}

	semiItem := model.TestItem{
		ID:            3,
		DataType:      model.DataTypeSemiQuantitative,
		SemiLevels:    []string{"-", "±", "1+", "2+", "3+", "4+"},
		SemiTolerance: 1,
	}
	sRes, err := EvaluateItem(semiItem, lots, []model.QCRecord{
		{ID: 1, QCLotID: 11, MeasuredAt: "2026-11-01", RawValue: "2+"}, // diff = 1 <= 1 -> in control
		{ID: 2, QCLotID: 11, MeasuredAt: "2026-11-02", RawValue: "4+"}, // diff = 3 > 1 -> out of control
	})
	if err != nil {
		t.Fatalf("semi error: %v", err)
	}
	if sRes[0].Status != model.StatusInControl || sRes[1].Status != model.StatusOutOfControl {
		t.Errorf("unexpected semi statuses: %v, %v", sRes[0].Status, sRes[1].Status)
	}
}

func TestEvaluateSCOCutoffAndPCRCt(t *testing.T) {
	scoItem := model.TestItem{
		ID:          10,
		DataType:    model.DataTypeSCOCutoff,
		CutoffValue: 1.0,
		Rules:       model.DefaultRuleConfig(),
	}
	scoLots := map[int64]LotMeta{
		10: {ID: 10, LevelName: "阳性", TargetMean: 5.0, TargetSD: 0.5, ExpectedValue: "阳性"},
	}
	vLow := 0.8
	resSCO, err := EvaluateItem(scoItem, scoLots, []model.QCRecord{
		{ID: 1, TestItemID: 10, QCLotID: 10, MeasuredAt: "2026-12-16", BatchNo: 1, RawValue: "0.8", NumericValue: &vLow},
	})
	if err != nil {
		t.Fatalf("EvaluateItem SCO failed: %v", err)
	}
	if resSCO[0].Status != model.StatusOutOfControl || !slices.Contains(resSCO[0].ViolatedRules, "Cutoff-Mismatch") {
		t.Fatalf("expected Cutoff-Mismatch OOC, got %+v", resSCO[0])
	}

	pcrItem := model.TestItem{
		ID:       11,
		DataType: model.DataTypePCRCt,
		Rules:    model.DefaultRuleConfig(),
	}
	pcrLots := map[int64]LotMeta{
		11: {ID: 11, LevelName: "阴性对照", TargetMean: 0, TargetSD: 0, ExpectedValue: "Undetected"},
		12: {ID: 12, LevelName: "弱阳性", TargetMean: 28.0, TargetSD: 1.0},
	}
	ctPos := 33.5
	resPCR, err := EvaluateItem(pcrItem, pcrLots, []model.QCRecord{
		{ID: 1, TestItemID: 11, QCLotID: 11, MeasuredAt: "2026-12-16", BatchNo: 1, RawValue: "Undetected"},
		{ID: 2, TestItemID: 11, QCLotID: 11, MeasuredAt: "2026-12-16", BatchNo: 2, RawValue: "33.5", NumericValue: &ctPos},
		{ID: 3, TestItemID: 11, QCLotID: 12, MeasuredAt: "2026-12-16", BatchNo: 1, RawValue: "Undetected"},
	})
	if err != nil {
		t.Fatalf("EvaluateItem PCR failed: %v", err)
	}
	byID := make(map[int64]EvalResult, len(resPCR))
	for _, r := range resPCR {
		byID[r.RecordID] = r
	}
	if byID[1].Status != model.StatusInControl {
		t.Fatalf("expected negative PCR Undetected in_control, got %+v", byID[1])
	}
	if byID[2].Status != model.StatusOutOfControl || !slices.Contains(byID[2].ViolatedRules, "Ct-Unexpected") {
		t.Fatalf("expected Ct-Unexpected OOC, got %+v", byID[2])
	}
	if byID[3].Status != model.StatusOutOfControl || !slices.Contains(byID[3].ViolatedRules, "No-Amplification") {
		t.Fatalf("expected No-Amplification OOC, got %+v", byID[3])
	}
}
