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

	// orders 部分唯一索引:同一游戏内订单号唯一(只约束未软删的行)
	//
	// ⚠️ 为什么不用 GORM 的 uniqueIndex tag:
	//    GORM v1.31 的迁移器解析了索引 tag 里的 where 选项但建索引时不用它,
	//    建出来的是全表唯一索引 —— 管理员软删掉一笔订单后,那个 (game_id, order_no)
	//    还占着索引,重新导入同一笔订单会被 ON CONFLICT DO NOTHING 静默跳过。
	//    部分唯一索引才符合本项目的软删语义。
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS ux_orders_game_no
		ON orders (game_id, order_no) WHERE deleted_at IS NULL`).Error; err != nil {
		log.Fatalf("❌ 建立 orders 唯一索引失败: %v", err)
	}
	log.Println("✅ orders 唯一索引 ux_orders_game_no 就绪")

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