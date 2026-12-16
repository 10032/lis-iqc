package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	lisiqc "lis-iqc"
	"lis-iqc/internal/api"
	"lis-iqc/internal/db"
	"lis-iqc/internal/mcpserver"
)

// Version 可在构建时通过 -ldflags "-X main.Version=x.y.z" 注入。
var Version = "1.0.0"

const maxLogBytes = 10 << 20 // 10MB 单文件上限，防止长期运行写满服务器磁盘

type serverConfig struct {
	addr    string
	dbPath  string
	logPath string
	tlsCert string
	tlsKey  string
	noOpen  bool
}

// rotatingLogWriter 提供单文件 10MB 轮转（保留 .1 备份），避免服务器长期运行日志膨胀。
type rotatingLogWriter struct {
	mu   sync.Mutex
	path string
	file *os.File
	size int64
}

func newRotatingLogWriter(path string) (*rotatingLogWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	var sz int64
	if info, statErr := f.Stat(); statErr == nil {
		sz = info.Size()
	}
	return &rotatingLogWriter{path: path, file: f, size: sz}, nil
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size+int64(len(p)) > maxLogBytes && w.file != nil {
		_ = w.file.Close()
		_ = os.Remove(w.path + ".1")
		_ = os.Rename(w.path, w.path+".1")
		if f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			w.file = f
			w.size = 0
		} else {
			w.file = nil
			return 0, err
		}
	}
	if w.file == nil {
		return 0, os.ErrClosed
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		return w.file.Close()
	}
	return nil
}

func absPathIfSet(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || strings.Contains(p, ":memory:") {
		return p
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "HTTP 服务监听地址（服务器部署建议设为 0.0.0.0:18080）")
	dbPath := flag.String("db", "./lis-iqc.db", "SQLite 数据库文件路径")
	logPath := flag.String("log", "", "日志文件路径（Windows 服务模式下默认写至程序同目录 lis-iqc.log）")
	tlsCert := flag.String("tls-cert", "", "HTTPS 证书路径（PEM）")
	tlsKey := flag.String("tls-key", "", "HTTPS 私钥路径（PEM）")
	noOpen := flag.Bool("no-open", false, "启动后不自动打开浏览器")
	mcpMode := flag.Bool("mcp", false, "以 MCP stdio 模式运行（供 Claude Desktop / Cursor / Antigravity 本地挂载）")
	mcpScope := flag.String("mcp-scope", "admin", "MCP stdio 模式权限等级：read / write / admin")
	svcAction := flag.String("service", "", "Windows 服务管理：install / reinstall / uninstall / start / stop / status")
	showVersion := flag.Bool("version", false, "打印版本号并退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("lis-iqc v%s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
		return
	}

	if (*tlsCert != "" && *tlsKey == "") || (*tlsCert == "" && *tlsKey != "") {
		fmt.Fprintln(os.Stderr, "错误：-tls-cert 与 -tls-key 必须成对提供")
		os.Exit(1)
	}

	if *svcAction != "" {
		svcAddr := *addr
		if svcAddr == "127.0.0.1:18080" {
			svcAddr = "0.0.0.0:18080"
		}
		args := []string{
			"-addr", svcAddr,
			"-db", absPathIfSet(*dbPath),
			"-no-open",
		}
		if *logPath != "" {
			args = append(args, "-log", absPathIfSet(*logPath))
		}
		if *tlsCert != "" && *tlsKey != "" {
			args = append(args, "-tls-cert", absPathIfSet(*tlsCert), "-tls-key", absPathIfSet(*tlsKey))
		}
		if err := handleServiceCommand(*svcAction, args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Windows 服务操作 [%s] 成功\n", *svcAction)
		return
	}

	runningAsSvc := isWindowsService()
	if runningAsSvc {
		if exePath, err := os.Executable(); err == nil {
			_ = os.Chdir(filepath.Dir(exePath))
		}
		*noOpen = true
		if *logPath == "" {
			*logPath = "lis-iqc.log"
		}
	}

	var logWriter io.Writer = os.Stdout
	if *mcpMode {
		logWriter = os.Stderr
	}
	var rotLog *rotatingLogWriter
	if *logPath != "" && !*mcpMode {
		rw, err := newRotatingLogWriter(*logPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "初始化日志文件失败: %v\n", err)
			os.Exit(1)
		}
		rotLog = rw
		defer func() { _ = rotLog.Close() }()
		if runningAsSvc {
			logWriter = rotLog
		} else {
			logWriter = io.MultiWriter(os.Stdout, rotLog)
		}
	}
	logger := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg := serverConfig{
		addr:    *addr,
		dbPath:  *dbPath,
		logPath: *logPath,
		tlsCert: *tlsCert,
		tlsKey:  *tlsKey,
		noOpen:  *noOpen,
	}

	if *mcpMode {
		store, err := db.Open(*dbPath)
		if err != nil {
			logger.Error("初始化数据库失败", "error", err)
			os.Exit(1)
		}
		defer func() { _ = store.Close() }()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := mcpserver.NewMCPServer(store, *mcpScope).Run(ctx, &mcp.StdioTransport{}); err != nil {
			logger.Error("MCP stdio 服务异常退出", "error", err)
			os.Exit(1)
		}
		return
	}

	if runningAsSvc {
		if err := runWindowsService(func(ctx context.Context) error {
			return runServer(ctx, cfg, logger)
		}); err != nil {
			logger.Error("Windows 服务运行失败", "error", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runServer(ctx, cfg, logger); err != nil {
		logger.Error("服务运行失败", "error", err)
		os.Exit(1)
	}
}

func runServer(ctx context.Context, cfg serverConfig, logger *slog.Logger) error {
	store, err := db.Open(cfg.dbPath)
	if err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	defer func() { _ = store.Close() }()

	// 启动时检查今日备份，随后在后台每日凌晨 02:00 定时静默备份
	go func() {
		bCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		dest, bErr := store.RunAutoBackup(bCtx, false)
		cancel()
		if bErr != nil {
			logger.Warn("启动自动备份失败", "error", bErr)
		} else if dest != "" {
			logger.Info("自动静默备份已完成", "file", dest)
		}
		store.StartDailyBackupLoop(ctx, 2, func(dest string, bErr error) {
			if bErr != nil {
				logger.Warn("定时自动备份失败", "error", bErr)
			} else if dest != "" {
				logger.Info("定时自动备份已完成", "file", dest)
			}
		})
	}()

	staticFS, err := lisiqc.WebDistFS()
	if err != nil {
		return fmt.Errorf("加载内嵌前端资源失败: %w", err)
	}

	srv := api.NewServer(store, logger, staticFS)
	go srv.EnsureLastMonthDraftSnapshots(ctx)

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		scheme := "http"
		if cfg.tlsCert != "" {
			scheme = "https"
		}
		// 单机双开保护：若端口已被本软件占用，直接唤醒浏览器打开现有实例并退出
		probeURL := fmt.Sprintf("http://%s/api/v1/dashboard", cfg.addr)
		client := &http.Client{Timeout: 800 * time.Millisecond}
		if resp, pErr := client.Get(probeURL); pErr == nil {
			_ = resp.Body.Close()
			url := fmt.Sprintf("%s://%s", scheme, cfg.addr)
			logger.Info("检测到程序已在运行，正在唤醒浏览器", "url", url)
			if !cfg.noOpen {
				openBrowser(url)
			}
			return nil
		}
		return fmt.Errorf("监听端口 %s 失败: %w", cfg.addr, err)
	}

	httpServer := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	scheme := "http"
	if cfg.tlsCert != "" {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://%s", scheme, ln.Addr().String())
	logger.Info("检验科室内质控系统 (LIS-IQC) 已启动",
		"version", Version,
		"url", url,
		"db", cfg.dbPath,
		"tls", cfg.tlsCert != "",
	)

	if !cfg.noOpen {
		go openBrowser(url)
	}

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if cfg.tlsCert != "" && cfg.tlsKey != "" {
			serveErr = httpServer.ServeTLS(ln, cfg.tlsCert, cfg.tlsKey)
		} else {
			serveErr = httpServer.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("正在关闭服务...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return <-errCh
	case serveErr := <-errCh:
		return serveErr
	}
}

func openBrowser(url string) {
	time.Sleep(300 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
