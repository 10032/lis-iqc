<div align="center">

<img src="docs/images/social-preview.png" alt="LIS-IQC Banner" width="880" />

# 🩺 LIS-IQC

**Clinical Laboratory Internal Quality Control (IQC) System · Windows & Linux**

[![Release](https://img.shields.io/github/v/release/10032/lis-iqc?style=flat-square&color=111827)](https://github.com/10032/lis-iqc/releases)
[![Downloads](https://img.shields.io/github/downloads/10032/lis-iqc/total?style=flat-square&color=2563EB)](https://github.com/10032/lis-iqc/releases)
[![Build](https://img.shields.io/github/actions/workflow/status/10032/lis-iqc/release.yml?style=flat-square&label=CI%20Build)](https://github.com/10032/lis-iqc/actions)
[![Stars](https://img.shields.io/github/stars/10032/lis-iqc?style=flat-square&color=F59E0B)](https://github.com/10032/lis-iqc/stargazers)
[![Forks](https://img.shields.io/github/forks/10032/lis-iqc?style=flat-square&color=6366F1)](https://github.com/10032/lis-iqc/network/members)
[![Last Commit](https://img.shields.io/github/last-commit/10032/lis-iqc?style=flat-square&color=64748B)](https://github.com/10032/lis-iqc/commits/main)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Frontend](https://img.shields.io/badge/React-19%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react&logoColor=111827)](https://react.dev/)
[![Storage](https://img.shields.io/badge/SQLite-WAL%20Single%20File-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://sqlite.org/)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20(amd64%2Farm64)-475569?style=flat-square)](https://github.com/10032/lis-iqc/releases)
[![License](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

**English** · [简体中文](README.zh-CN.md)

*Single-binary deployment · Westgard Multi-Rule Engine · ISO 15189 CAPA & E-Signature · REST API & MCP*

</div>

---

## 📖 Overview

**LIS-IQC** is a lightweight, self-contained **Internal Quality Control (IQC)** platform designed for hospital clinical laboratories running on **Windows Server** (and cross-platform development environments).

Instead of relying on heavy middleware, external database clusters, or manual spreadsheets, LIS-IQC compiles the **Go backend**, **React + ECharts frontend**, and **SQLite WAL storage engine** into a single executable (`lis-iqc.exe`). Double-clicking one script installs it as a Windows Service, opens the firewall, schedules daily off-peak backups, and serves every workstation browser in the department.

---

## 📸 Screenshots

<table>
  <tr>
    <td width="50%" align="center">
      <b>Levey-Jennings Multi-Level Charts</b><br/><br/>
      <img src="docs/images/charts-lj.png" alt="Levey-Jennings Charts" />
    </td>
    <td width="50%" align="center">
      <b>Monthly A4 Report &amp; Sigma OPSpecs</b><br/><br/>
      <img src="docs/images/monthly-report.png" alt="Monthly Report" />
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <b>Workstation Operator + PIN Sign-In (Bilingual UI)</b><br/><br/>
      <img src="docs/images/login.png" alt="Workstation Login" width="680" />
    </td>
  </tr>
</table>

---

## ✨ Core Capabilities

| Domain | Implemented Features |
| :--- | :--- |
| **🧪 4 QC Data Types** | • **Quantitative**: Continuous numeric values with multi-level Mean/SD & TEa%<br>• **Qualitative / Semi-quantitative (`qualitative`)**: Positive / Negative / Weakly Positive / Titers (`1:2`, `1:4`, …)<br>• **S/CO Ratio (`sco_cutoff`)**: Reactivity with Cutoff threshold & gray-zone evaluation<br>• **PCR Ct (`pcr_ct`)**: Amplification Ct values with native `Undetected` handling |
| **📈 Rules & Visualizations** | • **Westgard Multi-Rule Engine**: `1-2s`, `1-3s`, `2-2s`, `R-4s`, `4-1s`, `10-x` configurable per analyte<br>• **Charts**: Interactive Levey-Jennings plots, Youden two-level scatter plots, Sigma-metric charts<br>• **Advanced QC**: Parvin Risk-based QC optimal run-size curves, lot-to-lot parallel comparison, and clinical QC simulator |
| **🛡️ ISO 15189 Compliance** | • **OOC CAPA Loop**: Root cause, corrective action, retest linkage, and file attachments (PNG/JPG/WebP/PDF ≤ 5 MB stored in DB)<br>• **Measurement Uncertainty**: Automatic expanded uncertainty ($U = 2\cdot u_c$) assessment<br>• **Monthly Reports**: Configurable A4 layout order, PDF/Excel export, ZIP inspection package, and snapshot locking |
| **✍️ Workstation Auth & E-Signatures** | • **Shift Login**: Operator selection + personal PIN (12-hour `HttpOnly` session) with last-operator anti-lockout guard<br>• **Staff Lifecycle**: Deactivate departed staff without losing historical report signatures<br>• **A4 Signature Stamping**: Client-side `<canvas>` white-background removal & auto-stamping on monthly printouts |
| **🔌 Developer & AI Integration** | • **REST API**: Legacy `/api/v1/*` and schema-documented `/api/v2/*` (OpenAPI 3.1 + Swagger/Scalar docs)<br>• **MCP Server**: Built-in `/mcp` endpoint with scoped API Keys (`read`, `write`, `admin`) |
| **🚀 Operations & Bilingual UI** | • **Windows Service**: One-click install/uninstall/restart via `服务器管理.bat`<br>• **Reliability**: Daily 02:00 `VACUUM INTO` backups, 10 MB rotating logs, optional TLS (`-tls-cert`/`-tls-key`)<br>• **Bilingual UI**: Switch between **简体中文** and **English** at login or in **System Settings** |

---

## 🏗️ System Architecture

```mermaid
flowchart LR
    W["🖥️ Lab Workstations<br/>(Browser · Bilingual UI)"] -->|HTTP / HTTPS :18080| S
    A["🤖 Analyzers / LIS / AI<br/>(REST v2 · MCP)"] -->|Bearer API Key| S

    subgraph S["lis-iqc.exe (Single Executable)"]
        direction TB
        UI["Embedded React + ECharts + Tailwind"]
        ENG["Westgard · Risk QC · MU · Report Engine"]
        SVC["Windows Service · Daily 02:00 Backup"]
    end

    S -->|WAL Mode| DB[("🗄️ lis-iqc.db<br/>(Records + Attachments + Signatures)")]
```

---

## 🚀 Quick Start (Windows & Linux)

### Windows Server
1. **Download** [`LIS-IQC-Windows-Server.zip`](https://github.com/10032/lis-iqc/releases/latest) (~9.4 MB) and extract to a permanent folder (e.g., `D:\LIS-IQC\`).
2. **Install Service**: Right-click `服务器管理.bat` → **Run as administrator**, enter `1` to register the Windows Service, allow TCP `18080` through Windows Firewall, and start immediately.
3. **Access**: Open `http://<server-ip>:18080` from any department workstation.

### Linux Server (`amd64` / `arm64`)
```bash
mkdir -p /opt/lis-iqc
tar -xzf LIS-IQC-Linux-amd64.tar.gz -C /opt/lis-iqc
cd /opt/lis-iqc && chmod +x lis-iqc server-linux.sh
sudo ./server-linux.sh install
```
See [DEPLOY_LINUX_SERVER.md](DEPLOY_LINUX_SERVER.md) for systemd management, firewall, and TLS details.

<details>
<summary>⚙️ CLI Flags & Service Commands</summary>

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-addr` | `:18080` | Listen address (`ip:port`) |
| `-db` | `lis-iqc.db` | SQLite database file path |
| `-tls-cert` / `-tls-key` | *(empty)* | Enable HTTPS when both PEM paths are provided |
| `-service` | *(empty)* | Windows Service action: `install`, `reinstall`, `uninstall`, `start`, `stop`, `status` |
| `-version` | `false` | Print binary version and exit |

</details>

<details>
<summary>🔐 Default Credentials & First-Boot Checklist</summary>

| Credential | Default | Where to Update |
| :--- | :--- | :--- |
| **Settings Admin Password** | `123456` | `System Settings` → `5. Advanced Settings` |
| **Advanced Settings Password** | `admin888` | `System Settings` → `5. Advanced Settings` |
| **Operator Personal PIN** | *(Empty)* | `System Settings` → `3. Operators` |

> **Security Tip**: Change both admin passwords immediately after installation, create personal PINs for technicians and reviewers, and upload transparent or white-background handwritten signatures for A4 printouts.

</details>

---

## 🔌 API & MCP Integration

- **OpenAPI Docs**: Visit `http://<server-ip>:18080/api/v2/docs` (interactive API explorer) or `/api/v2/openapi.json`.
- **MCP Endpoint**: Connect AI assistants to `http://<server-ip>:18080/mcp` using an API Key generated in `System Settings` → `5. Advanced Settings`.
- **Scopes**:
  - `read`: Query instruments, QC records, charts, findings, and monthly reports.
  - `write`: Submit QC records, import batches, and record CAPA notes.
  - `admin`: Apply target values and lock monthly snapshots.

---

## 📂 Repository Structure

```text
.
├── cmd/lis-iqc/           # Entrypoint, rotating logger, Windows Service wrapper
├── internal/
│   ├── analyzer/          # Statistical & Westgard metrics analyzer
│   ├── api/               # HTTP router, auth middleware, v1/v2 handlers, OpenAPI
│   ├── db/                # SQLite WAL store, goose migrations (001..011), daily backup
│   ├── importer/          # Excel/CSV configuration & QC batch importers
│   ├── mcpserver/         # Native MCP protocol server
│   ├── model/             # Domain models
│   ├── qcengine/          # Rule evaluation & lot re-evaluation engine
│   ├── report/            # Monthly reports, MU (U = 2*uc), calendar matrix, ZIP export
│   ├── simulator/         # Clinical QC data simulator
│   └── westgard/          # Westgard multi-rule evaluator
├── web/                   # React 19 + TypeScript + Vite + Tailwind + ECharts UI
├── embed.go               # Embeds web/dist into the Go binary
├── 服务器管理.bat           # Windows Server one-click service manager
├── server-linux.sh        # Linux systemd one-click service manager
├── DEPLOY_WINDOWS_SERVER.md
└── DEPLOY_LINUX_SERVER.md
```

---

## 🛠️ Build from Source

Prerequisites: **Go 1.27+**, **Node.js 22+** (`npm` or `pnpm`).

```powershell
# 1. Build embedded frontend assets
cd web
npm ci
npm test
npm run build
cd ..

# 2. Run Go checks and compile stripped executable
go vet ./...
go test -race ./...
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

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
