package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"crm-backend/internal/middleware"
	"crm-backend/internal/model"
	"crm-backend/internal/service"
	"crm-backend/pkg/response"
)

// playerImportSummary 玩家导入汇总
type playerImportSummary struct {
	Total    int `json:"total"`
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
}

// playerImportPreview 玩家上传预览(不入库)
//
// POST /api/v1/players/import/preview  (multipart: game_id, template_id, file)
func (r *Router) playerImportPreview(c *gin.Context) {
	gameID, tpl, fileBytes, filename, ok := r.parsePlayerImportRequest(c)
	if !ok {
		return
	}
	_ = gameID

	parser := service.NewPlayerExcelParser()
	parseRes, err := parser.Parse(fileBytes, filename, &tpl)
	if err != nil {
		response.Fail(c, 1, "文件解析失败: "+err.Error())
		return
	}
	if len(parseRes.Rows) == 0 {
		response.Fail(c, 1, "未解析到有效数据行")
		return
	}

	response.OK(c, gin.H{
		"total_rows": len(parseRes.Rows),
		"preview":    parseRes.Rows,
		"errors":     parseRes.Errors,
	})
}

// playerImport 玩家上传入库
//
// POST /api/v1/players/import  (multipart: game_id, template_id, file)
//
// 导入的注册一律落在「待对接」状态,创建人 = 导入人。
func (r *Router) playerImport(c *gin.Context) {
	gameID, tpl, fileBytes, filename, ok := r.parsePlayerImportRequest(c)
	if !ok {
		return
	}

	parser := service.NewPlayerExcelParser()
	parseRes, err := parser.Parse(fileBytes, filename, &tpl)
	if err != nil {
		response.Fail(c, 1, "文件解析失败: "+err.Error())
		return
	}
	if len(parseRes.Rows) == 0 {
		response.Fail(c, 1, "未解析到有效数据行")
		return
	}

	userID := middleware.GetCurrentUserID(c)
	summary := playerImportSummary{Total: len(parseRes.Rows)}

	// 文件内去重 + 与库内已有注册去重(同游戏 + 玩家ID + 玩家账号 视为重复)
	seen := map[string]bool{}
	for _, row := range parseRes.Rows {
		key := fmt.Sprintf("%s|%s", row.PlayerID, row.PlayerUsername)
		if seen[key] {
			summary.Skipped++
			continue
		}
		seen[key] = true

		var exist int64
		r.DB.Model(&model.Lead{}).
			Where("game_id = ? AND player_id = ? AND player_username = ?", gameID, row.PlayerID, row.PlayerUsername).
			Count(&exist)
		if exist > 0 {
			summary.Skipped++
			continue
		}

		lead := model.Lead{
			GameID:         gameID,
			CreatorID:      userID,
			Channel:        row.Channel,
			PlayerUsername: row.PlayerUsername,
			PlayerGameName: row.PlayerGameName,
			PlayerID:       row.PlayerID,
			Region:         row.Region,
			PlayerCountry:  row.PlayerCountry,
			PlayerAge:      row.PlayerAge,
			IsTarget:       row.IsTarget,
			Community:      row.Community,
			Remark:         row.Remark,
			Status:         model.LeadStatusPending,
		}
		if err := r.DB.Create(&lead).Error; err != nil {
			summary.Failed++
			continue
		}
		summary.Inserted++
	}

	// 审计
	service.NewAuditRecorder(r.DB).RecordAction(c, model.AuditCreate,
		model.AuditTargetLead, nil,
		fmt.Sprintf("玩家上传导入 %d 条", summary.Inserted),
		nil, nil,
		model.JSONB{
			"game_id":  gameID,
			"template": tpl.Name,
			"total":    summary.Total,
			"inserted": summary.Inserted,
			"skipped":  summary.Skipped,
			"failed":   summary.Failed,
		})

	response.OK(c, gin.H{
		"summary":    summary,
		"row_errors": parseRes.Errors,
		"total_rows": summary.Total,
	})
}

// parsePlayerImportRequest 解析上传请求(游戏 + 模板 + 文件)
func (r *Router) parsePlayerImportRequest(c *gin.Context) (uint, model.UploadTemplate, []byte, string, bool) {
	gameIDStr := c.PostForm("game_id")
	templateIDStr := c.PostForm("template_id")

	gameID, err := strconv.ParseUint(gameIDStr, 10, 64)
	if err != nil || gameID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "game_id 必填")
		return 0, model.UploadTemplate{}, nil, "", false
	}
	templateID, err := strconv.ParseUint(templateIDStr, 10, 64)
	if err != nil || templateID == 0 {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "template_id 必填")
		return 0, model.UploadTemplate{}, nil, "", false
	}

	var game model.Game
	if err := r.DB.First(&game, uint(gameID)).Error; err != nil {
		response.Fail(c, 1, "游戏不存在")
		return 0, model.UploadTemplate{}, nil, "", false
	}

	var tpl model.UploadTemplate
	if err := r.DB.First(&tpl, uint(templateID)).Error; err != nil {
		response.Fail(c, 1, "模板不存在")
		return 0, model.UploadTemplate{}, nil, "", false
	}
	if tpl.GameID != uint(gameID) {
		response.Fail(c, 1, "模板不属于该游戏")
		return 0, model.UploadTemplate{}, nil, "", false
	}
	if tpl.EntityType != UploadTemplateEntityPlayer {
		response.Fail(c, 1, "该模板不是玩家上传模板")
		return 0, model.UploadTemplate{}, nil, "", false
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "未上传文件: "+err.Error())
		return 0, model.UploadTemplate{}, nil, "", false
	}
	src, err := fileHeader.Open()
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "打开文件失败")
		return 0, model.UploadTemplate{}, nil, "", false
	}
	defer src.Close()
	fileBytes, err := io.ReadAll(src)
	if err != nil {
		response.FailWithStatus(c, http.StatusBadRequest, 400, "读取文件失败")
		return 0, model.UploadTemplate{}, nil, "", false
	}

	return uint(gameID), tpl, fileBytes, fileHeader.Filename, true
}
