package controller

import (
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/search"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ApiSearchIndex 统一搜索
func (c *ApiController) ApiSearchIndex(r *ghttp.Request) {
	wd := strings.TrimSpace(r.Get("wd").String())
	module := r.Get("module").String()
	limit := r.Get("limit").Int()
	page := r.Get("page").Int()

	if module == "" {
		module = "all"
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	if page <= 0 {
		page = 1
	}

	if wd == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "关键词不能为空"})
		return
	}
	if len([]rune(wd)) > 50 {
		wd = string([]rune(wd)[:50])
	}

	offset := (page - 1) * limit

	info := g.Map{
		"wd":     wd,
		"module": module,
		"page":   page,
		"limit":  limit,
		"vod":    g.Map{"total": 0, "list": make([]g.Map, 0)},
		"art":    g.Map{"total": 0, "list": make([]g.Map, 0)},
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()

			if module == "all" || module == "vod" {
				if search.Ready() {
					if result, err := search.VodSearch(wd, page, limit); err == nil {
						vodList := make([]g.Map, 0, len(result.List))
						for _, item := range result.List {
							vodList = append(vodList, g.Map{
								"vod_id":      item["vod_id"],
								"vod_name":    item["vod_name"],
								"vod_sub":     item["vod_sub"],
								"vod_pic":     item["vod_pic"],
								"vod_remarks": item["vod_remarks"],
								"vod_hits":    item["vod_hits"],
								"vod_score":   item["vod_score"],
								"type_id":     item["type_id"],
								"series_name": item["series_name"],
								"season_num":  item["season_num"],
								"vod_time":    utils.FormatTime(gconv.Int64(item["vod_time"])),
							})
						}
						info["vod"] = g.Map{"total": result.Total, "list": vodList}
					}
				} else {
					vodTable := cfg.Database.Prefix + "vod"
					vodCount, _ := db.Model(vodTable).
						Where("vod_status", 1).
						WhereLike("vod_name", "%"+wd+"%").
						Count()
					vodRecords, _ := db.Model(vodTable).
						Where("vod_status", 1).
						WhereLike("vod_name", "%"+wd+"%").
						OrderAsc("series_name").
						OrderAsc("season_num").
						OrderDesc("vod_hits").
						OrderAsc("vod_id").
						Limit(limit).
						Offset(offset).
						All()
					vodList := make([]g.Map, 0, len(vodRecords))
					for _, record := range vodRecords {
						vodList = append(vodList, g.Map{
							"vod_id":      record["vod_id"],
							"vod_name":    record["vod_name"],
							"vod_sub":     record["vod_sub"],
							"vod_pic":     record["vod_pic"],
							"vod_remarks": record["vod_remarks"],
							"vod_hits":    record["vod_hits"],
							"vod_score":   record["vod_score"],
							"type_id":     record["type_id"],
							"series_name": record["series_name"],
							"season_num":  record["season_num"],
							"vod_time":    utils.FormatTime(record["vod_time"].Int64()),
						})
					}
					info["vod"] = g.Map{"total": vodCount, "list": vodList}
				}
			}

			if module == "all" || module == "art" {
				artTable := cfg.Database.Prefix + "art"
				artCount, _ := db.Model(artTable).
					Where("art_status", 1).
					WhereLike("art_name", "%"+wd+"%").
					Count()
				artRecords, _ := db.Model(artTable).
					Where("art_status", 1).
					WhereLike("art_name", "%"+wd+"%").
					OrderDesc("art_time").
					Limit(limit).
					Offset(offset).
					All()
				artList := make([]g.Map, 0, len(artRecords))
				for _, record := range artRecords {
					artList = append(artList, g.Map{
						"art_id":      record["art_id"],
						"art_name":    record["art_name"],
						"art_sub":     record["art_sub"],
						"art_pic":     record["art_pic"],
						"art_remarks": record["art_remarks"],
						"art_hits":    record["art_hits"],
						"type_id":     record["type_id"],
						"art_time":    utils.FormatTime(record["art_time"].Int64()),
					})
				}
				info["art"] = g.Map{"total": artCount, "list": artList}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "搜索成功", "info": info})
}

// ApiSearchSuggest 搜索联想
func (c *ApiController) ApiSearchSuggest(r *ghttp.Request) {
	wd := strings.TrimSpace(r.Get("wd").String())
	limit := r.Get("limit").Int()

	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}

	if wd == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "关键词不能为空"})
		return
	}

	list := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()

			vodTable := cfg.Database.Prefix + "vod"
			vodRecords, _ := db.Model(vodTable).
				Where("vod_status", 1).
				WhereLike("vod_name", "%"+wd+"%").
				OrderDesc("vod_hits").
				Limit(limit).
				All()
			for _, record := range vodRecords {
				list = append(list, g.Map{
					"id":          record["vod_id"],
					"name":        record["vod_name"],
					"pic":         record["vod_pic"],
					"link":        "",
					"module":      "vod",
					"module_name": "视频",
				})
			}

			artTable := cfg.Database.Prefix + "art"
			artRecords, _ := db.Model(artTable).
				Where("art_status", 1).
				WhereLike("art_name", "%"+wd+"%").
				OrderDesc("art_hits").
				Limit(limit).
				All()
			for _, record := range artRecords {
				list = append(list, g.Map{
					"id":          record["art_id"],
					"name":        record["art_name"],
					"pic":         record["art_pic"],
					"link":        "",
					"module":      "art",
					"module_name": "小说",
				})
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"wd":    wd,
		"total": len(list),
		"list":  list,
	}})
}
