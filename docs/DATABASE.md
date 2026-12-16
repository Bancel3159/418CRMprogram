# 数据库结构

> PostgreSQL 16。本文件按 `backend/internal/model/*.go` 的 GORM 模型整理（2026-12-16 核对）。
> 表结构由 `model.GetAllModels()` 自动迁移创建（`backend/cmd/server/main.go` 启动时执行），
> 改模型字段后**重启后端**就会自动加列；删列不会自动处理。

## 通用约定

| 项 | 约定 |
|----|------|
| 主键 | 业务表统一 `id bigserial`；字典类用 `code` / `key` 做字符串主键 |
| 软删 | 带 `DeletedAt` 的表删除后仍留行（`deleted_at` 非空即已删）；查询要带 `deleted_at IS NULL` |
| 时间 | `created_at` / `updated_at` 自动维护 |
| JSONB | 扩展字段、原始报文、视图字段配置等用 `jsonb` |
| 枚举 | Go 里是 string 类型 + 常量（如 `LeadStatus`），DB 里是 varchar |

## 表清单

### users —— 用户

| 字段 | 说明 |
|------|------|
| `id` | 主键 |
| `username` | 登录名（唯一） |
| `real_name` | 姓名 |
| `role` | `admin` / `a_manager` / `a_lead` / `a_staff` / `b_manager` / `b_lead` / `b_staff` |
| `dept_id` / `group_id` | 部门 / 组（**保留但前端不展示**，权限不靠它算） |
| `superior_id` | **直属上级**（自关联）—— 权限范围全靠这棵树算 |
| `status` | 账号状态 |
| `accept_orders` | follow 端「开始接注册」开关 |
| `last_login_at` | 最后登录时间 |

### departments —— 部门

`id` / `name` / `parent_id` / `type`（`DeptType`）/ 时间戳。

### games —— 游戏（合作方内联在这里）

| 字段 | 说明 |
|------|------|
| `code` | 唯一；**webhook 回传地址用它**：`POST /api/v1/orders/webhook/:partner_code` |
| `name` / `company` | 名称 / 厂商 |
| `status` | 游戏状态 |
| `partner_type` | `webhook` / `api` / `none` |
| `partner_config` | JSONB：webhook 时存 `hmac_secret` + `field_mappings` |
| `partner_enabled` | 计算字段 |

> 旧的 `partners` 表还在，但前端已不用（合作方改成内联在游戏上）。

### dicts —— 字典

`category` + `code` 唯一索引，`label` / `sort` / `status`。
目前只有 `channel` 一个分类（`country` / `community` / `region` / `follow_type` 已移除）。

### leads —— 注册（拉新记录）

13 个核心字段：

| 字段 | 说明 |
|------|------|
| `game_id` | 所属游戏 |
| `creator_id` | 提交人（前端 GS） |
| `channel` | 渠道（存字典 **code**，不是 label） |
| `player_username` | 渠道联系方式 |
| `player_game_name` | 玩家游戏名 |
| `player_id` | 玩家 ID（**订单匹配主键**，同一玩家进不同游戏 ID 不同） |
| `region` / `player_country` / `player_age` | 区服 / 国家 / 年龄 |
| `is_target` | `target` / `not_target` |
| `community` | 社群 |
| `token_code` | Discord auth token |
| `screenshots` | JSONB 数组，上传截图路径 |

状态与流转字段：

| 字段 | 说明 |
|------|------|
| `status` | `pending`（对接池）/ `claimed`（已对接）/ `archived`（归档） |
| `claimed_by` / `claimed_at` | 认领人 / 时间 |
| `released_by` / `released_at` | 释放人 / 时间 |
| `extension` | JSONB 扩展字段（值来自 `lead_extension_fields`） |
| `paid_mark` / `paid_marked_by` / `paid_marked_at` | 人工付费标记 |
| `paid_auto` | 系统算出（该玩家有 paid 订单） |
| `is_paid` | 运行期计算字段 = `paid_mark || paid_auto`，**不落库** |
| `is_lost` / `lost_at` / `lost_reason` / `reactivated_at` | 流失与再激活 |
| `last_player_active_at` | 玩家最后活跃时间 |
| `follow_count` / `last_follow_at` | 跟进次数 / 最后跟进时间 |

### lead_follow_records —— 跟进记录

`lead_id`（→ leads）、`follower_id`（→ users）、`follow_type`、`content`、时间戳。

### lead_reminders —— 跟进提醒（P11）

`lead_id` + `remind_type` + `remind_date` 唯一索引；`priority` / `status` / `note` / `completed_at` / `completed_by`。
（这张表有软删字段 `deleted_at`。）

### orders —— 订单

| 字段 | 说明 |
|------|------|
| `lead_id` | 归属的注册；**未归属（NULL）时只有 admin 看得到** |
| `game_id` / `player_id` / `order_no` / `amount` / `currency` | 订单本体 |
| `status` / `order_time` / `paid_at` / `is_first_charge` | 状态与时间（首充单独标记） |
| `source` | 来源（webhook / 上传导入 / API 拉取…） |
| `partner_id` | 来源合作方 |
| `attribution_status` / `attributed_at` / `attributed_by` / `matched_lead_count` | **归属结果**：`attributed` / `pending_attribution` / `ambiguous`；命中多条时是 pending，要人工介入 |
| `raw_payload` | JSONB 原始报文 |
| `import_batch` / `imported_by` | 导入批次与操作人 |

> 归档的 lead：订单归属是**两段式** —— 先试活跃注册，0 命中再退到 `archived` 里最新的一条
> （见 `backend/internal/service/attribution.go`）。

### partners —— 合作方（旧表，前端已不用）

`code` / `name` / `type` / `enabled` / `base_url` / `auth_config` / `cron_expr` / `field_mappings` / `hmac_secret` / `last_pulled_at` 等。

### list_views —— 列表视图（P10）

`entity_type`（`player` / `order` / `follow_player`）、`name`、`view_kind`、`client`、`is_default`、`is_system`，
`fields` / `filters` / `sorts` 三个 JSONB。
每个 entity 有一条 `is_system + is_default` 的记录，列表页的列头就是它。

### field_definitions —— 字段注册表（P17 字段中心）

字段定义的**唯一真相源**：`code`（+ `entity`）唯一、`label`（显示名）、`canonical_key`、`value_shape`、
`data_type`、`formatter`、`group_key` / `group_name`、`storage`、`source_key`、`ref_source`、`dict_category`、
`options`、`required`、`rules`、`in_forms`、`enabled`、`sort`。
改显示名 / 开关 / 分组不用改代码。

### lead_extension_fields —— 注册扩展字段

`code` 唯一、`label`、`type`、`required`、`enabled`、`sort`、
`options`（`type=select` 时：自定义 JSON 数组 **或** 引用 `dict_category`）、`dict_category`、`placeholder`。

### system_configs —— 系统配置

`key` 字符串主键 + `value` + `description`。
已用到的 key：`realtime.high_value_amount`（默认 100）、`realtime.enabled`（默认 true）、follow 端接单开关等。
（这张表**故意不加软删** —— key 是主键，删了会被默认值重填。）

### currencies —— 币种

`code` 字符串主键 / `name` / `symbol` / `sort` / `status` / `remark`。

### broadcast_templates —— 广播模板

`name` / `template` / `enabled` / `weight` / `remark`。

### upload_templates —— 上传模板（order / player）

`name` / `game_id` / `entity_type` / `column_mappings`(JSONB) / `time_format` / `status_mapping`(JSONB) /
`currency` / `sample_file_url` / `created_by`。

### audit_logs —— 操作审计

`user_id` / `username` / `role` / `action` / `target_type` / `target_id` / `target_label` /
`before` / `after` / `extension`（JSONB）/ `ip` / `user_agent` / `status` / `error_message` / `created_at`。
强制改玩家（P13）会把 `force_edit: true` 和精确 diff 写进 `extension`。

## 关系图（简）

```
users ──superior_id──▶ users            (上下级树,权限范围的唯一依据)
users ──dept_id / group_id──▶ departments

leads ──game_id──▶ games
leads ──creator_id / claimed_by / released_by / paid_marked_by──▶ users
leads ──player_id──(逻辑关联)──▶ orders.player_id + games.id

orders ──lead_id──▶ leads
orders ──game_id──▶ games
orders ──partner_id──▶ partners

lead_follow_records ──lead_id──▶ leads
lead_follow_records ──follower_id──▶ users
lead_reminders ──lead_id──▶ leads
```
