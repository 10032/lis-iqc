package api

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

func scanOperator(rs db.RowScanner) (model.Operator, error) {
	var o model.Operator
	var pin string
	var active, hasSig int
	if err := rs.Scan(&o.ID, &o.Name, &o.Role, &pin, &active, &hasSig, &o.CreatedAt); err != nil {
		return o, err
	}
	o.HasPin = pin != ""
	o.HasSignature = hasSig != 0
	o.Active = active != 0
	return o, nil
}

func (s *Server) handleListOperators(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT id, name, role, pin, active, (length(COALESCE(signature_blob, X'')) > 0) AS has_sig, created_at
		FROM operators ORDER BY active DESC, id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, scanOperator)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateOperator(w http.ResponseWriter, r *http.Request) {
	var req model.Operator
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写操作人姓名")
		return
	}
	if req.Role != model.RoleReviewer {
		req.Role = model.RoleInspector
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO operators(name, role, pin, active) VALUES (?, ?, ?, 1)`,
		strings.TrimSpace(req.Name), string(req.Role), req.Pin)
	if err != nil {
		writeError(w, http.StatusBadRequest, "操作人已存在或参数有误")
		return
	}
	req.ID, _ = res.LastInsertId()
	req.HasPin = req.Pin != ""
	req.Pin = ""
	req.Active = true
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateOperator(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req struct {
		model.Operator
		ClearPin bool `json:"clear_pin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "请填写操作人姓名")
		return
	}
	if req.Role != model.RoleReviewer {
		req.Role = model.RoleInspector
	}
	guardSQL := ""
	args := []any{name, string(req.Role)}
	if req.ClearPin {
		args = append(args, "")
	} else if req.Pin != "" {
		args = append(args, req.Pin)
	}
	args = append(args, req.Active, id)
	if !req.Active {
		guardSQL = ` AND (SELECT COUNT(*) FROM operators WHERE active=1 AND id<>?) > 0`
		args = append(args, id)
	}
	var sqlStmt string
	if req.ClearPin || req.Pin != "" {
		sqlStmt = `UPDATE operators SET name=?, role=?, pin=?, active=? WHERE id=?` + guardSQL
	} else {
		sqlStmt = `UPDATE operators SET name=?, role=?, active=? WHERE id=?` + guardSQL
	}
	res, err := s.Store.DB.ExecContext(r.Context(), sqlStmt, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 && !req.Active {
		writeError(w, http.StatusBadRequest, "至少保留一名在职人员，防止工作站无法登录")
		return
	}
	s.revokeOperatorSessions(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteOperator(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	res, err := s.Store.DB.ExecContext(r.Context(),
		`DELETE FROM operators WHERE id=? AND (SELECT COUNT(*) FROM operators WHERE active=1 AND id<>?) > 0`,
		id, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM operators WHERE id=?`, id).Scan(&exists); err == nil && exists > 0 {
			writeError(w, http.StatusBadRequest, "至少保留一名在职人员，防止工作站无法登录")
			return
		}
	}
	s.revokeOperatorSessions(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

const maxOperatorSignatureBytes = 512 * 1024

func (s *Server) handleUploadOperatorSignature(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxOperatorSignatureBytes+1024)
	if err := r.ParseMultipartForm(maxOperatorSignatureBytes); err != nil {
		writeError(w, http.StatusBadRequest, "签名文件过大（限制 512KB）")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请上传签名图片")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxOperatorSignatureBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxOperatorSignatureBytes {
		writeError(w, http.StatusBadRequest, "签名图片大小需在 1B ~ 512KB 之间")
		return
	}
	mimeType := http.DetectContentType(data)
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		writeError(w, http.StatusBadRequest, "仅支持 PNG / JPG / WebP 签名图片")
		return
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `UPDATE operators SET signature_blob=?, signature_mime=? WHERE id=?`, data, mimeType, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "人员不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "has_signature": true})
}

func (s *Server) handleGetOperatorSignature(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var data []byte
	var mimeType string
	err = s.Store.DB.QueryRowContext(r.Context(), `SELECT signature_blob, signature_mime FROM operators WHERE id=?`, id).Scan(&data, &mimeType)
	if errors.Is(err, sql.ErrNoRows) || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteOperatorSignature(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE operators SET signature_blob=NULL, signature_mime='' WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "has_signature": false})
}


func (s *Server) handleVerifyPin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID  int64  `json:"id"`
		Pin string `json:"pin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	var dbPin string
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT pin FROM operators WHERE id=?`, req.ID).Scan(&dbPin)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "人员不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if dbPin != "" && dbPin != req.Pin {
		writeError(w, http.StatusUnauthorized, "口令错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


// --- Sections ---

func (s *Server) handleListSections(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT id, name, sort_order FROM sections ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (model.Section, error) {
		var sec model.Section
		return sec, rs.Scan(&sec.ID, &sec.Name, &sec.SortOrder)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateSection(w http.ResponseWriter, r *http.Request) {
	var req model.Section
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写专业组名称")
		return
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO sections(name, sort_order) VALUES (?, ?)`, strings.TrimSpace(req.Name), req.SortOrder)
	if err != nil {
		writeError(w, http.StatusBadRequest, "专业组名称已存在")
		return
	}
	req.ID, _ = res.LastInsertId()
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateSection(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req model.Section
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE sections SET name=?, sort_order=? WHERE id=?`, strings.TrimSpace(req.Name), req.SortOrder, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


func (s *Server) handleDeleteSection(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM sections WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


// --- Instruments ---

func (s *Server) handleListInstruments(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT i.id, i.section_id, s.name, i.name, i.model, i.serial_no, i.active
		FROM instruments i
		JOIN sections s ON i.section_id = s.id
		ORDER BY s.sort_order ASC, i.id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (model.Instrument, error) {
		var inst model.Instrument
		var active int
		if err := rs.Scan(&inst.ID, &inst.SectionID, &inst.SectionName, &inst.Name, &inst.Model, &inst.SerialNo, &active); err != nil {
			return inst, err
		}
		inst.Active = active != 0
		return inst, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateInstrument(w http.ResponseWriter, r *http.Request) {
	var req model.Instrument
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" || req.SectionID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择专业组并填写仪器名称")
		return
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO instruments(section_id, name, model, serial_no, active) VALUES (?, ?, ?, ?, 1)`,
		req.SectionID, strings.TrimSpace(req.Name), req.Model, req.SerialNo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.ID, _ = res.LastInsertId()
	req.Active = true
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateInstrument(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	var req model.Instrument
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	active := 0
	if req.Active {
		active = 1
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE instruments SET section_id=?, name=?, model=?, serial_no=?, active=? WHERE id=?`,
		req.SectionID, strings.TrimSpace(req.Name), req.Model, req.SerialNo, active, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


func (s *Server) handleDeleteInstrument(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM instruments WHERE id=?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


// --- Test Items ---


func (s *Server) handleGetReviewerPinPolicy(w http.ResponseWriter, r *http.Request) {
	var val string
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='require_reviewer_pin'`).Scan(&val)
	writeJSON(w, http.StatusOK, map[string]bool{"require_reviewer_pin": val == "1"})
}

func (s *Server) handleSetReviewerPinPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequireReviewerPin bool `json:"require_reviewer_pin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	v := "0"
	if req.RequireReviewerPin {
		v = "1"
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO app_settings(key, value) VALUES ('require_reviewer_pin', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"require_reviewer_pin": req.RequireReviewerPin})
}
