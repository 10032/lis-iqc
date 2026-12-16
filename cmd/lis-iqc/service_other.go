//go:build !windows

package main

import (
	"context"
	"fmt"
)

func isWindowsService() bool { return false }

func runWindowsService(_ func(ctx context.Context) error) error {
	return fmt.Errorf("当前操作系统不支持 Windows 服务模式")
}

func handleServiceCommand(_ string, _ []string) error {
	return fmt.Errorf("当前操作系统不支持 -service 命令")
}
