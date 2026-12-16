package api

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"

	"lis-iqc/internal/db"
	"lis-iqc/internal/mcpserver"
)

// Server 封装 API 依赖与路由。
type Server struct {
	Store            *db.Store
	Logger           *slog.Logger
	Mux              *http.ServeMux
	DisableSimulator bool
	settingsTokens   sync.Map
	advancedTokens   sync.Map
	operatorTokens   sync.Map
	authLimiter      *keyedLimiter
	apiLimiter       *keyedLimiter
	sse              *sseHub
}

// NewServer 创建 HTTP API 服务并挂载内嵌前端静态资源。
func NewServer(store *db.Store, logger *slog.Logger, staticFS fs.FS) *Server {
	s := &Server{
		Store:       store,
		Logger:      logger,
		Mux:         http.NewServeMux(),
		authLimiter: newKeyedLimiter(rate.Every(3*time.Second), 10),
		apiLimiter:  newKeyedLimiter(rate.Limit(120), 240),
		sse:         newSSEHub(),
	}
	s.registerRoutes(staticFS)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 备份恢复接口持有写锁、SSE 为长连接，均不持有 Store 读锁
	if (strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp") &&
		r.URL.Path != "/api/v1/backup/restore" &&
		r.URL.Path != "/api/v1/settings/auto-backup/restore" &&
		r.URL.Path != "/api/v1/events/stream" {
		s.Store.RLock()
		defer s.Store.RUnlock()
	}
	// 对 /api/v2/ 外部开发者接口与 /mcp 执行令牌桶限流与 API Key 权限校验
	if (strings.HasPrefix(r.URL.Path, "/api/v2/") || r.URL.Path == "/mcp") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/openapi") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/docs") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/schemas") {
		if s.apiLimiter != nil && !s.apiLimiter.Allow(clientRateKey(r)) {
			writeError(w, http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
			return
		}
	}
	if strings.HasPrefix(r.URL.Path, "/api/v2/") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/openapi") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/docs") &&
		!strings.HasPrefix(r.URL.Path, "/api/v2/schemas") {
		minScope := "read"
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			minScope = "write"
			if strings.HasSuffix(r.URL.Path, "/apply-target") || strings.HasSuffix(r.URL.Path, "/lock") {
				minScope = "admin"
			}
		}
		hasBearer := extractBearerKey(r) != ""
		var activeKeyCnt int
		_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM api_keys WHERE active=1`).Scan(&activeKeyCnt)
		if hasBearer || activeKeyCnt > 0 {
			if _, code, msg := s.CheckAPIAccess(r, minScope, true); code != http.StatusOK {
				writeError(w, code, msg)
				return
			}
		} else if s.isOperatorLoginRequired(r.Context()) {
			_, loggedIn := s.currentOperatorSession(r)
			if !loggedIn && !s.isValidSettingsToken(extractToken(r, "X-Settings-Token", "lis_settings_token")) {
				writeError(w, http.StatusUnauthorized, "请先选择操作员登录或配置 API Key")
				return
			}
		}
	}
	// 科室工作站人员登录拦截（仅对 /api/v1/* 生效；/api/v2 与 /mcp 走独立的 API Key 鉴权）
	if strings.HasPrefix(r.URL.Path, "/api/v1/") &&
		!strings.HasPrefix(r.URL.Path, "/api/v1/auth/") &&
		r.URL.Path != "/api/v1/settings/auth-status" &&
		r.URL.Path != "/api/v1/settings/verify" &&
		r.URL.Path != "/api/v1/settings/hospital" {
		if s.isOperatorLoginRequired(r.Context()) {
			_, loggedIn := s.currentOperatorSession(r)
			if !loggedIn && !s.isValidSettingsToken(extractToken(r, "X-Settings-Token", "lis_settings_token")) {
				writeError(w, http.StatusUnauthorized, "请先选择操作员登录")
				return
			}
		}
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.Mux.ServeHTTP(rec, r)
	if rec.status < http.StatusBadRequest &&
		(strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp") &&
		r.Method != http.MethodGet && r.Method != http.MethodHead &&
		!isReadOnlyPostPath(r.URL.Path) {
		s.sse.Publish("data_changed")
	}
}

func isReadOnlyPostPath(path string) bool {
	switch path {
	case "/api/v1/settings/verify",
		"/api/v1/settings/advanced-verify",
		"/api/v1/auth/login",
		"/api/v1/auth/logout",
		"/api/v1/operators/verify-pin",
		"/api/v1/import/preview",
		"/api/v1/simulator/preview",
		"/api/v2/lots/parallel-compare":
		return true
	}
	return strings.HasSuffix(path, "/risk-design")
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

func (s *Server) registerRoutes(staticFS fs.FS) {
	// 需系统设置管理密码令牌保护的路由统一走表驱动注册
	authRoutes := []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"POST /api/v1/framework/init", s.handleInitFramework},
		{"POST /api/v1/operators", s.handleCreateOperator},
		{"PUT /api/v1/operators/{id}", s.handleUpdateOperator},
		{"DELETE /api/v1/operators/{id}", s.handleDeleteOperator},
		{"PUT /api/v1/operators/{id}/signature", s.handleUploadOperatorSignature},
		{"DELETE /api/v1/operators/{id}/signature", s.handleDeleteOperatorSignature},
		{"POST /api/v1/sections", s.handleCreateSection},
		{"PUT /api/v1/sections/{id}", s.handleUpdateSection},
		{"DELETE /api/v1/sections/{id}", s.handleDeleteSection},
		{"POST /api/v1/instruments", s.handleCreateInstrument},
		{"PUT /api/v1/instruments/{id}", s.handleUpdateInstrument},
		{"DELETE /api/v1/instruments/{id}", s.handleDeleteInstrument},
		{"POST /api/v1/items", s.handleCreateItem},
		{"PUT /api/v1/items/{id}", s.handleUpdateItem},
		{"DELETE /api/v1/items/{id}", s.handleDeleteItem},
		{"POST /api/v1/lots", s.handleCreateLot},
		{"PUT /api/v1/lots/{id}", s.handleUpdateLot},
		{"DELETE /api/v1/lots/{id}", s.handleDeleteLot},
		{"PUT /api/v1/settings/hospital", s.handleSaveHospitalSettings},
		{"PUT /api/v1/settings/print-options", s.handleSavePrintOptions},
		{"GET /api/v1/settings/advanced-auth-status", s.handleAdvancedAuthStatus},
		{"POST /api/v1/settings/advanced-verify", s.handleVerifyAdvancedPassword},
		{"POST /api/v1/config/import", s.handleConfigImport},
		{"POST /api/v1/instruments/{id}/apply-panel", s.handleApplyPanel},
		{"POST /api/v1/instruments/{id}/clone", s.handleCloneInstrument},
		{"POST /api/v1/instruments/{id}/apply-rules", s.handleApplyRulesToInstrument},
		{"POST /api/v1/lots/batch-replace", s.handleBatchReplaceLot},
		{"PUT /api/v1/settings/reviewer-pin-policy", s.handleSetReviewerPinPolicy},
		{"PUT /api/v1/settings/operator-login-policy", s.handleSetOperatorLoginPolicy},
	}
	for _, rt := range authRoutes {
		s.Mux.HandleFunc(rt.pattern, s.requireSettingsAuth(rt.handler))
	}

	// 高级参数设置（一级设置密码 + 二级高级密码双重保护）
	advancedRoutes := []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"POST /api/v1/simulator/preview", s.handleSimulatorPreview},
		{"POST /api/v1/simulator/commit", s.handleSimulatorCommit},
		{"POST /api/v1/demo/clear", s.handleClearDemo},
		{"PUT /api/v1/settings/simulator-policy", s.handleSetSimulatorPolicy},
		{"PUT /api/v1/settings/auto-backup", s.handleSaveAutoBackup},
		{"POST /api/v1/settings/auto-backup/run", s.handleRunAutoBackup},
		{"POST /api/v1/settings/auto-backup/restore", s.handleRestoreAutoBackup},
		{"GET /api/v1/settings/auto-backup/download", s.handleDownloadAutoBackup},
		{"GET /api/v1/backup/download", s.handleBackupDownload},
		{"POST /api/v1/backup/restore", s.handleBackupRestore},
		{"POST /api/v1/settings/change-password", s.handleChangeSettingsPassword},
		{"POST /api/v1/settings/advanced-change-password", s.handleChangeAdvancedPassword},
		{"GET /api/v1/api-keys", s.handleListAPIKeys},
		{"POST /api/v1/api-keys", s.handleCreateAPIKey},
		{"DELETE /api/v1/api-keys/{id}", s.handleDeleteAPIKey},
	}
	for _, rt := range advancedRoutes {
		s.Mux.HandleFunc(rt.pattern, s.requireSettingsAuth(s.requireAdvancedAuth(rt.handler)))
	}

	// 常规公开查询与日常质控操作路由
	s.Mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	s.Mux.HandleFunc("POST /api/v1/auth/login", s.handleAuthLogin)
	s.Mux.HandleFunc("POST /api/v1/auth/logout", s.handleAuthLogout)
	s.Mux.HandleFunc("GET /api/v1/dashboard", s.handleDashboard)
	s.Mux.HandleFunc("GET /api/v1/operators", s.handleListOperators)
	s.Mux.HandleFunc("GET /api/v1/operators/{id}/signature", s.handleGetOperatorSignature)
	s.Mux.HandleFunc("POST /api/v1/operators/verify-pin", s.handleVerifyPin)
	s.Mux.HandleFunc("GET /api/v1/sections", s.handleListSections)
	s.Mux.HandleFunc("GET /api/v1/instruments", s.handleListInstruments)
	s.Mux.HandleFunc("GET /api/v1/items", s.handleListItems)
	s.Mux.HandleFunc("GET /api/v1/presets/tea", s.handleListTEaPresets)
	s.Mux.HandleFunc("GET /api/v1/lots", s.handleListLots)
	s.Mux.HandleFunc("GET /api/v1/lots/{id}/cumulative-target", s.handleCumulativeTarget)
	s.Mux.HandleFunc("GET /api/v1/lots/{id}/target-history", s.handleLotTargetHistory)
	s.Mux.HandleFunc("POST /api/v1/lots/{id}/apply-target", s.handleApplyTarget)

	// 质控数据录入、查询、修改、删除
	s.Mux.HandleFunc("GET /api/v1/workbench", s.handleWorkbenchGet)
	s.Mux.HandleFunc("POST /api/v1/records/batch", s.handleBatchRecords)
	s.Mux.HandleFunc("GET /api/v1/records", s.handleListRecords)
	s.Mux.HandleFunc("PUT /api/v1/records/{id}", s.handleUpdateRecord)
	s.Mux.HandleFunc("DELETE /api/v1/records/{id}", s.handleDeleteRecord)

	// 失控事件闭环 & 附件留痕
	s.Mux.HandleFunc("GET /api/v1/ooc-events", s.handleListOOCEvents)
	s.Mux.HandleFunc("PUT /api/v1/ooc-events/{id}", s.handleUpdateOOCEvent)
	s.Mux.HandleFunc("POST /api/v1/ooc-events/{id}/review", s.handleReviewOOCEvent)
	s.Mux.HandleFunc("POST /api/v1/ooc-events/{id}/retest", s.handleRetestOOCEvent)
	s.Mux.HandleFunc("POST /api/v1/ooc-events/batch-review", s.handleBatchReviewOOCEvents)
	s.Mux.HandleFunc("GET /api/v1/attachments", s.handleListAttachments)
	s.Mux.HandleFunc("POST /api/v1/attachments", s.handleUploadAttachment)
	s.Mux.HandleFunc("GET /api/v1/attachments/{id}/file", s.handleDownloadAttachment)
	s.Mux.HandleFunc("DELETE /api/v1/attachments/{id}", s.handleDeleteAttachment)

	// 事件标记与实时 SSE 同步流
	s.Mux.HandleFunc("GET /api/v1/events", s.handleListQCEvents)
	s.Mux.HandleFunc("GET /api/v1/events/stream", s.sse.ServeHTTP)
	s.Mux.HandleFunc("POST /api/v1/events", s.handleCreateQCEvent)
	s.Mux.HandleFunc("DELETE /api/v1/events/{id}", s.handleDeleteQCEvent)

	// 月度报告与长期累积统计导出
	s.Mux.HandleFunc("GET /api/v1/reports/monthly", s.handleMonthlyReport)
	s.Mux.HandleFunc("GET /api/v1/reports/monthly/export", s.handleExportMonthlyXLSX)
	s.Mux.HandleFunc("GET /api/v1/reports/monthly/all", s.handleMonthlyReportAll)
	s.Mux.HandleFunc("GET /api/v1/reports/monthly/export-all", s.handleExportAllMonthlyXLSX)
	s.Mux.HandleFunc("GET /api/v1/reports/monthly/export-zip", s.handleExportMonthlyZIP)
	s.Mux.HandleFunc("GET /api/v1/reports/period", s.handlePeriodReport)
	s.Mux.HandleFunc("GET /api/v1/reports/period/export", s.handleExportPeriodXLSX)
	s.Mux.HandleFunc("GET /api/v1/reports/calendar", s.handleQCMonthlyCalendar)

	// 基础只读配置、导入导出与鉴权入口
	s.Mux.HandleFunc("GET /api/v1/settings/hospital", s.handleGetHospitalSettings)
	s.Mux.HandleFunc("GET /api/v1/settings/print-options", s.handleGetPrintOptions)
	s.Mux.HandleFunc("GET /api/v1/config/import-template", s.handleConfigImportTemplate)
	s.Mux.HandleFunc("GET /api/v1/presets/panels", s.handleListPanels)
	s.Mux.HandleFunc("GET /api/v1/lots/active-lot-nos", s.handleActiveLotNos)
	s.Mux.HandleFunc("GET /api/v1/lots/by-lot-no", s.handleLotsByLotNo)
	s.Mux.HandleFunc("GET /api/v1/settings/auto-backup", s.handleGetAutoBackup)
	s.Mux.HandleFunc("GET /api/v1/settings/auto-backup/list", s.handleListAutoBackups)
	s.Mux.HandleFunc("GET /api/v1/import/template", s.handleDownloadImportTemplate)
	s.Mux.HandleFunc("GET /api/v1/import/templates", s.handleListImportTemplates)
	s.Mux.HandleFunc("POST /api/v1/import/templates", s.handleSaveImportTemplate)
	s.Mux.HandleFunc("DELETE /api/v1/import/templates/{id}", s.handleDeleteImportTemplate)
	s.Mux.HandleFunc("POST /api/v1/import/preview", s.handleImportPreview)
	s.Mux.HandleFunc("POST /api/v1/import/commit", s.handleImportCommit)
	s.Mux.HandleFunc("GET /api/v1/settings/auth-status", s.handleSettingsAuthStatus)
	s.Mux.HandleFunc("GET /api/v1/settings/reviewer-pin-policy", s.handleGetReviewerPinPolicy)
	s.Mux.HandleFunc("GET /api/v1/settings/simulator-policy", s.handleGetSimulatorPolicy)
	s.Mux.HandleFunc("POST /api/v1/settings/verify", s.handleVerifySettingsPassword)

	// V2 Huma OpenAPI 接口（分析、EWMA、风险QC、平行比对、Grubbs、月报快照、单次失控报告及全量业务对接）
	s.registerV2Routes()

	// MCP Streamable HTTP 端点（强制 Bearer API Key 鉴权）
	mcpHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		scope, code, _ := s.CheckAPIAccess(r, "read", false)
		if code != http.StatusOK {
			return nil
		}
		return mcpserver.NewMCPServer(s.Store, scope)
	}, nil)
	s.Mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if _, code, msg := s.CheckAPIAccess(r, "read", false); code != http.StatusOK {
			writeError(w, code, msg)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	})

	// 静态前端资源（SPA fallback）
	if staticFS != nil {
		fileServer := http.FileServer(http.FS(staticFS))
		s.Mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusNotFound, "接口不存在")
				return
			}
			cleanPath := strings.TrimPrefix(r.URL.Path, "/")
			if cleanPath == "" {
				cleanPath = "index.html"
			}
			if _, err := fs.Stat(staticFS, cleanPath); err != nil {
				// SPA 回退到 index.html
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func pathID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}
