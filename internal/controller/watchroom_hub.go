package controller

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gorilla/websocket"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// ── WebSocket Hub for "一起看" rooms ──────────────────────────

// watchRoomClient represents a single WebSocket connection in a room.
type watchRoomClient struct {
	conn      *websocket.Conn
	roomID    int
	userID    int
	userName  string
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

// signalClose only closes done; the send channel is never closed so a
// concurrent broadcast cannot panic on a closed channel.
func (c *watchRoomClient) signalClose() {
	c.closeOnce.Do(func() { close(c.done) })
}

// watchRoomHub manages all WebSocket connections grouped by room.
type watchRoomHub struct {
	mu      sync.RWMutex
	rooms   map[int]map[*watchRoomClient]bool // roomID -> set of clients
	clients map[*watchRoomClient]bool
	access  map[int]map[int]int64 // roomID -> userID -> expiry unix seconds
}

var (
	watchHub     *watchRoomHub
	watchHubOnce sync.Once
)

// GetWatchRoomHub returns the singleton hub instance.
func GetWatchRoomHub() *watchRoomHub {
	watchHubOnce.Do(func() {
		watchHub = &watchRoomHub{
			rooms:   make(map[int]map[*watchRoomClient]bool),
			clients: make(map[*watchRoomClient]bool),
			access:  make(map[int]map[int]int64),
		}
	})
	return watchHub
}

// GrantAccess marks a user as having passed JoinRoom for a room. The grant is
// used to authorise WebSocket handshakes without exposing the room password.
func (h *watchRoomHub) GrantAccess(roomID, userID int, ttl time.Duration) {
	if roomID <= 0 || userID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.access == nil {
		h.access = make(map[int]map[int]int64)
	}
	if h.access[roomID] == nil {
		h.access[roomID] = make(map[int]int64)
	}
	h.access[roomID][userID] = time.Now().Add(ttl).Unix()
}

// HasAccess reports whether a user has an unexpired JoinRoom grant.
func (h *watchRoomHub) HasAccess(roomID, userID int) bool {
	if roomID <= 0 || userID <= 0 {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	users := h.access[roomID]
	if users == nil {
		return false
	}
	return users[userID] > time.Now().Unix()
}

// deliver sends a marshalled message to a snapshot of clients without holding
// h.mu. Never call it while the hub lock is held: RWMutex is not reentrant and
// the old implementation deadlocked register/unregister by nesting RLock in Lock.
func deliver(clients []*watchRoomClient, msg interface{}) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	for _, client := range clients {
		select {
		case <-client.done:
			continue
		case client.send <- data:
		default:
			// client buffer full, skip
		}
	}
}

func roomClientsLocked(h *watchRoomHub, roomID int) []*watchRoomClient {
	clients := make([]*watchRoomClient, 0)
	for client := range h.rooms[roomID] {
		clients = append(clients, client)
	}
	return clients
}

// register adds a client to the hub and the room.
func (h *watchRoomHub) register(client *watchRoomClient) {
	h.mu.Lock()
	h.clients[client] = true
	if h.rooms[client.roomID] == nil {
		h.rooms[client.roomID] = make(map[*watchRoomClient]bool)
	}
	h.rooms[client.roomID][client] = true
	others := make([]*watchRoomClient, 0, len(h.rooms[client.roomID]))
	for other := range h.rooms[client.roomID] {
		if other != client {
			others = append(others, other)
		}
	}
	count := len(h.rooms[client.roomID])
	h.mu.Unlock()

	deliver(others, g.Map{
		"type":      "user_join",
		"user_id":   client.userID,
		"user_name": client.userName,
		"timestamp": time.Now().Unix(),
	})
	h.updateOnlineCount(client.roomID, count)
}

// unregister removes a client from the hub and the room.
func (h *watchRoomHub) unregister(client *watchRoomClient) {
	h.mu.Lock()
	delete(h.clients, client)
	room := h.rooms[client.roomID]
	delete(room, client)
	count := len(room)
	if count == 0 {
		delete(h.rooms, client.roomID)
	}
	remaining := roomClientsLocked(h, client.roomID)
	h.mu.Unlock()
	client.signalClose()

	deliver(remaining, g.Map{
		"type":      "user_leave",
		"user_id":   client.userID,
		"user_name": client.userName,
		"timestamp": time.Now().Unix(),
	})
	h.updateOnlineCount(client.roomID, count)
}

// broadcastToRoom sends a message to all clients in a room.
func (h *watchRoomHub) broadcastToRoom(roomID int, msg interface{}) {
	h.mu.RLock()
	clients := roomClientsLocked(h, roomID)
	h.mu.RUnlock()
	deliver(clients, msg)
}

// broadcastExcept sends a message to all clients in the client's room except the sender.
func (h *watchRoomHub) broadcastExcept(sender *watchRoomClient, msg interface{}) {
	h.mu.RLock()
	clients := make([]*watchRoomClient, 0)
	for client := range h.rooms[sender.roomID] {
		if client != sender {
			clients = append(clients, client)
		}
	}
	h.mu.RUnlock()
	deliver(clients, msg)
}

// updateOnlineCount sends the current online user count to all clients in a room.
func (h *watchRoomHub) updateOnlineCount(roomID int, count ...int) {
	h.mu.RLock()
	current := 0
	if len(count) > 0 {
		current = count[0]
	} else if room, ok := h.rooms[roomID]; ok {
		current = len(room)
	}
	clients := roomClientsLocked(h, roomID)
	h.mu.RUnlock()

	// Also update the database current_users count.
	go updateRoomOnlineCount(roomID, current)
	deliver(clients, g.Map{
		"type":         "online_count",
		"online_count": current,
	})
}

// GetRoomOnlineCount returns the current online count for a room.
func (h *watchRoomHub) GetRoomOnlineCount(roomID int) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if room, ok := h.rooms[roomID]; ok {
		return len(room)
	}
	return 0
}

// readPump pumps messages from the WebSocket connection to the hub.
func (c *watchRoomClient) readPump() {
	defer func() {
		GetWatchRoomHub().unregister(c)
		c.conn.Close()
	}()
	c.conn.SetReadLimit(4096)
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		// Parse the incoming message
		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}
		msgType, _ := msg["type"].(string)
		switch msgType {
		case "sync":
			// Video sync message (play/pause/seek) - broadcast to others
			GetWatchRoomHub().broadcastExcept(c, g.Map{
				"type":      "sync",
				"action":    msg["action"],
				"time":      msg["time"],
				"user_name": c.userName,
				"timestamp": time.Now().Unix(),
			})
		case "chat":
			// Chat message - broadcast to room
			GetWatchRoomHub().broadcastToRoom(c.roomID, g.Map{
				"type":      "chat",
				"user_id":   c.userID,
				"user_name": c.userName,
				"message":   msg["message"],
				"timestamp": time.Now().Unix(),
			})
		case "ping":
			// Keepalive ping - respond with pong
			data, _ := json.Marshal(g.Map{"type": "pong"})
			select {
			case <-c.done:
				return
			case c.send <- data:
			default:
			}
		}
	}
}

// writePump pumps messages from the hub to the WebSocket connection.
func (c *watchRoomClient) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case <-c.done:
			return
		case message := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

var watchUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			// Native APP WebSocket clients do not send an Origin header.
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		host := strings.ToLower(strings.TrimSpace(r.Host))
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		originHost := strings.ToLower(u.Hostname())
		if originHost != "" && originHost == host {
			return true
		}
		origins := os.Getenv("MACCMS_WS_ORIGINS")
		if configured := config.GetInstance().WSOriginAllowlist(); configured != "" {
			origins += "," + configured
		}
		for _, allowed := range strings.Split(origins, ",") {
			if strings.TrimSpace(allowed) != "" && originHost == strings.ToLower(strings.TrimSpace(allowed)) {
				return true
			}
		}
		return false
	},
}

// HandleWatchRoomWS handles the WebSocket connection for a watch room.
func HandleWatchRoomWS(r *ghttp.Request) {
	roomID := r.Get("room_id").Int()
	userName := r.Get("user_name").String()

	if roomID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间ID不能为空"})
		return
	}

	// WebSocket handshakes carry the APP token in the query string because
	// browsers cannot set custom headers on a WebSocket upgrade.
	userID := validateAppToken(strings.TrimSpace(r.Get("token").String()))
	if userID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未登录"})
		return
	}

	// Reject connections to rooms that no longer exist or were closed.
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	record, err := db.Model("idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}
	if record["status"].Int() == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已关闭"})
		return
	}

	// Password rooms require either a prior successful JoinRoom grant or the
	// matching password in the handshake. Otherwise /watch/list + /watch/ws
	// would bypass the password check in JoinRoom.
	hub := GetWatchRoomHub()
	if !watchRoomPasswordMatches(record["password"].String(), strings.TrimSpace(r.Get("password").String())) &&
		!hub.HasAccess(roomID, userID) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间密码错误或未加入房间"})
		return
	}
	maxUsers := record["max_users"].Int()
	if maxUsers > 0 && hub.GetRoomOnlineCount(roomID) >= maxUsers {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已满"})
		return
	}

	// Upgrade to WebSocket using gorilla/websocket
	ws, err := watchUpgrader.Upgrade(r.Response.Writer, r.Request, nil)
	if err != nil {
		g.Log().Errorf(r.GetCtx(), "[WatchRoom] websocket upgrade failed: %v", err)
		return
	}
	defer ws.Close()

	client := &watchRoomClient{
		conn:     ws,
		roomID:   roomID,
		userID:   userID,
		userName: userName,
		send:     make(chan []byte, 256),
		done:     make(chan struct{}),
	}

	GetWatchRoomHub().register(client)

	// Send welcome message with room info
	welcome, _ := json.Marshal(g.Map{
		"type":      "welcome",
		"room_id":   roomID,
		"user_name": userName,
		"timestamp": time.Now().Unix(),
	})
	ws.WriteMessage(websocket.TextMessage, welcome)

	// Start read and write pumps
	go client.writePump()
	client.readPump()
}

// updateRoomOnlineCount updates the current_users field in the database.
// 最后一个连接断开时自动解散房间，避免空房间一直留在列表里。
func updateRoomOnlineCount(roomID int, count int) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return
	}
	updates := g.Map{
		"current_users": count,
		"update_time":   time.Now().Unix(),
	}
	// 写回期间可能有人重新进入；以 Hub 实时人数为准，避免误关。
	if count <= 0 && GetWatchRoomHub().GetRoomOnlineCount(roomID) == 0 {
		updates["status"] = 0
	}
	db.Model("idsapp_watch_room").Where("id", roomID).Update(updates)
}
