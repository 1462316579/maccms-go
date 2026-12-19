package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// APP content APIs for novel (art), comic (manga) and drama.
// Novel, comic, drama, video and live honour the idsapp module switches.

// appModuleEnabled reports whether the corresponding app module is enabled.
// The admin IDSAPP system page stores switches in idsapp_config; older builds
// stored system_*_status in maccms_config.json. Check both stores.
func appModuleEnabled(name string) bool {
	value := strings.TrimSpace(idsappConfigValue(name))
	if value == "" {
		if cfg := loadMaccmsConfig(); cfg != nil {
			value = strings.TrimSpace(gconv.String(cfg[name]))
			if value == "" {
				if modules, ok := cfg["app_modules"].(map[string]interface{}); ok {
					value = strings.TrimSpace(gconv.String(modules[name]))
				}
			}
		}
	}
	if value == "" {
		// Match admin defaults: video/watch-together enabled, optional modules disabled.
		value = "0"
		if name == "system_vod_status" || name == "system_watch_together_status" {
			value = "1"
		}
	}
	return value == "1"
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
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(typeTableByMid(2)).Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		model = model.WhereIn("type_id", typeIDs)
	}
	if level := strings.TrimSpace(r.Get("level").String()); level != "" {
		model = model.Where("art_level", level)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("art_name", "%"+wd+"%")
	} else if kw := strings.TrimSpace(r.Get("keyword").String()); kw != "" {
		model = model.WhereLike("art_name", "%"+kw+"%")
	}

	total, _ = model.Count()
	order := strings.ToLower(strings.TrimSpace(r.Get("order").String()))
	if order == "" {
		order = strings.ToLower(strings.TrimSpace(r.Get("sort").String()))
	}
	q := model.Fields("art_id", "art_name", "art_pic", "art_blurb", "art_author", "art_hits", "art_time", "art_status", "type_id", "art_level")
	switch order {
	case "rand", "random":
		q = q.OrderRandom()
	case "hits", "hits_desc":
		q = q.OrderDesc("art_hits")
	case "time", "time_desc", "":
		q = q.OrderDesc("art_time")
	default:
		q = q.OrderDesc("art_time")
	}
	records, err := q.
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
				"art_level":  record["art_level"],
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
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(typeTableByMid(12)).Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		model = model.WhereIn("type_id", typeIDs)
	}
	if level := strings.TrimSpace(r.Get("level").String()); level != "" {
		model = model.Where("manga_level", level)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("manga_name", "%"+wd+"%")
	} else if kw := strings.TrimSpace(r.Get("keyword").String()); kw != "" {
		model = model.WhereLike("manga_name", "%"+kw+"%")
	}

	total, _ = model.Count()
	order := strings.ToLower(strings.TrimSpace(r.Get("order").String()))
	if order == "" {
		order = strings.ToLower(strings.TrimSpace(r.Get("sort").String()))
	}
	q := model.Fields("manga_id", "manga_name", "manga_pic", "manga_blurb", "manga_author", "manga_hits", "manga_time", "manga_status", "type_id", "manga_remarks", "manga_level")
	switch order {
	case "rand", "random":
		q = q.OrderRandom()
	case "hits", "hits_desc":
		q = q.OrderDesc("manga_hits")
	case "time", "time_desc", "":
		q = q.OrderDesc("manga_time")
	default:
		q = q.OrderDesc("manga_time")
	}
	records, err := q.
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
				"manga_level":   record["manga_level"],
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
		typeIDs := []int{typeID}
		subRecords, _ := db.Model(typeTableByMid(13)).Where("type_pid", typeID).All()
		for _, sr := range subRecords {
			typeIDs = append(typeIDs, gconv.Int(sr["type_id"]))
		}
		model = model.WhereIn("type_id", typeIDs)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.WhereLike("vod_name", "%"+wd+"%")
	} else if kw := strings.TrimSpace(r.Get("keyword").String()); kw != "" {
		model = model.WhereLike("vod_name", "%"+kw+"%")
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
	playList := parsePlaySources(
		gconv.String(record["vod_play_from"]),
		gconv.String(record["vod_play_url"]),
		gconv.String(record["vod_play_server"]),
		gconv.String(record["vod_play_note"]),
	)
	data["play_list"] = playList
	data["player_list"] = playList
	c.writeAppJSON(r, 1, "success", data)
}

// GetAdvertConfig GET /api/v1/advert/config returns the SDK and custom advert
// settings stored by the APP admin pages.
func (c *AppApiController) GetAdvertConfig(r *ghttp.Request) {
	settings := idsappConfigMap()
	adSettings := g.Map{}
	for name, value := range settings {
		if strings.HasPrefix(name, "ad_") || strings.HasPrefix(name, "advert_") {
			if name == "ad_reward_callback_token" {
				continue
			}
			adSettings[name] = value
		}
	}

	// 按后台每个SDK单独配置下发（支持穿山甲2/雨枫4/Ad-Mill5等）。
	// 兼容旧数据：若某SDK未单独配置，则回退读取历史5号位配置。
	sdkList := make([]interface{}, 0, 5)
	legacyValue := func(name string) string {
		return strings.TrimSpace(settings["advert_third_"+name+"5"])
	}
	for sdkID := 1; sdkID <= 5; sdkID++ {
		sid := gconv.String(sdkID)
		value := func(name string) string {
			v := strings.TrimSpace(settings["advert_third_"+name+sid])
			if v != "" {
				return v
			}
			return ""
		}
		appID := value("appId")
		adOpen := value("adOpen") == "1"
		// 兼容旧数据：仅SDK 5 回退读取历史5号位（避免误把5号位ID下发给其他SDK）
		if sdkID == 5 && appID == "" && !adOpen {
			appID = legacyValue("appId")
			adOpen = legacyValue("adOpen") == "1"
			if appID != "" || adOpen {
				value = func(name string) string {
					v := strings.TrimSpace(settings["advert_third_"+name+sid])
					if v != "" {
						return v
					}
					return legacyValue(name)
				}
				appID = value("appId")
				adOpen = value("adOpen") == "1"
			}
		}
		enabled := adOpen && appID != ""
		item := g.Map{
			"sdk_id":  sdkID,
			"enabled": enabled,
		}
		if enabled {
			item["app_id"] = appID
			item["splash_id"] = value("splashId")
			item["banner_id"] = value("bannerId")
			item["native_id"] = value("nativeId")
			item["interstitial_id"] = value("interstitialId")
			item["interstitial_id2"] = value("interstitialId2")
			item["reward_id"] = value("rewardId")
			item["draw_id"] = value("drawId")
			item["patch_id"] = value("patchId")
			item["ks_content_id"] = value("ksContentId")
		} else {
			item["app_id"] = ""
			item["splash_id"] = ""
			item["banner_id"] = ""
			item["native_id"] = ""
			item["interstitial_id"] = ""
			item["interstitial_id2"] = ""
			item["reward_id"] = ""
			item["draw_id"] = ""
			item["patch_id"] = ""
			item["ks_content_id"] = ""
		}
		sdkList = append(sdkList, item)
	}

	platformFilter := strings.TrimSpace(strings.ToLower(r.Get("platform").String()))
	adverts := make([]interface{}, 0)
	if db, err := service.GetDB(); err == nil && db != nil {
		now := time.Now().Unix()
		records, queryErr := db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").
			Where("status", 1).
			Where("(start_time = 0 OR start_time <= ?)", now).
			Where("(end_time = 0 OR end_time >= ?)", now).
			OrderAsc("sort").OrderDesc("id").All()
		if queryErr == nil {
			for _, record := range records {
				pf := strings.ToLower(strings.TrimSpace(record["platform"].String()))
				if pf == "" {
					pf = "mobile,pc,tv" // 兼容旧数据：默认全平台
				}
				if platformFilter != "" && !strings.Contains(","+pf+",", ","+platformFilter+",") {
					continue
				}
				adverts = append(adverts, g.Map{
					"id":          record["id"].Int(),
					"name":        record["name"].String(),
					"platform":    pf,
					"position":    record["position"].Int(),
					"content":     record["content"].String(),
					"req_type":    record["req_type"].Int(),
					"req_content": record["req_content"].String(),
					"start_time":  record["start_time"].Int64(),
					"end_time":    record["end_time"].Int64(),
					"sort":        record["sort"].Int(),
					"ui_mode":     record["ui_mode"].Int(),
				})
			}
		}
	}
	userCfg := g.Map{}
	if cfgData := loadMaccmsConfig(); cfgData != nil {
		if m, ok := cfgData["user"].(map[string]interface{}); ok {
			userCfg = m
		}
	}
	memberMode := gconv.Int(userCfg["status"]) == 1
	adSettings["member_mode"] = memberMode
	adSettings["member_status"] = gconv.Int(userCfg["status"])
	adSettings["vod_points_type"] = gconv.Int(userCfg["vod_points_type"])
	adSettings["art_points_type"] = gconv.Int(userCfg["art_points_type"])
	adSettings["manga_points_type"] = gconv.Int(userCfg["manga_points_type"])
	adSettings["drama_points_type"] = gconv.Int(userCfg["drama_points_type"])
	bgImageStatus := strings.TrimSpace(idsappConfigValue("bg_image_status")) == "1"
	bgImage := strings.TrimSpace(idsappConfigValue("bg_image"))
	adSettings["bg_image_status"] = bgImageStatus
	adSettings["bg_image"] = bgImage
	c.writeAppJSON(r, 1, "success", g.Map{
		"config":             adSettings,
		"list":               sdkList,
		"adverts":            adverts,
		"system_vpn_check":   strings.TrimSpace(settings["system_vpn_check"]) == "1",
		"vpn_check":          strings.TrimSpace(settings["system_vpn_check"]) == "1",
		"system_vod_parse":   strings.TrimSpace(settings["system_vod_parse"]) == "1",
		"system_drama_parse": strings.TrimSpace(settings["system_drama_parse"]) == "1",
		"system_novel_parse": strings.TrimSpace(settings["system_novel_parse"]) == "1",
		"system_manga_parse": strings.TrimSpace(settings["system_manga_parse"]) == "1",
		"member_mode":        memberMode,
		"member_status":      gconv.Int(userCfg["status"]),
		"vod_points_type":    gconv.Int(userCfg["vod_points_type"]),
		"art_points_type":    gconv.Int(userCfg["art_points_type"]),
		"manga_points_type":  gconv.Int(userCfg["manga_points_type"]),
		"drama_points_type":  gconv.Int(userCfg["drama_points_type"]),
		"bg_image_status":    bgImageStatus,
		"bg_image":           bgImage,
	})
}

// AdvertRewardCallback handles ad platform server-to-server/cloud callbacks for reward ads.
// GET/POST /api/v1/advert/reward_callback
// Compatible with generic callbacks and Ad-Mill/HJ server-side verification.
// HJ: sign = sha256(securityKey + ":" + transId), response expects {"isValid":true}.
func (c *AppApiController) AdvertRewardCallback(r *ghttp.Request) {
	settings := idsappConfigMap()
	if strings.TrimSpace(settings["ad_reward_callback_status"]) != "1" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "reward callback disabled", "isValid": false})
		return
	}

	transID := strings.TrimSpace(r.Get("trans_id").String())
	if transID == "" {
		transID = strings.TrimSpace(r.Get("transId").String())
	}
	if transID == "" {
		transID = strings.TrimSpace(r.Get("trade_no").String())
	}
	if transID == "" {
		transID = strings.TrimSpace(r.Get("order_id").String())
	}
	if transID == "" {
		transID = strings.TrimSpace(r.Get("out_trade_no").String())
	}
	if transID == "" {
		transID = gconv.String(time.Now().UnixNano())
	}
	if len(transID) > 100 {
		transID = transID[:100]
	}

	expectedToken := strings.TrimSpace(settings["ad_reward_callback_token"])
	if expectedToken != "" {
		got := strings.TrimSpace(r.Get("token").String())
		if got == "" {
			got = strings.TrimSpace(r.Get("callback_token").String())
		}
		if got == "" {
			got = strings.TrimSpace(r.Get("sign").String())
		}
		if got == "" {
			got = strings.TrimSpace(r.Get("signature").String())
		}
		sum := sha256.Sum256([]byte(expectedToken + ":" + transID))
		hjSign := hex.EncodeToString(sum[:])
		if got != expectedToken && !strings.EqualFold(got, hjSign) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "invalid token", "isValid": false})
			return
		}
	}

	userID := gconv.Int(r.Get("user_id").String())
	if userID <= 0 {
		userID = gconv.Int(r.Get("userId").String())
	}
	if userID <= 0 {
		userID = gconv.Int(r.Get("uid").String())
	}
	if userID <= 0 {
		userID = gconv.Int(r.Get("user").String())
	}
	if userID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "missing user_id", "isValid": false})
		return
	}

	points := gconv.Int(settings["ad_watch_reward_points"])
	if p := gconv.Int(r.Get("points").String()); p > 0 {
		points = p
	}
	if p := gconv.Int(r.Get("amount").String()); p > 0 {
		points = p
	}
	if p := gconv.Int(r.Get("rewardAmount").String()); p > 0 {
		points = p
	}
	vipMinutes := gconv.Int(settings["ad_watch_reward_vip_minutes"])
	if vipMinutes <= 0 {
		// 兼容旧配置：按天
		vipMinutes = gconv.Int(settings["ad_watch_reward_vip_days"]) * 1440
	}
	noadMinutes := gconv.Int(settings["ad_watch_reward_noad_minutes"])
	if points <= 0 && vipMinutes <= 0 && noadMinutes <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "reward disabled", "isValid": false})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "db unavailable", "isValid": false})
		return
	}
	prefix := config.GetInstance().Database.Prefix

	user, err := db.Model(prefix+"user").Where("user_id", userID).One()
	if err != nil || user == nil || user.IsEmpty() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "user not found", "isValid": false})
		return
	}

	now := time.Now()
	watchDate := gconv.Int(now.Format("20060102"))

	// replay/dedup
	if rec, _ := db.Model(prefix+"idsapp_watch_reward_ad_logs").Where("uuid", transID).Where("watch_date", watchDate).One(); rec != nil && !rec.IsEmpty() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "isValid": true, "data": g.Map{"dedup": true}})
		return
	}

	dailyLimit := gconv.Int(settings["ad_watch_reward_times"])
	if dailyLimit > 0 {
		cnt, _ := db.Model(prefix+"idsapp_watch_reward_ad_logs").Where("user_id", userID).Where("watch_date", watchDate).Count()
		if cnt >= dailyLimit {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "daily limit reached", "isValid": false})
			return
		}
	}

	_, err = db.Model(prefix + "idsapp_watch_reward_ad_logs").Data(g.Map{
		"user_id":     userID,
		"uuid":        transID,
		"watch_date":  watchDate,
		"create_time": now.Unix(),
	}).Insert()
	if err != nil {
		// likely dedup race
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "isValid": true, "data": g.Map{"dedup": true}})
		return
	}

	vipMinutes = gconv.Int(settings["ad_watch_reward_vip_minutes"])
	if vipMinutes <= 0 {
		vipMinutes = gconv.Int(settings["ad_watch_reward_vip_days"]) * 1440
	}
	noadMinutes = gconv.Int(settings["ad_watch_reward_noad_minutes"])
	update := g.Map{}
	resp := g.Map{"user_id": userID, "trans_id": transID}
	if points > 0 {
		_, _ = db.Model(prefix+"user").Where("user_id", userID).Increment("user_points", points)
		resp["points"] = points
	}

	if vipMinutes > 0 {
		endTime := gconv.Int64(user["user_end_time"])
		if endTime < now.Unix() {
			endTime = now.Unix()
		}
		endTime += int64(vipMinutes) * 60
		update["user_end_time"] = endTime
		// 若当前不是会员组，默认提升到 group_id=2（常见VIP组）；不存在时也仅影响组标识
		if gconv.Int(user["group_id"]) <= 1 {
			update["group_id"] = 2
		}
		resp["vip_minutes"] = vipMinutes
		resp["user_end_time"] = endTime
	}

	if noadMinutes > 0 {
		noadEnd := gconv.Int64(user["user_noad_end_time"])
		if noadEnd < now.Unix() {
			noadEnd = now.Unix()
		}
		noadEnd += int64(noadMinutes) * 60
		update["user_noad_end_time"] = noadEnd
		resp["noad_minutes"] = noadMinutes
		resp["user_noad_end_time"] = noadEnd
	}

	if len(update) > 0 {
		_, _ = db.Model(prefix+"user").Where("user_id", userID).Data(update).Update()
	}

	// 观看激励广告成功后，自动推进观看广告相关任务进度
	if rows, err := db.Model(prefix+"task").Where("task_status", 1).WhereLike("task_action", "watch_ad%").All(); err == nil {
		today := now.Format("2006-01-02")
		for _, task := range rows {
			taskID := gconv.Int(task["task_id"])
			action := gconv.String(task["task_action"])
			taskType := gconv.Int(task["task_type"])
			date := today
			if taskType != 1 { date = "2000-01-01" }
			log, _ := db.Model(prefix+"task_log").Where("user_id", userID).Where("task_id", taskID).Where("log_date", date).One()
			if log == nil {
				_, _ = db.Model(prefix+"task_log").Data(g.Map{"user_id": userID, "task_id": taskID, "task_action": action, "log_date": date, "log_progress": 0, "log_target": gconv.Int(task["task_target"]), "log_status": 0, "log_points": 0, "log_time": now.Unix()}).Insert()
				log, _ = db.Model(prefix+"task_log").Where("user_id", userID).Where("task_id", taskID).Where("log_date", date).One()
			}
			if log == nil || gconv.Int(log["log_status"]) > 0 { continue }
			progress := gconv.Int(log["log_progress"]) + 1
			target := gconv.Int(task["task_target"])
			if target <= 0 { target = 1 }
			if progress > target { progress = target }
			status := 0
			if progress >= target { status = 1 }
			_, _ = db.Model(prefix+"task_log").Where("log_id", log["log_id"]).Data(g.Map{"log_progress": progress, "log_status": status}).Update()
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "isValid": true, "data": resp})
}

// AdvertEventReport POST /api/v1/advert/event
// 记录广告事件回调（曝光/点击/关闭/失败/跳过等），用于前后端联调与统计。
func (c *AppApiController) AdvertEventReport(r *ghttp.Request) {
	event := strings.TrimSpace(r.Get("event").String())
	if event == "" {
		event = strings.TrimSpace(r.Get("type").String())
	}
	adType := strings.TrimSpace(r.Get("ad_type").String())
	sdk := strings.TrimSpace(r.Get("sdk").String())
	slot := strings.TrimSpace(r.Get("slot").String())
	scene := strings.TrimSpace(r.Get("scene").String())
	transID := strings.TrimSpace(r.Get("trans_id").String())
	errMsg := strings.TrimSpace(r.Get("error").String())
	userID := gconv.Int(r.Get("user_id").Int())
	if userID <= 0 {
		// best-effort from token-bound context is not available here; keep 0
		userID = 0
	}
	if len(event) > 50 {
		event = event[:50]
	}
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	if len(transID) > 100 {
		transID = transID[:100]
	}

	// best-effort persist; table may not exist in old installs
	if db, err := service.GetDB(); err == nil && db != nil {
		prefix := config.GetInstance().Database.Prefix
		ctx := context.Background()
		_, _ = db.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+prefix+`idsapp_ad_event_logs (
  id bigint NOT NULL AUTO_INCREMENT,
  user_id int NOT NULL DEFAULT 0,
  event varchar(50) NOT NULL DEFAULT '',
  ad_type varchar(50) NOT NULL DEFAULT '',
  sdk varchar(30) NOT NULL DEFAULT '',
  slot varchar(100) NOT NULL DEFAULT '',
  scene varchar(100) NOT NULL DEFAULT '',
  trans_id varchar(100) NOT NULL DEFAULT '',
  error_msg varchar(500) NOT NULL DEFAULT '',
  create_time int NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_user_time (user_id, create_time),
  KEY idx_event_time (event, create_time)
)`)
		_, _ = db.Model(prefix+"idsapp_ad_event_logs").Data(g.Map{
			"user_id":     userID,
			"event":       event,
			"ad_type":     adType,
			"sdk":         sdk,
			"slot":        slot,
			"scene":       scene,
			"trans_id":    transID,
			"error_msg":   errMsg,
			"create_time": time.Now().Unix(),
		}).Insert()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"event": event}})
}
