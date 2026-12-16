package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestAttachmentLifecycle(t *testing.T) {
	srv := setupTestServer(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("entity_type", "ooc")
	_ = mw.WriteField("entity_id", "12")
	fw, err := mw.CreateFormFile("file", "cal.png")
	if err != nil {
		t.Fatal(err)
	}
	// 最小合法 PNG 文件头
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00})
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", w.Code, w.Body.String())
	}
	var created attachmentMeta
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 列表查询
	wl := doReq(t, srv, http.MethodGet, "/api/v1/attachments?entity_type=ooc&entity_id=12", nil)
	if wl.Code != http.StatusOK {
		t.Fatalf("list failed: %d", wl.Code)
	}
	var items []attachmentMeta
	_ = json.Unmarshal(wl.Body.Bytes(), &items)
	if len(items) != 1 || items[0].Filename != "cal.png" {
		t.Fatalf("unexpected attachment list: %+v", items)
	}

	// 下载预览
	wd := doReq(t, srv, http.MethodGet, "/api/v1/attachments/"+strconv.FormatInt(created.ID, 10)+"/file", nil)
	if wd.Code != http.StatusOK || wd.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("download failed: code=%d ct=%s", wd.Code, wd.Header().Get("Content-Type"))
	}

	// 伪装文件魔数拦截测试：扩展名为 .png 但内容为 HTML
	var fakeBody bytes.Buffer
	fmw := multipart.NewWriter(&fakeBody)
	_ = fmw.WriteField("entity_type", "ooc")
	_ = fmw.WriteField("entity_id", "12")
	ffw, _ := fmw.CreateFormFile("file", "evil.png")
	_, _ = ffw.Write([]byte("<html><script>alert(1)</script></html>"))
	_ = fmw.Close()
	fReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", &fakeBody)
	fReq.Header.Set("Content-Type", fmw.FormDataContentType())
	fwRes := httptest.NewRecorder()
	srv.ServeHTTP(fwRes, fReq)
	if fwRes.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for spoofed png magic bytes, got %d", fwRes.Code)
	}

	// 删除
	wdel := doReq(t, srv, http.MethodDelete, "/api/v1/attachments/"+strconv.FormatInt(created.ID, 10), nil)
	if wdel.Code != http.StatusOK {
		t.Fatalf("delete failed: %d", wdel.Code)
	}
}

func TestQCMonthlyCalendar(t *testing.T) {
	srv := setupTestServer(t)
	if _, err := srv.Store.DB.Exec(`INSERT INTO sections(id, name, sort_order) VALUES (1, '生化', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`INSERT INTO instruments(id, section_id, name, active) VALUES (1, 1, 'AU5800', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`
		INSERT INTO test_items(id, instrument_id, code, name, unit, data_type, rules_json, active)
		VALUES (1, 1, 'GLU', '葡萄糖', 'mmol/L', 'quantitative', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`
		INSERT INTO qc_lots(id, test_item_id, level_name, level_order, lot_no, target_mean, target_sd, active)
		VALUES (1, 1, '水平1', 1, 'L1', 5.0, 0.1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.DB.Exec(`
		INSERT INTO qc_records(test_item_id, qc_lot_id, measured_at, batch_no, run_type, raw_value, numeric_value, status)
		VALUES (1, 1, '2026-12-05', 1, 'routine', '5.0', 5.0, 'in_control')`); err != nil {
		t.Fatal(err)
	}

	w := doReq(t, srv, http.MethodGet, "/api/v1/reports/calendar?month=2026-12", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("calendar failed: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Month       string            `json:"month"`
		DaysInMonth int               `json:"days_in_month"`
		Rows        []calendarItemRow `json:"rows"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.DaysInMonth != 31 || len(resp.Rows) != 1 {
		t.Fatalf("unexpected calendar shape: days=%d rows=%d", resp.DaysInMonth, len(resp.Rows))
	}
	if resp.Rows[0].Days[4].Status != "in_control" || resp.Rows[0].Days[4].Count != 1 {
		t.Fatalf("expected day 5 in_control count=1, got %+v", resp.Rows[0].Days[4])
	}
	if resp.Rows[0].Days[0].Status != "missing" {
		t.Fatalf("expected day 1 missing, got %+v", resp.Rows[0].Days[0])
	}
}
