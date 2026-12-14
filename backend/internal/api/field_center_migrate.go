package api

import (
	"crm-backend/internal/model"
)

// ==================== P17 字段中心：统一迁移入口 ====================

// FieldCenterMigrationResult 迁移结果
type FieldCenterMigrationResult struct {
	FieldsSeeded    int `json:"fields_seeded"`    // 新写入注册表的出厂字段数
	ExtFieldsMoved  int `json:"ext_fields_moved"` // 从旧扩展字段表搬过来的数量
	BuiltinFlagsCorrected int `json:"builtin_flags_corrected"` // 纠正的误标内置标记数量
	LabelsDisambiguated  int `json:"labels_disambiguated"`   // 显示名消歧修正数量
	DescriptionsFilled   int `json:"descriptions_filled"`    // 补齐白话说明的字段数
	ViewsNameFixed  int `json:"views_name_fixed"` // 修复损坏名的视图数
	ViewsLabelFixed int `json:"views_label_fixed"` // 收敛 label 副本的视图数
	ViewsDefaultFixed int `json:"views_default_fixed"` // 取消多余默认视图的数量
	ViewsTotal      int `json:"views_total"`      // 迁移后视图总数
	FieldsTotal     int `json:"fields_total"`     // 迁移后注册表字段总数
}

// MigrateFieldCenter 执行字段中心的全部迁移步骤（幂等，可反复跑）
//
// 步骤：
//  1. 出厂默认字段写入 field_definitions（缺失才插，不覆盖客户改过的显示名）
//  2. 旧 lead_extension_fields 表的数据搬进 field_definitions
//  3. 视图里存着的 label 副本收敛到注册表（与出厂一致的删掉 → 统一继承）
//  4. 默认视图种子（补齐 view_kind / client 维度 + 新增注册列表/对接池视图）
func (r *Router) MigrateFieldCenter(adminID uint) (FieldCenterMigrationResult, error) {
	var res FieldCenterMigrationResult

	// 1. 字段注册表种子
	before := r.countFieldDefinitions()
	if err := seedFieldDefinitions(r.DB, adminID); err != nil {
		return res, err
	}
	res.FieldsSeeded = r.countFieldDefinitions() - before

	// 2. 旧扩展字段表 → 注册表
	moved, err := r.MigrateExtensionFieldsToRegistry()
	if err != nil {
		return res, err
	}
	res.ExtFieldsMoved = moved

	// 2.1 清洗历史脏数据
	//
	// 2026-11-05 之前的 FieldDefinition.Builtin 带 `default:true` tag,
	// GORM 会把零值 false 跳过、交给 DB 填 true ——
	// 结果新建的扩展字段(storage=jsonb)被误标成内置字段,删不掉。
	// storage=jsonb 的必然是扩展字段,这里统一纠正。
	corrected, err := r.correctBuiltinFlags()
	if err != nil {
		return res, err
	}
	res.BuiltinFlagsCorrected = corrected

	// 2.2 显示名消歧（只在显示名还是旧出厂值时才改）
	disambiguated, err := r.applyLabelDisambiguations()
	if err != nil {
		return res, err
	}
	res.LabelsDisambiguated = disambiguated

	// 2.3 白话说明补齐（只在说明为空时才填，不覆盖客户自己写的）
	described, err := r.applyFieldDescriptions()
	if err != nil {
		return res, err
	}
	res.DescriptionsFilled = described

	// 3. 修复损坏的视图名（历史 ??? 遗留）—— 必须在 seed 之前，
	//    否则 name 对不上会造出重复视图
	fixedNames, err := r.repairViewNames()
	if err != nil {
		return res, err
	}
	res.ViewsNameFixed = fixedNames

	// 4. 视图 label 收敛（必须在注册表有数据之后做）
	fixed, err := r.migrateViewLabelsToRegistry()
	if err != nil {
		return res, err
	}
	res.ViewsLabelFixed = fixed

	// 5. 视图种子
	if err := seedListViews(r.DB, adminID); err != nil {
		return res, err
	}

	// 6. 同一维度只留一个默认视图
	fixedDefaults, err := r.ensureSingleDefaultView()
	if err != nil {
		return res, err
	}
	res.ViewsDefaultFixed = fixedDefaults

	// 7. 系统视图补列（P19：玩家视角新增「玩家角色名」）
	if _, err := r.ensureSystemViewsHaveField(string(model.ListViewEntityPlayer),
		map[string]interface{}{"code": "player_game_name", "width": 120, "align": "left"}, "latest_username"); err != nil {
		return res, err
	}
	if _, err := r.ensureSystemViewsHaveField(string(model.ListViewEntityFollowPlayer),
		map[string]interface{}{"code": "player_game_name", "width": 120, "align": "left"}, "latest_username"); err != nil {
		return res, err
	}

	res.FieldsTotal = r.countFieldDefinitions()
	var viewCount int64
	r.DB.Model(&model.ListView{}).Where("deleted_at IS NULL").Count(&viewCount)
	res.ViewsTotal = int(viewCount)
	return res, nil
}

// countFieldDefinitions 注册表字段总数
func (r *Router) countFieldDefinitions() int {
	var n int64
	r.DB.Model(&model.FieldDefinition{}).Where("deleted_at IS NULL").Count(&n)
	return int(n)
}

// correctBuiltinFlags 纠正被误标成内置字段的扩展字段
//
// 历史原因：FieldDefinition.Builtin 声明成 `gorm:"default:true"`，
// GORM 遇到零值 false 会跳过该字段、让 DB 填 true，
// 于是新建的扩展字段(storage=jsonb)被标成内置、无法删除。
// storage=jsonb 的必然是扩展字段 —— 统一纠正为 builtin=false。
func (r *Router) correctBuiltinFlags() (int, error) {
	res := r.DB.Model(&model.FieldDefinition{}).
		Where("storage = ? AND builtin = ? AND deleted_at IS NULL", model.FieldStorageJSONB, true).
		Update("builtin", false)
	if res.Error != nil {
		return 0, res.Error
	}
	return int(res.RowsAffected), nil
}

// labelDisambiguations 显示名消歧 / 同义组统一修正表
//
// 背景一：同一视角内出现两个完全同名的字段，列表里加这两列会看到两个同名列，
// 一个显示 ID 一个显示名字 —— 客户分不清哪个是哪个。
//
// 背景二：同一个 canonical_key + value_shape 的字段组里，出厂显示名各叫各的
// （如 order 视角叫「注册国家」、lead 视角叫「国家」），
// 于是「改一处全端生效」不成立 —— 同义字段得手动逐个改。
//
// 修正规则：**只在「当前显示名 == 旧出厂值」时才改**，
// 客户自己在配置中心改过的显示名一律不动。
var labelDisambiguations = []struct {
	Entity string
	Code   string
	From   string
	To     string
}{
	// ---- ID 类显示名加「 ID」后缀，避免同视角出现两个同名列 ----
	{string(model.FieldEntityLead), "creator_id", "前端GS", "前端GS ID"},
	{string(model.FieldEntityLead), "claimed_by", "后端GS", "后端GS ID"},
	{string(model.FieldEntityLead), "released_by", "释放人", "释放人 ID"},

	// ---- order 视角「关联注册」组去掉冗余的「注册」前缀 ----
	// 分组名本来就叫「关联注册」，列头再带「注册」纯属重复；
	// 去掉后 order 视角与 lead 视角同名同义组的叫法完全一致。
	{string(model.FieldEntityOrder), "lead_creator", "注册前端GS", "前端GS"},
	{string(model.FieldEntityOrder), "lead_claimer", "注册后端GS", "后端GS"},
	{string(model.FieldEntityOrder), "lead_player_country", "注册国家", "国家"},
	{string(model.FieldEntityOrder), "lead_region", "注册区服", "区服"},
	{string(model.FieldEntityOrder), "lead_is_target", "注册目标", "是否目标"},
	{string(model.FieldEntityOrder), "lead_player_username", "注册用户名", "社交平台用户名"},
	{string(model.FieldEntityOrder), "lead_player_game_name", "注册玩家名", "玩家角色名"},

	// ---- 同义组统一叫法（取最准确的那一个）----
	// game_code 装的是代码字符串，lead 视角本来就叫「游戏代码」；
	// 统一后与 lead.game_id（「游戏」，显示游戏名）也不会撞名。
	{string(model.FieldEntityPlayer), "game_code", "游戏", "游戏代码"},
	{string(model.FieldEntityOrder), "game_code", "游戏", "游戏代码"},
	{string(model.FieldEntityFollowPlayer), "game_code", "游戏", "游戏代码"},

	// player_username 是「社交平台账号」，与 player_game_name（「玩家角色名」，
	// 游戏内角色名）是两个东西 —— 统一叫「社交平台用户名」才不会混。
	{string(model.FieldEntityPlayer), "latest_username", "玩家名", "社交平台用户名"},
	{string(model.FieldEntityFollowPlayer), "latest_username", "玩家名", "社交平台用户名"},

	// lead_status 三个视角统一叫「注册状态」（lead 视角叫「状态」太泛，
	// 玩家/后端叫「最新注册状态」又太啰嗦）。
	{string(model.FieldEntityLead), "status", "状态", "注册状态"},
	{string(model.FieldEntityPlayer), "lead_status", "最新注册状态", "注册状态"},
	{string(model.FieldEntityFollowPlayer), "lead_status", "最新注册状态", "注册状态"},

	// ---- 2026-11-16：多值组与单值组同名，界面上还是分不清 ----
	//
	// P18.1 把 creator / creator_names / creator_id 按值形态拆了组，
	// 但出厂显示名沿用同一个「前端GS」—— 字段库里两行字一模一样，
	// 用户依然分不出哪个是「这一条注册是谁提交的」、哪个是「这个玩家被谁提交过」。
	// 多值组统一加「名单」后缀，跟单值组彻底区分开。
	{string(model.FieldEntityPlayer), "creator_names", "前端GS", "前端GS名单"},
	{string(model.FieldEntityFollowPlayer), "creator_names", "前端GS", "前端GS名单"},
	{string(model.FieldEntityPlayer), "claimer_names", "后端GS", "后端GS名单"},
	{string(model.FieldEntityFollowPlayer), "claimer_names", "后端GS", "后端GS名单"},

	// ---- 2026-11-16：叫法跟全站其它字段对齐 ----
	//
	// 「ID」太泛（玩家 ID / 订单 ID 都在别处），补成「注册单 ID」；
	// 「匹配 lead 数」中英混排，lead 是内部叫法，对外统一说「注册」；
	// 「提交时间」跟「入库时间」并列时容易混，补成「提交注册时间」。
	{string(model.FieldEntityLead), "id", "ID", "注册单 ID"},
	{string(model.FieldEntityOrder), "matched_lead_count", "匹配 lead 数", "匹配注册数"},
	{string(model.FieldEntityLead), "created_at", "提交时间", "提交注册时间"},
}

// applyLabelDisambiguations 应用显示名消歧
func (r *Router) applyLabelDisambiguations() (int, error) {
	fixed := 0
	for _, f := range labelDisambiguations {
		res := r.DB.Model(&model.FieldDefinition{}).
			Where("entity = ? AND code = ? AND label = ? AND deleted_at IS NULL", f.Entity, f.Code, f.From).
			Update("label", f.To)
		if res.Error != nil {
			return fixed, res.Error
		}
		fixed += int(res.RowsAffected)
	}
	return fixed, nil
}

// applyFieldDescriptions 补齐字段的白话说明
//
// 幂等：只在 description 为空且出厂说明表里有对应条目时才写，
// 客户自己改过的说明不会被覆盖。
//
// ⚠️ 按 canonical_key + value_shape 取说明 ——
//	同一语义键、不同值形态装的东西不同，说明必须分别写
//	（creator 单值姓名 / creator_names 多值名单 / creator_id 用户编号）。
func (r *Router) applyFieldDescriptions() (int, error) {
	var defs []model.FieldDefinition
	if err := r.DB.Where("canonical_key <> '' AND deleted_at IS NULL").Find(&defs).Error; err != nil {
		return 0, err
	}
	filled := 0
	for _, d := range defs {
		if d.Description != "" {
			continue
		}
		desc := fieldDescriptionLookup(d.CanonicalKey, d.ValueShape)
		if desc == "" {
			continue
		}
		res := r.DB.Model(&model.FieldDefinition{}).
			Where("id = ? AND (description IS NULL OR description = '')", d.ID).
			Update("description", desc)
		if res.Error != nil {
			return filled, res.Error
		}
		filled += int(res.RowsAffected)
	}
	return filled, nil
}

// MigrateFieldCenterForCLI 给 cmd/migrate 用的入口
func MigrateFieldCenterForCLI(r *Router, adminID uint) (FieldCenterMigrationResult, error) {
	return r.MigrateFieldCenter(adminID)
}
