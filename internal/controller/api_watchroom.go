package controller

import (
	"net"
	"net/url"
	"sync"
	"os"
	"encoding/hex"
	"crypto/md5"
	"context"
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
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

func watchResolvedCacheKey(vodID int, sourceIndex int, episodeIndex int, raw string) string {
	h := md5.Sum([]byte(fmt.Sprintf("%d|%d|%d|%s", vodID, sourceIndex, episodeIndex, raw)))
	return "watch:resolved:" + hex.EncodeToString(h[:])
}

// isValidResolvedPlayURL 与 APP 侧 isValidPlayUrl 对齐：
// 只有干净的 http/https 绝对直链才允许进入 Redis 播放缓存。
// HTML 残片/脏 URL（包含 < > " ' 或控制字符、非法百分号）一律拒绝。
func isValidResolvedPlayURL(rawURL string) bool {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		return false
	}
	if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
		return false
	}
	if strings.ContainsAny(value, "<>\"'") {
		return false
	}
	if strings.IndexFunc(value, func(r rune) bool { return r <= 0x20 || r == 0x7f }) >= 0 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] == '%' {
			if i+2 >= len(value) || !isHexDigit(value[i+1]) || !isHexDigit(value[i+2]) {
				return false
			}
			i += 2
		}
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// watchResolvedCacheValue 保存解析后的播放地址以及复用该地址所必需的请求头。
// 只缓存 URL 会导致其它成员进房后因缺少 Referer/Cookie 等请求头而播放失败。
type watchResolvedCacheValue struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// parseWatchHeaders 宽松解析请求头：兼容 JSON 字符串、map 以及表单重复键。
func parseWatchHeaders(value interface{}) map[string]string {
	if value == nil {
		return nil
	}
	src := gconv.Map(value)
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(gconv.String(v))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// decodeWatchResolvedCache 同时兼容旧版本只存 URL 的字符串值。
func decodeWatchResolvedCache(val string) watchResolvedCacheValue {
	v := strings.TrimSpace(val)
	if v == "" {
		return watchResolvedCacheValue{}
	}
	if strings.HasPrefix(v, "{") {
		var decoded watchResolvedCacheValue
		if err := json.Unmarshal([]byte(v), &decoded); err == nil {
			decoded.URL = strings.TrimSpace(decoded.URL)
			if isValidResolvedPlayURL(decoded.URL) {
				decoded.Headers = parseWatchHeaders(decoded.Headers)
				return decoded
			}
		}
	}
	if isValidResolvedPlayURL(v) {
		return watchResolvedCacheValue{URL: v}
	}
	return watchResolvedCacheValue{}
}

func encodeWatchResolvedCache(v watchResolvedCacheValue) string {
	if len(v.Headers) == 0 {
		// 保持旧格式，兼容老版本 APP 直接读取 URL。
		return v.URL
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v.URL
	}
	return string(b)
}

// GetResolvedPlayCache GET /api/v1/watch/resolve_cache
func (c *WatchRoomApiController) GetResolvedPlayCache(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	sourceIndex := r.Get("source_index").Int()
	episodeIndex := r.Get("episode_index").Int()
	raw := strings.TrimSpace(r.Get("raw_url").String())
	if raw == "" && vodID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	key := watchResolvedCacheKey(vodID, sourceIndex, episodeIndex, raw)
	if redis := service.GetRedis(); redis != nil {
		val, err := redis.Get(r.Context(), key).Result()
		if err == nil && strings.TrimSpace(val) != "" {
			cached := decodeWatchResolvedCache(val)
			headers := cached.Headers
			if headers == nil {
				headers = map[string]string{}
			}
			r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
				"url": cached.URL, "headers": headers, "cached": true,
			}})
			return
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "miss", "data": g.Map{
		"url": "", "headers": map[string]string{}, "cached": false,
	}})
}

// SetResolvedPlayCache POST /api/v1/watch/resolve_cache
func (c *WatchRoomApiController) SetResolvedPlayCache(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	sourceIndex := r.Get("source_index").Int()
	episodeIndex := r.Get("episode_index").Int()
	raw := strings.TrimSpace(r.Get("raw_url").String())
	url := strings.TrimSpace(r.Get("url").String())
	if !isValidResolvedPlayURL(url) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "url不能为空"})
		return
	}
	headers := parseWatchHeaders(r.Get("headers").Val())
	key := watchResolvedCacheKey(vodID, sourceIndex, episodeIndex, raw)
	if redis := service.GetRedis(); redis != nil {
		_ = redis.Set(r.Context(), key, encodeWatchResolvedCache(watchResolvedCacheValue{
			URL: url, Headers: headers,
		}), 30*time.Minute).Err()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"cached": true}})
}


// watchRoomDB returns the database connection.
func watchRoomDB() (gdb.DB, error) {
	return service.GetDB()
}

func watchRoomTCPPort() int {
	return consts.GetAppPort()
}

var watchTCPHostAuto string
var watchTCPHostAutoOnce sync.Once

func detectServerIP() string {
	conn, err := net.DialTimeout("udp", "8.8.8.8:80", time.Second)
	if err != nil {
		return ""
	}
	defer conn.Close()
	host, _, err := net.SplitHostPort(conn.LocalAddr().String())
	if err != nil {
		return ""
	}
	host = strings.TrimSpace(host)
	if host == "" || host == "127.0.0.1" || host == "::1" {
		return ""
	}
	return host
}

func watchRoomTCPHost() string {
	if v := strings.TrimSpace(os.Getenv("WATCH_TCP_HOST")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("MACCMS_WATCH_TCP_HOST")); v != "" {
		return v
	}
	cfg := loadMaccmsConfig()
	site := gconv.Map(cfg["site"])
	if v := strings.TrimSpace(gconv.String(site["watch_tcp_host"])); v != "" {
		return v
	}
	watchTCPHostAutoOnce.Do(func() { watchTCPHostAuto = detectServerIP() })
	return watchTCPHostAuto
}

func watchTogetherEnabled() bool {
	return appModuleEnabled("system_watch_together_status")
}

// CreateRoom creates a new watch-together room.
// POST /api/v1/watch/create
func (c *WatchRoomApiController) CreateRoom(r *ghttp.Request) {
	if !watchTogetherEnabled() {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "一起看功能已关闭"})
		return
	}
	roomName := r.Get("room_name").String()
	vodID := r.Get("vod_id").Int()
	vodName := r.Get("vod_name").String()
	userID := appUserID(r)
	if userID == 0 {
		if aid := appAdminID(r); aid > 0 {
			userID = aid
		}
	}
	userName := r.Get("user_name").String()
	maxUsers := r.Get("max_users").Int()
	password := r.Get("password").String()
	playURL := strings.TrimSpace(r.Get("play_url").String())
	if !isValidResolvedPlayURL(playURL) {
		playURL = ""
	}
	episode := strings.TrimSpace(r.Get("episode").String())
	if episode == "" {
		episode = strings.TrimSpace(r.Get("episode_index").String())
	}
	sourceIndex := r.Get("source_index").Int()
	rawURL := strings.TrimSpace(r.Get("raw_url").String())
	playHeaders := parseWatchHeaders(r.Get("play_headers").Val())

	if roomName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间名称不能为空"})
		return
	}
	if userID == 0 {
		if fallbackID := r.Get("user_id").Int(); fallbackID > 0 {
			if db, err := watchRoomDB(); err == nil && db != nil {
				if rec, err := db.Model(config.GetInstance().Database.Prefix + "user").Where("user_id", fallbackID).Fields("user_id").One(); err == nil && rec != nil {
					userID = fallbackID
				}
			}
		}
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

	// 优先使用详情页播放时缓存到 Redis 的已解析直链（按 vod/source/episode/raw 维度）
	if vodID > 0 {
		if redisClient := service.GetRedis(); redisClient != nil {
			readCache := func(cacheKey string) {
				cached, err := redisClient.Get(context.Background(), cacheKey).Result()
				if err != nil || strings.TrimSpace(cached) == "" {
					return
				}
				decoded := decodeWatchResolvedCache(cached)
				if playURL == "" && isValidResolvedPlayURL(decoded.URL) {
					playURL = decoded.URL
				}
				if len(playHeaders) == 0 {
					playHeaders = decoded.Headers
				}
			}
			readCache(watchResolvedCacheKey(vodID, sourceIndex, gconv.Int(episode), rawURL))
			// 兼容旧 key（无 source/raw）
			if episode != "" {
				readCache(watchResolvedCacheKey(vodID, 0, gconv.Int(episode), ""))
			}
		}
	}

	// 房主解析一次，直链缓存到 Redis（兼容旧 watch:parse key）
	if vodID > 0 && episode != "" {
		cacheKey := fmt.Sprintf("watch:parse:%d:%s", vodID, episode)
		if redisClient := service.GetRedis(); redisClient != nil {
			if playURL == "" {
				if cached, err := redisClient.Get(context.Background(), cacheKey).Result(); err == nil && strings.TrimSpace(cached) != "" {
					decoded := decodeWatchResolvedCache(cached)
					if isValidResolvedPlayURL(decoded.URL) {
						playURL = decoded.URL
						if len(playHeaders) == 0 {
							playHeaders = decoded.Headers
						}
					}
				}
			}
			if playURL != "" && isValidResolvedPlayURL(playURL) {
				_ = redisClient.Set(context.Background(), cacheKey, encodeWatchResolvedCache(watchResolvedCacheValue{
					URL: playURL, Headers: playHeaders,
				}), 2*time.Hour).Err()
			}
		}
	}
	// 同步写入新 resolved cache key，便于详情页播放后创建房间直接命中
	if playURL != "" && vodID > 0 && isValidResolvedPlayURL(playURL) {
		if redisClient := service.GetRedis(); redisClient != nil {
			_ = redisClient.Set(context.Background(), watchResolvedCacheKey(vodID, sourceIndex, gconv.Int(episode), rawURL), encodeWatchResolvedCache(watchResolvedCacheValue{
				URL: playURL, Headers: playHeaders,
			}), 30*time.Minute).Err()
		}
	}

	playHeadersJSON := ""
	if len(playHeaders) > 0 {
		if b, err := json.Marshal(playHeaders); err == nil {
			playHeadersJSON = string(b)
		}
	}

	episodeIndex := gconv.Int(episode)
	if episodeIndex < 0 {
		episodeIndex = 0
	}
	data := g.Map{
		"room_name":       roomName,
		"vod_id":          vodID,
		"vod_name":        vodName,
		"creator_id":      userID,
		"creator_name":    userName,
		"max_users":       maxUsers,
		"current_users":   0,
		"status":          1,
		"password":        password,
		"play_url":        playURL,
		"play_headers":    playHeadersJSON,
		"episode_index":   episodeIndex,
		"create_time":     now,
		"update_time":     now,
	}

	result, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Insert(data)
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
			"room_id":         roomID,
			"room_name":       roomName,
			"vod_id":          vodID,
			"vod_name":        vodName,
			"ws_url":          getWSBaseURL(r) + gconv.String(roomID),
			"tcp_port":        watchRoomTCPPort(),
			"tcp_host":        watchRoomTCPHost(),
			"play_url":        playURL,
			"play_headers":    playHeaders,
			"episode_index":   episodeIndex,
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
	rows, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").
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
		_, _ = db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").
			Where("id", roomID).
			Delete()
	}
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

	// 展示活跃房间（含刚创建尚未连入WS的房间）
	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").
		Where("status", 1)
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

	vodIDs := make([]int, 0, len(records))
	creatorIDs := make([]int, 0, len(records))
	for _, record := range records {
		if vid := record["vod_id"].Int(); vid > 0 { vodIDs = append(vodIDs, vid) }
		if uid := record["creator_id"].Int(); uid > 0 { creatorIDs = append(creatorIDs, uid) }
	}
	vodPics := map[int]string{}
	creatorAvatars := map[int]string{}
	if len(vodIDs) > 0 {
		if rows, err := db.Model(config.GetInstance().Database.Prefix+"vod").Fields("vod_id,vod_pic").WhereIn("vod_id", vodIDs).All(); err == nil {
			for _, row := range rows { vodPics[row["vod_id"].Int()] = row["vod_pic"].String() }
		}
		if rows, err := db.Model(config.GetInstance().Database.Prefix+"drama").Fields("vod_id,vod_pic,drama_pic").WhereIn("vod_id", vodIDs).All(); err == nil {
			for _, row := range rows {
				pic := row["vod_pic"].String()
				if pic == "" { pic = row["drama_pic"].String() }
				if pic != "" { vodPics[row["vod_id"].Int()] = pic }
			}
		}
	}
	if len(creatorIDs) > 0 {
		if rows, err := db.Model(config.GetInstance().Database.Prefix+"user").Fields("user_id,user_portrait").WhereIn("user_id", creatorIDs).All(); err == nil {
			for _, row := range rows { creatorAvatars[row["user_id"].Int()] = row["user_portrait"].String() }
		}
	}

	var list []interface{}
	for _, record := range records {
		onlineCount := GetWatchRoomHub().GetRoomOnlineCount(record["id"].Int())
		vodID := record["vod_id"].Int()
		creatorID := record["creator_id"].Int()
		item := g.Map{
			"room_id":         record["id"].Int(),
			"room_name":       record["room_name"].String(),
			"vod_id":          vodID,
			"vod_name":        record["vod_name"].String(),
			"vod_pic":         vodPics[vodID],
			"creator_id":      creatorID,
			"creator_name":    record["creator_name"].String(),
			"creator_avatar":  creatorAvatars[creatorID],
			"max_users":       record["max_users"].Int(),
			"current_users":   record["current_users"].Int(),
			"online_count":    onlineCount,
			"has_password":    record["password"].String() != "",
			"episode_index":   record["episode_index"].Int(),
			"tcp_port":        watchRoomTCPPort(),
			"create_time":     record["create_time"].Int64(),
		}
		list = append(list, item)
	}
	if list == nil {
		list = []interface{}{}
	}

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
	if appUserID(r) == 0 && appAdminID(r) == 0 {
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

	record, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}
	// 首个 WebSocket 连接建立前在线人数必然为 0，不能据此误判新房间已解散。
	if record["status"].Int() == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已解散"})
		return
	}

	data := g.Map{
		"room_id":         record["id"].Int(),
		"room_name":       record["room_name"].String(),
		"vod_id":          record["vod_id"].Int(),
		"vod_name":        record["vod_name"].String(),
		"creator_id":      record["creator_id"].Int(),
		"creator_name":    record["creator_name"].String(),
		"max_users":       record["max_users"].Int(),
		"current_users":   record["current_users"].Int(),
		"online_count":    GetWatchRoomHub().GetRoomOnlineCount(roomID),
		"status":          record["status"].Int(),
		"has_password":    record["password"].String() != "",
		"play_url":        record["play_url"].String(),
		"play_headers":    parseWatchHeaders(record["play_headers"].Val()),
		"create_time":     record["create_time"].Int64(),
		"ws_url":          getWSBaseURL(r) + gconv.String(roomID),
		"tcp_port":        watchRoomTCPPort(),
		"tcp_host":        watchRoomTCPHost(),
		"server_time":     time.Now().UnixMilli(),
	}
	if snap := GetWatchRoomHub().getSnapshot(roomID); len(snap) > 0 {
		data["snapshot"] = snap
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

// JoinRoom validates room access (password check) and returns the WebSocket URL.
// POST /api/v1/watch/join
func (c *WatchRoomApiController) JoinRoom(r *ghttp.Request) {
	if !watchTogetherEnabled() {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "一起看功能已关闭"})
		return
	}
	roomID := r.Get("room_id").Int()
	userID := appUserID(r)
	if userID == 0 {
		if aid := appAdminID(r); aid > 0 {
			userID = aid
		}
	}
	password := r.Get("password").String()

	if userID == 0 {
		if fallbackID := r.Get("user_id").Int(); fallbackID > 0 {
			if db, err := watchRoomDB(); err == nil && db != nil {
				if rec, err := db.Model(config.GetInstance().Database.Prefix + "user").Where("user_id", fallbackID).Fields("user_id").One(); err == nil && rec != nil {
					userID = fallbackID
				}
			}
		}
	}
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

	record, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}

	if record["status"].Int() == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间已关闭"})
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

	data := g.Map{
		"room_id":         roomID,
		"room_name":       record["room_name"].String(),
		"vod_id":          record["vod_id"].Int(),
		"vod_name":        record["vod_name"].String(),
		"online_count":    onlineCount,
		"max_users":       maxUsers,
		"ws_url":          getWSBaseURL(r) + gconv.String(roomID),
		"tcp_port":        watchRoomTCPPort(),
		"tcp_host":        watchRoomTCPHost(),
		"play_url":        record["play_url"].String(),
		"play_headers":    parseWatchHeaders(record["play_headers"].Val()),
		"server_time":     time.Now().UnixMilli(),
	}
	if snap := GetWatchRoomHub().getSnapshot(roomID); len(snap) > 0 {
		data["snapshot"] = snap
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

// CloseRoom allows the room creator to close their room.
// POST /api/v1/watch/close
func (c *WatchRoomApiController) CloseRoom(r *ghttp.Request) {
	roomID := r.Get("room_id").Int()
	userID := appUserID(r)
	if userID == 0 {
		userID = appAdminID(r)
	}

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

	record, err := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "房间不存在"})
		return
	}

	// Only the creator can close the room
	if record["creator_id"].Int() != userID {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "无权操作"})
		return
	}

	_, _ = db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room").Where("id", roomID).Delete()

	r.Response.WriteJson(g.Map{"code": 1, "msg": "房间已关闭"})
}

// ServerTime returns server authoritative time for sync calibration.
// GET /api/v1/watch/time
func (c *WatchRoomApiController) ServerTime(r *ghttp.Request) {
	now := time.Now()
	r.Response.WriteJson(g.Map{
		"code":        1,
		"msg":         "ok",
		"server_time": now.UnixMilli(),
		"timestamp":   now.Unix(),
	})
}

var watchWSUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// WatchWS GET/WS /api/v1/watch/ws
// WebSocket realtime channel for watch-together (works through CDN/reverse proxy).
func (c *WatchRoomApiController) WatchWS(r *ghttp.Request) {
	ws, err := watchWSUpgrader.Upgrade(r.Response.Writer, r.Request, nil)
	if err != nil {
		r.Response.WriteStatus(400)
		r.Response.WriteJson(g.Map{"code": 0, "msg": "websocket升级失败"})
		return
	}

	_ = ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	_, line, err := ws.ReadMessage()
	if err != nil {
		_ = ws.Close()
		return
	}
	var auth map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(line))), &auth); err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"认证消息格式错误"}`))
		_ = ws.Close()
		return
	}
	if t, _ := auth["type"].(string); t != "auth" {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"请先发送认证消息"}`))
		_ = ws.Close()
		return
	}
	roomID := intFromAny(auth["room_id"])
	token := strings.TrimSpace(fmt.Sprint(auth["token"]))
	userName := strings.TrimSpace(fmt.Sprint(auth["user_name"]))
	password := strings.TrimSpace(fmt.Sprint(auth["password"]))
	if userName == "<nil>" { userName = "" }
	if password == "<nil>" { password = "" }
	if roomID <= 0 {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"房间ID不能为空"}`))
		_ = ws.Close()
		return
	}
	userID := validateAppToken(token)
	if userID == 0 {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"未登录"}`))
		_ = ws.Close()
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"数据库连接失败"}`))
		_ = ws.Close()
		return
	}
	record, err := db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", roomID).One()
	if err != nil || record == nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"房间不存在"}`))
		_ = ws.Close()
		return
	}
	if record["status"].Int() == 0 {
		if record["creator_id"].Int() == userID || GetWatchRoomHub().HasAccess(roomID, userID) {
			_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", roomID).Update(g.Map{"status": 1, "update_time": time.Now().Unix()})
		} else {
			_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"房间已关闭"}`))
			_ = ws.Close()
			return
		}
	}
	if !watchRoomPasswordMatches(record["password"].String(), password) && record["creator_id"].Int() != userID {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"房间密码错误"}`))
		_ = ws.Close()
		return
	}
	maxUsers := record["max_users"].Int()
	if maxUsers <= 0 { maxUsers = 10 }
	GetWatchRoomHub().mu.RLock()
	current := len(GetWatchRoomHub().rooms[roomID])
	GetWatchRoomHub().mu.RUnlock()
	if current >= maxUsers {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","msg":"房间已满"}`))
		_ = ws.Close()
		return
	}

	// Bridge WS <-> net.Conn pipe so existing hub logic can be reused.
	hubConn, bridgeConn := net.Pipe()
	client := &watchRoomClient{conn: hubConn, roomID: roomID, userID: userID, userName: userName, isCreator: record["creator_id"].Int() == userID, send: make(chan []byte, 64), done: make(chan struct{})}
	GetWatchRoomHub().register(client)

	// ws -> bridgeConn (to hub readPump)
	go func() {
		defer func() { client.signalClose(); _ = bridgeConn.Close(); _ = ws.Close() }()
		for {
			_ = ws.SetReadDeadline(time.Now().Add(120 * time.Second))
			_, msg, err := ws.ReadMessage()
			if err != nil { return }
			msg = []byte(strings.TrimSpace(string(msg)))
			if len(msg) == 0 { continue }
			if _, err := bridgeConn.Write(append(msg, '\n')); err != nil { return }
		}
	}()
	// bridgeConn -> ws (from hub writePump)
	go func() {
		defer func() { client.signalClose(); _ = bridgeConn.Close(); _ = ws.Close() }()
		reader := bufio.NewReader(bridgeConn)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil { return }
			line = []byte(strings.TrimSpace(string(line)))
			if len(line) == 0 { continue }
			_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := ws.WriteMessage(websocket.TextMessage, line); err != nil { return }
		}
	}()

	go client.readPump()
	go client.writePump()

	// Send welcome
	welcome, _ := json.Marshal(g.Map{"type": "welcome", "room_id": roomID, "user_id": userID, "user_name": userName, "online_count": GetWatchRoomHub().GetRoomOnlineCount(roomID), "is_creator": record["creator_id"].Int() == userID})
	select {
	case <-client.done:
	case client.send <- append(welcome, '\n'):
	default:
	}
	if snap := GetWatchRoomHub().getSnapshot(roomID); len(snap) > 0 {
		snapMsg := g.Map{"type": "snapshot"}
		for k, v := range snap { snapMsg[k] = v }
		if b, err := json.Marshal(snapMsg); err == nil {
			select {
			case <-client.done:
			case client.send <- append(b, '\n'):
			default:
			}
		}
	}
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
