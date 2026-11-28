package controller

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ApiGbookGetList 留言列表
func (c *ApiController) ApiGbookGetList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	list := make([]g.Map, 0)
	total := 0
	pageCount := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "gbook"

			model := db.Model(tableName)

			total, _ = model.Count()
			if limit > 0 && total > 0 {
				pageCount = (total + limit - 1) / limit
			}

			offset := (page - 1) * limit
			records, err := model.OrderDesc("gbook_time").Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"gbook_id":      record["gbook_id"],
						"gbook_content": record["gbook_content"],
						"gbook_reply":   record["gbook_reply"],
						"user_id":       record["user_id"],
						"gbook_time":    utils.FormatTime(record["gbook_time"].Int64()),
						"gbook_ip":      record["gbook_ip"],
					})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      page,
		"pagecount": pageCount,
		"limit":     limit,
		"total":     total,
		"list":      list,
	})
}

// ApiGbookSubmit 提交留言
func (c *ApiController) ApiGbookSubmit(r *ghttp.Request) {
	content := r.Get("content").String()

	if content == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "留言内容不能为空"})
		return
	}

	userId := r.Session.MustGet("user_id").Int()

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "系统未安装"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "gbook"

	_, err = db.Model(tableName).Data(g.Map{
		"gbook_content": content,
		"user_id":       userId,
		"gbook_time":    time.Now().Unix(),
		"gbook_ip":      r.GetClientIp(),
		"gbook_status":  1,
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "留言失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "留言成功"})
}

// ApiGbookReport 举报留言
func (c *ApiController) ApiGbookReport(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "系统未安装"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "gbook"

	_, err = db.Model(tableName).Where("gbook_id", id).Data(g.Map{
		"gbook_report": 1,
	}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "举报失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "举报成功"})
}
