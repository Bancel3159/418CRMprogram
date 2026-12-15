package storage

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// FileType 文件类型
type FileType string

const (
	FileTypeImage FileType = "image"
	FileTypeFile  FileType = "file"
)

// UploadResult 上传结果
type UploadResult struct {
	Path     string `json:"path"`      // 相对路径（存数据库）
	Filename string `json:"filename"`  // 文件名
	Size     int64  `json:"size"`      // 字节
	URL      string `json:"url"`       // 访问 URL
}

// 写盘重试参数
//
// 写文件失败绝大多数是**临时性**的:Windows 上文件被占用 / 杀毒软件实时扫描 /
// 网络盘抖一下。不重试的话用户看到的就是「上传失败」,文件其实一个字节都没传上去。
const (
	saveRetryAttempts = 3
	saveRetryDelay    = 150 * time.Millisecond
)

// URLPrefix 拼上传文件的访问前缀
//
// baseURL 为空(CRM_SERVER_BASE_URL 没配)→ 返回相对前缀("/uploads/"):
//
//	同源客户端(web / 两个桌面端)照旧能用,不会多一次跨域预检。
//
// baseURL 有值(如 https://crm.example.com)→ 返回带域名的完整前缀:
//
//	外部消费方(合作方 webhook / 邮件通知 / 别的服务)拿到的就是能直接用的地址。
func URLPrefix(baseURL, path string) string {
	p := "/" + strings.TrimPrefix(strings.TrimSpace(path), "/")
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return p
	}
	return base + p
}

// Uploader 文件上传器（本地存储实现）
type Uploader struct {
	rootDir     string // 项目根目录/uploads
	urlPrefix   string // HTTP URL 前缀
	maxFileSize int64  // 最大文件大小（字节）
}

// NewUploader 创建上传器
// rootDir: 物理存储根目录（如 ./uploads）
// urlPrefix: 静态文件服务 URL 前缀（如 /uploads）
func NewUploader(rootDir, urlPrefix string) *Uploader {
	if !strings.HasSuffix(urlPrefix, "/") {
		urlPrefix += "/"
	}
	return &Uploader{
		rootDir:     rootDir,
		urlPrefix:   urlPrefix,
		maxFileSize: 10 << 20, // 10 MB
	}
}

// Save 保存文件
// fileType: image / file
// subDir: 二级目录（如 screenshots/）
func (u *Uploader) Save(file *multipart.FileHeader, fileType FileType, subDir string) (*UploadResult, error) {
	if file.Size > u.maxFileSize {
		return nil, fmt.Errorf("文件过大，最大 %d MB", u.maxFileSize/(1<<20))
	}

	// 校验扩展名
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if fileType == FileTypeImage {
		allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
		if !allowed[ext] {
			return nil, errors.New("图片格式不支持，仅支持 jpg/png/gif/webp")
		}
	}

	// 生成文件名
	now := time.Now()
	dateDir := now.Format("2006-01-02")
	uuidStr := uuid.New().String()
	newName := fmt.Sprintf("%s_%d%s", uuidStr, now.UnixNano(), ext)

	// 目标目录
	relDir := filepath.Join(string(fileType), subDir, dateDir)
	absDir := filepath.Join(u.rootDir, relDir)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		return nil, fmt.Errorf("创建目录失败: %w", err)
	}

	relPath := filepath.Join(relDir, newName)
	absPath := filepath.Join(u.rootDir, relPath)

	// 写盘(失败会重试 —— 见 writeWithRetry)
	if err := writeWithRetry(file, absPath); err != nil {
		return nil, err
	}

	return &UploadResult{
		Path:     filepath.ToSlash(relPath),
		Filename: file.Filename,
		Size:     file.Size,
		URL:      u.urlPrefix + filepath.ToSlash(relPath),
	}, nil
}

// writeWithRetry 把上传的文件写到 absPath,失败重试
//
// 每次重试都**重新打开源文件** —— 上一次可能已经把 multipart 的流读空了,
// 不重开的话第二次写出来的是 0 字节。
func writeWithRetry(fh *multipart.FileHeader, absPath string) error {
	var lastErr error
	for attempt := 1; attempt <= saveRetryAttempts; attempt++ {
		if attempt > 1 {
			time.Sleep(saveRetryDelay * time.Duration(attempt-1))
		}
		lastErr = copyToFile(fh, absPath)
		if lastErr == nil {
			return nil
		}
		// 删掉写了一半的残留,免得下次重试撞上「文件已存在」
		_ = os.Remove(absPath)
	}
	return lastErr
}

// copyToFile 单次写盘:打开源文件 → 建目标文件 → 拷贝 → 关目标文件
func copyToFile(fh *multipart.FileHeader, absPath string) error {
	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(absPath)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(dst, src)
	// 关文件的错误也要看 —— 磁盘满 / IO 错误是在 close 时才报出来的
	closeErr := dst.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// Delete 删除文件
func (u *Uploader) Delete(relPath string) error {
	absPath := filepath.Join(u.rootDir, relPath)
	if !strings.HasPrefix(absPath, u.rootDir) {
		return errors.New("非法路径")
	}
	return os.Remove(absPath)
}

// Read 读取文件
func (u *Uploader) Read(relPath string) (*os.File, error) {
	absPath := filepath.Join(u.rootDir, relPath)
	if !strings.HasPrefix(absPath, u.rootDir) {
		return nil, errors.New("非法路径")
	}
	return os.Open(absPath)
}

// Open 打开文件(鉴权后的下载接口用)
//
// 比 Read 严:
//   - 路径穿越(../../)一律拒绝
//   - 目录一律拒绝(不提供目录列举 —— 否则任何人都能列出全部上传文件)
//   - 只允许 rootDir 内的文件
func (u *Uploader) Open(relPath string) (*os.File, os.FileInfo, error) {
	rel := filepath.Clean(filepath.FromSlash(relPath))
	if rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, nil, errors.New("非法路径")
	}

	rootAbs, err := filepath.Abs(u.rootDir)
	if err != nil {
		return nil, nil, err
	}
	absPath, err := filepath.Abs(filepath.Join(u.rootDir, rel))
	if err != nil {
		return nil, nil, err
	}
	if absPath != rootAbs && !strings.HasPrefix(absPath, rootAbs+string(os.PathSeparator)) {
		return nil, nil, errors.New("非法路径")
	}

	f, err := os.Open(absPath)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if st.IsDir() {
		f.Close()
		return nil, nil, errors.New("目录不允许浏览")
	}
	return f, st, nil
}