# 418 CRM 数据中台 — 整体架构

> 本文件描述**当前代码的真实结构**（2026-12-16 按仓库核对）。
> 之前这版是开工前的规划稿（写着 MinIO、Customer/Contract/Payment、Fiber、sqlx…），
> 实际实现已经和它差得很远，以本文件为准。

## 1. 项目定位

面向海外游戏买量的 CRM / 数据中台。三端协同，围绕「**注册（lead）→ 跟进（follow）→ 订单/收入**」这条主线：

| 端 | 角色 | 主要职责 |
|----|------|----------|
| **Web 端**（`web/`） | 主管 / 管理员 | 玩家与订单列表、字段配置中心、系统管理、看板 |
| **桌面端 A**（`desktop-lead/`） | A 部一线员工（前端 GS） | 提交新注册、传截图 |
| **桌面端 B**（`desktop-follow/`） | B 部跟进人员 | 认领注册、跟进、标记付费、流失/激活、实时提醒 |

三端共用**同一套后端 + 同一套数据结构**，代码层不做组件抽象（见 AGENTS.md 6.15）。

## 2. 技术栈

| 层 | 选型 | 说明 |
|----|------|------|
| 后端 | Go 1.22+ / Gin / GORM / PostgreSQL 16 / Redis 7 | REST + WebSocket；GORM 自动迁移 |
| 鉴权 | JWT（access 24h + refresh 7d）+ Cloudflare Turnstile + RBAC 中间件 | 按端白名单登录（`client=lead/follow/web`） |
| Web 前端 | TypeScript + Vue 3 + Vite + Naive UI + Pinia + Vue Router | 端口 5273 |
| 桌面端 | Tauri 2.x + Vue 3 + Naive UI | lead 端口 5274 / follow 端口 5275；各自独立 `src-tauri` |
| 桌面端能力 | global-shortcut / clipboard-manager / dialog / fs / notification | 见各端 `Cargo.toml` |
| 部署 | Docker Compose **只跑 PG + Redis**；Go 服务本地跑 | 前端是静态产物，用 Nginx/任意静态服务器 |

## 3. 目录结构（真实）

```
418CRMprogram/
├── backend/                        # Go 后端
│   ├── cmd/
│   │   ├── server/                 # 主服务入口（含 cron runner、WS hub）
│   │   ├── seed/  seed_p7/  seed_p14/   # 种子数据
│   │   └── migrate/                # 一次性迁移
│   ├── internal/
│   │   ├── api/                    # 路由 + handler（router.go 是路由总表）
│   │   │   └── scope.go            # 数据可见范围的唯一出处
│   │   ├── model/                  # GORM 模型 + 枚举（GetAllModels 自动迁移）
│   │   ├── service/                # 业务逻辑 + cron_runner.go + attribution.go
│   │   ├── storage/upload.go       # 本地文件上传（写盘重试）
│   │   ├── ws/                     # WebSocket Hub
│   │   ├── middleware/             # JWT / RBAC / CORS / 日志
│   │   ├── config/                 # viper + godotenv
│   │   ├── job/                    # （空目录，占位）
│   │   └── repository/             # （空目录，占位；handler 直接用 GORM）
│   ├── pkg/                        # database / jwt / logger / password / response / turnstile / errors
│   ├── migrations/init.sql
│   └── .env                        # 后端配置（已纳入仓库）
│
├── web/                            # Web 端（主管后台），端口 5273
│   └── src/
│       ├── api/modules.ts          # 所有后端接口的类型 + 调用封装
│       ├── views/                  # dashboard/ login/ leads/ orders/ players/ system/
│       ├── components/             # AlertBell / ListViewEditor / ViewSwitcher
│       ├── layouts/ stores/ router/ styles/ config/
│
├── desktop-lead/                   # 桌面端 A，端口 5274
│   └── src/ views: Login/Dashboard/LeadNew/LeadHistory/Settings
│
├── desktop-follow/                 # 桌面端 B，端口 5275
│   └── src/ views: Login/Dashboard/TodayTodo/Leads/Pool/Search/LeadDetail
│
├── shared/types/                   # （空目录，占位；代码层没复用）
│
├── scripts/                        # 跨端验证脚本 + 打包脚本
│   ├── verify-*.ps1 / verify-*.js  # 断言式验证
│   ├── build-release.ps1           # 桌面端 release 打包
│   └── static-server.js
│
├── docs/                           # ARCHITECTURE / API / DATABASE / DEPLOY
│
└── docker-compose.yml              # PG + Redis
```

## 4. 数据流

```
桌面端 A (lead)  ──提交注册──▶  leads 表
                                   │
                          对接池(pending)│ 主管/员工认领
                                   ▼
桌面端 B (follow) ──跟进/付费/流失──▶  leads + lead_follow_records + lead_reminders
                                   ▲
合作方 webhook ──▶ orders 表 ──归属──▶ leads (attribution: attributed / pending / ambiguous)
                                   │
                        看板与营收统计 ◀── orders + leads
```

- **归属**（订单挂到哪个注册）：`internal/service/attribution.go`，两段式 —— 先匹配活跃注册，
  0 命中再退到归档注册（否则归档后历史订单会永远悬空）
- **实时提醒**：follow 端付费订单入库即推 WebSocket（`order.paid` / `order.high_value`），
  阈值存在 `system_configs`（`realtime.high_value_amount`，默认 100）
- **定时任务**：`internal/service/cron_runner.go`（robfig/cron）—— 合作方定时拉取 + P11 每日扫描

## 5. 角色与权限

| 角色 | 可登录端 | 数据范围 |
|------|----------|----------|
| `admin` | web / lead / follow | 全部 |
| `a_manager` / `a_lead` / `a_staff` | web（目前 web 端只有 admin 能登）/ lead | 自己 + （主管递归 / 组长直属）下属 |
| `b_manager` / `b_lead` / `b_staff` | web / follow | 同上，A/B 部隔离 |

- 范围按 `users.superior_id` 树算（`internal/api/scope.go`），**不依赖 `dept_id`**
- `scope=all` 对主管 / 组长**不是**看全公司，只聚合「自己 + 直属下属」
- 登录带 `client`（`lead` / `follow` / `web`），后端按端校验角色

## 6. 核心实体

`users` `departments` `games`（合作方内联）`dicts` `leads` `lead_follow_records` `lead_reminders`
`orders` `partners`（旧表）`list_views` `field_definitions` `lead_extension_fields` `system_configs`
`currencies` `broadcast_templates` `upload_templates` `audit_logs` —— 详见 `docs/DATABASE.md`。

## 7. 接口分层

```
/api/v1/
├── auth/                登录 / 刷新 / 当前用户
├── leads/               注册 CRUD、认领、跟进、强制编辑(force-edit)
├── players/             玩家维度聚合、KPI、导入
├── orders/              订单、导入、webhook 回传
├── stats/               看板与排行
├── games/ dicts/ currencies/ broadcast-templates/   基础数据
├── list-views/ field-definitions/ field-context/     字段与视图配置
├── lead-extension-fields/ system/configs/            扩展字段与系统配置
├── audit/ upload/ upload-templates/ partners/        审计、上传、模板、合作方
└── /uploads/*filepath   鉴权文件下载（挂 JWT）
/ws                      WebSocket（token 走 query）
```

详见 `docs/API.md`。

## 8. 三个容易踩的架构约定

1. **列表列头来自「已保存视图里的 label」**，不是代码字段池的默认名 —— 改代码默认名不生效，
   要在配置中心点「对齐默认显示名」（AGENTS.md 6.10 / 6.17.3）
2. **桌面端 Tauri CSP 是编译期烧进 exe 的** —— 改 `tauri.conf.json` 必须 `cargo build`；
   Windows 桌面端 **dev 模式不套 CSP**（AGENTS.md 6.28 / 7.33）
3. **打包版前端是本地文件（`tauri://localhost`）** —— 必须构建期设 `VITE_API_BASE`，
   否则相对路径打不到后端；后端 `CRM_CORS_ORIGINS` 要放行 `http://tauri.localhost`
   （AGENTS.md 6.16、docs/DEPLOY.md）
