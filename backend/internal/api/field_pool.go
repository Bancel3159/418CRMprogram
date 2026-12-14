package api

import (
	"gorm.io/gorm"

	"crm-backend/internal/model"
)

// ==================== 字段注册表：种子定义 ====================
//
// P17 字段中心：字段定义从 Go 静态变量搬进 DB（field_definitions 表）。
// 本文件保留一份「出厂默认清单」作为 seed 源 —— 只在字段缺失时插入，
// 绝不覆盖客户已经在配置中心改过的显示名。
//
// 恢复出厂显示名由 admin 在配置中心手动触发（见 restoreDefaultFieldLabels）。

// fieldSeedDef 出厂默认字段定义（一条 = field_definitions 的一行）
type fieldSeedDef struct {
	Code         string
	Entity       model.FieldEntity
	Label        string
	CanonicalKey string
	// ValueShape 值形态：single / multi / id，留空按 single
	ValueShape model.FieldValueShape
	DataType   model.FieldDataType
	Formatter  string
	GroupKey   string
	GroupName  string
	Storage    model.FieldStorage
	SourceKey  string
	RefSource  string
	Options    []map[string]string
	InForms    bool
	Sort       int
}

// —— 分组常量（前端字段库 / 表单卡片按这个分组展示）——
const (
	grpLeadBasic      = "lead_basic"
	grpLeadBasicName  = "前端提交"
	grpLeadPlayerInfo = "player_info"
	grpLeadPlayerName = "玩家信息"
	grpLeadExtra      = "extra"
	grpLeadExtraName  = "补充信息"
	grpLeadFlow       = "lead_flow"
	grpLeadFlowName   = "流转状态"
	grpLeadTime       = "lead_time"
	grpLeadTimeName   = "时间"
)

// ==================== entity = lead（注册视角）====================

var leadFieldSeedDefs = []fieldSeedDef{
	{Code: "id", Entity: model.FieldEntityLead, Label: "注册单 ID", CanonicalKey: "lead_id", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageDerived, SourceKey: "id", Sort: 10},
	{Code: "game_id", Entity: model.FieldEntityLead, Label: "游戏", CanonicalKey: "game_id", ValueShape: model.FieldShapeID, DataType: model.FieldTypeSelect, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, SourceKey: "game", RefSource: "game", InForms: true, Sort: 20},
	{Code: "game_code", Entity: model.FieldEntityLead, Label: "游戏代码", CanonicalKey: "game_code", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageDerived, SourceKey: "game.code", Sort: 30},
	{Code: "creator_id", Entity: model.FieldEntityLead, Label: "前端GS ID", CanonicalKey: "creator_id", ValueShape: model.FieldShapeID, DataType: model.FieldTypeSelect, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, RefSource: "user", InForms: false, Sort: 40},
	{Code: "creator_name", Entity: model.FieldEntityLead, Label: "前端GS", CanonicalKey: "creator", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageDerived, SourceKey: "creator", Sort: 41},
	{Code: "channel", Entity: model.FieldEntityLead, Label: "渠道", CanonicalKey: "channel", DataType: model.FieldTypeSelect, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, RefSource: "dict:channel", InForms: true, Sort: 50},
	{Code: "player_username", Entity: model.FieldEntityLead, Label: "社交平台用户名", CanonicalKey: "player_username", DataType: model.FieldTypeStr, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, InForms: true, Sort: 60},
	{Code: "player_country", Entity: model.FieldEntityLead, Label: "国家", CanonicalKey: "player_country", DataType: model.FieldTypeStr, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, InForms: true, Sort: 70},
	{Code: "player_age", Entity: model.FieldEntityLead, Label: "年龄", CanonicalKey: "player_age", DataType: model.FieldTypeNum, GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, InForms: true, Sort: 80},
	{Code: "is_target", Entity: model.FieldEntityLead, Label: "是否目标", CanonicalKey: "is_target", DataType: model.FieldTypeSelect, Formatter: "target_tag", GroupKey: grpLeadBasic, GroupName: grpLeadBasicName, Storage: model.FieldStorageColumn, InForms: true, Options: []map[string]string{{"label": "目标", "value": "target"}, {"label": "非目标", "value": "not_target"}}, Sort: 90},

	{Code: "region", Entity: model.FieldEntityLead, Label: "区服", CanonicalKey: "region", DataType: model.FieldTypeStr, GroupKey: grpLeadPlayerInfo, GroupName: grpLeadPlayerName, Storage: model.FieldStorageColumn, InForms: true, Sort: 100},
	{Code: "player_game_name", Entity: model.FieldEntityLead, Label: "玩家角色名", CanonicalKey: "player_game_name", DataType: model.FieldTypeStr, GroupKey: grpLeadPlayerInfo, GroupName: grpLeadPlayerName, Storage: model.FieldStorageColumn, InForms: true, Sort: 110},
	{Code: "player_id", Entity: model.FieldEntityLead, Label: "玩家 ID", CanonicalKey: "player_id", DataType: model.FieldTypeStr, GroupKey: grpLeadPlayerInfo, GroupName: grpLeadPlayerName, Storage: model.FieldStorageColumn, InForms: true, Sort: 120},

	{Code: "community", Entity: model.FieldEntityLead, Label: "DC社群", CanonicalKey: "community", DataType: model.FieldTypeStr, GroupKey: grpLeadExtra, GroupName: grpLeadExtraName, Storage: model.FieldStorageColumn, InForms: true, Sort: 130},
	{Code: "token_code", Entity: model.FieldEntityLead, Label: "Token 码", CanonicalKey: "token_code", DataType: model.FieldTypeStr, GroupKey: grpLeadExtra, GroupName: grpLeadExtraName, Storage: model.FieldStorageColumn, InForms: true, Sort: 140},
	{Code: "remark", Entity: model.FieldEntityLead, Label: "备注", CanonicalKey: "remark", DataType: model.FieldTypeStrArea, GroupKey: grpLeadExtra, GroupName: grpLeadExtraName, Storage: model.FieldStorageColumn, InForms: true, Sort: 150},
	{Code: "screenshots", Entity: model.FieldEntityLead, Label: "截图", CanonicalKey: "screenshots", DataType: model.FieldTypeUpload, GroupKey: grpLeadExtra, GroupName: grpLeadExtraName, Storage: model.FieldStorageColumn, InForms: true, Sort: 160},

	{Code: "status", Entity: model.FieldEntityLead, Label: "注册状态", CanonicalKey: "lead_status", DataType: model.FieldTypeSelect, Formatter: "lead_status_tag", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Options: []map[string]string{{"label": "等待对接", "value": "pending"}, {"label": "已对接", "value": "claimed"}, {"label": "已流失", "value": "archived"}}, Sort: 170},
	{Code: "claimed_by", Entity: model.FieldEntityLead, Label: "后端GS ID", CanonicalKey: "claimed_by_id", ValueShape: model.FieldShapeID, DataType: model.FieldTypeSelect, GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, RefSource: "user", Sort: 180},
	{Code: "claimed_by_name", Entity: model.FieldEntityLead, Label: "后端GS", CanonicalKey: "claimer", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageDerived, SourceKey: "claimed_by_user", Sort: 185},
	{Code: "claimed_at", Entity: model.FieldEntityLead, Label: "认领时间", CanonicalKey: "claimed_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Sort: 190},
	{Code: "released_by", Entity: model.FieldEntityLead, Label: "释放人 ID", CanonicalKey: "released_by", ValueShape: model.FieldShapeID, DataType: model.FieldTypeSelect, GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, RefSource: "user", Sort: 200},
	{Code: "released_at", Entity: model.FieldEntityLead, Label: "释放时间", CanonicalKey: "released_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Sort: 210},
	{Code: "paid_mark", Entity: model.FieldEntityLead, Label: "人工标记付费", CanonicalKey: "paid_mark", DataType: model.FieldTypeBool, Formatter: "paid_tag", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Sort: 220},
	{Code: "is_paid", Entity: model.FieldEntityLead, Label: "是否付费", CanonicalKey: "is_paid", DataType: model.FieldTypeBool, Formatter: "paid_tag", GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageDerived, SourceKey: "is_paid", Sort: 230},
	{Code: "is_lost", Entity: model.FieldEntityLead, Label: "是否流失", CanonicalKey: "is_lost", DataType: model.FieldTypeBool, GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Sort: 240},
	{Code: "lost_reason", Entity: model.FieldEntityLead, Label: "流失原因", CanonicalKey: "lost_reason", DataType: model.FieldTypeStr, GroupKey: grpLeadFlow, GroupName: grpLeadFlowName, Storage: model.FieldStorageColumn, Sort: 250},

	{Code: "created_at", Entity: model.FieldEntityLead, Label: "提交注册时间", CanonicalKey: "lead_created_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: grpLeadTime, GroupName: grpLeadTimeName, Storage: model.FieldStorageColumn, Sort: 260},
	{Code: "updated_at", Entity: model.FieldEntityLead, Label: "更新时间", CanonicalKey: "updated_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: grpLeadTime, GroupName: grpLeadTimeName, Storage: model.FieldStorageColumn, Sort: 270},
	{Code: "last_player_active_at", Entity: model.FieldEntityLead, Label: "最后活跃", CanonicalKey: "last_player_active_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: grpLeadTime, GroupName: grpLeadTimeName, Storage: model.FieldStorageColumn, Sort: 280},
}

// ==================== entity = player（玩家聚合视角）====================

var playerFieldSeedDefs = []fieldSeedDef{
	{Code: "game_code", Entity: model.FieldEntityPlayer, Label: "游戏代码", CanonicalKey: "game_code", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "game_code", Sort: 10},
	{Code: "player_id", Entity: model.FieldEntityPlayer, Label: "玩家 ID", CanonicalKey: "player_id", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "player_id", Sort: 20},
	{Code: "latest_username", Entity: model.FieldEntityPlayer, Label: "社交平台用户名", CanonicalKey: "player_username", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_username", Sort: 30},
	{Code: "player_game_name", Entity: model.FieldEntityPlayer, Label: "玩家角色名", CanonicalKey: "player_game_name", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "player_info", GroupName: "玩家信息", Storage: model.FieldStorageDerived, SourceKey: "latest_player_game_name", Sort: 35},
	{Code: "latest_country", Entity: model.FieldEntityPlayer, Label: "国家", CanonicalKey: "player_country", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_country", Sort: 40},
	{Code: "latest_is_target", Entity: model.FieldEntityPlayer, Label: "是否目标", CanonicalKey: "is_target", DataType: model.FieldTypeStr, Formatter: "target_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_is_target", Sort: 50},
	{Code: "latest_region", Entity: model.FieldEntityPlayer, Label: "区服", CanonicalKey: "region", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_region", Sort: 60},
	{Code: "latest_channel", Entity: model.FieldEntityPlayer, Label: "渠道", CanonicalKey: "channel", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_channel", Sort: 70},
	{Code: "is_paid", Entity: model.FieldEntityPlayer, Label: "是否付费", CanonicalKey: "is_paid", DataType: model.FieldTypeBool, Formatter: "paid_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "is_paid", Sort: 80},
	{Code: "lead_status", Entity: model.FieldEntityPlayer, Label: "注册状态", CanonicalKey: "lead_status", DataType: model.FieldTypeStr, Formatter: "lead_status_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "lead_status", Sort: 90},

	{Code: "lead_count", Entity: model.FieldEntityPlayer, Label: "注册数", CanonicalKey: "lead_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "lead_count", Sort: 100},
	{Code: "creator_names", Entity: model.FieldEntityPlayer, Label: "前端GS名单", CanonicalKey: "creator_names", ValueShape: model.FieldShapeMulti, DataType: model.FieldTypeStr, Formatter: "user_list", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "creator_names", Sort: 110},
	{Code: "claimer_names", Entity: model.FieldEntityPlayer, Label: "后端GS名单", CanonicalKey: "claimer_names", ValueShape: model.FieldShapeMulti, DataType: model.FieldTypeStr, Formatter: "user_list", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "claimer_names", Sort: 120},

	{Code: "first_lead_at", Entity: model.FieldEntityPlayer, Label: "首次注册", CanonicalKey: "first_lead_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "lead_time", GroupName: "时间", Storage: model.FieldStorageDerived, SourceKey: "first_lead_at", Sort: 130},
	{Code: "last_lead_at", Entity: model.FieldEntityPlayer, Label: "最后注册", CanonicalKey: "last_lead_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "lead_time", GroupName: "时间", Storage: model.FieldStorageDerived, SourceKey: "last_lead_at", Sort: 140},

	{Code: "follow_count", Entity: model.FieldEntityPlayer, Label: "跟进数", CanonicalKey: "follow_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "follow_count", Sort: 150},
	{Code: "last_follow_at", Entity: model.FieldEntityPlayer, Label: "最后跟进", CanonicalKey: "last_follow_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_at", Sort: 160},
	{Code: "last_follow_type", Entity: model.FieldEntityPlayer, Label: "最后跟进类型", CanonicalKey: "last_follow_type", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_type", Sort: 170},
	{Code: "last_follow_content", Entity: model.FieldEntityPlayer, Label: "最后跟进内容", CanonicalKey: "last_follow_content", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_content", Sort: 180},

	{Code: "order_count", Entity: model.FieldEntityPlayer, Label: "订单数", CanonicalKey: "order_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "order_count", Sort: 190},
	{Code: "paid_order_count", Entity: model.FieldEntityPlayer, Label: "已付订单", CanonicalKey: "paid_order_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "paid_order_count", Sort: 200},
	{Code: "total_order_amount", Entity: model.FieldEntityPlayer, Label: "总金额", CanonicalKey: "total_order_amount", DataType: model.FieldTypeNum, Formatter: "money", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "total_order_amount", Sort: 210},
	{Code: "currencies", Entity: model.FieldEntityPlayer, Label: "货币", CanonicalKey: "currency", DataType: model.FieldTypeStr, Formatter: "currency_list", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "currencies", Sort: 220},
	{Code: "first_paid_at", Entity: model.FieldEntityPlayer, Label: "首次付费", CanonicalKey: "first_paid_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "first_paid_at", Sort: 230},
	{Code: "last_paid_at", Entity: model.FieldEntityPlayer, Label: "最后付费", CanonicalKey: "last_paid_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "last_paid_at", Sort: 240},
}

// ==================== entity = follow_player（后端玩家）====================
//
// 数据源与 web 端玩家列表完全一致(都是 playerApi.list 的 PlayerSummary)，
// 只是配置分开：admin 在「视图编排」里单独排版。

var followPlayerFieldSeedDefs = []fieldSeedDef{
	{Code: "game_code", Entity: model.FieldEntityFollowPlayer, Label: "游戏代码", CanonicalKey: "game_code", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "game_code", Sort: 10},
	{Code: "player_id", Entity: model.FieldEntityFollowPlayer, Label: "玩家 ID", CanonicalKey: "player_id", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "player_id", Sort: 20},
	{Code: "latest_username", Entity: model.FieldEntityFollowPlayer, Label: "社交平台用户名", CanonicalKey: "player_username", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_username", Sort: 30},
	{Code: "player_game_name", Entity: model.FieldEntityFollowPlayer, Label: "玩家角色名", CanonicalKey: "player_game_name", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "player_info", GroupName: "玩家信息", Storage: model.FieldStorageDerived, SourceKey: "latest_player_game_name", Sort: 35},
	{Code: "latest_country", Entity: model.FieldEntityFollowPlayer, Label: "国家", CanonicalKey: "player_country", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_country", Sort: 40},
	{Code: "latest_is_target", Entity: model.FieldEntityFollowPlayer, Label: "是否目标", CanonicalKey: "is_target", DataType: model.FieldTypeStr, Formatter: "target_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_is_target", Sort: 50},
	{Code: "latest_region", Entity: model.FieldEntityFollowPlayer, Label: "区服", CanonicalKey: "region", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_region", Sort: 60},
	{Code: "latest_channel", Entity: model.FieldEntityFollowPlayer, Label: "渠道", CanonicalKey: "channel", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "latest_channel", Sort: 70},
	{Code: "is_paid", Entity: model.FieldEntityFollowPlayer, Label: "是否付费", CanonicalKey: "is_paid", DataType: model.FieldTypeBool, Formatter: "paid_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "is_paid", Sort: 80},
	{Code: "lead_status", Entity: model.FieldEntityFollowPlayer, Label: "注册状态", CanonicalKey: "lead_status", DataType: model.FieldTypeStr, Formatter: "lead_status_tag", GroupKey: "lead_basic", GroupName: "前端提交", Storage: model.FieldStorageDerived, SourceKey: "lead_status", Sort: 90},
	{Code: "lead_count", Entity: model.FieldEntityFollowPlayer, Label: "注册数", CanonicalKey: "lead_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "lead_count", Sort: 100},
	{Code: "creator_names", Entity: model.FieldEntityFollowPlayer, Label: "前端GS名单", CanonicalKey: "creator_names", ValueShape: model.FieldShapeMulti, DataType: model.FieldTypeStr, Formatter: "user_list", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "creator_names", Sort: 110},
	{Code: "claimer_names", Entity: model.FieldEntityFollowPlayer, Label: "后端GS名单", CanonicalKey: "claimer_names", ValueShape: model.FieldShapeMulti, DataType: model.FieldTypeStr, Formatter: "user_list", GroupKey: "lead_aggregation", GroupName: "聚合", Storage: model.FieldStorageDerived, SourceKey: "claimer_names", Sort: 120},
	{Code: "follow_count", Entity: model.FieldEntityFollowPlayer, Label: "跟进数", CanonicalKey: "follow_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "follow_count", Sort: 130},
	{Code: "last_follow_at", Entity: model.FieldEntityFollowPlayer, Label: "最后跟进", CanonicalKey: "last_follow_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_at", Sort: 140},
	{Code: "last_follow_type", Entity: model.FieldEntityFollowPlayer, Label: "最后跟进类型", CanonicalKey: "last_follow_type", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_type", Sort: 150},
	{Code: "last_follow_content", Entity: model.FieldEntityFollowPlayer, Label: "最后跟进内容", CanonicalKey: "last_follow_content", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "follow_record", GroupName: "后端跟进", Storage: model.FieldStorageDerived, SourceKey: "last_follow_content", Sort: 160},
	{Code: "order_count", Entity: model.FieldEntityFollowPlayer, Label: "订单数", CanonicalKey: "order_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "order_count", Sort: 170},
	{Code: "paid_order_count", Entity: model.FieldEntityFollowPlayer, Label: "已付订单", CanonicalKey: "paid_order_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "paid_order_count", Sort: 180},
	{Code: "total_order_amount", Entity: model.FieldEntityFollowPlayer, Label: "总金额", CanonicalKey: "total_order_amount", DataType: model.FieldTypeNum, Formatter: "money", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "total_order_amount", Sort: 190},
	{Code: "currencies", Entity: model.FieldEntityFollowPlayer, Label: "货币", CanonicalKey: "currency", DataType: model.FieldTypeStr, Formatter: "currency_list", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "currencies", Sort: 200},
	{Code: "first_paid_at", Entity: model.FieldEntityFollowPlayer, Label: "首次付费", CanonicalKey: "first_paid_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "first_paid_at", Sort: 210},
	{Code: "last_paid_at", Entity: model.FieldEntityFollowPlayer, Label: "最后付费", CanonicalKey: "last_paid_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_summary", GroupName: "订单聚合", Storage: model.FieldStorageDerived, SourceKey: "last_paid_at", Sort: 220},
}

// ==================== entity = order（订单视角）====================

var orderFieldSeedDefs = []fieldSeedDef{
	{Code: "order_no", Entity: model.FieldEntityOrder, Label: "订单号", CanonicalKey: "order_no", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 10},
	{Code: "player_id", Entity: model.FieldEntityOrder, Label: "玩家 ID", CanonicalKey: "player_id", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 20},
	{Code: "game_code", Entity: model.FieldEntityOrder, Label: "游戏代码", CanonicalKey: "game_code", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, SourceKey: "game.code", Sort: 30},
	{Code: "amount", Entity: model.FieldEntityOrder, Label: "金额", CanonicalKey: "amount", DataType: model.FieldTypeNum, Formatter: "money", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 40},
	{Code: "status", Entity: model.FieldEntityOrder, Label: "订单状态", CanonicalKey: "order_status", DataType: model.FieldTypeStr, Formatter: "order_status_tag", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 50},
	{Code: "source", Entity: model.FieldEntityOrder, Label: "来源", CanonicalKey: "order_source", DataType: model.FieldTypeStr, Formatter: "source_tag", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 60},
	{Code: "attribution_status", Entity: model.FieldEntityOrder, Label: "归属状态", CanonicalKey: "attribution_status", DataType: model.FieldTypeStr, Formatter: "attribution_tag", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 70},
	{Code: "is_first_charge", Entity: model.FieldEntityOrder, Label: "是否首充", CanonicalKey: "is_first_charge", DataType: model.FieldTypeBool, Formatter: "first_charge_tag", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 80},
	{Code: "matched_lead_count", Entity: model.FieldEntityOrder, Label: "匹配注册数", CanonicalKey: "matched_lead_count", DataType: model.FieldTypeNum, Formatter: "number", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 90},
	{Code: "remark", Entity: model.FieldEntityOrder, Label: "备注", CanonicalKey: "remark", DataType: model.FieldTypeStrArea, Formatter: "default", GroupKey: "order_core", GroupName: "订单核心", Storage: model.FieldStorageColumn, Sort: 100},

	{Code: "order_time", Entity: model.FieldEntityOrder, Label: "下单时间", CanonicalKey: "order_time", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_time", GroupName: "时间", Storage: model.FieldStorageColumn, Sort: 110},
	{Code: "paid_at", Entity: model.FieldEntityOrder, Label: "支付时间", CanonicalKey: "order_paid_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_time", GroupName: "时间", Storage: model.FieldStorageColumn, Sort: 120},
	{Code: "attributed_at", Entity: model.FieldEntityOrder, Label: "归属时间", CanonicalKey: "attributed_at", DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_time", GroupName: "时间", Storage: model.FieldStorageColumn, Sort: 130},
	{Code: "created_at", Entity: model.FieldEntityOrder, Label: "入库时间", CanonicalKey: "order_created_at", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeDateTime, Formatter: "datetime", GroupKey: "order_time", GroupName: "时间", Storage: model.FieldStorageColumn, Sort: 140},

	{Code: "lead_player_username", Entity: model.FieldEntityOrder, Label: "社交平台用户名", CanonicalKey: "player_username", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.player_username", Sort: 150},
	{Code: "lead_player_game_name", Entity: model.FieldEntityOrder, Label: "玩家角色名", CanonicalKey: "player_game_name", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.player_game_name", Sort: 160},
	{Code: "lead_player_country", Entity: model.FieldEntityOrder, Label: "国家", CanonicalKey: "player_country", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.player_country", Sort: 170},
	{Code: "lead_region", Entity: model.FieldEntityOrder, Label: "区服", CanonicalKey: "region", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.region", Sort: 180},
	{Code: "lead_is_target", Entity: model.FieldEntityOrder, Label: "是否目标", CanonicalKey: "is_target", DataType: model.FieldTypeStr, Formatter: "target_tag", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.is_target", Sort: 190},
	{Code: "lead_creator", Entity: model.FieldEntityOrder, Label: "前端GS", CanonicalKey: "creator", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.creator", Sort: 200},
	{Code: "lead_claimer", Entity: model.FieldEntityOrder, Label: "后端GS", CanonicalKey: "claimer", ValueShape: model.FieldShapeSingle, DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "lead_joined", GroupName: "关联注册", Storage: model.FieldStorageDerived, SourceKey: "lead.claimed_by_user", Sort: 210},

	{Code: "attributor", Entity: model.FieldEntityOrder, Label: "归属操作人", CanonicalKey: "attributor", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_meta", GroupName: "元数据", Storage: model.FieldStorageColumn, Sort: 220},
	{Code: "importer", Entity: model.FieldEntityOrder, Label: "导入人", CanonicalKey: "importer", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_meta", GroupName: "元数据", Storage: model.FieldStorageColumn, Sort: 230},
	{Code: "import_batch", Entity: model.FieldEntityOrder, Label: "导入批次", CanonicalKey: "import_batch", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_meta", GroupName: "元数据", Storage: model.FieldStorageColumn, Sort: 240},
	{Code: "partner", Entity: model.FieldEntityOrder, Label: "合作方", CanonicalKey: "partner", DataType: model.FieldTypeStr, Formatter: "default", GroupKey: "order_meta", GroupName: "元数据", Storage: model.FieldStorageColumn, Sort: 250},
	{Code: "currency", Entity: model.FieldEntityOrder, Label: "货币", CanonicalKey: "currency", DataType: model.FieldTypeStr, Formatter: "currency_tag", GroupKey: "order_meta", GroupName: "元数据", Storage: model.FieldStorageColumn, Sort: 260},
}

// allFieldSeedDefs 全部出厂默认字段
func allFieldSeedDefs() []fieldSeedDef {
	out := make([]fieldSeedDef, 0, 128)
	out = append(out, leadFieldSeedDefs...)
	out = append(out, playerFieldSeedDefs...)
	out = append(out, followPlayerFieldSeedDefs...)
	out = append(out, orderFieldSeedDefs...)
	return out
}

	// seedFieldDefinitions 把出厂默认字段写入 field_definitions（幂等）
	//
	// 策略分两类：
	//   - 缺失的字段 → 插入
	//   - 已存在的字段 → **只校正结构元数据**(canonical_key / value_shape)，
	//     绝不覆盖客户改过的 label。
	//     这样「语义键分组规则」调整后,重跑一次迁移就能生效,而客户改过的显示名不会被冲掉。
	func seedFieldDefinitions(db *gorm.DB, adminID uint) error {
	defs := allFieldSeedDefs()
	for _, d := range defs {
	shape := d.ValueShape
	if shape == "" {
	shape = model.FieldShapeSingle
	}
	opts := model.JSONList{}
	for _, o := range d.Options {
	opts = append(opts, map[string]interface{}{"label": o["label"], "value": o["value"]})
	}
	
	// 已存在 → 只校正 canonical_key / value_shape
	var exist model.FieldDefinition
	err := db.Where("entity = ? AND code = ? AND deleted_at IS NULL", d.Entity, d.Code).
	First(&exist).Error
	if err == nil {
	fix := map[string]interface{}{}
	if exist.CanonicalKey != d.CanonicalKey {
	fix["canonical_key"] = d.CanonicalKey
	}
	if exist.ValueShape != shape {
	fix["value_shape"] = shape
	}
	// source_key：出厂有取数路径、而当前为空时补上（客户自己设过的不动）
	//
	// 例：lead.game_id 的取数路径是 "game" —— 列表里要显示游戏名而不是原始 ID。
	if d.SourceKey != "" && exist.SourceKey == "" {
	fix["source_key"] = d.SourceKey
	}
	if len(fix) > 0 {
	if err := db.Model(&model.FieldDefinition{}).Where("id = ?", exist.ID).
	Updates(fix).Error; err != nil {
	return err
	}
	}
	continue
	}
	
	fd := model.FieldDefinition{
	Code: d.Code,
	Entity: d.Entity,
	Label: d.Label,
	CanonicalKey: d.CanonicalKey,
	ValueShape: shape,
	DataType: d.DataType,
	Formatter: d.Formatter,
	GroupKey: d.GroupKey,
	GroupName: d.GroupName,
	Storage: d.Storage,
	SourceKey: d.SourceKey,
	RefSource: d.RefSource,
	Options: opts,
	Required: false,
	InForms: d.InForms,
	Builtin: true,
	Enabled: true,
	Sort: d.Sort,
	Description: fieldDescriptionLookup(d.CanonicalKey, shape),
	CreatedBy: &adminID,
	}
	if err := db.Create(&fd).Error; err != nil {
	return err
	}
	}
	return nil
	}

// SeedFieldDefinitionsForCLI 提供给 cmd/seed 调用的入口
func SeedFieldDefinitionsForCLI(r *Router, adminID uint) error {
	return seedFieldDefinitions(r.DB, adminID)
}

// ==================== 字段池读取（从 DB）====================

// ListViewAvailableField 字段池里的单个字段元数据（前端字段池面板用）
type ListViewAvailableField struct {
	Code      string `json:"code"`       // 字段标识（前端用这个匹配）
	Label     string `json:"label"`      // 显示名
	Source    string `json:"source"`     // 数据来源分类（= 注册表的 group_key）
	Formatter string `json:"formatter"`  // 格式化器
	GroupKey  string `json:"group_key"`  // 分组 key（前端按组展示）
	GroupName string `json:"group_name"` // 分组中文名
	Entity    string `json:"entity"`     // 所属实体
	Storage   string `json:"storage"`    // column / jsonb / derived
}

// getFieldPoolFromDB 从 field_definitions 读字段池
//
// entity 视角字段 + 扩展字段（storage=jsonb，code 加 extension. 前缀）。
// 扩展字段在所有实体视角下都可用 —— 它存的是 leads.extension，列表按前缀引用。
func (r *Router) getFieldPoolFromDB(entity model.FieldEntity) []ListViewAvailableField {
	out := make([]ListViewAvailableField, 0, 64)

	var defs []model.FieldDefinition
	r.DB.Where("entity = ? AND enabled = ? AND deleted_at IS NULL", entity, true).
		Order("sort ASC, id ASC").Find(&defs)

	for _, d := range defs {
		out = append(out, ListViewAvailableField{
			Code:      d.Code,
			Label:     d.Label,
			Source:    d.GroupKey,
			Formatter: d.Formatter,
			GroupKey:  d.GroupKey,
			GroupName: d.GroupName,
			Entity:    string(d.Entity),
			Storage:   string(d.Storage),
		})
	}

	// 扩展字段：storage=jsonb，跨实体可用
	var exts []model.FieldDefinition
	r.DB.Where("storage = ? AND enabled = ? AND deleted_at IS NULL", model.FieldStorageJSONB, true).
		Order("sort ASC, id ASC").Find(&exts)
	for _, d := range exts {
		out = append(out, ListViewAvailableField{
			Code:      "extension." + d.Code,
			Label:     d.Label,
			Source:    "extension",
			Formatter: extensionFormatter(d.DataType),
			GroupKey:  "extension",
			GroupName: "自定义扩展字段",
			Entity:    string(d.Entity),
			Storage:   string(d.Storage),
		})
	}

	return out
}

// extensionFormatter 扩展字段的默认格式化器（按数据类型推）
func extensionFormatter(t model.FieldDataType) string {
	switch t {
	case model.FieldTypeNum:
		return "number"
	case model.FieldTypeDate:
		return "date"
	case model.FieldTypeDateTime:
		return "datetime"
	case model.FieldTypeBool:
		return "paid_tag"
	}
	return "default"
}