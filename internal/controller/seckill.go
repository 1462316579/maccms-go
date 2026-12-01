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

type SeckillController struct{}

func NewSeckillController() *SeckillController {
	return &SeckillController{}
}

func (c *SeckillController) Index(r *ghttp.Request) {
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
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "seckill"
		model := db.Model(tableName)

		if status != "" {
			model = model.Where("seckill_status", status)
		}
		if wd != "" {
			model = model.WhereLike("seckill_name", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("seckill_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			endTime := record["seckill_end_time"].Int64()
			endStr := ""
			if endTime > 0 {
				endStr = time.Unix(endTime, 0).Format("2006-01-02 15:04")
			}
			list = append(list, g.Map{
				"seckill_id":            record["seckill_id"].String(),
				"seckill_name":          record["seckill_name"].String(),
				"seckill_target_type":   record["seckill_target_type"].String(),
				"seckill_origin_points": record["seckill_origin_points"].String(),
				"seckill_price_points":  record["seckill_price_points"].String(),
				"seckill_total":         record["seckill_total"].String(),
				"seckill_sold":          record["seckill_sold"].String(),
				"seckill_end_time":      endStr,
				"seckill_status":        record["seckill_status"].String(),
			})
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
	if wd != "" {
		params.Set("wd", wd)
	}
	curURL := config.GetInstance().GetAdminPath() + "/seckill/index?" + params.Encode()

	RenderAdminTpl(r, "admin/seckill/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
		"param":   r.GetMap(),
	})
}

func (c *SeckillController) Info(r *ghttp.Request) {
	id := r.Get("seckill_id").Int()
	info := g.Map{}

	if r.Method == "POST" {
		c.save(r)
		return
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"seckill").Where("seckill_id", id).One()
			if record != nil {
				startT := record["seckill_start_time"].Int64()
				endT := record["seckill_end_time"].Int64()
				startStr, endStr := "", ""
				if startT > 0 {
					startStr = time.Unix(startT, 0).Format("2006-01-02T15:04")
				}
				if endT > 0 {
					endStr = time.Unix(endT, 0).Format("2006-01-02T15:04")
				}
				info = g.Map{
					"seckill_id":               record["seckill_id"].String(),
					"seckill_name":             record["seckill_name"].String(),
					"seckill_target_type":      record["seckill_target_type"].String(),
					"seckill_target_id":        record["seckill_target_id"].String(),
					"seckill_target_long":      record["seckill_target_long"].String(),
					"seckill_origin_points":    record["seckill_origin_points"].String(),
					"seckill_price_points":     record["seckill_price_points"].String(),
					"seckill_total":            record["seckill_total"].String(),
					"seckill_per_user":         record["seckill_per_user"].String(),
					"seckill_status":           record["seckill_status"].String(),
					"seckill_start_time_input": startStr,
					"seckill_end_time_input":   endStr,
				}
			}
		}
	} else {
		info = g.Map{"seckill_status": "1", "seckill_target_type": "vip_group", "seckill_target_long": "month", "seckill_per_user": "1"}
	}

	RenderAdminTpl(r, "admin/seckill/info.html", g.Map{
		"info": info,
	})
}

func (c *SeckillController) save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "seckill"

	id := r.Get("seckill_id").Int()
	data := g.Map{
		"seckill_name":          strings.TrimSpace(r.Get("seckill_name").String()),
		"seckill_target_type":   r.Get("seckill_target_type").String(),
		"seckill_target_id":     r.Get("seckill_target_id").Int(),
		"seckill_target_long":   r.Get("seckill_target_long").String(),
		"seckill_origin_points": r.Get("seckill_origin_points").Int(),
		"seckill_price_points":  r.Get("seckill_price_points").Int(),
		"seckill_total":         r.Get("seckill_total").Int(),
		"seckill_per_user":      1,
		"seckill_start_time":    parseTimeInput(r.Get("seckill_start_time_input").String()),
		"seckill_end_time":      parseTimeInput(r.Get("seckill_end_time_input").String()),
		"seckill_status":        r.Get("seckill_status").Int(),
	}
	if data["seckill_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "名称不能为空"})
		return
	}

	var err2 error
	if id > 0 {
		_, err2 = db.Model(tableName).Where("seckill_id", id).Data(data).Update()
	} else {
		_, err2 = db.Model(tableName).Data(data).Insert()
	}
	if err2 != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err2.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功", "url": config.GetInstance().GetAdminPath() + "/seckill/index"})
}

func (c *SeckillController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "seckill"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("seckill_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("seckill_id", ids).Delete()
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
func (c *SeckillController) Field(r *ghttp.Request) {
	id := r.Get("id").Int()
	val := r.Get("val").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"seckill").Where("seckill_id", id).Data(g.Map{"seckill_status": val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}
