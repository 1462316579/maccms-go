package controller

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// vodListFields defines the fields returned by vod list APIs.
const vodListFields = "vod_id,vod_name,vod_sub,vod_en,vod_pic,vod_actor,vod_hits,vod_hits_day,vod_hits_week,vod_hits_month,vod_time,vod_remarks,vod_score,vod_area,vod_year,vod_class,vod_lang,vod_state,vod_blurb,vod_isend,type_id,type_id_1"

// buildVodListItem builds a vod map from a database record for list responses.
func buildVodListItem(record gdb.Record) g.Map {
	return g.Map{
		"vod_id":         record["vod_id"],
		"vod_name":       record["vod_name"],
		"vod_sub":        record["vod_sub"],
		"vod_en":         record["vod_en"],
		"vod_pic":        record["vod_pic"],
		"vod_actor":      record["vod_actor"],
		"vod_hits":       record["vod_hits"],
		"vod_hits_day":   record["vod_hits_day"],
		"vod_hits_week":  record["vod_hits_week"],
		"vod_hits_month": record["vod_hits_month"],
		"vod_time":       utils.FormatTime(record["vod_time"].Int64()),
		"vod_remarks":    record["vod_remarks"],
		"vod_score":      record["vod_score"],
		"vod_area":       record["vod_area"],
		"vod_year":       record["vod_year"],
		"vod_class":      record["vod_class"],
		"vod_lang":       record["vod_lang"],
		"vod_state":      record["vod_state"],
		"vod_blurb":      record["vod_blurb"],
		"vod_isend":      record["vod_isend"],
		"type_id":        record["type_id"],
		"type_id_1":      record["type_id_1"],
	}
}

// parsePlayList parses vod_play_from/vod_play_url (or vod_down_from/vod_down_url)
// into a structured source list.
// Format: sources separated by $$$, episodes separated by #, name$url per episode.
func parsePlayList(playFrom, playUrl string) []g.Map {
	playList := make([]g.Map, 0)
	if playFrom == "" {
		return playList
	}

	froms := strings.Split(playFrom, "$$$")
	urls := strings.Split(playUrl, "$$$")

	for i, from := range froms {
		url := ""
		if i < len(urls) {
			url = urls[i]
		}

		episodes := make([]g.Map, 0)
		if url != "" {
			eps := strings.Split(url, "#")
			for _, ep := range eps {
				if ep == "" {
					continue
				}
				parts := strings.SplitN(ep, "$", 2)
				epName := parts[0]
				epUrl := ""
				if len(parts) >= 2 {
					epUrl = parts[1]
				}
				episodes = append(episodes, g.Map{
					"name": epName,
					"url":  epUrl,
				})
			}
		}

		playList = append(playList, g.Map{
			"from":     from,
			"url":      url,
			"episodes": episodes,
		})
	}

	// Filter by player config: keep only players that exist and are enabled.
	playerConfig := loadPlayerConfigMap()
	if len(playerConfig) > 0 {
		filteredList := make([]g.Map, 0)
		for _, item := range playList {
			from := fmt.Sprint(item["from"])
			cfg, exists := playerConfig[from]
			if exists && fmt.Sprint(cfg["status"]) == "1" {
				filteredList = append(filteredList, item)
			}
		}
		if len(filteredList) > 0 {
			return filteredList
		}
	}

	return playList
}

// ApiVodGetList returns a paginated list of videos with filtering.
func (c *ApiController) ApiVodGetList(r *ghttp.Request) {
	offset := r.Get("offset").Int()
	if offset < 0 {
		offset = 0
	}
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeID := r.Get("type_id").Int()
	vodName := r.Get("vod_name").String()
	vodArea := r.Get("vod_area").String()
	vodYear := r.Get("vod_year").String()
	vodLang := r.Get("vod_lang").String()
	vodClass := r.Get("vod_class").String()
	vodActor := r.Get("vod_actor").String()
	vodLevel := r.Get("vod_level").String()
	vodState := r.Get("vod_state").String()
	vodIsend := r.Get("vod_isend").Int()
	vodTag := r.Get("vod_tag").String()
	vodLetter := r.Get("vod_letter").String()
	orderby := r.Get("orderby").String()

	rows := make([]g.Map, 0)
	total := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).Fields(vodListFields).Where("vod_status", 1)

			if typeID > 0 {
				model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
			}
			if vodName != "" {
				model = model.WhereLike("vod_name", "%"+vodName+"%")
			}
			if vodArea != "" {
				model = model.Where("vod_area", vodArea)
			}
			if vodYear != "" {
				model = model.Where("vod_year", vodYear)
			}
			if vodLang != "" {
				model = model.Where("vod_lang", vodLang)
			}
			if vodClass != "" {
				model = model.WhereLike("vod_class", "%"+vodClass+"%")
			}
			if vodActor != "" {
				model = model.WhereLike("vod_actor", "%"+vodActor+"%")
			}
			if vodLevel != "" {
				model = model.WhereIn("vod_level", strings.Split(vodLevel, ","))
			}
			if vodState != "" {
				model = model.Where("vod_state", vodState)
			}
			if vodIsend > 0 {
				model = model.Where("vod_isend", vodIsend)
			}
			if vodTag != "" {
				model = model.WhereLike("vod_tag", "%"+vodTag+"%")
			}
			if vodLetter != "" {
				model = model.Where("vod_letter", vodLetter)
			}

			total, _ = model.Count()

			orderStr := "vod_time DESC"
			if orderby != "" {
				validOrders := map[string]string{
					"time":       "vod_time DESC",
					"hits":       "vod_hits DESC",
					"hits_day":   "vod_hits_day DESC",
					"hits_week":  "vod_hits_week DESC",
					"hits_month": "vod_hits_month DESC",
					"score":      "vod_score DESC",
					"up":         "vod_up DESC",
					"down":       "vod_down DESC",
				}
				if order, ok := validOrders[orderby]; ok {
					orderStr = order
				}
			}

			records, err := model.Order(orderStr).Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"offset": offset,
		"limit":  limit,
		"total":  total,
		"rows":   rows,
	}})
}

// ApiVodGetDetail returns full detail of a single video.
func (c *ApiController) ApiVodGetDetail(r *ghttp.Request) {
	vodID := r.Get("vod_id").Int()
	if vodID <= 0 {
		vodID = r.Get("id").Int()
	}
	if vodID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	info := g.Map{}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			record, err := db.Model(tableName).Where("vod_id", vodID).One()
			if err == nil && record != nil {
				info = g.Map{}
				for k, v := range record {
					info[k] = v
				}
				info["vod_time"] = utils.FormatTime(record["vod_time"].Int64())

				info["vod_play_list"] = parsePlayList(record["vod_play_from"].String(), record["vod_play_url"].String())
				info["vod_down_list"] = parsePlayList(record["vod_down_from"].String(), record["vod_down_url"].String())
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": info})
}

// ApiVodGetBanner returns banner recommended videos.
func (c *ApiController) ApiVodGetBanner(r *ghttp.Request) {
	num := r.Get("num").Int()
	if num <= 0 {
		num = 5
	}
	start := r.Get("start").Int()
	if start < 0 {
		start = 0
	}
	level := r.Get("level").String()
	if level == "" {
		level = "9"
	}

	rows := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			records, err := db.Model(tableName).
				Fields(vodListFields).
				Where("vod_status", 1).
				WhereIn("vod_level", strings.Split(level, ",")).
				OrderDesc("vod_time").
				Offset(start).
				Limit(num).
				All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
				rand.Shuffle(len(rows), func(i, j int) {
					rows[i], rows[j] = rows[j], rows[i]
				})
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetHot returns hot recommended videos.
func (c *ApiController) ApiVodGetHot(r *ghttp.Request) {
	num := r.Get("num").Int()
	if num <= 0 {
		num = 6
	}
	typeID := r.Get("type_id").Int()
	start := r.Get("start").Int()
	if start < 0 {
		start = 0
	}
	level := r.Get("level").String()
	by := r.Get("by").String()
	if by == "" {
		by = "hits_month"
	}

	validBy := map[string]bool{
		"hits": true, "hits_day": true, "hits_week": true,
		"hits_month": true, "score": true, "time": true,
	}
	if !validBy[by] {
		by = "hits_month"
	}

	rows := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).
				Fields(vodListFields).
				Where("vod_status", 1)

			if typeID > 0 {
				model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
			}
			if level != "" {
				model = model.WhereIn("vod_level", strings.Split(level, ","))
			}

			records, err := model.Order("vod_" + by + " DESC").Offset(start).Limit(num).All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetRank returns ranking videos (same logic as get_hot).
func (c *ApiController) ApiVodGetRank(r *ghttp.Request) {
	num := r.Get("num").Int()
	if num <= 0 {
		num = 10
	}
	typeID := r.Get("type_id").Int()
	start := r.Get("start").Int()
	if start < 0 {
		start = 0
	}
	by := r.Get("by").String()
	if by == "" {
		by = "hits_month"
	}

	validBy := map[string]bool{
		"hits": true, "hits_day": true, "hits_week": true,
		"hits_month": true, "score": true, "time": true,
	}
	if !validBy[by] {
		by = "hits_month"
	}

	rows := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).
				Fields(vodListFields).
				Where("vod_status", 1)

			if typeID > 0 {
				model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
			}

			records, err := model.Order("vod_" + by + " DESC").Offset(start).Limit(num).All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetLatestByType returns the latest videos for a given type.
func (c *ApiController) ApiVodGetLatestByType(r *ghttp.Request) {
	typeID := r.Get("type_id").Int()
	if typeID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	num := r.Get("num").Int()
	if num <= 0 {
		num = 24
	}
	start := r.Get("start").Int()
	if start < 0 {
		start = 0
	}

	rows := make([]g.Map, 0)
	total := 0
	todayNewCount := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).
				Fields(vodListFields).
				Where("vod_status", 1).
				Where("type_id", typeID)

			total, _ = model.Count()

			now := time.Now()
			todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
			todayNewCount, _ = db.Model(tableName).
				Where("vod_status", 1).
				Where("type_id", typeID).
				Where("vod_time >= ?", todayStart).
				Count()

			records, err := model.OrderDesc("vod_time").Offset(start).Limit(num).All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total":           total,
		"today_new_count": todayNewCount,
		"rows":            rows,
	}})
}

// ApiVodUpdateHits updates or retrieves hit counts for a video.
func (c *ApiController) ApiVodUpdateHits(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	updateType := r.Get("type").String()

	emptyData := g.Map{"hits": 0, "hits_day": 0, "hits_week": 0, "hits_month": 0}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "vod"

	record, err := db.Model(tableName).Where("vod_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "记录不存在"})
		return
	}

	hits := record["vod_hits"].Int()
	hitsDay := record["vod_hits_day"].Int()
	hitsWeek := record["vod_hits_week"].Int()
	hitsMonth := record["vod_hits_month"].Int()
	timeHits := record["vod_time_hits"].Int64()

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := todayStart - int64((weekday-1)*86400)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Unix()

	if updateType == "update" {
		if timeHits < todayStart {
			hitsDay = 0
		}
		if timeHits < weekStart {
			hitsWeek = 0
		}
		if timeHits < monthStart {
			hitsMonth = 0
		}

		hits++
		hitsDay++
		hitsWeek++
		hitsMonth++

		_, _ = db.Model(tableName).Where("vod_id", id).Data(g.Map{
			"vod_hits":       hits,
			"vod_hits_day":   hitsDay,
			"vod_hits_week":  hitsWeek,
			"vod_hits_month": hitsMonth,
			"vod_time_hits":  now.Unix(),
		}).Update()
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"hits":       hits,
		"hits_day":   hitsDay,
		"hits_week":  hitsWeek,
		"hits_month": hitsMonth,
	}})
}

// ApiVodDigg increments up or down count for a video.
func (c *ApiController) ApiVodDigg(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	diggType := r.Get("type").String()

	emptyData := g.Map{"up": 0, "down": 0}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "vod"

	record, err := db.Model(tableName).Where("vod_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "记录不存在"})
		return
	}

	up := record["vod_up"].Int()
	down := record["vod_down"].Int()

	if diggType == "up" {
		up++
		_, _ = db.Model(tableName).Where("vod_id", id).Data(g.Map{"vod_up": up}).Update()
	} else if diggType == "down" {
		down++
		_, _ = db.Model(tableName).Where("vod_id", id).Data(g.Map{"vod_down": down}).Update()
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"up":   up,
		"down": down,
	}})
}

// ApiVodUpdateScore updates the score for a video.
func (c *ApiController) ApiVodUpdateScore(r *ghttp.Request) {
	id := r.Get("id").Int()
	score := r.Get("score").Int()
	if id <= 0 || score < 1 || score > 10 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	emptyData := g.Map{"score": 0, "score_num": 0, "score_all": 0}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": emptyData})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "vod"

	record, err := db.Model(tableName).Where("vod_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "记录不存在"})
		return
	}

	scoreNum := record["vod_score_num"].Int() + 1
	scoreAll := record["vod_score_all"].Int() + score
	avgScore := float64(scoreAll) / float64(scoreNum)

	_, _ = db.Model(tableName).Where("vod_id", id).Data(g.Map{
		"vod_score":     avgScore,
		"vod_score_num": scoreNum,
		"vod_score_all": scoreAll,
	}).Update()

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"score":     avgScore,
		"score_num": scoreNum,
		"score_all": scoreAll,
	}})
}

// ApiVodSuggest returns search suggestions for a keyword.
func (c *ApiController) ApiVodSuggest(r *ghttp.Request) {
	wd := r.Get("wd").String()
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	rows := make([]g.Map, 0)

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			records, err := db.Model(tableName).
				Fields(vodListFields).
				Where("vod_status", 1).
				WhereLike("vod_name", "%"+wd+"%").
				OrderDesc("vod_hits").
				Limit(limit).
				All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, buildVodListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetPlayInfo returns play source list and current episode for a video.
func (c *ApiController) ApiVodGetPlayInfo(r *ghttp.Request) {
	id := r.Get("id").Int()
	sid := r.Get("sid").Int()
	if sid <= 0 {
		sid = 1
	}
	nid := r.Get("nid").Int()
	if nid <= 0 {
		nid = 1
	}

	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	result := g.Map{
		"play_list":    make([]g.Map, 0),
		"current_sid":  sid,
		"current_nid":  nid,
		"current_url":  "",
		"current_name": "",
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			record, err := db.Model(tableName).Where("vod_id", id).One()
			if err == nil && record != nil {
				playList := parsePlayList(record["vod_play_from"].String(), record["vod_play_url"].String())
				result["play_list"] = playList
				result["players"] = loadPlayerConfigMap()

				if sid > 0 && sid <= len(playList) {
					source := playList[sid-1]
					from := fmt.Sprint(source["from"])
					result["from"] = from
					if pc, ok := loadPlayerConfigMap()[from]; ok {
						result["player"] = pc
						result["parse"] = pc["parse"]
						result["ps"] = pc["ps"]
					}
					if episodes, ok := source["episodes"].([]g.Map); ok {
						if nid > 0 && nid <= len(episodes) {
							ep := episodes[nid-1]
							result["current_url"] = ep["url"]
							result["current_name"] = ep["name"]
						}
					}
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiVodGetDownInfo returns download source list and current episode for a video.
func (c *ApiController) ApiVodGetDownInfo(r *ghttp.Request) {
	id := r.Get("id").Int()
	sid := r.Get("sid").Int()
	if sid <= 0 {
		sid = 1
	}
	nid := r.Get("nid").Int()
	if nid <= 0 {
		nid = 1
	}

	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	result := g.Map{
		"down_list":    make([]g.Map, 0),
		"current_sid":  sid,
		"current_nid":  nid,
		"current_url":  "",
		"current_name": "",
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			record, err := db.Model(tableName).Where("vod_id", id).One()
			if err == nil && record != nil {
				downList := parsePlayList(record["vod_down_from"].String(), record["vod_down_url"].String())
				result["down_list"] = downList

				if sid > 0 && sid <= len(downList) {
					source := downList[sid-1]
					if episodes, ok := source["episodes"].([]g.Map); ok {
						if nid > 0 && nid <= len(episodes) {
							ep := episodes[nid-1]
							result["current_url"] = ep["url"]
							result["current_name"] = ep["name"]
						}
					}
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiVodGetYear returns distinct vod_year values filtered by type_id_1.
func (c *ApiController) ApiVodGetYear(r *ghttp.Request) {
	typeID1 := r.Get("type_id_1").Int()

	rows := make([]string, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).Fields("DISTINCT vod_year").Where("vod_status", 1).Where("vod_year <> ''")
			if typeID1 > 0 {
				model = model.Where("type_id_1", typeID1)
			}

			records, err := model.OrderDesc("vod_year").All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, record["vod_year"].String())
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetClass returns distinct vod_class values filtered by type_id_1.
func (c *ApiController) ApiVodGetClass(r *ghttp.Request) {
	typeID1 := r.Get("type_id_1").Int()

	rows := make([]string, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).Fields("DISTINCT vod_class").Where("vod_status", 1).Where("vod_class <> ''")
			if typeID1 > 0 {
				model = model.Where("type_id_1", typeID1)
			}

			records, err := model.OrderAsc("vod_class").All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, record["vod_class"].String())
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiVodGetArea returns distinct vod_area values filtered by type_id_1.
func (c *ApiController) ApiVodGetArea(r *ghttp.Request) {
	typeID1 := r.Get("type_id_1").Int()

	rows := make([]string, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).Fields("DISTINCT vod_area").Where("vod_status", 1).Where("vod_area <> ''")
			if typeID1 > 0 {
				model = model.Where("type_id_1", typeID1)
			}

			records, err := model.OrderAsc("vod_area").All()
			if err == nil {
				for _, record := range records {
					rows = append(rows, record["vod_area"].String())
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}
