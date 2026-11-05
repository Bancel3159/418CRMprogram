# 桌面端开发说明

> 端口说明：2026-10-13 起 Vite 从 517x 迁到 527x（Windows 排除端口范围 5041-5240 吞了 5173-5175）。

## desktop-lead（前端提交）

员工用于提交新注册。

### 启动方式（开发模式，纯 Vite）

```bash
cd desktop-lead
pnpm install
pnpm dev  # http://localhost:5274
```

### Tauri 打包（生产模式）

需要先安装 Rust + Tauri CLI：

```bash
# 安装 Rust（已有）
# 安装 Tauri CLI
cargo install tauri-cli --version "^2.0"

# 启动 Tauri 桌面窗口（同时启 Vite）
cd desktop-lead
cargo tauri dev

# 打包
cargo tauri build
```

### 默认登录

- `p14_beike / test123`（A 部前端GS）
- `p14_qingtian / test123`（A 部组长）

---

## desktop-follow（维护端）

员工从注册对接池抢单，跟进玩家。

### 启动方式（开发模式）

```bash
cd desktop-follow
pnpm install
pnpm dev  # http://localhost:5275
```

### Tauri 打包

```bash
cd desktop-follow
cargo tauri dev
cargo tauri build
```

### 默认登录

- `p14_guoyuan / test123`（B 部员工）
- `p14_ningchuan / test123`（B 部组长）
- `p14_wangguan / test123`（B 部主管）
- `admin / admin123`（管理员，调试用）

> 登录请求会带 `client: "follow"`，后端按端校验角色（follow 端 = admin + B 部），不匹配直接拒登。
> A 部账号（`p14_beike` / `p14_qingtian` 等）请去 desktop-lead 提交端登录。

### 核心功能

1. **今日待办**：跟进提醒按优先级排序，写完跟进自动标记完成
2. **注册对接池实时推送**：WebSocket 监听新注册，进入桌面端弹窗提醒，可按游戏筛选
3. **抢单 + 自动复制 token**：点击"抢单"瞬间，token 自动写入剪贴板
4. **我的玩家**：玩家维度列表，列由配置中心的「玩家列表字段配置」决定
5. **玩家详情**：13 字段 + token 一键复制 + 流转时间线 + 玩家档案（充值记录）+ 写跟进
6. **维护看板**：认领数 / 待跟进 / 已付费 / 已流失 + 每日趋势
7. **实时通知**：付费订单、高额订单、玩家重新激活（任务栏闪 + 系统 toast）

---

## 后端依赖

两个桌面端都依赖 Go 后端在 `localhost:8080` 运行。
Vite dev server 已配置 `/api` 代理到后端，`/ws` 代理 WebSocket。

启动后端：

```bash
cd backend
.\bin\server.exe
```
