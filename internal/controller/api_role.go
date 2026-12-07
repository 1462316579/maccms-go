package controller

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

func (c *ApiController) ApiRoleGetList(r *ghttp.Request) {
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
			tableName := cfg.Database.Prefix + "role"

			model := db.Model(tableName)
			if typeId > 0 {
				model = model.Where("type_id", typeId)
			}
			if wd != "" {
				model = model.WhereLike("role_name", "%"+wd+"%")
			}

			count, _ := model.Count()
			total = count
			if limit > 0 {
				pagecount = (total + limit - 1) / limit
			}

			offset := (page - 1) * limit
			records, err := model.OrderDesc("role_time").Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"role_id":    record["role_id"],
						"role_name":  record["role_name"],
						"role_en":    record["role_en"],
						"role_rid":   record["role_rid"],
						"role_actor": record["role_actor"],
						"role_pic":   record["role_pic"],
						"role_time":  utils.FormatTime(record["role_time"].Int64()),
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

func (c *ApiController) ApiRoleGetDetail(r *ghttp.Request) {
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
			tableName := cfg.Database.Prefix + "role"

			record, err := db.Model(tableName).Where("role_id", id).One()
			if err == nil && record != nil && len(record) > 0 {
				data = g.Map{}
				for k, v := range record {
					data[k] = v.Val()
				}
				data["role_time"] = utils.FormatTime(record["role_time"].Int64())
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

func (c *ApiController) ApiRoleGetRecommend(r *ghttp.Request) {
	limit := 10

	list := make([]g.Map, 0)
	total := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "role"

			model := db.Model(tableName).Where("role_level > 0")

			count, _ := model.Count()
			total = count

			records, err := model.Order("role_level desc, role_time desc").Limit(limit).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"role_id":    record["role_id"],
						"role_name":  record["role_name"],
						"role_en":    record["role_en"],
						"role_rid":   record["role_rid"],
						"role_actor": record["role_actor"],
						"role_pic":   record["role_pic"],
						"role_time":  utils.FormatTime(record["role_time"].Int64()),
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

func (c *ApiController) ApiRoleSuggest(r *ghttp.Request) {
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "role"

			records, err := db.Model(tableName).
				WhereLike("role_name", "%"+wd+"%").
				OrderDesc("role_time").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"role_id":    record["role_id"],
						"role_name":  record["role_name"],
						"role_en":    record["role_en"],
						"role_rid":   record["role_rid"],
						"role_actor": record["role_actor"],
						"role_pic":   record["role_pic"],
						"role_time":  utils.FormatTime(record["role_time"].Int64()),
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
