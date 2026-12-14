package model

import (
	"time"

	"gorm.io/gorm"
)

// ListViewEntityType 列表视图所属实体
type ListViewEntityType string

const (
	ListViewEntityPlayer ListViewEntityType = "player" // 玩家列表(web 端)
	ListViewEntityOrder  ListViewEntityType = "order"  // 订单列表(web 端)
	// ListViewEntityFollowPlayer 后端(follow)「我的玩家」列表 —— 与 web 端玩家列表分开配置
	ListViewEntityFollowPlayer ListViewEntityType = "follow_player"
	// ListViewEntityLead 注册（lead 维度）—— 注册管理列表 / 对接池 / 详情 / 提交表单共用
	ListViewEntityLead ListViewEntityType = "lead"
	// ListViewEntityFollowRecord 跟进记录
	ListViewEntityFollowRecord ListViewEntityType = "follow_record"
)

// IsValid 校验 entity_type
func (e ListViewEntityType) IsValid() bool {
	switch e {
	case ListViewEntityPlayer, ListViewEntityOrder, ListViewEntityFollowPlayer,
		ListViewEntityLead, ListViewEntityFollowRecord:
		return true
	}
	return false
}

// ListViewKind 视图用途
type ListViewKind string

const (
	ListViewKindTable  ListViewKind = "table"  // 列表（列编排）
	ListViewKindForm   ListViewKind = "form"   // 录入表单（分组 + 控件）
	ListViewKindDetail ListViewKind = "detail" // 详情展示（描述列表）
)

// IsValid 校验 view_kind
func (k ListViewKind) IsValid() bool {
	switch k {
	case ListViewKindTable, ListViewKindForm, ListViewKindDetail:
		return true
	}
	return false
}

// ListViewClient 视图所属客户端
type ListViewClient string

const (
	ListViewClientWeb    ListViewClient = "web"    // web 后台
	ListViewClientLead   ListViewClient = "lead"   // desktop-lead 前端录入
	ListViewClientFollow ListViewClient = "follow" // desktop-follow 后端
)

// IsValid 校验 client
func (c ListViewClient) IsValid() bool {
	switch c {
	case ListViewClientWeb, ListViewClientLead, ListViewClientFollow:
		return true
	}
	return false
}

// ListView 列表视图（管理员可配置）
//
// 同一份数据源（玩家 / 订单 / 注册）可以有多个视图，每个视图独立配置字段顺序、宽度、对齐、formatter。
// MVP 阶段 UI 只编辑每个 entity 的默认视图（is_default=true 且 is_system=true 的那个）。
// 数据模型为多视图预留，后续可扩展 UI 暴露视图切换器。
//
// 设计要点：
//   - fields 是 JSONList（[{code,label,source,width,align,formatter}, ...]）
//   - is_system=true 的视图不能删除（保证每个 entity 至少一个视图可用）
//   - is_default=true 的视图是列表页默认使用的（一个 entity 同时只允许一个默认）
//
// P17 字段中心改造后：
//   - fields 里只保留 code + 覆盖项（width/align），label 默认继承 field_definitions
//   - 出现 label 视为覆盖值（个别视图要特殊显示名时用）
//   - view_kind 区分 列表/表单/详情；client 区分 web/lead/follow
//
// P19 多维表格改造后：
//   - filters = JSONList（[{code,operator,value}, ...]）—— 这个视图「只看哪些行」
//   - sorts   = JSONList（[{code,order}, ...]）—— 这个视图「按什么排」
//   - 两者都由列表接口在查询时应用（见 api/view_rules.go）
type ListView struct {
	ID         uint               `gorm:"primaryKey" json:"id"`
	EntityType ListViewEntityType `gorm:"size:30;not null;index" json:"entity_type"`
	Name       string             `gorm:"size:50;not null" json:"name"`
	ViewKind   ListViewKind       `gorm:"size:20;not null;default:'table'" json:"view_kind"`
	Client     ListViewClient     `gorm:"size:20;not null;default:'web'" json:"client"`
	IsDefault  bool               `gorm:"not null;default:false;index" json:"is_default"`
	IsSystem   bool               `gorm:"not null;default:false" json:"is_system"`
	Fields     JSONList           `gorm:"type:jsonb;not null;default:'[]'" json:"fields"`
	Filters    JSONList           `gorm:"type:jsonb;not null;default:'[]'" json:"filters"`
	Sorts      JSONList           `gorm:"type:jsonb;not null;default:'[]'" json:"sorts"`
	CreatedBy  *uint              `gorm:"index" json:"created_by"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
	DeletedAt  gorm.DeletedAt     `gorm:"index" json:"-"`
}

// TableName 表名
func (ListView) TableName() string {
	return "list_views"
}