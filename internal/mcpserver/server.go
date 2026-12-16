package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

// NewMCPServer 构建面向 AI 的检验科室内质控 MCP Server（含 3 Resources、14 Tools、3 Prompts）。
func NewMCPServer(store *db.Store, scope string) *mcp.Server {
	if scope == "" {
		scope = "admin"
	}
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "lis-iqc-mcp",
		Version: "2.0.0",
	}, nil)

	svc := &qcMCP{store: store, scope: scope}
	svc.registerResources(srv)
	svc.registerTools(srv)
	svc.registerPrompts(srv)
	return srv
}

type qcMCP struct {
	store *db.Store
	scope string
}

func scopeRank(s string) int {
	switch s {
	case "admin":
		return 3
	case "write":
		return 2
	case "read":
		return 1
	default:
		return 0
	}
}

func (q *qcMCP) requireScope(need string) error {
	if scopeRank(q.scope) < scopeRank(need) {
		return fmt.Errorf("当前 API Key 权限为 %q，执行此操作需要 %q 权限", q.scope, need)
	}
	return nil
}

func jsonResource(uri string, v any) (*mcp.ReadResourceResult, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{
			{URI: uri, MIMEType: "application/json", Text: string(raw)},
		},
	}, nil
}

func (q *qcMCP) registerResources(srv *mcp.Server) {
	srv.AddResource(&mcp.Resource{
		URI:         "qc://department/overview",
		Name:        "科室质控今日总览",
		Description: "实时返回医院/科室抬头、今日已录质控数、待处理失控数与效期/开瓶预警",
		MIMEType:    "application/json",
	}, func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		today := time.Now().Format("2006-01-02")
		var instCnt, itemCnt, todayCnt, pendingOOC int
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM instruments WHERE active=1`).Scan(&instCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM test_items WHERE active=1`).Scan(&itemCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM qc_records WHERE measured_at=?`, today).Scan(&todayCnt)
		_ = q.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM out_of_control_events WHERE status != 'reviewed'`).Scan(&pendingOOC)

		return jsonResource("qc://department/overview", map[string]any{
			"date":              today,
			"instrument_count":  instCnt,
			"item_count":        itemCnt,
			"today_count":       todayCnt,
			"pending_ooc_count": pendingOOC,
			"mcp_scope":         q.scope,
		})
	})

	srv.AddResource(&mcp.Resource{
		URI:         "qc://instruments/catalog",
		Name:        "仪器-项目-在用批号目录",
		Description: "全科在用仪器、检验项目（含ID/代码/单位/TEa）与在用批号（含靶值/SD/效期），供调用工具前精确查询 ID",
		MIMEType:    "application/json",
	}, func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		instRows, err := q.store.DB.QueryContext(ctx, `
			SELECT i.id, s.name, i.name, i.model
			FROM instruments i JOIN sections s ON i.section_id=s.id
			WHERE i.active=1 ORDER BY s.sort_order ASC, i.id ASC`)
		if err != nil {
			return nil, err
		}
		type instNode struct {
			ID          int64            `json:"instrument_id"`
			SectionName string           `json:"section_name"`
			Name        string           `json:"instrument_name"`
			Model       string           `json:"model"`
			Items       []map[string]any `json:"items"`
		}
		var list []instNode
		for instRows.Next() {
			var n instNode
			if instRows.Scan(&n.ID, &n.SectionName, &n.Name, &n.Model) == nil {
				list = append(list, n)
			}
		}
		_ = instRows.Close()

		for idx := range list {
			items, _ := q.store.QueryActiveItemsByInstrument(ctx, list[idx].ID)
			for _, it := range items {
				lots, _ := q.store.QueryLotsByItem(ctx, it.ID)
				activeLots := make([]model.QCLot, 0)
				for _, l := range lots {
					if l.Active {
						activeLots = append(activeLots, l)
					}
				}
				list[idx].Items = append(list[idx].Items, map[string]any{
					"test_item_id": it.ID,
					"code":         it.Code,
					"name":         it.Name,
					"unit":         it.Unit,
					"data_type":    it.DataType,
					"allowed_cv":   it.AllowedCV,
					"tea_percent":  it.TEaPercent,
					"active_lots":  activeLots,
				})
			}
		}
		return jsonResource("qc://instruments/catalog", list)
	})

	srv.AddResource(&mcp.Resource{
		URI:         "qc://rules/matrix",
		Name:        "Westgard 规则开关与质量目标矩阵",
		Description: "各项目开启的 Westgard 多规则配置、允许 CV% 与允许总误差 TEa%",
		MIMEType:    "application/json",
	}, func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		rows, err := q.store.DB.QueryContext(ctx, `SELECT `+db.TestItemSelectCols+` FROM test_items WHERE active=1 ORDER BY instrument_id ASC, id ASC`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			if it, err := db.ScanTestItem(rows); err == nil {
				out = append(out, map[string]any{
					"test_item_id":        it.ID,
					"instrument_id":       it.InstrumentID,
					"code":                it.Code,
					"name":                it.Name,
					"data_type":           it.DataType,
					"allowed_cv":          it.AllowedCV,
					"tea_percent":         it.TEaPercent,
					"include_cross_level": it.IncludeCrossLevel,
					"rules":               it.Rules,
				})
			}
		}
		return jsonResource("qc://rules/matrix", out)
	})
}

func (q *qcMCP) registerPrompts(srv *mcp.Server) {
	srv.AddPrompt(&mcp.Prompt{
		Name:        "morning-qc-briefing",
		Description: "早高峰室内质控晨会简报：巡检今日日清缺项、待处理失控与临期/开瓶预警，生成交班汇总",
	}, func(_ context.Context, _ *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "早高峰质控晨会简报流程",
			Messages: []*mcp.PromptMessage{
				{
					Role: "user",
					Content: &mcp.TextContent{
						Text: "请先读取资源 qc://instruments/catalog 并依次调用工具 get_dashboard_status 与 list_records（查看今日失控与警告），" +
							"再汇总一份适合检验科早交班的简明室内质控简报：1) 今日进度与未日清仪器；2) P0/P1 失控明细及建议复测动作；3) 批号或开瓶即将到期提醒。",
					},
				},
			},
		}, nil
	})

	srv.AddPrompt(&mcp.Prompt{
		Name:        "ooc-root-cause-investigation",
		Description: "ISO 15189 失控根因排查向导：关联最近校准/换试剂事件与近期趋势，生成原因分析及患者影响评估建议",
		Arguments: []*mcp.PromptArgument{
			{Name: "test_item_id", Description: "待排查检验项目 ID", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		itemID := strings.TrimSpace(req.Params.Arguments["test_item_id"])
		return &mcp.GetPromptResult{
			Description: "失控根因与患者影响排查",
			Messages: []*mcp.PromptMessage{
				{
					Role: "user",
					Content: &mcp.TextContent{
						Text: fmt.Sprintf("针对检验项目 ID=%s，请依次调用 list_records、analyze_item_performance、detect_ewma_shift 与 list_qc_events，"+
							"分析近期是否出现系统漂移或随机误差，排查是否与校准/换试剂事件吻合，并给出符合 ISO 15189 要求的失控原因、纠正措施与患者结果影响回溯（Look-back）建议。", itemID),
					},
				},
			},
		}, nil
	})

	srv.AddPrompt(&mcp.Prompt{
		Name:        "monthly-iso15189-review",
		Description: "月末 ISO 15189 室内质控评审总结：核查全月 CV%、Sigma 水平变化、长期 MU 与失控闭环",
		Arguments: []*mcp.PromptArgument{
			{Name: "instrument_id", Description: "仪器 ID", Required: true},
			{Name: "month", Description: "月份 (YYYY-MM)", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "月末 15189 质量评审报告",
			Messages: []*mcp.PromptMessage{
				{
					Role: "user",
					Content: &mcp.TextContent{
						Text: fmt.Sprintf("请针对仪器 ID=%s 的 %s 月份，调用 generate_monthly_report 获取全部项目统计指标，"+
							"并对重点项目调用 evaluate_long_term_mu，最后输出结构化月度质控质量评审报告（含不精密度达标率、Sigma 分级建议与下月改进重点）。",
							req.Params.Arguments["instrument_id"], req.Params.Arguments["month"]),
					},
				},
			},
		}, nil
	})
}
