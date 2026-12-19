package controller

import (
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

func appNoticeModel(db gdb.DB) *gdb.Model {
	return db.Model(config.GetInstance().Database.Prefix+"notify").Where("user_id", 0).Where("notify_type", "announce")
}

func appNoticeItem(record gdb.Record) g.Map {
	return g.Map{
		"id": record["notify_id"].Int(), "title": record["notify_title"].String(),
		"content": record["notify_content"].String(), "link": record["notify_link"].String(),
		"create_time": record["notify_time"].Int64(), "time": record["notify_time"].Int64(), "is_top": 0, "is_force": 0,
		"notice_id": record["notify_id"].Int(), "notify_title": record["notify_title"].String(),
		"notify_content": record["notify_content"].String(), "notify_link": record["notify_link"].String(),
		"notify_display":  defaultNoticeDisplay(record["notify_display"].String()),
		"notify_position": defaultNoticePosition(record["notify_position"].String()),
		"display_type":    defaultNoticeDisplay(record["notify_display"].String()),
		"position":        defaultNoticePosition(record["notify_position"].String()),
	}
}

func appIdsappNoticeItem(record gdb.Record) g.Map {
	id := record["id"].Int()
	title := record["title"].String()
	content := record["content"].String()
	intro := record["intro"].String()
	createTime := record["create_time"].Int64()
	isTop := record["is_top"].Int()
	isForce := record["is_force"].Int()
	return g.Map{
		"id": id, "title": title,
		"content": content, "intro": intro, "link": "",
		"create_time": createTime, "time": createTime, "is_top": isTop, "is_force": isForce,
		"notice_id": id, "notify_title": title,
		"notify_content": content, "notify_link": "",
		"notify_display":  "center",
		"notify_position": "top",
		"display_type":    "center",
		"position":        "top",
	}
}

func defaultNoticeDisplay(display string) string {
	switch display {
	case "banner", "marquee":
		return display
	default:
		return "center"
	}
}

func defaultNoticePosition(position string) string {
	if position == "bottom" {
		return position
	}
	return "top"
}

func (c *AppApiController) NoticeList(r *ghttp.Request) {
	page, limit := appContentPageParams(r)
	list := make([]g.Map, 0)
	db, err := service.GetDB()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取公告失败", nil)
		return
	}

	// 优先使用 APP 公告管理(idsapp_notice)，支持首页弹窗(is_force)/置顶/状态
	prefix := config.GetInstance().Database.Prefix
	idsappModel := db.Model(prefix+"idsapp_notice").Where("status", 1)
	if total, err := idsappModel.Count(); err == nil && total > 0 {
		records, err := db.Model(prefix+"idsapp_notice").Where("status", 1).OrderDesc("is_top").OrderDesc("sort").OrderDesc("id").Page(page, limit).All()
		if err != nil {
			c.writeAppJSON(r, 5002, "获取公告失败", nil)
			return
		}
		for _, record := range records {
			list = append(list, appIdsappNoticeItem(record))
		}
		c.writeAppList(r, list, total, page, limit)
		return
	}

	model := appNoticeModel(db)
	total, err := model.Count()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取公告失败", nil)
		return
	}
	records, err := model.OrderDesc("notify_id").Page(page, limit).All()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取公告失败", nil)
		return
	}
	for _, record := range records {
		list = append(list, appNoticeItem(record))
	}
	c.writeAppList(r, list, total, page, limit)
}

func (c *AppApiController) NoticeDetail(r *ghttp.Request) {
	id := appContentID(r, "id", "notice_id")
	db, err := service.GetDB()
	if err != nil {
		c.writeAppJSON(r, 5002, "获取公告失败", nil)
		return
	}
	if id <= 0 {
		c.writeAppJSON(r, 400, "参数错误", nil)
		return
	}
	prefix := config.GetInstance().Database.Prefix
	record, err := db.Model(prefix+"idsapp_notice").Where("id", id).Where("status", 1).One()
	if err == nil && len(record) > 0 {
		c.writeAppJSON(r, 1, "success", appIdsappNoticeItem(record))
		return
	}
	record, err = appNoticeModel(db).Where("notify_id", id).One()
	if err != nil || len(record) == 0 {
		c.writeAppJSON(r, 404, "公告不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", appNoticeItem(record))
}
