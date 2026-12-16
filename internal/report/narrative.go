package report

import (
	"fmt"
	"strings"
)

// TopFindings 返回按优先级排序后的前 limit 条重要发现。
func TopFindings(findings []Finding, limit int) []Finding {
	if limit <= 0 || len(findings) <= limit {
		return findings
	}
	return findings[:limit]
}

// UniqueSuggestions 汇总并去重改进建议。
func UniqueSuggestions(findings []Finding) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, f := range findings {
		s := strings.TrimSpace(f.Suggestion)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// RenderMonthlySummary 基于真实统计数据与结构化发现生成确定性、无套话的中文月报综述。
func RenderMonthlySummary(instName, month string, totalRecords, oocCount, closedCount int, findings []Finding) string {
	if totalRecords == 0 {
		return fmt.Sprintf("%s 在 %s 暂无有效室内质控记录。", instName, month)
	}
	inCtrlRate := float64(totalRecords-oocCount) / float64(totalRecords) * 100.0
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s 共完成室内质控 %d 次，整体在控率 %.1f%%", instName, month, totalRecords, inCtrlRate)
	if oocCount == 0 {
		b.WriteString("，全月无失控记录，运行平稳。")
	} else {
		closeRate := float64(closedCount) / float64(oocCount) * 100.0
		fmt.Fprintf(&b, "，发生失控 %d 次（已审核闭环 %d 次，闭环率 %.0f%%）。", oocCount, closedCount, closeRate)
	}

	var p0p1 []string
	for _, f := range findings {
		if f.Severity == SeverityP0 || f.Severity == SeverityP1 {
			p0p1 = append(p0p1, f.Title)
		}
		if len(p0p1) >= 3 {
			break
		}
	}
	if len(p0p1) > 0 {
		fmt.Fprintf(&b, " 重点关注：%s。", strings.Join(p0p1, "；"))
	} else {
		b.WriteString(" 各项目精密度与正确度均符合设定质量目标。")
	}
	return b.String()
}
