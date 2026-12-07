package controller

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

func (c *ApiController) ApiTopicGetList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeId := r.Get("type").Int()
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)
	total := 0
	pagecount := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "topic"

			model := db.Model(tableName)
			if typeId > 0 {
				model = model.Where("type_id", typeId)
			}
			if wd != "" {
				model = model.WhereLike("topic_name", "%"+wd+"%")
			}

			count, _ := model.Count()
			total = count
			if limit > 0 {
				pagecount = (total + limit - 1) / limit
			}

			offset := (page - 1) * limit
			records, err := model.OrderDesc("topic_time").Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"topic_id":      record["topic_id"],
						"topic_name":    record["topic_name"],
						"topic_en":      record["topic_en"],
						"topic_pic":     record["topic_pic"],
						"topic_remarks": record["topic_remarks"],
						"topic_time":    utils.FormatTime(record["topic_time"].Int64()),
						"type_id":       record["type_id"],
						"topic_hits":    record["topic_hits"],
						"topic_score":   record["topic_score"],
					})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      page,
		"pagecount": pagecount,
		"limit":     limit,
		"total":     total,
		"list":      list,
	})
}

func (c *ApiController) ApiTopicGetDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		id = r.GetRouter("id").Int()
	}

	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	var data g.Map
	found := false

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "topic"

			record, err := db.Model(tableName).Where("topic_id", id).One()
			if err == nil && record != nil && len(record) > 0 {
				data = g.Map{}
				for k, v := range record {
					data[k] = v.Val()
				}
				data["topic_time"] = utils.FormatTime(record["topic_time"].Int64())
				found = true
			}
		}
	}

	if !found {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

func (c *ApiController) ApiTopicGetRecommend(r *ghttp.Request) {
	limit := 10

	list := make([]g.Map, 0)
	total := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "topic"

			model := db.Model(tableName).Where("topic_level > 0")

			count, _ := model.Count()
			total = count

			records, err := model.Order("topic_level desc, topic_time desc").Limit(limit).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"topic_id":      record["topic_id"],
						"topic_name":    record["topic_name"],
						"topic_en":      record["topic_en"],
						"topic_pic":     record["topic_pic"],
						"topic_remarks": record["topic_remarks"],
						"topic_time":    utils.FormatTime(record["topic_time"].Int64()),
						"type_id":       record["type_id"],
						"topic_hits":    record["topic_hits"],
						"topic_score":   record["topic_score"],
					})
				}
			}
		}
	}

	pagecount := 0
	if limit > 0 {
		pagecount = (total + limit - 1) / limit
	}

	r.Response.WriteJson(g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      1,
		"pagecount": pagecount,
		"limit":     limit,
		"total":     total,
		"list":      list,
	})
}

func (c *ApiController) ApiTopicSuggest(r *ghttp.Request) {
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "topic"

			records, err := db.Model(tableName).
				WhereLike("topic_name", "%"+wd+"%").
				OrderDesc("topic_time").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"topic_id":      record["topic_id"],
						"topic_name":    record["topic_name"],
						"topic_en":      record["topic_en"],
						"topic_pic":     record["topic_pic"],
						"topic_remarks": record["topic_remarks"],
						"topic_time":    utils.FormatTime(record["topic_time"].Int64()),
						"type_id":       record["type_id"],
						"topic_hits":    record["topic_hits"],
						"topic_score":   record["topic_score"],
					})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"list": list,
	})
}
