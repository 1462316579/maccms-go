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

type CouponController struct{}

func NewCouponController() *CouponController {
	return &CouponController{}
}

// parseTimeInput 将 datetime-local 字符串转为时间戳，空返回 0
func parseTimeInput(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func (c *CouponController) Index(r *ghttp.Request) {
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
	scene := r.Get("scene").String()
	typ := r.Get("type").String()
	validity := r.Get("validity").String()
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "coupon"
		model := db.Model(tableName)

		if status != "" {
			model = model.Where("coupon_status", status)
		}
		if scene != "" {
			model = model.Where("coupon_scene", scene)
		}
		if typ != "" {
			model = model.Where("coupon_type", typ)
		}
		if validity == "active" {
			model = model.Where("coupon_status", 1).
				Where("coupon_end_time = 0 or coupon_end_time > ?", time.Now().Unix())
		} else if validity == "expired" {
			model = model.WhereGT("coupon_end_time", 0).
				WhereLTE("coupon_end_time", time.Now().Unix())
		}
		if wd != "" {
			model = model.WhereLike("coupon_name", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("coupon_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			endTime := record["coupon_end_time"].Int64()
			endStr := ""
			if endTime > 0 {
				endStr = time.Unix(endTime, 0).Format("2006-01-02 15:04")
			}
			list = append(list, g.Map{
				"coupon_id":       record["coupon_id"].String(),
				"coupon_name":     record["coupon_name"].String(),
				"coupon_type":     record["coupon_type"].String(),
				"coupon_value":    record["coupon_value"].String(),
				"coupon_scene":    record["coupon_scene"].String(),
				"coupon_total":    record["coupon_total"].String(),
				"coupon_received": record["coupon_received"].String(),
				"coupon_used":     record["coupon_used"].String(),
				"coupon_end_time": endStr,
				"coupon_status":   record["coupon_status"].String(),
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	for k, v := range map[string]string{
		"status": status, "scene": scene, "type": typ, "validity": validity, "wd": wd,
	} {
		if v != "" {
			params.Set(k, v)
		}
	}
	curURL := config.GetInstance().GetAdminPath() + "/coupon/index?" + params.Encode()

	RenderAdminTpl(r, "admin/coupon/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
		"param":   r.GetMap(),
	})
}

func (c *CouponController) Info(r *ghttp.Request) {
	id := r.Get("coupon_id").Int()
	info := g.Map{}

	if r.Method == "POST" {
		c.save(r)
		return
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"coupon").Where("coupon_id", id).One()
			if record != nil {
				groups := []string{}
				if gs := record["coupon_target_groups"].String(); gs != "" {
					groups = strings.Split(gs, ",")
				}
				longs := []string{}
				if ls := record["coupon_target_longs"].String(); ls != "" {
					longs = strings.Split(ls, ",")
				}
				startT := record["coupon_start_time"].Int64()
				endT := record["coupon_end_time"].Int64()
				startStr, endStr := "", ""
				if startT > 0 {
					startStr = time.Unix(startT, 0).Format("2006-01-02T15:04")
				}
				if endT > 0 {
					endStr = time.Unix(endT, 0).Format("2006-01-02T15:04")
				}
				info = g.Map{
					"coupon_id":               record["coupon_id"].String(),
					"coupon_name":             record["coupon_name"].String(),
					"coupon_type":             record["coupon_type"].String(),
					"coupon_value":            record["coupon_value"].String(),
					"coupon_min_price":        record["coupon_min_price"].String(),
					"coupon_scene":            record["coupon_scene"].String(),
					"coupon_total":            record["coupon_total"].String(),
					"coupon_status":           record["coupon_status"].String(),
					"coupon_target_groups":    groups,
					"coupon_target_longs":     longs,
					"coupon_start_time_input": startStr,
					"coupon_end_time_input":   endStr,
				}
			}
		}
	} else {
		info = g.Map{"coupon_status": "1", "coupon_type": "amount", "coupon_scene": "all", "coupon_per_user": "1"}
	}

	groupList := []interface{}{}
	if db, err := service.GetDB(); err == nil && db != nil {
		cfg := config.GetInstance()
		records, _ := db.Model(cfg.Database.Prefix + "group").OrderAsc("group_id").All()
		for _, v := range records {
			groupList = append(groupList, g.Map{
				"group_id":   v["group_id"].String(),
				"group_name": v["group_name"].String(),
			})
		}
	}

	RenderAdminTpl(r, "admin/coupon/info.html", g.Map{
		"info":       info,
		"group_list": groupList,
	})
}

func (c *CouponController) save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "coupon"

	id := r.Get("coupon_id").Int()
	data := g.Map{
		"coupon_name":          strings.TrimSpace(r.Get("coupon_name").String()),
		"coupon_type":          r.Get("coupon_type").String(),
		"coupon_value":         r.Get("coupon_value").String(),
		"coupon_min_price":     r.Get("coupon_min_price").String(),
		"coupon_scene":         r.Get("coupon_scene").String(),
		"coupon_total":         r.Get("coupon_total").Int(),
		"coupon_per_user":      1,
		"coupon_target_groups": strings.Join(r.Get("coupon_target_groups").Strings(), ","),
		"coupon_target_longs":  strings.Join(r.Get("coupon_target_longs").Strings(), ","),
		"coupon_start_time":    parseTimeInput(r.Get("coupon_start_time_input").String()),
		"coupon_end_time":      parseTimeInput(r.Get("coupon_end_time_input").String()),
		"coupon_status":        r.Get("coupon_status").Int(),
	}
	if data["coupon_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "名称不能为空"})
		return
	}

	var err2 error
	if id > 0 {
		_, err2 = db.Model(tableName).Where("coupon_id", id).Data(data).Update()
	} else {
		_, err2 = db.Model(tableName).Data(data).Insert()
	}
	if err2 != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err2.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功", "url": config.GetInstance().GetAdminPath() + "/coupon/index"})
}

func (c *CouponController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "coupon"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("coupon_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("coupon_id", ids).Delete()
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

// Field 切换启用状态
func (c *CouponController) Field(r *ghttp.Request) {
	id := r.Get("id").Int()
	val := r.Get("val").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"coupon").Where("coupon_id", id).Data(g.Map{"coupon_status": val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}
