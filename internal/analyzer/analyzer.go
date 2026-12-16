package analyzer

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"gonum.org/v1/gonum/stat"

	"lis-iqc/internal/model"
)

// DiagnoseOutOfControl 根据触发规则、z分数、同批其他水平情况生成离线诊断建议。
func DiagnoseOutOfControl(item model.TestItem, rec model.QCRecord, peerRecords []model.QCRecord) model.AutoDiagnosis {
	if item.DataType == model.DataTypeQualitative || item.DataType == model.DataTypeSemiQuantitative {
		return model.AutoDiagnosis{
			ErrorType:      "qualitative",
			ErrorTypeLabel: "定性/半定量结果偏离预期",
			ScopeHint:      "非定量项目结果与预期靶值不符，需复查试剂与质控品状态。",
			PossibleCauses: []string{
				"质控品失效、融化不充分或混匀不均",
				"试剂条/试剂盒批号变更、受潮或过期",
				"加样量异常、温育时间或判读阈值偏移",
			},
			SuggestedActions: []string{
				"重新混匀质控品或启用新复溶质控品复测",
				"核对试剂有效期及储存温度，必要时更换试剂批号",
				"清洁光学判读窗口/检查加样器，复测在控后方可放行",
			},
			DraftCause:  "疑似质控品混匀不均或试剂灵敏度波动导致定性/半定量结果偏离预期。",
			DraftAction: "已核查质控品与试剂有效期，重新混匀后复测确认。",
		}
	}

	hasRandom := false
	hasSystematic := false
	for _, r := range rec.ViolatedRules {
		switch r {
		case "1-3s", "R-4s":
			hasRandom = true
		case "2-2s", "2of3-2s", "3-1s", "4-1s", "7T", "8x", "10x", "12x":
			hasSystematic = true
		}
	}

	// 检查同批次其他水平是否同向失控
	multiLevelAbnormal := false
	sameDirection := false
	for _, p := range peerRecords {
		if p.ID == rec.ID || p.QCLotID == rec.QCLotID {
			continue
		}
		if p.Status == model.StatusOutOfControl || p.Status == model.StatusWarning {
			multiLevelAbnormal = true
			if rec.ZScore != nil && p.ZScore != nil && ((*rec.ZScore > 0 && *p.ZScore > 0) || (*rec.ZScore < 0 && *p.ZScore < 0)) {
				sameDirection = true
			}
		}
	}

	scopeHint := "仅当前单个水平失控，优先排查该水平质控品本身（复溶、混匀、蒸发、效期或拿错瓶）。"
	if multiLevelAbnormal && sameDirection {
		scopeHint = "同批次多水平呈同向偏移，提示仪器/试剂系统性共因，优先排查定标、试剂批号与公共管路。"
	} else if multiLevelAbnormal {
		scopeHint = "同批次多个水平异常，建议核查仪器加样系统、温控及质控品复溶操作。"
	}

	diag := model.AutoDiagnosis{
		ScopeHint: scopeHint,
	}

	switch {
	case hasRandom && !hasSystematic:
		diag.ErrorType = "random"
		diag.ErrorTypeLabel = "随机误差为主"
		diag.PossibleCauses = []string{
			"样本针/试剂针吸样气泡或轻微挂液、堵针",
			"质控品复溶体积不准或复溶后混匀不充分",
			"比色杯脏污或瞬间电源/环境波动",
		}
		diag.SuggestedActions = []string{
			"检查质控品液面是否有气泡并重新颠倒混匀后复测",
			"执行加样针清洗与管路排气泡程序",
			"复测结果在控后记录放行；若仍失控则更换新开瓶质控品",
		}
		diag.DraftCause = fmt.Sprintf("触发 %s 规则，提示随机误差（疑似加样气泡或质控品混匀不均）。", strings.Join(rec.ViolatedRules, "/"))
		diag.DraftAction = "检查加样针并重新混匀质控品后立即复测，确认在控。"
	case hasSystematic && !hasRandom:
		diag.ErrorType = "systematic"
		diag.ErrorTypeLabel = "系统误差为主"
		diag.PossibleCauses = []string{
			"仪器校准曲线漂移或长时间未重新定标",
			"试剂开瓶过久挥发、变质或新换试剂批号未校准",
			"反应温度、光源老化或质控品长期冻融蒸发浓缩",
		}
		diag.SuggestedActions = []string{
			"核查试剂开瓶天数与批号，必要时更换新试剂",
			"执行项目重新定标（Calibration）后复测所有水平质控品",
			"如更换了质控品批号或长期稳定偏移，核实是否需重新确立靶值",
		}
		diag.DraftCause = fmt.Sprintf("触发 %s 规则，提示系统性偏移/漂移（疑似定标漂移或试剂状态变化）。", strings.Join(rec.ViolatedRules, "/"))
		diag.DraftAction = "核查试剂状态并重新定标后复测质控，确认系统偏移消除。"
	default:
		diag.ErrorType = "mixed"
		diag.ErrorTypeLabel = "复合误差（随机+系统）"
		diag.PossibleCauses = []string{
			"仪器同时存在定标漂移与加样精度下降",
			"质控品变质/过期或试剂通道污染",
		}
		diag.SuggestedActions = []string{
			"暂停报告审核，先排查质控品效期并更换新复溶质控品",
			"执行仪器维护保养、清洗流路后重新定标并复测全水平",
		}
		diag.DraftCause = fmt.Sprintf("触发 %s 规则，存在复合误差风险。", strings.Join(rec.ViolatedRules, "/"))
		diag.DraftAction = "暂停相关样本放行，完成流路清洗、重新定标并换用新质控品复测。"
	}
	return diag
}

// ComputeLotStats 计算单个批号水平在给定记录集合上的统计指标。
func ComputeLotStats(item model.TestItem, lot model.QCLot, records []model.QCRecord) model.LotStats {
	st := model.LotStats{
		TestItemID:    item.ID,
		TestItemCode:  item.Code,
		TestItemName:  item.Name,
		Unit:          item.Unit,
		DataType:      item.DataType,
		QCLotID:       lot.ID,
		LevelName:     lot.LevelName,
		LotNo:         lot.LotNo,
		TargetMean:    lot.TargetMean,
		TargetSD:      lot.TargetSD,
		ExpectedValue: lot.ExpectedValue,
		AllowedCV:     item.AllowedCV,
		TEaPercent:    item.TEaPercent,
	}

	vals := make([]float64, 0, len(records))
	for _, r := range records {
		if lot.ID > 0 && r.QCLotID > 0 && r.QCLotID != lot.ID {
			continue
		}
		st.TotalCount++
		if r.ExcludedFromStats {
			st.ExcludedCount++
			continue
		}
		st.ValidCount++
		switch r.Status {
		case model.StatusInControl:
			st.InControlCnt++
		case model.StatusWarning:
			st.WarningCnt++
		case model.StatusOutOfControl:
			st.OutControlCnt++
		}
		if r.NumericValue != nil {
			vals = append(vals, *r.NumericValue)
		}
	}

	if st.ValidCount > 0 {
		st.InControlRate = math.Round(float64(st.InControlCnt+st.WarningCnt)/float64(st.ValidCount)*10000) / 100
	}

	if item.DataType.IsNumeric() && len(vals) > 0 {
		mean := stat.Mean(vals, nil)
		var sd float64
		if len(vals) >= 2 {
			mean, sd = stat.MeanStdDev(vals, nil)
		}
		meanRound := math.Round(mean*1000) / 1000
		st.Mean = &meanRound

		if lot.TargetMean != 0 {
			bias := (mean - lot.TargetMean) / math.Abs(lot.TargetMean) * 100
			biasRound := math.Round(bias*100) / 100
			st.BiasPercent = &biasRound
		}

		if len(vals) >= 2 {
			sdRound := math.Round(sd*1000) / 1000
			st.SD = &sdRound

			if math.Abs(mean) > 1e-9 {
				cv := sd / math.Abs(mean) * 100
				cvRound := math.Round(cv*100) / 100
				st.CVPercent = &cvRound

				if item.AllowedCV > 0 {
					pass := cv <= item.AllowedCV
					st.CVPass = &pass
				}
				if item.TEaPercent > 0 && cv > 0 {
					absBias := 0.0
					if st.BiasPercent != nil {
						absBias = math.Abs(*st.BiasPercent)
					}
					sigma := (item.TEaPercent - absBias) / cv
					sigmaRound := math.Round(sigma*100) / 100
					st.Sigma = &sigmaRound
				}
			}
		}
	}
	return st
}

// BuildMonthlyNarrative 根据月度统计和失控事件生成结构化中文月度分析文字。
func BuildMonthlyNarrative(month string, instrumentName string, stats []model.LotStats, events []model.OutOfControlEvent) string {
	if len(stats) == 0 {
		return fmt.Sprintf("%s %s 本月暂无质控数据记录。", month, instrumentName)
	}

	totalValid := 0
	totalInCtrl := 0
	totalOut := 0
	var cvFailed []string
	var lowSigma []string

	for _, s := range stats {
		totalValid += s.ValidCount
		totalInCtrl += s.InControlCnt + s.WarningCnt
		totalOut += s.OutControlCnt
		if s.CVPass != nil && !*s.CVPass && s.CVPercent != nil {
			cvFailed = append(cvFailed, fmt.Sprintf("%s(%s CV=%.2f%% > 允许%.2f%%)", s.TestItemName, s.LevelName, *s.CVPercent, s.AllowedCV))
		}
		if s.Sigma != nil && *s.Sigma < 3.0 {
			lowSigma = append(lowSigma, fmt.Sprintf("%s(%s σ=%.2f)", s.TestItemName, s.LevelName, *s.Sigma))
		}
	}

	overallRate := 0.0
	if totalValid > 0 {
		overallRate = float64(totalInCtrl) / float64(totalValid) * 100
	}

	randomCnt, sysCnt, mixedCnt, qualCnt := 0, 0, 0, 0
	reviewedCnt := 0
	for _, ev := range events {
		switch ev.ErrorType {
		case "random":
			randomCnt++
		case "systematic":
			sysCnt++
		case "mixed":
			mixedCnt++
		default:
			qualCnt++
		}
		if ev.Status == model.EventReviewed {
			reviewedCnt++
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "一、总体运行情况：%s %s 共开展室内质控有效测定 %d 项次（涵盖 %d 个项目水平批号），总体在控/符合率为 %.2f%%，共发生失控 %d 次。",
		month, instrumentName, totalValid, len(stats), overallRate, len(events))

	if len(events) > 0 {
		fmt.Fprintf(&sb, " 失控原因分布：随机误差 %d 次、系统误差 %d 次、复合误差 %d 次、定性/半定量偏离 %d 次；已完成审核闭环 %d/%d 次。",
			randomCnt, sysCnt, mixedCnt, qualCnt, reviewedCnt, len(events))
	} else {
		sb.WriteString(" 本月无失控记录，整体精密度与准确度保持良好。")
	}

	sb.WriteString("\n二、质量目标与精密度评估：")
	if len(cvFailed) == 0 && len(lowSigma) == 0 {
		sb.WriteString("已配置质量目标的项目 CV% 与西格玛（σ）水平均处于可接受范围。")
	} else {
		if len(cvFailed) > 0 {
			fmt.Fprintf(&sb, "以下项目本月 CV%% 超出允许上限，需重点关注：%s。", strings.Join(cvFailed, "、"))
		}
		if len(lowSigma) > 0 {
			fmt.Fprintf(&sb, " 以下项目 σ < 3.0（性能偏低）：%s。", strings.Join(lowSigma, "、"))
		}
	}

	sb.WriteString("\n三、下月持续改进建议：")
	switch {
	case sysCnt > randomCnt && sysCnt > 0:
		sb.WriteString("本月系统性漂移占比较高，建议加强日常校准周期管理，规范试剂开瓶效期标记，并在更换试剂批号前做好比对验证。")
	case len(cvFailed) > 0:
		sb.WriteString("针对精密度偏高项目，建议在下月初执行加样系统与光路深度保养，检查质控品复溶及冷藏保存稳定性。")
	case len(events) > reviewedCnt:
		sb.WriteString("尚有未完成审核闭环的失控记录，请组长及时复核纠正措施与复测结果。")
	default:
		sb.WriteString("继续严格执行每日开机质控与 Westgard 多规则判读，保持仪器日常维护频率。")
	}

	return sb.String()
}

// CumulativeTargetResult 累积靶值试算结果。
type CumulativeTargetResult struct {
	Count int     `json:"count"`
	Mean  float64 `json:"mean"`
	SD    float64 `json:"sd"`
	CV    float64 `json:"cv_percent"`
}

// CalculateCumulativeTarget 根据历史未剔除在控记录试算累积均值与 SD。
func CalculateCumulativeTarget(records []model.QCRecord) (CumulativeTargetResult, error) {
	vals := make([]float64, 0, len(records))
	for _, r := range records {
		if r.ExcludedFromStats || r.Status == model.StatusOutOfControl || r.NumericValue == nil {
			continue
		}
		vals = append(vals, *r.NumericValue)
	}
	if len(vals) < 2 {
		return CumulativeTargetResult{}, fmt.Errorf("至少需要 2 条未剔除的在控记录才能试算累积靶值（当前 %d 条）", len(vals))
	}
	mean, sd := stat.MeanStdDev(vals, nil)
	cv := 0.0
	if math.Abs(mean) > 1e-9 {
		cv = sd / math.Abs(mean) * 100
	}
	return CumulativeTargetResult{
		Count: len(vals),
		Mean:  math.Round(mean*1000) / 1000,
		SD:    math.Round(sd*1000) / 1000,
		CV:    math.Round(cv*100) / 100,
	}, nil
}

// CommonTEaPresets 返回常见生化/血常规项目的质量目标参考值。
func CommonTEaPresets() []struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	AllowedCV  float64 `json:"allowed_cv"`
	TEaPercent float64 `json:"tea_percent"`
} {
	return slices.Clone([]struct {
		Code       string  `json:"code"`
		Name       string  `json:"name"`
		AllowedCV  float64 `json:"allowed_cv"`
		TEaPercent float64 `json:"tea_percent"`
	}{
		{Code: "GLU", Name: "葡萄糖", AllowedCV: 2.5, TEaPercent: 7.0},
		{Code: "ALT", Name: "丙氨酸氨基转移酶", AllowedCV: 4.0, TEaPercent: 16.0},
		{Code: "AST", Name: "天门冬氨酸氨基转移酶", AllowedCV: 4.0, TEaPercent: 15.0},
		{Code: "UREA", Name: "尿素", AllowedCV: 3.0, TEaPercent: 8.0},
		{Code: "CREA", Name: "肌酐", AllowedCV: 3.5, TEaPercent: 12.0},
		{Code: "UA", Name: "尿酸", AllowedCV: 3.0, TEaPercent: 12.0},
		{Code: "TC", Name: "总胆固醇", AllowedCV: 3.0, TEaPercent: 9.0},
		{Code: "TG", Name: "甘油三酯", AllowedCV: 4.0, TEaPercent: 14.0},
		{Code: "TP", Name: "总蛋白", AllowedCV: 2.0, TEaPercent: 5.0},
		{Code: "ALB", Name: "白蛋白", AllowedCV: 2.5, TEaPercent: 6.0},
		{Code: "TBIL", Name: "总胆红素", AllowedCV: 4.0, TEaPercent: 15.0},
		{Code: "K", Name: "钾", AllowedCV: 1.5, TEaPercent: 4.0},
		{Code: "NA", Name: "钠", AllowedCV: 1.0, TEaPercent: 3.0},
		{Code: "CL", Name: "氯", AllowedCV: 1.5, TEaPercent: 4.0},
		{Code: "CA", Name: "钙", AllowedCV: 2.0, TEaPercent: 5.0},
		{Code: "WBC", Name: "白细胞计数", AllowedCV: 3.5, TEaPercent: 15.0},
		{Code: "RBC", Name: "红细胞计数", AllowedCV: 1.8, TEaPercent: 6.0},
		{Code: "HGB", Name: "血红蛋白", AllowedCV: 1.5, TEaPercent: 6.0},
		{Code: "PLT", Name: "血小板计数", AllowedCV: 5.0, TEaPercent: 20.0},
		{Code: "CRP", Name: "C反应蛋白", AllowedCV: 5.0, TEaPercent: 20.0},
	})
}
