package api

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
)

// ============ 数据可见范围(权限分层)============
//
// AGENTS 6.1 的口径:
//
//	admin        → 全部可见(不限制)
//	主管(manager) → 自己 + 递归下属(== 本部门全部)
//	组长(lead)    → 自己 + 直属下属(superior_id == actorID)
//	员工(staff)   → 只有自己
//
// 返回的 user id 集合用于给 leads / orders 等表加范围条件。
// 第二个返回值 false 表示"不限制"(admin)。

// visibleUserIDs 当前用户可见的 user id 集合
func (r *Router) visibleUserIDs(c *gin.Context) ([]uint, bool) {
	role := middleware.GetCurrentRole(c)
	userID := middleware.GetCurrentUserID(c)

	if role == model.RoleAdmin {
		return nil, false
	}

	ids := []uint{userID}
	switch role {
	case model.RoleAManager, model.RoleBManager:
		// 主管:本部门全部(下属的下属也算)
		ids = append(ids, r.descendantIDs(userID, true)...)
	case model.RoleALead, model.RoleBLead:
		// 组长:仅直属下属
		ids = append(ids, r.descendantIDs(userID, false)...)
	}
	return ids, true
}

// descendantIDs 取下属 id
//
// recursive=false → 只取直属下属
// recursive=true  → 递归取所有后代(主管看本部门全部)
//
// 上级关系存在 users.superior_id(自关联),dept_id 只在部分老账号上有值,
// 所以按 superior_id 树算范围,不依赖部门字段。
func (r *Router) descendantIDs(actorID uint, recursive bool) []uint {
	var rows []struct {
		ID         uint
		SuperiorID *uint
	}
	if err := r.DB.Model(&model.User{}).
		Select("id", "superior_id").
		Where("status = ?", model.UserStatusEnabled).
		Scan(&rows).Error; err != nil {
		return nil
	}

	childrenOf := map[uint][]uint{}
	for _, u := range rows {
		if u.SuperiorID != nil {
			childrenOf[*u.SuperiorID] = append(childrenOf[*u.SuperiorID], u.ID)
		}
	}

	out := []uint{}
	visited := map[uint]bool{actorID: true}
	level := []uint{actorID}
	for len(level) > 0 {
		var next []uint
		for _, parent := range level {
			for _, child := range childrenOf[parent] {
				if visited[child] {
					continue
				}
				visited[child] = true
				out = append(out, child)
				next = append(next, child)
			}
		}
		if !recursive {
			break // 只取一层(直属下属)
		}
		level = next
	}
	return out
}

// canAccessLead 是否可访问该 lead(按可见范围判断)
//
// 与旧的自由函数版本区别:组长不再"全部允许",只覆盖自己的 + 直属下属的。
func (r *Router) canAccessLead(c *gin.Context, lead *model.Lead) bool {
	if lead == nil {
		return false
	}
	role := middleware.GetCurrentRole(c)
	userID := middleware.GetCurrentUserID(c)

	if role == model.RoleAdmin {
		return true
	}
	if lead.CreatorID == userID {
		return true
	}
	if lead.ClaimedBy != nil && *lead.ClaimedBy == userID {
		return true
	}

	// 主管 / 组长:必须落在可见范围内
	ids, restricted := r.visibleUserIDs(c)
	if !restricted {
		return true
	}
	if containsID(ids, lead.CreatorID) {
		return true
	}
	if lead.ClaimedBy != nil && containsID(ids, *lead.ClaimedBy) {
		return true
	}
	return false
}

// canViewLead 能不能看这条注册的详情
//
// 规则 = canAccessLead(自己创建 / 自己认领 / 范围内)
//      + 对接池里的注册(待认领)对维护部门可见 ——
//        他们靠这个池子接活:不认领之前也得能看详情,
//        否则 follow 端对接池的「查看详情」就是个 403 死按钮。
//
// ⚠️ 这条例外只放宽**读**;写操作(标记付费 / 标记流失 / 释放 / 编辑)仍然走
// canAccessLead —— 池子里的注册没认领之前不能被别人改。
func (r *Router) canViewLead(c *gin.Context, lead *model.Lead) bool {
	if r.canAccessLead(c, lead) {
		return true
	}
	if lead == nil {
		return false
	}
	role := middleware.GetCurrentRole(c)
	if role == model.RoleAdmin {
		return true
	}
	if role.IsFollow() && lead.Status == model.LeadStatusPending && lead.ClaimedBy == nil {
		return true
	}
	return false
}

// visibleLeadScope 返回"可见 lead"的查询条件(用于给 orders 等派生表加范围)
//
// 第二个返回值 false 表示不限制(admin)
// 用法:db.Where("lead_id IN (?)", scope)
func (r *Router) visibleLeadScope(c *gin.Context) (*gorm.DB, bool) {
	ids, restricted := r.visibleUserIDs(c)
	if !restricted {
		return nil, false
	}
	return r.DB.Model(&model.Lead{}).
		Select("id").
		Where("creator_id IN ? OR claimed_by IN ?", ids, ids), true
}

// scopedLeads 返回带可见范围条件的 leads 查询基座(每次调用都是新链,可安全给多个聚合复用)
//
// 列名带表前缀,兼容 JOIN games / users 的查询;admin 不加条件。
// 聚合类接口(stats/*)统一从这里取基座,避免某个看板漏掉范围过滤。
func (r *Router) scopedLeads(c *gin.Context) *gorm.DB {
	q := r.DB.Model(&model.Lead{})
	ids, restricted := r.visibleUserIDs(c)
	if !restricted {
		return q
	}
	return q.Where("(leads.creator_id IN ? OR leads.claimed_by IN ?)", ids, ids)
}

// canAccessOrder 是否可访问该订单(与 orderList 的口径保持一致)
//
//   - 未归属(lead_id IS NULL)→ 只有 admin(订单还没落到任何人头上)
//   - 已归属 → 归属 lead 必须在可见范围内
func (r *Router) canAccessOrder(c *gin.Context, order *model.Order) bool {
	if order == nil {
		return false
	}
	if order.LeadID == nil {
		return middleware.GetCurrentRole(c) == model.RoleAdmin
	}
	var lead model.Lead
	if err := r.DB.Select("id", "creator_id", "claimed_by").First(&lead, *order.LeadID).Error; err != nil {
		return false
	}
	return r.canAccessLead(c, &lead)
}

// clientRoleAllowed 各端允许登录的角色
//
// lead   = 前端提交端(A 部)
// follow = 后端(B 部)
// web    = 主管后台(**只有 admin**,2026-11-04 起主管 / 组长也失去后台权限)
var clientRoleAllowed = map[string][]model.Role{
	"follow": {model.RoleAdmin, model.RoleBManager, model.RoleBLead, model.RoleBStaff},
	"lead":   {model.RoleAdmin, model.RoleAManager, model.RoleALead, model.RoleAStaff},
	"web":    {model.RoleAdmin},
}

// checkClientRole 按端校验角色,返回错误文案(空串 = 通过)
//
// client 为空 / 未知时不限制,保持向后兼容。
func checkClientRole(client string, role model.Role) string {
	if client == "" {
		return ""
	}
	allowed, ok := clientRoleAllowed[client]
	if !ok {
		return ""
	}
	for _, r := range allowed {
		if r == role {
			return ""
		}
	}
	switch client {
	case "follow":
		return "该账号不属于维护部门,请用前端提交端登录"
	case "lead":
		return "该账号不属于前端部门,请用后端登录"
	case "web":
		return "该账号没有后台权限,请用对应端登录"
	}
	return "当前端不允许该角色登录"
}

// containsID 判断 id 是否在列表内
func containsID(list []uint, id uint) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}
