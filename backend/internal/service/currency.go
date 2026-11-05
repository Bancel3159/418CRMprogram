package service

import (
	"gorm.io/gorm"

	"crm-backend/internal/model"
)

// EnsureDefaultCurrencies 幂等写入默认币种
//
// 启动 / seed 时调用:已存在的 code 不覆盖(admin 改过的名字 / 符号保留)。
func EnsureDefaultCurrencies(db *gorm.DB) error {
	for _, c := range model.DefaultCurrencies {
		var exist model.Currency
		err := db.First(&exist, "code = ?", c.Code).Error
		if err == nil {
			continue // 已存在,保留 admin 的修改
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		cur := c
		cur.Status = model.CurrencyStatusEnabled
		if err := db.Create(&cur).Error; err != nil {
			return err
		}
	}
	return nil
}
