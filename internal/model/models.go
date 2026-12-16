package model

// OperatorRole 人员角色。
type OperatorRole string

const (
	RoleInspector OperatorRole = "inspector"
	RoleReviewer  OperatorRole = "reviewer"
)

// DataType 检验项目数据类型。
type DataType string

const (
	DataTypeQuantitative     DataType = "quantitative"
	DataTypeQualitative      DataType = "qualitative"
	DataTypeSemiQuantitative DataType = "semi_quantitative"
	DataTypeSCOCutoff        DataType = "sco_cutoff"
	DataTypePCRCt            DataType = "pcr_ct"
)

// IsNumeric 判断数据类型是否支持数值型 Westgard 规则、L-J 质控图与 CV/Bias/Sigma 计算。
func (dt DataType) IsNumeric() bool {
	return dt == DataTypeQuantitative || dt == DataTypeSCOCutoff || dt == DataTypePCRCt
}

// RunType 测定类型。
type RunType string

const (
	RunTypeRoutine RunType = "routine"
	RunTypeRetest  RunType = "retest"
)

// QCStatus 质控状态。
type QCStatus string

const (
	StatusInControl    QCStatus = "in_control"
	StatusWarning      QCStatus = "warning"
	StatusOutOfControl QCStatus = "out_of_control"
)

// EventStatus 失控事件处理状态。
type EventStatus string

const (
	EventPending  EventStatus = "pending"
	EventHandled  EventStatus = "handled"
	EventReviewed EventStatus = "reviewed"
)

// RuleSetting 单条 Westgard 规则配置。
type RuleSetting struct {
	Enabled bool     `json:"enabled"`
	Level   QCStatus `json:"level"` // "warning" or "out_of_control"
}

// RuleConfig 项目级 Westgard 11 条经典规则配置。
type RuleConfig struct {
	R1_2s   RuleSetting `json:"1-2s"`
	R1_3s   RuleSetting `json:"1-3s"`
	R2_2s   RuleSetting `json:"2-2s"`
	RR_4s   RuleSetting `json:"R-4s"`
	R2of3_2s RuleSetting `json:"2of3-2s"`
	R3_1s   RuleSetting `json:"3-1s"`
	R4_1s   RuleSetting `json:"4-1s"`
	R7T     RuleSetting `json:"7T"`
	R8x     RuleSetting `json:"8x"`
	R10x    RuleSetting `json:"10x"`
	R12x    RuleSetting `json:"12x"`
}

// DefaultRuleConfig 返回默认推荐的 Westgard 规则配置。
func DefaultRuleConfig() RuleConfig {
	return RuleConfig{
		R1_2s:    RuleSetting{Enabled: true, Level: StatusWarning},
		R1_3s:    RuleSetting{Enabled: true, Level: StatusOutOfControl},
		R2_2s:    RuleSetting{Enabled: true, Level: StatusOutOfControl},
		RR_4s:    RuleSetting{Enabled: true, Level: StatusOutOfControl},
		R2of3_2s: RuleSetting{Enabled: false, Level: StatusOutOfControl},
		R3_1s:    RuleSetting{Enabled: false, Level: StatusOutOfControl},
		R4_1s:    RuleSetting{Enabled: true, Level: StatusOutOfControl},
		R7T:      RuleSetting{Enabled: false, Level: StatusOutOfControl},
		R8x:      RuleSetting{Enabled: false, Level: StatusOutOfControl},
		R10x:     RuleSetting{Enabled: true, Level: StatusOutOfControl},
		R12x:     RuleSetting{Enabled: false, Level: StatusOutOfControl},
	}
}

type Operator struct {
	ID           int64        `json:"id"`
	Name         string       `json:"name"`
	Role         OperatorRole `json:"role"`
	HasPin       bool         `json:"has_pin"`
	HasSignature bool         `json:"has_signature"`
	Pin          string       `json:"pin,omitempty"`
	Active       bool         `json:"active"`
	CreatedAt    string       `json:"created_at"`
}

type Section struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

type Instrument struct {
	ID          int64  `json:"id"`
	SectionID   int64  `json:"section_id"`
	SectionName string `json:"section_name,omitempty"`
	Name        string `json:"name"`
	Model       string `json:"model"`
	SerialNo    string `json:"serial_no"`
	Active      bool   `json:"active"`
}

type TestItem struct {
	ID                int64      `json:"id"`
	InstrumentID      int64      `json:"instrument_id"`
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	Unit              string     `json:"unit"`
	DataType          DataType   `json:"data_type"`
	AllowedCV         float64    `json:"allowed_cv"`
	TEaPercent        float64    `json:"tea_percent"`
	QualOptions       []string   `json:"qual_options"`
	SemiLevels        []string   `json:"semi_levels"`
	SemiTolerance     int        `json:"semi_tolerance"`
	CutoffValue       float64    `json:"cutoff_value"`
	Rules             RuleConfig `json:"rules"`
	IncludeCrossLevel bool       `json:"include_cross_level"`
	Active            bool       `json:"active"`
}

type QCLot struct {
	ID            int64   `json:"id"`
	TestItemID    int64   `json:"test_item_id"`
	LevelName     string  `json:"level_name"`
	LevelOrder    int     `json:"level_order"`
	LotNo         string  `json:"lot_no"`
	TargetMean    float64 `json:"target_mean"`
	TargetSD      float64 `json:"target_sd"`
	ExpectedValue string  `json:"expected_value"`
	StartDate         string  `json:"start_date"`
	ExpiryDate        string  `json:"expiry_date"`
	OpenedAt          string  `json:"opened_at"`
	OpenStabilityDays int     `json:"open_stability_days"`
	IsProvisional     bool    `json:"is_provisional"`
	IsThirdParty  bool    `json:"is_third_party"`
	Manufacturer  string  `json:"manufacturer"`
	Active        bool    `json:"active"`
}

type LotTargetHistory struct {
	ID         int64   `json:"id"`
	QCLotID    int64   `json:"qc_lot_id"`
	OldMean    float64 `json:"old_mean"`
	OldSD      float64 `json:"old_sd"`
	NewMean    float64 `json:"new_mean"`
	NewSD      float64 `json:"new_sd"`
	SourceDesc string  `json:"source_desc"`
	ChangedBy  string  `json:"changed_by"`
	ChangedAt  string  `json:"changed_at"`
}

type QCRecord struct {
	ID                int64    `json:"id"`
	TestItemID        int64    `json:"test_item_id"`
	QCLotID           int64    `json:"qc_lot_id"`
	MeasuredAt        string   `json:"measured_at"` // YYYY-MM-DD
	BatchNo           int      `json:"batch_no"`
	RunType           RunType  `json:"run_type"`
	RawValue          string   `json:"raw_value"`
	NumericValue      *float64 `json:"numeric_value"`
	ZScore            *float64 `json:"z_score"`
	Status            QCStatus `json:"status"`
	ViolatedRules     []string `json:"violated_rules"`
	Evidence          []int64  `json:"evidence,omitempty"`
	ExcludedFromStats bool     `json:"excluded_from_stats"`
	OperatorName      string   `json:"operator_name"`
	ReagentLotNo      string   `json:"reagent_lot_no"`
	Note              string   `json:"note"`
	CreatedAt         string   `json:"created_at"`

	// 关联展示字段
	LevelName string `json:"level_name,omitempty"`
	LotNo     string `json:"lot_no,omitempty"`
}

type AutoDiagnosis struct {
	ErrorType       string   `json:"error_type"` // "random" | "systematic" | "mixed" | "qualitative"
	ErrorTypeLabel  string   `json:"error_type_label"`
	ScopeHint       string   `json:"scope_hint"`
	PossibleCauses  []string `json:"possible_causes"`
	SuggestedActions []string `json:"suggested_actions"`
	DraftCause      string   `json:"draft_cause"`
	DraftAction     string   `json:"draft_action"`
}

type OutOfControlEvent struct {
	ID                int64         `json:"id"`
	QCRecordID        int64         `json:"qc_record_id"`
	ErrorType         string        `json:"error_type"`
	AutoDiagnosis     AutoDiagnosis `json:"auto_diagnosis"`
	CauseCategory       string        `json:"cause_category"`
	CauseDetail         string        `json:"cause_detail"`
	CorrectiveAction    string        `json:"corrective_action"`
	PatientImpactScope  string        `json:"patient_impact_scope"`
	PatientImpactAction string        `json:"patient_impact_action"`
	RetestRecordID      *int64        `json:"retest_record_id"`
	ExcludedFromStats bool          `json:"excluded_from_stats"`
	HandlerName       string        `json:"handler_name"`
	ReviewerName      string        `json:"reviewer_name"`
	Status            EventStatus   `json:"status"`
	ReviewedAt        string        `json:"reviewed_at"`
	UpdatedAt         string        `json:"updated_at"`

	// 关联上下文信息
	InstrumentName string   `json:"instrument_name,omitempty"`
	TestItemID     int64    `json:"test_item_id,omitempty"`
	TestItemCode   string   `json:"test_item_code,omitempty"`
	TestItemName   string   `json:"test_item_name,omitempty"`
	LevelName      string   `json:"level_name,omitempty"`
	LotNo          string   `json:"lot_no,omitempty"`
	MeasuredAt     string   `json:"measured_at,omitempty"`
	RawValue       string   `json:"raw_value,omitempty"`
	ZScore         *float64 `json:"z_score,omitempty"`
	ViolatedRules  []string `json:"violated_rules,omitempty"`
}

type QCEvent struct {
	ID           int64  `json:"id"`
	InstrumentID int64  `json:"instrument_id"`
	TestItemID   *int64 `json:"test_item_id"`
	EventDate    string `json:"event_date"`
	EventType    string `json:"event_type"`
	Note         string `json:"note"`
	OperatorName string `json:"operator_name"`
}

type ImportTemplate struct {
	ID           int64             `json:"id"`
	Name         string            `json:"name"`
	InstrumentID int64             `json:"instrument_id"`
	Mapping      map[string]string `json:"mapping"`
	CreatedAt    string            `json:"created_at"`
}

// LotStats 单个批号/水平的月度或区间统计指标。
type LotStats struct {
	TestItemID    int64    `json:"test_item_id"`
	TestItemCode  string   `json:"test_item_code"`
	TestItemName  string   `json:"test_item_name"`
	Unit          string   `json:"unit"`
	DataType      DataType `json:"data_type"`
	QCLotID       int64    `json:"qc_lot_id"`
	LevelName     string   `json:"level_name"`
	LotNo         string   `json:"lot_no"`
	TargetMean    float64  `json:"target_mean"`
	TargetSD      float64  `json:"target_sd"`
	ExpectedValue string   `json:"expected_value"`
	AllowedCV     float64  `json:"allowed_cv"`
	TEaPercent    float64  `json:"tea_percent"`

	TotalCount    int      `json:"total_count"`
	ExcludedCount int      `json:"excluded_count"`
	ValidCount    int      `json:"valid_count"`
	InControlCnt  int      `json:"in_control_count"`
	WarningCnt    int      `json:"warning_count"`
	OutControlCnt int      `json:"out_of_control_count"`
	InControlRate float64  `json:"in_control_rate"` // 0~100
	Mean          *float64 `json:"mean"`
	SD            *float64 `json:"sd"`
	CVPercent     *float64 `json:"cv_percent"`
	BiasPercent   *float64 `json:"bias_percent"`
	Sigma         *float64 `json:"sigma"`
	CVPass        *bool    `json:"cv_pass"`
}

// ExpiryAlert 效期预警项。
type ExpiryAlert struct {
	QCLotID        int64  `json:"qc_lot_id"`
	InstrumentName string `json:"instrument_name"`
	TestItemName   string `json:"test_item_name"`
	LevelName      string `json:"level_name"`
	LotNo          string `json:"lot_no"`
	ExpiryDate     string `json:"expiry_date"`
	DaysLeft       int    `json:"days_left"`
	AlertLevel     string `json:"alert_level"` // "expired" | "expiring"
	AlertReason    string `json:"alert_reason"` // "批号效期" | "开瓶效期"
}

// ProvisionalReadyAlert 满 20 天可确立常规靶值的暂定批号提醒。
type ProvisionalReadyAlert struct {
	QCLotID         int64   `json:"qc_lot_id"`
	InstrumentName  string  `json:"instrument_name"`
	TestItemName    string  `json:"test_item_name"`
	LevelName       string  `json:"level_name"`
	LotNo           string  `json:"lot_no"`
	CurrentMean     float64 `json:"current_mean"`
	CurrentSD       float64 `json:"current_sd"`
	Count           int     `json:"count"`
	CumulativeMean  float64 `json:"cumulative_mean"`
	CumulativeSD    float64 `json:"cumulative_sd"`
	CumulativeCV    float64 `json:"cumulative_cv"`
}

// HospitalSettings 医院与科室抬头配置。
type HospitalSettings struct {
	HospitalName   string `json:"hospital_name"`
	DepartmentName string `json:"department_name"`
}
