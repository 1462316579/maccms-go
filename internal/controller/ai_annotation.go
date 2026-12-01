package controller

import (
	"fmt"
	"net/url"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type AiAnnotationController struct{}

func NewAiAnnotationController() *AiAnnotationController {
	return &AiAnnotationController{}
}

func (c *AiAnnotationController) Index(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	if mid != 1 && mid != 2 {
		mid = 1
	}
	status := r.Get("status").Int()
	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := 20

	var list []interface{}
	curMap := g.Map{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "content_ai_annotation"
		model := db.Model(tableName).Where("mid", mid).Where("status", status)
		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("time_update").Limit(limit).Offset(offset).All()

		vodTable := cfg.Database.Prefix + "vod"
		artTable := cfg.Database.Prefix + "art"
		for _, record := range records {
			cid := record["content_id"].String()
			list = append(list, g.Map{
				"id":            record["id"].String(),
				"content_id":    record["content_id"].String(),
				"status":        record["status"].String(),
				"ai_tags":       record["ai_tags"].String(),
				"ai_summary":    record["ai_summary"].String(),
				"ai_type_id":    record["ai_type_id"].String(),
				"ai_confidence": record["ai_confidence"].String(),
				"error_msg":     record["error_msg"].String(),
			})
			if _, ok := curMap[cid]; !ok {
				if mid == 1 {
					row, _ := db.Model(vodTable).Where("vod_id", record["content_id"].Int()).One()
					if row != nil {
						curMap[cid] = g.Map{"name": row["vod_name"].String(), "tag": row["vod_tag"].String(), "blurb": row["vod_blurb"].String(), "type_id": row["type_id"].String()}
					}
				} else {
					row, _ := db.Model(artTable).Where("art_id", record["content_id"].Int()).One()
					if row != nil {
						curMap[cid] = g.Map{"name": row["art_name"].String(), "tag": row["art_tag"].String(), "blurb": row["art_blurb"].String(), "type_id": row["type_id"].String()}
					}
				}
			}
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("mid", toStr(mid))
	params.Set("status", toStr(status))
	curURL := config.GetInstance().GetAdminPath() + "/ai_annotation/index?" + params.Encode()

	RenderAdminTpl(r, "admin/ai_annotation/index.html", g.Map{
		"list":    list,
		"cur_map": curMap,
		"mid":     mid,
		"status":  status,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

// Generate 批量生成标注（依赖 AI provider，未配置时提示未启用）
func (c *AiAnnotationController) Generate(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "AI 服务未启用"})
}

// Adopt 采纳：把 AI 建议写回内容表，并将标注状态置为已采纳
func (c *AiAnnotationController) Adopt(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	contentID := r.Get("content_id").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	annoTable := cfg.Database.Prefix + "content_ai_annotation"
	rec, _ := db.Model(annoTable).Where("mid", mid).Where("content_id", contentID).One()
	if rec == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "标注不存在"})
		return
	}

	var contentTable, pk, tagCol, blurbCol string
	if mid == 1 {
		contentTable, pk, tagCol, blurbCol = cfg.Database.Prefix+"vod", "vod_id", "vod_tag", "vod_blurb"
	} else {
		contentTable, pk, tagCol, blurbCol = cfg.Database.Prefix+"art", "art_id", "art_tag", "art_blurb"
	}
	update := g.Map{}
	if t := rec["ai_tags"].String(); t != "" {
		update[tagCol] = t
	}
	if s := rec["ai_summary"].String(); s != "" {
		update[blurbCol] = s
	}
	if tid := rec["ai_type_id"].Int(); tid > 0 {
		update["type_id"] = tid
	}
	if len(update) > 0 {
		db.Model(contentTable).Where(pk, contentID).Data(update).Update()
	}
	db.Model(annoTable).Where("id", rec["id"].Int()).Data(g.Map{"status": 1}).Update()

	r.Response.WriteJson(g.Map{"code": 1, "msg": "采纳成功"})
}

// Reject 拒绝
func (c *AiAnnotationController) Reject(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	contentID := r.Get("content_id").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"content_ai_annotation").
		Where("mid", mid).Where("content_id", contentID).
		Data(g.Map{"status": 2, "time_update": time.Now().Unix()}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok"})
}

func toStr(v interface{}) string {
	return fmt.Sprintf("%v", v)
}
