package model

import (
	"time"

	"gorm.io/gorm"
)

// UploadTemplate 上传模板(按游戏 game_id 隔离,管理员可配置字段映射)
//
// entity_type 区分用途:
//   - order  = 订单上传模板(订单号 / 玩家ID / 金额 …)
//   - player = 玩家上传模板(玩家ID / 玩家名 / 国家 / 年龄 …)
//
// column_mappings JSONB 结构:
//
//	{
//	  "order_no":   "订单号",          // 系统字段 → Excel 列名
//	  "player_id":  "玩家ID",
//	  "amount":     "金额",
//	  "currency":   "币种",
//	  "status":     "支付状态",
//	  "order_time": "下单时间",
//	  "paid_at":    "支付时间",
//	  "remark":     "备注"
//	}
//
// 未在映射中的列将整体写入 raw_payload 的 extras 字段
type UploadTemplate struct {
	ID     uint   `gorm:"primaryKey" json:"id"`
	Name   string `gorm:"size:100;not null" json:"name"` // 模板名(管理用)
	GameID uint   `gorm:"not null;index" json:"game_id"` // 所属游戏(per_game 策略)

	// EntityType 模板用途:order / player
	EntityType string `gorm:"size:20;not null;default:'order';index" json:"entity_type"`

	// 字段映射:列名 → 系统字段名
	ColumnMappings JSONB `gorm:"type:jsonb;not null;default:'{}'" json:"column_mappings"`

	// 日期格式与状态映射
	TimeFormat    string `gorm:"size:50;default:'2006-01-02 15:04:05'" json:"time_format"` // 时间列解析格式(Go 参考时间)
	StatusMapping JSONB  `gorm:"type:jsonb;default:'{}'" json:"status_mapping"`            // {"已支付":"paid","已退款":"refunded",...}
	// Currency 默认币种(ISO 4217 三位码,如 USD / EUR)
	//
	// ⚠️ 这里刻意**不**给 default:'CNY' —— 留空表示「文件里没有币种列且未指定默认币种」,
	// 由前端「货币」列如实显示为「—」,而不是替用户默认成人民币。
	Currency string `gorm:"size:10;not null;default:''" json:"currency"`

	// 元数据
	SampleFileURL string `gorm:"type:text" json:"sample_file_url"` // 示例文件 URL(/uploads/...)
	Remark        string `gorm:"type:text" json:"remark"`
	CreatedBy     *uint  `gorm:"index" json:"created_by"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// 关联
	Game    *Game `gorm:"foreignKey:GameID" json:"game,omitempty"`
	Creator *User `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
}

// TableName 表名
func (UploadTemplate) TableName() string {
	return "upload_templates"
}
