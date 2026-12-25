# OpsNote 二次开发与 Certimate v0.4.42 的差异

2026-12-23 · 本地标注版本 0.4.36 · [官方版本对比](https://github.com/certimate-go/certimate/compare/v0.4.36...v0.4.42) · [官方发行说明](https://github.com/certimate-go/certimate/releases)

**第一、第二阶段已完成，2026-12-23 已通过本地回归测试。** 以下第 1 至 5 节与附录记录调整前的差异，方便追溯补丁来源。

## 本次调整与验证

- 修复未知 ACME 提供商的递归错误，保留 SSH 目标机和跳板机指纹、服务器引用，补齐 HTTP-01 的 SCP 写入和清理。SCP 模式要求远端支持 POSIX shell、mkdir、scp 和 rm，使用 Unix 风格的网站根目录。SFTP 路径仍走原有文件传输接口。
- 更新飞牛预设、腾讯云 VOD、火山引擎 WAF、华为云 AAD 和 OBS、腾讯云 GA2、AxisNow、UCloud、Bunny DNS、RFC 2136 校验、授权表单及邮件通知。沿用本地授权加密、备份、文件回滚、证书下载限制和密钥算法默认值，版本号保留为 0.4.36。
- Go 1.26.11 下执行 `go test -mod=readonly -p 3 -count=1 -json ./...`，33 个含测试的包通过。112 项顶层测试通过，计入子测试共 220 项通过。仅 `TestRegistrationLookupLive` 按项目默认设置跳过。覆盖资产、数据库迁移、授权、安全、存储、调度、申请续签与部署、失败回滚和 Windows 文件权限。Go 1.27.5 在当前 PocketBase 版本的集合 JSON 反序列化中出现栈溢出，构建和发布用 Go 1.26.11。
- Node.js 24.22.2 下通过 `npm test` 共 26 项，`npm run lint`、`npm run build` 和 Windows Go 编译通过。临时程序使用独立数据库、主密钥和回环端口，健康检查、首页及静态资源、登录验证码均正常，未认证访问授权测试接口返回 401。
- SSH 测试使用本机临时服务器，覆盖直连、跳板、两级指纹错误和 SCP。WAF、Bunny 使用模拟 HTTP 响应。飞牛脚本使用临时证书验证了单证书成功、多证书和密钥不匹配时停止，安装、写库和重启使用模拟命令。未向真实云平台或 NAS 部署。

**上线时注意**　服务器运行程序和已保存工作流保持原状。更新运行程序后，如使用飞牛旧预设，请先保留原脚本中的自定义路径和命令，再重新选择预设、核对路径及服务组并发布。新模板以 root 所有、www-data 组可读的 0640 权限安装私钥，历史文件权限需要另行核对。Bunny 的显式 DNS TTL 至少为 60 秒。

## 1. 优先修复

| 影响条件 | 本地代码和影响 | 调整建议与验收标准 |
|---|---|---|
| 工作流引用未注册的 DNS-01 或 HTTP-01 提供商 | [两个 String 方法](../internal/domain/provider.go#L184)均调用自身。[注册表](../internal/certacme/certifiers/registry.go#L66)格式化错误消息时会无限递归，可能使整个服务退出。 | 两处均改为返回 `string(t)`。采用上游的 [provider_test.go](https://github.com/certimate-go/certimate/blob/v0.4.42/internal/domain/provider_test.go)，再验证未知提供商只让当前任务报错，后续任务仍可执行。 |
| 申请证书使用 SSH 写入 HTTP-01 文件 | [外层](../pkg/core/certifier/challengers/http01/ssh/ssh.go#L60)已填入主机和跳板机指纹，[内层](../pkg/core/certifier/challengers/http01/ssh/internal/ssh.go#L98)重建配置时只复制部分字段。[SSH 客户端](../internal/tools/ssh/client.go#L229)会拒绝缺少指纹的连接。授权测试通过仍可能在申请时失败。 | 写入和清理共用完整的 `p.config.Config`，沿用本地支持取消的 SSH 客户端。分别验证直连和跳板机，正确指纹可写入及删除，错误指纹必须被拒绝。 |
| HTTP-01 勾选 SCP | [工厂](../internal/certacme/certifiers/sp_ssh.go#L47)接收了 `useSCP`，[NewChallenger](../pkg/core/certifier/challengers/http01/ssh/ssh.go#L46)未将其传给内部配置。两个官方标签的外层也都缺少这一步。 | 显式传递 `providerConfig.UseSCP = config.UseSCP`，验证两种模式都可以写入、清理，避免仅合并官方 SSH 代码后仍然丢失选项。 |

[官方 v0.4.42 的 SSH 修复](https://github.com/certimate-go/certimate/issues/1567)处理的是嵌入结构体未解码造成的地址、端口和认证信息丢失。本地 [AccessConfigForSSH](../internal/domain/access.go#L609)直接声明这些字段，[普通部署](../pkg/core/deployer/providers/ssh/ssh.go#L254)也显式传递了两级指纹。不要把官方故障直接套用到本地部署链路。

## 2. 使用相关平台时，优先于下一次部署处理

| 场景 | 本地差异与处理方式 | 验收重点 |
|---|---|---|
| [飞牛 fnOS 预设](../ui/src/components/workflow/designer/forms/ssh-deploy-helpers.ts#L105) | 旧脚本对私钥执行 `chmod 755`，其他本机用户也能读取。将 v0.4.38 的完整链写入、路径检测和密钥匹配检查移植到本地独立模板。权限按服务账号选择 0600 或限定服务组的 0640。 | 多证书时要求指定路径。核对已保存工作流的 `postCommand` 和已部署文件权限，模板更新不会自动重写旧命令。 |
| [腾讯云 VOD](../pkg/core/deployer/providers/tencentcloud-vod/tencentcloud_vod.go#L112) | 按证书自动匹配时，直接使用全部未锁定候选域名。合并按证书覆盖范围筛选的逻辑。 | 混合匹配与不匹配域名时只更新匹配项。零匹配时不发送部署请求。手动指定域名模式不变。 |
| [火山引擎 WAF](../pkg/core/deployer/providers/volcengine-waf/volcengine_waf.go#L135) | 换证时重新构造配置、写入部分固定值。连同精简 SDK 的 [查询](../pkg/sdk3rd-trimmed/github.com/volcengine/volcengine-go-sdk/service/waf/api_list_domain.go)和[更新](../pkg/sdk3rd-trimmed/github.com/volcengine/volcengine-go-sdk/service/waf/api_update_domain.go)一起适配，保留原配置。 | 用原始响应样本对比更新请求，核对流量标签、日志相关设置、端口、协议和回源配置。 |
| [Bunny DNS](../pkg/core/certifier/challengers/dns01/bunny/bunny.go) | 仍为旧版适配。合并限定区域令牌的区域查询、同名多条 TXT 按名称和值清理逻辑。将 `bunny-go` 从间接依赖 v0.1.0 调到上游使用的 v0.2.0，保留本地较新的 `x/net`。 | 限定区域令牌可以完成验证。共用 CNAME 时只清理本次写入的记录，并检查旧节点的 TTL 是否满足新实现的 60 秒下限。 |

## 3. 常规修复与可选功能

| 优先顺序 | 范围 | 需要调整的内容 |
|---|---|---|
| 下一批 | [UCloud USSL](../pkg/core/certmgr/providers/ucloud-ussl/ucloud_ussl.go#L157) | 本地已完成公私钥参数顺序调整，仍按字符串顺序比较多域名。只补充去空格、忽略顺序的 SAN 比较及测试。 |
| 下一批 | RFC 2136、授权编辑 | 前后端同时校验 TSIG Key 和 Secret 成对填写，保留 GSS-TSIG 例外。授权表单验证失败时留在当前表单，不抛出未处理的异步异常，保留二开的授权测试按钮。 |
| 下一批 | [邮件通知](../pkg/core/notifier/providers/email/email.go#L92) | 同步纯文本优先、HTML 作为另一种展示格式的处理及 HTML 转换工具，覆盖特殊字符、换行、资产提醒和证书通知。 |
| 按使用情况 | 华为云 AAD、OBS，腾讯云 GA2，AxisNow | 分别去掉 PEM 末尾换行、避免重复提交证书链、指定广州地域、移除多余的响应字段。 |
| 产品决策 | 新建证书和新建 ACME 账户默认算法 | [前端](../ui/src/domain/workflow.ts#L134)和[后端](../internal/domain/workflow.go#L164)仍默认 RSA2048，[注册账户](../internal/certacme/account.go#L136)仍使用 P-256。若采用 EC384，先检查目标服务兼容性。新模板显式写入新值，历史缺字段节点保留旧默认值，已有账户、复用密钥和自带私钥不自动变更。 |
| 按需新增 | AnyNS、缤纷云、ClouDNS 子用户、GoDaddy PAT、火山引擎证书标签 | 按实际授权需求接入。同步表单、服务商注册、配置解码、凭据遮罩和对应测试。火山引擎证书标签与 WAF 换证修复可以分开。 |

## 4. 必须保留的二开行为

- **加密授权和资产关联。** [上游迁移](https://github.com/certimate-go/certimate/blob/v0.4.42/migrations/1797652800_upgrade_v0.4.41.go)直接读写授权 JSON，给缺字段的 SSH 记录写入 `none`，给旧 GoDaddy 记录补 `apikey`。本地 [config 使用 _sealed 封装](../internal/security/records.go#L17)，直接给外层加字段不会修改解密后的配置。保留[先解密再解析 serverRef](../internal/repository/access.go#L43)的流程。若接入 PAT，在解密后对缺失的授权方式默认使用 `apikey`，无需为此重写全库。验证旧授权可读、编辑后仍加密，变更服务器地址后授权检查、验证与部署使用相同目标。
- **主机指纹。** 继续强制校验目标机和跳板机的 SHA256 指纹。上游使用主机公钥及校验策略，两套字段格式不同。保留本地扁平结构，避免只替换 SSH 结构体或全局解码器。
- **证书下载。** [本地下载器](../internal/workflow/engine/certificate_download.go#L17)已有 HTTPS 校验、自定义可信 CA、内网地址允许列表和重定向限制。[上传日志](../internal/workflow/engine/executor_bizupload.go#L79)已只记录来源。不要套用旧节点缺字段时默认跳过 TLS 校验的兼容逻辑。
- **本地部署。** [PEM 私钥、PFX 和 JKS](../pkg/core/deployer/providers/local/local.go#L112)均标记为私密文件。[新建文件](../pkg/core/deployer/providers/local/files.go#L152)按私密 0600、公开证书 0644 区分。保留本地写入、回滚及 Windows 权限处理，避免用单次写文件替代。
- **已具备的更新。** 已核对群晖 DSM 预设脚本、Boop 模板、新建 CA 授权自动选中、移动云 VLB 的 PoolId、BytePlus 证书中心适配。无需按版本号重复引入。界面和部署脚本仍使用本地 OpsNote 名称、导航、资产选择和运行参数。

## 5. 对比方法与验证

对照 GitHub 官方 [v0.4.36](https://github.com/certimate-go/certimate/tree/85626f68aef89f11cd41cdcc3cef37cbf4f38e37) 与 [v0.4.42](https://github.com/certimate-go/certimate/tree/f887514da6531a1a2a2a910dd8e2773dba00e9a2) 两个源码归档，逐路径核对当前工作区。GitHub 记录 55 次提交、132 项文件变更，其中一次 BytePlus 文件改名涉及两个路径。统一 CRLF 和 LF 后，133 个路径中有 32 个与新版一致、28 个与旧版一致、37 个与两版均不同、36 个为本地没有的上游新增文件。缺失的新文件包含测试、图标和可选服务商。文件状态只描述内容差异，功能判断另外核对了本地拆分出的文件。

本地没有 Git 历史，0.4.36 取自应用版本常量。此次执行的前端测试 24 项全部通过。以上后端结论来自源码对比，未运行 Go 回归、真实 SSH、CA 或云端部署，也未读取业务数据库。上述验收条件用于后续合并。

## 附录 · 上游 132 项文件变更逐项处理建议

下表合并显示一次重命名的两个路径。路径相对于项目根目录。

| 路径 | 本地状态 | 建议 |
|---|---|---|
| `.github/scripts/golint/main.go` | 上游新增，本地无 | 按需引入 Go 规范检查 |
| `.github/scripts/golint/main_test.go` | 上游新增，本地无 | 按需引入 Go 规范检查 |
| `.github/workflows/gh_issue_manager.yml` | 与新版一致 | 已一致 |
| `.github/workflows/gh_issue_needs_info_check.yml` | 与新版一致 | 已一致 |
| `.github/workflows/gh_issue_translate.yml` | 与新版一致 | 已一致 |
| `.github/workflows/gh_pr_check.yml` | 两版均不同 | 保留 OpsNote 构建和品牌 |
| `.github/workflows/release.yml` | 两版均不同 | 保留 OpsNote 构建和品牌 |
| `Makefile` | 与旧版一致 | 按需引入 Go 规范检查 |
| `README.md` | 两版均不同 | 保留 OpsNote 构建和品牌 |
| `README_zh.md` | 两版均不同 | 保留 OpsNote 构建和品牌 |
| `go.mod` | 两版均不同 | 仅同步所需依赖 |
| `go.sum` | 两版均不同 | 仅同步所需依赖 |
| `internal/app/app.go` | 两版均不同 | 保留 OpsNote 构建和品牌 |
| `internal/certacme/account.go` | 与旧版一致 | 新账户算法按兼容性调整 |
| `internal/certacme/certifiers/sp_anyns.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `internal/certacme/certifiers/sp_cloudns.go` | 与旧版一致 | 按需支持 ClouDNS 子用户 |
| `internal/certacme/certifiers/sp_godaddy.go` | 与旧版一致 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `internal/certacme/certifiers/sp_ssh.go` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `internal/certmgmt/deployers/sp_bitiful.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `internal/certmgmt/deployers/sp_ssh.go` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `internal/certmgmt/deployers/sp_ucloud_ualb.go` | 与新版一致 | 已一致 |
| `internal/certmgmt/deployers/sp_ucloud_ucdn.go` | 与新版一致 | 已一致 |
| `internal/certmgmt/deployers/sp_ucloud_uclb.go` | 与新版一致 | 已一致 |
| `internal/certmgmt/deployers/sp_ucloud_uewaf.go` | 与新版一致 | 已一致 |
| `internal/certmgmt/deployers/sp_ucloud_upathx.go` | 与新版一致 | 已一致 |
| `internal/certmgmt/deployers/sp_ucloud_us3.go` | 与新版一致 | 已一致 |
| `internal/domain/access.go` | 两版均不同 | 保留扁平 SSH 字段，适配解码测试 |
| `internal/domain/access_test.go` | 上游新增，本地无 | 保留扁平 SSH 字段，适配解码测试 |
| `internal/domain/provider.go` | 与旧版一致 | 修复递归和补测试 |
| `internal/domain/provider_test.go` | 上游新增，本地无 | 修复递归和补测试 |
| `internal/domain/workflow.go` | 两版均不同 | 区分新旧算法默认值，保留 TLS 校验 |
| `internal/tools/ssh/auth.go` | 与旧版一致 | 保留指纹、跳板机与资产关联 |
| `internal/tools/ssh/client.go` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `internal/tools/ssh/config.go` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `internal/tools/ssh/hostkey.go` | 上游新增，本地无 | 保留指纹、跳板机与资产关联 |
| `internal/workflow/engine/executor_bizupload.go` | 两版均不同 | 保留下载限制和日志脱敏，适配测试 |
| `internal/workflow/engine/executor_bizupload_test.go` | 上游新增，本地无 | 保留下载限制和日志脱敏，适配测试 |
| `migrations/1797652800_upgrade_v0.4.41.go` | 上游新增，本地无 | 不直接引入，使用解密后兼容逻辑 |
| `pkg/core/certifier/challengers/dns01/anyns/anyns.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `pkg/core/certifier/challengers/dns01/anyns/consts.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `pkg/core/certifier/challengers/dns01/bunny/bunny.go` | 与旧版一致 | 补限定区域查询和 TXT 清理 |
| `pkg/core/certifier/challengers/dns01/cloudns/cloudns.go` | 与旧版一致 | 按需支持 ClouDNS 子用户 |
| `pkg/core/certifier/challengers/dns01/godaddy/consts.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/core/certifier/challengers/dns01/godaddy/godaddy.go` | 与旧版一致 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/core/certifier/challengers/dns01/godaddy/internal/lego.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/core/certifier/challengers/dns01/rfc2136/rfc2136.go` | 与旧版一致 | 补 TSIG 成对校验 |
| `pkg/core/certifier/challengers/dns01/ucloud/ucloud.go` | 与新版一致 | 已一致 |
| `pkg/core/certifier/challengers/http01/ssh/internal/ssh.go` | 与旧版一致 | 修复丢失指纹和 SCP 选项 |
| `pkg/core/certifier/challengers/http01/ssh/ssh.go` | 两版均不同 | 修复丢失指纹和 SCP 选项 |
| `pkg/core/certmgr/providers-tester/ucloud-ussl/ucloud_ussl_test.go` | 与旧版一致 | 补无序 SAN 比较和测试 |
| `pkg/core/certmgr/providers/byteplus-certcenter/byteplus_certcenter.go` | 与新版一致 | 已一致 |
| `pkg/core/certmgr/providers/cmcccloud-vlb/cmcccloud_vlb.go` | 两版均不同 | 已使用 PoolId，保留本地写法 |
| `pkg/core/certmgr/providers/ucloud-ulb/ucloud_ulb.go` | 与新版一致 | 已一致 |
| `pkg/core/certmgr/providers/ucloud-upathx/ucloud_upathx.go` | 与新版一致 | 已一致 |
| `pkg/core/certmgr/providers/ucloud-ussl/ucloud_ussl.go` | 两版均不同 | 补无序 SAN 比较和测试 |
| `pkg/core/certmgr/providers/volcengine-certcenter/volcengine_certcenter.go` | 与旧版一致 | 按需增加标签 |
| `pkg/core/deployer/providers-tester/bitiful/bitiful_test.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/core/deployer/providers-tester/ssh/ssh_test.go` | 与旧版一致 | 保留指纹、跳板机与资产关联 |
| `pkg/core/deployer/providers/bitiful/bitiful.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/core/deployer/providers/bitiful/consts.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/core/deployer/providers/huaweicloud-aad/huaweicloud_aad.go` | 与旧版一致 | 处理 PEM 末尾换行 |
| `pkg/core/deployer/providers/huaweicloud-obs/huaweicloud_obs.go` | 与旧版一致 | 避免重复上传证书链 |
| `pkg/core/deployer/providers/local/local.go` | 两版均不同 | 保留本地分级权限与回滚，复用测试场景 |
| `pkg/core/deployer/providers/local/local_test.go` | 上游新增，本地无 | 保留本地分级权限与回滚，复用测试场景 |
| `pkg/core/deployer/providers/ssh/ssh.go` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `pkg/core/deployer/providers/tencentcloud-ga2/tencentcloud_ga2.go` | 与旧版一致 | 补广州地域 |
| `pkg/core/deployer/providers/tencentcloud-vod/tencentcloud_vod.go` | 与旧版一致 | 按证书筛选域名 |
| `pkg/core/deployer/providers/ucloud-ualb/ucloud_ualb.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/ucloud-ucdn/ucloud_ucdn.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/ucloud-uclb/ucloud_uclb.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/ucloud-uewaf/ucloud_uewaf.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/ucloud-upathx/ucloud_upathx.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/ucloud-us3/ucloud_us3.go` | 与新版一致 | 已一致 |
| `pkg/core/deployer/providers/volcengine-waf/volcengine_waf.go` | 与旧版一致 | 一起合并 WAF 配置保留逻辑 |
| `pkg/core/notifier/providers/email/email.go` | 与旧版一致 | 一起合并邮件格式修复 |
| `pkg/sdk3rd-patched/README.md` | 与新版一致 | 已一致 |
| `pkg/sdk3rd-patched/github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/byteplusquery/build.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd-patched/github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/byteplusquery/unmarshal.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd-patched/github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/byteplusquery/unmarshal_error.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd-patched/github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/response/byteplus_response.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd-patched/github.com/go-acme/lego/v5/providers/dns/anyns/anyns.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `pkg/sdk3rd-patched/github.com/go-acme/lego/v5/providers/dns/anyns/internal/client.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `pkg/sdk3rd-patched/github.com/go-acme/lego/v5/providers/dns/anyns/internal/types.go` | 上游新增，本地无 | 按需接入 AnyNS |
| `pkg/sdk3rd-trimmed/github.com/byteplus-sdk/byteplus-go-sdk-v2/service/certificateservice/api_upload_certificate.go` | 与新版一致 | 本地也已移除 |
| `pkg/sdk3rd-trimmed/github.com/volcengine/volcengine-go-sdk/service/waf/api_list_domain.go` | 与旧版一致 | 一起合并 WAF 配置保留逻辑 |
| `pkg/sdk3rd-trimmed/github.com/volcengine/volcengine-go-sdk/service/waf/api_update_domain.go` | 与旧版一致 | 一起合并 WAF 配置保留逻辑 |
| `pkg/sdk3rd/1panel/client.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd/1panel/signer.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd/1panel/v2/client.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd/1panel/v2/signer.go` | 与新版一致 | 已一致 |
| `pkg/sdk3rd/axisnow/api_list_certificates.go` | 与旧版一致 | 调整 AxisNow 响应解析 |
| `pkg/sdk3rd/bitiful/api_update_cert.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/sdk3rd/bitiful/client.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/sdk3rd/bitiful/options.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/sdk3rd/bitiful/types.go` | 上游新增，本地无 | 按需接入缤纷云 |
| `pkg/sdk3rd/byteplus/certificateservice/api_import_certificate.go` | 与新版一致 | 已一致 |
| 原路径 `pkg/sdk3rd-trimmed/github.com/byteplus-sdk/byteplus-go-sdk-v2/service/certificateservice/service_certificateservice.go`<br>现路径 `pkg/sdk3rd/byteplus/certificateservice/service_certificateservice.go` | 与新版一致 | 文件改名已同步 |
| `pkg/sdk3rd/godaddy/v3/api_create_dns_record.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/sdk3rd/godaddy/v3/api_delete_dns_record.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/sdk3rd/godaddy/v3/client.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/sdk3rd/godaddy/v3/models.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/sdk3rd/godaddy/v3/options.go` | 上游新增，本地无 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `pkg/utils/file/io.go` | 与旧版一致 | 保留本地分级权限与回滚，复用测试场景 |
| `pkg/utils/html/sanitizer.go` | 上游新增，本地无 | 一起合并邮件格式修复 |
| `pkg/utils/html/sanitizer_test.go` | 上游新增，本地无 | 一起合并邮件格式修复 |
| `pkg/utils/maps/marshal.go` | 与旧版一致 | 保留扁平 SSH 字段，适配解码测试 |
| `ui/public/imgs/providers/anyns.svg` | 上游新增，本地无 | 按需接入 AnyNS |
| `ui/public/imgs/providers/bitiful.svg` | 上游新增，本地无 | 按需接入缤纷云 |
| `ui/src/components/access/AccessEditDrawer.tsx` | 两版均不同 | 改进校验失败处理 |
| `ui/src/components/access/forms/AccessConfigFieldsProvider.tsx` | 两版均不同 | 随所选服务商更新 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderAnyns.tsx` | 上游新增，本地无 | 按需接入 AnyNS |
| `ui/src/components/access/forms/AccessConfigFieldsProviderBitiful.tsx` | 上游新增，本地无 | 按需接入缤纷云 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderClouDNS.tsx` | 两版均不同 | 按需支持 ClouDNS 子用户 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderGoDaddy.tsx` | 两版均不同 | 按需支持 GoDaddy PAT，兼容旧授权 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderRFC2136.tsx` | 两版均不同 | 补 TSIG 成对校验 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderSSH.tsx` | 两版均不同 | 保留指纹、跳板机与资产关联 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderUCloud.tsx` | 两版均不同 | 本地已先列公钥 |
| `ui/src/components/access/forms/AccessConfigFieldsProviderWebhook.tsx` | 两版均不同 | 保留本地 Boop |
| `ui/src/components/workflow/designer/forms/BizApplyNodeConfigForm.tsx` | 两版均不同 | 已有 CA 自动选中，按需更新算法提示 |
| `ui/src/components/workflow/designer/forms/BizDeployNodeConfigFieldsProvider.tsx` | 两版均不同 | 随所选服务商更新 |
| `ui/src/components/workflow/designer/forms/BizDeployNodeConfigFieldsProviderBitiful.tsx` | 上游新增，本地无 | 按需接入缤纷云 |
| `ui/src/components/workflow/designer/forms/BizDeployNodeConfigFieldsProviderSSH.tsx` | 两版均不同 | 仅移植飞牛脚本到本地独立模板 |
| `ui/src/components/workflow/designer/forms/BizUploadNodeConfigForm.tsx` | 两版均不同 | 保留下载限制和日志脱敏，适配测试 |
| `ui/src/domain/provider.ts` | 与旧版一致 | 随所选服务商更新 |
| `ui/src/domain/workflow.ts` | 两版均不同 | 区分新旧算法默认值，保留 TLS 校验 |
| `ui/src/i18n/resources/en/nls.access.json` | 两版均不同 | 只补采用功能的翻译 |
| `ui/src/i18n/resources/en/nls.provider.json` | 与旧版一致 | 随所选服务商更新 |
| `ui/src/i18n/resources/en/nls.workflow.nodes.json` | 两版均不同 | 只补采用功能的翻译 |
| `ui/src/i18n/resources/zh/nls.access.json` | 两版均不同 | 只补采用功能的翻译 |
| `ui/src/i18n/resources/zh/nls.provider.json` | 与旧版一致 | 随所选服务商更新 |
| `ui/src/i18n/resources/zh/nls.workflow.nodes.json` | 两版均不同 | 只补采用功能的翻译 |
| `ui/src/pages/accesses/AccessNew.tsx` | 两版均不同 | 改进校验失败处理 |
