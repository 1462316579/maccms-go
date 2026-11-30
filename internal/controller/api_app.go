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
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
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

type appCachedList struct {
	List  []interface{} `json:"list"`
	Total int           `json:"total"`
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

func appListCacheKey(kind string, userID, mid, page, limit int) string {
	return fmt.Sprintf("%s:%d:%d:%d:%d", kind, userID, mid, page, limit)
}

func invalidateAppListCache(kind string, userID, mid int) {
	for _, limit := range []int{5, 10, 20, 50, 100, 200} {
		_ = service.InvalidateHotData(appListCacheKey(kind, userID, mid, 1, limit))
	}
}

// invalidateAppListCacheAll clears every content-model variant. Used by
// delete-by-id endpoints which do not carry a mid parameter.
func invalidateAppListCacheAll(kind string, userID int) {
	for _, mid := range []int{1, 2, 12, 13} {
		invalidateAppListCache(kind, userID, mid)
	}
}

// appUserMirrorLimit is the canonical number of records kept in the Redis
// mirror. Page caches remain keyed by the caller's page/limit; the mirror only
// serves first-page requests that fit inside this window.
const appUserMirrorLimit = 200

// cacheAppList refreshes the normal first-page cache and the user mirror with
// the same payload, so both Redis shapes stay in sync after every write.
func (c *AppApiController) cacheAppList(kind string, userID, mid, page, limit int, list []interface{}, total int) {
	if userID <= 0 || page != 1 {
		return
	}
	_ = service.CacheHotData(appListCacheKey(kind, userID, mid, 1, limit), appCachedList{List: list, Total: total})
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
	userID := gconv.Int(parts[0])
	timestamp := gconv.Int64(parts[1])
	if userID <= 0 || timestamp <= 0 {
		return 0
	}
	now := time.Now().Unix()
	if timestamp > now+60 || now-timestamp > appTokenTTLSeconds {
		return 0
	}
	expected := appTokenSignature(userID, timestamp)
	if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(expected)) != 1 {
		return 0
	}
	return userID
}

// appUserID resolves the authenticated APP user. A valid session wins;
// otherwise a Bearer token (Authorization or X-User-Token) is accepted.
// The request parameter "user_id" is deliberately ignored.
func appUserID(r *ghttp.Request) int {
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
		message = "任务已完成，本次未获得积分"
	}
	if _, err = db.Model(prefix+"task_log").Where("log_id", log["log_id"]).Data(g.Map{
		"log_status":     2,
		"log_points":     points,
		"log_claim_time": time.Now().Unix(),
	}).Update(); err != nil {
		c.writeAppJSON(r, 0, "领取失败", nil)
		return
	}
	if points > 0 {
		if _, err = db.Model(prefix+"user").Where("user_id", userID).Increment("user_points", points); err != nil {
			c.writeAppJSON(r, 0, "领取失败", nil)
			return
		}
	}
	appAppendPointsLog(db, prefix, userID, points,
		fmt.Sprintf("%s 奖励 %d 积分", gconv.String(task["task_name"]), points), 11)
	c.writeAppJSON(r, 1, message, g.Map{
		"points":      points,
		"probability": probability,
		"msg":         message,
	})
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
	if !allowed[action] {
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

	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time").
		Where("vod_level", 9).
		Where("vod_status", 1).
		OrderDesc("vod_time").
		Limit(limit).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":    record["vod_id"],
				"vod_name":  record["vod_name"],
				"image_url": record["vod_pic"],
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
		Where("vod_status", 1).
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

// Search GET /v1/search?keyword=X
func (c *AppApiController) Search(r *ghttp.Request) {
	keyword := r.Get("keyword").String()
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

	total, _ := db.Model(cfg.Database.Prefix+"vod").
		WhereLike("vod_name", keyword).
		Where("vod_status", 1).
		Count()

	offset := (page - 1) * limit
	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits").
		WhereLike("vod_name", keyword).
		Where("vod_status", 1).
		OrderDesc("vod_time").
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
	cfg := config.GetInstance()

	// type_mid: 1=视频, 2=小说, 8=演员, 11=网址, 12=漫画, 13=短剧
	typeMid := r.Get("type_mid").Int()

	query := db.Model(cfg.Database.Prefix+"type").
		Fields("type_id", "type_name", "type_en", "type_pid", "type_sort", "type_status", "type_mid").
		Where("type_status", 1)

	// 默认只返回视频分类(type_mid=1)，除非明确指定其他类
	if typeMid > 0 {
		query = query.Where("type_mid", typeMid)
	} else {
		query = query.Where("type_mid", 1)
	}

	records, err := query.OrderAsc("type_pid").OrderAsc("type_sort").All()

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
		typeRecord, err := db.Model(cfg.Database.Prefix+"type").Where("type_id", typeID).One()
		if err == nil && typeRecord != nil {
			typeInfo["type_name"] = typeRecord["type_name"]
			typeInfo["type_en"] = typeRecord["type_en"]
		}
	}

	query := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1)
	if typeID > 0 {
		// Include sub-categories
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(cfg.Database.Prefix+"type").Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		query = query.WhereIn("type_id", typeIDs)
	}

	total, _ := query.Count()
	offset := (page - 1) * limit
	records, err := query.Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time", "vod_hits", "type_id", "vod_isend", "vod_serial", "vod_area", "vod_year", "vod_lang", "vod_actor", "vod_director", "vod_content", "vod_score", "vod_score_all", "vod_score_num", "vod_play_from", "vod_play_url", "vod_play_server", "vod_play_note").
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
		Where("vod_status", 1).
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
		if pc, ok := playerCfg[from]; ok {
			parseURL := gconv.String(pc["parse"])
			ps := gconv.String(pc["ps"])
			show := gconv.String(pc["show"])
			playerReferer = gconv.String(pc["referer"])
			if playerReferer == "" {
				playerReferer = gconv.String(pc["parse_referer"])
			}
			if show != "" {
				playerShow = show
			}
			if parseURL != "" && ps == "1" {
				playerType = "json"
				playerURL = parseURL
			}
		}

		list = append(list, g.Map{
			"source":   from,
			"player":   from,
			"show":     playerShow,
			"type":     playerType,
			"url":      playerURL,
			"referer":  playerReferer,
			"episodes": episodes,
			"server":   server,
			"note":     note,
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
		Where("vod_status", 1).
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
		Where("vod_status", 1).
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
		Where("comment_status", 1)
	total, _ := model.Count()

	offset := (page - 1) * limit
	records, err := model.
		Fields("comment_id", "comment_pid", "user_id", "comment_name",
			"comment_content", "comment_time", "comment_up", "comment_down", "comment_reply", "comment_score").
		OrderDesc("comment_time").
		Limit(limit).Offset(offset).
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"comment_id":      record["comment_id"],
				"comment_mid":     mid,
				"comment_rid":     vodID,
				"comment_pid":     gconv.Int(record["comment_pid"]),
				"user_id":         gconv.Int(record["user_id"]),
				"comment_status":  1,
				"comment_name":    record["comment_name"],
				"comment_time":    gconv.Int64(record["comment_time"]),
				"comment_content": record["comment_content"],
				"comment_up":      gconv.Int(record["comment_up"]),
				"comment_down":    gconv.Int(record["comment_down"]),
				"comment_reply":   gconv.Int(record["comment_reply"]),
				"comment_score":   gconv.Int(record["comment_score"]),
				"user_portrait":   "",
				"replies":         []interface{}{},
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
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	mid := appContentMid(r)
	content := strings.TrimSpace(r.Get("content").String())
	pid := r.Get("pid").Int()

	if vodID <= 0 || content == "" {
		c.writeAppJSON(r, 1002, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5002, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	userName := gconv.String(r.Session.MustGet("user_name"))
	if userName == "" {
		userName = gconv.String(r.Get("user_name"))
	}
	if userName == "" {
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
	}

	result, err := db.Model(cfg.Database.Prefix + "comment").Data(data).Insert()
	if err != nil {
		c.writeAppJSON(r, 5002, "发表评论失败", nil)
		return
	}

	c.writeAppJSON(r, 0, "success", g.Map{"comment_id": result})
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
	record, err := db.Model(tableName).Fields("user_id").Where("comment_id", commentID).One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 1004, "评论不存在", nil)
		return
	}
	if record["user_id"].Int() != userID {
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

	c.writeAppJSON(r, 0, "success", g.Map{
		"vod_id":       vodID,
		"score":        record["vod_score"],
		"score_num":    gconv.Int(record["vod_score_num"]),
		"score_all":    gconv.Int(record["vod_score_all"]),
		"distribution": scoreStarDistribution(db, cfg.Database.Prefix, vodID),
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
		Where("comment_score >", 0)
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
	for _, record := range records {
		reviewID := record["comment_id"].Int()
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
			"review_id":    reviewID,
			"user_id":      record["user_id"].Int(),
			"user_name":    record["comment_name"].String(),
			"score":        record["comment_score"].Int(),
			"content":      record["comment_content"].String(),
			"create_time":  record["comment_time"].Int64(),
			"up_count":     record["comment_up"].Int(),
			"report_count": record["comment_report"].Int(),
			"liked":        liked,
			"reported":     reported,
		})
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

// AddScore POST /v1/score/add
func (c *AppApiController) AddScore(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	score := r.Get("score").Float64()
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

	// Optional review text: store it as a scored comment row so the APP can
	// list it without a separate review table. Ordinary comments have score 0.
	reviewID := 0
	reviewText := strings.TrimSpace(r.Get("comment").String())
	if reviewText != "" {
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
		c.writeAppJSON(r, 0, "用户名或密码错误", nil)
		return
	}
	if !utils.VerifyPassword(password, gconv.String(record["user_pwd"])) {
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

	c.writeAppJSON(r, 1, "登录成功", g.Map{
		"user_id":        userID,
		"token":          issueAppToken(userID),
		"user_name":      gconv.String(record["user_name"]),
		"user_nick_name": gconv.String(record["user_nick_name"]),
		"user_portrait":  gconv.String(record["user_portrait"]),
		"user_qq":        gconv.String(record["user_qq"]),
	})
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

	if getStr(userCfg, "reg_phone_sms") == "1" {
		smsCfg := appConfigMap(root, "sms")
		if strings.ToLower(getStr(smsCfg, "type")) == "aliyun" {
			aliyunCfg := appConfigMap(smsCfg, "aliyun")
			if getStr(aliyunCfg, "appid") != "" && getStr(aliyunCfg, "appkey") != "" &&
				getStr(smsCfg, "sign") != "" && getStr(smsCfg, "tpl_code_reg") != "" {
				return false, true
			}
		}
	}

	if getStr(userCfg, "reg_email_sms") == "1" {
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
	c.writeAppJSON(r, 1, "ok", g.Map{
		"email":          emailEnabled,
		"phone":          phoneEnabled,
		"email_register": emailEnabled,
		"phone_register": phoneEnabled,
	})
}

// SendRegisterCode POST /v1/user/send_code
// Sends a 6-digit verification code for registration via email or SMS.
func (c *AppApiController) SendRegisterCode(r *ghttp.Request) {
	ac := strings.ToLower(strings.TrimSpace(r.Get("ac").String()))
	to := strings.TrimSpace(r.Get("to").String())
	emailEnabled, phoneEnabled := appRegisterConfig()

	var title, content, code string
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

	// Same rate limit as PHP model User::send_msg (email.time minutes for
	// email, 5 minutes otherwise).
	window := appRegisterCodeWindow(ac)
	recent, _ := db.Model(msgTable).
		Where("msg_to", to).
		Where("msg_type", 3).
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
	code = fmt.Sprintf("%06d", binary.BigEndian.Uint32(raw[:])%1000000)

	root := map[string]interface{}(loadMaccmsConfig())
	if ac == "email" {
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
		title = strings.ReplaceAll(getStr(tpl, "user_reg_title"), "{$maccms.site_name}", siteName)
		content = strings.ReplaceAll(getStr(tpl, "user_reg_body"), "{$maccms.site_name}", siteName)
		content = strings.ReplaceAll(content, "{$code}", code)
		content = strings.ReplaceAll(content, "{$time}", getStr(emailCfg, "time"))
		title = strings.ReplaceAll(title, "{$code}", code)

		if title == "" {
			title = "注册验证码"
		}
		if content == "" {
			content = "注册验证码为：" + code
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
		if content == "" {
			content = "注册验证码：" + code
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
		"msg_type":    3,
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

// appVerifyRegisterCode checks and consumes a registration verification code.
func appVerifyRegisterCode(db gdb.DB, prefix, to, code string, windowSeconds int64) bool {
	if to == "" || code == "" {
		return false
	}
	row, err := db.Model(prefix+"msg").
		Where("msg_to", to).
		Where("msg_type", 3).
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

	// Check if username exists
	existing, _ := db.Model(cfg.Database.Prefix+"user").Where("user_name", username).One()
	if existing != nil {
		c.writeAppJSON(r, 0, "用户名已存在", nil)
		return
	}

	// Phone verification takes priority, mirroring PHP User::reg.
	emailEnabled, phoneEnabled := appRegisterConfig()
	if phoneEnabled {
		if phone == "" || code == "" {
			c.writeAppJSON(r, 0, "请输入手机号和验证码", nil)
			return
		}
		if !appVerifyRegisterCode(db, cfg.Database.Prefix, phone, code, appRegisterCodeWindow("phone")) {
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
		if !appVerifyRegisterCode(db, cfg.Database.Prefix, email, code, appRegisterCodeWindow("email")) {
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

	// Registration reward points follow the APP 积分配置 (user_reg_points),
	// with the web user.reg_points setting as a fallback.
	regPoints := gconv.Int(idsappConfigValue("user_reg_points"))
	if regPoints <= 0 {
		if webCfg := loadMaccmsConfig(); webCfg != nil {
			if userCfg, ok := webCfg["user"].(map[string]interface{}); ok {
				regPoints = gconv.Int(userCfg["reg_points"])
			}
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

// UploadAvatar handles avatar upload
// POST /api/v1/user/avatar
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

	avatarFile := r.GetUploadFile("avatar")
	if avatarFile == nil {
		c.writeAppJSON(r, 0, "请选择头像文件", nil)
		return
	}

	// Save avatar file
	execDir, _ := os.Executable()
	avatarDir := filepath.Join(filepath.Dir(execDir), "public", "static", "upload", "avatar")
	os.MkdirAll(avatarDir, 0755)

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
				"episode_index": gconv.Int(record["ulog_nid"]),
				"play_progress": gconv.Int(record["ulog_point"]),
				"play_duration": gconv.Int(record["ulog_duration"]),
				"play_url":      "",
				"ulog_time":     gconv.Int64(record["ulog_time"]),
				"create_time":   gconv.Int64(record["ulog_time"]),
				"update_time":   gconv.Int64(record["ulog_time"]),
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

// syncAppHistoryMirror rebuilds the Redis mirror from MySQL after changes.
func (c *AppApiController) syncAppHistoryMirror(db gdb.DB, cfg *config.Config, userID, mid int) {
	if userID <= 0 || db == nil || cfg == nil {
		return
	}
	list, total := c.loadHistoryList(db, cfg, userID, mid, 1, appUserMirrorLimit)
	c.cacheAppList("history", userID, mid, 1, appUserMirrorLimit, list, total)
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
		cacheKey := appListCacheKey("history", userID, mid, 1, limit)
		var cached appCachedList
		if err := service.GetHotData(cacheKey, &cached); err == nil {
			c.writeAppList(r, cached.List, cached.Total, page, limit)
			return
		}
		if list, total, ok := c.readAppListMirror("history", userID, mid, page, limit); ok {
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
	c.cacheAppList("history", userID, mid, page, limit, list, total)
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
	count, _ := query.Count()

	data := g.Map{
		"ulog_point":    progress,
		"ulog_duration": duration,
		"ulog_time":     now,
	}
	if count > 0 {
		_, err = query.Update(data)
	} else {
		data["user_id"] = userID
		data["ulog_mid"] = mid
		data["ulog_type"] = 4
		data["ulog_rid"] = vodID
		data["ulog_sid"] = sid
		data["ulog_nid"] = episode
		_, err = db.Model(tableName).Data(data).Insert()
	}
	if err != nil {
		c.writeAppJSON(r, 0, "保存失败", nil)
		return
	}

	invalidateAppListCache("history", userID, mid)
	_ = service.InvalidateAppUserList("history", userID, mid)
	c.syncAppHistoryMirror(db, cfg, userID, mid)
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

	_, err = db.Model(cfg.Database.Prefix+"ulog").
		Where("ulog_id", id).
		Where("user_id", userID).
		Where("ulog_type", 4).
		Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	invalidateAppListCacheAll("history", userID)
	c.syncAppHistoryMirrorAll(db, cfg, userID)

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

	model := db.Model(cfg.Database.Prefix+"ulog").
		Where("user_id", userID).
		Where("ulog_type", 4)
	// No mid parameter means "clear every content model" (legacy behaviour).
	if mid := r.Get("mid").Int(); mid > 0 {
		model = model.Where("ulog_mid", mid)
	}
	_, err = model.Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	invalidateAppListCacheAll("history", userID)
	c.syncAppHistoryMirrorAll(db, cfg, userID)

	c.writeAppJSON(r, 0, "success", nil)
}

// loadFavoriteList reads favorites from MySQL and enriches them with content
// metadata. It deliberately bypasses Redis so it can rebuild the mirror.
func (c *AppApiController) loadFavoriteList(db gdb.DB, cfg *config.Config, userID, mid, page, limit int) ([]interface{}, int) {
	tableName := cfg.Database.Prefix + "ulog"
	query := db.Model(tableName).
		Where("user_id", userID).
		Where("ulog_mid", mid).
		Where("ulog_type", 2)
	total, _ := query.Count()

	offset := (page - 1) * limit
	records, err := query.
		Fields("ulog_id", "ulog_rid", "ulog_time").
		OrderDesc("ulog_time").
		Limit(limit).Offset(offset).
		All()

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
	return list, total
}

// syncAppFavoriteMirror rebuilds the Redis mirror from MySQL after changes.
func (c *AppApiController) syncAppFavoriteMirror(db gdb.DB, cfg *config.Config, userID, mid int) {
	if userID <= 0 || db == nil || cfg == nil {
		return
	}
	list, total := c.loadFavoriteList(db, cfg, userID, mid, 1, appUserMirrorLimit)
	c.cacheAppList("favorites", userID, mid, 1, appUserMirrorLimit, list, total)
}

// syncAppHistoryMirrorAll refreshes every supported content-model mirror.
// Delete endpoints do not reliably carry mid, so all mirrors are rebuilt.
func (c *AppApiController) syncAppHistoryMirrorAll(db gdb.DB, cfg *config.Config, userID int) {
	for _, mid := range []int{1, 2, 12, 13} {
		_ = service.InvalidateAppUserList("history", userID, mid)
		c.syncAppHistoryMirror(db, cfg, userID, mid)
	}
}

// syncAppFavoriteMirrorAll refreshes every supported content-model mirror.
func (c *AppApiController) syncAppFavoriteMirrorAll(db gdb.DB, cfg *config.Config, userID int) {
	for _, mid := range []int{1, 2, 12, 13} {
		_ = service.InvalidateAppUserList("favorites", userID, mid)
		c.syncAppFavoriteMirror(db, cfg, userID, mid)
	}
}

// GetFavorites GET /v1/user/favorites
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
		cacheKey := appListCacheKey("favorites", userID, mid, 1, limit)
		var cached appCachedList
		if err := service.GetHotData(cacheKey, &cached); err == nil {
			c.writeAppList(r, cached.List, cached.Total, page, limit)
			return
		}
		if list, total, ok := c.readAppListMirror("favorites", userID, mid, page, limit); ok {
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

	list, total := c.loadFavoriteList(db, cfg, userID, mid, page, limit)
	c.cacheAppList("favorites", userID, mid, page, limit, list, total)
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
	count, _ := query.Count()
	if count > 0 {
		c.writeAppJSON(r, 0, "已收藏", nil)
		return
	}

	result, err := db.Model(tableName).Data(g.Map{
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

	invalidateAppListCache("favorites", userID, mid)
	_ = service.InvalidateAppUserList("favorites", userID, mid)
	c.syncAppFavoriteMirror(db, cfg, userID, mid)
	c.writeAppJSON(r, 1, "success", g.Map{"favorite_id": result, "mid": mid})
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

	_, err = db.Model(cfg.Database.Prefix+"ulog").
		Where("ulog_id", id).
		Where("user_id", userID).
		Where("ulog_type", 2).
		Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "取消收藏失败", nil)
		return
	}

	invalidateAppListCacheAll("favorites", userID)
	c.syncAppFavoriteMirrorAll(db, cfg, userID)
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
	count, _ := query.Count()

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
		c.writeAppJSON(r, 0, "未登录", g.Map{"favorites": false})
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
		Where("ulog_type", 2).
		Where("ulog_rid", vodID).
		Count()

	c.writeAppJSON(r, 1, "success", g.Map{"favorites": count > 0})
}

// GetWatchingCount POST /v1/user/watching
func (c *AppApiController) GetWatchingCount(r *ghttp.Request) {
	c.writeAppJSON(r, 0, "success", g.Map{"watching_count": 0})
}

// GetSchedule GET /v1/schedule
// 视频详情的“推荐”字段 vod_level：9 为顶部轮播，1-7 分别对应周一到周日。
func (c *AppApiController) GetSchedule(r *ghttp.Request) {
	schedule := make(map[string]interface{}, 9)
	for level := 1; level <= 9; level++ {
		schedule[gconv.String(level)] = make([]g.Map, 0)
	}
	banner := make([]g.Map, 0)

	db, err := service.GetDB()
	if err == nil && db != nil {
		cfg := config.GetInstance()
		records, err := db.Model(cfg.Database.Prefix+"vod").
			Fields("vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time").
			Where("vod_status", 1).
			Where("vod_recycle_time", 0).
			WhereIn("vod_level", []int{1, 2, 3, 4, 5, 6, 7, 9}).
			OrderDesc("vod_time").
			Limit(300).
			All()
		if err == nil {
			for _, record := range records {
				level := gconv.Int(record["vod_level"])
				if level < 1 || level > 9 {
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
				key := gconv.String(level)
				list, _ := schedule[key].([]g.Map)
				schedule[key] = append(list, item)
				if level == 9 {
					banner = append(banner, item)
				}
			}
		}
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

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "success", g.Map{"list": []interface{}{}})
		return
	}
	cfg := config.GetInstance()

	tableName := cfg.Database.Prefix + "danmaku"
	records, err := db.Model(tableName).
		Where("vod_id", vodID).
		Where("vod_nid", episodeIndex).
		Where("danmaku_status", 1).
		OrderAsc("danmaku_time").
		All()

	var list []interface{}
	if err == nil {
		for _, record := range records {
			position := "scroll"
			switch record["danmaku_type"].Int() {
			case 1:
				position = "top"
			case 2:
				position = "bottom"
			}
			list = append(list, g.Map{
				"id":        record["danmaku_id"],
				"time":      gconv.Float64(record["danmaku_time"]),
				"content":   record["danmaku_text"],
				"color":     record["danmaku_color"],
				"position":  position,
				"font_size": 25,
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	c.writeAppJSON(r, 0, "success", g.Map{"list": list})
}

// SendDanmaku POST /v1/user/danmaku
func (c *AppApiController) SendDanmaku(r *ghttp.Request) {
	userID := appUserID(r)
	if userID == 0 {
		c.writeAppJSON(r, 0, "未登录", nil)
		return
	}
	vodID := r.Get("vod_id").Int()
	episodeIndex := r.Get("episode_index").Int()
	timeVal := r.Get("time").Float64()
	content := strings.TrimSpace(r.Get("content").String())
	color := r.Get("color").String()
	position := r.Get("position").String()

	if vodID <= 0 || content == "" {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if len(content) > 200 {
		content = content[:200]
	}
	if color == "" {
		color = "#FFFFFF"
	}
	danmakuType := 0
	switch position {
	case "top":
		danmakuType = 1
	case "bottom":
		danmakuType = 2
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()

	userName := gconv.String(r.Session.MustGet("user_name"))
	if userName == "" {
		userName = fmt.Sprintf("用户%d", userID)
	}

	tableName := cfg.Database.Prefix + "danmaku"
	data := g.Map{
		"vod_id":            vodID,
		"vod_nid":           episodeIndex,
		"user_id":           userID,
		"user_name":         userName,
		"danmaku_time":      timeVal,
		"danmaku_type":      danmakuType,
		"danmaku_color":     color,
		"danmaku_text":      content,
		"danmaku_ip":        ipToLong(r.GetClientIp()),
		"danmaku_send_time": time.Now().Unix(),
		"danmaku_status":    1,
	}

	if _, err = db.Model(tableName).Data(data).Insert(); err != nil {
		c.writeAppJSON(r, 0, "发送失败", nil)
		return
	}

	c.writeAppJSON(r, 1, "success", nil)
}

// SendFeedback POST /v1/feedback
func (c *AppApiController) SendFeedback(r *ghttp.Request) {
	content := r.Get("content").String()
	email := r.Get("email").String()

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
	tableName := "idsapp_user_suggest"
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
	existing, _ := db.Model("idsapp_request_update").Where("vod_id", vodID).Where("user_id", userID).One()
	if existing != nil && existing["id"].Int() > 0 {
		// Update existing request
		_, err = db.Model("idsapp_request_update").Where("id", existing["id"].Int()).Data(g.Map{
			"times":       existing["times"].Int() + 1,
			"content":     content,
			"update_time": time.Now().Unix(),
		}).Update()
	} else {
		// Create new request
		_, err = db.Model("idsapp_request_update").Data(g.Map{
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

	_, err = db.Model("idsapp_user_find").Data(g.Map{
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
				list = append(list, g.Map{"id": rec["comment_id"], "title": gconv.String(rec["comment_name"]) + " 回复了你", "content": rec["comment_content"], "create_time": rec["comment_time"], "vod_id": rec["comment_rid"]})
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
				commentRec, _ := db.Model(cfg.Database.Prefix+"comment").Where("comment_id", rec["vod_id"]).Fields("comment_content").One()
				cmt := ""
				if commentRec != nil {
					cmt = gconv.String(commentRec["comment_content"])
				}
				list = append(list, g.Map{"id": rec["id"], "title": "有人赞了你的评论", "content": cmt, "create_time": rec["create_time"]})
			}
		}
	case "system":
		// System notices: idsapp_user_notice for this user (reply to feedback/request) + task reward placeholder from idsapp_watch_reward_ad_logs? Keep simple: idsapp_user_notice
		m := db.Model("idsapp_user_notice").Where("user_id", userID)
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
	m := db.Model("idsapp_user_suggest").Where("user_id", userID)
	total, _ := m.Count()
	records, _ := m.OrderDesc("create_time").Limit(limit).Offset(offset).All()
	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		notice, _ := db.Model("idsapp_user_notice").Where("from_id", rec["id"]).Where("from_type", 1).One()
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
	cfg := config.GetInstance()

	typeID := r.Get("type_id").Int()
	if typeID <= 0 {
		typeID = 1
	}

	// 从 type 表读取 type_extend 字段
	typeRecord, err := db.Model(cfg.Database.Prefix+"type").Where("type_id", typeID).One()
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
		r.Response.WriteJson(g.Map{
			"code":  1,
			"msg":   "success",
			"list":  []interface{}{},
			"total": 0,
			"page":  page,
			"limit": limit,
			"pages": 0,
		})
		return
	}
	cfg := config.GetInstance()

	area := r.Get("area").String()
	year := r.Get("year").String()
	lang := r.Get("lang").String()
	className := r.Get("class").String()
	if className == "" {
		className = r.Get("vod_class").String()
	}
	sort := r.Get("sort").String()
	if sort == "" {
		sort = r.Get("by").String()
	}

	vodTable := cfg.Database.Prefix + "vod"
	commentTable := cfg.Database.Prefix + "comment"
	query := db.Model(vodTable).Where("vod_status", 1)

	if typeID > 0 {
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(cfg.Database.Prefix+"type").Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		query = query.WhereIn("type_id", typeIDs)
	}

	if area != "" && area != "全部" {
		query = query.Where("vod_area", area)
	}
	if year != "" && year != "全部" {
		query = query.Where("vod_year", year)
	}
	if lang != "" && lang != "全部" {
		query = query.Where("vod_lang", lang)
	}
	if className != "" && className != "全部" {
		query = query.Where("FIND_IN_SET(?, vod_class) > 0", className)
	}

	total, _ := query.Count()
	offset := (page - 1) * limit

	fields := []any{
		"vod_id", "vod_name", "vod_pic", "vod_remarks", "vod_level", "vod_time",
		"vod_hits", "vod_score", "vod_score_all", "vod_score_num", "type_id", "vod_isend", "vod_serial",
		"vod_area", "vod_year", "vod_lang",
	}
	switch sort {
	case "hot":
		query = query.OrderDesc("vod_hits")
	case "score":
		query = query.OrderDesc("vod_score")
	case "comments":
		mid := appContentMid(r)
		commentCountExpr := fmt.Sprintf(
			"(SELECT COUNT(*) FROM %s WHERE %s.comment_rid = %s.vod_id AND %s.comment_mid = %d AND %s.comment_pid = 0 AND %s.comment_status = 1)",
			commentTable, commentTable, vodTable, commentTable, mid, commentTable, commentTable,
		)
		fields = append(fields, gdb.Raw(commentCountExpr+" AS comment_count"))
		query = query.Order(gdb.Raw("comment_count DESC"))
	default:
		query = query.OrderDesc("vod_time")
	}

	records, err := query.Fields(fields...).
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
		"total": total,
		"page":  page,
		"limit": limit,
		"pages": (total + limit - 1) / limit,
	})
}

// CheckUpdate GET /v1/check_update - 检查APP更新（数据来自 maccms10-go 的 GitHub Releases）
func (c *AppApiController) CheckUpdate(r *ghttp.Request) {
	platform := r.Get("platform").String()
	version := r.Get("version").String()

	info := service.CheckGitHubUpdate(version)

	c.writeAppJSON(r, 1, "success", g.Map{
		"has_update":     info.HasUpdate,
		"force_update":   false,
		"update_url":     info.DownloadURL,
		"update_method":  "browser",
		"version":        info.Latest,
		"update_content": info.Body,
		"platform":       platform,
		"tag_name":       info.Tag,
		"release_url":    info.ReleaseURL,
		"checked_at":     info.CheckedAt,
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

	query := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1)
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

	candidates := []string{}
	if env := strings.TrimSpace(os.Getenv("MACCMS_IMAGE_HOSTS")); env != "" {
		candidates = append(candidates, strings.Split(env, ",")...)
	}
	if configured := strings.TrimSpace(config.GetInstance().ImageHostAllowlist()); configured != "" {
		candidates = append(candidates, strings.Split(configured, ",")...)
	}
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

// ==================== JSON Parse (cycani / jciyuan 兼容) ====================

// ApiModuleConfig returns module enable/disable status for the APP
func (c *AppApiController) GetModuleConfig(r *ghttp.Request) {
	cfg := idsappConfigMap()
	modules := g.Map{
		"vod":   cfg["system_vod_status"] == "1",
		"drama": cfg["system_drama_status"] == "1",
		"live":  cfg["system_live_status"] == "1",
		"novel": cfg["system_novel_status"] == "1",
		"manga": cfg["system_manga_status"] == "1",
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": modules})
}

// GetDisclaimer returns the disclaimer text configured in backend system config
func (c *AppApiController) GetDisclaimer(r *ghttp.Request) {
	cfg := idsappConfigMap()
	disclaimer := cfg["system_disclaimer"]
	if disclaimer == "" {
		disclaimer = "暂无免责声明"
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"disclaimer": disclaimer}})
}

// GetCustomMenus returns custom menu items configured in backend
// GET /api/v1/custom_menus
func (c *AppApiController) GetCustomMenus(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": []interface{}{}})
		return
	}

	records, _ := db.Model("idsapp_custom_menu").Where("status", 1).OrderAsc("sort").OrderDesc("id").All()
	var menus []interface{}
	for _, record := range records {
		menus = append(menus, g.Map{
			"id":   record["id"].Int(),
			"name": record["name"].String(),
			"icon": record["icon"].String(),
			"url":  record["url"].String(),
		})
	}
	if menus == nil {
		menus = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": menus})
}

// NoticeList GET /api/v1/notice/list
// Returns enabled announcements from idsapp_notice (the table the admin
// notice manager writes to), newest/pinned first.
func (c *AppApiController) NoticeList(r *ghttp.Request) {
	page, limit := appContentPageParams(r)
	db, err := idsappDB()
	if err != nil || db == nil {
		c.writeAppList(r, []interface{}{}, 0, page, limit)
		return
	}
	model := db.Model("idsapp_notice").Where("status", 1)
	total, _ := model.Count()
	records, err := model.
		Fields("id", "title", "intro", "content", "create_time", "is_top", "sort", "is_force").
		OrderDesc("is_top").OrderAsc("sort").OrderDesc("id").
		Limit(limit).Offset((page - 1) * limit).All()
	list := make([]g.Map, 0)
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"id":          record["id"].Int(),
				"title":       record["title"].String(),
				"intro":       record["intro"].String(),
				"content":     record["content"].String(),
				"create_time": record["create_time"].Int64(),
				"is_top":      record["is_top"].Int(),
				"is_force":    record["is_force"].Int(),
			})
		}
	}
	c.writeAppList(r, list, total, page, limit)
}

// NoticeDetail GET /api/v1/notice/detail?id=X
func (c *AppApiController) NoticeDetail(r *ghttp.Request) {
	id := appContentID(r, "id", "notice_id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	record, err := db.Model("idsapp_notice").Where("id", id).Where("status", 1).One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "公告不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", gconv.Map(record))
}

// AdvertConfig GET /api/v1/advert/config
// Returns the third-party ad slots configured in the admin
// "第三方广告" form. sdk_id: 1=gromore 2=chuanshanjia 3=youlianghui 4=yufeng.
// The APP only enables a slot when adOpen=1 and the matching id is non-empty.
func (c *AppApiController) AdvertConfig(r *ghttp.Request) {
	cfg := idsappConfigMap()
	sdkIDs := []string{"1", "2", "3", "4"}
	list := make([]g.Map, 0, len(sdkIDs))
	for _, sid := range sdkIDs {
		list = append(list, g.Map{
			"sdk_id":           sid,
			"enabled":          cfg["advert_third_adOpen"+sid] == "1",
			"app_id":           cfg["advert_third_appId"+sid],
			"app_key":          cfg["advert_third_appKey"+sid],
			"detail_id":        cfg["advert_third_detailId"+sid],
			"video_id":         cfg["advert_third_videoId"+sid],
			"splash_id":        cfg["advert_third_splashId"+sid],
			"banner_id":        cfg["advert_third_bannerId"+sid],
			"native_id":        cfg["advert_third_nativeId"+sid],
			"interstitial_id":  cfg["advert_third_interstitialId"+sid],
			"interstitial_id2": cfg["advert_third_interstitialId2"+sid],
			"reward_id":        cfg["advert_third_rewardId"+sid],
			"draw_id":          cfg["advert_third_drawId"+sid],
			"patch_id":         cfg["advert_third_patchId"+sid],
			"ks_content_id":    cfg["advert_third_ksContentId"+sid],
			"read_reward_id":   cfg["advert_third_readRewardId"+sid],
		})
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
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
	writeResp := func(code int, msg, realURL string) {
		resp := g.Map{
			"code": code,
			"msg":  msg,
			"time": gconv.Float64(fmt.Sprintf("%.6f", time.Since(startAt).Seconds())),
		}
		if realURL != "" {
			resp["url"] = realURL
		}
		r.Response.WriteJson(resp)
	}

	raw := r.Get("url").String()
	if raw == "" {
		writeResp(404, "请传入url参数", "")
		return
	}

	// Step 1: normalize escapes so cycani/jciyuan API URLs don't break later
	urlStr := strings.ReplaceAll(raw, `\/`, `/`)
	urlStr = strings.ReplaceAll(urlStr, `\\`, `\`)
	urlStr = strings.TrimSpace(urlStr)

	// Step 2: strip "PLAYER-CODE-" prefix (3-12 uppercase letters) + base64 decode
	playerCode := ""
	if idx := strings.Index(urlStr, "-"); idx > 0 && idx <= 12 {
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

	// Step 3: Direct link short-circuit (.m3u8 / .mp4 / .flv / .m4v / .webm)
	if looksLikeMediaURL(urlStr) {
		_ = playerCode
		writeResp(200, "直链透传", urlStr)
		return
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
			writeResp(200, "cycani解析成功", resolved)
			return
		} else if err != nil {
			writeResp(202, "cycani解析失败: "+err.Error(), "")
			return
		}
	}

	// Step 4: Proxy to external jiexi.php when configured (mwcy.net /
	// jciyuan.com / cycani.org HTML play page or NBY/Ace/yydm encrypted tokens).
	// The external jiexi URL is read from vodplayer[<code>].parse_external_jiexi
	// or vodplayer["*"].parse_external_jiexi as a global fallback.
	if external := resolveExternalJiexiURL(playerCode); external != "" {
		if resolved, err := proxyToJiexi(external, urlStr); err == nil && resolved != "" {
			writeResp(200, "解析成功", resolved)
			return
		}
	}

	// Step 5: Do NOT pass through unresolved http(s) pages as code=200. media_kit
	// would try to open HTML/JSON as media and report "Failed to recognize file
	// format." Return an explicit failure so the APP can show a clear message.
	writeResp(202, "未解析到可播放媒体地址", "")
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

// resolveExternalJiexiURL looks up a fallback jiexi.php proxy URL from the
// vodplayer config.  Priority: player-specific key > wildcard "*" key > empty.
func resolveExternalJiexiURL(playerCode string) string {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return ""
	}
	players, ok := cfgData["vodplayer"].(map[string]interface{})
	if !ok {
		return ""
	}
	lookup := func(code string) string {
		v, has := players[code]
		if !has {
			return ""
		}
		m, ok2 := v.(map[string]interface{})
		if !ok2 {
			return ""
		}
		for _, k := range []string{"parse_external_jiexi", "jiexi", "external_parse", "jx"} {
			if u := gconv.String(m[k]); u != "" {
				return u
			}
		}
		return ""
	}
	if playerCode != "" {
		if u := lookup(playerCode); u != "" {
			return u
		}
	}
	return lookup("*")
}

// proxyToJiexi forwards the URL to a jiexi.php endpoint (same wire format as
// the PHP jiexi.php we ship) and returns the resolved media URL or error.
func proxyToJiexi(jiexiBase, targetURL string) (string, error) {
	if !strings.Contains(jiexiBase, "?") {
		jiexiBase += "?url="
	} else if !strings.HasSuffix(jiexiBase, "url=") && !strings.HasSuffix(jiexiBase, "&") {
		jiexiBase += "&url="
	}
	full := jiexiBase + url.QueryEscape(targetURL)

	ctx := context.Background()
	_ = ctx
	client := &http.Client{Timeout: 25 * time.Second}
	req, err := http.NewRequest(http.MethodGet, full, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	req.Header.Set("Accept", "application/json, */*")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var out struct {
		Code int    `json:"code"`
		URL  string `json:"url"`
	}
	_ = json.Unmarshal(b, &out)
	if out.Code == 200 && out.URL != "" {
		return out.URL, nil
	}
	return "", fmt.Errorf("jiexi code=%d body=%s", out.Code, string(b))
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
