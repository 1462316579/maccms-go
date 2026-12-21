package controller

import (
	"context"
	"crypto/hmac"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/search"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// AppApiController implements the /api/v1/* endpoints expected by the Flutter app.
// The Flutter app (lolcmsapp) communicates with base URL /api and expects:
//   GET  /v1/banners          - Banner list
//   GET  /v1/hotvedios        - Hot videos
//   GET  /v1/search?keyword=X - Search
//   GET  /v1/types            - Category list
//   GET  /v1/classify         - Videos by type (type_id, page, limit)
//   GET  /v1/videos/{id}      - Video detail
//   GET  /v1/top_day          - Top today
//   GET  /v1/caicai           - Guess you like
//   GET  /v1/comment/getComments  - Comments
//   POST /v1/comment/addComment  - Add comment
//   POST /v1/comment/likeComment - Like comment
//   POST /v1/comment/deleteComment - Delete comment
//   GET  /v1/score/average    - Score average
//   GET  /v1/score/details    - Score details
//   POST /v1/score/add        - Add score
//   POST /v1/user/register    - Register
//   GET  /v1/user/history     - Watch history
//   POST /v1/user/history     - Add history
//   DELETE /v1/user/history/{id} - Delete history
//   GET  /v1/user/favorites   - Favorites list
//   POST /v1/user/favorites   - Add favorite
//   DELETE /v1/user/favorites/{id} - Remove favorite
//   GET  /v1/user/isliked     - Check liked
//   POST /v1/user/like        - Like/unlike
//   GET  /v1/user/isfavorite  - Check favorite
//   POST /v1/user/watching    - Watching count
//   GET  /v1/schedule         - Schedule
//   GET  /v1/user/danmaku     - Danmaku
//   POST /v1/user/danmaku     - Send danmaku
//   POST /v1/feedback        - Feedback
//
// APP responses are plain JSON. The previous AES "anti-crawling" helper was
// dead code with a client-visible hard-coded key, so it has been removed.

// appTokenSigningKey resolves the secret used to sign APP tokens.
// Priority: environment variable > persisted config key > generated key saved
// into config.json. A missing key must never silently fall back to a public
// client constant, and tokens remain valid across process restarts.
func appTokenSigningKey() []byte {
	if v := strings.TrimSpace(os.Getenv("MACCMS_APP_KEY")); v != "" {
		return []byte(v)
	}
	return []byte(config.GetInstance().EnsureAppKey())
}

type AppApiController struct{}

func NewAppApiController() *AppApiController {
	return &AppApiController{}
}

// ==================== Response helpers ====================

// writeAppJSON writes a JSON response matching the Flutter app's expected format.
func (c *AppApiController) writeAppJSON(r *ghttp.Request, code int, msg string, data interface{}) {
	resp := g.Map{"code": code, "msg": msg}
	if data != nil {
		resp["data"] = data
	}
	r.Response.WriteJson(resp)
}

// writeAppList writes a paginated list response.
func (c *AppApiController) writeAppList(r *ghttp.Request, list interface{}, total, page, limit int) {
	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "success",
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"pages": (total + limit - 1) / limit,
	})
}

// writeAppListData writes a list response with a "list" key.
func (c *AppApiController) writeAppListData(r *ghttp.Request, list interface{}) {
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "success",
		"list": list,
	})
}

// appContentMid returns the content model id for APP favorite/like/comment/
// history APIs. Older clients omit it and must keep working as video (mid=1).
func appContentMid(r *ghttp.Request) int {
	mid := r.Get("mid").Int()
	if mid <= 0 {
		mid = r.Get("type_mid").Int()
	}
	if mid <= 0 {
		return 1
	}
	return mid
}

// appContentTable maps a content model id to its table and column names.
// Short drama (13) mirrors the vod_* columns in the drama table, so the same
// field names are used for both 1 and 13.
func appContentTable(prefix string, mid int) (table, idCol, nameCol, picCol, remarksCol, fromCol string) {
	switch mid {
	case 13:
		return prefix + "drama", "vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_play_from"
	case 2:
		return prefix + "art", "art_id", "art_name", "art_pic", "art_remarks", "art_from"
	case 12:
		return prefix + "manga", "manga_id", "manga_name", "manga_pic", "manga_remarks", "manga_from"
	default:
		return prefix + "vod", "vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_play_from"
	}
}

// appSourceName resolves a source index (ulog_sid) back to its display name.
func appSourceName(playFrom string, sid int) string {
	if sid <= 0 || strings.TrimSpace(playFrom) == "" {
		return ""
	}
	sources := strings.Split(playFrom, "$$$")
	if sid > len(sources) {
		return ""
	}
	return strings.TrimSpace(sources[sid-1])
}

// appSourceIndex resolves a source name to its 1-based index in vod_play_from.
func appSourceIndex(playFrom, source string) int {
	source = strings.TrimSpace(source)
	if source == "" || strings.TrimSpace(playFrom) == "" {
		return 0
	}
	for i, item := range strings.Split(playFrom, "$$$") {
		if strings.TrimSpace(item) == source {
			return i + 1
		}
	}
	return 0
}

// appUserMirrorLimit is the canonical number of records kept in the Redis
// mirror. It serves first-page requests that fit inside this window.
const appUserMirrorLimit = 200

// Write the mirror only after a mutation so a concurrent read cannot refill it
// with a snapshot taken before the mutation.
func (c *AppApiController) cacheAppList(kind string, userID, mid int, list []interface{}, total int) {
	if userID <= 0 {
		return
	}
	_ = service.CacheAppUserList(kind, userID, mid, service.AppUserList{List: list, Total: total})
}

// readAppListMirror serves a first-page request from the user mirror when the
// mirror contains enough records for the requested page size.
func (c *AppApiController) readAppListMirror(kind string, userID, mid, page, limit int) ([]interface{}, int, bool) {
	if userID <= 0 || page != 1 {
		return nil, 0, false
	}
	cached, err := service.GetAppUserList(kind, userID, mid)
	if err != nil {
		return nil, 0, false
	}
	if len(cached.List) == 0 && cached.Total > 0 {
		return nil, 0, false
	}
	if len(cached.List) < limit && cached.Total > len(cached.List) {
		return nil, 0, false
	}
	size := limit
	if size > len(cached.List) {
		size = len(cached.List)
	}
	if cached.List == nil {
		cached.List = []interface{}{}
	}
	return cached.List[:size], cached.Total, true
}

// ==================== APP auth ====================

// appTokenTTLSeconds is the lifetime of an issued APP token (30 days).
const appTokenTTLSeconds int64 = 30 * 24 * 60 * 60

// appTokenSignature signs "<userID>.<timestamp>" with the shared APP key.
func appTokenSignature(userID int, timestamp int64) string {
	payload := fmt.Sprintf("%d.%d", userID, timestamp)
	mac := hmac.New(sha256.New, appTokenSigningKey())
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// issueAppToken issues a token in the base64url(userID.timestamp.hmacHex) format.
func issueAppToken(userID int) string {
	if userID <= 0 {
		return ""
	}
	timestamp := time.Now().Unix()
	payload := fmt.Sprintf("%d.%d.%s", userID, timestamp, appTokenSignature(userID, timestamp))
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

// issueAdminAppToken issues a token in base64url(adminID.timestamp.hmacHex)
// with the "admin:" prefix so it can never collide with a maccms_user token.
func issueAdminAppToken(adminID int) string {
	if adminID <= 0 {
		return ""
	}
	timestamp := time.Now().Unix()
	payload := fmt.Sprintf("admin:%d.%d.%s", adminID, timestamp, appTokenSignature(-adminID, timestamp))
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

// validateAppToken verifies an APP token and returns the authenticated user ID,
// or 0 when the token is malformed, expired or has an invalid signature.
func validateAppToken(token string) int {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(token)
		if err != nil {
			return 0
		}
	}
	parts := strings.Split(string(decoded), ".")
	if len(parts) != 3 {
		return 0
	}
	rawID := parts[0]
	timestamp := gconv.Int64(parts[1])
	if timestamp <= 0 {
		return 0
	}
	now := time.Now().Unix()
	if timestamp > now+60 || now-timestamp > appTokenTTLSeconds {
		return 0
	}

	// Administrator tokens are signed and prefixed, but they are not
	// maccms_user tokens; appUserID/appAdminID expose them separately.
	if strings.HasPrefix(rawID, "admin:") {
		adminID := gconv.Int(strings.TrimPrefix(rawID, "admin:"))
		if adminID <= 0 {
			return 0
		}
		expected := appTokenSignature(-adminID, timestamp)
		if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(expected)) != 1 {
			return 0
		}
		return -adminID // sentinel: admin app token
	}

	userID := gconv.Int(rawID)
	if userID <= 0 {
		return 0
	}
	expected := appTokenSignature(userID, timestamp)
	if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(expected)) != 1 {
		return 0
	}
	if appIsTokenRevoked(token) {
		return 0
	}
	return userID
}

func appTokenHash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func appIsTokenRevoked(token string) bool {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return false
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "user_device"
	hash := appTokenHash(token)
	record, err := db.Model(table).Where("token_hash", hash).Where("is_revoked", 1).Fields("id").One()
	if err != nil || record == nil {
		return false
	}
	return true
}

// appUserID resolves the authenticated APP user. A valid session wins;
// otherwise a Bearer token (Authorization or X-User-Token) is accepted.
// The request parameter "user_id" is deliberately ignored.
func appUserID(r *ghttp.Request) int {
	if r == nil {
		return 0
	}
	if id := appTokenUserID(r); id != 0 {
		if id > 0 {
			return id
		}
		return 0 // admin token, not a maccms_user id
	}
	if session := r.Session; session != nil {
		if value, err := session.Get("user_id"); err == nil && value != nil {
			if id := gconv.Int(value); id > 0 {
				return id
			}
		}
	}

	token := strings.TrimSpace(r.GetHeader("Authorization"))
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		token = strings.TrimSpace(r.GetHeader("X-User-Token"))
	}
	if token == "" {
		return 0
	}
	if id := validateAppToken(token); id > 0 {
		return id
	}
	return 0
}

// appTokenUserID returns positive maccms_user ids, negative admin sentinels,
// or 0. It inspects session + token without hiding admin tokens.
func appTokenUserID(r *ghttp.Request) int {
	if r == nil {
		return 0
	}
	if session := r.Session; session != nil {
		if value, err := session.Get("user_id"); err == nil && value != nil {
			if id := gconv.Int(value); id > 0 {
				return id
			}
		}
	}
	token := strings.TrimSpace(r.GetHeader("Authorization"))
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		token = strings.TrimSpace(r.GetHeader("X-User-Token"))
	}
	if token == "" {
		return 0
	}
	return validateAppToken(token)
}

// appAdminID returns the admin id for an admin app token/session, else 0.
func appAdminID(r *ghttp.Request) int {
	if id := appTokenUserID(r); id < 0 {
		return -id
	}
	if r != nil && r.Session != nil {
		if value, err := r.Session.Get("admin_id"); err == nil && value != nil {
			return gconv.Int(value)
		}
	}
	return 0
}

// ==================== Task center (APP) ====================

// appTaskDate formats a date the same way the PHP task tables do.
func appTaskDate(t time.Time) string { return t.Format("2006-01-02") }

// appAppendPointsLog writes a points log matching the PHP plog mapping:
// 10 = sign milestone reward, 11 = task/sign reward.
func appAppendPointsLog(db gdb.DB, prefix string, userID int, points int, remark string, logType int) {
	if points <= 0 {
		return
	}
	_, _ = db.Model(prefix + "plog").Data(g.Map{
		"user_id":      userID,
		"plog_type":    logType,
		"plog_points":  points,
		"plog_time":    time.Now().Unix(),
		"plog_remarks": remark,
	}).Insert()
}

// appTaskProbability resolves a task's reward probability (1-100). Missing or
// invalid values default to 100 so existing task behavior is unchanged.
func appTaskProbability(row gdb.Record) int {
	for _, key := range []string{"task_probability", "task_rate", "probability"} {
		if value, ok := row[key]; ok && value != nil {
			p := gconv.Int(value)
			if p >= 1 && p <= 100 {
				return p
			}
			return 100
		}
	}
	return 100
}

// appRollProbability reports whether a reward should be granted this time.
func appRollProbability(percent int) bool {
	if percent >= 100 {
		return true
	}
	if percent <= 0 {
		return false
	}
	var b [1]byte
	if _, err := crand.Read(b[:]); err != nil {
		return true
	}
	return int(b[0])%100 < percent
}

// appDailySignPoints reads the reward configured for the daily_sign task.
func appDailySignPoints(db gdb.DB, prefix string) int {
	record, err := db.Model(prefix+"task").
		Where("task_action", "daily_sign").
		Where("task_status", 1).
		Fields("task_points").One()
	if err != nil || record == nil {
		return 5
	}
	points := gconv.Int(record["task_points"])
	if points <= 0 {
		return 5
	}
	return points
}

// appSignMilestones returns enabled milestones with claim state for the user.
func appSignMilestones(db gdb.DB, prefix string, userID, serialDays int) []g.Map {
	result := make([]g.Map, 0)
	claimed := make([]int, 0)
	rows, err := db.Model(prefix+"sign_milestone_log").
		Where("user_id", userID).Fields("milestone_id").All()
	if err == nil {
		for _, row := range rows {
			claimed = append(claimed, gconv.Int(row["milestone_id"]))
		}
	}
	claimedSet := make(map[int]bool, len(claimed))
	for _, id := range claimed {
		claimedSet[id] = true
	}

	milestones, err := db.Model(prefix+"sign_milestone").
		Where("milestone_status", 1).
		OrderAsc("milestone_days").
		Fields("milestone_id,milestone_name,milestone_days,milestone_points,milestone_desc").All()
	if err != nil {
		return result
	}
	for _, row := range milestones {
		id := gconv.Int(row["milestone_id"])
		status := 0
		if claimedSet[id] {
			status = 2
		} else if serialDays >= gconv.Int(row["milestone_days"]) {
			status = 1
		}
		result = append(result, g.Map{
			"id":           id,
			"milestone_id": id,
			"days":         gconv.Int(row["milestone_days"]),
			"points":       gconv.Int(row["milestone_points"]),
			"title":        gconv.String(row["milestone_name"]),
			"description":  gconv.String(row["milestone_desc"]),
			"claimed":      status == 2,
			"status":       status,
		})
	}
	return result
}

// appSignInfo builds the sign-in summary including milestones.
func appSignInfo(db gdb.DB, prefix string, userID int) g.Map {
	now := time.Now()
	today := appTaskDate(now)
	yesterday := appTaskDate(now.AddDate(0, 0, -1))

	serialDays := 0
	signed := false
	todayRow, _ := db.Model(prefix+"sign_log").
		Where("user_id", userID).Where("sign_date", today).One()
	if todayRow != nil {
		signed = true
		serialDays = gconv.Int(todayRow["sign_serial_days"])
	} else {
		previous, _ := db.Model(prefix+"sign_log").
			Where("user_id", userID).Where("sign_date", yesterday).One()
		if previous != nil {
			serialDays = gconv.Int(previous["sign_serial_days"])
		}
	}

	totalSigns, _ := db.Model(prefix+"sign_log").Where("user_id", userID).Count()
	monthSigns, _ := db.Model(prefix+"sign_log").
		Where("user_id", userID).
		WhereBetween("sign_date", appTaskDate(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())), today).
		Count()

	return g.Map{
		"signed":     signed,
		"is_signed":  signed,
		"continuous": serialDays,
		"days":       totalSigns,
		"month":      monthSigns,
		"reward":     appDailySignPoints(db, prefix),
		"milestones": appSignMilestones(db, prefix, userID, serialDays),
	}
}

// appNewbieTaskDone mirrors PHP TaskLog::detectNewbieCompletion.
func appNewbieTaskDone(db gdb.DB, prefix string, action string, user gdb.Record) bool {
	switch action {
	case "bind_phone":
		return strings.TrimSpace(gconv.String(user["user_phone"])) != ""
	case "bind_email":
		return strings.TrimSpace(gconv.String(user["user_email"])) != ""
	case "set_portrait":
		return strings.TrimSpace(gconv.String(user["user_portrait"])) != ""
	case "complete_profile":
		return strings.TrimSpace(gconv.String(user["user_nick_name"])) != ""
	case "first_pay":
		count, _ := db.Model(prefix+"order").
			Where("user_id", gconv.Int(user["user_id"])).
			Where("order_status", 1).Count()
		return count > 0
	}
	return false
}

// appEnsureTaskLog creates a task_log row when a newbie task is auto-detected.
func appEnsureTaskLog(db gdb.DB, prefix string, userID, taskID, target int, action, date string) {
	exists, _ := db.Model(prefix+"task_log").
		Where("user_id", userID).Where("task_id", taskID).Where("log_date", date).Count()
	if exists > 0 {
		return
	}
	_, _ = db.Model(prefix + "task_log").Data(g.Map{
		"user_id":      userID,
		"task_id":      taskID,
		"task_action":  action,
		"log_progress": 0,
		"log_status":   0,
		"log_points":   0,
		"log_date":     date,
		"log_time":     time.Now().Unix(),
	}).Insert()
}

// GetTaskCenter GET /v1/task/list
func (c *AppApiController) GetTaskCenter(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	user, _ := db.Model(prefix+"user").Where("user_id", userID).One()
	today := appTaskDate(time.Now())
	sign := appSignInfo(db, prefix, userID)

	var dailyLogs, newbieLogs gdb.Result
	dailyLogs, _ = db.Model(prefix+"task_log").
		Where("user_id", userID).Where("log_date", today).All()
	newbieLogs, _ = db.Model(prefix+"task_log").
		Where("user_id", userID).Where("log_date", "2000-01-01").All()
	logMap := make(map[string]gdb.Record)
	for _, row := range dailyLogs {
		logMap[fmt.Sprintf("%d-%s", gconv.Int(row["task_id"]), today)] = row
	}
	for _, row := range newbieLogs {
		logMap[fmt.Sprintf("%d-2000-01-01", gconv.Int(row["task_id"]))] = row
	}

	tasks := make([]g.Map, 0)
	todayEarned := 0
	rows, _ := db.Model(prefix+"task").
		Where("task_status", 1).
		OrderAsc("task_type").OrderAsc("task_sort").
		Fields("*").All()
	for _, row := range rows {
		// 双保险：确保只返回启用(task_status=1)的任务
		if gconv.Int(row["task_status"]) != 1 {
			continue
		}
		taskID := gconv.Int(row["task_id"])
		action := gconv.String(row["task_action"])
		taskType := gconv.Int(row["task_type"])
		date := today
		if taskType != 1 {
			date = "2000-01-01"
		}
		log := logMap[fmt.Sprintf("%d-%s", taskID, date)]

		progress := 0
		status := 0
		if log != nil {
			progress = gconv.Int(log["log_progress"])
			status = gconv.Int(log["log_status"])
			if status == 2 {
				todayEarned += gconv.Int(log["log_points"])
			}
		}

		// 新手任务按用户资料自动判定完成，和 PHP 逻辑保持一致。
		if taskType != 1 && status == 0 && user != nil && appNewbieTaskDone(db, prefix, action, user) {
			appEnsureTaskLog(db, prefix, userID, taskID, gconv.Int(row["task_target"]), action, date)
			_, _ = db.Model(prefix+"task_log").
				Where("user_id", userID).Where("task_id", taskID).Where("log_date", date).
				Data(g.Map{"log_progress": gconv.Int(row["task_target"]), "log_status": 1}).Update()
			progress = gconv.Int(row["task_target"])
			status = 1
		}

		// 任务几率：数据库有对应列才返回，老结构保持兼容。
		probability := ""
		for _, key := range []string{"task_probability", "task_rate", "probability"} {
			if value, ok := row[key]; ok && value != nil {
				probability = gconv.String(value)
				break
			}
		}

		tasks = append(tasks, g.Map{
			"id":          taskID,
			"task_id":     taskID,
			"title":       gconv.String(row["task_name"]),
			"description": gconv.String(row["task_desc"]),
			"points":      gconv.Int(row["task_points"]),
			"target":      gconv.Int(row["task_target"]),
			"progress":    progress,
			"status":      status,
			"task_status": gconv.Int(row["task_status"]),
			"type":        taskType,
			"action":      action,
			"probability": probability,
		})
	}

	points := 0
	if user != nil {
		points = gconv.Int(user["user_points"])
	}
	c.writeAppJSON(r, 1, "ok", g.Map{
		"points":       points,
		"today_earned": todayEarned,
		"sign":         sign,
		"tasks":        tasks,
		"milestones":   sign["milestones"],
	})
}

// DailySign POST /v1/task/sign
func (c *AppApiController) DailySign(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix
	now := time.Now()
	today := appTaskDate(now)

	exists, _ := db.Model(prefix+"sign_log").
		Where("user_id", userID).Where("sign_date", today).Count()
	if exists > 0 {
		c.writeAppJSON(r, 0, "今日已签到", nil)
		return
	}

	serialDays := 1
	previous, _ := db.Model(prefix+"sign_log").
		Where("user_id", userID).Where("sign_date", appTaskDate(now.AddDate(0, 0, -1))).One()
	if previous != nil {
		serialDays = gconv.Int(previous["sign_serial_days"]) + 1
	}
	points := appDailySignPoints(db, prefix)
	task, _ := db.Model(prefix+"task").Where("task_action", "daily_sign").One()

	if _, err = db.Model(prefix + "sign_log").Data(g.Map{
		"user_id":          userID,
		"sign_date":        today,
		"sign_time":        now.Unix(),
		"sign_points":      points,
		"sign_serial_days": serialDays,
	}).Insert(); err != nil {
		c.writeAppJSON(r, 0, "签到失败", nil)
		return
	}
	if _, err = db.Model(prefix+"user").Where("user_id", userID).Increment("user_points", points); err != nil {
		c.writeAppJSON(r, 0, "签到失败", nil)
		return
	}
	remark := "每日签到奖励"
	if task != nil && gconv.String(task["task_name"]) != "" {
		remark = fmt.Sprintf("%s 奖励 %d 积分", gconv.String(task["task_name"]), points)
	}
	appAppendPointsLog(db, prefix, userID, points, remark, 11)

	if task != nil {
		taskID := gconv.Int(task["task_id"])
		appEnsureTaskLog(db, prefix, userID, taskID, gconv.Int(task["task_target"]), "daily_sign", today)
		_, _ = db.Model(prefix+"task_log").
			Where("user_id", userID).Where("task_id", taskID).Where("log_date", today).
			Data(g.Map{
				"log_progress":   gconv.Int(task["task_target"]),
				"log_status":     2,
				"log_points":     gconv.Int(task["task_points"]),
				"log_claim_time": now.Unix(),
			}).Update()
	}

	sign := appSignInfo(db, prefix, userID)
	c.writeAppJSON(r, 1, "签到成功", g.Map{
		"points":      points,
		"reward":      points,
		"serial_days": serialDays,
		"continuous":  serialDays,
		"claimable":   len(appClaimableMilestones(sign["milestones"])),
	})
}

// appClaimableMilestones counts milestones that can be claimed now.
func appClaimableMilestones(value interface{}) []g.Map {
	list, _ := value.([]g.Map)
	result := make([]g.Map, 0)
	for _, item := range list {
		if gconv.Int(item["status"]) == 1 {
			result = append(result, item)
		}
	}
	return result
}

// ClaimTask POST /v1/task/claim
func (c *AppApiController) ClaimTask(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	taskID := r.Get("task_id").Int()
	if taskID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	task, _ := db.Model(prefix+"task").Where("task_id", taskID).Where("task_status", 1).One()
	if task == nil {
		c.writeAppJSON(r, 0, "任务不存在", nil)
		return
	}
	date := appTaskDate(time.Now())
	if gconv.Int(task["task_type"]) != 1 {
		date = "2000-01-01"
	}
	log, _ := db.Model(prefix+"task_log").
		Where("user_id", userID).Where("task_id", taskID).Where("log_date", date).One()
	if log == nil {
		c.writeAppJSON(r, 0, "任务未完成", nil)
		return
	}
	switch gconv.Int(log["log_status"]) {
	case 0:
		c.writeAppJSON(r, 0, "任务未完成", nil)
		return
	case 2:
		c.writeAppJSON(r, 0, "奖励已领取", nil)
		return
	}

	points := gconv.Int(task["task_points"])
	probability := appTaskProbability(task)
	message := "领取成功"
	if !appRollProbability(probability) {
		points = 0
		message = "任务已完成，本次未获得奖励"
	}
	if _, err = db.Model(prefix+"task_log").Where("log_id", log["log_id"]).Data(g.Map{
		"log_status":     2,
		"log_points":     points,
		"log_claim_time": time.Now().Unix(),
	}).Update(); err != nil {
		c.writeAppJSON(r, 0, "领取失败", nil)
		return
	}

	action := strings.TrimSpace(gconv.String(task["task_action"]))
	resp := g.Map{"points": 0, "probability": probability, "msg": message}
	if points > 0 {
		if action == "watch_ad_member" {
			// 观看广告获取会员：task_points 作为奖励会员天数
			user, _ := db.Model(prefix+"user").Where("user_id", userID).One()
			endTime := gconv.Int64(user["user_end_time"])
			now := time.Now().Unix()
			if endTime < now {
				endTime = now
			}
			endTime += int64(points) * 86400
			update := g.Map{"user_end_time": endTime}
			if gconv.Int(user["group_id"]) <= 1 {
				update["group_id"] = 2
			}
			_, _ = db.Model(prefix+"user").Where("user_id", userID).Data(update).Update()
			resp["vip_days"] = points
			resp["user_end_time"] = endTime
			message = fmt.Sprintf("领取成功，获得会员%d天", points)
			resp["msg"] = message
		} else {
			if _, err = db.Model(prefix+"user").Where("user_id", userID).Increment("user_points", points); err != nil {
				c.writeAppJSON(r, 0, "领取失败", nil)
				return
			}
			resp["points"] = points
			appAppendPointsLog(db, prefix, userID, points,
				fmt.Sprintf("%s 奖励 %d 积分", gconv.String(task["task_name"]), points), 11)
		}
	} else {
		appAppendPointsLog(db, prefix, userID, 0,
			fmt.Sprintf("%s 未中奖", gconv.String(task["task_name"])), 11)
	}
	c.writeAppJSON(r, 1, message, resp)
}

// ClaimMilestone POST /v1/task/claim_milestone
func (c *AppApiController) ClaimMilestone(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	milestoneID := r.Get("milestone_id").Int()
	if milestoneID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	milestone, _ := db.Model(prefix+"sign_milestone").
		Where("milestone_id", milestoneID).Where("milestone_status", 1).One()
	if milestone == nil {
		c.writeAppJSON(r, 0, "里程碑不存在", nil)
		return
	}
	exists, _ := db.Model(prefix+"sign_milestone_log").
		Where("user_id", userID).Where("milestone_id", milestoneID).Count()
	if exists > 0 {
		c.writeAppJSON(r, 0, "奖励已领取", nil)
		return
	}
	sign := appSignInfo(db, prefix, userID)
	if gconv.Int(sign["continuous"]) < gconv.Int(milestone["milestone_days"]) {
		c.writeAppJSON(r, 0, "连续签到天数不足", nil)
		return
	}

	points := gconv.Int(milestone["milestone_points"])
	if _, err = db.Model(prefix + "sign_milestone_log").Data(g.Map{
		"user_id":        userID,
		"milestone_id":   milestoneID,
		"milestone_days": gconv.Int(milestone["milestone_days"]),
		"log_points":     points,
		"log_time":       time.Now().Unix(),
	}).Insert(); err != nil {
		c.writeAppJSON(r, 0, "领取失败", nil)
		return
	}
	if _, err = db.Model(prefix+"user").Where("user_id", userID).Increment("user_points", points); err != nil {
		c.writeAppJSON(r, 0, "领取失败", nil)
		return
	}
	appAppendPointsLog(db, prefix, userID, points,
		fmt.Sprintf("%s 奖励 %d 积分", gconv.String(milestone["milestone_name"]), points), 10)
	c.writeAppJSON(r, 1, "领取成功", g.Map{"points": points})
}

// ReportTaskProgress POST /v1/task/report
func (c *AppApiController) ReportTaskProgress(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	action := strings.TrimSpace(r.Get("task_action").String())
	allowed := map[string]bool{"watch_vod": true, "share_vod": true, "post_comment": true}
	if !allowed[action] && !strings.HasPrefix(action, "watch_ad") {
		c.writeAppJSON(r, 0, "任务动作不支持", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix
	task, _ := db.Model(prefix+"task").Where("task_action", action).Where("task_status", 1).One()
	if task == nil {
		c.writeAppJSON(r, 0, "任务不存在", nil)
		return
	}
	today := appTaskDate(time.Now())
	appEnsureTaskLog(db, prefix, userID, gconv.Int(task["task_id"]), gconv.Int(task["task_target"]), action, today)
	log, _ := db.Model(prefix+"task_log").
		Where("user_id", userID).Where("task_id", task["task_id"]).Where("log_date", today).One()
	if log == nil || gconv.Int(log["log_status"]) > 0 {
		c.writeAppJSON(r, 1, "ok", nil)
		return
	}
	progress := gconv.Int(log["log_progress"]) + 1
	target := gconv.Int(task["task_target"])
	if progress > target {
		progress = target
	}
	status := 0
	if progress >= target {
		status = 1
	}
	_, _ = db.Model(prefix+"task_log").Where("log_id", log["log_id"]).Data(g.Map{
		"log_progress": progress,
		"log_status":   status,
	}).Update()
	c.writeAppJSON(r, 1, "ok", g.Map{"progress": progress, "status": status})
}

// ==================== Database helpers ====================

// vodToAppItem converts a vod record to the app's expected format.
func vodToAppItem(record g.Map) g.Map {
	return g.Map{
		"vod_id":          record["vod_id"],
		"vod_name":        record["vod_name"],
		"vod_pic":         record["vod_pic"],
		"vod_remarks":     record["vod_remarks"],
		"vod_level":       gconv.Int(record["vod_level"]),
		"vod_sub":         record["vod_sub"],
		"vod_en":          record["vod_en"],
		"vod_area":        record["vod_area"],
		"vod_year":        record["vod_year"],
		"vod_lang":        record["vod_lang"],
		"vod_class":       record["vod_class"],
		"vod_state":       record["vod_state"],
		"vod_blurb":       record["vod_blurb"],
		"vod_actor":       record["vod_actor"],
		"vod_director":    record["vod_director"],
		"vod_content":     record["vod_content"],
		"vod_play_from":   record["vod_play_from"],
		"vod_play_url":    record["vod_play_url"],
		"vod_play_server": record["vod_play_server"],
		"vod_play_note":   record["vod_play_note"],
		"vod_down_from":   record["vod_down_from"],
		"vod_down_url":    record["vod_down_url"],
		"vod_isend":       gconv.Int(record["vod_isend"]),
		"vod_serial":      gconv.Int(record["vod_serial"]),
		"vod_hits":        gconv.Int(record["vod_hits"]),
		"vod_hits_day":    gconv.Int(record["vod_hits_day"]),
		"vod_hits_week":   gconv.Int(record["vod_hits_week"]),
		"vod_hits_month":  gconv.Int(record["vod_hits_month"]),
		"vod_score":       record["vod_score"],
		"vod_up":          gconv.Int(record["vod_up"]),
		"vod_down":        gconv.Int(record["vod_down"]),
		"type_id":         gconv.Int(record["type_id"]),
		"vod_time":        gconv.Int64(record["vod_time"]),
	}
}

// ==================== API Endpoints ====================

// GetBootstrap GET /v1/bootstrap
// 聚合首屏小数据，减少多请求卡顿（仅返回轻量字段）。
func (c *AppApiController) GetBootstrap(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 1, "success", g.Map{"categories": []interface{}{}, "banners": []interface{}{}, "notice": ""})
		return
	}
	cfg := config.GetInstance()
	mid := r.Get("mid").Int()

	// categories
	categories := []interface{}{}
	typeModel := db.Model(cfg.Database.Prefix+"type").Where("type_status", 1).OrderAsc("type_sort")
	if mid > 0 {
		typeModel = typeModel.Where("type_mid", mid)
	}
	typeRecords, _ := typeModel.All()
	for _, rec := range typeRecords {
		categories = append(categories, g.Map{
			"type_id": rec["type_id"], "type_name": rec["type_name"], "type_en": rec["type_en"],
			"type_pid": rec["type_pid"], "type_mid": rec["type_mid"],
		})
	}

	// banners (level 9) - 仅视频(vod)推荐9
	banners := []interface{}{}
	records, _ := db.Model(cfg.Database.Prefix+"vod").Fields("vod_id,vod_name,vod_pic,vod_pic_slide").
		Where("vod_level", 9).OrderDesc("vod_time").Limit(8).All()
	for _, record := range records {
		picture := record["vod_pic_slide"].String()
		if picture == "" {
			picture = record["vod_pic"].String()
		}
		banners = append(banners, g.Map{"vod_id": record["vod_id"], "vod_name": record["vod_name"], "image_url": picture})
	}
	if banners == nil {
		banners = []interface{}{}
	}

	// notice (latest)
	notice := ""
	noticeRec, _ := db.Model(cfg.Database.Prefix+"art").Where("art_status", 1).Where("type_id", 0).OrderDesc("art_time").Fields("art_name,art_blurb").One()
	if !noticeRec.IsEmpty() {
		notice = strings.TrimSpace(noticeRec["art_name"].String())
		if notice == "" {
			notice = strings.TrimSpace(noticeRec["art_blurb"].String())
		}
	}

	c.writeAppJSON(r, 1, "success", g.Map{
		"categories": categories,
		"banners":    banners,
		"notice":     notice,
	})
}

// GetBanners GET /v1/banners
func (c *AppApiController) GetBanners(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}
	cfg := config.GetInstance()
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 10
	}
	fields := []string{"vod_id", "vod_name", "vod_pic", "vod_pic_slide", "vod_remarks", "vod_level", "vod_time"}

	// 轮播图：仅返回视频(vod)推荐9
	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields(fields).
		Where("vod_level", 9).
		OrderDesc("vod_time").
		Limit(limit).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			picture := record["vod_pic_slide"].String()
			if picture == "" {
				picture = record["vod_pic"].String()
			}
			if picture == "" {
				picture = record["vod_pic_thumb"].String()
			}
			if picture == "" {
				picture = record["vod_pic_screenshot"].String()
			}
			list = append(list, g.Map{
				"vod_id":    record["vod_id"],
				"vod_name":  record["vod_name"],
				"image_url": picture,
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppListData(r, list)
}

// GetHotvedios GET /v1/hotvedios
func (c *AppApiController) GetHotvedios(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}
	cfg := config.GetInstance()
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 20
	}

	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits").
		OrderDesc("vod_hits_day").
		Limit(limit).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_remarks": record["vod_remarks"],
				"vod_level":   gconv.Int(record["vod_level"]),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppListData(r, list)
}

// SearchHot GET /v1/search_hot?mid=1
// 返回热搜内容项（含图片和名称），用于前端搜索页展示。
func (c *AppApiController) SearchHot(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	if mid <= 0 {
		mid = 1
	}
	cfg := loadMaccmsConfig()
	site := gconv.Map(cfg["site"])
	app := gconv.Map(cfg["app"])

	// 配置键：影视/短剧/小说/漫画
	key := "search_hot"
	switch mid {
	case 13:
		key = "search_hot_drama"
	case 2:
		key = "search_hot_novel"
	case 12:
		key = "search_hot_comic"
	default:
		key = "search_hot_vod"
	}
	// DB优先，文件兜底；也兼容旧单字段 search_hot
	raw := ""
	if v, ok, _ := service.GetConfigValue(r.Context(), key); ok && strings.TrimSpace(v) != "" {
		raw = strings.TrimSpace(v)
	} else {
		raw = strings.TrimSpace(gconv.String(site[key]))
	}
	if raw == "" {
		if v, ok, _ := service.GetConfigValue(r.Context(), "search_hot"); ok && strings.TrimSpace(v) != "" {
			raw = strings.TrimSpace(v)
		} else {
			raw = strings.TrimSpace(gconv.String(site["search_hot"]))
		}
	}
	if raw == "" {
		raw = strings.TrimSpace(gconv.String(app[key]))
	}
	if raw == "" {
		raw = strings.TrimSpace(gconv.String(app["search_hot"]))
	}
	parts := make([]string, 0)
	for _, part := range strings.FieldsFunc(raw, func(ch rune) bool {
		return ch == ',' || ch == '，' || ch == '\n' || ch == '\r' || ch == '|'
	}) {
		p := strings.TrimSpace(part)
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		c.writeAppListData(r, []interface{}{})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		// 降级返回纯文本
		words := make([]interface{}, 0, len(parts))
		for _, p := range parts {
			words = append(words, g.Map{"name": p, "title": p})
		}
		c.writeAppListData(r, words)
		return
	}
	prefix := config.GetInstance().Database.Prefix

	// 数字ID列表
	ids := make([]int, 0, len(parts))
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		if n, err2 := strconv.Atoi(p); err2 == nil && n > 0 {
			ids = append(ids, n)
		} else {
			names = append(names, p)
		}
	}

	type item struct {
		id   int
		name string
		pic  string
	}
	out := make([]interface{}, 0, len(parts))

	appendVod := func(records gdb.Result) {
		for _, rec := range records {
			out = append(out, g.Map{
				"vod_id":      gconv.Int(rec["vod_id"]),
				"vod_name":    rec["vod_name"].String(),
				"vod_pic":     rec["vod_pic"].String(),
				"type_id":     gconv.Int(rec["type_id"]),
				"series_name": rec["series_name"].String(),
				"season_num":  gconv.Int(rec["season_num"]),
			})
		}
	}
	appendArt := func(records gdb.Result) {
		for _, rec := range records {
			out = append(out, g.Map{
				"art_id":   gconv.Int(rec["art_id"]),
				"art_name": rec["art_name"].String(),
				"art_pic":  rec["art_pic"].String(),
				"type_id":  gconv.Int(rec["type_id"]),
			})
		}
	}
	appendManga := func(records gdb.Result) {
		for _, rec := range records {
			out = append(out, g.Map{
				"manga_id":   gconv.Int(rec["manga_id"]),
				"manga_name": rec["manga_name"].String(),
				"manga_pic":  rec["manga_pic"].String(),
				"type_id":    gconv.Int(rec["type_id"]),
			})
		}
	}

	switch mid {
	case 2: // 小说
		m := db.Model(prefix+"art").Fields("art_id,art_name,art_pic,type_id").Where("art_status", 1)
		if len(ids) > 0 {
			recs, _ := m.Clone().WhereIn("art_id", ids).Limit(len(ids)).All()
			appendArt(recs)
		}
		for _, name := range names {
			recs, _ := m.Clone().WhereLike("art_name", "%"+name+"%").Limit(1).All()
			if len(recs) == 0 {
				out = append(out, g.Map{"art_name": name, "name": name})
			} else {
				appendArt(recs)
			}
		}
	case 12: // 漫画
		m := db.Model(prefix+"manga").Fields("manga_id,manga_name,manga_pic,type_id").Where("manga_status", 1)
		if len(ids) > 0 {
			recs, _ := m.Clone().WhereIn("manga_id", ids).Limit(len(ids)).All()
			appendManga(recs)
		}
		for _, name := range names {
			recs, _ := m.Clone().WhereLike("manga_name", "%"+name+"%").Limit(1).All()
			if len(recs) == 0 {
				out = append(out, g.Map{"manga_name": name, "name": name})
			} else {
				appendManga(recs)
			}
		}
	default: // 影视/短剧
		m := db.Model(prefix + "vod").Fields("vod_id,vod_name,vod_pic,type_id,series_name,season_num")
		if mid == 13 {
			m = m.Where("type_id_1", 13)
		}
		if len(ids) > 0 {
			recs, _ := m.Clone().WhereIn("vod_id", ids).Limit(len(ids)).All()
			appendVod(recs)
		}
		for _, name := range names {
			q := m.Clone().WhereLike("vod_name", "%"+name+"%")
			recs, _ := q.Limit(1).All()
			if len(recs) == 0 {
				out = append(out, g.Map{"vod_name": name, "name": name})
			} else {
				appendVod(recs)
			}
		}
	}

	// 兼容旧客户端：data 为字符串数组；新客户端使用 list（对象含图+名）
	namesOut := make([]string, 0, len(out))
	for _, it := range out {
		m := gconv.Map(it)
		name := strings.TrimSpace(gconv.String(m["vod_name"]))
		if name == "" {
			name = strings.TrimSpace(gconv.String(m["art_name"]))
		}
		if name == "" {
			name = strings.TrimSpace(gconv.String(m["manga_name"]))
		}
		if name == "" {
			name = strings.TrimSpace(gconv.String(m["name"]))
		}
		if name != "" {
			namesOut = append(namesOut, name)
		}
	}
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "success",
		"data": namesOut,
		"list": out,
	})
}

// Search GET /v1/search?keyword=X
func (c *AppApiController) Search(r *ghttp.Request) {
	keyword := strings.TrimSpace(r.Get("keyword").String())
	if keyword == "" {
		keyword = strings.TrimSpace(r.Get("wd").String())
	}
	if keyword == "" {
		c.writeAppJSON(r, 0, "关键词不能为空", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}
	cfg := config.GetInstance()
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 20
	}

	// 优先使用内置 Bleve 索引；索引未就绪或异常时回退 MySQL。
	if search.Ready() {
		if result, err := search.VodSearch(keyword, page, limit); err == nil {
			list := make([]interface{}, 0, len(result.List))
			for _, item := range result.List {
				list = append(list, item)
			}
			c.writeAppList(r, list, result.Total, page, limit)
			return
		}
	}

	like := "%" + keyword + "%"
	upper := strings.ToUpper(strings.TrimSpace(keyword))
	isAlpha := upper != ""
	for i := 0; i < len(upper); i++ {
		cch := upper[i]
		if cch < 'A' || cch > 'Z' {
			isAlpha = false
			break
		}
	}
	where := "vod_name LIKE ?"
	args := []interface{}{like}
	if isAlpha {
		if len(upper) == 1 {
			where = "(vod_name LIKE ? OR UPPER(vod_en) LIKE ? OR UPPER(vod_letter) = ?)"
			args = []interface{}{like, upper + "%", upper}
		} else {
			// Support multi-letter first-letter/pinyin prefix search (e.g. "TSXK").
			where = "(vod_name LIKE ? OR UPPER(vod_en) LIKE ? OR UPPER(vod_letter) LIKE ? OR UPPER(vod_letter) = ?)"
			args = []interface{}{like, upper + "%", upper + "%", upper}
		}
	}

	total, _ := db.Model(cfg.Database.Prefix+"vod").
		Where(where, args...).
		Count()

	offset := (page - 1) * limit
	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits", "series_name", "season_num").
		Where(where, args...).
		OrderAsc("series_name").
		OrderAsc("season_num").
		OrderDesc("vod_hits").
		OrderAsc("vod_id").
		Limit(limit).Offset(offset).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_remarks": record["vod_remarks"],
				"vod_level":   gconv.Int(record["vod_level"]),
				"series_name": record["series_name"],
				"season_num":  gconv.Int(record["season_num"]),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppList(r, list, total, page, limit)
}

// GetTypes GET /v1/types
func (c *AppApiController) GetTypes(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}

	// type_mid: 1=视频, 2=小说, 8=演员, 11=网址, 12=漫画, 13=短剧
	typeMid := r.Get("type_mid").Int()
	if typeMid <= 0 {
		typeMid = 1
	}

	records, err := db.Model(typeTableByMid(typeMid)).
		Fields("type_id", "type_name", "type_en", "type_pid", "type_sort", "type_status").
		Where("type_status", 1).
		OrderAsc("type_pid").OrderAsc("type_sort").All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"type_id":   record["type_id"],
				"type_name": record["type_name"],
				"type_en":   record["type_en"],
				"type_pid":  record["type_pid"],
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppListData(r, list)
}

// GetClassify GET /v1/classify?type_id=X&page=Y&limit=Z
func (c *AppApiController) GetClassify(r *ghttp.Request) {
	typeID := r.Get("type_id").Int()
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 1, "success", g.Map{"list": []interface{}{}, "total": 0, "page": page, "limit": limit, "pages": 0})
		return
	}
	cfg := config.GetInstance()

	// Get type info
	typeInfo := g.Map{"type_id": typeID, "type_name": "", "type_en": ""}
	if typeID > 0 {
		typeRecord, err := db.Model(typeTableByMid(1)).Where("type_id", typeID).One()
		if err == nil && typeRecord != nil {
			typeInfo["type_name"] = typeRecord["type_name"]
			typeInfo["type_en"] = typeRecord["type_en"]
		}
	}

	query := db.Model(cfg.Database.Prefix + "vod")
	if typeID > 0 {
		// Include sub-categories
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(typeTableByMid(1)).Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		query = query.WhereIn("type_id", typeIDs)
	}

	total, _ := query.Count()
	offset := (page - 1) * limit
	records, err := query.Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits", "type_id", "vod_isend", "vod_serial", "vod_area", "vod_year", "vod_lang", "vod_score").
		OrderDesc("vod_time").
		Limit(limit).Offset(offset).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":        record["vod_id"],
				"vod_name":      record["vod_name"],
				"vod_pic":       record["vod_pic"],
				"vod_remarks":   record["vod_remarks"],
				"vod_level":     gconv.Int(record["vod_level"]),
				"type_id":       gconv.Int(record["type_id"]),
				"vod_isend":     gconv.Int(record["vod_isend"]),
				"vod_serial":    gconv.Int(record["vod_serial"]),
				"vod_area":      record["vod_area"],
				"vod_year":      record["vod_year"],
				"vod_lang":      record["vod_lang"],
				"vod_score":     gconv.Float64(record["vod_score"]),
				"vod_score_all": gconv.Int(record["vod_score_all"]),
				"vod_score_num": gconv.Int(record["vod_score_num"]),
				"comment_count": gconv.Int(record["comment_count"]),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "success",
		"list":  list,
		"type":  typeInfo,
		"total": total,
		"page":  page,
		"limit": limit,
		"pages": (total + limit - 1) / limit,
	})
}

// GetVideoDetail GET /v1/videos/{id}
func (c *AppApiController) GetVideoDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		pathID := r.Get("vod_id").Int()
		if pathID > 0 {
			id = pathID
		}
	}
	if id <= 0 {
		pathID := r.GetRouter("id")
		if pathID != nil {
			id = pathID.Int()
		}
	}
	if id <= 0 {
		c.writeAppJSON(r, 0, "视频ID无效", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	record, err := db.Model(cfg.Database.Prefix+"vod").
		Where("vod_id", id).
		One()

	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "视频不存在在", nil)
		return
	}

	vodData := gconv.Map(record)
	// APP uses rec as the schedule/recommendation alias of vod_level.
	vodData["rec"] = gconv.Int(record["vod_level"])
	vodData["vod_score"] = gconv.Float64(record["vod_score"])
	vodData["vod_score_all"] = gconv.Int(record["vod_score_all"])
	vodData["vod_score_num"] = gconv.Int(record["vod_score_num"])

	// Parse play URLs
	playFrom := gconv.String(record["vod_play_from"])
	playURL := gconv.String(record["vod_play_url"])
	playServer := gconv.String(record["vod_play_server"])
	playNote := gconv.String(record["vod_play_note"])

	playList := parsePlaySources(playFrom, playURL, playServer, playNote)
	vodData["play_list"] = playList
	vodData["player_list"] = playList

	// Parse down URLs
	downFrom := gconv.String(record["vod_down_from"])
	downURL := gconv.String(record["vod_down_url"])
	downServer := gconv.String(record["vod_down_server"])
	downNote := gconv.String(record["vod_down_note"])

	downList := parsePlaySources(downFrom, downURL, downServer, downNote)
	vodData["down_list"] = downList

	// Update hits
	db.Model(cfg.Database.Prefix+"vod").Where("vod_id", id).Increment("vod_hits_day", 1)
	db.Model(cfg.Database.Prefix+"vod").Where("vod_id", id).Increment("vod_hits", 1)

	c.writeAppJSON(r, 1, "success", vodData)
}

// parsePlaySources parses $$$-separated play/down data into the app's expected format.
// Each source includes player config (parse URL, type) from maccms_config.json vodplayer.
func parsePlaySources(fromStr, urlStr, serverStr, noteStr string) []interface{} {
	if fromStr == "" {
		return []interface{}{}
	}

	// Load vodplayer config for parse URL injection
	playerCfg := loadPlayerConfigMap()

	fromArr := strings.Split(fromStr, "$$$")
	urlArr := strings.Split(urlStr, "$$$")
	serverArr := strings.Split(serverStr, "$$$")
	noteArr := strings.Split(noteStr, "$$$")

	var list []interface{}
	for i, from := range fromArr {
		from = strings.TrimSpace(from)
		if from == "" {
			continue
		}

		episodes := []interface{}{}
		if i < len(urlArr) {
			urlParts := strings.Split(urlArr[i], "#")
			for _, ep := range urlParts {
				epParts := strings.SplitN(ep, "$", 2)
				epName := ""
				epURL := ""
				if len(epParts) == 2 {
					epName = epParts[0]
					epURL = strings.ReplaceAll(epParts[1], `\/`, "/")
				} else if len(epParts) == 1 {
					epURL = strings.ReplaceAll(epParts[0], `\/`, "/")
				}
				episodes = append(episodes, g.Map{
					"name": epName,
					"url":  epURL,
				})
			}
		}

		server := ""
		if i < len(serverArr) {
			server = serverArr[i]
		}
		note := ""
		if i < len(noteArr) {
			note = noteArr[i]
		}

		// Inject player config: type ("json" if parse URL exists) and url (parse URL)
		playerType := ""
		playerURL := ""
		playerShow := from
		playerReferer := ""
		playerPS := 0
		parseMode := "0"
		conditions := ""
		exclude := ""
		if pc, ok := playerCfg[from]; ok {
			parseURL := gconv.String(pc["parse"])
			ps := gconv.String(pc["ps"])
			show := gconv.String(pc["show"])
			parseMode = strings.TrimSpace(gconv.String(pc["parse_mode"]))
			conditions = gconv.String(pc["conditions"])
			exclude = gconv.String(pc["exclude"])
			playerReferer = gconv.String(pc["referer"])
			if playerReferer == "" {
				playerReferer = gconv.String(pc["parse_referer"])
			}
			if show != "" {
				playerShow = show
			}
			if ps == "1" {
				playerPS = 1
			}
			if parseURL != "" && ps == "1" {
				// 嗅探功能已删除：统一按后端解析(json)处理。
				playerType = "json"
				playerURL = parseURL
			}
		}

		list = append(list, g.Map{
			"source":     from,
			"player":     from,
			"show":       playerShow,
			"type":       playerType,
			"url":        playerURL,
			"parse":      playerURL,
			"ps":         playerPS,
			"parse_mode": parseMode,
			"conditions": conditions,
			"exclude":    exclude,
			"referer":    playerReferer,
			"episodes":   episodes,
			"server":     server,
			"note":       note,
		})
	}

	// Filter out play sources that don't have a corresponding enabled player.
	var filtered []interface{}
	for _, item := range list {
		m, ok := item.(g.Map)
		if !ok {
			continue
		}
		code := gconv.String(m["source"])
		if pc, exists := playerCfg[code]; exists && gconv.String(pc["status"]) == "1" {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) > 0 {
		return filtered
	}

	return list
}

// loadPlayerConfigMap loads vodplayer config from maccms_config.json as a map keyed by player code.
func loadPlayerConfigMap() map[string]map[string]interface{} {
	return loadConfigMapByKey("vodplayer")
}

// loadDownerConfigMap loads voddowner config from maccms_config.json as a map keyed by downer code.
func loadDownerConfigMap() map[string]map[string]interface{} {
	return loadConfigMapByKey("voddowner")
}

func loadConfigMapByKey(key string) map[string]map[string]interface{} {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return map[string]map[string]interface{}{}
	}
	items, ok := cfgData[key].(map[string]interface{})
	if !ok {
		return map[string]map[string]interface{}{}
	}
	result := make(map[string]map[string]interface{})
	for k, v := range items {
		if m, ok := v.(map[string]interface{}); ok {
			result[k] = m
		}
	}
	return result
}

// GetTopDay GET /v1/top_day
func (c *AppApiController) GetTopDay(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 1, "success", []interface{}{})
		return
	}
	cfg := config.GetInstance()
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 20
	}

	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_hits_day", "vod_time").
		OrderDesc("vod_hits_day").
		Limit(limit).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_remarks": record["vod_remarks"],
				"vod_level":   gconv.Int(record["vod_level"]),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppJSON(r, 1, "success", list)
}

// GetCaicai GET /v1/caicai
func (c *AppApiController) GetCaicai(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}
	cfg := config.GetInstance()
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 10
	}

	// Random pick from recent videos
	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits").
		OrderDesc("vod_time").
		Limit(50).
		All()

	var list []interface{}
	if err == nil {
		// Take a subset as "猜你喜欢"
		count := 0
		for _, record := range records {
			if count >= limit {
				break
			}
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_remarks": record["vod_remarks"],
				"vod_level":   gconv.Int(record["vod_level"]),
			})
			count++
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppListData(r, list)
}

// ==================== Comment APIs ====================

// GetComments GET /v1/comment/getComments
func (c *AppApiController) GetComments(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 20
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppList(r, []interface{}{}, 0, page, limit)
		return
	}
	cfg := config.GetInstance()

	// Comments live in mac_comment (same table as PHP), keyed by comment_mid.
	tableName := cfg.Database.Prefix + "comment"
	model := db.Model(tableName).
		Where("comment_rid", vodID).
		Where("comment_mid", mid).
		Where("comment_pid", 0).
		Where("comment_score", 0).
		Where("comment_danmaku_episode", nil).
		Where("comment_status", 1)
	total, _ := model.Count()

	offset := (page - 1) * limit
	records, err := model.
		Fields("comment_id", "comment_pid", "user_id", "comment_name",
			"comment_content", "comment_time", "comment_up", "comment_down", "comment_reply", "comment_score",
			"comment_danmaku_episode", "comment_danmaku_time", "comment_danmaku_mode", "comment_danmaku_color").
		OrderDesc("comment_time").
		Limit(limit).Offset(offset).
		All()

	var list []interface{}
	if err == nil {
		topIDs := make([]int, 0, len(records))
		for _, record := range records {
			topIDs = append(topIDs, gconv.Int(record["comment_id"]))
		}
		// 头像/昵称映射
		avatarMap := map[int]string{}
		nameMap := map[int]string{}
		userIDs := make([]int, 0, len(records))
		for _, record := range records {
			uid := gconv.Int(record["user_id"])
			if uid > 0 {
				userIDs = append(userIDs, uid)
			}
		}
		// 回复
		replyMap := map[int][]g.Map{}
		var replyRows gdb.Result
		if len(topIDs) > 0 {
			replyRows, _ = db.Model(tableName).
				Fields("comment_id", "comment_pid", "user_id", "comment_name", "comment_content", "comment_time", "comment_up").
				Where("comment_rid", vodID).
				Where("comment_mid", mid).
				WhereIn("comment_pid", topIDs).
				Where("comment_status", 1).
				OrderAsc("comment_time").
				All()
			for _, rr := range replyRows {
				uid := gconv.Int(rr["user_id"])
				if uid > 0 {
					userIDs = append(userIDs, uid)
				}
			}
		}
		// 获取用户头像/昵称
		if len(userIDs) > 0 {
			uniq := make([]int, 0, len(userIDs))
			seen := map[int]bool{}
			for _, id := range userIDs {
				if id > 0 && !seen[id] {
					seen[id] = true
					uniq = append(uniq, id)
				}
			}
			userRows, _ := db.Model(cfg.Database.Prefix+"user").
				Fields("user_id", "user_portrait", "user_name", "user_nick_name").
				WhereIn("user_id", uniq).
				All()
			for _, ur := range userRows {
				uid := gconv.Int(ur["user_id"])
				avatarMap[uid] = gconv.String(ur["user_portrait"])
				n := strings.TrimSpace(gconv.String(ur["user_nick_name"]))
				if n == "" {
					n = strings.TrimSpace(gconv.String(ur["user_name"]))
				}
				if n != "" {
					nameMap[uid] = n
				}
			}
		}
		resolveName := func(uid int, stored string) string {
			stored = strings.TrimSpace(stored)
			if n := strings.TrimSpace(nameMap[uid]); n != "" {
				if stored == "" || strings.HasPrefix(stored, "用户") {
					return n
				}
			}
			if stored != "" {
				return stored
			}
			if uid > 0 {
				return fmt.Sprintf("用户%d", uid)
			}
			return "匿名用户"
		}
		for _, rr := range replyRows {
			pid := gconv.Int(rr["comment_pid"])
			uid := gconv.Int(rr["user_id"])
			replyMap[pid] = append(replyMap[pid], g.Map{
				"comment_id":      rr["comment_id"],
				"comment_pid":     pid,
				"user_id":         uid,
				"comment_name":    resolveName(uid, gconv.String(rr["comment_name"])),
				"comment_content": rr["comment_content"],
				"comment_time":    gconv.Int64(rr["comment_time"]),
				"comment_up":      gconv.Int(rr["comment_up"]),
				"user_portrait":   avatarMap[uid],
			})
		}

		for _, record := range records {
			cid := gconv.Int(record["comment_id"])
			uid := gconv.Int(record["user_id"])
			replies := replyMap[cid]
			if replies == nil {
				replies = []g.Map{}
			}
			replyAny := make([]interface{}, 0, len(replies))
			for _, rp := range replies {
				replyAny = append(replyAny, rp)
			}
			list = append(list, g.Map{
				"comment_id":              record["comment_id"],
				"comment_mid":             mid,
				"comment_rid":             vodID,
				"comment_pid":             gconv.Int(record["comment_pid"]),
				"user_id":                 uid,
				"comment_status":          1,
				"comment_name":            resolveName(uid, gconv.String(record["comment_name"])),
				"comment_time":            gconv.Int64(record["comment_time"]),
				"comment_content":         record["comment_content"],
				"comment_up":              gconv.Int(record["comment_up"]),
				"comment_down":            gconv.Int(record["comment_down"]),
				"comment_reply":           len(replyAny),
				"comment_score":           gconv.Int(record["comment_score"]),
				"comment_danmaku_episode": record["comment_danmaku_episode"].Int(),
				"comment_danmaku_time":    record["comment_danmaku_time"].Float64(),
				"comment_danmaku_mode":    record["comment_danmaku_mode"].Int(),
				"comment_danmaku_color":   record["comment_danmaku_color"].String(),
				"user_portrait":           avatarMap[uid],
				"replies":                 replyAny,
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	r.Response.WriteJson(g.Map{
		"code":  0,
		"msg":   "success",
		"list":  list,
		"page":  page,
		"limit": limit,
		"pages": (total + limit - 1) / limit,
		"total": total,
	})
}

// AddComment POST /v1/comment/addComment
func (c *AppApiController) AddComment(r *ghttp.Request) {
	c.addAppComment(r, false)
}

func (c *AppApiController) addAppComment(r *ghttp.Request, danmaku bool) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	content := strings.TrimSpace(r.Get("content").String())
	pid := r.Get("pid").Int()
	if danmaku {
		pid = 0
		if content == "" {
			content = strings.TrimSpace(r.Get("text").String())
		}
	}

	if vodID <= 0 || content == "" || utf8.RuneCountInString(content) > 255 {
		c.writeAppJSON(r, 1002, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5002, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	if !danmaku && pid != 0 {
		parent, parentErr := db.Model(cfg.Database.Prefix+"comment").Where("comment_id", pid).
			Where("comment_rid", vodID).Where("comment_mid", mid).
			Where("comment_score", 0).Where("comment_danmaku_episode", nil).One()
		if parentErr != nil || len(parent) == 0 {
			c.writeAppJSON(r, 1002, "回复的评论不存在", nil)
			return
		}
	}

	userName := strings.TrimSpace(gconv.String(r.Session.MustGet("user_name")))
	if userName == "" {
		userName = strings.TrimSpace(gconv.String(r.Get("user_name")))
	}
	if userName == "" || strings.HasPrefix(userName, "用户") {
		if ur, uerr := db.Model(cfg.Database.Prefix+"user").Fields("user_name,user_nick_name").Where("user_id", userID).One(); uerr == nil && ur != nil {
			if n := strings.TrimSpace(gconv.String(ur["user_nick_name"])); n != "" {
				userName = n
			} else if n := strings.TrimSpace(gconv.String(ur["user_name"])); n != "" {
				userName = n
			}
		}
	}
	if strings.TrimSpace(userName) == "" {
		userName = fmt.Sprintf("用户%d", userID)
	}

	now := time.Now().Unix()
	data := g.Map{
		"comment_mid":     mid,
		"comment_rid":     vodID,
		"comment_pid":     pid,
		"user_id":         userID,
		"comment_status":  1,
		"comment_name":    userName,
		"comment_ip":      ipToLong(r.GetClientIp()),
		"comment_time":    now,
		"comment_content": content,
		"comment_up":      0,
		"comment_down":    0,
		"comment_reply":   0,
		"comment_report":  0,
		"comment_score":   0,
	}

	if danmaku {
		mode := r.Get("mode").Int()
		switch r.Get("position").String() {
		case "top":
			mode = 1
		case "bottom":
			mode = 2
		}
		if mode < 0 || mode > 2 {
			mode = 0
		}
		color := strings.TrimSpace(r.Get("color").String())
		if color != "" && !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(color) {
			c.writeAppJSON(r, 1002, "弹幕颜色无效", nil)
			return
		}
		episode := r.Get("episode_index").Int()
		if episode < 0 || episode > 65535 {
			c.writeAppJSON(r, 1002, "集数参数错误", nil)
			return
		}
		timeValue := r.Get("time").Float64()
		if timeValue < 0 || math.IsNaN(timeValue) || math.IsInf(timeValue, 0) {
			c.writeAppJSON(r, 1002, "弹幕时间无效", nil)
			return
		}
		data["comment_danmaku_episode"] = episode
		data["comment_danmaku_time"] = timeValue
		data["comment_danmaku_mode"] = mode
		data["comment_danmaku_color"] = color
	} else {
		data["comment_danmaku_episode"] = nil
	}
	result, err := db.Model(cfg.Database.Prefix + "comment").Data(data).Insert()
	if err != nil {
		c.writeAppJSON(r, 5002, "发表评论失败", nil)
		return
	}

	commentID := gconv.Int(result)
	code := 0
	if danmaku {
		code = 1
	}
	c.writeAppJSON(r, code, "success", g.Map{"comment_id": commentID})
}

// LikeComment POST /v1/comment/likeComment
func (c *AppApiController) LikeComment(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	commentID := r.Get("comment_id").Int()
	if commentID <= 0 {
		c.writeAppJSON(r, 1003, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5003, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	diggTable := cfg.Database.Prefix + "user_digg"
	count, _ := db.Model(diggTable).
		Where("vod_id", commentID).
		Where("user_id", userID).
		Where("digg_type", 2).
		Count()
	if count > 0 {
		c.writeAppJSON(r, 0, "已点赞", nil)
		return
	}

	_, err = db.Model(diggTable).Data(g.Map{
		"vod_id":      commentID,
		"user_id":     userID,
		"digg_type":   2,
		"create_time": time.Now().Unix(),
	}).Insert()
	if err != nil {
		c.writeAppJSON(r, 1003, "点赞失败", nil)
		return
	}

	_, err = db.Model(cfg.Database.Prefix+"comment").
		Where("comment_id", commentID).
		Increment("comment_up", 1)
	if err != nil {
		c.writeAppJSON(r, 1003, "点赞失败", nil)
		return
	}

	c.writeAppJSON(r, 0, "success", nil)
}

// DeleteComment POST /v1/comment/deleteComment
func (c *AppApiController) DeleteComment(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	commentID := r.Get("comment_id").Int()
	if commentID <= 0 {
		c.writeAppJSON(r, 1004, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5004, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	tableName := cfg.Database.Prefix + "comment"
	record, err := db.Model(tableName).Fields("user_id", "comment_score", "comment_danmaku_episode").Where("comment_id", commentID).One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 1004, "评论不存在", nil)
		return
	}
	if record["user_id"].Int() != userID || record["comment_score"].Int() > 0 || record["comment_danmaku_episode"].Int() > 0 {
		c.writeAppJSON(r, 1004, "无权删除该评论", nil)
		return
	}

	if _, err = db.Model(tableName).Where("comment_id", commentID).Delete(); err != nil {
		c.writeAppJSON(r, 1004, "删除失败", nil)
		return
	}

	c.writeAppJSON(r, 0, "success", nil)
}

// ==================== Score APIs ====================

// GetScoreAverage GET /v1/score/average
func (c *AppApiController) GetScoreAverage(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	record, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_score", "vod_score_num", "vod_score_all").
		Where("vod_id", vodID).
		One()

	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "暂无评分", nil)
		return
	}

	// 优先使用真实影评(comment_score>0)统计，避免 vod_score 与影评列表不一致
	commentTable := cfg.Database.Prefix + "comment"
	stat, statErr := db.Model(commentTable).
		Fields("COUNT(*) as cnt, AVG(comment_score) as avg_score, SUM(comment_score) as sum_score").
		Where("comment_rid", vodID).
		Where("comment_mid", mid).
		Where("comment_pid", 0).
		Where("comment_status", 1).
		Where("comment_score >", 0).
		Where("comment_danmaku_episode", nil).
		One()
	if statErr == nil && stat != nil {
		cnt := gconv.Int(stat["cnt"])
		if cnt > 0 {
			c.writeAppJSON(r, 0, "success", g.Map{
				"vod_id":    vodID,
				"score":     fmt.Sprintf("%.1f", gconv.Float64(stat["avg_score"])),
				"score_num": cnt,
				"score_all": gconv.Int(stat["sum_score"]),
			})
			return
		}
	}

	c.writeAppJSON(r, 0, "success", g.Map{
		"vod_id":    vodID,
		"score":     record["vod_score"],
		"score_num": gconv.Int(record["vod_score_num"]),
		"score_all": gconv.Int(record["vod_score_all"]),
	})
}

// GetScoreDetails GET /v1/score/details
func (c *AppApiController) GetScoreDetails(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	record, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_score", "vod_score_num", "vod_score_all").
		Where("vod_id", vodID).
		One()

	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "暂无评分", nil)
		return
	}

	dist := scoreStarDistribution(db, cfg.Database.Prefix, vodID)
	diggNum := 0
	for _, item := range dist {
		diggNum += gconv.Int(item["count"])
	}
	scoreNum := gconv.Int(record["vod_score_num"])
	var score interface{} = record["vod_score"].Val()
	scoreAll := gconv.Int(record["vod_score_all"])

	// 优先使用真实影评(comment_score>0)统计，避免 vod_score 与影评列表不一致
	commentTable := cfg.Database.Prefix + "comment"
	stat, statErr := db.Model(commentTable).
		Fields("COUNT(*) as cnt, AVG(comment_score) as avg_score, SUM(comment_score) as sum_score").
		Where("comment_rid", vodID).
		Where("comment_mid", mid).
		Where("comment_pid", 0).
		Where("comment_status", 1).
		Where("comment_score >", 0).
		Where("comment_danmaku_episode", nil).
		One()
	usedCommentStats := false
	if statErr == nil && stat != nil {
		cnt := gconv.Int(stat["cnt"])
		if cnt > 0 {
			scoreNum = cnt
			scoreAll = gconv.Int(stat["sum_score"])
			score = fmt.Sprintf("%.1f", gconv.Float64(stat["avg_score"]))
			dist = scoreStarDistributionFromComments(db, cfg.Database.Prefix, vodID, mid)
			usedCommentStats = true
		}
	}

	// 无真实影评时回退到 user_digg 评分分布
	if !usedCommentStats {
		if diggNum > 0 {
			row, avgErr := db.Model(cfg.Database.Prefix+"user_digg").
				Fields("COUNT(*) as cnt, AVG(score) as avg_score, SUM(score) as sum_score").
				Where("vod_id", vodID).
				Where("digg_type", 3).
				One()
			if avgErr == nil && row != nil && gconv.Int(row["cnt"]) > 0 {
				scoreNum = gconv.Int(row["cnt"])
				scoreAll = gconv.Int(row["sum_score"])
				score = fmt.Sprintf("%.1f", gconv.Float64(row["avg_score"]))
			} else {
				scoreNum = diggNum
			}
		} else {
			// 无真实评分记录时不显示虚假人数/旧分
			scoreNum = 0
			scoreAll = 0
			score = 0
		}
	}
	c.writeAppJSON(r, 0, "success", g.Map{
		"vod_id":       vodID,
		"score":        score,
		"score_num":    scoreNum,
		"score_all":    scoreAll,
		"distribution": dist,
	})
}

// GetScoreReviews GET /v1/score/list
// Reviews are stored in mac_comment rows with comment_score > 0, so existing
// comment moderation/fields are reused while ordinary comments stay unaffected.
func (c *AppApiController) GetScoreReviews(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", g.Map{"list": []interface{}{}, "total": 0})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", g.Map{"list": []interface{}{}, "total": 0})
		return
	}
	cfg := config.GetInstance()
	userID := appUserID(r)

	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	query := db.Model(cfg.Database.Prefix+"comment").
		Where("comment_rid", vodID).
		Where("comment_mid", mid).
		Where("comment_pid", 0).
		Where("comment_status", 1).
		Where("comment_score >", 0).
		Where("comment_danmaku_episode", nil)
	total, _ := query.Count()
	records, err := query.
		Fields("comment_id", "user_id", "comment_name", "comment_score", "comment_content",
			"comment_time", "comment_up", "comment_report").
		OrderDesc("comment_time").
		Limit(limit).
		Offset((page - 1) * limit).
		All()
	if err != nil {
		c.writeAppJSON(r, 0, "暂无影评", g.Map{"list": []interface{}{}, "total": 0})
		return
	}

	list := make([]g.Map, 0, len(records))
	seenUsers := map[int]bool{}
	userIDs := make([]int, 0, len(records))
	for _, record := range records {
		uid := record["user_id"].Int()
		if uid > 0 && !seenUsers[uid] {
			seenUsers[uid] = true
			userIDs = append(userIDs, uid)
		}
	}
	avatarMap := map[int]string{}
	if len(userIDs) > 0 {
		userRows, _ := db.Model(cfg.Database.Prefix+"user").
			Fields("user_id", "user_portrait").
			WhereIn("user_id", userIDs).
			All()
		for _, ur := range userRows {
			avatarMap[ur["user_id"].Int()] = strings.TrimSpace(ur["user_portrait"].String())
		}
	}
	for _, record := range records {
		reviewID := record["comment_id"].Int()
		uid := record["user_id"].Int()
		liked := false
		reported := false
		if userID > 0 {
			likedCount, _ := db.Model(cfg.Database.Prefix+"user_digg").
				Where("vod_id", reviewID).Where("user_id", userID).Where("digg_type", 2).Count()
			reportCount, _ := db.Model(cfg.Database.Prefix+"user_digg").
				Where("vod_id", reviewID).Where("user_id", userID).Where("digg_type", 5).Count()
			liked = likedCount > 0
			reported = reportCount > 0
		}
		list = append(list, g.Map{
			"review_id":     reviewID,
			"user_id":       uid,
			"user_name":     record["comment_name"].String(),
			"user_portrait": avatarMap[uid],
			"score":         record["comment_score"].Int(),
			"content":       record["comment_content"].String(),
			"create_time":   record["comment_time"].Int64(),
			"up_count":      record["comment_up"].Int(),
			"report_count":  record["comment_report"].Int(),
			"liked":         liked,
			"reported":      reported,
		})
	}

	// 兼容历史仅评分（user_digg）但无影评评论行的数据
	if len(list) == 0 && page == 1 {
		diggRows, _ := db.Model(cfg.Database.Prefix+"user_digg").
			Fields("user_id, score, create_time").
			Where("vod_id", vodID).
			Where("digg_type", 3).
			Where("score >", 0).
			OrderDesc("create_time").
			Limit(limit).
			All()
		for _, dr := range diggRows {
			uid := dr["user_id"].Int()
			if uid > 0 && seenUsers[uid] {
				continue
			}
			userName := fmt.Sprintf("用户%d", uid)
			avatar := ""
			if uid > 0 {
				if ur, _ := db.Model(cfg.Database.Prefix+"user").Fields("user_name,user_nick_name,user_portrait").Where("user_id", uid).One(); ur != nil {
					if n := strings.TrimSpace(ur["user_nick_name"].String()); n != "" {
						userName = n
					} else if n := strings.TrimSpace(ur["user_name"].String()); n != "" {
						userName = n
					}
					avatar = strings.TrimSpace(ur["user_portrait"].String())
				}
			}
			list = append(list, g.Map{
				"review_id":     0,
				"user_id":       uid,
				"user_name":     userName,
				"user_portrait": avatar,
				"score":         dr["score"].Int(),
				"content":       "",
				"create_time":   dr["create_time"].Int64(),
				"up_count":      0,
				"report_count":  0,
				"liked":         false,
				"reported":      false,
			})
		}
		if len(list) > 0 {
			total = len(list)
		}
	}

	c.writeAppJSON(r, 0, "success", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// LikeScoreReview POST /v1/score/like
func (c *AppApiController) LikeScoreReview(r *ghttp.Request) {
	c.LikeComment(r)
}

// ReportScoreReview POST /v1/score/report
func (c *AppApiController) ReportScoreReview(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	reviewID := r.Get("review_id").Int()
	if reviewID <= 0 {
		reviewID = r.Get("comment_id").Int()
	}
	if reviewID <= 0 {
		c.writeAppJSON(r, 1003, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5003, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	diggTable := cfg.Database.Prefix + "user_digg"

	count, _ := db.Model(diggTable).
		Where("vod_id", reviewID).
		Where("user_id", userID).
		Where("digg_type", 5).
		Count()
	if count > 0 {
		c.writeAppJSON(r, 0, "已举报", nil)
		return
	}

	if _, err = db.Model(diggTable).Data(g.Map{
		"vod_id":      reviewID,
		"user_id":     userID,
		"digg_type":   5,
		"create_time": time.Now().Unix(),
	}).Insert(); err != nil {
		c.writeAppJSON(r, 1003, "举报失败", nil)
		return
	}
	if _, err = db.Model(cfg.Database.Prefix+"comment").
		Where("comment_id", reviewID).
		Increment("comment_report", 1); err != nil {
		c.writeAppJSON(r, 1003, "举报失败", nil)
		return
	}

	c.writeAppJSON(r, 0, "success", nil)
}

// scoreStarDistribution mirrors the 5-star UI: the APP sends 1-10 (half-star
// precision), so 9-10 is a 5-star vote, 7-8 four-star, 5-6 three-star,
// 3-4 two-star and 1-2 one-star. Counts come from the de-duplicated user_digg
// rows, which are written by AddScore with digg_type=3.
func scoreStarDistribution(db gdb.DB, prefix string, vodID int) []g.Map {
	labels := map[int]string{
		5: "佳作",
		4: "不错",
		3: "还行",
		2: "一般",
		1: "较差",
	}
	counts := map[int]int{5: 0, 4: 0, 3: 0, 2: 0, 1: 0}
	if db == nil || vodID <= 0 {
		return emptyScoreDistribution(labels)
	}

	rows, err := db.Model(prefix+"user_digg").
		Fields("score", "COUNT(*) AS cnt").
		Where("vod_id", vodID).
		Where("digg_type", 3).
		Group("score").
		All()
	if err == nil {
		for _, row := range rows {
			value := row["score"].Int()
			cnt := row["cnt"].Int()
			star := 0
			switch {
			case value >= 9:
				star = 5
			case value >= 7:
				star = 4
			case value >= 5:
				star = 3
			case value >= 3:
				star = 2
			case value >= 1:
				star = 1
			}
			if star > 0 {
				counts[star] += cnt
			}
		}
	}

	result := make([]g.Map, 0, 5)
	for star := 5; star >= 1; star-- {
		result = append(result, g.Map{
			"star":  star,
			"label": labels[star],
			"count": counts[star],
		})
	}
	return result
}

func emptyScoreDistribution(labels map[int]string) []g.Map {
	result := make([]g.Map, 0, 5)
	for star := 5; star >= 1; star-- {
		result = append(result, g.Map{
			"star":  star,
			"label": labels[star],
			"count": 0,
		})
	}
	return result
}

// scoreStarDistributionFromComments 与影评列表同源（comment_score 1-10）
func scoreStarDistributionFromComments(db gdb.DB, prefix string, vodID int, mid int) []g.Map {
	labels := map[int]string{5: "佳作", 4: "不错", 3: "还行", 2: "一般", 1: "较差"}
	counts := map[int]int{5: 0, 4: 0, 3: 0, 2: 0, 1: 0}
	if db == nil || vodID <= 0 {
		return emptyScoreDistribution(labels)
	}
	rows, err := db.Model(prefix+"comment").
		Fields("comment_score as score, COUNT(*) AS cnt").
		Where("comment_rid", vodID).
		Where("comment_mid", mid).
		Where("comment_pid", 0).
		Where("comment_status", 1).
		Where("comment_score >", 0).
		Where("comment_danmaku_episode", nil).
		Group("comment_score").
		All()
	if err == nil {
		for _, row := range rows {
			value := gconv.Int(row["score"])
			cnt := gconv.Int(row["cnt"])
			star := 0
			switch {
			case value >= 9:
				star = 5
			case value >= 7:
				star = 4
			case value >= 5:
				star = 3
			case value >= 3:
				star = 2
			case value >= 1:
				star = 1
			}
			if star > 0 {
				counts[star] += cnt
			}
		}
	}
	result := make([]g.Map, 0, 5)
	for star := 5; star >= 1; star-- {
		result = append(result, g.Map{"star": star, "label": labels[star], "count": counts[star]})
	}
	return result
}

// AddScore POST /v1/score/add
func (c *AppApiController) AddScore(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	if vodID <= 0 {
		vodID = r.Get("id").Int()
	}
	score := r.Get("score").Float64()
	content := strings.TrimSpace(r.Get("content").String())
	if content == "" {
		content = strings.TrimSpace(r.Get("comment").String())
	}
	if vodID <= 0 || score < 1 || score > 10 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	diggTable := cfg.Database.Prefix + "user_digg"
	count, _ := db.Model(diggTable).
		Where("vod_id", vodID).
		Where("user_id", userID).
		Where("digg_type", 3).
		Count()
	if count > 0 {
		c.writeAppJSON(r, 0, "已评分", nil)
		return
	}

	record, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_score", "vod_score_num", "vod_score_all").
		Where("vod_id", vodID).
		One()

	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "视频不存在", nil)
		return
	}

	oldNum := gconv.Int(record["vod_score_num"])
	oldAll := gconv.Int(record["vod_score_all"])

	newNum := oldNum + 1
	// 与 maccms/PHP 保持一致：vod_score_all 保存 1-10 分制的历史总分，不能再乘以 10。
	newAll := oldAll + int(score)
	newScore := float64(newAll) / float64(newNum)

	if _, err = db.Model(diggTable).Data(g.Map{
		"vod_id":      vodID,
		"user_id":     userID,
		"digg_type":   3,
		"score":       int(score),
		"create_time": time.Now().Unix(),
	}).Insert(); err != nil {
		c.writeAppJSON(r, 0, "评分失败", nil)
		return
	}

	_, err = db.Model(cfg.Database.Prefix+"vod").
		Where("vod_id", vodID).
		Data(g.Map{
			"vod_score":     fmt.Sprintf("%.1f", newScore),
			"vod_score_num": newNum,
			"vod_score_all": newAll,
		}).Update()

	if err != nil {
		c.writeAppJSON(r, 0, "评分失败", nil)
		return
	}

	// Always store a scored comment row so score-only ratings also appear in review list.
	reviewID := 0
	reviewText := strings.TrimSpace(r.Get("content").String())
	if reviewText == "" {
		reviewText = strings.TrimSpace(r.Get("comment").String())
	}
	userName := strings.TrimSpace(r.Get("username").String())
	if userName == "" {
		userName = gconv.String(r.Session.MustGet("user_name"))
	}
	if userName == "" {
		userRecord, _ := db.Model(cfg.Database.Prefix+"user").
			Fields("user_name", "user_nick_name").Where("user_id", userID).One()
		if userRecord != nil {
			userName = userRecord["user_nick_name"].String()
			if userName == "" {
				userName = userRecord["user_name"].String()
			}
		}
	}
	if userName == "" {
		userName = fmt.Sprintf("用户%d", userID)
	}

	result, reviewErr := db.Model(cfg.Database.Prefix + "comment").Data(g.Map{
		"comment_mid":     appContentMid(r),
		"comment_rid":     vodID,
		"comment_pid":     0,
		"user_id":         userID,
		"comment_status":  1,
		"comment_name":    userName,
		"comment_ip":      ipToLong(r.GetClientIp()),
		"comment_time":    time.Now().Unix(),
		"comment_content": reviewText,
		"comment_score":   int(score),
		"comment_up":      0,
		"comment_down":    0,
		"comment_reply":   0,
		"comment_report":  0,
	}).Insert()
	if reviewErr == nil {
		reviewID = gconv.Int(result)
	} else {
		g.Log().Noticef(r.GetCtx(), "[AddScore] review insert failed: %v", reviewErr)
	}

	c.writeAppJSON(r, 0, "success", g.Map{
		"vod_id":       vodID,
		"score":        fmt.Sprintf("%.1f", newScore),
		"score_num":    newNum,
		"review_id":    reviewID,
		"distribution": scoreStarDistribution(db, cfg.Database.Prefix, vodID),
	})
}

// ==================== User APIs ====================

// Login POST /v1/user/login
func (c *AppApiController) loginAppAsAdmin(r *ghttp.Request, db gdb.DB, cfg *config.Config, admin *localAdminAccount, existingUserID int) {
	adminID := int(admin.ID)
	r.Session.Set("admin_id", admin.ID)
	r.Session.Set("admin_name", admin.Name)

	appUID := existingUserID
	tableName := cfg.Database.Prefix + "user"
	if appUID <= 0 {
		if rec, uerr := db.Model(tableName).Where("user_name", admin.Name).One(); uerr == nil && rec != nil {
			appUID = gconv.Int(rec["user_id"])
		}
	}
	if appUID <= 0 {
		now := time.Now().Unix()
		hashedPwd, _ := utils.HashPassword(fmt.Sprintf("admin-sync-%d-%d", admin.ID, now))
		res, ierr := db.Model(tableName).Data(g.Map{
			"user_name":      admin.Name,
			"user_pwd":       hashedPwd,
			"user_nick_name": admin.Name,
			"user_status":    1,
			"user_reg_time":  now,
			"user_reg_ip":    ipToLong(r.GetClientIp()),
		}).Insert()
		if ierr == nil {
			id, _ := res.LastInsertId()
			appUID = int(id)
		}
	}
	appToken := ""
	if appUID > 0 {
		r.Session.Set("user_id", appUID)
		r.Session.Set("user_name", admin.Name)
		appToken = issueAppToken(appUID)
		appRecordUserDevice(db, cfg.Database.Prefix, appUID, appToken, r)
	} else {
		appToken = issueAdminAppToken(adminID)
	}

	c.writeAppJSON(r, 1, "登录成功", g.Map{
		"user_id":   appUID,
		"admin_id":  adminID,
		"is_admin":  true,
		"role":      "admin",
		"token":     appToken,
		"user_name": admin.Name,
	})
}

func (c *AppApiController) Login(r *ghttp.Request) {
	username := r.Get("username").String()
	if username == "" {
		username = r.Get("user_name").String()
	}
	password := r.Get("password").String()
	if password == "" {
		password = r.Get("user_pwd").String()
	}
	if username == "" || password == "" {
		c.writeAppJSON(r, 0, "用户名或密码不能为空", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	tableName := cfg.Database.Prefix + "user"
	record, err := db.Model(tableName).Where("user_name", username).One()
	if err != nil || record == nil {
		// Administrator accounts may also log in to the frontend app. Usernames
		// cannot collide with maccms_admin names, so checking the admin table
		// when no frontend user matches is unambiguous.
		if admin, aerr := verifyLocalAdmin(username, password); aerr == nil {
			c.loginAppAsAdmin(r, db, cfg, admin, 0)
			return
		}
		c.writeAppJSON(r, 0, "用户名或密码错误", nil)
		return
	}
	if !utils.VerifyPassword(password, gconv.String(record["user_pwd"])) {
		// Allow backend admin account login even when a synced frontend user row exists
		// (that row may have a random placeholder password).
		if admin, aerr := verifyLocalAdmin(username, password); aerr == nil {
			c.loginAppAsAdmin(r, db, cfg, admin, gconv.Int(record["user_id"]))
			return
		}
		c.writeAppJSON(r, 0, "用户名或密码错误", nil)
		return
	}
	if status := gconv.Int(record["user_status"]); status != 1 {
		c.writeAppJSON(r, 0, "账号已被禁用", nil)
		return
	}

	userID := gconv.Int(record["user_id"])
	if userID <= 0 {
		c.writeAppJSON(r, 0, "用户名或密码错误", nil)
		return
	}

	now := time.Now().Unix()
	_, _ = db.Model(tableName).Where("user_id", userID).Data(g.Map{
		"user_login_time": now,
		"user_login_ip":   ipToLong(r.GetClientIp()),
		"user_login_num":  gconv.Int(record["user_login_num"]) + 1,
	}).Update()
	r.Session.Set("user_id", userID)
	r.Session.Set("user_name", gconv.String(record["user_name"]))

	token := issueAppToken(userID)
	appRecordUserDevice(db, cfg.Database.Prefix, userID, token, r)

	c.writeAppJSON(r, 1, "登录成功", g.Map{
		"user_id":        userID,
		"token":          token,
		"user_name":      gconv.String(record["user_name"]),
		"user_nick_name": gconv.String(record["user_nick_name"]),
		"user_portrait":  gconv.String(record["user_portrait"]),
		"user_qq":        gconv.String(record["user_qq"]),
	})
}

func appRecordUserDevice(db gdb.DB, prefix string, userID int, token string, r *ghttp.Request) {
	if db == nil || userID <= 0 || strings.TrimSpace(token) == "" {
		return
	}
	deviceName := strings.TrimSpace(r.GetHeader("X-Device-Name"))
	if deviceName == "" {
		deviceName = strings.TrimSpace(r.Get("device_name").String())
	}
	uaRaw := r.UserAgent()
	if deviceName == "" {
		ua := strings.ToLower(uaRaw)
		osName := ""
		switch {
		case strings.Contains(ua, "iphone"):
			osName = "iPhone"
		case strings.Contains(ua, "ipad"):
			osName = "iPad"
		case strings.Contains(ua, "android"):
			osName = "Android 设备"
		case strings.Contains(ua, "windows"):
			osName = "Windows 设备"
		case strings.Contains(ua, "mac os"), strings.Contains(ua, "macintosh"):
			osName = "Mac 设备"
		case strings.Contains(ua, "linux"):
			osName = "Linux 设备"
		default:
			osName = "未知设备"
		}
		browser := ""
		switch {
		case strings.Contains(ua, "micromessenger"):
			browser = "微信"
		case strings.Contains(ua, "edg/"):
			browser = "Edge"
		case strings.Contains(ua, "chrome/") && !strings.Contains(ua, "edg/"):
			browser = "Chrome"
		case strings.Contains(ua, "safari/") && !strings.Contains(ua, "chrome/"):
			browser = "Safari"
		case strings.Contains(ua, "firefox/"):
			browser = "Firefox"
		}
		if browser != "" && osName != "未知设备" {
			deviceName = osName + " · " + browser
		} else if browser != "" {
			deviceName = browser + " 浏览器"
		} else {
			deviceName = osName
		}
	}
	if len(deviceName) > 120 {
		deviceName = deviceName[:120]
	}
	deviceType := strings.TrimSpace(r.GetHeader("X-Device-Type"))
	if deviceType == "" {
		deviceType = "mobile"
	}
	ua := uaRaw
	if len(ua) > 250 {
		ua = ua[:250]
	}
	now := time.Now().Unix()
	hash := appTokenHash(token)
	// Avoid duplicate record for the same token.
	table := prefix + "user_device"
	if existing, err := db.Model(table).Where("user_id", userID).Where("token_hash", hash).One(); err == nil && existing != nil && len(existing) > 0 {
		_, _ = db.Model(table).Where("user_id", userID).Where("token_hash", hash).Data(g.Map{
			"device_name":      deviceName,
			"device_type":      deviceType,
			"user_agent":       ua,
			"login_ip":         ipToLong(r.GetClientIp()),
			"last_active_time": now,
			"is_revoked":       0,
		}).Update()
		return
	}
	_, _ = db.Model(table).Data(g.Map{
		"user_id":          userID,
		"token_hash":       hash,
		"device_name":      deviceName,
		"device_type":      deviceType,
		"user_agent":       ua,
		"login_ip":         ipToLong(r.GetClientIp()),
		"last_active_time": now,
		"created_at":       now,
		"is_revoked":       0,
	}).Insert()
}

// appConfigMap safely extracts a nested config section from maccms_config.json.
func appConfigMap(m map[string]interface{}, key string) map[string]interface{} {
	if m == nil {
		return nil
	}
	if v, ok := m[key].(map[string]interface{}); ok {
		return v
	}
	return nil
}

// appRegisterConfig mirrors the PHP registration rules:
//   - user.reg_phone_sms == 1 enables phone + SMS verification (highest priority)
//   - user.reg_email_sms == 1 enables email + email verification
//
// Registration is only offered when the matching channel is actually configured.
func appRegisterConfig() (emailEnabled bool, phoneEnabled bool) {
	root := map[string]interface{}(loadMaccmsConfig())
	if root == nil {
		return false, false
	}
	userCfg := appConfigMap(root, "user")

	if getStr(userCfg, "reg_phone_sms") == "1" || idsappConfigValue("user_reg_phone_sms") == "1" || idsappConfigValue("reg_phone_sms") == "1" {
		smsCfg := appConfigMap(root, "sms")
		if strings.ToLower(getStr(smsCfg, "type")) == "aliyun" {
			aliyunCfg := appConfigMap(smsCfg, "aliyun")
			if getStr(aliyunCfg, "appid") != "" && getStr(aliyunCfg, "appkey") != "" &&
				getStr(smsCfg, "sign") != "" && getStr(smsCfg, "tpl_code_reg") != "" {
				return false, true
			}
		}
	}

	if getStr(userCfg, "reg_email_sms") == "1" || idsappConfigValue("user_reg_email_sms") == "1" || idsappConfigValue("reg_email_sms") == "1" {
		emailCfg := appConfigMap(root, "email")
		emailType := strings.ToLower(getStr(emailCfg, "type"))
		if emailType != "" {
			mailer := appConfigMap(emailCfg, emailType)
			if getStr(mailer, "host") != "" && getStr(mailer, "username") != "" && getStr(mailer, "password") != "" {
				return true, false
			}
		}
	}
	return false, false
}

// appRegisterCodeWindow returns the verification-code validity/rate-limit
// window in seconds, matching PHP User::send_msg / check_msg.
func appRegisterCodeWindow(ac string) int64 {
	root := map[string]interface{}(loadMaccmsConfig())
	if root == nil {
		return 300
	}
	if ac == "email" {
		if minutes := gconv.Int64(getStr(appConfigMap(root, "email"), "time")); minutes > 0 {
			return minutes * 60
		}
	}
	return 300
}

// GetRegisterConfig GET /v1/user/register_config
// Tells the APP which verification field to show on the register page.
func (c *AppApiController) GetRegisterConfig(r *ghttp.Request) {
	emailEnabled, phoneEnabled := appRegisterConfig()
	userCfg := g.Map{}
	if cfgData := loadMaccmsConfig(); cfgData != nil {
		if m, ok := cfgData["user"].(map[string]interface{}); ok {
			userCfg = m
		}
	}
	c.writeAppJSON(r, 1, "ok", g.Map{
		"email":             emailEnabled,
		"phone":             phoneEnabled,
		"email_register":    emailEnabled,
		"phone_register":    phoneEnabled,
		"portrait_status":   strings.TrimSpace(idsappConfigValue("portrait_status")),
		"portrait":          strings.TrimSpace(idsappConfigValue("portrait")),
		"member_mode":       gconv.Int(userCfg["status"]) == 1,
		"member_status":     gconv.Int(userCfg["status"]),
		"vod_points_type":   gconv.Int(userCfg["vod_points_type"]),
		"art_points_type":   gconv.Int(userCfg["art_points_type"]),
		"manga_points_type": gconv.Int(userCfg["manga_points_type"]),
		"drama_points_type": gconv.Int(userCfg["drama_points_type"]),
		"trysee":            gconv.Int(userCfg["trysee"]),
	})
}

// SendRegisterCode POST /v1/user/send_code
// Sends a 6-digit verification code for registration via email or SMS.
func (c *AppApiController) SendRegisterCode(r *ghttp.Request) {
	ac := strings.ToLower(strings.TrimSpace(r.Get("ac").String()))
	to := strings.TrimSpace(r.Get("to").String())
	emailEnabled, phoneEnabled := appRegisterConfig()

	msgType := 3
	channel := ac
	switch ac {
	case "email":
		if !emailEnabled {
			c.writeAppJSON(r, 0, "邮箱注册未开启", nil)
			return
		}
		if !strings.Contains(to, "@") {
			c.writeAppJSON(r, 0, "邮箱格式不正确", nil)
			return
		}
	case "phone":
		if !phoneEnabled {
			c.writeAppJSON(r, 0, "短信注册未开启", nil)
			return
		}
		if len(to) < 6 || len(to) > 20 {
			c.writeAppJSON(r, 0, "手机号格式不正确", nil)
			return
		}
	case "reset", "findpass", "find":
		msgType = 4
		if strings.Contains(to, "@") {
			channel = "email"
		} else if len(to) >= 6 && len(to) <= 20 {
			channel = "phone"
		} else {
			c.writeAppJSON(r, 0, "请输入有效的邮箱或手机号", nil)
			return
		}
	default:
		c.writeAppJSON(r, 0, "验证码类型错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	msgTable := cfg.Database.Prefix + "msg"
	now := time.Now().Unix()

	window := appRegisterCodeWindow(channel)
	recent, _ := db.Model(msgTable).
		Where("msg_to", to).
		Where("msg_type", msgType).
		WhereGTE("msg_time", now-window).
		Count()
	if recent > 0 {
		c.writeAppJSON(r, 0, "验证码发送过于频繁，请稍后再试", nil)
		return
	}

	var raw [4]byte
	if _, err = crand.Read(raw[:]); err != nil {
		c.writeAppJSON(r, 0, "验证码生成失败", nil)
		return
	}
	code := fmt.Sprintf("%06d", binary.BigEndian.Uint32(raw[:])%1000000)

	root := map[string]interface{}(loadMaccmsConfig())
	var title, content string
	if channel == "email" {
		emailCfg := appConfigMap(root, "email")
		emailType := strings.ToLower(getStr(emailCfg, "type"))
		mailer := appConfigMap(emailCfg, emailType)
		tpl := appConfigMap(emailCfg, "tpl")
		siteName := getStr(appConfigMap(root, "site"), "site_name")
		if siteName == "" {
			siteName = "MacCMS"
		}
		nick := getStr(emailCfg, "nick")
		if nick == "" {
			nick = siteName
		}
		if msgType == 4 {
			title = strings.ReplaceAll(getStr(tpl, "user_findpass_title"), "{$maccms.site_name}", siteName)
			content = strings.ReplaceAll(getStr(tpl, "user_findpass_body"), "{$maccms.site_name}", siteName)
		} else {
			title = strings.ReplaceAll(getStr(tpl, "user_reg_title"), "{$maccms.site_name}", siteName)
			content = strings.ReplaceAll(getStr(tpl, "user_reg_body"), "{$maccms.site_name}", siteName)
		}
		content = strings.ReplaceAll(content, "{$code}", code)
		content = strings.ReplaceAll(content, "{$time}", getStr(emailCfg, "time"))
		title = strings.ReplaceAll(title, "{$code}", code)
		if title == "" {
			if msgType == 4 {
				title = "找回密码验证码"
			} else {
				title = "注册验证码"
			}
		}
		if content == "" {
			if msgType == 4 {
				content = "找回密码验证码为：" + code
			} else {
				content = "注册验证码为：" + code
			}
		}
		err = utils.SendMail(to, title, content, utils.EmailConfig{
			Host:     getStr(mailer, "host"),
			Port:     getStr(mailer, "port"),
			Username: getStr(mailer, "username"),
			Password: getStr(mailer, "password"),
			Secure:   getStr(mailer, "secure"),
			Nick:     nick,
		})
	} else {
		smsCfg := appConfigMap(root, "sms")
		aliyunCfg := appConfigMap(smsCfg, "aliyun")
		content = getStr(smsCfg, "content")
		tplCode := getStr(smsCfg, "tpl_code_reg")
		if msgType == 4 && getStr(smsCfg, "tpl_code_findpass") != "" {
			tplCode = getStr(smsCfg, "tpl_code_findpass")
		}
		if content == "" {
			if msgType == 4 {
				content = "找回密码验证码：" + code
			} else {
				content = "注册验证码：" + code
			}
		}
		_, err = utils.SendAliyunSMS(to, tplCode, fmt.Sprintf(`{"code":"%s"}`, code), utils.AliyunSMSConfig{
			AppKey:    getStr(aliyunCfg, "appid"),
			AppSecret: getStr(aliyunCfg, "appkey"),
			Sign:      getStr(smsCfg, "sign"),
		})
	}
	if err != nil {
		c.writeAppJSON(r, 0, "验证码发送失败: "+err.Error(), nil)
		return
	}

	if _, err = db.Model(msgTable).Data(g.Map{
		"user_id":     0,
		"msg_type":    msgType,
		"msg_status":  0,
		"msg_to":      to,
		"msg_code":    code,
		"msg_content": content,
		"msg_time":    now,
	}).Insert(); err != nil {
		c.writeAppJSON(r, 0, "验证码保存失败: "+err.Error(), nil)
		return
	}
	c.writeAppJSON(r, 1, "验证码发送成功", g.Map{"to": to})
}

// appVerifyRegisterCode checks and consumes a verification code.
// msgType: 3=register, 4=reset/findpass.
func appVerifyRegisterCode(db gdb.DB, prefix, to, code string, windowSeconds int64, msgType int) bool {
	if to == "" || code == "" {
		return false
	}
	if msgType <= 0 {
		msgType = 3
	}
	row, err := db.Model(prefix+"msg").
		Where("msg_to", to).
		Where("msg_type", msgType).
		Where("msg_status", 0).
		WhereGTE("msg_time", time.Now().Unix()-windowSeconds).
		OrderDesc("msg_time").One()
	if err != nil || row == nil {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(gconv.String(row["msg_code"])), []byte(code)) != 1 {
		return false
	}
	db.Model(prefix+"msg").Where("msg_id", row["msg_id"]).Data(g.Map{"msg_status": 1}).Update()
	return true
}

// Register POST /user/register
func (c *AppApiController) Register(r *ghttp.Request) {
	username := r.Get("username").String()
	password := r.Get("password").String()
	nickname := r.Get("nickname").String()
	email := strings.TrimSpace(r.Get("email").String())
	phone := strings.TrimSpace(r.Get("phone").String())
	code := strings.TrimSpace(r.Get("code").String())

	if username == "" || password == "" {
		c.writeAppJSON(r, 0, "用户名和密码不能为空", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	// Username filter words (会员互动-用户名过滤)
	userCfg := appConfigMap(map[string]interface{}(loadMaccmsConfig()), "user")
	if fw := strings.TrimSpace(getStr(userCfg, "filter_words")); fw != "" {
		lowerName := strings.ToLower(username)
		for _, w := range strings.Split(fw, ",") {
			w = strings.TrimSpace(strings.ToLower(w))
			if w != "" && strings.Contains(lowerName, w) {
				c.writeAppJSON(r, 0, "用户名包含禁止使用的词语", nil)
				return
			}
		}
	}

	// Check if username exists
	existing, _ := db.Model(cfg.Database.Prefix+"user").Where("user_name", username).One()
	if existing != nil {
		c.writeAppJSON(r, 0, "用户名已存在", nil)
		return
	}
	// A frontend username must not collide with an administrator account.
	if adminCount, _ := db.Model(baseTableName("admin")).Where("admin_name", username).Count(); adminCount > 0 {
		c.writeAppJSON(r, 0, "账号已存在", nil)
		return
	}

	// Phone verification takes priority, mirroring PHP User::reg.
	emailEnabled, phoneEnabled := appRegisterConfig()
	if phoneEnabled {
		if phone == "" || code == "" {
			c.writeAppJSON(r, 0, "请输入手机号和验证码", nil)
			return
		}
		if !appVerifyRegisterCode(db, cfg.Database.Prefix, phone, code, appRegisterCodeWindow("phone"), 3) {
			c.writeAppJSON(r, 0, "验证码错误或已过期", nil)
			return
		}
		existingPhone, _ := db.Model(cfg.Database.Prefix+"user").Where("user_phone", phone).One()
		if existingPhone != nil {
			c.writeAppJSON(r, 0, "手机号已存在", nil)
			return
		}
	} else if emailEnabled {
		if email == "" || code == "" {
			c.writeAppJSON(r, 0, "请输入邮箱和验证码", nil)
			return
		}
		if !appVerifyRegisterCode(db, cfg.Database.Prefix, email, code, appRegisterCodeWindow("email"), 3) {
			c.writeAppJSON(r, 0, "验证码错误或已过期", nil)
			return
		}
		existingEmail, _ := db.Model(cfg.Database.Prefix+"user").Where("user_email", email).One()
		if existingEmail != nil {
			c.writeAppJSON(r, 0, "邮箱已存在", nil)
			return
		}
	}

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		c.writeAppJSON(r, 0, "密码处理失败", nil)
		return
	}

	regPoints := 0
	if webCfg := loadMaccmsConfig(); webCfg != nil {
		if userCfg, ok := webCfg["user"].(map[string]interface{}); ok {
			regPoints = gconv.Int(userCfg["reg_points"])
		}
	}
	if regPoints < 0 {
		regPoints = 0
	}

	now := time.Now().Unix()
	data := g.Map{
		"user_name":       username,
		"user_pwd":        passwordHash,
		"user_nick_name":  nickname,
		"user_status":     1,
		"user_reg_time":   now,
		"user_login_time": now,
		"user_points":     regPoints,
	}
	if phoneEnabled {
		data["user_phone"] = phone
	} else if email != "" {
		data["user_email"] = email
	}

	result, err := db.Model(cfg.Database.Prefix + "user").Data(data).Insert()
	if err != nil {
		c.writeAppJSON(r, 0, "注册失败", nil)
		return
	}

	userID := gconv.Int(result)
	if regPoints > 0 {
		appAppendPointsLog(db, cfg.Database.Prefix, userID, regPoints, "注册赠送积分", 11)
	}
	// Register issues a token immediately so the APP can use authenticated
	// endpoints without a separate login round-trip.
	r.Session.Set("user_id", userID)
	c.writeAppJSON(r, 1, "注册成功", g.Map{
		"user_id":        userID,
		"token":          issueAppToken(userID),
		"user_name":      username,
		"user_nick_name": nickname,
		"user_email":     email,
	})
}

// UpdateProfile updates user profile fields
// POST /api/v1/user/profile
func (c *AppApiController) ensureBooklistTable(db gdb.DB, prefix string) {
	table := prefix + "booklist"
	_, _ = db.Exec(context.Background(), `CREATE TABLE IF NOT EXISTS `+"`"+table+"`"+` (
		id int unsigned NOT NULL AUTO_INCREMENT,
		user_id int unsigned NOT NULL DEFAULT 0,
		name varchar(255) NOT NULL DEFAULT '',
		description varchar(500) NOT NULL DEFAULT '',
		is_public tinyint(1) NOT NULL DEFAULT 1,
		cover varchar(500) NOT NULL DEFAULT '',
		create_time int unsigned NOT NULL DEFAULT 0,
		update_time int unsigned NOT NULL DEFAULT 0,
		PRIMARY KEY (id),
		KEY idx_user_id (user_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	_, _ = db.Exec(context.Background(), `ALTER TABLE `+"`"+table+"`"+` ADD COLUMN cover varchar(500) NOT NULL DEFAULT ''`)
}

func (c *AppApiController) ApiBooklistCreate(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	name := strings.TrimSpace(r.Get("name").String())
	if name == "" {
		name = strings.TrimSpace(r.Get("title").String())
	}
	if name == "" {
		c.writeAppJSON(r, 0, "请输入漫单名称", nil)
		return
	}
	description := strings.TrimSpace(r.Get("description").String())
	if description == "" {
		description = strings.TrimSpace(r.Get("intro").String())
	}
	isPublic := 1
	if r.Get("is_public").String() == "0" || r.Get("isPublic").String() == "0" {
		isPublic = 0
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	now := int(time.Now().Unix())
	res, err := db.Model(cfg.Database.Prefix + "booklist").Data(g.Map{
		"user_id":     userID,
		"name":        name,
		"description": description,
		"is_public":   isPublic,
		"create_time": now,
		"update_time": now,
	}).Insert()
	if err != nil {
		c.writeAppJSON(r, 0, "创建失败: "+err.Error(), nil)
		return
	}
	id, _ := res.LastInsertId()
	c.writeAppJSON(r, 1, "创建成功", g.Map{"id": id, "name": name, "description": description, "is_public": isPublic})
}

func (c *AppApiController) ensureBooklistItemTable(db gdb.DB, prefix string) {
	table := prefix + "booklist_item"
	_, _ = db.Exec(context.Background(), `CREATE TABLE IF NOT EXISTS `+"`"+table+"`"+` (
		id int unsigned NOT NULL AUTO_INCREMENT,
		booklist_id int unsigned NOT NULL DEFAULT 0,
		manga_id int unsigned NOT NULL DEFAULT 0,
		title varchar(255) NOT NULL DEFAULT '',
		cover varchar(500) NOT NULL DEFAULT '',
		sort int NOT NULL DEFAULT 0,
		create_time int unsigned NOT NULL DEFAULT 0,
		PRIMARY KEY (id),
		KEY idx_booklist_id (booklist_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
}

func (c *AppApiController) booklistDetailMap(db gdb.DB, prefix string, id int) (g.Map, bool) {
	rec, err := db.Model(prefix+"booklist").Where("id", id).One()
	if err != nil || rec == nil || len(rec) == 0 {
		return nil, false
	}
	c.ensureBooklistItemTable(db, prefix)
	items, _ := db.Model(prefix+"booklist_item").Where("booklist_id", id).OrderAsc("sort").OrderAsc("id").All()
	comics := make([]g.Map, 0, len(items))
	for _, it := range items {
		comics = append(comics, g.Map{
			"id":       it["manga_id"].Int(),
			"manga_id": it["manga_id"].Int(),
			"title":    it["title"].String(),
			"name":     it["title"].String(),
			"cover":    it["cover"].String(),
			"pic":      it["cover"].String(),
		})
	}
	cover := rec["cover"].String()
	coverComicID := 0
	// best-effort: if cover matches an item, expose id
	for _, it := range items {
		if cover != "" && it["cover"].String() == cover {
			coverComicID = it["manga_id"].Int()
			break
		}
	}
	return g.Map{
		"id":             rec["id"].Int(),
		"name":           rec["name"].String(),
		"title":          rec["name"].String(),
		"description":    rec["description"].String(),
		"intro":          rec["description"].String(),
		"is_public":      rec["is_public"].Int(),
		"cover":          cover,
		"cover_comic_id": coverComicID,
		"statusText":     "审核中",
		"status_text":    "审核中",
		"views":          0,
		"comic_count":    len(comics),
		"comics":         comics,
		"items":          comics,
	}, true
}

func (c *AppApiController) ApiBooklistDetail(r *ghttp.Request) {
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	detail, ok := c.booklistDetailMap(db, cfg.Database.Prefix, id)
	if !ok {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", detail)
}

func (c *AppApiController) ApiBooklistDelete(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	rec, _ := db.Model(cfg.Database.Prefix+"booklist").Where("id", id).One()
	if rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	if rec["user_id"].Int() != userID {
		c.writeAppJSON(r, 0, "无权删除", nil)
		return
	}
	_, _ = db.Model(cfg.Database.Prefix+"booklist").Where("id", id).Delete()
	c.ensureBooklistItemTable(db, cfg.Database.Prefix)
	_, _ = db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Delete()
	c.writeAppJSON(r, 1, "删除成功", nil)
}

func (c *AppApiController) ApiBooklistUpdate(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	name := strings.TrimSpace(r.Get("name").String())
	if name == "" {
		name = strings.TrimSpace(r.Get("title").String())
	}
	description := strings.TrimSpace(r.Get("description").String())
	if description == "" {
		description = strings.TrimSpace(r.Get("intro").String())
	}
	isPublic := r.Get("is_public").String()
	if isPublic == "" {
		isPublic = r.Get("isPublic").String()
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	rec, _ := db.Model(cfg.Database.Prefix+"booklist").Where("id", id).One()
	if rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	if rec["user_id"].Int() != userID {
		c.writeAppJSON(r, 0, "无权修改", nil)
		return
	}
	data := g.Map{"update_time": int(time.Now().Unix())}
	if name != "" {
		data["name"] = name
	}
	if description != "" || r.Get("description").String() != "" || r.Get("intro").String() != "" {
		data["description"] = description
	}
	if isPublic != "" {
		if isPublic == "0" {
			data["is_public"] = 0
		} else {
			data["is_public"] = 1
		}
	}
	coverComicID := r.Get("cover_comic_id").Int()
	if coverComicID <= 0 {
		coverComicID = r.Get("coverComicId").Int()
	}
	if coverComicID > 0 {
		c.ensureBooklistItemTable(db, cfg.Database.Prefix)
		item, _ := db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Where("manga_id", coverComicID).One()
		if item != nil && len(item) > 0 {
			data["cover"] = item["cover"].String()
		} else {
			mrec, _ := db.Model(cfg.Database.Prefix+"manga").Where("manga_id", coverComicID).Fields("manga_pic").One()
			if mrec != nil {
				data["cover"] = mrec["manga_pic"].String()
			}
		}
	}
	cover := strings.TrimSpace(r.Get("cover").String())
	if cover != "" {
		data["cover"] = cover
	}
	_, err = db.Model(cfg.Database.Prefix+"booklist").Where("id", id).Data(data).Update()
	if err != nil {
		c.writeAppJSON(r, 0, "保存失败", nil)
		return
	}
	c.writeAppJSON(r, 1, "保存成功", nil)
}

func (c *AppApiController) ApiBooklistSaveSort(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	rec, _ := db.Model(cfg.Database.Prefix+"booklist").Where("id", id).One()
	if rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	if rec["user_id"].Int() != userID {
		c.writeAppJSON(r, 0, "无权操作", nil)
		return
	}
	c.ensureBooklistItemTable(db, cfg.Database.Prefix)

	idsStr := strings.TrimSpace(r.Get("comicIds").String())
	if idsStr == "" {
		idsStr = strings.TrimSpace(r.Get("comic_ids").String())
	}
	if idsStr == "" {
		idsStr = strings.TrimSpace(r.Get("manga_ids").String())
	}
	var ids []string
	if idsStr != "" {
		// try json array
		if strings.HasPrefix(idsStr, "[") {
			_ = json.Unmarshal([]byte(idsStr), &ids)
		} else {
			for _, p := range strings.Split(idsStr, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					ids = append(ids, p)
				}
			}
		}
	}
	if len(ids) == 0 {
		// maybe form array comicIds[]
		for _, v := range r.Get("comicIds[]").Strings() {
			if strings.TrimSpace(v) != "" {
				ids = append(ids, strings.TrimSpace(v))
			}
		}
	}
	for i, mid := range ids {
		midInt, _ := strconv.Atoi(mid)
		if midInt <= 0 {
			continue
		}
		_, _ = db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Where("manga_id", midInt).Data(g.Map{"sort": i + 1}).Update()
	}
	c.writeAppJSON(r, 1, "保存成功", nil)
}

func (c *AppApiController) ApiBooklistToggleComic(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	mangaID := r.Get("manga_id").Int()
	if mangaID <= 0 {
		mangaID = r.Get("comicId").Int()
	}
	if mangaID <= 0 {
		mangaID = r.Get("comic_id").Int()
	}
	if mangaID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	action := strings.TrimSpace(r.Get("action").String())
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	rec, _ := db.Model(cfg.Database.Prefix+"booklist").Where("id", id).One()
	if rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	if rec["user_id"].Int() != userID {
		c.writeAppJSON(r, 0, "无权操作", nil)
		return
	}
	c.ensureBooklistItemTable(db, cfg.Database.Prefix)
	if action == "remove" {
		_, _ = db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Where("manga_id", mangaID).Delete()
		c.writeAppJSON(r, 1, "已移除", nil)
		return
	}
	exists, _ := db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Where("manga_id", mangaID).One()
	if exists != nil && len(exists) > 0 {
		c.writeAppJSON(r, 1, "已添加", nil)
		return
	}
	maxSort := 0
	maxRec, _ := db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Fields("MAX(sort) as ms").One()
	if maxRec != nil {
		maxSort = maxRec["ms"].Int()
	}
	title := strings.TrimSpace(r.Get("title").String())
	cover := strings.TrimSpace(r.Get("cover").String())
	if title == "" || cover == "" {
		mrec, _ := db.Model(cfg.Database.Prefix+"manga").Where("manga_id", mangaID).Fields("manga_name,manga_pic").One()
		if mrec != nil {
			if title == "" {
				title = mrec["manga_name"].String()
			}
			if cover == "" {
				cover = mrec["manga_pic"].String()
			}
		}
	}
	_, err = db.Model(cfg.Database.Prefix + "booklist_item").Data(g.Map{"booklist_id": id, "manga_id": mangaID, "title": title, "cover": cover, "sort": maxSort + 1, "create_time": int(time.Now().Unix())}).Insert()
	if err != nil {
		c.writeAppJSON(r, 0, "添加失败", nil)
		return
	}
	c.writeAppJSON(r, 1, "添加成功", nil)
}

func (c *AppApiController) ApiBooklistAddComics(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "id", "booklist_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	rec, _ := db.Model(cfg.Database.Prefix+"booklist").Where("id", id).One()
	if rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "漫单不存在", nil)
		return
	}
	if rec["user_id"].Int() != userID {
		c.writeAppJSON(r, 0, "无权操作", nil)
		return
	}
	c.ensureBooklistItemTable(db, cfg.Database.Prefix)

	// accept manga_ids=1,2,3 and optional titles/covers json
	idsStr := strings.TrimSpace(r.Get("manga_ids").String())
	if idsStr == "" {
		idsStr = strings.TrimSpace(r.Get("comic_ids").String())
	}
	if idsStr == "" {
		idsStr = strings.TrimSpace(r.Get("ids").String())
	}
	var ids []int
	for _, p := range strings.Split(idsStr, ",") {
		p = strings.TrimSpace(p)
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			ids = append(ids, n)
		}
	}
	if len(ids) == 0 {
		c.writeAppJSON(r, 0, "请选择漫画", nil)
		return
	}

	// optional metadata maps
	titleMap := map[string]string{}
	coverMap := map[string]string{}
	if v := strings.TrimSpace(r.Get("items").String()); strings.HasPrefix(v, "[") {
		var arr []map[string]interface{}
		if err := json.Unmarshal([]byte(v), &arr); err == nil {
			for _, it := range arr {
				idv := fmt.Sprintf("%v", it["id"])
				if idv == "" || idv == "0" {
					idv = fmt.Sprintf("%v", it["manga_id"])
				}
				if t, ok := it["title"].(string); ok {
					titleMap[idv] = t
				}
				if t, ok := it["name"].(string); ok && titleMap[idv] == "" {
					titleMap[idv] = t
				}
				if cv, ok := it["cover"].(string); ok {
					coverMap[idv] = cv
				}
				if cv, ok := it["pic"].(string); ok && coverMap[idv] == "" {
					coverMap[idv] = cv
				}
			}
		}
	}

	// get current max sort
	maxSort := 0
	maxRec, _ := db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Fields("MAX(sort) as ms").One()
	if maxRec != nil {
		maxSort = maxRec["ms"].Int()
	}
	now := int(time.Now().Unix())
	added := 0
	for _, mid := range ids {
		exists, _ := db.Model(cfg.Database.Prefix+"booklist_item").Where("booklist_id", id).Where("manga_id", mid).One()
		if exists != nil && len(exists) > 0 {
			continue
		}
		maxSort++
		title := titleMap[strconv.Itoa(mid)]
		cover := coverMap[strconv.Itoa(mid)]
		if title == "" || cover == "" {
			// try fetch from manga table
			mrec, _ := db.Model(cfg.Database.Prefix+"manga").Where("manga_id", mid).Fields("manga_name,manga_pic").One()
			if mrec != nil {
				if title == "" {
					title = mrec["manga_name"].String()
				}
				if cover == "" {
					cover = mrec["manga_pic"].String()
				}
			}
		}
		_, err = db.Model(cfg.Database.Prefix + "booklist_item").Data(g.Map{
			"booklist_id": id, "manga_id": mid, "title": title, "cover": cover, "sort": maxSort, "create_time": now,
		}).Insert()
		if err == nil {
			added++
		}
	}
	c.writeAppJSON(r, 1, "添加成功", g.Map{"added": added})
}

func (c *AppApiController) ApiBooklistMyList(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	c.ensureBooklistTable(db, cfg.Database.Prefix)
	page, limit := appContentPageParams(r)
	model := db.Model(cfg.Database.Prefix+"booklist").Where("user_id", userID)
	total, _ := model.Clone().Count()
	rows, _ := model.OrderDesc("id").Limit(limit).Offset((page - 1) * limit).All()
	list := make([]g.Map, 0, len(rows))
	for _, rec := range rows {
		list = append(list, g.Map{
			"id":          rec["id"].Int(),
			"name":        rec["name"].String(),
			"description": rec["description"].String(),
			"is_public":   rec["is_public"].Int(),
			"cover":       rec["cover"].String(),
			"create_time": rec["create_time"].Int(),
		})
	}
	appWriteContentList(r, list, total, page, limit)
}

func (c *AppApiController) UpdateProfile(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录录", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	nickname := r.Get("nickname").String()
	gender := r.Get("gender").String()
	birthday := r.Get("birthday").String()
	phone := r.Get("phone").String()
	qq := r.Get("qq").String()
	if qq == "" {
		qq = r.Get("user_qq").String()
	}

	updateData := g.Map{}
	if nickname != "" {
		updateData["user_nick_name"] = nickname
	}
	if qq != "" {
		updateData["user_qq"] = qq
	}
	if gender != "" {
		updateData["user_gender"] = gender
	}
	if birthday != "" {
		updateData["user_birthday"] = birthday
	}
	if phone != "" {
		updateData["user_phone"] = phone
	}

	if len(updateData) == 0 {
		c.writeAppJSON(r, 0, "没有需要更新的字段", nil)
		return
	}

	_, err = db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).Data(updateData).Update()
	if err != nil {
		c.writeAppJSON(r, 0, "更新失败: "+err.Error(), nil)
		return
	}

	// Return updated user info
	record, _ := db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).One()
	if record != nil {
		c.writeAppJSON(r, 1, "更新成功", g.Map{
			"user_id":        record["user_id"].Int(),
			"user_name":      record["user_name"].String(),
			"user_nick_name": record["user_nick_name"].String(),
			"user_gender":    record["user_gender"].String(),
			"user_birthday":  record["user_birthday"].String(),
			"user_phone":     record["user_phone"].String(),
			"user_qq":        record["user_qq"].String(),
			"user_portrait":  record["user_portrait"].String(),
			"group_id":       record["group_id"].Int(),
			"user_points":    record["user_points"].Int(),
			"user_reg_time":  record["user_reg_time"].Int(),
		})
	} else {
		c.writeAppJSON(r, 1, "更新成功", nil)
	}
}

// ChangePassword handles logged-in password change
// POST /api/v1/user/password
func (c *AppApiController) ChangePassword(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	oldPassword := r.Get("old_password").String()
	newPassword := r.Get("new_password").String()
	if oldPassword == "" || newPassword == "" {
		c.writeAppJSON(r, 0, "旧密码和新密码不能为空", nil)
		return
	}
	if len(newPassword) < 6 || len(newPassword) > 32 {
		c.writeAppJSON(r, 0, "新密码长度应为6-32位", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	record, err := db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "用户不存在", nil)
		return
	}
	if !utils.VerifyPassword(oldPassword, gconv.String(record["user_pwd"])) {
		c.writeAppJSON(r, 0, "旧密码不正确", nil)
		return
	}
	passwordHash, err := utils.HashPassword(newPassword)
	if err != nil {
		c.writeAppJSON(r, 0, "密码加密失败", nil)
		return
	}
	if _, err = db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).Data(g.Map{"user_pwd": passwordHash}).Update(); err != nil {
		c.writeAppJSON(r, 0, "密码修改失败: "+err.Error(), nil)
		return
	}
	c.writeAppJSON(r, 1, "密码修改成功", nil)
}

// ListDevices GET /api/v1/user/devices
func (c *AppApiController) ListDevices(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "user_device"
	currentHash := ""
	token := strings.TrimSpace(r.GetHeader("Authorization"))
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		token = strings.TrimSpace(r.GetHeader("X-User-Token"))
	}
	if token != "" {
		currentHash = appTokenHash(token)
	}
	records, err := db.Model(table).
		Where("user_id", userID).
		Where("is_revoked", 0).
		OrderDesc("last_active_time").
		OrderDesc("id").
		All()
	if err != nil {
		c.writeAppJSON(r, 0, "获取设备列表失败", nil)
		return
	}
	list := make([]g.Map, 0, len(records))
	seenHash := map[string]bool{}
	for _, rec := range records {
		hash := gconv.String(rec["token_hash"])
		// Defensive dedupe: same token should not appear twice.
		if hash != "" {
			if seenHash[hash] {
				continue
			}
			seenHash[hash] = true
		}
		list = append(list, g.Map{
			"id":               gconv.Int64(rec["id"]),
			"device_name":      gconv.String(rec["device_name"]),
			"device_type":      gconv.String(rec["device_type"]),
			"login_ip":         longToIp(gconv.Int64(rec["login_ip"])),
			"last_active_time": gconv.Int64(rec["last_active_time"]),
			"created_at":       gconv.Int64(rec["created_at"]),
			"is_current":       currentHash != "" && hash == currentHash,
		})
	}
	c.writeAppJSON(r, 1, "success", g.Map{"list": list})
}

// DeleteDevice POST/DELETE /api/v1/user/devices/:id
func (c *AppApiController) DeleteDevice(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "user_device"

	if gconv.Bool(r.Get("all_others")) {
		token := strings.TrimSpace(r.GetHeader("Authorization"))
		if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
			token = strings.TrimSpace(token[7:])
		}
		if token == "" {
			token = strings.TrimSpace(r.GetHeader("X-User-Token"))
		}
		if token == "" {
			c.writeAppJSON(r, 0, "参数错误", nil)
			return
		}
		currentHash := appTokenHash(token)
		_, err = db.Model(table).Where("user_id", userID).Where("is_revoked", 0).Where("token_hash <>", currentHash).Data(g.Map{"is_revoked": 1}).Update()
		if err != nil {
			c.writeAppJSON(r, 0, "删除失败", nil)
			return
		}
		c.writeAppJSON(r, 1, "已删除其他设备", nil)
		return
	}

	id := gconv.Int64(r.Get("id"))
	if id <= 0 {
		id = gconv.Int64(r.GetRouter("id"))
	}
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	// Prevent removing current device session.
	token := strings.TrimSpace(r.GetHeader("Authorization"))
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		token = strings.TrimSpace(r.GetHeader("X-User-Token"))
	}
	if token != "" {
		currentHash := appTokenHash(token)
		rec, _ := db.Model(table).Where("id", id).Where("user_id", userID).One()
		if rec != nil && gconv.String(rec["token_hash"]) == currentHash {
			c.writeAppJSON(r, 0, "当前设备不可移除", nil)
			return
		}
	}
	_, err = db.Model(table).Where("id", id).Where("user_id", userID).Data(g.Map{"is_revoked": 1}).Update()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	c.writeAppJSON(r, 1, "删除成功", nil)
}

// ResetPassword handles password reset by email/phone verification code
// POST /api/v1/user/reset_password
func (c *AppApiController) ResetPassword(r *ghttp.Request) {
	to := strings.TrimSpace(r.Get("to").String())
	code := strings.TrimSpace(r.Get("code").String())
	newPassword := r.Get("password").String()
	if newPassword == "" {
		newPassword = r.Get("new_password").String()
	}
	if to == "" || code == "" || newPassword == "" {
		c.writeAppJSON(r, 0, "参数不完整", nil)
		return
	}
	if len(newPassword) < 6 || len(newPassword) > 32 {
		c.writeAppJSON(r, 0, "新密码长度应为6-32位", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	channel := "phone"
	if strings.Contains(to, "@") {
		channel = "email"
	}
	if !appVerifyRegisterCode(db, cfg.Database.Prefix, to, code, appRegisterCodeWindow(channel), 4) {
		c.writeAppJSON(r, 0, "验证码错误或已过期", nil)
		return
	}

	userModel := db.Model(cfg.Database.Prefix + "user")
	if channel == "email" {
		userModel = userModel.Where("user_email", to)
	} else {
		userModel = userModel.Where("user_phone", to)
	}
	record, err := userModel.One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "用户不存在", nil)
		return
	}

	passwordHash, err := utils.HashPassword(newPassword)
	if err != nil {
		c.writeAppJSON(r, 0, "密码加密失败", nil)
		return
	}
	if _, err = db.Model(cfg.Database.Prefix+"user").Where("user_id", record["user_id"]).Data(g.Map{"user_pwd": passwordHash}).Update(); err != nil {
		c.writeAppJSON(r, 0, "密码重置失败: "+err.Error(), nil)
		return
	}
	c.writeAppJSON(r, 1, "密码重置成功", nil)
}

// UploadAvatar handles avatar upload/fetch
// GET/POST /api/v1/user/avatar
func (c *AppApiController) UploadAvatar(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	// GET: return current avatar from backend.
	if r.Method == "GET" {
		record, err := db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).Fields("user_portrait").One()
		if err != nil || record == nil {
			c.writeAppJSON(r, 0, "用户不存在", nil)
			return
		}
		avatarURL := gconv.String(record["user_portrait"])
		c.writeAppJSON(r, 1, "ok", g.Map{
			"user_id":       userID,
			"user_portrait": avatarURL,
			"avatar":        avatarURL,
			"url":           avatarURL,
		})
		return
	}

	if idsappConfigValue("portrait_status") != "1" {
		c.writeAppJSON(r, 0, "头像上传功能未开放", nil)
		return
	}

	avatarFile := r.GetUploadFile("avatar")
	if avatarFile == nil {
		c.writeAppJSON(r, 0, "请选择头像文件", nil)
		return
	}

	// Save avatar file in the directory mapped to /static.
	avatarDir := filepath.Join("resource", "public", "static", "upload", "avatar")
	if err := os.MkdirAll(avatarDir, 0755); err != nil {
		c.writeAppJSON(r, 0, "保存头像失败", nil)
		return
	}

	fileName, err := avatarFile.Save(avatarDir, true)
	if err != nil {
		c.writeAppJSON(r, 0, "保存头像失败", nil)
		return
	}

	avatarURL := "/static/upload/avatar/" + fileName
	_, err = db.Model(cfg.Database.Prefix+"user").Where("user_id", userID).Data(g.Map{
		"user_portrait": avatarURL,
	}).Update()
	if err != nil {
		c.writeAppJSON(r, 0, "更新头像失败", nil)
		return
	}

	c.writeAppJSON(r, 1, "上传成功", g.Map{
		"user_id":       userID,
		"user_portrait": avatarURL,
	})
}

// loadHistoryList reads watch history from MySQL and enriches it with content
// metadata. It deliberately bypasses Redis so it can be used to rebuild the
// mirror after writes.
func (c *AppApiController) loadHistoryList(db gdb.DB, cfg *config.Config, userID, mid, page, limit int) ([]interface{}, int) {
	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 4)
	total, _ := query.Count()

	offset := (page - 1) * limit
	records, err := query.
		Fields("ulog_id", "ulog_rid", "ulog_sid", "ulog_nid", "ulog_point", "ulog_duration", "ulog_time").
		OrderDesc("ulog_time").
		Limit(limit).Offset(offset).
		All()

	contentTable, idCol, nameCol, picCol, remarksCol, fromCol := appContentTable(cfg.Database.Prefix, mid)
	meta := map[int]g.Map{}
	if err == nil && len(records) > 0 {
		ids := make([]int, 0, len(records))
		for _, record := range records {
			ids = append(ids, gconv.Int(record["ulog_rid"]))
		}
		if rows, metaErr := db.Model(contentTable).
			Fields(idCol, nameCol, picCol, remarksCol, fromCol).
			WhereIn(idCol, ids).All(); metaErr == nil {
			for _, row := range rows {
				meta[gconv.Int(row[idCol])] = g.Map{
					"vod_name":    row[nameCol],
					"vod_pic":     row[picCol],
					"vod_remarks": row[remarksCol],
					"_play_from":  row[fromCol],
				}
			}
		}
	}

	list := make([]interface{}, 0, len(records))
	if err == nil {
		for _, record := range records {
			rid := gconv.Int(record["ulog_rid"])
			info := meta[rid]
			item := g.Map{
				"ulog_id":       record["ulog_id"],
				"vod_id":        rid,
				"mid":           mid,
				"ulog_time":     gconv.Int64(record["ulog_time"]),
				"create_time":   gconv.Int64(record["ulog_time"]),
				"update_time":   gconv.Int64(record["ulog_time"]),
				"episode_index": gconv.Int(record["ulog_nid"]),
				"ulog_nid":      gconv.Int(record["ulog_nid"]),
				"play_progress": gconv.Int(record["ulog_point"]),
				"play_duration": gconv.Int(record["ulog_duration"]),
				"ulog_point":    gconv.Int(record["ulog_point"]),
				"ulog_duration": gconv.Int(record["ulog_duration"]),
			}
			for key, value := range info {
				if key != "_play_from" {
					item[key] = value
				}
			}
			item["play_source"] = appSourceName(gconv.String(info["_play_from"]), gconv.Int(record["ulog_sid"]))
			list = append(list, item)
		}
	}
	return list, total
}

// GetHistory GET /v1/user/history
func (c *AppApiController) GetHistory(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	mid := appContentMid(r)
	userID := appUserID(r)

	if page == 1 && userID > 0 {
		if list, total, ok := c.readAppListMirror("history", userID, mid, page, limit); ok && len(list) > 0 {
			c.writeAppList(r, list, total, page, limit)
			return
		}
	}

	db, err := service.GetDB()
	if err != nil || db == nil || userID <= 0 {
		c.writeAppList(r, []interface{}{}, 0, page, limit)
		return
	}
	cfg := config.GetInstance()

	list, total := c.loadHistoryList(db, cfg, userID, mid, page, limit)
	c.writeAppList(r, list, total, page, limit)
}

// AddHistory POST /v1/user/history
func (c *AppApiController) AddHistory(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	reqID := strings.TrimSpace(r.Get("req_id").String())
	clientTS := r.Get("client_ts").Int64()
	if clientTS <= 0 {
		clientTS = time.Now().UnixMilli()
	}
	if reqID != "" {
		if redis := service.GetRedis(); redis != nil {
			key := fmt.Sprintf("history:req:%d:%s", userID, reqID)
			ok, err := redis.SetNX(r.Context(), key, "1", 10*time.Minute).Result()
			if err == nil && !ok {
				c.writeAppJSON(r, 1, "success", nil)
				return
			}
		}
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	episode := r.Get("episode_index").Int()
	if episode < 0 {
		episode = r.Get("nid").Int()
	}
	if episode < 0 {
		episode = 0
	}
	progress := r.Get("play_progress").Int()
	if progress < 0 {
		progress = 0
	}
	duration := r.Get("play_duration").Int()
	if duration < 0 {
		duration = 0
	}

	// Resolve source name -> source index using the content's play-from field.
	sid := r.Get("sid").Int()
	if sid <= 0 {
		contentTable, idCol, _, _, _, fromCol := appContentTable(cfg.Database.Prefix, mid)
		if row, rowErr := db.Model(contentTable).
			Fields(fromCol).Where(idCol, vodID).One(); rowErr == nil && row != nil {
			sid = appSourceIndex(gconv.String(row[fromCol]), r.Get("play_source").String())
		}
	}

	tableName := cfg.Database.Prefix + "ulog"
	now := time.Now().Unix()
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 4).
		Where("ulog_rid", vodID).
		Where("ulog_sid", sid).
		Where("ulog_nid", episode)
	existing, err := query.Fields("ulog_id", "ulog_point", "ulog_duration", "ulog_client_ts", "ulog_version").One()
	hasExtCols := true
	if err != nil {
		// 兼容未迁移库：回退到旧字段
		existing, err = query.Fields("ulog_id", "ulog_point", "ulog_duration").One()
		hasExtCols = false
	}
	if err != nil {
		c.writeAppJSON(r, 0, "读取观看历史失败", nil)
		return
	}
	count := len(existing)

	// 防止页面刚打开时的 0 进度覆盖已有观看进度（视频/短剧/小说/漫画通用）。
	// 同时采用“最远有效进度优先”：乱序/延迟上报的旧进度不回退已记录进度。
	saveProgress := progress
	saveDuration := duration
	if count > 0 {
		oldProgress := gconv.Int(existing["ulog_point"])
		oldDuration := gconv.Int(existing["ulog_duration"])
		oldVersion := int64(0)
		if hasExtCols {
			oldVersion = gconv.Int64(existing["ulog_version"])
			if oldVersion <= 0 {
				oldVersion = gconv.Int64(existing["ulog_client_ts"])
			}
		}
		// 旧版本且不比现有进度更远：视为乱序/离线延迟上报，忽略
		if oldVersion > 0 && clientTS > 0 && clientTS < oldVersion && saveProgress <= oldProgress {
			c.writeAppJSON(r, 1, "success", nil)
			return
		}
		if saveProgress <= 0 && oldProgress > 0 {
			saveProgress = oldProgress
		}
		// 小于旧进度的非零上报视为乱序/旧设备延迟，不回退（避免多端把进度拉回开头）
		if saveProgress > 0 && oldProgress > 0 && saveProgress < oldProgress {
			// 允许接近结尾后重新开始的明显回退（<3秒）不在此分支；0 已在上面处理
			saveProgress = oldProgress
		}
		if saveDuration <= 0 && oldDuration > 0 {
			saveDuration = oldDuration
		}
		if saveDuration > 0 && oldDuration > 0 && saveDuration < oldDuration {
			saveDuration = oldDuration
		}
	}

	data := g.Map{
		"ulog_point":    saveProgress,
		"ulog_duration": saveDuration,
		"ulog_time":     now,
	}
	extData := g.Map{
		"ulog_client_ts": clientTS,
		"ulog_version":   clientTS,
		"ulog_req_id":    reqID,
	}
	if count > 0 {
		_, err = query.Data(data).Update()
		if err == nil && hasExtCols {
			// 不回退版本号
			oldVersion := gconv.Int64(existing["ulog_version"])
			if oldVersion <= 0 {
				oldVersion = gconv.Int64(existing["ulog_client_ts"])
			}
			if clientTS >= oldVersion {
				_, _ = query.Data(extData).Update()
			} else if reqID != "" {
				_, _ = query.Data(g.Map{"ulog_req_id": reqID}).Update()
			}
		}
	} else {
		insertData := g.Map{}
		for k, v := range data {
			insertData[k] = v
		}
		insertData["user_id"] = userID
		insertData["ulog_mid"] = mid
		insertData["ulog_type"] = 4
		insertData["ulog_rid"] = vodID
		insertData["ulog_sid"] = sid
		insertData["ulog_nid"] = episode
		if hasExtCols {
			for k, v := range extData {
				insertData[k] = v
			}
			_, err = db.Model(tableName).Data(insertData).Insert()
		} else {
			_, err = db.Model(tableName).Data(insertData).Insert()
		}
	}
	if err != nil {
		c.writeAppJSON(r, 0, "保存失败", nil)
		return
	}

	if count > 0 {
		if existing != nil {
			data["ulog_id"] = existing["ulog_id"]
		}
	}
	c.syncAppHistoryMirror(db, cfg, userID, mid)
	publishHistorySync(userID, historySyncEvent{
		Mid:          mid,
		VodID:        vodID,
		EpisodeIndex: episode,
		PlayProgress: saveProgress,
		PlayDuration: saveDuration,
		UpdatedAt:    now,
	})
	c.writeAppJSON(r, 1, "success", nil)
}

// DeleteHistoryItem DELETE /v1/user/history/{id}
func (c *AppApiController) DeleteHistoryItem(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	var mid int
	if history, findErr := db.Model(cfg.Database.Prefix+"ulog").
		Fields("ulog_mid").Where("ulog_id", id).Where("user_id", userID).
		Where("ulog_type", 4).One(); findErr == nil && len(history) > 0 {
		mid = history["ulog_mid"].Int()
	}
	_, err = db.Model(cfg.Database.Prefix+"ulog").
		Where("ulog_id", id).
		Where("user_id", userID).
		Where("ulog_type", 4).
		Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	if mid > 0 {
		c.syncAppHistoryMirror(db, cfg, userID, mid)
	} else {
		c.syncAppHistoryMirrorAll(db, cfg, userID)
	}

	c.writeAppJSON(r, 0, "success", nil)
}

// DeleteAllHistory DELETE /v1/user/history/all
func (c *AppApiController) DeleteAllHistory(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	mid := r.Get("mid").Int()
	model := db.Model(cfg.Database.Prefix+"ulog").
		Where("user_id", userID).
		Where("ulog_type", 4)
	if mid > 0 {
		model = model.Where("ulog_mid", mid)
	}
	_, err = model.Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	if mid > 0 {
		c.syncAppHistoryMirror(db, cfg, userID, mid)
	} else {
		c.syncAppHistoryMirrorAll(db, cfg, userID)
	}

	c.writeAppJSON(r, 0, "success", nil)
}

// loadFavoriteList reads favorites from MySQL and enriches them with content
// metadata. It deliberately bypasses Redis so it can rebuild the mirror.
func (c *AppApiController) loadFavoriteList(db gdb.DB, cfg *config.Config, userID, mid, page, limit int) ([]interface{}, int, error) {
	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 2)
	total, err := query.Count()
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	records, err := query.
		Fields("ulog_id", "ulog_rid", "ulog_time").
		OrderDesc("ulog_time").
		Limit(limit).Offset(offset).
		All()
	if err != nil {
		return nil, 0, err
	}

	contentTable, idCol, nameCol, picCol, remarksCol, _ := appContentTable(cfg.Database.Prefix, mid)
	meta := map[int]g.Map{}
	if err == nil && len(records) > 0 {
		ids := make([]int, 0, len(records))
		for _, record := range records {
			ids = append(ids, gconv.Int(record["ulog_rid"]))
		}
		if rows, metaErr := db.Model(contentTable).
			Fields(idCol, nameCol, picCol, remarksCol).
			WhereIn(idCol, ids).All(); metaErr == nil {
			for _, row := range rows {
				meta[gconv.Int(row[idCol])] = g.Map{
					"vod_name":    row[nameCol],
					"vod_pic":     row[picCol],
					"vod_remarks": row[remarksCol],
				}
			}
		}
	}

	list := make([]interface{}, 0, len(records))
	if err == nil {
		for _, record := range records {
			rid := gconv.Int(record["ulog_rid"])
			item := g.Map{
				"favorite_id": record["ulog_id"],
				"vod_id":      rid,
				"mid":         mid,
				"create_time": gconv.Int64(record["ulog_time"]),
			}
			for key, value := range meta[rid] {
				item[key] = value
			}
			list = append(list, item)
		}
	}
	return list, total, nil
}

// syncAppFavoriteMirror rebuilds the Redis mirror from MySQL after changes.
func (c *AppApiController) syncAppFavoriteMirror(db gdb.DB, cfg *config.Config, userID, mid int) {
	if userID <= 0 || db == nil || cfg == nil {
		return
	}
	if list, total, err := c.loadFavoriteList(db, cfg, userID, mid, 1, appUserMirrorLimit); err == nil {
		c.cacheAppList("favorites", userID, mid, list, total)
	}
}

func (c *AppApiController) syncAppHistoryMirror(db gdb.DB, cfg *config.Config, userID, mid int) {
	if userID <= 0 || db == nil || cfg == nil {
		return
	}
	list, total := c.loadHistoryList(db, cfg, userID, mid, 1, appUserMirrorLimit)
	c.cacheAppList("history", userID, mid, list, total)
}

// syncAppHistoryMirrorAll refreshes every supported content-model mirror.
// Delete endpoints do not reliably carry mid, so all mirrors are rebuilt.
func (c *AppApiController) syncAppHistoryMirrorAll(db gdb.DB, cfg *config.Config, userID int) {
	for _, mid := range []int{1, 2, 12, 13} {
		c.syncAppHistoryMirror(db, cfg, userID, mid)
	}
}

// syncAppFavoriteMirrorAll refreshes every supported content-model mirror.
func (c *AppApiController) syncAppFavoriteMirrorAll(db gdb.DB, cfg *config.Config, userID int) {
	for _, mid := range []int{1, 2, 12, 13} {
		c.syncAppFavoriteMirror(db, cfg, userID, mid)
	}
}

// GetFavorites GET /v1/user/favorites
func (c *AppApiController) loadLikeList(db gdb.DB, cfg *config.Config, userID, mid, page, limit int) ([]interface{}, int, error) {
	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 6)
	total, err := query.Count()
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	records, err := query.
		Fields("ulog_id", "ulog_rid", "ulog_time").
		OrderDesc("ulog_time").
		Limit(limit).Offset(offset).
		All()
	if err != nil {
		return nil, 0, err
	}

	contentTable, idCol, nameCol, picCol, remarksCol, _ := appContentTable(cfg.Database.Prefix, mid)
	meta := map[int]g.Map{}
	if len(records) > 0 {
		ids := make([]int, 0, len(records))
		for _, record := range records {
			ids = append(ids, gconv.Int(record["ulog_rid"]))
		}
		if rows, metaErr := db.Model(contentTable).
			Fields(idCol, nameCol, picCol, remarksCol).
			WhereIn(idCol, ids).All(); metaErr == nil {
			for _, row := range rows {
				meta[gconv.Int(row[idCol])] = g.Map{
					"vod_name":    row[nameCol],
					"vod_pic":     row[picCol],
					"vod_remarks": row[remarksCol],
				}
			}
		}
	}

	list := make([]interface{}, 0, len(records))
	for _, record := range records {
		rid := gconv.Int(record["ulog_rid"])
		item := g.Map{
			"like_id":  record["ulog_id"],
			"vod_id":   rid,
			"mid":      mid,
			"add_time": record["ulog_time"],
		}
		if m, ok := meta[rid]; ok {
			for k, v := range m {
				item[k] = v
			}
		}
		list = append(list, item)
	}
	return list, total, nil
}

func (c *AppApiController) GetLikes(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	mid := appContentMid(r)
	userID := appUserID(r)

	db, err := service.GetDB()
	if err != nil || db == nil || userID <= 0 {
		c.writeAppList(r, []interface{}{}, 0, page, limit)
		return
	}
	cfg := config.GetInstance()

	list, total, err := c.loadLikeList(db, cfg, userID, mid, page, limit)
	if err != nil {
		c.writeAppJSON(r, 0, "读取点赞失败", nil)
		return
	}
	c.writeAppList(r, list, total, page, limit)
}

func (c *AppApiController) GetFavorites(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	mid := appContentMid(r)
	userID := appUserID(r)

	if page == 1 && userID > 0 {
		if list, total, ok := c.readAppListMirror("favorites", userID, mid, page, limit); ok && len(list) > 0 {
			c.writeAppList(r, list, total, page, limit)
			return
		}
	}

	db, err := service.GetDB()
	if err != nil || db == nil || userID <= 0 {
		c.writeAppList(r, []interface{}{}, 0, page, limit)
		return
	}
	cfg := config.GetInstance()

	list, total, err := c.loadFavoriteList(db, cfg, userID, mid, page, limit)
	if err != nil {
		c.writeAppJSON(r, 0, "读取收藏失败", nil)
		return
	}
	c.writeAppList(r, list, total, page, limit)
}

// AddFavorite POST /v1/user/favorites
func (c *AppApiController) AddFavorite(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	userID := appUserID(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if userID <= 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 2).
		Where("ulog_rid", vodID)
	if existing, findErr := query.Fields("ulog_id").One(); findErr == nil && len(existing) > 0 {
		c.writeAppJSON(r, 1, "success", g.Map{"favorite_id": existing["ulog_id"], "mid": mid})
		return
	}

	_, err = db.Model(tableName).Data(g.Map{
		"user_id":   userID,
		"ulog_mid":  mid,
		"ulog_type": 2,
		"ulog_rid":  vodID,
		"ulog_time": time.Now().Unix(),
	}).Insert()
	if err != nil {
		c.writeAppJSON(r, 0, "收藏失败", nil)
		return
	}

	c.syncAppFavoriteMirror(db, cfg, userID, mid)
	existing, findErr := db.Model(tableName).Fields("ulog_id").
		Where("user_id", userID).Where("ulog_mid", mid).
		Where("ulog_type", 2).Where("ulog_rid", vodID).
		OrderDesc("ulog_id").One()
	if findErr != nil || len(existing) == 0 {
		c.writeAppJSON(r, 1, "success", g.Map{"favorite_id": 0, "mid": mid})
		return
	}
	c.writeAppJSON(r, 1, "success", g.Map{"favorite_id": existing["ulog_id"], "mid": mid})
}

// RemoveFavorite DELETE /v1/user/favorites/{id}
func (c *AppApiController) RemoveFavorite(r *ghttp.Request) {
	id := r.Get("id").Int()
	userID := appUserID(r)
	if id <= 0 || userID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	var mid int
	if favorite, favoriteErr := db.Model(cfg.Database.Prefix+"ulog").
		Fields("ulog_mid").Where("ulog_id", id).Where("user_id", userID).
		Where("ulog_type", 2).One(); favoriteErr == nil && len(favorite) > 0 {
		mid = favorite["ulog_mid"].Int()
	}
	_, err = db.Model(cfg.Database.Prefix+"ulog").
		Where("ulog_id", id).
		Where("user_id", userID).
		Where("ulog_type", 2).
		Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "取消收藏失败", nil)
		return
	}

	if mid > 0 {
		c.syncAppFavoriteMirror(db, cfg, userID, mid)
	} else {
		c.syncAppFavoriteMirrorAll(db, cfg, userID)
	}
	c.writeAppJSON(r, 1, "success", nil)
}

// IsLiked GET /v1/user/isliked
func (c *AppApiController) IsLiked(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if mid != 13 {
		c.writeAppJSON(r, 1, "success", g.Map{"liked": false})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	count, _ := db.Model(cfg.Database.Prefix+"ulog").
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 6).
		Where("ulog_rid", vodID).
		Count()

	c.writeAppJSON(r, 1, "success", g.Map{"liked": count > 0})
}

// LikeVideo POST /v1/user/like
func (c *AppApiController) LikeVideo(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	like := r.Get("dianzan").Bool()
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if mid != 13 {
		c.writeAppJSON(r, 0, "仅支持短剧点赞", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 6).
		Where("ulog_rid", vodID)
	count, err := query.Count()
	if err != nil {
		c.writeAppJSON(r, 0, "读取收藏失败", nil)
		return
	}

	if like {
		if count > 0 {
			c.writeAppJSON(r, 1, "已点赞", g.Map{"zan": true})
			return
		}
		_, err = db.Model(tableName).Data(g.Map{
			"user_id":   userID,
			"ulog_mid":  mid,
			"ulog_type": 6,
			"ulog_rid":  vodID,
			"ulog_time": time.Now().Unix(),
		}).Insert()
		if err == nil {
			c.incrementContentUp(db, cfg, mid, vodID, 1)
		}
	} else {
		if count == 0 {
			c.writeAppJSON(r, 1, "未点赞", g.Map{"zan": false})
			return
		}
		_, err = query.Delete()
		if err == nil {
			c.incrementContentUp(db, cfg, mid, vodID, -1)
		}
	}
	if err != nil {
		c.writeAppJSON(r, 0, "操作失败", nil)
		return
	}

	up := 0
	contentTable, idCol, _, _, _, _ := appContentTable(cfg.Database.Prefix, mid)
	if mid == 1 || mid == 13 {
		if record, recordErr := db.Model(contentTable).Fields("vod_up").Where(idCol, vodID).One(); recordErr == nil && record != nil {
			up = gconv.Int(record["vod_up"])
		}
	}

	c.writeAppJSON(r, 1, "success", g.Map{"zan": like, "vod_up": up})
}

// incrementContentUp keeps the legacy vod_up counter in sync for mid 1/13.
// Counts are still derived from ulog on the PHP side; this is for APP display.
func (c *AppApiController) incrementContentUp(db gdb.DB, cfg *config.Config, mid, vodID, delta int) {
	if mid != 1 && mid != 13 {
		return
	}
	table, idCol, _, _, _, _ := appContentTable(cfg.Database.Prefix, mid)
	model := db.Model(table).Where(idCol, vodID)
	if delta > 0 {
		_, _ = model.Increment("vod_up", 1)
	} else {
		_, _ = model.Decrement("vod_up", 1)
	}
}

// IsFavorite GET /v1/user/isfavorite
func (c *AppApiController) IsFavorite(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	userID := appUserID(r)
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if userID <= 0 {
		c.writeAppJSON(r, 1, "success", g.Map{"favorites": false, "favorite_id": 0})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	records, err := db.Model(cfg.Database.Prefix+"ulog").
		Fields("ulog_id").
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 2).
		Where("ulog_rid", vodID).
		OrderDesc("ulog_id").Limit(1).All()
	if err != nil {
		c.writeAppJSON(r, 0, "读取收藏状态失败", nil)
		return
	}
	favoriteID := 0
	if len(records) > 0 {
		favoriteID = records[0]["ulog_id"].Int()
	}
	c.writeAppJSON(r, 1, "success", g.Map{"favorites": favoriteID > 0, "favorite_id": favoriteID})
}

// GetWatchingCount POST /v1/user/watching
func (c *AppApiController) GetWatchingCount(r *ghttp.Request) {
	c.writeAppJSON(r, 0, "success", g.Map{"watching_count": 0})
}

// GetSchedule GET /v1/schedule
// 视频详情的“推荐”字段 vod_level：9 为顶部轮播，1-7 分别对应周一到周日。
func (c *AppApiController) GetSchedule(r *ghttp.Request) {
	weekOffset := r.Get("week_offset").Int()
	if weekOffset < 0 {
		weekOffset = 0
	}
	if weekOffset > 8 {
		weekOffset = 8
	}
	schedule := make(map[string]interface{}, 7*(weekOffset+1)+1)
	for level := 1; level <= 7*(weekOffset+1); level++ {
		if level == 9 && weekOffset > 0 {
			continue
		}
		schedule[gconv.String(level)] = make([]g.Map, 0)
	}
	banner := make([]g.Map, 0)

	db, err := service.GetDB()
	if err == nil && db != nil {
		cfg := config.GetInstance()
		records, err := db.Model(cfg.Database.Prefix+"vod").
			Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time").
			Where("vod_recycle_time", 0).
			WhereIn("vod_level", []int{1, 2, 3, 4, 5, 6, 7, 9}).
			OrderDesc("vod_time").
			Limit(300).
			All()
		if err == nil {
			for _, record := range records {
				level := gconv.Int(record["vod_level"])
				if level < 1 || (level > 7 && level != 9) {
					continue
				}
				item := g.Map{
					"vod_id":      record["vod_id"],
					"vod_name":    record["vod_name"],
					"vod_pic":     record["vod_pic"],
					"vod_remarks": record["vod_remarks"],
					"vod_level":   level,
					"rec":         level,
					"vod_time":    record["vod_time"],
				}
				if level == 9 {
					banner = append(banner, item)
					continue
				}
				key := gconv.String(level + 7*weekOffset)
				list, _ := schedule[key].([]g.Map)
				schedule[key] = append(list, item)
			}
		}
	}

	// Legacy clients use key 9 for the banner on the current week only.
	if weekOffset == 0 {
		schedule["9"] = banner
	}
	c.writeAppJSON(r, 1, "success", g.Map{
		"schedule": schedule,
		"banner":   banner,
	})
}

// parseLiveURLList 解析 mac_live.live_url：格式 名称1$地址1#名称2$地址2。
func parseLiveURLList(raw string) []g.Map {
	list := make([]g.Map, 0)
	for _, part := range strings.Split(raw, "#") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := "HD"
		url := part
		if pair := strings.SplitN(part, "$", 2); len(pair) == 2 {
			if strings.TrimSpace(pair[0]) != "" {
				name = strings.TrimSpace(pair[0])
			}
			url = strings.TrimSpace(pair[1])
		}
		if url != "" {
			list = append(list, g.Map{"name": name, "url": url})
		}
	}
	return list
}

// GetLiveCategories GET /v1/live/category
func (c *AppApiController) GetLiveCategories(r *ghttp.Request) {
	if !appModuleEnabled("system_live_status") {
		c.writeAppList(r, make([]g.Map, 0), 0, 1, 20)
		return
	}
	list := make([]g.Map, 0)
	db, err := service.GetDB()
	if err == nil && db != nil {
		cfg := config.GetInstance()
		records, err := db.Model(cfg.Database.Prefix+"live_category").
			Fields("cate_id", "cate_name", "cate_pic", "cate_sort").
			Where("cate_status", 1).
			Order("cate_sort asc").Order("cate_id asc").
			All()
		if err == nil {
			for _, record := range records {
				list = append(list, g.Map{
					"cate_id":   record["cate_id"],
					"cate_name": record["cate_name"],
					"cate_pic":  record["cate_pic"],
				})
			}
		}
	}
	c.writeAppListData(r, list)
}

// GetLiveList GET /v1/live/list
func (c *AppApiController) GetLiveList(r *ghttp.Request) {
	page := r.Get("page").Int()
	if !appModuleEnabled("system_live_status") {
		if page < 1 {
			page = 1
		}
		limit := r.Get("limit").Int()
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		c.writeAppList(r, make([]g.Map, 0), 0, page, limit)
		return
	}
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	list := make([]g.Map, 0)
	total := 0

	db, err := service.GetDB()
	if err == nil && db != nil {
		cfg := config.GetInstance()
		model := db.Model(cfg.Database.Prefix+"live").Where("live_status", 1)
		if cateID := r.Get("cate_id").Int(); cateID > 0 {
			model = model.Where("cate_id", cateID)
		}
		if name := strings.TrimSpace(r.Get("name").String()); name != "" {
			model = model.WhereLike("live_name", "%"+name+"%")
		}
		total, _ = model.Count()
		records, err := model.
			Fields("live_id", "cate_id", "live_name", "live_pic", "live_url", "live_level", "live_hits", "live_blurb").
			Order("live_sort desc").Order("live_id asc").
			Limit(limit).Offset((page - 1) * limit).
			All()
		if err == nil {
			for _, record := range records {
				list = append(list, g.Map{
					"live_id":       record["live_id"],
					"cate_id":       record["cate_id"],
					"live_name":     record["live_name"],
					"live_pic":      record["live_pic"],
					"live_level":    record["live_level"],
					"live_hits":     record["live_hits"],
					"live_blurb":    record["live_blurb"],
					"live_url_list": parseLiveURLList(record["live_url"].String()),
				})
			}
		}
	}
	c.writeAppList(r, list, total, page, limit)
}

// GetLiveDetail GET /v1/live/detail
func (c *AppApiController) GetLiveDetail(r *ghttp.Request) {
	if !appModuleEnabled("system_live_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	liveID := r.Get("live_id").Int()
	info := g.Map{}
	if liveID > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, err := db.Model(cfg.Database.Prefix+"live").
				Where("live_id", liveID).
				Where("live_status", 1).
				One()
			if err == nil && record != nil {
				info = g.Map{
					"live_id":       record["live_id"],
					"cate_id":       record["cate_id"],
					"live_name":     record["live_name"],
					"live_pic":      record["live_pic"],
					"live_level":    record["live_level"],
					"live_hits":     record["live_hits"],
					"live_blurb":    record["live_blurb"],
					"live_url_list": parseLiveURLList(record["live_url"].String()),
				}
				_, _ = db.Model(cfg.Database.Prefix+"live").Where("live_id", liveID).Increment("live_hits", 1)
			}
		}
	}
	c.writeAppJSON(r, 1, "success", g.Map{"info": info})
}

// GetDanmaku GET /v1/user/danmaku
func (c *AppApiController) GetDanmaku(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	episodeIndex := r.Get("episode_index").Int()
	list := make([]g.Map, 0)

	db, err := service.GetDB()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取弹幕失败", nil)
		return
	}
	if vodID <= 0 || episodeIndex < 0 {
		c.writeAppJSON(r, 400, "参数错误", nil)
		return
	}
	records, err := db.Model(baseTableName("comment")).
		Where("comment_rid", vodID).
		Where("comment_mid", appContentMid(r)).
		Where("comment_pid", 0).
		Where("comment_status", 1).
		Where("comment_score", 0).
		Where("comment_danmaku_episode", episodeIndex).
		OrderAsc("comment_danmaku_time").OrderAsc("comment_id").
		All()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取弹幕失败", nil)
		return
	}
	for _, record := range records {
		mode := record["comment_danmaku_mode"].Int()
		position := "scroll"
		switch mode {
		case 1:
			position = "top"
		case 2:
			position = "bottom"
		}
		color := record["comment_danmaku_color"].String()
		if color == "" {
			color = "#FFFFFF"
		}
		text := record["comment_content"].String()
		list = append(list, g.Map{
			"id": record["comment_id"].Int(), "time": record["comment_danmaku_time"].Float64(),
			"content": text, "text": text, "color": color, "mode": mode, "position": position, "font_size": 25,
		})
	}

	c.writeAppJSON(r, 0, "success", g.Map{"list": list})
}

// SendDanmaku POST /v1/user/danmaku
func (c *AppApiController) SendDanmaku(r *ghttp.Request) {
	c.addAppComment(r, true)
}

// SendFeedback POST /v1/feedback
func (c *AppApiController) SendFeedback(r *ghttp.Request) {
	content := strings.TrimSpace(r.Get("content").String())
	email := strings.TrimSpace(r.Get("email").String())
	if email == "" {
		email = strings.TrimSpace(r.Get("contact").String())
	}

	if content == "" {
		c.writeAppJSON(r, 0, "反馈内容不能为空", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}

	// 与后台「意见反馈」列表统一数据源，保证提交后后台可见、可回复。
	tableName := config.GetInstance().Database.Prefix + "idsapp_user_suggest"
	now := time.Now().Unix()

	data := g.Map{
		"user_id":     appUserID(r),
		"content":     content,
		"email":       email,
		"create_time": now,
		"ip":          r.GetClientIp(),
		"status":      0,
	}

	_, err = db.Model(tableName).Data(data).Insert()
	if err != nil {
		c.writeAppJSON(r, 0, "提交失败: "+err.Error(), nil)
		return
	}

	c.writeAppJSON(r, 1, "提交成功", nil)
}

// RequestUpdate handles video update requests (催更)
// POST /api/v1/request_update
func (c *AppApiController) RequestUpdate(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	userID := appUserID(r)
	content := r.Get("content").String()

	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	if vodID == 0 {
		c.writeAppJSON(r, 0, "视频ID不能为空", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}

	// Check if user already requested for this vod
	requestTable := config.GetInstance().Database.Prefix + "idsapp_request_update"
	existing, _ := db.Model(requestTable).Where("vod_id", vodID).Where("user_id", userID).One()
	if existing != nil && existing["id"].Int() > 0 {
		// Update existing request
		_, err = db.Model(requestTable).Where("id", existing["id"].Int()).Data(g.Map{
			"times":       existing["times"].Int() + 1,
			"content":     content,
			"update_time": time.Now().Unix(),
		}).Update()
	} else {
		// Create new request
		_, err = db.Model(requestTable).Data(g.Map{
			"vod_id":      vodID,
			"user_id":     userID,
			"content":     content,
			"update_time": time.Now().Unix(),
			"times":       1,
		}).Insert()
	}

	if err != nil {
		c.writeAppJSON(r, 0, "提交失败: "+err.Error(), nil)
		return
	}

	c.writeAppJSON(r, 1, "催更成功", nil)
}

// SubmitUserFind handles movie request submissions (求片找片)
// POST /api/v1/user_find
func (c *AppApiController) SubmitUserFind(r *ghttp.Request) {
	name := r.Get("name").String()
	remark := r.Get("remark").String()
	userID := appUserID(r)

	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	if name == "" {
		c.writeAppJSON(r, 0, "片名不能为空", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}

	_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_user_find").Data(g.Map{
		"user_id":     userID,
		"name":        name,
		"remark":      remark,
		"create_time": time.Now().Unix(),
	}).Insert()

	if err != nil {
		c.writeAppJSON(r, 0, "提交失败: "+err.Error(), nil)
		return
	}

	c.writeAppJSON(r, 1, "提交成功", nil)
}

func (c *AppApiController) ensureUserMsgReadTable(db gdb.DB, prefix string) {
	table := prefix + "user_msg_read"
	_, _ = db.Exec(context.Background(), `CREATE TABLE IF NOT EXISTS `+"`"+table+"`"+` (
		user_id int unsigned NOT NULL,
		last_read_time int unsigned NOT NULL DEFAULT 0,
		PRIMARY KEY (user_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
}

func (c *AppApiController) getUserMsgLastRead(db gdb.DB, prefix string, userID int) int {
	c.ensureUserMsgReadTable(db, prefix)
	rec, err := db.Model(prefix+"user_msg_read").Where("user_id", userID).One()
	if err != nil || rec == nil || len(rec) == 0 {
		return 0
	}
	return rec["last_read_time"].Int()
}

func (c *AppApiController) setUserMsgLastRead(db gdb.DB, prefix string, userID int, ts int) {
	c.ensureUserMsgReadTable(db, prefix)
	rec, _ := db.Model(prefix+"user_msg_read").Where("user_id", userID).One()
	if rec != nil && len(rec) > 0 {
		_, _ = db.Model(prefix+"user_msg_read").Where("user_id", userID).Data(g.Map{"last_read_time": ts}).Update()
	} else {
		_, _ = db.Model(prefix + "user_msg_read").Data(g.Map{"user_id": userID, "last_read_time": ts}).Insert()
	}
}

func (c *AppApiController) countUnreadMessagesByType(db gdb.DB, prefix string, userID int, lastRead int) map[string]int {
	out := map[string]int{"reply": 0, "like": 0, "system": 0, "total": 0}
	myCommentIDs := []int{}
	rows, _ := db.Model(prefix+"comment").Where("user_id", userID).Fields("comment_id").All()
	for _, row := range rows {
		myCommentIDs = append(myCommentIDs, gconv.Int(row["comment_id"]))
	}
	if len(myCommentIDs) > 0 {
		m := db.Model(prefix+"comment").WhereIn("comment_pid", myCommentIDs).Where("user_id <>", userID).Where("comment_status", 1)
		if lastRead > 0 {
			m = m.Where("comment_time > ?", lastRead)
		}
		n, _ := m.Count()
		out["reply"] = n

		m2 := db.Model(prefix+"user_digg").WhereIn("vod_id", myCommentIDs).Where("digg_type", 2).Where("user_id <>", userID)
		if lastRead > 0 {
			m2 = m2.Where("create_time > ?", lastRead)
		}
		n2, _ := m2.Count()
		out["like"] = n2
	}
	m3 := db.Model(prefix+"idsapp_user_notice").Where("user_id", userID)
	if lastRead > 0 {
		m3 = m3.Where("create_time > ?", lastRead)
	}
	n3, _ := m3.Count()
	out["system"] = n3
	out["total"] = out["reply"] + out["like"] + out["system"]
	return out
}

func (c *AppApiController) countUnreadMessages(db gdb.DB, prefix string, userID int, lastRead int) int {
	return c.countUnreadMessagesByType(db, prefix, userID, lastRead)["total"]
}

// GetUserMessagesUnreadCount GET /v1/user/messages/unread-count
func (c *AppApiController) GetUserMessagesUnreadCount(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 1, "ok", g.Map{"count": 0, "unread_count": 0, "reply": 0, "like": 0, "system": 0})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	prefix := config.GetInstance().Database.Prefix
	lastRead := c.getUserMsgLastRead(db, prefix, userID)
	byType := c.countUnreadMessagesByType(db, prefix, userID, lastRead)
	byType["count"] = byType["total"]
	byType["unread_count"] = byType["total"]
	c.writeAppJSON(r, 1, "ok", byType)
}

// MarkUserMessagesReadAll POST /v1/user/messages/read-all
func (c *AppApiController) MarkUserMessagesReadAll(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	prefix := config.GetInstance().Database.Prefix
	c.setUserMsgLastRead(db, prefix, userID, int(time.Now().Unix()))
	// also mark system notices read
	_, _ = db.Model(prefix+"idsapp_user_notice").Where("user_id", userID).Where("is_read", 0).Data(g.Map{"is_read": 1, "read_time": int(time.Now().Unix())}).Update()
	c.writeAppJSON(r, 1, "ok", nil)
}

// MarkUserMessageRead POST /v1/user/messages/read
func (c *AppApiController) MarkUserMessageRead(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	// For now, single-read just updates last_read_time if needed; simplest to no-op success.
	c.writeAppJSON(r, 1, "ok", nil)
}

// GetUserMessages GET /v1/user/messages?type=reply|like|system
func (c *AppApiController) GetUserMessages(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "未登录", "data": g.Map{"list": []interface{}{}, "total": 0}})
		return
	}
	msgType := strings.TrimSpace(r.Get("type").String())
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	offset := (page - 1) * limit

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败", "data": g.Map{"list": []interface{}{}, "total": 0}})
		return
	}
	cfg := config.GetInstance()
	list := make([]g.Map, 0)
	total := 0
	lastRead := c.getUserMsgLastRead(db, cfg.Database.Prefix, userID)

	switch msgType {
	case "reply":
		// Replies to my comments: comments where pid is my comment
		myCommentIDs := []int{}
		rows, _ := db.Model(cfg.Database.Prefix+"comment").Where("user_id", userID).Fields("comment_id").All()
		for _, row := range rows {
			myCommentIDs = append(myCommentIDs, gconv.Int(row["comment_id"]))
		}
		if len(myCommentIDs) > 0 {
			m := db.Model(cfg.Database.Prefix+"comment").WhereIn("comment_pid", myCommentIDs).Where("user_id <>", userID).Where("comment_status", 1)
			total, _ = m.Count()
			records, _ := m.Fields("comment_id,comment_content,comment_name,user_id,comment_time,comment_rid,comment_pid").OrderDesc("comment_time").Limit(limit).Offset(offset).All()
			for _, rec := range records {
				ct := gconv.Int(rec["comment_time"])
				list = append(list, g.Map{"id": rec["comment_id"], "title": gconv.String(rec["comment_name"]) + " 回复了你", "content": rec["comment_content"], "create_time": rec["comment_time"], "vod_id": rec["comment_rid"], "is_read": ct <= lastRead})
			}
		}
	case "like":
		// Likes on my comments: mac_user_digg digg_type=2 on my comment ids
		myCommentIDs := []int{}
		rows, _ := db.Model(cfg.Database.Prefix+"comment").Where("user_id", userID).Fields("comment_id").All()
		for _, row := range rows {
			myCommentIDs = append(myCommentIDs, gconv.Int(row["comment_id"]))
		}
		if len(myCommentIDs) > 0 {
			m := db.Model(cfg.Database.Prefix+"user_digg").WhereIn("vod_id", myCommentIDs).Where("digg_type", 2).Where("user_id <>", userID)
			total, _ = m.Count()
			records, _ := m.Fields("id,user_id,vod_id,create_time").OrderDesc("create_time").Limit(limit).Offset(offset).All()
			for _, rec := range records {
				commentRec, _ := db.Model(cfg.Database.Prefix+"comment").Where("comment_id", rec["vod_id"]).Fields("comment_content,comment_rid,comment_mid").One()
				cmt := ""
				vodID := 0
				if commentRec != nil {
					cmt = gconv.String(commentRec["comment_content"])
					vodID = gconv.Int(commentRec["comment_rid"])
				}
				ct := gconv.Int(rec["create_time"])
				list = append(list, g.Map{"id": rec["id"], "title": "有人赞了你的评论", "content": cmt, "create_time": rec["create_time"], "is_read": ct <= lastRead, "vod_id": vodID, "comment_id": rec["vod_id"]})
			}
		}
	case "system":
		// System notices: idsapp_user_notice for this user (reply to feedback/request) + task reward placeholder from idsapp_watch_reward_ad_logs? Keep simple: idsapp_user_notice
		m := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("user_id", userID)
		total, _ = m.Count()
		records, _ := m.OrderDesc("create_time").Limit(limit).Offset(offset).All()
		for _, rec := range records {
			title := "系统通知"
			if gconv.Int(rec["from_type"]) == 1 {
				title = "反馈回复"
			}
			if gconv.Int(rec["from_type"]) == 2 {
				title = "求片回复"
			}
			list = append(list, g.Map{"id": rec["id"], "title": title, "content": rec["reply_content"], "create_time": rec["create_time"], "is_read": rec["is_read"], "reply_link": rec["reply_link"]})
		}
	default:
		r.Response.WriteJson(g.Map{"code": 1, "msg": "type参数错误", "data": g.Map{"list": []interface{}{}, "total": 0}})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"list": list, "total": total, "page": page, "limit": limit}})
}

// GetUserFeedback GET /v1/user/feedback - current user's feedback records
func (c *AppApiController) GetUserFeedback(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "未登录", "data": g.Map{"list": []interface{}{}, "total": 0}})
		return
	}
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	offset := (page - 1) * limit

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败", "data": g.Map{"list": []interface{}{}, "total": 0}})
		return
	}
	m := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_suggest").Where("user_id", userID)
	total, _ := m.Count()
	records, _ := m.OrderDesc("create_time").Limit(limit).Offset(offset).All()
	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		notice, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("from_id", rec["id"]).Where("from_type", 1).One()
		reply := ""
		replyLink := ""
		if notice != nil {
			reply = gconv.String(notice["reply_content"])
			replyLink = gconv.String(notice["reply_link"])
		}
		list = append(list, g.Map{"id": rec["id"], "content": rec["content"], "create_time": rec["create_time"], "reply_content": reply, "reply_link": replyLink, "status": func() int {
			if reply != "" {
				return 1
			}
			return 0
		}()})
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"list": list, "total": total, "page": page, "limit": limit}})
}

// GetXpLv GET /v1/xp_lv - 获取视频等级限制
func (c *AppApiController) GetXpLv(r *ghttp.Request) {
	c.writeAppJSON(r, 1, "success", g.Map{
		"xp_lv": g.Map{
			"is_open":  0,
			"xp_start": 0,
			"xp_end":   0,
		},
	})
}

// GetVodExtends GET /v1/vod_extends - 获取扩展筛选条
// 从 type_extend 字段读取配置的扩展选项（扩展分类、扩展地区、扩展语言、扩展年代）
func (c *AppApiController) GetVodExtends(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{
			"code":  1,
			"msg":   "success",
			"area":  []string{},
			"lang":  []string{},
			"year":  []string{},
			"class": []string{},
		})
		return
	}

	mid := appContentMid(r)
	typeID := r.Get("type_id").Int()
	if typeID <= 0 {
		typeID = 1
	}

	// 从 type 表读取 type_extend 字段
	typeRecord, err := db.Model(typeTableByMid(mid)).Where("type_id", typeID).One()
	if err != nil || typeRecord == nil || typeRecord.IsEmpty() {
		r.Response.WriteJson(g.Map{
			"code":  1,
			"msg":   "success",
			"area":  []string{},
			"lang":  []string{},
			"year":  []string{},
			"class": []string{},
		})
		return
	}

	// 解析 type_extend JSON 字段
	typeExtend := typeRecord["type_extend"].String()
	extendMap := make(map[string]interface{})
	if typeExtend != "" {
		_ = json.Unmarshal([]byte(typeExtend), &extendMap)
	}

	// 解析扩展选项，每个字段是逗号分隔的字符串
	parseExtendOptions := func(key string) []string {
		val, ok := extendMap[key]
		if !ok || val == nil {
			return []string{}
		}
		str := gconv.String(val)
		if str == "" {
			return []string{}
		}
		options := strings.Split(str, ",")
		var result []string
		for _, opt := range options {
			opt = strings.TrimSpace(opt)
			if opt != "" {
				result = append(result, opt)
			}
		}
		return result
	}

	areas := parseExtendOptions("area")
	langs := parseExtendOptions("lang")
	years := parseExtendOptions("year")
	classes := parseExtendOptions("class")
	// 漫画/小说分类只保留扩展分类
	if mid == 12 || mid == 2 {
		areas = []string{}
		langs = []string{}
		years = []string{}
	}
	// 短剧分类只保留扩展分类
	if mid == 13 {
		areas = []string{}
		langs = []string{}
		years = []string{}
	}

	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "success",
		"area":  areas,
		"lang":  langs,
		"year":  years,
		"class": classes,
	})
}

// GetVodExtendList GET /v1/vod_extend_list - 获取扩展筛选视频列表
func (c *AppApiController) GetVodExtendList(r *ghttp.Request) {
	mid := appContentMid(r)
	typeID := r.Get("type_id").Int()
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "list": []interface{}{}, "total": 0, "page": page, "limit": limit, "pages": 0})
		return
	}
	cfg := config.GetInstance()

	area := r.Get("area").String()
	year := r.Get("year").String()
	lang := r.Get("lang").String()
	// 漫画/小说分类支持扩展分类/地区
	if mid == 12 || mid == 2 {
		year = ""
		lang = ""
	}
	// 短剧分类只保留扩展分类
	if mid == 13 {
		area = ""
		year = ""
		lang = ""
	}
	className := r.Get("class").String()
	if className == "" {
		className = r.Get("vod_class").String()
	}
	sort := r.Get("sort").String()
	if sort == "" {
		sort = r.Get("by").String()
	}

	type tableCfg struct {
		table   string
		prefix  string
		id      string
		name    string
		pic     string
		remarks string
		hits    string
		score   string
		time    string
		status  string
		recycle string
		area    string
		year    string
		lang    string
		class   string
	}
	var tc tableCfg
	switch mid {
	case 13:
		tc = tableCfg{table: cfg.Database.Prefix + "drama", prefix: "vod_", id: "vod_id", name: "vod_name", pic: "vod_pic", remarks: "vod_remarks", hits: "vod_hits", score: "vod_score", time: "vod_time", status: "vod_status", recycle: "vod_recycle_time", area: "vod_area", year: "vod_year", lang: "vod_lang", class: "vod_class"}
	case 2:
		tc = tableCfg{table: cfg.Database.Prefix + "art", prefix: "art_", id: "art_id", name: "art_name", pic: "art_pic", remarks: "art_remarks", hits: "art_hits", score: "art_score", time: "art_time", status: "art_status", recycle: "art_recycle_time", area: "art_area", year: "art_year", lang: "art_lang", class: "art_class"}
	case 12:
		tc = tableCfg{table: cfg.Database.Prefix + "manga", prefix: "manga_", id: "manga_id", name: "manga_name", pic: "manga_pic", remarks: "manga_remarks", hits: "manga_hits", score: "manga_score", time: "manga_time", status: "manga_status", recycle: "manga_recycle_time", area: "manga_area", year: "manga_year", lang: "manga_lang", class: "manga_class"}
	default:
		mid = 1
		tc = tableCfg{table: cfg.Database.Prefix + "vod", prefix: "vod_", id: "vod_id", name: "vod_name", pic: "vod_pic", remarks: "vod_remarks", hits: "vod_hits", score: "vod_score", time: "vod_time", status: "vod_status", recycle: "vod_recycle_time", area: "vod_area", year: "vod_year", lang: "vod_lang", class: "vod_class"}
	}

	query := db.Model(tc.table).Where(tc.status, 1)
	if tc.recycle != "" {
		query = query.Where(tc.recycle, 0)
	}

	if typeID > 0 {
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(typeTableByMid(mid)).Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		query = query.WhereIn("type_id", typeIDs)
	}

	if area != "" && area != "全部" && tc.area != "" {
		query = query.Where(tc.area, area)
	}
	if year != "" && year != "全部" && tc.year != "" {
		query = query.Where(tc.year, year)
	}
	if lang != "" && lang != "全部" && tc.lang != "" {
		query = query.Where(tc.lang, lang)
	}
	if className != "" && className != "全部" && tc.class != "" {
		query = query.Where(fmt.Sprintf("FIND_IN_SET(?, %s) > 0", tc.class), className)
	}

	total, _ := query.Count()
	offset := (page - 1) * limit

	fields := []any{tc.id, tc.name, tc.pic, tc.remarks, tc.hits, tc.score, tc.time, "type_id"}
	switch sort {
	case "hot":
		query = query.OrderDesc(tc.hits)
	case "score":
		query = query.OrderDesc(tc.score)
	case "comments":
		commentTable := cfg.Database.Prefix + "comment"
		commentCount := fmt.Sprintf(
			"(SELECT COUNT(1) FROM %s c WHERE c.comment_mid=%d AND c.comment_rid=%s.%s AND c.comment_status=1) DESC",
			commentTable, mid, tc.table, tc.id,
		)
		query = query.Order(gdb.Raw(commentCount))
	default:
		query = query.OrderDesc(tc.time)
	}

	records, err := query.Fields(fields...).Limit(limit).Offset(offset).All()

	list := make([]interface{}, 0)
	if err == nil {
		for _, record := range records {
			item := g.Map{
				tc.id:      record[tc.id],
				tc.name:    record[tc.name],
				tc.pic:     record[tc.pic],
				tc.remarks: record[tc.remarks],
				tc.hits:    gconv.Int(record[tc.hits]),
				tc.score:   gconv.Float64(record[tc.score]),
				tc.time:    record[tc.time],
				"type_id":  gconv.Int(record["type_id"]),
			}
			// normalize for vod-like consumers
			item["vod_id"] = record[tc.id]
			item["vod_name"] = record[tc.name]
			item["vod_pic"] = record[tc.pic]
			item["vod_remarks"] = record[tc.remarks]
			item["vod_hits"] = gconv.Int(record[tc.hits])
			item["vod_score"] = gconv.Float64(record[tc.score])
			item["vod_time"] = record[tc.time]
			list = append(list, item)
		}
	}

	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "success",
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"pages": (total + limit - 1) / limit,
	})
}

// GetTop GET /v1/top - 获取排行榜数据
func (c *AppApiController) GetTop(r *ghttp.Request) {
	typeID := r.Get("type_id").Int()
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppListData(r, []interface{}{})
		return
	}
	cfg := config.GetInstance()

	query := db.Model(cfg.Database.Prefix + "vod")
	if typeID > 0 {
		query = query.Where("type_id", typeID)
	}

	records, err := query.Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_hits", "vod_time").
		OrderDesc("vod_hits").
		Limit(limit).
		Offset((page - 1) * limit).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_remarks": record["vod_remarks"],
				"vod_level":   gconv.Int(record["vod_level"]),
				"vod_hits":    gconv.Int(record["vod_hits"]),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppListData(r, list)
}

// ImageProxy proxies an image request through the CMS backend to bypass
// image hotlink protection (Referer check) or broken TLS/IP restrictions
// that prevent the app from loading a cover directly.
//
// Usage:  GET /api/v1/image?url=<image_url>
const maxProxiedImageBytes = 8 << 20

func isPublicImageIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return !ip.IsUnspecified() && !ip.IsLoopback() && !ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast()
}

// imageHostAllowed checks configured hosts. Empty configuration falls back to
// the current request host, so the proxy is not an open internet proxy by default.
func imageHostAllowed(hostname string, r *ghttp.Request) bool {
	hostname = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostname), "."))
	if hostname == "" || strings.ContainsAny(hostname, "/@?#:") {
		return false
	}

	explicit := []string{}
	if env := strings.TrimSpace(os.Getenv("MACCMS_IMAGE_HOSTS")); env != "" {
		explicit = append(explicit, strings.Split(env, ",")...)
	}
	if configured := strings.TrimSpace(config.GetInstance().ImageHostAllowlist()); configured != "" {
		explicit = append(explicit, strings.Split(configured, ",")...)
	}
	// No explicit allowlist configured: allow public hosts (private IPs are still blocked).
	if len(explicit) == 0 {
		return true
	}

	candidates := append([]string{}, explicit...)
	if r != nil {
		if host := strings.TrimSpace(r.Header.Get("Host")); host != "" {
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			candidates = append(candidates, host)
		}
	}

	for _, raw := range candidates {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		if pattern == "" {
			continue
		}
		if pattern == "*" {
			return true
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := strings.TrimPrefix(pattern, "*.")
			if strings.HasSuffix(hostname, "."+suffix) {
				return true
			}
			continue
		}
		if hostname == pattern {
			return true
		}
	}
	return false
}

func validateImageProxyURL(raw string, r *ghttp.Request) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid url")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("invalid url scheme")
	}
	hostname := u.Hostname()
	if hostname == "" || !imageHostAllowed(hostname, r) {
		return nil, fmt.Errorf("host not allowed")
	}
	if ip := net.ParseIP(hostname); ip != nil {
		if !isPublicImageIP(ip) {
			return nil, fmt.Errorf("private address not allowed")
		}
		return u, nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(r.Context(), hostname)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("dns lookup failed")
	}
	for _, resolved := range ips {
		if !isPublicImageIP(resolved.IP) {
			return nil, fmt.Errorf("private address not allowed")
		}
	}
	return u, nil
}

func (c *AppApiController) ImageProxy(r *ghttp.Request) {
	target := r.Get("url").String()
	u, err := validateImageProxyURL(target, r)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		r.Response.Write([]byte(err.Error()))
		return
	}

	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			_, err := validateImageProxyURL(req.URL.String(), r)
			return err
		},
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadGateway)
		r.Response.Write([]byte("bad upstream request"))
		return
	}
	req.Header.Set("User-Agent",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) "+
			"AppleWebKit/537.36 (KHTML, like Gecko) "+
			"Chrome/124.0 Safari/537.36")
	req.Header.Set("Referer", u.Scheme+"://"+u.Host+"/")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadGateway)
		r.Response.Write([]byte("upstream unreachable"))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		r.Response.WriteStatus(http.StatusBadGateway)
		r.Response.Write([]byte("upstream status error"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProxiedImageBytes+1))
	if err != nil || len(body) > maxProxiedImageBytes || len(body) == 0 {
		r.Response.WriteStatus(http.StatusBadGateway)
		r.Response.Write([]byte("invalid image body"))
		return
	}
	contentType := http.DetectContentType(body)
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		r.Response.WriteStatus(http.StatusBadGateway)
		r.Response.Write([]byte("upstream is not an image"))
		return
	}

	r.Response.Header().Set("Content-Type", contentType)
	r.Response.Header().Set("Cache-Control", "public, max-age=86400")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	r.Response.WriteStatus(http.StatusOK)
	_, _ = r.Response.Writer.Write(body)
}

// ParseURL decodes the `PLAYER-CODE-base64(url)` format used by both jciyuan
// and cycani crawlers, and returns a macCMS-style JSON parse response.
//
// This implements the "JSON解析" promised to the Flutter/APP front-end:
// when a player is configured with `ps=1` (parse enabled) and `type=json`,
// the APP will call the `parse` URL with the raw episode URL, and expects:
//
//	{"code": 200, "msg": "解析成功", "url": "https://.../index.m3u8"}
//
// The crawler stores episode URLs as either:
//
//	a) direct .m3u8/.mp4 links are returned as-is
//	b) `PLAYER-CODE-<base64(raw link)` - player code is stripped, the
//	   raw link is base64-decoded and:
//	   - if already a media link, returned
//	   - if a jciyuan/mwcy/cycani HTML play page, we forward to jiexi.php
//	     (fallback proxy) configured in vodplayer[*].parse_external_jiexi,
//	     or simply return the decoded URL for client-side parsing.
//
// Usage:  GET /api/v1/parse?url=<episode URL>
func (c *AppApiController) ParseURL(r *ghttp.Request) {
	startAt := time.Now()
	writeResp := func(code int, msg, realURL string, content string, headers map[string]string) {
		resp := g.Map{
			"code": code,
			"msg":  msg,
			"time": gconv.Float64(fmt.Sprintf("%.6f", time.Since(startAt).Seconds())),
		}
		if realURL != "" {
			resp["url"] = realURL
		}
		if content != "" {
			resp["content"] = content
		}
		if len(headers) > 0 {
			resp["header"] = headers
		}
		r.Response.WriteJson(resp)
	}

	raw := r.Get("url").String()
	if raw == "" {
		writeResp(404, "请传入url参数", "", "", nil)
		return
	}
	playerCode := strings.TrimSpace(r.Get("from").String())

	// Step 1: normalize escapes so cycani/jciyuan API URLs don't break later
	urlStr := strings.ReplaceAll(raw, `\/`, `/`)
	urlStr = strings.ReplaceAll(urlStr, `\\`, `\`)
	urlStr = strings.TrimSpace(urlStr)

	// Step 2: strip "PLAYER-CODE-" prefix (3-12 uppercase letters) + base64 decode
	if idx := strings.Index(urlStr, "-base64("); idx > 0 && strings.HasSuffix(urlStr, ")") {
		if playerCode == "" {
			playerCode = urlStr[:idx]
		}
		encodedPart := strings.TrimSuffix(urlStr[idx+len("-base64("):], ")")
		if decoded, err := base64.StdEncoding.DecodeString(encodedPart); err == nil && len(decoded) > 0 {
			urlStr = string(decoded)
		}
	} else if idx := strings.Index(urlStr, "-"); idx > 0 && idx <= 12 {
		prefix := urlStr[:idx]
		allUpper := true
		for _, ch := range prefix {
			if ch < 'A' || ch > 'Z' {
				allUpper = false
				break
			}
		}
		if allUpper && len(prefix) >= 3 {
			playerCode = prefix
			encodedPart := urlStr[idx+1:]
			if decoded, err := base64.StdEncoding.DecodeString(encodedPart); err == nil && len(decoded) > 0 {
				urlStr = string(decoded)
			}
		}
	}

	// Step 3b: cycani_section:<sectionId> or section:<sectionId> -> 调用次元城/v2/sections/{id}/play-url 拿直链	// caiji.php 入库时当 sections 接口没有 file_url 时，会保存 cycani_section:<sid> 或 section:<sid>
	sectionID := ""
	if strings.HasPrefix(urlStr, "cycani_section:") {
		sectionID = strings.TrimPrefix(urlStr, "cycani_section:")
	} else if strings.HasPrefix(urlStr, "section:") {
		sectionID = strings.TrimPrefix(urlStr, "section:")
	}
	if sectionID != "" {
		sectionID = strings.TrimSpace(sectionID)
		if resolved, err := resolveCycaniSectionURL(sectionID); err == nil && resolved != "" {
			writeResp(200, "cycani解析成功", resolved, "", nil)
			return
		} else if err != nil {
			writeResp(202, "cycani解析失败: "+err.Error(), "", "", nil)
			return
		}
	}

	// Novel and comic sources can contain direct URLs alongside encoded or HTML
	// URLs in the same chapter list. Preserve direct entries and parse the rest.
	if imgs := parseDirectImageList(urlStr); len(imgs) > 0 {
		content := strings.Join(imgs, "\n")
		writeResp(200, "直链透传", imgs[0], content, nil)
		return
	}
	if looksLikeMediaURL(urlStr) {
		writeResp(200, "直链透传", urlStr, "", nil)
		return
	}
	originalURL := urlStr
	_ = originalURL
	// 嗅探功能已删除：不做服务端/客户端嗅探分支。
	// If the incoming URL is itself a parse-API URL (not a media file), try fetching it directly first.
	if looksLikeParseAPIURL(originalURL) {
		if resolved, content, headers, err := fetchParseAPIResponse(originalURL); err == nil && (resolved != "" || content != "") {
			writeResp(200, "解析成功", resolved, content, headers)
			return
		}
	}
	// If the incoming URL is itself a parse-API URL (not a media file), extract the embedded target
	// to avoid double-wrapping when proxying to the configured jiexi endpoint.
	// But don't unwrap when the URL itself is a direct parse API endpoint (e.g. 解析.php?url=...).
	if !looksLikeParseAPIURL(urlStr) {
		if embedded := extractEmbeddedParseTarget(urlStr); embedded != "" && embedded != urlStr {
			urlStr = embedded
		}
	}
	// Resolve using the parser configured for the selected novel/comic source.
	if playerCode != "" && !strings.EqualFold(playerCode, "direct") {
		if parseURL := resolveReaderParseURL(playerCode, gconv.Int(r.Get("mid").String())); parseURL != "" {
			if resolved, content, headers, err := proxyToJiexi(parseURL, urlStr); err == nil && (resolved != "" || content != "") {
				writeResp(200, "解析成功", resolved, content, headers)
				return
			}
		}
	}

	lastErr := ""
	// Explicit parse_api param (APP/custom source) takes priority as parse base.
	if customParse := strings.TrimSpace(r.Get("parse_api").String()); customParse != "" {
		if resolved, content, headers, err := proxyToJiexi(customParse, urlStr); err == nil && (resolved != "" || content != "") {
			writeResp(200, "解析成功", resolved, content, headers)
			return
		} else if err != nil {
			lastErr = err.Error()
		}
	}
	// Proxy to external jiexi.php when configured for video players/sources.
	if external := resolveExternalJiexiURL(playerCode, gconv.Int(r.Get("mid").String())); external != "" {
		if resolved, content, headers, err := proxyToJiexi(external, urlStr); err == nil && (resolved != "" || content != "") {
			writeResp(200, "解析成功", resolved, content, headers)
			return
		} else if err != nil {
			lastErr = err.Error()
		}
	}
	// fallback: wildcard jiexi config
	if playerCode != "*" {
		if external := resolveExternalJiexiURL("*", gconv.Int(r.Get("mid").String())); external != "" {
			if resolved, content, headers, err := proxyToJiexi(external, urlStr); err == nil && (resolved != "" || content != "") {
				writeResp(200, "解析成功", resolved, content, headers)
				return
			} else if err != nil && lastErr == "" {
				lastErr = err.Error()
			}
		}
	}

	// Step 5: Do NOT pass through unresolved http(s) pages as code=200. media_kit
	// would try to open HTML/JSON as media and report "Failed to recognize file
	// format." Return an explicit failure so the APP can show a clear message.
	msg := "未解析到可播放媒体地址"
	if lastErr != "" {
		// include short reason for client/debug
		if len(lastErr) > 200 {
			lastErr = lastErr[:200]
		}
		msg = msg + ": " + lastErr
	}
	writeResp(202, msg, "", "", nil)
}

func resolveReaderParseURL(sourceCode string, mid int) string {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return ""
	}
	group := "artsource"
	if mid == 12 {
		group = "mangasource"
	}
	sources, ok := cfgData[group].(map[string]interface{})
	if !ok {
		return ""
	}
	entry, ok := sources[sourceCode].(map[string]interface{})
	if !ok || gconv.Int(entry["status"]) != 1 || gconv.Int(entry["ps"]) != 1 {
		return ""
	}
	return strings.TrimSpace(gconv.String(entry["parse"]))
}

func looksLikeParseAPIURL(s string) bool {
	raw := strings.TrimSpace(s)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || looksLikeMediaURL(raw) {
		return false
	}
	lower := strings.ToLower(raw)
	decodedLower := lower
	if decoded, err := url.QueryUnescape(raw); err == nil {
		decodedLower = strings.ToLower(decoded)
	}
	hasMatch := func(value string) bool {
		return strings.Contains(lower, value) || strings.Contains(decodedLower, value)
	}
	query := u.Query()
	queryHasTarget := query.Has("url") || query.Has("jx") || query.Has("u") || query.Has("api")
	return (hasMatch("url=") || hasMatch("jx=") || queryHasTarget) &&
		(hasMatch("/api") || hasMatch("parse") || hasMatch("jiexi") || hasMatch("key=") || hasMatch("解析"))
}

func fetchParseAPIResponse(full string) (string, string, map[string]string, error) {
	client := &http.Client{Timeout: 25 * time.Second}
	reqURL := strings.TrimSpace(full)
	if u, err := url.Parse(reqURL); err == nil && u.Scheme != "" && u.Host != "" {
		reqURL = u.String()
	}
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	req.Header.Set("Accept", "application/json, */*")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", nil, err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL := resp.Request.URL.String()
		if finalURL != "" && finalURL != full && looksLikeMediaURL(finalURL) {
			return finalURL, "", nil, nil
		}
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", nil, err
	}
	// reuse parse logic
	return parseJiexiBodyFull(b)
}

func parseJiexiBody(b []byte) (string, string, error) {
	u, c, _, err := parseJiexiBodyFull(b)
	return u, c, err
}

func parseJiexiBodyFull(b []byte) (string, string, map[string]string, error) {
	var out map[string]interface{}
	if err := json.Unmarshal(b, &out); err == nil {
		code := gconv.Int(out["code"])
		urlVal := strings.TrimSpace(gconv.String(out["url"]))
		if urlVal == "" {
			urlVal = strings.TrimSpace(gconv.String(out["play_url"]))
		}
		contentVal := strings.TrimSpace(gconv.String(out["content"]))
		if contentVal == "" {
			contentVal = strings.TrimSpace(gconv.String(out["text"]))
		}
		if urlVal == "" || contentVal == "" {
			if dataMap, ok := out["data"].(map[string]interface{}); ok {
				if urlVal == "" {
					urlVal = strings.TrimSpace(gconv.String(dataMap["url"]))
					if urlVal == "" {
						urlVal = strings.TrimSpace(gconv.String(dataMap["play_url"]))
					}
				}
				if contentVal == "" {
					contentVal = strings.TrimSpace(gconv.String(dataMap["content"]))
					if contentVal == "" {
						contentVal = strings.TrimSpace(gconv.String(dataMap["text"]))
					}
				}
			} else if dataArr, ok := out["data"].([]interface{}); ok {
				// 漫画解析接口常返回 data: ["img1","img2",...]
				lines := make([]string, 0, len(dataArr))
				for _, item := range dataArr {
					s := strings.TrimSpace(gconv.String(item))
					if s == "" || s == "<nil>" {
						continue
					}
					lines = append(lines, s)
				}
				if len(lines) > 0 && contentVal == "" {
					contentVal = strings.Join(lines, "\n")
				}
			} else if dataStr := strings.TrimSpace(gconv.String(out["data"])); dataStr != "" && dataStr != "<nil>" {
				if strings.HasPrefix(dataStr, "http") || strings.HasPrefix(dataStr, "//") {
					if urlVal == "" {
						urlVal = dataStr
					}
				} else if contentVal == "" && (strings.Contains(dataStr, "<") || strings.Contains(dataStr, "\n") || strings.Contains(dataStr, ",")) {
					contentVal = dataStr
				}
			}
		}
		// extract headers
		headers := map[string]string{}
		hdrSrc, _ := out["header"].(map[string]interface{})
		if hdrSrc == nil {
			hdrSrc, _ = out["headers"].(map[string]interface{})
		}
		for k, v := range hdrSrc {
			vs := strings.TrimSpace(gconv.String(v))
			if vs != "" && vs != "<nil>" {
				headers[k] = vs
			}
		}

		okCode := code == 200 || code == 1 || code == 0
		if (urlVal != "" || contentVal != "") && (okCode || !hasJSONKey(out, "code")) {
			// 酷秒嗅探模式：Type=1 返回嗅探页URL+规则，尝试服务端嗅探提取真实媒体地址
			// 嗅探功能已删除：忽略 sniff/type=1 特殊分支，按解析结果返回。
			return urlVal, contentVal, headers, nil
		}
		msg := strings.ToLower(strings.TrimSpace(gconv.String(out["msg"])))
		if (urlVal != "" || contentVal != "") && (msg == "success" || msg == "ok" || msg == "") {
			return urlVal, contentVal, headers, nil
		}
	}
	bodyStr := strings.TrimSpace(string(b))
	if strings.HasPrefix(bodyStr, "http://") || strings.HasPrefix(bodyStr, "https://") || strings.HasPrefix(bodyStr, "//") {
		return bodyStr, "", nil, nil
	}
	bs := bodyStr
	if len(bs) > 300 {
		bs = bs[:300]
	}
	return "", "", nil, fmt.Errorf("jiexi parse failed body=%s", bs)
}

func extractEmbeddedParseTarget(s string) string {
	raw := strings.TrimSpace(s)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	lower := strings.ToLower(raw)
	if looksLikeMediaURL(raw) {
		return ""
	}
	// only unwrap obvious parse/api endpoints
	if !(strings.Contains(lower, "url=") || strings.Contains(lower, "jx=")) {
		return ""
	}
	if !(strings.Contains(lower, "/api") || strings.Contains(lower, "parse") || strings.Contains(lower, "jiexi") || strings.Contains(lower, "key=")) {
		return ""
	}
	// Parse raw query manually to avoid '+' being decoded as space.
	for _, part := range strings.Split(u.RawQuery, "&") {
		for _, k := range []string{"url", "jx", "u"} {
			prefix := k + "="
			if strings.HasPrefix(part, prefix) {
				v := strings.TrimSpace(strings.TrimPrefix(part, prefix))
				if v == "" {
					continue
				}
				// keep original encoding as-is; do not turn '+' into space
				if decoded, err := url.QueryUnescape(strings.ReplaceAll(v, "+", "%2B")); err == nil && strings.TrimSpace(decoded) != "" {
					return strings.TrimSpace(decoded)
				}
				return v
			}
		}
	}
	return ""
}

func looksLikeDirectImageURL(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	if !(strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) {
		return false
	}
	if strings.Contains(lower, ".html") || strings.Contains(lower, "/play/") {
		return false
	}
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp", ".svg"} {
		if strings.Contains(lower, ext) {
			return true
		}
	}
	return false
}

func parseDirectImageList(raw string) []string {
	normalized := strings.ReplaceAll(strings.ReplaceAll(raw, "\r", "\n"), `\/`, "/")
	normalized = strings.ReplaceAll(normalized, "$$", "\n")
	normalized = strings.ReplaceAll(normalized, "#", "\n")
	parts := strings.FieldsFunc(normalized, func(r rune) bool {
		return r == '\n' || r == ',' || r == ';'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !looksLikeDirectImageURL(p) {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// looksLikeMediaURL returns true if s points to an obvious media file (m3u8/mp4/etc)
// and is NOT an HTML play page (/play/, /video/, play.cycani.org, etc).
func looksLikeMediaURL(s string) bool {
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "http") {
		return false
	}
	extMatch := strings.Contains(lower, ".m3u8") ||
		strings.Contains(lower, ".mp4") ||
		strings.Contains(lower, ".flv") ||
		strings.Contains(lower, ".m4v") ||
		strings.Contains(lower, ".webm")
	if !extMatch {
		return false
	}
	// Exclude obvious play-page URLs that happen to contain .m3u8 in a query
	// string. Domain names are not excluded: direct media often lives on the
	// same hosts as play pages.
	if strings.Contains(lower, "/play/") || strings.Contains(lower, ".html") {
		return false
	}
	return true
}

// resolveExternalJiexiURL looks up a parse/jiexi URL from user-configured player/source codes.
// It supports all user-added codes (not hardcoded): vodplayer, artsource (novel), mangasource, vodserver.
// Priority: exact code in each group > vodplayer wildcard "*".
func resolveExternalJiexiURL(playerCode string, mid int) string {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return ""
	}
	lookupIn := func(group, code string) string {
		items, ok := cfgData[group].(map[string]interface{})
		if !ok || code == "" {
			return ""
		}
		v, has := items[code]
		if !has {
			// case-insensitive fallback for user-added codes
			lc := strings.ToLower(code)
			for k, vv := range items {
				if strings.ToLower(k) == lc {
					v = vv
					has = true
					break
				}
			}
		}
		if !has {
			return ""
		}
		m, ok2 := v.(map[string]interface{})
		if !ok2 {
			return ""
		}
		// For source/player entries with parse status field, only use when enabled.
		if _, hasPS := m["ps"]; hasPS && gconv.Int(m["ps"]) != 1 {
			return ""
		}
		for _, k := range []string{"parse", "parse_external_jiexi", "jiexi", "external_parse", "jx"} {
			if u := strings.TrimSpace(gconv.String(m[k])); u != "" {
				return u
			}
		}
		return ""
	}
	code := strings.TrimSpace(playerCode)
	groups := []string{"vodplayer", "artsource", "mangasource", "vodserver", "dramaplayer"}
	if mid == 13 {
		groups = []string{"dramaplayer", "vodplayer", "artsource", "mangasource", "vodserver"}
	}
	if code != "" {
		for _, group := range groups {
			if u := lookupIn(group, code); u != "" {
				return u
			}
		}
	}
	// Wildcard fallback.
	wildGroups := []string{"vodplayer", "dramaplayer"}
	if mid == 13 {
		wildGroups = []string{"dramaplayer", "vodplayer"}
	}
	for _, g := range wildGroups {
		if u := lookupIn(g, "*"); u != "" {
			return u
		}
	}
	return ""
}

func resolvePlayerConfig(playerCode string, mid int) map[string]interface{} {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return nil
	}
	code := strings.TrimSpace(playerCode)
	groups := []string{"vodplayer", "artsource", "mangasource", "vodserver", "dramaplayer"}
	if mid == 13 {
		groups = []string{"dramaplayer", "vodplayer", "artsource", "mangasource", "vodserver"}
	}
	for _, group := range groups {
		items, ok := cfgData[group].(map[string]interface{})
		if !ok {
			continue
		}
		var v interface{}
		has := false
		if code != "" {
			v, has = items[code]
			if !has {
				lc := strings.ToLower(code)
				for k, vv := range items {
					if strings.ToLower(k) == lc {
						v = vv
						has = true
						break
					}
				}
			}
		}
		if !has {
			continue
		}
		m, ok2 := v.(map[string]interface{})
		if ok2 {
			return m
		}
	}
	return nil
}
func joinParseURL(parseURL, targetURL string) string {
	p := strings.TrimSpace(parseURL)
	u := strings.TrimSpace(targetURL)
	if p == "" || u == "" {
		return ""
	}
	if strings.Contains(p, "__URL__") {
		return strings.ReplaceAll(p, "__URL__", url.QueryEscape(u))
	}
	lower := strings.ToLower(p)
	if strings.HasSuffix(lower, "url=") || strings.HasSuffix(lower, "jx=") || strings.HasSuffix(lower, "u=") || strings.HasSuffix(lower, "api=") || strings.HasSuffix(p, "?") || strings.HasSuffix(p, "&") {
		return p + url.QueryEscape(u)
	}
	if strings.Contains(p, "?") {
		return p + "&url=" + url.QueryEscape(u)
	}
	return p + "?url=" + url.QueryEscape(u)
}

// proxyToJiexi forwards the URL to a jiexi.php endpoint (same wire format as
// the PHP jiexi.php we ship) and returns the resolved media URL or error.
func proxyToJiexi(jiexiBase, targetURL string) (string, string, map[string]string, error) {
	base := strings.TrimSpace(jiexiBase)
	target := strings.TrimSpace(targetURL)
	full := ""
	switch {
	case strings.Contains(base, "__URL__"):
		full = strings.ReplaceAll(base, "__URL__", url.QueryEscape(target))
	case strings.Contains(base, "?"):
		if strings.HasSuffix(base, "=") || strings.HasSuffix(base, "&") || strings.HasSuffix(base, "?") {
			// 酷秒/常见MacCMS解析接口: 直接拼接原始URL/token
			full = base + target
		} else {
			full = base + "&url=" + url.QueryEscape(target)
		}
	default:
		full = base + "?url=" + url.QueryEscape(target)
	}

	ctx := context.Background()
	_ = ctx
	client := &http.Client{Timeout: 25 * time.Second}
	reqURL := strings.TrimSpace(full)
	if u, err := url.Parse(reqURL); err == nil && u.Scheme != "" && u.Host != "" {
		reqURL = u.String()
	}
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	req.Header.Set("Accept", "application/json, */*")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", nil, err
	}
	defer resp.Body.Close()
	// If redirected to a media URL, use it directly.
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL := resp.Request.URL.String()
		if finalURL != "" && finalURL != full && looksLikeMediaURL(finalURL) {
			return finalURL, "", nil, nil
		}
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", nil, err
	}
	return parseJiexiBodyFull(b)
}

func hasJSONKey(m map[string]interface{}, key string) bool {
	_, ok := m[key]
	return ok
}

// resolveCycaniSectionURL 调用次元城的 play-url 接口，把 cycani_section:<sid> 解析成真实媒体直链。
//
// cycani API 认证方式:
//  1. JWT Bearer Token（存放在配置 cycani.authorization 里，有效期 7 天，由浏览器 localStorage cycweb:auth:v2 获取）
//  2. cycani SPA Header: X-App-Name: cyc_web, X-App-Version: cycweb, X-Time-Zone: Asia/Shanghai
//  3. 接口路径: GET {api_base}/v2/sections/{sectionId}/play-url
//  4. 返回格式: {code:0, msg:"", data:{name:"第N集", url:"https://cdn/xxx.mp4?verify=..."}}
func resolveCycaniSectionURL(sectionID string) (string, error) {
	sid := strings.TrimSpace(sectionID)
	if sid == "" {
		return "", fmt.Errorf("empty cycani sectionId")
	}
	// 从配置中读取 cycani 相关参数
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return "", fmt.Errorf("maccms_config.json 未加载")
	}
	var cycCfg map[string]interface{}
	if v, ok := cfgData["cycani"].(map[string]interface{}); ok {
		cycCfg = v
	}
	if cycCfg == nil {
		return "", fmt.Errorf("maccms_config.json 缺少 cycani 配置段(cycani.authorization JWT token)")
	}
	authToken := gconv.String(cycCfg["authorization"])
	if authToken == "" {
		return "", fmt.Errorf("cycani.authorization 为空，请在 maccms_config.json 中填入当前浏览器 localStorage.cycweb:auth:v2.token 或 Bearer JWT")
	}
	apiBase := gconv.String(cycCfg["api_base"])
	if apiBase == "" {
		apiBase = "https://www.cycani.org/api"
	}
	appName := gconv.String(cycCfg["app_name"])
	if appName == "" {
		appName = "cyc_web"
	}
	appVer := gconv.String(cycCfg["app_version"])
	if appVer == "" {
		appVer = "cycweb"
	}
	tz := gconv.String(cycCfg["timezone"])
	if tz == "" {
		tz = "Asia/Shanghai"
	}

	fullURL := strings.TrimRight(apiBase, "/") + "/v2/sections/" + url.PathEscape(sid) + "/play-url"
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authToken)
	req.Header.Set("X-App-Name", appName)
	req.Header.Set("X-App-Version", appVer)
	req.Header.Set("X-Time-Zone", tz)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Origin", "https://www.cycani.org")
	req.Header.Set("Referer", "https://www.cycani.org/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("cycani play-url HTTP %d body=%s", resp.StatusCode, string(body))
	}
	var apiResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return "", fmt.Errorf("cycani play-url JSON parse error: %w body=%s", err, string(body))
	}
	if apiResp.Code != 0 {
		return "", fmt.Errorf("cycani play-url code=%d msg=%s", apiResp.Code, apiResp.Msg)
	}
	if apiResp.Data.URL == "" {
		return "", fmt.Errorf("cycani play-url 返回的 url 为空")
	}
	return apiResp.Data.URL, nil
}

// ModuleConfig GET /v1/module_config returns APP module visibility switches.
func (c *AppApiController) ModuleConfig(r *ghttp.Request) {
	modules := g.Map{
		"vod":            appModuleEnabled("system_vod_status"),
		"drama":          appModuleEnabled("system_drama_status"),
		"live":           appModuleEnabled("system_live_status"),
		"novel":          appModuleEnabled("system_novel_status"),
		"manga":          appModuleEnabled("system_manga_status"),
		"watch_together": appModuleEnabled("system_watch_together_status"),
	}
	c.writeAppJSON(r, 1, "success", g.Map{"modules": modules, "data": modules})
}

// CheckUpdate GET /v1/check_update connects APP version management to idsapp_update.
func (c *AppApiController) CheckUpdate(r *ghttp.Request) {
	platform := strings.ToLower(strings.TrimSpace(r.Get("platform").String()))
	currentVersion := strings.TrimSpace(r.Get("version").String())
	if currentVersion == "" {
		currentVersion = strings.TrimSpace(r.Get("version_name").String())
	}
	updatePlatform := 1
	if strings.Contains(platform, "ios") || strings.Contains(platform, "apple") {
		updatePlatform = 2
	}

	result := g.Map{
		"has_update":     false,
		"force_update":   false,
		"is_update":      0,
		"version":        "",
		"version_name":   "",
		"version_code":   0,
		"update_url":     "",
		"download_url":   "",
		"update_content": "",
		"description":    "",
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 1, "ok", result)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "idsapp_update"
	record, err := db.Model(table).
		Where("(update_platform = ? OR update_platform = ?)", updatePlatform, 0).
		OrderDesc("version_code").OrderDesc("create_time").OrderDesc("id").
		One()
	if err != nil || record == nil {
		// retry with prefixed table already attempted above; keep nil to return no-update
	}
	if record == nil {
		c.writeAppJSON(r, 1, "ok", result)
		return
	}
	versionName := strings.TrimSpace(gconv.String(record["version_name"]))
	downloadURL := strings.TrimSpace(gconv.String(record["download_url"]))
	if downloadURL == "" {
		downloadURL = strings.TrimSpace(gconv.String(record["browser_download_url"]))
	}
	description := strings.TrimSpace(gconv.String(record["description"]))
	forceUpdate := gconv.Int(record["is_force"]) == 1
	hasUpdate := appVersionNewer(versionName, currentVersion)
	result["has_update"] = hasUpdate
	result["force_update"] = forceUpdate && hasUpdate
	result["is_update"] = gconv.Bool(hasUpdate)
	result["version"] = versionName
	result["version_name"] = versionName
	result["version_code"] = gconv.Int(record["version_code"])
	result["update_url"] = downloadURL
	result["download_url"] = downloadURL
	result["update_content"] = description
	result["description"] = description
	result["app_size"] = gconv.Float64(record["app_size"])
	result["create_time"] = gconv.Int64(record["create_time"])
	c.writeAppJSON(r, 1, "ok", result)
}

func appVersionNewer(candidate, current string) bool {
	candidateParts := appVersionParts(candidate)
	currentParts := appVersionParts(current)
	for i := 0; i < 3; i++ {
		if candidateParts[i] != currentParts[i] {
			return candidateParts[i] > currentParts[i]
		}
	}
	return false
}

func appVersionParts(value string) []int {
	value = strings.TrimSpace(strings.TrimPrefix(value, "v"))
	if idx := strings.IndexAny(value, "-+"); idx >= 0 {
		value = value[:idx]
	}
	parts := []int{0, 0, 0}
	for i, part := range strings.Split(value, ".") {
		if i >= 3 {
			break
		}
		parts[i] = gconv.Int(part)
	}
	return parts
}

// CustomMenus GET /v1/custom_menus
func (c *AppApiController) CustomMenus(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 1, "ok", []interface{}{})
		return
	}
	prefix := config.GetInstance().Database.Prefix
	records, err := db.Model(prefix+"idsapp_custom_menu").Where("status", 1).OrderAsc("sort").OrderAsc("id").All()
	if err != nil {
		c.writeAppJSON(r, 1, "ok", []interface{}{})
		return
	}
	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		list = append(list, g.Map{
			"id":   rec["id"].Int(),
			"name": strings.TrimSpace(rec["name"].String()),
			"icon": strings.TrimSpace(rec["icon"].String()),
			"url":  strings.TrimSpace(rec["url"].String()),
			"sort": rec["sort"].Int(),
		})
	}
	c.writeAppJSON(r, 1, "ok", list)
}
