package service

import (
	"fmt"
	"strconv"
	"strings"

	"crm-backend/internal/model"
)

// ParsedPlayerRow 解析后的一行玩家(注册)数据
type ParsedPlayerRow struct {
	PlayerID       string
	PlayerUsername string
	PlayerGameName string
	Region         string
	PlayerCountry  string
	PlayerAge      int
	IsTarget       model.IsTarget
	Channel        string
	Community      string
	Remark         string
	RowNumber      int
}

// PlayerParseResult 玩家文件解析结果
type PlayerParseResult struct {
	Rows   []ParsedPlayerRow
	Errors []ParseError
}

// PlayerExcelParser 玩家上传文件解析器
//
// 与订单解析器分开:字段集不同(玩家是 leads 的字段,不是 orders 的)。
type PlayerExcelParser struct{}

// NewPlayerExcelParser 创建解析器
func NewPlayerExcelParser() *PlayerExcelParser {
	return &PlayerExcelParser{}
}

// Parse 解析玩家上传文件
func (p *PlayerExcelParser) Parse(fileBytes []byte, filename string, tpl *model.UploadTemplate) (*PlayerParseResult, error) {
	var rows [][]string
	var errRead error
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		rows, errRead = readCSV(fileBytes)
	} else {
		rows, errRead = readExcel(fileBytes)
	}
	if errRead != nil {
		return nil, fmt.Errorf("文件读取失败: %w", errRead)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("文件至少需要表头+1行数据")
	}

	colIdx, err := p.buildColumnIndex(rows[0], tpl)
	if err != nil {
		return nil, err
	}

	result := &PlayerParseResult{
		Rows:   make([]ParsedPlayerRow, 0, len(rows)-1),
		Errors: make([]ParseError, 0),
	}

	for rowIdx := 1; rowIdx < len(rows); rowIdx++ {
		row := rows[rowIdx]
		if p.isEmptyRow(row) {
			continue
		}
		parsed, perr := p.parseRow(row, colIdx, rowIdx+1)
		if perr != nil {
			result.Errors = append(result.Errors, *perr)
			continue
		}
		result.Rows = append(result.Rows, *parsed)
	}
	return result, nil
}

// buildColumnIndex 建立 "系统字段 → 列索引" 表
func (p *PlayerExcelParser) buildColumnIndex(header []string, tpl *model.UploadTemplate) (map[string]int, error) {
	headerMap := map[string]int{}
	for i, h := range header {
		headerMap[strings.TrimSpace(h)] = i
	}

	colIdx := map[string]int{}
	for systemField, columnName := range tpl.ColumnMappings {
		cn, ok := columnName.(string)
		if !ok || cn == "" {
			continue
		}
		idx, found := headerMap[cn]
		if !found {
			return nil, fmt.Errorf("模板映射的列 [%s] 在文件表头中未找到", cn)
		}
		colIdx[systemField] = idx
	}

	for _, required := range []string{"player_id", "player_username", "channel"} {
		if _, ok := colIdx[required]; !ok {
			return nil, fmt.Errorf("缺少必填字段映射: %s", required)
		}
	}
	return colIdx, nil
}

// parseRow 解析单行
func (p *PlayerExcelParser) parseRow(row []string, colIdx map[string]int, rowNum int) (*ParsedPlayerRow, *ParseError) {
	get := func(field string) string {
		idx, ok := colIdx[field]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	playerID := get("player_id")
	if playerID == "" {
		return nil, &ParseError{RowNumber: rowNum, Field: "player_id", Message: "玩家 ID 为空"}
	}
	username := get("player_username")
	if username == "" {
		return nil, &ParseError{RowNumber: rowNum, Field: "player_username", Message: "玩家账号为空"}
	}
	channel := get("channel")
	if channel == "" {
		return nil, &ParseError{RowNumber: rowNum, Field: "channel", Message: "渠道为空"}
	}

	age := 0
	if ageStr := get("player_age"); ageStr != "" {
		v, err := strconv.Atoi(ageStr)
		if err != nil {
			return nil, &ParseError{RowNumber: rowNum, Field: "player_age", Message: "年龄格式错误: " + ageStr}
		}
		if v < 0 || v > 150 {
			return nil, &ParseError{RowNumber: rowNum, Field: "player_age", Message: "年龄超出范围(0-150): " + ageStr}
		}
		age = v
	}

	isTarget := model.IsTargetFalse
	switch strings.TrimSpace(get("is_target")) {
	case "目标", "target", "yes", "true", "1", "是":
		isTarget = model.IsTargetTrue
	}

	return &ParsedPlayerRow{
		PlayerID:       playerID,
		PlayerUsername: username,
		PlayerGameName: get("player_game_name"),
		Region:         get("region"),
		PlayerCountry:  get("player_country"),
		PlayerAge:      age,
		IsTarget:       isTarget,
		Channel:        channel,
		Community:      get("community"),
		Remark:         get("remark"),
		RowNumber:      rowNum,
	}, nil
}

func (p *PlayerExcelParser) isEmptyRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
