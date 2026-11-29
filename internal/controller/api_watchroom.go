package controller

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// watchRoomPasswordMatches supports bcrypt hashes written by the fixed API and
// plain-text values written by older versions.
func watchRoomPasswordMatches(stored, provided string) bool {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return true
	}
	if strings.HasPrefix(stored, "$2") {
		return utils.VerifyPassword(provided, stored)
	}
	return provided == stored
}

// WatchRoomApiController provides API endpoints for APP users to manage
// "一起看" (watch together) rooms.
type WatchRoomApiController struct{}

func NewWatchRoomApiController() *WatchRoomApiController {
	return &WatchRoomApiController{}
}

// watchRoomDB returns the database connection.
func watchRoomDB() (gdb.DB, error) {
	return service.GetDB()
}

// CreateRoom creates a new watch-together room.
// POST /api/v1/watch/create
func (c *WatchRoomApiController) CreateRoom(r *ghttp.Request) {
	roomName := r.Get("room_name").String()
	vodID := r.Get("vod_id").Int()
	vodName := r.Get("vod_name").String()
	userID := appUserID(r)
	userName := r.Get("user_name").String()
	maxUsers := r.Get("max_users").Int()
	password := r.Get("password").String()

	if roomName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间名称不能为空"})
		return
	}
	if userID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未登录"})
		return
	}
	if maxUsers <= 0 {
		maxUsers = 10
	}
	if maxUsers > 100 {
		maxUsers = 100
	}
	if password != "" {
		hashed, err := utils.HashPassword(password)
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "密码处理失败"})
			return
		}
		password = hashed
	}

	db, err := watchRoomDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	now := time.Now().Unix()
	data := g.Map{
		"room_name":     roomName,
		"vod_id":        vodID,
		"vod_name":      vodName,
		"creator_id":    userID,
		"creator_name":  userName,
		"max_users":     maxUsers,
		"current_users": 0,
		"status":        1,
		"password":      password,
		"create_time":   now,
		"update_time":   now,
	}

	result, err := db.Model("idsapp_watch_room").Insert(data)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建房间失败: " + err.Error()})
		return
	}

	roomID, _ := result.LastInsertId()
	// 创建者直接进入房间，即使后续 join 请求失败也不应被 WS 握手拒绝。
	GetWatchRoomHub().GrantAccess(int(roomID), userID, 10*time.Minute)
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "创建成功",
		"data": g.Map{
			"room_id":   roomID,
			"room_name": roomName,
			"vod_id":    vodID,
			"vod_name":  vodName,
			"ws_url":    getWSBaseURL(r) + gconv.String(roomID),
		},
	})
}

// cleanupStaleWatchRooms 关闭长时间没有在线连接且不再是 Hub 活跃房间的记录。
// 服务重启后 DB 的 current_users 可能残留旧值，这里以内存 Hub 为准补一次清理。
func cleanupStaleWatchRooms(db gdb.DB) {
	if db == nil {
		return
	}
	now := time.Now().Unix()
	rows, err := db.Model("idsapp_watch_room").
		Fields("id").
		Where("status", 1).
		WhereLT("update_time", now-60).
		All()
	if err != nil {
		return
	}
	for _, row := range rows {
		roomID := row["id"].Int()
		if GetWatchRoomHub().GetRoomOnlineCount(roomID) > 0 {
			continue
		}
		db.Model("idsapp_watch_room").
			Where("id", roomID).
			Where("status", 1).
			Update(g.Map{
				"status":        0,
				"current_users": 0,
				"update_time":   now,
			})
	}
}

// watchRoomHasOnlineUsers reports whether the room still has live WS members.
func watchRoomHasOnlineUsers(roomID int) bool {
	return GetWatchRoomHub().GetRoomOnlineCount(roomID) > 0
}

// RoomList returns a list of active rooms.
// GET /api/v1/watch/rooms
func (c *WatchRoomApiController) RoomList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	vodID := r.Get("vod_id").Int()
	keyword := strings.TrimSpace(r.Get("keyword").String())

	db, err := watchRoomDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cleanupStaleWatchRooms(db)

	// 只展示仍有在线成员的房间；人数归零时 Hub 会把 status 置 0。
	model := db.Model("idsapp_watch_room").
		Where("status", 1).
		Where("current_users >", 0)
	if vodID > 0 {
		model = model.Where("vod_id", vodID)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		model = model.Where("(room_name like ? or vod_name like ? or creator_name like ?)", like, like, like)
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("create_time").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		onlineCount := GetWatchRoomHub().GetRoomOnlineCount(record["id"].Int())
		if onlineCount <= 0 {
			continue
		}
		item := g.Map{
			"room_id":       record["id"].Int(),
			"room_name":     record["room_name"].String(),
			"vod_id":        record["vod_id"].Int(),
			"vod_name":      record["vod_name"].String(),
			"creator_id":    record["creator_id"].Int(),
			"creator_name":  record["creator_name"].String(),
			"max_users":     record["max_users"].Int(),
			"current_users": record["current_users"].Int(),
			"online_count":  onlineCount,
			"has_password":  record["password"].String() != "",
			"create_time":   record["create_time"].Int64(),
		}
		list = append(list, item)
	}
	if list == nil {
		list = []interface{}{}
	}
	// 内存 Hub 过滤可能剔除数据库里的陈旧房间，返回实际可见数量。
	total = len(list)

	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "ok",
		"count": total,
		"data":  list,
	})
}

// RoomDetail returns details for a single room.
// GET /api/v1/watch/detail
func (c *WatchRoomApiController) RoomDetail(r *ghttp.Request) {
	roomID := r.Get("room_id").Int()
	if appUserID(r) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未登录"})
		return
	}
	if roomID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间ID不能为空"})
		return
	}

	db, err := watchRoomDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	record, err := db.Model("idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}
	if record["status"].Int() == 0 || !watchRoomHasOnlineUsers(roomID) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已解散"})
		return
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"data": g.Map{
			"room_id":       record["id"].Int(),
			"room_name":     record["room_name"].String(),
			"vod_id":        record["vod_id"].Int(),
			"vod_name":      record["vod_name"].String(),
			"creator_id":    record["creator_id"].Int(),
			"creator_name":  record["creator_name"].String(),
			"max_users":     record["max_users"].Int(),
			"current_users": record["current_users"].Int(),
			"online_count":  GetWatchRoomHub().GetRoomOnlineCount(roomID),
			"status":        record["status"].Int(),
			"has_password":  record["password"].String() != "",
			"create_time":   record["create_time"].Int64(),
			"ws_url":        getWSBaseURL(r) + gconv.String(roomID),
		},
	})
}

// JoinRoom validates room access (password check) and returns the WebSocket URL.
// POST /api/v1/watch/join
func (c *WatchRoomApiController) JoinRoom(r *ghttp.Request) {
	roomID := r.Get("room_id").Int()
	userID := appUserID(r)
	password := r.Get("password").String()

	if userID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未登录"})
		return
	}
	if roomID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := watchRoomDB()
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
	if !watchRoomHasOnlineUsers(roomID) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已解散"})
		return
	}

	// Check password
	if !watchRoomPasswordMatches(record["password"].String(), password) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间密码错误"})
		return
	}

	// Check room capacity
	hub := GetWatchRoomHub()
	onlineCount := hub.GetRoomOnlineCount(roomID)
	maxUsers := record["max_users"].Int()
	if maxUsers > 0 && onlineCount >= maxUsers {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已满"})
		return
	}

	// A successful join grants a short-lived WS access ticket so the password
	// cannot be bypassed by connecting to /watch/ws directly.
	hub.GrantAccess(roomID, userID, 10*time.Minute)

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"data": g.Map{
			"room_id":      roomID,
			"room_name":    record["room_name"].String(),
			"vod_id":       record["vod_id"].Int(),
			"vod_name":     record["vod_name"].String(),
			"online_count": onlineCount,
			"max_users":    maxUsers,
			"ws_url":       getWSBaseURL(r) + gconv.String(roomID),
		},
	})
}

// CloseRoom allows the room creator to close their room.
// POST /api/v1/watch/close
func (c *WatchRoomApiController) CloseRoom(r *ghttp.Request) {
	roomID := r.Get("room_id").Int()
	userID := appUserID(r)

	if userID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未登录"})
		return
	}
	if roomID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := watchRoomDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	record, err := db.Model("idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}

	// Only the creator can close the room
	if record["creator_id"].Int() != userID {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "无权操作"})
		return
	}

	db.Model("idsapp_watch_room").Where("id", roomID).Update(g.Map{
		"status":      0,
		"update_time": time.Now().Unix(),
	})

	r.Response.WriteJson(g.Map{"code": 1, "msg": "房间已关闭"})
}

// getWSBaseURL builds the WebSocket URL prefix from the current request.
func getWSBaseURL(r *ghttp.Request) string {
	host := strings.TrimSpace(r.Header.Get("Host"))
	if host == "" {
		host = "localhost"
	}
	// Reject host header values containing characters that cannot appear in a
	// valid authority. This prevents response/header injection into the URL.
	for _, ch := range host {
		isAllowed := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '.' || ch == '-' || ch == ':'
		if !isAllowed {
			host = "localhost"
			break
		}
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		host = "localhost"
	}

	proto := "ws"
	if r.Request != nil && r.Request.TLS != nil {
		proto = "wss"
	}
	fwd := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
	if fwd == "https" || fwd == "wss" {
		proto = "wss"
	}
	return proto + "://" + host + "/api/v1/watch/ws?room_id="
}
