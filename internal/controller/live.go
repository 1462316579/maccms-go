package controller

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// liveRequestIDs accepts ids sent as CSV, repeated form values, or a JSON array.
func liveRequestIDs(r *ghttp.Request) []string {
	var ids []string
	for _, key := range []string{"ids", "ids[]", "id"} {
		for _, raw := range r.Get(key).Strings() {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			var values []string
			if json.Unmarshal([]byte(raw), &values) == nil {
				ids = append(ids, values...)
				continue
			}
			if decoded, err := url.QueryUnescape(raw); err == nil && decoded != raw {
				raw = decoded
			}
			ids = append(ids, strings.Split(raw, ",")...)
		}
	}
	clean := ids[:0]
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			clean = append(clean, id)
		}
	}
	return clean
}

type LiveController struct{}

func NewLiveController() *LiveController {
	return &LiveController{}
}

// ==================== 频道管理 ====================

// Index 频道列表（镜像 PHP Live::index）。
// 筛选: wd/live_name、cate_id、status。
func (c *LiveController) Index(r *ghttp.Request) {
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

	cfg := config.GetInstance()
	db, err := service.GetDB()

	var list []interface{}
	total := 0
	var cateList []interface{}

	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "live"
		model := db.Model(tableName)

		if wd := r.Get("wd").String(); wd != "" {
			model = model.WhereLike("live_name", "%"+wd+"%")
		}
		if cateID := r.Get("cate_id").String(); cateID != "" {
			model = model.Where("cate_id", gconv.Int(cateID))
		}
		if status := r.Get("status").String(); status != "" {
			model = model.Where("live_status", gconv.Int(status))
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.Order("live_sort desc").OrderDesc("live_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			item := g.Map{
				"live_id":        record["live_id"].String(),
				"live_name":      record["live_name"].String(),
				"live_sub":       record["live_sub"].String(),
				"live_en":        record["live_en"].String(),
				"live_pic":       record["live_pic"].String(),
				"live_play_from": record["live_play_from"].String(),
				"live_url":       record["live_url"].String(),
				"live_sort":      record["live_sort"].String(),
				"live_level":     record["live_level"].String(),
				"live_status":    record["live_status"].String(),
				"live_hits":      record["live_hits"].String(),
				"live_blurb":     record["live_blurb"].String(),
				"live_content":   record["live_content"].String(),
				"cate_id":        record["cate_id"].String(),
			}
			list = append(list, item)
		}

		// 启用分类（用于筛选下拉与列表分类名）
		cateTable := cfg.Database.Prefix + "live_category"
		cateRecords, _ := db.Model(cateTable).Where("cate_status", 1).Order("cate_sort desc").OrderDesc("cate_id").All()
		for _, cr := range cateRecords {
			cateList = append(cateList, g.Map{
				"cate_id":     cr["cate_id"].String(),
				"cate_name":   cr["cate_name"].String(),
				"cate_en":     cr["cate_en"].String(),
				"cate_pic":    cr["cate_pic"].String(),
				"cate_sort":   cr["cate_sort"].String(),
				"cate_status": cr["cate_status"].String(),
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}
	if cateList == nil {
		cateList = []interface{}{}
	}

	param := r.GetMap()
	if param == nil {
		param = g.Map{}
	}
	param["page"] = "{page}"
	param["limit"] = "{limit}"

	RenderAdminTpl(r, "admin/live/index.html", g.Map{
		"list":      list,
		"total":     total,
		"limit":     limit,
		"page":      page,
		"cate_list": cateList,
		"param":     param,
	})
}

// Info 添加/编辑频道（镜像 PHP Live::info）。
func (c *LiveController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.Save(r)
		return
	}

	id := r.Get("id").Int()
	info := g.Map{
		"live_id":     0,
		"live_level":  0,
		"live_status": 1,
		"live_sort":   0,
		"cate_id":     0,
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil && id > 0 {
		tableName := cfg.Database.Prefix + "live"
		record, err := db.Model(tableName).Where("live_id", id).One()
		if err == nil && record != nil {
			info = g.Map{}
			for k, v := range record {
				info[k] = v.String()
			}
			info["live_id"] = record["live_id"].Int()
			info["live_level"] = record["live_level"].Int()
			info["live_status"] = record["live_status"].Int()
			info["live_sort"] = record["live_sort"].Int()
			info["cate_id"] = record["cate_id"].Int()
		}
	}

	// 启用分类下拉
	var cateList []interface{}
	if err == nil && db != nil {
		cateTable := cfg.Database.Prefix + "live_category"
		cateRecords, _ := db.Model(cateTable).Where("cate_status", 1).Order("cate_sort desc").OrderDesc("cate_id").All()
		for _, cr := range cateRecords {
			cateList = append(cateList, g.Map{
				"cate_id":   cr["cate_id"].String(),
				"cate_name": cr["cate_name"].String(),
			})
		}
	}
	if cateList == nil {
		cateList = []interface{}{}
	}

	RenderAdminTpl(r, "admin/live/info.html", g.Map{
		"info":      info,
		"cate_list": cateList,
	})
}

// Save 保存频道（新增或更新），镜像 PHP Live::saveData。
func (c *LiveController) Save(r *ghttp.Request) {
	id := r.Get("live_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "live"

	liveName := r.Get("live_name").String()
	if liveName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "频道名称不能为空"})
		return
	}

	data := g.Map{
		"live_name":      liveName,
		"live_sub":       r.Get("live_sub").String(),
		"live_en":        r.Get("live_en").String(),
		"live_pic":       r.Get("live_pic").String(),
		"live_play_from": r.Get("live_play_from").String(),
		"live_url":       r.Get("live_url").String(),
		"live_sort":      r.Get("live_sort").Int(),
		"live_level":     r.Get("live_level").Int(),
		"live_status":    r.Get("live_status").Int(),
		"live_blurb":     r.Get("live_blurb").String(),
		"live_content":   r.Get("live_content").String(),
		"cate_id":        r.Get("cate_id").Int(),
	}

	now := time.Now().Unix()
	if id > 0 {
		data["live_time"] = now
		_, err = db.Model(tableName).Where("live_id", id).Data(data).Update()
	} else {
		data["live_time"] = now
		data["live_time_add"] = now
		data["live_time_hits"] = now
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除频道（镜像 PHP Live::del）。
func (c *LiveController) Del(r *ghttp.Request) {
	ids := liveRequestIDs(r)
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "live"
	_, err = db.Model(tableName).WhereIn("live_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field 批量修改单个字段（镜像 PHP Live::field）。
func (c *LiveController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	if ids == "" || col == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "live"
	_, err = db.Model(tableName).WhereIn("live_id", liveRequestIDs(r)).Data(g.Map{col: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// ==================== 分类管理 ====================

// Category 分类列表（镜像 PHP Live::category）。
func (c *LiveController) Category(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()

	var list []interface{}
	if err == nil && db != nil {
		cateTable := cfg.Database.Prefix + "live_category"
		records, _ := db.Model(cateTable).Order("cate_sort desc").OrderDesc("cate_id").All()
		for _, record := range records {
			item := g.Map{
				"cate_id":     record["cate_id"].String(),
				"cate_name":   record["cate_name"].String(),
				"cate_en":     record["cate_en"].String(),
				"cate_pic":    record["cate_pic"].String(),
				"cate_sort":   record["cate_sort"].String(),
				"cate_status": record["cate_status"].String(),
			}
			list = append(list, item)
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	RenderAdminTpl(r, "admin/live/category.html", g.Map{
		"list": list,
	})
}

// CategoryInfo 添加/编辑分类（镜像 PHP Live::category_info）。
func (c *LiveController) CategoryInfo(r *ghttp.Request) {
	if r.Method == "POST" {
		c.CategorySave(r)
		return
	}

	id := r.Get("id").Int()
	info := g.Map{
		"cate_id":     0,
		"cate_sort":   0,
		"cate_status": 1,
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil && id > 0 {
		cateTable := cfg.Database.Prefix + "live_category"
		record, err := db.Model(cateTable).Where("cate_id", id).One()
		if err == nil && record != nil {
			info = g.Map{}
			for k, v := range record {
				info[k] = v.String()
			}
			info["cate_id"] = record["cate_id"].Int()
			info["cate_sort"] = record["cate_sort"].Int()
			info["cate_status"] = record["cate_status"].Int()
		}
	}

	RenderAdminTpl(r, "admin/live/category_info.html", g.Map{
		"info": info,
	})
}

// CategorySave 保存分类（新增或更新），镜像 PHP Live::categorySave。
func (c *LiveController) CategorySave(r *ghttp.Request) {
	id := r.Get("cate_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cateTable := cfg.Database.Prefix + "live_category"

	cateName := r.Get("cate_name").String()
	if cateName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "分类名称不能为空"})
		return
	}

	data := g.Map{
		"cate_name":   cateName,
		"cate_en":     r.Get("cate_en").String(),
		"cate_pic":    r.Get("cate_pic").String(),
		"cate_sort":   r.Get("cate_sort").Int(),
		"cate_status": r.Get("cate_status").Int(),
	}

	now := time.Now().Unix()
	if id > 0 {
		_, err = db.Model(cateTable).Where("cate_id", id).Data(data).Update()
	} else {
		data["cate_time"] = now
		data["cate_time_add"] = now
		_, err = db.Model(cateTable).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// CategoryDel 删除分类（镜像 PHP Live::category_del）。
func (c *LiveController) CategoryDel(r *ghttp.Request) {
	ids := liveRequestIDs(r)
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cateTable := cfg.Database.Prefix + "live_category"
	_, err = db.Model(cateTable).WhereIn("cate_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}
