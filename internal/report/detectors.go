package report

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"lis-iqc/internal/model"
	"lis-iqc/internal/qcengine"
)

// 1. 精密度检测：CV 超允许 CV，或较累积 CV 显著升高
func DetectPrecision(ds *Dataset) []Finding {
	var out []Finding
	for _, b := range ds.Bundles {
		if !b.Item.DataType.IsNumeric() {
			continue
		}
		for _, st := range b.LotStats {
			if st.CVPercent == nil || st.ValidCount < 5 {
				continue
			}
			if b.Item.AllowedCV > 0 && *st.CVPercent > b.Item.AllowedCV {
				sev := SeverityP1
				if *st.CVPercent > b.Item.AllowedCV*1.3 {
					sev = SeverityP0
				}
				out = append(out, Finding{
					ID:             fmt.Sprintf("prec-cv-%d", st.QCLotID),
					Severity:       sev,
					Category:       "精密度",
					InstrumentID:   b.Instrument.ID,
					InstrumentName: b.Instrument.Name,
					TestItemID:     b.Item.ID,
					TestItemCode:   b.Item.Code,
					TestItemName:   b.Item.Name,
					LevelName:      st.LevelName,
					Title:          fmt.Sprintf("%s (%s) CV%% 超标", b.Item.Name, st.LevelName),
					Summary:        fmt.Sprintf("%s · %s (%s) 实测 CV=%.2f%%，超出允许上限 %.2f%%。", b.Instrument.Name, b.Item.Name, st.LevelName, *st.CVPercent, b.Item.AllowedCV),
					Metrics:        map[string]any{"cv_percent": *st.CVPercent, "allowed_cv": b.Item.AllowedCV},
					Suggestion:     "检查仪器加样系统、试剂批间稳定性和温控，核实质控品复溶与混匀操作。",
				})
			}
		}
	}
	return out
}

// 2. 正确度检测：|Bias| 超 TEa/2 或均值偏离靶值 > 1SD
func DetectAccuracy(ds *Dataset) []Finding {
	var out []Finding
	for _, b := range ds.Bundles {
		if !b.Item.DataType.IsNumeric() {
			continue
		}
		lotMap := make(map[int64]model.QCLot)
		for _, l := range b.Lots {
			lotMap[l.ID] = l
		}
		for _, st := range b.LotStats {
			if st.Mean == nil || st.ValidCount < 5 {
				continue
			}
			if b.Item.TEaPercent > 0 && st.BiasPercent != nil && math.Abs(*st.BiasPercent) > b.Item.TEaPercent*0.5 {
				out = append(out, Finding{
					ID:             fmt.Sprintf("acc-bias-%d", st.QCLotID),
					Severity:       SeverityP1,
					Category:       "正确度",
					InstrumentID:   b.Instrument.ID,
					InstrumentName: b.Instrument.Name,
					TestItemID:     b.Item.ID,
					TestItemCode:   b.Item.Code,
					TestItemName:   b.Item.Name,
					LevelName:      st.LevelName,
					Title:          fmt.Sprintf("%s (%s) 偏倚过大", b.Item.Name, st.LevelName),
					Summary:        fmt.Sprintf("%s · %s (%s) 实测偏倚 %+.2f%%，已超过允许总误差 TEa (%.1f%%) 的一半。", b.Instrument.Name, b.Item.Name, st.LevelName, *st.BiasPercent, b.Item.TEaPercent),
					Metrics:        map[string]any{"bias_percent": *st.BiasPercent, "tea_percent": b.Item.TEaPercent},
					Suggestion:     "排查校准品效期与定标曲线，必要时重新定标并核对靶值来源。",
				})
				continue
			}
			if lot, ok := lotMap[st.QCLotID]; ok && lot.TargetSD > 0 {
				zBias := (*st.Mean - lot.TargetMean) / lot.TargetSD
				if math.Abs(zBias) > 1.0 {
					out = append(out, Finding{
						ID:             fmt.Sprintf("acc-z-%d", st.QCLotID),
						Severity:       SeverityP2,
						Category:       "正确度",
						InstrumentID:   b.Instrument.ID,
						InstrumentName: b.Instrument.Name,
						TestItemID:     b.Item.ID,
						TestItemCode:   b.Item.Code,
						TestItemName:   b.Item.Name,
						LevelName:      st.LevelName,
						Title:          fmt.Sprintf("%s (%s) 均值偏离靶值 %+.1fSD", b.Item.Name, st.LevelName, zBias),
						Summary:        fmt.Sprintf("%s · %s (%s) 当期均值 %.2f 偏离设定靶值 %.2f 达 %+.2fSD，提示存在系统偏移。", b.Instrument.Name, b.Item.Name, st.LevelName, *st.Mean, lot.TargetMean, zBias),
						Metrics:        map[string]any{"z_bias": math.Round(zBias*100) / 100},
						Suggestion:     "核对校准状态或比对新旧试剂批号，确认靶值是否需按累积统计更新。",
					})
				}
			}
		}
	}
	return out
}

// 3. 西格玛性能检测：σ < 3 或较上月下降 > 1
func DetectSigma(ds *Dataset) []Finding {
	var out []Finding
	for _, b := range ds.Bundles {
		if !b.Item.DataType.IsNumeric() {
			continue
		}
		for _, st := range b.LotStats {
			if st.Sigma == nil || st.ValidCount < 5 {
				continue
			}
			sig := *st.Sigma
			if sig < 3.0 {
				rec := qcengine.RecommendBySigma(sig)
				out = append(out, Finding{
					ID:             fmt.Sprintf("sigma-low-%d", st.QCLotID),
					Severity:       SeverityP0,
					Category:       "西格玛",
					InstrumentID:   b.Instrument.ID,
					InstrumentName: b.Instrument.Name,
					TestItemID:     b.Item.ID,
					TestItemCode:   b.Item.Code,
					TestItemName:   b.Item.Name,
					LevelName:      st.LevelName,
					Title:          fmt.Sprintf("%s (%s) 西格玛性能不足 (σ=%.2f)", b.Item.Name, st.LevelName, sig),
					Summary:        fmt.Sprintf("%s · %s (%s) 当前 σ=%.2f (<3σ)，常规单规则质控难以保障检验质量。", b.Instrument.Name, b.Item.Name, st.LevelName, sig),
					Metrics:        map[string]any{"sigma": sig, "recommended_rules": rec.RecommendedRules},
					Suggestion:     rec.Summary,
				})
			} else if prev, ok := b.PrevSigma[st.QCLotID]; ok && prev-sig > 1.0 {
				out = append(out, Finding{
					ID:             fmt.Sprintf("sigma-drop-%d", st.QCLotID),
					Severity:       SeverityP1,
					Category:       "西格玛",
					InstrumentID:   b.Instrument.ID,
					InstrumentName: b.Instrument.Name,
					TestItemID:     b.Item.ID,
					TestItemCode:   b.Item.Code,
					TestItemName:   b.Item.Name,
					LevelName:      st.LevelName,
					Title:          fmt.Sprintf("%s (%s) 西格玛较上期显著下滑", b.Item.Name, st.LevelName),
					Summary:        fmt.Sprintf("%s · %s (%s) σ 由上期 %.2f 降至 %.2f（下降 %.2f）。", b.Instrument.Name, b.Item.Name, st.LevelName, prev, sig, prev-sig),
					Metrics:        map[string]any{"sigma": sig, "prev_sigma": prev},
					Suggestion:     "对比上期与本期 CV% 及 Bias% 变化，定位性能退化原因（仪器维护/试剂换批）。",
				})
			}
		}
	}
	return out
}

// 4. 失控模式检测：区分随机/系统误差及反复失控
func DetectOOC(ds *Dataset) []Finding {
	var out []Finding
	for _, b := range ds.Bundles {
		var oocRecs []model.QCRecord
		var randomCnt, sysCnt int
		var evIDs []int64
		for _, r := range b.Records {
			if r.Status != model.StatusOutOfControl {
				continue
			}
			oocRecs = append(oocRecs, r)
			evIDs = append(evIDs, r.ID)
			for _, rule := range r.ViolatedRules {
				if rule == "1-3s" || rule == "R-4s" {
					randomCnt++
				} else {
					sysCnt++
				}
			}
		}
		if len(oocRecs) >= 2 {
			sev := SeverityP1
			if len(oocRecs) >= 4 {
				sev = SeverityP0
			}
			pattern := "混合误差"
			if sysCnt > 0 && randomCnt == 0 {
				pattern = "系统误差主导"
			} else if randomCnt > 0 && sysCnt == 0 {
				pattern = "随机误差主导"
			}
			out = append(out, Finding{
				ID:                fmt.Sprintf("ooc-repeat-%d", b.Item.ID),
				Severity:          sev,
				Category:          "失控",
				InstrumentID:      b.Instrument.ID,
				InstrumentName:    b.Instrument.Name,
				TestItemID:        b.Item.ID,
				TestItemCode:      b.Item.Code,
				TestItemName:      b.Item.Name,
				Title:             fmt.Sprintf("%s 反复失控 (%d 次 · %s)", b.Item.Name, len(oocRecs), pattern),
				Summary:           fmt.Sprintf("%s · %s 本期共发生 %d 次失控（%s）。", b.Instrument.Name, b.Item.Name, len(oocRecs), pattern),
				Metrics:           map[string]any{"ooc_count": len(oocRecs), "random_hits": randomCnt, "systematic_hits": sysCnt},
				EvidenceRecordIDs: evIDs,
				Suggestion:        "结合 L-J 质控图证据连线复核校准、试剂与样本针流路，并排查是否需要调整质控频次。",
			})
		}
	}
	return out
}

// 5. 漂移/趋势检测：EWMA 越限预警
func DetectDrift(ds *Dataset) []Finding {
	var out []Finding
	for _, b := range ds.Bundles {
		if !b.Item.DataType.IsNumeric() {
			continue
		}
		byLot := make(map[int64][]qcengine.RecordPoint)
		lotName := make(map[int64]string)
		for _, l := range b.Lots {
			lotName[l.ID] = l.LevelName
		}
		for _, r := range b.Records {
			if r.ZScore == nil {
				continue
			}
			byLot[r.QCLotID] = append(byLot[r.QCLotID], qcengine.RecordPoint{
				RecordID:   r.ID,
				LotID:      r.QCLotID,
				MeasuredAt: r.MeasuredAt,
				BatchNo:    r.BatchNo,
				ZScore:     *r.ZScore,
				Excluded:   r.ExcludedFromStats,
			})
		}
		for lotID, pts := range byLot {
			if len(pts) < 6 {
				continue
			}
			ewma := qcengine.ComputeEWMA(pts, 0.2, 2.7)
			var alertIDs []int64
			for _, ep := range ewma {
				if ep.Alert {
					alertIDs = append(alertIDs, ep.RecordID)
				}
			}
			if len(alertIDs) > 0 && ewma[len(ewma)-1].Alert {
				out = append(out, Finding{
					ID:                fmt.Sprintf("drift-ewma-%d", lotID),
					Severity:          SeverityP2,
					Category:          "漂移",
					InstrumentID:      b.Instrument.ID,
					InstrumentName:    b.Instrument.Name,
					TestItemID:        b.Item.ID,
					TestItemCode:      b.Item.Code,
					TestItemName:      b.Item.Name,
					LevelName:         lotName[lotID],
					Title:             fmt.Sprintf("%s (%s) 存在早期均值漂移趋势", b.Item.Name, lotName[lotID]),
					Summary:           fmt.Sprintf("%s · %s (%s) EWMA 曲线当前超出控制限（最新 EWMA=%.2f），提示存在缓慢漂移。", b.Instrument.Name, b.Item.Name, lotName[lotID], ewma[len(ewma)-1].EWMA),
					EvidenceRecordIDs: alertIDs,
					Suggestion:        "密切关注后续均值走向，提前检查试剂稳定性、光源老化或校准漂移。",
				})
			}
		}
	}
	return out
}

// 6. 失控闭环检测：超期未处理、缺复测、待审核
func DetectClosure(ds *Dataset) []Finding {
	var out []Finding
	nowTime, _ := time.Parse("2006-01-02", ds.NowDate)
	for _, b := range ds.Bundles {
		var overdueIDs []int64
		var pendingReviewCnt int
		for _, ev := range b.OOCEvents {
			if ev.Status == model.EventPending {
				if t, err := time.Parse("2006-01-02", ev.MeasuredAt); err == nil && !nowTime.IsZero() && nowTime.Sub(t) >= 24*time.Hour {
					overdueIDs = append(overdueIDs, ev.QCRecordID)
				}
			} else if ev.Status == model.EventHandled {
				pendingReviewCnt++
			}
		}
		if len(overdueIDs) > 0 {
			out = append(out, Finding{
				ID:                fmt.Sprintf("closure-overdue-%d", b.Item.ID),
				Severity:          SeverityP0,
				Category:          "闭环",
				InstrumentID:      b.Instrument.ID,
				InstrumentName:    b.Instrument.Name,
				TestItemID:        b.Item.ID,
				TestItemCode:      b.Item.Code,
				TestItemName:      b.Item.Name,
				Title:             fmt.Sprintf("%s 有 %d 条失控超过 24 小时未处理", b.Item.Name, len(overdueIDs)),
				Summary:           fmt.Sprintf("%s · %s 存在 %d 条跨日未录入原因与纠正措施的失控事件。", b.Instrument.Name, b.Item.Name, len(overdueIDs)),
				EvidenceRecordIDs: overdueIDs,
				Suggestion:        "请当班检验员立即在「失控闭环」台账补全原因分析、纠正措施与复测结果。",
			})
		}
		if pendingReviewCnt > 0 {
			out = append(out, Finding{
				ID:             fmt.Sprintf("closure-review-%d", b.Item.ID),
				Severity:       SeverityP3,
				Category:       "闭环",
				InstrumentID:   b.Instrument.ID,
				InstrumentName: b.Instrument.Name,
				TestItemID:     b.Item.ID,
				TestItemCode:   b.Item.Code,
				TestItemName:   b.Item.Name,
				Title:          fmt.Sprintf("%s 有 %d 条失控待组长审核", b.Item.Name, pendingReviewCnt),
				Summary:        fmt.Sprintf("%s · %s 已处理 %d 条失控记录，等待审核组长确认签字闭环。", b.Instrument.Name, b.Item.Name, pendingReviewCnt),
				Suggestion:     "请审核组长核对纠正措施与复测结果后执行批量审核闭环。",
			})
		}
	}
	return out
}

// 7. 完整性检测：工作日漏录提醒
func DetectCompleteness(ds *Dataset) []Finding {
	start, err1 := time.Parse("2006-01-02", ds.StartDate)
	end, err2 := time.Parse("2006-01-02", ds.EndDate)
	if err1 != nil || err2 != nil || end.Before(start) {
		return nil
	}
	expectedWorkdays := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			expectedWorkdays++
		}
	}
	if expectedWorkdays < 5 {
		return nil
	}

	var out []Finding
	instDays := make(map[int64]map[string]struct{})
	instName := make(map[int64]string)
	for _, b := range ds.Bundles {
		instName[b.Instrument.ID] = b.Instrument.Name
		if instDays[b.Instrument.ID] == nil {
			instDays[b.Instrument.ID] = make(map[string]struct{})
		}
		for _, r := range b.Records {
			if t, err := time.Parse("2006-01-02", r.MeasuredAt); err == nil && t.Weekday() != time.Saturday && t.Weekday() != time.Sunday {
				instDays[b.Instrument.ID][r.MeasuredAt] = struct{}{}
			}
		}
	}
	for instID, days := range instDays {
		if len(days) > 0 && expectedWorkdays-len(days) >= 3 {
			missing := expectedWorkdays - len(days)
			out = append(out, Finding{
				ID:             fmt.Sprintf("comp-missing-%d", instID),
				Severity:       SeverityP3,
				Category:       "完整性",
				InstrumentID:   instID,
				InstrumentName: instName[instID],
				Title:          fmt.Sprintf("%s 本期缺录 %d 个工作日", instName[instID], missing),
				Summary:        fmt.Sprintf("%s 在 %s 至 %s 期间应有 %d 个工作日，实录 %d 天，缺录 %d 天。", instName[instID], ds.StartDate, ds.EndDate, expectedWorkdays, len(days), missing),
				Metrics:        map[string]any{"expected_workdays": expectedWorkdays, "actual_days": len(days), "missing_days": missing},
				Suggestion:     "核对漏录日期是否停机检修；如为停机日建议添加仪器级事件标记留档。",
			})
		}
	}
	return out
}

// 8. 批号检测：即将过期 / 已过期 / 暂定靶值满20次
func DetectLot(ds *Dataset) []Finding {
	var out []Finding
	nowTime, err := time.Parse("2006-01-02", ds.NowDate)
	if err != nil {
		return nil
	}
	for _, b := range ds.Bundles {
		countByLot := make(map[int64]int)
		for _, r := range b.Records {
			if !r.ExcludedFromStats && r.Status != model.StatusOutOfControl {
				countByLot[r.QCLotID]++
			}
		}
		for _, l := range b.Lots {
			if !l.Active {
				continue
			}
			if l.ExpiryDate != "" {
				if exp, err := time.Parse("2006-01-02", l.ExpiryDate); err == nil {
					days := int(exp.Sub(nowTime).Hours() / 24)
					if days <= 15 {
						sev := SeverityP2
						title := fmt.Sprintf("%s (%s) 批号 %s 剩 %d 天过期", b.Item.Name, l.LevelName, l.LotNo, days)
						if days < 0 {
							sev = SeverityP0
							title = fmt.Sprintf("%s (%s) 批号 %s 已过期 %d 天", b.Item.Name, l.LevelName, l.LotNo, -days)
						}
						out = append(out, Finding{
							ID:             fmt.Sprintf("lot-exp-%d", l.ID),
							Severity:       sev,
							Category:       "批号",
							InstrumentID:   b.Instrument.ID,
							InstrumentName: b.Instrument.Name,
							TestItemID:     b.Item.ID,
							TestItemCode:   b.Item.Code,
							TestItemName:   b.Item.Name,
							LevelName:      l.LevelName,
							Title:          title,
							Summary:        fmt.Sprintf("%s · %s (%s) 批号 %s 有效期至 %s。", b.Instrument.Name, b.Item.Name, l.LevelName, l.LotNo, l.ExpiryDate),
							Suggestion:     "请尽快准备新批号质控品，完成平行比对后执行批号切换。",
						})
					}
				}
			}
			if l.IsProvisional && countByLot[l.ID] >= 20 {
				out = append(out, Finding{
					ID:             fmt.Sprintf("lot-prov-%d", l.ID),
					Severity:       SeverityP3,
					Category:       "批号",
					InstrumentID:   b.Instrument.ID,
					InstrumentName: b.Instrument.Name,
					TestItemID:     b.Item.ID,
					TestItemCode:   b.Item.Code,
					TestItemName:   b.Item.Name,
					LevelName:      l.LevelName,
					Title:          fmt.Sprintf("%s (%s) 暂定靶值已满 20 次", b.Item.Name, l.LevelName),
					Summary:        fmt.Sprintf("%s · %s (%s) 新批号已累积 %d 次在控测定，可确立常规靶值。", b.Instrument.Name, b.Item.Name, l.LevelName, countByLot[l.ID]),
					Metrics:        map[string]any{"qc_lot_id": l.ID, "in_control_count": countByLot[l.ID]},
					Suggestion:     "在「质控总览」或「质控图」中运行 Grubbs 离群值筛选并确立常规靶值。",
				})
			}
		}
	}
	return out
}

// 9. 跨仪器比对检测：同项目代码+同水平在多台仪器上的均值差异超过 TEa 的 1/3
func DetectCrossInstrument(ds *Dataset) []Finding {
	type instMean struct {
		instName string
		mean     float64
	}
	type key struct {
		code  string
		level string
	}
	groups := make(map[key][]instMean)
	teaMap := make(map[string]float64)
	itemNameMap := make(map[string]string)

	for _, b := range ds.Bundles {
		if !b.Item.DataType.IsNumeric() || b.Item.TEaPercent <= 0 {
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(b.Item.Code))
		teaMap[code] = b.Item.TEaPercent
		itemNameMap[code] = b.Item.Name
		for _, st := range b.LotStats {
			if st.Mean == nil || st.ValidCount < 5 {
				continue
			}
			k := key{code: code, level: st.LevelName}
			groups[k] = append(groups[k], instMean{instName: b.Instrument.Name, mean: *st.Mean})
		}
	}

	var out []Finding
	for k, list := range groups {
		if len(list) < 2 {
			continue
		}
		tea := teaMap[k.code]
		minM := slices.MinFunc(list, func(a, b instMean) int { return cmp.Compare(a.mean, b.mean) })
		maxM := slices.MaxFunc(list, func(a, b instMean) int { return cmp.Compare(a.mean, b.mean) })
		avg := (minM.mean + maxM.mean) / 2.0
		if math.Abs(avg) < 1e-9 {
			continue
		}
		diffPct := ((maxM.mean - minM.mean) / math.Abs(avg)) * 100.0
		if diffPct > tea/3.0 {
			out = append(out, Finding{
				ID:           fmt.Sprintf("cross-%s-%s", k.code, k.level),
				Severity:     SeverityP2,
				Category:     "跨仪器",
				TestItemCode: k.code,
				TestItemName: itemNameMap[k.code],
				LevelName:    k.level,
				Title:        fmt.Sprintf("%s (%s) 跨仪器均值差异 %.1f%%", itemNameMap[k.code], k.level, diffPct),
				Summary:      fmt.Sprintf("%s (%s) 在「%s」(%.2f) 与「%s」(%.2f) 之间均值差异 %.2f%%，超过 TEa/3 (%.2f%%)。", itemNameMap[k.code], k.level, maxM.instName, maxM.mean, minM.instName, minM.mean, diffPct, tea/3.0),
				Metrics:      map[string]any{"diff_percent": math.Round(diffPct*100) / 100, "threshold": math.Round((tea/3.0)*100) / 100},
				Suggestion:   "安排两台仪器使用新鲜临床标本执行室间/室内比对，确认校准一致性。",
			})
		}
	}
	return out
}
