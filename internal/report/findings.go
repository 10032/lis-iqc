package report

import (
	"slices"

	"lis-iqc/internal/model"
)

// Severity 发现优先级。
type Severity string

const (
	SeverityP0 Severity = "P0" // 必须立即处理（严重失控、方法学不足、超期未处理）
	SeverityP1 Severity = "P1" // 建议处理（CV超标、Bias超限、明显漂移）
	SeverityP2 Severity = "P2" // 关注（EWMA预警、跨仪器差异、效期预警）
	SeverityP3 Severity = "P3" // 提示（暂定靶值满20次、待组长审核、漏录提醒）
)

func severityRank(s Severity) int {
	switch s {
	case SeverityP0:
		return 0
	case SeverityP1:
		return 1
	case SeverityP2:
		return 2
	default:
		return 3
	}
}

// Finding 结构化自动质控发现。
type Finding struct {
	ID                string         `json:"id"`
	Severity          Severity       `json:"severity"`
	Category          string         `json:"category"` // 精密度 | 正确度 | 西格玛 | 失控 | 漂移 | 闭环 | 完整性 | 批号 | 跨仪器
	InstrumentID      int64          `json:"instrument_id,omitempty"`
	InstrumentName    string         `json:"instrument_name,omitempty"`
	TestItemID        int64          `json:"test_item_id,omitempty"`
	TestItemCode      string         `json:"test_item_code,omitempty"`
	TestItemName      string         `json:"test_item_name,omitempty"`
	LevelName         string         `json:"level_name,omitempty"`
	Title             string         `json:"title"`
	Summary           string         `json:"summary"`
	Metrics           map[string]any `json:"metrics,omitempty"`
	EvidenceRecordIDs []int64        `json:"evidence_record_ids,omitempty"`
	Suggestion        string         `json:"suggestion"`
}

// ItemBundle 单个检验项目的完整分析上下文。
type ItemBundle struct {
	Instrument model.Instrument
	Item       model.TestItem
	Lots       []model.QCLot
	Records    []model.QCRecord
	OOCEvents  []model.OutOfControlEvent
	LotStats   []model.LotStats
	PrevSigma  map[int64]float64 // 上期各 LotID 的 sigma
}

// Dataset 全部分析检测器的统一输入快照。
type Dataset struct {
	StartDate string
	EndDate   string
	NowDate   string
	Bundles   []ItemBundle
}

// Detector 单个纯函数检测器签名。
type Detector func(ds *Dataset) []Finding

var defaultDetectors = []Detector{
	DetectPrecision,
	DetectAccuracy,
	DetectSigma,
	DetectOOC,
	DetectDrift,
	DetectClosure,
	DetectCompleteness,
	DetectLot,
	DetectCrossInstrument,
}

// Analyze 运行全部检测器并按优先级与类别排序输出。
func Analyze(ds *Dataset) []Finding {
	if ds == nil {
		return nil
	}
	var all []Finding
	for _, det := range defaultDetectors {
		all = append(all, det(ds)...)
	}
	slices.SortStableFunc(all, func(a, b Finding) int {
		ra, rb := severityRank(a.Severity), severityRank(b.Severity)
		if ra != rb {
			return ra - rb
		}
		if a.Category < b.Category {
			return -1
		}
		if a.Category > b.Category {
			return 1
		}
		return 0
	})
	return all
}
