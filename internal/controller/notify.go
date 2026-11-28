package controller

import (
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type NotifyController struct{}

func NewNotifyController() *NotifyController {
	return &NotifyController{}
}

func (c *NotifyController) Index(r *ghttp.Request) {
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

	typ := r.Get("type").String()
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "notify"
		model := db.Model(tableName).Where("user_id", 0)

		switch typ {
		case "system", "order", "vip", "activity", "reply", "announce":
			model = model.Where("notify_type", typ)
		}
		if wd != "" {
			model = model.WhereLike("notify_title", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("notify_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			list = append(list, g.Map{
				"notify_id":      record["notify_id"].String(),
				"notify_type":    record["notify_type"].String(),
				"notify_title":   record["notify_title"].String(),
				"notify_content": record["notify_content"].String(),
				"notify_link":    record["notify_link"].String(),
				"notify_time":    record["notify_time"].String(),
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	if typ != "" {
		params.Set("type", typ)
	}
	if wd != "" {
		params.Set("wd", wd)
	}
	curURL := "/admin/notify/index?" + params.Encode()

	RenderAdminTpl(r, "admin/notify/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *NotifyController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}
	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"notify").Where("notify_id", id).One()
			if record != nil {
				for k, v := range record {
					info[k] = v.String()
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/notify/info.html", g.Map{
		"info":         info,
		"push_enabled": 0,
	})
}

// Broadcast 运营广播：仅允许 announce / activity
func (c *NotifyController) Broadcast(r *ghttp.Request) {
	typ := strings.TrimSpace(r.Get("notify_type").String())
	title := strings.TrimSpace(r.Get("notify_title").String())
	content := strings.TrimSpace(r.Get("notify_content").String())
	link := strings.TrimSpace(r.Get("notify_link").String())

	if typ != "announce" && typ != "activity" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	if title == "" || content == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"notify").Data(g.Map{
		"user_id":      0,
		"notify_type":  typ,
		"notify_title": title,
		"notify_content": content,
		"notify_link":  link,
		"notify_time":  time.Now().Unix(),
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "广播成功"})
}

func (c *NotifyController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "notify"

	if all == 1 {
		_, err = db.Model(tableName).Where("user_id", 0).WhereGT("notify_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("notify_id", ids).Delete()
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