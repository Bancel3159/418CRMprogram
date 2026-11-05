package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"crm-backend/internal/model"
	"crm-backend/pkg/response"
)

// currencyList 币种列表(任何登录用户可读)
//
// 前端金额展示统一走这里:金额只显示数字,货币符号/名称由这张表解析。
func (r *Router) currencyList(c *gin.Context) {
	var list []model.Currency
	if err := r.DB.Order("sort ASC, code ASC").Find(&list).Error; err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	response.OK(c, list)
}

// CreateCurrencyReq 新增币种
type CreateCurrencyReq struct {
	Code   string `json:"code" binding:"required,min=1,max=10"`
	Name   string `json:"name" binding:"required,min=1,max=50"`
	Symbol string `json:"symbol" binding:"required,min=1,max=10"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

// UpdateCurrencyReq 更新币种
type UpdateCurrencyReq struct {
	Name   *string `json:"name"`
	Symbol *string `json:"symbol"`
	Sort   *int    `json:"sort"`
	Status *string `json:"status"`
	Remark *string `json:"remark"`
}

// currencyCreate 新增币种(admin)
func (r *Router) currencyCreate(c *gin.Context) {
	var req CreateCurrencyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" {
		response.Fail(c, 1, "币种代码不能为空")
		return
	}
	var exist model.Currency
	if err := r.DB.First(&exist, "code = ?", code).Error; err == nil {
		response.Fail(c, 1, "币种代码已存在")
		return
	}
	cur := model.Currency{
		Code:   code,
		Name:   strings.TrimSpace(req.Name),
		Symbol: strings.TrimSpace(req.Symbol),
		Sort:   req.Sort,
		Status: model.CurrencyStatusEnabled,
		Remark: req.Remark,
	}
	if err := r.DB.Create(&cur).Error; err != nil {
		response.ServerError(c, "创建失败")
		return
	}
	response.OK(c, cur)
}

// currencyUpdate 更新币种(admin)
func (r *Router) currencyUpdate(c *gin.Context) {
	code := strings.ToUpper(strings.TrimSpace(c.Param("code")))
	if code == "" {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "缺少币种代码")
		return
	}
	var cur model.Currency
	if err := r.DB.First(&cur, "code = ?", code).Error; err != nil {
		response.NotFound(c, "币种不存在")
		return
	}
	var req UpdateCurrencyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Symbol != nil && strings.TrimSpace(*req.Symbol) != "" {
		updates["symbol"] = strings.TrimSpace(*req.Symbol)
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if req.Status != nil && *req.Status != "" {
		updates["status"] = *req.Status
	}
	if req.Remark != nil {
		updates["remark"] = *req.Remark
	}
	if len(updates) == 0 {
		response.Fail(c, 1, "无更新字段")
		return
	}
	if err := r.DB.Model(&model.Currency{}).Where("code = ?", code).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新失败")
		return
	}
	r.DB.First(&cur, "code = ?", code)
	response.OK(c, cur)
}

// currencyDelete 删除币种(admin)
//
// ⚠️ 订单里的 currency 是字符串,删币种不会影响历史数据,
//
//	只是前端解析不到符号(退化成显示 code)。
func (r *Router) currencyDelete(c *gin.Context) {
	code := strings.ToUpper(strings.TrimSpace(c.Param("code")))
	if code == "" {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "缺少币种代码")
		return
	}
	if err := r.DB.Delete(&model.Currency{}, "code = ?", code).Error; err != nil {
		response.ServerError(c, "删除失败")
		return
	}
	response.OK(c, nil)
}

// EnsureDefaultCurrencies 在 service 包实现(见 service/currency.go)
