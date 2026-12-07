package controller

import (
	"math/rand"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// RoleController mirrors the original maccmsv10 Role controller.
type RoleController struct{}

func NewRoleController() *RoleController {
	return &RoleController{}
}

// Data lists roles with filters (level/status/rid/pic/wd/order).
func (c *RoleController) Data(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 20
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/role/index.html", g.Map{
			"list": []interface{}{}, "total": 0, "page": page, "limit": limit,
			"param": baseParamMap(r, "select", "input", "tab", "rid", "status", "level", "pic", "order", "wd"),
		})
		return
	}

	table := cfg.Database.Prefix + "role"
	model := db.Model(table)

	if level := r.Get("level").String(); level != "" {
		model = model.Where("role_level", level)
	}
	if status := r.Get("status").String(); status == "0" || status == "1" {
		model = model.Where("role_status", status)
	}
	if rid := r.Get("rid").String(); rid != "" {
		model = model.Where("role_rid", rid)
	}
	switch r.Get("pic").String() {
	case "1":
		model = model.Where("role_pic", "")
	case "2":
		model = model.WhereLike("role_pic", "http%")
	case "3":
		model = model.WhereLike("role_pic", "%#err%")
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("role_name", "%"+wd+"%")
	}

	order := r.Get("order").String()
	if order == "" {
		order = "role_time desc"
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.Order(order).Limit(limit).Offset(offset).All()

	// Build vod name lookup for role_rid
	vodTable := cfg.Database.Prefix + "vod"
	vodNameMap := map[string]string{}
	vodTypeMap := map[string]g.Map{}
	if db != nil {
		vodRecs, _ := db.Model(vodTable).Fields("vod_id", "vod_name", "type_id").All()
		for _, vr := range vodRecs {
			vid := vr["vod_id"].String()
			vodNameMap[vid] = vr["vod_name"].String()
			vodTypeMap[vid] = g.Map{"vod_name": vr["vod_name"].String(), "type": g.Map{"type_name": ""}}
		}
	}

	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		rid := rec["role_rid"].String()
		list = append(list, g.Map{
			"role_id":     rec["role_id"].String(),
			"role_rid":    rid,
			"role_name":   rec["role_name"].String(),
			"role_actor":  rec["role_actor"].String(),
			"role_sort":   rec["role_sort"].String(),
			"role_hits":   rec["role_hits"].String(),
			"role_level":  rec["role_level"].String(),
			"role_status": rec["role_status"].String(),
			"role_lock":   rec["role_lock"].String(),
			"role_pic":    rec["role_pic"].String(),
			"role_time":   utils.FormatTime(rec["role_time"].Int64()),
			"data":        vodTypeMap[rid],
		})
	}

	param := baseParamMap(r, "select", "input", "tab", "rid", "status", "level", "pic", "order", "wd")
	param["page"] = "{page}"
	param["limit"] = "{limit}"

	RenderAdminTpl(r, "admin/role/index.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"param": param,
	})
}

// Info shows the add/edit form or saves a new record.
func (c *RoleController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.save(r)
		return
	}

	info := g.Map{"role_id": "0", "role_level": "0", "role_status": "0", "role_lock": "0"}
	id := r.Get("id").String()
	if id != "" && id != "0" {
		info = baseFindOne("role", "role_id", id)
		if info == nil {
			info = g.Map{"role_id": "0"}
		}
	} else if rid := r.Get("rid").String(); rid != "" {
		info["role_rid"] = rid
	}

	// Load parent vod info for display
	data := g.Map{}
	if rid := gconv.String(info["role_rid"]); rid != "" && rid != "0" {
		cfg := config.GetInstance()
		if db, err := service.GetDB(); err == nil && db != nil {
			vr, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_id", rid).One()
			if vr != nil {
				data = baseRecordToMap(vr)
			}
		}
	}

	RenderAdminTpl(r, "admin/role/info.html", g.Map{
		"info": info,
		"data": data,
	})
}

// save persists a role record (insert or update).
func (c *RoleController) save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	data := g.Map{}
	for _, field := range []string{
		"role_rid", "role_name", "role_en", "role_alias", "role_status", "role_lock",
		"role_letter", "role_color", "role_pic", "role_remarks", "role_sort",
		"role_level", "role_hits", "role_hits_day", "role_hits_week", "role_hits_month",
		"role_score", "role_score_all", "role_score_num", "role_up", "role_down",
		"role_tpl", "role_jumpurl", "role_content", "role_actor",
	} {
		if v := r.Get(field); v != nil {
			data[field] = v.String()
		}
	}

	table := cfg.Database.Prefix + "role"
	id := r.Get("role_id").String()
	if id != "" && id != "0" {
		if r.Get("uptime").String() == "1" {
			data["role_time"] = time.Now().Unix()
		}
		_, err = db.Model(table).Where("role_id", id).Data(data).Update()
	} else {
		now := time.Now().Unix()
		data["role_time"] = now
		data["role_time_add"] = now
		data["role_time_hits"] = now
		data["role_time_make"] = now
		_, err = db.Model(table).Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes role records.
func (c *RoleController) Del(r *ghttp.Request) {
	baseHandleDel(r, "role", "role_id")
}

// Field updates a single field for selected role records.
func (c *RoleController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	start := r.Get("start").String()
	end := r.Get("end").String()

	allowed := map[string]bool{
		"role_status": true, "role_lock": true, "role_level": true, "role_hits": true,
	}
	if ids == "" || !allowed[col] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	table := cfg.Database.Prefix + "role"

	if start == "" {
		_, err = db.Model(table).WhereIn("role_id", strings.Split(ids, ",")).Data(g.Map{col: val}).Update()
	} else {
		endInt := 9999
		if end != "" {
			endInt = gconv.Int(end)
		}
		for _, id := range strings.Split(ids, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			rnd := rand.Intn(endInt-gconv.Int(start)+1) + gconv.Int(start)
			_, _ = db.Model(table).Where("role_id", id).Data(g.Map{col: rnd}).Update()
		}
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}
