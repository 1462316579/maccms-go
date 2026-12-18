package controller

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// ── TCP Hub for "一起看" rooms ──────────────────────────

// watchRoomClient represents a single TCP connection in a room.
type watchRoomClient struct {
	conn      net.Conn
	roomID    int
	userID    int
	userName  string
	isCreator bool
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

func (c *watchRoomClient) signalClose() {
	c.closeOnce.Do(func() { close(c.done) })
}

type watchRoomState struct {
	Seq      uint64
	LastSync g.Map
}

type watchRoomHub struct {
	mu         sync.RWMutex
	rooms      map[int]map[*watchRoomClient]bool
	clients    map[*watchRoomClient]bool
	access     map[int]map[int]int64
	states     map[int]*watchRoomState
	timerMu    sync.Mutex
	roomTimers map[int]*time.Timer
}

var (
	watchHub     *watchRoomHub
	watchHubOnce sync.Once
)

const watchRoomEmptyDestroyDelay = 10 * time.Second

func GetWatchRoomHub() *watchRoomHub {
	watchHubOnce.Do(func() {
		watchHub = &watchRoomHub{
			rooms:      make(map[int]map[*watchRoomClient]bool),
			clients:    make(map[*watchRoomClient]bool),
			access:     make(map[int]map[int]int64),
			states:     make(map[int]*watchRoomState),
			roomTimers: make(map[int]*time.Timer),
		}
	})
	return watchHub
}

func (h *watchRoomHub) cancelDestroyTimer(roomID int) {
	h.timerMu.Lock()
	defer h.timerMu.Unlock()
	if t, ok := h.roomTimers[roomID]; ok {
		t.Stop()
		delete(h.roomTimers, roomID)
	}
}

func (h *watchRoomHub) scheduleDestroy(roomID int) {
	h.timerMu.Lock()
	defer h.timerMu.Unlock()
	if _, exists := h.roomTimers[roomID]; exists {
		return
	}
	h.roomTimers[roomID] = time.AfterFunc(watchRoomEmptyDestroyDelay, func() {
		h.destroyRoomIfEmpty(roomID)
	})
}

func (h *watchRoomHub) destroyRoomIfEmpty(roomID int) {
	h.timerMu.Lock()
	if t, ok := h.roomTimers[roomID]; ok {
		t.Stop()
		delete(h.roomTimers, roomID)
	}
	h.timerMu.Unlock()

	h.mu.Lock()
	if clients := h.rooms[roomID]; len(clients) > 0 {
		h.mu.Unlock()
		return
	}
	delete(h.rooms, roomID)
	delete(h.states, roomID)
	delete(h.access, roomID)
	h.mu.Unlock()

	db, err := service.GetDB()
	if err != nil || db == nil {
		return
	}
	_, _ = db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").
		Where("id", roomID).
		Delete()
}

func (h *watchRoomHub) nextSeq(roomID int) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.states[roomID]
	if st == nil {
		st = &watchRoomState{}
		h.states[roomID] = st
	}
	st.Seq++
	return st.Seq
}

func (h *watchRoomHub) setLastSync(roomID int, msg g.Map) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.states[roomID]
	if st == nil {
		st = &watchRoomState{}
		h.states[roomID] = st
	}
	st.LastSync = msg
}

func (h *watchRoomHub) getSnapshot(roomID int) g.Map {
	h.mu.RLock()
	defer h.mu.RUnlock()
	st := h.states[roomID]
	if st == nil || len(st.LastSync) == 0 {
		return nil
	}
	snap := g.Map{}
	for k, v := range st.LastSync {
		snap[k] = v
	}
	return snap
}

func (h *watchRoomHub) GrantAccess(roomID, userID int, ttl time.Duration) {
	if roomID <= 0 || userID == 0 {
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

func (h *watchRoomHub) HasAccess(roomID, userID int) bool {
	if roomID <= 0 || userID == 0 {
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


var chatLinkRE = regexp.MustCompile(`(?i)(https?://|www\.|[a-z0-9][a-z0-9\-]{1,62}\.(com|cn|net|org|io|me|tv|cc|vip|xyz|top|info|app|live|site|shop|link|co|uk|jp|kr|ru|de|fr|edu|gov|biz|pro|mobi|asia)(/|\?|#|:|$))`)

func containsChatLink(s string) bool {
	return chatLinkRE.MatchString(strings.TrimSpace(s))
}
func deliver(clients []*watchRoomClient, msg interface{}) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	data = append(data, '\n')
	for _, client := range clients {
		select {
		case <-client.done:
			continue
		case client.send <- data:
		default:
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

func (h *watchRoomHub) register(client *watchRoomClient) {
	h.cancelDestroyTimer(client.roomID)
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

func (h *watchRoomHub) unregister(client *watchRoomClient) {
	h.mu.Lock()
	if !h.clients[client] {
		h.mu.Unlock()
		return
	}
	delete(h.clients, client)
	room := h.rooms[client.roomID]
	delete(room, client)
	count := len(room)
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
	if count == 0 {
		h.scheduleDestroy(client.roomID)
	}
}

func (h *watchRoomHub) broadcastToRoom(roomID int, msg interface{}) {
	h.mu.RLock()
	clients := roomClientsLocked(h, roomID)
	h.mu.RUnlock()
	deliver(clients, msg)
}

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

	go updateRoomOnlineCount(roomID, current)
	deliver(clients, g.Map{
		"type":         "online_count",
		"online_count": current,
	})
}

func (h *watchRoomHub) GetRoomOnlineCount(roomID int) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if room, ok := h.rooms[roomID]; ok {
		return len(room)
	}
	return 0
}

func (c *watchRoomClient) readPump() {
	defer func() {
		GetWatchRoomHub().unregister(c)
		_ = c.conn.Close()
	}()
	reader := bufio.NewReader(c.conn)
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		var msg map[string]interface{}
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		msgType, _ := msg["type"].(string)
		switch msgType {
		case "sync":
			// 仅房主的播放进度作为权威同步源
			if !c.isCreator {
				continue
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			syncMsg := g.Map{
				"type":      "sync",
				"action":    msg["action"],
				"time":      msg["time"],
				"user_id":   c.userID,
				"user_name": c.userName,
				"seq":       seq,
				"server_ts": time.Now().UnixMilli(),
				"timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().setLastSync(c.roomID, syncMsg)
			GetWatchRoomHub().broadcastExcept(c, syncMsg)
		case "chat":
			msgText, _ := msg["message"].(string)
			if containsChatLink(msgText) {
				errMsg, _ := json.Marshal(g.Map{"type": "error", "msg": "聊天消息不允许发送网页链接"})
				select {
				case <-c.done:
					return
				case c.send <- append(errMsg, '\n'):
				default:
				}
				continue
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			chatMsg := g.Map{
				"type":      "chat",
				"user_id":   c.userID,
				"user_name": c.userName,
				"message":   msgText,
				"seq":       seq,
				"server_ts": time.Now().UnixMilli(),
				"timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().broadcastToRoom(c.roomID, chatMsg)
		case "change":
			if !c.isCreator {
				continue
			}
			vodID := intFromAny(msg["vod_id"])
			vodName := strings.TrimSpace(fmt.Sprint(msg["vod_name"]))
			playURL := strings.TrimSpace(fmt.Sprint(msg["play_url"]))
			episodeIndex := intFromAny(msg["episode_index"])
			playHeaders := parseWatchHeaders(msg["play_headers"])
			if vodName == "<nil>" { vodName = "" }
			if playURL == "<nil>" { playURL = "" }
			if vodID > 0 {
				if db, err := service.GetDB(); err == nil && db != nil {
					updates := g.Map{
						"vod_id": vodID, "vod_name": vodName, "play_url": playURL, "episode_index": episodeIndex, "update_time": time.Now().Unix(),
					}
					if len(playHeaders) > 0 {
						if b, err := json.Marshal(playHeaders); err == nil {
							updates["play_headers"] = string(b)
						}
					}
					_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", c.roomID).Update(updates)
				}
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			changeMsg := g.Map{
				"type": "change", "vod_id": vodID, "vod_name": vodName, "play_url": playURL,
				"play_headers": playHeaders, "episode_index": episodeIndex, "user_id": c.userID, "user_name": c.userName,
				"seq": seq, "server_ts": time.Now().UnixMilli(), "timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().setLastSync(c.roomID, g.Map{"type":"sync","action":"pause","time":0,"seq":seq,"server_ts":time.Now().UnixMilli(),"timestamp":time.Now().Unix()})
			GetWatchRoomHub().broadcastToRoom(c.roomID, changeMsg)
		case "ping":
			data, _ := json.Marshal(g.Map{"type": "pong", "server_ts": time.Now().UnixMilli()})
			select {
			case <-c.done:
				return
			case c.send <- append(data, '\n'):
			default:
			}
		}
	}
}

func (c *watchRoomClient) writePump() {
	ticker := time.NewTicker(20 * time.Second)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case <-c.done:
			return
		case message := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := c.conn.Write(message); err != nil {
				return
			}
		case <-ticker.C:
			// TCP keepalive: send app-level ping
			ping, _ := json.Marshal(g.Map{"type": "ping", "server_ts": time.Now().UnixMilli()})
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := c.conn.Write(append(ping, '\n')); err != nil {
				return
			}
		}
	}
}

func sendTCPError(conn net.Conn, msg string) {
	data, _ := json.Marshal(g.Map{"type": "error", "msg": msg})
	_, _ = conn.Write(append(data, '\n'))
	_ = conn.Close()
}

func handleWatchRoomTCPConn(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		_ = conn.Close()
		return
	}
	var auth map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(line))), &auth); err != nil {
		sendTCPError(conn, "认证消息格式错误")
		return
	}
	if t, _ := auth["type"].(string); t != "auth" {
		sendTCPError(conn, "请先发送认证消息")
		return
	}

	roomID := intFromAny(auth["room_id"])
	token := strings.TrimSpace(fmt.Sprint(auth["token"]))
	userName := strings.TrimSpace(fmt.Sprint(auth["user_name"]))
	password := strings.TrimSpace(fmt.Sprint(auth["password"]))
	if userName == "<nil>" {
		userName = ""
	}
	if password == "<nil>" {
		password = ""
	}

	if roomID <= 0 {
		sendTCPError(conn, "房间ID不能为空")
		return
	}
	userID := validateAppToken(token)
	if userID == 0 {
		sendTCPError(conn, "未登录")
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		sendTCPError(conn, "数据库连接失败")
		return
	}
	record, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		sendTCPError(conn, "房间不存在")
		return
	}
	if record["status"].Int() == 0 {
		if record["creator_id"].Int() == userID || GetWatchRoomHub().HasAccess(roomID, userID) {
			_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", roomID).Update(g.Map{
				"status":      1,
				"update_time": time.Now().Unix(),
			})
		} else {
			sendTCPError(conn, "房间已关闭")
			return
		}
	}

	hub := GetWatchRoomHub()
	isCreator := record["creator_id"].Int() == userID
	if !isCreator && !watchRoomPasswordMatches(record["password"].String(), password) && !hub.HasAccess(roomID, userID) {
		sendTCPError(conn, "房间密码错误或未加入房间")
		return
	}
	maxUsers := record["max_users"].Int()
	if maxUsers > 0 && hub.GetRoomOnlineCount(roomID) >= maxUsers {
		sendTCPError(conn, "房间已满")
		return
	}

	client := &watchRoomClient{
		conn:      conn,
		roomID:    roomID,
		userID:    userID,
		userName:  userName,
		isCreator: isCreator,
		send:      make(chan []byte, 256),
		done:      make(chan struct{}),
	}
	hub.register(client)

	welcome, _ := json.Marshal(g.Map{
		"type":        "welcome",
		"room_id":     roomID,
		"user_id":     userID,
		"user_name":   userName,
		"is_creator":  isCreator,
		"online_count": hub.GetRoomOnlineCount(roomID),
		"server_time": time.Now().UnixMilli(),
		"timestamp":   time.Now().Unix(),
	})
	_, _ = conn.Write(append(welcome, '\n'))
	if snap := hub.getSnapshot(roomID); len(snap) > 0 {
		snapMsg := g.Map{"type": "snapshot"}
		for k, v := range snap {
			if k == "type" {
				continue
			}
			snapMsg[k] = v
		}
		data, _ := json.Marshal(snapMsg)
		_, _ = conn.Write(append(data, '\n'))
	}

	go client.writePump()
	client.readPumpWithReader(reader)
}

func (c *watchRoomClient) readPumpWithReader(reader *bufio.Reader) {
	defer func() {
		GetWatchRoomHub().unregister(c)
		_ = c.conn.Close()
	}()
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		var msg map[string]interface{}
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		msgType, _ := msg["type"].(string)
		switch msgType {
		case "sync":
			// 仅房主的播放进度作为权威同步源
			if !c.isCreator {
				continue
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			syncMsg := g.Map{
				"type":      "sync",
				"action":    msg["action"],
				"time":      msg["time"],
				"user_id":   c.userID,
				"user_name": c.userName,
				"seq":       seq,
				"server_ts": time.Now().UnixMilli(),
				"timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().setLastSync(c.roomID, syncMsg)
			GetWatchRoomHub().broadcastExcept(c, syncMsg)
		case "chat":
			msgText, _ := msg["message"].(string)
			if containsChatLink(msgText) {
				errMsg, _ := json.Marshal(g.Map{"type": "error", "msg": "聊天消息不允许发送网页链接"})
				select {
				case <-c.done:
					return
				case c.send <- append(errMsg, '\n'):
				default:
				}
				continue
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			chatMsg := g.Map{
				"type":      "chat",
				"user_id":   c.userID,
				"user_name": c.userName,
				"message":   msgText,
				"seq":       seq,
				"server_ts": time.Now().UnixMilli(),
				"timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().broadcastToRoom(c.roomID, chatMsg)
		case "change":
			if !c.isCreator {
				continue
			}
			vodID := intFromAny(msg["vod_id"])
			vodName := strings.TrimSpace(fmt.Sprint(msg["vod_name"]))
			playURL := strings.TrimSpace(fmt.Sprint(msg["play_url"]))
			episodeIndex := intFromAny(msg["episode_index"])
			playHeaders := parseWatchHeaders(msg["play_headers"])
			if vodName == "<nil>" { vodName = "" }
			if playURL == "<nil>" { playURL = "" }
			if vodID > 0 {
				if db, err := service.GetDB(); err == nil && db != nil {
					updates := g.Map{
						"vod_id": vodID, "vod_name": vodName, "play_url": playURL, "episode_index": episodeIndex, "update_time": time.Now().Unix(),
					}
					if len(playHeaders) > 0 {
						if b, err := json.Marshal(playHeaders); err == nil {
							updates["play_headers"] = string(b)
						}
					}
					_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", c.roomID).Update(updates)
				}
			}
			seq := GetWatchRoomHub().nextSeq(c.roomID)
			changeMsg := g.Map{
				"type": "change", "vod_id": vodID, "vod_name": vodName, "play_url": playURL,
				"play_headers": playHeaders, "episode_index": episodeIndex, "user_id": c.userID, "user_name": c.userName,
				"seq": seq, "server_ts": time.Now().UnixMilli(), "timestamp": time.Now().Unix(),
			}
			GetWatchRoomHub().setLastSync(c.roomID, g.Map{"type":"sync","action":"pause","time":0,"seq":seq,"server_ts":time.Now().UnixMilli(),"timestamp":time.Now().Unix()})
			GetWatchRoomHub().broadcastToRoom(c.roomID, changeMsg)
		case "ping":
			data, _ := json.Marshal(g.Map{"type": "pong", "server_ts": time.Now().UnixMilli()})
			select {
			case <-c.done:
				return
			case c.send <- append(data, '\n'):
			default:
			}
		case "pong":
			// client response to server ping - ignore
		}
	}
}

// watchMuxListener wraps a real listener and dispatches connections:
// JSON-first-byte connections go to the watch-together TCP handler;
// everything else is forwarded to the HTTP listener channel.
type watchMuxListener struct {
	ln       net.Listener
	httpCh   chan net.Conn
	closeCh  chan struct{}
	once     sync.Once
}

type peekConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *peekConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func NewWatchMuxListener(ln net.Listener) net.Listener {
	m := &watchMuxListener{
		ln:      ln,
		httpCh:  make(chan net.Conn, 256),
		closeCh: make(chan struct{}),
	}
	go m.serve()
	return m
}

func (m *watchMuxListener) serve() {
	for {
		conn, err := m.ln.Accept()
		if err != nil {
			select {
			case <-m.closeCh:
				return
			default:
			}
			g.Log().Errorf(nil, "[WatchRoom] mux accept error: %v", err)
			continue
		}
		go m.dispatch(conn)
	}
}

func (m *watchMuxListener) dispatch(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	b, err := br.Peek(1)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		_ = conn.Close()
		return
	}
	pc := &peekConn{Conn: conn, reader: br}
	// Watch-together TCP protocol starts with JSON object '{'
	if len(b) > 0 && b[0] == '{' {
		go handleWatchRoomTCPConn(pc)
		return
	}
	select {
	case m.httpCh <- pc:
	case <-m.closeCh:
		_ = pc.Close()
	}
}

func (m *watchMuxListener) Accept() (net.Conn, error) {
	select {
	case c, ok := <-m.httpCh:
		if !ok {
			return nil, net.ErrClosed
		}
		return c, nil
	case <-m.closeCh:
		return nil, net.ErrClosed
	}
}

func (m *watchMuxListener) Close() error {
	var err error
	m.once.Do(func() {
		close(m.closeCh)
		err = m.ln.Close()
	})
	return err
}

func (m *watchMuxListener) Addr() net.Addr { return m.ln.Addr() }

// StartWatchRoomTCPServer is deprecated: watch TCP is now multiplexed on the main HTTP port.
func StartWatchRoomTCPServer(port int) error { return nil }

func intFromAny(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		var x int
		_, _ = fmt.Sscanf(strings.TrimSpace(n), "%d", &x)
		return x
	default:
		return 0
	}
}

// updateRoomOnlineCount updates the current_users field in the database.
func updateRoomOnlineCount(roomID int, count int) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return
	}
	updates := g.Map{
		"current_users": count,
		"update_time":   time.Now().Unix(),
	}
	_ = count
	_, _ = db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).Update(updates)
}

// HandleWatchRoomWS is kept as a compatibility stub; watch-together now uses raw TCP.
// The HTTP route is removed; this function should not be called.
func HandleWatchRoomWS(r *ghttp.Request) {
	r.Response.WriteStatus(410)
	r.Response.WriteJson(g.Map{"code": 0, "msg": "一起看已改用TCP连接，请更新客户端"})
}
