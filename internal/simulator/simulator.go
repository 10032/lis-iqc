package simulator

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"lis-iqc/internal/model"
)

// GenerateRequest 描述模拟生成真实质控数据的精细参数。
type GenerateRequest struct {
	InstrumentID        int64   `json:"instrument_id"`
	TestItemID          int64   `json:"test_item_id"` // 0 表示该仪器下全部在用项目
	StartDate           string  `json:"start_date"`   // YYYY-MM-DD
	EndDate             string  `json:"end_date"`     // YYYY-MM-DD
	SkipWeekends        bool    `json:"skip_weekends"`
	BatchesPerDay       int     `json:"batches_per_day"` // 1 或 2
	Mode                string  `json:"mode"`            // "stable" | "drift" | "ooc"
	OOCCount            int     `json:"ooc_count"`
	OOCType             string  `json:"ooc_type"` // "random" | "systematic"
	AutoRetest          bool    `json:"auto_retest"`
	SkipExisting        bool    `json:"skip_existing"`
	OperatorName        string  `json:"operator_name"`
	Note                string  `json:"note"`
	Seed                uint64  `json:"seed,omitempty"`
	SDScale             float64 `json:"sd_scale"`               // 波动幅度倍数 (默认 0.75)
	BiasSD              float64 `json:"bias_sd"`                // 系统固定偏倚 (以 SD 为单位，-2.0 ~ +2.0)
	DriftTotalSD        float64 `json:"drift_total_sd"`         // 漂移模式总漂移幅度 (默认 +1.4)
	DriftStartRatio     float64 `json:"drift_start_ratio"`      // 漂移起始位置 0.0~0.9 (默认 0.5)
	PrecisionDecimals   int     `json:"precision_decimals"`     // -1 自动，0/1/2/3 指定小数位
	CorrelatedLevels    bool    `json:"correlated_levels"`      // 同项目多水平同日同向波动
	ExcludeOOCFromStats bool    `json:"exclude_ooc_from_stats"` // 模拟失控点是否预标为剔除
}

// TargetItemBundle 模拟所需的项目及在用批号水平。
type TargetItemBundle struct {
	Item model.TestItem
	Lots []model.QCLot
}

// GeneratedRecord 单条待写入的模拟记录（预览时即含预判读状态）。
type GeneratedRecord struct {
	ID                int64          `json:"id"`
	TestItemID        int64          `json:"test_item_id"`
	TestItemCode      string         `json:"test_item_code"`
	TestItemName      string         `json:"test_item_name"`
	QCLotID           int64          `json:"qc_lot_id"`
	LevelName         string         `json:"level_name"`
	LotNo             string         `json:"lot_no"`
	MeasuredAt        string         `json:"measured_at"`
	BatchNo           int            `json:"batch_no"`
	RunType           string         `json:"run_type"`
	RawValue          string         `json:"raw_value"`
	NumericValue      *float64       `json:"numeric_value"`
	ZScore            *float64       `json:"z_score"`
	Status            model.QCStatus `json:"status"`
	ViolatedRules     []string       `json:"violated_rules"`
	ExcludedFromStats bool           `json:"excluded_from_stats"`
	OperatorName      string         `json:"operator_name"`
	Note              string         `json:"note"`
	InjectedOOC       bool           `json:"injected_ooc"`
}

// LotPreviewSummary 每个水平批号的预览统计。
type LotPreviewSummary struct {
	TestItemID   int64    `json:"test_item_id"`
	TestItemCode string   `json:"test_item_code"`
	TestItemName string   `json:"test_item_name"`
	DataType     string   `json:"data_type"`
	QCLotID      int64    `json:"qc_lot_id"`
	LevelName    string   `json:"level_name"`
	LotNo        string   `json:"lot_no"`
	Count        int      `json:"count"`
	RetestCount  int      `json:"retest_count"`
	InjectedOOC  int      `json:"injected_ooc"`
	Mean         *float64 `json:"mean"`
	SD           *float64 `json:"sd"`
	CVPercent    *float64 `json:"cv_percent"`
}

// PreviewChartBundle 预览用的分项目完整质控图数据包。
type PreviewChartBundle struct {
	Item    model.TestItem    `json:"item"`
	Lots    []model.QCLot     `json:"lots"`
	Records []GeneratedRecord `json:"records"`
}

// PreviewResult 模拟生成预览结果。
type PreviewResult struct {
	TotalCount           int                  `json:"total_count"`
	SkippedExistingCount int                  `json:"skipped_existing_count"`
	ExistingRecordCount  int                  `json:"existing_record_count"`
	SkippedNoLotItems    []string             `json:"skipped_no_lot_items,omitempty"`
	LotSummaries         []LotPreviewSummary  `json:"lot_summaries"`
	Records              []GeneratedRecord    `json:"records"`
	ChartBundles         []PreviewChartBundle `json:"chart_bundles,omitempty"`
}

// Generate 根据项目靶值与精细参数生成贴近检验科真实的质控数据。
func Generate(req GenerateRequest, bundles []TargetItemBundle, existingKeys map[string]bool) (PreviewResult, error) {
	start, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return PreviewResult{}, fmt.Errorf("开始日期格式无效: %w", err)
	}
	end, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return PreviewResult{}, fmt.Errorf("结束日期格式无效: %w", err)
	}
	if end.Before(start) {
		return PreviewResult{}, fmt.Errorf("结束日期不能早于开始日期")
	}
	if req.BatchesPerDay <= 0 {
		req.BatchesPerDay = 1
	}
	if req.BatchesPerDay > 2 {
		req.BatchesPerDay = 2
	}
	if req.Mode == "" {
		req.Mode = "stable"
	}
	if req.OOCCount < 0 {
		req.OOCCount = 0
	}
	if req.OOCType == "" {
		req.OOCType = "random"
	}
	if req.SDScale <= 0 {
		req.SDScale = 0.75
	}
	if req.DriftTotalSD == 0 && req.Mode == "drift" {
		req.DriftTotalSD = 1.4
	}
	if req.DriftStartRatio <= 0 || req.DriftStartRatio >= 1 {
		req.DriftStartRatio = 0.5
	}

	var dates []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if req.SkipWeekends && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
			continue
		}
		dates = append(dates, d.Format("2006-01-02"))
	}
	if len(dates) == 0 {
		return PreviewResult{}, fmt.Errorf("所选日期范围内无有效工作日")
	}

	seed1 := req.Seed
	if seed1 == 0 {
		seed1 = uint64(time.Now().UnixNano())
	}
	rng := rand.New(rand.NewPCG(seed1, seed1^0x9e3779b97f4a7c15))

	type slot struct {
		date  string
		batch int
	}
	var slots []slot
	for _, dt := range dates {
		for b := 1; b <= req.BatchesPerDay; b++ {
			slots = append(slots, slot{date: dt, batch: b})
		}
	}

	var out PreviewResult
	var tempID int64 = 1

	for _, bundle := range bundles {
		it := bundle.Item

		// 同项目跨水平共享日噪（若开启 CorrelatedLevels）
		sharedNoise := make([]float64, len(slots))
		if req.CorrelatedLevels {
			for i := range slots {
				sharedNoise[i] = rng.NormFloat64() * req.SDScale
			}
		}

		for _, lot := range bundle.Lots {
			isPCRNeg := it.DataType == model.DataTypePCRCt && lot.TargetSD <= 0 && strings.TrimSpace(lot.ExpectedValue) != ""
			if it.DataType.IsNumeric() && !isPCRNeg && lot.TargetSD <= 0 {
				return PreviewResult{}, fmt.Errorf("项目 %s (%s) 批号 %s 靶值 SD 必须大于 0", it.Name, lot.LevelName, lot.LotNo)
			}

			type indexedSlot struct {
				origIdx int
				sl      slot
			}
			var activeSlots []indexedSlot
			for idx, sl := range slots {
				key := fmt.Sprintf("%d|%s|%d", lot.ID, sl.date, sl.batch)
				if req.SkipExisting && existingKeys[key] {
					out.SkippedExistingCount++
					continue
				}
				activeSlots = append(activeSlots, indexedSlot{origIdx: idx, sl: sl})
			}
			if len(activeSlots) == 0 {
				continue
			}

			oocIdxSet := pickOOCIndices(rng, len(activeSlots), req)

			var vals []float64
			retestCnt := 0
			oocCnt := 0
			decimals := decimalsForSD(lot.TargetSD)
			if req.PrecisionDecimals >= 0 && req.PrecisionDecimals <= 4 {
				decimals = req.PrecisionDecimals
			}

			for idx, isl := range activeSlots {
				sl := isl.sl
				isOOC := oocIdxSet[idx]
				var rawStr string
				var numPtr *float64

				switch it.DataType {
				case model.DataTypeQualitative:
					rawStr, numPtr = genQualitative(rng, it, lot, isOOC)
				case model.DataTypeSemiQuantitative:
					rawStr = genSemiQuantitative(rng, it, lot, isOOC)
				default:
					if isPCRNeg {
						if isOOC {
							v := roundTo(32.0+rng.Float64()*4.0, 2)
							rawStr = strconv.FormatFloat(v, 'f', 2, 64)
							numPtr = &v
						} else {
							rawStr = lot.ExpectedValue
						}
					} else {
						baseNoise := rng.NormFloat64() * req.SDScale
						if req.CorrelatedLevels {
							baseNoise = 0.7*sharedNoise[isl.origIdx] + 0.3*baseNoise
						}
						v := genQuantitative(rng, lot, idx, len(activeSlots), req, isOOC, baseNoise)
						rounded := roundTo(v, decimals)
						rawStr = strconv.FormatFloat(rounded, 'f', decimals, 64)
						numPtr = &rounded
						if !(isOOC && req.ExcludeOOCFromStats) {
							vals = append(vals, rounded)
						}
					}
				}

				if isOOC {
					oocCnt++
				}
				rec := GeneratedRecord{
					ID:                tempID,
					TestItemID:        it.ID,
					TestItemCode:      it.Code,
					TestItemName:      it.Name,
					QCLotID:           lot.ID,
					LevelName:         lot.LevelName,
					LotNo:             lot.LotNo,
					MeasuredAt:        sl.date,
					BatchNo:           sl.batch,
					RunType:           string(model.RunTypeRoutine),
					RawValue:          rawStr,
					NumericValue:      numPtr,
					Status:            model.StatusInControl,
					ViolatedRules:     []string{},
					ExcludedFromStats: isOOC && req.ExcludeOOCFromStats,
					OperatorName:      req.OperatorName,
					Note:              req.Note,
					InjectedOOC:       isOOC,
				}
				tempID++
				out.Records = append(out.Records, rec)

				if isOOC && req.AutoRetest {
					retestBatch := sl.batch + 1
					rKey := fmt.Sprintf("%d|%s|%d", lot.ID, sl.date, retestBatch)
					if !req.SkipExisting || !existingKeys[rKey] {
						var rRaw string
						var rNum *float64
						switch it.DataType {
						case model.DataTypeQualitative:
							rRaw, rNum = genQualitative(rng, it, lot, false)
						case model.DataTypeSemiQuantitative:
							rRaw = lot.ExpectedValue
							if rRaw == "" && len(it.SemiLevels) > 0 {
								rRaw = it.SemiLevels[0]
							}
						default:
							if isPCRNeg {
								rRaw = lot.ExpectedValue
							} else {
								rv := roundTo(lot.TargetMean+clamp(rng.NormFloat64()*0.45+req.BiasSD*0.3, -1.2, 1.2)*lot.TargetSD, decimals)
								rRaw = strconv.FormatFloat(rv, 'f', decimals, 64)
								rNum = &rv
							}
						}
						retestNote := "失控后复测"
						if req.Note != "" {
							retestNote = req.Note + " (失控后复测)"
						}
						out.Records = append(out.Records, GeneratedRecord{
							ID:            tempID,
							TestItemID:    it.ID,
							TestItemCode:  it.Code,
							TestItemName:  it.Name,
							QCLotID:       lot.ID,
							LevelName:     lot.LevelName,
							LotNo:         lot.LotNo,
							MeasuredAt:    sl.date,
							BatchNo:       retestBatch,
							RunType:       string(model.RunTypeRetest),
							RawValue:      rRaw,
							NumericValue:  rNum,
							Status:        model.StatusInControl,
							ViolatedRules: []string{},
							OperatorName:  req.OperatorName,
							Note:          retestNote,
						})
						tempID++
						retestCnt++
					}
				}
			}

			summary := LotPreviewSummary{
				TestItemID:   it.ID,
				TestItemCode: it.Code,
				TestItemName: it.Name,
				DataType:     string(it.DataType),
				QCLotID:      lot.ID,
				LevelName:    lot.LevelName,
				LotNo:        lot.LotNo,
				Count:        len(activeSlots),
				RetestCount:  retestCnt,
				InjectedOOC:  oocCnt,
			}
			if len(vals) > 0 {
				m, sd, cv := calcBasicStats(vals)
				summary.Mean = &m
				summary.SD = &sd
				if cv != nil {
					summary.CVPercent = cv
				}
			}
			out.LotSummaries = append(out.LotSummaries, summary)
		}
	}

	out.TotalCount = len(out.Records)
	if out.LotSummaries == nil {
		out.LotSummaries = []LotPreviewSummary{}
	}
	if out.Records == nil {
		out.Records = []GeneratedRecord{}
	}
	return out, nil
}

func pickOOCIndices(rng *rand.Rand, total int, req GenerateRequest) map[int]bool {
	res := make(map[int]bool)
	if req.Mode != "ooc" || req.OOCCount <= 0 || total == 0 {
		return res
	}
	cnt := min(req.OOCCount, total)

	if req.OOCType == "systematic" && total >= 2 {
		pairs := min(cnt, total/2)
		used := make(map[int]bool)
		for range pairs {
			for range 20 {
				start := rng.IntN(total - 1)
				if !used[start] && !used[start+1] {
					res[start] = true
					res[start+1] = true
					used[start] = true
					used[start+1] = true
					break
				}
			}
		}
		return res
	}

	perm := rng.Perm(total)
	for i := range cnt {
		res[perm[i]] = true
	}
	return res
}

func genQuantitative(rng *rand.Rand, lot model.QCLot, idx, total int, req GenerateRequest, isOOC bool, baseNoise float64) float64 {
	if isOOC {
		if req.OOCType == "systematic" {
			z := 2.3 + rng.Float64()*0.35
			return lot.TargetMean + z*lot.TargetSD
		}
		sign := 1.0
		if rng.IntN(2) == 0 {
			sign = -1.0
		}
		z := sign * (3.25 + rng.Float64()*0.55)
		return lot.TargetMean + z*lot.TargetSD
	}

	z := clamp(baseNoise+req.BiasSD, -2.5, 2.5)
	if req.Mode == "drift" && total > 1 {
		startIdx := int(float64(total) * req.DriftStartRatio)
		if idx >= startIdx {
			progress := float64(idx-startIdx+1) / float64(max(1, total-startIdx))
			z = clamp(baseNoise+req.BiasSD+req.DriftTotalSD*progress, -2.8, 2.8)
		}
	}
	return lot.TargetMean + z*lot.TargetSD
}

func genQualitative(rng *rand.Rand, item model.TestItem, lot model.QCLot, isOOC bool) (string, *float64) {
	exp := strings.TrimSpace(lot.ExpectedValue)
	if exp == "" {
		if len(item.QualOptions) > 0 {
			exp = item.QualOptions[0]
		} else {
			exp = "阴性"
		}
	}
	val := exp
	if isOOC {
		for _, opt := range item.QualOptions {
			if strings.TrimSpace(opt) != exp {
				val = opt
				break
			}
		}
		if val == exp {
			if exp == "阴性" {
				val = "阳性"
			} else {
				val = "阴性"
			}
		}
	}

	var numPtr *float64
	if strings.TrimSpace(item.Unit) != "" {
		var sco float64
		if strings.Contains(val, "阴") {
			sco = roundTo(clamp(0.22+rng.NormFloat64()*0.06, 0.05, 0.65), 2)
		} else {
			sco = roundTo(clamp(35.0+rng.NormFloat64()*3.5, 5.0, 80.0), 2)
		}
		numPtr = &sco
	}
	return val, numPtr
}

func genSemiQuantitative(rng *rand.Rand, item model.TestItem, lot model.QCLot, isOOC bool) string {
	levels := item.SemiLevels
	if len(levels) == 0 {
		return lot.ExpectedValue
	}
	expIdx := slices.Index(levels, strings.TrimSpace(lot.ExpectedValue))
	if expIdx < 0 {
		expIdx = 0
	}

	if isOOC {
		jump := item.SemiTolerance + 1
		if expIdx+jump < len(levels) {
			return levels[expIdx+jump]
		}
		if expIdx-jump >= 0 {
			return levels[expIdx-jump]
		}
		if expIdx == 0 {
			return levels[len(levels)-1]
		}
		return levels[0]
	}

	if item.SemiTolerance > 0 && rng.Float64() < 0.25 {
		delta := 1
		if rng.IntN(2) == 0 {
			delta = -1
		}
		targetIdx := expIdx + delta
		if targetIdx >= 0 && targetIdx < len(levels) {
			return levels[targetIdx]
		}
	}
	return levels[expIdx]
}

func decimalsForSD(sd float64) int {
	if sd <= 0 {
		return 2
	}
	switch {
	case sd < 0.05:
		return 3
	case sd < 0.5:
		return 2
	case sd < 5:
		return 1
	default:
		return 0
	}
}

func roundTo(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

func clamp(v, minV, maxV float64) float64 {
	return max(minV, min(maxV, v))
}

func calcBasicStats(vals []float64) (mean float64, sd float64, cv *float64) {
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	m := sum / float64(len(vals))
	mean = math.Round(m*1000) / 1000
	if len(vals) >= 2 {
		sq := 0.0
		for _, v := range vals {
			d := v - m
			sq += d * d
		}
		s := math.Sqrt(sq / float64(len(vals)-1))
		sd = math.Round(s*1000) / 1000
		if math.Abs(m) > 1e-9 {
			c := math.Round(s/math.Abs(m)*10000) / 100
			cv = &c
		}
	}
	return mean, sd, cv
}
