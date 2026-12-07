package controller

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// AppPlayFailReport records playback failures reported by frontend app.
// POST /v1/play/report_fail
func (c *AppApiController) AppPlayFailReport(r *ghttp.Request) {
	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未安装"})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "vod_play_fail"

	vodID := gconv.Int(r.Get("vod_id").String())
	if vodID <= 0 {
		vodID = gconv.Int(r.Get("drama_id").String())
	}
	if vodID <= 0 {
		vodID = gconv.Int(r.Get("id").String())
	}
	if vodID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	vodSid := gconv.Int(r.Get("vod_sid").String())
	if vodSid < 0 {
		vodSid = 0
	}
	vodNid := gconv.Int(r.Get("vod_nid").String())
	if vodNid < 0 {
		vodNid = 0
	}
	playFrom := strings.TrimSpace(r.Get("play_from").String())
	if len(playFrom) > 30 {
		playFrom = playFrom[:30]
	}
	vodName := strings.TrimSpace(r.Get("vod_name").String())
	if vodName == "" {
		vodName = strings.TrimSpace(r.Get("name").String())
	}
	if len([]rune(vodName)) > 255 {
		vodName = string([]rune(vodName)[:255])
	}
	now := time.Now().Unix()
	ip := r.GetClientIp()
	if len(ip) > 45 {
		ip = ip[:45]
	}

	// Upsert by unique key (vod_id, vod_sid, vod_nid)
	rec, _ := db.Model(table).Where("vod_id", vodID).Where("vod_sid", vodSid).Where("vod_nid", vodNid).One()
	if rec != nil && !rec.IsEmpty() {
		data := g.Map{
			"fail_count":     rec["fail_count"].Int() + 1,
			"last_fail_time": now,
			"last_fail_ip":   ip,
		}
		if playFrom != "" {
			data["play_from"] = playFrom
		}
		if vodName != "" {
			data["vod_name"] = vodName
		}
		_, _ = db.Model(table).Where("fail_id", rec["fail_id"].Int()).Data(data).Update()
	} else {
		_, _ = db.Model(table).Data(g.Map{
			"vod_id":          vodID,
			"vod_sid":         vodSid,
			"vod_nid":         vodNid,
			"play_from":       playFrom,
			"vod_name":        vodName,
			"fail_count":      1,
			"switch_count":    0,
			"first_fail_time": now,
			"last_fail_time":  now,
			"last_fail_ip":    ip,
		}).Insert()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok"})
}
