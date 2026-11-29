package controller

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

const (
	monitorStateCronLast = "cron_last"
	monitorStateCronKey  = "cron_token"
)

type monitorRule struct {
	ID          int
	Name        string
	Source      string
	Metric      string
	Agg         string
	Window      int
	Op          string
	Threshold   float64
	ForMin      int
	Severity    int
	SilenceMin  int
	RecoverMin  int
	Channels    string
	DetectMode  string
	DetectParam string
}

type monitorDetectParam struct {
	K            float64 `json:"k"`
	BaselineDays int     `json:"baseline_days"`
	MinSample    int     `json:"min_sample"`
	MinAbs       float64 `json:"min_abs"`
}

func monitorDB() (gdb.DB, string, error) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		if err == nil {
			err = fmt.Errorf("database unavailable")
		}
		return nil, "", err
	}
	return db, strings.ReplaceAll(cfg.Database.Prefix, "`", ""), nil
}

func monitorConfigMap() g.Map {
	out := g.Map{
		"enabled":               "0",
		"req_metrics_enabled":   "0",
		"req_sample_rate":       "100",
		"slow_ms":               "500",
		"retain_min_days":       "3",
		"retain_hour_days":      "30",
		"disk_mounts":           "",
		"heartbeat_url":         "",
		"access_track_enabled":  "0",
		"notify_user_ids":       "",
		"alert_emails":          "",
		"webhook_url":           "",
		"webhook_secret":        "",
		"webhook_allow_private": "0",
		"telegram_token":        "",
		"telegram_chat_id":      "",
		"dingtalk_token":        "",
		"dingtalk_secret":       "",
		"wecom_key":             "",
		"serverchan_key":        "",
		"notify_budget_hour":    "60",
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return out
	}
	if raw, ok := cfgData["monitor"].(map[string]interface{}); ok {
		for k, v := range raw {
			if gconv.String(v) != "" {
				out[k] = gconv.String(v)
			}
		}
	}
	return out
}

func monitorStr(cfg g.Map, key, def string) string {
	v := gconv.String(cfg[key])
	if v == "" {
		return def
	}
	return v
}

func monitorInt(cfg g.Map, key string, def int) int {
	v := gconv.String(cfg[key])
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func monitorStateGet(db gdb.DB, prefix, key string) (int64, string) {
	row, _ := db.Model(prefix+"monitor_state").Where("state_key", key).One()
	if row == nil {
		return 0, ""
	}
	return row["state_num"].Int64(), row["state_val"].String()
}

func monitorStateSet(db gdb.DB, prefix, key string, num int64, val string) error {
	table := "`" + prefix + "monitor_state`"
	sql := "INSERT INTO " + table + " (`state_key`,`state_num`,`state_val`,`updated_at`) VALUES(?,?,?,?) " +
		"ON DUPLICATE KEY UPDATE `state_num`=VALUES(`state_num`),`state_val`=VALUES(`state_val`),`updated_at`=VALUES(`updated_at`)"
	_, err := db.Exec(gctx.New(), sql, key, num, val, time.Now().Unix())
	return err
}

func monitorCronToken() string {
	db, prefix, err := monitorDB()
	if err != nil || db == nil {
		return ""
	}
	_, token := monitorStateGet(db, prefix, monitorStateCronKey)
	if token != "" {
		return token
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	token = hex.EncodeToString(buf)
	_ = monitorStateSet(db, prefix, monitorStateCronKey, 0, token)
	return token
}

func monitorCronURL(r *ghttp.Request) string {
	base := ""
	if cfgData := loadMaccmsConfig(); cfgData != nil {
		if site, ok := cfgData["site"].(map[string]interface{}); ok {
			base = strings.TrimSpace(gconv.String(site["site_url"]))
		}
	}
	if base == "" && r != nil && r.Request != nil {
		scheme := "http"
		if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
			scheme = strings.Split(forwarded, ",")[0]
		} else if r.Request.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Request.Host
	}
	if base == "" {
		base = "http://localhost"
	}
	return strings.TrimRight(base, "/") + "/monitor/cron?token=" + monitorCronToken()
}

// Cron 是给 crontab 调用的公开入口，使用可轮换 token 鉴权。
func (c *MonitorController) Cron(r *ghttp.Request) {
	token := strings.TrimSpace(r.Get("token").String())
	expected := monitorCronToken()
	if expected == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "cron token 无效"})
		return
	}

	db, prefix, err := monitorDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cfg := monitorConfigMap()
	if monitorInt(cfg, "enabled", 0) != 1 {
		monitorStateSet(db, prefix, monitorStateCronLast, time.Now().Unix(), "")
		r.Response.WriteJson(g.Map{"code": 0, "msg": "监控未启用"})
		return
	}

	rate := monitorInt(cfg, "req_sample_rate", 100)
	utils.SetHTTPMetricsSampleRate(rate)

	now := time.Now().Unix()
	minute := now / 60 * 60
	written := 0

	for key, value := range collectSystemMetrics(cfg) {
		if writeMonitorMetric(db, prefix, key, minute, 1, value) == nil {
			written++
		}
	}
	for key, value := range collectDBMetrics(db, prefix) {
		if writeMonitorMetric(db, prefix, key, minute, 1, value) == nil {
			written++
		}
	}
	for key, value := range collectAnalyticsMetrics(db, prefix) {
		if writeMonitorMetric(db, prefix, key, minute, 1, value) == nil {
			written++
		}
	}
	online := int64(0)
	if monitorInt(cfg, "access_track_enabled", 0) == 1 {
		online = processAbnormalAccess(db, prefix, cfg)
	} else {
		utils.FlushAccessRecords()
	}
	for bucketMinute, metric := range utils.FlushHTTPRequestMetrics() {
		if monitorInt(cfg, "req_metrics_enabled", 0) != 1 {
			continue
		}
		values := map[string]float64{
			"http.req":     metric.Req,
			"http.4xx":     metric.Err4,
			"http.5xx":     metric.Err5,
			"http.slow":    metric.Slow,
			"http.lat.max": metric.MaxLatency,
			"http.lat":     metric.P95Latency,
			"biz.online":   float64(online),
			"biz.pv5m":     metric.Req * 5,
		}
		for key, value := range values {
			if writeMonitorMetric(db, prefix, key, bucketMinute, 2, value) == nil {
				written++
			}
		}
	}

	_ = monitorStateSet(db, prefix, monitorStateCronLast, now, "")
	pingMonitorHeartbeat(monitorStr(cfg, "heartbeat_url", ""))
	cleanupMonitorMetrics(db, prefix, cfg, now)
	alerts := evaluateMonitorRules(db, prefix, cfg, now)

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"ts": now, "metrics": written, "alerts": alerts,
	}})
}

func writeMonitorMetric(db gdb.DB, prefix, key string, minute int64, metricType int, value float64) error {
	table := "`" + prefix + "monitor_metric_min`"
	sql := "INSERT INTO " + table + " (`metric_key`,`stat_min`,`metric_type`,`metric_value`,`updated_at`) VALUES(?,?,?,?,?) " +
		"ON DUPLICATE KEY UPDATE `metric_type`=VALUES(`metric_type`),`metric_value`=VALUES(`metric_value`),`updated_at`=VALUES(`updated_at`)"
	_, err := db.Exec(gctx.New(), sql, key, minute, metricType, value, time.Now().Unix())
	return err
}

func collectSystemMetrics(cfg g.Map) map[string]float64 {
	out := map[string]float64{}
	out["sys.cpu.pct"] = readCPUPct()
	out["sys.mem.used_pct"] = readMemoryPct()
	out["sys.load1"] = readLoad1()

	mounts := strings.Split(monitorStr(cfg, "disk_mounts", ""), ",")
	if len(mounts) == 1 && strings.TrimSpace(mounts[0]) == "" {
		mounts = []string{"/"}
	}
	for _, mount := range mounts {
		mount = strings.TrimSpace(mount)
		if mount == "" {
			continue
		}
		key := "sys.disk.used_pct|" + mount
		out[key] = diskUsedPct(mount)
	}
	return out
}

func readCPUPct() float64 {
	read := func() (idle, total float64, ok bool) {
		b, err := os.ReadFile("/proc/stat")
		if err != nil {
			return 0, 0, false
		}
		line := strings.SplitN(string(b), "\n", 2)[0]
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			return 0, 0, false
		}
		values := make([]float64, 0, len(fields)-1)
		for _, f := range fields[1:] {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				return 0, 0, false
			}
			values = append(values, v)
		}
		total = 0
		for _, v := range values {
			total += v
		}
		idle = values[3]
		if len(values) > 4 {
			idle += values[4] // iowait
		}
		return idle, total, true
	}

	idle1, total1, ok1 := read()
	if !ok1 {
		return 0
	}
	time.Sleep(150 * time.Millisecond)
	idle2, total2, ok2 := read()
	if !ok2 || total2 <= total1 {
		return 0
	}
	idleDelta := idle2 - idle1
	totalDelta := total2 - total1
	if totalDelta <= 0 {
		return 0
	}
	pct := 100 * (1 - idleDelta/totalDelta)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}

func readMemoryPct() float64 {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	var total, available float64
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, _ := strconv.ParseFloat(fields[1], 64)
		switch fields[0] {
		case "MemTotal:":
			total = value
		case "MemAvailable:":
			available = value
		}
	}
	if total <= 0 {
		return 0
	}
	pct := 100 * (total - available) / total
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}

func readLoad1() float64 {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func diskUsedPct(mount string) float64 {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(mount, &stat); err != nil || stat.Blocks == 0 {
		return 0
	}
	used := stat.Blocks - stat.Bfree
	pct := 100 * float64(used) / float64(stat.Blocks)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}

func collectDBMetrics(db gdb.DB, prefix string) map[string]float64 {
	out := map[string]float64{}
	for variable, key := range map[string]string{
		"Threads_connected": "db.threads_connected",
		"Slow_queries":      "db.slow_queries",
	} {
		rows, err := db.GetAll(gctx.New(), "SHOW GLOBAL STATUS LIKE ?", variable)
		if err != nil {
			continue
		}
		for _, row := range rows {
			out[key] = row["Value"].Float64()
		}
	}
	return out
}

func collectAnalyticsMetrics(db gdb.DB, prefix string) map[string]float64 {
	out := map[string]float64{
		"analytics.order_cnt":       0,
		"analytics.recharge_amount": 0,
		"analytics.pv":              0,
		"analytics.uv":              0,
		"analytics.bounce_rate":     0,
	}
	today := time.Now().Format("2006-01-02")
	row, _ := db.Model(prefix+"analytics_day_overview").Where("stat_date", today).One()
	if row != nil {
		out["analytics.order_cnt"] = row["order_paid_cnt"].Float64()
		out["analytics.recharge_amount"] = row["recharge_amount"].Float64()
		out["analytics.pv"] = row["pv"].Float64()
		out["analytics.uv"] = row["uv"].Float64()
		out["analytics.bounce_rate"] = row["bounce_rate"].Float64()
		return out
	}

	todayStart := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.Local).Unix()
	if count, err := db.Model(prefix+"order").Where("order_status", 1).WhereGTE("order_time", todayStart).Count(); err == nil {
		out["analytics.order_cnt"] = float64(count)
	}
	if value, err := db.GetValue(gctx.New(), "SELECT COALESCE(SUM(order_price),0) FROM `"+prefix+"order` WHERE order_status=1 AND order_time>=?", todayStart); err == nil {
		out["analytics.recharge_amount"] = value.Float64()
	}
	if count, err := db.Model(prefix+"visit").WhereGTE("visit_time", todayStart).Count(); err == nil {
		out["analytics.pv"] = float64(count)
	}
	return out
}

func pingMonitorHeartbeat(rawURL string) {
	if rawURL == "" {
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !monitorURLAllowed(rawURL, true) {
		return
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
}

// processAbnormalAccess 把内存里的 IP×分钟访问记录按阈值筛选后落库，
// 同时写出 sec.* 派生指标，供现有告警规则复用。
func processAbnormalAccess(db gdb.DB, prefix string, cfg g.Map) int64 {
	records := utils.FlushAccessRecords()
	ccThreshold := monitorInt(cfg, "access_cc_threshold", 120)
	if ccThreshold < 1 {
		ccThreshold = 120
	}
	err4Threshold := monitorInt(cfg, "access_err4_threshold", 20)
	if err4Threshold < 1 {
		err4Threshold = 20
	}
	whitelist := monitorStr(cfg, "ban_whitelist", "")
	table := "`" + prefix + "monitor_abnormal_access`"
	now := time.Now().Unix()
	maxHits := float64(0)
	scanHits := float64(0)
	highIPs := float64(0)
	online := map[string]bool{}

	for minute, bucket := range records {
		for ip, item := range bucket {
			online[ip] = true
			if float64(item.Hits) > maxHits {
				maxHits = float64(item.Hits)
			}
			scanHits += float64(item.Scan)
			score := 0
			if item.Hits >= ccThreshold {
				score += 40
			}
			if item.Err4 >= err4Threshold {
				score += 25
			}
			if item.Scan > 0 {
				score += 10 * item.Scan
			}
			if item.BadUA > 0 {
				score += 10 * item.BadUA
			}
			if item.Blocked > 0 {
				score += 15 * item.Blocked
			}
			if score > 100 {
				score = 100
			}
			level := 0
			if score >= 70 {
				level = 2
				highIPs++
			} else if score >= 40 {
				level = 1
			}
			if level == 0 || monitorIPWhitelisted(ip, whitelist) {
				continue
			}
			sql := "INSERT INTO " + table + " (`access_ip`,`stat_min`,`hit_cnt`,`err4_cnt`,`err5_cnt`,`scan_cnt`,`bad_ua_cnt`,`blocked_cnt`,`risk_score`,`access_level`,`last_ua`,`last_path`,`updated_at`) " +
				"VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE " +
				"`hit_cnt`=VALUES(`hit_cnt`),`err4_cnt`=VALUES(`err4_cnt`),`err5_cnt`=VALUES(`err5_cnt`),`scan_cnt`=VALUES(`scan_cnt`),`bad_ua_cnt`=VALUES(`bad_ua_cnt`),`blocked_cnt`=VALUES(`blocked_cnt`),`risk_score`=VALUES(`risk_score`),`access_level`=VALUES(`access_level`),`last_ua`=VALUES(`last_ua`),`last_path`=VALUES(`last_path`),`updated_at`=VALUES(`updated_at`)"
			_, _ = db.Exec(gctx.New(), sql, ip, minute, item.Hits, item.Err4, item.Err5,
				item.Scan, item.BadUA, item.Blocked, score, level, item.LastUA, item.LastPath, now)
		}
	}

	minute := now / 60 * 60
	for key, value := range map[string]float64{
		"sec.cc_max_hits":      maxHits,
		"sec.scan_hits":        scanHits,
		"sec.abnormal_ip_high": highIPs,
	} {
		_ = writeMonitorMetric(db, prefix, key, minute, 1, value)
	}
	return int64(len(online))
}

func monitorIPWhitelisted(ip, whitelist string) bool {
	if strings.TrimSpace(whitelist) == "" {
		return false
	}
	parsedIP := net.ParseIP(ip)
	for _, raw := range strings.Split(whitelist, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if entry == ip {
			return true
		}
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && parsedIP != nil && network.Contains(parsedIP) {
				return true
			}
		}
	}
	return false
}

func cleanupMonitorMetrics(db gdb.DB, prefix string, cfg g.Map, now int64) {
	minDays := monitorInt(cfg, "retain_min_days", 3)
	if minDays < 1 {
		minDays = 1
	}
	if minDays > 14 {
		minDays = 14
	}
	_, _ = db.Exec(gctx.New(), "DELETE FROM `"+prefix+"monitor_metric_min` WHERE stat_min<?", now-int64(minDays)*86400)
}

func loadMonitorRules(db gdb.DB, prefix string) []monitorRule {
	records, _ := db.Model(prefix+"monitor_alert_rule").Where("rule_status", 1).All()
	rules := make([]monitorRule, 0, len(records))
	for _, row := range records {
		rules = append(rules, monitorRule{
			ID:          row["rule_id"].Int(),
			Name:        row["rule_name"].String(),
			Source:      row["rule_source"].String(),
			Metric:      row["rule_metric"].String(),
			Agg:         row["rule_agg"].String(),
			Window:      row["rule_window_min"].Int(),
			Op:          row["rule_op"].String(),
			Threshold:   row["rule_threshold"].Float64(),
			ForMin:      row["rule_for_min"].Int(),
			Severity:    row["rule_severity"].Int(),
			SilenceMin:  row["rule_silence_min"].Int(),
			RecoverMin:  row["rule_recover_min"].Int(),
			Channels:    row["rule_channels"].String(),
			DetectMode:  row["rule_detect_mode"].String(),
			DetectParam: row["rule_detect_param"].String(),
		})
	}
	return rules
}

func evaluateMonitorRules(db gdb.DB, prefix string, cfg g.Map, now int64) int {
	rules := loadMonitorRules(db, prefix)
	count := 0
	for _, rule := range rules {
		fired := false
		value := 0.0
		baseline := 0.0
		if rule.Source == "analytics" {
			fired, value, baseline = evaluateAnalyticsRule(db, prefix, rule, now)
		} else {
			fired, value = evaluateMetricRule(db, prefix, rule, now)
		}
		if handleMonitorEvent(db, prefix, cfg, rule, fired, value, baseline, now) {
			count++
		}
	}
	return count
}

func metricPoints(db gdb.DB, prefix, key string, from, to int64) map[int64]float64 {
	rows, _ := db.Model(prefix+"monitor_metric_min").
		Where("metric_key", key).
		WhereGTE("stat_min", from).
		WhereLTE("stat_min", to).
		All()
	out := make(map[int64]float64, len(rows))
	for _, row := range rows {
		out[row["stat_min"].Int64()] = row["metric_value"].Float64()
	}
	return out
}

func latestMetricPoint(points map[int64]float64) float64 {
	var latestMinute int64
	var value float64
	for minute, v := range points {
		if minute > latestMinute {
			latestMinute = minute
			value = v
		}
	}
	return value
}

func evaluateMetricRule(db gdb.DB, prefix string, rule monitorRule, now int64) (bool, float64) {
	minute := now / 60 * 60
	window := rule.Window
	if window < 1 {
		window = 5
	}
	if window > 1440 {
		window = 1440
	}
	points := metricPoints(db, prefix, rule.Metric, minute-int64(window)*60-60, minute)
	values := make([]float64, 0, len(points))
	for _, v := range points {
		values = append(values, v)
	}
	value := aggregateMonitorValues(values, rule.Agg)
	fired := compareMonitorValue(value, rule.Op, rule.Threshold)

	if rule.ForMin > 0 {
		fired = true
		for i := 0; i < rule.ForMin; i++ {
			target := minute - int64(i)*60
			v, ok := points[target]
			if !ok || !compareMonitorValue(v, rule.Op, rule.Threshold) {
				fired = false
				break
			}
		}
	}
	return fired, value
}

func evaluateAnalyticsRule(db gdb.DB, prefix string, rule monitorRule, now int64) (bool, float64, float64) {
	minute := now / 60 * 60
	param := monitorDetectParam{K: 3, BaselineDays: 14, MinSample: 7}
	if rule.DetectParam != "" {
		_ = json.Unmarshal([]byte(rule.DetectParam), &param)
	}
	if param.K <= 0 {
		param.K = 3
	}
	if param.BaselineDays < 1 {
		param.BaselineDays = 14
	}
	if param.MinSample < 1 {
		param.MinSample = 1
	}

	points := metricPoints(db, prefix, rule.Metric, minute-int64(param.BaselineDays)*1440*60, minute)
	current := latestMetricPoint(points)
	if current == 0 {
		// 当前分钟还没落库时退回上一分钟，避免每 60 秒误报一次掉零。
		if v, ok := points[minute-60]; ok {
			current = v
		}
	}

	switch rule.DetectMode {
	case "zerodrop":
		mean, _ := monitorMeanStd(points, minute-60)
		return strings.TrimSpace(rule.Op) == "lt" && current <= param.MinAbs && mean >= param.MinAbs, current, mean
	case "zscore":
		mean, std := monitorMeanStd(points, minute-60)
		if std == 0 {
			std = math.Max(math.Abs(mean)*0.05, param.MinAbs)
		}
		if std == 0 {
			return false, current, mean
		}
		z := (current - mean) / std
		if strings.TrimSpace(rule.Op) == "gt" {
			return z >= param.K && current >= mean+param.MinAbs, current, mean
		}
		return z <= -param.K && current <= mean-param.MinAbs, current, mean
	case "yoy", "mom":
		interval := int64(60)
		if rule.DetectMode == "yoy" {
			interval = 1440
		}
		baseline, ok := nearestMetricPoint(points, minute-interval, 10)
		if !ok || baseline == 0 {
			return false, current, baseline
		}
		deviation := (current - baseline) / baseline
		return compareMonitorValue(deviation, rule.Op, rule.Threshold), current, baseline
	default:
		return compareMonitorValue(current, rule.Op, rule.Threshold), current, 0
	}
}

func nearestMetricPoint(points map[int64]float64, target int64, toleranceMin int64) (float64, bool) {
	for i := int64(0); i <= toleranceMin; i++ {
		if v, ok := points[target+i*60]; ok {
			return v, true
		}
		if v, ok := points[target-i*60]; ok && i > 0 {
			return v, true
		}
	}
	return 0, false
}

func monitorMeanStd(points map[int64]float64, before int64) (float64, float64) {
	values := make([]float64, 0, len(points))
	for minute, v := range points {
		if minute <= before {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	variance := 0.0
	for _, v := range values {
		d := v - mean
		variance += d * d
	}
	return mean, math.Sqrt(variance / float64(len(values)))
}

func aggregateMonitorValues(values []float64, agg string) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	switch strings.ToLower(agg) {
	case "max":
		return sorted[len(sorted)-1]
	case "min":
		return sorted[0]
	case "sum":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum
	case "last":
		return values[len(values)-1]
	case "p95":
		idx := int(float64(len(sorted))*0.95) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	default:
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum / float64(len(values))
	}
}

func compareMonitorValue(value float64, op string, threshold float64) bool {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "gte":
		return value >= threshold
	case "lt":
		return value < threshold
	case "lte":
		return value <= threshold
	default:
		return value > threshold
	}
}

func handleMonitorEvent(db gdb.DB, prefix string, cfg g.Map, rule monitorRule, fired bool, value, baseline float64, now int64) bool {
	sum := fmt.Sprintf("%x", md5.Sum([]byte(fmt.Sprintf("%d|%s|%s", rule.ID, rule.Metric, rule.Source))))
	table := prefix + "monitor_alert_event"
	active, _ := db.Model(table).Where("event_fingerprint", sum).Where("event_end_ts", 0).One()

	if fired {
		_ = monitorStateSet(db, prefix, "alert_recover:"+sum, 0, "")
		summary := fmt.Sprintf("%s：%s=%s，阈值 %s", rule.Name, rule.Metric, formatMonitorFloat(value), formatMonitorFloat(rule.Threshold))
		if active == nil {
			_, _ = db.Model(table).Insert(g.Map{
				"rule_id":             rule.ID,
				"rule_name":           rule.Name,
				"event_metric":        rule.Metric,
				"event_severity":      rule.Severity,
				"event_status":        1,
				"event_value":         value,
				"event_baseline":      baseline,
				"event_threshold":     rule.Threshold,
				"event_summary":       truncateMonitorString(summary, 500),
				"event_fingerprint":   sum,
				"event_start_ts":      now,
				"event_last_ts":       now,
				"event_notify_ts":     now,
				"event_notify_cnt":    1,
				"event_notify_result": gconv.String(sendMonitorNotification(cfg, rule, summary, value, false)),
			})
			return true
		}

		data := g.Map{
			"event_value":     value,
			"event_baseline":  baseline,
			"event_threshold": rule.Threshold,
			"event_summary":   truncateMonitorString(summary, 500),
			"event_last_ts":   now,
		}
		lastNotify := active["event_notify_ts"].Int64()
		status := active["event_status"].Int()
		if status == 1 && now-lastNotify >= int64(rule.SilenceMin)*60 {
			data["event_notify_ts"] = now
			data["event_notify_cnt"] = gdb.Raw("event_notify_cnt+1")
			data["event_notify_result"] = gconv.String(sendMonitorNotification(cfg, rule, summary, value, false))
			_, _ = db.Model(table).Where("event_id", active["event_id"].Int()).Data(data).Update()
			return true
		}
		_, _ = db.Model(table).Where("event_id", active["event_id"].Int()).Data(data).Update()
		return false
	}

	if active == nil {
		return false
	}
	first, _ := monitorStateGet(db, prefix, "alert_recover:"+sum)
	if first == 0 {
		first = now
		_ = monitorStateSet(db, prefix, "alert_recover:"+sum, first, "")
	}
	if rule.RecoverMin > 0 && now-first < int64(rule.RecoverMin)*60 {
		return false
	}
	summary := fmt.Sprintf("%s：%s 已恢复，当前值 %s", rule.Name, rule.Metric, formatMonitorFloat(value))
	_, _ = db.Model(table).Where("event_id", active["event_id"].Int()).Data(g.Map{
		"event_status":  2,
		"event_end_ts":  now,
		"event_last_ts": now,
		"event_summary": truncateMonitorString(summary, 500),
	}).Update()
	_ = monitorStateSet(db, prefix, "alert_recover:"+sum, 0, "")
	sendMonitorNotification(cfg, rule, summary, value, true)
	return true
}

func formatMonitorFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func truncateMonitorString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func sendMonitorNotification(cfg g.Map, rule monitorRule, summary string, value float64, recovered bool) map[string]string {
	results := map[string]string{}
	if !notifyBudgetAllow(cfg) {
		return map[string]string{"budget": "通知预算已用尽"}
	}

	channels := strings.Split(rule.Channels, ",")
	if strings.TrimSpace(rule.Channels) == "" {
		channels = []string{"notify"}
	}
	title := "[监控告警] " + rule.Name
	if recovered {
		title = "[监控恢复] " + rule.Name
	}
	body := fmt.Sprintf("%s\n当前值：%s\n时间：%s", summary, formatMonitorFloat(value), time.Now().Format("2006-01-02 15:04:05"))

	for _, channel := range channels {
		switch strings.ToLower(strings.TrimSpace(channel)) {
		case "notify":
			results["notify"] = sendMonitorSiteNotice(cfg, title+"\n"+body)
		case "email":
			results["email"] = sendMonitorEmail(cfg, title, body)
		case "webhook":
			results["webhook"] = sendMonitorWebhook(cfg, title, body)
		case "telegram":
			results["telegram"] = sendMonitorTelegram(cfg, body)
		case "dingtalk":
			results["dingtalk"] = sendMonitorDingtalk(cfg, title, body)
		case "wecom":
			results["wecom"] = sendMonitorWecom(cfg, body)
		case "serverchan":
			results["serverchan"] = sendMonitorServerChan(cfg, title, body)
		}
	}
	return results
}

func notifyBudgetAllow(cfg g.Map) bool {
	db, prefix, err := monitorDB()
	if err != nil || db == nil {
		return false
	}
	budget := monitorInt(cfg, "notify_budget_hour", 60)
	if budget < 1 {
		budget = 1
	}
	key := "notify_budget:" + time.Now().Format("2006010215")
	used, _ := monitorStateGet(db, prefix, key)
	if used >= int64(budget) {
		return false
	}
	_ = monitorStateSet(db, prefix, key, used+1, "")
	return true
}

func sendMonitorSiteNotice(cfg g.Map, content string) string {
	db, _, err := monitorDB()
	if err != nil || db == nil {
		return "数据库连接失败"
	}
	ids := strings.Split(monitorStr(cfg, "notify_user_ids", ""), ",")
	sent := 0
	for _, raw := range ids {
		uid, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || uid <= 0 {
			continue
		}
		_, err = db.Model("idsapp_user_notice").Insert(g.Map{
			"user_id":       uid,
			"from_id":       0,
			"from_type":     9,
			"reply_content": truncateMonitorString(content, 500),
			"is_read":       0,
			"create_time":   time.Now().Unix(),
			"reply_link":    consts.AdminPath + "/monitor/event",
		})
		if err == nil {
			sent++
		}
	}
	if len(ids) == 0 {
		return "未配置 notify_user_ids"
	}
	if sent == 0 {
		return "站内通知发送失败"
	}
	return ""
}

func monitorEmailConfig(cfgData g.Map) utils.EmailConfig {
	out := utils.EmailConfig{}
	if cfgData == nil {
		return out
	}
	raw, ok := cfgData["email"].(map[string]interface{})
	if !ok {
		return out
	}
	phpmailer, _ := raw["phpmailer"].(map[string]interface{})
	if phpmailer == nil {
		return out
	}
	out.Host = gconv.String(phpmailer["host"])
	out.Port = gconv.String(phpmailer["port"])
	out.Username = gconv.String(phpmailer["username"])
	out.Password = gconv.String(phpmailer["password"])
	out.Secure = gconv.String(phpmailer["secure"])
	return out
}

func sendMonitorEmail(cfg g.Map, subject, body string) string {
	emails := strings.Split(monitorStr(cfg, "alert_emails", ""), ",")
	if strings.TrimSpace(monitorStr(cfg, "alert_emails", "")) == "" {
		return "未配置 alert_emails"
	}
	emailCfg := monitorEmailConfig(loadMaccmsConfig())
	if emailCfg.Host == "" {
		return "未配置 SMTP"
	}
	lastErr := ""
	for _, to := range emails {
		to = strings.TrimSpace(to)
		if to == "" {
			continue
		}
		if err := utils.SendMail(to, subject, body, emailCfg); err != nil {
			lastErr = err.Error()
		}
	}
	return lastErr
}

func monitorPostJSON(rawURL string, payload interface{}, headers map[string]string) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return monitorDoRequest(req)
}

func monitorDoRequest(req *http.Request) error {
	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func monitorURLAllowed(rawURL string, allowPrivate bool) bool {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if allowPrivate {
		return true
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		return monitorPublicIP(ip)
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if !monitorPublicIP(ip) {
			return false
		}
	}
	return true
}

func monitorPublicIP(ip net.IP) bool {
	return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsMulticast() && !ip.IsUnspecified()
}

func sendMonitorWebhook(cfg g.Map, title, body string) string {
	rawURL := monitorStr(cfg, "webhook_url", "")
	if rawURL == "" {
		return "未配置 webhook_url"
	}
	allowPrivate := monitorInt(cfg, "webhook_allow_private", 0) == 1
	if !monitorURLAllowed(rawURL, allowPrivate) {
		return "webhook 地址不允许访问私网"
	}
	secret := monitorStr(cfg, "webhook_secret", "")
	payload := g.Map{"title": title, "text": body, "time": time.Now().Unix()}
	headers := map[string]string{}
	if secret != "" {
		raw, _ := json.Marshal(payload)
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(raw)
		headers["X-Maccms-Signature"] = hex.EncodeToString(mac.Sum(nil))
	}
	if err := monitorPostJSON(rawURL, payload, headers); err != nil {
		return err.Error()
	}
	return ""
}

func sendMonitorTelegram(cfg g.Map, body string) string {
	token := monitorStr(cfg, "telegram_token", "")
	chatID := monitorStr(cfg, "telegram_chat_id", "")
	if token == "" || chatID == "" {
		return "未配置 Telegram"
	}
	rawURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token)
	return monitorErrorString(monitorPostJSON(rawURL, g.Map{"chat_id": chatID, "text": body}, nil))
}

func sendMonitorDingtalk(cfg g.Map, title, body string) string {
	token := monitorStr(cfg, "dingtalk_token", "")
	if token == "" {
		return "未配置钉钉"
	}
	rawURL := "https://oapi.dingtalk.com/robot/send?access_token=" + token
	secret := monitorStr(cfg, "dingtalk_secret", "")
	if secret != "" {
		timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(timestamp + "\n" + secret))
		rawURL += "&timestamp=" + timestamp + "&sign=" + url.QueryEscape(hex.EncodeToString(mac.Sum(nil)))
	}
	return monitorErrorString(monitorPostJSON(rawURL, g.Map{
		"msgtype": "text",
		"text":    g.Map{"content": title + "\n" + body},
	}, nil))
}

func sendMonitorWecom(cfg g.Map, body string) string {
	key := monitorStr(cfg, "wecom_key", "")
	if key == "" {
		return "未配置企业微信"
	}
	rawURL := "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + key
	return monitorErrorString(monitorPostJSON(rawURL, g.Map{
		"msgtype": "text",
		"text":    g.Map{"content": body},
	}, nil))
}

func sendMonitorServerChan(cfg g.Map, title, body string) string {
	key := monitorStr(cfg, "serverchan_key", "")
	if key == "" {
		return "未配置 ServerChan"
	}
	rawURL := "https://sctapi.ftqq.com/" + key + ".send"
	form := url.Values{}
	form.Set("title", title)
	form.Set("desp", body)
	req, err := http.NewRequest(http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err.Error()
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return monitorErrorString(monitorDoRequest(req))
}

func monitorErrorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// CronTokenReset 轮换 cron token，旧链接立即失效。
func (c *MonitorController) CronTokenReset(r *ghttp.Request) {
	db, prefix, err := monitorDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "生成令牌失败"})
		return
	}
	token := hex.EncodeToString(buf)
	if err := monitorStateSet(db, prefix, monitorStateCronKey, 0, token); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已重置", "data": g.Map{"cron_url": monitorCronURL(r)}})
}

// RuleEnableRecommended 启用 SQL 内置的推荐规则（rule_time_add=0）。
func (c *MonitorController) RuleEnableRecommended(r *ghttp.Request) {
	db, prefix, err := monitorDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	result, err := db.Model(prefix+"monitor_alert_rule").Where("rule_time_add", 0).Data(g.Map{"rule_status": 1, "rule_time": time.Now().Unix()}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	n, _ := result.RowsAffected()
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("已启用 %d 条推荐规则", n)})
}

// RuleTest 测试已配置的推送渠道。
func (c *MonitorController) RuleTest(r *ghttp.Request) {
	cfg := monitorConfigMap()
	channels := strings.TrimSpace(r.Get("channels").String())
	if channels == "" {
		channels = strings.TrimSpace(r.Get("channel").String())
	}
	rule := monitorRule{Name: "测试告警", Metric: "test.notification", Severity: 2, SilenceMin: 0, Channels: channels}
	if channels == "" {
		rule.Channels = "notify,email,webhook,telegram,dingtalk,wecom,serverchan"
	}
	results := sendMonitorNotification(cfg, rule, "监控告警测试通知", 0, false)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "测试完成", "data": results})
}
