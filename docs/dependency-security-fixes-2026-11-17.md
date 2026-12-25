# 依赖安全修复记录

日期：2026-11-17。

Go 和前端依赖安全扫描均已无命中项。源码开发服务已使用新依赖重启，后端全量回归和前端检查通过。

## Go 工具链与依赖

| 组件 | 修复前 | 修复后 |
| --- | --- | --- |
| Go | 1.25.14 | 1.26.11 |
| `golang.org/x/crypto` | 0.55.0 | 0.59.0 |
| `golang.org/x/net` | 0.58.0 | 0.62.0 |
| `golang.org/x/image` | 0.44.0 | 0.45.0 |
| `github.com/klauspost/compress` | 1.19.2 | 1.20.4 |

同步更新 `x/sys`、`x/sync`、`x/term`、`x/text`、`x/tools` 和 `x/mod`，满足上述依赖之间的版本要求。`go.mod` 的 Go 最低版本调整为 1.26.11，`go.sum` 已重新整理。

原先命中的 18 条符号调用链公告已清除；同时消除了 OpenPGP 旧模块与压缩库的模块级版本告警。对应问题与修复范围可查阅 [Go 标准库公告](https://pkg.go.dev/vuln/GO-2026-6859)、[SSH 公告](https://pkg.go.dev/vuln/GO-2026-6354)、[OpenPGP 公告](https://pkg.go.dev/vuln/GO-2026-5932)、[压缩库公告](https://pkg.go.dev/vuln/GO-2026-6865)。

## 前端依赖

| 组件 | 修复前 | 修复后 |
| --- | --- | --- |
| `js-cookie` | 3.0.5 | 3.0.8 |
| `lodash` | 4.17.21 | 4.18.1 |
| `lodash-es` | 4.17.21 | 4.18.1 |
| `typescript-eslint` | 8.71.2 | 8.73.0 |

完整审计也覆盖开发工具依赖，更新了 `@humanfs/node`、`brace-expansion`、`flatted`、`js-yaml`、`minimatch` 及关联包。锁文件共更新或新增 30 个包条目的版本，`typescript-eslint` 的直接版本要求提高至 `^8.73.0`。

本次安全修复安装临时允许选择未满三天的修复版本。项目 `.npmrc` 继续保留 `ignore-scripts=true` 和 `min-release-age=3`；默认配置下的 `npm ci --dry-run --ignore-scripts` 通过。

## 构建及开发配置

- `Dockerfile`、`Dockerfile_gh` 的 Go 构建镜像统一为 `golang:1.26.11-alpine`。
- GitHub Actions 继续通过 `go-version-file: go.mod` 读取项目工具链版本。
- Windows 源码启动脚本先在指定项目目录解析实际 Go 工具链，再直接启动该工具链的 `go run`，使后台 PID 与当前项目版本对应。
- 部署文档、运维文档和 Linux 环境检查脚本同步版本要求。Go 官方最低要求仍为 Linux 内核 3.2，见 [Go 平台要求](https://go.dev/wiki/MinimumRequirements)。

## 验证结果

| 检查 | 结果 |
| --- | --- |
| `go mod tidy` | 通过 |
| 最终依赖下 `go test -p 2 -count=1 ./...` | 通过，20 个包有通过的测试 |
| `govulncheck v1.9.0` 源码符号扫描 | 0 条模块、包或符号命中；使用 Go 1.26.11，数据库时间为 2026-11-11 |
| `npm audit --json`，包含开发依赖 | 0 项漏洞 |
| `npm ci --dry-run --ignore-scripts` | 通过 |
| 前端测试 | 16 项全部通过 |
| TypeScript、ESLint | 通过 |
| Windows 启动脚本语法检查 | 通过 |
| 重启后运行文件的构建信息 | 确认 Go 1.26.11、crypto 0.59.0、net 0.62.0、image 0.45.0、compress 1.20.4 |
| 源码服务重启 | 后端健康接口正常，前端开发服务正常 |

源码模式继续提供前端热更新。现有运行程序和 Linux 部署包保留原版本，正式部署时需要生成包含本次修复的新包。

## 本机验证材料

`G:/DevTools/tmp/go/` 下保留：

- `dependency-fix-go-test-final.log`
- `dependency-fix-govulncheck-final.json` 及其 `.summary.json`
- `dependency-fix-npm-audit-final.json`
- `dependency-fix-ui-test.log`、`dependency-fix-ui-lint.log`、`dependency-fix-ui-types.log`
- `dependency-fix-npm-ci-check.log`、`dependency-fix-npm-changes.json`
- `dependency-fix-backup.json`

依赖调整前的版本文件保存在 `dependency-fix-before-20261117`；源码服务切换前已生成完整性检查通过的在线数据库快照。
