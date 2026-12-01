package controller

import (
	"net/url"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type ContentQualityController struct{}

func NewContentQualityController() *ContentQualityController {
	return &ContentQualityController{}
}

const sideListLimit = 10

func (c *ContentQualityController) Index(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	if mid != 1 && mid != 2 {
		mid = 0
	}
	order := r.Get("order").String()
	if order != "asc" {
		order = "desc"
	}
	minScore := r.Get("min_score").String()
	maxScore := r.Get("max_score").String()
	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := 20

	var list, cleanList, recommendList []interface{}
	nameMap := g.Map{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "content_quality"

		model := db.Model(tableName)
		if mid > 0 {
			model = model.Where("mid", mid)
		}
		if minScore != "" || maxScore != "" {
			if minScore != "" && maxScore != "" {
				model = model.WhereGTE("score_total", parseFloat(minScore)).WhereLTE("score_total", parseFloat(maxScore))
			} else if minScore != "" {
				model = model.WhereGTE("score_total", parseFloat(minScore))
			} else {
				model = model.WhereLTE("score_total", parseFloat(maxScore))
			}
		}
		total, _ = model.Count()
		offset := (page - 1) * limit
		var records gdb.Result
		if order == "asc" {
			records, _ = model.OrderAsc("score_total").Limit(limit).Offset(offset).All()
		} else {
			records, _ = model.OrderDesc("score_total").Limit(limit).Offset(offset).All()
		}
		list = buildQualityList(records, nameMap, db, cfg)

		sideModel := db.Model(tableName)
		if mid > 0 {
			sideModel = sideModel.Where("mid", mid)
		}
		sideModel = sideModel.Where("is_cold_start", 0)
		cleanRecs, _ := sideModel.Clone().OrderAsc("score_total").Limit(sideListLimit).All()
		recoRecs, _ := sideModel.Clone().OrderDesc("score_total").Limit(sideListLimit).All()
		cleanList = buildQualityList(cleanRecs, nameMap, db, cfg)
		recommendList = buildQualityList(recoRecs, nameMap, db, cfg)
	}

	if list == nil {
		list = []interface{}{}
	}
	if cleanList == nil {
		cleanList = []interface{}{}
	}
	if recommendList == nil {
		recommendList = []interface{}{}
	}

	params := url.Values{}
	params.Set("mid", toStr(mid))
	params.Set("order", order)
	if minScore != "" {
		params.Set("min_score", minScore)
	}
	if maxScore != "" {
		params.Set("max_score", maxScore)
	}
	curURL := config.GetInstance().GetAdminPath() + "/content_quality/index?" + params.Encode()

	RenderAdminTpl(r, "admin/content_quality/index.html", g.Map{
		"list":           list,
		"clean_list":     cleanList,
		"recommend_list": recommendList,
		"name_map":       nameMap,
		"mid":            mid,
		"order":          order,
		"min_score":      minScore,
		"max_score":      maxScore,
		"total":          total,
		"page":           page,
		"limit":          limit,
		"cur_url":        curURL,
	})
}

// MarkRecommend 标记为推荐
func (c *ContentQualityController) MarkRecommend(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	contentID := r.Get("content_id").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"content_quality").
		Where("mid", mid).Where("content_id", contentID).
		Data(g.Map{"is_recommend": 1, "calc_date": time.Now().Format("2006-01-02")}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已标记推荐"})
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func buildQualityList(records gdb.Result, nameMap g.Map, db gdb.DB, cfg *config.Config) []interface{} {
	out := []interface{}{}
	vodTable := cfg.Database.Prefix + "vod"
	artTable := cfg.Database.Prefix + "art"
	for _, v := range records {
		mid := v["mid"].Int()
		cid := v["content_id"].String()
		key := toStr(mid) + "_" + cid
		if _, ok := nameMap[key]; !ok {
			if mid == 1 {
				row, _ := db.Model(vodTable).Where("vod_id", v["content_id"].Int()).One()
				if row != nil {
					nameMap[key] = row["vod_name"].String()
				}
			} else if mid == 2 {
				row, _ := db.Model(artTable).Where("art_id", v["content_id"].Int()).One()
				if row != nil {
					nameMap[key] = row["art_name"].String()
				}
			}
		}
		out = append(out, g.Map{
			"mid":            v["mid"].String(),
			"content_id":     v["content_id"].String(),
			"type_id":        v["type_id"].String(),
			"score_total":    v["score_total"].String(),
			"score_behavior": v["score_behavior"].String(),
			"score_interact": v["score_interact"].String(),
			"score_complete": v["score_complete"].String(),
			"score_fresh":    v["score_fresh"].String(),
			"is_cold_start":  v["is_cold_start"].String(),
			"calc_date":      v["calc_date"].String(),
		})
	}
	return out
}
