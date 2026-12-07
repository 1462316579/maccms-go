package controller

import (
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// recommendListFields defines the fields returned by the recommend list API.
const recommendListFields = "vod_id,vod_name,vod_pic,vod_remarks,vod_level,vod_score,vod_hits,type_id,vod_time"

// buildRecommendListItem builds a recommend map from a database record for list responses.
func buildRecommendListItem(record gdb.Record) g.Map {
	return g.Map{
		"vod_id":      record["vod_id"],
		"vod_name":    record["vod_name"],
		"vod_pic":     record["vod_pic"],
		"vod_remarks": record["vod_remarks"],
		"vod_level":   record["vod_level"],
		"vod_score":   record["vod_score"],
		"vod_hits":    record["vod_hits"],
		"type_id":     record["type_id"],
		"vod_time":    utils.FormatTime(record["vod_time"].Int64()),
	}
}

// ApiRecommendList returns recommended videos (vod_level > 0).
func (c *ApiController) ApiRecommendList(r *ghttp.Request) {
	typeID := r.Get("type").Int()
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	list := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "vod"

			model := db.Model(tableName).
				Fields(recommendListFields).
				Where("vod_level > ?", 0)

			if typeID > 0 {
				model = model.Where("type_id", typeID)
			}

			records, err := model.Order("vod_level DESC, vod_hits DESC").Limit(limit).All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildRecommendListItem(record))
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "list": list})
}
