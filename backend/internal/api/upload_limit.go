package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"crm-backend/pkg/response"
)

// ==================== 上传文件大小上限 ====================
//
// 导入的 Excel / CSV 要整个读进内存解析(还要建二维数组),
// 不限制大小的话一个几百 MB 的文件就能把后端内存打满 ——
// 而上传接口是 admin 之外的任何人拿到 token 都能调的。
//
// 三层防护:
//  1. http.MaxBytesReader 限制整个请求体(multipart 本身有开销,留 1MB 余量)
//  2. multipart 头里的 Size(客户端可以造假,只是提前挡掉正常的大文件)
//  3. 真正读的时候再按上限截断,超出即报错(防止 Size 不可信时读爆内存)

// maxUploadBytes 上传文件大小上限(20 MB)
const maxUploadBytes = 20 << 20 // 20MB

// errUploadTooLarge 上传超限
var errUploadTooLarge = errors.New("上传文件过大")

// readUploadedFile 读取上传文件(带大小上限)
//
// 返回文件内容与原始文件名;超限 / 读失败都返回错误。
func readUploadedFile(c *gin.Context, field string) ([]byte, string, error) {
	// 1. 请求体上限
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+(1<<20))

	fileHeader, err := c.FormFile(field)
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			return nil, "", fmt.Errorf("%w:上限 %d MB", errUploadTooLarge, maxUploadBytes>>20)
		}
		return nil, "", fmt.Errorf("未上传文件: %w", err)
	}

	// 2. 文件头里的 Size
	if fileHeader.Size > maxUploadBytes {
		return nil, "", fmt.Errorf("%w:%.1f MB,上限 %d MB",
			errUploadTooLarge, float64(fileHeader.Size)/(1024*1024), maxUploadBytes>>20)
	}

	src, err := fileHeader.Open()
	if err != nil {
		return nil, "", fmt.Errorf("打开文件失败: %w", err)
	}
	defer src.Close()

	// 3. 兜底:按上限截断读,万一 Size 不可信也不会撑爆内存
	fileBytes, err := io.ReadAll(io.LimitReader(src, maxUploadBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取文件失败: %w", err)
	}
	if len(fileBytes) > maxUploadBytes {
		return nil, "", fmt.Errorf("%w:上限 %d MB", errUploadTooLarge, maxUploadBytes>>20)
	}

	return fileBytes, fileHeader.Filename, nil
}

// respondUploadError 上传读文件的错误响应(超限给 413,其余 400)
func respondUploadError(c *gin.Context, err error) {
	if errors.Is(err, errUploadTooLarge) {
		response.FailWithStatus(c, http.StatusRequestEntityTooLarge, 413, err.Error())
		return
	}
	response.FailWithStatus(c, http.StatusBadRequest, 400, err.Error())
}
