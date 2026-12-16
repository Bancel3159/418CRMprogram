# AGENTS.md — 418 CRM 数据中台 · AI 协作约定

> 给后续接手本项目的 AI 助手(也包括新对话里的自己)准备的导航文件。
> 读完这份文件,你应该能立刻知道:栈是什么、目录怎么分、怎么起服务、有哪些坑别踩、关键架构决策是什么。

---

## 0. 项目一句话

企业 CRM / 数据中台。**三端协同**:web 后台(主管/组长/管理员)+ desktop-lead(前端GS录入注册)+ desktop-follow(维护员跟进)。Go + GORM + PostgreSQL 后端,Tauri 2.x + Vue 3 + Naive UI 前端。

---

## 1. 技术栈(固定,不要轻易换)

| 层 | 技术 |
|----|------|
| 后端 | Go 1.22+ / Gin / GORM / PostgreSQL 16 / Redis 7 |
| 后端鉴权 | JWT(access + refresh)+ Cloudflare Turnstile + RBAC 中间件 |
| 后端日志 | log + 自封装 `pkg/logger` |
| Web 前端 | TypeScript + Vue 3 + Vite + Naive UI + Pinia + Vue Router |
| 桌面端 | Tauri **2.x** + Vue 3 + Naive UI(与 web 共享 design token) |
| 桌面端额外 | `tauri-plugin-global-shortcut`、`tauri-plugin-clipboard-manager`、`tauri-plugin-dialog`、`tauri-plugin-fs`、`global-hotkey = "0.8"` |
| 桌面端系统集成 | `windows-sys = "0.59"`(Win32 DWM API 用于窗口圆角) |
| 部署 | Docker Compose(只跑 PG + Redis,**Go 服务没容器化**) |
| 包管理 | pnpm(web + 两个 desktop) |

> 不要建议换栈。用户多次明确「栈固定」。

---

## 2. 目录结构

```
E:\MyProject\418CRMprogram\
├── backend/                   # Go 后端
│   ├── cmd/
│   │   ├── server/            # 主服务入口
│   │   ├── seed/              # 全量种子
│   │   ├── seed_p7/           # P7 阶段种子
│   │   └── migrate/           # 一次性迁移
│   ├── internal/
│   │   ├── api/               # HTTP handler + 路由
│   │   ├── model/             # GORM 模型 + 枚举
│   │   ├── service/           # 业务逻辑 + cron runner
│   │   ├── config/            # viper + godotenv
│   │   ├── middleware/        # JWT / RBAC / CORS / 日志
│   │   ├── storage/           # 文件上传
│   │   └── ws/                # WebSocket Hub
│   ├── pkg/
│   │   ├── database/          # PG / Redis 连接
│   │   ├── logger/
│   │   └── response/          # 统一响应 {code, message, data}
│   ├── migrations/init.sql    # 一次性建表 + 初始数据
│   ├── scripts/               # dev-start.ps1 / dev-stop.ps1 / verify_*.py
│   ├── bin/server.exe         # cargo build 产物
│   └── .env                   # 后端配置(已纳入项目,不改)
├── web/                       # Web 端(主管后台)
│   ├── src/
│   │   ├── api/modules.ts     # 所有后端 API 类型 + 调用封装
│   │   ├── router/index.ts    # 路由表 + 旧路径重定向
│   │   ├── layouts/MainLayout.vue
│   │   ├── views/system/      # 系统管理页面
│   │   ├── views/leads/       # 注册管理
│   │   └── styles/            # design tokens
│   ├── scripts/dev-start.ps1  # hidden 窗口启 Vite :5273
│   └── scripts/dev-stop.ps1
├── desktop-lead/              # 前端提交
│   ├── src/                   # Vue 前端
│   ├── src-tauri/
│   │   ├── src/lib.rs         # Rust 入口 + 全局快捷键 + DWM 圆角
│   │   ├── tauri.conf.json    # window / bundle / plugin 配置
│   │   └── target/debug/crm-desktop-lead.exe
│   └── scripts/dev-start.ps1 / dev-stop.ps1
├── desktop-follow/            # 后端(同 desktop-lead 结构)
├── scripts/                   # 跨端验证脚本(2026-10-29 新增)
│   ├── verify-window-controls.ps1  # 桌面端窗口功能端到端验证(拖动/缩放/最小化/最大化/关闭)
│   ├── probe-ipc.js            # Tauri IPC ACL 探针(配 WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS)
│   ├── probe-dom.js            # CDP 量 DOM 几何(#app 位置/热区/滚动容器)
│   ├── shot-window.ps1         # 桌面端窗口截图
│   ├── shot-web-sider.js       # 无头 Chrome 出 web 端侧栏展开/折叠两态截图
│   ├── verify-field-center.js  # P18 字段中心:web 端 6 个页面列头断言 + 截图
│   ├── verify-desktop-field-center.js # P18 字段中心:follow/lead 端回归
│   ├── build-release.ps1       # 桌面端 release 打包(前端 + cargo + 产物校验)
│   ├── verify-desktop-csp.js   # 桌面端 CSP 端到端(响应头 + 页面内探针 + 真登录)
│   └── csp-probe.js            # CSP 页面内同源探针(eval / 内联脚本 / 内联样式 / blob 图)
├── shared/                    # 三端共享的类型(目前主要是文档/规范,代码复用不多)
├── docs/
│   ├── REQUIREMENTS.md        # 业务需求 + ER 表设计
│   ├── ARCHITECTURE.md        # 整体架构(按真实代码写的,2026-12-16 重写)
│   ├── API.md                 # 接口清单(按 router.go 整理,2026-12-16)
│   ├── DATABASE.md            # 表结构(按 model/*.go 整理,2026-12-16)
│   └── DEPLOY.md              # 部署 + 打包(2026-12-16)
├── docker-compose.yml         # PG + Redis(Go 服务不在这里)
└── .env                       # docker-compose 用的环境变量(端口/密码)
```

---

## 3. 沟通与代码风格

### 用户偏好
- **语言**:界面/对话中文为主,代码注释英文 OK,变量名英文
- **文件位置**:源码放 workspace 目录,**不要**放到 Desktop/Downloads/home
- **错误反馈**:用户**拒绝**只编译过、要求端到端验证(改了后端一定要打接口 + 看 DB 行;改了前端要看实际渲染)
- **禁止表情符号**(2026-10-19 用户明确要求):标题 / 菜单 / 按钮 / 标签 / 提示文案 上**不使用任何 emoji**
  - 菜单直接去图标(`icon: () => h('span','📊')` 这种整段删掉,不是把 emoji 换成别的字符)
  - 箭头符号 `→ ← ↑ ↓ ⟶ ⇒ ↔ ⏱` 同样算 emoji,一起删
  - 编辑符号 `✎ ✕ ✖ ✓ ✗` 一样删
  - 中文文案本身不受影响,只清符号
  - **后端 log 输出里的 `✓ ❌ 🌱` 保留** —— 看日志时快速分辨成败,是调试信息不是 UI

### 命名/格式
- 后端 Go:用 `gorm` tag + json tag,字段命名 snake_case
- 前端 TS:接口用大驼峰 `interface` 导出在 `web/src/api/modules.ts`,路由用 kebab-case
- 桌面端 Rust:`apply_windows_rounded_corners` 这种 `verb_noun` 风格
- 中文文案:`基础信息 / 是否目标 / 提交注册` 这种短词,不写长句

### PowerShell 特殊事项
- PowerShell 默认 GBK,涉及 `.ts` / `.vue` 写中文 → 文件开头加 **UTF-8 BOM**(`﻿`)
- 不要用 `&&`、Bash 风格 heredoc、`sed -i`、用 `&` 拼接命令 → 全用 PowerShell 原生
- pnpm 走 `cmd /c pnpm` 包装(直接 pnpm 在某些脚本环境会偶发挂)

---

## 5. 服务启动(端口 + 命令)

| 服务 | 端口 | 启动方式 |
|------|------|---------|
| PostgreSQL | 5432 | Docker `crm-postgres`(由 docker-compose) |
| Redis | 6379 | Docker `crm-redis` |
| Go 后端 | **8080** | `backend/scripts/dev-start.ps1`(`bin/server.exe`,改 Go 源码需先 `cargo build` … 哦不,Go 直接 `go build -o bin/server.exe ./cmd/server` 即可) |
| Web 端(Vite) | **5273** | `web/scripts/dev-start.ps1`(原 5173,见 7.1.1) |
| desktop-lead(Vite) | **5274** | `desktop-lead/scripts/dev-start.ps1`(原 5174) |
| desktop-lead(Tauri 窗) | — | dev-start 内部启动 `target/debug/crm-desktop-lead.exe` |
| desktop-follow(Vite) | **5275** | `desktop-follow/scripts/dev-start.ps1`(原 5175) |
| desktop-follow(Tauri 窗) | — | 同上 |

**当前 Docker 状态**:PG + Redis 已起(`docker-compose up -d`)。Go 服务**不在 Docker 里**,必须本地启。

**dev-start 脚本风格**(所有端统一):
- `-WindowStyle Hidden` 启子进程(不弹黑框)
- TCP port 探测(`BeginConnect` + `AsyncWaitHandle`),超时退出非零
- 输出日志到 `.dev-logs/{vite,server,tauri}.log` + `.err.log`
- `Start-Process` 起的子进程脱离控制台组,父脚本退出/被杀不影响
- 注意:**不要**在脚本末尾放 `while ($true) { Start-Sleep 60 }` 这种长驻循环,会被超时机制误杀;脚本验证完成就 `exit 0`
- 杀端口占用用 `Get-NetTCPConnection -LocalPort <port>`,不要用 `$pid` 这个保留变量,改名 `$procId`

### 用户名 / 密码(测试用)

| 账号 | 密码 | 角色 | 层级 |
|------|------|------|------|
| admin | admin123 | 管理员 | 跨全部 |
| beike | test123 | A 部前端GS(a_lead) | 直属下属:晴天/饼干 |
| xingdong | test123 | A 部主管(a_manager) | 兴东 ← 贝壳 |
| qingtian / qingdou | test123 | A 部员工(a_staff) | 兴东 → 晴天 → 贝壳 |
| **p14_wangguan** | test123 | B 部主管(b_manager) | 小关 → 宁川 → 果圆 |
| **p14_ningchuan** | test123 | B 部组长(b_lead) | 宁川 → 果圆 |
| **p14_guoyuan** | test123 | B 部员工(b_staff) | 果圆 |
| 等等 | — | — | 详见 DB `users` 表 |

> P14 账号由 `backend/cmd/seed_p14` 生成(`go run ./cmd/seed_p14/`)。**按端登录**要带 `client`:`follow` / `lead` / `web`,角色不匹配直接拒登。
> ⚠️ 历史遗留的同名账号(`ningchuan_legacy` / `xigndongg_legacy`)**已停用**,登不进去 —— 见 7.14。
> ⚠️ **web 端(client=web)自 2026-11-04 起只有 admin 能登**,主管 / 组长 / 员工一律拒登 —— 见 6.17.1。

**演示游戏**:`TWD` / `GGW` / `TEST`(TEST 配了 webhook partner,带 HMAC)。

---

## 6. 关键架构决策(踩出来的,别再改回去)

### 6.1 用户管理:上下级 vs 部门

- DB 表 `users` 加了 `superior_id *uint`(自关联,谁是我的直属上级)
- `dept_id` / `group_id` 保留在 DB 但**前端不再展示**,JWT 还在拿
- 权限三层:**admin > 主管(同部门)> 组长(仅直属下属 `superior_id == actorID`)**
- 不允许跨级查看
- `scope=all` 对主管/组长**不开放全部**,只聚合「自己 + 直属下属」;admin 保留全体 A 部
- 文件:`backend/internal/model/user.go`、`backend/internal/api/{user,stats_mine,stats_team}.go`

### 6.2 字典简化

- `dict_category` 砍到只剩 `channel`(用户明确指示)
- 移除:`country` / `community` / `region` / `follow_type`
- 字典分类只用来给 lead 表单的下拉选项供源
- 文件:`backend/internal/model/dict.go`、`backend/internal/api/dict.go`、`web/src/views/system/Dicts.vue`

### 6.3 扩展字段联动

- `lead_extension_fields.type = 'select'` 支持:**自定义 JSON 数组** 或 **引用字典分类(`dict_category`)**
- 引用时后端实时把字典条目塞到响应里的 `options` 字段,前端不用再二次请求
- 引用字典分类只允许 `channel`
- 文件:`backend/internal/model/lead_extension_field.go`、`backend/internal/api/extension_field.go`、`web/src/views/system/ExtensionFields.vue`

### 6.4 菜单重组(单页面 + tabs)

- **配置中心** = 单页 `ConfigCenter.vue`,tabs 嵌入 `Dicts` + `ExtensionFields`
- **游戏管理** = 单页 `GamesCenter.vue`,tabs:游戏列表 + 订单上传模板(原 `合作方管理` tab 删了)
- **游戏列表** `Games.vue` 内嵌「数据回传」(webhook / API 拉取)分组,sheet 全展开
- 人设库:已删除(2025-10-02)—— DB `personas` 表也 DROP 了
- 合作方管理:完全内联到 Game CRUD,`Partners.vue` + `partnerApi` 删除
- 广播模板:从独立菜单移到 `注册对接池(Pool.vue)` 的 tabs 里,admin 可见
- 文件:`web/src/router/index.ts`、`web/src/layouts/MainLayout.vue`、`web/src/views/system/*.vue`、`web/src/views/leads/Pool.vue`

### 6.5 合作方内联到 Game

- `games` 表加 `partner_type *string` + `partner_config JSONB` + `partner_enabled bool`(计算字段)
- `partner_type` ∈ `{webhook, api, none}`,webhook 时 `partner_config` 存 `hmac_secret` + `field_mappings`
- webhook 入口 `/api/v1/orders/webhook/:code` 查 `games WHERE code=? AND partner_type='webhook'`,不再查 `partners` 表
- 旧的 `partners` / `partner_type` 表保留但前端不再用
- 文件:`backend/internal/model/game.go`、`backend/internal/api/{game,webhook}.go`

### 6.6 Lead 端快捷键:自由录制

- 前端 `Settings.vue` 用户按键组合 → 字符串(`Ctrl+\`` / `Ctrl+Shift+K` …)
- 存 localStorage `lead_hotkey_combo`,默认值 `Ctrl+\``
- `invoke('set_window_shortcut', { combo })` → Rust `parse_shortcut()` → `global-shortcut` crate
- Rust 强制**至少 1 个修饰键**(防误触)
- 接收 `disabled` / `none` / `""` 表示注销
- 文件:`desktop-lead/src/{App.vue,views/Settings.vue}`、`desktop-lead/src-tauri/src/lib.rs`、`desktop-lead/src-tauri/Cargo.toml`

### 6.6.1 JWT TTL(三端统一)

| 配置 | 含义 | 当前值 |
|------|------|--------|
| `CRM_JWT_ACCESS_TTL` | access token 有效期 | **86400s = 24h**(2026-10-03 改) |
| `CRM_JWT_REFRESH_TTL` | refresh token 有效期 | 604800s = 7d |

- 三端共用同一份 JWT 配置(web / lead / follow),改 `.env` 全端生效
- **三端当前都没有自动 refresh 逻辑** — `refresh_token` 存在 localStorage / store,但前端 401 拦截器直接清掉跳登录页,从来不主动调 `/auth/refresh`
- 因此 access 过期 = 立即被踢;refresh_token 仅在用户主动重新登录时被后端校验
- 如果想要"7 天内永不踢出",需要前端在 401 时主动调 `/auth/refresh` 续 access(暂未做)
- 文件:`backend/.env`、`backend/internal/config/config.go`

### 6.7 桌面端窗口圆角(DWM API)+ 自定义窗口栏

- `tauri.conf.json`:`decorations:false + transparent:true + shadow:false`
- OS 窗口**用 DWM API** `DwmSetWindowAttribute(DWMWA_WINDOW_CORNER_PREFERENCE = DWMWCP_ROUND)` 强制圆角
- 前端 `#app { border-radius:14px; overflow:hidden; transform:translateZ(0); }`(transform 让 #app 成为 fixed 子元素的 containing block,这样 overflow 才能裁剪 WindowControls)
- **窗口本体(画布)必须透明,`#app` 内缩 14px 露出一圈,投影画在这一圈里** —— 这才是真正落在窗口**外侧**的阴影,见 7.19
- `WindowControls.vue` 关闭按钮 `border-radius: 0 14px 0 0` 同步窗角
- **两端都有 `WindowControls.vue`**(lead / follow 各一份,内容基本一致):
  - lead 端挂在 `src/App.vue`(全局),follow 端同样挂在 `src/App.vue`(2026-10-29 从 MainLayout 提到 App.vue,这样登录页也有窗口控件)
  - follow 端主界面 header 兼作拖拽区:`data-tauri-drag-region="deep"`
  - lead 端顶部 28px 蓝色拖拽条:`data-tauri-drag-region="deep"`,`.resize-top` 用 `z-index:9999` 盖住拖拽条,否则顶部 6px 永远只能拖不能缩
- header 右侧留白 = 窗口控件宽度 + 18px:lead `padding: 0 126px 0 18px`(3×36),follow `padding: 0 106px 0 16px`(3×34)
- 最大化时:`WindowControls` 把 `document.documentElement.dataset.maximized` 置 `1`,CSS 里 `html[data-maximized="1"] #app { inset:0; border-radius:0; box-shadow:none }` 铺满整屏
- ⚠️ **自定义窗口栏的所有动作都走 Tauri IPC,必须开 ACL 权限** —— 见 7.18,这是 2026-10-29 排查出来的真凶
- ⚠️ **resize 热区的方法名是 `startResizeDragging`,不是 `startResize`** —— 见 7.19
- 验证:`scripts\verify-window-controls.ps1 -App lead|follow`(真点按钮 + 模拟拖拽 + 模拟缩放 + 断言窗口原生状态)

### 6.8 删了的东西(回收站可恢复,别再加回来)

- `web/src/views/system/Personas.vue`(人设库)
- `web/src/views/system/Partners.vue`(合作方)
- `web/src/views/leads/List.vue`(注册管理改 LeadsCenter + Pool Panel)
- `web/src/views/leads/Pool.vue`(同上)
- `backend/internal/api/persona.go`
- `backend/internal/model/persona.go`
- DB `personas` 表(DROP TABLE)

### 6.9 注册管理 = 三 tabs 单页

```
/leads                  → LeadsCenter.vue (三 tabs 外框)
├── tab1 注册列表         → ListPanel.vue   (原 List.vue 抽离)
├── tab2 注册对接池           → PoolPanel.vue   (原 Pool.vue「注册对接池」tab 抽离)
└── tab3 广播模板         → BroadcastPanel.vue (复用 BroadcastTemplates.vue,admin only)

旧链接 /pool → 重定向 /leads?tab=pool
菜单里「注册对接池」独立菜单项已去掉
```

### 6.10 列表字段可配置(P10 多维表视图机制)

类比 WPS 多维表:同一份数据源(玩家 / 订单)可配置多个视图,每个视图独立选择/排列字段。后端数据模型支持多视图,**MVP 阶段 UI 只编辑每个 entity 的「默认视图」**(每个 entity 一个 is_system + is_default 的记录)。

- DB:`list_views` 表(`model.GetAllModels()` 自动迁移)
- 数据模型:`id, entity_type('player'|'order'), name, is_default, is_system, fields(JSONB), created_by, created_at, updated_at, deleted_at`
- 字段配置结构:`{code, label, source, width, align, formatter}`
- API:
  - `GET /api/v1/list-views?entity_type=X[&is_default=true]` — 默认视图完整 fields(任何登录用户可读,列表页用)
  - `GET /api/v1/list-views/:id` — 单视图
  - `GET /api/v1/list-views/available-fields?entity_type=X` — 字段池(含 extension / raw_payload 动态字段)
  - `POST/PUT/DELETE /api/v1/list-views/...` — admin CRUD
- UI:
  - 配置中心 4 tabs(字典/扩展字段/**玩家列表字段配置**/**订单列表字段配置**)
  - 「玩家列表字段配置」「订单列表字段配置」共用 `web/src/components/ListViewEditor.vue`
  - 字段池按 source 分组(前端提交/聚合/时间/后端跟进/订单聚合/自定义扩展等)
  - 已配置字段支持 ↑↓ 排序、✎ 编辑(显示名/列宽/对齐/formatter)、✕ 移除
  - 顶部「保存」+「放弃改动」,有 dirty 标记
- 列表页消费:Players.vue / orders/List.vue 启动时拉默认视图,`computed` 动态构建 `columns`,formatter 派发(tag / money / datetime / number / user_list 等)
- 种子:cmd/seed 启动时若发现 player/order 默认视图不存在则创建(11 字段,继承旧的写死列宽)
- 字段池覆盖:
  - player:lead_basic(9) + lead_aggregation(3) + lead_time(2) + follow_record(4) + order_summary(5) + extension.*(动态)
  - order:order_core(11) + order_time(4) + lead_joined(7) + order_meta(4) + raw_payload.*(动态)
  - follow_player:后端「我的玩家」独立配置,见 6.17.2
- ⚠️ **列表列头用「已保存视图里的 label」,不是代码字段池的默认名** —— 改代码里的默认名不会自动生效,要在配置中心点「对齐默认显示名」,见 6.17.3

### 6.11 follow 端实时通知(P12 订单 / 玩家激活)

需求 3:follow 端特殊实时提醒 —— 付费订单入库即时推 + 充值 ≥ 阈值的高额订单独立 event。

**后端**
- `system_configs` 加 2 个 key(常量在 `model/system_config.go`):
  - `realtime.high_value_amount` 默认 `100`(元,`>=` 视为高额)
  - `realtime.enabled` 默认 `true`(`"false"` 一键停推所有 realtime 推送,异常时紧急开关)
- 启动 `service.EnsureRealtimeDefaults(db)` 写默认值;`service.LoadRealtimeConfig(db)` 每次 webhook 实时读(改完下次推送立即生效,不需要重启进程)
- `webhook.go` 在 status=paid 订单入库(`isNew`)后:
  - 推 `order.paid` 或 `order.high_value`(按阈值二选一)到 `follow:realtime` channel
  - 可选字段 `player_last_active_at`(RFC3339):携带则调 `service.UpdateLeadActiveTime` 更新活跃时间 + 若 is_lost 则自动 mark-active
- `ws.Hub.BroadcastToFollowRoles(channel, msgType, event, data)`:循环调 `BroadcastToRole` 3 次(`b_manager` / `b_lead` / `b_staff`);**admin 不收**(他走 web 端全局订单列表)
- WS 连接时 follow 角色自动订阅 channel `follow:realtime`(在 `api/lead.go` 的 wsConnect 里按 `isFollowRole(claims.Role)` 加)
- `POST /api/v1/players/:player_id/active` 单独端点(任意登录用户可调):
  - Body:`{ game_id 必填, event_time 可选, source 'manual'|'webhook'|'api' }`
  - 行为:`UpdateLeadActiveTime` + 推 `player.react` 事件到 follow 角色(供手动标记 / 合作方推)
- API:`GET|PUT /api/v1/system/configs/realtime`(GET 任意登录用户可读,PUT 仅 admin)
- 文件:`backend/internal/model/system_config.go`、`backend/internal/service/realtime.go`、`backend/internal/ws/hub.go`、`backend/internal/api/{webhook,follow_active,system_config,router}.go`

**前端**
- `stores/ws.ts`:`RealtimeNotification[]` 队列(上限 20)+ `unreadCount` + localStorage 持久化(key `realtime_notifications_v1`)+ `markAllRead` / `clearAll`;`pushRealtimeNotification` 收到 `follow:realtime` 事件时构造通知项 + 触发 `fireTauriSystemNotification`(见 6.12)
- `components/NotificationBell.vue`:n-badge 数字(>0 才显示)+ 下拉面板(标题 / 正文 / 相对时间)+ 高额项左边框(`border-left: 3px solid #f59e0b`);未读项淡蓝底;点击跳对应详情页
- `MainLayout.vue`:`order.high_value` → 8s 黄色 warning toast;`player.react && was_lost` → 6s 绿色 success toast;两个 toast 点击都跳详情
- `LeadDetail.vue`:watch `wsStore.lastMessage`,命中当前 lead 时自动 `loadDetail()`(不重复弹 toast)
- ⚠️ follow 端详情路由是 `/leads/:id`(不是 `/lead/:id`),通知项的 `link` 字段要写对
- 文件:`desktop-follow/src/stores/ws.ts`、`desktop-follow/src/components/NotificationBell.vue`、`desktop-follow/src/layouts/MainLayout.vue`、`desktop-follow/src/views/LeadDetail.vue`

**消息 payload 形态**
```json
{
  "type": "alert", "channel": "follow:realtime", "event": "order.high_value",
  "data": {
    "order_id": 37, "order_no": "WH-RT-005", "amount": 250,
    "player_id": "wh_test_player_b", "game_id": 4, "game_code": "TEST",
    "lead_id": 9, "claimed_by": null, "claimed_by_name": null,
    "high_value": true, "high_value_threshold": 100
  }
}
```

### 6.12 follow 端 Tauri 系统通知(P12.5 任务栏闪 + 系统 toast)

需求:像微信 / QQ 一样 —— 任务栏窗口变黄、图标闪、弹系统 toast。**仅 Tauri 桌面端生效**(crm-desktop-follow.exe);浏览器 / 纯 WebView 走 6.11 的顶部铃铛即可,不申请 Web Notification 授权。

**Tauri Rust**(`desktop-follow/src-tauri/`)
- `Cargo.toml` 加 `tauri-plugin-notification = "2"` + 平台限定 `windows-sys = { version = "0.59", features = ["Win32_UI_WindowsAndMessaging", "Win32_Foundation"] }`
- `run()` 里 `.plugin(tauri_plugin_notification::init())`
- command `flash_window(window: WebviewWindow, on: bool)`:
  - Win32 `FlashWindowEx` + `FLASHW_TRAY | FLASHW_TIMERNOFG`(闪任务栏,且即使窗口已获焦也继续闪)
  - `uCount = 0` → 由系统控制闪烁直到窗口前台化
- command `show_toast(app, title, body)`:`app.notification().builder().title().body().show()`(Win10/11 走 Action Center)
- `capabilities/default.json` 加 `"notification:default"` 权限
- 文件:`Cargo.toml`、`src/lib.rs`、`capabilities/default.json`

**前端(JS)**(在 `stores/ws.ts` 的 `fireTauriSystemNotification`)
- `isTauri()`:`typeof window !== 'undefined' && !!(window as any).__TAURI_INTERNALS__`
- 收到 realtime 事件 → `invoke('flash_window', { on: true })` + `invoke('plugin:notification|notify', { options: { title, body } })`
- 10 秒后自动 `invoke('flash_window', { on: false })` 强制停止(防止窗口离开前台时无限闪)

**触发范围**:`order.paid` / `order.high_value` / `player.react` **全事件都闪 + toast**(用户 2026-10-04 拍板;若后续觉得吵,收敛到仅 `order.high_value` 即可,改 `pushRealtimeNotification` 的调用点)

### 6.13 玩家全字段强制编辑(P13 玩家流转 / 数据调整)

需求:后期要流转玩家或调整数据时,需要能改**所有字段**,包括常规业务流程不允许动的那些(改游戏、改前端GS、改维护员、改状态机、改付费标记、改流失状态)。

**核心决策**
- **入口**:web 端玩家列表新增「操作」列(固定右侧),仅 admin 可见(`userStore.isAdmin`)
- **定位方式**:`player_id` 是唯一主键(同一玩家进不同游戏 ID 也不同),列表接口返回 `latest_lead_id`,前端直接用它打开编辑弹窗
- **权限**:路由级 `middleware.RequireAdmin()`,非 admin 调接口直接 403
- **审计**:每次编辑写 `audit_logs`(action=`update`, target_type=`lead`, extension 里带 `force_edit: true` + `changed_fields` 精确 diff)

**后端**(`backend/internal/api/lead_force_edit.go`)
- `PUT /api/v1/leads/:id/force-edit`
- `ForceEditReq` 所有字段都是 `*T` 指针 —— **nil = 本次不改**,这样能区分「不改」和「改成零值」
- **开放**:game_id / creator_id / claimed_by / released_by / channel / status / player_id / player_username / player_game_name / region / player_country / player_age / is_target / community / token_code / screenshots / remark / extension / paid_mark / is_lost / lost_reason / reactivated_at / last_player_active_at / 各 `_at` 时间字段
- **不开放**:created_at / updated_at / deleted_at / paid_auto / is_paid(系统生成)
- **仍保留的基本校验**(防止脏数据):游戏必须存在、status/is_target 枚举合法、player_age 0-150
- `diffLeadFields(before, after)` 逐字段比对,只把**真正变化的**字段名写进审计
- **派生字段约定**:`lost_at` 和 `paid_marked_at` 由后端自动维护(`is_lost` 变 true 时写 now;`paid_mark` 变更时写 now/置 NULL),**不进 diff 列表**

**前端**
- `web/src/views/players/PlayerEditDrawer.vue`:720px 右侧抽屉,分 4 组(归属与流转 / 核心业务字段 / 付费与流失状态 / 扩展字段 JSON),底部实时显示「本次将修改的字段 (N)」tag,提交前弹二次确认
- `web/src/views/players/Players.vue`:`dynamicColumns` computed 里判断 `userStore.isAdmin` 才 push 操作列
- `web/src/api/modules.ts`:`leadApi.forceEdit(id, data)`
- ⚠️ **前端 diff 必须排除派生字段**:表单里没有 `lost_at` / `paid_marked_at` 的输入控件,如果直接按字段名遍历比较,会因为 `undefined` != 原值而误报成「已修改」,导致按钮显示"保存修改(2)"但实际提交 0 个字段。用 `DERIVED_FIELDS` Set 显式排除

### 6.14 P14 全链路种子 + 数据通路修复

**背景**:原数据太薄(9 注册 / 30 订单),follow 端准备复用 web 端逻辑时,大量边界分支没被覆盖 —— 每改一个字段就得手工造数据,效率极低。

**新增 `backend/cmd/seed_p14/main.go`**
- 10 个场景 × 3 个玩家 = 30 注册,覆盖完整生命周期:
  L1 新注册未认领 / L2 已对接未跟进 / L3 已跟进已付费 / L4 付费即将离线 /
  L5 付费已离线流失 / L6 流失后重新激活 / **L7 已归档 + 历史订单** /
  L8 多渠道多区服 / L9 扩展字段有值 / L10 超长文本特殊字符
- 产出:6 游戏 / 30 注册 / 55 订单 / 27 跟进 / 27 提醒 / 12 流失
- 账号密码统一 `test123`:`p14_wangguan`(B 主管) / `p14_ningchuan`(B 组长) / `p14_guoyuan`(B 员工);A 部 `p14_xingdong` / `p14_qingtian` / `p14_beike`
- 用法:`go run ./cmd/seed_p14/`(追加) / `go run ./cmd/seed_p14/ -clean`(先清 P14- 前缀数据再生成) / `go run ./cmd/seed_p14/ -fixusers`(只修用户:补上级 + 清理同名遗留账号)
- 所有 player_id 带 `P14-` 前缀 —— 方便精准清理,不会误删真实数据
- 用固定随机种子 `20261018` → 每次生成的数据可复现

**修复的 3 个数据通路断点**

1. **归档 lead 的历史订单永久悬空**(`internal/service/attribution.go`)
   - 原逻辑只匹配 `status IN (pending, claimed)`,lead 一旦归档,该玩家所有订单再也绑不上去
   - 后果:收入算不进注册、玩家页订单数显示 0。`VITE_PLAYER_001` 有 12 笔订单全是孤儿
   - 修:两段式匹配 —— 先试活跃注册,0 命中再退到 `archived`(`Order("id DESC").Limit(1)` 取最新一条)
   - 效果:P14 种子 55 笔订单**全部归属,待人工 0**
   - ⚠️ 多条活跃注册命中时仍是 `pending`(历史行为,人工介入),只有 fallback 到 archived 才自动归属

2. **webhook 归属失败告警信息量不足**(`internal/api/webhook.go`)
   - 原来只有 `pending_attribution` 三个字,看不出是「玩家不在任何 lead 里」还是「命中多条」,也不知道 game_id 是不是传错
   - 修:告警带上 `player=xxx game=xxx 命中 lead=N 条`

3. **`lead_reminders` 缺软删字段**(`internal/model/lead_reminder.go`)
   - 注释写着「软删除沿用 gorm.DeletedAt」但字段漏了,误删提醒记录没法恢复
   - 修:补 `DeletedAt` 字段 + DB `ALTER TABLE`
   - ⚠️ **`system_configs` 故意不补**:它是配置表不是业务数据,key 是主键,删了 `EnsureDefaultConfigs` 会重填默认值;加软删反而让主键冲突时旧值复活不了,徒增复杂度

**验证方式**:用 B 部账号登录 follow 端,今日待办 / 我的玩家 / 维护看板三个页面都应该有数据(修复前分别是空 / 9 条 / 0)

### 6.15 follow 端复用 web 端:只复用数据层,不抽组件

**API 覆盖差距**(P14 补完后):web 端 47 个 API 路径 vs follow 端 25 个。
follow 补齐的这几组是复用 web 逻辑时立刻会用到的:

| API | 用途 |
|-----|------|
| playerApi.kpi | 玩家 KPI 卡 |
| playerApi.detail(pid, gid) | 玩家详情(聚合 + leads 时间线 + orders + follow_records);player_id 走 encodeURIComponent |
| orderApi.stats | 订单聚合统计(营收卡) |
| gameApi.list | 游戏下拉(认领 / 编辑 / 筛选) |
| dictApi.categories / dictApi.list | 字典下拉 |

**为什么不做组件抽象**(评估过两处重复,结论都是不值得):

1. **web AlertBell vs follow NotificationBell** —— 两套 WS 机制根本不同:
   - web:组件内自建 
ew WebSocket() + 主动 send({type:'subscribe'})
   - follow:Pinia store 共享连接 + 后端连接时就订阅好
   - 频道也不同(lert:admin vs ollow:realtime)
   - 强行合并要统一连接模型,改动面远大于省下的 6KB

2. **follow LeadDetail vs web PlayerDrawer** —— 定位不同:
   - follow 按 **lead 维度操作**(认领 / 归档 / 标记付费 / 写跟进 / 跟进历史)
   - web 按 **player 维度只读浏览**
   - 合起来会把 follow 的操作按钮塞进 web 的只读视图

**结论**:shared/ 继续保持占位(代码 0 复用)。三端共用同一套后端 + 同一套数据结构,这层复用已经够了;组件层强行抽象反而制造耦合。

### 6.16 follow 端补齐(P15)+ 数据权限分层落地

**背景**:2026-10-25 排查 follow 端欠账,分三批补齐(2026-10-29 完成)。

**第一批(纯前端)**
- 铃铛 / 告警图标:2026-10-19 去 emoji 时把图标字符删成了空 span,改为**内联 SVG**(两端都没装图标库,不引新依赖)
- follow 端接游戏 / 渠道筛选:后端 `leadList` 补 `channel` 参数(注意 `lead.channel` 存的是 dict 的 **code**,不是 label)
- follow 端「我的玩家」从 lead 维度改成**玩家维度**(`playerApi.list`),同时接 P10 `list_views` 动态列(`entity_type=player` 的 default 视图)
- LeadDetail 加「玩家档案」卡片:聚合 + 充值记录(`playerApi.detail`,与 web 端 PlayerDrawer 同接口)

**第二批(后端为主)**

- **新增 `backend/internal/api/scope.go`** —— 可见范围的唯一出处:
  | 函数 | 作用 |
  |------|------|
  | `visibleUserIDs(c)` | admin 不限制;主管=自己+**递归**下属;组长=自己+**直属**下属;员工=自己 |
  | `descendantIDs(actorID, recursive)` | 按 `users.superior_id` 树算(**不依赖 dept_id**,老账号才有 dept_id) |
  | `canAccessLead(c, lead)` | 从自由函数改成方法(原版组长"全部允许",现按范围收紧) |
  | `visibleLeadScope(c)` | 给 orders 等派生表用的"可见 lead"子查询 |
- `orderStats` / `orderList` **补 RBAC**(修复前 b_staff 能看到**全公司营收 + A/B 分账**)
  - 未归属(`lead_id IS NULL`)的订单只有 admin 看得见
- `leadRelease` 放开给组长(`canRelease` 改 `IsLead()`)+ 补范围校验(修复前 B 部主管能释放 A 部员工的注册)
- `leadArchive` / `leadUpdate` 改用 `canAccessLead`
- `stats/follow/mine` 加业绩字段:`total_revenue` / `paid_order_count` / `revenue_players` / `arpu` + `revenue_trend`
  - 范围天然锁在 `claimed_by = me`,follow 端营收卡直接用它(不要直接用 `orderStats`)
- **按端角色白名单**:`POST /auth/login` 加 `client` 字段(`lead` / `follow` / `web`),角色不匹配直接拒登
  - follow=admin+b_*;lead=admin+a_*;web=admin+主管+组长
  - follow 端 router 再加 `FOLLOW_ROLES` 兜底(旧 token 直接进也拦)

**第三批**
- **三端地址配置化**:新增 `src/config/api.ts`(`API_BASE_URL` + `buildWsUrl`)
  - dev 不设 `VITE_API_BASE` → 相对路径走 Vite 代理
  - prod 设 `VITE_API_BASE=https://crm.example.com` → HTTP / WS 都用它
  - 修掉两个隐患:follow WS 用 `location.host`(Tauri 打包后变 `tauri.localhost` 直接断)、web WS 写死 `:8080`(上反代就断)
- **follow 端 Tauri 窗口圆角**:`decorations:false + transparent:true + shadow:false` + DWM `DWMWCP_ROUND` + 新建 `WindowControls.vue`(最小化/最大化/关闭 + CSS resize 边缘)
  - header 兼作拖拽区(`data-tauri-drag-region`),交互元素包 `.header-actions { -webkit-app-region: no-drag }`
- follow 端侧栏品牌:只放「**海外**」徽标图标(不再有「后端 / 后端」文字 —— 见 7.20),菜单项配内联 SVG 图标,收纳成 64px 时也能看到图标
- LeadDetail 展示「最后跟进 / 最后活跃」时间

**权限分层实测(2026-10-29)**

| 角色 | 可见 paid 订单 | 可见 leads |
|------|---------------|-----------|
| b_staff 果圆 | 27 笔 / ¥4692.92 | 15(自己) |
| b_lead 宁川 | 41 笔 / ¥7734.86 | 27(自己 12 + 直属下属 15) |
| b_manager 小关 | 41 笔 / ¥7734.86 | 27(递归下属) |
| admin | 69 笔 / ¥11317.47 | 39(全库) |

- 跨级访问:guoyuan 访问 ningchuan 的 lead → **403**;wangguan 访问 → **200**(同部门跨级允许)
- 越权释放 / 归档 → **403**;组长释放自己的 → **成功**

**第四轮(2026-10-29 收尾,端到端验证时挖出来的)**
- **`model.User.SuperiorID` 的 json tag 写错**(`json="superior_id"` 用了等号)→ API 返回的是字段名 `SuperiorID`,前端 `user.superior_id` 永远 undefined(见 7.13)
- **`player` 列表补齐 P10 动态列要的字段**(`backend/internal/api/player.go`):
  | 新字段 | 来源 |
  |------|------|
  | `latest_region` / `latest_channel` | 最新 lead 的 region / channel |
  | `lead_status` | 最新 lead 的 status(pending/claimed/archived) |
  | `is_paid` | `paid_order_count > 0` |
  | `creator_names` / `claimer_names` | 新增 `fillUserNames()` 批量把 ids 映射成花名 |

  修之前 player 默认视图 16 列里有 6 列永远显示「—」(web 端同样中招)
- **follow 端 header 窄视口不再换行**:窗口控件改 `position: fixed`(同 lead 端),header 右侧留 106px,标题 `.header-title{white-space:nowrap}`,WS 文字 `.ws-status{white-space:nowrap}`
- **seed_p14 新增 `-fixusers` 开关**:只修用户(建缺失账号 / 补上级 / 清理同名遗留账号),不动注册订单
  - `cleanupLegacyDuplicates()` 会把「同花名、非 p14_ 前缀、且没有任何注册引用」的账号改名成 `<username>_legacy` 并停用
- **web 端玩家列表点行打不开详情抽屉**(naive-ui 没有 `@row-click`)→ 改用 `:row-props`,见 7.16
- **follow LeadDetail / web PlayerDrawer 的 tab、title 标题里写了 mustache 不插值** → 改成 `:title` / `:tab` 动态绑定,见 7.17

**follow 端渲染实测(2026-10-29,p14_ningchuan / b_lead)**

| 页面 | 结果 |
|------|------|
| 今日待办 | 待处理 10 / 高优先级 5 / 中优先级 0 / 已完成 0,10 张卡片(付费离线 · 付费每日跟进)全部带去跟进按钮 |
| 看板 | 总注册 11 / 待跟进 11 / 已付费 6(转化率 54.5%)/ 已流失 0;业绩 ¥3041.94 / 14 单 / 6 人 / ARPU ¥506.99 + 7 天营收柱状图;跟进规则卡显示阈值与 cron |
| 我的玩家 | 16 列动态列全部有值(区服/渠道/是否付费/最新注册状态/前端GS/后端GS) |
| 玩家档案 | 基本信息(含最后跟进 / 最后活跃)+ 流转记录 + 玩家档案(6 笔订单)+ 写跟进 + 跟进历史 |

---

## 6.17 P16 修 5 个 bug(2026-11-04)

### 6.17.1 web 端改成「只有 admin 能进」

- **后端**(`backend/internal/api/scope.go`):`clientRoleAllowed["web"]` 从 `{admin, a_manager, a_lead, b_manager, b_lead}` 收成 `{admin}`
  - 报错文案:`该账号没有后台权限,请用对应端登录`
  - 员工本来就被拦(白名单里没有 a_staff / b_staff),**主管 / 组长原来能登**,现在一起拦掉
- **前端**(`web/src/router/index.ts`):路由守卫加第二道闸 —— 登录后 `!userStore.isAdmin` → `userStore.logout()` + 跳 `/login?reason=no_permission`
  - 兜底旧 token(后端白名单改了但用户手里还有旧 token)
- **登录页**(`web/src/views/Login.vue`):`reason=no_permission` 时弹提示;登录成功后再判一次 role,非 admin 直接登出
- ⚠️ 主管 / 组长现在只能走 lead / follow 端,web 后台是纯 admin 面板

### 6.17.2 配置中心新增「后端玩家列表字段配置」

- 后端 `list_views.entity_type` 新增 **`follow_player`**(`model.ListViewEntityType`)
  - 字段池:`getFollowPlayerFieldPool()`(与 player 同源,含 extension.* 动态字段)
  - 默认视图种子:`defaultFollowPlayerViewFields()`(16 列,偏维护员视角:区服/渠道/是否付费/最新注册状态/前端GS/后端GS)
  - `seedListViews` 加了一条 spec;**新库跑一次 `go run ./cmd/seed/` 就会建出来**
- web:`web/src/views/system/FollowPlayerViewConfig.vue` + ConfigCenter 第 5 个 tab(`tab=follow-player-view`)
- follow 端:`desktop-follow/src/views/Leads.vue` 读 `follow_player`,**读不到回退 `player`**(老库兼容)

### 6.17.3 「配置中心改了字段名,列表不跟着变」的根因

**根因**:列表列头用的是**已保存视图里的 `label`**,不是代码里字段池的默认 label。
在 Go 代码里改 `playerFieldPoolStatic` 的 label,线上 `list_views.fields` 里的旧 label 不会自动更新 —— 这就是「代码改完还是显示拉新员/认领员」的原因(线上视图是 2026-10-03 存的,label 早就和代码默认名对不上了)。

**修复**(`web/src/components/ListViewEditor.vue`):
- 「已配置字段」表加 **「代码默认名」列**(展示字段池默认 label)
- 工具栏加 **「对齐默认显示名」** 按钮:把所有列的显示名刷成代码默认值(⚠️ 会覆盖手工改过的名字)
- 编辑弹窗里加「恢复默认名」按钮 + 显示当前代码默认名
- `dirty` 比较改成 `normalizeFields()` 归一化后比 —— **不能直接 JSON.stringify**:后端存 jsonb,取回来 key 顺序被 PG 重排(按 key 长度 + 字典序),和前端构造顺序不一致,导致「保存成功后还显示有未保存改动」

**操作约定**:改代码里的字段池默认名 → 到配置中心点「对齐默认显示名」→「保存」→ 列表才生效。

### 6.17.4 玩家列表查询条件 + 年龄

- 「是否有订单」改成 **「是否付费」**(参数 `is_paid`,与 `has_orders` 同义,`is_paid` 优先)
- 新增 **「前端GS」**(`creator_id`)/ **「后端GS」**(`claimed_by`)两个下拉,选项来自 `userApi.options()`,按角色拆 A 部 / B 部
- ⚠️ **顺手修了老 bug**:`has_orders=false` 的子查询原来是**不关联外层行**的 `NOT EXISTS`,只要全库有任意一笔 paid 订单,「无订单」筛选就恒为空 → 改成关联子查询
  - 实测:已付费 23 + 未付费 16 = 总数 39(修之前「无订单」永远是 0)
- 玩家详情抽屉:**去掉「首次 lead / 最后 lead / 最后跟进」那一行**,国家后面加 **「年龄」**
  - 后端 `PlayerSummary` 加 `latest_player_age`(最新 lead 的 `player_age`)
  - `playerDetail` 的头部字段改成取**最新**一条 lead(原来 `First()` 取的是最旧的一条)

### 6.17.5 gameApi.list 的返回结构坑

`GET /api/v1/games` 返回的是 **`{list, total, page, page_size}`**,不是数组。

```ts
// 错(会抛 TypeError,被 catch 吞掉 → 下拉框永远空)
gameOptions.value = (resp.data || []).map(...)
// 对
const list = (resp.data?.list || resp.data || []) as Game[]
```

已修:`web/src/views/orders/Import.vue`(手动导入页)、`web/src/views/orders/List.vue`(订单列表筛选)、`web/src/views/system/UploadTemplates.vue`(订单上传模板管理)。
**新写代码记住**:游戏列表一律 `resp.data?.list || resp.data || []`,并带 `page_size=100`。

### 6.17.6 本轮验证脚本

- `scripts/verify-web-fixes.js` —— web 端 21 项断言(配置中心 / 玩家列表筛选 / 抽屉 / 导入页下拉 / 非 admin 拦截)
- `scripts/verify-follow-view.js` —— follow 端确认用的是 `follow_player` 视图
- `scripts/verify-list-view-sync.js` —— 单独验证「配置中心改显示名 → 列表表头同步」
- 三条脚本都用**无头 Chrome + CDP**,按仓库既有做法:同源 `fetch('/api/v1/auth/login')` 登录后把 token 写 localStorage
- 跑法:先起 Chrome(`--headless=new --remote-debugging-port=9333 --user-data-dir=scripts/.chrome-profile`),再 `node scripts/verify-web-fixes.js`

---

## 6.18 P17 币种注册表 + 玩家上传模板 + 上传模板字段映射全量化(2026-11-05)

### 6.18.1 币种注册表(currencies 表)

**背景**:原来金额到处硬编码 `¥` / `CNY`,换个币种就显示错。

**决定**:新建独立表 `currencies`,**不复用字典表**(dict 没有 symbol 字段,且 6.2 定了字典分类只允许 channel)。

- 表:`code`(PK,ISO 4217 三位码) / `name` / `symbol` / `sort` / `status` / `remark`
- 种子 22 条(CNY 人民币 ¥、USD 美元 $、EUR 欧元 €、JPY 日元 ¥、KRW 韩元 ₩ …)
- `model/currency.go` + `service/currency.go`(`EnsureDefaultCurrencies`,启动时幂等写入)+ `api/currency.go`
- 路由:`GET /api/v1/currencies`(**任何登录用户可读**)/ POST / PUT / DELETE(admin)

**展示规则(全端统一)**:
- **金额一律只显示数字**,不带任何符号
- 货币**单独一列**,由注册表解析出「名称(符号)」,如 `人民币(¥)` / `美元($)`
- 解析不到 code 就退化成显示 code;为空显示 `—`
- 共享工具:`web/src/utils/currency.ts` / `desktop-follow/src/utils/currency.ts`
  (`loadCurrencies` / `currencySymbol` / `currencyName` / `currencyLabel` / `currencyListLabel` / `formatAmount` / `formatAmountWithCurrency`)

**列表视图 formatter**:`currency_tag`(单币种,订单列表用)/ `currency_list`(多币种汇总,玩家列表用)
- 字段池:`order` 视图 `currency`(order_meta)、`player` / `follow_player` 视图 `currencies`(order_summary)

### 6.18.2 后端不再默认人民币

⚠️ **GORM 的坑**:字段带 `default` tag 时,Go 侧零值会被**跳过**交给 DB 默认值 —— 所以 `default:'CNY'` 会让「没传币种」静默变成人民币。

- `model/order.go` / `model/upload_template.go`:`default:'CNY'` → `default:''`
- `service/excel_parser.go` / `api/webhook.go` / `api/partner.go`:币种为空时**留空**,不再兜底 `"CNY"`
- DB 用 `go run ./cmd/migrate/` 同步(实测 AutoMigrate 会把列默认值改成 `''::character varying`)

### 6.18.3 上传模板:entity_type + 全量字段映射

- `upload_templates` 加 `entity_type`(`order` / `player`,default `'order'`),**同一张表**按用途隔离
- 列表接口按 `entity_type` 过滤;`normalizeEntityType()` 归一化(空 = order)
- **`GET /api/v1/upload-templates/system-fields?entity=order|player`** 返回系统**全部**字段清单
  (order 30 条 / player 24 条),含 `key / label / group / type / required / mappable / remark`
- **`POST /api/v1/upload-templates/inspect-header`**(multipart)读上传文件的表头列名,前端据此做自定义映射
- 必填字段:order = `order_no / player_id / amount / order_time`;player = `player_id / player_username / channel`
- 前端 `web/src/views/system/UploadTemplates.vue` 用 `props.entityType` 复用同一套 UI
  - 订单 tab:`<UploadTemplatesPanel entity-type="order" />`
  - 玩家 tab:`<UploadTemplatesPanel entity-type="player" />`
- 玩家导入链路:`api/player_import.go`(`POST /players/import/preview`、`POST /players/import`)
  + `service/player_excel_parser.go`;入库为 **lead**,状态固定「待对接」,creator = 导入人
  - 去重键:`(game_id, player_id, player_username)`,文件内 + 库内都算

### 6.18.4 新增页面 / 入口

| 位置 | 内容 |
|------|------|
| 配置中心第 6 个 tab「货币管理」 | `web/src/views/system/Currencies.vue`(币种 CRUD) |
| 游戏管理第 3 个 tab「玩家上传模板」 | `entity-type="player"` 复用上面那个面板 |
| `/players/import` | `web/src/views/players/Import.vue`(玩家手动导入,adminOnly) |

- 订单 / 玩家列表顶部的「上传模板」「手动导入」按钮统一放**左上角** `.page-header`,与游戏管理「新增游戏」对齐
- 玩家列表「上传模板」→ `/system/games?tab=player-upload`;「手动导入」→ `/players/import`

### 6.18.5 本轮修掉的真 bug

1. **新建上传模板 500**(`upload_template.go`):`c.Get("user_id")` 永远取不到值
   —— middleware 用的 key 是 `CtxUserID`,值是字符串 `"userID"`(不是 `"user_id"`)。取不到 → `uid=0` → 外键 `fk_upload_templates_creator` 报错。
   改成 `middleware.GetCurrentUserID(c)`。**这个 bug 让「新建上传模板」从来就没能用过**(老模板都是 seed 直接写库的)。
2. **字段池 label 与种子 label 不一致**:`playerFieldPoolStatic.lead_count` 的 label 是英文 `leads`,种子是「注册数」
   → 线上 follow 端列头显示 `leads`。统一成「注册数」。
3. **同一个 code 在字段池里出现两次**:订单池里 `currency` 曾有 order_core「币种」+ order_meta「货币」两条
   → 字段池下拉会列出两条同名不同 label 的字段,「对齐默认显示名」也会对不上。已删掉重复项,字段池里每个 code 只保留一条。

### 6.18.6 线上数据已改了什么(DB 已同步,别重复跑)

- `currencies` 表已建,22 条种子已写入
- `upload_templates.entity_type` 列已加(default `'order'`)
- `orders.currency` / `upload_templates.currency` 的**列默认值**已改成 `''`(原 `CNY`)
- 三个默认视图都已加上货币列、label 已与字段池对齐:
  | 视图 | id | 列数 | 货币列 |
  |------|----|------|--------|
  | `player` | 1 | 17 | `currencies`(order_summary / currency_list) |
  | `order` | 2 | 12 | `currency`(order_meta / currency_tag) |
  | `follow_player` | 3 | 17 | `currencies`(order_summary / currency_list) |

  ⚠️ **改视图 label 只能用 UTF-8 字节发请求**(见 7.22),否则中文全变 `???`
- 两个 seed 出来的订单模板(TWD / CODM 默认模板)`currency` 仍是 `CNY` —— 那是**模板自己配的默认币种**,
  在「订单上传模板」页可以改成任意币种;**没有币种的订单会留空**,「货币」列显示 `—`

### 6.18.7 本轮验证脚本

- `scripts/verify-web-round2.js` —— web 端 **40 项**断言(货币管理 / 玩家上传模板 tab / 全量字段映射 / 读取文件列名 /
  模板映射回填 / UI 新建模板 / 订单·玩家列表按钮与货币列 / 玩家导入页 / 看板无 ¥)
- `scripts/verify-follow-view.js` —— follow 端 5 项(改成 17 列断言 + 货币列 + 金额纯数字)
- `scripts/verify-web-fixes.js` —— 第一批 21 项回归,仍然全绿

---

## 6.19 P18 字段中心(2026-11-05)

**背景**:字段散在 6 个地方(Go model / Go 静态字段池 / extension_fields 表 / list_views 表 / 各页面写死的 columns / 各表单写死),
客户改一个字段显示名要改代码重新编译,同一个字段在不同页面叫法还不一样。

**用户拍板**:字段集固定(内置字段只能改显示名和开关,新增一律走扩展字段 JSONB),显示名继承注册表、视图可覆盖。

### 6.19.1 三层架构

```
L1 字段注册表 field_definitions 表   ← 字段「是什么」:code/label/类型/分组/存储/语义键
L2 视图编排 list_views 表            ← 字段「放哪」:选哪些、什么顺序、列宽、对齐
L3 渲染引擎 web/src/components + utils ← 怎么显示:统一 formatter 派发
```

### 6.19.2 field_definitions 表

关键列(完整定义见 `backend/internal/model/field_definition.go`):

| 列 | 说明 |
|----|------|
| `code` + `entity` | 视角内唯一(部分唯一索引 `WHERE deleted_at IS NULL`,软删后可复用 code) |
| `label` | 默认显示名 —— **全系统唯一真相源** |
| `canonical_key` | 语义键,跨视角统一显示名用(如 `player_country` 同时对应 lead.player_country / player.latest_country / order.lead_player_country) —— **必须按「语义 + 值形态」一起分组**,见 6.19.11 |
| `value_shape` | 值形态:`single` 单值 / `multi` 多值数组 / `id` 用户ID。**同义判定要语义键和值形态同时相同** |
| `data_type` | text/textarea/number/date/datetime/select/bool/upload |
| `formatter` | 渲染器,前端白名单在 `web/src/utils/formatters.ts` 的 `FORMATTERS` |
| `storage` | `column`(实体列)/ `jsonb`(扩展字段)/ `derived`(聚合计算) |
| `source_key` | 取数路径(后端给,前端照它取值,不用各页面自己猜) |
| `builtin` | 内置字段不可删;`storage=jsonb` 的必然是扩展字段 |

### 6.19.3 显示名继承链

```
视图 fields[].label(覆盖)  →  field_definitions.label  →  (同 canonical_key + 同 value_shape 组联动)
```

- 视图里 `fields` 只存 `code` + `width` + `align`(+ 可选的 label/formatter 覆盖值),**不存 label 副本**
- 后端 `resolveViewFields()` 实时解析出最终显示名,前端直接用
- 改 `field_definitions.label` 时勾「同步同义字段」→ 一次更新同 `canonical_key` **且同 `value_shape`** 的所有视角
- 视图级覆盖只留个别场景用,「清除全部覆盖」一键回退继承

### 6.19.4 视图维度扩展

`list_views` 加了两列:`view_kind`(table/form/detail)+ `client`(web/lead/follow)。

现有视图迁移后:

| entity | kind | client | 说明 |
|--------|------|--------|------|
| player | table | web | 玩家列表(客户配过 17 列) |
| order | table | web | 订单列表 |
| follow_player | table | follow | 后端我的玩家 |
| lead | table | web | **注册列表**(新增,原来写死在 ListPanel.vue) |
| lead | table | web | **对接池**(新增,原来写死在 PoolPanel.vue,非默认视图) |

⚠️ 同一 `(entity, kind, client)` 下只允许一个默认视图 —— 迁移里有 `ensureSingleDefaultView()` 兜底。
「注册列表」和「对接池」同属 `(lead,table,web)`,所以按 `name` 精确取:`GET /field-context?...&name=对接池`。

### 6.19.5 API

```
GET    /api/v1/field-definitions?entity=lead[&enabled=true][&in_forms=true]   任意登录用户可读
GET    /api/v1/field-definitions/:id                                          admin
GET    /api/v1/field-definitions/:id/usage                                    admin,反查被哪些视图引用 + 同语义字段
POST   /api/v1/field-definitions                                              admin,只允许建扩展字段(jsonb)
PUT    /api/v1/field-definitions/:id                                          admin,支持 sync_canonical
DELETE /api/v1/field-definitions/:id                                          admin,内置字段拒删;有数据在用也拒删
POST   /api/v1/field-labels/restore-defaults                                 admin,恢复出厂显示名
GET    /api/v1/field-context?entity=X&view_kind=Y&client=Z[&name=N]          任意登录用户,一次返回视图+字段
```

⚠️ 恢复出厂显示名另开 `/field-labels` 前缀 —— **gin 不允许静态段与 `:id` 通配同层**,同层会 panic。

### 6.19.6 前端

```
web/src/utils/formatters.ts        formatter 派发(收编 Players.vue / orders/List.vue 两份重复实现)
web/src/composables/useFieldView.ts  拉 field-context → 产出 naive-ui columns
web/src/views/system/FieldLibrary.vue 字段库
web/src/views/system/ViewConfig.vue   视图编排(合并原 3 个 ViewConfig)
web/src/components/ListViewEditor.vue  改成「继承 / 覆盖」两态
```

取值统一走 `source_key`:后端给路径(`game.code`、`lead.creator`、`latest_username`),前端 `getByPath()` 取值,
取到对象自动取 `real_name || username`。所以**新增字段不用改前端取数逻辑**。

### 6.19.7 配置中心重组

6 个平铺 tab → 4 个:

```
字段库    ← 字段定义,改一处全端生效
视图编排  ← 哪些字段、放哪、什么顺序
字典管理  ← 字典 + 货币
```

旧 tab 名做了兼容映射(`extension`→`fields`,`player-view`/`follow-player-view`/`order-view`→`views`)。

### 6.19.8 扩展字段已并入注册表

`lead_extension_fields` 表**退役**(保留不删,仅供读旧数据):
`/lead-extension-fields` 那组路由改为读写 `field_definitions`(storage=jsonb),响应格式不变 → **desktop-lead 提交表单零改动**。

修掉一个既有 bug:旧表 `options` 声明成 `map[string]interface{}`,但前端一直按 JSON **数组**提交,
Go 反序列化直接报错 —— **带自定义候选项的扩展字段从来就存不进去**。新注册表用 `JSONList`(数组)已修复。

### 6.19.9 迁移做了什么(`go run ./cmd/migrate/` 幂等)

1. 建 `field_definitions` 表 + `list_views` 两列
2. 出厂字段写入注册表(缺失才插,**不覆盖客户改过的显示名**)
3. 旧 `lead_extension_fields` 数据搬进注册表
4. 清洗 `builtin` 误标(见下)
5. **修复损坏的视图名** —— 7.22 那个 PowerShell JSON bug 把三个视图的 name 写成了 `????`,label 后来被「对齐默认显示名」修回来了但 name 没修,这里自动识别(`isCorruptedName`)并改回「默认视图」
6. 视图 label 副本收敛:与出厂一致的删掉(改为继承),客户特意改过的保留为视图级覆盖
7. `source`/`formatter` 从视图里移除,统一由注册表提供
8. 修正 `follow_player` 视图的 `client`(历史全是 web)
9. 同维度只留一个默认视图

### 6.19.10 本轮验证脚本

- `scripts/verify-field-center.js` —— web 端 6 个页面(玩家/订单/注册列表/对接池/字段库/视图编排)列头断言 + 截图,
  另含字段库「编辑弹窗 / 使用于弹窗」深验(按 code 单元格精确匹配行,避免 `creator_name` 命中 `creator_names`)
- `scripts/verify-desktop-field-center.js` —— follow 端(我的玩家 17 列 + 对接池 5 卡片)+ lead 端(新注册表单 4 卡片 13 字段)

用法:`node verify-field-center.js http://127.0.0.1:9333 <outDir>`(需先起 headless Chrome `--remote-debugging-port=9333`)。

### 6.19.11 语义键必须按「语义 + 值形态」分组(2026-11-05)

**问题**:用户看字段库发现「前端GS」有 5 个(`creator_names` / `creator_id` / `creator_name` / `lead_creator` / `creator_names`),
「后端GS」也一堆,分不清哪个是哪个。

**根因**:① 出厂 seed 把不同语义的字段挂到了同一个 `canonical_key`;② **同语义但值形态不同的字段也挂在同一组**。

**修法**:加 `value_shape` 列(single/multi/id),同义判定改为 `canonical_key` **且** `value_shape` 同时相同。
以「前端GS」为例,拆成三组:

| 语义键 | 值形态 | 成员 | 含义 |
|--------|--------|------|------|
| `creator` | single | `lead.creator_name`、`order.lead_creator` | 一条注册单的前端GS姓名 |
| `creator_names` | multi | `player.creator_names`、`follow_player.creator_names` | 一个玩家被多个GS提交过 → 姓名数组 |
| `creator_id` | id | `lead.creator_id` | 提交人的用户ID |

「后端GS」同理(`claimer` / `claimer_names` / `claimed_by_id`),
`lead.released_by`(**释放人**)独立成 `released_by` —— 「释放人 ≠ 后端GS」,不许挂 `claimer` 组。

**配套规则**

- **显示名消歧**:ID 类字段显示名加「 ID」后缀(`前端GS ID` / `后端GS ID` / `释放人 ID`),
  否则同一视角会出现两个同名列。改显示名走 `applyLabelDisambiguations()` —— **只在当前 label == 旧出厂值时才改**,
  客户改过的显示名不冲。
- **seed 只校正结构元数据**:`seedFieldDefinitions()` 缺失才插;已存在的**只校正 canonical_key / value_shape**,
  绝不覆盖 label。
- **同义同步按更新后的值算**:编辑弹窗里同时改语义键和值形态时,同步要用更新后的 canonical_key + value_shape,
  否则会打到旧分组(见 `fieldDefinitionUpdate`)。
- `/field-definitions/:id/usage` 的同义组查询同样带 `value_shape` 条件。
- 字段库界面加了「值形态」列和「N 视角同义」标记 —— 字段库是客户唯一入口,必须自解释。

### 6.19.12 同义组的出厂显示名必须统一(2026-11-05)

**问题**:同一 `canonical_key` + `value_shape` 的字段组里,出厂显示名各叫各的 ——
`player_country` 组有「国家 / 注册国家」,`player_username` 组有「社交平台用户名 / 玩家名 / 注册用户名」,
`lead_status` 组有「状态 / 最新注册状态」,共 7 组不一致。
于是「显示名在这里改一次,所有页面同步生效」**是假的** —— 同义字段得手动逐个改。

**修法**:出厂显示名按「同一个东西只有一个名字」重划,seed 与 DB 同步改。
选名规则:

1. **少数派更准确时采纳少数派** —— `game_code` 装的是代码字符串,lead 视角叫「游戏代码」更准,4 个视角统一用它;
   `player_username` 是社交平台账号(与 `player_game_name`「玩家角色名」= 游戏内角色名是两个东西),统一叫「社交平台用户名」。
2. **多数派且泛化词要消歧** —— `lead_status` 两边各一半,「状态」太泛、「最新注册状态」太啰嗦,统一叫「注册状态」。
3. **视角冗余前缀去掉** —— order 视角「关联注册」组的 7 个字段本来就带「注册」前缀
   (注册国家/注册区服/注册目标/注册前端GS/注册后端GS/注册用户名/注册玩家名),
   分组名已经叫「关联注册」,再带前缀纯属重复,去掉后与 lead 视角完全同名。

**落地方式**

- seed(`backend/internal/api/field_pool.go`)改 15 处 `Label`
- 迁移(`labelDisambiguations`)加 13 条 `From → To`,**只在当前 label == 旧出厂值时才改**,
  客户自己改过的显示名不动 —— 同一张表已用于 ID 后缀消歧
- 「恢复出厂显示名」读的就是 seed,所以恢复出来的也是统一后的名字,不会回退

**校验口径**(改完必查):同义组内 `count(distinct label)` 必须全为 1。

```sql
select canonical_key, value_shape, count(distinct label) as kinds
from field_definitions where deleted_at is null and canonical_key <> ''
group by 1,2 having count(distinct label) > 1;
```

⚠️ 视图里的 `fields[].label` 副本必须保持为空(全部继承注册表),否则视图级覆盖会盖掉统一后的名字。
`migrateViewLabelsToRegistry()` 只删「与出厂一致」的副本,**不会**往注册表写。

### 6.19.13 视图是一等公民:数据表 → 视图 → 字段(2026-11-06)

**问题**:用户反馈「每一个功能都有视图,如默认视图或有其他的」—— 视图编排页当时只有
「一个下拉框 + 一个编辑器」,视图本身像配置项而不是对象:

- 5 个视图挤在一个下拉里,名字还都叫「默认视图」(3 个同名,分属不同数据表)
- **不能新建 / 复制 / 重命名 / 删除 / 设默认** —— 后端 API 早就齐了
  (`POST /list-views`、`/:id/duplicate`、`/:id/set-default`、`DELETE /:id`),
  前端 `listViewApi` 只包了 get/list/update/setDefault,**没接 create/duplicate/delete**
- 非默认视图配了也没地方用 —— 列表页没有视图切换器
- 字段库「使用于」只能**看**哪个视图引用了字段,不能**加**进去

**改法**(后端 API 不用动,只补前端)

```
配置中心 → 视图编排
┌ 数据表 [玩家表 ▾]  [+ 新建视图] ────────────────────────┐
│ ┌ 视图列表(左) ────────┐ ┌ 字段编排(右) ───────────────┐ │
│ │ 默认视图 默认 web 17列 │ │ 已配置字段(上下箭头排序)   │ │
│ │  重命名 设默认 复制 删除│ │ 可用字段池(点 + 加入)      │ │
│ └──────────────────────┘ └────────────────────────────┘ │
```

- 左栏按**数据表**(`entity_type`)分组,右侧编排选中视图的字段
- 每个视图行:重命名 / 设默认 / 复制 / 删除
  - 系统视图(`is_system`):删除按钮置灰,**但允许改名**(后端 `listViewUpdate` 本来就允许)
  - 默认视图:「设默认」置灰
- 新建视图:选数据表 / 归属端 / 类型 / **字段来源(复制某个已有视图当模板)** / 是否默认
- `ListViewEditor` 新增 `viewId` prop —— 之前只能用 `getDefault(entity, name)`,
  拿不到非默认视图;现在按 ID 取(`GET /list-views/:id`)

**字段库「使用于」改成双向**:列出该实体下的全部视图,每个一行「加入 / 移除」——
加入 = 往 `view.fields` 追加 `{code, width, align}`,移除 = 删掉该 code,直接 `PUT /list-views/:id`。
新增字段显示名仍继承字段库(不存 label 副本)。

**前端 API 补齐**(`web/src/api/modules.ts` 的 `listViewApi`):

```ts
create(data)        // POST /list-views
duplicate(id)       // POST /list-views/:id/duplicate  后端自动加「副本」后缀
deleteView(id)      // DELETE /list-views/:id
```

⚠️ 命名用 `deleteView` 而不是 `remove` —— `remove` 会撞 axios/http 封装里的同名字段。

**验证**:`scripts/verify-field-center.js` 新增三段闭环
(字段库 加入/移除 互切、视图编排 新建→删除、视图编排 结构断言)。

### 6.19.14 列表页视图切换器 + 视图筛选器(2026-12-08 已做,见 6.19.16)

原待办,2026-12-08 用户拍板「都可以加」后落地,细节见 6.19.16:

1. **列表页视图切换器** —— 玩家列表 / 订单列表 / 注册列表 / 我的玩家 顶部加视图下拉,切了换字段组合 + 筛选 + 排序。
2. **视图带筛选器 / 排序器** —— `list_views` 加 `filters` / `sorts` JSONB,列表接口按 `view_id` 套用。

### 6.19.15 字段库改成「按字段概念 + 行内勾选」(2026-11-16)

**用户反馈两条**:
1. 「在配置中心我看到了很多 ID 相同的字段,这些不清楚是哪里的」——
   字段库按 `entity + code` 平铺 102 行,「玩家 ID」在 4 张表里各占一行,客户分不清谁是谁。
2. 「编辑和使用于这两个按钮没有反应 / 表达方式不符合人机工程直觉」——
   实际诉求是:**像表格里点列的显示/隐藏一样直观**,别弹窗。

**解法(配置侧,后端 API 基本没变)**:

- **按字段概念分组**(默认)—— 一行 = 一个「语义键 + 值形态」组 = 同一个东西的各视角取值。
  102 个字段落点 → **60 行**。「玩家 ID」只占一行,「在哪些数据表」列列出 4 个数据表 tag。
  另留「按数据表」平铺模式(102 行,带 code / 类型 / 值形态 / 存储)。
- **新增 `description` 列**(白话说明)—— `field_definitions` 加列,出厂按 60 个语义组各写一句
  「这个字段是什么」,客户可改。解决「不知道哪个是哪个」。
  出厂说明表在 `backend/internal/api/field_description.go`,键 = `canonical_key::value_shape`。
- **显示名就地编辑** —— 点字段名变输入框,回车/失焦保存,Esc 取消。
  走 `PUT /field-definitions/:id` + `sync_canonical: true` → **整组同义字段一次同步**(后端已支持 label + description 两条同步)。
- **「使用于」改成行内勾选** —— 每行直接把可用的视图渲染成复选框:
  `☑ 注册列表  ☑ 对接池  ☐ 玩家列表`。勾上 = 该字段在这个列表显示,取消 = 隐藏。
  直接写 `view.fields`(追加/删除 `{code,width,align}`),**不存 label 副本**。
  该数据表没有这个字段的视图不渲染(灰显反而占地方)。
- **视图友好名** —— DB 里叫「默认视图」,界面显示成「玩家列表 / 订单列表 / 我的玩家」
  (`VIEW_BASE` 映射表),客户认的是页面不是技术名。**没改 DB 里的视图名**。

**顺带修掉的渲染坑**:
- `lead.game_id` 的 `source_key` 之前是空的 → 列表渲染成原始 ID(`11`)。
  改成 `"game"` → 显示游戏名(`PUBG Mobile 吃鸡`)。
  seed 的校正集新增一条:**出厂有 source_key 且当前为空时补上**(客户设过的不动)。
- `field_definitions.description` 新列对老行是 **NULL 不是 ''** ——
  迁移里写 `WHERE description = ''` 一条都匹配不到,必须写 `(description IS NULL OR description = '')`。

**验证脚本**:`scripts/verify-field-center.js` 的 2.1 / 2.3 段全部重写
(旧版依赖已删除的「编辑」「使用于」弹窗 + `.usage-view-row` 类名)。
新增断言:就地改名闭环(改名→行内文字变新名→改回原名)、行内勾选闭环
(`before:false → after:true`)、高级弹窗含值形态/语义键。
行定位改用**首列 startsWith**(首列是「字段名 + N 处」标签,不能全等匹配)。

### 6.19.16 多维表格落地:视图切换器 + 视图自带筛选/排序(2026-12-08)

用户拍板:「视图切换器你来判断要不要加」+「视图筛选/排序可以加」+
「玩家角色名在玩家表视图里没有,需要加」。

#### A. 玩家角色名进玩家表(第 3 条)

- **后端**:`PlayerSummary` 加 `latest_player_game_name`;`playerList` 的聚合 SQL
  重写成 `leads_filtered` CTE → `agg` 聚合 → `LEFT JOIN LATERAL`(订单聚合 / 最后跟进)三层。
  - **顺带干掉了每行 4 次的 N+1 查询**(订单数 / 已付订单 / 金额 / 最后跟进原来逐行查)
  - 顺带补上 `first_paid_at` / `last_paid_at`(字段注册表里本来就有,API 一直没返回 → 列永远是「—」)
- **字段注册表**:player / follow_player 两个 entity 各加一条
  `{code: "player_game_name", canonical_key: "player_game_name", source_key: "latest_player_game_name"}`
  —— **code 跟 lead 视角同名**(跨 entity 允许),`source_key` 指向 API 真实字段名。
  进了同一个语义组 → 字段库「玩家角色名」一行标出 **4 张表**:注册表 / 玩家表 / 后端表 / 订单表。
- **视图**:player / follow_player 默认视图补这一列。
  ⚠️ 视图种子只在「视图不存在」时才写 —— 老环境的视图不会跟着更新,
  所以迁移里加了 `ensureSystemViewsHaveField(entity, field, after)`(只动 `is_system=true` 的视图)。
- **follow 端渲染坑**:follow 端自己的 `getRaw(row, code)` **不看 source_key**,
  直接用 code 取值 → `player_game_name` 永远取不到。改成 `getRaw(row, f.source_key || code)`。

#### B. 视图自带筛选 / 排序

- **数据模型**:`list_views` 加 `filters` / `sorts` 两列 JSONB
  - `filters = [{code, operator, value}]`,`sorts = [{code, order}]`(order: asc/desc)
- **规则引擎**:`backend/internal/api/view_rules.go`(新文件)
  - 每个 entity 一张「字段 → SQL 表达式」映射表(`leadFieldExprs` / `orderFieldExprs` / `playerFieldExprs`)
  - **配置里不可能塞进 SQL 注入面** —— 规则只引用字段库的 code,SQL 由后端映射表决定
  - 映射表里没有的字段(多值名单 / 货币列表)**不可筛不可排**,前端也不给选项
  - 运算符:文本 contains/not_contains/starts_with/eq/ne/empty/not_empty;
    数字 eq/ne/gt/gte/lt/lte/between/empty/not_empty;
    日期 on/before/after/between/eq;布尔 is_true/is_false
- **生效方式**:列表接口收 `view_id` query 参数 → 按该视图的 entity 取规则 → 改写查询
  - **只在带了 `view_id` 时才套用规则** —— 没带 = 沿用原行为,不会因为「默认视图配了筛选」突然改掉老页面结果
  - `playerList` 走裸 SQL:筛选 / 排序都作用在**聚合后的玩家行**上(跟用户肉眼看到的行一致)
  - `leadList` / `poolList` / `orderList` 走 GORM:`applyViewFiltersGORM` / `buildSortSQL`
  - **总数也要套用筛选**(否则分页器显示的条数不对)——
    player 的 count 用同一个 inner SQL 包一层 `SELECT COUNT(*) FROM (...) AS t`
- **新接口**:`GET /list-views/filterable-fields?entity_type=X` → 可筛可排的字段 + 显示名 + 类型
  - 没有注册表条目的字段(如 player 的 `game_id` / `latest_player_age`)用兜底显示名
- **前端**:`ListViewEditor.vue` 加「筛选条件(只看哪些行)」「排序(按什么排)」两张卡片
  - 字段下拉来自 `filterable-fields`;条件下拉**按字段类型变**(数字没有「包含」)
  - 保存时 filters / sorts 跟 fields 一起 PUT;`dirty` 判定含这两项

#### C. 视图切换器

- **新组件**:`web/src/components/ViewSwitcher.vue` + `desktop-follow/src/components/ViewSwitcher.vue`
  - **只有一个视图时显示成标签**(下拉框没什么可切的),保证客户看得见「视图」这回事
- **`useFieldView` 升级**:拉该数据表下全部视图 → 挑生效的
  (钉死 `name` > localStorage `crm_view_{entity}_{kind}_{client}` > `is_default` > 第一个)
  → 暴露 `views / viewId / filters / sorts / setView()`
- **页面接入**:玩家列表 / 订单列表 / 注册列表 / follow 我的玩家
  - 切视图后 `view_id` 跟着变 → 列表接口重拉(筛选 / 排序跟着生效)
  - **注册对接池不接切换器** —— 它有自己的 tab,视图钉死为「对接池」
  - 注册列表的切换器 **排除「对接池」**(`exclude: ['对接池']`),其余注册表视图都能切
- **视图友好名统一抽到** `web/src/utils/viewNames.ts`(`VIEW_BASE` / `viewFriendlyName` / `entityLabel` / `clientLabel`)
  —— 字段库和切换器共用一份,别各写各的

#### 验证

- 新脚本 `scripts/verify-view-switch.js`(headless Chrome + CDP):
  编排页两张卡片存在 → 建带筛选/排序的视图 → 编排页回显规则 →
  玩家列表切换器 → 切过去列头变 3 列 → 行数变少 → 金额降序 → 无金额 < 100 的行 →
  订单/注册列表有切换器、对接池没有 → 字段库「玩家角色名」标 4 张表 → follow 端有切换器且列头含玩家角色名
- 回归:`verify-field-center.js` / `verify-desktop-field-center.js` 全绿
- `vue-tsc --noEmit` web + follow 两端 EXIT=0;`go build ./...` EXIT=0

---

## 6.20 2026-12-14 全面体检修复(7 步,按顺序做完)

用户让「从头到尾体检一遍」,按报告顺序修了 7 步。**每一步都端到端验证过**(打接口 + 看 DB 行 + 无头 Chrome 看渲染)。

### 6.20.1 配置与密钥(第 2 步)

- `.env` 之前完全不生效:`getEnv` 用了 `viper.SetEnvPrefix("CRM")` + key 里又带 `CRM_` 前缀 → 查的是 `CRM_CRM_xxx`,
  一直落在源码默认值上(JWT 密钥就是源码里的公开默认值)。
  **修法**:去掉 `SetEnvPrefix`,只保留 `SetEnvKeyReplacer(".", "_")` + `AutomaticEnv()`
- JWT 密钥换成随机值,只写进 `backend/.env`(不入库);换完旧 token 全部失效
- Turnstile:公网模式但没配 secret → 校验恒失败;现在没配 secret 时**直接跳过校验**(本地开发用)

### 6.20.2 范围校验(第 3 步)

- 口径统一在 `backend/internal/api/scope.go`:
  admin 不限 / 主管=自己+**递归**下属 / 组长=自己+**直属**下属 / 员工=自己
- 补了:订单详情 / 人工绑定 / 删订单 / 标付费 / 标流失 / 9 个统计接口
- 排行榜按「可见用户」过滤行(lead 可见 ≠ creator / claimer 可见)
- 验证:`scripts/verify-scope-guards.ps1`(228 项断言)

### 6.20.3 首单 / 时区 / 视图日期(第 4 步)

- **首单**:批量入库时本批还没落库,只查 DB 会把同一玩家的多笔充值全标成首单(A 组业绩被放大)。
  修法:按 `(order_time, 原始行序)` 处理 + 内存记本批已判首单的 `(game_id, player_id)`
- **时区**:不带时区的时间一律 `time.ParseInLocation(..., time.Local)`(原来 `time.Parse` 按 UTC,差 8 小时)
- **视图日期**:后端支持毫秒 / 秒时间戳(`>= 1e11` 判毫秒);前端日期选择器改
  `v-model:formatted-value` + `value-format="yyyy-MM-dd"`(存字符串)
- ⚠️ 顺带修了个 500:`applyViewFiltersGORM` 把带前导 `" AND "` 的片段直接塞给 GORM `Where` →
  拼出 `WHERE ( AND ...)`。**带筛选条件的视图在订单 / 注册 / 对接池三个列表上从来没生效过**。
  修法:`q.Where(strings.TrimPrefix(clause, " AND "), args...)`

### 6.20.4 列表显示与旧链接(第 5 步)

- `field_definitions.order.game_code` 补 `source_key: "game.code"` —— 之前回落到按 code 取值,
  而订单 JSON 里没有 `game_code` 字段 → 「游戏代码」列整列「—」
- 订单 / 注册列表的 Game 预加载改 `Unscoped()` —— 85 笔订单里 24 笔的游戏已软删,不这样还是「—」
- `useFieldView` 对外暴露的是**候选列表**而不是接口原始列表 —— 注册列表排除了「对接池」,
  但切换器里还能选到它,点了却静默回落(切换器与实际能切的不一致)
- `/system/partners` 重定向不再带 `?tab=partners`(那个 tab 早没了 → 白屏);游戏管理页的 tab 改成白名单取值

### 6.20.5 唯一索引 / 行锁 / 导入上限(第 6 步)

- `orders` 补部分唯一索引 `(game_id, order_no) WHERE deleted_at IS NULL`
  ⚠️ **不能用 GORM 的 `uniqueIndex` tag**:GORM v1.31 的迁移器解析了 tag 里的 `where` 选项但建索引时不用它,
  建出来会是全表唯一索引 —— 软删掉的订单会占住 (game_id, order_no),重新导入会被静默跳过。
  现在由 `cmd/migrate` 用显式 SQL 建
- 认领的行锁之前是 `tx.Set("gorm:query_option", "FOR UPDATE")` —— **GORM v1 的写法,v2 里不生效**,
  等于没锁,两个人能同时认领成功。改成 `tx.Clauses(clause.Locking{Strength: "UPDATE"})`
- 上传文件大小上限 20MB(`internal/api/upload_limit.go`,三层防护);超限返回 413
- 导入汇总用 `RowsAffected` 记 inserted —— `ON CONFLICT DO NOTHING` 下冲突的行 GORM 也返回 success,
  之前用 `len(batch)` 记会把冲突行算成「已插入」

### 6.20.6 备份脚本 + 最小 CI(第 7 步)

- `backend/scripts/backup-db.ps1`:容器内 `pg_dump -Fc` → `docker cp` 拷回本机(⚠️ 不要用 PowerShell 管道重定向二进制),
  校验 TOC 条数,保留 14 天 / 30 份,`-Restore` 可恢复到指定库
- `.github/workflows/ci.yml`:后端 vet+build+test、web 类型检查+构建、**迁移在空库上跑通**(PG16+Redis7 服务容器)
- `.gitattributes`:源码固定 LF,`.ps1` / `.bat` 检出用 CRLF(之前 `core.autocrlf=true` 且没有这个文件,
  每次提交都刷 "LF will be replaced by CRLF" 警告)

### 6.20.7 本轮新增的验证脚本

| 脚本 | 覆盖 | 断言数 |
|------|------|--------|
| `scripts/verify-scope-guards.ps1` | 范围校验(订单 / 付费 / 流失 / 统计) | 242 |
| `scripts/verify-order-import-fixes.ps1` | 首单标记 / 时区 / 视图日期单位 / 视图筛选不 500 | 41 |
| `scripts/verify-view-date-filter.js` | 视图编排页日期条件的回显与保存(headless Chrome) | 9 |
| `scripts/verify-step5-fixes.js` | 游戏代码列 / 视图切换器 / 旧链接白屏 | 12 |
| `scripts/verify-import-guards.ps1` | 唯一索引 / 认领行锁 / 导入上限 / 汇总计数 | 18 |

### 6.20.8 还没修的(报告里列了但不在 7 步内)

- ~~`top-staff` / `top-maintainer` 的 raw JOIN 不过滤软删用户~~ → **6.23 已修**
- ~~对接池列表 B 员工能看见待认领注册,但 `GET /leads/:id` 对范围外注册返回 403
  (`desktop-follow/src/views/Pool.vue` 的「查看详情」是死按钮)~~ → **6.23 已修**(只放宽读,写仍 403)
- ~~WS Hub 死锁~~ → **6.23 已修**
- ~~桌面端 401 跳转白屏~~ → **6.23 已修**
- webhook 负数金额与默认 paid、登录限流、CORS 反射、`/uploads` 无鉴权
  —— ⚠️ **已在 6.22 修掉**
- ~~上传地址(带域名/重试)~~ → **6.27 已修**(地址由 `CRM_SERVER_BASE_URL` 拼 + 写盘重试;
  顺带修好桌面端拖拽上传与预览裂图)
- ~~无 CSP~~ → **6.28 已修**(两端 tauri.conf.json 的 csp / devCsp 都开了,
  并加了 `dangerousDisableAssetCspModification: true`,否则 Tauri 注入的 nonce 会把
  Naive UI 的内联样式全拦掉)
- 还剩没动的:文档漂移
- ~~验证脚本假绿~~ → **6.24 已修**(`verify-player-import.ps1` 改成断言式)
- ~~`dev-stop.ps1` 旧端口~~ → **6.24 已修**(三个 dev-stop 的端口都是 2026-10-13 迁端口时漏改的)

### 6.22 安全 4 项 + 验证接进 CI(2026-12-14)

**修之前的毛病**

| 项 | 位置 | 毛病 |
|----|------|------|
| `/uploads` 无鉴权 | `internal/api/router.go` 旧 `r.Static("/uploads", "./uploads")` | 注册在鉴权组**之前** → 任何人按 URL 就能下玩家注册截图;`uploads/` 下没有 index.html,gin 静态服务还会**把整个目录列出来** |
| CORS 反射 | `internal/middleware/middleware.go` 旧 `CORS()` | 把请求里的 `Origin` 原样回显 + `Allow-Credentials: true` → 等于对任意网站开放带凭证的跨域访问 |
| 登录无限流 | `internal/api/auth.go` 旧 `login()` | 没有任何限制,用户名可以随便撞(撞库 / 暴力破解);Redis 本来就在跑却没用上 |
| webhook 猜状态 | `internal/api/webhook.go` 旧 `status` 解析 | `status` 传了但识别不出时**一律当 paid** → 上游状态没配映射就虚增业绩;负数金额也照收(直接拉低业绩 / ARPU) |

**改法**

- `/uploads`:静态目录换成 `r.Group("/uploads", middleware.JWTAuth(r.JWT))` + `serveUploadFile`
  (`internal/api/upload_file.go`);目录请求一律 404(**不列目录**);路径穿越由
  `storage.Uploader.Open()` 拒绝(比旧的 `Read` 严:绝对路径 / `../` / 目录全挡)
  - 前端跟着改:`web/src/utils/authedFile.ts` 用 `fetch` 带 Authorization 取 blob 再转 objectURL
    (`<img src>` 不会带 header,直接改 src 会拿不到图);`web/src/views/leads/Detail.vue` 用它
- CORS:`middleware.CORS(cfg.CORS.Origins)` —— 只放行白名单里的 Origin,白名单外的**预检直接 403**;
  白名单来自 `CRM_CORS_ORIGINS`(逗号分隔),默认 = 三个前端的 dev 端口 + Tauri 的 `tauri.localhost`
- 登录限流:`internal/api/login_limit.go`,Redis 记失败次数,两个维度
  - 用户名:窗口内 5 次 → 锁 15 分钟(`CRM_LOGIN_FAIL_LIMIT` / `CRM_LOGIN_FAIL_WINDOW` / `CRM_LOGIN_LOCK_MINUTES`)
  - IP:窗口内 30 次 → 锁(防换用户名撞库,`CRM_LOGIN_IP_FAIL_LIMIT`)
  - 登录成功清零(偶尔输错密码的人不会把自己锁死);Redis 挂了**放行**(fail-open)
- webhook:负数金额拒收(`已拒收`);`status` 有值但识别不出 → **拒收该行**并说明原因,
  让合作方改字段映射后重推(同单号不会重复入库);`status` 缺失仍按 paid(兼容现有合作方)

**验证接进 CI**(之前 CI 只跑 vet/build/test + web 构建,**一条端到端验证都没跑**)

- `scripts/lib/db.ps1`:验证脚本共用的 psql / redis 调用,两种模式
  - 本机默认:`docker exec crm-postgres psql ...`
  - 直连(CI 没有 docker CLI):`CRM_PSQL_MODE=direct` + `CRM_PGHOST` / `CRM_PGUSER` / `CRM_PGPASSWORD` / `CRM_PGDATABASE`
- `.github/workflows/ci.yml` 新增两个 job:
  - `e2e-api`(**硬门禁**):起 PG16 + Redis7 → 迁移 + `cmd/seed` + `cmd/seed_p14` → 起后端 → 跑 5 个 PS 验证脚本(374 项断言)
  - `e2e-web`(`continue-on-error`,浏览器层偶发不稳先不挡 PR):起 Chrome + web dev server → 跑 4 个 headless 脚本
- ⚠️ `.ps1` 脚本**必须有 UTF-8 BOM**:PS 5.1 读无 BOM 的文件按 GBK 解析,
  脚本里的中文会变乱码甚至直接语法报错(这次批量改脚本时踩过:剥掉 BOM → 5 个脚本全部 ParserError)

**本轮新增的验证脚本**

| 脚本 | 覆盖 | 断言数 |
|------|------|--------|
| `scripts/verify-security-fixes.ps1` | uploads 鉴权 / CORS 白名单 / 登录限流 / webhook 金额与状态 / 上传地址与写盘重试(6.27 加) | 40 |
| `scripts/verify-upload-auth-image.js` | 带鉴权的截图在详情页真的渲染出来(headless Chrome) | 6 |
| `scripts/verify-lead-upload-preview.js` | 桌面端(lead)拖拽上传 + 预览图真的显示出来(本机跑,6.27 加) | 8 |

### 6.21 /orders/stats 筛选口径(2026-12-14)

**修之前的毛病**

- `A/B 分账`、`付费人数`、`趋势`、`待归属数` **都不套 `game_id` / 日期筛选** —— 只有总览套了,
  于是同一张卡里"总流水"是筛选后的、"前端/后端业绩"是全量的
- 看板传的是 `start` / `end`(近 N 天选择器),后端只认 `start_date` / `end_date`
  → **日期筛选完全不生效**,看板「订单数据」卡片一直是全量数字
- 聚合的 `Error` 全被忽略:SQL 出错(JOIN 之后列名歧义)也照样返回 0 / 空数组,看不出是"没数据"

**改法**(`backend/internal/api/order.go`)

- 抽出 `orderStatsBase()`:统一基座 = `game_id` + 日期区间 + 可见范围(`lead_id IN 可见 lead`),
  每条聚合各取一条(带条件的查询复用同一条会被 `Select` / `Group` 弄脏)
- 日期参数两个名字都认:`start_date` / `end_date` 为主,`start` / `end` 作别名
- 总览 / 付费人数 / A/B 分账 / 趋势(按天、按游戏)全部套同一套筛选
- `pending_orders` = 当前积压(套 `game_id` + 可见范围,**不套日期** —— 它是"当前待处理"的积压,
  不是区间指标);新增 `pending_orders_in_range` = 区间内待绑定
- WHERE 里的列名一律带 `orders.` 前缀(按游戏趋势要 `LEFT JOIN games`,而 `games` 也有 `status` 列,
  不加前缀 PG 报 `column reference "status" is ambiguous`)
- 聚合出错直接返回 500,不再静默给 0 / 空数组

**前端**(`web/src/views/Dashboard.vue`)

- `dateRange()` 改用本地日期拼串 —— 原来用 `toISOString().slice(0,10)`,那是 **UTC 日期**,
  UTC+8 下 00:00~08:00 之间整个区间会差一天

**验证**

| 脚本 | 覆盖 | 断言数 |
|------|------|--------|
| `scripts/verify-order-stats-filter.ps1` | 统计口径(总览 / 付费人数 / 分账 / 趋势 / 待绑定 / 范围),期望值现场查库算 | 56 |
| `scripts/verify-dashboard-order-stats.js` | 看板卡片实际渲染(headless Chrome,切周期看数字变不变) | 17 |

### 6.23 批次 B:显示正确性 + 稳定性 4 项(2026-12-15)

**修之前的毛病**

| 项 | 位置 | 毛病 |
|----|------|------|
| 排行榜不过滤软删用户 | `internal/api/stats.go` 的 `statsTopStaff` / `statsTopMaintainer` | raw `JOIN users` 起手 + `Select` 指定列 —— GORM 的软删条件 `deleted_at IS NULL` **只作用于 Model 指定的表**,JOIN 进来的 `users` 不过滤 → 离职同事还占着榜,连他名下创建的 lead 也算进「注册排行」合计 |
| 对接池「查看详情」403 | `internal/api/lead.go` 的 `leadGet` | 池子列表 `GET /leads/pool` 对 B 部全员开放,但点进详情走 `canAccessLead` → 待认领注册的 creator 是 A 部 → B 部看不到 → follow 端 Pool.vue 的「查看详情」是 403 死按钮 |
| WS Hub 死锁 | `internal/ws/hub.go` | 注册 / 注销走 `h.Register` / `h.Unregister` channel,而 `Run()` 的广播分支给慢客户端发消息失败时又往 `h.Unregister` 送 —— **自己给自己发自己独占读的 channel** → Run 卡死 → 之后没有任何客户端能注册、广播全部停摆;`readPump` 的 defer 也往同一个 channel 送,满了就把那个 goroutine 永久挂住 |
| 桌面端 401 白屏 | `desktop-follow/src/api/modules.ts` / `desktop-lead/src/api/modules.ts` 的 401 拦截器 | `window.location.href = '/login'` 在**打包版**(origin = `tauri://localhost` / `http://tauri.localhost`)会**离开应用**去访问一个不存在的地址 → 白屏;dev 版因为 Vite 有 history fallback 看不出问题 |

**改法**

- **排行榜**:`statsTopStaff` / `statsTopMaintainer` 的 raw JOIN 补 `users.deleted_at IS NULL`
- **对接池**:新增 `Router.canViewLead()` = `canAccessLead` **或**(follow 角色 且 `status == pending` 且 `claimed_by IS NULL`)
  - ⚠️ **只放宽读** —— 写操作(标记付费 / 标记流失 / 写跟进)仍走 `canAccessLead`,
    池子里的注册没认领之前谁都不能改(否则会破坏 verify-scope-guards.ps1 的越权断言)
  - `model.Role.IsFollow()` = b_manager / b_lead / b_staff(admin 不算:admin 另走一路,用 admin 判断会掩盖范围问题)
- **WS Hub**:
  - 注册 / 注销改成直接加锁(`RegisterClient` / `UnregisterClient`),不再绕 channel
  - 广播分支把慢客户端**收集起来,出了 RLock 再注销**(RWMutex 不可重入,拿着 RLock 去要 Lock 会死锁)
  - 新增 `enqueue()`:广播入队带 100ms 超时,队列满就丢消息,**绝不把调用方**(比如 webhook 的 HTTP 响应)拖住
  - `Client.Close()` 幂等关发送队列,与 `SendJSON` 共用同一把锁 → 不会出现「往已关闭的 channel 发送」panic
  - `readPump` 的 defer 改调 `UnregisterClient`
- **桌面端 401**:新增 `src/utils/authRedirect.ts`(`setAuthRedirect()` / `goLogin()`),
  `main.ts` 里注册 `router.replace('/login')`;**打包版不能用 `location.href`**(会离开应用)

**验证**

| 脚本 | 覆盖 | 断言数 |
|------|------|--------|
| `backend/internal/ws/hub_test.go` | 慢客户端不死锁 / 广播送达 / 注册注销幂等 / 队列满不拖调用方 / 断开后清理(`go test ./internal/ws/`) | 5 |
| `scripts/verify-batch-b-fixes.ps1` | 排行榜过滤软删 + 与 DB 独立对账 / 对接池读放宽 + 写不放宽 / WS 认领广播端到端 | 26 |
| `scripts/verify-desktop-auth-redirect.js` | 打包版语义下 401 → 登录页(不是白屏)+ 旧写法对照 | 9 × 2 端 |
| `scripts/static-server.js` | 复现打包版资源语义:**无 history fallback** + `/api` 同源代理 | — |

> ⚠️ `verify-scope-guards.ps1` 的排行榜期望值同步改了:排行合计现在**排除软删用户名下创建 / 认领的 lead**
> (admin 口径 top-staff 39 → 33、top-maintainer 28 → 27),并新增「不含软删用户」断言。

### 6.24 CI 可信度 + 端口一致性(2026-12-15)

**修之前的毛病**

| 项 | 位置 | 毛病 |
|----|------|------|
| dev-stop 端口全是旧值 | `web/scripts/dev-stop.ps1`、`desktop-lead/scripts/dev-stop.ps1`、`desktop-follow/scripts/dev-stop.ps1` | 2026-10-13 把 Vite 从 5173/5174/5175 迁到 5273/5274/5275 时**只改了 dev-start,三个 dev-stop 全漏改** → dev-stop 只杀得掉 Tauri exe,Vite 留在端口上;`.SYNOPSIS` 注释也还写着旧端口 |
| 验证脚本假绿 | `scripts/verify-player-import.ps1` | 只 `Write-Output` 打印,**没有断言、没有退出码** —— 跑挂了也返回 0;还用了 `curl.exe`(Linux 上没有)和硬编码的 `docker exec crm-postgres psql`(CI 直连模式跑不了) |
| dev-start 末尾长驻循环 | `web/scripts/dev-start.ps1` | 末尾 `while ($true) { Start-Sleep 60 }` → **脚本永远不退出**;在同一条命令里串着调多个 dev-start 时整条命令挂死,直到超时被强杀,**连带把后面启动的服务一起带走**(2026-12-15 踩过,一次就把 web + 两个桌面端全带走) |
| 浏览器层是软门禁 | `.github/workflows/ci.yml` 的 `e2e-web` | `continue-on-error: true` —— 浏览器脚本挂了不挡 PR,CI 长期挂着「失败可见但不拦人」的状态 |
| 测试垃圾行堆积 | 验证脚本的清理逻辑 | 删临时模板 / 视图走 API DELETE,那是**软删** → 行还躺在表里(本机跑几轮后 upload_templates 软删 17 行、list_views 软删 24 行) |

**改法**

- **dev-stop 端口**:三个脚本改成 5273 / 5274 / 5275,注释里写明「2026-10-13 漏改」的原因
- **web dev-start**:去掉末尾长驻循环,统一成「验证完成就 exit 0」(与其余三端一致,见 7.1.2)
- **`verify-player-import.ps1` 重写**:断言式(34 项)+ 失败 exit 1;上传走 `HttpClient` multipart(不用 curl.exe),
  DB 走 `lib/db.ps1`(本机 docker / CI 直连双模式);游戏 id 动态查(不写死);清理改成硬删
- **`scripts/cleanup-test-data.ps1`(新)**:按测试前缀硬删残留(模板 FC-/UI%、视图 FC-/ZZ日期验证-/PROBE-、
  注册 FC-TEST-/UI-CHECK-/UIVRFY-/UPLIMG-、订单 FC-TEST-/SCOPE-/SEC-),CI 两个 job 收尾各跑一次
- **`scripts/verify-desktop-contracts.js`(新,CI 硬门禁)**:静态契约检查 53 项 ——
  401 分支不许出现 `window.location`、两端 `authRedirect.ts` / `main.ts` 的约定、
  各端 dev-start / dev-stop 端口与 `vite.config.ts` / `tauri.conf.json` 对得上、dev-start 末尾不许有长驻循环
- **CI**:`e2e-web` 从软门禁转硬门禁;新增 `contracts` job(几秒级,不需要数据库)

**验证**

| 脚本 | 覆盖 | 断言数 |
|------|------|--------|
| `scripts/verify-player-import.ps1` | 玩家上传模板 + 导入(预览 / 入库 / 幂等 / 列表 / DB 直查 / entity 隔离) | 34 |
| `scripts/verify-desktop-contracts.js` | 401 跳转约定 + 各端端口一致性 + 无长驻循环 | 53 |
| `scripts/cleanup-test-data.ps1` | 硬删验证残留(不是断言脚本,是收尾工具) | — |

CI 现在是 6 个 job:`backend` / `web` / `migrate` / `e2e-api`(7 个 PS 脚本,448 项断言)/
`e2e-web`(4 个浏览器脚本,硬门禁)/ `contracts`(53 项静态断言)。

### 6.25 e2e-web 转硬门禁后第一次 CI 失败(2026-12-15)

`e2e-web` 从软门禁转成硬门禁后,**第一次在 CI 上跑就红了**(run #6)。
根因不是 CI 环境不稳,是**浏览器脚本写死了数据日期**:

- `verify-view-date-filter.js` 原来写死 `INIT_DAY = 2026-09-25` / `PICK_DAY = 2026-09-26`
- 那两天的订单是**早期手工造的测试数据**(`AUDIT-WH-*` / `WH-FINAL-*`),
  早就被清理脚本删干净了 —— 本机 DB 里能查到是因为那是历史遗留
- **CI 上是空库**(migrate + seed + seed_p14),种子数据的日期全是**相对运行当天**生成的
  (`seed_p14` 用 `now.Add(-N*24h)`),所以 CI 上 2026-09-26 那天**一笔订单都没有**
- 断言「该日期确实有订单(15)」直接挂

**顺带发现的时间炸弹**:同一脚本的「近 90 天订单数 = 全量」也是错的 ——
本机那批 2026-09-26 的订单再过 10 天就掉出 90 天窗口,本机也会跟着红。

**改法**

- `verify-view-date-filter.js`:目标日期**动态找** —— 先调 `/orders/stats?group_by=day`
  取最近一个 `count > 0` 的日子,再用它做断言;日历面板不在那个月就用
  `.n-date-panel-month__prev` / `__next` 翻过去(Naive UI 的 n-date-picker 默认只显示
  一个月的面板,没有翻页按钮,只有这两个 class 能翻)
- `verify-dashboard-order-stats.js`:
  「近 90 天 = 全量」改成「近 90 天 ⊆ 全量 且 > 0」(日期条件只会让结果变少);
  「近 7 天 < 近 90 天」改成「≤」

**教训**:验证脚本**不能依赖数据的具体日期** —— 种子数据是相对当天生成的,
写死的日期在 CI 空库上必然找不到。断言要写成**相对关系**(接口值 == 页面值、
子集关系),或者先从接口把"有数据的那个样本"找出来再用。

### 6.26 e2e-web 第二次 CI 失败:默认过滤态把表清空了(2026-12-15)

run #7(commit `0163308`)还是红的,但**只有 `e2e-web` 一个 job 挂**,另外 5 个 job 全绿
(`backend` / `web` / `migrate` / `e2e-api` / `contracts`)。
⚠️ job 日志 API 要 admin 权限(403),**本机没有 gh CLI** → 只能用公开的 jobs API 看
每个 job / 每个 step 的 conclusion,拿不到失败输出。定位靠**本地复现 CI 的数据条件**。

**根因**:`verify-step5-fixes.js` 的「订单列表游戏代码列有值」断言挂掉。

- `web/src/views/orders/List.vue:64` 的 `filter.attribution_status` **初值是
  `'pending_attribution'`** → 订单列表默认只显示「待人工绑定」的订单
- **本机** `crm_db` 里有 **18 笔** `pending_attribution`(2026-09-26 那批手工造的
  `AUDIT-WH-*` / `WH-FINAL-*`,lead_id 为空)→ 默认过滤下表里有 18 行 → 脚本过
- **CI 空库**里 `seed_p14` 把 55 笔订单**全部归属**(`auto_attributed`),
  `pending_attribution` 一笔都没有 → 默认过滤下表**空** → 「每一行都有值」无从谈起

**改法**

- `verify-step5-fixes.js`:先点过滤栏的**「重置」**(`resetFilter()` 会清掉
  `attribution_status` 并重新拉数),再按**全量订单**断言
- 4 个浏览器脚本统一把**固定 sleep 改成轮询等待**(`waitFor(c, expr, what, timeout)`):
  CI 上 Vite 是冷启动 + 共享 runner 会抖,固定 `sleep(3000)` 经常在渲染完成前就断言
- CI 步骤加 `--no-sandbox --disable-dev-shm-usage`,并在跑脚本前**等 CDP 端口就绪**
  (`curl http://127.0.0.1:9333/json/version`),冷启动时 Chrome 起得慢,早了会报
  `no page target`
- `verify-upload-auth-image.js` 的 `game_id: 3` 改成**动态取**(种子顺序会变,写死的 id
  在不同库上不是同一个游戏)

**两个坑**

1. **等待条件不能用「行文本变了」** —— 重渲染时空格 / 省略号的细微差异会让它提前触发,
   读到的是**还没刷新的旧表**。要等**最后一个 `/api/v1/orders` 请求不再带
   `attribution_status=pending_attribution`** 且 `.n-data-table-loading-wrapper` 消失
   (naive-ui 的 loading 遮罩在 `loading=false` 后才摘)才算数
2. **首屏请求和重置请求会抢先后** —— 不等首屏落地就点「重置」,首屏那条(带过滤的)
   响应后到会把重置结果盖回去 → 先等「loading 消失 + 有行或空态」再点

**本地怎么复现 CI 的空库条件**(比猜快得多):

```powershell
docker exec crm-postgres psql -U crm -d postgres -c "CREATE DATABASE crm_ci;"
# backend 目录下设环境变量(环境变量优先于 backend/.env):
#   CRM_DATABASE_DBNAME=crm_ci  → go run ./cmd/migrate; go run ./cmd/seed; go run ./cmd/seed_p14
# 再用同一个 exe 起一个指向 crm_ci 的后端(CRM_DATABASE_DBNAME=crm_ci),跑浏览器脚本
```

**顺带记一笔产品现状**(没改,只是记录):订单列表默认只看「待人工绑定」,
正常业务里绝大多数订单都是自动归属 → 这个页面平时多半是空的。
看板的「立即处理」链接 `/orders?attribution_status=pending_attribution` 也没被页面读取
(`List.vue` 不解析 `route.query`),是**靠这个默认值**才生效的。

**结果**:commit `2f3fe48` 的 run #8 —— **6 个 job 全绿**(`backend` / `web` / `migrate` /
`e2e-api` / `e2e-web` / `contracts`),`e2e-web` 在硬门禁下**第一次通过**。

### 6.27 上传地址带域名 + 重试(2026-12-15)

**改之前的毛病**

| 项 | 位置 | 毛病 |
|----|------|------|
| 上传地址写死 | `cmd/server/main.go` `storage.NewUploader("./uploads", "/uploads")` | 返回的 `url` 是相对路径 —— 外部消费方(合作方 / 邮件通知 / 别的服务)拿不到能直接用的地址;`CRM_SERVER_BASE_URL` 这个配置只用在 webhook 上 |
| 写盘不重试 | `internal/storage/upload.go` `Save` | Windows 文件占用 / 杀软实时扫描 / 网络盘抖动 → 一次就报「上传失败」,文件其实一个字节都没传上去 |
| 多文件上传只收 `files` | `internal/api/upload.go` | naive-ui 的 `n-upload` 默认表单字段名是 **"file"**(单数)→ 桌面端(lead)拖拽上传**永远**「没有文件」。粘贴那条路走的是 axios(字段名 `files`),所以一直能用,把这个坑盖住了 |
| 桌面端上传预览是裂图 | `desktop-lead/src/views/LeadNew.vue` | 上传成功后 naive-ui 的缩略图取 `file.url`(= 服务端的 `/uploads/...`),而 `/uploads` 挂在 JWT 中间件下 → `<img src>` 不带 Authorization → 401 → 预览裂图 |

**改法**

- `storage.URLPrefix(baseURL, path)`:BaseURL 空 → `/uploads/`(相对,同源客户端照旧能用,
  不多一次跨域预检);有值 → 带域名的完整地址
- `CRM_SERVER_BASE_URL` 的**默认值改成空**(没配 = 返回相对路径);`.env.example` 里补上,
  注释写明生产必填。`baseURLForClient()` 本来就有兜底,webhook 那条不受影响
- `storage.Save` 写盘加重试(3 次、150ms 退避):每次重试**重新打开源文件**
  (multipart 的流读过一次就空了,不复开第二次写出来是 0 字节),写了一半的残留删掉
- `/api/v1/upload` 同时收 `files` 和 `file` 两个字段名
- 桌面端新增 `src/utils/authedFile.ts`(带 token 取 blob → objectURL,带重试),
  `LeadNew.vue` 上传成功后把 `file.url` 换成 blob;web 端 `utils/authedFile.ts` 取图也加重试
  (4xx 不重试 —— 没 token / 文件没了,重试没意义)

**两个坑**

1. **naive-ui 的 `onFinish` 不能写成 async** —— 它拿 onFinish 的**返回值**当文件信息
   (`createSettledFileInfo(inst.onFinish?.({...}) || fileAfterChange)`),返回 Promise 会把
   文件对象搞坏 → 报 `File has no corresponding id in current file list`。
   要同步改,blob 取回来再补一刀 —— 而且要改**列表里那一份**(naive-ui 把文件对象复制了
   一份才放进列表,改副本不管用)
2. **naive-ui 缩略图的优先级**:`thumbnailUrlRef.value || file.thumbnailUrl || file.url`
   —— 上传**完成前**用的是本地文件的 blob(看着正常),完成后才切到 `file.url`。
   所以「预览裂图」这个 bug 一直被「上传根本失败」盖着,**先修好上传才暴露出来**

**验证**

- `scripts/verify-security-fixes.ps1` 从 30 项加到 **40 项**:url 带域名 / 相对路径两种分支
  (按 `CRM_SERVER_BASE_URL` 断言)+ 写盘重试的静态断言 + 「file」字段名的接口断言
- 新增 `scripts/verify-lead-upload-preview.js`(**本机**跑,桌面端 dev server 5274):
  上传成功 + 预览图不是服务端鉴权地址 + 真的显示出来 + 响应里的 url 形状 + 删掉临时文件
- CI:`e2e-api` / `e2e-web` 两个 job 设 `CRM_SERVER_BASE_URL=http://127.0.0.1:8080`
  → 带域名那条分支在 CI 上也被覆盖

**顺带修的验证脚本 bug**

- `verify-batch-b-fixes.ps1` 的排行对账 SQL 漏了 `l.deleted_at IS NULL` → 浏览器脚本留下的
  **软删注册**会让两边差 1(本地间歇性假红)。接口 `scopedLeads` 是过滤软删的,
  **脚本的期望值才是错的** —— 三条排行对账 SQL 都补上

### 6.28 桌面端 Tauri CSP 开启(2026-12-15)

**改之前的毛病**

两端 `src-tauri/tauri.conf.json` 的 `app.security.csp` 都是 `null` —— 等于**完全没开 CSP**。
桌面端手里有 Tauri IPC 权限(文件读写、剪贴板、全局快捷键、窗口控制),
前端一旦被注入脚本,就能直接调 IPC,没有任何第二道防线。

**策略(两端一致,只有 devCsp 的 dev 端口不同)**

生产 `csp`:

```
default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data: http: https:; font-src 'self' data:; connect-src 'self' ipc: http://ipc.localhost http: https: ws: wss:; object-src 'none'; base-uri 'self'; form-action 'self'
```

| 指令 | 为什么这么写 |
|------|-------------|
| `script-src 'self'` | 开 CSP 的核心价值:不许跑任意外部/内联脚本 → 注入的脚本调不到 Tauri IPC。**不能带 unsafe-inline / unsafe-eval** |
| `style-src 'self' 'unsafe-inline'` | Naive UI 运行时注入 `<style>` + 组件行内 style;不给 unsafe-inline,界面就是没样式的裸 HTML |
| `img-src ... blob: data: http: https:` | 上传截图预览走 blob objectURL;后端图片域名可能是 http |
| `connect-src 'self' ipc: http://ipc.localhost http: https: ws: wss:` | `ipc:` + `http://ipc.localhost` 是 Tauri IPC 协议(Windows 走 http);后端地址是**构建期**变量 `VITE_API_BASE`,运行时才知道,只能按 scheme 放行 —— 想收紧就换成固定域名,改完**必须重新 cargo build** |
| `object-src 'none'` / `base-uri 'self'` / `form-action 'self'` | 防插件嵌入 / 基址注入 / 表单外发 |

dev `devCsp`:同一套 + `script-src` 加 `'unsafe-inline' 'unsafe-eval'`(Vite HMR 要)+ `connect-src` 放行本端 dev server 的 ws/http。

**必须的配套开关:`dangerousDisableAssetCspModification: true`**

Tauri 默认会在**编译期**给 HTML 里内联的 `<style>` / `<script>` 塞 nonce,并把 nonce 加进
`style-src` / `script-src`。但按 CSP 规范 —— **策略里一旦出现 nonce 或 hash,'unsafe-inline' 会被忽略**,
于是 Naive UI 所有运行时注入的样式全被拦掉,界面直接变成没样式的裸 HTML(本轮实测,见 7.33)。
所以要关掉 Tauri 这层「自动收紧」,策略原样下发。
(Tauri 的 nonce/hash 是为了「只允许自己的脚本」,我们用 `script-src 'self'` 已经达到同样目的。)

**Tauri 的 CSP 什么时候才生效 —— 三个坑**

1. **编译期烧进 exe** —— 改完 `tauri.conf.json` 必须 `cargo build`,热更新不管用
2. **dev 模式下 Windows 桌面端根本不套 CSP** —— dev 时 webview 直接加载 Vite dev server(`devUrl`),
   不走 `tauri://` 自定义协议(Tauri 的 `PROXY_DEV_SERVER` 只在 mobile 生效)
   → **dev 里在页面里查不到 CSP 是预期行为,不是没配上**
3. **要验生产策略,得让应用走 `tauri://` 协议** —— 临时把 `build.devUrl` 去掉,
   编译期就会把 `frontendDist` 的产物打进 exe,webview 走 `http://tauri.localhost` → CSP 生效
   (验完把 `devUrl` 加回去重新 build)

**验证**

- 新增 `scripts/verify-desktop-csp.js`(**本机**跑,CDP 驱动 WebView2):
  读文档响应头里的 CSP(证明是 Tauri 注入的,不是页面自己写的)→ 页面内同源探针
  (eval / 内联脚本 / 内联样式 / blob 图)→ 页面里 `fetch` 真实登录接口拿 token
  (证明 connect-src 放行了后端)→ 用登录表单真登录一次 → 渲染 / 控制台断言
- CI 静态断言:`scripts/verify-desktop-contracts.js` 新增第 4 节(31 项),
  卡住「两端 csp 非 null + 关键指令齐全 + `dangerousDisableAssetCspModification` 没被改回 false」
- 本轮实测:两端各 24 项断言全绿(lead + follow),截图见 `scripts/.shots/csp-strict.png`

### 6.29 release 打包链路跑通 + 文档补齐(2026-12-16)

**背景**:项目**从来没做过一次 release 构建**(两端 `target/release` 目录之前都是空的),
仓库里也没有任何打包脚本,本机还**没装 `cargo-tauri` CLI**。
审计清单 6.20.8 里最后一项「文档漂移」也还没动(docs/ 里只有两份 2026-11-04 的旧稿)。

**这一轮挖出来的四个真问题**(全都是「编译通过 ≠ 能用」)

| # | 问题 | 后果 | 见 |
|---|------|------|----|
| 1 | `cargo build --release` **不带 `custom-protocol` feature** | 出来的不是生产包:窗口连 Vite dev server、前端不嵌进 exe,cargo **一个错都不报** | 7.34 |
| 2 | 改了前端不重编译,exe 里还是**旧前端** | tauri-build 的 rerun-if-changed 不跟踪 `frontendDist` 目录 | 7.34 |
| 3 | lead 端拖拽上传写死相对路径 `/api/v1/upload` | 打包版里打到 Tauri 资源协议,拿回 index.html 而不是 JSON → **上传完全不能用** | 7.35 |
| 4 | lead 端**粘贴**上传的预览图没换 authed blob | 上传成功但预览是裂图(`<img data-error="true">`)—— 拖拽那条路换了 blob,粘贴那条路忘了 | 7.35 |

第 1 条最阴险:它让「release 构建成功」这句话完全没有意义 ——
本轮第一次 release 构建 4 分半钟全绿,跑起来却是连 `http://localhost:5274` 的 dev 模式包。

**新增 / 改动**

- `scripts/build-release.ps1`:一条命令打包
  1. 校验并写入 `VITE_API_BASE`(没给就报错 —— 没它出来的包连不上后端)
  2. 构建前端
  3. **校验产物里真的带着那个后端地址**(防「忘了设变量」)
  4. `touch tauri.conf.json` 强制 cargo 重新嵌入前端资源(问题 2)
  5. `cargo build --release --features custom-protocol`(问题 1)
  6. **断言这次构建产物里没有 `cfg(dev)`**(只看最新的 build output,旧目录会误报)
  7. 产物拷到 `dist-release/<app>/`;装了 cargo-tauri CLI 还能加 `-Bundle` 出安装包
- 两端 `Cargo.toml` 加 `[features] custom-protocol = ["tauri/custom-protocol"]`
  (不放进 `default` —— 带了 debug 构建也走生产协议,dev 连不上 Vite)
- `desktop-lead/src/views/LeadNew.vue`:上传地址改用 `API_BASE_URL` 拼(问题 3);
  粘贴上传成功后也换成 authed blob 预览(问题 4)
- `scripts/verify-desktop-contracts.js` 加第 5、6 节 → 断言总数 **97**
  (第 5 节:两端 Cargo.toml 必须声明 custom-protocol;第 6 节:两端前端源码不许有写死的
  `'/api/v1/...'` 相对路径)
- `scripts/verify-lead-upload-preview.js` 加 `--app=` / `--api=` 参数(能打 release 包)
- `scripts/verify-desktop-csp.js`:注入页面内探针前先看 Content-Type ——
  Tauri 的资源协议找不到文件会回落到 index.html(200 + text/html),
  直接当脚本加载会多一条 "Unexpected token '<'"(探针自己制造的噪音)

**文档(6.20.8 最后一项「文档漂移」)**

| 文件 | 处理 |
|------|------|
| `docs/DEPLOY.md` | **新写**:环境要求 / 端口 / 后端配置 / 打包(含上面三个坑)/ web 部署 / 生产注意事项 / CI / 排查表 |
| `docs/API.md` | **新写**:按 `router.go` 整理的接口清单 + 统一响应 / 分页 / 角色范围 |
| `docs/DATABASE.md` | **新写**:按 `model/*.go` 整理的表结构 + 关系图 |
| `docs/ARCHITECTURE.md` | **重写**:原来是开工前的规划稿(写着 MinIO / Customer / Contract / Payment / Fiber / sqlx / repository 层),实际实现早就不是那样 → 按真实代码重写 |
| `AGENTS.md` 目录树 | 对齐(`docs/` 那三份之前**根本不存在**,AGENTS.md 里却写着有) |

**验证(都是本机真跑)**

- release 包(带 feature)的 webview 停在 `http://tauri.localhost` ✓(不带 feature 时停在 `http://localhost:5274`)
- 两端 release 包各跑一遍 `scripts\verify-desktop-csp.js --strict`:**24 项断言全绿**
  (响应头里的生产策略 / eval 被拦 / 内联脚本被拦 / 跨源脚本被拦 / 内联样式可用 /
  blob: 图可用 / 页面里 fetch 登录拿 token / 登录表单真登录 / 渲染正常 / 无非预期违规)
- lead 端 release 包里走**粘贴上传**:上传成功(`success-status`)+ 预览是带 token 的 blob
  (`<img>` 的 `data-error="false"`、naturalWidth > 0)—— 修之前是 `data-error="true"`
- `scripts\build-release.ps1` 本身跑通:产物校验 + 「构建产物里没有 `cfg(dev)`」断言 + exe 落到 `dist-release\`

---

## 7. 踩过的坑(下次别再栽)

### 7.1 Rust 改动后必须手动 cargo build
`dev-start.ps1` 启动的是 `pnpm dev` 只起 Vite,**不会**自动 rebuild Rust。Rust 源码改了必须先 `cd src-tauri && cargo build`,然后**重启 Tauri exe**(旧的 exe 锁着,build 会报 `os error 5 拒绝访问`,要先 Stop-Process 再 build)。

**⚠️ 改 `tauri.conf.json` 的 `devUrl` 同样必须重新 `cargo build`** —— `devUrl` 是编译期被 `tauri::generate_context!()` 烧进 exe 的常量,不是运行时读文件。改完配置不编译 → Tauri 窗口去连旧端口 → 显示「localhost 拒绝连接」。
- 对照:`vite.config.ts` 的 `port` 是 Vite **运行时**读,HMR 直接生效,不用编译
- 2026-10-13 踩过:Vite 从 5175 迁到 5275(Windows 排除端口范围 5041-5240 吞了 5173-5175),改了 conf 但没编译,两端窗口全白屏报拒绝连接
- 验证手段:`[IO.File]::ReadAllBytes(exe)` 然后 `Select-String 'localhost:\d{4}'`,能直接看到烧进去的端口

### 7.1.1 当前端口(2026-10-13 起)

| 服务 | 端口 | 说明 |
|------|------|------|
| PostgreSQL | 5432 | Docker crm-postgres |
| Redis | 6379 | Docker crm-redis |
| Go 后端 | **8080** | `backend/scripts/dev-start.ps1` |
| web 主管后台 | **5273** | 原 5173 |
| desktop-lead 前端提交 | **5274** | 原 5174 |
| desktop-follow 后端 | **5275** | 原 5175 |

**为什么从 517x 迁到 527x**:Windows 排除端口范围(Hyper-V / WSL / Docker Desktop 自动保留)`5041-5240` 把 5173/5174/5175 全吞了,Vite bind `0.0.0.0` 时报 `EACCES: permission denied`。
- 查命令:`netsh interface ipv4 show excludedportrange protocol=tcp`
- 不要试图改这个系统设置(要管理员权限且影响全局),直接换端口段
- 改了端口要同步 4 处:`{web,desktop-lead,desktop-follow}/vite.config.ts` + 三个 `scripts/dev-start.ps1` 的 `$VitePort` + `{desktop-lead,desktop-follow}/src-tauri/tauri.conf.json` 的 `devUrl`(后者还要 cargo build)

### 7.1.2 dev-start.ps1 三个坑(2026-10-13 修)

1. **不要用 `$pid`** —— PowerShell 保留变量(只读)。`Stop-Occupying()` 里 `$pid = $c.OwningProcess` 直接抛 `VariableNotWritable`,脚本在「Cleaning port」这步就崩,端口没清、Vite 也没重启。用 `$procId`。
2. **末尾不要放 `while ($true) { Start-Sleep 60 }`** —— 前台跑终端不返回、没有 `[OK]` 提示,看起来像卡死。子进程本就是 `-WindowStyle Hidden` detached,脚本 `exit 0` 即可。
3. **写 .ps1 里的中文/特殊符号** —— PowerShell 默认 GBK,em dash(`—`)会显示成 `鈥?`。文件头加 UTF-8 BOM 或直接用 ASCII 字符。

### 7.2 PowerShell `$pid` 是保留变量
`$pid` 是当前进程 PID,**不能赋值**。需要拿 owning PID 时用 `$procId` 之类自定义名。

### 7.3 `Start-Process` 子进程不自动脱离
直接 `Start-Process xxx.exe -WindowStyle Hidden` 起的子进程绑在父控制台组里。**父进程被杀时子进程一起死**。
- 想脱离:用 `cmd /c start "" /B <exe>`(完整脱离)
- 或确保父脚本 `exit 0` 立即退出(server.exe 自动成为孤儿)
- 后端 `dev-start.ps1` 不要写 watcher 长驻循环

### 7.4 windows-sys 0.59 常量是 i32
`DwmSetWindowAttribute` 收 `u32`,但 windows-sys 0.59 把 `DWMWA_WINDOW_CORNER_PREFERENCE` / `DWMWCP_ROUND` 声明成 `i32`。
**修法**:手动用裸值 `let attribute: u32 = 33; let preference: u32 = 2;`

### 7.5 Vite HMR 不刷新 Tauri WebView 缓存
Tauri WebView2 偶尔缓存了旧 CSS。**强刷** = Ctrl+R / F5 / 右键 Reload。

### 7.6 backend/.env 密码
DB 默认 `crm_password`(跟 docker-compose 默认对齐)。改 docker-compose 端口要同步改 backend/.env。

### 7.7 菜单权限
`web/src/router/index.ts` 有 `adminOnly` meta 守卫。**新菜单如果只给管理员**,用 child 标签包。

### 7.8 E: 盘 NTFS 单 inode 偶发损坏(os error 433)

症状:`Get-FileHash` / `[IO.File]::ReadAllBytes` / cargo 写 .rlib 报 `A device which does not exist was specified`(os error 433),但同目录其他文件读写完全正常。

- 2026-10-04 / 10-05 在 `desktop-follow/src-tauri/target/debug/.fingerprint/deranged-*` 和 `crm-desktop-follow.exe` 上都遇到
- **重命名修复不了** —— 损坏的是 inode/MFT 记录本身,rename 后 inode 跟着走,换个新名字指向同一条坏记录照样写不进
- 删除重建后写入正常(cargo 会自己重算 fingerprint);但如果是已存在的文件(exe)删了重拷可能仍读到坏记录
- `git init` 提交后这个项目在 GitHub 上有完整副本,极端情况可 `git clone` 恢复
- **应对**:cargo 一直报同一个 crate 的同一个 fingerprint 路径失败 → 别死磕清理,直接把 `src-tauri` 拷到别的盘(如 `D:\crm-follow-build`)`cargo build`,产物 exe 从那边启动
- 这不是代码问题,也不是某个 crate 的问题(desk-lead 的 E: target 也偶发),纯属 E: 盘 NTFS 偶发损坏

### 7.9 git 仓库已初始化(2026-10-13)

- remote:`git@github.com:Bancel3159/418CRMprogram.git`(SSH,认证身份 `Bancel3159`)
- 本仓库 `user.name` / `user.email` 已设成 `Bancel3159` / `315985660@qq.com`(覆盖全局的 `JD Tool Dev`)
- 首推 commit:`74949ca` / 218 files / 60239 行
- `.gitignore` 已挡住:`.env`(根 + backend)、`backend/bin/`、`node_modules/`、`dist/`、`src-tauri/target/`、`*.log`、`.dev-logs/`、`backend/uploads/`、根目录调试残留(`drawer_check.txt` / `players*.json` / `players_check.txt`)、`scripts/.shots/`、`scripts/.chrome-profile/`
- 入库的 `.env` 只有 `backend/.env.example`(模板,无真实密钥)

**提交约定**(2026-11-04 定):
- 一次改动跨多个模块时**按模块拆 commit**,不要一个大杂烩:backend / desktop-follow / desktop-lead / web / docs+scripts 各一个,便于单独回滚
- 信息用 conventional 前缀 + 中文描述:`feat(backend):` / `feat(web):` / `docs:` / `fix:` / `chore:`
- ⚠️ **PowerShell 里多段落提交信息必须用 `git commit -F <file>`** —— `git commit -m 'a' -m '' -m 'b'` 里的那个空字符串会被吞,后面的 `-m` 参数连带正文一起被 git 当成 **pathspec** 解析,直接报 `error: pathspec '...' did not match any file(s) known to git`。做法:把正文写进一个文件(如 `.git\CRMSG.txt`,放在 `.git/` 内不污染仓库)再 `git commit -F`

- 克隆后要跑起来:`cp backend/.env.example backend/.env` → 改 `CRM_JWT_SECRET` / `CRM_TURNSTILE_SECRET`

### 7.10 三端 `pnpm build` 从来没跑通过(vue-tsc 门禁)

- 现象:`pnpm build` 报 `TS6305` / `TS6306` —— `tsconfig.json` 的 include 里带了 `vite.config.ts`,但 `tsconfig.node.json` 没开 `composite: true`
- 修法(三端都改):`tsconfig.node.json` 加 `"composite": true`,`tsconfig.json` 的 include 去掉 `"vite.config.ts"`
- 修完又暴露一批**既有**类型错误,同一类模式:
  - `n-tag` 的 `type` 要**字面量联合**(`'info' | 'success' | 'default'`),不能直接返回 `string`
  - naive-ui 的 `notification` **没有 `onClick`**,要用 `action: () => h(NButton, {...})` 代替
  - 对象字面量当 map 用时 TS 会推成 `string`,要显式标 `Record<string, 'a' | 'b'>`
- **教训**:改前端别只跑 `pnpm dev`(它不做类型检查),至少跑一次 `pnpm build`;`tauri build` 依赖它

### 7.11 `seed_p14 -clean` 是软删,重复跑会堆积垃圾行

- 原 `cleanAll` 用 `db.Where(...).Delete(&model.Lead{})` → GORM 软删,行还躺在表里
- 每跑一次 `-clean`,表里就多 30 条 leads + 55 条 orders(而且 `count(*)` 照样算进去)
- 修法:`Unscoped()` 硬删 + **先删从表**(reminders / follow_records 按 lead_id 查)再删主表
- 顺带修:认领人池原来只从**组长**里挑 → 员工账号一条数据都没有(b_staff 登录 follow 端是空的,权限分层根本没法验)
  - 改成「组长 + 员工」混合池,主管(b_manager)不直接认领

### 7.12 Edit 工具对带 BOM 的 .go 文件匹配失败

- `backend/internal/api/follow_record.go` 等是 **UTF-8 BOM** 文件
- 用 `canAccessLead(c, &lead)` 这种子串做 old_string 会报 `Could not find the exact text`(其实是多处匹配,但错误消息不区分)
- 解法:PowerShell 精确替换并保留 BOM:
  ```powershell
  $enc = New-Object System.Text.UTF8Encoding($true)
  $txt = [System.IO.File]::ReadAllText($f)
  $txt = $txt.Replace('old', 'new')
  [System.IO.File]::WriteAllText($f, $txt, $enc)
  ```

### 7.13 Go struct tag 写错符号 = 静默失效(2026-10-29)

- `backend/internal/model/user.go` 的 `SuperiorID` 写成了 `` `gorm:"index" json="superior_id"` `` —— **等号**
- Go 的 `reflect.StructTag.Get("json")` 要求 `key:"value"`;写成 `key="value"` 时**不报错**,直接返回空串
  → `encoding/json` 退回用字段名 → 接口返回 `"SuperiorID":33` 而不是 `"superior_id":33`
- 危害:不崩不报错,只是前端读 `user.superior_id` 永远 undefined;web 端用户管理的「上级」下拉/筛选全是空的
- **排查手法**(临时小程序,跑完删掉):
  ```go
  t := reflect.TypeOf(model.User{})
  for i := 0; i < t.NumField(); i++ {
      f := t.Field(i)
      fmt.Printf("%-14s tag=%-42q json.Get=%q\n", f.Name, string(f.Tag), f.Tag.Get("json"))
  }
  ```
  `json.Get=""` 就是 tag 没被识别
- 注意:用 `grep` / `read` 看源码时 **`json:` 和 `json=` 肉眼极像**,一定要按字节确认(`0x3a` = 冒号,`0x3d` = 等号)

### 7.14 P14 早期 seed 留下同名账号,登录后数据全空(2026-10-29)

- 早期 seed 版本建的是无前缀账号(`username=ningchuan` / `xigndongg`),后来改成 `p14_` 前缀时**旧行没删**
- DB 里于是同时存在两个「宁川」:`id=14 ningchuan` 和 `id=32 p14_ningchuan`
- 登 `ningchuan` → JWT 里的 user id 是 14 → 待办 / 营收 / 可见注册**全是 0** → 极易误判成"功能没数据"
- 已修:`seed_p14` 加 `cleanupLegacyDuplicates()` + `-fixusers` 开关,把这类账号改名 `<username>_legacy` 并停用
- **教训**:测试账号的花名必须唯一;同名账号存在时,登录页要把 username 和 real_name 都列出来

### 7.15 截图会卡在两个并发请求之间(2026-10-29)

- 今日待办的统计卡(`loadCounts`)和列表(`loadList`)是**两个并发请求**
- `loadList` 先返回(列表有 10 条)而 `loadCounts` 还没回来(统计卡还是 0)时截图 → 看起来像"列表有数据但统计全是 0"的 bug
- 判据:console 里 `counts.value` 已经更新就只是渲染时序,**等一下再截图**
- 顺带:`Promise.all` 里任一失败会整体 reject,`catch {}` 吞掉后统计卡会永久停在 0 —— 所以排查时别只看 DOM,要看接口

### 7.16 naive-ui 的 n-data-table 没有 `@row-click`(2026-10-29)

- `web/src/views/players/Players.vue` 用了 `@row-click="openDrawer"`,**从来没生效过** —— 玩家列表点行打不开详情抽屉
- naive-ui 2.45.3 里 **根本没有 `onRowClick` 这个 prop**(全包 grep `RowClick` 零命中),只有 `:row-props`
- 正确写法:
  ```html
  <n-data-table :row-props="rowProps" />
  ```
  ```ts
  function rowProps(row: PlayerSummary) {
    return { style: 'cursor: pointer', onClick: () => openDrawer(row) }
  }
  ```
- 注意:行内的操作按钮要 `e.stopPropagation()`,否则点按钮会连带触发行点击

### 7.17 Vue 模板属性里写 `{{ }}` 不会插值(2026-10-29)

- `title="跟进历史 ({{ followRecords.length }})"` / `tab="注册 ({{ detail.leads.length }})"` 这类**写在 HTML 属性里的 mustache 是纯文本**,页面上原样显示
- 改法:加冒号变成动态绑定 → `:title="'跟进历史 (' + followRecords.length + ')'"` / `:tab="'注册 (' + detail.leads.length + ')'"`
- 全局扫一遍:`grep -n '="[^"]*{{' --include=*.vue`(本轮在 follow LeadDetail + web PlayerDrawer 各抓到几处)

### 7.18 Tauri v2 ACL 没开窗口命令 → 拖动/最小化/最大化/关闭全废(2026-10-29)

**症状**:lead / follow 两端的自定义圆角窗口栏,拖不动、最小化/最大化/关闭点了没反应。用户怀疑是"圆角"导致的。

**真因跟圆角无关** —— 是 **Tauri v2 的 capability ACL 没授权窗口命令**。
- 两端 `src-tauri/capabilities/default.json` 只写了 `core:default` + `core:window:default`
- `core:window:default` **不含** `start-dragging / start-resize-dragging / minimize / maximize / unmaximize / unminimize / toggle-maximize / close / show / hide / set-focus`
- 这些命令被 ACL 拦掉,前端 `appWindow.minimize()` 等全部 reject(静默失败,只在 webview console 里报错)

**判别方法(别再靠猜)**:
- 看生成物:`src-tauri/gen/schemas/acl-manifests.json` → `.'core:window'.default_permission.permissions`,一眼能看出 default 集合缺哪些
- 直接探针(WebView2 远程调试,不用改 Rust):
  ```powershell
  $env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS = '--remote-debugging-port=9222'
  # 启动 app 后:
  node scripts\probe-ipc.js http://127.0.0.1:9222 plugin:window|minimize plugin:window|start_dragging
  # 修复前:{"ok":false,"err":"window.minimize not allowed. Permissions associated with this command: core:window:allow-minimize"}
  ```

**修法**:两端 `capabilities/default.json` 补权限(已加,别删):
```
core:window:allow-start-dragging / allow-start-resize-dragging / allow-minimize / allow-unminimize
core:window:allow-maximize / allow-unmaximize / allow-toggle-maximize / allow-close
core:window:allow-show / allow-hide / allow-set-focus
```

**连带踩到的坑**:

1. **`data-tauri-drag-region` 裸属性几乎拖不动**:Tauri 的 drag.js 里裸属性 = "只认点在本元素身上的按下",点到标题文字(子元素)不触发。用 `data-tauri-drag-region="deep"` 才是整棵子树可拖(Tauri 2.11 起支持 `deep` / `false`)
2. **改 capability 后 cargo 可能不重编**:cargo 指纹按 mtime 比对,用 `Copy-Item` 还原文件会保留旧 mtime → cargo 认为没变 → 编出来的 exe 还是旧的。还原后 `touch` 一下再 `cargo build`
3. **exe 被运行时占用 → 编译报"拒绝访问 os error 5"**:先 `Stop-Process` 掉 `crm-desktop-lead` / `crm-desktop-follow` 再编
4. **修复前"拖拽"其实是 OS 边缘缩放**:没授权时拖拽条上的按下会命中 tao 的 `WM_NCHITTEST` 命中区,表现为窗口右/下边界被拽着变长(左/上不动),不是移动 —— 看起来像"能拖",其实是 resize

**验证脚本**:`scripts\verify-window-controls.ps1 -App lead|follow`
- 用 UI Automation 按无障碍名找按钮并 Invoke(真点击,不是模拟坐标)
- 用 `SendInput`/`mouse_event` 模拟拖拽,断言 **"位置变了且尺寸没变"**(防把 OS resize 误判成拖拽)
- 断言 `IsIconic` / `IsZoomed` / `IsWindowVisible` 等原生窗口状态
- follow 端会先自动登录(必要时用 `WEBVIEW2_USER_DATA_FOLDER` 指到空目录模拟全新用户)
- 配套:`scripts\shot-window.ps1`(截图)、`scripts\probe-ipc.js`(ACL 探针)、`scripts\probe-dom.js`(量 DOM 几何)

---

### 7.19 透明窗口的投影 / resize 热区:四个连环坑(2026-10-30)

需求:"窗口边缘外侧加阴影,明确窗口边界"。这一轮连带挖出 4 个真 bug。

#### 坑 1:画布不透明 → 阴影只能画在窗口**内侧**

- `html, body` 背景不透明 → webview 画布整块不透明 → `box-shadow` 画出来是**内阴影**,桌面上看窗口边缘仍是硬边
- 判定方法:截图取边缘像素。窗口内圈如果是"页面底色"→ 画布不透明;如果是"桌面像素被压暗"→ 才是真外阴影
  - 修好后实测:窗口外圈采样 = 桌面绿(22,155,85)渐变到 (20,127,76),白桌面 = 250 → 174
- **修法**:`html, body { background: transparent }`,`#app` 自己带底色 + `inset:14px` 内缩,露出的一圈透明区正好用来画外投影
- lead 端原来 `global.css` 写的是 `html, body, #app { background: var(--c-ink-50) }`(**html 不透明会传播到 canvas**),follow 端已经是 transparent —— 两端表现不一致的根源就在这
- blur 别超过 14px,否则投影会被窗口边界裁出一道硬边

#### 坑 2:`#app` 不能同时写 `height:100%` 和 `inset`

`position:absolute + inset:14px + height:100%` → 高度按 100% 算,底部多出 14px 被窗口裁掉 → 底边圆角和底部投影直接消失。改成 `box-sizing:border-box; height:auto`。

#### 坑 3:`index.html` 里遗留的 `#app { width:100vw; height:100vh }`

- 这条老样式和 App.vue 的 `position:absolute; inset:14px` 冲突:**width 胜过 right**,`#app` 变成 580×680 起点 (14,14) → 右侧溢出 14px
- 后果:右/下 resize 热区被挤出可视区(elementFromPoint 返回 null)、右上角关闭按钮被裁掉
- **修法**:index.html 只留 `html, body` 的 reset,`#app` 的样式统一在 App.vue + global.css 维护
- 排查手段:CDP 里把 `document.styleSheets` 全部规则捞出来,grep `#app`,一眼看到哪条规则在抢

#### 坑 4:`startResize` 这个方法根本不存在

- Tauri v2 JS API 的方法名是 **`startResizeDragging(direction)`**;写成 `startResize` 会抛 TypeError,被 `catch` 吞掉 → **四条 resize 热区一直是死的,而且完全没报错**
- 正确签名:`startResizeDragging('East' | 'North' | 'NorthEast' | 'NorthWest' | 'South' | 'SouthEast' | 'SouthWest' | 'West')`
- `@tauri-apps/api/window` 声明了 `ResizeDirection` 但**没 export**,得在本地 `type ResizeDirection = ...` 自己写一份
- IPC 层面是通的:`plugin:window|start_resize_dragging` + `{label:'main', value:'East'}` → `{"ok":true}`

**另外两个交互细节**:
- `.resize-top`(`z-index:9999`)压在拖拽条(`z-index:9998`)上,自动化的抓取点必须避开最上面 5~6px,否则命中的是 resize 而不是拖动(验证脚本已改成抓 `top+25`)
- CSS resize 热区贴在**卡片**边缘(比窗口边缘内缩 14px),原生 hit-test 区在**窗口**边缘 —— 两套并存,抓卡片边缘 6px 内才是 CSS 热区

**配套探针**:
```powershell
$env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS = '--remote-debugging-port=9222'
# ACL / IPC 探针(支持带参,注意 PowerShell 传参会把双引号吃掉,JSON 里用单引号):
node scripts\probe-ipc.js http://127.0.0.1:9222 "plugin:window|start_resize_dragging::{'label':'main','value':'East'}"
# DOM 几何探针(量 #app / 热区 / 滚动容器的真实位置):
node scripts\probe-dom.js http://127.0.0.1:9222 "document.getElementById('app').getBoundingClientRect()"
```

**验证脚本**(已加缩放断言):`scripts\verify-window-controls.ps1 -App lead|follow`
- 拖动:断言"位置变了且尺寸没变"
- 缩放:抓卡片右缘(`Right-17`)往外拖 80px,断言 `dW>=40 且左边界不动`
- 2026-10-30 实测:两端 **全部通过**(最小化 / 最大化还原 / 拖动 / 缩放 / 关闭)

---

### 7.20 follow 端界面瘦身(2026-11-02)

用户一次性提了 5 条,全部只动 `desktop-follow/src`:

| # | 需求 | 改法 |
|---|------|------|
| 1 | 注册对接池里那个「实时推送已连接 / 离线」标签去掉(顶部已经有连接状态,两处重复) | `views/Pool.vue` 删掉那个 `n-tag`;`wsStore` 仍被 `watch(lastMessage)` 用着,import 保留 |
| 2 | 顶部用户只显示名字,不要身份 | `layouts/MainLayout.vue` 删掉 `role` 的 `n-tag`,只留 `real_name \|\| username` |
| 3 | 每个菜单上下两个标题,去掉上面那个 | header 里的 `.header-title`(`route.meta.title`)删掉;各页面内容区自己的标题保留 —— 六个页面本来就都有内容区标题,删 header 标题不会让任何页面变成无标题 |
| 4 | 左侧「后端」换成徽标图标,图标里两个字「海外」 | `.logo` 放 `.logo-mark`(32×32、圆角 10px、蓝色渐变、白字),抄 lead 端 `Login.vue` 的 `.brand-mark` 样式;展开时徽标右边补产品名「418后端玩家跟进」 |
| 5 | 侧栏收纳后要显示图标(原来 64px 窄栏里是空白 + 「后/端」两行折行) | 5 个菜单项各配**内联 SVG** 图标(`menuIcon(paths)` helper,`h('svg', ...)`),`n-menu` 的 `collapsed-icon-size=20` 生效;侧栏加 `v-model:collapsed="siderCollapsed"`,收纳时用 `v-if` 摘掉文字、徽标居中 |

**要点**:
- 菜单图标一律**内联 SVG**,不引图标库、不用 emoji(AGENTS.md 明令禁止)
- header 删掉标题后只剩操作区 → `.header-actions` 加 `margin-left: auto` 靠右(否则 `justify-content:space-between` + 单子元素会跑到左边)
- 徽标 `.logo-mark` 写死 `flex: 0 0 auto` + `white-space: nowrap`,64px 窄栏里也不会折行
- 侧栏 logo 展开 = [海外徽标] + 产品名「418后端玩家跟进」(14px/600,实测宽 109px,侧栏 200px 放得下);收纳 = 只剩徽标居中(`v-if` 直接摘掉文字,不做 CSS 隐藏,省一次重排)
- `route.meta.title` 在 router 里保留(以后要面包屑还能用),只是不再渲染到 header
- 验证:CDP 量到 `logoMark="海外"`、`headerText="开始接注册 | 已连接 | 果圆 | 登出"`(无标题无角色)、`roleTag=false`;侧栏收纳后 `siderW=64`、`textExists=false`、徽标 x=30(居中)、5 个图标都在

---

### 7.21 web 端侧栏折叠不显示图标(2026-11-04)

**现象**:web 端(主管后台)左侧菜单收纳成 64px 窄栏后,每项只剩一块空白高亮块,没有任何图标。

**根因**:naive-ui 的 `n-menu` 折叠后**只渲染 `icon` 字段**,没配 icon 就是纯空白 —— 不是 CSS 藏了,是 DOM 里根本没有 svg。

**修法**(和 7.20 第 5 条同一套做法):
- `web/src/layouts/MainLayout.vue` 加 `menuIcon(paths)` helper(`h('svg', ...)`,24×24 viewBox、stroke 1.8、`currentColor`),与 follow 端写法保持一致
- 品牌区改成 [绿色「418」徽标] + 文字「CRM」,折叠时 `.logo--collapsed` 只留徽标并居中
- ⚠️ **naive-ui 折叠后只显示父项 icon**,子菜单进浮层 —— 所以「系统管理」这个父项自己必须带 icon(齿轮),否则折叠后整个系统管理入口是空的

| 菜单 | 图标 | 菜单 | 图标 |
|------|------|------|------|
| 数据看板 | 四宫格 | 用户管理 | 单人 |
| 注册管理 | 剪贴板 | 部门管理 | 组织架构 |
| 玩家列表 | 双人 | 游戏管理 | 游戏手柄 |
| 订单数据 | 票据 | 配置中心 | 推子滑块 |
| 系统管理 | 齿轮 | 系统日志 | 文档 |

**新增出图脚本 `scripts/shot-web-sider.js`**(无头 Chrome 出图,复现步骤都在脚本里):
```powershell
# 1. 起无头 Chrome
chrome.exe --headless=new --disable-gpu --hide-scrollbars --no-first-run `
  --remote-debugging-port=9333 --user-data-dir=scripts\.chrome-profile `
  --window-size=1600,900 http://127.0.0.1:5273/login
# 2. 出图
node scripts\shot-web-sider.js http://127.0.0.1:9333 scripts\.shots
```
- 脚本内直接 `fetch('/api/v1/auth/login', {client:'web'})` 拿 token 写 localStorage;前端路由守卫 `router.beforeEach` 会自动 `fetchMe`,不用手点登录
- 折叠靠 `.click()` naive-ui 的 `.n-layout-toggle-button`(class 是这个,不是 `.n-layout-sider-trigger`)
- 临时 profile 目录用完要删;**删除必须用纯顶层 `rm -- "<path>"`**(PowerShell 里 `rm` 是 `Remove-Item` 别名,写成 `rm -- "x" ; 其他命令` 会绕过回收站被安全策略拦)

**验证**(`vue-tsc --noEmit` 之外的实际渲染断言):
- 展开态 `siderW=220`、`items=5`、`svgCount=6`
- 折叠态 `siderW=64`,5 个 `.n-menu-item-content` 里的 `<svg>` **全部存在且 20×20**
- 出图:`scripts/.shots/web-sider-{expanded,collapsed,collapsed-zoom}.png`

### 7.22 PowerShell 发 JSON 会把中文变成 `???`(2026-11-05)

**症状**:用 `Invoke-RestMethod -Body ($obj | ConvertTo-Json)` PUT `list_views` 后,
线上三个默认视图的**所有中文 label 全变成 `???`**,列表表头也跟着花掉。

**根因**:PS 5.1 的 `-Body` 传字符串时按 **ASCII** 编码发出,中文直接变 `?`。
浏览器里的 `fetch` 默认 UTF-8,所以**同一个接口从页面里调就没问题** —— 很容易误判成后端 bug。

**修法**(本轮已修正线上数据):
```powershell
$bytes = [System.Text.Encoding]::UTF8.GetBytes(($obj | ConvertTo-Json -Depth 12))
Invoke-RestMethod -Uri $uri -Method Put -Headers $h `
  -ContentType 'application/json; charset=utf-8' -Body $bytes
```

**顺带两个同源坑**:
- `.ps1` 脚本文件本身**也必须带 UTF-8 BOM**,否则 PS 5.1 按 GBK 读,脚本里的中文会把引号配对搞乱 → 整个脚本报语法错
- 写 `.ts` / `.vue` 也是同理(见本文开头「PowerShell 特殊事项」)
- **改线上 label 后要复核**:把「字段池 available-fields」当唯一真相源回填(见 6.18.5 第 2 条)

### 7.23 GORM `default` tag 会吃掉零值(2026-11-05)

**症状**:Go 里 `Currency: ""` 传下去,DB 里却写进了 `'CNY'`。

**根因**:GORM 的 struct tag 带 `default` 时,**零值字段会被跳过**,交给 DB 的列默认值。
所以想「不填就留空」,光在 Go 侧写 `""` 没用,必须把 tag 和 DB 列默认值一起改掉
(`default:''` + `go run ./cmd/migrate/` 让 AutoMigrate 同步列默认值)。

⚠️ 反过来也成立:老代码里 `default:'CNY'` 这种「兜底人民币」会悄悄覆盖业务判断,
本轮把 `orders.currency` / `upload_templates.currency` 都改成了 `default:''`。

### 7.24 CDP `DOM.setFileInputFiles` 的路径必须是规范化绝对路径(2026-11-05)

- 传**不存在的路径** → Chrome 会造一个 size=0 的空 File,页面照样显示文件名,但上传时 XHR 直接 `error`(status 0 / "Network Error")
- 路径里带 `..` 段(`scripts/../test_orders.csv`)也可能解析失败
- **正解**:`path.resolve()` 之后传,并且先 `fs.existsSync()` 确认文件在
- 文件要放在**真实位置**(本仓库的 CSV 在 `backend/scripts/`,不在仓库根 `scripts/`)

排查这类"Network Error"最快的办法:在页面里 hook `XMLHttpRequest.prototype.open/send`,
把 `send` 的 body 类型(`FormData`)、以及 `load/error/abort/timeout` 事件全打出来 —— 比猜快得多。

### 7.25 GORM `default:true` + bool 会把 false 写成 true(2026-11-05)

**症状**:新建的扩展字段被标成 `builtin=true`,于是「内置字段不可删除」的校验把它挡住,删不掉。

**根因**:7.23 说的是 string;**bool 更隐蔽** —— `Builtin bool \`gorm:"not null;default:true"\``,
Go 侧写 `Builtin: false` 时 GORM 认为是零值、直接跳过该字段,交给 DB 填 `true`。

**正解**:**bool 字段不要写 `default:true`**。要默认值就在创建代码里显式赋值,
tag 只留 `not null`(DB 列上的 default 保持不变,GORM 会显式写入 Go 的值)。

⚠️ 修复后历史脏数据要清洗 —— 迁移里 `correctBuiltinFlags()` 把 `storage=jsonb` 的记录统一置 `builtin=false`。

### 7.26 gin 不允许静态段与 `:id` 通配同层(2026-11-05)

`fieldDefs.GET("/:id", ...)` 和 `fieldDefs.GET("/restore-defaults", ...)` 同层会 panic:
`path segment conflicts with existing wildcard ':id'`。

**正解**:批量动作另开前缀(`/field-labels/restore-defaults`),或用子路径(`/field-definitions/:id/usage` 这种多段是安全的)。

### 7.27 编辑工具认行尾:前端源码是 CRLF,Go 源码是 LF(2026-11-05)

- `web/src` / `desktop-*/src` 的 `.ts` / `.vue` 工作区是 **CRLF**
- `backend/**/*.go` 是 **LF**

按 LF 写 `old_string` 去匹配 CRLF 文件会**静默匹配失败**(工具报 "Could not find the exact text"),
很容易误判成「内容不一样」然后改错地方。

**正解**:批量改前端前先把 `.ts`/`.vue` 统一转 LF,改完再转回 CRLF(保留各自 BOM 状态);
或者用 PowerShell 按行号删改(`[IO.File]::ReadAllLines` + 数组切片 + `WriteAllText`),
行号操作不受行尾影响、更稳。

⚠️ 转回时保留每个文件原本的 BOM 状态:`web/src/api/modules.ts` 等 `.ts` **没有 BOM**,
但 `.vue` **有 BOM**(用 `UTF8Encoding($true)` 写 `.vue`、`UTF8Encoding($false)` 写 `.ts`)。

### 7.28 重写组件时把模板删了,按钮点了没反应(2026-11-06)

**症状**:用户报「字段库的编辑和使用于这两个按钮没有反应」—— 但脚本化点击是好的。

**根因**:上一轮用 `write` 整体重写 `FieldLibrary.vue` 时,**只写了表格和 script,
把三个弹窗的模板一起弄丢了**。于是:

- 按钮还在(`openEdit` / `openUsage` 也在,`showEdit.value = true` 也执行了)
- 但模板里没有 `<n-modal>`,`show` 变成 true 也渲染不出东西 → **点了毫无反应**

**为什么难发现**:脚本用 CDP 跑的是**新代码**(每次都重新 `Page.navigate`),
用户的浏览器标签页可能还挂着**旧 bundle**,两边行为不一致。

**排查顺序**(下次照这个来,别急着改代码):

1. 先在用户**真实浏览器**里点一次复现(内置 Browser 面板能直接点)
2. `reload` 一次再点 —— 还不行就是真 bug
3. reload 后好了 → 就是**用户标签页的 bundle 是旧的**,让用户刷新,不是代码问题
4. 再不行才去看组件模板 / import

**教训**:整体重写 `.vue` 时,**模板和 script 必须成对改**。
新增交互要同步补模板(`<n-modal>` / `<n-form>` / `NDivider` 等组件还得补 import,
漏 import 只会报「Failed to resolve component」警告,不崩但也不渲染)。

⚠️ 另一个坑:`vue-tsc --noEmit` 只在**类型**层面检查,
「模板引用了没导入的组件」它会报 TS 错误,但**运行时只是警告**——
所以类型过了 ≠ 交互能跑,必须真点一次。

### 7.29 聚合查询的两个坑:GORM Session 与"静默返回 0"(2026-12-14)

**坑 1:`Session(&gorm.Session{NewDB: true})` 会把条件全清掉**

- `db.Session(&gorm.Session{})`(不带 NewDB)**是保留条件**的 —— 链上去的 `Where` 照常生效
- `db.Session(&gorm.Session{NewDB: true})` 则是**全新会话**:条件、Model 全没,
  SQL 会缺 `FROM`,`Scan` / `Count` 返回 0 且**不报错**
- 排查手法:把 GORM 日志打开(`logger.Default.LogMode(logger.Info)`)看它到底发了什么 SQL,
  别靠读 GORM 源码猜(`gorm.go` 的 `Session` 里 `clone: 1` 看着像"新建空 Statement",
  实际是**克隆**原 Statement、条件还在 —— 我就被源码带偏过一次)

**坑 2:聚合的 `Error` 不检查 = 失败也返回 0**

`Scan` / `Count` 的 error 被丢掉时,SQL 写错页面只看到"没有数据",排查方向会跑偏。

`/orders/stats` 这次重构就踩了:把各口径统一到一条基座查询之后,基座里的条件是
`WHERE status = 'paid'`,而按游戏趋势那条要 `LEFT JOIN games` —— `games` 表也有 `status` 列,
PG 直接报 `column reference "status" is ambiguous`,趋势整条查不出来。
（旧的按游戏查询自己写的是 `orders.status`,才没炸;抽成基座之后这层保护就没了。）

**改法**:聚合统一查 `err`,出错就返回 500;JOIN 之后 WHERE 里的列名**一律带表前缀**
(`orders.status` / `orders.lead_id` / `orders.game_id`)。

**顺带**:带条件的查询不要复用同一条(后面链的 `Select` / `Group` 会弄脏前面的),
要几条聚合就抽个基座函数、每条各取一次。

### 7.30 Tauri 打包版不能用 `location.href` 跳路由(2026-12-15)

**现象**:桌面端打包后,任何接口返回 401 → 拦截器 `window.location.href = '/login'`
→ 页面变成**白屏**(不是跳到登录页)。

**原因**:打包版前端资源走 Tauri 内置协议(`tauri://localhost` / Windows 上是
`http://tauri.localhost`),`location.href = '/login'` 是**真实网络导航**,
去访问一个内置协议里不存在的路径 → 拿不到 index.html → 白屏。
Vue Router 的 `router.replace('/login')` 走的是 `history.pushState`,
只改地址栏不重新加载 → 正常。

**⚠️ dev 版测不出来**:debug 版 Tauri exe 连的是 Vite dev server,而 Vite 有
history fallback(任何路径都返回 index.html)→ 旧写法在 dev 下看着好好的。

**怎么在本地复现打包版语义**(本轮验证用的办法):

1. `scripts/static-server.js` —— 一个**故意没有 history fallback** 的静态服务器
   (`/` → index.html,`/login` → 404),另外把 `/api` 转发到后端保持同源
2. 临时把 `src-tauri/tauri.conf.json` 的 `devUrl` 指向它
3. `cargo build`(`devUrl` 是编译期烧进 exe 的,见 7.1)
4. 启动 exe(带 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222`
   才能用 CDP 驱动 Tauri 的 WebView),用 `scripts/verify-desktop-auth-redirect.js` 验证
5. **验证完把 `devUrl` 改回去并重新 `cargo build`**

### 7.31 Go 的 channel 当锁用 = 自死锁(2026-12-15)

WS Hub 原来的注册 / 注销走 channel,而广播分支给慢客户端发消息失败时又往
`h.Unregister` 送 —— 那个 channel 只有一个消费者(`Run()` 自己),
**自己给自己发自己独占读的 channel** → `Run()` 卡死 → 之后没有任何客户端能注册。

**教训**:「用 channel 做控制流」时,发送方和接收方不能是同一条执行路径;
更稳的做法是**直接加锁**做注册 / 注销,channel 只用来传消息(单向、可丢弃)。
同理,广播入队要带超时 —— 队列满时宁可丢消息,也不能把调用方(webhook 的 HTTP 响应)拖住。

**顺带**:`RWMutex` 不可重入 —— 拿着 `RLock` 去要 `Lock` 必然死锁。
「收集慢客户端 → 出锁 → 注销」不能写成「持锁注销」。

### 7.32 dev-start 脚本末尾不要留长驻循环(2026-12-15)

`web/scripts/dev-start.ps1` 末尾原来有一段:
```powershell
try {
  while ($true) { Start-Sleep -Seconds 60 }
}
finally { Write-Host "Watcher ended..." }
```
看着像「让终端保持打开,Ctrl+C 才停」,实际有三个害处:

1. **串着调多个 dev-start 会全死** —— 一条命令里 `& a.ps1; & b.ps1; & c.ps1`,
   第一个不退出 → 整条命令挂死 → 平台超时把它连同子进程一起强杀 →
   **后面启动的服务全没了**(2026-12-15 踩过:一次把 web + 两个桌面端全带走,
   浏览器脚本接着全报 `Failed to fetch`)
2. 超时机制会把它当成「还没干完的活」反复拉起,制造僵尸进程
3. 跟 7.1.2 的约定直接冲突(脚本验证完成就 exit 0,子进程靠 `Start-Process` 脱离)

**正确写法**:验证完成就 `exit 0`。现在四个 dev-start 的风格统一了,
`scripts/verify-desktop-contracts.js` 会断言「末尾不许有 `while ($true)`」。

**顺带**:多个 dev-start 要**分次调用**,别串在同一条命令里 —— 前一个还没确认退出就调下一个,
出了问题很难定位是哪个。

### 7.33 Tauri CSP:dev 模式测不到,nonce 会把内联样式全拦掉(2026-12-15)

开 CSP(`app.security.csp`)时踩到的三件事,都不是看一眼配置能发现的:

1. **CSP 是编译期烧进 exe 的** —— 和 `devUrl` 一样(7.1),改完 `tauri.conf.json` 不重新
   `cargo build`,测的还是旧策略
2. **Windows 桌面端 dev 模式压根不套 CSP** —— dev 时 webview 直接加载 `devUrl`(Vite dev server),
   不走 `tauri://` 自定义协议,Tauri 的 `PROXY_DEV_SERVER` 只在 mobile 生效。
   → dev 里查不到 CSP 是**预期行为**;要验生产策略,临时去掉 `build.devUrl` 重新 build,
   应用就会走 `http://tauri.localhost`,CSP 这才生效(验完记得加回去再 build)
3. **Tauri 默认会往策略里塞 nonce,把 `'unsafe-inline'` 废掉** ——
   Tauri 在编译期给 HTML 内联的 `<style>`/`<script>` 塞 nonce 令牌,运行时把 nonce 加进
   `style-src`/`script-src`。而按 CSP 规范,**策略里出现 nonce 或 hash 时 `'unsafe-inline'` 被忽略** →
   Naive UI 运行时注入的所有 `<style>` 全被拦 → 界面变成没样式的裸 HTML
   (实测:表单没有边框、下拉框没样式、卡片没圆角,但**功能居然是好的**,
   光看「登录成功了」根本发现不了,必须截图看)
   → 修法:`app.security.dangerousDisableAssetCspModification: true`,策略原样下发

**判定 CSP 有没有真的生效,别用 CDP 的 `Runtime.evaluate` 测 eval** ——
V8 inspector 放行调试器发起的求值,**页面里 `new Function()` 不会被拦**,
看起来像「CSP 没生效」。要测就把探针写成**页面自己的同源脚本**
(本轮:`dist/__csp_probe__.js`,用 `<script src="/__csp_probe__.js">` 加载),
里面的 eval 才受 CSP 正常约束。

**顺带**:CSP 违规会同时出现在 `Log.entryAdded`(source=security)和 `securitypolicyviolation` 事件里;
`Log.enable` 会**回放**本次连接之前就缓冲在该页面里的旧条目 → 断言「没有违规」时
必须把**自己探针故意触发**的那些排除掉,否则永远假红。

### 7.34 `cargo build --release` 出来的不是生产包(2026-12-16)

Tauri 判断「dev 还是生产」**不是看编译 profile**,而是看 **tauri 这个 feature**:

```rust
// tauri/build.rs
let custom_protocol = has_feature("custom-protocol");
let dev = !custom_protocol;
```

不带这个 feature → `cfg(dev)` 成立 →
- 窗口照样去连 `tauri.conf.json` 的 `devUrl`(Vite dev server)
- 前端产物**根本不会被打进 exe**(`tauri-codegen` 的 `dev && dev_url.is_some()` 分支)

于是 `cargo build --release` 出来的「release 包」在没起 dev server 的机器上就是白屏,
**而且 cargo 一个错都不报**。本机实测:release exe 的 webview 停在
`http://localhost:5274/`,把 exe 里的字节读出来能看到 `localhost:5274`。

`cargo tauri build` 会自动带上这个 feature —— 但本机**没装 cargo-tauri CLI**,
所以必须手动带:

```powershell
cargo build --release --features custom-protocol
```

两个桌面的 `Cargo.toml` 里已经加了:

```toml
[features]
custom-protocol = ["tauri/custom-protocol"]
```

- **不能**把它放进 `default` —— 带了 debug 构建也走生产协议,dev 模式连不上 Vite
- 判断一次构建到底是不是生产包:看 `target/release/build/crm-desktop-*/output` 里
  有没有 `rustc-cfg=dev`(有就不是生产包)
- 打包脚本 `scripts\build-release.ps1` 里已经有这条断言

**顺带**:选哪条 CSP 也由 `cfg(dev)` 决定(`manager/mod.rs` 的 `csp()`):
- `cfg(dev)` 为真(没带 feature)→ 用 `dev_csp`,没配 `dev_csp` 才回落到 `csp`
- `cfg(dev)` 为假(带了 feature)→ **永远用 `csp`**(生产策略)

所以想验生产策略,有两条路:带 `--features custom-protocol` 构建(任何 profile),
或者 debug 构建但**临时去掉 `devCsp`**(AGENTS.md 6.28 用的就是后者)。
本轮最后还是用带 feature 的 release 包验的 —— 顺带证明这条链路真的通。

### 7.35 打包版里写死的相对路径会打到 Tauri 资源协议上(2026-12-16)

`desktop-lead/src/views/LeadNew.vue` 里原来写着:

```js
const uploadUrl = '/api/v1/upload'      // naive-ui n-upload 的 action
```

dev 下没问题(Vite 代理转发),但**打包版的前端是本地文件**(`http://tauri.localhost`),
相对路径会打到 Tauri 的自定义资源协议上 —— 那边的未知路径会**回落到 index.html**,
于是 naive-ui 的 `onFinish` 里 `JSON.parse('<!DOCTYPE html>...')` 直接炸,
**拖拽上传在打包版里完全不能用**(粘贴那条路走 axios,所以一直是好的,把这个坑盖住了)。

修法:用 `API_BASE_URL` 拼(`${API_BASE_URL}/upload`),dev 下还是相对路径、prod 下是绝对地址。

**为什么资源协议会返回 index.html**:Tauri 的 asset 协议找不到资源时会回落到 `index.html`
(为了支持 history 路由的 SPA)。所以**任何**打到 app origin 的相对路径都不会 404,
而是返回一段 HTML —— 表现为「接口返回了奇怪的东西」而不是「404」,排查时容易懵。

**顺带**:CI 的 `contracts` job 现在会扫两端前端源码,发现写死的 `'/api/v1/...'` 就红。

**同一处还挖出第二个 bug(粘贴上传)**:拖拽上传走 `handleUploadFinish`,
上传完会用 `fetchAuthedBlobUrl` 把预览换成**带 token 的 blob** ✓;
但**粘贴上传**(窗口 paste 事件)那条路直接把服务端的 `url` 塞进去,
从来没换过 blob → `/uploads` 是鉴权目录,`<img src>` 不带 Authorization → **预览是裂图**
(打包版里更直接:相对路径打到 tauri.localhost,`<img>` 是 `data-error="true"`)。
已改成两条路都换 blob。

**顺带**:自动化测试里用 CDP 的 `DOM.setFileInputFiles` 往**桌面端**塞文件时,
WebView2 会以「读不到文件」为由拒绝(`net::ERR_ACCESS_DENIED`)——
那是 WebView2 沙箱不给这个路径授权,不是应用的锅(真实用户从系统文件选择器选文件是有权限的)。
自动化里要验上传,用**内存里的 File**(走粘贴事件)而不是磁盘路径。

---

## 9. 测试数据约定

新建数据:
- 路由变动 → 老 1974 直跳看板(若需要)统一跳看板
- config?tab=扩展
- pool?tab=broadcast
- system/games?tab=upload / ?tab=partners

文件:`web/src/router/index.ts`

---

## 10. 新对话开局模板(给你或下一个 AI 看)

如果你是在新对话接手这个项目,**先读这份 AGENTS.md**,然后按这个顺序探查:

```
1. E:\MyProject\418CRMprogram\AGENTS.md           ← 你现在在读
2. E:\MyProject\418CRMprogram\README.md           ← 顶层概览
3. backend\.env + docker-compose.yml              ← 当前 DB / Redis 端口
4. Get-Process crm-desktop-lead, server, vite 等  ← 当前哪些服务在跑
5. git status / 用户最近文件                       ← 知道最近改了什么
6. 跟用户确认下一个任务                            ← 业务方向
```

不要假设服务都还在跑 —— 必须实测(Get-NetTCPConnection / Get-Process)。

---

## 11. 关键命令速查

```powershell
# 起后端
cd E:\MyProject\418CRMprogram\backend
.\scripts\dev-start.ps1
.\scripts\dev-stop.ps1

# 起 web
cd E:\MyProject\418CRMprogram\web
.\scripts\dev-start.ps1
.\scripts\dev-stop.ps1

# 起 desktop
cd E:\MyProject\418CRMprogram\desktop-lead   # 或 desktop-follow
.\scripts\dev-start.ps1
.\scripts\dev-stop.ps1

# 重新编译 Go 后端
cd E:\MyProject\418CRMprogram\backend
go build -o bin\server.exe .\cmd\server

# 重新编译 Tauri(改了 Rust 之后)
$env:Path = 'C:\Users\bancel\.cargo\bin;' + $env:Path
cd E:\MyProject\418CRMprogram\desktop-lead\src-tauri   # 或 desktop-follow
cargo build
# 然后 Stop-Process + 重启 dev-start.ps1(或直接启 .exe)

# 看 DB 表
docker exec crm-postgres psql -U crm -d crm_db -c "\dt"

# 备份 / 恢复数据库(备份在 backend\backups\,保留 14 天 / 30 份)
cd E:\MyProject\418CRMprogram\backend
.\scripts\backup-db.ps1
.\scripts\backup-db.ps1 -Restore -RestoreFile .\backups\crm_20261214_120000.dump

# 改 .env 后需要重启后端 / Vite / Tauri
```

---

**最后更新**:2026-12-14 · **安全 4 项 + 验证接进 CI**(6.22):`/uploads` 从「无鉴权静态目录 + 会列目录」改成鉴权后按文件下载(前端改 fetch 取 blob 转 objectURL,`<img src>` 不带 header 拿不到图);CORS 从「反射任意 Origin + Allow-Credentials」改成配置白名单(白名单外预检 403);登录加 Redis 限流(用户名 5 次 / IP 30 次,登录成功清零);webhook 负数金额与识别不出的 status 改为**拒收**(不再默认 paid 虚增业绩);CI 新增 `e2e-api`(硬门禁,374 项断言)与 `e2e-web`(浏览器层)两个 job,验证脚本的 psql 支持直连模式 · 前一轮:**`/orders/stats` 筛选口径**(6.21):A/B 分账 / 付费人数 / 趋势 / 待归属数原本**都不套 `game_id` 与日期筛选**(同一张卡里"总流水"是筛选后的、"前端/后端业绩"是全量的);看板传的 `start` / `end` 后端只认 `start_date` / `end_date` → 日期筛选完全不生效,「订单数据」卡片一直是全量数字 —— 现在统一走 `orderStatsBase()`(游戏 + 日期 + 可见范围),两个参数名都认,聚合出错返回 500 而不是静默给 0;看板 `dateRange()` 改成用本地日期(原来 `toISOString()` 给的是 UTC 日期,UTC+8 下 00:00~08:00 差一天)· 前一轮:**全面体检修复 7 步**(6.20):`.env` 之前完全不生效(viper 前缀重复 → 一直用源码默认的 JWT 密钥)、订单/付费/流失/统计补齐范围校验、批量入库的首单标记(同一批多笔充值全被算成首单)、不带时区的时间一律按本地时区解析、视图日期值统一成 `yyyy-MM-dd` 字符串(顺带修掉带筛选的视图在订单/注册/对接池三个列表上直接 500 的老 bug)、订单列表「游戏代码」列整列为「—」、认领注册的行锁是 GORM v1 写法等于没锁、`orders` 补部分唯一索引 `(game_id, order_no)`、导入文件 20MB 上限、数据库备份脚本 + 最小 CI(空库跑迁移)+ `.gitattributes` · 前一轮:**P19 多维表格落地**(6.19.16):列表页加**视图切换器**(玩家/订单/注册列表/后端「我的玩家」,单视图时显示成标签保证可见,切换后列 + 筛选 + 排序一起换);`list_views` 加 **filters / sorts** 两列,新增 `backend/internal/api/view_rules.go` 规则引擎(每个 entity 一张「字段 → SQL 表达式」映射表,配置里塞不进 SQL;列表接口收 `view_id` 才套用规则,总数也跟着筛);`ListViewEditor` 加「筛选条件」「排序」两张卡片;**玩家角色名进玩家表**(`PlayerSummary.latest_player_game_name`,玩家聚合 SQL 重写成 CTE + LATERAL,顺带干掉每行 4 次的 N+1 查询并补上 `first_paid_at`/`last_paid_at`);视图友好名统一抽到 `web/src/utils/viewNames.ts` · 前一轮:**P18.3 字段库改多维表格形态**(6.19.15):字段库按「语义键+值形态」分组(102 个落点 → 60 行,「玩家 ID」只占一行 + 标出在哪 4 张表);新增 `field_definitions.description` 白话说明列(出厂 60 条,解决「一堆同名字段分不清」);显示名改成**点一下就地改**(整组同义字段一次同步);「使用于」改成**行内视图复选框**(勾上=该列表显示/取消=隐藏,直接写 view.fields);视图友好名映射(「默认视图」→ 玩家列表/订单列表/我的玩家);顺带修 `lead.game_id` 在列表渲染成原始 ID 的坑(source_key='game' → 显示游戏名) · 前一轮:**P18.2 视图升为一等公民**(6.19.13):视图编排改成「数据表 → 视图 → 字段」三层,补齐视图新建/复制/重命名/删除/设默认(后端 API 早就齐了,是前端没接 —— 见 6.19.13);字段库「使用于」从只读改成双向,可把字段直接加入/移出任意视图的字段池;`ListViewEditor` 加 `viewId` prop(之前只能取默认视图,拿不到非默认视图);新增坑 7.28(重写组件时把弹窗模板弄丢 → 按钮点了没反应,教训:先在用户真实浏览器里点一次,reload 后好了就是用户 bundle 旧)· 待办 6.19.14:列表页视图切换器 + 视图筛选器(多维表格体验的另一半,等用户拍板) · 前一轮:P18.1 字段语义键重划 + 同义组标签统一(6.19.11 / 6.19.12):字段库加 `value_shape`(单值/多值/ID)列,同义判定改为「语义键 + 值形态」同时相同 —— 修掉「前端GS/后端GS」在字段库里有 5 个且含义不清的问题(ID / 名字 / 多值列表拆成三组,`released_by` 释放人独立),ID 类显示名加「 ID」后缀消歧;7 个同义组的出厂显示名统一(order 视角「关联注册」组去掉冗余「注册」前缀,`game_code`→游戏代码,`latest_username`→社交平台用户名,`lead_status`→注册状态),让「改一处全端生效」真正成立 · 更前:P18 字段中心(6.19):新增 `field_definitions` 表做字段定义唯一真相源 + `list_views` 加 view_kind/client 维度 + 显示名继承链 + 配置中心重组为「字段库/视图编排/字典管理/货币管理」+ 公共 formatters.ts + 扩展字段并入注册表 · P17 币种注册表 + 上传模板字段映射全量化 + 玩家手动导入页(6.18)。
