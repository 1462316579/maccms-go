package controller

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// decodeParsedSourceList restores the "#" separators that ParseSourceList turns
// into newlines for textarea display, so decodeSourceList can decode each
// chapter/play URL before it is returned by the API.
func decodeParsedSourceList(list []map[string]string) []map[string]string {
	for i := range list {
		list[i]["url"] = strings.ReplaceAll(list[i]["url"], "\n", "#")
	}
	return decodeSourceList(list)
}

// buildArtPlayList reads novel/player source groups from a record. It prefers
// the new art_play_* columns and falls back to legacy art_chapter_* data.
func buildArtPlayList(record gdb.Record) []map[string]string {
	from := record["art_play_from"].String()
	url := record["art_play_url"].String()
	server := record["art_play_server"].String()
	note := record["art_play_note"].String()
	if trimmed := strings.TrimSpace(from); trimmed == "" || trimmed == "[]" {
		from = record["art_chapter_from"].String()
		url = record["art_chapter_url"].String()
		server = ""
		note = record["art_chapter_note"].String()
	}
	if trimmed := strings.TrimSpace(from); trimmed == "" || strings.HasPrefix(trimmed, "[") {
		return decodeParsedSourceList(ParseSourceList(from))
	}
	return decodeParsedSourceList(ParseSourceListLegacy(from, url, server, note))
}

func enrichArtPlaySources(db gdb.DB, cfgPrefix string, list []map[string]string) []map[string]string {
	if db == nil || len(list) == 0 {
		return list
	}
	cache := map[string]map[string]string{}
	for i := range list {
		from := strings.TrimSpace(list[i]["from"])
		if from == "" {
			continue
		}
		meta, ok := cache[from]
		if !ok {
			meta = map[string]string{"ps": "0", "parse": ""}
			rec, err := db.Model(cfgPrefix + "artsource").Where("`from`", from).Fields("ps,parse").One()
			if err == nil && rec != nil {
				meta["ps"] = rec["ps"].String()
				meta["parse"] = rec["parse"].String()
			}
			cache[from] = meta
		}
		list[i]["ps"] = meta["ps"]
		list[i]["parse"] = meta["parse"]
	}
	return list
}

// ApiArtGetList 小说列表
func (c *ApiController) ApiArtGetList(r *ghttp.Request) {
	offset := r.Get("offset").Int()
	limit := r.Get("limit").Int()
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeID := r.Get("type_id").Int()
	name := r.Get("name").String()
	sub := r.Get("sub").String()
	blurb := r.Get("blurb").String()
	title := r.Get("title").String()
	content := r.Get("content").String()
	class := r.Get("class").String()
	tag := r.Get("tag").String()
	level := r.Get("level").Int()
	letter := r.Get("letter").String()
	status := r.Get("status").Int()
	orderby := r.Get("orderby").String()
	timeStart := r.Get("time_start").Int()
	timeEnd := r.Get("time_end").Int()

	if status == 0 {
		status = 1
	}

	result := g.Map{
		"offset": offset,
		"limit":  limit,
		"total":  0,
		"rows":   make([]g.Map, 0),
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			model := db.Model(tableName).Where("art_status", status)

			if typeID > 0 {
				model = model.Where("type_id|type_id_1", typeID)
			}
			if name != "" {
				model = model.WhereLike("art_name", "%"+name+"%")
			}
			if sub != "" {
				model = model.WhereLike("art_sub", "%"+sub+"%")
			}
			if blurb != "" {
				model = model.WhereLike("art_blurb", "%"+blurb+"%")
			}
			if title != "" {
				model = model.WhereLike("art_title", "%"+title+"%")
			}
			if content != "" {
				model = model.WhereLike("art_content", "%"+content+"%")
			}
			if class != "" {
				model = model.WhereLike("art_class", "%"+class+"%")
			}
			if tag != "" {
				model = model.WhereLike("art_tag", "%"+tag+"%")
			}
			if level > 0 {
				model = model.Where("art_level", level)
			}
			if letter != "" {
				model = model.Where("art_letter", letter)
			}
			if timeStart > 0 {
				model = model.Where("art_time >= ?", timeStart)
			}
			if timeEnd > 0 {
				model = model.Where("art_time <= ?", timeEnd)
			}

			total, _ := model.Count()
			result["total"] = total

			orderField, orderDir := parseArtOrderby(orderby)
			query := model
			if orderDir == "asc" {
				query = query.OrderAsc(orderField)
			} else {
				query = query.OrderDesc(orderField)
			}
			records, err := query.Limit(limit).Offset(offset).All()
			if err == nil {
				rows := make([]g.Map, 0, len(records))
				for _, record := range records {
					playList := enrichArtPlaySources(db, cfg.Database.Prefix, buildArtPlayList(record))
					rows = append(rows, g.Map{
						"art_id":           record["art_id"],
						"art_name":         record["art_name"],
						"art_sub":          record["art_sub"],
						"art_en":           record["art_en"],
						"art_pic":          record["art_pic"],
						"art_blurb":        record["art_blurb"],
						"art_time":         utils.FormatTime(record["art_time"].Int64()),
						"art_hits":         record["art_hits"],
						"art_points":       record["art_points"],
						"art_remarks":      record["art_remarks"],
						"art_author":       record["art_author"],
						"type_id":          record["type_id"],
						"art_play_list":    playList,
						"art_chapter_list": playList,
					})
				}
				result["rows"] = rows
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiArtGetDetail 小说详情
func (c *ApiController) ApiArtGetDetail(r *ghttp.Request) {
	artID := r.Get("art_id").Int()
	if artID <= 0 {
		artID = r.GetRouter("art_id").Int()
	}
	if artID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	info := g.Map{}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			record, err := db.Model(tableName).Where("art_id", artID).One()
			if err == nil && record != nil {
				info = g.Map{
					"art_id":         record["art_id"],
					"art_name":       record["art_name"],
					"art_sub":        record["art_sub"],
					"art_en":         record["art_en"],
					"art_author":     record["art_author"],
					"art_from":       record["art_from"],
					"art_tag":        record["art_tag"],
					"art_class":      record["art_class"],
					"art_pic":        record["art_pic"],
					"art_pic_thumb":  record["art_pic_thumb"],
					"art_pic_slide":  record["art_pic_slide"],
					"art_blurb":      record["art_blurb"],
					"art_remarks":    record["art_remarks"],
					"art_content":    record["art_content"],
					"art_title":      record["art_title"],
					"art_note":       record["art_note"],
					"art_level":      record["art_level"],
					"art_lock":       record["art_lock"],
					"art_letter":     record["art_letter"],
					"art_color":      record["art_color"],
					"art_jumpurl":    record["art_jumpurl"],
					"art_hits":       record["art_hits"],
					"art_hits_day":   record["art_hits_day"],
					"art_hits_week":  record["art_hits_week"],
					"art_hits_month": record["art_hits_month"],
					"art_up":         record["art_up"],
					"art_down":       record["art_down"],
					"art_score":      record["art_score"],
					"art_score_all":  record["art_score_all"],
					"art_score_num":  record["art_score_num"],
					"art_points":     record["art_points"],
					"type_id":        record["type_id"],
					"type_id_1":      record["type_id_1"],
					"art_time":       utils.FormatTime(record["art_time"].Int64()),
					"art_time_add":   utils.FormatTime(record["art_time_add"].Int64()),
				}

				playList := enrichArtPlaySources(db, cfg.Database.Prefix, buildArtPlayList(record))
				info["art_play_list"] = playList
				info["art_chapter_list"] = playList

				prevRecord, _ := db.Model(tableName).Where("art_id < ?", artID).Where("art_status", 1).OrderDesc("art_id").Limit(1).One()
				if prevRecord != nil {
					info["art_prev"] = g.Map{
						"art_id":   prevRecord["art_id"],
						"art_name": prevRecord["art_name"],
					}
				} else {
					info["art_prev"] = g.Map{}
				}

				nextRecord, _ := db.Model(tableName).Where("art_id > ?", artID).Where("art_status", 1).OrderAsc("art_id").Limit(1).One()
				if nextRecord != nil {
					info["art_next"] = g.Map{
						"art_id":   nextRecord["art_id"],
						"art_name": nextRecord["art_name"],
					}
				} else {
					info["art_next"] = g.Map{}
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": info})
}

// ApiArtGetHot 热门小说
func (c *ApiController) ApiArtGetHot(r *ghttp.Request) {
	num := r.Get("num").Int()
	typeID := r.Get("type_id").Int()
	start := r.Get("start").Int()
	by := r.Get("by").String()

	if num <= 0 {
		num = 6
	}
	if start < 0 {
		start = 0
	}

	byMap := map[string]string{
		"hits":       "art_hits",
		"hits_day":   "art_hits_day",
		"hits_week":  "art_hits_week",
		"hits_month": "art_hits_month",
		"time":       "art_time",
	}
	orderCol := byMap[by]
	if orderCol == "" {
		orderCol = "art_time"
	}

	result := g.Map{
		"total": num,
		"rows":  make([]g.Map, 0),
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			model := db.Model(tableName).Where("art_status", 1)
			if typeID > 0 {
				model = model.Where("type_id|type_id_1", typeID)
			}

			records, err := model.OrderDesc(orderCol).Limit(num).Offset(start).All()
			if err == nil {
				rows := make([]g.Map, 0, len(records))
				for _, record := range records {
					playList := enrichArtPlaySources(db, cfg.Database.Prefix, buildArtPlayList(record))
					rows = append(rows, g.Map{
						"art_id":           record["art_id"],
						"art_name":         record["art_name"],
						"art_sub":          record["art_sub"],
						"art_en":           record["art_en"],
						"art_pic":          record["art_pic"],
						"art_blurb":        record["art_blurb"],
						"art_time":         utils.FormatTime(record["art_time"].Int64()),
						"art_hits":         record["art_hits"],
						"art_points":       record["art_points"],
						"art_remarks":      record["art_remarks"],
						"art_author":       record["art_author"],
						"type_id":          record["type_id"],
						"art_play_list":    playList,
						"art_chapter_list": playList,
					})
				}
				result["rows"] = rows
				result["total"] = len(rows)
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiArtGetLatest 最新小说
func (c *ApiController) ApiArtGetLatest(r *ghttp.Request) {
	num := r.Get("num").Int()
	typeID := r.Get("type_id").Int()
	start := r.Get("start").Int()

	if num <= 0 {
		num = 24
	}
	if start < 0 {
		start = 0
	}

	result := g.Map{
		"total": num,
		"rows":  make([]g.Map, 0),
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			model := db.Model(tableName).Where("art_status", 1)
			if typeID > 0 {
				model = model.Where("type_id|type_id_1", typeID)
			}

			records, err := model.OrderDesc("art_time").Limit(num).Offset(start).All()
			if err == nil {
				rows := make([]g.Map, 0, len(records))
				for _, record := range records {
					playList := enrichArtPlaySources(db, cfg.Database.Prefix, buildArtPlayList(record))
					rows = append(rows, g.Map{
						"art_id":           record["art_id"],
						"art_name":         record["art_name"],
						"art_sub":          record["art_sub"],
						"art_en":           record["art_en"],
						"art_pic":          record["art_pic"],
						"art_blurb":        record["art_blurb"],
						"art_time":         utils.FormatTime(record["art_time"].Int64()),
						"art_hits":         record["art_hits"],
						"art_points":       record["art_points"],
						"art_remarks":      record["art_remarks"],
						"art_author":       record["art_author"],
						"type_id":          record["type_id"],
						"art_play_list":    playList,
						"art_chapter_list": playList,
					})
				}
				result["rows"] = rows
				result["total"] = len(rows)
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiArtSuggest 搜索建议
func (c *ApiController) ApiArtSuggest(r *ghttp.Request) {
	wd := strings.TrimSpace(r.Get("wd").String())
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	result := g.Map{
		"total": 0,
		"rows":  make([]g.Map, 0),
	}

	if wd == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			records, err := db.Model(tableName).
				Where("art_status", 1).
				WhereLike("art_name", "%"+wd+"%").
				OrderDesc("art_hits").
				Limit(limit).
				All()
			if err == nil {
				rows := make([]g.Map, 0, len(records))
				for _, record := range records {
					rows = append(rows, g.Map{
						"art_id":   record["art_id"],
						"art_name": record["art_name"],
						"art_pic":  record["art_pic"],
						"type_id":  record["type_id"],
					})
				}
				result["rows"] = rows
				result["total"] = len(rows)
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiArtDigg 顶踩
func (c *ApiController) ApiArtDigg(r *ghttp.Request) {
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
	tableName := cfg.Database.Prefix + "art"

	record, err := db.Model(tableName).Where("art_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "小说不存在"})
		return
	}

	up := record["art_up"].Int()
	down := record["art_down"].Int()

	if diggType == "up" {
		up++
		_, _ = db.Model(tableName).Where("art_id", id).Data(g.Map{"art_up": up}).Update()
	} else if diggType == "down" {
		down++
		_, _ = db.Model(tableName).Where("art_id", id).Data(g.Map{"art_down": down}).Update()
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"up":   up,
		"down": down,
	}})
}

// ApiArtUpdateHits 更新点击数
func (c *ApiController) ApiArtUpdateHits(r *ghttp.Request) {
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
	tableName := cfg.Database.Prefix + "art"

	record, err := db.Model(tableName).Where("art_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "小说不存在"})
		return
	}

	hits := record["art_hits"].Int()
	hitsDay := record["art_hits_day"].Int()
	hitsWeek := record["art_hits_week"].Int()
	hitsMonth := record["art_hits_month"].Int()
	timeHits := record["art_time_hits"].Int64()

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

		_, _ = db.Model(tableName).Where("art_id", id).Data(g.Map{
			"art_hits":       hits,
			"art_hits_day":   hitsDay,
			"art_hits_week":  hitsWeek,
			"art_hits_month": hitsMonth,
			"art_time_hits":  now.Unix(),
		}).Update()
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"hits":       hits,
		"hits_day":   hitsDay,
		"hits_week":  hitsWeek,
		"hits_month": hitsMonth,
	}})
}

// ApiArtUpdateScore 评分
func (c *ApiController) ApiArtUpdateScore(r *ghttp.Request) {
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
	tableName := cfg.Database.Prefix + "art"

	record, err := db.Model(tableName).Where("art_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "小说不存在"})
		return
	}

	scoreNum := record["art_score_num"].Int() + 1
	scoreAll := record["art_score_all"].Int() + score
	avgScore := float64(scoreAll) / float64(scoreNum)

	_, _ = db.Model(tableName).Where("art_id", id).Data(g.Map{
		"art_score":     avgScore,
		"art_score_num": scoreNum,
		"art_score_all": scoreAll,
	}).Update()

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"score":     avgScore,
		"score_num": scoreNum,
		"score_all": scoreAll,
	}})
}

// parseArtOrderby 解析排序参数，防止SQL注入
func parseArtOrderby(orderby string) (string, string) {
	allowedFields := map[string]bool{
		"art_id":         true,
		"art_time":       true,
		"art_time_add":   true,
		"art_hits":       true,
		"art_hits_day":   true,
		"art_hits_week":  true,
		"art_hits_month": true,
		"art_up":         true,
		"art_down":       true,
		"art_score":      true,
		"art_score_all":  true,
		"art_score_num":  true,
		"art_level":      true,
	}

	field := "art_time"
	dir := "desc"

	orderby = strings.TrimSpace(orderby)
	if orderby == "" {
		return field, dir
	}

	parts := strings.Fields(orderby)
	if len(parts) >= 1 && allowedFields[parts[0]] {
		field = parts[0]
	}
	if len(parts) >= 2 {
		d := strings.ToLower(parts[1])
		if d == "asc" || d == "desc" {
			dir = d
		}
	}

	return field, dir
}
