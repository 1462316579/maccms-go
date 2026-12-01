package controller

import (
	"net/url"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type CashController struct{}

func NewCashController() *CashController {
	return &CashController{}
}

func (c *CashController) Index(r *ghttp.Request) {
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
		tableName := cfg.Database.Prefix + "cash"
		model := db.Model(tableName)

		if status != "" {
			model = model.Where("cash_status", status)
		}
		if uid != "" {
			model = model.Where("user_id", uid)
		}
		if wd != "" {
			model = model.WhereLike("cash_bank_no", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("cash_id").Limit(limit).Offset(offset).All()

		userTable := cfg.Database.Prefix + "user"
		for _, record := range records {
			item := g.Map{
				"cash_id":         record["cash_id"].String(),
				"cash_points":     record["cash_points"].String(),
				"cash_money":      record["cash_money"].String(),
				"cash_bank_name":  record["cash_bank_name"].String(),
				"cash_bank_no":    record["cash_bank_no"].String(),
				"cash_payee_name": record["cash_payee_name"].String(),
				"cash_remarks":    record["cash_remarks"].String(),
				"cash_time":       record["cash_time"].String(),
				"cash_time_audit": record["cash_time_audit"].String(),
				"cash_status":     record["cash_status"].String(),
				"user_id":         record["user_id"].String(),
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
	curURL := config.GetInstance().GetAdminPath() + "/cash/index?" + params.Encode()

	RenderAdminTpl(r, "admin/cash/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *CashController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "cash"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("cash_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("cash_id", ids).Delete()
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

// Audit 审核通过：cash_status=1，扣减用户冻结积分，写积分日志
func (c *CashController) Audit(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cashTable := cfg.Database.Prefix + "cash"
	userTable := cfg.Database.Prefix + "user"
	plogTable := cfg.Database.Prefix + "plog"

	records, _ := db.Model(cashTable).WhereIn("cash_id", ids).All()
	now := time.Now().Unix()
	for _, v := range records {
		uid := v["user_id"].Int()
		points := v["cash_points"].Int()
		_, err = db.Model(cashTable).WhereIn("cash_id", ids).Data(g.Map{
			"cash_status":     1,
			"cash_time_audit": now,
		}).Update()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "审核失败: " + err.Error()})
			return
		}
		if uid > 0 {
			db.Model(userTable).Where("user_id", uid).Decrement("user_points_froze", points)
			db.Model(plogTable).Data(g.Map{
				"user_id":     uid,
				"plog_type":   9,
				"plog_points": points,
				"plog_time":   now,
			}).Insert()
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "审核成功"})
}
