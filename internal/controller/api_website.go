package controller

import (
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// websiteListFields defines the fields returned by website list APIs.
const websiteListFields = "website_id,website_name,website_en,website_pic,website_url,website_remarks,website_time"

// buildWebsiteListItem builds a website map from a database record for list responses.
func buildWebsiteListItem(record gdb.Record) g.Map {
	return g.Map{
		"website_id":      record["website_id"],
		"website_name":    record["website_name"],
		"website_en":      record["website_en"],
		"website_pic":     record["website_pic"],
		"website_url":     record["website_url"],
		"website_remarks": record["website_remarks"],
		"website_time":    utils.FormatTime(record["website_time"].Int64()),
	}
}

// ApiWebsiteGetList returns a paginated list of websites with filtering.
func (c *ApiController) ApiWebsiteGetList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeID := r.Get("type").Int()
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)
	total := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "website"

			model := db.Model(tableName).Fields(websiteListFields)

			if typeID > 0 {
				model = model.Where("type_id", typeID)
			}
			if wd != "" {
				model = model.WhereLike("website_name", "%"+wd+"%")
			}

			total, _ = model.Count()

			offset := (page - 1) * limit
			records, err := model.OrderDesc("website_time").Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildWebsiteListItem(record))
				}
			}
		}
	}

	pageCount := 0
	if total > 0 && limit > 0 {
		pageCount = (total + limit - 1) / limit
	}

	r.Response.WriteJson(g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      page,
		"pagecount": pageCount,
		"limit":     limit,
		"total":     total,
		"list":      list,
	})
}

// ApiWebsiteGetDetail returns full detail of a single website.
func (c *ApiController) ApiWebsiteGetDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "website"

	record, err := db.Model(tableName).Where("website_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	data := g.Map{}
	for k, v := range record {
		data[k] = v
	}
	data["website_time"] = utils.FormatTime(record["website_time"].Int64())

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

// ApiWebsiteSuggest returns search suggestions for websites by name.
func (c *ApiController) ApiWebsiteSuggest(r *ghttp.Request) {
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "website"

			records, err := db.Model(tableName).
				Fields(websiteListFields).
				WhereLike("website_name", "%"+wd+"%").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildWebsiteListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}
