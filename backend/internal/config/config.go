package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Log      LogConfig
	MinIO    MinIOConfig
	Turnstile TurnstileConfig
	CORS     CORSConfig
	Login    LoginConfig
}

type ServerConfig struct {
	Port    string
	BaseURL string // 外部访问 URL(上传文件的完整地址 / webhook URL 用);留空 = 没配,上传地址返回相对路径
	Mode string // debug / release
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		d.Host, d.Port, d.User, d.Password, d.DBName, d.SSLMode)
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
}

func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%s", r.Host, r.Port)
}

type JWTConfig struct {
	Secret          string
	AccessTokenTTL  int // seconds
	RefreshTokenTTL int // seconds
}

type LogConfig struct {
	Level string
}

type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

type TurnstileConfig struct {
	SecretKey string
	VerifyURL string
}

// CORSConfig 跨域白名单
//
// ⚠️ 之前 CORS 中间件把请求里的 Origin 原样回显 + Allow-Credentials: true,
//    等于对任意网站开放带凭证的跨域访问。现在只放行白名单里的 Origin。
//
// 默认白名单 = 本地三个前端的 dev server + Tauri 打包后的 WebView origin。
// 生产环境用 CRM_CORS_ORIGINS 覆盖(逗号分隔)。
type CORSConfig struct {
	Origins []string
}

// LoginConfig 登录限流
//
// 用户名维度失败 N 次就锁 M 分钟;IP 维度另有一个更宽松的上限(防止撞库)。
// 0 = 关闭该维度。
type LoginConfig struct {
	FailLimit    int           // 用户名维度:窗口内允许的失败次数
	IPFailLimit  int           // IP 维度:窗口内允许的失败次数
	WindowSecond int           // 计数窗口(秒)
	LockMinute   int           // 触发上限后锁定时长(分钟)
}

// Load 加载配置：先读 .env，再读环境变量
func Load() (*Config, error) {
	// 尝试加载 .env（如果存在）
	_ = godotenv.Load()

	// 注意：下面的 key 本身已经带 CRM_ 前缀，**不能**再 SetEnvPrefix("CRM")，
	// 否则 viper 查的是 CRM_CRM_xxx，.env / 环境变量里的 CRM_* 全部读不到
	// （曾因此让 JWT 密钥长期停在下面的硬编码默认值上）。
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	setDefaults()

	cfg := &Config{
		Server: ServerConfig{
			Port:    getEnv("CRM_SERVER_PORT", "8080"),
			Mode:    getEnv("CRM_SERVER_MODE", "debug"),
			BaseURL: getEnv("CRM_SERVER_BASE_URL", ""),
		},
		Database: DatabaseConfig{
			Host:     getEnv("CRM_DATABASE_HOST", "localhost"),
			Port:     getEnv("CRM_DATABASE_PORT", "5432"),
			User:     getEnv("CRM_DATABASE_USER", "crm"),
			Password: getEnv("CRM_DATABASE_PASSWORD", "crm_password"),
			DBName:   getEnv("CRM_DATABASE_DBNAME", "crm_db"),
			SSLMode:  getEnv("CRM_DATABASE_SSLMODE", "disable"),
		},
		Redis: RedisConfig{
			Host:     getEnv("CRM_REDIS_HOST", "localhost"),
			Port:     getEnv("CRM_REDIS_PORT", "6379"),
			Password: getEnv("CRM_REDIS_PASSWORD", ""),
			DB:       getIntEnv("CRM_REDIS_DB", 0),
		},
		JWT: JWTConfig{
			Secret:          getEnv("CRM_JWT_SECRET", "change-me-in-production"),
			AccessTokenTTL:  getIntEnv("CRM_JWT_ACCESS_TTL", 86400),    // 24h
			RefreshTokenTTL: getIntEnv("CRM_JWT_REFRESH_TTL", 604800), // 7d
		},
		Log: LogConfig{
			Level: getEnv("CRM_LOG_LEVEL", "info"),
		},
		MinIO: MinIOConfig{
			Endpoint:  getEnv("CRM_MINIO_ENDPOINT", "localhost:9000"),
			AccessKey: getEnv("CRM_MINIO_ACCESS_KEY", "minio"),
			SecretKey: getEnv("CRM_MINIO_SECRET_KEY", "minio_password"),
			Bucket:    getEnv("CRM_MINIO_BUCKET", "crm-files"),
			UseSSL:    getBoolEnv("CRM_MINIO_USESSL", false),
		},
		Turnstile: TurnstileConfig{
			SecretKey: getEnv("CRM_TURNSTILE_SECRET", ""),
			VerifyURL: getEnv("CRM_TURNSTILE_VERIFY_URL", "https://challenges.cloudflare.com/turnstile/v0/siteverify"),
		},
		CORS: CORSConfig{
			Origins: getListEnv("CRM_CORS_ORIGINS", defaultCORSOrigins),
		},
		Login: LoginConfig{
			FailLimit:    getIntEnv("CRM_LOGIN_FAIL_LIMIT", 5),
			IPFailLimit:  getIntEnv("CRM_LOGIN_IP_FAIL_LIMIT", 30),
			WindowSecond: getIntEnv("CRM_LOGIN_FAIL_WINDOW", 900),
			LockMinute:   getIntEnv("CRM_LOGIN_LOCK_MINUTES", 15),
		},
	}

	return cfg, nil
}

// defaultCORSOrigins 默认跨域白名单
//
// - 三个前端的 dev server(web 5273 / lead 5274 / follow 5275)
// - Tauri 打包后的 WebView origin(Windows 是 http://tauri.localhost)
var defaultCORSOrigins = []string{
	"http://localhost:5273",
	"http://127.0.0.1:5273",
	"http://localhost:5274",
	"http://127.0.0.1:5274",
	"http://localhost:5275",
	"http://127.0.0.1:5275",
	"http://tauri.localhost",
	"https://tauri.localhost",
	"tauri://localhost",
}

// getListEnv 读逗号分隔的列表配置
func getListEnv(key string, def []string) []string {
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		return def
	}
	out := []string{}
	for _, item := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

// 公开过的示例密钥（源码默认值 / .env.example）：用它们等于没有密钥，任何人都能自签 token
var insecureJWTSecrets = map[string]bool{
	"change-me-in-production":        true,
	"change-me-in-production-please": true,
}

// ValidateServer 服务进程启动前的安全校验：JWT 密钥必须是真的。
// seed / migrate 这类离线工具不需要密钥，不调用它。
func (c *Config) ValidateServer() error {
	if c.JWT.Secret == "" || insecureJWTSecrets[c.JWT.Secret] {
		return errors.New("CRM_JWT_SECRET 未配置或仍是示例值，请在 backend/.env 里换成随机密钥（至少 32 位）")
	}
	if len(c.JWT.Secret) < 32 {
		return errors.New("CRM_JWT_SECRET 太短，至少 32 位")
	}
	return nil
}

func getEnv(key, def string) string {
	if v := viper.GetString(key); v != "" {
		return v
	}
	return def
}

func getIntEnv(key string, def int) int {
	if viper.IsSet(key) {
		return viper.GetInt(key)
	}
	return def
}

func getBoolEnv(key string, def bool) bool {
	if viper.IsSet(key) {
		return viper.GetBool(key)
	}
	return def
}

func setDefaults() {
	viper.SetDefault("CRM_SERVER_PORT", "8080")
	viper.SetDefault("CRM_SERVER_MODE", "debug")
	viper.SetDefault("CRM_DATABASE_HOST", "localhost")
	viper.SetDefault("CRM_DATABASE_PORT", "5432")
	viper.SetDefault("CRM_REDIS_HOST", "localhost")
	viper.SetDefault("CRM_REDIS_PORT", "6379")
	viper.SetDefault("CRM_LOG_LEVEL", "info")
	viper.SetDefault("CRM_JWT_ACCESS_TTL", 86400)
	viper.SetDefault("CRM_JWT_REFRESH_TTL", 604800)
}