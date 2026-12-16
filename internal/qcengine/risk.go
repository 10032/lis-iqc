package qcengine

import (
	"math"
	"math/rand/v2"
)

// PowerPoint 单个系统误差水平下的蒙特卡洛检出概率。
type PowerPoint struct {
	DeltaSE float64 `json:"delta_se"`
	Ped     float64 `json:"ped"` // 0.0 - 1.0
}

// PowerCurveResult 蒙特卡洛功效曲线与假失控率结果。
type PowerCurveResult struct {
	Pfr    float64      `json:"pfr"` // DeltaSE=0 时的假失控概率
	Points []PowerPoint `json:"points"`
	Trials int          `json:"trials"`
}

// RiskDesignResult CLSI C24-Ed4 Parvin MaxE(Nuf) 风险质控策略设计结果。
type RiskDesignResult struct {
	Sigma              float64          `json:"sigma"`
	CriticalSE         float64          `json:"critical_se"`
	PedAtCriticalSE    float64          `json:"ped_at_critical_se"`
	Pfr                float64          `json:"pfr"`
	DailyPatientCount  int              `json:"daily_patient_count"`
	TargetMaxENuf      float64          `json:"target_max_enuf"`
	RecommendedRunSize int              `json:"recommended_run_size"`
	DailyQCFrequency   int              `json:"daily_qc_frequency"`
	PowerCurve         PowerCurveResult `json:"power_curve"`
	SigmaRec           SigmaRecommendation `json:"sigma_recommendation"`
	StrategySummary    string           `json:"strategy_summary"`
}

// RunPowerSimulation 对给定规则集与水平数跑蒙特卡洛功效曲线（固定确定性种子保证可复现）。
func RunPowerSimulation(specs []RuleSpec, nLevels int, trials int) PowerCurveResult {
	if nLevels < 1 {
		nLevels = 2
	}
	if trials <= 0 {
		trials = 3000
	}
	// 仅保留失控级别规则用于功效曲线统计
	var oocSpecs []RuleSpec
	for _, s := range specs {
		if s.Level == "out_of_control" {
			oocSpecs = append(oocSpecs, s)
		}
	}

	deltas := []float64{0, 0.5, 1.0, 1.5, 2.0, 2.5, 3.0, 3.5, 4.0, 5.0}
	rng := rand.New(rand.NewPCG(20261211, 15189))
	windowBatches := 12 // 模拟连续12批序列，在最后1批观察累计规则与跨水平规则触发率

	pts := make([]PowerPoint, 0, len(deltas))
	pfr := 0.0

	for _, d := range deltas {
		detected := 0
		for t := 0; t < trials; t++ {
			seq := make([]RecordPoint, 0, windowBatches*nLevels)
			var recID int64 = 1
			for b := 1; b <= windowBatches; b++ {
				for lv := 1; lv <= nLevels; lv++ {
					z := rng.NormFloat64() + d
					seq = append(seq, RecordPoint{
						RecordID:   recID,
						LotID:      int64(lv),
						MeasuredAt: "2026-01-01",
						BatchNo:    b,
						ZScore:     z,
					})
					recID++
				}
			}
			vsMap := EvaluateQuantitative(seq, oocSpecs)
			// 检查最后一批任意水平是否被检出
			lastStart := int64((windowBatches-1)*nLevels + 1)
			hit := false
			for id := lastStart; id < recID; id++ {
				if len(vsMap[id]) > 0 {
					hit = true
					break
				}
			}
			if hit {
				detected++
			}
		}
		rate := math.Round((float64(detected)/float64(trials))*10000) / 10000
		if d == 0 {
			pfr = rate
		}
		pts = append(pts, PowerPoint{DeltaSE: d, Ped: rate})
	}

	return PowerCurveResult{
		Pfr:    pfr,
		Points: pts,
		Trials: trials,
	}
}

// ComputeRiskDesign 基于 Parvin MaxE(Nuf) 计算两次质控间最大允许病人标本数（Run Size）。
func ComputeRiskDesign(sigma float64, dailyPatients int, targetMaxENuf float64, specs []RuleSpec, nLevels int) RiskDesignResult {
	if dailyPatients <= 0 {
		dailyPatients = 200
	}
	if targetMaxENuf <= 0 {
		targetMaxENuf = 1.0
	}

	curve := RunPowerSimulation(specs, nLevels, 2500)
	critSE := math.Max(0.5, sigma-1.65)
	ped := interpolatePed(curve.Points, critSE)

	// Parvin 简化稳态近似：MaxE(Nuf) ≈ RunSize * (1 - Ped) / max(Ped, 0.01)
	var runSize int
	if ped >= 0.995 {
		runSize = dailyPatients
	} else {
		denom := math.Max(1.0-ped, 0.005)
		raw := targetMaxENuf * math.Max(ped, 0.02) / denom
		runSize = int(math.Floor(raw))
	}
	if runSize < 10 {
		runSize = 10
	}
	if runSize > dailyPatients {
		runSize = dailyPatients
	}

	freq := int(math.Ceil(float64(dailyPatients) / float64(runSize)))
	if freq < 1 {
		freq = 1
	}

	sigRec := RecommendBySigma(sigma)
	return RiskDesignResult{
		Sigma:              math.Round(sigma*100) / 100,
		CriticalSE:         math.Round(critSE*100) / 100,
		PedAtCriticalSE:    math.Round(ped*1000) / 1000,
		Pfr:                curve.Pfr,
		DailyPatientCount:  dailyPatients,
		TargetMaxENuf:      targetMaxENuf,
		RecommendedRunSize: runSize,
		DailyQCFrequency:   freq,
		PowerCurve:         curve,
		SigmaRec:           sigRec,
		StrategySummary:    sigRec.Summary,
	}
}

func interpolatePed(pts []PowerPoint, x float64) float64 {
	if len(pts) == 0 {
		return 0.9
	}
	if x <= pts[0].DeltaSE {
		return pts[0].Ped
	}
	for i := 1; i < len(pts); i++ {
		if x <= pts[i].DeltaSE {
			t := (x - pts[i-1].DeltaSE) / (pts[i].DeltaSE - pts[i-1].DeltaSE)
			return pts[i-1].Ped + t*(pts[i].Ped-pts[i-1].Ped)
		}
	}
	return pts[len(pts)-1].Ped
}
