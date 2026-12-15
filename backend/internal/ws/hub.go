package ws

import (
	"encoding/json"
	"log"
	"sync"
	"time"
)

// MessageType 消息类型
type MessageType string

const (
	MessageTypeBroadcast MessageType = "broadcast" // 广播
	MessageTypeRemove    MessageType = "remove"    // 移除
	MessageTypeUpdate    MessageType = "update"    // 更新
	MessageTypeDirect    MessageType = "direct"    // 点对点
	MessageTypeAlert     MessageType = "alert"     // 告警(P8)
)

// Message WebSocket 消息
type Message struct {
	Type    MessageType `json:"type"`    // 消息类型
	Channel string      `json:"channel"` // 频道
	Event   string      `json:"event"`   // 事件名
	Data    interface{} `json:"data"`    // 数据
	Time    time.Time   `json:"time"`    // 时间戳
}

// Hub WebSocket Hub
//
// ⚠️ 2026-12-15 重构:原来 Register / Unregister 是 channel,由 Run() 消费,
// 而 Run() 的广播分支里给慢客户端发消息失败时又往 h.Unregister 送 ——
// **自己给自己发自己独占读的 channel,直接把 Run 卡死**(整个 Hub 死锁:
// 再也没有客户端能注册 / 广播)。而且 readPump 的 defer 也往同一个 channel 送,
// channel 满了就把那个 goroutine 永久挂住。
//
// 现在:
//   - 注册 / 注销直接加锁做(不再绕 channel),任何路径都不会互相卡死
//   - 广播队列的入队带超时,Hub 再慢也不会把调用方(比如 webhook 的 HTTP 响应)拖住
type Hub struct {
	Clients   map[string]*Client // 所有客户端
	Broadcast chan *BroadcastMsg // 广播消息队列
	mu        sync.RWMutex
}

// BroadcastMsg 广播消息结构
type BroadcastMsg struct {
	Channel    string
	Message    []byte
	TargetRole string             // 可选：仅发给该角色（空 = 全部）
	ShouldSkip func(*Client) bool // 可选：每客户端判断是否跳过（true = 跳过）
}

// broadcastEnqueueTimeout 入队最长等待(超时丢消息,绝不把调用方拖住)
const broadcastEnqueueTimeout = 100 * time.Millisecond

// NewHub 创建 Hub
func NewHub() *Hub {
	return &Hub{
		Clients:   make(map[string]*Client),
		Broadcast: make(chan *BroadcastMsg, 256),
	}
}

// Run 运行 Hub（需在 goroutine 中）
func (h *Hub) Run() {
	for {
		select {
		case msg := <-h.Broadcast:
			var slow []*Client
			h.mu.RLock()
			for _, client := range h.Clients {
				if !client.Channels[msg.Channel] {
					continue
				}
				if msg.TargetRole != "" && client.Role != msg.TargetRole {
					continue
				}
				if msg.ShouldSkip != nil && msg.ShouldSkip(client) {
					continue
				}
				select {
				case client.Send <- msg.Message:
				default:
					// 慢客户端:收下,等出了锁再注销
					slow = append(slow, client)
				}
			}
			h.mu.RUnlock()

			// ⚠️ 必须出了锁再注销:RWMutex 不可重入,拿着 RLock 去要 Lock 会死锁
			for _, client := range slow {
				h.UnregisterClient(client)
			}
		}
	}
}

// enqueue 广播消息入队(带超时,队列满就丢,不让调用方等着)
func (h *Hub) enqueue(msg *BroadcastMsg) {
	timer := time.NewTimer(broadcastEnqueueTimeout)
	defer timer.Stop()
	select {
	case h.Broadcast <- msg:
	case <-timer.C:
		log.Printf("[WS] 广播队列满,丢弃消息: channel=%s", msg.Channel)
	}
}

// BroadcastToFilteredChannel 广播到指定频道 + 自定义过滤(每客户端判定)
// 典型用法:pool:broadcast 时跳过关闭接单开关的 follow 端用户
func (h *Hub) BroadcastToFilteredChannel(channel string, msgType MessageType, event string, data interface{}, shouldSkip func(*Client) bool) {
	msg := Message{
		Type:    msgType,
		Channel: channel,
		Event:   event,
		Data:    data,
		Time:    time.Now(),
	}
	bytes, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[WS] marshal error: %v", err)
		return
	}
	h.enqueue(&BroadcastMsg{
		Channel:    channel,
		Message:    bytes,
		ShouldSkip: shouldSkip,
	})
}

// UpdateClientAcceptOrders 同步更新该用户所有在线客户端的接单状态(让 follow 端开关立即生效)
func (h *Hub) UpdateClientAcceptOrders(userID uint, acceptOrders bool) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, c := range h.Clients {
		if c.UserID == userID {
			c.AcceptOrders = acceptOrders
			n++
		}
	}
	return n
}

// BroadcastToChannel 广播到指定频道
func (h *Hub) BroadcastToChannel(channel string, msgType MessageType, event string, data interface{}) {
	msg := Message{
		Type:    msgType,
		Channel: channel,
		Event:   event,
		Data:    data,
		Time:    time.Now(),
	}
	bytes, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[WS] marshal error: %v", err)
		return
	}
	h.enqueue(&BroadcastMsg{
		Channel: channel,
		Message: bytes,
	})
}

// BroadcastToRole 广播到指定频道 + 指定角色
func (h *Hub) BroadcastToRole(channel, role string, msgType MessageType, event string, data interface{}) {
	msg := Message{
		Type:    msgType,
		Channel: channel,
		Event:   event,
		Data:    data,
		Time:    time.Now(),
	}
	bytes, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[WS] marshal error: %v", err)
		return
	}
	h.enqueue(&BroadcastMsg{
		Channel:    channel,
		Message:    bytes,
		TargetRole: role,
	})
}

// BroadcastToFollowRoles 广播到 follow 端所有角色(b_manager / b_lead / b_staff)
// 不影响 admin(a_manager/a_lead/a_staff 不收,admin 走 web 端全局订单列表)
// 3 次入队(Hub 单消费者串行处理);若要严格保证时序可改为聚合一次 Send
func (h *Hub) BroadcastToFollowRoles(channel string, msgType MessageType, event string, data interface{}) {
	for _, role := range []string{"b_manager", "b_lead", "b_staff"} {
		h.BroadcastToRole(channel, role, msgType, event, data)
	}
}

// RegisterClient 注册客户端
//
// 直接加锁,不走 channel —— 免得 Hub 卡住时把 HTTP 处理器一起卡住。
func (h *Hub) RegisterClient(client *Client) {
	h.mu.Lock()
	h.Clients[client.ID] = client
	h.mu.Unlock()
	log.Printf("[WS] client registered: id=%s user=%d role=%s", client.ID, client.UserID, client.Role)
}

// UnregisterClient 注销客户端
//
// 幂等:重复注销只生效一次(关发送队列的动作在 Client.Close 里做)。
func (h *Hub) UnregisterClient(client *Client) {
	h.mu.Lock()
	_, existed := h.Clients[client.ID]
	if existed {
		delete(h.Clients, client.ID)
	}
	h.mu.Unlock()
	if existed {
		client.Close()
		log.Printf("[WS] client unregistered: id=%s user=%d", client.ID, client.UserID)
	}
}

// Stats 统计
func (h *Hub) Stats() map[string]interface{} {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return map[string]interface{}{
		"total_clients": len(h.Clients),
	}
}

// ClientCount 客户端数量
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.Clients)
}
