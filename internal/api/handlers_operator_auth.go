package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"lis-iqc/internal/db"
	"lis-iqc/internal/model"
)

const operatorTokenTTL = 12 * time.Hour

type operatorSession struct {
	Operator  model.Operator
	ExpiresAt time.Time
}

func (s *Server) isOperatorLoginRequired(ctx context.Context) bool {
	var val string
	err := s.Store.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key='require_operator_login'`).Scan(&val)
	required := errors.Is(err, sql.ErrNoRows) || val == "" || val == "1"
	if !required {
		return false
	}
	// 防死锁：若库内无任何在职人员，临时放行以便前往人员管理补录
	var activeCnt int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM operators WHERE active=1`).Scan(&activeCnt); err == nil && activeCnt == 0 {
		return false
	}
	return true
}

func (s *Server) currentOperatorSession(r *http.Request) (model.Operator, bool) {
	tok := extractToken(r, "X-Operator-Token", "lis_operator_token")
	if tok == "" {
		return model.Operator{}, false
	}
	v, ok := s.operatorTokens.Load(tok)
	if !ok {
		return model.Operator{}, false
	}
	sess, ok := v.(operatorSession)
	if !ok || time.Now().After(sess.ExpiresAt) {
		s.operatorTokens.Delete(tok)
		return model.Operator{}, false
	}
	return sess.Operator, true
}

func (s *Server) revokeOperatorSessions(opID int64) {
	s.operatorTokens.Range(func(k, v any) bool {
		if sess, ok := v.(operatorSession); ok && sess.Operator.ID == opID {
			s.operatorTokens.Delete(k)
		}
		return true
	})
}

func (s *Server) pruneExpiredOperatorSessions() {
	now := time.Now()
	s.operatorTokens.Range(func(k, v any) bool {
		if sess, ok := v.(operatorSession); ok && now.After(sess.ExpiresAt) {
			s.operatorTokens.Delete(k)
		}
		return true
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	reqLogin := s.isOperatorLoginRequired(r.Context())
	op, loggedIn := s.currentOperatorSession(r)

	rows, err := s.Store.DB.QueryContext(r.Context(), `
		SELECT id, name, role, pin, active, (length(COALESCE(signature_blob, X'')) > 0) AS has_sig, created_at FROM operators WHERE active=1 ORDER BY id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ops, err := db.CollectRows(rows, scanOperator)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := map[string]any{
		"require_login": reqLogin,
		"logged_in":     loggedIn,
		"operators":     ops,
	}
	if loggedIn {
		resp["operator"] = op
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.authLimiter != nil && !s.authLimiter.Allow(clientRateKey(r)) {
		writeError(w, http.StatusTooManyRequests, "登录尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		OperatorID int64  `json:"operator_id"`
		Pin        string `json:"pin"`
	}
	if err := decodeJSON(r, &req); err != nil || req.OperatorID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择操作员")
		return
	}

	var o model.Operator
	var pin string
	var active int
	err := s.Store.DB.QueryRowContext(r.Context(), `
		SELECT id, name, role, pin, active, created_at FROM operators WHERE id=? AND active=1`, req.OperatorID).
		Scan(&o.ID, &o.Name, &o.Role, &pin, &active, &o.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "操作员不存在或已停用")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if pin != "" && strings.TrimSpace(req.Pin) != pin {
		writeError(w, http.StatusUnauthorized, "个人 PIN 码错误")
		return
	}
	o.HasPin = pin != ""
	o.Active = active != 0

	tok, err := generateSettingsToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "签发登录令牌失败")
		return
	}
	s.pruneExpiredOperatorSessions()
	s.operatorTokens.Store(tok, operatorSession{
		Operator:  o,
		ExpiresAt: time.Now().Add(operatorTokenTTL),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "lis_operator_token",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(operatorTokenTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "operator": o, "token": tok})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if tok := extractToken(r, "X-Operator-Token", "lis_operator_token"); tok != "" {
		s.operatorTokens.Delete(tok)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "lis_operator_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetOperatorLoginPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequireLogin bool `json:"require_login"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	v := "0"
	if req.RequireLogin {
		v = "1"
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT INTO app_settings(key, value) VALUES ('require_operator_login', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"require_login": req.RequireLogin})
}
