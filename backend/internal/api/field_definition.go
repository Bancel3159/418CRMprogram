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

// ==================== 字段注册表 CRUD ====================

// CreateFieldDefinitionReq 创建字段定义（扩展字段）
type CreateFieldDefinitionReq struct {
	Code         string                   `json:"code" binding:"required,max=80"`
	Entity       string                   `json:"entity" binding:"required"`
	Label        string                   `json:"label" binding:"required,max=100"`
	CanonicalKey string                   `json:"canonical_key" binding:"max=80"`
	DataType     string                   `json:"data_type" binding:"required"`
	Formatter    string                   `json:"formatter" binding:"max=30"`
	GroupKey     string                   `json:"group_key" binding:"max=50"`
	GroupName    string                   `json:"group_name" binding:"max=50"`
	Storage      string                   `json:"storage"`
	SourceKey    string                   `json:"source_key" binding:"max=80"`
	RefSource    string                   `json:"ref_source" binding:"max=50"`
	DictCategory string                   `json:"dict_category" binding:"max=50"`
	Options      []map[string]interface{} `json:"options"`
	Required     bool                     `json:"required"`
	Rules        map[string]interface{}   `json:"rules"`
	Placeholder  string                   `json:"placeholder" binding:"max=200"`
	InForms      bool                     `json:"in_forms"`
	Enabled      *bool                    `json:"enabled"`
	Sort         int                      `json:"sort"`
	Remark       string                   `json:"remark"`
	Description  string                   `json:"description"`
}

// UpdateFieldDefinitionReq 更新字段定义
type UpdateFieldDefinitionReq struct {
	Label        *string                   `json:"label"`
	CanonicalKey *string                   `json:"canonical_key"`
	ValueShape   *string                   `json:"value_shape"`
	DataType     *string                   `json:"data_type"`
	Formatter    *string                   `json:"formatter"`
	GroupKey     *string                   `json:"group_key"`
	GroupName    *string                   `json:"group_name"`
	RefSource    *string                   `json:"ref_source"`
	DictCategory *string                   `json:"dict_category"`
	Options      *[]map[string]interface{} `json:"options"`
	Required     *bool                     `json:"required"`
	Rules        *map[string]interface{}   `json:"rules"`
	Placeholder  *string                   `json:"placeholder"`
	InForms      *bool                     `json:"in_forms"`
	Enabled      *bool                     `json:"enabled"`
	Sort         *int                      `json:"sort"`
	Remark       *string                   `json:"remark"`
	Description  *string                   `json:"description"`
	// SyncCanonical 改显示名时，是否同步到同 canonical_key 的其它视角字段
	SyncCanonical bool `json:"sync_canonical"`
}

// fieldDefinitionList 字段列表（任何登录用户可读）
//
// GET /api/v1/field-definitions?entity=lead[&enabled=true][&in_forms=true]
func (r *Router) fieldDefinitionList(c *gin.Context) {
	q := r.DB.Model(&model.FieldDefinition{})
	if entity := c.Query("entity"); entity != "" {
		q = q.Where("entity = ?", entity)
	}
	if c.Query("enabled") == "true" {
		q = q.Where("enabled = ?", true)
	}
	if c.Query("in_forms") == "true" {
		q = q.Where("in_forms = ?", true)
	}
	if storage := c.Query("storage"); storage != "" {
		q = q.Where("storage = ?", storage)
	}
	var defs []model.FieldDefinition
	if err := q.Order("entity ASC, sort ASC, id ASC").Find(&defs).Error; err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	response.OK(c, defs)
}

// fieldDefinitionGet 单个字段定义
func (r *Router) fieldDefinitionGet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var fd model.FieldDefinition
	if err := r.DB.First(&fd, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	response.OK(c, fd)
}

// fieldDefinitionCreate admin 创建字段定义（只允许扩展字段）
func (r *Router) fieldDefinitionCreate(c *gin.Context) {
	var req CreateFieldDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	entity := model.FieldEntity(req.Entity)
	if !entity.IsValid() {
		response.Fail(c, 1, "entity 非法")
		return
	}
	if !model.FieldDataType(req.DataType).IsValid() {
		response.Fail(c, 1, "data_type 非法")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		response.Fail(c, 1, "code 不能为空")
		return
	}
	// code 规范：只允许小写字母 / 数字 / 下划线 / 点
	for _, ch := range code {
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_' || ch == '.') {
			response.Fail(c, 1, "code 只能包含小写字母、数字、下划线和点")
			return
		}
	}

	storage := model.FieldStorage(req.Storage)
	if storage == "" {
		storage = model.FieldStorageJSONB
	}
	if !storage.IsValid() {
		response.Fail(c, 1, "storage 非法")
		return
	}
	if storage != model.FieldStorageJSONB {
		response.Fail(c, 1, "只允许创建扩展字段(jsonb 存储),内置字段集固定")
		return
	}

	var exist model.FieldDefinition
	if err := r.DB.Where("entity = ? AND code = ? AND deleted_at IS NULL", entity, code).First(&exist).Error; err == nil {
		response.Fail(c, 1, "同实体下 code 已存在")
		return
	}

	uid := middleware.GetCurrentUserID(c)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	formatter := req.Formatter
	if formatter == "" {
		formatter = "default"
	}
	opts := model.JSONList(req.Options)
	rules := model.JSONB{}
	if req.Rules != nil {
		rules = model.JSONB(req.Rules)
	}
	sourceKey := req.SourceKey
	if sourceKey == "" {
		sourceKey = code
	}

	fd := model.FieldDefinition{
		Code:         code,
		Entity:       entity,
		Label:        req.Label,
		CanonicalKey: req.CanonicalKey,
		DataType:     model.FieldDataType(req.DataType),
		Formatter:    formatter,
		GroupKey:     req.GroupKey,
		GroupName:    req.GroupName,
		Storage:      storage,
		SourceKey:    sourceKey,
		RefSource:    req.RefSource,
		DictCategory: req.DictCategory,
		Options:      opts,
		Required:     req.Required,
		Rules:        rules,
		Placeholder:  req.Placeholder,
		InForms:      req.InForms,
		Builtin:      false,
		Enabled:      enabled,
		Sort:         req.Sort,
		Remark:       req.Remark,
		Description:  strings.TrimSpace(req.Description),
		CreatedBy:    &uid,
	}
	if err := r.DB.Create(&fd).Error; err != nil {
		response.ServerError(c, "创建失败: "+err.Error())
		return
	}
	response.OK(c, fd)
}

// fieldDefinitionUpdate admin 更新字段定义
func (r *Router) fieldDefinitionUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var req UpdateFieldDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	var fd model.FieldDefinition
	if err := r.DB.First(&fd, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	updates := map[string]interface{}{}
	if req.Label != nil {
		newLabel := strings.TrimSpace(*req.Label)
		if newLabel == "" {
			response.Fail(c, 1, "label 不能为空")
			return
		}
		updates["label"] = newLabel
	}
	if req.CanonicalKey != nil {
		updates["canonical_key"] = *req.CanonicalKey
	}
	if req.ValueShape != nil {
		if !model.FieldValueShape(*req.ValueShape).IsValid() {
			response.Fail(c, 1, "value_shape 非法")
			return
		}
		updates["value_shape"] = *req.ValueShape
	}
	if req.DataType != nil {
		if !model.FieldDataType(*req.DataType).IsValid() {
			response.Fail(c, 1, "data_type 非法")
			return
		}
		updates["data_type"] = *req.DataType
	}
	if req.Formatter != nil {
		updates["formatter"] = *req.Formatter
	}
	if req.GroupKey != nil {
		updates["group_key"] = *req.GroupKey
	}
	if req.GroupName != nil {
		updates["group_name"] = *req.GroupName
	}
	if req.RefSource != nil {
		updates["ref_source"] = *req.RefSource
	}
	if req.DictCategory != nil {
		updates["dict_category"] = *req.DictCategory
	}
	if req.Options != nil {
		updates["options"] = model.JSONList(*req.Options)
	}
	if req.Required != nil {
		updates["required"] = *req.Required
	}
	if req.Rules != nil {
		updates["rules"] = model.JSONB(*req.Rules)
	}
	if req.Placeholder != nil {
		updates["placeholder"] = *req.Placeholder
	}
	if req.InForms != nil {
		updates["in_forms"] = *req.InForms
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if req.Remark != nil {
		updates["remark"] = *req.Remark
	}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if len(updates) == 0 {
		response.Fail(c, 1, "无更新字段")
		return
	}

	if err := r.DB.Model(&fd).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	// 同步同 canonical_key + 同 value_shape 的其它视角字段（跨页面显示名统一）
	//
	// ⚠️ 必须用「更新后的」canonical_key / value_shape，否则在编辑弹窗里同时改了
	// 语义键和值形态时，同步会打到旧分组上。
	effCanonical := fd.CanonicalKey
	if v, ok := updates["canonical_key"].(string); ok {
		effCanonical = v
	}
	effShape := string(fd.ValueShape)
	if v, ok := updates["value_shape"].(string); ok {
		effShape = v
	}
	synced := 0
	if req.SyncCanonical && effCanonical != "" {
		siblingQ := "canonical_key = ? AND value_shape = ? AND id <> ? AND deleted_at IS NULL"
		siblingArgs := []interface{}{effCanonical, effShape, fd.ID}
		// 显示名同步
		if req.Label != nil {
			res := r.DB.Model(&model.FieldDefinition{}).
				Where(siblingQ, siblingArgs...).
				Update("label", *req.Label)
			if res.Error == nil {
				synced = int(res.RowsAffected)
			}
		}
		// 白话说明同步（跟显示名一个规矩：同组一起改）
		if req.Description != nil {
			r.DB.Model(&model.FieldDefinition{}).
				Where(siblingQ, siblingArgs...).
				Update("description", strings.TrimSpace(*req.Description))
		}
	}

	r.DB.First(&fd, fd.ID)
	response.OK(c, gin.H{"field": fd, "synced": synced})
}

// fieldDefinitionDelete admin 删除字段定义
//
// 内置字段（实体列 / 聚合字段）不开放删除 —— 用户 2026-11-05 明确「核心字段集固定，只改显示名/开关」。
// 扩展字段可删，但要先看有没有数据在用。
func (r *Router) fieldDefinitionDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var fd model.FieldDefinition
	if err := r.DB.First(&fd, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	if !fd.CanDelete() {
		response.Fail(c, 1, "内置字段不可删除,只能改显示名或停用")
		return
	}

	// 有数据在用 → 拒绝删除,提示先停用
	if fd.Storage == model.FieldStorageJSONB && fd.SourceKey != "" {
		var n int64
		r.DB.Model(&model.Lead{}).
			Where("extension ? ?", fd.SourceKey).
			Count(&n)
		if n > 0 {
			response.Fail(c, 1, "该字段还有 "+strconv.FormatInt(n, 10)+" 条数据在用,请先停用而不是删除")
			return
		}
	}

	if err := r.DB.Delete(&fd).Error; err != nil {
		response.ServerError(c, "删除失败")
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// fieldDefinitionUsage admin 反查：该字段被哪些视图引用
func (r *Router) fieldDefinitionUsage(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var fd model.FieldDefinition
	if err := r.DB.First(&fd, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	type usage struct {
		ViewID     uint   `json:"view_id"`
		Name       string `json:"name"`
		EntityType string `json:"entity_type"`
		ViewKind   string `json:"view_kind"`
		Client     string `json:"client"`
		IsDefault  bool   `json:"is_default"`
	}

	var views []model.ListView
	r.DB.Where("deleted_at IS NULL").Find(&views)
	used := make([]usage, 0)
	for _, v := range views {
		for _, f := range v.Fields {
			if code, ok := f["code"].(string); ok && code == fd.Code {
				used = append(used, usage{
					ViewID:     v.ID,
					Name:       v.Name,
					EntityType: string(v.EntityType),
					ViewKind:   string(v.ViewKind),
					Client:     string(v.Client),
					IsDefault:  v.IsDefault,
				})
				break
			}
		}
	}

	// 同 canonical_key + 同 value_shape 的其它字段（语义同组）
	//
	// 值形态必须一起比 —— 语义键相同但形态不同（ID vs 名字 vs 多值列表）
	// 是不同的东西，不算同义字段。
	var siblings []model.FieldDefinition
	if fd.CanonicalKey != "" {
		r.DB.Where("canonical_key = ? AND value_shape = ? AND id <> ? AND deleted_at IS NULL",
			fd.CanonicalKey, fd.ValueShape, fd.ID).
			Order("entity ASC").Find(&siblings)
	}

	response.OK(c, gin.H{"views": used, "canonical_siblings": siblings})
}

// fieldDefinitionRestoreDefaults admin 恢复出厂显示名
//
// 只回填 label，不动客户配的启用状态 / 排序 / 分组。
func (r *Router) fieldDefinitionRestoreDefaults(c *gin.Context) {
	defs := allFieldSeedDefs()
	restored := 0
	for _, d := range defs {
		var fd model.FieldDefinition
		err := r.DB.Where("entity = ? AND code = ? AND deleted_at IS NULL", d.Entity, d.Code).First(&fd).Error
		if err != nil {
			continue
		}
		if fd.Label == d.Label {
			continue
		}
		if err := r.DB.Model(&fd).Update("label", d.Label).Error; err == nil {
			restored++
		}
	}
	response.OK(c, gin.H{"restored": restored})
}

// ==================== label 解析 ====================

// resolvedField 视图里解析后的字段
type resolvedField struct {
	Code      string `json:"code"`
	Label     string `json:"label"` // 最终显示名（视图覆盖 > 注册表）
	Source    string `json:"source"`
	SourceKey string `json:"source_key"` // 取数路径（后端统一给，前端按它取值）
	Formatter string `json:"formatter"`
	Width     int    `json:"width"`
	Align     string `json:"align"`
	GroupKey  string `json:"group_key"`
	GroupName string `json:"group_name"`
	Storage   string `json:"storage"`
	Entity    string `json:"entity"`
	// HasOverride 该字段的显示名是否被视图单独覆盖
	HasOverride bool `json:"has_override"`
}

// resolveViewFields 把视图的 fields 解析成带最终显示名的结构
//
// 显示名优先级：视图 fields[].label（覆盖） > field_definitions.label
// formatter / source / 分组一律取注册表，保证三端口径一致。
func (r *Router) resolveViewFields(v model.ListView) []resolvedField {
	entity := string(v.EntityType)
	if v.EntityType == model.ListViewEntityFollowPlayer {
		entity = string(model.FieldEntityFollowPlayer)
	}

	var defs []model.FieldDefinition
	r.DB.Where("entity = ? AND deleted_at IS NULL", entity).Find(&defs)
	defMap := make(map[string]model.FieldDefinition, len(defs)+16)
	for _, d := range defs {
		defMap[d.Code] = d
	}

	// 扩展字段（storage=jsonb）跨实体视角可用，视图里以 extension.<code> 引用
	var exts []model.FieldDefinition
	r.DB.Where("storage = ? AND deleted_at IS NULL", model.FieldStorageJSONB).Find(&exts)
	for _, d := range exts {
		defMap["extension."+d.Code] = d
	}

	out := make([]resolvedField, 0, len(v.Fields))
	for _, f := range v.Fields {
		code, _ := f["code"].(string)
		if code == "" {
			continue
		}
		def, hasDef := defMap[code]

		rf := resolvedField{
			Code:      code,
			Source:    def.GroupKey,
			SourceKey: def.SourceKey,
			Formatter: def.Formatter,
			Width:     80,
			Align:     "left",
			GroupKey:  def.GroupKey,
			GroupName: def.GroupName,
			Storage:   string(def.Storage),
			Entity:    entity,
		}
		if hasDef {
			rf.Label = def.Label
		}
		// 视图覆盖项
		if lbl, ok := f["label"].(string); ok && lbl != "" {
			rf.Label = lbl
			rf.HasOverride = true
		}
		if fmt, ok := f["formatter"].(string); ok && fmt != "" {
			rf.Formatter = fmt
		}
		if w, ok := f["width"].(float64); ok && w > 0 {
			rf.Width = int(w)
		}
		if a, ok := f["align"].(string); ok && a != "" {
			rf.Align = a
		}
		if rf.SourceKey == "" {
			// 实体列字段没有单独的取数路径 —— 用 code 本身
			rf.SourceKey = code
		}
		if !hasDef && rf.Label == "" {
			// 注册表里没有这个 code（老数据 / 已删字段）→ 兜底用 code 本身
			rf.Label = code
		}
		out = append(out, rf)
	}
	return out
}

// resolveViewFieldsRaw 同 resolveViewFields，但返回 map 形态（供 model.JSONList 使用）
func (r *Router) resolveViewFieldsRaw(v model.ListView) []map[string]interface{} {
	resolved := r.resolveViewFields(v)
	out := make([]map[string]interface{}, 0, len(resolved))
	for _, rf := range resolved {
		out = append(out, map[string]interface{}{
			"code":         rf.Code,
			"label":        rf.Label,
			"source":       rf.Source,
			"source_key":   rf.SourceKey,
			"formatter":    rf.Formatter,
			"width":        rf.Width,
			"align":        rf.Align,
			"group_key":    rf.GroupKey,
			"group_name":   rf.GroupName,
			"storage":      rf.Storage,
			"entity":       rf.Entity,
			"has_override": rf.HasOverride,
		})
	}
	return out
}

// ==================== field-context（列表页一次拉完）====================

// fieldContext 列表页用的合并接口
//
// GET /api/v1/field-context?entity=player&view_kind=table&client=web
//
// 一次返回 { view, fields }，避免列表页为拿 label 再发一次请求。
func (r *Router) fieldContext(c *gin.Context) {
	entityType := c.Query("entity")
	viewKind := c.DefaultQuery("view_kind", "table")
	client := c.DefaultQuery("client", "web")

	if !model.ListViewEntityType(entityType).IsValid() {
		response.Fail(c, 1, "entity 非法")
		return
	}
	if !model.ListViewKind(viewKind).IsValid() {
		response.Fail(c, 1, "view_kind 非法")
		return
	}
	if !model.ListViewClient(client).IsValid() {
		response.Fail(c, 1, "client 非法")
		return
	}

	et := model.ListViewEntityType(entityType)
	kind := model.ListViewKind(viewKind)
	cl := model.ListViewClient(client)

	var v model.ListView
	var err error
	if name := c.Query("name"); name != "" {
		// 按名称精确取（同一 entity+kind+client 下可以有多个场景视图，
		// 比如 lead 的「注册列表」和「对接池」）
		err = r.DB.Where("entity_type = ? AND view_kind = ? AND client = ? AND name = ?",
			et, kind, cl, name).First(&v).Error
	} else {
		err = r.DB.Where("entity_type = ? AND view_kind = ? AND client = ? AND is_default = ?", et, kind, cl, true).
			First(&v).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				err = r.DB.Where("entity_type = ? AND view_kind = ? AND client = ? AND is_system = ?", et, kind, cl, true).
					First(&v).Error
			}
		}
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "该视图暂无配置")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	resolved := r.resolveViewFields(v)
	response.OK(c, gin.H{
		"view": gin.H{
			"id":          v.ID,
			"entity_type": v.EntityType,
			"name":        v.Name,
			"view_kind":   v.ViewKind,
			"client":      v.Client,
			"is_default":  v.IsDefault,
			"fields":      resolved,
			"filters":     v.Filters,
			"sorts":       v.Sorts,
		},
		"fields":  resolved,
		"filters": v.Filters,
		"sorts":   v.Sorts,
	})
}
