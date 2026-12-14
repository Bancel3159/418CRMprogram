package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// serveUploadFile 下载上传文件(截图 / 模板示例文件)
//
// ⚠️ 之前是 `r.Static("/uploads", "./uploads")` —— 注册在鉴权组**之前**,
// 任何人都能按 URL 下载玩家注册截图;而且 uploads/ 下没有 index.html,
// gin 的静态服务会**列出整个目录**(文件名 + 日期目录结构全暴露)。
//
// 现在:
//   - 路由挂在鉴权组下,必须带 JWT
//   - 目录请求一律 404(不列目录)
//   - 路径穿越(../../)由 storage.Uploader.Open 拒绝
//
// 前端拿文件的方式:web 端用 axios/fetch 带 Authorization 头取 blob 再转 objectURL
// (见 web/src/views/leads/Detail.vue)。
func (r *Router) serveUploadFile(c *gin.Context) {
	if r.Uploader == nil {
		c.Status(http.StatusNotFound)
		return
	}

	rel := strings.TrimPrefix(c.Param("filepath"), "/")
	if rel == "" {
		// /uploads/ 或 /uploads → 不列目录
		c.Status(http.StatusNotFound)
		return
	}

	f, st, err := r.Uploader.Open(rel)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer f.Close()

	// 支持 Range(大图/视频预览),顺便让浏览器能断点续传
	http.ServeContent(c.Writer, c.Request, st.Name(), st.ModTime(), f)
}
