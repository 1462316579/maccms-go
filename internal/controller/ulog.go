package controller

import (
	"net/url"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type UlogController struct{}

func NewUlogController() *UlogController {
	return &UlogController{}
}

func (c *UlogController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	mid := r.Get("mid").String()
	typ := r.Get("type").String()
	uid := r.Get("uid").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "ulog"
		model := db.Model(tableName)

		if mid != "" {
			model = model.Where("ulog_mid", mid)
		}
		if typ != "" {
			model = model.Where("ulog_type", typ)
		}
		if uid != "" {
			model = model.Where("user_id", uid)
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("ulog_id").Limit(limit).Offset(offset).All()

		userTable := cfg.Database.Prefix + "user"
		for _, record := range records {
			item := g.Map{
				"ulog_id":     record["ulog_id"].String(),
				"ulog_mid":    record["ulog_mid"].String(),
				"ulog_type":   record["ulog_type"].String(),
				"ulog_points": record["ulog_points"].String(),
				"ulog_rid":    record["ulog_rid"].String(),
				"ulog_sid":    record["ulog_sid"].String(),
				"ulog_nid":    record["ulog_nid"].String(),
				"ulog_time":   record["ulog_time"].String(),
				"user_id":     record["user_id"].String(),
			}
			uidVal := record["user_id"].Int()
			if uidVal > 0 {
				user, _ := db.Model(userTable).Where("user_id", uidVal).One()
				if user != nil {
					item["user_name"] = user["user_name"].String()
				}
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	if mid != "" {
		params.Set("mid", mid)
	}
	if typ != "" {
		params.Set("type", typ)
	}
	if uid != "" {
		params.Set("uid", uid)
	}
	curURL := config.GetInstance().GetAdminPath() + "/ulog/index?" + params.Encode()

	RenderAdminTpl(r, "admin/ulog/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *UlogController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "ulog"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("ulog_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("ulog_id", ids).Delete()
	} else {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}
