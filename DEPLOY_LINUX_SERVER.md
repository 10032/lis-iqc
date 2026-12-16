# LIS-IQC Linux 服务器部署指南

支持常见 Linux 发行版（Ubuntu / Debian / CentOS / Rocky / 统信 UOS / 麒麟等 `amd64` 与 `arm64` 架构），单文件零依赖运行。

## 1. 一键安装为 systemd 开机自启服务（推荐）

```bash
# 1. 解压发布包（以 amd64 为例）
mkdir -p /opt/lis-iqc
tar -xzf LIS-IQC-Linux-amd64.tar.gz -C /opt/lis-iqc
cd /opt/lis-iqc
chmod +x lis-iqc server-linux.sh

# 2. 一键注册并启动 systemd 服务
sudo ./server-linux.sh install
```

服务注册后：
- 工作目录与数据库：`/opt/lis-iqc/lis-iqc.db`（每日 `02:00` 自动备份至 `./backups/`）
- 日志：通过 `journalctl -u lis-iqc -f` 或程序目录 `./logs/` 查看
- 端口：默认监听 `:18080`

## 2. 常用运维命令

```bash
sudo ./server-linux.sh status     # 查看服务状态与局域网访问地址
sudo ./server-linux.sh restart    # 替换新版二进制后重启服务
sudo ./server-linux.sh uninstall  # 停止并卸载 systemd 服务
./lis-iqc -addr :18080            # 前台直接运行（测试或容器环境）
```

## 3. 启用 HTTPS（可选）

编辑 `/etc/systemd/system/lis-iqc.service`，在 `ExecStart=` 后追加 `-tls-cert /path/to/cert.pem -tls-key /path/to/key.pem`，然后执行：

```bash
sudo systemctl daemon-reload
sudo systemctl restart lis-iqc
```
