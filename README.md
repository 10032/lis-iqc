# LIS-IQC — Clinical Laboratory Internal Quality Control System

English | [简体中文](README.zh-CN.md)

A self-contained, single-binary **Internal Quality Control (IQC)** system built for hospital clinical laboratories on **Windows Server**. Ships with an embedded React UI, SQLite WAL single-file storage, REST API (`/api/v1`, `/api/v2`), and MCP server.

## Key Features

- **Comprehensive Data Types**: Quantitative, Qualitative/Semi-quantitative (`qualitative`), S/CO ratio with Cutoff (`sco_cutoff`), and PCR Ct with `Undetected` support (`pcr_ct`).
- **Real-time QC Evaluation & Charts**: Westgard multi-rule engine, Levey-Jennings charts, Youden two-level plots, Risk-based QC design, and lot-to-lot parallel comparison.
- **Out-of-Control CAPA & ISO 15189 Compliance**: Root-cause/corrective-action tracking with file attachments (≤5 MB), automatic expanded measurement uncertainty ($U = 2\cdot u_c$), monthly report snapshots, and automatic operator/reviewer e-signature stamping on A4 printouts.
- **Workstation Operator Auth**: Operator selection + personal PIN login (12-hour shift session), employee deactivation preserving historical print signatures, and last-operator anti-lockout guard.
- **Zero-Dependency Deployment**: Single Go binary (`lis-iqc.exe`) with native Windows Service installer, daily 02:00 automatic backups, 10 MB rotating logs, and optional TLS.
- **Bilingual UI**: Switch seamlessly between **简体中文** and **English** in **System Settings**.

## Quick Start (Windows Server)

1. Download `LIS-IQC-Windows-Server.zip` from [Releases](../../releases) and extract it to a fixed directory (e.g. `D:\LIS-IQC\`).
2. Right-click `服务器管理.bat` → **Run as administrator**, then choose `1` to install and start the Windows service (automatically opens firewall port `18080`).
3. Open `http://<server-ip>:18080` in a workstation browser.
   - **Default Settings Password**: `123456`
   - **Default Advanced Settings Password**: `admin888` *(Change both before production use and configure personal PINs for laboratory staff.)*

See [DEPLOY_WINDOWS_SERVER.md](DEPLOY_WINDOWS_SERVER.md) for service management, TLS, and backup details.

## Build from Source

Prerequisites: Go `1.27+`, Node.js `22+` (`npm` or `pnpm`).

```powershell
# 1. Build embedded frontend assets
cd web
npm ci
npm run build
cd ..

# 2. Build stripped Windows executable
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

## License

[MIT](LICENSE)
