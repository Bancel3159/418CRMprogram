package model

import (
	"time"

	"gorm.io/gorm"
)

// LeadExtensionField 扩展字段定义（admin 配置,所有用户提交注册时按定义渲染）
//
// ⚠️ P17 字段中心后本表已「退役」：
//   - 新的字段定义统一存在 field_definitions 表（storage=jsonb 即为扩展字段）
//   - /lead-extension-fields 这组 API 已改为读写 field_definitions
//   - 本表保留仅用于：① 读旧数据做一次性迁移 ② AutoMigrate 不删历史表
//
// 设计目的:
//   - 默认注册表只有 13 个核心字段
//   - 管理员可在系统管理 → 扩展字段管理 增删改字段
//   - 字段存到 leads.extension jsonb 中(key = field.code)
//   - 前端按 enabled 字段动态渲染表单项
//
// DictCategory 联动(type=select 时):
//   - 设置后,选项从字典(dict 表)实时拉取;options 字段被忽略
//   - 适用于"渠道/国家/社群/区服"等系统级下拉
//   - 不设置则用 options(JSON 数组)作为静态选项
type LeadExtensionField struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"size:50;uniqueIndex;not null" json:"code"`   // 字段 key(英文/拼音,作为 JSON key)
	Label     string    `gorm:"size:100;not null" json:"label"`            // 字段显示名(中文)
	Type      FieldDataType `gorm:"size:20;not null" json:"type"`           // 字段类型
	Required  bool      `gorm:"not null;default:false" json:"required"`     // 是否必填
	Enabled   bool      `gorm:"not null;index" json:"enabled"` // 是否启用（GORM 不写 default:true，否则零值 false 会被 DB 默认值覆盖）
	Sort      int       `gorm:"not null;default:0" json:"sort"`            // 排序
	Options   JSONB     `gorm:"type:jsonb" json:"options"`                  // select 时的候选项 [{"label":"微信","value":"wechat"}]
	DictCategory string `gorm:"size:50" json:"dict_category"`               // 引用字典分类(type=select 时); 设置后从字典表实时拉选项
	Placeholder string   `gorm:"size:200" json:"placeholder"`               // 输入提示
	Remark    string    `gorm:"type:text" json:"remark"`                     // 管理员备注

	CreatedBy *uint      `gorm:"index" json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 表名
func (LeadExtensionField) TableName() string {
	return "lead_extension_fields"
}
