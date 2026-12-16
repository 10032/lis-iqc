package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"lis-iqc/internal/simulator"
)

func TestDisableSimulatorFlag(t *testing.T) {
	srv := setupTestServer(t)
	tok, err := srv.issueSettingsToken()
	if err != nil {
		t.Fatalf("issueSettingsToken: %v", err)
	}
	advTok, err := srv.issueAdvancedToken()
	if err != nil {
		t.Fatalf("issueAdvancedToken: %v", err)
	}

	// 通过设置接口开启禁用模拟器
	wp := doAdvReq(t, srv, tok, advTok, http.MethodPut, "/api/v1/settings/simulator-policy", map[string]bool{
		"disable_simulator": true,
	})
	if wp.Code != http.StatusOK {
		t.Fatalf("expected 200 on simulator-policy PUT, got %d: %s", wp.Code, wp.Body.String())
	}

	w := doAdvReq(t, srv, tok, advTok, http.MethodPost, "/api/v1/simulator/preview", map[string]any{
		"instrument_id": 1,
		"start_date":    "2026-12-01",
		"end_date":      "2026-12-02",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when simulator disabled, got %d: %s", w.Code, w.Body.String())
	}

	w2 := doAdvReq(t, srv, tok, advTok, http.MethodPost, "/api/v1/simulator/commit", map[string]any{
		"records": []any{},
	})
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on commit when simulator disabled, got %d", w2.Code)
	}
}

func TestSimulatorPreviewHistoryWindowAndAutoResolve(t *testing.T) {
	srv := setupTestServer(t)
	tok, err := srv.issueSettingsToken()
	if err != nil {
		t.Fatalf("issueSettingsToken: %v", err)
	}
	advTok, err := srv.issueAdvancedToken()
	if err != nil {
		t.Fatalf("issueAdvancedToken: %v", err)
	}

	// 初始化组织与项目，并建一个默认批号 (mean=100, sd=2)
	if _, err := srv.Store.DB.Exec(`INSERT INTO sections(id, name, sort_order) VALUES (1, '生化', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`INSERT INTO instruments(id, section_id, name, active) VALUES (1, 1, 'AU5800', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`
		INSERT INTO test_items(id, instrument_id, code, name, unit, data_type, rules_json, active)
		VALUES (1, 1, 'GLU', '葡萄糖', 'mmol/L', 'quantitative', '{"1-2s":true,"1-3s":true,"2-2s":true,"R-4s":true,"4-1s":true,"10x":true}', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`
		INSERT INTO qc_lots(id, test_item_id, level_name, level_order, lot_no, target_mean, target_sd, active)
		VALUES (1, 1, '水平1', 1, 'LOT-1', 100, 2, 1)`); err != nil {
		t.Fatal(err)
	}

	// 预先写入连续 9 天正偏 (+0.5 SD -> 101.0) 的历史点
	for d := 1; d <= 9; d++ {
		dt := "2026-12-0" + string(rune('0'+d))
		if _, err := srv.Store.DB.Exec(`
			INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, status)
			VALUES (1, 1, ?, 1, 'routine', '101.0', 101.0, 'in_control')`, dt); err != nil {
			t.Fatal(err)
		}
	}

	// 从 12-10 开始预览生成正偏 (+0.5 SD) 数据，第 10 个点应借助前置窗口直接触发 10x 失控
	w := doAdvReq(t, srv, tok, advTok, http.MethodPost, "/api/v1/simulator/preview", map[string]any{
		"instrument_id":   1,
		"test_item_id":    1,
		"start_date":      "2026-12-10",
		"end_date":        "2026-12-10",
		"batches_per_day": 1,
		"mode":            "stable",
		"sd_scale":        0.01,
		"bias_sd":         0.5,
		"seed":            42,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("preview failed: %d %s", w.Code, w.Body.String())
	}

	var prev simulator.PreviewResult
	if err := json.Unmarshal(w.Body.Bytes(), &prev); err != nil {
		t.Fatal(err)
	}
	if prev.ExistingRecordCount != 9 {
		t.Fatalf("expected existing_record_count=9, got %d", prev.ExistingRecordCount)
	}
	if len(prev.Records) != 1 || !slices.Contains(prev.Records[0].ViolatedRules, "10x") {
		t.Fatalf("expected preview to trigger 10x via history window, got %+v", prev.Records)
	}

	// 提交写入并开启自动闭合模拟失控事件
	wc := doAdvReq(t, srv, tok, advTok, http.MethodPost, "/api/v1/simulator/commit", map[string]any{
		"records":          prev.Records,
		"auto_resolve_ooc": true,
	})
	if wc.Code != http.StatusOK {
		t.Fatalf("commit failed: %d %s", wc.Code, wc.Body.String())
	}

	var note string
	if err := srv.Store.DB.QueryRow(`SELECT note FROM qc_records WHERE measured_at='2026-12-10'`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "[模拟]") {
		t.Fatalf("expected [模拟] tag in note, got %q", note)
	}

	var oocStatus string
	if err := srv.Store.DB.QueryRow(`SELECT status FROM out_of_control_events LIMIT 1`).Scan(&oocStatus); err != nil {
		t.Fatal(err)
	}
	if oocStatus != "reviewed" {
		t.Fatalf("expected auto-reviewed OOC event, got %q", oocStatus)
	}
}

func TestPrintOptionsAndAdvancedAuth(t *testing.T) {
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)

	// 1. 打印选项保存与读取
	wp := doAuthReq(t, srv, tok, http.MethodPut, "/api/v1/settings/print-options", PrintOptions{
		Orientation:   "landscape",
		Density:       "compact",
		ShowStats:     true,
		ShowSigma:     false,
		ShowNarrative: true,
		ShowCharts:    false,
		ShowOOC:       true,
		ShowSignature: false,
	})
	if wp.Code != http.StatusOK {
		t.Fatalf("save print options failed: %d %s", wp.Code, wp.Body.String())
	}
	wg := doReq(t, srv, http.MethodGet, "/api/v1/settings/print-options", nil)
	if wg.Code != http.StatusOK {
		t.Fatalf("get print options failed: %d", wg.Code)
	}
	var got PrintOptions
	_ = json.Unmarshal(wg.Body.Bytes(), &got)
	if got.Orientation != "landscape" || got.Density != "compact" || got.ShowCharts || got.ShowSignature {
		t.Fatalf("unexpected print options: %+v", got)
	}

	// 2. 高级设置二级密码：错密码拒绝，正确密码后放行并支持修改
	if wBad := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/settings/advanced-verify", map[string]string{"password": "wrong"}); wBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong advanced password, got %d", wBad.Code)
	}
	advTok := unlockAdvanced(t, srv, tok)
	if wChg := doAdvReq(t, srv, tok, advTok, http.MethodPost, "/api/v1/settings/advanced-change-password", map[string]string{
		"old_password": "admin888",
		"new_password": "pro999",
	}); wChg.Code != http.StatusOK {
		t.Fatalf("change advanced password failed: %d %s", wChg.Code, wChg.Body.String())
	}
	if wNew := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/settings/advanced-verify", map[string]string{"password": "pro999"}); wNew.Code != http.StatusOK {
		t.Fatalf("new advanced password should verify, got %d", wNew.Code)
	}
}
