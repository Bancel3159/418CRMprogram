package api

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
	"crm-backend/pkg/response"
)

// PlayerSummary 玩家聚合视图(列表行 / 详情头部共用)
//
// 玩家 = (player_id, game_id) 联合唯一,从 leads 表按这俩字段 GROUP BY 派生。
// 不建独立 players 表 —— 一切动态聚合,避免数据漂移。
type PlayerSummary struct {
	PlayerID        string `json:"player_id"`
	GameID          uint   `json:"game_id"`
	GameCode        string `json:"game_code,omitempty"`
	GameName        string `json:"game_name,omitempty"`
	LatestLeadID    uint   `json:"latest_lead_id"` // P13 强制编辑入口用(最新 lead 的 id)
	LatestUsername  string `json:"latest_username"`
	LatestCountry   string `json:"latest_country"`
	LatestIsTarget  string `json:"latest_is_target"`
	LatestRegion    string `json:"latest_region"`     // 最新 lead 的区服
	LatestChannel   string `json:"latest_channel"`    // 最新 lead 的渠道
	LatestPlayerAge int    `json:"latest_player_age"` // 最新 lead 的玩家年龄(0 = 未填)
	// LatestPlayerGameName 最新 lead 的玩家角色名(游戏里的角色名,不是社交平台用户名)
	LatestPlayerGameName string `json:"latest_player_game_name"`
	LeadStatus           string `json:"lead_status"` // 最新 lead 的状态(pending/claimed/archived)

	LeadCount        int64   `json:"lead_count"`
	OrderCount       int64   `json:"order_count"`
	PaidOrderCount   int64   `json:"paid_order_count"`
	TotalOrderAmount float64 `json:"total_order_amount"`
	IsPaid           bool    `json:"is_paid"` // 该玩家是否有已支付订单

	FirstLeadAt  *time.Time `json:"first_lead_at"`
	LastLeadAt   *time.Time `json:"last_lead_at"`
	LastFollowAt *time.Time `json:"last_follow_at"`
	FirstPaidAt  *time.Time `json:"first_paid_at"`
	LastPaidAt   *time.Time `json:"last_paid_at"`

	// 人员相关
	CreatorIDs   []uint   `json:"creator_ids"`
	ClaimedByIDs []uint   `json:"claimed_by_ids"`
	LeadIDs      []uint   `json:"lead_ids"`
	CreatorNames []string `json:"creator_names"` // 前端GS(花名),P10 动态列 user_list 用
	ClaimerNames []string `json:"claimer_names"` // 后端GS(花名)

	// Currencies 该玩家订单里出现过的币种(去重),前端用币种注册表解析符号
	Currencies []string `json:"currencies"`

	// 扩展字段最新值(从最新一条 lead 抓)
	Extension map[string]any `json:"extension,omitempty"`
}

// playerList 玩家列表(GET /api/v1/players)
//
// 筛选:
//   - player_id  (模糊匹配)
//   - game_id
//   - country    (模糊匹配)
//   - is_target  (target / not_target)
//   - creator_id (创建者)
//   - claimed_by (认领人)
//   - has_orders (true / false,基于 paid 订单)
//   - last_follow_from / last_follow_to  (基于 last_follow_at)
//
// RBAC:
//   - admin:全量
//   - 主管:自己 + 直属下属的 lead 聚合出的玩家
//   - 员工:仅自己创建或认领的 lead 聚合出的玩家
func (r *Router) playerList(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	role := middleware.GetCurrentRole(c)

	// 基础过滤(从 leads 派生玩家)
	base := r.DB.Model(&model.Lead{})

	// 权限过滤：admin 全量;主管=本部门全部;组长=自己+直属下属;员工=自己
	switch role {
	case model.RoleAdmin:
		// 全量
	default:
		if ids, restricted := r.visibleUserIDs(c); restricted {
			base = base.Where("creator_id IN ? OR claimed_by IN ?", ids, ids)
		} else {
			response.Forbidden(c, "无权访问玩家列表")
			return
		}
	}

	// 用户筛选
	if v := strings.TrimSpace(c.Query("player_id")); v != "" {
		base = base.Where("player_id ILIKE ?", "%"+v+"%")
	}
	if v := c.Query("game_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			base = base.Where("game_id = ?", id)
		}
	}
	if v := strings.TrimSpace(c.Query("country")); v != "" {
		base = base.Where("player_country ILIKE ?", "%"+v+"%")
	}
	if v := c.Query("is_target"); v != "" {
		base = base.Where("is_target = ?", v)
	}
	if v := c.Query("creator_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			base = base.Where("creator_id = ?", id)
		}
	}
	if v := c.Query("claimed_by"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			base = base.Where("claimed_by = ?", id)
		}
	}

	// 子查询:是否付费 / 有无订单(基于 paid 订单)
	//
	// is_paid 与 has_orders 同义(是否存在 paid 订单),is_paid 优先。
	// ⚠️ 必须用**关联**子查询:早先用 uncorrelated EXISTS,导致"无订单"筛选恒为空
	//    (只要全库有任意一笔 paid 订单,NOT EXISTS 就整体不成立)。
	paidFilter := strings.ToLower(strings.TrimSpace(c.Query("is_paid")))
	if paidFilter == "" {
		paidFilter = strings.ToLower(strings.TrimSpace(c.Query("has_orders")))
	}
	if paidFilter == "true" || paidFilter == "false" {
		paidSub := `SELECT 1 FROM orders o
			WHERE o.player_id = leads.player_id
			  AND o.game_id = leads.game_id
			  AND o.status = 'paid'
			  AND o.deleted_at IS NULL`
		if paidFilter == "true" {
			base = base.Where("EXISTS (" + paidSub + ")")
		} else {
			base = base.Where("NOT EXISTS (" + paidSub + ")")
		}
	}

	// 跟进时间范围(基于该玩家最后一次跟进)
	if v := c.Query("last_follow_from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			// 用子查询 last_follow_at >= t
			sub := r.DB.Model(&model.LeadFollowRecord{}).
				Select("lead_id, MAX(created_at) AS last_at").
				Group("lead_id")
			base = base.Where("leads.id IN (SELECT lead_id FROM (?) AS fr WHERE fr.last_at >= ?)", sub, t)
		}
	}
	if v := c.Query("last_follow_to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			sub := r.DB.Model(&model.LeadFollowRecord{}).
				Select("lead_id, MAX(created_at) AS last_at").
				Group("lead_id")
			base = base.Where("leads.id IN (SELECT lead_id FROM (?) AS fr WHERE fr.last_at <= ?)", sub, t)
		}
	}

	// 聚合查询 —— GROUP BY player_id, game_id,取最新 lead 的 username/country/is_target/extension
	// 用窗口函数取第一条(最新 lead)的信息
	//
	// P19：订单聚合与最后跟进时间改到 SQL 里算（LATERAL 子查询），
	//      这样「按总金额排序 / 按最后跟进排序」才能在数据库层完成，
	//      也顺带干掉了原来每行 4 次的 N+1 查询。
	type rowAgg struct {
		PlayerID             string
		GameID               uint
		LatestLeadID         uint
		LatestUsername       string
		LatestPlayerGameName string
		LatestCountry        string
		LatestIsTarget       string
		LatestRegion         string
		LatestChannel        string
		LatestPlayerAge      int
		LeadStatus           string
		LeadCount            int64
		FirstLeadAt          time.Time
		LastLeadAt           time.Time
		Extension            []byte
		CreatorIDs           string // array_agg
		ClaimedByIDs         string // array_agg
		LeadIDs              string // array_agg
		OrderCount           int64
		PaidOrderCount       int64
		TotalOrderAmount     float64
		FirstPaidAt          sql.NullTime
		LastPaidAt           sql.NullTime
		LastFollowAt         sql.NullTime
	}

	// 视图筛选 / 排序（P19）：只在请求带了 view_id 时生效
	viewEntity, viewFilters, viewSorts := r.viewRulesFromRequest(c)
	if viewEntity != model.ListViewEntityPlayer && viewEntity != model.ListViewEntityFollowPlayer {
		// 传了别的实体的视图 id —— 不套用规则
		viewFilters, viewSorts = nil, nil
	}
	filterSQL, filterArgs := buildFilterSQL(viewEntity, viewFilters)
	sortSQL := buildSortSQL(viewEntity, viewSorts, "a.last_lead_at DESC")

	// raw SQL 一次取齐(player 行级聚合)
	// base 作为子查询直接嵌进 CTE
	inner := `
		WITH leads_filtered AS (?),
		agg AS (
			SELECT
				l.player_id,
				l.game_id,
				(SELECT id FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1) AS latest_lead_id,
				COALESCE((SELECT player_username FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_username,
				COALESCE((SELECT player_game_name FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_player_game_name,
				COALESCE((SELECT player_country FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_country,
				COALESCE((SELECT is_target FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_is_target,
				COALESCE((SELECT region FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_region,
				COALESCE((SELECT channel FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS latest_channel,
				COALESCE((SELECT player_age FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), 0) AS latest_player_age,
				COALESCE((SELECT status FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1), '') AS lead_status,
				COUNT(*) AS lead_count,
				MIN(l.created_at) AS first_lead_at,
				MAX(l.created_at) AS last_lead_at,
				(SELECT extension FROM leads_filtered lf
				   WHERE lf.player_id = l.player_id AND lf.game_id = l.game_id
				   ORDER BY lf.created_at DESC LIMIT 1) AS extension,
				COALESCE(array_agg(DISTINCT l.creator_id), '{}') AS creator_ids,
				COALESCE(array_agg(DISTINCT l.claimed_by) FILTER (WHERE l.claimed_by IS NOT NULL), '{}') AS claimed_by_ids,
				COALESCE(array_agg(l.id ORDER BY l.id), '{}') AS lead_ids
			FROM leads_filtered l
			GROUP BY l.player_id, l.game_id
		)
		SELECT
			a.player_id,
			a.game_id,
			a.latest_lead_id,
			a.latest_username,
			a.latest_player_game_name,
			a.latest_country,
			a.latest_is_target,
			a.latest_region,
			a.latest_channel,
			a.latest_player_age,
			a.lead_status,
			a.lead_count,
			a.first_lead_at,
			a.last_lead_at,
			a.extension,
			a.creator_ids,
			a.claimed_by_ids,
			a.lead_ids,
			COALESCE(ord.order_count, 0) AS order_count,
			COALESCE(ord.paid_order_count, 0) AS paid_order_count,
			COALESCE(ord.total_order_amount, 0) AS total_order_amount,
			ord.first_paid_at,
			ord.last_paid_at,
			fol.last_follow_at
		FROM agg a
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS order_count,
				COUNT(*) FILTER (WHERE o.status = 'paid') AS paid_order_count,
				COALESCE(SUM(o.amount) FILTER (WHERE o.status = 'paid'), 0) AS total_order_amount,
				MIN(o.order_time) FILTER (WHERE o.status = 'paid') AS first_paid_at,
				MAX(o.order_time) FILTER (WHERE o.status = 'paid') AS last_paid_at
			FROM orders o
			WHERE o.player_id = a.player_id AND o.game_id = a.game_id AND o.deleted_at IS NULL
		) ord ON TRUE
		LEFT JOIN LATERAL (
			SELECT MAX(fr.created_at) AS last_follow_at
			FROM lead_follow_records fr
			JOIN leads l2 ON l2.id = fr.lead_id
			WHERE l2.player_id = a.player_id AND l2.game_id = a.game_id AND fr.deleted_at IS NULL
		) fol ON TRUE
		WHERE 1 = 1` + filterSQL

	// 总数也要套用筛选 —— 否则筛选后分页器显示的条数不对
	countArgs := make([]interface{}, 0, len(filterArgs)+1)
	countArgs = append(countArgs, base)
	countArgs = append(countArgs, filterArgs...)
	var total int64
	if err := r.DB.Raw("SELECT COUNT(*) FROM ("+inner+") AS t", countArgs...).Scan(&total).Error; err != nil {
		response.ServerError(c, "查询失败: "+err.Error())
		return
	}

	dataArgs := make([]interface{}, 0, len(filterArgs)+3)
	dataArgs = append(dataArgs, base)
	dataArgs = append(dataArgs, filterArgs...)
	dataArgs = append(dataArgs, pageSize, (page-1)*pageSize)
	q := inner + " ORDER BY " + sortSQL + " LIMIT ? OFFSET ?"
	rows, err := r.DB.Raw(q, dataArgs...).Rows()
	if err != nil {
		response.ServerError(c, "查询失败: "+err.Error())
		return
	}
	defer rows.Close()

	players := make([]PlayerSummary, 0)
	for rows.Next() {
		var ra rowAgg
		if err := rows.Scan(
			&ra.PlayerID, &ra.GameID, &ra.LatestLeadID, &ra.LatestUsername, &ra.LatestPlayerGameName,
			&ra.LatestCountry, &ra.LatestIsTarget, &ra.LatestRegion, &ra.LatestChannel,
			&ra.LatestPlayerAge, &ra.LeadStatus,
			&ra.LeadCount, &ra.FirstLeadAt, &ra.LastLeadAt, &ra.Extension,
			&ra.CreatorIDs, &ra.ClaimedByIDs, &ra.LeadIDs,
			&ra.OrderCount, &ra.PaidOrderCount, &ra.TotalOrderAmount,
			&ra.FirstPaidAt, &ra.LastPaidAt, &ra.LastFollowAt,
		); err != nil {
			response.ServerError(c, "扫描失败: "+err.Error())
			return
		}

		p := PlayerSummary{
			PlayerID:             ra.PlayerID,
			GameID:               ra.GameID,
			LatestUsername:       ra.LatestUsername,
			LatestPlayerGameName: ra.LatestPlayerGameName,
			LatestCountry:        ra.LatestCountry,
			LatestIsTarget:       ra.LatestIsTarget,
			LatestRegion:         ra.LatestRegion,
			LatestChannel:        ra.LatestChannel,
			LatestPlayerAge:      ra.LatestPlayerAge,
			LeadStatus:           ra.LeadStatus,
			LeadCount:            ra.LeadCount,
			FirstLeadAt:          &ra.FirstLeadAt,
			LastLeadAt:           &ra.LastLeadAt,
			OrderCount:           ra.OrderCount,
			PaidOrderCount:       ra.PaidOrderCount,
			TotalOrderAmount:     ra.TotalOrderAmount,
		}
		if ra.CreatorIDs != "" {
			p.CreatorIDs = parsePgIntArray(ra.CreatorIDs)
		}
		if ra.ClaimedByIDs != "" {
			p.ClaimedByIDs = parsePgIntArray(ra.ClaimedByIDs)
		}
		if ra.LeadIDs != "" {
			p.LeadIDs = parsePgIntArray(ra.LeadIDs)
		}
		p.LatestLeadID = ra.LatestLeadID
		if ra.FirstPaidAt.Valid {
			t := ra.FirstPaidAt.Time
			p.FirstPaidAt = &t
		}
		if ra.LastPaidAt.Valid {
			t := ra.LastPaidAt.Time
			p.LastPaidAt = &t
		}
		if ra.LastFollowAt.Valid {
			t := ra.LastFollowAt.Time
			p.LastFollowAt = &t
		}
		p.IsPaid = ra.PaidOrderCount > 0

		// Game 信息(代码 + 名称)—— 用 NewDB session 避免与 rows 迭代共用连接
		// Unscoped:即使游戏被软删,玩家页也要能看到(避免空指针/字段缺失)
		var game model.Game
		if err := r.DB.Session(&gorm.Session{NewDB: true}).Unscoped().First(&game, ra.GameID).Error; err == nil {
			p.GameCode = game.Code
			p.GameName = game.Name
		}

		players = append(players, p)
	}

	// 人员名字(P10 动态列的 creator_names / claimer_names 用)—— 一次批量查,避免逐行查询
	r.fillUserNames(players)

	// 币种(一次批量查):玩家可能有多币种订单
	r.fillPlayerCurrencies(players)

	response.OK(c, gin.H{
		"list":      players,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// fillUserNames 批量把 creator_ids / claimed_by_ids 映射成花名
//
// P10 的 player 默认视图里有「前端GS / 后端GS」两列(formatter=user_list),
// 但 PlayerSummary 之前只返回 id,导致列永远显示「—」。这里补上名字数组。
func (r *Router) fillUserNames(players []PlayerSummary) {
	idSet := map[uint]bool{}
	for _, p := range players {
		for _, id := range p.CreatorIDs {
			idSet[id] = true
		}
		for _, id := range p.ClaimedByIDs {
			idSet[id] = true
		}
	}
	if len(idSet) == 0 {
		return
	}
	ids := make([]uint, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}

	var users []model.User
	r.DB.Unscoped().Where("id IN ?", ids).Find(&users)
	nameMap := make(map[uint]string, len(users))
	for _, u := range users {
		name := u.RealName
		if name == "" {
			name = u.Username
		}
		nameMap[u.ID] = name
	}

	for i := range players {
		players[i].CreatorNames = namesOf(nameMap, players[i].CreatorIDs)
		players[i].ClaimerNames = namesOf(nameMap, players[i].ClaimedByIDs)
	}
}

// namesOf 按 id 顺序取名字(取不到就跳过)
func namesOf(nameMap map[uint]string, ids []uint) []string {
	if len(ids) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, ok := nameMap[id]; ok {
			out = append(out, n)
		}
	}
	return out
}

// fillPlayerCurrencies 批量填充玩家订单里出现过的币种
//
// 一次查询搞定(元组 IN),避免逐行查订单。
func (r *Router) fillPlayerCurrencies(players []PlayerSummary) {
	if len(players) == 0 {
		return
	}
	var sb strings.Builder
	sb.WriteString("SELECT DISTINCT player_id, game_id, currency FROM orders WHERE deleted_at IS NULL AND (player_id, game_id) IN (")
	args := make([]interface{}, 0, len(players)*2)
	for i, p := range players {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString("(?,?)")
		args = append(args, p.PlayerID, p.GameID)
	}
	sb.WriteString(")")

	type currencyRow struct {
		PlayerID string
		GameID   uint
		Currency string
	}
	var rows []currencyRow
	if err := r.DB.Raw(sb.String(), args...).Scan(&rows).Error; err != nil {
		return
	}
	// key: player_id|game_id → 币种集合
	grouped := map[string][]string{}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Currency == "" {
			continue
		}
		key := row.PlayerID + "|" + strconv.FormatUint(uint64(row.GameID), 10)
		if seen[key+"|"+row.Currency] {
			continue
		}
		seen[key+"|"+row.Currency] = true
		grouped[key] = append(grouped[key], row.Currency)
	}
	for i := range players {
		key := players[i].PlayerID + "|" + strconv.FormatUint(uint64(players[i].GameID), 10)
		players[i].Currencies = grouped[key]
	}
}

// playerDetail 玩家详情(GET /api/v1/players/:player_id/:game_id)
//
// 包含头部聚合 + leads 时间线 + orders + follow_records
func (r *Router) playerDetail(c *gin.Context) {
	playerID := c.Param("player_id")
	gameIDStr := c.Param("game_id")
	if playerID == "" || gameIDStr == "" {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "缺少 player_id / game_id")
		return
	}
	gid, err := strconv.ParseUint(gameIDStr, 10, 64)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "game_id 格式错误")
		return
	}

	// 先查至少一条 lead(用于权限检查)
	var oneLead model.Lead
	leadQ := r.DB.Where("player_id = ? AND game_id = ?", playerID, uint(gid))
	if err := leadQ.First(&oneLead).Error; err != nil {
		response.NotFound(c, "玩家不存在")
		return
	}
	if !r.canAccessLead(c, &oneLead) {
		response.Forbidden(c, "无权查看该玩家")
		return
	}

	// 所有 leads(按时间倒序)
	var leads []model.Lead
	r.DB.Where("player_id = ? AND game_id = ?", playerID, uint(gid)).
		Preload("Game").Preload("Creator").Preload("ClaimedByUser").
		Order("created_at DESC").
		Find(&leads)

	// 所有 orders
	var orders []model.Order
	r.DB.Where("player_id = ? AND game_id = ?", playerID, uint(gid)).
		Where("deleted_at IS NULL").
		Preload("Game").Preload("Lead").
		Order("order_time DESC").
		Find(&orders)

	// 所有 follow_records(通过 leads 关联)
	leadIDs := make([]uint, len(leads))
	for i, l := range leads {
		leadIDs[i] = l.ID
	}
	var followRecords []model.LeadFollowRecord
	if len(leadIDs) > 0 {
		r.DB.Where("lead_id IN ?", leadIDs).
			Preload("Follower").
			Order("created_at DESC").
			Find(&followRecords)
	}

	// 头部聚合
	summary := PlayerSummary{
		PlayerID:       playerID,
		GameID:         uint(gid),
		LatestUsername: oneLead.PlayerUsername,
		LatestCountry:  oneLead.PlayerCountry,
		LatestIsTarget: string(oneLead.IsTarget),
		LeadCount:      int64(len(leads)),
		OrderCount:     int64(len(orders)),
	}
	if len(leads) > 0 {
		summary.FirstLeadAt = &leads[len(leads)-1].CreatedAt
		summary.LastLeadAt = &leads[0].CreatedAt
		// 头部信息统一取**最新**一条 lead(leads 已按 created_at DESC 排序),
		// 与玩家列表页(P10 动态列)口径一致
		latest := leads[0]
		summary.LatestUsername = latest.PlayerUsername
		summary.LatestCountry = latest.PlayerCountry
		summary.LatestIsTarget = string(latest.IsTarget)
		summary.LatestRegion = latest.Region
		summary.LatestChannel = latest.Channel
		summary.LatestPlayerAge = latest.PlayerAge
		summary.LeadStatus = string(latest.Status)
	}
	// paid 订单 / 总金额
	var paid int64
	var totalAmt float64
	for _, o := range orders {
		if o.Status == model.OrderStatusPaid {
			paid++
			totalAmt += o.Amount
		}
	}
	summary.PaidOrderCount = paid
	summary.TotalOrderAmount = totalAmt
	// 币种(去重)—— 前端用币种注册表解析符号
	currencySeen := map[string]bool{}
	for _, o := range orders {
		if o.Currency == "" || currencySeen[o.Currency] {
			continue
		}
		currencySeen[o.Currency] = true
		summary.Currencies = append(summary.Currencies, o.Currency)
	}
	// creator / claimed 集合
	creatorSet := map[uint]bool{}
	claimedSet := map[uint]bool{}
	for _, l := range leads {
		creatorSet[l.CreatorID] = true
		if l.ClaimedBy != nil {
			claimedSet[*l.ClaimedBy] = true
		}
		summary.LeadIDs = append(summary.LeadIDs, l.ID)
	}
	// P13 强制编辑入口:leads 已按 created_at DESC 排序,索引 0 即最新
	if len(leads) > 0 {
		summary.LatestLeadID = leads[0].ID
	}
	for k := range creatorSet {
		summary.CreatorIDs = append(summary.CreatorIDs, k)
	}
	for k := range claimedSet {
		summary.ClaimedByIDs = append(summary.ClaimedByIDs, k)
	}
	// game info
	var game model.Game
	if err := r.DB.First(&game, uint(gid)).Error; err == nil {
		summary.GameCode = game.Code
		summary.GameName = game.Name
	}
	// 最后跟进
	if len(followRecords) > 0 {
		t := followRecords[0].CreatedAt
		summary.LastFollowAt = &t
	}

	response.OK(c, gin.H{
		"summary":        summary,
		"leads":          leads,
		"orders":         orders,
		"follow_records": followRecords,
	})
}

// playerKPI 玩家 KPI 总览(GET /api/v1/players/kpi)
//
// 4 卡:玩家总数 / 目标玩家 / 有订单玩家 / 今日新增玩家
// 权限:同 playerList(走同一套 RBAC 过滤)
func (r *Router) playerKPI(c *gin.Context) {
	role := middleware.GetCurrentRole(c)

	base := r.DB.Model(&model.Lead{})
	switch role {
	case model.RoleAdmin:
	default:
		if ids, restricted := r.visibleUserIDs(c); restricted {
			base = base.Where("creator_id IN ? OR claimed_by IN ?", ids, ids)
		} else {
			response.Forbidden(c, "无权访问")
			return
		}
	}

	// 玩家总数
	var totalPlayers int64
	r.DB.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM (?) AS l GROUP BY l.player_id, l.game_id) AS p", base).Scan(&totalPlayers)

	// 目标玩家数
	var targetPlayers int64
	targetBase := base.Session(&gorm.Session{}).Where("is_target = ?", model.IsTargetTrue)
	r.DB.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM (?) AS l GROUP BY l.player_id, l.game_id) AS p", targetBase).Scan(&targetPlayers)

	// 有订单玩家数(基于 paid 订单)
	hasOrdersSub := r.DB.Model(&model.Order{}).
		Select("DISTINCT player_id, game_id").
		Where("status = ?", model.OrderStatusPaid).
		Where("deleted_at IS NULL")
	var withOrders int64
	withOrdersBase := base.Session(&gorm.Session{}).Where("(player_id, game_id) IN (?)", hasOrdersSub)
	r.DB.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM (?) AS l GROUP BY l.player_id, l.game_id) AS p", withOrdersBase).Scan(&withOrders)

	// 今日新增玩家
	today := time.Now().Truncate(24 * time.Hour)
	var todayNew int64
	todayBase := base.Session(&gorm.Session{}).Where("created_at >= ?", today)
	r.DB.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM (?) AS l GROUP BY l.player_id, l.game_id) AS p", todayBase).Scan(&todayNew)

	response.OK(c, gin.H{
		"total_players":  totalPlayers,
		"target_players": targetPlayers,
		"with_orders":    withOrders,
		"today_new":      todayNew,
	})
}

// parsePgIntArray 解析 PostgreSQL int[] 字面量"{1,2,3}" → []uint
func parsePgIntArray(s string) []uint {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return nil
	}
	s = s[1 : len(s)-1]
	parts := strings.Split(s, ",")
	out := make([]uint, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if v, err := strconv.ParseUint(p, 10, 64); err == nil {
			out = append(out, uint(v))
		}
	}
	return out
}
