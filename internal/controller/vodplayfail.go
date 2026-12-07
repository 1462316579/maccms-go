package controller

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// VodPlayFailController mirrors the original maccmsv10 Vodplayfail controller.
// It lists video-line play-failure statistics (auto switch-line feature).
type VodPlayFailController struct{}

func NewVodPlayFailController() *VodPlayFailController {
	return &VodPlayFailController{}
}

// Index lists play-failure records with filters (vod_id/wd/order).
func (c *VodPlayFailController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 20
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/vodplayfail/index.html", g.Map{
			"list": []interface{}{}, "total": 0, "page": page, "limit": limit,
			"param": baseParamMap(r, "order", "vod_id", "wd"),
		})
		return
	}

	table := cfg.Database.Prefix + "vod_play_fail"
	model := db.Model(table)

	if vodID := r.Get("vod_id").String(); vodID != "" {
		model = model.Where("vod_id", vodID)
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("vod_name", "%"+wd+"%")
	}

	order := "fail_count desc,last_fail_time desc"
	if r.Get("order").String() == "time" {
		order = "last_fail_time desc"
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.Order(order).Limit(limit).Offset(offset).All()

	// Load player show-name map for from_name display
	playerMap := map[string]string{}
	for _, p := range LoadConfigList("vodplayer") {
		from := ""
		show := ""
		if v, ok := p["from"]; ok {
			from = g.NewVar(v).String()
		}
		if v, ok := p["show"]; ok {
			show = g.NewVar(v).String()
		}
		if from != "" {
			playerMap[from] = show
		}
	}

	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		vid := rec["vod_id"].String()
		playFrom := rec["play_from"].String()
		list = append(list, g.Map{
			"fail_id":        rec["fail_id"].String(),
			"vod_id":         vid,
			"vod_sid":        rec["vod_sid"].String(),
			"vod_nid":        rec["vod_nid"].String(),
			"play_from":      playFrom,
			"from_name":      playerMap[playFrom],
			"vod_name":       rec["vod_name"].String(),
			"fail_count":     rec["fail_count"].String(),
			"switch_count":   rec["switch_count"].String(),
			"last_fail_ip":   rec["last_fail_ip"].String(),
			"last_fail_time": utils.FormatTime(rec["last_fail_time"].Int64()),
			"vod_link":       "",
		})
	}

	param := baseParamMap(r, "order", "vod_id", "wd")
	param["page"] = "{page}"
	param["limit"] = "{limit}"

	RenderAdminTpl(r, "admin/vodplayfail/index.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"param": param,
	})
}

// Del deletes play-failure records. With all=1 it clears everything.
func (c *VodPlayFailController) Del(r *ghttp.Request) {
	ids := r.Get("ids").String()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	table := cfg.Database.Prefix + "vod_play_fail"

	if all == 1 {
		_, _ = db.Model(table).Where("fail_id >", 0).Delete()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "清空成功"})
		return
	}

	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	_, _ = db.Model(table).WhereIn("fail_id", splitCSV(ids)).Delete()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// splitCSV splits a comma-separated string into trimmed non-empty parts.
func splitCSV(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == ',' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(c)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
