package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
	"crm-backend/internal/service"
	"crm-backend/pkg/response"
)

// ============================ 订单管理 ============================

// OrderListFilter 列表过滤
type OrderListFilter struct {
	GameID           uint   `form:"game_id"`
	Status           string `form:"status"`
	Source           string `form:"source"`
	AttributionStatus string `form:"attribution_status"`
	PlayerID         string `form:"player_id"`
	OrderNo          string `form:"order_no"`
	StartDate        string `form:"start_date"`
	EndDate          string `form:"end_date"`
	MinAmount        string `form:"min_amount"`
	MaxAmount        string `form:"max_amount"`
	Page             int    `form:"page"`
	PageSize         int    `form:"page_size"`
	LeadID           uint   `form:"lead_id"`
	Unbound          bool   `form:"unbound"` // 只看待人工绑定(lead_id IS NULL)
}

// orderList 订单列表
func (r *Router) orderList(c *gin.Context) {
	var filter OrderListFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 200 {
		filter.PageSize = 20
	}

	q := r.DB.Model(&model.Order{})

	// 权限：admin 全量;主管=本部门全部;组长=自己+直属下属;员工=自己
	// 未归属(lead_id IS NULL)的订单只有 admin 看得到 —— 它还没落到任何人头上
	if ids, restricted := r.visibleUserIDs(c); restricted {
		q = q.Joins("LEFT JOIN leads ON leads.id = orders.lead_id").
			Where("leads.creator_id IN ? OR leads.claimed_by IN ?", ids, ids)
	}

	if filter.GameID > 0 {
		q = q.Where("orders.game_id = ?", filter.GameID)
	}
	if filter.Status != "" {
		q = q.Where("orders.status = ?", filter.Status)
	}
	if filter.Source != "" {
		q = q.Where("orders.source = ?", filter.Source)
	}
	if filter.AttributionStatus != "" {
		q = q.Where("orders.attribution_status = ?", filter.AttributionStatus)
	}
	if filter.PlayerID != "" {
		q = q.Where("orders.player_id = ?", filter.PlayerID)
	}
	if filter.OrderNo != "" {
		q = q.Where("orders.order_no LIKE ?", "%"+filter.OrderNo+"%")
	}
	if filter.LeadID > 0 {
		q = q.Where("orders.lead_id = ?", filter.LeadID)
	}
	if filter.Unbound {
		q = q.Where("orders.lead_id IS NULL")
	}
	// 日期筛选按服务端本地时区取整天的边界(time.Parse 会按 UTC 解析,差 8 小时)
	if filter.StartDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", filter.StartDate, time.Local); err == nil {
			q = q.Where("orders.order_time >= ?", t)
		}
	}
	if filter.EndDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", filter.EndDate, time.Local); err == nil {
			q = q.Where("orders.order_time < ?", t.AddDate(0, 0, 1))
		}
	}
	if filter.MinAmount != "" {
		if v, err := strconv.ParseFloat(filter.MinAmount, 64); err == nil {
			q = q.Where("orders.amount >= ?", v)
		}
	}
	if filter.MaxAmount != "" {
		if v, err := strconv.ParseFloat(filter.MaxAmount, 64); err == nil {
			q = q.Where("orders.amount <= ?", v)
		}
	}

	// 视图筛选 / 排序(P19)
	viewEntity, viewFilters, viewSorts := r.viewRulesFromRequest(c)
	if viewEntity != model.ListViewEntityOrder {
		viewFilters, viewSorts = nil, nil
	}
	q = r.applyViewFiltersGORM(q, model.ListViewEntityOrder, viewFilters)

	var total int64
	q.Count(&total)

	var orders []model.Order
	// 游戏被软删的订单也要显示游戏代码 —— Preload 默认跳过软删记录，
	// 那一列就变成「—」（24/85 笔订单的游戏是软删的）。玩家列表取游戏也是 Unscoped。
	if err := q.Preload("Game", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Preload("Lead").Preload("Lead.Creator").Preload("Lead.ClaimedByUser").
		Preload("Partner").Preload("Importer").Preload("Attributor").
		Order(buildSortSQL(model.ListViewEntityOrder, viewSorts, "orders.order_time DESC, orders.id DESC")).
		Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).
		Find(&orders).Error; err != nil {
		response.ServerError(c, "查询失败")
		return
	}

	response.OK(c, gin.H{
		"list":      orders,
		"total":     total,
		"page":      filter.Page,
		"page_size": filter.PageSize,
	})
}

// orderGet 订单详情
func (r *Router) orderGet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var order model.Order
	if err := r.DB.Preload("Game").Preload("Lead").Preload("Lead.Creator").Preload("Lead.ClaimedByUser").
		Preload("Partner").Preload("Importer").Preload("Attributor").
		First(&order, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	// 权限范围:未归属订单仅 admin;已归属订单要求归属 lead 在可见范围内
	if !r.canAccessOrder(c, &order) {
		response.Forbidden(c, "无权查看该订单")
		return
	}

	// 候选 lead 列表(供人工绑定时使用)
	var candidates []model.Lead
	if order.LeadID == nil {
		r.DB.Where("player_id = ? AND game_id = ? AND status IN ?",
			order.PlayerID, order.GameID,
			[]model.LeadStatus{model.LeadStatusPending, model.LeadStatusClaimed},
		).Preload("Creator").Preload("ClaimedByUser").
			Order("created_at DESC").Limit(20).Find(&candidates)
	}

	response.OK(c, gin.H{
		"order":      order,
		"candidates": candidates,
	})
}

// BindOrderReq 人工绑定请求
type BindOrderReq struct {
	LeadID uint `json:"lead_id" binding:"required"`
}

// orderBind 人工绑定 lead
func (r *Router) orderBind(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	var req BindOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	userID, _ := c.Get("userID")
	uid, _ := userID.(uint)

	// 权限范围:订单本身要可见(未归属订单仅 admin),目标 lead 也要在可见范围内
	var current model.Order
	if err := r.DB.First(&current, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	if !r.canAccessOrder(c, &current) {
		response.Forbidden(c, "无权操作该订单")
		return
	}
	var target model.Lead
	if err := r.DB.First(&target, req.LeadID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "目标注册不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	if !r.canAccessLead(c, &target) {
		response.Forbidden(c, "无权绑定到该注册")
		return
	}

	attributor := service.NewAttributor(r.DB)
	if err := attributor.AttributeManual(uint(id), req.LeadID, uid); err != nil {
		response.Fail(c, 1, err.Error())
		return
	}

	// 重新加载(含关联)
	var order model.Order
	r.DB.Preload("Game").Preload("Lead").Preload("Lead.Creator").
		Preload("Lead.ClaimedByUser").Preload("Attributor").
		First(&order, uint(id))

	// 审计
	service.NewAuditRecorder(r.DB).RecordAction(c, model.AuditOrderBind,
		model.AuditTargetOrder, &order.ID,
		fmt.Sprintf("order#%d → lead#%d", order.ID, order.LeadID),
		nil, nil,
		model.JSONB{"bound_lead_id": order.LeadID})

	response.OK(c, order)
}

// orderImport 手动上传订单(CSV/Excel)
func (r *Router) orderImport(c *gin.Context) {
	gameIDStr := c.PostForm("game_id")
	templateIDStr := c.PostForm("template_id")

	gameID, err := strconv.ParseUint(gameIDStr, 10, 64)
	if err != nil || gameID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "game_id 必填")
		return
	}
	templateID, err := strconv.ParseUint(templateIDStr, 10, 64)
	if err != nil || templateID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "template_id 必填")
		return
	}

	// 校验游戏存在
	var game model.Game
	if err := r.DB.First(&game, uint(gameID)).Error; err != nil {
		response.Fail(c, 1, "游戏不存在")
		return
	}

	// 校验模板存在且属于该游戏
	var tpl model.UploadTemplate
	if err := r.DB.First(&tpl, uint(templateID)).Error; err != nil {
		response.Fail(c, 1, "模板不存在")
		return
	}
	if tpl.GameID != uint(gameID) {
		response.Fail(c, 1, "模板不属于该游戏")
		return
	}

	// 读取上传文件(带 20MB 上限)
	fileBytes, fileName, err := readUploadedFile(c, "file")
	if err != nil {
		respondUploadError(c, err)
		return
	}

	// 解析
	parser := service.NewExcelParser()
	parseRes, err := parser.Parse(fileBytes, fileName, &tpl)
	if err != nil {
		response.Fail(c, 1, "文件解析失败: "+err.Error())
		return
	}

	if len(parseRes.Rows) == 0 {
		response.Fail(c, 1, "未解析到有效数据行")
		return
	}

	// 入库
	userID, _ := c.Get("userID")
	uid, _ := userID.(uint)
	batch := fmt.Sprintf("manual-%s", uuid.New().String()[:8])

	importer := service.NewOrderImporter(r.DB)
	summary, err := importer.ImportRows(c.Request.Context(), parseRes.Rows, service.ImportOptions{
		GameID:      uint(gameID),
		Source:      model.OrderSourceManual,
		ImportBatch: batch,
		ImportedBy:  &uid,
	})
	if err != nil {
		response.ServerError(c, "入库失败: "+err.Error())
		return
	}

	// 审计
	service.NewAuditRecorder(r.DB).RecordAction(c, model.AuditOrderImport,
		model.AuditTargetOrder, nil,
		fmt.Sprintf("批次 %s", batch),
		nil, nil,
		model.JSONB{
			"batch":          batch,
			"total":          summary.Total,
			"inserted":       summary.Inserted,
			"skipped":        summary.Skipped,
			"failed":         summary.Failed,
			"auto_attributed": summary.AutoAttr,
			"pending":        summary.PendingAttr,
		})

	// 告警:新订单入库(pending 状态的告警级别更高)
	if summary.Inserted > 0 {
		alertLevel := service.AlertLevelInfo
		if summary.PendingAttr > 0 {
			alertLevel = service.AlertLevelWarning
		}
		r.Alerter.Send(service.Alert{
			Level:   alertLevel,
			Title:   "订单导入完成",
			Message: fmt.Sprintf("批次 %s: 新增 %d, 跳过 %d, 待人工 %d", batch, summary.Inserted, summary.Skipped, summary.PendingAttr),
			Link:    "/orders",
		})
	}

	response.OK(c, gin.H{
		"summary":     summary,
		"batch":       batch,
		"row_errors":  parseRes.Errors,
		"total_rows":  summary.Total,
	})
}

// orderImportPreview 预览上传(不写入数据库)
func (r *Router) orderImportPreview(c *gin.Context) {
	gameIDStr := c.PostForm("game_id")
	templateIDStr := c.PostForm("template_id")
	gameID, err := strconv.ParseUint(gameIDStr, 10, 64)
	if err != nil || gameID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "game_id 必填")
		return
	}
	templateID, err := strconv.ParseUint(templateIDStr, 10, 64)
	if err != nil || templateID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "template_id 必填")
		return
	}

	var tpl model.UploadTemplate
	if err := r.DB.First(&tpl, uint(templateID)).Error; err != nil {
		response.Fail(c, 1, "模板不存在")
		return
	}
	if tpl.GameID != uint(gameID) {
		response.Fail(c, 1, "模板不属于该游戏")
		return
	}

	fileBytes, fileName, err := readUploadedFile(c, "file")
	if err != nil {
		respondUploadError(c, err)
		return
	}

	parser := service.NewExcelParser()
	parseRes, err := parser.Parse(fileBytes, fileName, &tpl)
	if err != nil {
		response.Fail(c, 1, "文件解析失败: "+err.Error())
		return
	}

	// 仅返回前 5 行预览
	preview := parseRes.Rows
	if len(preview) > 5 {
		preview = preview[:5]
	}

	response.OK(c, gin.H{
		"total_rows": len(parseRes.Rows),
		"preview":    preview,
		"errors":     parseRes.Errors,
	})
}

// OrderStatsFilter 统计过滤
type OrderStatsFilter struct {
	GameID    uint   `form:"game_id"`
	StartDate string `form:"start_date"`
	EndDate   string `form:"end_date"`
	// Start / End 是看板「近 N 天」选择器用的别名:
	// 看板那套参数名是 start / end(见 web/src/views/Dashboard.vue),订单列表那套是
	// start_date / end_date。两个都认,start_date / end_date 优先。
	Start   string `form:"start"`
	End     string `form:"end"`
	GroupBy string `form:"group_by"` // day/game/team
}

// dateRange 解析实际生效的日期区间(空串 = 不限)
//
// 优先 start_date / end_date,没有再用 start / end(看板那套)。
func (f OrderStatsFilter) dateRange() (string, string) {
	start, end := f.StartDate, f.EndDate
	if start == "" {
		start = f.Start
	}
	if end == "" {
		end = f.End
	}
	return start, end
}

// orderStatsBase 订单统计基座(每次调用返回一条独立查询,可安全给多个聚合复用)
//
// 统一口径:game_id + 日期区间 + 可见范围(lead_id IN 可见 lead)。
// status 由调用方决定(paidBase 用 status=paid,allBase 不限状态)。
//
// ⚠️ WHERE 条件里的列名一律带 orders. 前缀:按游戏趋势那条要 LEFT JOIN games,
// 而 games 也有 status 列,不加前缀 PG 会报 "column reference is ambiguous"。
//
// ⚠️ 不要用 db.Session(&gorm.Session{NewDB: true}) 复用条件:
// NewDB 会把条件全清掉(Model 也丢,SQL 会缺 FROM,聚合直接返回 0)。
// 这里每条聚合各取一条基座,互不污染(带条件的查询复用同一条会被 Select / Group 弄脏)。
func (r *Router) orderStatsBase(c *gin.Context, f OrderStatsFilter, startDate, endDate string) *gorm.DB {
	q := r.DB.Model(&model.Order{})

	if f.GameID > 0 {
		q = q.Where("orders.game_id = ?", f.GameID)
	}
	if startDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", startDate, time.Local); err == nil {
			q = q.Where("orders.order_time >= ?", t)
		}
	}
	if endDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", endDate, time.Local); err == nil {
			q = q.Where("orders.order_time < ?", t.AddDate(0, 0, 1))
		}
	}

	// ============ 权限范围过滤 ============
	// 非 admin:只统计"可见 lead"名下已归属的订单(可见范围见 scope.go)
	// 未归属(lead_id IS NULL)的订单只有 admin 看得到
	if scope, scopeRestricted := r.visibleLeadScope(c); scopeRestricted {
		q = q.Where("orders.lead_id IN (?)", scope)
	}
	return q
}

// orderStats 订单统计(charge/revenue/ARPU/业绩分账)
//
// 口径统一:总览 / 付费人数 / A/B 分账 / 趋势全部套同一套筛选
// (game_id + 日期区间 + 可见范围),不再出现"总览是筛选后的、分账和趋势是全量"的错位。
func (r *Router) orderStats(c *gin.Context) {
	var filter OrderStatsFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "参数错误: "+err.Error())
		return
	}
	if filter.GroupBy == "" {
		filter.GroupBy = "day"
	}
	startDate, endDate := filter.dateRange()

	// 每条聚合都拿一条全新的基座查询(带条件的基座复用同一条会被 Select / Group 污染)
	paidBase := func() *gorm.DB {
		return r.orderStatsBase(c, filter, startDate, endDate).Where("orders.status = ?", model.OrderStatusPaid)
	}
	allBase := func() *gorm.DB {
		return r.orderStatsBase(c, filter, startDate, endDate)
	}
	// 全局口径(不套日期):待绑定是"当前积压",跟统计区间无关
	globalBase := func() *gorm.DB {
		return r.orderStatsBase(c, filter, "", "")
	}

	// 聚合出错直接报错,不静默给 0(静默 0 会被当成"这段时间没有数据")
	fail := func(err error) {
		response.FailWithStatus(c, http.StatusInternalServerError, 500, "统计查询失败: "+err.Error())
	}

	// 总览
	var totalAmount float64
	if err := paidBase().Select("COALESCE(SUM(amount),0)").Scan(&totalAmount).Error; err != nil {
		fail(err)
		return
	}

	var totalCount int64
	if err := paidBase().Count(&totalCount).Error; err != nil {
		fail(err)
		return
	}

	// 按玩家去重人数(与总览同一套筛选)
	var paidPlayers int64
	if err := paidBase().Distinct("player_id").Count(&paidPlayers).Error; err != nil {
		fail(err)
		return
	}

	arpu := 0.0
	if paidPlayers > 0 {
		arpu = totalAmount / float64(paidPlayers)
	}

	// 统计范围里出现过的币种(前端用币种注册表解析符号)
	var statCurrencies []string
	if err := paidBase().Distinct("currency").Pluck("currency", &statCurrencies).Error; err != nil {
		fail(err)
		return
	}

	// 待人工绑定
	//   pending_orders          = 当前积压(套 game_id + 可见范围;不套日期 —— 它是"当前待处理"的积压,不是区间指标)
	//   pending_orders_in_range = 区间内待绑定(套全部筛选)
	var pendingCount int64
	if err := globalBase().Where("attribution_status = ?", model.AttributionPending).Count(&pendingCount).Error; err != nil {
		fail(err)
		return
	}

	var pendingInRange int64
	if err := allBase().Where("attribution_status = ?", model.AttributionPending).Count(&pendingInRange).Error; err != nil {
		fail(err)
		return
	}

	overview := gin.H{
		"total_revenue":           totalAmount,
		"total_orders":            totalCount,
		"paid_players":            paidPlayers,
		"arpu":                    arpu,
		"pending_orders":          pendingCount,
		"pending_orders_in_range": pendingInRange,
		"currencies":              statCurrencies,
	}

	// A/B 业绩分账(已归属订单,与总览同一套筛选)
	var typeStats []struct {
		IsFirstCharge bool
		TotalAmount   float64
		Count         int64
	}
	if err := paidBase().Where("orders.lead_id IS NOT NULL").
		Select("orders.is_first_charge, COALESCE(SUM(orders.amount),0) as total_amount, COUNT(*) as count").
		Group("orders.is_first_charge").Scan(&typeStats).Error; err != nil {
		fail(err)
		return
	}

	aTeamRevenue := 0.0
	bTeamRevenue := 0.0
	aTeamCount := int64(0)
	bTeamCount := int64(0)
	for _, ts := range typeStats {
		if ts.IsFirstCharge {
			aTeamRevenue = ts.TotalAmount
			aTeamCount = ts.Count
		} else {
			bTeamRevenue = ts.TotalAmount
			bTeamCount = ts.Count
		}
	}
	overview["a_team_revenue"] = aTeamRevenue
	overview["b_team_revenue"] = bTeamRevenue
	overview["a_team_orders"] = aTeamCount
	overview["b_team_orders"] = bTeamCount

	// 趋势(按天/按游戏/按团队)
	var trends []gin.H
	switch filter.GroupBy {
	case "day":
		var rows []struct {
			Date        time.Time
			TotalAmount float64
			Count       int64
		}
		if err := paidBase().
			Select("DATE(orders.order_time) as date, COALESCE(SUM(orders.amount),0) as total_amount, COUNT(*) as count").
			Group("DATE(orders.order_time)").Order("date ASC").Scan(&rows).Error; err != nil {
			fail(err)
			return
		}
		for _, row := range rows {
			trends = append(trends, gin.H{
				"date":   row.Date.Format("2006-01-02"),
				"amount": row.TotalAmount,
				"count":  row.Count,
			})
		}
	case "game":
		var rows []struct {
			GameID      uint
			GameCode    string
			GameName    string
			TotalAmount float64
			Count       int64
		}
		if err := paidBase().
			Joins("LEFT JOIN games ON games.id = orders.game_id").
			Select("orders.game_id, games.code as game_code, games.name as game_name, COALESCE(SUM(orders.amount),0) as total_amount, COUNT(*) as count").
			Group("orders.game_id, games.code, games.name").
			Order("total_amount DESC").
			Scan(&rows).Error; err != nil {
			fail(err)
			return
		}
		for _, row := range rows {
			trends = append(trends, gin.H{
				"game_id":   row.GameID,
				"game_code": row.GameCode,
				"game_name": row.GameName,
				"amount":    row.TotalAmount,
				"count":     row.Count,
			})
		}
	}

	response.OK(c, gin.H{
		"overview": overview,
		"trends":   trends,
	})
}

// orderDelete 删除订单(仅 admin)
func (r *Router) orderDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "ID 格式错误")
		return
	}
	if middleware.GetCurrentRole(c) != model.RoleAdmin {
		response.Forbidden(c, "仅 admin 可删除订单")
		return
	}
	if err := r.DB.Delete(&model.Order{}, uint(id)).Error; err != nil {
		response.ServerError(c, "删除失败")
		return
	}
	response.OK(c, nil)
}

// 辅助函数
func (r *Router) parseJSONBFromStringMap(m map[string]string) model.JSONB {
	res := model.JSONB{}
	for k, v := range m {
		res[k] = v
	}
	return res
}

// 防止 strings 包未引用
var _ = strings.TrimSpace