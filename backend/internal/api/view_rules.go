package api

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"crm-backend/internal/model"
)

// ==================== 视图筛选 / 排序规则（P19 多维表格）====================
//
// 多维表格体验的核心：视图不只是「排哪些列」，还能「只看哪些行」「按什么排」。
//
//   filters = [{code, operator, value}, ...]
//   sorts   = [{code, order}, ...]           order: asc / desc
//
// 规则存在 list_views 的 JSONB 列里，列表接口收到 view_id 时按规则改写查询。
//
// 设计要点：
//   - 规则只引用字段库里的 code，不写 SQL —— 配置里不可能塞进 SQL 注入面
//   - 每个 entity 有独立的「字段 → SQL 表达式」映射（viewFieldExprs），
//     映射里没有的字段一律不可筛不可排（前端也不给选项）
//   - 筛选作用于「页面上看到的那一行」：player 视角筛的是聚合后的玩家行，
//     而不是底层 lead 行 —— 与用户肉眼所见一致

// ---------- 规则结构 ----------

// ViewFilterRule 一条筛选规则
type ViewFilterRule struct {
	Code     string `json:"code"`
	Operator string `json:"operator"`
	Value    any    `json:"value"`
}

// ViewSortRule 一条排序规则
type ViewSortRule struct {
	Code  string `json:"code"`
	Order string `json:"order"` // asc / desc
}

// ---------- 运算符常量 ----------

const (
	opContains    = "contains"     // 文本包含
	opNotContains = "not_contains" // 文本不包含
	opStartsWith  = "starts_with"  // 文本开头是
	opEq          = "eq"           // 等于
	opNe          = "ne"           // 不等于
	opGt          = "gt"           // 大于
	opGte         = "gte"          // 大于等于
	opLt          = "lt"           // 小于
	opLte         = "lte"          // 小于等于
	opBetween     = "between"      // 区间（value = [下限, 上限]）
	opIn          = "in"           // 属于（value = [v1, v2, ...]）
	opNotIn       = "not_in"       // 不属于
	opEmpty       = "empty"        // 为空
	opNotEmpty    = "not_empty"    // 不为空
	opIsTrue      = "is_true"      // 是
	opIsFalse     = "is_false"     // 否
	opOn          = "on"           // 日期当天
	opBefore      = "before"       // 日期早于
	opAfter       = "after"        // 日期晚于
)

// ---------- 字段 → SQL 表达式映射 ----------

// viewFieldExpr 字段的取数表达式
type viewFieldExpr struct {
	SQL  string // SQL 表达式（WHERE / ORDER BY 里直接拼）
	Type string // text / number / date / bool
}

const (
	ftText   = "text"
	ftNumber = "number"
	ftDate   = "date"
	ftBool   = "bool"
)

// leadFieldExprs 注册表视角（行 = 一条 lead）
var leadFieldExprs = map[string]viewFieldExpr{
	"id":                     {"leads.id", ftNumber},
	"game_id":                {"leads.game_id", ftNumber},
	"creator_id":             {"leads.creator_id", ftNumber},
	"channel":                {"leads.channel", ftText},
	"player_username":        {"leads.player_username", ftText},
	"player_country":         {"leads.player_country", ftText},
	"player_age":             {"leads.player_age", ftNumber},
	"is_target":              {"leads.is_target", ftText},
	"region":                 {"leads.region", ftText},
	"player_game_name":       {"leads.player_game_name", ftText},
	"player_id":              {"leads.player_id", ftText},
	"community":              {"leads.community", ftText},
	"token_code":             {"leads.token_code", ftText},
	"remark":                 {"leads.remark", ftText},
	"status":                 {"leads.status", ftText},
	"claimed_by":             {"leads.claimed_by", ftNumber},
	"claimed_at":             {"leads.claimed_at", ftDate},
	"released_by":            {"leads.released_by", ftNumber},
	"released_at":            {"leads.released_at", ftDate},
	"paid_mark":              {"leads.paid_mark", ftBool},
	"is_lost":                {"leads.is_lost", ftBool},
	"lost_reason":            {"leads.lost_reason", ftText},
	"created_at":             {"leads.created_at", ftDate},
	"updated_at":             {"leads.updated_at", ftDate},
	"last_player_active_at": {"leads.last_player_active_at", ftDate},
}

// orderFieldExprs 订单视角（行 = 一条订单）
var orderFieldExprs = map[string]viewFieldExpr{
	"order_no":            {"orders.order_no", ftText},
	"player_id":           {"orders.player_id", ftText},
	"game_id":             {"orders.game_id", ftNumber},
	"amount":              {"orders.amount", ftNumber},
	"currency":            {"orders.currency", ftText},
	"status":              {"orders.status", ftText},
	"source":              {"orders.source", ftText},
	"attribution_status":  {"orders.attribution_status", ftText},
	"is_first_charge":     {"orders.is_first_charge", ftBool},
	"matched_lead_count":  {"orders.matched_lead_count", ftNumber},
	"remark":              {"orders.remark", ftText},
	"import_batch":        {"orders.import_batch", ftText},
	"order_time":          {"orders.order_time", ftDate},
	"paid_at":             {"orders.paid_at", ftDate},
	"created_at":          {"orders.created_at", ftDate},
	"updated_at":          {"orders.updated_at", ftDate},
}

// playerFieldExprs 玩家视角（行 = 一个 (player_id, game_id) 聚合出来的玩家）
//
// ⚠️ 这里的别名对应 playerList SQL 里的 agg(a) / 订单 LATERAL(ord) / 跟进 LATERAL(fol)，
// 只在「聚合之后」的外层查询里有效 —— 所以筛选排序都作用在聚合行上。
var playerFieldExprs = map[string]viewFieldExpr{
	"player_id":            {"a.player_id", ftText},
	"game_id":              {"a.game_id", ftNumber},
	"latest_username":      {"a.latest_username", ftText},
	"latest_country":       {"a.latest_country", ftText},
	"latest_is_target":     {"a.latest_is_target", ftText},
	"latest_region":        {"a.latest_region", ftText},
	"latest_channel":       {"a.latest_channel", ftText},
	"player_game_name":     {"a.latest_player_game_name", ftText},
	"latest_player_age":    {"a.latest_player_age", ftNumber},
	"lead_status":          {"a.lead_status", ftText},
	"lead_count":           {"a.lead_count", ftNumber},
	"first_lead_at":        {"a.first_lead_at", ftDate},
	"last_lead_at":         {"a.last_lead_at", ftDate},
	"order_count":          {"ord.order_count", ftNumber},
	"paid_order_count":     {"ord.paid_order_count", ftNumber},
	"total_order_amount":   {"ord.total_order_amount", ftNumber},
	"is_paid":              {"(ord.paid_order_count > 0)", ftBool},
	"first_paid_at":        {"ord.first_paid_at", ftDate},
	"last_paid_at":         {"ord.last_paid_at", ftDate},
	"last_follow_at":       {"fol.last_follow_at", ftDate},
}

// viewFieldExprsByEntity 按 entity 取表达式映射
func viewFieldExprsByEntity(entity model.ListViewEntityType) map[string]viewFieldExpr {
	switch entity {
	case model.ListViewEntityLead:
		return leadFieldExprs
	case model.ListViewEntityOrder:
		return orderFieldExprs
	case model.ListViewEntityPlayer, model.ListViewEntityFollowPlayer:
		return playerFieldExprs
	}
	return nil
}

// ViewFilterableFields 返回某个 entity 下可筛选/可排序的字段清单
// （前端「视图编排」页用它决定给哪些字段出筛选/排序选项）
func ViewFilterableFields(entity model.ListViewEntityType) []map[string]interface{} {
	exprs := viewFieldExprsByEntity(entity)
	out := make([]map[string]interface{}, 0, len(exprs))
	for code, e := range exprs {
		out = append(out, map[string]interface{}{
			"code": code,
			"type": e.Type,
		})
	}
	return out
}

// ---------- 解析 DB 里存的规则 ----------

// parseViewFilters 从 JSONList 解析筛选规则
func parseViewFilters(raw model.JSONList) []ViewFilterRule {
	out := make([]ViewFilterRule, 0, len(raw))
	for _, m := range raw {
		code, _ := m["code"].(string)
		op, _ := m["operator"].(string)
		if code == "" || op == "" {
			continue
		}
		out = append(out, ViewFilterRule{Code: code, Operator: op, Value: m["value"]})
	}
	return out
}

// parseViewSorts 从 JSONList 解析排序规则
func parseViewSorts(raw model.JSONList) []ViewSortRule {
	out := make([]ViewSortRule, 0, len(raw))
	for _, m := range raw {
		code, _ := m["code"].(string)
		if code == "" {
			continue
		}
		order, _ := m["order"].(string)
		if order != "asc" {
			order = "desc"
		}
		out = append(out, ViewSortRule{Code: code, Order: order})
	}
	return out
}

// cleanViewFilters 清理前端提交的筛选规则（去掉空 code / 非法运算符）
func cleanViewFilters(raw []map[string]interface{}) []map[string]interface{} {
	validOps := map[string]bool{
		opContains: true, opNotContains: true, opStartsWith: true,
		opEq: true, opNe: true, opGt: true, opGte: true, opLt: true, opLte: true,
		opBetween: true, opIn: true, opNotIn: true,
		opEmpty: true, opNotEmpty: true, opIsTrue: true, opIsFalse: true,
		opOn: true, opBefore: true, opAfter: true,
	}
	out := make([]map[string]interface{}, 0, len(raw))
	for _, m := range raw {
		code, _ := m["code"].(string)
		op, _ := m["operator"].(string)
		if code == "" || !validOps[op] {
			continue
		}
		cp := map[string]interface{}{"code": code, "operator": op}
		if v, ok := m["value"]; ok {
			cp["value"] = v
		}
		out = append(out, cp)
	}
	return out
}

// cleanViewSorts 清理前端提交的排序规则
func cleanViewSorts(raw []map[string]interface{}) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(raw))
	for _, m := range raw {
		code, _ := m["code"].(string)
		if code == "" {
			continue
		}
		order, _ := m["order"].(string)
		if order != "asc" {
			order = "desc"
		}
		out = append(out, map[string]interface{}{"code": code, "order": order})
	}
	return out
}

// ---------- 从请求里取规则 ----------

// viewRulesFromRequest 读取请求指定的视图规则
//
// 只在请求带了 view_id 时才返回规则 —— 没带 = 沿用列表接口原本的行为，
// 不会因为「默认视图配了筛选」而突然改变老页面的结果。
func (r *Router) viewRulesFromRequest(c *gin.Context) (model.ListViewEntityType, []ViewFilterRule, []ViewSortRule) {
	idStr := strings.TrimSpace(c.Query("view_id"))
	if idStr == "" {
		return "", nil, nil
	}
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		return "", nil, nil
	}
	var v model.ListView
	if err := r.DB.First(&v, uint(id)).Error; err != nil {
		return "", nil, nil
	}
	return v.EntityType, parseViewFilters(v.Filters), parseViewSorts(v.Sorts)
}

// ---------- 生成 SQL ----------

// buildFilterSQL 根据规则生成 WHERE 片段 + 参数
//
// 返回的片段自带前导 " AND "，方便直接拼在 "WHERE 1=1" 后面。
func buildFilterSQL(entity model.ListViewEntityType, filters []ViewFilterRule) (string, []interface{}) {
	exprs := viewFieldExprsByEntity(entity)
	if len(exprs) == 0 || len(filters) == 0 {
		return "", nil
	}
	var sb strings.Builder
	args := make([]interface{}, 0, len(filters)*2)
	for _, f := range filters {
		expr, ok := exprs[f.Code]
		if !ok {
			continue
		}
		clause, cargs := buildOneFilter(expr, f)
		if clause == "" {
			continue
		}
		sb.WriteString(" AND ")
		sb.WriteString(clause)
		args = append(args, cargs...)
	}
	return sb.String(), args
}

// buildOneFilter 生成单条筛选的 SQL 片段
func buildOneFilter(expr viewFieldExpr, f ViewFilterRule) (string, []interface{}) {
	sqlExpr := expr.SQL
	switch expr.Type {
	case ftText:
		switch f.Operator {
		case opEmpty:
			return "(" + sqlExpr + " IS NULL OR " + sqlExpr + " = '')", nil
		case opNotEmpty:
			return "(" + sqlExpr + " IS NOT NULL AND " + sqlExpr + " <> '')", nil
		}
		s, ok := f.Value.(string)
		if !ok {
			return "", nil
		}
		switch f.Operator {
		case opContains:
			return sqlExpr + " ILIKE ?", []interface{}{"%" + s + "%"}
		case opNotContains:
			return sqlExpr + " NOT ILIKE ?", []interface{}{"%" + s + "%"}
		case opStartsWith:
			return sqlExpr + " ILIKE ?", []interface{}{s + "%"}
		case opEq:
			return sqlExpr + " = ?", []interface{}{s}
		case opNe:
			return sqlExpr + " <> ?", []interface{}{s}
		}
		return "", nil

	case ftNumber:
		switch f.Operator {
		case opEmpty:
			return sqlExpr + " IS NULL", nil
		case opNotEmpty:
			return sqlExpr + " IS NOT NULL", nil
		case opBetween:
			lo, hi, ok := twoNumbers(f.Value)
			if !ok {
				return "", nil
			}
			return sqlExpr + " BETWEEN ? AND ?", []interface{}{lo, hi}
		}
		v, ok := oneNumber(f.Value)
		if !ok {
			return "", nil
		}
		switch f.Operator {
		case opEq:
			return sqlExpr + " = ?", []interface{}{v}
		case opNe:
			return sqlExpr + " <> ?", []interface{}{v}
		case opGt:
			return sqlExpr + " > ?", []interface{}{v}
		case opGte:
			return sqlExpr + " >= ?", []interface{}{v}
		case opLt:
			return sqlExpr + " < ?", []interface{}{v}
		case opLte:
			return sqlExpr + " <= ?", []interface{}{v}
		}
		return "", nil

	case ftBool:
		switch f.Operator {
		case opIsTrue:
			return "(" + sqlExpr + ") = TRUE", nil
		case opIsFalse:
			return "(" + sqlExpr + ") = FALSE", nil
		case opEmpty:
			return sqlExpr + " IS NULL", nil
		case opNotEmpty:
			return sqlExpr + " IS NOT NULL", nil
		}
		return "", nil

	case ftDate:
		switch f.Operator {
		case opEmpty:
			return sqlExpr + " IS NULL", nil
		case opNotEmpty:
			return sqlExpr + " IS NOT NULL", nil
		case opBetween:
			lo, hi, ok := twoDates(f.Value)
			if !ok {
				return "", nil
			}
			return sqlExpr + " >= ? AND " + sqlExpr + " < ?", []interface{}{lo, hi.AddDate(0, 0, 1)}
		case opOn:
			t, ok := oneDate(f.Value)
			if !ok {
				return "", nil
			}
			return sqlExpr + " >= ? AND " + sqlExpr + " < ?", []interface{}{t, t.AddDate(0, 0, 1)}
		case opBefore:
			t, ok := oneDate(f.Value)
			if !ok {
				return "", nil
			}
			return sqlExpr + " < ?", []interface{}{t}
		case opAfter:
			t, ok := oneDate(f.Value)
			if !ok {
				return "", nil
			}
			return sqlExpr + " >= ?", []interface{}{t.AddDate(0, 0, 1)}
		}
		t, ok := oneDate(f.Value)
		if !ok {
			return "", nil
		}
		switch f.Operator {
		case opEq:
			return sqlExpr + " >= ? AND " + sqlExpr + " < ?", []interface{}{t, t.AddDate(0, 0, 1)}
		case opGt:
			return sqlExpr + " > ?", []interface{}{t}
		case opGte:
			return sqlExpr + " >= ?", []interface{}{t}
		case opLt:
			return sqlExpr + " < ?", []interface{}{t}
		case opLte:
			return sqlExpr + " < ?", []interface{}{t.AddDate(0, 0, 1)}
		}
		return "", nil
	}
	return "", nil
}

// buildSortSQL 根据规则生成 ORDER BY 片段
//
// 多条排序按配置顺序生效（第一条是主排序）。
func buildSortSQL(entity model.ListViewEntityType, sorts []ViewSortRule, fallback string) string {
	exprs := viewFieldExprsByEntity(entity)
	parts := make([]string, 0, len(sorts)+1)
	for _, s := range sorts {
		expr, ok := exprs[s.Code]
		if !ok {
			continue
		}
		dir := "DESC"
		if s.Order == "asc" {
			dir = "ASC"
		}
		parts = append(parts, expr.SQL+" "+dir)
	}
	if len(parts) == 0 {
		if fallback == "" {
			return ""
		}
		return fallback
	}
	return strings.Join(parts, ", ")
}

// ---------- 规则 → GORM 查询 ----------

// applyViewFiltersGORM 把筛选规则加到 GORM 查询上
func (r *Router) applyViewFiltersGORM(q *gorm.DB, entity model.ListViewEntityType, filters []ViewFilterRule) *gorm.DB {
	clause, args := buildFilterSQL(entity, filters)
	if clause == "" {
		return q
	}
	// buildFilterSQL 的片段自带前导 " AND "(给 raw SQL 拼在 "WHERE 1=1" 后面用),
	// 交给 GORM 的 Where 必须是纯条件 —— 否则会拼出 "WHERE ( AND ...)" 语法错误,
	// 订单 / 注册 / 对接池三个列表的视图筛选会直接 500。
	return q.Where(strings.TrimPrefix(clause, " AND "), args...)
}

// applyViewSortsGORM 把排序规则加到 GORM 查询上
func (r *Router) applyViewSortsGORM(q *gorm.DB, entity model.ListViewEntityType, sorts []ViewSortRule, fallback string) *gorm.DB {
	order := buildSortSQL(entity, sorts, fallback)
	if order == "" {
		return q
	}
	return q.Order(order)
}

// ---------- 取值辅助 ----------

func oneNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func twoNumbers(v any) (float64, float64, bool) {
	arr, ok := v.([]interface{})
	if !ok || len(arr) != 2 {
		return 0, 0, false
	}
	lo, ok1 := oneNumber(arr[0])
	hi, ok2 := oneNumber(arr[1])
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return lo, hi, true
}

// oneDate 解析日期值（支持 RFC3339 / yyyy-MM-dd / yyyy-MM-dd HH:mm:ss / 时间戳）
func oneDate(v any) (time.Time, bool) {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		layouts := []string{
			time.RFC3339,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
		}
		for _, l := range layouts {
			if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	case float64:
		return unixFromNumber(x), true
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return unixFromNumber(f), true
		}
	case int:
		return unixFromNumber(float64(x)), true
	case int64:
		return unixFromNumber(float64(x)), true
	}
	return time.Time{}, false
}

// unixFromNumber 时间戳转时间:前端日期选择器给的是毫秒,其他调用方可能给秒
//
// 1e11 秒约等于公元 5138 年,超过这个值只可能是毫秒。
// 之前一律按秒处理,毫秒值会落到几万年以后,筛选条件永远筛不出数据。
func unixFromNumber(n float64) time.Time {
	if n >= 1e11 {
		ms := int64(n)
		return time.Unix(ms/1000, (ms%1000)*int64(time.Millisecond))
	}
	return time.Unix(int64(n), 0)
}

func twoDates(v any) (time.Time, time.Time, bool) {
	arr, ok := v.([]interface{})
	if !ok || len(arr) != 2 {
		return time.Time{}, time.Time{}, false
	}
	lo, ok1 := oneDate(arr[0])
	hi, ok2 := oneDate(arr[1])
	if !ok1 || !ok2 {
		return time.Time{}, time.Time{}, false
	}
	return lo, hi, true
}
