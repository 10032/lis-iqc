package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lis-iqc/internal/db"
)

func TestMCPServerResourcesToolsAndScope(t *testing.T) {
	t.Parallel()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()

	// 1. 只读 scope 连接检查
	t1, t2 := mcp.NewInMemoryTransports()
	srvRead := NewMCPServer(store, "read")
	ssRead, err := srvRead.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ssRead.Close()

	cli := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	csRead, err := cli.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer csRead.Close()

	tools, err := csRead.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("expected 14 tools, got %d (err=%v)", len(tools.Tools), err)
	}
	resources, err := csRead.ListResources(ctx, nil)
	if err != nil || len(resources.Resources) != 3 {
		t.Fatalf("expected 3 resources, got %d (err=%v)", len(resources.Resources), err)
	}
	prompts, err := csRead.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) != 3 {
		t.Fatalf("expected 3 prompts, got %d (err=%v)", len(prompts.Prompts), err)
	}

	// read scope 调用 get_dashboard_status 成功
	res, err := csRead.CallTool(ctx, &mcp.CallToolParams{Name: "get_dashboard_status"})
	if err != nil || res.IsError {
		t.Fatalf("get_dashboard_status failed: err=%v isError=%v", err, res.IsError)
	}

	// read scope 调用写工具 submit_qc_records 应返回权限错误
	resW, err := csRead.CallTool(ctx, &mcp.CallToolParams{
		Name: "submit_qc_records",
		Arguments: map[string]any{
			"measured_at": "2026-12-13",
			"entries":     []map[string]any{{"test_item_id": 1, "qc_lot_id": 1, "raw_value": "5.5"}},
		},
	})
	if err == nil && (resW == nil || !resW.IsError) {
		t.Fatalf("expected permission error for read scope calling submit_qc_records")
	}

	// 读取资源 qc://department/overview
	rr, err := csRead.ReadResource(ctx, &mcp.ReadResourceParams{URI: "qc://department/overview"})
	if err != nil || len(rr.Contents) != 1 {
		t.Fatalf("read overview resource failed: err=%v", err)
	}

	// 获取 prompt morning-qc-briefing
	pr, err := csRead.GetPrompt(ctx, &mcp.GetPromptParams{Name: "morning-qc-briefing"})
	if err != nil || len(pr.Messages) == 0 {
		t.Fatalf("get prompt failed: err=%v", err)
	}
}
