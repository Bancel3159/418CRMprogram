package api

import (
	"crm-backend/internal/model"
)

// ==================== 字段白话说明（出厂） ====================
//
// P18.3 字段库重做：用户反馈「配置中心里看到很多同名字段，不知道哪个是哪个」。
// 根因是字段库只列 code / 实体 / 语义键，客户看到的是技术视角，不是业务视角。
//
// 解法：给每个「语义键 + 值形态」组写一句白话说明，直接告诉客户
// 「这个字段是什么、装的是什么东西」，并说清它出现在哪几张表里。
//
// ⚠️ 键 = canonical_key + "::" + value_shape
//    和前端 FieldLibrary.vue 的分组键保持一致，同义组共用一句说明。
//
// ⚠️ 同一语义键、不同值形态，说明必须不同 —— 形态不同就是不同的东西：
//    creator(单值姓名) / creator_names(多值名单) / creator_id(用户编号)
//    三者装的东西不一样，说明要分别写。

// fieldDescriptionOut 出厂说明表
var fieldDescriptionOut = map[string]string{
	// ---------- 身份 / 归属 ----------
	"lead_id::single":          "注册单在系统里的编号，每条注册提交一个",
	"player_id::single":        "玩家的唯一编号，用来把同一个人的多次注册认成一个人",
	"game_id::id":              "这条数据属于哪个游戏",
	"game_code::single":        "游戏的英文代码，比如 TWD / GGW",
	"channel::single":          "玩家是从哪个渠道来的，比如广告、社群、好友邀请",
	"player_game_name::single": "玩家在游戏里的角色名，跟社交平台用户名不是一回事",

	// ---------- 玩家画像 ----------
	"player_username::single": "玩家在社交平台（Facebook / Line 等）的用户名",
	"player_country::single":  "玩家所在国家",
	"player_age::single":      "玩家年龄",
	"region::single":          "玩家所在区服",

	// ---------- 归属人 ----------
	"creator::single":      "提交这条注册的前端 GS 姓名",
	"creator_names::multi": "提交过这个玩家的所有前端 GS 姓名（多次提交会有多个）",
	"creator_id::id":       "提交这条注册的前端 GS 的系统用户编号",
	"claimer::single":      "认领这条注册的后端 GS 姓名",
	"claimer_names::multi": "跟进过这个玩家的所有后端 GS 姓名",
	"claimed_by_id::id":    "认领这条注册的后端 GS 的系统用户编号",
	"released_by::id":      "把这条注册释放掉的操作人编号",
	"attributor::single":   "执行订单归属操作的人",

	// ---------- 注册流程状态 ----------
	"lead_status::single": "注册单当前状态：待对接 / 已对接 / 已流失",
	"claimed_at::single":  "后端 GS 认领这条注册的时间",
	"released_at::single": "注册被释放出来的时间",
	"is_paid::single":     "这条注册是否已付费（系统按订单自动判断）",
	"paid_mark::single":   "人工标记这条注册已付费",
	"is_lost::single":     "这条注册是否已流失",
	"lost_reason::single": "流失原因",
	"is_target::single":   "这条注册是不是目标玩家",

	// ---------- 时间 ----------
	"lead_created_at::single":       "这条注册被提交进来的时间",
	"updated_at::single":            "这条数据最后一次变更的时间",
	"last_player_active_at::single": "玩家最后一次活跃（上线/充值）的时间",
	"first_lead_at::single":         "这个玩家第一次注册的时间",
	"last_lead_at::single":          "这个玩家最近一次注册的时间",
	"first_paid_at::single":         "这个玩家第一次付费的时间",
	"last_paid_at::single":          "这个玩家最近一次付费的时间",
	"order_time::single":            "玩家在游戏里下单的时间",
	"order_created_at::single":      "这笔订单进入我们系统的时间",
	"order_paid_at::single":         "这笔订单支付完成的时间",
	"attributed_at::single":         "这笔订单被归属到注册单的时间",

	// ---------- 聚合统计 ----------
	"lead_count::single":          "这个玩家累计提交过多少条注册",
	"follow_count::single":        "这个玩家累计跟进过多少条记录",
	"last_follow_at::single":      "最后一次跟进的时间",
	"last_follow_type::single":    "最后一次跟进的类型",
	"last_follow_content::single": "最后一次跟进写的内容",
	"order_count::single":         "这个玩家累计产生多少笔订单",
	"paid_order_count::single":    "其中已支付的订单笔数",
	"total_order_amount::single":  "这个玩家所有订单的金额合计",
	"currency::single":            "这个玩家充值用过的币种",

	// ---------- 订单 ----------
	"order_no::single":           "订单编号",
	"order_status::single":       "订单状态，比如已支付 / 未支付",
	"order_source::single":       "订单来源，比如合作方 webhook、批量导入",
	"amount::single":             "这笔订单的金额",
	"is_first_charge::single":    "是不是这个玩家的首充",
	"attribution_status::single": "这笔订单有没有归属到某条注册单",
	"matched_lead_count::single": "这笔订单匹配到几条注册单，大于 1 说明玩家重复提交过",
	"import_batch::single":       "订单是从哪个导入批次进来的",
	"importer::single":           "导入这批订单的人",
	"partner::single":            "订单来自哪个合作方",

	// ---------- 表单补充 ----------
	"community::single":   "玩家所在的社群，比如 Discord",
	"token_code::single":  "游戏登录 Token",
	"remark::single":      "自由备注，各表各自的内容",
	"screenshots::single": "录入时上传的截图",
}

// fieldDescriptionKey 组装说明表的键
func fieldDescriptionKey(canonicalKey string, shape model.FieldValueShape) string {
	if canonicalKey == "" {
		return ""
	}
	s := string(shape)
	if s == "" {
		s = string(model.FieldShapeSingle)
	}
	return canonicalKey + "::" + s
}

// fieldDescriptionLookup 取某个字段的出厂说明
func fieldDescriptionLookup(canonicalKey string, shape model.FieldValueShape) string {
	return fieldDescriptionOut[fieldDescriptionKey(canonicalKey, shape)]
}
