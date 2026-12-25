# 前端源码开发

开发页面：<http://127.0.0.1:5173>。

安全加固后，初始化账号登录将进入强制改密页面。新密码至少 12 位，并包含大小写字母、数字、符号中的三类。管理员令牌使用标签页会话存储，最长有效期 8 小时。密钥配置和备份恢复见 [安全加固](security-hardening.md)。

每次密码登录都需要本地数字图形验证码，填写账号后自动加载图片；2 分钟内有效，点击图片可刷新。后端从首次请求起验证原生认证接口。验证码无需额外环境依赖，源码后端重启后旧图片需刷新。

前端由 Vite 直接加载 `ui/src` 源码。保存侧边栏、页面、组件或样式后，浏览器会自动更新；部分配置文件修改会触发 Vite 重启。

后端继续使用本机 `http://127.0.0.1:8090` 服务，Vite 将 `/api` 请求代理到该地址。开发页面与 8090 使用同一套业务数据，浏览器登录状态按访问地址分别保存。

## 启动

后端 8090 服务运行时，在项目根目录执行：

```powershell
. 'G:/DevTools/config/certimate-env.ps1'
./scripts/windows/start-dev-ui.ps1
```

脚本在后台启动前端，固定监听 `127.0.0.1:5173`；重复执行会复用当前开发进程。日志与进程号保存在 `G:/DevTools/services/opsnote/dev-ui`。

需要在终端查看实时日志时，在 `ui` 目录执行以下命令，运行前先停止已在 5173 端口运行的开发进程：

```powershell
npm run dev -- --host 127.0.0.1 --port 5173 --strictPort
```

Node.js 需要 24 或更高版本，前端依赖使用现有 `ui/node_modules`。此启动方式无需重新生成运行程序或部署包。

## 修改范围

- 侧边栏顺序：`ui/src/pages/ConsoleLayout.tsx` 中的 `menuItems`。
- 页面与组件：`ui/src/pages`、`ui/src/components`。
- 样式与文案：`ui/src` 下的样式文件、`ui/src/i18n/resources`。

当前热更新针对前端。修改 Go 后端代码时，需要单独重启源码后端；已启动的编译版后端不会自动加载 Go 源码变更。

存储位置管理增加后端接口后，开发环境已切换为 `go run` 源码后端。停止旧后端后，可在项目根目录运行 `./scripts/windows/start-dev-backend.ps1` 启动；日志在 `G:/DevTools/services/opsnote/dev-backend`。运行程序和部署包按用户要求保持不变。存储目录配置、迁移及重启说明见 [存储位置管理](storage-management.md)。
