package simulator

import (
	"testing"

	"lis-iqc/internal/model"
)

func TestGenerate_ModesAndOptions(t *testing.T) {
	t.Parallel()
	bundles := []TargetItemBundle{
		{
			Item: model.TestItem{
				ID:       1,
				Code:     "GLU",
				Name:     "葡萄糖",
				DataType: model.DataTypeQuantitative,
			},
			Lots: []model.QCLot{
				{ID: 10, TestItemID: 1, LevelName: "水平1", LotNo: "L1", TargetMean: 5.50, TargetSD: 0.11},
			},
		},
		{
			Item: model.TestItem{
				ID:          2,
				Code:        "HBsAg",
				Name:        "乙肝表面抗原",
				Unit:        "S/CO",
				DataType:    model.DataTypeQualitative,
				QualOptions: []string{"阴性", "阳性"},
			},
			Lots: []model.QCLot{
				{ID: 20, TestItemID: 2, LevelName: "阳性质控", LotNo: "L2", ExpectedValue: "阳性"},
			},
		},
		{
			Item: model.TestItem{
				ID:            3,
				Code:          "UPRO",
				Name:          "尿蛋白",
				DataType:      model.DataTypeSemiQuantitative,
				SemiLevels:    []string{"-", "±", "1+", "2+", "3+"},
				SemiTolerance: 1,
			},
			Lots: []model.QCLot{
				{ID: 30, TestItemID: 3, LevelName: "弱阳性", LotNo: "L3", ExpectedValue: "1+"},
			},
		},
	}

	t.Run("stable_skip_weekends_and_existing", func(t *testing.T) {
		t.Parallel()
		existing := map[string]bool{
			"10|2026-12-01|1": true,
		}
		res, err := Generate(GenerateRequest{
			StartDate:     "2026-12-01",
			EndDate:       "2026-12-07", // 含 12-05(六)、12-06(日)，共5个工作日
			SkipWeekends:  true,
			BatchesPerDay: 1,
			Mode:          "stable",
			SkipExisting:  true,
			OperatorName:  "张检验",
			Seed:          42,
		}, bundles, existing)
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if res.SkippedExistingCount != 1 {
			t.Errorf("SkippedExistingCount = %d, want 1", res.SkippedExistingCount)
		}
		// 5工作日 * 3项目 - 1跳过 = 14
		if res.TotalCount != 14 {
			t.Errorf("TotalCount = %d, want 14", res.TotalCount)
		}
	})

	t.Run("ooc_with_auto_retest", func(t *testing.T) {
		t.Parallel()
		res, err := Generate(GenerateRequest{
			StartDate:     "2026-12-01",
			EndDate:       "2026-12-10",
			BatchesPerDay: 1,
			Mode:          "ooc",
			OOCCount:      2,
			OOCType:       "random",
			AutoRetest:    true,
			SkipExisting:  true,
			OperatorName:  "张检验",
			Seed:          99,
		}, bundles[:1], map[string]bool{})
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// 10常规 + 2复测 = 12
		if res.TotalCount != 12 {
			t.Errorf("TotalCount = %d, want 12", res.TotalCount)
		}
		if len(res.LotSummaries) != 1 || res.LotSummaries[0].InjectedOOC != 2 || res.LotSummaries[0].RetestCount != 2 {
			t.Errorf("unexpected summary: %+v", res.LotSummaries)
		}
	})

	t.Run("drift_mode", func(t *testing.T) {
		t.Parallel()
		res, err := Generate(GenerateRequest{
			StartDate:     "2026-12-01",
			EndDate:       "2026-12-12",
			BatchesPerDay: 1,
			Mode:          "drift",
			Seed:          7,
		}, bundles[:1], map[string]bool{})
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if res.TotalCount != 12 || res.LotSummaries[0].Mean == nil {
			t.Fatalf("unexpected drift result: %+v", res)
		}
	})
}
