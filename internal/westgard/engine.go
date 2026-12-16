package westgard

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"lis-iqc/internal/model"
	"lis-iqc/internal/qcengine"
)

// LotMeta 描述评估质控记录所需的批号/靶值信息。
type LotMeta struct {
	ID            int64
	LevelName     string
	LevelOrder    int
	TargetMean    float64
	TargetSD      float64
	ExpectedValue string
}

// EvalResult 单条记录的判读结果。
type EvalResult struct {
	RecordID      int64
	ZScore        *float64
	Status        model.QCStatus
	ViolatedRules []string
	Evidence      []int64
}

// EvaluateItem 对同一检验项目下的全部记录按时间顺序重新判读。
// records 无需预排序，内部会按 MeasuredAt, BatchNo, ID 升序排列。
func EvaluateItem(item model.TestItem, lots map[int64]LotMeta, records []model.QCRecord) ([]EvalResult, error) {
	sorted := slices.Clone(records)
	slices.SortFunc(sorted, func(a, b model.QCRecord) int {
		return cmp.Or(
			strings.Compare(a.MeasuredAt, b.MeasuredAt),
			cmp.Compare(a.BatchNo, b.BatchNo),
			cmp.Compare(a.ID, b.ID),
		)
	})

	switch item.DataType {
	case model.DataTypeQualitative:
		return evalQualitative(lots, sorted)
	case model.DataTypeSemiQuantitative:
		return evalSemiQuantitative(item, lots, sorted)
	default:
		return evalQuantitative(item, lots, sorted)
	}
}

func evalQualitative(lots map[int64]LotMeta, sorted []model.QCRecord) ([]EvalResult, error) {
	results := make([]EvalResult, 0, len(sorted))
	for _, rec := range sorted {
		lot, ok := lots[rec.QCLotID]
		if !ok {
			return nil, fmt.Errorf("qc lot %d not found for record %d", rec.QCLotID, rec.ID)
		}
		raw := strings.TrimSpace(rec.RawValue)
		exp := strings.TrimSpace(lot.ExpectedValue)
		res := EvalResult{
			RecordID:      rec.ID,
			ZScore:        rec.ZScore,
			Status:        model.StatusInControl,
			ViolatedRules: []string{},
		}
		if exp != "" && raw != exp {
			res.Status = model.StatusOutOfControl
			res.ViolatedRules = []string{"QUAL-MISMATCH"}
			res.Evidence = []int64{rec.ID}
		}
		results = append(results, res)
	}
	return results, nil
}

func evalSemiQuantitative(item model.TestItem, lots map[int64]LotMeta, sorted []model.QCRecord) ([]EvalResult, error) {
	results := make([]EvalResult, 0, len(sorted))
	for _, rec := range sorted {
		lot, ok := lots[rec.QCLotID]
		if !ok {
			return nil, fmt.Errorf("qc lot %d not found for record %d", rec.QCLotID, rec.ID)
		}
		raw := strings.TrimSpace(rec.RawValue)
		exp := strings.TrimSpace(lot.ExpectedValue)
		res := EvalResult{
			RecordID:      rec.ID,
			Status:        model.StatusInControl,
			ViolatedRules: []string{},
		}
		if exp != "" {
			idxRaw := slices.Index(item.SemiLevels, raw)
			idxExp := slices.Index(item.SemiLevels, exp)
			if idxRaw < 0 || idxExp < 0 {
				res.Status = model.StatusOutOfControl
				res.ViolatedRules = []string{"SEMI-OUT"}
				res.Evidence = []int64{rec.ID}
			} else {
				diff := idxRaw - idxExp
				if diff < 0 {
					diff = -diff
				}
				if diff > item.SemiTolerance {
					res.Status = model.StatusOutOfControl
					res.ViolatedRules = []string{"SEMI-OUT"}
					res.Evidence = []int64{rec.ID}
				}
			}
		}
		results = append(results, res)
	}
	return results, nil
}

func isPCRNegativeText(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "undetected", "no ct", "no_ct", "无扩增", "未检出", "阴性", "negative", "-":
		return true
	}
	return false
}

func evalQuantitative(item model.TestItem, lots map[int64]LotMeta, sorted []model.QCRecord) ([]EvalResult, error) {
	pts := make([]qcengine.RecordPoint, 0, len(sorted))
	zMap := make(map[int64]float64, len(sorted))
	direct := make(map[int64]EvalResult)
	cutoff := item.CutoffValue
	if cutoff <= 0 {
		cutoff = 1.0
	}

	for _, rec := range sorted {
		lot, ok := lots[rec.QCLotID]
		if !ok {
			return nil, fmt.Errorf("qc lot %d not found for record %d", rec.QCLotID, rec.ID)
		}

		// PCR Ct 阴性质控品（target_sd <= 0 且配置了预期值）走阴性/意外扩增判定
		if item.DataType == model.DataTypePCRCt && lot.TargetSD <= 0 && strings.TrimSpace(lot.ExpectedValue) != "" {
			if rec.NumericValue == nil && isPCRNegativeText(rec.RawValue) {
				direct[rec.ID] = EvalResult{RecordID: rec.ID, Status: model.StatusInControl, ViolatedRules: []string{}}
			} else {
				direct[rec.ID] = EvalResult{
					RecordID:      rec.ID,
					Status:        model.StatusOutOfControl,
					ViolatedRules: []string{"Ct-Unexpected"},
					Evidence:      []int64{rec.ID},
				}
			}
			continue
		}

		if rec.NumericValue == nil {
			if item.DataType == model.DataTypePCRCt && isPCRNegativeText(rec.RawValue) {
				direct[rec.ID] = EvalResult{
					RecordID:      rec.ID,
					Status:        model.StatusOutOfControl,
					ViolatedRules: []string{"No-Amplification"},
					Evidence:      []int64{rec.ID},
				}
				continue
			}
			return nil, fmt.Errorf("record %d missing numeric value", rec.ID)
		}
		if lot.TargetSD <= 0 {
			return nil, fmt.Errorf("qc lot %d (%s) target_sd must be > 0", lot.ID, lot.LevelName)
		}
		z := (*rec.NumericValue - lot.TargetMean) / lot.TargetSD
		zMap[rec.ID] = z
		pts = append(pts, qcengine.RecordPoint{
			RecordID:   rec.ID,
			LotID:      rec.QCLotID,
			MeasuredAt: rec.MeasuredAt,
			BatchNo:    rec.BatchNo,
			ZScore:     z,
			Excluded:   rec.ExcludedFromStats,
		})
	}

	specs := qcengine.SpecsFromConfig(item.Rules, item.IncludeCrossLevel)
	violationsMap := qcengine.EvaluateQuantitative(pts, specs)

	results := make([]EvalResult, 0, len(sorted))
	for _, rec := range sorted {
		if dr, ok := direct[rec.ID]; ok {
			results = append(results, dr)
			continue
		}
		zRounded := math.Round(zMap[rec.ID]*1000) / 1000
		vs := violationsMap[rec.ID]
		violated := make([]string, 0, len(vs))
		evSet := make(map[int64]struct{})
		maxStatus := model.StatusInControl
		for _, v := range vs {
			violated = append(violated, v.RuleName)
			if v.Level == model.StatusOutOfControl {
				maxStatus = model.StatusOutOfControl
			} else if maxStatus == model.StatusInControl {
				maxStatus = model.StatusWarning
			}
			for _, id := range v.EvidenceRecordIDs {
				evSet[id] = struct{}{}
			}
		}

		// S/CO 数值型额外校验 Cutoff 阴阳方向是否与批号预期一致
		if item.DataType == model.DataTypeSCOCutoff && rec.NumericValue != nil {
			lot := lots[rec.QCLotID]
			exp := strings.TrimSpace(lot.ExpectedValue)
			isPos := *rec.NumericValue >= cutoff
			if (exp == "阳性" && !isPos) || (exp == "阴性" && isPos) {
				violated = append(violated, "Cutoff-Mismatch")
				maxStatus = model.StatusOutOfControl
				evSet[rec.ID] = struct{}{}
			}
		}

		var evIDs []int64
		for id := range evSet {
			evIDs = append(evIDs, id)
		}
		slices.Sort(evIDs)

		results = append(results, EvalResult{
			RecordID:      rec.ID,
			ZScore:        &zRounded,
			Status:        maxStatus,
			ViolatedRules: violated,
			Evidence:      evIDs,
		})
	}
	return results, nil
}
