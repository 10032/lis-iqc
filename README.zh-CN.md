<div align="center">

<img src="docs/images/social-preview.png" alt="LIS-IQC Banner" width="880" />

# 🩺 LIS-IQC

**临床检验科室内质控（IQC）系统 · 支持 Windows 与 Linux 集中部署**

[![Release](https://img.shields.io/github/v/release/10032/lis-iqc?style=flat-square&color=111827)](https://github.com/10032/lis-iqc/releases)
[![Downloads](https://img.shields.io/github/downloads/10032/lis-iqc/total?style=flat-square&color=2563EB)](https://github.com/10032/lis-iqc/releases)
[![Build](https://img.shields.io/github/actions/workflow/status/10032/lis-iqc/release.yml?style=flat-square&label=CI%20Build)](https://github.com/10032/lis-iqc/actions)
[![Stars](https://img.shields.io/github/stars/10032/lis-iqc?style=flat-square&color=F59E0B)](https://github.com/10032/lis-iqc/stargazers)
[![Forks](https://img.shields.io/github/forks/10032/lis-iqc?style=flat-square&color=6366F1)](https://github.com/10032/lis-iqc/network/members)
[![Last Commit](https://img.shields.io/github/last-commit/10032/lis-iqc?style=flat-square&color=64748B)](https://github.com/10032/lis-iqc/commits/main)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Frontend](https://img.shields.io/badge/React-19%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react&logoColor=111827)](https://react.dev/)
[![Storage](https://img.shields.io/badge/SQLite-WAL%20单库单文件-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://sqlite.org/)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20(amd64%2Farm64)-475569?style=flat-square)](https://github.com/10032/lis-iqc/releases)
[![License](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

[English](README.md) · **简体中文**

*单文件零依赖部署 · Westgard 多规则实时判读 · ISO 15189 闭环与电子签名打印 · REST API & MCP*

</div>

---

## 📖 项目简介

**LIS-IQC** 是一款专为医院临床检验科打造的**轻量化、单文件零依赖室内质控（IQC）系统**，面向医院内网 **Windows Server** 集中部署，全科工作站通过浏览器即可协同使用。

系统将 **Go 后端服务**、**React + ECharts 前端界面** 与 **SQLite WAL 单文件数据库引擎** 完整编译进单一可执行文件 `lis-iqc.exe`：无需额外安装数据库、Node.js 或运行环境，通过附带的 `服务器管理.bat` 即可一键注册 Windows 开机自启服务、放行防火墙端口并开启每日凌晨自动备份。

---

## 📸 实机界面预览

<table>
  <tr>
    <td width="50%" align="center">
      <b>Levey-Jennings 双水平质控图</b><br/><br/>
      <img src="docs/images/charts-lj.png" alt="Levey-Jennings 质控图" />
    </td>
    <td width="50%" align="center">
      <b>月度评价报告与西格玛方法决策图</b><br/><br/>
      <img src="docs/images/monthly-report.png" alt="月度评价报告" />
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <b>科室工作站选人 + PIN 登录（支持中英切换）</b><br/><br/>
      <img src="docs/images/login.png" alt="工作站登录页" width="680" />
    </td>
  </tr>
</table>

---

## ✨ 核心功能全景

| 模块领域 | 核心能力 |
| :--- | :--- |
| **🧪 4 类临床质控数据** | • **定量检测**：多水平靶值 Mean / SD 与允许总误差 TEa%<br>• **定性 / 半定量（`qualitative`）**：支持阴性、阳性、弱阳性及滴度（`1:2`、`1:4` 等）<br>• **S/CO 比值（`sco_cutoff`）**：支持 Cutoff 阈值与灰区判定<br>• **PCR Ct 值（`pcr_ct`）**：原生支持 `Undetected` 未检出结果判读与统计 |
| **📈 实时判读与专业图表** | • **Westgard 多规则引擎**：按项目灵活配置 `1-2s`、`1-3s`、`2-2s`、`R-4s`、`4-1s`、`10-x`<br>• **专业图表**：交互式 Levey-Jennings 质控图、Youden 双水平散点图、西格玛性能图<br>• **高级工具**：Parvin 风险 QC 最优检出曲线、新旧批号平行比对、临床质控数据模拟器 |
| **🛡️ ISO 15189 合规闭环** | • **失控 CAPA 闭环**：失控原因、纠正措施、复测关联与单据图片/PDF 附件留痕（≤ 5 MB 随库备份）<br>• **测量不确定度**：自动评定扩展测量不确定度（$U = 2\cdot u_c$）<br>• **月报与迎检**：可排序 A4 打印布局、PDF/Excel 导出、迎检归档包（`.zip`）与月报锁定定稿 |
| **✍️ 工作站门禁与电子签名** | • **选人 + PIN 登录**：12 小时班次 `HttpOnly` 会话，内置防全员误删死锁机制<br>• **人员生命周期**：支持「在职 / 停用」切换，离职人员历史月报补打仍保留其手签<br>• **A4 手写签名代入**：上传签名自动 Canvas 去白底透明化，打印月报自动代入操作员与审核组长签字栏 |
| **🔌 开放 API 与 AI 接入** | • **REST API**：提供 `/api/v1/*` 及带 OpenAPI 3.1 交互文档的 `/api/v2/*`<br>• **MCP 协议**：内置原生 `/mcp` 接口与分权 API Key（`read` / `write` / `admin`） |
| **🚀 服务器运维与双语界面** | • **一键部署**：`服务器管理.bat` 支持安装、卸载、重启与查看局域网访问地址<br>• **稳健运行**：每日 02:00 `VACUUM INTO` 自动热备份、10 MB 日志轮转、可选 HTTPS<br>• **中英双语**：支持在登录页及「系统设置」内一键切换 **简体中文 / English** |

---

## 🏗️ 系统架构

```mermaid
flowchart LR
    W["🖥️ 检验科工作站<br/>(浏览器 · 中英双语)"] -->|HTTP / HTTPS :18080| S
    A["🤖 检验仪器 / LIS / AI<br/>(REST v2 · MCP)"] -->|Bearer API Key| S

    subgraph S["lis-iqc.exe（单可执行文件）"]
        direction TB
        UI["内嵌 React + ECharts + Tailwind"]
        ENG["Westgard · 风险 QC · MU · 月报引擎"]
        SVC["Windows 服务 · 每日 02:00 自动备份"]
    end

    S -->|WAL 模式| DB[("🗄️ lis-iqc.db<br/>（质控记录 + 附件 + 电子签名）")]
```

---

## 🚀 快速上线（Windows & Linux）

### Windows Server
1. **下载发布包**：前往 [Releases](https://github.com/10032/lis-iqc/releases/latest) 下载 `LIS-IQC-Windows-Server.zip`（约 9.4 MB），解压至服务器固定目录（如 `D:\LIS-IQC\`）。
2. **一键注册服务**：右键以管理员身份运行 `服务器管理.bat`，输入 `1` 自动完成服务安装、开机自启配置与防火墙 `18080` 端口放行。
3. **全科访问**：在同内网工作站浏览器打开 `http://服务器IP:18080` 即可使用。

### Linux 服务器（`amd64` / `arm64`，含国产化平台）
```bash
mkdir -p /opt/lis-iqc
tar -xzf LIS-IQC-Linux-amd64.tar.gz -C /opt/lis-iqc
cd /opt/lis-iqc && chmod +x lis-iqc server-linux.sh
sudo ./server-linux.sh install
```
更多 `systemd` 服务管理与 HTTPS 配置详见 [DEPLOY_LINUX_SERVER.md](DEPLOY_LINUX_SERVER.md)。

<details>
<summary>⚙️ 命令行启动参数与服务管理指令</summary>

| 参数 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `-addr` | `:18080` | 监听地址与端口（`ip:port`） |
| `-db` | `lis-iqc.db` | SQLite 数据库文件路径 |
| `-tls-cert` / `-tls-key` | *（空）* | 同时传入证书与私钥路径时自动启用 HTTPS |
| `-service` | *（空）* | Windows 服务控制：`install`、`reinstall`、`uninstall`、`start`、`stop`、`status` |
| `-version` | `false` | 打印当前程序版本并退出 |

</details>

<details>
<summary>🔐 默认口令与上线安全检查清单</summary>

| 配置项 | 初始默认值 | 修改位置 |
| :--- | :--- | :--- |
| **系统设置管理密码** | `123456` | `系统设置` → `5. 高级参数设置` |
| **高级参数二级密码** | `admin888` | `系统设置` → `5. 高级参数设置` |
| **工作站人员个人 PIN** | *（初始为空，可直接登录）* | `系统设置` → `3. 人员管理` |

> **上线建议**：部署后请第一时间修改上述两个管理密码，为检验员与审核组长补充个人 PIN 码，并上传手写电子签名图片以便 A4 月报自动代入。

</details>

---

## 🔌 开放接口与 AI（MCP）对接

- **交互式 API 文档**：服务启动后访问 `http://服务器IP:18080/api/v2/docs`（或 `/api/v2/openapi.json`）。
- **MCP 接入端点**：`http://服务器IP:18080/mcp`，可在「系统设置 → 5. 高级参数设置」生成分权 API Key：
  - `read`：查询仪器、质控记录、异常发现与月度统计。
  - `write`：上报质控数据、批量导入及填写 CAPA 处理记录。
  - `admin`：应用靶值推荐与锁定月报快照。

---

## 📂 仓库目录结构

```text
.
├── cmd/lis-iqc/           # 服务入口、日志轮转与 Windows 原生服务封装
├── internal/
│   ├── analyzer/          # 质控统计指标与 Westgard 分析器
│   ├── api/               # HTTP 路由、鉴权中间件、v1/v2 接口与 OpenAPI
│   ├── db/                # SQLite WAL 存储、goose 自动迁移 (001..011) 与每日备份
│   ├── importer/          # Excel/CSV 基础配置与质控数据导入
│   ├── mcpserver/         # 原生 MCP 协议服务端
│   ├── model/             # 领域数据模型
│   ├── qcengine/          # 质控判读与批号重算引擎
│   ├── report/            # 月报统计、测量不确定度 (U = 2*uc)、月历矩阵与归档包
│   ├── simulator/         # 临床质控数据模拟器
│   └── westgard/          # Westgard 多规则引擎
├── web/                   # React 19 + TypeScript + Vite + Tailwind + ECharts 前端
├── embed.go               # 将 web/dist 静态资源内嵌至 Go 二进制
├── 服务器管理.bat           # Windows Server 一键运维脚本
├── server-linux.sh        # Linux systemd 一键运维脚本
├── DEPLOY_WINDOWS_SERVER.md
└── DEPLOY_LINUX_SERVER.md
```

---

## 🛠️ 从源码构建

环境要求：**Go 1.27+**、**Node.js 22+**（`npm` 或 `pnpm`）。

```powershell
# 1. 构建内嵌前端静态资源
cd web
npm ci
npm test
npm run build
cd ..

# 2. 静态检查、竞态测试并编译瘦身版可执行文件
go vet ./...
go test -race ./...
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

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
