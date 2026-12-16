package report

import (
	"testing"

	"lis-iqc/internal/model"
)

func TestAnalyzeDetectorsAndNarrative(t *testing.T) {
	cvHigh := 4.2
	biasHigh := 3.2
	sigmaLow := 2.4
	meanHigh := 5.90

	ds := &Dataset{
		StartDate: "2026-11-01",
		EndDate:   "2026-11-30",
		NowDate:   "2026-12-10",
		Bundles: []ItemBundle{
			{
				Instrument: model.Instrument{ID: 1, Name: "AU5800"},
				Item: model.TestItem{
					ID:         1,
					Code:       "GLU",
					Name:       "葡萄糖",
					DataType:   model.DataTypeQuantitative,
					AllowedCV:  3.0,
					TEaPercent: 6.0,
				},
				Lots: []model.QCLot{
					{ID: 1, LevelName: "水平1", LotNo: "L1", TargetMean: 5.50, TargetSD: 0.15, ExpiryDate: "2026-12-05", Active: true},
				},
				LotStats: []model.LotStats{
					{QCLotID: 1, LevelName: "水平1", ValidCount: 20, Mean: &meanHigh, CVPercent: &cvHigh, BiasPercent: &biasHigh, Sigma: &sigmaLow},
				},
				OOCEvents: []model.OutOfControlEvent{
					{ID: 1, QCRecordID: 10, MeasuredAt: "2026-11-20", Status: model.EventPending},
				},
			},
			{
				Instrument: model.Instrument{ID: 2, Name: "Cobas c702"},
				Item: model.TestItem{
					ID:         2,
					Code:       "GLU",
					Name:       "葡萄糖",
					DataType:   model.DataTypeQuantitative,
					AllowedCV:  3.0,
					TEaPercent: 6.0,
				},
				Lots: []model.QCLot{
					{ID: 2, LevelName: "水平1", LotNo: "L2", TargetMean: 5.50, TargetSD: 0.15, Active: true},
				},
				LotStats: []model.LotStats{
					{QCLotID: 2, LevelName: "水平1", ValidCount: 20, Mean: ptrFloat(5.40)},
				},
			},
		},
	}

	findings := Analyze(ds)
	if len(findings) < 5 {
		t.Fatalf("expected >=5 findings across precision/accuracy/sigma/closure/lot/cross, got %d: %+v", len(findings), findings)
	}
	if findings[0].Severity != SeverityP0 {
		t.Fatalf("expected P0 finding sorted first, got %s (%s)", findings[0].Severity, findings[0].Title)
	}

	cats := make(map[string]bool)
	for _, f := range findings {
		cats[f.Category] = true
	}
	for _, want := range []string{"精密度", "正确度", "西格玛", "闭环", "批号", "跨仪器"} {
		if !cats[want] {
			t.Fatalf("expected category %q detected, got %+v", want, cats)
		}
	}

	sum1 := RenderMonthlySummary("AU5800", "2026-11", 20, 2, 1, findings)
	sum2 := RenderMonthlySummary("AU5800", "2026-11", 20, 2, 1, findings)
	if sum1 != sum2 || sum1 == "" {
		t.Fatalf("narrative must be deterministic and non-empty, got %q", sum1)
	}
}

func ptrFloat(v float64) *float64 { return &v }
