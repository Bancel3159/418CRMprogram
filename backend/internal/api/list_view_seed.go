package api

import (
	"errors"
	"sort"
	"strconv"

	"gorm.io/gorm"

	"crm-backend/internal/model"
)

// ==================== 视图种子 ====================
//
// 视图 = 「哪些字段、放哪、什么顺序」的编排。
// 字段本身定义在 field_definitions（见 field_pool.go），这里只引用 code。
//
// ⚠️ fields 里不存 label —— 显示名默认继承 field_definitions，
// 只有客户在某个视图里特意改过才存覆盖值（见 migrateViewLabelsToRegistry）。

// defaultPlayerViewFields web 端玩家列表默认视图
func defaultPlayerViewFields() []map[string]interface{} {
	return []map[string]interface{}{
		{"code": "game_code", "width": 80, "align": "center"},
		{"code": "player_id", "width": 160, "align": "left"},
		{"code": "latest_username", "width": 120, "align": "left"},
		{"code": "player_game_name", "width": 120, "align": "left"},
		{"code": "latest_country", "width": 80, "align": "left"},
		{"code": "latest_is_target", "width": 80, "align": "center"},
		{"code": "lead_count", "width": 70, "align": "right"},
		{"code": "order_count", "width": 70, "align": "right"},
		{"code": "paid_order_count", "width": 70, "align": "right"},
		{"code": "total_order_amount", "width": 110, "align": "right"},
		{"code": "currencies", "width": 120, "align": "center"},
		{"code": "last_follow_at", "width": 160, "align": "left"},
		{"code": "last_lead_at", "width": 160, "align": "left"},
	}
}

// defaultFollowPlayerViewFields 后端(follow)「我的玩家」默认视图
func defaultFollowPlayerViewFields() []map[string]interface{} {
	return []map[string]interface{}{
		{"code": "game_code", "width": 100, "align": "left"},
		{"code": "player_id", "width": 160, "align": "left"},
		{"code": "latest_username", "width": 120, "align": "left"},
		{"code": "player_game_name", "width": 120, "align": "left"},
		{"code": "latest_country", "width": 80, "align": "left"},
		{"code": "latest_is_target", "width": 80, "align": "center"},
		{"code": "latest_region", "width": 100, "align": "left"},
		{"code": "latest_channel", "width": 100, "align": "left"},
		{"code": "is_paid", "width": 90, "align": "center"},
		{"code": "lead_status", "width": 120, "align": "center"},
		{"code": "lead_count", "width": 70, "align": "right"},
		{"code": "order_count", "width": 70, "align": "right"},
		{"code": "paid_order_count", "width": 70, "align": "right"},
		{"code": "total_order_amount", "width": 110, "align": "right"},
		{"code": "currencies", "width": 120, "align": "center"},
		{"code": "last_follow_at", "width": 160, "align": "left"},
		{"code": "creator_names", "width": 120, "align": "left"},
		{"code": "claimer_names", "width": 120, "align": "left"},
	}
}

// defaultOrderViewFields web 端订单列表默认视图
func defaultOrderViewFields() []map[string]interface{} {
	return []map[string]interface{}{
		{"code": "order_no", "width": 200, "align": "left"},
		{"code": "player_id", "width": 130, "align": "left"},
		{"code": "game_code", "width": 100, "align": "left"},
		{"code": "amount", "width": 100, "align": "right"},
		{"code": "currency", "width": 120, "align": "center"},
		{"code": "status", "width": 80, "align": "center"},
		{"code": "source", "width": 90, "align": "center"},
		{"code": "attribution_status", "width": 100, "align": "center"},
		{"code": "is_first_charge", "width": 70, "align": "center"},
		{"code": "lead_player_country", "width": 100, "align": "left"},
		{"code": "lead_creator", "width": 100, "align": "left"},
		{"code": "order_time", "width": 160, "align": "left"},
	}
}

// defaultLeadListViewFields web 端「注册管理」列表默认视图
// （对齐改造前 ListPanel.vue 的写死列）
func defaultLeadListViewFields() []map[string]interface{} {
	return []map[string]interface{}{
		{"code": "id", "width": 60, "align": "left"},
		{"code": "game_code", "width": 80, "align": "left"},
		{"code": "player_id", "width": 140, "align": "left"},
		{"code": "player_game_name", "width": 120, "align": "left"},
		{"code": "channel", "width": 100, "align": "left"},
		{"code": "player_country", "width": 80, "align": "left"},
		{"code": "region", "width": 80, "align": "left"},
		{"code": "is_target", "width": 90, "align": "center"},
		{"code": "status", "width": 90, "align": "center"},
		{"code": "created_at", "width": 170, "align": "left"},
	}
}

// defaultLeadPoolViewFields web 端「注册对接池」默认视图
// （对齐改造前 PoolPanel.vue 的写死列）
func defaultLeadPoolViewFields() []map[string]interface{} {
	return []map[string]interface{}{
		{"code": "id", "width": 60, "align": "left"},
		{"code": "game_code", "width": 80, "align": "left"},
		{"code": "player_id", "width": 140, "align": "left"},
		{"code": "player_game_name", "width": 120, "align": "left"},
		{"code": "channel", "width": 100, "align": "left"},
		{"code": "player_country", "width": 80, "align": "left"},
		{"code": "region", "width": 80, "align": "left"},
		{"code": "player_age", "width": 60, "align": "right"},
		{"code": "is_target", "width": 90, "align": "center"},
		{"code": "created_at", "width": 170, "align": "left"},
		{"code": "creator_name", "width": 100, "align": "left"},
	}
}

// seedListViews 初始化默认视图（幂等：已存在则跳过）
func seedListViews(db *gorm.DB, adminID uint) error {
	type seedSpec struct {
		entity    string
		name      string
		kind      model.ListViewKind
		client    model.ListViewClient
		fields    []map[string]interface{}
		isSystem  bool
		isDefault bool
	}
	specs := []seedSpec{
		{entity: "player", name: "默认视图", kind: model.ListViewKindTable, client: model.ListViewClientWeb, fields: defaultPlayerViewFields(), isSystem: true, isDefault: true},
		{entity: "order", name: "默认视图", kind: model.ListViewKindTable, client: model.ListViewClientWeb, fields: defaultOrderViewFields(), isSystem: true, isDefault: true},
		{entity: "follow_player", name: "默认视图", kind: model.ListViewKindTable, client: model.ListViewClientFollow, fields: defaultFollowPlayerViewFields(), isSystem: true, isDefault: true},
		// lead 有两个列表场景：注册管理列表（默认）+ 注册对接池
		// 两者同属 (lead, table, web)，所以对接池不是默认视图 —— 前端按 name 精确取
		{entity: "lead", name: "注册列表", kind: model.ListViewKindTable, client: model.ListViewClientWeb, fields: defaultLeadListViewFields(), isSystem: true, isDefault: true},
		{entity: "lead", name: "对接池", kind: model.ListViewKindTable, client: model.ListViewClientWeb, fields: defaultLeadPoolViewFields(), isSystem: false, isDefault: false},
	}

	for _, s := range specs {
		var exist model.ListView
		err := db.Where("entity_type = ? AND name = ? AND deleted_at IS NULL", s.entity, s.name).First(&exist).Error
		if err == nil {
			// 已存在 → 只补齐 P17 新增的维度字段，不动客户配的 fields
			updates := map[string]interface{}{}
			if exist.ViewKind == "" {
				updates["view_kind"] = s.kind
			}
			if exist.Client == "" || (s.client == model.ListViewClientFollow && exist.Client == model.ListViewClientWeb) {
				// follow_player 历史上 client 全是 web（建表时还没这列）—— 修正成 follow
				updates["client"] = s.client
			}
			if len(updates) > 0 {
				db.Model(&exist).Updates(updates)
			}
			continue
		}
		v := model.ListView{
			EntityType: model.ListViewEntityType(s.entity),
			Name:       s.name,
			ViewKind:   s.kind,
			Client:     s.client,
			IsDefault:  s.isDefault,
			IsSystem:   s.isSystem,
			Fields:     model.JSONList(s.fields),
			CreatedBy:  &adminID,
		}
		if err := db.Create(&v).Error; err != nil {
			return err
		}
	}
	return nil
}

// ensureSystemViewsHaveField 给某 entity 的系统视图补一个字段（幂等）
//
// 背景：视图种子只在「视图不存在」时才写 —— 已经存在的视图不会跟着
// 出厂模板更新。玩家视角 P19 新增了「玩家角色名」列，老环境里的
// 玩家/后端默认视图不会自动多出这一列，这里显式补齐。
//
// 只动 is_system=true 的视图 —— 客户自建的视图由他们自己决定要不要这列。
func (r *Router) ensureSystemViewsHaveField(entity string, field map[string]interface{}, after string) (int, error) {
	var views []model.ListView
	if err := r.DB.Where("entity_type = ? AND is_system = ? AND deleted_at IS NULL", entity, true).Find(&views).Error; err != nil {
		return 0, err
	}
	code, _ := field["code"].(string)
	if code == "" {
		return 0, nil
	}
	added := 0
	for _, v := range views {
		has := false
		pos := -1
		for i, f := range v.Fields {
			if c, _ := f["code"].(string); c == code {
				has = true
				break
			}
			if c, _ := f["code"].(string); c == after && after != "" {
				pos = i
			}
		}
		if has {
			continue
		}
		newFields := make(model.JSONList, 0, len(v.Fields)+1)
		if pos >= 0 {
			newFields = append(newFields, v.Fields[:pos+1]...)
			newFields = append(newFields, field)
			newFields = append(newFields, v.Fields[pos+1:]...)
		} else {
			newFields = append(newFields, v.Fields...)
			newFields = append(newFields, field)
		}
		if err := r.DB.Model(&model.ListView{}).Where("id = ?", v.ID).
			Update("fields", newFields).Error; err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// SeedListViewsForCLI 提供给 cmd/seed 调用的入口
//
// 用 Router 包装一个临时实例,只填 DB 字段,直接调用 seedListViews
func SeedListViewsForCLI(r *Router, adminID uint) error {
	return seedListViews(r.DB, adminID)
}

// ensureSingleDefaultView 保证同一 (entity, kind, client) 下只有一个默认视图
//
// 历史问题：lead/table/web 下「注册列表」和「对接池」都曾是默认视图，
// field-context 不带 name 时会随机命中一个。保留 is_system 的那个（其次 id 最小的），
// 其余置为非默认。
func (r *Router) ensureSingleDefaultView() (int, error) {
	var views []model.ListView
	if err := r.DB.Where("deleted_at IS NULL AND is_default = ?", true).Find(&views).Error; err != nil {
		return 0, err
	}
	type groupKey struct {
		entity string
		kind   string
		client string
	}
	groups := make(map[groupKey][]model.ListView)
	for _, v := range views {
		k := groupKey{string(v.EntityType), string(v.ViewKind), string(v.Client)}
		groups[k] = append(groups[k], v)
	}
	fixed := 0
	for _, list := range groups {
		if len(list) <= 1 {
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].IsSystem != list[j].IsSystem {
				return list[i].IsSystem
			}
			return list[i].ID < list[j].ID
		})
		for _, v := range list[1:] {
			if err := r.DB.Model(&model.ListView{}).Where("id = ?", v.ID).
				Update("is_default", false).Error; err != nil {
				return fixed, err
			}
			fixed++
		}
	}
	return fixed, nil
}

// ==================== 视图 label 迁移 ====================

// isCorruptedName 判断视图名是否为历史损坏数据
//
// 背景：2026-11-05 用 PowerShell 发 JSON 把中文写成了 ???，
// 三个线上视图的 name 变成了 "????"，label 后来被「对齐默认显示名」修回来了，
// 但 name 一直没修 —— 这里自动识别并修回。
func isCorruptedName(name string) bool {
	if name == "" {
		return true
	}
	for _, ch := range name {
		if ch != '?' {
			return false
		}
	}
	return true
}

// repairViewNames 修复损坏的视图名（幂等）
//
// 损坏名 → 「默认视图」；同 entity 下重名则加序号后缀。
func (r *Router) repairViewNames() (int, error) {
	var views []model.ListView
	if err := r.DB.Where("deleted_at IS NULL").Find(&views).Error; err != nil {
		return 0, err
	}
	fixed := 0
	for _, v := range views {
		if !isCorruptedName(v.Name) {
			continue
		}
		base := "默认视图"
		newName := base
		for i := 2; ; i++ {
			var dup model.ListView
			err := r.DB.Where("entity_type = ? AND name = ? AND id <> ? AND deleted_at IS NULL",
				v.EntityType, newName, v.ID).First(&dup).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				break
			}
			if err != nil {
				return fixed, err
			}
			newName = base + " (" + strconv.Itoa(i) + ")"
		}
		if err := r.DB.Model(&model.ListView{}).Where("id = ?", v.ID).Update("name", newName).Error; err != nil {
			return fixed, err
		}
		fixed++
	}
	return fixed, nil
}

// migrateViewLabelsToRegistry 把视图里存着的 label 副本收敛到字段注册表
//
// 规则：
//   - 视图 label == 出厂默认 label → 删掉该 key（统一继承注册表）
//   - 视图 label != 出厂默认 label → 保留（客户特意改过的，视为视图级覆盖）
//   - source / formatter 一律删掉（统一由注册表提供，避免双份副本漂移）
//
// 目的：让「同一字段在各页面叫法统一」成为默认行为 —— 改注册表一处，全端生效。
func (r *Router) migrateViewLabelsToRegistry() (int, error) {
	// 出厂 label 索引：entity+code → label
	factory := make(map[string]string, 128)
	for _, d := range allFieldSeedDefs() {
		factory[string(d.Entity)+"|"+d.Code] = d.Label
	}

	var views []model.ListView
	if err := r.DB.Where("deleted_at IS NULL").Find(&views).Error; err != nil {
		return 0, err
	}

	changed := 0
	for _, v := range views {
		entity := string(v.EntityType)
		if v.EntityType == model.ListViewEntityFollowPlayer {
			entity = string(model.FieldEntityFollowPlayer)
		}
		dirty := false
		newFields := make([]map[string]interface{}, 0, len(v.Fields))
		for _, f := range v.Fields {
			cp := make(map[string]interface{}, len(f))
			for k, val := range f {
				cp[k] = val
			}
			code, _ := f["code"].(string)
			lbl, hasLbl := f["label"].(string)
			if hasLbl {
				def, ok := factory[entity+"|"+code]
				if ok && lbl == def {
					delete(cp, "label") // 与出厂一致 → 交给注册表
					dirty = true
				}
			}
			if _, ok := cp["source"]; ok {
				delete(cp, "source")
				dirty = true
			}
			if _, ok := cp["formatter"]; ok {
				delete(cp, "formatter")
				dirty = true
			}
			newFields = append(newFields, cp)
		}
		if dirty {
			if err := r.DB.Model(&model.ListView{}).Where("id = ?", v.ID).
				Update("fields", model.JSONList(newFields)).Error; err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}
