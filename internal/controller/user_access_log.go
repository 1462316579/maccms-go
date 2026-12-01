package controller

import (
	"net/url"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type UserAccessLogController struct{}

func NewUserAccessLogController() *UserAccessLogController {
	return &UserAccessLogController{}
}

func (c *UserAccessLogController) Index(r *ghttp.Request) {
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

	uid := r.Get("uid").String()
	action := r.Get("action").String()
	ip := r.Get("ip").String()
	wd := r.Get("wd").String()
	anonymized := r.Get("anonymized").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "user_access_log"
		model := db.Model(tableName)

		if uid != "" {
			model = model.Where("user_id", uid)
		}
		if action != "" {
			model = model.Where("log_action", action)
		}
		if ip != "" {
			model = model.WhereLike("log_ip", "%"+ip+"%")
		}
		if anonymized != "" {
			model = model.Where("log_anonymized", anonymized)
		}
		if wd != "" {
			model = model.WhereLike("user_name", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("log_id").Limit(limit).Offset(offset).All()

		for _, v := range records {
			t := v["log_time"].Int64()
			timeStr := ""
			if t > 0 {
				timeStr = time.Unix(t, 0).Format("2006-01-02 15:04")
			}
			list = append(list, g.Map{
				"log_id":         v["log_id"].String(),
				"user_id":        v["user_id"].String(),
				"user_name":      v["user_name"].String(),
				"log_action":     v["log_action"].String(),
				"log_mid":        v["log_mid"].String(),
				"log_rid":        v["log_rid"].String(),
				"log_ip":         v["log_ip"].String(),
				"log_device":     v["log_device"].String(),
				"log_os":         v["log_os"].String(),
				"log_browser":    v["log_browser"].String(),
				"log_path":       v["log_path"].String(),
				"log_anonymized": v["log_anonymized"].String(),
				"log_time":       timeStr,
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	for k, v := range map[string]string{"uid": uid, "action": action, "ip": ip, "wd": wd, "anonymized": anonymized} {
		if v != "" {
			params.Set(k, v)
		}
	}
	curURL := config.GetInstance().GetAdminPath() + "/user_access_log/index?" + params.Encode()

	RenderAdminTpl(r, "admin/user_access_log/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
		"param":   r.GetMap(),
	})
}

func (c *UserAccessLogController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "user_access_log"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("log_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("log_id", ids).Delete()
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
