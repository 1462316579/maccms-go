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

// ActorController mirrors the original maccmsv10 Actor controller.
type ActorController struct{}

func NewActorController() *ActorController {
	return &ActorController{}
}

// Data lists actors with filters (type/level/status/pic/wd/order).
func (c *ActorController) Data(r *ghttp.Request) {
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
		RenderAdminTpl(r, "admin/actor/index.html", g.Map{
			"list": []interface{}{}, "total": 0, "page": page, "limit": limit,
			"param": baseParamMap(r, "select", "input", "type", "status", "level", "pic", "order", "wd"),
			"type_tree": GetTypeTree(),
		})
		return
	}

	table := cfg.Database.Prefix + "actor"
	model := db.Model(table)

	if typeID := r.Get("type").String(); typeID != "" {
		model = model.Where("type_id", typeID).WhereOr("type_id_1", typeID)
	}
	if level := r.Get("level").String(); level != "" {
		model = model.Where("actor_level", level)
	}
	if status := r.Get("status").String(); status == "0" || status == "1" {
		model = model.Where("actor_status", status)
	}
	switch r.Get("pic").String() {
	case "1":
		model = model.Where("actor_pic", "")
	case "2":
		model = model.WhereLike("actor_pic", "http%")
	case "3":
		model = model.WhereLike("actor_pic", "%#err%")
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("actor_name", "%"+wd+"%")
	}

	order := r.Get("order").String()
	if order == "" {
		order = "actor_time desc"
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.Order(order).Limit(limit).Offset(offset).All()

	// Load type name map for nesting
	typeTable := cfg.Database.Prefix + "type"
	typeRecords, _ := db.Model(typeTable).All()
	typeNameMap := map[string]string{}
	for _, tr := range typeRecords {
		typeNameMap[tr["type_id"].String()] = tr["type_name"].String()
	}

	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		tid := rec["type_id"].String()
		list = append(list, g.Map{
			"actor_id":      rec["actor_id"].String(),
			"type_id":       tid,
			"type":          g.Map{"type_id": tid, "type_name": typeNameMap[tid]},
			"actor_name":    rec["actor_name"].String(),
			"actor_area":    rec["actor_area"].String(),
			"actor_sex":     rec["actor_sex"].String(),
			"actor_level":   rec["actor_level"].String(),
			"actor_height":  rec["actor_height"].String(),
			"actor_weight":  rec["actor_weight"].String(),
			"actor_status":  rec["actor_status"].String(),
			"actor_lock":    rec["actor_lock"].String(),
			"actor_pic":     rec["actor_pic"].String(),
			"actor_time":    utils.FormatTime(rec["actor_time"].Int64()),
		})
	}

	param := baseParamMap(r, "select", "input", "type", "status", "level", "pic", "order", "wd")
	param["page"] = "{page}"
	param["limit"] = "{limit}"

	RenderAdminTpl(r, "admin/actor/index.html", g.Map{
		"list":      list,
		"total":     total,
		"page":      page,
		"limit":     limit,
		"param":     param,
		"type_tree": GetTypeTree(),
	})
}

// Info shows the add/edit form or saves a new record.
func (c *ActorController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.save(r)
		return
	}

	info := g.Map{"actor_id": "0", "actor_level": "0", "actor_status": "0", "actor_lock": "0"}
	id := r.Get("id").String()
	if id != "" && id != "0" {
		info = baseFindOne("actor", "actor_id", id)
		if info == nil {
			info = g.Map{"actor_id": "0"}
		}
	}

	RenderAdminTpl(r, "admin/actor/info.html", g.Map{
		"info":      info,
		"type_tree": GetTypeTree(),
	})
}

// save persists an actor record (insert or update).
func (c *ActorController) save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	data := g.Map{}
	for _, field := range []string{
		"type_id", "actor_name", "actor_en", "actor_alias", "actor_status", "actor_lock",
		"actor_letter", "actor_sex", "actor_color", "actor_pic", "actor_blurb", "actor_remarks",
		"actor_area", "actor_height", "actor_weight", "actor_birthday", "actor_birtharea",
		"actor_blood", "actor_starsign", "actor_school", "actor_works", "actor_tag", "actor_class",
		"actor_level", "actor_hits", "actor_hits_day", "actor_hits_week", "actor_hits_month",
		"actor_score", "actor_score_all", "actor_score_num", "actor_up", "actor_down",
		"actor_tpl", "actor_jumpurl", "actor_content",
	} {
		if v := r.Get(field); v != nil {
			data[field] = v.String()
		}
	}

	// Sync type_id_1 to parent type id
	if tid, ok := data["type_id"]; ok {
		parentID := 0
		if db != nil {
			tr, _ := db.Model(cfg.Database.Prefix+"type").Where("type_id", gconv.String(tid)).One()
			if tr != nil {
				parentID = tr["type_pid"].Int()
			}
		}
		data["type_id_1"] = parentID
	}

	table := cfg.Database.Prefix + "actor"
	id := r.Get("actor_id").String()
	if id != "" && id != "0" {
		data["actor_time"] = time.Now().Unix()
		_, err = db.Model(table).Where("actor_id", id).Data(data).Update()
	} else {
		now := time.Now().Unix()
		data["actor_time"] = now
		data["actor_time_add"] = now
		data["actor_time_hits"] = now
		data["actor_time_make"] = now
		_, err = db.Model(table).Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes actor records.
func (c *ActorController) Del(r *ghttp.Request) {
	baseHandleDel(r, "actor", "actor_id")
}

// Field updates a single field for selected actor records.
func (c *ActorController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	start := r.Get("start").String()
	end := r.Get("end").String()

	allowed := map[string]bool{
		"actor_status": true, "actor_lock": true, "actor_level": true,
		"type_id": true, "actor_hits": true,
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
	table := cfg.Database.Prefix + "actor"

	if start == "" {
		update := g.Map{col: val}
		if col == "type_id" {
			tr, _ := db.Model(cfg.Database.Prefix+"type").Where("type_id", val).One()
			pid := 0
			if tr != nil {
				pid = tr["type_pid"].Int()
			}
			update["type_id_1"] = pid
		}
		_, err = db.Model(table).WhereIn("actor_id", strings.Split(ids, ",")).Data(update).Update()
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
			_, _ = db.Model(table).Where("actor_id", id).Data(g.Map{col: rnd}).Update()
		}
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}