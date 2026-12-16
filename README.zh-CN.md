<div align="center">

# 🩺 LIS-IQC

**临床检验科室内质控系统（Windows Server 集中部署版）**

[![Release](https://img.shields.io/github/v/release/10032/lis-iqc?style=flat-square&color=111827)](https://github.com/10032/lis-iqc/releases)
[![Downloads](https://img.shields.io/github/downloads/10032/lis-iqc/total?style=flat-square&color=2563EB)](https://github.com/10032/lis-iqc/releases)
[![Build](https://img.shields.io/github/actions/workflow/status/10032/lis-iqc/release.yml?style=flat-square&label=CI%20Build)](https://github.com/10032/lis-iqc/actions)
[![Stars](https://img.shields.io/github/stars/10032/lis-iqc?style=flat-square&color=F59E0B)](https://github.com/10032/lis-iqc/stargazers)
[![Forks](https://img.shields.io/github/forks/10032/lis-iqc?style=flat-square&color=6366F1)](https://github.com/10032/lis-iqc/network/members)
[![Last Commit](https://img.shields.io/github/last-commit/10032/lis-iqc?style=flat-square&color=64748B)](https://github.com/10032/lis-iqc/commits/main)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Frontend](https://img.shields.io/badge/React-19%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react&logoColor=111827)](https://react.dev/)
[![Storage](https://img.shields.io/badge/SQLite-WAL%20单库单文件-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://sqlite.org/)
[![License](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

[English](README.md) · **简体中文**

*单文件零依赖部署 · Westgard 多规则实时判读 · ISO 15189 闭环与电子签名打印*

</div>

---

## ✨ 核心特性

| 功能模块 | 核心能力 |
| :--- | :--- |
| **🧪 多质控数据类型** | 定量检测、定性/半定量（`qualitative`）、S/CO 比值含 Cutoff（`sco_cutoff`）、PCR Ct 值含 `Undetected`（`pcr_ct`） |
| **📈 智能判读与图表** | Westgard 多规则实时判读、Levey-Jennings 质控图、Youden 双水平图、风险 QC 设计、同批号/换批平行比对 |
| **🛡️ ISO 15189 合规** | 失控原因与纠正措施闭环、单据附件留痕（≤ 5 MB 随库备份）、扩展测量不确定度（$U = 2\cdot u_c$）、月报锁定与迎检归档包 |
| **✍️ 人员门禁与手签** | 选人 + 个人 PIN 登录（12 小时班次会话）、离职停用保留历史签名、上传签名自动去白底并在 A4 月报自动代入 |
| **🔌 开放 API 与 MCP** | 版本化 REST 接口（`/api/v1`、`/api/v2` 含 OpenAPI 3.1 文档）及原生 `/mcp` 接口，支持分权 API Key 管理 |
| **🚀 极简服务器运维** | 单文件 `lis-iqc.exe`、Windows 原生服务一键安装（`服务器管理.bat`）、每日 02:00 自动备份、10 MB 轮转日志与 **中文 / English** 双语界面 |

---

## 🏗️ 系统架构

```mermaid
flowchart LR
    W["🖥️ 检验科工作站<br/>(浏览器 · 中英双语)"] -->|HTTP / HTTPS :18080| S
    A["🤖 仪器 / LIS / AI<br/>(REST v2 · MCP)"] -->|Bearer API Key| S

    subgraph S["lis-iqc.exe（单可执行文件）"]
        direction TB
        UI["内嵌 React + ECharts 前端"]
        ENG["Westgard · 风险 QC · MU · 月报引擎"]
        SVC["Windows 服务 · 每日 02:00 自动备份"]
    end

    S -->|WAL 模式| DB[("🗄️ lis-iqc.db<br/>（质控数据 + 附件 + 电子签名）")]
```

---

## 🚀 快速上线（Windows Server）

> **3 步完成部署** —— 无需安装 Go、Node.js 或独立数据库软件。

1. **下载发布包**：前往 [Releases](https://github.com/10032/lis-iqc/releases/latest) 下载 `LIS-IQC-Windows-Server.zip`，解压至服务器固定目录（如 `D:\LIS-IQC\`）。
2. **一键注册服务**：右键以管理员身份运行 `服务器管理.bat`，输入 `1` 自动完成服务注册、防火墙 `18080` 端口放行与启动。
3. **工作站访问**：同内网科室电脑浏览器访问 `http://服务器IP:18080`。

<details>
<summary>🔐 默认口令与上线安全检查清单</summary>

| 配置项 | 初始默认值 | 修改位置 |
| :--- | :--- | :--- |
| **系统设置密码** | `123456` | `系统设置` → `5. 高级参数设置` |
| **高级参数密码** | `admin888` | `系统设置` → `5. 高级参数设置` |
| **工作站人员 PIN** | *（初始为空，可直接登录）* | `系统设置` → `3. 人员管理` |

> **上线建议**：部署后请第一时间修改上述两个管理密码，为检验员与审核组长配置个人 PIN 码并上传手写电子签名。

</details>

---

## 🛠️ 从源码构建

环境要求：**Go 1.27+**、**Node.js 22+**（`npm` 或 `pnpm`）。

```powershell
# 1. 构建内嵌前端静态资源
cd web
npm ci
npm run build
cd ..

# 2. 静态检查、测试并编译瘦身版可执行文件
go vet ./...
go test ./...
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

更多命令行参数（`-addr`、`-db`、`-tls-cert`、`-tls-key`、`-service`）与备份恢复说明详见 [DEPLOY_WINDOWS_SERVER.md](DEPLOY_WINDOWS_SERVER.md)。

---

## 📊 Star 趋势与贡献者榜

<a href="https://www.star-history.com/#10032/lis-iqc&Date">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=10032/lis-iqc&type=Date&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=10032/lis-iqc&type=Date" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=10032/lis-iqc&type=Date" />
 </picture>
</a>

<br />

<a href="https://github.com/10032/lis-iqc/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=10032/lis-iqc" alt="Contributors" />
</a>

---

## 📄 开源协议

基于 [MIT License](LICENSE) 开源。
