package service

import (
	"errors"
	"sort"
	"strconv"
	"time"

	"gorm.io/gorm"

	"crm-backend/internal/model"
)

// AttributionResult 归属结果
type AttributionResult struct {
	Order            *model.Order
	MatchedLeadCount int
}

// Attributor 订单归属服务
//
// 规则(player_id + game_id 联合匹配):
//   - 唯一命中 (count == 1): auto_attributed, lead_id 填充
//   - 0 命中 / 多命中 (count == 0 || count >= 2): pending_attribution, lead_id = NULL
//   - 同时检查是否该玩家该游戏首单 (IsFirstCharge)
type Attributor struct {
	DB *gorm.DB
}

// NewAttributor 创建归属服务
func NewAttributor(db *gorm.DB) *Attributor {
	return &Attributor{DB: db}
}

// Attribute 对单笔订单执行归属逻辑(单条入口:webhook / API 单条)
func (a *Attributor) Attribute(order *model.Order) error {
	return a.attribute(order, nil, 0)
}

// AttributeInBatch 批量归属:首单判定会把「本批里同一玩家的更早订单」算进去
//
// 批量入库时本批订单还没落库,只查 DB 的话同一批里同一玩家的多笔充值
// 每笔都数到 0 → 全部标成首单,A 组业绩被放大 N 倍。
//
// batchFirst:key = game_id|player_id,value = 本批里已判为首单的订单下标;
// idx:当前订单在批内的下标。
func (a *Attributor) AttributeInBatch(order *model.Order, batchFirst map[string]int, idx int) error {
	return a.attribute(order, batchFirst, idx)
}

func (a *Attributor) attribute(order *model.Order, batchFirst map[string]int, idx int) error {
	if order.GameID == 0 || order.PlayerID == "" {
		return errors.New("订单缺少 game_id 或 player_id,无法归属")
	}

	// 查询匹配的 lead (player_id + game_id)
	//
	// P14:分两级匹配
	//   1. 优先 pending / claimed(活跃注册)
	//      —— 唯一命中才自动归属;多条命中仍是 pending(历史行为,人工介入)
	//   2. 若一条都没命中,再退到 archived —— 已归档注册的历史订单仍需归到它头上,
	//      否则玩家被归档后他的所有订单永久悬空(收入算不进该注册 / 玩家页显示 0)
	var leads []model.Lead
	if err := a.DB.Where(
		"player_id = ? AND game_id = ? AND status IN ?",
		order.PlayerID, order.GameID,
		[]model.LeadStatus{model.LeadStatusPending, model.LeadStatusClaimed},
	).Find(&leads).Error; err != nil {
		return err
	}

	usedArchivedFallback := false
	if len(leads) == 0 {
		// fallback:已归档注册(取最新一条,历史订单归到最后一次归档的那条)
		var archived []model.Lead
		if err := a.DB.Where(
			"player_id = ? AND game_id = ? AND status = ?",
			order.PlayerID, order.GameID, model.LeadStatusArchived,
		).Order("id DESC").Limit(1).Find(&archived).Error; err != nil {
			return err
		}
		leads = archived
		usedArchivedFallback = len(archived) > 0
	}

	order.MatchedLeadCount = len(leads)

	// 自动归属条件:唯一命中,或走 archived fallback(此时因 Limit(1) 恒为 1 条)
	if len(leads) == 1 || (usedArchivedFallback && len(leads) >= 1) {
		lead := leads[0]
		order.LeadID = &lead.ID
		order.AttributionStatus = model.AttributionAuto
		now := time.Now()
		order.AttributedAt = &now
	} else {
		// 0 命中(玩家不在任何 lead 里)/ 多条活跃注册命中 → 待人工处理
		order.LeadID = nil
		order.AttributionStatus = model.AttributionPending
	}

	// 判断是否首单 (针对已归属的订单,查询该玩家+游戏的已支付订单数)
	if order.LeadID != nil && order.Status == model.OrderStatusPaid {
		key := firstChargeKey(order.GameID, order.PlayerID)
		if prev, ok := batchFirst[key]; ok && prev != idx {
			// 本批里同一玩家更早的那笔已经算首单,本单不是
			order.IsFirstCharge = false
			return nil
		}

		var count int64
		// 当前订单未入库,先排除自己(用 order_no 排除)
		query := a.DB.Model(&model.Order{}).Where(
			"player_id = ? AND game_id = ? AND status = ? AND order_no <> ?",
			order.PlayerID, order.GameID, model.OrderStatusPaid, order.OrderNo,
		)
		if err := query.Count(&count).Error; err != nil {
			return err
		}
		order.IsFirstCharge = (count == 0)
		if order.IsFirstCharge && batchFirst != nil {
			batchFirst[key] = idx
		}
	}

	return nil
}

// firstChargeKey 首单判定的玩家键(同一游戏内按玩家去重)
func firstChargeKey(gameID uint, playerID string) string {
	return strconv.FormatUint(uint64(gameID), 10) + "|" + playerID
}

// OrderIndexesByTime 返回按 (order_time, 原下标) 升序排列的下标序列
//
// 批量归属按这个顺序处理,保证同一批里同一玩家最早的那笔拿到首单,
// 不受上传文件里行顺序的影响。
func OrderIndexesByTime(orders []model.Order) []int {
	seq := make([]int, len(orders))
	for i := range seq {
		seq[i] = i
	}
	sort.SliceStable(seq, func(x, y int) bool {
		return orders[seq[x]].OrderTime.Before(orders[seq[y]].OrderTime)
	})
	return seq
}

// AttributeManual 人工绑定(管理员手动指定 lead_id)
func (a *Attributor) AttributeManual(orderID uint, leadID uint, userID uint) error {
	// 校验 lead 存在
	var lead model.Lead
	if err := a.DB.First(&lead, leadID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("目标 lead 不存在")
		}
		return err
	}

	// 更新订单
	now := time.Now()
	updates := map[string]interface{}{
		"lead_id":             lead.ID,
		"attribution_status":  model.AttributionManual,
		"attributed_at":       &now,
		"attributed_by":       userID,
		"matched_lead_count":  1,
	}
	return a.DB.Model(&model.Order{}).
		Where("id = ?", orderID).
		Updates(updates).Error
}

// AttributeBatch 批量归属(用于上传后的批量处理)
//
// 按 (order_time, 批内下标) 排序后逐条归属,同一玩家最早的那笔拿首单。
func (a *Attributor) AttributeBatch(orders []model.Order) error {
	batchFirst := map[string]int{}
	for _, i := range OrderIndexesByTime(orders) {
		if err := a.AttributeInBatch(&orders[i], batchFirst, i); err != nil {
			return err
		}
	}
	return nil
}

// IsFirstPaidOrderForPlayer 查询玩家在该游戏是否已有已支付订单(不包括当前订单号)
func (a *Attributor) IsFirstPaidOrderForPlayer(gameID uint, playerID string, excludeOrderNo string) (bool, error) {
	var count int64
	err := a.DB.Model(&model.Order{}).Where(
		"game_id = ? AND player_id = ? AND status = ? AND order_no <> ?",
		gameID, playerID, model.OrderStatusPaid, excludeOrderNo,
	).Count(&count).Error
	return count == 0, err
}