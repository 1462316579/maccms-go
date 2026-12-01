package controller

import (
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// APP content APIs for novel (art), comic (manga) and drama.
// Novel and drama honour the idsapp module switches; manga is always enabled.

// appModuleEnabled reports whether the corresponding app module is enabled.
func appModuleEnabled(name string) bool {
	cfg := loadMaccmsConfig()
	if cfg == nil {
		return false
	}
	modules, ok := cfg["app_modules"].(map[string]interface{})
	return ok && gconv.String(modules[name]) == "1"
}

// appContentPageParams reads and normalises page/limit query parameters.
func appContentPageParams(r *ghttp.Request) (page, limit int) {
	page = r.Get("page").Int()
	limit = r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return
}

// appContentID accepts the primary key under any of the common parameter names,
// including a router placeholder such as /v1/novels/{id}.
func appContentID(r *ghttp.Request, names ...string) int {
	for _, name := range names {
		if id := r.Get(name).Int(); id > 0 {
			return id
		}
	}
	for _, name := range names {
		if value := r.GetRouter(name); value != nil {
			if id := value.Int(); id > 0 {
				return id
			}
		}
	}
	return 0
}

// appWriteContentList writes the shared paginated list shape, including both
// total and count for APP compatibility.
func appWriteContentList(r *ghttp.Request, list []g.Map, total, page, limit int) {
	pages := 0
	if limit > 0 {
		pages = (total + limit - 1) / limit
	}
	r.Response.WriteJson(g.Map{
		"code":  1,
		"msg":   "success",
		"total": total,
		"count": total,
		"list":  list,
		"page":  page,
		"limit": limit,
		"pages": pages,
	})
}

// appSourceList parses a source group field and decodes its URLs. Source data
// may be stored as JSON in the *_from field or in legacy parallel $$$ fields.
func appSourceList(fromField, urlField, serverField, noteField string) []map[string]string {
	list := ParseSourceList(fromField)
	urls := strings.Split(strings.ReplaceAll(urlField, `\/`, "/"), "$$$")
	servers := strings.Split(serverField, "$$$")
	notes := strings.Split(noteField, "$$$")

	for i := range list {
		index := i
		if sid := gconv.Int(list[i]["sid"]); sid > 0 && sid <= len(urls) {
			index = sid - 1
		}
		if strings.TrimSpace(list[i]["url"]) == "" && index < len(urls) {
			list[i]["url"] = strings.ReplaceAll(urls[index], "\r", "")
		}
		if strings.TrimSpace(list[i]["server"]) == "" && index < len(servers) {
			list[i]["server"] = servers[index]
		}
		if strings.TrimSpace(list[i]["note"]) == "" && index < len(notes) {
			list[i]["note"] = notes[index]
		}
		// ParseSourceList turns "#" into newlines for admin display; restore the
		// storage separator so decodeSourceList can decode every episode URL.
		list[i]["url"] = strings.ReplaceAll(list[i]["url"], "\n", "#")
	}
	return decodeSourceList(list)
}

// ==================== Novel (art) ====================

// NovelList GET /api/v1/novel/list
func (c *AppApiController) NovelList(r *ghttp.Request) {
	if !appModuleEnabled("system_novel_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	page, limit := appContentPageParams(r)
	list := make([]g.Map, 0)
	total := 0

	db, err := service.GetDB()
	if err != nil || db == nil {
		appWriteContentList(r, list, total, page, limit)
		return
	}
	cfg := config.GetInstance()
	model := db.Model(cfg.Database.Prefix+"art").
		Where("art_status", 1).
		Where("art_recycle_time", 0)
	if typeID := r.Get("type_id").Int(); typeID > 0 {
		model = model.Where("type_id|type_id_1", typeID)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("art_name", "%"+wd+"%")
	}

	total, _ = model.Count()
	records, err := model.
		Fields("art_id", "art_name", "art_pic", "art_blurb", "art_author", "art_hits", "art_time", "art_status", "type_id").
		OrderDesc("art_time").
		Limit(limit).Offset((page - 1) * limit).
		All()
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"art_id":     record["art_id"],
				"art_name":   record["art_name"],
				"art_pic":    record["art_pic"],
				"art_blurb":  record["art_blurb"],
				"art_author": record["art_author"],
				"art_hits":   record["art_hits"],
				"art_time":   record["art_time"],
				"art_status": record["art_status"],
				"type_id":    record["type_id"],
			})
		}
	}
	appWriteContentList(r, list, total, page, limit)
}

// NovelDetail GET /api/v1/novel/detail
func (c *AppApiController) NovelDetail(r *ghttp.Request) {
	if !appModuleEnabled("system_novel_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	artID := appContentID(r, "art_id", "id")
	if artID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "art"
	record, err := db.Model(table).
		Where("art_id", artID).
		Where("art_status", 1).
		Where("art_recycle_time", 0).
		One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "小说不存在", nil)
		return
	}

	data := gconv.Map(record)
	playList := appSourceList(
		gconv.String(record["art_play_from"]),
		gconv.String(record["art_play_url"]),
		"",
		"",
	)
	chapterList := appSourceList(
		gconv.String(record["art_chapter_from"]),
		gconv.String(record["art_chapter_url"]),
		"",
		gconv.String(record["art_chapter_note"]),
	)
	data["art_play_list"] = playList
	data["art_chapter_list"] = chapterList
	data["play_list"] = playList
	data["chapter_list"] = chapterList
	c.writeAppJSON(r, 1, "success", data)
}

// NovelChapters GET /api/v1/novel/chapters
func (c *AppApiController) NovelChapters(r *ghttp.Request) {
	if !appModuleEnabled("system_novel_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	artID := appContentID(r, "art_id", "id")
	if artID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	record, err := db.Model(cfg.Database.Prefix+"art").
		Fields("art_chapter_from", "art_chapter_url", "art_chapter_note").
		Where("art_id", artID).
		Where("art_status", 1).
		Where("art_recycle_time", 0).
		One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "小说不存在", nil)
		return
	}

	list := appSourceList(
		gconv.String(record["art_chapter_from"]),
		gconv.String(record["art_chapter_url"]),
		"",
		gconv.String(record["art_chapter_note"]),
	)
	c.writeAppJSON(r, 1, "success", g.Map{
		"art_id": artID,
		"total":  len(list),
		"list":   list,
	})
}

// ==================== Comic (manga) ====================

// ComicList GET /api/v1/comic/list
func (c *AppApiController) ComicList(r *ghttp.Request) {
	if !appModuleEnabled("system_manga_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	page, limit := appContentPageParams(r)
	list := make([]g.Map, 0)
	total := 0

	db, err := service.GetDB()
	if err != nil || db == nil {
		appWriteContentList(r, list, total, page, limit)
		return
	}
	cfg := config.GetInstance()
	model := db.Model(cfg.Database.Prefix+"manga").
		Where("manga_status", 1).
		Where("manga_recycle_time", 0)
	if typeID := r.Get("type_id").Int(); typeID > 0 {
		model = model.Where("type_id|type_id_1", typeID)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("manga_name", "%"+wd+"%")
	}

	total, _ = model.Count()
	records, err := model.
		Fields("manga_id", "manga_name", "manga_pic", "manga_blurb", "manga_author", "manga_hits", "manga_time", "manga_status", "type_id", "manga_remarks").
		OrderDesc("manga_time").
		Limit(limit).Offset((page - 1) * limit).
		All()
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"manga_id":      record["manga_id"],
				"manga_name":    record["manga_name"],
				"manga_pic":     record["manga_pic"],
				"manga_blurb":   record["manga_blurb"],
				"manga_author":  record["manga_author"],
				"manga_hits":    record["manga_hits"],
				"manga_time":    record["manga_time"],
				"manga_status":  record["manga_status"],
				"manga_remarks": record["manga_remarks"],
				"type_id":       record["type_id"],
			})
		}
	}
	appWriteContentList(r, list, total, page, limit)
}

// ComicDetail GET /api/v1/comic/detail
func (c *AppApiController) ComicDetail(r *ghttp.Request) {
	if !appModuleEnabled("system_manga_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	mangaID := appContentID(r, "manga_id", "id")
	if mangaID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "manga"
	record, err := db.Model(table).
		Where("manga_id", mangaID).
		Where("manga_status", 1).
		Where("manga_recycle_time", 0).
		One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "漫画不存在", nil)
		return
	}

	data := gconv.Map(record)
	chapterList := appSourceList(
		gconv.String(record["manga_chapter_from"]),
		gconv.String(record["manga_chapter_url"]),
		"",
		gconv.String(record["manga_chapter_note"]),
	)
	data["manga_chapter_list"] = chapterList
	data["chapter_list"] = chapterList
	c.writeAppJSON(r, 1, "success", data)
}

// ComicChapters GET /api/v1/comic/chapters
func (c *AppApiController) ComicChapters(r *ghttp.Request) {
	if !appModuleEnabled("system_manga_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	mangaID := appContentID(r, "manga_id", "id")
	if mangaID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	record, err := db.Model(cfg.Database.Prefix+"manga").
		Fields("manga_chapter_from", "manga_chapter_url", "manga_chapter_note").
		Where("manga_id", mangaID).
		Where("manga_status", 1).
		Where("manga_recycle_time", 0).
		One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "漫画不存在", nil)
		return
	}

	list := appSourceList(
		gconv.String(record["manga_chapter_from"]),
		gconv.String(record["manga_chapter_url"]),
		"",
		gconv.String(record["manga_chapter_note"]),
	)
	c.writeAppJSON(r, 1, "success", g.Map{
		"manga_id": mangaID,
		"total":    len(list),
		"list":     list,
	})
}

// ==================== Drama (short video, vod_* columns) ====================

// DramaList GET /api/v1/drama/list
func (c *AppApiController) DramaList(r *ghttp.Request) {
	if !appModuleEnabled("system_drama_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	page, limit := appContentPageParams(r)
	list := make([]g.Map, 0)
	total := 0

	db, err := service.GetDB()
	if err != nil || db == nil {
		appWriteContentList(r, list, total, page, limit)
		return
	}
	cfg := config.GetInstance()
	model := db.Model(cfg.Database.Prefix+"drama").
		Where("vod_status", 1).
		Where("vod_recycle_time", 0)
	if typeID := r.Get("type_id").Int(); typeID > 0 {
		model = model.Where("type_id|type_id_1", typeID)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("vod_name", "%"+wd+"%")
	}

	total, _ = model.Count()
	records, err := model.
		Fields("vod_id", "vod_name", "vod_pic", "vod_blurb", "vod_remarks", "vod_hits", "vod_time", "vod_status", "type_id").
		OrderDesc("vod_time").
		Limit(limit).Offset((page - 1) * limit).
		All()
	if err == nil {
		for _, record := range records {
			list = append(list, g.Map{
				"vod_id":      record["vod_id"],
				"vod_name":    record["vod_name"],
				"vod_pic":     record["vod_pic"],
				"vod_blurb":   record["vod_blurb"],
				"vod_remarks": record["vod_remarks"],
				"vod_hits":    record["vod_hits"],
				"vod_time":    record["vod_time"],
				"vod_status":  record["vod_status"],
				"type_id":     record["type_id"],
			})
		}
	}
	appWriteContentList(r, list, total, page, limit)
}

// DramaDetail GET /api/v1/drama/detail
func (c *AppApiController) DramaDetail(r *ghttp.Request) {
	if !appModuleEnabled("system_drama_status") {
		c.writeAppJSON(r, 0, "模块已关闭", nil)
		return
	}
	vodID := appContentID(r, "vod_id", "id")
	if vodID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	table := cfg.Database.Prefix + "drama"
	record, err := db.Model(table).
		Where("vod_id", vodID).
		Where("vod_status", 1).
		Where("vod_recycle_time", 0).
		One()
	if err != nil || record == nil {
		c.writeAppJSON(r, 0, "短剧不存在", nil)
		return
	}

	data := gconv.Map(record)
	playList := appSourceList(
		gconv.String(record["vod_play_from"]),
		gconv.String(record["vod_play_url"]),
		gconv.String(record["vod_play_server"]),
		gconv.String(record["vod_play_note"]),
	)
	data["vod_play_list"] = playList
	data["play_list"] = playList
	c.writeAppJSON(r, 1, "success", data)
}
