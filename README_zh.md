# OpsNote（运维手记）

[English](README.md) ｜ 简体中文

OpsNote（运维手记）是一个自托管的 SSL 证书自动化与运维资产管理工具（基于 MIT 协议开源项目 [Certimate](https://github.com/certimate-go/certimate) 进行二次开发）。

## 主要功能

- **可视化证书工作流**：支持 ACME 证书申请（`DNS-01` / `HTTP-01`）、自动续签、证书监测、多目标部署（PEM / PFX / JKS）与多渠道通知。
- **服务器与域名台账**：统一管理服务器与域名资产，通过 IANA RDAP / WHOIS 自动同步域名注册与到期时间，实时匹配库内 SSL 证书状态，并支持每日定时到期汇总提醒。
- **资产与工作流动态联动**：工作流节点可关联域名、服务器、证书与 SSH 授权并在运行时读取最新记录；删除被工作流或 SSH 授权引用的资产时提供引用拦截保护。
- **安全加固与密钥隔离**：敏感字段采用 `AES-256-GCM` 信封加密，主密钥独立存储于业务数据目录之外；支持首启 `.setup-token` 一次性初始化、登录图形验证码与防爆破冷却、邮件 MFA 与手机验证器（TOTP）、IP 访问白名单与审计记录、以及 `.opsk` 加密主密钥恢复包。
- **存储迁移与备份补做**：支持配置目标数据目录重启原子迁移、本地磁盘占用统计，以及服务停机错过计划后的启动补做备份。
- **Tauri 桌面端托管（`desktop/`）**：支持以本地 Sidecar + 系统托盘方式运行，或切换连接至已有/远程服务实例，并通过 GitHub Actions 云端自动打包安装程序。

## 快速运行

### 服务端 / 源码模式

```bash
# 构建前端资源
npm --prefix ui ci && npm --prefix ui run build

# 启动服务
go run . serve --http=127.0.0.1:8090
```

首次启动全新数据库时，请在主密钥同级目录查看后缀为 `.setup-token` 的一次性凭证，15 分钟内在登录页完成管理员初始化。详细操作见[管理员与主密钥操作指南](docs/admin-recovery.md)。

### 桌面端云端打包（GitHub Actions）

1. 在 GitHub 仓库打开 **Actions → Desktop Build & Release**。
2. 点击 **Run workflow** 手动触发（或推送 `desktop-v*` 标签）。
3. 构建完成后在 Workflow Run 页面底部的 **Artifacts** 下载 Windows（`.exe` / `.msi`）或 Linux（`.deb` / `.AppImage`）安装包。

## 开发检查

- **后端测试**：`go test -mod=readonly -p 2 ./...`
- **前端检查**：
  ```bash
  npm --prefix ui test
  npm --prefix ui run lint
  npx --prefix ui tsc --noEmit -p tsconfig.app.json
  ```

## 项目文档

- [运维与资产提醒](docs/operations.md)
- [运维总览仪表盘](docs/dashboard-overview.md)
- [工作流与信息列表关联](docs/workflow-assets.md)
- [管理员与主密钥操作指南](docs/admin-recovery.md)
- [安全加固与恢复](docs/security-hardening.md)
- [存储位置管理](docs/storage-management.md)
- [部署指南](docs/deployment.md)

## 开源协议

本项目遵循 [MIT License](LICENSE)。
