//go:build windows

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName        = "LISIQC"
	serviceDisplayName = "检验科室内质控系统 (LIS-IQC)"
	serviceDesc        = "临床检验科室内质控 (IQC) 服务与内网 Web 工作台"
)

func isWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

type lisService struct {
	run func(ctx context.Context) error
}

func (s *lisService) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- s.run(ctx)
	}()

	changes <- svc.Status{State: svc.Running, Accepts: accepted}

	for {
		select {
		case err := <-done:
			changes <- svc.Status{State: svc.StopPending}
			if err != nil {
				return false, 1
			}
			return false, 0
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				if err := <-done; err != nil {
					return false, 1
				}
				return false, 0
			}
		}
	}
}

func runWindowsService(run func(ctx context.Context) error) error {
	return svc.Run(serviceName, &lisService{run: run})
}

func handleServiceCommand(action string, serviceArgs []string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接 Windows 服务管理器失败（请使用管理员权限运行）: %w", err)
	}
	defer func() { _ = m.Disconnect() }()

	switch action {
	case "install":
		exePath, err := os.Executable()
		if err != nil {
			return fmt.Errorf("获取程序路径失败: %w", err)
		}
		if existing, err := m.OpenService(serviceName); err == nil {
			_ = existing.Close()
			return fmt.Errorf("服务 %s 已存在，如需更新请先执行 -service uninstall 或使用 restart/reinstall", serviceName)
		}
		s, err := m.CreateService(serviceName, exePath, mgr.Config{
			DisplayName:      serviceDisplayName,
			Description:      serviceDesc,
			StartType:        mgr.StartAutomatic,
			DelayedAutoStart: true,
		}, serviceArgs...)
		if err != nil {
			return fmt.Errorf("注册 Windows 服务失败: %w", err)
		}
		// 注册后立即启动服务，免去二次敲命令
		if err := s.Start(); err != nil {
			_ = s.Close()
			return fmt.Errorf("服务已注册但启动失败: %w", err)
		}
		_ = s.Close()

		port := extractPort(serviceArgs, "18080")
		ensureFirewallRule(port)
		printAccessURLs(port, hasTLSArg(serviceArgs))
		return nil

	case "reinstall":
		_ = stopAndDeleteService(m)
		return handleServiceCommand("install", serviceArgs)

	case "uninstall":
		if err := stopAndDeleteService(m); err != nil {
			return err
		}
		return nil

	case "start":
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
		}
		defer func() { _ = s.Close() }()
		if err := s.Start(); err != nil {
			return err
		}
		port := extractPort(serviceArgs, "18080")
		printAccessURLs(port, hasTLSArg(serviceArgs))
		return nil

	case "stop":
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
		}
		defer func() { _ = s.Close() }()
		return stopServiceWait(s)

	case "status":
		s, err := m.OpenService(serviceName)
		if err != nil {
			fmt.Printf("服务 [%s] 尚未安装\n", serviceName)
			return nil
		}
		defer func() { _ = s.Close() }()
		st, err := s.Query()
		if err != nil {
			return err
		}
		stateText := "未知"
		switch st.State {
		case svc.Running:
			stateText = "运行中 (Running)"
		case svc.Stopped:
			stateText = "已停止 (Stopped)"
		case svc.StartPending:
			stateText = "启动中"
		case svc.StopPending:
			stateText = "停止中"
		}
		fmt.Printf("服务 [%s] 状态：%s\n", serviceName, stateText)
		if st.State == svc.Running {
			port := extractPort(serviceArgs, "18080")
			printAccessURLs(port, hasTLSArg(serviceArgs))
		}
		return nil

	default:
		return fmt.Errorf("未知服务操作 %q，支持 install / reinstall / uninstall / start / stop / status", action)
	}
}

func stopServiceWait(s *mgr.Service) error {
	status, err := s.Control(svc.Stop)
	if err != nil {
		return fmt.Errorf("停止服务 %s 失败: %w", serviceName, err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for status.State != svc.Stopped && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		if st, qErr := s.Query(); qErr == nil {
			status = st
		} else {
			break
		}
	}
	return nil
}

func stopAndDeleteService(m *mgr.Mgr) error {
	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}
	defer func() { _ = s.Close() }()
	if st, qErr := s.Query(); qErr == nil && st.State != svc.Stopped {
		_ = stopServiceWait(s)
	}
	if err := s.Delete(); err != nil {
		return fmt.Errorf("卸载服务 %s 失败: %w", serviceName, err)
	}
	return nil
}

func extractPort(args []string, fallback string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-addr" {
			if _, port, err := net.SplitHostPort(args[i+1]); err == nil && port != "" {
				return port
			}
		}
	}
	return fallback
}

func hasTLSArg(args []string) bool {
	for _, a := range args {
		if a == "-tls-cert" {
			return true
		}
	}
	return false
}

func ensureFirewallRule(port string) {
	ruleName := fmt.Sprintf("LIS-IQC Web (%s)", port)
	_ = exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+ruleName).Run()
	if err := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name="+ruleName, "dir=in", "action=allow", "protocol=TCP", "localport="+port).Run(); err != nil {
		fmt.Printf("提示：自动放行防火墙端口 %s 失败（可手动放行）: %v\n", port, err)
	} else {
		fmt.Printf("已自动放行 Windows 防火墙入站端口 %s\n", port)
	}
}

func printAccessURLs(port string, tls bool) {
	scheme := "http"
	if tls {
		scheme = "https"
	}
	fmt.Println("检验科局域网访问地址：")
	ifaces, err := net.Interfaces()
	printed := false
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() {
					s := ip4.String()
					if !strings.HasPrefix(s, "169.254.") {
						fmt.Printf("  %s://%s:%s\n", scheme, s, port)
						printed = true
					}
				}
			}
		}
	}
	if !printed {
		fmt.Printf("  %s://127.0.0.1:%s\n", scheme, port)
	}
}
