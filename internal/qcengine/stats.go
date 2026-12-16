package qcengine

import (
	"math"

	"gonum.org/v1/gonum/stat"
	"gonum.org/v1/gonum/stat/distuv"
)

// EWMAPoint 指数加权移动平均（EWMA）单点结果（仅作早期漂移预警，不判失控）。
type EWMAPoint struct {
	RecordID   int64   `json:"record_id"`
	MeasuredAt string  `json:"measured_at"`
	BatchNo    int     `json:"batch_no"`
	EWMA       float64 `json:"ewma"`
	UCL        float64 `json:"ucl"`
	LCL        float64 `json:"lcl"`
	Alert      bool    `json:"alert"`
}

// ComputeEWMA 计算 EWMA 序列（推荐默认 lambda=0.2, L=2.7）。
func ComputeEWMA(points []RecordPoint, lambda, L float64) []EWMAPoint {
	if lambda <= 0 || lambda >= 1 {
		lambda = 0.2
	}
	if L <= 0 {
		L = 2.7
	}
	res := make([]EWMAPoint, 0, len(points))
	ewma := 0.0
	idx := 0
	for _, p := range points {
		if p.Excluded {
			continue
		}
		idx++
		ewma = lambda*p.ZScore + (1.0-lambda)*ewma
		sigmaE := math.Sqrt((lambda / (2.0 - lambda)) * (1.0 - math.Pow(1.0-lambda, float64(2*idx))))
		lim := L * sigmaE
		res = append(res, EWMAPoint{
			RecordID:   p.RecordID,
			MeasuredAt: p.MeasuredAt,
			BatchNo:    p.BatchNo,
			EWMA:       math.Round(ewma*1000) / 1000,
			UCL:        math.Round(lim*1000) / 1000,
			LCL:        math.Round(-lim*1000) / 1000,
			Alert:      math.Abs(ewma) > lim,
		})
	}
	return res
}

// GrubbsResult 迭代 Grubbs 离群值检验结果。
type GrubbsResult struct {
	TotalCount     int       `json:"total_count"`
	CleanCount     int       `json:"clean_count"`
	OutlierIndices []int     `json:"outlier_indices"`
	OutlierValues  []float64 `json:"outlier_values"`
	Mean           float64   `json:"mean"`
	SD             float64   `json:"sd"`
	CVPercent      float64   `json:"cv_percent"`
}

// GrubbsOutliers 执行迭代 Grubbs 双侧离群值检验（alpha 默认 0.05）。
func GrubbsOutliers(values []float64, alpha float64) GrubbsResult {
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	type indexedVal struct {
		idx int
		val float64
	}
	work := make([]indexedVal, len(values))
	for i, v := range values {
		work[i] = indexedVal{idx: i, val: v}
	}

	var outIdx []int
	var outVals []float64

	for len(work) >= 4 {
		arr := make([]float64, len(work))
		for i, item := range work {
			arr[i] = item.val
		}
		mean, std := stat.MeanStdDev(arr, nil)
		if std <= 1e-12 {
			break
		}
		maxPos := 0
		maxDev := math.Abs(arr[0] - mean)
		for i := 1; i < len(arr); i++ {
			if d := math.Abs(arr[i] - mean); d > maxDev {
				maxDev = d
				maxPos = i
			}
		}
		G := maxDev / std
		n := float64(len(work))
		tDist := distuv.StudentsT{Mu: 0, Sigma: 1, Nu: n - 2}
		tCrit := tDist.Quantile(1.0 - alpha/(2.0*n))
		gCrit := ((n - 1.0) / math.Sqrt(n)) * math.Sqrt((tCrit*tCrit)/(n-2.0+tCrit*tCrit))

		if G <= gCrit {
			break
		}
		outIdx = append(outIdx, work[maxPos].idx)
		outVals = append(outVals, work[maxPos].val)
		work = append(work[:maxPos], work[maxPos+1:]...)
	}

	cleanArr := make([]float64, len(work))
	for i, item := range work {
		cleanArr[i] = item.val
	}
	var mean, sd, cv float64
	if len(cleanArr) > 0 {
		mean, sd = stat.MeanStdDev(cleanArr, nil)
		if math.Abs(mean) > 1e-9 && len(cleanArr) >= 2 {
			cv = (sd / math.Abs(mean)) * 100.0
		}
	}

	return GrubbsResult{
		TotalCount:     len(values),
		CleanCount:     len(cleanArr),
		OutlierIndices: outIdx,
		OutlierValues:  outVals,
		Mean:           math.Round(mean*1000) / 1000,
		SD:             math.Round(sd*10000) / 10000,
		CVPercent:      math.Round(cv*100) / 100,
	}
}

// LotCompareResult 新旧批号平行比对统计结果（Welch t 检验 + F 检验）。
type LotCompareResult struct {
	OldCount     int     `json:"old_count"`
	NewCount     int     `json:"new_count"`
	OldMean      float64 `json:"old_mean"`
	OldSD        float64 `json:"old_sd"`
	NewMean      float64 `json:"new_mean"`
	NewSD        float64 `json:"new_sd"`
	DiffMean     float64 `json:"diff_mean"`
	DiffPercent  float64 `json:"diff_percent"`
	TStatistic   float64 `json:"t_statistic"`
	TPValue      float64 `json:"t_p_value"`
	FStatistic   float64 `json:"f_statistic"`
	FPValue      float64 `json:"f_p_value"`
	MeanAligned  bool    `json:"mean_aligned"`  // p >= 0.05
	VarAligned   bool    `json:"var_aligned"`   // p >= 0.05
	Conclusion   string  `json:"conclusion"`
}

// ParallelLotCompare 对新旧批号平行测定数据进行 Welch t 检验与 F 检验。
func ParallelLotCompare(oldVals, newVals []float64) LotCompareResult {
	if len(oldVals) < 2 || len(newVals) < 2 {
		return LotCompareResult{
			OldCount:   len(oldVals),
			NewCount:   len(newVals),
			Conclusion: "样本量不足（新旧批号均需至少 2 次测定，推荐平行测 5–20 次）",
		}
	}
	m1, v1 := stat.MeanVariance(oldVals, nil)
	m2, v2 := stat.MeanVariance(newVals, nil)
	n1, n2 := float64(len(oldVals)), float64(len(newVals))
	sd1, sd2 := math.Sqrt(v1), math.Sqrt(v2)

	diff := m2 - m1
	diffPct := 0.0
	if math.Abs(m1) > 1e-9 {
		diffPct = (diff / math.Abs(m1)) * 100.0
	}

	// Welch's t-test
	se := math.Sqrt(v1/n1 + v2/n2)
	tStat := 0.0
	tP := 1.0
	if se > 1e-12 {
		tStat = math.Abs(diff) / se
		num := math.Pow(v1/n1+v2/n2, 2)
		den := math.Pow(v1/n1, 2)/(n1-1) + math.Pow(v2/n2, 2)/(n2-1)
		df := num / math.Max(den, 1e-9)
		tDist := distuv.StudentsT{Mu: 0, Sigma: 1, Nu: df}
		tP = 2.0 * (1.0 - tDist.CDF(tStat))
	}

	// F-test (two-sided)
	fStat := 1.0
	fP := 1.0
	if v1 > 1e-12 && v2 > 1e-12 {
		var d1, d2 float64
		if v1 >= v2 {
			fStat = v1 / v2
			d1, d2 = n1-1, n2-1
		} else {
			fStat = v2 / v1
			d1, d2 = n2-1, n1-1
		}
		fDist := distuv.F{D1: d1, D2: d2}
		fP = math.Min(1.0, 2.0*(1.0-fDist.CDF(fStat)))
	}

	meanOK := tP >= 0.05
	varOK := fP >= 0.05
	concl := "新旧批号均值与精密度均无统计学显著差异（p≥0.05），可直接延续或平滑切换。"
	if !meanOK && !varOK {
		concl = "新旧批号均值及离散度均存在显著差异（p<0.05），切勿沿用旧靶值，须按新批号重新定靶。"
	} else if !meanOK {
		concl = "新旧批号均值存在显著偏移（p<0.05），建议以新批号平行实测均值确立新靶值。"
	} else if !varOK {
		concl = "新旧批号精密度（方差）存在显著差异（p<0.05），建议观察并调整新批号 SD。"
	}

	return LotCompareResult{
		OldCount:    len(oldVals),
		NewCount:    len(newVals),
		OldMean:     math.Round(m1*1000) / 1000,
		OldSD:       math.Round(sd1*10000) / 10000,
		NewMean:     math.Round(m2*1000) / 1000,
		NewSD:       math.Round(sd2*10000) / 10000,
		DiffMean:    math.Round(diff*1000) / 1000,
		DiffPercent: math.Round(diffPct*100) / 100,
		TStatistic:  math.Round(tStat*1000) / 1000,
		TPValue:     math.Round(tP*10000) / 10000,
		FStatistic:  math.Round(fStat*1000) / 1000,
		FPValue:     math.Round(fP*10000) / 10000,
		MeanAligned: meanOK,
		VarAligned:  varOK,
		Conclusion:  concl,
	}
}

// MUResult ISO 15189 相对测量不确定度评定结果。
type MUResult struct {
	URwPercent  float64 `json:"u_rw_percent"`  // 期间精密度不确定度分量 (CV%)
	UBiasPercent float64 `json:"u_bias_percent"` // 偏倚不确定度分量 (|Bias%|/sqrt(3))
	UcPercent   float64 `json:"uc_percent"`    // 合成相对标准不确定度
	ExpandedU   float64 `json:"expanded_u"`    // 扩展不确定度 (k=2)
}

// ComputeMU 基于室内质控 CV% 与 Bias% 计算 ISO 15189 扩展测量不确定度。
func ComputeMU(cvPercent, biasPercent, k float64) MUResult {
	if k <= 0 {
		k = 2.0
	}
	uRw := math.Abs(cvPercent)
	uBias := math.Abs(biasPercent) / math.Sqrt(3.0)
	uc := math.Sqrt(uRw*uRw + uBias*uBias)
	U := k * uc
	return MUResult{
		URwPercent:   math.Round(uRw*100) / 100,
		UBiasPercent: math.Round(uBias*100) / 100,
		UcPercent:    math.Round(uc*100) / 100,
		ExpandedU:    math.Round(U*100) / 100,
	}
}
