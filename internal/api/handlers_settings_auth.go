package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const settingsTokenTTL = 8 * time.Hour

func generateSettingsToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func issueTokenIn(m *sync.Map) (string, error) {
	tok, err := generateSettingsToken()
	if err != nil {
		return "", err
	}
	m.Store(tok, time.Now().Add(settingsTokenTTL))
	return tok, nil
}

func isValidTokenIn(m *sync.Map, tok string) bool {
	if tok == "" {
		return false
	}
	v, ok := m.Load(tok)
	if !ok {
		return false
	}
	exp, ok := v.(time.Time)
	if !ok || time.Now().After(exp) {
		m.Delete(tok)
		return false
	}
	return true
}

func (s *Server) issueSettingsToken() (string, error)   { return issueTokenIn(&s.settingsTokens) }
func (s *Server) isValidSettingsToken(tok string) bool { return isValidTokenIn(&s.settingsTokens, tok) }
func (s *Server) issueAdvancedToken() (string, error)   { return issueTokenIn(&s.advancedTokens) }

func extractToken(r *http.Request, headerName, cookieName string) string {
	tok := strings.TrimSpace(r.Header.Get(headerName))
	if tok == "" {
		if c, err := r.Cookie(cookieName); err == nil {
			tok = strings.TrimSpace(c.Value)
		}
	}
	return tok
}

func (s *Server) requireSettingsAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isValidTokenIn(&s.settingsTokens, extractToken(r, "X-Settings-Token", "lis_settings_token")) {
			writeError(w, http.StatusUnauthorized, "请先在「系统设置」输入管理密码解锁")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdvancedAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isValidTokenIn(&s.advancedTokens, extractToken(r, "X-Advanced-Token", "lis_advanced_token")) {
			writeError(w, http.StatusUnauthorized, "请先输入「高级参数设置」二级密码解锁")
			return
		}
		next(w, r)
	}
}

func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// verifyPassword 同时兼容新版 bcrypt 与老库遗留 SHA-256 哈希；命中旧哈希时提示原地升级。
func verifyPassword(pw, dbHash string) (ok bool, needsUpgrade bool) {
	if strings.HasPrefix(dbHash, "$2") {
		return bcrypt.CompareHashAndPassword([]byte(dbHash), []byte(pw)) == nil, false
	}
	sum := sha256.Sum256([]byte(pw))
	gotHex := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(gotHex), []byte(dbHash)) == 1 {
		return true, true
	}
	return false, false
}

func (s *Server) handleSettingsAuthStatus(w http.ResponseWriter, r *http.Request) {
	var changed string
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='settings_password_changed'`).Scan(&changed)
	if err != nil {
		changed = "0"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"is_default_password": changed != "1",
	})
}

func (s *Server) handleVerifySettingsPassword(w http.ResponseWriter, r *http.Request) {
	if s.authLimiter != nil && !s.authLimiter.Allow(clientRateKey(r)) {
		writeError(w, http.StatusTooManyRequests, "密码尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	var dbHash string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='settings_password_hash'`).Scan(&dbHash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok, needsUpgrade := verifyPassword(req.Password, dbHash)
	if !ok {
		writeError(w, http.StatusUnauthorized, "管理密码错误")
		return
	}
	if needsUpgrade {
		if upgraded, err := hashPassword(req.Password); err == nil {
			_, _ = s.Store.DB.ExecContext(r.Context(), `UPDATE app_settings SET value=? WHERE key='settings_password_hash'`, upgraded)
		}
	}
	tok, err := s.issueSettingsToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "签发会话令牌失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "lis_settings_token",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(settingsTokenTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": tok})
}

func (s *Server) handleChangeSettingsPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	newPw := strings.TrimSpace(req.NewPassword)
	if len(newPw) < 4 {
		writeError(w, http.StatusBadRequest, "新密码长度不能少于 4 位")
		return
	}

	var dbHash string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='settings_password_hash'`).Scan(&dbHash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ok, _ := verifyPassword(req.OldPassword, dbHash); !ok {
		writeError(w, http.StatusUnauthorized, "原管理密码错误")
		return
	}

	newHash, err := hashPassword(newPw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "密码加密失败")
		return
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('settings_password_hash', ?)`, newHash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('settings_password_changed', '1')`); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetHospitalSettings(w http.ResponseWriter, r *http.Request) {
	var hospital, dept string
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='hospital_name'`).Scan(&hospital)
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='department_name'`).Scan(&dept)
	if dept == "" {
		dept = "临床检验科"
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"hospital_name":   hospital,
		"department_name": dept,
	})
}

func (s *Server) handleSaveHospitalSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HospitalName   string `json:"hospital_name"`
		DepartmentName string `json:"department_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	dept := strings.TrimSpace(req.DepartmentName)
	if dept == "" {
		dept = "临床检验科"
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('hospital_name', ?)`, strings.TrimSpace(req.HospitalName))
	_, _ = tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('department_name', ?)`, dept)
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}


// --- 高级参数设置二级密码（默认初始密码 admin888） ---

const defaultAdvancedPassword = "admin888"

func (s *Server) getOrInitAdvancedHash(ctx context.Context) (string, error) {
	var dbHash string
	err := s.Store.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key='advanced_password_hash'`).Scan(&dbHash)
	if errors.Is(err, sql.ErrNoRows) || dbHash == "" {
		h, hErr := hashPassword(defaultAdvancedPassword)
		if hErr != nil {
			return "", hErr
		}
		_, _ = s.Store.DB.ExecContext(ctx, `INSERT OR IGNORE INTO app_settings(key, value) VALUES ('advanced_password_hash', ?)`, h)
		return h, nil
	}
	return dbHash, err
}

func (s *Server) handleAdvancedAuthStatus(w http.ResponseWriter, r *http.Request) {
	var changed string
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='advanced_password_changed'`).Scan(&changed)
	writeJSON(w, http.StatusOK, map[string]any{"is_default_password": changed != "1"})
}

func (s *Server) handleVerifyAdvancedPassword(w http.ResponseWriter, r *http.Request) {
	if s.authLimiter != nil && !s.authLimiter.Allow(clientRateKey(r)) {
		writeError(w, http.StatusTooManyRequests, "密码尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	dbHash, err := s.getOrInitAdvancedHash(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ok, _ := verifyPassword(req.Password, dbHash); !ok {
		writeError(w, http.StatusUnauthorized, "高级设置密码错误")
		return
	}
	tok, err := s.issueAdvancedToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "lis_advanced_token",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(settingsTokenTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": tok})
}

func (s *Server) handleChangeAdvancedPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	newPw := strings.TrimSpace(req.NewPassword)
	if len(newPw) < 4 {
		writeError(w, http.StatusBadRequest, "新密码长度不能少于 4 位")
		return
	}
	dbHash, err := s.getOrInitAdvancedHash(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ok, _ := verifyPassword(req.OldPassword, dbHash); !ok {
		writeError(w, http.StatusUnauthorized, "原高级密码错误")
		return
	}
	newHash, err := hashPassword(newPw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "密码加密失败")
		return
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('advanced_password_hash', ?)`, newHash)
	_, _ = tx.ExecContext(r.Context(), `INSERT OR REPLACE INTO app_settings(key, value) VALUES ('advanced_password_changed', '1')`)
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- 打印选项设置 ---

type PrintOptions struct {
	Orientation   string   `json:"orientation"`
	Density       string   `json:"density"`
	SectionOrder  []string `json:"section_order"`
	ShowStats     bool     `json:"show_stats"`
	ShowMU        bool     `json:"show_mu"`
	ShowSigma     bool     `json:"show_sigma"`
	ShowNarrative bool     `json:"show_narrative"`
	ShowCharts    bool     `json:"show_charts"`
	ShowOOC       bool     `json:"show_ooc"`
	ShowSignature bool     `json:"show_signature"`
}

var defaultPrintSectionOrder = []string{"stats", "mu", "sigma", "narrative", "charts", "ooc", "signature"}

func normalizePrintOptions(opts PrintOptions) PrintOptions {
	if opts.Orientation != "landscape" {
		opts.Orientation = "portrait"
	}
	if opts.Density != "compact" {
		opts.Density = "standard"
	}
	seen := make(map[string]bool, len(defaultPrintSectionOrder))
	validSet := map[string]bool{"stats": true, "mu": true, "sigma": true, "narrative": true, "charts": true, "ooc": true, "signature": true}
	var order []string
	for _, k := range opts.SectionOrder {
		if validSet[k] && !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
	}
	for _, k := range defaultPrintSectionOrder {
		if !seen[k] {
			order = append(order, k)
		}
	}
	opts.SectionOrder = order
	return opts
}

func defaultPrintOptions() PrintOptions {
	return PrintOptions{
		Orientation:   "portrait",
		Density:       "standard",
		SectionOrder:  append([]string(nil), defaultPrintSectionOrder...),
		ShowStats:     true,
		ShowMU:        true,
		ShowSigma:     true,
		ShowNarrative: true,
		ShowCharts:    true,
		ShowOOC:       true,
		ShowSignature: true,
	}
}

func (s *Server) handleGetPrintOptions(w http.ResponseWriter, r *http.Request) {
	opts := defaultPrintOptions()
	var raw string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM app_settings WHERE key='print_options_json'`).Scan(&raw); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &opts)
	}
	writeJSON(w, http.StatusOK, normalizePrintOptions(opts))
}

func (s *Server) handleSavePrintOptions(w http.ResponseWriter, r *http.Request) {
	var opts PrintOptions
	if err := decodeJSON(r, &opts); err != nil {
		writeError(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	opts = normalizePrintOptions(opts)
	b, _ := json.Marshal(opts)
	if _, err := s.Store.DB.ExecContext(r.Context(), `
		INSERT OR REPLACE INTO app_settings(key, value) VALUES ('print_options_json', ?)`, string(b)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, opts)
}
