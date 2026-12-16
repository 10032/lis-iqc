package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"lis-iqc/internal/db"
)

func TestOperatorLoginGate(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	srv := NewServer(store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)

	// 1. 默认开启人员登录拦截，未登录访问业务接口返回 401
	if w := doReq(t, srv, http.MethodGet, "/api/v1/dashboard", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without operator login, got %d", w.Code)
	}

	// 2. auth/status 放行并返回在用人员名单
	ws := doReq(t, srv, http.MethodGet, "/api/v1/auth/status", nil)
	if ws.Code != http.StatusOK {
		t.Fatalf("auth/status failed: %d", ws.Code)
	}
	var st struct {
		RequireLogin bool `json:"require_login"`
		LoggedIn     bool `json:"logged_in"`
		Operators    []struct {
			ID int64 `json:"id"`
		} `json:"operators"`
	}
	_ = json.Unmarshal(ws.Body.Bytes(), &st)
	if !st.RequireLogin || st.LoggedIn || len(st.Operators) == 0 {
		t.Fatalf("unexpected auth status: %+v", st)
	}

	// 3. 给首位操作员设置个人 PIN，校验错 PIN 拒绝、对 PIN 签发 Cookie 放行
	opID := st.Operators[0].ID
	if _, err := store.DB.Exec(`UPDATE operators SET pin='2468' WHERE id=?`, opID); err != nil {
		t.Fatal(err)
	}
	if wBad := doReq(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"operator_id": opID, "pin": "0000"}); wBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong pin, got %d", wBad.Code)
	}
	wOk := doReq(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"operator_id": opID, "pin": "2468"})
	if wOk.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", wOk.Code, wOk.Body.String())
	}
	cookies := wOk.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected operator session cookie")
	}

	// 携带 Cookie 访问业务接口成功
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	wd := httptest.NewRecorder()
	srv.ServeHTTP(wd, req)
	if wd.Code != http.StatusOK {
		t.Fatalf("expected 200 after login, got %d: %s", wd.Code, wd.Body.String())
	}

	// 4. 退出登录后失效
	outReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	for _, c := range cookies {
		outReq.AddCookie(c)
	}
	wo := httptest.NewRecorder()
	srv.ServeHTTP(wo, outReq)
	if wo.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", wo.Code)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	for _, c := range cookies {
		req2.AddCookie(c)
	}
	wd2 := httptest.NewRecorder()
	srv.ServeHTTP(wd2, req2)
	if wd2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", wd2.Code)
	}
}

func TestOperatorUpdateAndClearPin(t *testing.T) {
	srv := setupTestServer(t)
	tok := unlockSettings(t, srv)

	// 1. 新建无 PIN 人员
	cr := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/operators", map[string]any{
		"name": "李校验",
		"role": "inspector",
	})
	if cr.Code != http.StatusCreated {
		t.Fatalf("create operator failed: %d %s", cr.Code, cr.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(cr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 2. 为已添加人员设置 PIN
	up := doAuthReq(t, srv, tok, http.MethodPut, fmt.Sprintf("/api/v1/operators/%d", created.ID), map[string]any{
		"name":   "李校验",
		"role":   "reviewer",
		"active": true,
		"pin":    "6688",
	})
	if up.Code != http.StatusOK {
		t.Fatalf("update operator pin failed: %d %s", up.Code, up.Body.String())
	}
	if vr := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/operators/verify-pin", map[string]any{
		"id":  created.ID,
		"pin": "6688",
	}); vr.Code != http.StatusOK {
		t.Fatalf("verify updated pin failed: %d %s", vr.Code, vr.Body.String())
	}

	// 3. 清除 PIN
	cl := doAuthReq(t, srv, tok, http.MethodPut, fmt.Sprintf("/api/v1/operators/%d", created.ID), map[string]any{
		"name":      "李校验",
		"role":      "reviewer",
		"active":    true,
		"clear_pin": true,
	})
	if cl.Code != http.StatusOK {
		t.Fatalf("clear operator pin failed: %d %s", cl.Code, cl.Body.String())
	}
	if vr2 := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/operators/verify-pin", map[string]any{
		"id":  created.ID,
		"pin": "",
	}); vr2.Code != http.StatusOK {
		t.Fatalf("verify cleared pin failed: %d %s", vr2.Code, vr2.Body.String())
	}
}

func TestOperatorDeleteGuardAndSignature(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := NewServer(store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	tok := unlockSettings(t, srv)

	// 1. 若仅剩最后 1 名活跃人员，禁止删除和停用
	if _, err := store.DB.Exec(`DELETE FROM operators WHERE id NOT IN (SELECT id FROM operators ORDER BY id ASC LIMIT 1)`); err != nil {
		t.Fatal(err)
	}
	var onlyID int64
	if err := store.DB.QueryRow(`SELECT id FROM operators LIMIT 1`).Scan(&onlyID); err != nil {
		t.Fatal(err)
	}
	if dr := doAuthReq(t, srv, tok, http.MethodDelete, fmt.Sprintf("/api/v1/operators/%d", onlyID), nil); dr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting last active operator, got %d %s", dr.Code, dr.Body.String())
	}
	if ur := doAuthReq(t, srv, tok, http.MethodPut, fmt.Sprintf("/api/v1/operators/%d", onlyID), map[string]any{
		"name":   "张检验",
		"role":   "inspector",
		"active": false,
	}); ur.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deactivating last active operator, got %d %s", ur.Code, ur.Body.String())
	}

	// 2. 非法文件应被魔数拦截，合法 1x1 PNG 签名可上传/读取/删除
	uploadSig := func(payload []byte) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, err := mw.CreateFormFile("file", "sig.png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(payload)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/operators/%d/signature", onlyID), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Settings-Token", tok)
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		return rr
	}
	if bad := uploadSig([]byte("not-an-image")); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid signature payload, got %d", bad.Code)
	}
	png1x1 := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}
	if ok := uploadSig(png1x1); ok.Code != http.StatusOK {
		t.Fatalf("upload valid png failed: %d %s", ok.Code, ok.Body.String())
	}

	// 3. 登录读取签名，删除后再读应 404
	lr := doReq(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"operator_id": onlyID, "pin": ""})
	if lr.Code != http.StatusOK {
		t.Fatalf("login failed: %d", lr.Code)
	}
	cookies := lr.Result().Cookies()
	getReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/operators/%d/signature", onlyID), nil)
	for _, c := range cookies {
		getReq.AddCookie(c)
	}
	gr := httptest.NewRecorder()
	srv.ServeHTTP(gr, getReq)
	if gr.Code != http.StatusOK || gr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png, got %d %s", gr.Code, gr.Header().Get("Content-Type"))
	}
	if dr := doAuthReq(t, srv, tok, http.MethodDelete, fmt.Sprintf("/api/v1/operators/%d/signature", onlyID), nil); dr.Code != http.StatusOK {
		t.Fatalf("delete signature failed: %d", dr.Code)
	}
	gr2 := httptest.NewRecorder()
	srv.ServeHTTP(gr2, getReq)
	if gr2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after deleting signature, got %d", gr2.Code)
	}

	// 4. 极端空活跃人数时，authStatus 自动放行防死锁
	if _, err := store.DB.Exec(`UPDATE operators SET active=0`); err != nil {
		t.Fatal(err)
	}
	sr := doReq(t, srv, http.MethodGet, "/api/v1/auth/status", nil)
	var st struct {
		RequireLogin bool `json:"require_login"`
	}
	_ = json.Unmarshal(sr.Body.Bytes(), &st)
	if st.RequireLogin {
		t.Fatalf("expected require_login=false when zero active operators to avoid lockout")
	}
}

func TestSessionRevokedOnDeactivateAndV2RequiresLoginWithoutAPIKeys(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := NewServer(store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	tok := unlockSettings(t, srv)

	// 1. 无 API Key 且默认开启全员登录时，未登录访问 /api/v2/* 应被拦截返回 401
	v2Unauth := doReq(t, srv, http.MethodGet, "/api/v2/snapshots", nil)
	if v2Unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /api/v2 without api keys, got %d", v2Unauth.Code)
	}

	// 2. 创建第二名操作员并登录
	cr := doAuthReq(t, srv, tok, http.MethodPost, "/api/v1/operators", map[string]any{
		"name": "临时工",
		"role": "inspector",
	})
	if cr.Code != http.StatusCreated {
		t.Fatalf("create operator failed: %d", cr.Code)
	}
	var op struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(cr.Body.Bytes(), &op)

	lr := doReq(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"operator_id": op.ID, "pin": ""})
	if lr.Code != http.StatusOK {
		t.Fatalf("login failed: %d", lr.Code)
	}
	cookies := lr.Result().Cookies()

	// 登录后访问 /api/v2/* 应放行
	v2Req := httptest.NewRequest(http.MethodGet, "/api/v2/snapshots", nil)
	for _, c := range cookies {
		v2Req.AddCookie(c)
	}
	v2Auth := httptest.NewRecorder()
	srv.ServeHTTP(v2Auth, v2Req)
	if v2Auth.Code == http.StatusUnauthorized {
		t.Fatalf("expected authenticated /api/v2 to succeed, got 401")
	}

	// 3. 停用该人员后，其持有的旧 Cookie 会话应立即失效返回 401
	ur := doAuthReq(t, srv, tok, http.MethodPut, fmt.Sprintf("/api/v1/operators/%d", op.ID), map[string]any{
		"name":   "临时工",
		"role":   "inspector",
		"active": false,
	})
	if ur.Code != http.StatusOK {
		t.Fatalf("deactivate operator failed: %d %s", ur.Code, ur.Body.String())
	}
	dashReq := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	for _, c := range cookies {
		dashReq.AddCookie(c)
	}
	dashRec := httptest.NewRecorder()
	srv.ServeHTTP(dashRec, dashReq)
	if dashRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after operator deactivated, got %d", dashRec.Code)
	}
}
