# API 接口文档

> 本文件按 `backend/internal/api/router.go` 的实际注册整理（2026-12-16 核对）。
> 改动路由后请同步改这里 —— 这份文档是给「不看代码的人」用的。

## 基础约定

| 项 | 约定 |
|----|------|
| 前缀 | 业务接口统一 `/api/v1`；文件下载 `/uploads`；健康检查 `/health`；WebSocket `/ws` |
| 鉴权 | `Authorization: Bearer <access_token>`；`/api/v1/auth/login`、`/api/v1/auth/refresh`、`/api/v1/orders/webhook/:partner_code`、`/health` 公开 |
| 统一响应 | `{ "code": 0, "message": "success", "data": {...} }`；`code=0` 成功，`1` 业务失败，`401/403/404/500` 与 HTTP 状态码一致 |
| 分页入参 | `page`（默认 1）、`page_size`（各接口默认值不同，上限 100~200） |
| 分页出参 | `data: { "list": [...], "total": 123, "page": 1, "page_size": 20 }` |
| 登录端标识 | 登录请求可带 `client`：`lead` / `follow` / `web`，后端按端校验角色（A 部账号登不了 follow 端，反之亦然）；不传 = 不限制 |
| 时间 | 一律 RFC3339（`2026-12-16T09:00:00+08:00`） |

## 角色

| 角色 | 值 | 说明 |
|------|-----|------|
| 管理员 | `admin` | 全部数据 |
| A 部主管 | `a_manager` | 自己 + 递归下属 |
| A 部组长 | `a_lead` | 自己 + 直属下属 |
| A 部员工 | `a_staff` | 只有自己 |
| B 部主管 | `b_manager` | 自己 + 递归下属 |
| B 部组长 | `b_lead` | 自己 + 直属下属 |
| B 部员工 | `b_staff` | 只有自己 |

数据范围以 `users.superior_id` 树计算（不依赖 `dept_id`），实现见 `backend/internal/api/scope.go`。

---

## 1. 鉴权

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| POST | `/api/v1/auth/login` | 公开 | 入参 `{username, password, client?, turnstile_token?}`；出参 `{access_token, refresh_token, expires_at, user}` |
| POST | `/api/v1/auth/refresh` | 公开 | 用 `refresh_token` 换新的 access token |
| GET | `/api/v1/auth/me` | 登录 | 当前用户信息 + 权限（`is_admin` 等） |
| POST | `/api/v1/auth/logout` | 登录 | 登出 |

> Turnstile：`CRM_TURNSTILE_SECRET` 为空时不校验；生产要开就把 secret 填上。
> JWT access token 有效期 24h，refresh 7d（`CRM_JWT_ACCESS_TTL` / `CRM_JWT_REFRESH_TTL`）。

## 2. 用户 / 部门（admin）

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/users` | admin | 列表；`keyword` / `status` 筛选 |
| POST | `/api/v1/users` | admin | 新建 |
| GET | `/api/v1/users/:id` | admin | 详情 |
| PUT | `/api/v1/users/:id` | admin | 更新（含 `superior_id` 上下级） |
| DELETE | `/api/v1/users/:id` | admin | 删除（软删） |
| POST | `/api/v1/users/:id/reset-password` | admin | 重置密码 |
| GET | `/api/v1/users/options` | admin | 下拉选项（成员列表） |
| GET/PUT | `/api/v1/users/me/settings` | 登录 | 个人设置（自己的） |
| GET/POST | `/api/v1/departments` | admin | 部门列表 / 新建 |
| GET/PUT/DELETE | `/api/v1/departments/:id` | admin | 详情 / 更新 / 删除 |

## 3. 基础数据

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/games` | 登录 | 游戏列表（下拉用） |
| GET | `/api/v1/games/:id` | 登录 | 游戏详情 |
| POST/PUT/DELETE | `/api/v1/games[/:id]` | admin | 增删改；合作方内联在游戏上（`partner_type` / `partner_config`） |
| GET | `/api/v1/dicts/categories` | 登录 | 字典分类（目前只有 `channel`） |
| GET | `/api/v1/dicts` | 登录 | 字典条目；`category` / `keyword` 筛选 |
| POST/GET/PUT/DELETE | `/api/v1/dicts[/:id]` | admin | 字典维护 |
| GET/POST | `/api/v1/broadcast-templates` | admin | 广播模板 |
| GET/PUT/DELETE | `/api/v1/broadcast-templates/:id` | admin | 模板维护 |
| POST | `/api/v1/broadcast-templates/render` | admin | 渲染模板（预览消息） |
| GET/POST | `/api/v1/currencies` | GET 登录 / POST admin | 币种注册表 |
| PUT/DELETE | `/api/v1/currencies/:code` | admin | 币种维护 |

## 4. 注册（lead）

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/leads` | 登录 | 注册列表；`status` / `game_id` / `channel` / `keyword` / 分页 |
| POST | `/api/v1/leads` | 登录 | 提交注册（桌面端 lead 的主流程） |
| GET | `/api/v1/leads/:id` | 范围内 | 详情；范围外 403 |
| PUT | `/api/v1/leads/:id` | 范围内 | 更新 |
| DELETE | `/api/v1/leads/:id` | 范围内 | 删除（软删） |
| POST | `/api/v1/leads/:id/claim` | 登录 | 认领 |
| POST | `/api/v1/leads/:id/release` | 组长以上 | 释放 |
| POST | `/api/v1/leads/:id/archive` | 范围内 | 归档 |
| POST | `/api/v1/leads/:id/mark-paid` | admin/主管/组长 | 标记付费 |
| POST | `/api/v1/leads/:id/unmark-paid` | admin/主管/组长 | 取消付费标记 |
| POST | `/api/v1/leads/:id/follow` | 登录 | 写跟进 |
| POST | `/api/v1/leads/:id/mark-lost` | 登录 | 手动标记流失 |
| POST | `/api/v1/leads/:id/mark-active` | 登录 | 手动标记激活 |
| PUT | `/api/v1/leads/:id/force-edit` | **admin** | 全字段强制改（玩家流转 / 数据调整），写审计 |
| GET | `/api/v1/leads/pool` | admin + B 部全员 | 注册对接池 |
| GET | `/api/v1/leads/reminders/today` | 登录 | 今日待办提醒 |
| POST/GET | `/api/v1/leads/:id/follow-records` | 范围内 | 跟进记录 |
| DELETE | `/api/v1/follow-records/:id` | 范围内 | 删跟进记录 |

## 5. 玩家（按 player_id + game_id 聚合）

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/players` | 登录 | 玩家列表（列头走 P10 列表视图） |
| GET | `/api/v1/players/kpi` | 登录 | KPI 卡 |
| GET | `/api/v1/players/:player_id/:game_id` | 登录 | 玩家详情（聚合 + 时间线 + 订单 + 跟进） |
| POST | `/api/v1/players/:player_id/active` | 登录 | 更新活跃时间（手动 / 合作方 / webhook） |
| POST | `/api/v1/players/import/preview` | admin | 上传导入预览 |
| POST | `/api/v1/players/import` | admin | 确认导入 |

## 6. 报表 / 看板

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/stats/overview` | 登录 | 4 卡总览 |
| GET | `/api/v1/stats/trend` | 登录 | 注册趋势 |
| GET | `/api/v1/stats/by-game` \| `/by-channel` \| `/by-country` | 登录 | 维度分布 |
| GET | `/api/v1/stats/funnel` | 登录 | 转化漏斗 |
| GET | `/api/v1/stats/top-staff` \| `/top-maintainer` | 登录 | 注册排行 / 维护排行 |
| GET | `/api/v1/stats/hourly` | 登录 | 时段分布 |
| GET | `/api/v1/stats/mine` | 登录 | 个人注册看板（只看自己） |
| GET | `/api/v1/stats/team` | 主管/组长 | 团队看板 |
| GET | `/api/v1/stats/team/members` | 主管/组长 | 成员 + 各自注册数 |
| GET | `/api/v1/stats/follow/mine` | 登录 | follow 端维护看板（只统计自己认领的） |

## 7. 订单

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/orders` | 按范围 | 订单列表（未归属的只有 admin 看得到） |
| GET | `/api/v1/orders/stats` | 按范围 | 营收聚合 |
| GET | `/api/v1/orders/:id` | 按范围 | 详情 |
| PATCH | `/api/v1/orders/:id/bind` | 按范围 | 绑定到注册 |
| DELETE | `/api/v1/orders/:id` | 按范围 | 删除 |
| POST | `/api/v1/orders/import/preview` | admin | 订单上传预览 |
| POST | `/api/v1/orders/import` | admin | 确认导入 |
| POST | `/api/v1/orders/webhook/:partner_code` | 公开（HMAC 验签） | 合作方回传订单；`partner_code` = 游戏的 `code`（合作方内联在 `games` 表上） |

## 8. 配置中心

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/lead-extension-fields` | 登录 | 扩展字段列表（`type=select` 的会带 `options`） |
| GET/POST/PUT/DELETE | `/api/v1/lead-extension-fields/admin[/:id]` | admin | 扩展字段维护 |
| GET | `/api/v1/list-views` | 登录 | 列表视图（`entity_type=player\|order\|follow_player`） |
| GET | `/api/v1/list-views/available-fields` | 登录 | 可选字段池 |
| GET | `/api/v1/list-views/filterable-fields` | 登录 | 可筛选字段 |
| GET/POST/PUT/DELETE | `/api/v1/list-views/:id` | admin | 视图维护 |
| POST | `/api/v1/list-views/:id/duplicate` | admin | 复制视图 |
| POST | `/api/v1/list-views/:id/set-default` | admin | 设为默认视图 |
| GET | `/api/v1/field-definitions` | 登录 | 字段注册表（字段中心的唯一真相源） |
| GET | `/api/v1/field-context` | 登录 | 视图 + 字段 + 最终显示名，一次拉完 |
| GET/POST/PUT/DELETE | `/api/v1/field-definitions/:id` | admin | 字段定义维护 |
| GET | `/api/v1/field-definitions/:id/usage` | admin | 字段被哪些地方用了 |
| POST | `/api/v1/field-labels/restore-defaults` | admin | 恢复出厂显示名 |
| GET/PUT | `/api/v1/system/configs/follow` | GET 登录 / PUT admin | follow 端系统配置 |
| GET/PUT | `/api/v1/system/configs/realtime` | GET 登录 / PUT admin | 实时通知配置（高额阈值等） |
| POST | `/api/v1/system/follow/scan` | admin | 手动触发每日扫描 |

## 9. 审计 / 上传 / 模板 / 合作方

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/api/v1/audit/logs` \| `/logs/:id` \| `/stats` \| `/write-stats` | admin | 操作审计 |
| POST | `/api/v1/upload` | 登录 | 多文件上传（字段名 `files` 或 `file` 都收） |
| POST | `/api/v1/upload/single` | 登录 | 单文件上传 |
| GET | `/api/v1/upload-templates` | admin | 上传模板列表（order / player 两种） |
| GET | `/api/v1/upload-templates/system-fields` | admin | 模板系统字段 |
| POST | `/api/v1/upload-templates/inspect-header` | admin | 解析上传表头 |
| GET/POST/PUT/DELETE | `/api/v1/upload-templates/:id` | admin | 模板维护 |
| GET/POST | `/api/v1/partners` | admin | 合作方 |
| GET/PUT/DELETE | `/api/v1/partners/:id` | admin | 合作方维护 |
| POST | `/api/v1/partners/:id/pull` | admin | 主动拉取订单 |
| POST | `/api/v1/partners/:id/regenerate-secret` | admin | 重置 HMAC 密钥 |

## 10. 文件下载 / WebSocket

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| GET | `/uploads/*filepath` | 登录（JWT） | 下载上传的截图 / 模板示例；**目录请求一律 404**，不会列目录 |
| GET | `/ws?token=<jwt>` | token 校验 | WebSocket；follow 角色连接后自动订阅 `follow:realtime` |

> `/uploads` 挂在 JWT 下面 → 浏览器 `<img src>` 不会带 Authorization，
> 前端要用带 token 取 blob 的方式（`desktop-lead/src/utils/authedFile.ts`），
> 否则预览裂图。
