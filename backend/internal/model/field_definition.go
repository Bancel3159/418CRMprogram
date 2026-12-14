package model

import (
	"time"

	"gorm.io/gorm"
)

// FieldEntity 字段所属实体（数据视角）
//
// 一个"语义字段"在不同视角下是两条记录：
//   - lead   注册视角（一行 = 一条注册单）
//   - player 玩家视角（一行 = 一个玩家的多注册聚合）
//
// 两者通过 CanonicalKey 关联，用来保证同一个语义字段在各页面显示名一致。
type FieldEntity string

const (
	FieldEntityLead         FieldEntity = "lead"          // 注册（lead 维度）
	FieldEntityPlayer       FieldEntity = "player"        // 玩家聚合（web 端玩家列表）
	FieldEntityFollowPlayer FieldEntity = "follow_player" // 后端玩家列表（数据源同 player）
	FieldEntityOrder        FieldEntity = "order"         // 订单
	FieldEntityUser         FieldEntity = "user"          // 用户
	FieldEntityGame         FieldEntity = "game"          // 游戏
	FieldEntityFollowRecord FieldEntity = "follow_record" // 跟进记录
)

// IsValid 校验 entity
func (e FieldEntity) IsValid() bool {
	switch e {
	case FieldEntityLead, FieldEntityPlayer, FieldEntityFollowPlayer,
		FieldEntityOrder, FieldEntityUser, FieldEntityGame, FieldEntityFollowRecord:
		return true
	}
	return false
}

// FieldStorage 字段的存储位置
type FieldStorage string

const (
	// FieldStorageColumn 实体列（leads.player_country 这类真实列）
	FieldStorageColumn FieldStorage = "column"
	// FieldStorageJSONB 扩展字段（值存在 leads.extension JSONB 里）
	FieldStorageJSONB FieldStorage = "jsonb"
	// FieldStorageDerived 聚合字段（后端 JOIN + GROUP BY 算出来，API 直接返回）
	FieldStorageDerived FieldStorage = "derived"
)

// IsValid 校验 storage
func (s FieldStorage) IsValid() bool {
	switch s {
	case FieldStorageColumn, FieldStorageJSONB, FieldStorageDerived:
		return true
	}
	return false
}

// FieldDataType 字段的数据类型（决定表单控件 + 展示方式）
type FieldDataType string

const (
	FieldTypeStr      FieldDataType = "text"     // 单行文本
	FieldTypeStrArea  FieldDataType = "textarea" // 多行文本
	FieldTypeNum      FieldDataType = "number"   // 数字
	FieldTypeDate     FieldDataType = "date"     // 日期
	FieldTypeDateTime FieldDataType = "datetime" // 日期时间
	FieldTypeSelect   FieldDataType = "select"   // 下拉（选项来自 RefSource / Options）
	FieldTypeBool     FieldDataType = "bool"     // 是/否
	FieldTypeUpload   FieldDataType = "upload"   // 文件上传（截图）
)

// IsValid 校验 data_type
func (t FieldDataType) IsValid() bool {
	switch t {
	case FieldTypeStr, FieldTypeStrArea, FieldTypeNum, FieldTypeDate,
		FieldTypeDateTime, FieldTypeSelect, FieldTypeBool, FieldTypeUpload:
		return true
	}
	return false
}

// FieldValueShape 字段的值形态
//
// 同一个业务概念在不同字段里可能是三种不同的值形态，
// 列宽 / 排序 / 导出都不一样，不能当成同一个字段合并：
//   - single 单值（一条注册单的前端GS姓名）
//   - multi  多值（一个玩家被多个 GS 提交过 → 姓名数组）
//   - id     ID / 外键（提交人的用户 ID）
type FieldValueShape string

const (
	FieldShapeSingle FieldValueShape = "single"
	FieldShapeMulti  FieldValueShape = "multi"
	FieldShapeID     FieldValueShape = "id"
)

// IsValid 校验 value_shape
func (s FieldValueShape) IsValid() bool {
	switch s {
	case FieldShapeSingle, FieldShapeMulti, FieldShapeID:
		return true
	}
	return false
}

// FieldDefinition 字段注册表 —— 全系统字段定义的唯一真相源
//
// 设计目标（AGENTS 6.17 字段中心）：
//   - 改字段显示名 / 开关 / 分组，不用改代码重新编译，配置中心直接生效
//   - 内置字段（实体列 / 聚合字段）与扩展字段（JSONB）统一在一张表里，
//     配置中心是一个入口而不是两个
//   - 列表视图（list_views）只存 code + 覆盖项（width/align/label 覆盖），
//     显示名默认继承本表，避免 label 双份副本互相漂移
//
// 关键字段：
//   - Code       视角内唯一的字段标识，前端用它取值
//   - Entity     数据视角，决定字段来自哪张表/哪个接口
//   - Label      默认显示名（视图可覆盖）
//   - CanonicalKey 语义键，跨视角统一显示名用（如 player_country）
//   - Storage    column / jsonb / derived，决定取值路径和写入路径
//   - SourceKey  jsonb 时的 JSON key；derived 时的 API 取数键
//   - RefSource  选项来源：game / user / currency / dict:<category>
//   - Builtin    true = 内置字段（不可删除，只能禁用）；false = 扩展字段（可增删）
type FieldDefinition struct {
	ID uint `gorm:"primaryKey" json:"id"`

	Code   string      `gorm:"size:80;not null;uniqueIndex:idx_fd_entity_code,where:deleted_at IS NULL" json:"code"`
	Entity FieldEntity `gorm:"size:30;not null;uniqueIndex:idx_fd_entity_code,where:deleted_at IS NULL;index" json:"entity"`
	Label  string      `gorm:"size:100;not null" json:"label"`

	// CanonicalKey 语义键。同一语义 + 同一值形态的字段登记同一个值，
	// 配置中心改显示名时可一键同步（如 lead.creator_name 与 order.lead_creator）
	//
	// ⚠️ 不同值形态必须分开：creator_id(ID) / creator(单值名字) / creator_names(多值数组)
	//    混在一组会导致改一个显示名波及形态不同的字段。
	CanonicalKey string `gorm:"size:80;index" json:"canonical_key"`

	// ValueShape 值形态：single / multi / id
	//
	// ⚠️ default:'single' 是给 AutoMigrate 加列用的 —— 新增 not null 列时
	// 没有列默认值会直接失败(已有行无处填值)。字符串零值 "" 被 DB 填成 'single' 正好合理。
	ValueShape FieldValueShape `gorm:"size:20;not null;default:'single'" json:"value_shape"`

	DataType  FieldDataType `gorm:"size:20;not null;default:'text'" json:"data_type"`
	Formatter string        `gorm:"size:30;not null;default:'default'" json:"formatter"`

	// 分组（表单卡片 / 字段库分组）
	GroupKey  string `gorm:"size:50;index" json:"group_key"`
	GroupName string `gorm:"size:50" json:"group_name"`

	Storage   FieldStorage `gorm:"size:20;not null;default:'column'" json:"storage"`
	SourceKey string       `gorm:"size:80" json:"source_key"`

	// 选项来源：game / user / currency / dict:<category>
	RefSource string `gorm:"size:50" json:"ref_source"`
	// 字典分类（type=select 且 ref_source 为空时，可直接指定 dict:<category> 的简写）
	DictCategory string `gorm:"size:50" json:"dict_category"`
	// 静态选项 [{"label":"微信","value":"wechat"}]
	//
	// ⚠️ 用 JSONList(数组) 而不是 JSONB(对象)：
	// 旧的 lead_extension_fields.options 声明成 map[string]interface{}，
	// 但前端一直按 JSON 数组提交,Go 反序列化直接报错 —— 带自定义候选项的扩展字段从来存不进去。
	// 这里改用数组类型修掉它。
	Options JSONList `gorm:"type:jsonb" json:"options"`

	// 表单相关
	Required    bool   `gorm:"not null;default:false" json:"required"`
	Rules       JSONB  `gorm:"type:jsonb" json:"rules"` // {min,max,minLen,maxLen,pattern}
	Placeholder string `gorm:"size:200" json:"placeholder"`
	// InForms 是否参与录入表单（提交注册 / 跟进等）
	InForms bool `gorm:"not null;default:false" json:"in_forms"`

	// Description 白话说明：这个字段到底是什么、装的是什么东西
	//
	// ⚠️ 与 Remark（内部备注）分开 —— 说明是给客户看的，
	//    用于解决「字段库里一堆同名字段，不知道哪个是哪个」的困惑。
	//    按 canonical_key + value_shape 出厂填充，客户可改。
	Description string `gorm:"type:text" json:"description"`

	// Builtin 内置字段（不可删除，只能改显示名 / 开关）
	//
	// ⚠️ 这里刻意不写 `default:true`：
	// GORM 遇到带 default 的字段是零值(false)时会跳过该字段、交给 DB 填默认值,
	// 结果是「新建扩展字段时 builtin 被写成 true」——
	// 去掉 default tag 后 GORM 会显式写入 false,DB 列上的 default 保持不变。
	Builtin bool `gorm:"not null" json:"builtin"`
	Enabled bool `gorm:"not null;index" json:"enabled"`
	Sort    int  `gorm:"not null;default:0" json:"sort"`
	Remark  string `gorm:"type:text" json:"remark"`

	CreatedBy *uint         `gorm:"index" json:"created_by"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 表名
func (FieldDefinition) TableName() string {
	return "field_definitions"
}

// CanDelete 是否允许删除
//
// 内置字段（实体列 / 聚合字段）不开放删除，只能改显示名或禁用 ——
// 用户 2026-11-05 明确「核心字段集固定，只改显示名/开关」。
// 扩展字段（JSONB）可自由增删。
func (f FieldDefinition) CanDelete() bool {
	return !f.Builtin
}
