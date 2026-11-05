package api

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"crm-backend/internal/service"
	"crm-backend/pkg/response"
)

// TemplateSystemField 模板字段清单里的一个字段
type TemplateSystemField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Group    string `json:"group"`    // 分组:核心 / 关联 / 系统
	Type     string `json:"type"`     // string / number / time / bool
	Required bool   `json:"required"` // 导入必填
	Mappable bool   `json:"mappable"` // 是否可以从上传文件映射
	Remark   string `json:"remark"`
}

// orderSystemFields 订单相关的全部系统字段
//
// 分组:
//   - 核心:可从上传文件映射
//   - 关联:由归属的注册带出(不可映射)
//   - 系统:系统生成(不可映射)
var orderSystemFields = []TemplateSystemField{
	{Key: "order_no", Label: "订单号", Group: "核心", Type: "string", Required: true, Mappable: true},
	{Key: "player_id", Label: "玩家 ID", Group: "核心", Type: "string", Required: true, Mappable: true},
	{Key: "amount", Label: "金额", Group: "核心", Type: "number", Required: true, Mappable: true},
	{Key: "currency", Label: "币种", Group: "核心", Type: "string", Mappable: true, Remark: "留空用模板默认币种"},
	{Key: "status", Label: "订单状态", Group: "核心", Type: "string", Mappable: true, Remark: "按下方状态映射转换"},
	{Key: "order_time", Label: "下单时间", Group: "核心", Type: "time", Required: true, Mappable: true},
	{Key: "paid_at", Label: "支付时间", Group: "核心", Type: "time", Mappable: true},
	{Key: "remark", Label: "备注", Group: "核心", Type: "string", Mappable: true},

	{Key: "lead_player_username", Label: "注册用户名", Group: "关联", Type: "string"},
	{Key: "lead_player_game_name", Label: "注册玩家名", Group: "关联", Type: "string"},
	{Key: "lead_player_country", Label: "注册国家", Group: "关联", Type: "string"},
	{Key: "lead_region", Label: "注册区服", Group: "关联", Type: "string"},
	{Key: "lead_is_target", Label: "注册目标", Group: "关联", Type: "bool"},
	{Key: "lead_creator", Label: "注册前端GS", Group: "关联", Type: "string"},
	{Key: "lead_claimer", Label: "注册后端GS", Group: "关联", Type: "string"},

	{Key: "id", Label: "订单 ID", Group: "系统", Type: "number"},
	{Key: "game_id", Label: "游戏", Group: "系统", Type: "number"},
	{Key: "lead_id", Label: "归属注册", Group: "系统", Type: "number", Remark: "导入后按玩家 ID 自动归属"},
	{Key: "source", Label: "来源", Group: "系统", Type: "string", Remark: "手动上传固定为 manual"},
	{Key: "partner_id", Label: "合作方", Group: "系统", Type: "number"},
	{Key: "attribution_status", Label: "归属状态", Group: "系统", Type: "string"},
	{Key: "attributed_at", Label: "归属时间", Group: "系统", Type: "time"},
	{Key: "attributed_by", Label: "归属操作人", Group: "系统", Type: "number"},
	{Key: "matched_lead_count", Label: "匹配注册数", Group: "系统", Type: "number"},
	{Key: "is_first_charge", Label: "是否首充", Group: "系统", Type: "bool"},
	{Key: "import_batch", Label: "导入批次", Group: "系统", Type: "string"},
	{Key: "imported_by", Label: "导入人", Group: "系统", Type: "number"},
	{Key: "raw_payload", Label: "原始数据", Group: "系统", Type: "string", Remark: "未映射的列原样保留"},
	{Key: "created_at", Label: "入库时间", Group: "系统", Type: "time"},
	{Key: "updated_at", Label: "更新时间", Group: "系统", Type: "time"},
}

// playerSystemFields 玩家(注册)相关的全部系统字段
var playerSystemFields = []TemplateSystemField{
	{Key: "player_id", Label: "玩家 ID", Group: "核心", Type: "string", Required: true, Mappable: true},
	{Key: "player_username", Label: "玩家账号", Group: "核心", Type: "string", Required: true, Mappable: true},
	{Key: "channel", Label: "渠道", Group: "核心", Type: "string", Required: true, Mappable: true},
	{Key: "player_game_name", Label: "玩家游戏名", Group: "核心", Type: "string", Mappable: true},
	{Key: "region", Label: "区服", Group: "核心", Type: "string", Mappable: true},
	{Key: "player_country", Label: "国家", Group: "核心", Type: "string", Mappable: true},
	{Key: "player_age", Label: "年龄", Group: "核心", Type: "number", Mappable: true},
	{Key: "is_target", Label: "是否目标", Group: "核心", Type: "bool", Mappable: true, Remark: "目标 / 非目标"},
	{Key: "community", Label: "社群", Group: "核心", Type: "string", Mappable: true},
	{Key: "remark", Label: "备注", Group: "核心", Type: "string", Mappable: true},

	{Key: "id", Label: "注册 ID", Group: "系统", Type: "number"},
	{Key: "game_id", Label: "游戏", Group: "系统", Type: "number", Remark: "由所选游戏决定"},
	{Key: "creator_id", Label: "前端GS", Group: "系统", Type: "number", Remark: "导入人"},
	{Key: "status", Label: "注册状态", Group: "系统", Type: "string", Remark: "导入固定为待对接"},
	{Key: "claimed_by", Label: "认领人", Group: "系统", Type: "number"},
	{Key: "claimed_at", Label: "认领时间", Group: "系统", Type: "time"},
	{Key: "released_by", Label: "释放人", Group: "系统", Type: "number"},
	{Key: "released_at", Label: "释放时间", Group: "系统", Type: "time"},
	{Key: "token_code", Label: "Token", Group: "系统", Type: "string"},
	{Key: "screenshots", Label: "截图", Group: "系统", Type: "string"},
	{Key: "extension", Label: "扩展字段", Group: "系统", Type: "string"},
	{Key: "paid_mark", Label: "付费标记", Group: "系统", Type: "bool"},
	{Key: "created_at", Label: "提交时间", Group: "系统", Type: "time"},
	{Key: "updated_at", Label: "更新时间", Group: "系统", Type: "time"},
}

// requiredTemplateFields 各 entity 的导入必填字段
func requiredTemplateFields(entityType string) []string {
	if entityType == UploadTemplateEntityPlayer {
		return []string{"player_id", "player_username", "channel"}
	}
	return []string{"order_no", "player_id", "amount", "order_time"}
}

// uploadTemplateSystemFields 系统字段清单(admin)
//
// GET /api/v1/upload-templates/system-fields?entity=order|player
// 前端据此渲染「字段映射」表 —— 展示系统里关于该实体的**全部**字段,
// 其中可映射的字段允许 admin 自定义对应上传文件的列名。
func (r *Router) uploadTemplateSystemFields(c *gin.Context) {
	entityType := normalizeEntityType(c.Query("entity"))
	if entityType == UploadTemplateEntityPlayer {
		response.OK(c, playerSystemFields)
		return
	}
	response.OK(c, orderSystemFields)
}

// uploadTemplateInspectHeader 读取上传文件的表头列名(admin)
//
// POST /api/v1/upload-templates/inspect-header  (multipart: file)
// 返回 {"columns": ["订单号", "玩家ID", ...]}
// 前端用它把「上传文件列名」做成下拉选择,免得手打列名打错。
func (r *Router) uploadTemplateInspectHeader(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "未上传文件: "+err.Error())
		return
	}
	src, err := fileHeader.Open()
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "打开文件失败")
		return
	}
	defer src.Close()
	fileBytes, err := io.ReadAll(src)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "读取文件失败")
		return
	}
	columns, err := service.ReadFileHeader(fileBytes, fileHeader.Filename)
	if err != nil {
		response.Fail(c, 1, "读取表头失败: "+err.Error())
		return
	}
	response.OK(c, gin.H{"columns": columns, "total": len(columns)})
}
