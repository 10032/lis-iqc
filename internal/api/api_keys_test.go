package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func doBearerReq(t *testing.T, srv http.Handler, bearer, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	return rr
}

func TestAPIKeyScopesAndV2Routes(t *testing.T) {
	t.Parallel()
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)
	advTok := unlockAdvanced(t, srv, tok)

	if rr := doAuthReq(t, srv, tok, "POST", "/api/v1/framework/init", nil); rr.Code != http.StatusOK {
		t.Fatalf("init framework code=%d", rr.Code)
	}

	// 1. 生成 read 与 write 两枚 API Key
	createKey := func(name, scope string) (int64, string) {
		rr := doAdvReq(t, srv, tok, advTok, "POST", "/api/v1/api-keys", map[string]string{"name": name, "scope": scope})
		if rr.Code != http.StatusCreated {
			t.Fatalf("create api key %s code=%d body=%s", scope, rr.Code, rr.Body.String())
		}
		var res struct {
			ID     int64  `json:"id"`
			RawKey string `json:"raw_key"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &res)
		return res.ID, res.RawKey
	}
	readID, readKey := createKey("只读助手", "read")
	_, writeKey := createKey("录入脚本", "write")

	// 2. 未带 Key 访问 /mcp 返回 401；已建 Key 后外部访问 /api/v2/instruments 不带 Key 也返回 401
	if rr := doBearerReq(t, srv, "", "POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /mcp without key, got %d", rr.Code)
	}
	if rr := doBearerReq(t, srv, "", "GET", "/api/v2/instruments", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v2/instruments without key, got %d", rr.Code)
	}

	// 3. read Key 可查 V2 仪器，但不能写 V2 记录（403）
	if rr := doBearerReq(t, srv, readKey, "GET", "/api/v2/instruments", nil); rr.Code != http.StatusOK {
		t.Fatalf("read key GET /api/v2/instruments code=%d body=%s", rr.Code, rr.Body.String())
	}
	batchPayload := map[string]any{
		"measured_at":   "2026-12-13",
		"batch_no":      1,
		"run_type":      "routine",
		"operator_name": "API测试",
		"entries": []map[string]any{
			{"test_item_id": 1, "qc_lot_id": 1, "raw_value": "5.52"},
		},
	}
	if rr := doBearerReq(t, srv, readKey, "POST", "/api/v2/records/batch", batchPayload); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for read key on POST /api/v2/records/batch, got %d", rr.Code)
	}

	// 4. write Key 可写 V2 记录，但不能执行 admin 定靶（403）
	if rr := doBearerReq(t, srv, writeKey, "POST", "/api/v2/records/batch", batchPayload); rr.Code != http.StatusOK {
		t.Fatalf("write key POST /api/v2/records/batch code=%d body=%s", rr.Code, rr.Body.String())
	}
	if rr := doBearerReq(t, srv, writeKey, "POST", "/api/v2/lots/1/apply-target", map[string]any{"target_mean": 5.5, "target_sd": 0.2}); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for write key on apply-target, got %d", rr.Code)
	}

	// 5. 吊销 read Key 后失效返回 401
	if rr := doAdvReq(t, srv, tok, advTok, "DELETE", "/api/v1/api-keys/"+itoa(readID), nil); rr.Code != http.StatusOK {
		t.Fatalf("delete key code=%d", rr.Code)
	}
	if rr := doBearerReq(t, srv, readKey, "GET", "/api/v2/instruments", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoking key, got %d", rr.Code)
	}
}
