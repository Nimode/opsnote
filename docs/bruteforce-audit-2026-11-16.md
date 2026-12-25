# 登录暴力破解与信息访问检查

检查日期：2026-11-16。

修复后状态：两个账号失败保护缺口已修复，普通用户公开注册已关闭。“设置 → 安全设置”提供 IP 白名单配置，按用户要求保持关闭。管理员 MFA 尚未启用，需要先配置真实收信邮箱与 SMTP。

回归验证：账号已有 4 次失败时，16 个有效验证码请求并发提交，只有 1 个进入密码检查，其余 15 个返回 429；失败状态写入数据库，重新创建保护器后仍处于冷却。3000 个未知身份请求不能淘汰真实账号状态。白名单验证覆盖 IPv4、IPv6、可信代理链、伪造转发头和保存时的误封检查。

以下问题描述保留修复前的复现依据；当前实现见 `internal/security/attempts.go`、`login_protection.go` 和 `network.go`。

当前本机后端 8090、开发前端 5173 均只监听 `127.0.0.1`，网络中的其他机器不能直接连接这两个监听地址。本次验证本机源码及持久化配置，未连接 Linux 服务器或公网反向代理。

## 修复前问题及处理结果

### 1. 账号冷却判断与计数更新分离，并发请求可超出失败阈值

证据：账号已有 4 次密码失败时，让 16 个不同客户端 IP 的请求同时通过有效验证码，16 个请求均进入密码检查并返回密码错误，随后账号才处于冷却状态。验证码在隔离测试中由测试代码设置为已知答案，用于单独检查冷却机制。

修复前的处理顺序为检查 `blocked()`、执行 `e.Next()` 检查密码、再调用 `finish()` 更新计数。每个请求准入时都可能看到相同的旧计数。分布式请求可在冷却生效前增加一轮猜测。

已修复：同一管理员最多 1 个在途密码校验，全局最多 4 个；校验前在数据库事务中检查冷却并预占次数，成功、失败及 MFA 分支均释放并发槽。当前按单应用实例部署。

源码：[登录处理](/C:/Users/管理员/Documents/deepseek-harness/default-workspace/certimate-main/internal/security/login_protection.go:30)。

### 2. 失败计数缓存满后，会淘汰仍在冷却中的账号

证据：先让测试账号失败 5 次进入冷却，再插入 2048 个较新的失败身份。两秒后，该账号的 `blocked()` 从 `true` 变为 `false`，缓存仍为 2048 条。当前缓存直接删除最旧条目，不区分是否正在冷却。

攻击条件是能持续提交有效验证码及足量失败身份；同一 IP 的认证限流仍然生效。分布式来源或自动识别验证码会增加利用机会。

已修复：只为真实管理员记录计数，保存在 `_opsnote_login_attempts`；未知身份不创建计数记录，不能挤掉账号冷却状态。服务重启保留账号失败记录。IP 速率限制与图形验证码仍为进程内状态。

源码：[账号计数缓存](/C:/Users/管理员/Documents/deepseek-harness/default-workspace/certimate-main/internal/security/attempts.go:46)。

### 3. 管理员 MFA 尚未启用

当前 `_superusers` 配置：密码登录开启，MFA、邮件 OTP、OAuth2 均关闭；SMTP 未启用。管理员会话最长 28800 秒，即 8 小时。

攻击者如果通过验证码并获得正确管理员密码，即可取得管理员令牌。证书私钥和授权的显式读取接口允许管理员访问，存储加密不会阻止一个已登录的管理员读取这些内容。

修复方案：配置真实管理员邮箱与 SMTP 后开启现有 MFA；公开访问时同时使用 HTTPS 及 VPN 或入口 IP 白名单。验证码用于增加自动化成本，不能作为身份验证的第二因素。[OWASP 认证建议](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)、[OWASP 多因素认证建议](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html)。

源码：[敏感字段按需读取接口](/C:/Users/管理员/Documents/deepseek-harness/default-workspace/certimate-main/internal/security/auth.go:133)。

### 4. 未使用的普通用户注册入口仍开放

修复前 `users.createRule` 为空字符串，普通用户密码登录开启；真实数据中普通用户数量为 0。在隔离实例中，匿名注册并登录普通用户成功，该普通用户访问九个业务及管理接口均返回 403。

已修复：启动时禁止 `users` 公开注册，且当普通用户数量为 0 时关闭其密码登录。

## 已通过的验证

| 检查项 | 实际结果 |
|---|---|
| 首次登录不提交验证码 | 原生认证接口拒绝，已有测试覆盖正确密码也不能跳过验证码 |
| 验证码错误、过期、刷新后重用、跨账号及跨 IP、并发重复提交 | 被拒绝；单个挑战并发消费仅允许一次 |
| 同一 IP 连续认证请求 | 第 11 次返回 429 |
| 同一 IP 获取验证码 | 第 21 次返回 429 |
| 轮换 `X-Forwarded-For` | 当前配置不信任这些头，不能重置限流 |
| 改用集合 ID 调用密码认证 | 不能绕过验证码或同 IP 限流 |
| 顺序提交 5 次有效验证码、错误密码 | 后续请求进入账号冷却 |
| 匿名访问业务、私钥读取、授权读取及后台设置 | 已测试的 13 个接口返回 401 或 403 |
| 直接访问 `/data.db`、`/.secret`、`/backups/` | 返回 404 |
| 无效令牌与 `alg=none` 伪造令牌读取存储信息 | 返回 401 |
| 普通用户读取九个业务及管理接口 | 均返回 403 |
| 数据库及主密钥文件 Windows ACL | 仅运行账号、SYSTEM、Administrators 可访问 |

当前持久化限流配置已启用，没有豁免 IP；认证为每 IP 每分钟 10 次、验证码为每 IP 每分钟 20 次。早期网络中间件先验证连接来源和可信代理链，再重建供原生限流使用的 `X-Forwarded-For`。默认可信代理列表为空，直接使用连接来源 IP。IP 白名单保持关闭；配置方法见 [IP 访问管理](network-access-security.md)。

管理员密码以 bcrypt 保存，当前成本为 10。数据库被盗后的离线猜测不受网页验证码和在线限流约束，因此应使用唯一、随机的长密码并继续保护数据库及备份。新主密钥位于业务数据目录之外。

## 验证材料及状态

- 修复后测试日志：`G:/DevTools/tmp/go/security-fixes-all-tests.log`；相关 Go 模块通过，前端 14 项测试及 TypeScript 检查通过。
- 修复后页面联调：`G:/DevTools/tmp/go/network-settings-browser.mjs`；真实实例状态复核：`G:/DevTools/tmp/go/verify-network-real.mjs`。真实白名单保持关闭，业务记录数与修复前备份一致。
- 已运行安全、业务处理器及资产模块测试，通过。
- 针对并发、缓存淘汰及 IP 限流进行了独立复现；日志：`G:/DevTools/tmp/go/bruteforce-audit-probes.log`。
- 真实服务的匿名及伪造令牌探测：`G:/DevTools/tmp/go/bruteforce-anonymous-probes.json`。
- 隔离普通用户权限检查：`G:/DevTools/tmp/go/bruteforce-role-isolation.json`；测试用户已删除。
- 复现代码留存于 `G:/DevTools/tmp/go/bruteforce_audit_probe_test.go`，不加入常规回归测试，因为其中断言的是本次观察到的缺陷行为。

检查及修复未尝试真实管理员密码，未重新打包程序。验证码采用本地数字图片，用于辅助限制自动化；本次没有评估 OCR 成功率。
