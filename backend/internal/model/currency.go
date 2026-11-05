package model

import (
	"time"
)

// Currency 币种注册表(名称 + 符号)
//
// 用途:金额展示不再硬编码 ¥ / CNY。
//   - 订单/玩家列表的「货币」列由这里解析出符号
//   - 看板、订单详情、玩家详情复用同一份注册表
//   - code 与 orders.currency / upload_templates.currency 对应(ISO 4217 三位码)
type Currency struct {
	Code      string    `gorm:"primaryKey;size:10" json:"code"`
	Name      string    `gorm:"size:50;not null" json:"name"`
	Symbol    string    `gorm:"size:10;not null" json:"symbol"`
	Sort      int       `gorm:"not null;default:0" json:"sort"`
	Status    string    `gorm:"size:20;not null;default:'enabled';index" json:"status"`
	Remark    string    `gorm:"type:text" json:"remark"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 表名
func (Currency) TableName() string {
	return "currencies"
}

// CurrencyStatus 币种状态
const (
	CurrencyStatusEnabled  = "enabled"
	CurrencyStatusDisabled = "disabled"
)

// DefaultCurrencies 默认币种种子
//
// 覆盖海外推广常见的结算币种;admin 可在配置中心增删改。
var DefaultCurrencies = []Currency{
	{Code: "CNY", Name: "人民币", Symbol: "¥", Sort: 10},
	{Code: "USD", Name: "美元", Symbol: "$", Sort: 20},
	{Code: "EUR", Name: "欧元", Symbol: "€", Sort: 30},
	{Code: "GBP", Name: "英镑", Symbol: "£", Sort: 40},
	{Code: "JPY", Name: "日元", Symbol: "¥", Sort: 50},
	{Code: "KRW", Name: "韩元", Symbol: "₩", Sort: 60},
	{Code: "HKD", Name: "港元", Symbol: "HK$", Sort: 70},
	{Code: "TWD", Name: "新台币", Symbol: "NT$", Sort: 80},
	{Code: "SGD", Name: "新加坡元", Symbol: "S$", Sort: 90},
	{Code: "THB", Name: "泰铢", Symbol: "฿", Sort: 100},
	{Code: "VND", Name: "越南盾", Symbol: "₫", Sort: 110},
	{Code: "PHP", Name: "菲律宾比索", Symbol: "₱", Sort: 120},
	{Code: "IDR", Name: "印尼盾", Symbol: "Rp", Sort: 130},
	{Code: "MYR", Name: "马来西亚林吉特", Symbol: "RM", Sort: 140},
	{Code: "AUD", Name: "澳元", Symbol: "A$", Sort: 150},
	{Code: "CAD", Name: "加拿大元", Symbol: "C$", Sort: 160},
	{Code: "BRL", Name: "巴西雷亚尔", Symbol: "R$", Sort: 170},
	{Code: "MXN", Name: "墨西哥比索", Symbol: "MX$", Sort: 180},
	{Code: "RUB", Name: "俄罗斯卢布", Symbol: "₽", Sort: 190},
	{Code: "TRY", Name: "土耳其里拉", Symbol: "₺", Sort: 200},
	{Code: "INR", Name: "印度卢比", Symbol: "₹", Sort: 210},
	{Code: "NGN", Name: "尼日利亚奈拉", Symbol: "₦", Sort: 220},
}
