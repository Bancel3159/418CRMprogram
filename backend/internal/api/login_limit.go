package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"crm-backend/internal/config"
)

// ============ 登录失败限流(2026-12-14)============
//
// 之前登录接口没有任何限流,用户名可以随便撞(撞库 / 暴力破解)。
// Redis 本来就在跑(缓存 / WS 心跳),这里拿来记失败次数:
//
//	用户名维度:窗口内失败 N 次 → 锁 M 分钟(默认 5 次 / 15 分钟)
//	IP 维度:窗口内失败 N 次 → 锁 M 分钟(默认 30 次,防止换用户名撞库)
//
// 两条规则任一触发就拒:
//   - 用户名维度失败够次数 → 该账号被锁(防止针对某个账号爆破)
//   - IP 维度失败够次数 → 该 IP 被锁(防止换账号扫库)
//
// ⚠️ Redis 不可用时**放行**(fail-open):
//    缓存挂了就把所有人挡在门外,比不限流更糟。
//
// ⚠️ 计数按"失败次数"记,不是"尝试次数":密码正确就清零,
//    所以同一个人偶尔输错密码不会把自己锁死。

const (
	loginFailKeyPrefix = "crm:login:fail:user:"
	loginLockKeyPrefix = "crm:login:lock:user:"
	loginIPFailPrefix  = "crm:login:fail:ip:"
	loginIPLockPrefix  = "crm:login:lock:ip:"
)

// loginLimiter 登录限流器
type loginLimiter struct {
	rdb       *redis.Client
	userLimit int
	ipLimit   int
	window    time.Duration
	lock      time.Duration
	disabled  bool
}

// newLoginLimiter 按配置创建限流器
func newLoginLimiter(rdb *redis.Client, cfg *config.LoginConfig) *loginLimiter {
	l := &loginLimiter{rdb: rdb}
	if cfg != nil {
		l.userLimit = cfg.FailLimit
		l.ipLimit = cfg.IPFailLimit
		l.window = time.Duration(cfg.WindowSecond) * time.Second
		l.lock = time.Duration(cfg.LockMinute) * time.Minute
	}
	if l.window <= 0 {
		l.window = 15 * time.Minute
	}
	if l.lock <= 0 {
		l.lock = 15 * time.Minute
	}
	l.disabled = rdb == nil || (l.userLimit <= 0 && l.ipLimit <= 0)
	return l
}

// ============ key ============

func (l *loginLimiter) userFailKey(username string) string {
	return loginFailKeyPrefix + strings.ToLower(strings.TrimSpace(username))
}

func (l *loginLimiter) userLockKey(username string) string {
	return loginLockKeyPrefix + strings.ToLower(strings.TrimSpace(username))
}

func (l *loginLimiter) ipFailKey(ip string) string {
	return loginIPFailPrefix + ip
}

func (l *loginLimiter) ipLockKey(ip string) string {
	return loginIPLockPrefix + ip
}

// ============ 判定 ============

// check 是否被锁;被锁时返回还要等多久
func (l *loginLimiter) check(username, ip string) (bool, time.Duration) {
	if l.disabled || l.rdb == nil {
		return false, 0
	}
	ctx := context.Background()

	// 1. 已经在锁(上次触发上限时锁上的)
	if left, ok := l.lockLeft(ctx, l.userLockKey(username)); ok {
		return true, left
	}
	if ip != "" {
		if left, ok := l.lockLeft(ctx, l.ipLockKey(ip)); ok {
			return true, left
		}
	}

	// 2. 计数已经到上限 → 当场锁上(不用等窗口自然过期)
	if l.userLimit > 0 && l.counter(ctx, l.userFailKey(username)) >= l.userLimit {
		l.lockNow(ctx, l.userLockKey(username))
		return true, l.lock
	}
	if l.ipLimit > 0 && ip != "" && l.counter(ctx, l.ipFailKey(ip)) >= l.ipLimit {
		l.lockNow(ctx, l.ipLockKey(ip))
		return true, l.lock
	}
	return false, 0
}

// counter 读失败计数(读不到当 0)
func (l *loginLimiter) counter(ctx context.Context, key string) int {
	n, err := l.rdb.Get(ctx, key).Int()
	if err != nil {
		return 0
	}
	return n
}

// lockLeft 锁还剩多久(锁的 value 是到期时间戳,TTL 同步)
func (l *loginLimiter) lockLeft(ctx context.Context, key string) (time.Duration, bool) {
	until, err := l.rdb.Get(ctx, key).Int64()
	if err != nil {
		return 0, false
	}
	left := time.Until(time.Unix(until, 0))
	if left <= 0 {
		return 0, false
	}
	return left, true
}

// lockNow 锁上(TTL = 锁定时长,value = 到期时间戳)
func (l *loginLimiter) lockNow(ctx context.Context, key string) {
	l.rdb.Set(ctx, key, time.Now().Add(l.lock).Unix(), l.lock)
}

// ============ 计数 ============

// record 记一次失败
func (l *loginLimiter) record(username, ip string) {
	if l.disabled || l.rdb == nil {
		return
	}
	ctx := context.Background()

	if l.userLimit > 0 {
		l.incr(ctx, l.userFailKey(username), l.userLockKey(username), l.userLimit)
	}
	if l.ipLimit > 0 && ip != "" {
		l.incr(ctx, l.ipFailKey(ip), l.ipLockKey(ip), l.ipLimit)
	}
}

// incr 计数 +1;到上限就锁上
func (l *loginLimiter) incr(ctx context.Context, failKey, lockKey string, limit int) {
	n, err := l.rdb.Incr(ctx, failKey).Result()
	if err != nil {
		return
	}
	if n == 1 {
		// 第一次失败:开一个计数窗口
		l.rdb.Expire(ctx, failKey, l.window)
	}
	if limit > 0 && int(n) >= limit {
		l.lockNow(ctx, lockKey)
	}
}

// clear 登录成功:清掉该用户名的计数与锁(该账号又正常了)
//
// IP 维度**不清**:同一台机器上别人还在输错密码,不该因为一个人登录成功就解锁。
func (l *loginLimiter) clear(username string) {
	if l.disabled || l.rdb == nil {
		return
	}
	ctx := context.Background()
	l.rdb.Del(ctx, l.userFailKey(username), l.userLockKey(username))
}

// lockMessage 被锁时的提示文案
func (l *loginLimiter) lockMessage(left time.Duration) string {
	mins := int(left.Minutes())
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("登录失败次数过多,请 %d 分钟后再试", mins)
}
