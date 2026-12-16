<div align="center">

# 🩺 LIS-IQC

**Clinical Laboratory Internal Quality Control System for Windows Server**

[![Release](https://img.shields.io/github/v/release/10032/lis-iqc?style=flat-square&color=111827)](https://github.com/10032/lis-iqc/releases)
[![Downloads](https://img.shields.io/github/downloads/10032/lis-iqc/total?style=flat-square&color=2563EB)](https://github.com/10032/lis-iqc/releases)
[![Build](https://img.shields.io/github/actions/workflow/status/10032/lis-iqc/release.yml?style=flat-square&label=CI%20Build)](https://github.com/10032/lis-iqc/actions)
[![Stars](https://img.shields.io/github/stars/10032/lis-iqc?style=flat-square&color=F59E0B)](https://github.com/10032/lis-iqc/stargazers)
[![Forks](https://img.shields.io/github/forks/10032/lis-iqc?style=flat-square&color=6366F1)](https://github.com/10032/lis-iqc/network/members)
[![Last Commit](https://img.shields.io/github/last-commit/10032/lis-iqc?style=flat-square&color=64748B)](https://github.com/10032/lis-iqc/commits/main)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Frontend](https://img.shields.io/badge/React-19%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react&logoColor=111827)](https://react.dev/)
[![Storage](https://img.shields.io/badge/SQLite-WAL%20Single%20File-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://sqlite.org/)
[![License](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

**English** · [简体中文](README.zh-CN.md)

*Zero-dependency single executable · Westgard Multi-Rule Engine · ISO 15189 Audit & E-Signature Ready*

</div>

---

## ✨ Highlights

| Module | Capabilities |
| :--- | :--- |
| **🧪 Multi-Type QC** | Quantitative, Qualitative / Semi-quantitative (`qualitative`), S/CO ratio with Cutoff (`sco_cutoff`), and PCR Ct with `Undetected` (`pcr_ct`) |
| **📈 Analytics & Charts** | Real-time Westgard multi-rule evaluation, Levey-Jennings charts, Youden two-level plots, Risk-based QC design, and lot-to-lot parallel comparison |
| **🛡️ ISO 15189 CAPA** | Out-of-control root cause & corrective action workflow, file attachments (≤ 5 MB in DB), expanded MU ($U = 2\cdot u_c$), monthly report lock & ZIP audit package |
| **✍️ Workstation & Sign-off** | Operator + personal PIN login (12h shift session), staff deactivation preserving historical printouts, auto background-removed e-signature stamping on A4 reports |
| **🔌 Open API & MCP** | Versioned REST API (`/api/v1`, `/api/v2` with OpenAPI 3.1 docs) and native `/mcp` endpoint with scoped API Keys |
| **🚀 Server Operations** | Single `lis-iqc.exe` binary, native Windows Service installer (`服务器管理.bat`), daily 02:00 backups, 10 MB rotating logs, optional TLS, and **中文 / EN** UI |

---

## 🏗️ Architecture

```mermaid
flowchart LR
    W["🖥️ Lab Workstations<br/>(Browser · Bilingual UI)"] -->|HTTP / HTTPS :18080| S
    A["🤖 LIS / AI Clients<br/>(REST v2 · MCP)"] -->|Bearer API Key| S

    subgraph S["lis-iqc.exe (Single Binary)"]
        direction TB
        UI["Embedded React + ECharts"]
        ENG["Westgard · Risk QC · MU · Report Engine"]
        SVC["Windows Service · Daily 02:00 Backup"]
    end

    S -->|WAL Mode| DB[("🗄️ lis-iqc.db<br/>(Data + Attachments + Signatures)")]
```

---

## 🚀 Quick Start (Windows Server)

> Deploy in **3 steps** — no Go, Node.js, or database server installation required.

1. **Download** [`LIS-IQC-Windows-Server.zip`](https://github.com/10032/lis-iqc/releases/latest) from Releases and extract to a fixed folder (e.g., `D:\LIS-IQC\`).
2. **Install Service**: Right-click `服务器管理.bat` → **Run as administrator**, enter `1` to register the Windows Service, open firewall port `18080`, and start immediately.
3. **Open Browser**: Visit `http://<server-ip>:18080` from any workstation in the hospital intranet.

<details>
<summary>🔐 Default Credentials & First-Time Setup Checklist</summary>

| Item | Default Value | Where to Change |
| :--- | :--- | :--- |
| **System Settings Password** | `123456` | `System Settings` → `5. Advanced Settings` |
| **Advanced Settings Password** | `admin888` | `System Settings` → `5. Advanced Settings` |
| **Workstation Operator PIN** | *(Empty on first boot)* | `System Settings` → `3. Operators` |

> **Production Recommendation**: Change both admin passwords immediately after deployment, add your laboratory technicians and reviewers with personal PINs, and upload handwritten e-signatures for A4 monthly reports.

</details>

---

## 🛠️ Build from Source

Prerequisites: **Go 1.27+**, **Node.js 22+** (`npm` or `pnpm`).

```powershell
# 1. Build embedded frontend assets
cd web
npm ci
npm run build
cd ..

# 2. Run checks and compile stripped Windows binary
go vet ./...
go test ./...
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

See [DEPLOY_WINDOWS_SERVER.md](DEPLOY_WINDOWS_SERVER.md) for CLI flags (`-addr`, `-db`, `-tls-cert`, `-tls-key`, `-service`) and backup restoration.

---

## 📊 Star History & Contributors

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

## 📄 License

Released under the [MIT License](LICENSE).
