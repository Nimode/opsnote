# OpsNote Linux 部署包

含管理员和密钥管理功能的更新包文件名为 `opsnote-linux-amd64-20261224-security.tar.gz`，原有数据目录和主密钥路径保持不变。[升级前检查](../../docs/admin-recovery.md)

**2026-12-23 安全更新包**为 `dist/opsnote-linux-amd64-20261223.tar.gz`。更新现有实例时，请校验同名 `.sha256` 文件，按包内 `README.txt` 说明保留原配置和主密钥。[安全检查记录](../../docs/security-review-2026-12-23.md)

## 2026-11-19 部署包

发布日期为 2026-11-19。应用版本为 0.4.36 本地扩展版，构建工具链为 Go 1.26.11。

适用于 x86_64 Linux，包括满足以下条件的 CentOS 7.6。前端、数据库引擎和时区数据已编入程序，运行时无需安装 Go、Node.js、npm、MySQL、Redis 或 Docker。

## 运行条件

- CPU 为 x86_64，Linux 内核至少 3.2；可用 `uname -m`、`uname -r` 检查。
- 系统具备有效 CA 信任库、正确时间和 DNS；证书申请及厂商操作所需接口可出站访问。
- 业务目录与独立主密钥目录允许 opsnote 用户读写。
- systemd 用于后台托管和开机自启。自定义工作流使用的外部命令按节点需要另行准备。

程序采用 `CGO_ENABLED=0`、`GOAMD64=v1` 构建，不依赖服务器 glibc 或动态 SQLite 库。Go 平台要求见 [官方说明](https://go.dev/wiki/MinimumRequirements)。CentOS 7 已停止维护，应使用可用的软件维护源和根证书库，并安排系统升级。

## 解压与校验

将压缩包及同名 `.sha256` 文件上传服务器，在两者所在目录执行：

```bash
sha256sum -c opsnote-linux-amd64-20261119.tar.gz.sha256
tar -xzf opsnote-linux-amd64-20261119.tar.gz
cd opsnote-linux-amd64-20261119
sha256sum -c SHA256SUMS
./opsnote version
./opsnote security-info
```

`security-info` 应输出 `{"encryptionVersion":1}`。包内 `build-report.json` 记录程序摘要、目标架构、工具链、静态链接检查和内嵌前端校验结果。

通用名称的 TAR.GZ 解压后进入 `opsnote-linux-amd64` 目录。ZIP 包解压后从文件所在目录执行 `sha256sum -c SHA256SUMS`。

缺少 CA 信任库时，可通过服务器配置好的软件源安装：

```bash
yum install -y ca-certificates
update-ca-trust
```

## 首次安装并启用后台服务

以下命令以 root 执行，程序使用专用 opsnote 用户运行：

```bash
getent group opsnote >/dev/null || groupadd --system opsnote
id -u opsnote >/dev/null 2>&1 || useradd --system -g opsnote --home-dir /var/lib/opsnote --shell /sbin/nologin opsnote
install -d -m 0755 /opt/opsnote
install -d -o opsnote -g opsnote -m 0700 /var/lib/opsnote
install -d -o opsnote -g opsnote -m 0700 /var/lib/opsnote-secrets
install -d -m 0700 /etc/opsnote
install -m 0755 opsnote /opt/opsnote/opsnote
install -m 0755 check-env.sh /opt/opsnote/check-env.sh
install -m 0644 opsnote.service /opt/opsnote/opsnote.service
test -f /etc/opsnote/opsnote.env || install -m 0600 opsnote.env.example /etc/opsnote/opsnote.env
```

检查 `/etc/opsnote/opsnote.env`，主密钥路径应为 `/var/lib/opsnote-secrets/master.key`。空数据目录首次启动时自动生成主密钥；迁移已有数据时必须先恢复匹配的原主密钥。

`systemctl enable` 接收单元文件的绝对路径，在 `/etc/systemd/system/opsnote.service` 创建软链接，并启用开机自启。

```bash
set -a
. /etc/opsnote/opsnote.env
set +a
runuser -u opsnote -- env OPSNOTE_MASTER_KEY_FILE="$OPSNOTE_MASTER_KEY_FILE" bash /opt/opsnote/check-env.sh /opt/opsnote/opsnote /var/lib/opsnote
systemd-analyze verify /opt/opsnote/opsnote.service
systemctl enable /opt/opsnote/opsnote.service
systemctl start opsnote.service
readlink /etc/systemd/system/opsnote.service
systemctl status opsnote.service --no-pager
```

有 curl 时可检查 `curl --fail http://127.0.0.1:8090/api/health`。缺少 curl 不影响程序运行。环境脚本会检查 DNS、根证书和注册信息查询网络；WHOIS 使用出站 TCP 43，不能连接时会提示其回退查询不可用。

## 打开页面与首次登录

服务默认仅监听服务器 `127.0.0.1:8090`，前端由同一个程序提供。可先在自己的电脑建立 SSH 转发：

```bash
ssh -L 8090:127.0.0.1:8090 SSH用户名@服务器地址
```

然后访问 `http://127.0.0.1:8090`。长期远程使用可配置 HTTPS 反向代理；IP 来源、可信代理和访问限制配置见 [IP 访问管理](network-access-security.md)。

使用新版程序时，新库默认在主密钥目录生成一次性初始化凭证。登录页要求图形验证码。初始化变量只对首次建库生效，已有账号继续使用原账号密码。详见[初始化与恢复](../../docs/admin-recovery.md)。

需要内网直连时，将服务文件的 `--http 127.0.0.1:8090` 改为 `--http 0.0.0.0:8090`，配置防火墙允许的来源，再执行 `systemctl daemon-reload` 和 `systemctl restart opsnote`。

## 数据与主密钥

| 资源 | 默认位置 |
| --- | --- |
| 程序 | `/opt/opsnote/opsnote` |
| 数据库、上传文件、备份 | `/var/lib/opsnote` |
| 独立主密钥 | `/var/lib/opsnote-secrets/master.key` |
| 服务环境配置 | `/etc/opsnote/opsnote.env` |
| 服务日志 | `journalctl -u opsnote` |

业务备份不包含独立主密钥，必须另行备份该密钥；密钥丢失会导致加密数据无法解密。历史网址密码还依赖数据目录中的 `.secret`，恢复旧数据时需要保留。

在“设置 → 持久化”配置历史记录及过期证书保留天数、资产提醒渠道，并配置系统备份计划和保留份数。保留天数为 0 表示长期保留。部署节点生成的文件位于节点指定路径，需自行管理其保留策略。

当前版本清理工作流运行历史时会保留最近一次成功签发的续期状态。升级前已删除签发历史的工作流可能在下次运行重新签发一次。已有部署历史缺少本版本的证书标识时，部署节点会执行一次以记录当前证书和目标。

工作流设计器和系统诊断页按服务器时区显示预计运行时间。自定义 Cron 同时指定每月日期和星期时，两项都必须匹配。

## 迁移或替换已有部署

1. 等待正在执行的工作流结束，生成原生完整备份，并单独保存原主密钥。
2. 停止源实例和目标实例，使用本包程序替换旧程序。
3. 将业务备份恢复至 `/var/lib/opsnote`；将匹配的原主密钥放至 `/var/lib/opsnote-secrets/master.key`。主密钥内容保持原样，不重新生成。
4. 将业务目录与密钥的属主设为 opsnote，目录权限设为 0700，密钥权限设为 0600。原生备份排除了机器相关的 `.opsnote-storage.json` 与目录锁；跨机器恢复时不沿用源机器的位置配置。
5. 检查环境后启动，验证登录、域名、授权和证书读取，再按实际任务验证签发、部署与通知。

只替换程序时使用：

```bash
systemctl stop opsnote
install -m 0755 opsnote /opt/opsnote/opsnote
systemctl start opsnote
journalctl -u opsnote -n 100 --no-pager
```

使用一个实例访问同一数据目录。服务在 SSH 关闭后持续运行，开机自动启动，异常退出后等待 5 秒重启；执行 `systemctl stop opsnote` 可正常停止。

## 验证与功能说明

本发布包完成前端生产构建、Linux amd64 交叉编译、ELF 静态依赖检查、内嵌前端核对、二进制漏洞扫描及归档摘要校验。当前构建机是 Windows，目标 CentOS 7.6 的启动和常驻验收需在服务器执行上文命令。

- [工作流与信息列表关联](workflow-assets.md)
- [IP 访问管理](network-access-security.md)
- [系统邮件与 MFA](mfa-setup.md)

证书申请与续期链路已完成本机隔离联调；真实 CA、DNS 厂商、远程 SSH 与邮件需使用部署环境中的授权完成实际任务验证。
