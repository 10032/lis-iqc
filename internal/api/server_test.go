package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open(:memory:): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	_, _ = store.DB.Exec(`INSERT OR REPLACE INTO app_settings(key, value) VALUES ('require_operator_login', '0')`)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(store, logger, nil)
}

func doReq(t *testing.T, srv http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	return doAuthReq(t, srv, "", method, path, body)
}

func doAuthReq(t *testing.T, srv http.Handler, token, method, path string, body any) *httptest.ResponseRecorder {
	return doAdvReq(t, srv, token, "", method, path, body)
}

func doAdvReq(t *testing.T, srv http.Handler, token, advToken, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Settings-Token", token)
	}
	if advToken != "" {
		req.Header.Set("X-Advanced-Token", advToken)
	}
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	return rr
}

func unlockAdvanced(t *testing.T, srv http.Handler, settingsTok string) string {
	t.Helper()
	rr := doAuthReq(t, srv, settingsTok, "POST", "/api/v1/settings/advanced-verify", map[string]string{"password": "admin888"})
	if rr.Code != http.StatusOK {
		t.Fatalf("unlock advanced code=%d body=%s", rr.Code, rr.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return out.Token
}

func unlockSettings(t *testing.T, srv http.Handler) string {
	t.Helper()
	rr := doReq(t, srv, "POST", "/api/v1/settings/verify", map[string]string{"password": "123456"})
	if rr.Code != http.StatusOK {
		t.Fatalf("unlock settings code=%d body=%s", rr.Code, rr.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out.Token == "" {
		t.Fatalf("expected non-empty settings token")
	}
	return out.Token
}

func TestEndToEndQCWorkflow(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)

	// 1. 初始化常用科室项目框架并模拟生成质控数据
	tok := unlockSettings(t, srv)
	rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("framework init status=%d body=%s", rr.Code, rr.Body.String())
	}

	advTok := unlockAdvanced(t, srv, tok)
	rr = doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/simulator/preview", map[string]any{
		"instrument_id":   1,
		"start_date":      "2026-12-01",
		"end_date":        "2026-12-10",
		"batches_per_day": 1,
		"mode":            "ooc",
		"ooc_count":       1,
		"ooc_type":        "random",
		"auto_retest":     true,
		"skip_existing":   true,
		"operator_name":   "张检验",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("simulator preview status=%d body=%s", rr.Code, rr.Body.String())
	}
	var simPreview struct {
		Records []json.RawMessage `json:"records"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &simPreview)
	rr = doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/simulator/commit", map[string]any{"records": simPreview.Records})
	if rr.Code != http.StatusOK {
		t.Fatalf("simulator commit status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 2. 查询仪表盘
	rr = doReq(t, srv, "GET", "/api/v1/dashboard", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("dashboard status=%d", rr.Code)
	}
	var dash map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &dash)
	if dash["instrument_count"].(float64) < 3 {
		t.Fatalf("expected >= 3 instruments, got %v", dash["instrument_count"])
	}

	// 3. 查询仪器列表并获取第一台生化仪工作台
	rr = doReq(t, srv, "GET", "/api/v1/instruments", nil)
	var insts []model.Instrument
	_ = json.Unmarshal(rr.Body.Bytes(), &insts)
	if len(insts) == 0 {
		t.Fatalf("no instruments")
	}
	instID := insts[0].ID

	rr = doReq(t, srv, "GET", "/api/v1/workbench?instrument_id=1&measured_at=2026-12-25", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("workbench status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 4. 批量录入一条 1-3s 失控数据并校验返回状态
	rr = doReq(t, srv, "GET", "/api/v1/items?instrument_id=1", nil)
	var items []model.TestItem
	_ = json.Unmarshal(rr.Body.Bytes(), &items)
	gluID := items[0].ID

	rr = doReq(t, srv, "GET", "/api/v1/lots?test_item_id=1", nil)
	var lots []model.QCLot
	_ = json.Unmarshal(rr.Body.Bytes(), &lots)
	var activeLotID int64
	for _, l := range lots {
		if l.Active {
			activeLotID = l.ID
			break
		}
	}

	rr = doReq(t, srv, "POST", "/api/v1/records/batch", map[string]any{
		"measured_at":   "2026-12-28",
		"batch_no":      1,
		"run_type":      "routine",
		"operator_name": "张检验",
		"entries": []map[string]any{
			{"test_item_id": gluID, "qc_lot_id": activeLotID, "raw_value": "9.99"},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("batch records status=%d body=%s", rr.Code, rr.Body.String())
	}
	var created []model.QCRecord
	_ = json.Unmarshal(rr.Body.Bytes(), &created)
	if len(created) != 1 || created[0].Status != model.StatusOutOfControl {
		t.Fatalf("expected out_of_control record, got %+v", created)
	}

	// 5. 查询失控事件并完成处理 + 审核闭环
	rr = doReq(t, srv, "GET", "/api/v1/ooc-events?status=pending", nil)
	var events []model.OutOfControlEvent
	_ = json.Unmarshal(rr.Body.Bytes(), &events)
	if len(events) == 0 {
		t.Fatalf("expected pending ooc event")
	}
	evID := events[0].ID

	rr = doReq(t, srv, "PUT", "/api/v1/ooc-events/"+itoa(evID), map[string]any{
		"cause_category":      "仪器因素",
		"cause_detail":        "测试闭环",
		"corrective_action":   "清洗后重测",
		"excluded_from_stats": true,
		"handler_name":        "张检验",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("update ooc status=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, srv, "POST", "/api/v1/ooc-events/"+itoa(evID)+"/review", map[string]any{
		"reviewer_name": "王组长",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("review ooc status=%d", rr.Code)
	}

	// 6. 月报与 Excel 导出
	rr = doReq(t, srv, "GET", "/api/v1/reports/monthly?instrument_id="+itoa(instID)+"&month=2026-12", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("monthly report status=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, srv, "GET", "/api/v1/reports/monthly/export?instrument_id="+itoa(instID)+"&month=2026-12", nil)
	if rr.Code != http.StatusOK || rr.Body.Len() < 500 {
		t.Fatalf("export xlsx failed status=%d len=%d", rr.Code, rr.Body.Len())
	}
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestSettingsPasswordAuth(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)

	// 默认密码状态应为 true
	rr := doReq(t, srv, "GET", "/api/v1/settings/auth-status", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("auth-status code=%d", rr.Code)
	}
	var st map[string]bool
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if !st["is_default_password"] {
		t.Fatalf("expected is_default_password=true")
	}

	// 错密码拦截
	rr = doReq(t, srv, "POST", "/api/v1/settings/verify", map[string]string{"password": "wrong"})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password code=%d, want 401", rr.Code)
	}

	// 未解锁时改密应被 401 拦截
	rr = doReq(t, srv, "POST", "/api/v1/settings/change-password", map[string]string{
		"old_password": "123456",
		"new_password": "lis8888",
	})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated change-password code=%d, want 401", rr.Code)
	}

	// 未解锁不能下载整库备份
	if rr := doReq(t, srv, "GET", "/api/v1/backup/download", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated backup download code=%d, want 401", rr.Code)
	}
	if rr := doReq(t, srv, "GET", "/api/v1/settings/auto-backup/download?file=lis-iqc-auto-20261213.db", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated auto-backup download code=%d, want 401", rr.Code)
	}

	// 默认密码 123456 解锁（一级设置）后，未解二级密码调高级接口仍应被 401 拦截
	tok := unlockSettings(t, srv)
	if rr := doAuthReq(t, srv, tok, "GET", "/api/v1/settings/auto-backup/download?file=bad", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("without advanced token should return 401, got %d", rr.Code)
	}

	// 二级密码解锁后已通过鉴权拦截（不再返回 401；auto-backup 下载进入参数校验返回 400）
	advTok := unlockAdvanced(t, srv, tok)
	if rr := doAdvReq(t, srv, tok, advTok, "GET", "/api/v1/settings/auto-backup/download?file=bad", nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("authenticated auto-backup download code=%d, want 400", rr.Code)
	}

	// 修改密码后旧密码失效，新密码生效
	rr = doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/settings/change-password", map[string]string{
		"old_password": "123456",
		"new_password": "lis8888",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("change-password code=%d, body=%s", rr.Code, rr.Body.String())
	}

	rr = doReq(t, srv, "POST", "/api/v1/settings/verify", map[string]string{"password": "123456"})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("old password should fail, got %d", rr.Code)
	}
	rr = doReq(t, srv, "POST", "/api/v1/settings/verify", map[string]string{"password": "lis8888"})
	if rr.Code != http.StatusOK {
		t.Fatalf("new password should succeed, got %d", rr.Code)
	}

	// 验证连续错误密码爆破将触发 rate.Limiter (429)
	got429 := false
	for range 12 {
		r2 := doReq(t, srv, "POST", "/api/v1/settings/verify", map[string]string{"password": "wrong"})
		if r2.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatalf("expected 429 rate limit after rapid password attempts")
	}
}

func TestClinicalWorkloadReducers(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)

	// 1. 初始化框架 + 克隆仪器
	tok := unlockSettings(t, srv)
	rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}
	rr = doAuthReq(t, srv, tok, "POST", "/api/v1/instruments/1/clone", map[string]any{
		"name":         "AU5800-2号机",
		"include_lots": true,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("clone instrument code=%d body=%s", rr.Code, rr.Body.String())
	}

	// 2. 批量换批
	rr = doReq(t, srv, "GET", "/api/v1/lots/by-lot-no?lot_no=GLU2612L", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("lots by lot_no code=%d", rr.Code)
	}
	var oldLots []struct {
		ID         int64   `json:"id"`
		TargetMean float64 `json:"target_mean"`
		TargetSD   float64 `json:"target_sd"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &oldLots)
	if len(oldLots) == 0 {
		t.Fatalf("expected lots for GLU2612L")
	}
	rr = doAuthReq(t, srv, tok, "POST", "/api/v1/lots/batch-replace", map[string]any{
		"new_lot_no":  "GLU2701L",
		"expiry_date": "2027-12-31",
		"items": []map[string]any{
			{"old_lot_id": oldLots[0].ID, "target_mean": 5.55, "target_sd": 0.12},
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("batch replace code=%d body=%s", rr.Code, rr.Body.String())
	}

	// 3. 失控内嵌补录复测 + 批量审核
	rr = doReq(t, srv, "POST", "/api/v1/records/batch", map[string]any{
		"measured_at":   "2026-12-10",
		"batch_no":      1,
		"run_type":      "routine",
		"operator_name": "张检验",
		"entries": []map[string]any{
			{"test_item_id": 1, "qc_lot_id": oldLots[0].ID, "raw_value": "9.99"},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("batch record code=%d", rr.Code)
	}
	rr = doReq(t, srv, "GET", "/api/v1/ooc-events?status=pending", nil)
	var oocs []model.OutOfControlEvent
	_ = json.Unmarshal(rr.Body.Bytes(), &oocs)
	if len(oocs) == 0 {
		t.Fatalf("expected pending ooc event")
	}
	rr = doReq(t, srv, "POST", "/api/v1/ooc-events/"+itoa(oocs[0].ID)+"/retest", map[string]any{
		"raw_value":     "5.51",
		"operator_name": "张检验",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("ooc retest code=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, srv, "POST", "/api/v1/ooc-events/batch-review", map[string]any{
		"ids":           []int64{oocs[0].ID},
		"reviewer_name": "王组长",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("batch review code=%d", rr.Code)
	}

	// 4. 全科室月报与 Excel 导出
	rr = doReq(t, srv, "GET", "/api/v1/reports/monthly/all?month=2026-12", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("monthly all code=%d", rr.Code)
	}
	rr = doReq(t, srv, "GET", "/api/v1/reports/monthly/export-all?month=2026-12", nil)
	if rr.Code != http.StatusOK || rr.Body.Len() < 500 {
		t.Fatalf("export all xlsx failed code=%d len=%d", rr.Code, rr.Body.Len())
	}

	// 5. 同项目创建多个不同水平应自动递增 level_order
	rr = doAuthReq(t, srv, tok, "POST", "/api/v1/lots", map[string]any{
		"test_item_id":   1,
		"level_name":     "水平3",
		"lot_no":         "GLU2612X",
		"target_mean":    22.0,
		"target_sd":      0.5,
		"is_provisional": true,
		"active":         true,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create level 3 lot code=%d body=%s", rr.Code, rr.Body.String())
	}
	var lot3 model.QCLot
	_ = json.Unmarshal(rr.Body.Bytes(), &lot3)
	if lot3.LevelOrder != 3 || !lot3.IsProvisional {
		t.Fatalf("expected LevelOrder=3 and IsProvisional=true, got %+v", lot3)
	}

	// 6. 长期累积统计与医院抬头设置
	rr = doAuthReq(t, srv, tok, "PUT", "/api/v1/settings/hospital", map[string]string{
		"hospital_name":   "市第一人民医院",
		"department_name": "医学检验中心",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("save hospital settings code=%d", rr.Code)
	}
	rr = doReq(t, srv, "GET", "/api/v1/reports/period?instrument_id=0&start_date=2026-12-01&end_date=2026-12-31", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("period report code=%d body=%s", rr.Code, rr.Body.String())
	}

	// 7. 迎检一键打包 ZIP & 跨仪器比对
	rr = doReq(t, srv, "GET", "/api/v1/reports/monthly/export-zip?month=2026-12", nil)
	if rr.Code != http.StatusOK || rr.Body.Len() < 100 {
		t.Fatalf("export zip failed code=%d len=%d", rr.Code, rr.Body.Len())
	}
	rr = doReq(t, srv, "GET", "/api/v2/items/cross-compare?code=GLU", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("cross compare failed code=%d body=%s", rr.Code, rr.Body.String())
	}

	// 8. ISO 15189 靶值变更履历 + 长期 MU 接口
	rr = doReq(t, srv, "POST", "/api/v1/lots/1/apply-target", map[string]any{
		"target_mean": 5.58, "target_sd": 0.14, "source_desc": "20天累积确立", "changed_by": "王组长",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("apply target code=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, srv, "GET", "/api/v1/lots/1/target-history", nil)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte("20天累积确立")) {
		t.Fatalf("expected target history recorded, code=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, srv, "GET", "/api/v2/items/1/long-term-mu?months=6&u_cal=1.2", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("long term mu code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestV2AnalysisRiskAndSnapshots(t *testing.T) {
	srv := setupTestServer(t)

	tok := unlockSettings(t, srv)
	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil); rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}
	advTok := unlockAdvanced(t, srv, tok)
	pr := doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/simulator/preview", map[string]any{
		"instrument_id": 1, "start_date": "2026-12-01", "end_date": "2026-12-10", "mode": "normal",
	})
	if pr.Code != http.StatusOK {
		t.Fatalf("sim preview code=%d body=%s", pr.Code, pr.Body.String())
	}
	var simPrev struct {
		Records json.RawMessage `json:"records"`
	}
	_ = json.Unmarshal(pr.Body.Bytes(), &simPrev)
	if rr := doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/simulator/commit", map[string]any{
		"records": simPrev.Records, "operator_name": "张检验",
	}); rr.Code != http.StatusOK {
		t.Fatalf("sim commit code=%d body=%s", rr.Code, rr.Body.String())
	}

	// OpenAPI 3.1
	if rr := doReq(t, srv, "GET", "/api/v2/openapi.json", nil); rr.Code != http.StatusOK {
		t.Fatalf("openapi code=%d body=%s", rr.Code, rr.Body.String())
	}

	// Findings
	if rr := doReq(t, srv, "GET", "/api/v2/analysis/findings?start_date=2026-12-01&end_date=2026-12-10", nil); rr.Code != http.StatusOK {
		t.Fatalf("findings code=%d body=%s", rr.Code, rr.Body.String())
	}

	// EWMA
	if rr := doReq(t, srv, "GET", "/api/v2/items/1/ewma", nil); rr.Code != http.StatusOK {
		t.Fatalf("ewma code=%d body=%s", rr.Code, rr.Body.String())
	}

	// Risk Design
	if rr := doReq(t, srv, "POST", "/api/v2/items/1/risk-design", map[string]any{
		"daily_patient_count": 240, "target_max_enuf": 1.0,
	}); rr.Code != http.StatusOK {
		t.Fatalf("risk design code=%d body=%s", rr.Code, rr.Body.String())
	}

	// Grubbs
	if rr := doReq(t, srv, "GET", "/api/v2/lots/1/grubbs-target", nil); rr.Code != http.StatusOK {
		t.Fatalf("grubbs code=%d body=%s", rr.Code, rr.Body.String())
	}

	// Parallel Compare
	if rr := doReq(t, srv, "POST", "/api/v2/lots/parallel-compare", map[string]any{
		"old_values": []float64{5.50, 5.51, 5.49, 5.52, 5.48},
		"new_values": []float64{5.85, 5.88, 5.82, 5.86, 5.84},
	}); rr.Code != http.StatusOK {
		t.Fatalf("parallel compare code=%d body=%s", rr.Code, rr.Body.String())
	}

	// Report Snapshot Draft & Lock
	rr := doReq(t, srv, "POST", "/api/v2/reports/snapshots/draft", map[string]any{"instrument_id": 0, "month": "2026-12"})
	if rr.Code != http.StatusOK {
		t.Fatalf("draft snapshot code=%d body=%s", rr.Code, rr.Body.String())
	}
	var sn struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sn)
	if sn.ID == 0 || sn.Status != "draft" {
		t.Fatalf("unexpected draft snapshot: %+v", sn)
	}
	rr = doReq(t, srv, "POST", "/api/v2/reports/snapshots/"+itoa(sn.ID)+"/lock", map[string]any{"reviewer_name": "王组长"})
	if rr.Code != http.StatusOK {
		t.Fatalf("lock snapshot code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestLotSDValidationAndOOCSync(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)

	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil); rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}

	// 定量批号 SD=0 必须被拒绝
	rr := doAuthReq(t, srv, tok, "POST", "/api/v1/lots", map[string]any{
		"test_item_id": 1,
		"level_name":   "水平3",
		"lot_no":       "BADLOT01",
		"target_mean":  10.0,
		"target_sd":    0,
		"active":       true,
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for zero SD quantitative lot, got %d (%s)", rr.Code, rr.Body.String())
	}

	// 录入一条 1-3s 失控记录并处理，随后修改数值恢复在控，失控台账应同步清理
	rr = doReq(t, srv, "POST", "/api/v1/records/batch", map[string]any{
		"measured_at":   "2026-12-01",
		"batch_no":      1,
		"operator_name": "张检验",
		"entries": []map[string]any{
			{"test_item_id": 1, "qc_lot_id": 1, "raw_value": "999.0"},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("batch insert code=%d body=%s", rr.Code, rr.Body.String())
	}
	var recs []model.QCRecord
	_ = json.Unmarshal(rr.Body.Bytes(), &recs)
	if len(recs) != 1 || recs[0].Status != model.StatusOutOfControl {
		t.Fatalf("expected 1 ooc record, got %+v", recs)
	}

	// 模拟已处理失控事件
	evResp := doReq(t, srv, "GET", "/api/v1/ooc-events?month=2026-12", nil)
	var evs []model.OutOfControlEvent
	_ = json.Unmarshal(evResp.Body.Bytes(), &evs)
	if len(evs) != 1 {
		t.Fatalf("expected 1 ooc event, got %d", len(evs))
	}
	_ = doReq(t, srv, "PUT", "/api/v1/ooc-events/"+itoa(evs[0].ID), map[string]any{
		"cause_category":    "样本问题",
		"cause_detail":      "气泡",
		"corrective_action": "复测",
		"handler_name":      "张检验",
	})

	// 修改记录值使其恢复在控（取批号1靶值）
	lotsResp := doReq(t, srv, "GET", "/api/v1/lots?test_item_id=1", nil)
	var lots []model.QCLot
	_ = json.Unmarshal(lotsResp.Body.Bytes(), &lots)
	upd := doReq(t, srv, "PUT", "/api/v1/records/"+itoa(recs[0].ID), map[string]any{
		"measured_at":   "2026-12-01",
		"batch_no":      1,
		"run_type":      "routine",
		"raw_value":     "5.5",
		"numeric_value": lots[0].TargetMean,
		"operator_name": "张检验",
	})
	if upd.Code != http.StatusOK {
		t.Fatalf("update record code=%d body=%s", upd.Code, upd.Body.String())
	}

	// 失控事件应已同步清除
	evResp2 := doReq(t, srv, "GET", "/api/v1/ooc-events?month=2026-12", nil)
	var evs2 []model.OutOfControlEvent
	_ = json.Unmarshal(evResp2.Body.Bytes(), &evs2)
	if len(evs2) != 0 {
		t.Fatalf("expected ooc event cleaned up after record returned in_control, got %d", len(evs2))
	}
}

func TestOpenStabilityExpiryAlert(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)

	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil); rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}

	// 创建一个整批效期很远，但开瓶日期在 20 天前且仅稳定 7 天的质控批号
	openedAt := time.Now().AddDate(0, 0, -20).Format("2006-01-02")
	farExp := time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	rr := doAuthReq(t, srv, tok, "POST", "/api/v1/lots", map[string]any{
		"test_item_id":        1,
		"level_name":          "开瓶测试水平",
		"lot_no":              "OPEN-EXP-01",
		"target_mean":         5.5,
		"target_sd":           0.2,
		"expiry_date":         farExp,
		"opened_at":           openedAt,
		"open_stability_days": 7,
		"active":              true,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create open stability lot code=%d body=%s", rr.Code, rr.Body.String())
	}

	dashResp := doReq(t, srv, "GET", "/api/v1/dashboard", nil)
	if dashResp.Code != http.StatusOK {
		t.Fatalf("dashboard code=%d", dashResp.Code)
	}
	var dash struct {
		ExpiryAlerts []model.ExpiryAlert `json:"expiry_alerts"`
	}
	if err := json.Unmarshal(dashResp.Body.Bytes(), &dash); err != nil {
		t.Fatalf("decode dashboard: %v", err)
	}
	found := false
	for _, a := range dash.ExpiryAlerts {
		if a.LotNo == "OPEN-EXP-01" {
			found = true
			if a.AlertReason != "开瓶效期" || a.AlertLevel != "expired" || a.DaysLeft >= 0 {
				t.Fatalf("unexpected open stability alert: %+v", a)
			}
		}
	}
	if !found {
		t.Fatalf("expected OPEN-EXP-01 in expiry_alerts, got %+v", dash.ExpiryAlerts)
	}
}

func TestReviewerPinPolicyEnforcement(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)

	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil); rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}
	// 创建带 PIN 的审核组长
	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/operators", map[string]any{
		"name":   "陈主任",
		"role":   "reviewer",
		"pin":    "8899",
		"active": true,
	}); rr.Code != http.StatusCreated {
		t.Fatalf("create reviewer code=%d body=%s", rr.Code, rr.Body.String())
	}
	// 开启 PIN 强校验
	if rr := doAuthReq(t, srv, tok, "PUT", "/api/v1/settings/reviewer-pin-policy", map[string]bool{
		"require_reviewer_pin": true,
	}); rr.Code != http.StatusOK {
		t.Fatalf("enable pin policy code=%d", rr.Code)
	}

	// 锁月不传或错传 PIN 必须返回 403，正确 PIN 返回 200
	draft := doReq(t, srv, "POST", "/api/v2/reports/snapshots/draft", map[string]any{
		"instrument_id": 1,
		"month":         "2026-12",
	})
	if draft.Code != http.StatusOK {
		t.Fatalf("create draft code=%d body=%s", draft.Code, draft.Body.String())
	}
	var sn struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(draft.Body.Bytes(), &sn)

	if rr := doReq(t, srv, "POST", "/api/v2/reports/snapshots/"+itoa(sn.ID)+"/lock", map[string]any{
		"reviewer_name": "陈主任",
		"reviewer_pin":  "0000",
	}); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong reviewer pin, got %d", rr.Code)
	}
	if rr := doReq(t, srv, "POST", "/api/v2/reports/snapshots/"+itoa(sn.ID)+"/lock", map[string]any{
		"reviewer_name": "陈主任",
		"reviewer_pin":  "8899",
	}); rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid reviewer pin, got %d (%s)", rr.Code, rr.Body.String())
	}
}
