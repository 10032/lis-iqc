package api

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"lis-iqc/internal/db"
)

const maxAttachmentBytes = 5 << 20 // 5MB 单附件上限，避免膨胀单文件 SQLite

type attachmentMeta struct {
	ID          int64  `json:"id"`
	EntityType  string `json:"entity_type"`
	EntityID    int64  `json:"entity_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	CreatedAt   string `json:"created_at"`
}

func allowedAttachmentMIME(filename, detected string) (string, bool) {
	// 强制校验真实文件魔数，防止将 HTML/文本改名为图片或 PDF 上传
	var magicMIME string
	switch {
	case strings.HasPrefix(detected, "image/png"):
		magicMIME = "image/png"
	case strings.HasPrefix(detected, "image/jpeg"):
		magicMIME = "image/jpeg"
	case strings.HasPrefix(detected, "image/webp"):
		magicMIME = "image/webp"
	case detected == "application/pdf":
		magicMIME = "application/pdf"
	default:
		return "", false
	}

	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".pdf", "":
		return magicMIME, true
	default:
		return "", false
	}
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	entityType := strings.TrimSpace(r.URL.Query().Get("entity_type"))
	entityID, err := strconv.ParseInt(r.URL.Query().Get("entity_id"), 10, 64)
	if (entityType != "ooc" && entityType != "event") || err != nil || entityID <= 0 {
		writeError(w, http.StatusBadRequest, "无效的附件关联参数")
		return
	}
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT id, entity_type, entity_id, filename, content_type, size_bytes, created_at
		FROM attachments WHERE entity_type=? AND entity_id=? ORDER BY id DESC`, entityType, entityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (attachmentMeta, error) {
		var m attachmentMeta
		return m, rs.Scan(&m.ID, &m.EntityType, &m.EntityID, &m.Filename, &m.ContentType, &m.SizeBytes, &m.CreatedAt)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentBytes+64*1024)
	if err := r.ParseMultipartForm(maxAttachmentBytes + 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "文件过大（单附件上限 5MB）或表单格式错误")
		return
	}
	entityType := strings.TrimSpace(r.FormValue("entity_type"))
	entityID, err := strconv.ParseInt(r.FormValue("entity_id"), 10, 64)
	if (entityType != "ooc" && entityType != "event") || err != nil || entityID <= 0 {
		writeError(w, http.StatusBadRequest, "无效的附件关联参数")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择要上传的附件文件")
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxAttachmentBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取文件失败")
		return
	}
	if len(data) == 0 || len(data) > maxAttachmentBytes {
		writeError(w, http.StatusBadRequest, "附件不能为空且不能超过 5MB")
		return
	}

	detected := http.DetectContentType(data)
	ct, ok := allowedAttachmentMIME(header.Filename, detected)
	if !ok {
		writeError(w, http.StatusBadRequest, "仅支持 PNG / JPG / WebP 图片或 PDF 文件")
		return
	}
	safeName := filepath.Base(strings.TrimSpace(header.Filename))
	if safeName == "" || safeName == "." {
		safeName = "attachment"
	}

	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO attachments(entity_type, entity_id, filename, content_type, size_bytes, data)
		VALUES (?, ?, ?, ?, ?, ?)`, entityType, entityID, safeName, ct, len(data), data)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, attachmentMeta{
		ID:          id,
		EntityType:  entityType,
		EntityID:    entityID,
		Filename:    safeName,
		ContentType: ct,
		SizeBytes:   int64(len(data)),
	})
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的附件ID")
		return
	}
	var filename, ct string
	var data []byte
	err = s.Store.DB.QueryRowContext(r.Context(), `SELECT filename, content_type, data FROM attachments WHERE id=?`, id).
		Scan(&filename, &ct, &data)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "附件不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename*=UTF-8''%s", url.PathEscape(filename)))
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的附件ID")
		return
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM attachments WHERE id=?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
