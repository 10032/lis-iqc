package qcengine

import (
	"math"
	"slices"

	"lis-iqc/internal/model"
)

// RuleKind 声明式 Westgard 正交原语类型。
type RuleKind string

const (
	KindSinglePoint     RuleKind = "single_point"     // 单点超 ±LimitSD
	KindConsecutiveSide RuleKind = "consecutive_side" // 连续 N 点同侧超 ±LimitSD (LimitSD=0 表示均值同侧)
	KindMOfN            RuleKind = "m_of_n"           // 最近 N 点中至少 M 点同侧超 ±LimitSD
	KindRange           RuleKind = "range"            // 相邻或同批极差 >= LimitSD
	KindTrend           RuleKind = "trend"            // 连续 N 点单调递增或递减
)

// RuleSpec 声明式规则规格。
type RuleSpec struct {
	Name       string         `json:"name"`
	Kind       RuleKind       `json:"kind"`
	N          int            `json:"n"`
	M          int            `json:"m"`
	LimitSD    float64        `json:"limit_sd"`
	Level      model.QCStatus `json:"level"`
	CrossLevel bool           `json:"cross_level"`
}

// RecordPoint 规则引擎输入的标准化测定点（已按时间+批次+ID排序）。
type RecordPoint struct {
	RecordID   int64
	LotID      int64
	MeasuredAt string
	BatchNo    int
	ZScore     float64
	Excluded   bool
}

// Violation 规则触发结果与可解释证据点 ID。
type Violation struct {
	RuleName          string         `json:"rule_name"`
	Level             model.QCStatus `json:"level"`
	EvidenceRecordIDs []int64        `json:"evidence_record_ids"`
}

// SpecsFromConfig 将项目级 RuleConfig 转换为声明式规则表。
func SpecsFromConfig(cfg model.RuleConfig, crossLevel bool) []RuleSpec {
	var specs []RuleSpec
	add := func(s model.RuleSetting, spec RuleSpec) {
		if !s.Enabled {
			return
		}
		if s.Level == model.StatusWarning || s.Level == model.StatusOutOfControl {
			spec.Level = s.Level
		}
		specs = append(specs, spec)
	}

	add(cfg.R1_2s, RuleSpec{Name: "1-2s", Kind: KindSinglePoint, N: 1, LimitSD: 2.0, Level: model.StatusWarning})
	add(cfg.R1_3s, RuleSpec{Name: "1-3s", Kind: KindSinglePoint, N: 1, LimitSD: 3.0, Level: model.StatusOutOfControl})
	add(cfg.R2_2s, RuleSpec{Name: "2-2s", Kind: KindConsecutiveSide, N: 2, LimitSD: 2.0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.RR_4s, RuleSpec{Name: "R-4s", Kind: KindRange, N: 2, LimitSD: 4.0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R2of3_2s, RuleSpec{Name: "2of3-2s", Kind: KindMOfN, M: 2, N: 3, LimitSD: 2.0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R3_1s, RuleSpec{Name: "3-1s", Kind: KindConsecutiveSide, N: 3, LimitSD: 1.0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R4_1s, RuleSpec{Name: "4-1s", Kind: KindConsecutiveSide, N: 4, LimitSD: 1.0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R7T, RuleSpec{Name: "7T", Kind: KindTrend, N: 7, Level: model.StatusOutOfControl})
	add(cfg.R8x, RuleSpec{Name: "8x", Kind: KindConsecutiveSide, N: 8, LimitSD: 0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R10x, RuleSpec{Name: "10x", Kind: KindConsecutiveSide, N: 10, LimitSD: 0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	add(cfg.R12x, RuleSpec{Name: "12x", Kind: KindConsecutiveSide, N: 12, LimitSD: 0, Level: model.StatusOutOfControl, CrossLevel: crossLevel})
	return specs
}

type batchKey struct {
	Date  string
	Batch int
}

// EvaluateQuantitative 纯函数判读定量质控序列，返回每条记录触发的违规及证据点。
func EvaluateQuantitative(points []RecordPoint, specs []RuleSpec) map[int64][]Violation {
	out := make(map[int64][]Violation, len(points))

	// 过滤出未剔除的有效序列用于连续/同批规则
	active := make([]RecordPoint, 0, len(points))
	byLot := make(map[int64][]RecordPoint)
	byBatch := make(map[batchKey][]RecordPoint)
	for _, p := range points {
		if p.Excluded {
			// 被剔除点仍做单点规则标记（供留痕展示），但不计入连续序列
			for _, sp := range specs {
				if sp.Kind == KindSinglePoint && math.Abs(p.ZScore) > sp.LimitSD {
					out[p.RecordID] = append(out[p.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: []int64{p.RecordID},
					})
				}
			}
			continue
		}
		active = append(active, p)
		byLot[p.LotID] = append(byLot[p.LotID], p)
		bk := batchKey{Date: p.MeasuredAt, Batch: p.BatchNo}
		byBatch[bk] = append(byBatch[bk], p)
	}

	// 1. 按水平（LotID）内评估全部规则
	for _, seq := range byLot {
		evalSequence(seq, specs, out)
	}

	// 2. 跨水平（同日期+批次 + 跨水平连续序列）评估
	hasCross := false
	for _, sp := range specs {
		if sp.CrossLevel {
			hasCross = true
			break
		}
	}
	if hasCross {
		var crossSpecs []RuleSpec
		for _, sp := range specs {
			if sp.CrossLevel && sp.Kind != KindSinglePoint {
				crossSpecs = append(crossSpecs, sp)
			}
		}
		// 同批跨水平 Range / 2-2s
		for _, grp := range byBatch {
			if len(grp) < 2 {
				continue
			}
			evalCrossBatch(grp, crossSpecs, out)
		}
		// 跨水平全序列仅用于 N>=3 的累计规则（3-1s / 4-1s / 8x / 10x / 12x），2-2s 与 R-4s 仅在同批内跨水平判读
		var crossSeqSpecs []RuleSpec
		for _, sp := range crossSpecs {
			if sp.Kind == KindConsecutiveSide && sp.N >= 3 {
				crossSeqSpecs = append(crossSeqSpecs, sp)
			}
		}
		if len(crossSeqSpecs) > 0 {
			evalSequence(active, crossSeqSpecs, out)
		}
	}

	// 去重同一记录的重复规则名（保留最全证据）
	for id, vs := range out {
		out[id] = dedupViolations(vs)
	}
	return out
}

func evalSequence(seq []RecordPoint, specs []RuleSpec, out map[int64][]Violation) {
	for i := range seq {
		cur := seq[i]
		for _, sp := range specs {
			switch sp.Kind {
			case KindSinglePoint:
				if math.Abs(cur.ZScore) > sp.LimitSD {
					out[cur.RecordID] = append(out[cur.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: []int64{cur.RecordID},
					})
				}
			case KindConsecutiveSide:
				if sp.N <= 1 || i+1 < sp.N {
					continue
				}
				win := seq[i-sp.N+1 : i+1]
				if ev := matchConsecutiveSide(win, sp.LimitSD); ev != nil {
					out[cur.RecordID] = append(out[cur.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: ev,
					})
				}
			case KindMOfN:
				if sp.N <= 1 || sp.M <= 1 || i+1 < sp.N {
					continue
				}
				win := seq[i-sp.N+1 : i+1]
				if ev := matchMOfN(win, sp.M, sp.LimitSD); ev != nil {
					out[cur.RecordID] = append(out[cur.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: ev,
					})
				}
			case KindRange:
				if i < 1 {
					continue
				}
				prev := seq[i-1]
				if math.Abs(cur.ZScore-prev.ZScore) >= sp.LimitSD {
					out[cur.RecordID] = append(out[cur.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: []int64{prev.RecordID, cur.RecordID},
					})
				}
			case KindTrend:
				if sp.N <= 2 || i+1 < sp.N {
					continue
				}
				win := seq[i-sp.N+1 : i+1]
				if ev := matchTrend(win); ev != nil {
					out[cur.RecordID] = append(out[cur.RecordID], Violation{
						RuleName:          sp.Name,
						Level:             sp.Level,
						EvidenceRecordIDs: ev,
					})
				}
			}
		}
	}
}

func evalCrossBatch(grp []RecordPoint, crossSpecs []RuleSpec, out map[int64][]Violation) {
	for _, sp := range crossSpecs {
		switch sp.Kind {
		case KindRange:
			minPt, maxPt := grp[0], grp[0]
			for _, p := range grp[1:] {
				if p.ZScore < minPt.ZScore {
					minPt = p
				}
				if p.ZScore > maxPt.ZScore {
					maxPt = p
				}
			}
			if maxPt.ZScore-minPt.ZScore >= sp.LimitSD && minPt.RecordID != maxPt.RecordID {
				ev := []int64{minPt.RecordID, maxPt.RecordID}
				for _, p := range grp {
					if p.RecordID == minPt.RecordID || p.RecordID == maxPt.RecordID {
						out[p.RecordID] = append(out[p.RecordID], Violation{
							RuleName:          sp.Name,
							Level:             sp.Level,
							EvidenceRecordIDs: ev,
						})
					}
				}
			}
		case KindConsecutiveSide:
			if sp.N == 2 {
				var pos, neg []RecordPoint
				for _, p := range grp {
					if p.ZScore > sp.LimitSD {
						pos = append(pos, p)
					} else if p.ZScore < -sp.LimitSD {
						neg = append(neg, p)
					}
				}
				if len(pos) >= 2 {
					ev := []int64{pos[0].RecordID, pos[1].RecordID}
					for _, p := range pos {
						out[p.RecordID] = append(out[p.RecordID], Violation{RuleName: sp.Name, Level: sp.Level, EvidenceRecordIDs: ev})
					}
				}
				if len(neg) >= 2 {
					ev := []int64{neg[0].RecordID, neg[1].RecordID}
					for _, p := range neg {
						out[p.RecordID] = append(out[p.RecordID], Violation{RuleName: sp.Name, Level: sp.Level, EvidenceRecordIDs: ev})
					}
				}
			}
		}
	}
}

func matchConsecutiveSide(win []RecordPoint, limitSD float64) []int64 {
	allPos, allNeg := true, true
	ids := make([]int64, len(win))
	for i, p := range win {
		ids[i] = p.RecordID
		if limitSD == 0 {
			if p.ZScore <= 0 {
				allPos = false
			}
			if p.ZScore >= 0 {
				allNeg = false
			}
		} else {
			if p.ZScore <= limitSD {
				allPos = false
			}
			if p.ZScore >= -limitSD {
				allNeg = false
			}
		}
		if !allPos && !allNeg {
			return nil
		}
	}
	return ids
}

func matchMOfN(win []RecordPoint, m int, limitSD float64) []int64 {
	var posIDs, negIDs []int64
	for _, p := range win {
		if p.ZScore > limitSD {
			posIDs = append(posIDs, p.RecordID)
		} else if p.ZScore < -limitSD {
			negIDs = append(negIDs, p.RecordID)
		}
	}
	if len(posIDs) >= m {
		return posIDs
	}
	if len(negIDs) >= m {
		return negIDs
	}
	return nil
}

func matchTrend(win []RecordPoint) []int64 {
	inc, dec := true, true
	ids := make([]int64, len(win))
	ids[0] = win[0].RecordID
	for i := 1; i < len(win); i++ {
		ids[i] = win[i].RecordID
		if win[i].ZScore <= win[i-1].ZScore {
			inc = false
		}
		if win[i].ZScore >= win[i-1].ZScore {
			dec = false
		}
		if !inc && !dec {
			return nil
		}
	}
	return ids
}

func dedupViolations(vs []Violation) []Violation {
	if len(vs) <= 1 {
		return vs
	}
	seen := make(map[string]int)
	var res []Violation
	for _, v := range vs {
		if idx, ok := seen[v.RuleName]; ok {
			if len(v.EvidenceRecordIDs) > len(res[idx].EvidenceRecordIDs) {
				res[idx] = v
			}
			continue
		}
		seen[v.RuleName] = len(res)
		res = append(res, v)
	}
	slices.SortFunc(res, func(a, b Violation) int {
		if a.RuleName < b.RuleName {
			return -1
		}
		if a.RuleName > b.RuleName {
			return 1
		}
		return 0
	})
	return res
}
