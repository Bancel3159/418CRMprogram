package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
	"crm-backend/pkg/response"
)

// CreateListViewReq 创建列表视图
type CreateListViewReq struct {
	EntityType string                   `json:"entity_type" binding:"required"`
	Name       string                   `json:"name" binding:"required,min=1,max=50"`
	ViewKind   string                   `json:"view_kind"`  // table / form / detail，默认 table
	Client     string                   `json:"client"`     // web / lead / follow，默认 web
	Fields     []map[string]interface{} `json:"fields"`
	Filters    []map[string]interface{} `json:"filters"` // 只看哪些行
	Sorts      []map[string]interface{} `json:"sorts"`   // 按什么排
	IsDefault  bool                     `json:"is_default"`
}

// UpdateListViewReq 更新列表视图
type UpdateListViewReq struct {
	Name     *string                   `json:"name"`
	Fields   *[]map[string]interface{} `json:"fields"`
	Filters  *[]map[string]interface{} `json:"filters"`
	Sorts    *[]map[string]interface{} `json:"sorts"`
	ViewKind *string                   `json:"view_kind"`
	Client   *string                   `json:"client"`
}

// listViewList 视图列表（任何登录用户都可查）
//
//   GET /api/v1/list-views?entity_type=player[&is_default=true][&view_kind=table][&client=web]
//
// 不传 entity_type → 返回所有 entity 的简略列表（供 admin 切换）
// is_default=true → 只返回该 entity 的默认视图完整 fields
func (r *Router) listViewList(c *gin.Context) {
	entityType := c.Query("entity_type")
	isDefault := c.Query("is_default") == "true"
	viewKind := c.Query("view_kind")
	client := c.Query("client")

	// 默认视图快捷查询
	if isDefault && entityType != "" {
		if !model.ListViewEntityType(entityType).IsValid() {
			response.Fail(c, 1, "entity_type 非法")
			return
		}
		q := r.DB.Where("entity_type = ?", entityType)
		if viewKind != "" {
			q = q.Where("view_kind = ?", viewKind)
		}
		if client != "" {
			q = q.Where("client = ?", client)
		}
		var v model.ListView
		var err error
		if name := c.Query("name"); name != "" {
			// 按名称精确取（同一 entity+kind+client 下可以有多个场景视图）
			err = q.Where("name = ?", name).First(&v).Error
		} else {
			err = q.Where("is_default = ?", true).First(&v).Error
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					// 该 entity 还没默认视图,尝试取 is_system 的
					err = q.Where("is_system = ?", true).First(&v).Error
				}
			}
		}
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.NotFound(c, "该实体暂无默认视图")
				return
			}
			response.ServerError(c, "查询失败")
			return
		}
		response.OK(c, gin.H{
			"id":          v.ID,
			"entity_type": v.EntityType,
			"name":        v.Name,
			"view_kind":   v.ViewKind,
			"client":      v.Client,
			"is_default":  v.IsDefault,
			"is_system":   v.IsSystem,
			"fields":      r.resolveViewFields(v),
			"filters":     v.Filters,
			"sorts":       v.Sorts,
		})
		return
	}

	// 列表查询
	q := r.DB.Model(&model.ListView{})
	if entityType != "" {
		q = q.Where("entity_type = ?", entityType)
	}
	if viewKind != "" {
		q = q.Where("view_kind = ?", viewKind)
	}
	if client != "" {
		q = q.Where("client = ?", client)
	}
	var views []model.ListView
	if err := q.Order("entity_type ASC, view_kind ASC, client ASC, is_default DESC, id ASC").Find(&views).Error; err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	response.OK(c, views)
}

// listViewGet 单个视图详情
func (r *Router) listViewGet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var v model.ListView
	if err := r.DB.First(&v, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "视图不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	// fields 返回解析后的（含最终显示名），前端编辑器直接展示
	v.Fields = model.JSONList(r.resolveViewFieldsRaw(v))
	response.OK(c, v)
}

// cleanViewFields 清理视图的字段配置
//
// P17 字段中心：视图只存 code + 覆盖项，label / formatter 默认继承 field_definitions。
//   - label 为空字符串 → 删掉该 key（表示继承）
//   - formatter 为空字符串 → 删掉该 key（表示继承）
//   - source 一律删掉（永远由注册表派生，不给视图覆盖的机会）
func cleanViewFields(fields []map[string]interface{}) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(fields))
	for _, f := range fields {
		cp := make(map[string]interface{}, len(f))
		for k, v := range f {
			switch k {
			case "source":
				continue // 注册表提供,不在视图里存
			case "label", "formatter":
				if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
					continue // 空 = 继承注册表
				}
			}
			cp[k] = v
		}
		out = append(out, cp)
	}
	return out
}

// listViewCreate admin 创建视图
func (r *Router) listViewCreate(c *gin.Context) {
	var req CreateListViewReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	if !model.ListViewEntityType(req.EntityType).IsValid() {
		response.Fail(c, 1, "entity_type 必须是 player / follow_player / order")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.Fail(c, 1, "name 不能为空")
		return
	}
	userID := middleware.GetCurrentUserID(c)

	viewKind := model.ListViewKindTable
	if req.ViewKind != "" {
		viewKind = model.ListViewKind(req.ViewKind)
		if !viewKind.IsValid() {
			response.Fail(c, 1, "view_kind 必须是 table / form / detail")
			return
		}
	}
	client := model.ListViewClientWeb
	if req.Client != "" {
		client = model.ListViewClient(req.Client)
		if !client.IsValid() {
			response.Fail(c, 1, "client 必须是 web / lead / follow")
			return
		}
	}

	// name 在同 entity + kind + client 内唯一
	var exist model.ListView
	if err := r.DB.Where("entity_type = ? AND view_kind = ? AND client = ? AND name = ? AND deleted_at IS NULL",
		req.EntityType, viewKind, client, req.Name).First(&exist).Error; err == nil {
		response.Fail(c, 1, "同实体下视图名重复")
		return
	}

	// 若设置为默认，需清空其它 default
	if req.IsDefault {
		r.DB.Model(&model.ListView{}).
			Where("entity_type = ? AND view_kind = ? AND client = ? AND is_default = ?", req.EntityType, viewKind, client, true).
			Update("is_default", false)
	}

	v := model.ListView{
		EntityType: model.ListViewEntityType(req.EntityType),
		Name:       req.Name,
		ViewKind:   viewKind,
		Client:     client,
		IsDefault:  req.IsDefault,
		IsSystem:   false,
		Fields:     model.JSONList(cleanViewFields(req.Fields)),
		Filters:    model.JSONList(cleanViewFilters(req.Filters)),
		Sorts:      model.JSONList(cleanViewSorts(req.Sorts)),
		CreatedBy:  &userID,
	}
	if err := r.DB.Create(&v).Error; err != nil {
		response.ServerError(c, "创建失败: "+err.Error())
		return
	}
	r.DB.First(&v, v.ID)
	response.OK(c, v)
}

// listViewUpdate admin 更新视图（name + fields）
//
// is_system=true 的视图也允许改 name/fields（否则配置没法用了），仅不允许删/复制/设为系统。
func (r *Router) listViewUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var req UpdateListViewReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	var v model.ListView
	if err := r.DB.First(&v, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "视图不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		newName := strings.TrimSpace(*req.Name)
		if newName == "" {
			response.Fail(c, 1, "name 不能为空")
			return
		}
		// 重名检查
		var dup model.ListView
		if err := r.DB.Where("entity_type = ? AND name = ? AND id <> ? AND deleted_at IS NULL", v.EntityType, newName, v.ID).First(&dup).Error; err == nil {
			response.Fail(c, 1, "同实体下视图名重复")
			return
		}
		updates["name"] = newName
	}
	if req.Fields != nil {
		updates["fields"] = model.JSONList(cleanViewFields(*req.Fields))
	}
	if req.Filters != nil {
		updates["filters"] = model.JSONList(cleanViewFilters(*req.Filters))
	}
	if req.Sorts != nil {
		updates["sorts"] = model.JSONList(cleanViewSorts(*req.Sorts))
	}
	if req.ViewKind != nil {
		if !model.ListViewKind(*req.ViewKind).IsValid() {
			response.Fail(c, 1, "view_kind 非法")
			return
		}
		updates["view_kind"] = *req.ViewKind
	}
	if req.Client != nil {
		if !model.ListViewClient(*req.Client).IsValid() {
			response.Fail(c, 1, "client 非法")
			return
		}
		updates["client"] = *req.Client
	}
	if len(updates) == 0 {
		response.Fail(c, 1, "无更新字段")
		return
	}
	if err := r.DB.Model(&v).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新失败")
		return
	}
	r.DB.First(&v, v.ID)
	response.OK(c, v)
}

// listViewDelete admin 删除视图
func (r *Router) listViewDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var v model.ListView
	if err := r.DB.First(&v, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "视图不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	if v.IsSystem {
		response.Fail(c, 1, "系统视图不能删除")
		return
	}
	if err := r.DB.Delete(&v).Error; err != nil {
		response.ServerError(c, "删除失败")
		return
	}

	// 若删的是默认视图，自动把同 entity 第一个非 system 视图升级为默认
	if v.IsDefault {
		var next model.ListView
		if err := r.DB.Where("entity_type = ? AND is_system = ?", v.EntityType, true).First(&next).Error; err == nil {
			r.DB.Model(&next).Update("is_default", true)
		}
	}
	return
}

// listViewDuplicate admin 复制视图（命名「XX - 副本」）
func (r *Router) listViewDuplicate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var src model.ListView
	if err := r.DB.First(&src, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "视图不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	userID := middleware.GetCurrentUserID(c)

	// 找唯一新名字：默认视图 → 默认视图 - 副本；冲突追加 -2, -3 ...
	newName := src.Name + " - 副本"
	for i := 2; ; i++ {
		var exist model.ListView
		err := r.DB.Where("entity_type = ? AND name = ? AND deleted_at IS NULL", src.EntityType, newName).First(&exist).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			break
		}
		if err != nil {
			response.ServerError(c, "查询失败")
			return
		}
		newName = src.Name + " - 副本 (" + strconv.Itoa(i) + ")"
	}

	// 深拷贝 fields
	newFields := make([]map[string]interface{}, len(src.Fields))
	for i, f := range src.Fields {
		cp := make(map[string]interface{}, len(f))
		for k, v := range f {
			cp[k] = v
		}
		newFields[i] = cp
	}
	newFilters := make([]map[string]interface{}, len(src.Filters))
	for i, f := range src.Filters {
		cp := make(map[string]interface{}, len(f))
		for k, v := range f {
			cp[k] = v
		}
		newFilters[i] = cp
	}
	newSorts := make([]map[string]interface{}, len(src.Sorts))
	for i, f := range src.Sorts {
		cp := make(map[string]interface{}, len(f))
		for k, v := range f {
			cp[k] = v
		}
		newSorts[i] = cp
	}

	dup := model.ListView{
		EntityType: src.EntityType,
		Name:       newName,
		ViewKind:   src.ViewKind,
		Client:     src.Client,
		IsDefault:  false,
		IsSystem:   false,
		Fields:     model.JSONList(newFields),
		Filters:    model.JSONList(newFilters),
		Sorts:      model.JSONList(newSorts),
		CreatedBy:  &userID,
	}
	if err := r.DB.Create(&dup).Error; err != nil {
		response.ServerError(c, "复制失败: "+err.Error())
		return
	}
	r.DB.First(&dup, dup.ID)
	response.OK(c, dup)
}

// listViewSetDefault admin 设为默认（取消同 entity 其它视图的 is_default）
func (r *Router) listViewSetDefault(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var v model.ListView
	if err := r.DB.First(&v, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "视图不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	tx := r.DB.Begin()
	if err := tx.Model(&model.ListView{}).
		Where("entity_type = ? AND is_default = ?", v.EntityType, true).
		Update("is_default", false).Error; err != nil {
		tx.Rollback()
		response.ServerError(c, "清除旧默认失败")
		return
	}
	if err := tx.Model(&v).Update("is_default", true).Error; err != nil {
		tx.Rollback()
		response.ServerError(c, "设置默认失败")
		return
	}
	tx.Commit()

	r.DB.First(&v, v.ID)
	response.OK(c, v)
}

// listViewAvailableFields admin 获取可用字段池（从 field_definitions 表读）
func (r *Router) listViewAvailableFields(c *gin.Context) {
	entityType := c.Query("entity_type")
	if entityType == "" {
		entityType = c.Query("entity")
	}
	if !model.ListViewEntityType(entityType).IsValid() {
		response.Fail(c, 1, "entity_type 必须是 player / follow_player / order / lead")
		return
	}
	fields := r.getFieldPoolFromDB(model.FieldEntity(entityType))
	response.OK(c, fields)
}

// listViewFilterableFields 返回该 entity 下可参与筛选/排序的字段
//
// GET /api/v1/list-views/filterable-fields?entity_type=player
//
// 视图编排页用它决定「筛选条件 / 排序」里能给哪些字段选项 ——
// 映射表里没有的字段（比如多值名单）压根没法用 SQL 表达，就不给选项。
func (r *Router) listViewFilterableFields(c *gin.Context) {
	entityType := c.Query("entity_type")
	if entityType == "" {
		entityType = c.Query("entity")
	}
	if !model.ListViewEntityType(entityType).IsValid() {
		response.Fail(c, 1, "entity_type 必须是 player / follow_player / order / lead")
		return
	}
	// 带显示名，前端直接渲染
	type item struct {
		Code  string `json:"code"`
		Label string `json:"label"`
		Type  string `json:"type"`
	}
	pool := r.getFieldPoolFromDB(model.FieldEntity(entityType))
	labelOf := map[string]string{}
	for _, f := range pool {
		labelOf[f.Code] = f.Label
	}
	out := make([]item, 0, 32)
	for _, m := range ViewFilterableFields(model.ListViewEntityType(entityType)) {
		code, _ := m["code"].(string)
		typ, _ := m["type"].(string)
		label := labelOf[code]
		if label == "" {
			label = filterableFallbackLabels[code]
		}
		if label == "" {
			label = code
		}
		out = append(out, item{Code: code, Label: label, Type: typ})
	}
	response.OK(c, out)
}

// filterableFallbackLabels 没有注册表条目的字段的兜底显示名
//
// 这些字段是聚合后才有的（注册表里没有对应条目），但确实能筛 ——
// 没有兜底名的话前端会显示成裸 code。
var filterableFallbackLabels = map[string]string{
	"game_id":           "游戏 ID",
	"latest_player_age": "玩家年龄",
}