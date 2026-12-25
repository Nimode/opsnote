# CentOS 7.6 后台运行检查与部署

包含管理员与密钥恢复功能的最新包为 `opsnote-linux-amd64-20261224-security.tar.gz`。切换前请阅读[恢复指南](admin-recovery.md)。

**2026-12-23 依赖安全更新**使用 Go 1.26.12 构建。现有实例更新可使用 `dist/opsnote-linux-amd64-20261223.tar.gz`，按包内 `README.txt` 说明保留原配置和主密钥。下文的旧包文件名及安装清单对应历史版本。[安全检查记录](security-review-2026-12-23.md)

2026-11-19 发布的 Linux x86_64 静态包为 `opsnote-linux-amd64-20261119.tar.gz`，使用 Go 1.26.11。已加密的数据需要单独恢复匹配的原主密钥。 [Linux 部署包说明](../deploy/linux/README.md) · [安全加固与恢复](security-hardening.md)

目标方案：预编译的 Linux 程序与 systemd 服务。下列安装命令在服务器上以 root 执行，使用独立的 opsnote 用户运行程序。

工作流支持从域名、服务器和 SSL 证书列表选择或新增记录，运行时读取最新信息。操作说明见随包提供的 [工作流与信息列表关联](workflow-assets.md)。该功能随程序内置，无需增加部署依赖。

## 环境要求

| 项目 | 条件 |
|---|---|
| CPU | 当前发布包为 x86_64；通过 `uname -m` 确认 |
| 内核 | 当前源码使用 Go 1.26.12，要求 Linux 3.2 或更新。通过 `uname -r` 确认 |
| 动态库 | 发布包采用 `CGO_ENABLED=0`、`GOAMD64=v1`，不依赖宿主机 glibc 或动态 SQLite 库 |
| 存储 | `/var/lib/opsnote` 对运行用户可读写，并预留数据库、证书及备份容量 |
| 根证书 | 可用的 `ca-certificates` 信任库，用于 HTTPS 请求 |
| 后台托管 | 提供适配 CentOS 7 的 systemd 服务文件；直接运行程序时不依赖 systemd |
| 时区 | 服务设置 `TZ=Asia/Shanghai`；Go 程序内嵌时区数据 |
| 网络 | 可用 DNS、可直连的出站 HTTP/HTTPS；WHOIS 回退另需 TCP 43 |

运行此发布包无需安装 Go、Node.js、npm、MySQL、Redis、Docker 或单独的 SQLite 服务。原有的单文件部署方式保留，前端、数据库引擎和 Go 时区数据均已编入程序。`curl` 仅用于诊断和健康检查；系统 `tzdata` 可供操作系统工具使用，程序本身使用内嵌时区数据。

也可以在可写目录直接启动：

```bash
chmod +x opsnote
./opsnote serve --dir ./data --http 127.0.0.1:8090
```

需要关闭 SSH 后持续运行及开机自启时，再使用下文的 systemd 配置。

CentOS 7 常见的 glibc 2.17 不满足 Node.js 24 官方 Linux 二进制的 glibc 2.28 要求。前端与程序应在构建机完成构建，将成品上传服务器。[Node.js 24 支持平台](https://github.com/nodejs/node/blob/v24.x/BUILDING.md#platform-list)、[Go 最低运行要求](https://go.dev/wiki/MinimumRequirements)。

CentOS Linux 7 已于 2024-06-30 停止维护。依赖安装与根证书更新需使用服务器上可用的维护源；旧 mirrorlist 仓库可能不可用。共享管理入口应通过受控网络或 HTTPS 反向代理提供，并规划系统升级。[CentOS 官方维护状态](https://www.centos.org/centos-linux/)。

## 安装发布包

将 `opsnote-linux-amd64-20261119.tar.gz` 和同名校验文件上传服务器，核对摘要后解压。

```bash
sha256sum -c opsnote-linux-amd64-20261119.tar.gz.sha256
tar -xzf opsnote-linux-amd64-20261119.tar.gz
cd opsnote-linux-amd64-20261119
sha256sum -c SHA256SUMS
uname -m
uname -r
```

系统已有可用 CA 信任库时，无需额外安装。缺少根证书时，再通过已配置的可用软件源补齐：

```bash
yum install -y ca-certificates
update-ca-trust
```

若需要执行本文中的 `curl` 健康检查，且系统没有该工具，可选安装 `curl`。缺少它不影响应用运行，环境检查脚本会跳过相应检查。

首次安装程序及服务文件：

```bash
getent group opsnote >/dev/null || groupadd --system opsnote
id -u opsnote >/dev/null 2>&1 || useradd --system -g opsnote --home-dir /var/lib/opsnote --shell /sbin/nologin opsnote
install -d -m 0755 /opt/opsnote
install -d -o opsnote -g opsnote -m 0700 /var/lib/opsnote
install -d -o opsnote -g opsnote -m 0700 /var/lib/opsnote-secrets
install -d -m 0700 /etc/opsnote
install -m 0755 opsnote /opt/opsnote/opsnote
install -m 0644 opsnote.service /opt/opsnote/opsnote.service
test -f /etc/opsnote/opsnote.env || install -m 0600 opsnote.env.example /etc/opsnote/opsnote.env
bash check-env.sh /opt/opsnote/opsnote /var/lib/opsnote
systemd-analyze verify /opt/opsnote/opsnote.service
systemctl enable /opt/opsnote/opsnote.service
systemctl start opsnote.service
readlink /etc/systemd/system/opsnote.service
systemctl status opsnote.service --no-pager
curl --fail http://127.0.0.1:8090/api/health
journalctl -u opsnote -n 100 --no-pager
```

`systemctl enable` 在 `/etc/systemd/system/opsnote.service` 创建指向 `/opt/opsnote/opsnote.service` 的软链接，并启用开机自启。

`/etc/opsnote/opsnote.env` 可配置时区、初始化账号和工作流并发数。初始账号变量仅在空数据目录首次创建管理员时生效；已有账号通过页面修改。共享访问前修改约定的初始密码。

服务默认监听 `127.0.0.1:8090`，由同机反向代理提供入口。需要在内网直接访问时，将服务文件的监听地址改为 `0.0.0.0:8090`，限制防火墙允许访问的来源，再执行 `systemctl daemon-reload` 与 `systemctl restart opsnote`。保持 SELinux 启用；反向代理及证书写入的权限按实际目标配置。

## 后台持续运行规则

- systemd 在关闭 SSH 会话后继续运行程序，开机自动启动，进程退出后等待 5 秒重启。显式 `systemctl stop opsnote` 会停止服务。
- `TimeoutStopSec=60s` 给程序接收 SIGTERM 和关闭数据库留出时间。重启后，遗留的排队或运行中记录会标记取消并填写结束时间，需要重新触发；升级前先等待正在运行的工作流结束。
- 服务固定数据目录、工作目录和时区，避免后台运行时因相对路径变化产生另一套空数据库。
- 本地文件部署与自定义 shell 命令以 opsnote 用户执行，目标目录、脚本和外部命令需具备相应权限。命令中用到的 `nginx`、`openssl`、`ssh` 等工具按具体工作流准备。
- 持久化设置中的历史运行及过期证书保留天数为 `0` 时表示永久保留。长期运行应按业务选择保留周期，并配置备份计划与份数。日志通过 journald 管理，容量与保留策略取决于服务器的 journald 配置。

## 升级与数据迁移

升级前生成完整备份并等待工作流结束，然后停止服务再替换程序：

```bash
systemctl stop opsnote
install -m 0755 opsnote /opt/opsnote/opsnote
systemctl start opsnote
curl --fail http://127.0.0.1:8090/api/health
```

从 Windows 迁移时，先停止源实例或生成原生完整备份，把完整数据目录恢复至 `/var/lib/opsnote`。保留 `.secret` 等隐藏文件；数据库、密钥和本地文件应一起迁移。确认该路径为本项目专用数据目录后，将恢复文件的属主设为 opsnote，再运行环境检查脚本。使用一个实例访问这套 SQLite 数据目录。

## 常见故障定位

| 现象 | 检查方法 |
|---|---|
| `203/EXEC` / 无法执行程序 | CPU 架构、执行权限、目录权限、挂载是否 `noexec`、SELinux 拒绝记录 |
| 数据库只读或创建失败 | opsnote 用户对数据目录、数据库、WAL 文件及 `.secret` 的权限 |
| 端口已占用 | `ss -lntp`，确认 8090 上是否已有实例 |
| HTTPS 查询失败 | DNS、系统时钟、CA 信任库、出站 443；不要关闭证书校验 |
| `.cn` 等 WHOIS 查询失败 | 出站 TCP 43，注册服务是否限流 |
| 定时任务时间偏差 | `systemctl show opsnote -p Environment` 和服务时区配置 |
| 进程反复重启 | `journalctl -u opsnote -n 100 --no-pager`，先处理启动错误 |
| 磁盘持续增加 | 历史记录、证书保留策略、备份份数、journald 日志与本地文件 |

## 已完成的检查与服务器验收

本地检查包括 Linux amd64 静态交叉编译、ELF 动态依赖核验、Go 回归测试、启动失败错误传递、版本命令无数据库副作用、重启后中断运行状态恢复、Bash 脚本语法及部署文件检查。

本次修复包括：

| 问题 | 修复后的行为 |
|---|---|
| 命令执行错误可能以正常退出码结束 | 捕获命令错误，端口冲突等启动失败返回退出码 1 |
| 重启清理重复更新工作流表，遗留运行记录未结束 | 同时更新工作流和运行记录，中断记录标记取消并补齐结束时间 |
| 查询版本会引导数据库，要求程序目录可写 | `version` 直接输出版本信息，不创建数据库 |
| Compose 使用上游镜像，缺少本地扩展功能 | 从本项目构建镜像，补齐 CA 信任库和时区配置，限制容器日志份数 |

隔离的 Windows 实例验证了端口冲突退出码、版本命令、异常中断后重启的数据保留及工作流状态恢复。当前 Linux 包使用 Go 1.26.11、`CGO_ENABLED=0`、`GOAMD64=v1`；静态链接检查及依赖信息记录在包内的 `build-report.json` 和 `dependencies.json`。

当前工作环境是 Windows，没有可运行的 WSL/Docker，也尚未连接目标 CentOS 7.6。目标服务器的实际内核、权限、网络、systemd 启停和持续运行状态，需要在该服务器执行上面的检查与验收命令确认。
