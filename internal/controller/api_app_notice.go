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
	record, err := appNoticeModel(db).Where("notify_id", id).One()
	if err != nil || len(record) == 0 {
		c.writeAppJSON(r, 404, "公告不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", appNoticeItem(record))
}
