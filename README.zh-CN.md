# LIS-IQC 临床检验科室内质控系统

[English](README.md) | 简体中文

面向医院检验科 **Windows Server 集中部署** 的单机单库室内质控（IQC）系统，内置 Web 端与 REST/MCP 接口，开箱即用。

## 核心特性

- **多数据类型支持**：定量检测、定性/半定量（`qualitative`）、S/CO 比值含 Cutoff（`sco_cutoff`）、PCR Ct 值含 `Undetected`（`pcr_ct`）。
- **实时质控判读与图表**：Westgard 多规则自动判读、Levey-Jennings 质控图、Youden 双水平图、风险 QC 与批号平行比对。
- **失控闭环与 ISO 15189 合规**：失控原因/纠正措施/附件留痕（≤5MB）、扩展测量不确定度（$U = 2\cdot u_c$）自动评定、月报快照锁定、操作员/审核组长电子签名自动代入 A4 打印。
- **工作站人员门禁**：选人 + 个人 PIN 登录（12 小时班次会话）、停用离职保留历史签名、防全员误删死锁兜底。
- **单机零依赖运维**：Go + 内嵌 React 前端 + SQLite WAL 单库，支持 Windows 原生服务一键安装、每日 02:00 自动备份、10MB 日志轮转与可选 HTTPS。
- **中英文双语界面**：支持在「系统设置」及登录页一键切换 **简体中文 / English**。

## 快速部署（推荐：下载 Release 压缩包）

1. 前往 [Releases](../../releases) 下载 `LIS-IQC-Windows-Server.zip` 并解压到服务器目录（如 `D:\LIS-IQC\`）。
2. 右键以管理员身份运行 `服务器管理.bat`，选择 `1` 一键安装并启动 Windows 服务（自动放行 `18080` 端口）。
3. 浏览器访问 `http://服务器IP:18080`。
   - **默认系统设置密码**：`123456`
   - **默认高级参数密码**：`admin888`（上线前请务必在系统设置中修改，并为科室人员设置个人 PIN）。

详细说明见 [DEPLOY_WINDOWS_SERVER.md](DEPLOY_WINDOWS_SERVER.md)。

## 从源码构建

环境要求：Go `1.27+`、Node.js `22+`（`npm` 或 `pnpm`）。

```powershell
# 1. 构建前端静态资源（将嵌入 Go 二进制）
cd web
npm ci
npm run build
cd ..

# 2. 编译瘦身版 Windows 可执行文件
go build -trimpath -ldflags="-s -w" -o lis-iqc.exe ./cmd/lis-iqc
```

## 开源协议

[MIT](LICENSE)
