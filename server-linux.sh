#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_PATH="$APP_DIR/lis-iqc"
SERVICE_NAME="lis-iqc"
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

if [[ ! -x "$BIN_PATH" ]]; then
  chmod +x "$BIN_PATH" 2>/dev/null || true
fi

if [[ ! -f "$BIN_PATH" ]]; then
  echo "[错误] 当前目录未找到 lis-iqc 可执行文件"
  exit 1
fi

require_root() {
  if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    echo "[提示] 请使用 sudo 运行此操作，例如: sudo $0 $1"
    exit 1
  fi
}

do_install() {
  require_root "install"
  cat > "$UNIT_FILE" <<EOF
[Unit]
Description=LIS-IQC Clinical Laboratory IQC Server
After=network.target

[Service]
Type=simple
WorkingDirectory=${APP_DIR}
ExecStart=${BIN_PATH} -addr :18080 -db ${APP_DIR}/lis-iqc.db
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload
  systemctl enable --now "$SERVICE_NAME"

  if command -v ufw >/dev/null 2>&1 && ufw status | grep -q "Status: active"; then
    ufw allow 18080/tcp >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld; then
    firewall-cmd --permanent --add-port=18080/tcp >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi

  echo "[成功] 服务已安装并启动。"
  do_status
}

do_uninstall() {
  require_root "uninstall"
  systemctl disable --now "$SERVICE_NAME" 2>/dev/null || true
  rm -f "$UNIT_FILE"
  systemctl daemon-reload
  echo "[成功] 服务已停止并卸载。"
}

do_restart() {
  require_root "restart"
  systemctl restart "$SERVICE_NAME"
  echo "[成功] 服务已重启。"
}

do_status() {
  systemctl status "$SERVICE_NAME" --no-pager -l || true
  local ip
  ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  if [[ -n "$ip" ]]; then
    echo "局域网访问地址: http://${ip}:18080"
  fi
}

case "${1:-}" in
  install) do_install ;;
  uninstall) do_uninstall ;;
  restart) do_restart ;;
  status) do_status ;;
  run) exec "$BIN_PATH" -addr :18080 -db "${APP_DIR}/lis-iqc.db" ;;
  *)
    echo "===================================================="
    echo "  检验科室内质控系统 (LIS-IQC) - Linux 服务器管理"
    echo "===================================================="
    echo "用法: sudo $0 {install|uninstall|restart|status|run}"
    echo "  install   - 安装并启动 systemd 开机自启服务"
    echo "  uninstall - 停止并卸载服务"
    echo "  restart   - 重启服务"
    echo "  status    - 查看服务状态与局域网访问地址"
    echo "  run       - 前台直接运行"
    ;;
esac