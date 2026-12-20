package controller

import (
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// mangaListFields defines the fields returned by manga list APIs.
const mangaListFields = "manga_id,manga_name,manga_en,manga_pic,manga_remarks,manga_author,manga_actor,manga_director,manga_year,manga_area,manga_lang,manga_class,manga_time,manga_hits,manga_score,manga_level,manga_status"

// buildMangaListItem builds a manga map from a database record for list responses.
func buildMangaListItem(record gdb.Record) g.Map {
	return g.Map{
		"manga_id":       record["manga_id"],
		"manga_name":     record["manga_name"],
		"manga_en":       record["manga_en"],
		"manga_pic":      record["manga_pic"],
		"manga_remarks":  record["manga_remarks"],
		"manga_author":   record["manga_author"],
		"manga_actor":    record["manga_actor"],
		"manga_director": record["manga_director"],
		"manga_year":     record["manga_year"],
		"manga_area":     record["manga_area"],
		"manga_lang":     record["manga_lang"],
		"manga_class":    record["manga_class"],
		"manga_time":     utils.FormatTime(record["manga_time"].Int64()),
		"manga_hits":     record["manga_hits"],
		"manga_score":    record["manga_score"],
		"manga_level":    record["manga_level"],
		"manga_status":   record["manga_status"],
	}
}

// buildMangaChapterList parses manga chapter sources from JSON or legacy $$$
// fields, then decodes every URL for API consumers.
func buildMangaChapterList(record gdb.Record) []map[string]string {
	from := strings.TrimSpace(record["manga_chapter_from"].String())
	if from == "" || from == "[]" {
		return []map[string]string{}
	}
	if strings.HasPrefix(from, "[") {
		return decodeParsedSourceList(ParseSourceList(from))
	}
	// ParseSourceList also understands $$$-only from values; the legacy parser
	// additionally keeps the separate url/note columns for older records.
	return decodeParsedSourceList(ParseSourceListLegacy(from,
		record["manga_chapter_url"].String(), "", record["manga_chapter_note"].String()))
}

func enrichMangaChapterSources(db gdb.DB, cfgPrefix string, list []map[string]string) []map[string]string {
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
			rec, err := db.Model(cfgPrefix + "mangasource").Where("`from`", from).Fields("ps,parse").One()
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

// ApiMangaGetList returns a paginated list of manga with filtering.
func (c *ApiController) ApiMangaGetList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeID := r.Get("type").Int()
	wd := r.Get("wd").String()
	level := r.Get("level").Int()
	area := r.Get("area").String()
	order := r.Get("order").String()

	list := make([]g.Map, 0)
	total := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"

			model := db.Model(tableName).Fields(mangaListFields)

			if typeID > 0 {
				model = model.Where("type_id", typeID)
			}
			if level > 0 {
				model = model.Where("manga_level", level)
			}
			if area != "" {
				model = model.Where("manga_area", area)
			}
			if wd != "" {
				model = model.WhereLike("manga_name", "%"+wd+"%")
			}

			total, _ = model.Count()

			offset := (page - 1) * limit
			q := model
			switch order {
			case "hits", "hot":
				q = q.OrderDesc("manga_hits")
			case "score":
				q = q.OrderDesc("manga_score")
			default:
				q = q.OrderDesc("manga_time")
			}
			records, err := q.Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildMangaListItem(record))
				}
			}
		}
	}

	pageCount := 0
	if total > 0 && limit > 0 {
		pageCount = (total + limit - 1) / limit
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

// ApiMangaGetDetail returns full detail of a single manga.
func (c *ApiController) ApiMangaGetDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "manga"

	record, err := db.Model(tableName).Where("manga_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据不存在"})
		return
	}

	data := g.Map{}
	for k, v := range record {
		data[k] = v
	}
	data["manga_time"] = utils.FormatTime(record["manga_time"].Int64())
	data["manga_chapter_list"] = enrichMangaChapterSources(db, cfg.Database.Prefix, buildMangaChapterList(record))

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

// ApiMangaGetChapter returns the chapter source list of a single manga.
func (c *ApiController) ApiMangaGetChapter(r *ghttp.Request) {
	id := r.Get("id").Int()

	list := make([]g.Map, 0)

	if id > 0 && utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"

			record, err := db.Model(tableName).Where("manga_id", id).One()
			if err == nil && record != nil {
				for _, source := range enrichMangaChapterSources(db, cfg.Database.Prefix, buildMangaChapterList(record)) {
					list = append(list, g.Map{
						"sid":    source["sid"],
						"from":   source["from"],
						"url":    source["url"],
						"server": source["server"],
						"note":   source["note"],
						"ps":     source["ps"],
						"parse":  source["parse"],
					})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}

// ApiMangaGetHot returns hot manga (manga_level > 0).
func (c *ApiController) ApiMangaGetHot(r *ghttp.Request) {
	list := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"

			records, err := db.Model(tableName).
				Fields(mangaListFields).
				Where("manga_level > ?", 0).
				Order("manga_level DESC, manga_hits DESC").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildMangaListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}

// ApiMangaGetLatest returns the latest manga.
func (c *ApiController) ApiMangaGetLatest(r *ghttp.Request) {
	list := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"

			records, err := db.Model(tableName).
				Fields(mangaListFields).
				OrderDesc("manga_time").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildMangaListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}

// ApiMangaSuggest returns search suggestions for manga by name.
func (c *ApiController) ApiMangaSuggest(r *ghttp.Request) {
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"

			records, err := db.Model(tableName).
				Fields(mangaListFields).
				WhereLike("manga_name", "%"+wd+"%").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildMangaListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}
