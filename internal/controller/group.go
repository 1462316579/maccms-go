package controller

import (
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type GroupController struct{}

func NewGroupController() *GroupController {
	return &GroupController{}
}

func (c *GroupController) Index(r *ghttp.Request) {
	var list []interface{}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "group"
		model := db.Model(tableName)
		if status := r.Get("status").String(); status != "" {
			model = model.Where("group_status", status)
		}
		if wd := r.Get("wd").String(); wd != "" {
			model = model.WhereLike("group_name", "%"+wd+"%")
		}
		records, _ := model.OrderAsc("group_id").All()
		for _, v := range records {
			list = append(list, g.Map{
				"group_id":           v["group_id"].String(),
				"group_name":         v["group_name"].String(),
				"group_status":       v["group_status"].String(),
				"group_points_day":   v["group_points_day"].String(),
				"group_points_week":  v["group_points_week"].String(),
				"group_points_month": v["group_points_month"].String(),
				"group_points_year":  v["group_points_year"].String(),
			})
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	RenderAdminTpl(r, "admin/group/index.html", g.Map{
		"list":  list,
		"param": r.GetMap(),
	})
}

func (c *GroupController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"group").Where("group_id", id).One()
			if record != nil {
				for k, v := range record {
					info[k] = v.String()
				}
				// group_popedom JSON 反序列化为嵌套 map，供 nestedIndex 使用
				popedom := g.Map{}
				if pj := record["group_popedom"].String(); pj != "" {
					json.Unmarshal([]byte(pj), &popedom)
				}
				info["group_popedom"] = popedom

				// 活动时间戳转 datetime-local 字符串
				for _, p := range []string{"day", "week", "month", "year"} {
					sKey := "group_activity_start_time_" + p
					eKey := "group_activity_end_time_" + p
					if t := record[sKey].Int64(); t > 0 {
						info[sKey+"_input"] = time.Unix(t, 0).Format("2006-01-02T15:04")
					}
					if t := record[eKey].Int64(); t > 0 {
						info[eKey+"_input"] = time.Unix(t, 0).Format("2006-01-02T15:04")
					}
				}
			}
		}
	} else {
		info = g.Map{"group_status": "1", "group_popedom": g.Map{}}
	}

	typeTree := loadTypeTree("")

	RenderAdminTpl(r, "admin/group/info.html", g.Map{
		"info":      info,
		"type_tree": typeTree,
	})
}
