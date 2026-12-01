package controller

import (
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type AdminauditController struct{}

func NewAdminauditController() *AdminauditController {
	return &AdminauditController{}
}

func (c *AdminauditController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	adminID := r.Get("admin_id").String()
	wd := r.Get("wd").String()
	method := strings.ToUpper(strings.TrimSpace(r.Get("method").String()))

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "admin_audit_log"
		model := db.Model(tableName)

		if adminID != "" {
			model = model.Where("admin_id", adminID)
		}
		if method != "" {
			model = model.Where("audit_method", method)
		}
		if wd != "" {
			like := "%" + wd + "%"
			model = model.Where("audit_route like ? or admin_name like ? or audit_uri like ?", like, like, like)
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("audit_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			list = append(list, g.Map{
				"audit_id":        record["audit_id"].String(),
				"admin_id":        record["admin_id"].String(),
				"admin_name":      record["admin_name"].String(),
				"audit_time":      record["audit_time"].String(),
				"audit_ip":        record["audit_ip"].String(),
				"audit_method":    record["audit_method"].String(),
				"audit_route":     record["audit_route"].String(),
				"audit_uri":       record["audit_uri"].String(),
				"audit_http_code": record["audit_http_code"].String(),
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	if adminID != "" {
		params.Set("admin_id", adminID)
	}
	if method != "" {
		params.Set("method", method)
	}
	if wd != "" {
		params.Set("wd", wd)
	}
	curURL := config.GetInstance().GetAdminPath() + "/adminaudit/index?" + params.Encode()

	RenderAdminTpl(r, "admin/adminaudit/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *AdminauditController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}
	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"admin_audit_log").Where("audit_id", id).One()
			if record != nil {
				for k, v := range record {
					info[k] = v.String()
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/adminaudit/info.html", g.Map{
		"info": info,
	})
}
