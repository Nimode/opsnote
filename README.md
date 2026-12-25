# OpsNote

English ｜ [简体中文](README_zh.md)

OpsNote is a self-hosted SSL certificate automation and operational asset management tool (customized fork based on [Certimate](https://github.com/certimate-go/certimate) under the MIT License).

## Core Capabilities

- **Visual Certificate Workflows**: Automate ACME certificate issuance (`DNS-01` / `HTTP-01`), renewal, monitoring, deployment (PEM / PFX / JKS), and notifications.
- **Asset & Expiry Management**: Manage domains and servers, automatically sync domain registration/expiry metadata via IANA RDAP / WHOIS, match managed SSL certificates, and send daily expiry reminders.
- **Dynamic Workflow References**: Workflow nodes reference managed domains, servers, certificates, and SSH credentials dynamically at runtime, with deletion reference guards.
- **Security Hardening**: Envelope encryption (`AES-256-GCM`) with an isolated master key outside the business data directory, `.setup-token` one-time initialization, captcha + rate-limiting, email MFA / TOTP authenticator, IP allowlist, audit logs, and encrypted `.opsk` master-key recovery packages.
- **Storage & Backup Management**: Restart-time data directory migration, disk inspection, and startup catch-up backups.
- **Desktop Wrapper (Tauri v2)**: Optional desktop container under `desktop/` hosting the Go binary as a local tray sidecar (or connecting to an existing service), packaged via GitHub Actions.

## Quick Start

### Server / CLI Mode

```bash
# Build frontend
npm --prefix ui ci && npm --prefix ui run build

# Run backend
go run . serve --http=127.0.0.1:8090
```

On first launch with an empty database, locate the one-time `*.setup-token` file next to the master key and create the initial administrator account on the login page within 15 minutes. See [Initialization & Recovery](docs/admin-recovery.md).

### Desktop Packaging (GitHub Actions)

1. Go to **Actions → Desktop Build & Release** in your GitHub repository.
2. Click **Run workflow** (or push a `desktop-v*` tag).
3. Download the Windows (`.exe` / `.msi`) or Linux (`.deb` / `.AppImage`) artifacts from the workflow run.

## Development & Checks

- **Backend tests**: `go test -mod=readonly -p 2 ./...`
- **Frontend tests & checks**:
  ```bash
  npm --prefix ui test
  npm --prefix ui run lint
  npx --prefix ui tsc --noEmit -p tsconfig.app.json
  ```

## Project Documentation

- [Operations & Asset Reminders](docs/operations.md)
- [Dashboard Overview](docs/dashboard-overview.md)
- [Workflow & Asset Binding](docs/workflow-assets.md)
- [Admin Setup & Master Key Recovery](docs/admin-recovery.md)
- [Security Hardening](docs/security-hardening.md)
- [Storage Management](docs/storage-management.md)
- [Deployment Guide](docs/deployment.md)

## License

Licensed under the [MIT License](LICENSE).
