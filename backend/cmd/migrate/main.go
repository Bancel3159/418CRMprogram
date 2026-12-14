package main

import (
	"log"

	"crm-backend/internal/api"
	"crm-backend/internal/config"
	"crm-backend/internal/model"
	"crm-backend/pkg/database"
)

// migrate 数据库迁移工具
// 用法: go run cmd/migrate/main.go
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置加载失败: %v", err)
	}

	db, err := database.NewPostgres(cfg.Database)
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}
	defer func() {
		sqlDB, _ := db.DB()
		if sqlDB != nil {
			sqlDB.Close()
		}
	}()

	log.Println("🚀 开始数据库迁移...")

	if err := db.AutoMigrate(model.GetAllModels()...); err != nil {
		log.Fatalf("❌ 迁移失败: %v", err)
	}

	log.Println("✅ 迁移完成")

	// P17 字段中心：建表之后灌入字段注册表 + 迁移旧数据
	// （幂等,可反复执行）
	tmpRouter := &api.Router{DB: db}
	var admin model.User
	if err := db.Where("username = ?", "admin").First(&admin).Error; err == nil {
		res, err := api.MigrateFieldCenterForCLI(tmpRouter, admin.ID)
		if err != nil {
			log.Fatalf("❌ 字段中心迁移失败: %v", err)
		}
		log.Printf("✓ 字段中心迁移完成: 字段 %d 个(新增 %d) | 视图 %d 个(label 收敛 %d) | 旧扩展字段迁移 %d",
			res.FieldsTotal, res.FieldsSeeded, res.ViewsTotal, res.ViewsLabelFixed, res.ExtFieldsMoved)
	} else {
		log.Println("• 未找到 admin 账号,跳过字段中心数据迁移（建表已完成）")
	}
	for _, m := range model.GetAllModels() {
		log.Printf("   - %T", m)
	}
}