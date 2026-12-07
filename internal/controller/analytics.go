package controller

import (
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type AnalyticsController struct{}

func NewAnalyticsController() *AnalyticsController {
	return &AnalyticsController{}
}

func (c *AnalyticsController) Index(r *ghttp.Request) {
	startDate := r.Get("start_date").String()
	endDate := r.Get("end_date").String()
	dimType := r.Get("dim_type").String()
	if dimType == "" {
		dimType = "device"
	}
	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}

	report := c.buildReport(startDate, endDate, dimType)

	RenderAdminTpl(r, "admin/analytics/index.html", g.Map{
		"report": report,
		"param":  r.GetMap(),
	})
}

func (c *AnalyticsController) buildReport(startDate, endDate, dimType string) g.Map {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	overview := g.Map{
		"total_pv": 0, "total_uv": 0, "total_session_cnt": 0,
		"total_order_amount": 0, "avg_bounce_rate": 0, "avg_session_duration_sec": 0,
		"trend_days": []interface{}{}, "trend_pv": []interface{}{},
		"trend_uv": []interface{}{}, "trend_order_amount": []interface{}{},
	}
	dimension := []interface{}{}
	behavior := g.Map{"top_paths": []interface{}{}, "top_flows": []interface{}{}, "avg_stay_sec": 0, "bounce_rate": 0}
	content := g.Map{"hot": []interface{}{}, "cold": []interface{}{}}
	if err != nil || db == nil {
		return g.Map{"overview": overview, "dimension": dimension, "behavior": behavior, "content": content}
	}

	// 概览 + 趋势
	ovTable := cfg.Database.Prefix + "analytics_day_overview"
	ovRows, _ := db.Model(ovTable).
		Where("stat_date >= ? and stat_date <= ?", startDate, endDate).
		OrderAsc("stat_date").All()

	trendDays := []interface{}{}
	trendPv := []interface{}{}
	trendUv := []interface{}{}
	trendOrder := []interface{}{}
	totalPv, totalUv, totalOrder, totalSessions := 0, 0, 0.0, 0
	avgBounce := 0.0
	avgDuration := 0
	for _, row := range ovRows {
		trendDays = append(trendDays, row["stat_date"].String())
		pv := row["pv"].Int()
		uv := row["uv"].Int()
		trendPv = append(trendPv, pv)
		trendUv = append(trendUv, uv)
		oa := row["order_paid_amount"].Float64()
		trendOrder = append(trendOrder, oa)
		totalPv += pv
		totalUv += uv
		totalOrder += oa
		totalSessions += row["session_cnt"].Int()
		avgBounce += row["bounce_rate"].Float64()
		avgDuration += row["avg_session_duration_sec"].Int()
	}
	dayCount := len(ovRows)
	if dayCount > 0 {
		avgBounce = avgBounce / float64(dayCount)
		avgDuration = avgDuration / dayCount
	}
	overview = g.Map{
		"total_pv": totalPv, "total_uv": totalUv, "total_session_cnt": totalSessions,
		"total_order_amount": totalOrder, "avg_bounce_rate": avgBounce,
		"avg_session_duration_sec": avgDuration,
		"trend_days":               trendDays, "trend_pv": trendPv,
		"trend_uv": trendUv, "trend_order_amount": trendOrder,
	}

	// 维度
	dimTable := cfg.Database.Prefix + "analytics_day_dim"
	dimRows, _ := db.Model(dimTable).
		Fields("dim_key, sum(pv) as pv, sum(uv) as uv, sum(order_paid_amount) as order_paid_amount").
		Where("dim_type = ? and stat_date >= ? and stat_date <= ?", dimType, startDate, endDate).
		Group("dim_key").OrderDesc("pv").Limit(10).All()
	for _, row := range dimRows {
		dimension = append(dimension, g.Map{
			"name": row["dim_key"].String(), "pv": row["pv"].Int(),
			"uv": row["uv"].Int(), "order_paid_amount": row["order_paid_amount"].Float64(),
		})
	}

	// 行为（封顶最近 31 天）
	endTs := time.Now().Unix()
	startTs := time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local).Unix()
	if t, e := time.ParseInLocation("2006-01-02", endDate, time.Local); e == nil {
		endTs = t.Add(24*time.Hour - time.Second).Unix()
	}
	funnelStart := startTs
	if min := endTs - 31*86400; min > startTs {
		funnelStart = min
	}
	pvTable := cfg.Database.Prefix + "analytics_pageview"
	pathRows, _ := db.Model(pvTable).
		Fields("path, count(*) as pv, avg(stay_ms) as avg_stay_ms").
		Where("ts >= ? and ts <= ?", funnelStart, endTs).
		Group("path").OrderDesc("pv").Limit(15).All()
	flowRows, _ := db.Model(pvTable).
		Fields("prev_path, path, count(*) as flow_cnt").
		Where("ts >= ? and ts <= ? and prev_path <> ''", funnelStart, endTs).
		Group("prev_path, path").OrderDesc("flow_cnt").Limit(15).All()
	topPaths := []interface{}{}
	for _, row := range pathRows {
		topPaths = append(topPaths, g.Map{"path": row["path"].String(), "pv": row["pv"].Int(), "avg_stay_ms": row["avg_stay_ms"].Int()})
	}
	topFlows := []interface{}{}
	for _, row := range flowRows {
		topFlows = append(topFlows, g.Map{"from": row["prev_path"].String(), "to": row["path"].String(), "flow_cnt": row["flow_cnt"].Int()})
	}
	sessTable := cfg.Database.Prefix + "analytics_session"
	sess, _ := db.Model(sessTable).
		Fields("count(*) as session_cnt, sum(duration_sec) as duration_sum, sum(is_bounce) as bounce_cnt").
		Where("started_at >= ? and started_at <= ?", funnelStart, endTs).One()
	sessCnt := 0
	avgStay, bounceRate := 0.0, 0.0
	if sess != nil {
		sessCnt = sess["session_cnt"].Int()
		if sessCnt > 0 {
			avgStay = sess["duration_sum"].Float64() / float64(sessCnt)
			bounceRate = sess["bounce_cnt"].Float64() * 100 / float64(sessCnt)
		}
	}
	behavior = g.Map{"top_paths": topPaths, "top_flows": topFlows, "avg_stay_sec": avgStay, "bounce_rate": bounceRate}

	// 内容热度
	cTable := cfg.Database.Prefix + "analytics_content_day"
	contentRows, _ := db.Model(cTable).
		Fields("mid, content_id, sum(view_pv) as view_pv, sum(view_uv) as view_uv, sum(order_cnt) as order_cnt, sum(order_amount) as order_amount").
		Where("stat_date >= ? and stat_date <= ?", startDate, endDate).
		Group("mid, content_id").OrderDesc("view_pv").Limit(15).All()
	hot := []interface{}{}
	for _, row := range contentRows {
		hot = append(hot, buildContentItem(row, db, cfg))
	}
	content = g.Map{"hot": hot, "cold": []interface{}{}}

	return g.Map{"overview": overview, "dimension": dimension, "behavior": behavior, "content": content}
}

func buildContentItem(row gdb.Record, db gdb.DB, cfg *config.Config) g.Map {
	mid := row["mid"].Int()
	cid := row["content_id"].String()
	name := ""
	switch mid {
	case 1:
		r, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_id", row["content_id"].Int()).One()
		if r != nil {
			name = r["vod_name"].String()
		}
	case 2:
		r, _ := db.Model(cfg.Database.Prefix+"art").Where("art_id", row["content_id"].Int()).One()
		if r != nil {
			name = r["art_name"].String()
		}
	}
	viewPv := row["view_pv"].Int()
	orderCnt := row["order_cnt"].Int()
	convRate := 0.0
	if viewPv > 0 {
		convRate = float64(orderCnt) * 100 / float64(viewPv)
	}
	return g.Map{
		"mid": mid, "content_id": cid, "content_key": toStr(mid) + "_" + cid,
		"content_name": name, "view_pv": viewPv, "order_cnt": orderCnt,
		"conversion_rate": convRate,
	}
}
