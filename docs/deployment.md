# OpsNote 项目部署方案

**管理员和主密钥更新**使用 `dist/` 中名称含 `20261224-security` 的程序。首次初始化、旧容器迁移及控制台操作见[初始化与恢复](admin-recovery.md)。[检查更新包校验值及测试结果](security-upgrade-2026-12-24.md)

**2026-12-23 依赖安全更新**保留 OpsNote 0.4.36 二开功能。Windows amd64 和 Linux amd64 更新包位于 `dist/`，文件名包含 `20261223`。两者使用 Go 1.26.12 构建。更新现有实例时，先核验压缩包，再按包内 `README.txt` 保留现有配置、数据与原主密钥。[更新包校验值和测试结果](security-review-2026-12-23.md#更新包)

**2026-11-19 发布版本**包含 Windows amd64 和 Linux amd64 程序，均使用 Go 1.26.11。更新已部署实例前，保存业务备份及独立主密钥，沿用原数据目录和启动参数。下方保留 2026-11-11 的部署清单。 [Linux 部署包说明](../deploy/linux/README.md) · [主密钥备份与恢复](security-hardening.md)

整理日期：2026-11-11。应用版本：0.4.36，本地扩展版。

## 1. 推荐方案

当前继续使用 Windows 二进制部署，沿用已经配置的数据目录和备份计划；需要在用户登录前启动、异常后自动恢复时，切换为 Windows 服务。

若后续迁移到 Linux 服务器，可选择 Docker Compose 或二进制加 systemd。发布来源使用当前修改后的源码或构建产物，保留服务器管理、域名管理、资产提醒及默认用户名等扩展。

CentOS 7.6 优先使用预编译的静态程序与 systemd；该系统的宿主构建环境不满足 Node.js 24 官方版本要求。对应的依赖检查、安装命令和后台运行规则见 [CentOS 7.6 部署说明](centos7-deployment.md)，可直接使用 `deploy/linux/opsnote.service` 和 `scripts/linux/check-env.sh`。

| 方案 | 适用环境 | 当前状态 | 前置条件 |
|---|---|---|---|
| Windows 二进制＋登录自启 | 当前电脑、本机使用 | 已部署、运行正常 | 用户登录 Windows |
| Windows 服务 | Windows 长期无人值守 | 安装脚本已准备 | 管理员权限 |
| Docker Compose | 已有容器环境的 Linux 服务器 | 配置模板见下文 | Docker Engine、Compose、自建镜像 |
| Linux 二进制＋systemd | 轻量单机部署 | 配置模板见下文 | Linux 管理权限、对应架构的程序 |

本次实际验证覆盖当前 Windows 部署。当前电脑未安装 Docker；Docker 与 Linux 部分作为迁移部署模板。

## 2. 应用组成与运行要求

项目采用 Go 单体服务。React 前端构建后嵌入可执行文件，PocketBase 提供接口、鉴权、SQLite 存储和定时调度，工作流由项目内 Go 引擎执行。

```mermaid
flowchart LR
    Local[本机浏览器] -->|HTTP 8090| App[OpsNote 单实例]
    Remote[共享访问浏览器] -->|HTTPS 443| Proxy[反向代理]
    Proxy -->|本机 HTTP 8090| App
    App --> Data[持久化数据目录]
    App --> APIs[CA、DNS、云厂商及通知接口]
    Data --> Backup[定期完整备份]
```

| 环境 | 所需组件 |
|---|---|
| 运行已构建程序 | 对应操作系统和 CPU 架构的程序、可写数据目录、外部接口网络连接 |
| 从源码构建 | Go 1.26.12、Node.js 24+、npm 11.10+、完整第三方源码 |
| 本机项目工具链 | Go 1.26.12、Node.js 24.22.2、npm 11.19.1 |

运行二进制时，无需单独安装 Node.js、Go、MySQL 或 Redis。生产页面由 Go 服务提供。

应用与数据采用单实例部署。数据库、工作流状态和网址密码密钥保存在同一数据目录中，程序升级时保留该目录。

## 3. 当前部署清单

| 项目 | 当前配置 |
|---|---|
| 访问地址 | http://127.0.0.1:8090 |
| 程序 | `G:\DevTools\services\opsnote\opsnote.exe` |
| 数据 | `G:\DevTools\data\certimate` |
| 启动输出 | `G:\DevTools\services\opsnote\logs` |
| 用户登录自启 | 已配置，后台隐藏运行 |
| Windows 服务 | 尚未安装 |
| 备份 | 每天北京时间 03:00，保留 14 份 |
| 备份目录 | `G:\DevTools\data\certimate\backups` |
| 登录 | 已有实例保留原管理员账号密码，新库用一次性凭证初始化 |
| 资产到期提醒 | 功能已部署，通知渠道尚未配置 |

本次核对：健康接口返回 HTTP 200，8090 端口由上述固定目录中的程序监听，用户登录自启和备份计划均已保存。

## 4. 方案 A：当前 Windows 部署

### 4.1 日常启动

在 PowerShell 中执行：

```powershell
& 'G:\DevTools\services\opsnote\start-user.ps1' `
  -RuntimeDir 'G:\DevTools\services\opsnote' `
  -DataDir 'G:\DevTools\data\certimate'
```

启动脚本会检查监听端口；已有同一路径的实例运行时直接返回。当前用户登录 Windows 后也会自动执行该启动方式。

### 4.2 切换为 Windows 服务

在管理员 PowerShell 中执行：

```powershell
& 'G:\DevTools\services\opsnote\install-service.ps1' `
  -RuntimeDir 'G:\DevTools\services\opsnote' `
  -DataDir 'G:\DevTools\data\certimate'
```

脚本会停止同一路径的现有进程、安装自动启动服务、配置失败重启，并删除指向该运行目录的当前用户登录自启项。服务内部名称为 `certimate`。

安装后检查：

```powershell
Get-Service certimate
sc.exe qc certimate
sc.exe qfailure certimate
Invoke-RestMethod 'http://127.0.0.1:8090/api/health'
```

日常服务管理：

```powershell
Stop-Service certimate
Start-Service certimate
Restart-Service certimate
```

Windows 服务的执行时区取自系统；当前系统为中国标准时间。

## 5. 方案 B：Linux Docker Compose 部署

### 5.1 镜像来源和目录

使用本地扩展版源码构建镜像。仓库 `docker/docker-compose.yml` 已改为构建本地 `opsnote:local` 镜像，包含本项目扩展功能；也可以使用下列独立 Compose 配置。

建议目录：

```text
/srv/opsnote/
  source/       当前源码及 compose.opsnote.yml
  data/         容器持久化数据
  releases/     已发布镜像或版本记录
```

源码包需要包含 `pkg/sdk3rd-forked` 下由 `go.mod replace` 引用的本地模块。构建源码包时排除已有 Windows 可执行文件、node_modules 和运行数据，减少构建上下文体积。

仓库 Dockerfile 的最终运行阶段已显式加入根证书和时区数据：

```dockerfile
FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=server-builder /app/certimate .
ENTRYPOINT ["./certimate", "serve", "--http", "0.0.0.0:8090"]
```

### 5.2 Compose 配置

在源码根目录保存为 `compose.opsnote.yml`。端口映射到服务器回环地址，由反向代理提供共享访问；数据使用主机目录持久化。配置项可对照 [Docker Compose 官方服务配置](https://docs.docker.com/reference/compose-file/services/)。

```yaml
services:
  opsnote:
    build:
      context: .
      dockerfile: Dockerfile
    image: opsnote:0.4.36-custom-20261111
    container_name: opsnote
    init: true
    restart: unless-stopped
    stop_grace_period: 60s
    command: ["--dir", "/app/pb_data"]
    ports:
      - "127.0.0.1:8090:8090"
    environment:
      TZ: Asia/Shanghai
      CERTIMATE_ADMIN_USERNAME: admin
      OPSNOTE_MASTER_KEY_FILE: /app/opsnote-secrets/master.key
    volumes:
      - /srv/opsnote/data:/app/pb_data
      - /srv/opsnote-secrets:/app/opsnote-secrets
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8090/api/health"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 20s
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
```

新库用 `/srv/opsnote-secrets/master.key.setup-token` 完成初始化。现有容器必须先从原路径保存主密钥，恢复到挂载目录，并验证业务备份可读后再切换。

### 5.3 部署与检查

在 Linux 服务器执行：

```bash
mkdir -p /srv/opsnote/data
cd /srv/opsnote/source
chmod 600 .env
docker compose -f compose.opsnote.yml config --quiet
docker compose -f compose.opsnote.yml build
docker compose -f compose.opsnote.yml up -d
docker compose -f compose.opsnote.yml ps
docker compose -f compose.opsnote.yml logs --tail=100 opsnote
curl --fail http://127.0.0.1:8090/api/health
```

迁移当前数据时，先按第 8 节生成完整备份，停止源实例，再恢复到 `/srv/opsnote/data`，随后启动容器并验收。

## 6. 方案 C：Linux 二进制与 systemd

### 6.1 构建和目录

在具备构建环境的 Linux 主机上，进入当前修改后的源码根目录执行：

```bash
go mod download
npm --prefix ui ci
npm --prefix ui test
npm --prefix ui run build
go test ./internal/assets ./migrations ./internal/rest/handlers
mkdir -p dist
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/opsnote .
```

此命令生成与构建主机架构匹配的 Linux 程序。采用交叉编译时，按目标设置 `GOOS=linux` 和 `GOARCH=amd64` 或 `arm64`。

程序安装到 `/opt/opsnote/opsnote`，数据放到 `/var/lib/opsnote`，使用独立的 `opsnote` 用户运行。运行用户需要数据目录写权限；本机证书部署目标目录另按实际任务授权。

```bash
id -u opsnote >/dev/null 2>&1 || sudo useradd --system --home-dir /var/lib/opsnote --shell /usr/sbin/nologin opsnote
sudo install -d -m 0755 /opt/opsnote
sudo install -d -o opsnote -g opsnote -m 0700 /var/lib/opsnote
sudo install -m 0755 dist/opsnote /opt/opsnote/opsnote
```

### 6.2 systemd 单元

创建运行用户和上述目录、安装程序后，将以下内容保存为 `/opt/opsnote/opsnote.service`。

```ini
[Unit]
Description=OpsNote
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=opsnote
Group=opsnote
WorkingDirectory=/opt/opsnote
Environment=TZ=Asia/Shanghai
ExecStart=/opt/opsnote/opsnote serve --dir /var/lib/opsnote --http 127.0.0.1:8090
EnvironmentFile=-/etc/opsnote/opsnote.env
Restart=always
RestartSec=5
TimeoutStopSec=60
LimitNOFILE=4096
UMask=0077

[Install]
WantedBy=multi-user.target
```

`systemctl enable` 根据单元文件的绝对路径创建软链接，并启用开机自启。

```bash
sudo systemd-analyze verify /opt/opsnote/opsnote.service
sudo systemctl enable /opt/opsnote/opsnote.service
sudo systemctl start opsnote.service
readlink /etc/systemd/system/opsnote.service
sudo systemctl status opsnote.service --no-pager
sudo journalctl -u opsnote -n 100 --no-pager
curl --fail http://127.0.0.1:8090/api/health
```

## 7. 访问与网络配置

仅本机使用时，沿用 `127.0.0.1:8090`。提供局域网或公网访问时，建议保留应用回环监听，通过 HTTPS 反向代理开放访问，并按使用人员限制入口范围。

反向代理需要转发客户端 IP，并支持长连接。可参考 [PocketBase 官方生产部署说明](https://pocketbase.io/docs/going-to-production/)。Nginx 示例中的域名和证书路径需要替换为实际值：

```nginx
server {
    listen 443 ssl;
    server_name ops.example.com;
    ssl_certificate /etc/nginx/ssl/ops.example.com.crt;
    ssl_certificate_key /etc/nginx/ssl/ops.example.com.key;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 3600s;
        proxy_buffering off;
    }
}
```

| 方向 | 连接 | 用途 |
|---|---|---|
| 入站 | HTTPS 443 | 共享管理入口 |
| 本机 | HTTP 8090 | 反向代理与应用通信 |
| 出站 | HTTPS 443 | ACME、DNS 厂商、云厂商及部分通知接口 |
| 出站 | HTTP 80 / HTTPS 443、TCP 43 | IANA 注册服务目录、RDAP 及 WHOIS 域名日期查询 |
| 出站 | DNS、SSH、SMTP 等实际配置端口 | DNS 查询、远程部署及通知 |

DNS-01 通过 DNS TXT 记录完成验证；HTTP-01 需要验证目标域名的 80 端口及质询路径可访问，不能直接用管理端口 8090 代替。参见 [Let's Encrypt 质询方式说明](https://letsencrypt.org/docs/challenge-types/)。

## 8. 数据、备份与迁移

完整备份包含数据库、已生成的 `.secret` 网址密码密钥及本地文件。现有 Windows 实例每天北京时间 03:00 自动备份，保留 14 份；迁移后的新实例需核对其备份计划和时区。

迁移步骤：

1. 在源实例生成完整备份，记录程序版本并保留原程序。
2. 停止源实例，避免迁移期间继续写入。
3. 将完整备份解压到目标数据目录；已有加密密码的数据需要同时恢复 `.secret`。
4. 设置运行用户对目标数据目录的访问权限，启动目标实例。
5. 验证登录、服务器、域名关联、证书及工作流后，再切换访问入口。

本机备份用于日常恢复；另将备份复制到独立存储，以覆盖本机磁盘故障场景。备份保留份数应结合数据增长和可用空间调整。

## 9. 升级与回滚

发布包至少保存程序、版本标识、构建校验值和部署说明。镜像使用明确版本标签，保留上一版本。

升级顺序：生成备份 → 等待运行中的工作流结束 → 停止实例 → 替换程序或镜像 → 启动并执行验收。

当前数据库迁移包含不可逆变更。回滚按“旧程序＋升级前完整备份”配套恢复，再重新启动和验收。

## 10. 上线验收

| 检查项 | 验收标准 |
|---|---|
| 服务健康 | `/api/health` 返回 HTTP 200 |
| 页面与登录 | 页面、动态资源加载正常，管理员可以登录 |
| 服务器与域名 | 新增、编辑、筛选、排序和翻页正常，所属服务器来自服务器列表 |
| 域名与 SSL | 域名记录注册与到期时间，SSL 自动匹配项目证书并可查看详情，续签后刷新更新 |
| 工作流 | 使用开始、短延时、结束节点验证触发、运行记录与日志 |
| 通知 | 配置通知凭据并验证渠道，再选择资产提醒渠道 |
| 备份恢复 | 生成完整备份，在独立目录恢复并验证密码可解密 |
| 自动运行 | Windows 服务或 systemd 在重启后可启动；登录自启方案在用户登录后启动 |

当前 Windows 部署已经完成健康、登录、资源、台账接口及备份配置验证；自动化测试覆盖密码处理、到期提醒去重、失败重试及备份恢复。

后续若执行共享访问或服务器迁移，需要确定目标服务器、访问域名、TLS 证书来源、通知渠道和独立备份位置，再按所选方案部署。
