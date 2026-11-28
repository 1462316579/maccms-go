package controller

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type VodAuditRuleController struct{}

func NewVodAuditRuleController() *VodAuditRuleController {
	return &VodAuditRuleController{}
}

func (c *VodAuditRuleController) Index(r *ghttp.Request) {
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
	ruleType := r.Get("type").String()
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "vod_audit_rule"
		model := db.Model(tableName)

		if status == "0" || status == "1" {
			model = model.Where("rule_status", status)
		}
		if ruleType != "" {
			model = model.Where("rule_type", ruleType)
		}
		if wd != "" {
			model = model.Where("rule_name like ? OR rule_pattern like ? OR rule_remark like ?",
				"%"+wd+"%", "%"+wd+"%", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.Order("rule_sort asc, rule_id desc").Limit(limit).Offset(offset).All()

		for _, record := range records {
			item := g.Map{
				"rule_id":      record["rule_id"].String(),
				"rule_name":    record["rule_name"].String(),
				"rule_type":    record["rule_type"].String(),
				"rule_pattern": record["rule_pattern"].String(),
				"rule_action":  record["rule_action"].String(),
				"rule_remark":  record["rule_remark"].String(),
				"rule_status":  record["rule_status"].String(),
				"rule_sort":    record["rule_sort"].String(),
				"rule_time":    utils.FormatTime(record["rule_time"].Int64()),
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	RenderAdminTpl(r, "admin/vodauditrule/index.html", g.Map{
		"list":  list,
		"total": total,
		"limit": limit,
		"page":  page,
	})
}

func (c *VodAuditRuleController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{
		"rule_id":      0,
		"rule_name":    "",
		"rule_type":    "title_keyword",
		"rule_pattern": "",
		"rule_action":  2,
		"rule_remark":  "",
		"rule_status":  1,
		"rule_sort":    0,
	}
	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod_audit_rule"
			record, err := db.Model(tableName).Where("rule_id", id).One()
			if err == nil && record != nil {
				info["rule_id"] = record["rule_id"].Int()
				info["rule_name"] = record["rule_name"].String()
				info["rule_type"] = record["rule_type"].String()
				info["rule_pattern"] = record["rule_pattern"].String()
				info["rule_action"] = record["rule_action"].Int()
				info["rule_remark"] = record["rule_remark"].String()
				info["rule_status"] = record["rule_status"].Int()
				info["rule_sort"] = record["rule_sort"].Int()
			}
		}
	}

	RenderAdminTpl(r, "admin/vodauditrule/info.html", g.Map{
		"info": info,
	})
}

func (c *VodAuditRuleController) Save(r *ghttp.Request) {
	data := g.Map{
		"rule_name":    r.Get("rule_name").String(),
		"rule_type":    r.Get("rule_type").String(),
		"rule_pattern": r.Get("rule_pattern").String(),
		"rule_action":  r.Get("rule_action").Int(),
		"rule_remark":  r.Get("rule_remark").String(),
		"rule_status":  r.Get("rule_status").Int(),
		"rule_sort":    r.Get("rule_sort").Int(),
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "vod_audit_rule"
	id := r.Get("rule_id").Int()
	now := time.Now().Unix()
	data["rule_time"] = now

	if id > 0 {
		_, err = db.Model(tableName).Where("rule_id", id).Data(data).Update()
	} else {
		data["rule_time_add"] = now
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *VodAuditRuleController) Del(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "vod_audit_rule"
	_, err = db.Model(tableName).Where("rule_id in (?)", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

func (c *VodAuditRuleController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	if ids == "" || col != "rule_status" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "vod_audit_rule"
	_, err = db.Model(tableName).Where("rule_id in (?)", ids).Data(g.Map{col: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "设置失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "设置成功"})
}
