package controller

import (
	"context"
	"net/url"
	"strconv"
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

func appAnalyticsVisitorID(r *ghttp.Request) string {
	for _, name := range []string{"visitor_id", "visitorId", "device_id", "deviceId", "uuid"} {
		if v := strings.TrimSpace(r.Get(name).String()); v != "" {
			return v
		}
	}
	if r.Session != nil {
		if v, err := r.Session.Get("visitor_id"); err == nil && v != nil && gconv.String(v) != "" {
			return gconv.String(v)
		}
	}
	return strconv.FormatInt(ipToLong(r.GetClientIp()), 10)
}

func appAnalyticsUserID(r *ghttp.Request) int {
	if id := appUserID(r); id > 0 {
		return id
	}
	return gconv.Int(r.Get("user_id").String())
}

func appAnalyticsInsert(db gdb.DB, table string, row g.Map) {
	_, _ = db.Model(table).Data(row).Insert()
}

func appAnalyticsRecordPageView(r *ghttp.Request, event string) {
	db, err := service.GetDB()
	if err != nil || db == nil || !utils.IsInstalled() {
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix
	now := time.Now()
	statDate := now.Format("2006-01-02")
	ts := now.Unix()

	path := strings.TrimSpace(r.Get("path").String())
	if path == "" {
		path = strings.TrimSpace(r.Get("url").String())
	}
	if path == "" {
		path = event
	}
	if len(path) > 512 {
		path = path[:512]
	}
	prevPath := strings.TrimSpace(r.Get("prev_path").String())
	if prevPath == "" {
		prevPath = strings.TrimSpace(r.Get("previous_path").String())
	}
	if len(prevPath) > 512 {
		prevPath = prevPath[:512]
	}
	refererHost := strings.TrimSpace(r.Get("referer_host").String())
	if refererHost == "" {
		referer := r.GetHeader("Referer")
		if referer != "" {
			if u, err := url.Parse(referer); err == nil {
				refererHost = u.Host
			}
		}
	}
	if len(refererHost) > 255 {
		refererHost = refererHost[:255]
	}
	visitorID := appAnalyticsVisitorID(r)
	if len(visitorID) > 64 {
		visitorID = visitorID[:64]
	}
	userID := appAnalyticsUserID(r)
	mid := gconv.Int(r.Get("mid").String())
	rid := gconv.Int(r.Get("rid").String())
	if rid == 0 {
		rid = appContentID(r, "id", "vod_id", "art_id", "manga_id", "drama_id", "content_id", "rid")
	}
	typeID := gconv.Int(r.Get("type_id").String())
	stayMS := gconv.Int(r.Get("stay_ms").String())
	sessionID := gconv.Int64(r.Get("session_id").String())

	appAnalyticsInsert(db, prefix+"analytics_pageview", g.Map{
		"session_id":   sessionID,
		"visitor_id":   visitorID,
		"user_id":      userID,
		"path":         path,
		"mid":          mid,
		"rid":          rid,
		"type_id":      typeID,
		"stay_ms":      stayMS,
		"prev_path":    prevPath,
		"referer_host": refererHost,
		"ts":           ts,
		"stat_date":    statDate,
	})

	// Keep the app front-end events feeding the same daily table the admin
	// welcome page reads.
	appAnalyticsRebuildDay(statDate)
}

func appAnalyticsRebuildDayOverview(r *ghttp.Request) {
	statDate := strings.TrimSpace(r.Get("stat_date").String())
	if statDate == "" {
		statDate = time.Now().Format("2006-01-02")
	}
	appAnalyticsRebuildDay(statDate)
}

func appAnalyticsRebuildDay(statDate string) {
	db, err := service.GetDB()
	if err != nil || db == nil || !utils.IsInstalled() {
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	pv := 0
	uv := 0
	sessionCnt := 0
	if row, err := db.Model(prefix+"analytics_pageview").Where("stat_date", statDate).Fields("COUNT(*) as c").One(); err == nil && row != nil {
		pv = row["c"].Int()
	}
	if row, err := db.Model(prefix+"analytics_pageview").Where("stat_date", statDate).Fields("COUNT(DISTINCT visitor_id) as c").One(); err == nil && row != nil {
		uv = row["c"].Int()
	}
	if row, err := db.Model(prefix+"analytics_pageview").Where("stat_date", statDate).Fields("COUNT(DISTINCT session_id) as c").One(); err == nil && row != nil {
		sessionCnt = row["c"].Int()
	}

	orderPaidCnt := 0
	orderPaidAmount := 0.0
	if order, err := db.Model(prefix+"order").
		Where("order_status", 1).
		Where("order_pay_time >= ?", mustUnixStart(statDate)).
		Where("order_pay_time < ?", mustUnixStart(statDate)+86400).
		Fields("COUNT(*) as c, COALESCE(SUM(order_price),0) as amount").One(); err == nil && order != nil {
		orderPaidCnt = order["c"].Int()
		orderPaidAmount = order["amount"].Float64()
	}

	sql := "INSERT INTO `" + prefix + "analytics_day_overview`" +
		" (stat_date,pv,uv,session_cnt,order_paid_cnt,order_paid_amount,updated_at) VALUES (?,?,?,?,?,?,?)" +
		" ON DUPLICATE KEY UPDATE pv=VALUES(pv),uv=VALUES(uv),session_cnt=VALUES(session_cnt)," +
		"order_paid_cnt=VALUES(order_paid_cnt),order_paid_amount=VALUES(order_paid_amount),updated_at=VALUES(updated_at)"
	_, _ = db.Exec(context.Background(), sql, statDate, pv, uv, sessionCnt, orderPaidCnt, orderPaidAmount, time.Now().Unix())
}

func mustUnixStart(date string) int64 {
	t, _ := time.ParseInLocation("2006-01-02", date, time.Local)
	return t.Unix()
}

// AppAnalyticsTrack accepts frontend-app analytics events and writes them to
// the same tables used by admin welcome statistics.
func (c *AppApiController) AppAnalyticsTrack(r *ghttp.Request) {
	event := strings.TrimSpace(r.Get("event").String())
	if event == "" {
		event = strings.TrimSpace(r.Get("event_code").String())
	}
	if event == "" {
		event = "page_view"
	}
	switch strings.ToLower(event) {
	case "page_view", "pageview", "view", "visit", "screen_view":
		appAnalyticsRecordPageView(r, event)
	case "order_paid", "order", "recharge", "income", "pay":
		// Income remains source-of-truth in mac_order; rebuild today's totals
		// so 本日入金 reflects app payments as soon as they are recorded.
		appAnalyticsRebuildDayOverview(r)
	default:
		appAnalyticsRecordPageView(r, event)
	}
	c.writeAppJSON(r, 1, "success", nil)
}
