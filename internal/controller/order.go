package controller

import (
	"net/url"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type OrderController struct{}

func NewOrderController() *OrderController {
	return &OrderController{}
}

func (c *OrderController) Index(r *ghttp.Request) {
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

	status := r.Get("status").String()
	uid := r.Get("uid").String()
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "order"
		model := db.Model(tableName)

		if status != "" {
			model = model.Where("order_status", status)
		}
		if uid != "" {
			model = model.Where("user_id", uid)
		}
		if wd != "" {
			model = model.WhereLike("order_code", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("order_id").Limit(limit).Offset(offset).All()

		userTable := cfg.Database.Prefix + "user"
		for _, record := range records {
			item := g.Map{
				"order_id":       record["order_id"].String(),
				"order_code":     record["order_code"].String(),
				"order_price":    record["order_price"].String(),
				"order_status":   record["order_status"].String(),
				"order_time":     record["order_time"].String(),
				"order_pay_type": record["order_pay_type"].String(),
				"order_pay_time": record["order_pay_time"].String(),
				"user_id":        record["user_id"].String(),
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
	if status != "" {
		params.Set("status", status)
	}
	if uid != "" {
		params.Set("uid", uid)
	}
	if wd != "" {
		params.Set("wd", wd)
	}
	curURL := config.GetInstance().GetAdminPath() + "/order/index?" + params.Encode()

	RenderAdminTpl(r, "admin/order/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *OrderController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "order"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("order_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("order_id", ids).Delete()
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
