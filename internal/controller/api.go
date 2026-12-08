package controller

import (
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/i18n"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type ApiController struct{}

func NewApiController() *ApiController {
	return &ApiController{}
}

func (c *ApiController) Stats(r *ghttp.Request) {
	data := g.Map{
		"vod_count":  0,
		"art_count":  0,
		"user_count": 0,
		"today_hits": 0,
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()

			vodCount, _ := db.Model(cfg.Database.Prefix + "vod").Count()
			data["vod_count"] = vodCount

			artCount, _ := db.Model(cfg.Database.Prefix + "art").Count()
			data["art_count"] = artCount

			userCount, _ := db.Model(cfg.Database.Prefix + "user").Count()
			data["user_count"] = userCount
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "data": data})
}

func (c *ApiController) Recent(r *ghttp.Request) {
	var list []g.Map

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			records, err := db.Model(cfg.Database.Prefix+"vod").
				Fields("vod_id", "vod_name", "vod_time").
				OrderDesc("vod_time").
				Limit(10).
				All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"id":   record["vod_id"],
						"name": record["vod_name"],
						"type": "视频",
						"time": utils.FormatTime(record["vod_time"].Int64()),
					})
				}
			}
		}
	}

	if list == nil {
		list = make([]g.Map, 0)
	}

	r.Response.WriteJson(g.Map{"code": 1, "data": list})
}

func (c *ApiController) ApiVodList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	data := g.Map{
		"list":  make([]g.Map, 0),
		"total": 0,
		"page":  page,
		"limit": limit,
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			count, _ := db.Model(tableName).Count()
			data["total"] = count

			offset := (page - 1) * limit
			records, err := db.Model(tableName).
				OrderDesc("vod_time").
				Limit(limit).
				Offset(offset).
				All()
			if err == nil {
				var list []g.Map
				for _, record := range records {
					item := g.Map{
						"id":          record["vod_id"],
						"name":        record["vod_name"],
						"type_id":     record["type_id"],
						"pic":         record["vod_pic"],
						"content":     record["vod_content"],
						"hits":        record["vod_hits"],
						"score":       record["vod_score"],
						"update_time": utils.FormatTime(record["vod_time"].Int64()),
					}
					if record["vod_play_from"] != nil {
						item["play_from"] = record["vod_play_from"]
					}
					list = append(list, item)
				}
				data["list"] = list
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "data": data})
}

func (c *ApiController) ApiVodDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		id = r.GetRouter("id").Int()
	}

	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	data := g.Map{}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			record, err := db.Model(tableName).Where("vod_id", id).One()
			if err == nil && record != nil {
				data = g.Map{
					"id":          record["vod_id"],
					"name":        record["vod_name"],
					"sub":         record["vod_sub"],
					"en":          record["vod_en"],
					"type_id":     record["type_id"],
					"pic":         record["vod_pic"],
					"pic_thumb":   record["vod_pic_thumb"],
					"content":     record["vod_content"],
					"hits":        record["vod_hits"],
					"score":       record["vod_score"],
					"director":    record["vod_director"],
					"actor":       record["vod_actor"],
					"update_time": utils.FormatTime(record["vod_time"].Int64()),
				}

				if record["vod_play_from"] != nil {
					playList := make([]g.Map, 0)
					if record["vod_play_from"].String() != "" {
						froms := splitString(record["vod_play_from"].String(), "$$$")
						urls := splitString(record["vod_play_url"].String(), "$$$")
						for i, from := range froms {
							url := ""
							if i < len(urls) {
								url = urls[i]
							}
							playList = append(playList, g.Map{
								"from": from,
								"url":  url,
							})
						}
					}
					data["play_list"] = playList
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "data": data})
}

func (c *ApiController) ApiArtList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	data := g.Map{
		"list":  make([]g.Map, 0),
		"total": 0,
		"page":  page,
		"limit": limit,
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"

			count, _ := db.Model(tableName).Count()
			data["total"] = count

			offset := (page - 1) * limit
			records, err := db.Model(tableName).
				OrderDesc("art_time").
				Limit(limit).
				Offset(offset).
				All()
			if err == nil {
				var list []g.Map
				for _, record := range records {
					list = append(list, g.Map{
						"id":          record["art_id"],
						"title":       record["art_title"],
						"type_id":     record["type_id"],
						"pic":         record["art_pic"],
						"content":     record["art_content"],
						"update_time": utils.FormatTime(record["art_time"].Int64()),
					})
				}
				data["list"] = list
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "data": data})
}

func (c *ApiController) ApiTypeList(r *ghttp.Request) {
	data := g.Map{"list": make([]g.Map, 0)}
	mid := r.Get("mid").Int()
	if mid <= 0 { mid = 1 }
	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			tableName := typeTableByMid(mid)
			records, err := db.Model(tableName).Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
			if err == nil {
				var list []g.Map
				for _, record := range records {
					item := g.Map{"id": record["type_id"], "name": record["type_name"], "type_mid": mid}
					children, err := db.Model(tableName).Where("type_pid", record["type_id"]).OrderAsc("type_sort").OrderAsc("type_id").All()
					if err == nil && len(children) > 0 {
						var childList []g.Map
						for _, child := range children {
							childList = append(childList, g.Map{"id": child["type_id"], "name": child["type_name"], "type_mid": mid})
						}
						item["children"] = childList
					}
					list = append(list, item)
				}
				data["list"] = list
			}
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "data": data})
}

func (c *ApiController) ApiSearch(r *ghttp.Request) {
	wd := r.Get("wd").String()
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	data := g.Map{
		"list":  make([]g.Map, 0),
		"total": 0,
		"page":  page,
		"limit": limit,
	}

	if utils.IsInstalled() && wd != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"
			like := "%" + wd + "%"
			likeUpper := "%" + strings.ToUpper(wd) + "%"
			whereSearch := func(m *gdb.Model) *gdb.Model {
				return m.Where("("+
					"vod_name LIKE ? OR vod_sub LIKE ? OR vod_actor LIKE ? OR vod_en LIKE ? OR vod_letter LIKE ? OR UPPER(vod_letter) LIKE ?"+
					")", like, like, like, like, like, likeUpper)
			}

			count, _ := whereSearch(db.Model(tableName)).Count()
			data["total"] = count

			offset := (page - 1) * limit
			records, err := whereSearch(db.Model(tableName)).
				OrderDesc("vod_hits").
				Limit(limit).
				Offset(offset).
				All()
			if err == nil {
				var list []g.Map
				for _, record := range records {
					list = append(list, g.Map{
						"id":   record["vod_id"],
						"name": record["vod_name"],
						"pic":  record["vod_pic"],
					})
				}
				data["list"] = list
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "data": data})
}

func splitString(s, sep string) []string {
	var result []string
	start := 0
	for i := 0; i <= len(s)-len(sep); i++ {
		if s[i:i+len(sep)] == sep {
			result = append(result, s[start:i])
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	if start <= len(s) {
		result = append(result, s[start:])
	}
	return result
}

func getLanguagesList() []g.Map {
	langs := i18n.GetInstance().GetLanguages()
	result := make([]g.Map, len(langs))
	for i, l := range langs {
		result[i] = g.Map{
			"code": l["code"],
			"name": l["name"],
			"flag": l["flag"],
		}
	}
	return result
}

func getMenuItems() []g.Map {
	result := make([]g.Map, 0)
	for k, menu := range consts.MenuItems {
		item := g.Map{
			"key":  k + 1,
			"name": menu["name"],
			"icon": menu["icon"],
		}
		if sub, ok := menu["sub"].([]map[string]interface{}); ok {
			var subList []g.Map
			for _, s := range sub {
				if show, ok := s["show"]; ok && gconv.Int(show) != 1 {
					continue
				}
				subItem := g.Map{
					"name":       s["name"],
					"controller": s["controller"],
					"action":     s["action"],
				}
				subList = append(subList, subItem)
			}
			item["sub"] = subList
		}
		result = append(result, item)
	}
	return result
}
