# OpsNote 安全检查记录

2026-12-23 · OpsNote 0.4.36 二开版

## 升级结果

Go 模块匹配由 12 条公告降至 0 条。npm 完整审计由 7 个包降至 0 个，生产依赖审计由 2 个包降至 0 个。Go 复查使用 govulncheck v1.10.0，公告库更新时间为 2026-12-16 21:59 UTC。

| 优先级与范围 | 实际升级版本 | 影响及处置 |
|---|---|---|
| 优先更新对外提供服务的后端 | Go 1.26.12、x/net 0.64.0、x/crypto 0.60.0 | 旧版 HTTP 和 MIME 解析可能占用过多内存。项目和两份 Docker 构建文件已对齐 Go 版本。运行中的旧程序需要替换并重启才能生效。 |
| 优先更新网络可达的开发服务 | Vite 8.4.4、Rolldown 1.5.1 | 旧开发服务存在远程代码执行风险。`npm run dev` 默认绑定 127.0.0.1。Go 程序托管编译后的静态页面。 |
| Windows 开发与构建 | cross-spawn 7.1.2 | 旧版在特定命令形式下传入不受信任的参数时存在命令注入风险。 |
| 路由与构建依赖 | react-router 和 react-router-dom 7.18.8、semver 6.3.2 和 7.8.6、terser 5.51.4、minimatch 11.0.19 | 当前页面使用客户端哈希路由，路由公告涉及的服务端模式在本项目中未启用。 |
| 后端关联模块 | go-jose 4.1.6、OpenTelemetry 1.47.0、sftp 1.13.13 | 覆盖数据解析、追踪资源限制及 SFTP 服务端公告。项目的 SSH 部署使用 SFTP 客户端。 |

使用 Compose 默认路径时，替换容器前先单独备份原主密钥和业务数据，并确认新容器能读取原密钥。仓库既有的 `dist/opsnote` 和旧压缩包保留原编译版本。

### 验证

- Node.js 24.22.2、npm 11.19.1 下，26 项测试、ESLint、TypeScript 和 Vite 生产构建均通过。锁文件通过 `npm ci --dry-run` 校验。Vite 本机临时端口首页返回 HTTP 200。
- Go 1.26.12 下，`go mod tidy -diff` 无差异，`go mod verify` 通过。`go test -mod=readonly -p 4 -count=1 -json ./...` 中的 33 个测试包通过，112 项顶层测试通过，计入子测试共 220 项通过。仅实时域名查询 `TestRegistrationLookupLive` 按默认配置跳过。覆盖资产、加密存储、权限、迁移、工作流、证书及 SSH 部署。
- Linux amd64 使用 `CGO_ENABLED=0`、`GOAMD64=v1` 构建。ELF 文件检查确认静态链接，二进制模块复查 0 命中。Linux 运行验证待在目标系统进行。
- Windows amd64 二进制模块复查 0 命中。独立数据库和临时主密钥下启动成功，健康检查返回 200，首页和静态资源正常加载，登录验证码按预期启用，匿名访问受保护的授权接口返回 401。

### 更新包

以下文件位于 `dist/`，均已逐项核对压缩包内容并使用同名 `.sha256` 文件复核。现有服务需沿用原配置、数据和主密钥，更新步骤见包内 `README.txt`。

| 文件名 | SHA-256 |
|---|---|
| `opsnote-linux-amd64-20261223.tar.gz` | `51c28045434303c41e7e130608ec75bbffc2505ec580861cadd17009fc621110` |
| `opsnote-windows-amd64-20261223.zip` | `330a717a4fcff77250e6cbd3776e9a6a6b8d8dfaa46bfe42e340ca9f4a37f2c9` |

## 升级前检查记录

### 发布和运维

| 优先级 | 核对结果 | 处理建议 |
|---|---|---|
| 重建容器前 | [Compose](../docker/docker-compose.yml) 将管理端口映射到回环地址，只挂载 `/app/pb_data`。[主密钥默认位置](../internal/security/vault.go#L23) 是同级 `opsnote-secrets` 目录。按模板使用容器默认路径时，主密钥在容器可写层。 | 在「设置 → 存储位置」确认实际路径。先将当前匹配的主密钥和业务数据分别备份，在构建上下文外单独持久化密钥目录，用 `OPSNOTE_MASTER_KEY_FILE` 指向恢复后的原密钥。隔离恢复并核对授权、证书和工作流可读取后再替换旧容器。切勿用新密钥替换已有数据的原密钥。[Docker 卷生命周期](https://docs.docker.com/engine/storage/volumes/#a-volumes-lifecycle) |
| 首次启动前 | [初始化迁移](../migrations/1757476801_initialize_v0.4.0.go) 在缺少初始密码时使用公开默认值。项目有首次改密逻辑。 | 新实例用 `CERTIMATE_ADMIN_PASSWORD` 设置独有密码，在本机完成初始化并配置 MFA 后再开放访问。旧实例核实管理员已改密。 |
| 开发时 | [npm dev 脚本](../ui/package.json#L6) 使用 `vite --host`。[Windows 脚本](../scripts/windows/start-dev-ui.ps1) 显式绑定 127.0.0.1。 | 升级前只在本机运行开发服务器，不做端口转发。将默认开发地址改为回环地址。[Vite 监听规则](https://vite.dev/config/server-options.html#server-host) |
| 重新发布前 | [Go 模块](../go.mod#L3)、[Dockerfile](../Dockerfile#L10)、[Dockerfile_gh](../Dockerfile_gh#L5) 和仓库 Linux 程序均为 Go 1.26.11。旧程序内的 bunny-go 仍为 v0.1.0，源码为 v0.2.0。 | 优先验证 Go 1.26.12 或同系列后续安全补丁，更新两份构建镜像并重新构建发布包。此前的 Go 1.27.5 测试在 PocketBase 迁移时出现递归错误。检查实际服务的构建信息，避免继续使用旧二进制文件。[Go 发行说明](https://go.dev/doc/devel/release#go1.26.0) |

### Go 公开公告

使用 govulncheck v1.10.0 对当前源码做模块版本匹配，并单独核对 Linux 二进制文件。Go 公告库返回的更新时间为 2026-12-16 21:59 UTC。两个检查范围各匹配相同的 12 条去重公告。下表是覆盖这些公告的最低修复版本，命中组件不能单独证明线上业务会触发问题。

| 组件 | 现有版本 | 建议最低版本 | 公告和适用范围 |
|---|---|---|---|
| Go 标准库 | 1.26.11 | 1.26.12 | HTTP、MIME 资源消耗和代理连接处理。[7037](https://pkg.go.dev/vuln/GO-2026-7037)、[7039](https://pkg.go.dev/vuln/GO-2026-7039)、[7049](https://pkg.go.dev/vuln/GO-2026-7049)、[7051](https://pkg.go.dev/vuln/GO-2026-7051)、[7052](https://pkg.go.dev/vuln/GO-2026-7052) |
| golang.org/x/net | v0.62.0 | v0.64.0 | 与上行 [7051](https://pkg.go.dev/vuln/GO-2026-7051)、[7052](https://pkg.go.dev/vuln/GO-2026-7052) 重叠。两处都需要更新。 |
| go-jose/v4 | v4.1.4 | v4.1.6 | 数据解析和异常处理，涉及服务可用性。[6810](https://pkg.go.dev/vuln/GO-2026-6810)、[6811](https://pkg.go.dev/vuln/GO-2026-6811)、[6812](https://pkg.go.dev/vuln/GO-2026-6812)、[6813](https://pkg.go.dev/vuln/GO-2026-6813) |
| OpenTelemetry otel、trace | v1.44.0 | v1.47.0 | 追踪信息长度限制及内存占用，升级时对齐关联模块。[6974](https://pkg.go.dev/vuln/GO-2026-6974)、[6975](https://pkg.go.dev/vuln/GO-2026-6975) |
| github.com/pkg/sftp | v1.13.11 | v1.13.13 | [7077](https://pkg.go.dev/vuln/GO-2026-7077) 涉及 SFTP 服务端。OpsNote 的[部署传输](../pkg/utils/ssh/io.go)使用客户端，优先级低于 HTTP 修复。 |

### 前端依赖

npm 完整审计命中 7 个包，按包统计为严重 2、高危 2、中危 2、低危 1。排除开发依赖后只剩 React Router 相关的两个高危包。总共 9 条不同的公告，react-router-dom 继承了 react-router 的告警。

| 组件 | 当前 → 最低修复版本 | 判断 |
|---|---|---|
| Vite | 8.3.4 → 8.3.7 | 严重，影响网络可达的开发服务器。同步核实 Rolldown 1.2.14 更新到 1.2.17 或更高。[公告](https://github.com/advisories/GHSA-p4f5-76q4-ffq7) |
| cross-spawn | 7.0.6 → 7.1.1 | 严重，涉及 Windows 开发或构建工具的进程调用。[公告一](https://github.com/advisories/GHSA-ghv9-86vm-4v8m)、[公告二](https://github.com/advisories/GHSA-m6qr-m48x-3xhh)、[公告三](https://github.com/advisories/GHSA-w3gc-668g-rf8f) |
| react-router、react-router-dom | 7.18.4 → 7.18.5 | 高危。[路由入口](../ui/src/routers/index.tsx#L7)使用 createHashRouter，页面由 Go 静态托管。未发现使用公告所述的 Framework 模式或服务端路由发现，应同步更新两个包。[路由发现](https://github.com/advisories/GHSA-2rq8-3rm6-2w8f)、[反序列化](https://github.com/advisories/GHSA-qhgm-jj2j-75wj) |
| semver | 6.3.1 → 6.3.2，7.7.3 → 7.8.6 | 中危，开发依赖，覆盖两条主版本线。[公告](https://github.com/advisories/GHSA-rfgr-cjwv-66j6) |
| terser | 5.51.2 → 5.51.3 | 中危，涉及构建时源码映射。[公告](https://github.com/advisories/GHSA-6jpm-p5cq-9q44) |
| minimatch | 11.0.9 → 11.0.10 或后续修复版 | 低危，开发依赖。[公告](https://github.com/advisories/GHSA-3924-r96c-gp9w) |

### 升级前回归结果

Go 1.26.11 离线重跑 11 个含测试的包，72 项顶层测试通过，计入子测试共 124 项通过。覆盖认证和权限、授权检查、资产、存储、数据访问、接口、工作流引擎、日志脱敏、SSH 和本地文件回滚。
