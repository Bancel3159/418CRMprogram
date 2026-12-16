# 部署文档

> 按 2026-12-16 实际跑通的流程写的。命令都能直接复制执行。

## 1. 环境要求

| 组件 | 版本（本机验证过的） | 备注 |
|------|----------------------|------|
| Go | 1.27 | 后端 |
| Node + pnpm | 24 / 12.6 | 三端前端 |
| Rust + Cargo | 1.98 | 桌面端（Tauri 2.x） |
| WebView2 Runtime | Windows 10/11 自带 Edge WebView2 | 桌面端跑起来要它 |
| Docker + Compose | 任意近期版本 | **只跑 PostgreSQL + Redis** |

```powershell
docker compose up -d      # 起 PG(5432) + Redis(6379)
```

## 2. 端口

| 服务 | 端口 | 启动方式 |
|------|------|----------|
| PostgreSQL | 5432 | docker compose |
| Redis | 6379 | docker compose |
| Go 后端 | 8080 | `backend\scripts\dev-start.ps1` |
| Web 端（Vite） | 5273 | `web\scripts\dev-start.ps1` |
| 桌面端 A lead（Vite） | 5274 | `desktop-lead\scripts\dev-start.ps1` |
| 桌面端 B follow（Vite） | 5275 | `desktop-follow\scripts\dev-start.ps1` |

## 3. 起后端

```powershell
cd backend
go build -o bin/server.exe ./cmd/server    # 改了 Go 源码必须重新 build
.\scripts\dev-start.ps1                     # 后台起,日志在 .dev-logs/
```

健康检查：`curl http://127.0.0.1:8080/health`

### 后端配置（`backend/.env`）

| 变量 | 说明 |
|------|------|
| `CRM_SERVER_PORT` / `CRM_SERVER_MODE` | 监听端口 / gin 模式（`debug` / `release`） |
| `CRM_DATABASE_*` | PG 连接（host/port/user/password/dbname/sslmode） |
| `CRM_REDIS_*` | Redis 连接 |
| `CRM_JWT_SECRET` | **生产必须换掉默认值** |
| `CRM_JWT_ACCESS_TTL` / `CRM_JWT_REFRESH_TTL` | 令牌有效期（秒）。当前 86400 / 604800 |
| `CRM_LOG_LEVEL` | 日志级别 |
| `CRM_TURNSTILE_SECRET` | Cloudflare Turnstile 密钥；**留空 = 不校验**（生产要开） |
| `CRM_CORS_ORIGINS` | 跨域白名单，逗号分隔（见下面「生产注意事项」） |
| `CRM_LOGIN_FAIL_LIMIT` / `CRM_LOGIN_IP_FAIL_LIMIT` / `CRM_LOGIN_FAIL_WINDOW` / `CRM_LOGIN_LOCK_MINUTES` | 登录失败限流与锁定 |
| `CRM_SERVER_BASE_URL` | 上传文件返回的**绝对地址前缀**（默认空 = 返回相对路径 `/uploads/...`） |

> `CRM_MINIO_*` 是历史遗留，当前**没用 MinIO**，文件落在 `backend/uploads/`。

### 数据库迁移与种子

```powershell
cd backend
go run ./cmd/migrate/      # 一次性迁移
go run ./cmd/seed/         # 基础种子
go run ./cmd/seed_p7/      # P7 阶段种子
go run ./cmd/seed_p14/     # P14 全链路种子(30 注册 / 55 订单 / 27 跟进)
go run ./cmd/seed_p14/ -clean      # 先清 P14- 前缀数据再生成
go run ./cmd/seed_p14/ -fixusers   # 只修用户(补上级 + 清同名遗留账号)
```

表结构本身是**自动迁移**的：后端启动时 `model.GetAllModels()` 会 `AutoMigrate`，
改了模型字段重启后端就加列（删列不会自动处理）。

## 4. 起前端

```powershell
cd web;            .\scripts\dev-start.ps1   # 5273
cd desktop-lead;   .\scripts\dev-start.ps1   # 5274
cd desktop-follow; .\scripts\dev-start.ps1   # 5275
```

dev 模式三端都走**相对路径** `/api/v1`，由各自 Vite dev server 代理到 `localhost:8080`；
WebSocket 同样走同源代理。

## 5. 打包桌面端生产包

### 5.1 前置：后端地址是构建期变量

打包后的前端是**本地文件**（`http://tauri.localhost`），相对路径打不到后端，
所以 **必须**在构建时把后端地址编译进去：

```powershell
$env:VITE_API_BASE = 'https://crm.example.com'     # 或用打包脚本的 -ApiBase
```

### 5.2 一条命令打包（推荐）

```powershell
.\scripts\build-release.ps1 -App lead   -ApiBase https://crm.example.com
.\scripts\build-release.ps1 -App follow -ApiBase https://crm.example.com
```

> 本机是 Windows PowerShell 5.1,直接 `.\scripts\xxx.ps1` 调用即可(脚本带 UTF-8 BOM);
> CI 上是 PowerShell 7(`pwsh`),两个版本都能跑。

脚本做的事：校验并写入 `VITE_API_BASE` → 构建前端 → **校验产物里真的带着那个地址**
（防「忘了设变量，出来个连不上后端的包」）→ `cargo build --release --features custom-protocol`
→ 把 exe 复制到 `dist-release\<app>\` → 打印产物路径和大小。

### 5.3 ⚠️ 必须带 `--features custom-protocol`

这是本项目**踩过的最隐蔽的坑**：

> Tauri 判断「dev 还是生产」不是看编译 profile，而是看 **tauri 这个 feature**
> （`tauri/build.rs`：`let dev = !has_feature("custom-protocol")`）。
> 不带它 → `cfg(dev)` 成立 → 窗口照样去连 `tauri.conf.json` 里的 `devUrl`（Vite dev server），
> 前端产物**根本不会被打进 exe** —— 出来的「release 包」在没起 dev server 的机器上就是白屏，
> 而 `cargo build --release` **不会报任何错**。

`cargo tauri build` 会自动带上这个 feature；本机没装 cargo-tauri CLI，所以手动带。
两个桌面的 `Cargo.toml` 里已经加了：

```toml
[features]
custom-protocol = ["tauri/custom-protocol"]
```

**debug 构建不能带** —— 带了 dev 模式就连不上 Vite。

### 5.4 ⚠️ 改了前端必须让 cargo 重新编译

`tauri-build` 的 `cargo:rerun-if-changed` 只跟踪 `tauri.conf.json` 和 `capabilities`，
**不跟踪 `frontendDist` 目录** —— 只重新 `pnpm build` 的话，cargo 认为「没变化」，
不会重新编译，**exe 里还是上一次的前端**（实测：往 `dist/` 里塞了新文件再 build，
exe 里搜不到那个文件）。

打包脚本 `scripts\build-release.ps1` 已经处理：前端构建完之后 `touch` 一下
`src-tauri/tauri.conf.json`，强制 build script 重跑、重新嵌入资源。

手工打包时记得照做：

```powershell
cd src-tauri
(Get-Item tauri.conf.json).LastWriteTime = Get-Date
cargo build --release --features custom-protocol
```

### 5.5 出安装包（MSI / NSIS）

需要 cargo-tauri CLI（没装）：

```powershell
cargo install tauri-cli --version "^2"      # 第一次要编好几分钟
# 之后
.\scripts\build-release.ps1 -App lead -ApiBase https://crm.example.com -Bundle
```

装不上 CLI 也不影响内网分发 —— 直接发 `dist-release\<app>\*.exe` 即可。

### 5.6 Tauri CSP（生产包生效）

`src-tauri/tauri.conf.json` 的 `app.security.csp` 是**编译期烧进 exe**的，改完要重新 `cargo build`：

```
default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline';
img-src 'self' blob: data: http: https:; font-src 'self' data:;
connect-src 'self' ipc: http://ipc.localhost http: https: ws: wss:;
object-src 'none'; base-uri 'self'; form-action 'self'
```

- `script-src` 只给 `'self'`：注入的脚本调不到 Tauri IPC
- `style-src` 给 `'unsafe-inline'`：Naive UI 运行时注入样式
- `connect-src` 放行 http/https/ws/wss：后端地址是构建期变量，运行时才知道
- ⚠️ 必须同时有 `dangerousDisableAssetCspModification: true`，否则 Tauri 注入 nonce 会让
  `'unsafe-inline'` 失效 → 界面变成没样式的裸 HTML（AGENTS.md 6.28 / 7.33）

## 6. 部署 Web 端

```powershell
cd web
pnpm build          # 产物在 web/dist/
```

`web/dist` 是纯静态文件，任意静态服务器都能跑。**注意**：Web 端前端用相对路径 `/api/v1`，
所以静态服务器要把 `/api` 反代到后端 8080（Vite dev server 里的 proxy 就是干这个的）。

## 7. 生产注意事项

| 项 | 要求 |
|----|------|
| CORS 白名单 | `CRM_CORS_ORIGINS` 必须放行：Web 端域名 + `http://tauri.localhost` + `https://tauri.localhost`（打包后的桌面端 origin）|
| 上传地址 | `CRM_SERVER_BASE_URL` 生产**建议填**（比如 `https://crm.example.com`）—— 不填的话上传返回的是相对路径 `/uploads/...`，外部消费方（邮件通知、合作方）拿不到可用地址 |
| 上传目录 | 文件落在 `backend/uploads/`，该目录要挂到后端进程的**可写**路径；多实例部署要共享存储 |
| JWT 密钥 | `CRM_JWT_SECRET` 换掉默认值 |
| Turnstile | 生产填 `CRM_TURNSTILE_SECRET`（留空 = 验证码不校验） |
| 静态资源 | `web/dist` 用 Nginx 之类托管；`/api` 反代到 8080；WebSocket `/ws` 也要反代（带 Upgrade 头）|
| 桌面端后端地址 | `VITE_API_BASE` 指向的后端要能被**客户端机器**访问到（内网地址也要在 `CRM_CORS_ORIGINS` 里）|

## 8. CI

`.github/workflows/ci.yml` 六个 job：`backend` / `web` / `migrate` / `e2e-api` / `e2e-web` / `contracts`。
桌面端的完整 Tauri 端到端（要 cargo + WebView2 + Windows）**CI 跑不了**，用 `contracts` job 的
静态断言兜底；真正的动态验证在本机跑 `scripts\verify-*.js` / `verify-*.ps1`。

## 9. 常用排查

| 现象 | 多半是 |
|------|--------|
| 桌面端白屏，提示拒绝连接 | 改了 `tauri.conf.json` 的 `devUrl` 没重新 `cargo build`（devUrl 是编译期常量）|
| 打包后白屏 / 连不上后端 | 忘了 `--features custom-protocol`，或者没设 `VITE_API_BASE` |
| 打包后 exe 里还是旧界面 | 改了前端没让 cargo 重编（`rerun-if-changed` 不跟踪 `frontendDist`）→ touch 一下 `tauri.conf.json` |
| 打包版拖拽/粘贴上传报「没有文件」或没反应 | 前端写了相对的 `/api/v1/...` → 打包版会打到 `tauri://localhost`，拿回的是 index.html |
| 桌面端界面没样式（裸 HTML） | CSP 的 nonce 问题 —— `dangerousDisableAssetCspModification` 被改掉了（AGENTS.md 7.33）|
| 上传预览裂图 | `/uploads` 是鉴权目录，`<img src>` 不带 token；用带 token 取 blob 的方式（`src/utils/authedFile.ts`）|
| 桌面端 401 后白屏 | 401 不能用 `location.href` 跳登录，要走 Vue Router（AGENTS.md 7.30）|
| 改了 Go 代码不生效 | `dev-start.ps1` 只起 exe，不重新编译；先 `go build -o bin/server.exe ./cmd/server` |

> 补充：自动化测试里用 CDP 的 `DOM.setFileInputFiles` 往桌面端塞文件时，
> WebView2 会以「读不到文件」为由拒绝（`net::ERR_ACCESS_DENIED`）——
> 那是 WebView2 的沙箱不给这个路径授权，**不是应用的问题**；
> 真实用户从系统文件选择器里选文件是有权限的。
> 要在自动化里验证上传，用**内存里的 File**（比如走粘贴事件）而不是磁盘路径。
