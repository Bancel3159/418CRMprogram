package ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// newTestClient 造一个不接真实连接的客户端(只测 Hub 的注册/广播/注销逻辑)
func newTestClient(hub *Hub, id string, channels map[string]bool, sendBuf int) *Client {
	return &Client{
		ID:       id,
		UserID:   1,
		Username: "tester",
		Role:     "b_staff",
		Channels: channels,
		Send:     make(chan []byte, sendBuf),
		Hub:      hub,
	}
}

// TestHubSlowClientDoesNotDeadlock 回归测试:慢客户端不能把 Hub 卡死
//
// 旧实现里,广播分支给慢客户端发消息失败时是 `h.Unregister <- client`,
// 而这个 channel 只有 Run() 一个消费者 —— Run() 自己给自己发,自己又去读,
// **整个 Hub 死锁**:之后再没有客户端能注册,广播也全部停摆。
//
// 这里模拟:一个 Send 队列已满的慢客户端 + 连发广播 + 之后还要能注册新客户端。
func TestHubSlowClientDoesNotDeadlock(t *testing.T) {
	hub := NewHub()
	go hub.Run()

	slow := newTestClient(hub, "slow-client", map[string]bool{"test": true}, 1)
	// 队列塞满 → 广播时走 default 分支(旧实现在这里死锁)
	slow.Send <- []byte("fill")

	hub.RegisterClient(slow)
	if got := hub.ClientCount(); got != 1 {
		t.Fatalf("注册后客户端数 = %d, 期望 1", got)
	}

	// 连发多条广播:每次都不应该把调用方拖住
	done := make(chan struct{})
	go func() {
		for i := 0; i < 5; i++ {
			hub.BroadcastToChannel("test", MessageTypeAlert, "ping", map[string]int{"i": i})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("广播阻塞超过 3s,Hub 疑似死锁")
	}

	// 慢客户端应被注销
	deadline := time.Now().Add(2 * time.Second)
	for hub.ClientCount() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := hub.ClientCount(); got != 0 {
		t.Fatalf("慢客户端未被注销,客户端数 = %d", got)
	}

	// 关键断言:Hub 还活着 —— 新客户端仍能注册
	fresh := newTestClient(hub, "fresh-client", map[string]bool{"test": true}, 4)
	registered := make(chan struct{})
	go func() {
		hub.RegisterClient(fresh)
		close(registered)
	}()
	select {
	case <-registered:
	case <-time.After(3 * time.Second):
		t.Fatal("新客户端注册超时,Hub 已死锁")
	}
	if got := hub.ClientCount(); got != 1 {
		t.Fatalf("注册新客户端后客户端数 = %d, 期望 1", got)
	}
}

// TestHubBroadcastReachesSubscribedClient 正常路径:订阅的收到,没订阅的收不到
func TestHubBroadcastReachesSubscribedClient(t *testing.T) {
	hub := NewHub()
	go hub.Run()

	sub := newTestClient(hub, "sub", map[string]bool{"test": true}, 4)
	other := newTestClient(hub, "other", map[string]bool{"another": true}, 4)
	hub.RegisterClient(sub)
	hub.RegisterClient(other)

	hub.BroadcastToChannel("test", MessageTypeAlert, "hello", map[string]string{"k": "v"})

	select {
	case msg := <-sub.Send:
		if !strings.Contains(string(msg), "hello") {
			t.Fatalf("收到的消息内容不对: %s", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("订阅客户端没收到广播")
	}

	select {
	case msg := <-other.Send:
		t.Fatalf("未订阅客户端不该收到消息,却收到: %s", msg)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestHubRegisterUnregisterIdempotent 重复注册/注销不能 panic,计数要准
func TestHubRegisterUnregisterIdempotent(t *testing.T) {
	hub := NewHub()
	go hub.Run()

	c := newTestClient(hub, "dup", map[string]bool{"test": true}, 4)
	hub.RegisterClient(c)
	hub.RegisterClient(c)
	if got := hub.ClientCount(); got != 1 {
		t.Fatalf("重复注册后客户端数 = %d, 期望 1", got)
	}

	hub.UnregisterClient(c)
	hub.UnregisterClient(c) // 幂等:不能 panic(close 已关闭的 channel 会 panic)
	if got := hub.ClientCount(); got != 0 {
		t.Fatalf("注销后客户端数 = %d, 期望 0", got)
	}

	// 注销之后再 SendJSON 不能 panic(队列已关)
	if err := c.SendJSON(map[string]string{"a": "b"}); err != nil {
		t.Fatalf("注销后 SendJSON 返回错误: %v", err)
	}
}

// TestHubEnqueueDoesNotBlockCaller 广播队列塞满时,调用方不能被拖死
func TestHubEnqueueDoesNotBlockCaller(t *testing.T) {
	hub := NewHub()
	// 不启动 Run(),让 Broadcast 队列自然填满
	for i := 0; i < cap(hub.Broadcast); i++ {
		hub.Broadcast <- &BroadcastMsg{Channel: "test"}
	}

	done := make(chan struct{})
	go func() {
		hub.BroadcastToChannel("test", MessageTypeAlert, "drop", nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("队列满时广播调用方被拖住超过 2s")
	}
}

// TestHubClientDisconnectIsCleanedUp 端到端:真实 WS 客户端断开后,Hub 要清干净
func TestHubClientDisconnectIsCleanedUp(t *testing.T) {
	hub := NewHub()
	go hub.Run()

	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		client := NewClient("e2e-client", 7, "e2e", "b_staff", nil, map[string]bool{"test": true}, conn, hub, true)
		hub.RegisterClient(client)
		client.Start()
	}))
	defer server.Close()

	dialer := websocket.Dialer{}
	conn, _, err := dialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("拨号失败: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for hub.ClientCount() != 1 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := hub.ClientCount(); got != 1 {
		t.Fatalf("连接建立后客户端数 = %d, 期望 1", got)
	}

	// 客户端断开 → readPump 的 defer 应该把 client 从 Hub 里摘掉
	conn.Close()

	deadline = time.Now().Add(3 * time.Second)
	for hub.ClientCount() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := hub.ClientCount(); got != 0 {
		t.Fatalf("客户端断开后 Hub 未清理,客户端数 = %d", got)
	}
}
