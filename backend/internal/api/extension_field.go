package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
	"crm-backend/pkg/response"
)

// P17 字段中心：扩展字段已并入 field_definitions 表（storage=jsonb）。
//
// 本文件保留 /lead-extension-fields 这组旧路由作为兼容层 ——
// desktop-lead 的提交表单、web 的扩展字段管理页都还在用，响应格式保持不变。
// 真正的字段定义 CRUD 在 field_definition.go。

// extensionFieldView 扩展字段响应结构（保持旧格式兼容）
type extensionFieldView struct {
	ID           uint                   `json:"id"`
	Code         string                 `json:"code"`
	Label        string                 `json:"label"`
	Type         string                 `json:"type"`
	Required     bool                   `json:"required"`
	Enabled      bool                   `json:"enabled"`
	Sort         int                    `json:"sort"`
	Options      []map[string]interface{} `json:"options,omitempty"`
	DictCategory string                 `json:"dict_category"`
	Placeholder  string                 `json:"placeholder"`
	Remark       string                 `json:"remark"`
}

// extSelectOption select 候选项
type extSelectOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// listExtensionFields 查扩展字段（field_definitions 里 storage=jsonb 的）
func (r *Router) listExtensionFields(onlyEnabled bool) []model.FieldDefinition {
	q := r.DB.Model(&model.FieldDefinition{}).
		Where("entity = ? AND storage = ? AND deleted_at IS NULL", model.FieldEntityLead, model.FieldStorageJSONB)
	if onlyEnabled {
		q = q.Where("enabled = ?", true)
	}
	var defs []model.FieldDefinition
	q.Order("sort ASC, id ASC").Find(&defs)
	return defs
}

// dictOptionsFor 拉字典分类的候选项
func (r *Router) dictOptionsFor(category string) []extSelectOption {
	if category == "" {
		return nil
	}
	var rows []model.Dict
	if err := r.DB.Where("category = ? AND status = ?", category, model.DictStatusEnabled).
		Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil
	}
	opts := make([]extSelectOption, 0, len(rows))
	for _, d := range rows {
		opts = append(opts, extSelectOption{Label: d.Label, Value: d.Code})
	}
	return opts
}

// toExtensionFieldView 字段定义 → 扩展字段响应
func (r *Router) toExtensionFieldView(d model.FieldDefinition) extensionFieldView {
	v := extensionFieldView{
		ID:           d.ID,
		Code:         d.Code,
		Label:        d.Label,
		Type:         string(d.DataType),
		Required:     d.Required,
		Enabled:      d.Enabled,
		Sort:         d.Sort,
		DictCategory: d.DictCategory,
		Placeholder:  d.Placeholder,
		Remark:       d.Remark,
	}
	// 静态候选项（JSON 数组）
	if len(d.Options) > 0 {
		v.Options = d.Options
	}
	// 引用字典 → 实时灌选项
	if d.DataType == model.FieldTypeSelect && d.DictCategory != "" {
		dopts := r.dictOptionsFor(d.DictCategory)
		if len(dopts) > 0 {
			v.Options = make([]map[string]interface{}, 0, len(dopts))
			for _, o := range dopts {
				v.Options = append(v.Options, map[string]interface{}{"label": o.Label, "value": o.Value})
			}
		}
	}
	return v
}

// extensionFieldList 列表(任何登录用户都可查,用来渲染表单)
func (r *Router) extensionFieldList(c *gin.Context) {
	defs := r.listExtensionFields(true)
	out := make([]extensionFieldView, 0, len(defs))
	for _, d := range defs {
		out = append(out, r.toExtensionFieldView(d))
	}
	response.OK(c, out)
}

// extensionFieldAdminList admin 全量列表(含 disabled)
func (r *Router) extensionFieldAdminList(c *gin.Context) {
	defs := r.listExtensionFields(false)
	out := make([]extensionFieldView, 0, len(defs))
	for _, d := range defs {
		out = append(out, r.toExtensionFieldView(d))
	}
	response.OK(c, out)
}

// CreateExtensionFieldReq 创建扩展字段
type CreateExtensionFieldReq struct {
	Code         string                   `json:"code" binding:"required,min=1,max=50"`
	Label        string                   `json:"label" binding:"required,min=1,max=100"`
	Type         string                   `json:"type" binding:"required"`
	Required     *bool                    `json:"required"`
	Enabled      *bool                    `json:"enabled"`
	Sort         int                      `json:"sort"`
	Options      []map[string]interface{} `json:"options"`
	DictCategory string                   `json:"dict_category"` // select 类型时引用字典分类
	Placeholder  string                   `json:"placeholder"`
	Remark       string                   `json:"remark"`
}

// UpdateExtensionFieldReq 更新扩展字段
type UpdateExtensionFieldReq struct {
	Label        *string                   `json:"label"`
	Type         *string                   `json:"type"`
	Required     *bool                     `json:"required"`
	Enabled      *bool                     `json:"enabled"`
	Sort         *int                      `json:"sort"`
	Options      *[]map[string]interface{} `json:"options"`
	DictCategory *string                   `json:"dict_category"` // 空字符串 = 清除引用
	Placeholder  *string                   `json:"placeholder"`
	Remark       *string                   `json:"remark"`
}

// extensionFieldCreate admin 创建
func (r *Router) extensionFieldCreate(c *gin.Context) {
	var req CreateExtensionFieldReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	if !model.FieldDataType(req.Type).IsValid() {
		response.Fail(c, 1, "type 必须为 text/textarea/number/select/date/datetime/bool/upload")
		return
	}
	// 校验 dict_category(只有 select 才允许设置)
	if req.DictCategory != "" {
		if model.FieldDataType(req.Type) != model.FieldTypeSelect {
			response.Fail(c, 1, "只有 select 类型才能引用字典分类")
			return
		}
		switch model.DictCategory(req.DictCategory) {
		case model.DictCategoryChannel:
		default:
			response.Fail(c, 1, "dict_category 非法(目前只支持 channel)")
			return
		}
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	required := false
	if req.Required != nil {
		required = *req.Required
	}

	// code 唯一
	var exist model.FieldDefinition
	if err := r.DB.Where("entity = ? AND code = ? AND storage = ? AND deleted_at IS NULL",
		model.FieldEntityLead, req.Code, model.FieldStorageJSONB).First(&exist).Error; err == nil {
		response.Fail(c, 1, "code 已存在")
		return
	}

	uid := middleware.GetCurrentUserID(c)
	field := model.FieldDefinition{
		Code:         req.Code,
		Entity:       model.FieldEntityLead,
		Label:        req.Label,
		DataType:     model.FieldDataType(req.Type),
		Required:     required,
		Enabled:      enabled,
		Sort:         req.Sort,
		Storage:      model.FieldStorageJSONB,
		SourceKey:    req.Code,
		Options:      model.JSONList(req.Options),
		DictCategory: req.DictCategory,
		Placeholder:  req.Placeholder,
		Remark:       req.Remark,
		InForms:      true,
		Builtin:      false,
		CreatedBy:    &uid,
	}
	if err := r.DB.Create(&field).Error; err != nil {
		response.ServerError(c, "创建失败: "+err.Error())
		return
	}
	response.OK(c, r.toExtensionFieldView(field))
}

// extensionFieldUpdate admin 更新
func (r *Router) extensionFieldUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var req UpdateExtensionFieldReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	var field model.FieldDefinition
	if err := r.DB.First(&field, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	updates := map[string]interface{}{}
	if req.Label != nil {
		updates["label"] = *req.Label
	}
	if req.Type != nil {
		if !model.FieldDataType(*req.Type).IsValid() {
			response.Fail(c, 1, "type 非法")
			return
		}
		updates["data_type"] = *req.Type
	}
	if req.Required != nil {
		updates["required"] = *req.Required
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if req.Options != nil {
		updates["options"] = model.JSONList(*req.Options)
	}
	if req.DictCategory != nil {
		// 空字符串视为清除
		updates["dict_category"] = *req.DictCategory
	}
	if req.Placeholder != nil {
		updates["placeholder"] = *req.Placeholder
	}
	if req.Remark != nil {
		updates["remark"] = *req.Remark
	}
	if len(updates) == 0 {
		response.Fail(c, 1, "无更新字段")
		return
	}
	if err := r.DB.Model(&field).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新失败")
		return
	}
	r.DB.First(&field, field.ID)
	response.OK(c, r.toExtensionFieldView(field))
}

// extensionFieldDelete admin 删除
func (r *Router) extensionFieldDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var field model.FieldDefinition
	if err := r.DB.First(&field, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "字段不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	// 有数据在用 → 拒绝删除
	if field.Storage == model.FieldStorageJSONB && field.SourceKey != "" {
		var n int64
		r.DB.Model(&model.Lead{}).Where("extension ? ?", field.SourceKey).Count(&n)
		if n > 0 {
			response.Fail(c, 1, "该字段还有 "+strconv.FormatInt(n, 10)+" 条数据在用,请先停用而不是删除")
			return
		}
	}
	if err := r.DB.Delete(&field).Error; err != nil {
		response.ServerError(c, "删除失败")
		return
	}
	response.OK(c, nil)
}

// ==================== 旧表迁移 ====================

// MigrateExtensionFieldsToRegistry 把 lead_extension_fields 表的数据搬进 field_definitions
//
// 幂等：已存在同 (entity, code) 的字段则跳过。
// 搬迁后 lead_extension_fields 表保留（不删表，避免影响历史数据），但不再被写入。
func (r *Router) MigrateExtensionFieldsToRegistry() (int, error) {
	var olds []model.LeadExtensionField
	if err := r.DB.Find(&olds).Error; err != nil {
		return 0, err
	}
	moved := 0
	for _, o := range olds {
		var exist model.FieldDefinition
		err := r.DB.Where("entity = ? AND code = ? AND deleted_at IS NULL",
			model.FieldEntityLead, o.Code).First(&exist).Error
		if err == nil {
			continue
		}
		opts := model.JSONList{}
		// 旧表 options 是 JSONB(map)，能塞进去的是对象而非数组 —— 只在解析成数组时迁移
		for _, v := range o.Options {
			if arr, ok := v.([]interface{}); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]interface{}); ok {
						opts = append(opts, m)
					}
				}
			}
		}
		fd := model.FieldDefinition{
			Code:         o.Code,
			Entity:       model.FieldEntityLead,
			Label:        o.Label,
			DataType:     model.FieldDataType(o.Type),
			Formatter:    extensionFormatter(model.FieldDataType(o.Type)),
			Storage:      model.FieldStorageJSONB,
			SourceKey:    o.Code,
			DictCategory: o.DictCategory,
			Options:      opts,
			Required:     o.Required,
			Placeholder:  o.Placeholder,
			Remark:       o.Remark,
			Enabled:      o.Enabled,
			Sort:         o.Sort,
			InForms:      true,
			Builtin:      false,
			CreatedBy:    o.CreatedBy,
			CreatedAt:    o.CreatedAt,
		}
		if err := r.DB.Create(&fd).Error; err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}
