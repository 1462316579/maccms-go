package controller

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type ResourceCheckController struct{}

func NewResourceCheckController() *ResourceCheckController {
	return &ResourceCheckController{}
}

// 支持检测的模块
var checkModules = map[int]string{1: "vod", 2: "art", 12: "manga"}

// Index 采集检测日志：列出带检测状态的内容
func (c *ResourceCheckController) Index(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	module := r.Get("module").String()
	if module == "" {
		if m, ok := checkModules[mid]; ok {
			module = m
		} else {
			module = "vod"
			mid = 1
		}
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 50
	}
	state := r.Get("state").String()
	wd := r.Get("wd").String()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	list := []interface{}{}
	total := 0
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + module
		model := db.Model(tableName)
		if state != "" {
			model = model.Where(module+"_check_state", state)
		}
		if wd != "" {
			model = model.WhereLike(module+"_name", "%"+wd+"%")
		}
		total, _ = model.Count()
		records, _ := model.OrderDesc(module + "_id").Limit(limit).Offset((page - 1) * limit).All()
		for _, v := range records {
			ct := v[module+"_check_time"].Int64()
			ctStr := ""
			if ct > 0 {
				ctStr = time.Unix(ct, 0).Format("2006-01-02 15:04")
			}
			list = append(list, g.Map{
				"id":     v[module+"_id"].String(),
				"name":   v[module+"_name"].String(),
				"status": v[module+"_status"].String(),
				"state":  v[module+"_check_state"].String(),
				"reason": v[module+"_check_reason"].String(),
				"time":   ctStr,
			})
		}
	}

	RenderAdminTpl(r, "admin/resource_check/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"module":  module,
		"mid":     mid,
		"modules": []string{"vod", "manga", "art"},
		"param":   r.GetMap(),
		"title":   "采集日志",
	})
}

// Enable 恢复启用：status=1, check_state=1
func (c *ResourceCheckController) Enable(r *ghttp.Request) {
	c.setState(r, 1, 1)
}

// Disable 管理员停用：status=0, check_state=4
func (c *ResourceCheckController) Disable(r *ghttp.Request) {
	c.setState(r, 0, 4)
}

func (c *ResourceCheckController) setState(r *ghttp.Request, status, state int) {
	mid := r.Get("mid").Int()
	module, ok := checkModules[mid]
	if !ok {
		module = r.Get("module").String()
	}
	if module == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		if id := r.Get("ids").String(); id != "" {
			ids = []string{id}
		}
	}
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择记录"})
		return
	}
	reason := r.Get("reason").String()
	if state == 4 && reason == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "停用必须填写原因"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + module
	res, err := db.Model(tableName).WhereIn(module+"_id", ids).Data(g.Map{
		module + "_status":       status,
		module + "_check_state":  state,
		module + "_check_reason": reason,
		module + "_check_time":   time.Now().Unix(),
	}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	n, _ := res.RowsAffected()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功", "count": n})
}
