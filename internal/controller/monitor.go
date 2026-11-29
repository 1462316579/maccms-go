package controller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type MonitorController struct{}

func NewMonitorController() *MonitorController {
	return &MonitorController{}
}

// monitorTemplateOptions 提供告警规则表单需要的静态选项。
// 这些键以前只在模板里引用，没有任何控制器写入，导致规则页直接渲染失败。
func monitorTemplateOptions() g.Map {
	aggs := []g.Map{}
	for _, v := range []string{"avg", "max", "min", "sum", "last", "p95"} {
		aggs = append(aggs, g.Map{"a": v})
	}
	ops := []g.Map{}
	for _, v := range []string{"gt", "gte", "lt", "lte"} {
		ops = append(ops, g.Map{"o": v})
	}
	channels := []string{"notify", "email", "webhook", "telegram", "dingtalk", "wecom", "serverchan"}
	pushChannels := []g.Map{}
	for _, v := range channels {
		pushChannels = append(pushChannels, g.Map{"ch": v})
	}
	analytics := []g.Map{}
	for _, v := range []string{
		"analytics.order_cnt", "analytics.recharge_amount", "analytics.pv",
		"analytics.uv", "analytics.bounce_rate",
	} {
		analytics = append(analytics, g.Map{"am": v})
	}
	return g.Map{
		"agg_list":          aggs,
		"op_list":           ops,
		"channels":          channels,
		"push_channels":     pushChannels,
		"analytics_metrics": analytics,
	}
}

// Index 服务器性能页
func (c *MonitorController) Index(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/monitor/index.html", g.Map{
		"title":     "服务器性能",
		"heartbeat": monitorHeartbeat(),
		"cron_url":  monitorCronURL(r),
	})
}

// Realtime 实时面板页
func (c *MonitorController) Realtime(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/monitor/realtime.html", g.Map{"title": "实时面板"})
}

// Setting 监控设置页
func (c *MonitorController) Setting(r *ghttp.Request) {
	// 用默认值打底再覆盖已保存项，避免旧配置缺字段时模板出现 <no value>。
	mon := monitorConfigMap()
	cfgData := loadMaccmsConfig()
	if cfgData != nil {
		if m, ok := cfgData["monitor"].(map[string]interface{}); ok {
			for k, v := range m {
				if v != nil {
					mon[k] = gconv.String(v)
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/monitor/setting.html", g.Map{
		"config":        mon,
		"cfg":           mon,
		"title":         "监控设置",
		"heartbeat":     monitorHeartbeat(),
		"heartbeat_url": "/admin/monitor/live",
		"cron_url":      monitorCronURL(r),
	})
}

// monitorHeartbeat 心跳状态（cron dead-man switch）
func monitorHeartbeat() g.Map {
	// 读取指标最新写入时间作为心跳
	last := int64(0)
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		row, _ := db.Model(cfg.Database.Prefix+"monitor_state").Where("state_key", "cron_last").One()
		if row != nil {
			// mac_monitor_state 的数值槽是 state_num，不是 state_value。
			last = row["state_num"].Int64()
		}
	}
	now := time.Now().Unix()
	alive := 0
	if last > 0 && now-last < 300 {
		alive = 1
	}
	age := int64(0)
	if last > 0 {
		age = now - last
	}
	return g.Map{"alive": alive, "last": last, "age": age}
}

// SettingSave 保存监控设置
func (c *MonitorController) SettingSave(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	// 监控设置表单使用平铺字段名（enabled、slow_ms ...），不是 monitor[key]，
	// 之前用 parseFormSection("monitor") 会把所有字段丢掉，保存永远无效。
	mon := g.Map{}
	if existing, ok := cfgData["monitor"].(map[string]interface{}); ok {
		for k, v := range existing {
			mon[k] = v
		}
	}
	for _, key := range []string{
		"enabled", "req_metrics_enabled", "req_sample_rate", "slow_ms",
		"retain_min_days", "retain_hour_days", "disk_mounts", "heartbeat_url",
		"access_track_enabled", "access_cc_threshold", "access_err4_threshold",
		"access_track_max_ip", "ban_whitelist", "notify_user_ids", "alert_emails",
		"webhook_url", "webhook_secret", "webhook_allow_private",
		"telegram_token", "telegram_chat_id", "dingtalk_token", "dingtalk_secret",
		"wecom_key", "serverchan_key", "notify_budget_hour",
	} {
		mon[key] = r.Get(key).String()
	}
	for _, key := range []string{"enabled", "req_metrics_enabled", "access_track_enabled", "webhook_allow_private"} {
		if mon[key] == "" {
			mon[key] = "0"
		}
	}
	cfgData["monitor"] = mon
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Series 指标时间序列（供图表）
func (c *MonitorController) Series(r *ghttp.Request) {
	rangeStr := r.Get("range").String()
	windows := map[string]int64{"1h": 3600, "6h": 21600, "24h": 86400, "72h": 259200, "7d": 604800, "30d": 2592000}
	span, ok := windows[rangeStr]
	if !ok {
		rangeStr = "6h"
		span = 21600
	}
	keys := []string{}
	for _, k := range strings.Split(r.Get("keys").String(), ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "无指标", "data": []interface{}{}})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	to := time.Now().Unix()
	from := to - span
	step := int64(60)
	axis := []int64{}
	for t := (from / step) * step; t <= to; t += step {
		axis = append(axis, t)
	}

	out := []interface{}{axis}
	seriesData := map[string]map[int64]float64{}
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "monitor_metric_min"
		rows, _ := db.Model(tableName).
			WhereIn("metric_key", keys).
			Where("stat_min >= ? and stat_min <= ?", from, to).All()
		for _, row := range rows {
			k := row["metric_key"].String()
			if seriesData[k] == nil {
				seriesData[k] = map[int64]float64{}
			}
			seriesData[k][row["stat_min"].Int64()] = row["metric_value"].Float64()
		}
	}
	for _, k := range keys {
		vals := []interface{}{}
		for _, t := range axis {
			if v, ok := seriesData[k][t]; ok {
				vals = append(vals, v)
			} else {
				vals = append(vals, nil)
			}
		}
		out = append(out, vals)
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "", "data": g.Map{
		"keys": keys, "granularity": "min", "step": step, "data": out,
	}})
}

// Live 实时面板轮询数据
func (c *MonitorController) Live(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	now := time.Now().Unix()
	from := now - 3600
	keys := []string{"biz.online", "biz.pv5m", "http.req", "http.5xx", "sys.load1", "sys.mem.used_pct", "sys.cpu.pct"}
	series := map[string]map[int64]float64{}
	if err == nil && db != nil {
		rows, _ := db.Model(cfg.Database.Prefix+"monitor_metric_min").
			WhereIn("metric_key", keys).Where("stat_min >= ?", from).All()
		for _, row := range rows {
			k := row["metric_key"].String()
			if series[k] == nil {
				series[k] = map[int64]float64{}
			}
			series[k][row["stat_min"].Int64()] = row["metric_value"].Float64()
		}
	}
	lastOf := func(k string) float64 {
		var latestT int64
		var v float64
		for t, val := range series[k] {
			if t > latestT {
				latestT = t
				v = val
			}
		}
		return v
	}
	req5m, err5m := 0.0, 0.0
	for t, v := range series["http.req"] {
		if t >= now-300 {
			req5m += v
		}
	}
	for t, v := range series["http.5xx"] {
		if t >= now-300 {
			err5m += v
		}
	}
	qps, errRate := 0.0, 0.0
	if req5m > 0 {
		qps = req5m / 300.0
		errRate = 100.0 * err5m / req5m
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "", "data": g.Map{
		"ts": now, "online": int64(lastOf("biz.online")), "pv5m": int64(lastOf("biz.pv5m")),
		"qps": qps, "err_rate": errRate,
		"load1": lastOf("sys.load1"), "mem_pct": lastOf("sys.mem.used_pct"), "cpu_pct": lastOf("sys.cpu.pct"),
	}})
}

// Rule 告警规则列表
func (c *MonitorController) Rule(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	list := []interface{}{}
	if err == nil && db != nil {
		records, _ := db.Model(cfg.Database.Prefix + "monitor_alert_rule").OrderDesc("rule_status").OrderAsc("rule_id").All()
		for _, v := range records {
			list = append(list, v.Map())
		}
	}
	data := monitorTemplateOptions()
	data["list"] = list
	data["title"] = "告警规则"
	RenderAdminTpl(r, "admin/monitor/rule.html", data)
}

// RuleInfo 规则编辑数据
func (c *MonitorController) RuleInfo(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}
	if id > 0 {
		cfg := config.GetInstance()
		db, err := service.GetDB()
		if err == nil && db != nil {
			record, _ := db.Model(cfg.Database.Prefix+"monitor_alert_rule").Where("rule_id", id).One()
			if record != nil {
				info = record.Map()
			}
		}
	}
	data := monitorTemplateOptions()
	data["info"] = info
	data["title"] = "告警规则"
	RenderAdminTpl(r, "admin/monitor/rule_info.html", data)
}

// RuleSave 保存规则
func (c *MonitorController) RuleSave(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "monitor_alert_rule"
	id := r.Get("rule_id").Int()
	detectMode := r.Get("rule_detect_mode").String()
	if r.Get("rule_source").String() != "analytics" {
		// 指标规则始终按阈值判定，隐藏字段里的 zscore 默认值不应污染规则数据。
		detectMode = "threshold"
	}
	data := g.Map{
		"rule_name":         r.Get("rule_name").String(),
		"rule_status":       r.Get("rule_status").Int(),
		"rule_source":       r.Get("rule_source").String(),
		"rule_metric":       r.Get("rule_metric").String(),
		"rule_agg":          r.Get("rule_agg").String(),
		"rule_window_min":   r.Get("rule_window_min").Int(),
		"rule_op":           r.Get("rule_op").String(),
		"rule_threshold":    r.Get("rule_threshold").String(),
		"rule_for_min":      r.Get("rule_for_min").Int(),
		"rule_severity":     r.Get("rule_severity").Int(),
		"rule_silence_min":  r.Get("rule_silence_min").Int(),
		"rule_recover_min":  r.Get("rule_recover_min").Int(),
		"rule_channels":     r.Get("rule_channels").String(),
		"rule_detect_mode":  detectMode,
		"rule_detect_param": r.Get("rule_detect_param").String(),
		"rule_time":         time.Now().Unix(),
	}
	var err2 error
	if id > 0 {
		_, err2 = db.Model(tableName).Where("rule_id", id).Data(data).Update()
	} else {
		data["rule_time_add"] = time.Now().Unix()
		_, err2 = db.Model(tableName).Data(data).Insert()
	}
	if err2 != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err2.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// RuleDel 删除规则及其活跃事件
func (c *MonitorController) RuleDel(r *ghttp.Request) {
	id := r.Get("id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	db.Model(cfg.Database.Prefix+"monitor_alert_event").Where("rule_id", id).Where("event_end_ts", 0).Delete()
	_, err = db.Model(cfg.Database.Prefix+"monitor_alert_rule").Where("rule_id", id).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// RuleField 切换规则状态
func (c *MonitorController) RuleField(r *ghttp.Request) {
	id := r.Get("id").Int()
	status := r.Get("status").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"monitor_alert_rule").Where("rule_id", id).
		Data(g.Map{"rule_status": status, "rule_time": time.Now().Unix()}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// Event 告警记录列表
func (c *MonitorController) Event(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := 30
	status := r.Get("status").String()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	list := []interface{}{}
	total := 0
	firing := 0
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "monitor_alert_event"
		model := db.Model(tableName)
		if status != "" {
			model = model.Where("event_status", status)
		}
		total, _ = model.Count()
		firing, _ = db.Model(tableName).Where("event_status", 1).Count()
		records, _ := model.OrderDesc("event_id").Limit(limit).Offset((page - 1) * limit).All()
		for _, v := range records {
			list = append(list, v.Map())
		}
	}
	RenderAdminTpl(r, "admin/monitor/event.html", g.Map{
		"list": list, "total": total, "page": page, "limit": limit,
		"status": status, "firing": firing, "param": r.GetMap(), "title": "告警记录",
	})
}

// EventAck 确认告警
func (c *MonitorController) EventAck(r *ghttp.Request) {
	id := r.Get("id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"monitor_alert_event").
		Where("event_id", id).Where("event_status", 1).
		Data(g.Map{"event_status": 3}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已确认"})
}

// Access 异常访问列表（按 IP 聚合）
func (c *MonitorController) Access(r *ghttp.Request) {
	hours := r.Get("hours").Int()
	if hours < 1 {
		hours = 24
	}
	if hours > 168 {
		hours = 168
	}
	level := -1
	if rawLevel := strings.TrimSpace(r.Get("level").String()); rawLevel != "" {
		level, _ = strconv.Atoi(rawLevel)
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := 30
	from := time.Now().Unix() - int64(hours)*3600

	cfg := config.GetInstance()
	db, err := service.GetDB()
	list := []interface{}{}
	total := 0
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "monitor_abnormal_access"
		model := db.Model(tableName).WhereGTE("stat_min", from)
		if level >= 0 && level <= 2 {
			model = model.Where("access_level", level)
		}
		// 按 IP 聚合
		rows, _ := model.Fields("access_ip, SUM(hit_cnt) hit_cnt, SUM(err4_cnt) err4_cnt, SUM(err5_cnt) err5_cnt, SUM(scan_cnt) scan_cnt, MAX(risk_score) risk_score, MAX(access_level) access_level, MAX(updated_at) updated_at, MAX(last_path) last_path").
			Group("access_ip").OrderDesc("risk_score").Limit(limit).Offset((page - 1) * limit).All()
		banned := ipBanList()
		for _, v := range rows {
			ip := v["access_ip"].String()
			item := v.Map()
			isBanned := 0
			if banned[ip] {
				isBanned = 1
			}
			item["is_banned"] = isBanned
			list = append(list, item)
		}
		countSQL := "SELECT COUNT(DISTINCT access_ip) FROM `" + tableName + "` WHERE stat_min>=?"
		args := []interface{}{from}
		if level >= 0 && level <= 2 {
			countSQL += " AND access_level=?"
			args = append(args, level)
		}
		if count, cerr := db.GetValue(gctx.New(), countSQL, args...); cerr == nil {
			total = count.Int()
		}
	}
	RenderAdminTpl(r, "admin/monitor/access.html", g.Map{
		"list": list, "total": total, "page": page, "limit": limit,
		"hours": hours, "level": level, "banned_count": len(ipBanList()),
		"track_enabled": gconv.String(monitorConfigMap()["access_track_enabled"]),
		"param":         r.GetMap(), "title": "异常访问",
	})
}

const ipBanFile = "runtime/ip_ban.json"

func ipBanList() map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(ipBanFile)
	if err == nil {
		var arr []string
		if json.Unmarshal(b, &arr) == nil {
			for _, ip := range arr {
				out[ip] = true
			}
		}
	}
	return out
}

func ipBanSave(m map[string]bool) error {
	arr := []string{}
	for ip := range m {
		arr = append(arr, ip)
	}
	sort.Strings(arr)
	os.MkdirAll(filepath.Dir(ipBanFile), 0755)
	b, _ := json.MarshalIndent(arr, "", "  ")
	return os.WriteFile(ipBanFile, b, 0644)
}

// AccessBan 封禁 IP
func (c *MonitorController) AccessBan(r *ghttp.Request) {
	ip := strings.TrimSpace(r.Get("ip").String())
	if ip == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "IP 不能为空"})
		return
	}
	m := ipBanList()
	m[ip] = true
	if err := ipBanSave(m); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已封禁 " + ip})
}

// AccessUnban 解封 IP
func (c *MonitorController) AccessUnban(r *ghttp.Request) {
	ip := strings.TrimSpace(r.Get("ip").String())
	m := ipBanList()
	delete(m, ip)
	ipBanSave(m)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已解封 " + ip})
}
