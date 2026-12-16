package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"

	"lis-iqc/internal/db"
)

type APIKeyItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	KeyPrefix  string `json:"key_prefix"`
	Scope      string `json:"scope"`
	Active     bool   `json:"active"`
	LastUsedAt string `json:"last_used_at"`
	CreatedAt  string `json:"created_at"`
}

func scopeRank(scope string) int {
	switch scope {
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

func extractBearerKey(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func isLoopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// VerifyAPIKey 校验明文 API Key 是否有效并返回权限等级（read/write/admin）。
func (s *Server) VerifyAPIKey(ctx context.Context, rawKey string) (string, bool) {
	if rawKey == "" {
		return "", false
	}
	var id int64
	var scope string
	var active bool
	err := s.Store.DB.QueryRowContext(ctx, `
		SELECT id, scope, active FROM api_keys WHERE key_hash = ? LIMIT 1`,
		hashAPIKey(rawKey),
	).Scan(&id, &scope, &active)
	if err != nil || !active || scopeRank(scope) == 0 {
		return "", false
	}
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE api_keys SET last_used_at = datetime('now','localtime') WHERE id = ?`, id)
	return scope, true
}

// CheckAPIAccess 供 HTTP / V2 / MCP 路由统一检查 API Key 或本地访问权限。
func (s *Server) CheckAPIAccess(r *http.Request, minScope string, allowLocalWithoutKey bool) (string, int, string) {
	if rawKey := extractBearerKey(r); rawKey != "" {
		scope, ok := s.VerifyAPIKey(r.Context(), rawKey)
		if !ok {
			return "", http.StatusUnauthorized, "API Key 无效或已停用"
		}
		if scopeRank(scope) < scopeRank(minScope) {
			return "", http.StatusForbidden, "API Key 权限不足（需要 " + minScope + " 权限）"
		}
		return scope, http.StatusOK, ""
	}
	if allowLocalWithoutKey && isLoopbackRequest(r) {
		return "admin", http.StatusOK, ""
	}
	// 已解锁设置会话的浏览器也可调用
	tok := strings.TrimSpace(r.Header.Get("X-Settings-Token"))
	if tok == "" {
		if c, err := r.Cookie("lis_settings_token"); err == nil {
			tok = strings.TrimSpace(c.Value)
		}
	}
	if s.isValidSettingsToken(tok) {
		return "admin", http.StatusOK, ""
	}
	return "", http.StatusUnauthorized, "缺少有效的 Authorization: Bearer <API_KEY>"
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT id, name, key_prefix, scope, active, last_used_at, created_at
		FROM api_keys ORDER BY id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := db.CollectRows(rows, func(rs db.RowScanner) (APIKeyItem, error) {
		var k APIKeyItem
		err := rs.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.Scope, &k.Active, &k.LastUsedAt, &k.CreatedAt)
		return k, err
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写密钥名称")
		return
	}
	if scopeRank(req.Scope) == 0 {
		req.Scope = "read"
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		writeError(w, http.StatusInternalServerError, "生成随机密钥失败")
		return
	}
	rawKey := "lisiqc_" + hex.EncodeToString(b)
	prefix := rawKey[:15] + "..."
	res, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO api_keys(name, key_prefix, key_hash, scope, active)
		VALUES (?, ?, ?, ?, 1)`,
		strings.TrimSpace(req.Name), prefix, hashAPIKey(rawKey), req.Scope,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         id,
		"name":       strings.TrimSpace(req.Name),
		"key_prefix": prefix,
		"scope":      req.Scope,
		"raw_key":    rawKey,
	})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效ID")
		return
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM api_keys WHERE id=?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
