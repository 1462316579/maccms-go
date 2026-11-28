package controller

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type WebsiteController struct{}

func NewWebsiteController() *WebsiteController {
	return &WebsiteController{}
}

// websiteFilterWhere 构建网址列表/批量的筛选条件（镜像 PHP Website::data / batch）。
func websiteFilterWhere(r *ghttp.Request, model *gdb.Model, forBatch bool) *gdb.Model {
	if typeID := r.Get("type").String(); typeID != "" {
		if forBatch {
			model = model.Where("type_id", typeID)
		} else {
			model = model.Where("type_id", typeID).WhereOr("type_id_1", typeID)
		}
	}
	if level := r.Get("level").String(); level != "" {
		model = model.Where("website_level", level)
	}
	if status := r.Get("status").String(); status == "0" || status == "1" {
		model = model.Where("website_status", status)
	}
	if lock := r.Get("lock").String(); lock != "" {
		model = model.Where("website_lock", lock)
	}
	switch r.Get("pic").String() {
	case "1":
		model = model.Where("website_pic", "")
	case "2":
		model = model.WhereLike("website_pic", "http%")
	case "3":
		model = model.WhereLike("website_pic", "%#err%")
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("website_name", "%"+wd+"%")
	}
	return model
}

// Index 网址数据列表（镜像 PHP Website::data）。
// 筛选: type/level/status/lock/pic/wd/repeat；order 支持多种排序。
func (c *WebsiteController) Index(r *ghttp.Request) {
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

	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "website"
		model := websiteFilterWhere(r, db.Model(tableName), false)

		// 重名网址: 用临时表 tmpwebsite（镜像 PHP）
		repeat := r.Get("repeat").String()
		if repeat != "" {
			if page == 1 {
				ensureWebsiteRepeatTable(db, cfg.Database.Prefix)
			}
			repeatTable := cfg.Database.Prefix + "tmpwebsite"
			model = model.LeftJoin(repeatTable, repeatTable+".name1 = "+tableName+".website_name").
				Where(repeatTable + ".name1 IS NOT NULL")
		}

		// 排序
		order := "website_time desc"
		if repeat != "" {
			order = "website_name asc"
		} else if o := r.Get("order").String(); o != "" {
			order = o + " desc"
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.Order(order).Limit(limit).Offset(offset).All()

		// 分类名映射
		typeTable := cfg.Database.Prefix + "type"
		typeRecords, _ := db.Model(typeTable).Where("type_status", 1).All()
		typeNameMap := map[string]string{}
		for _, tr := range typeRecords {
			typeNameMap[tr["type_id"].String()] = tr["type_name"].String()
		}

		for _, record := range records {
			tid := record["type_id"].String()
			ismake := "1"
			if v, ok := record["website_time_make"]; ok {
				makeTime := gconv.Int64(v)
				websiteTime := gconv.Int64(record["website_time"])
				if makeTime < websiteTime {
					ismake = "0"
				}
			}
			item := g.Map{
				"website_id":       record["website_id"].String(),
				"website_name":     record["website_name"].String(),
				"website_sub":      record["website_sub"].String(),
				"website_en":       record["website_en"].String(),
				"type_id":          tid,
				"type":             g.Map{"type_id": tid, "type_name": typeNameMap[tid]},
				"website_pic":      record["website_pic"].String(),
				"website_jumpurl":  record["website_jumpurl"].String(),
				"website_referer":  record["website_referer"].String(),
				"website_hits":     record["website_hits"].String(),
				"website_score":    record["website_score"].String(),
				"website_level":    record["website_level"].String(),
				"website_time":     utils.FormatTime(gconv.Int64(record["website_time"])),
				"website_status":   record["website_status"].String(),
				"website_lock":     record["website_lock"].String(),
				"ismake":           ismake,
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	param := websiteParamMap(r)
	RenderAdminTpl(r, "admin/website/index.html", g.Map{
		"list":      list,
		"total":     total,
		"limit":     limit,
		"page":      page,
		"param":     param,
		"type_tree": GetTypeTree(),
	})
}

// websiteParamMap 保留筛选参数供模板回显。
func websiteParamMap(r *ghttp.Request) g.Map {
	param := g.Map{}
	for _, k := range []string{"type", "level", "status", "lock", "pic", "order", "wd", "repeat", "select", "input"} {
		v := r.Get(k).String()
		if v != "" {
			param[k] = v
		} else {
			param[k] = ""
		}
	}
	param["page"] = "{page}"
	param["limit"] = "{limit}"
	return param
}

// ensureWebsiteRepeatTable 创建并填充 tmpwebsite 临时表用于重名检测（镜像 PHP）。
func ensureWebsiteRepeatTable(db gdb.DB, prefix string) {
	ctx := gctx.New()
	_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS `"+prefix+"tmpwebsite`")
	_, _ = db.Exec(ctx, "CREATE TABLE `"+prefix+"tmpwebsite` (`id1` int unsigned DEFAULT NULL, `name1` varchar(1024) NOT NULL DEFAULT '') ENGINE=MyISAM")
	_, _ = db.Exec(ctx, "INSERT INTO `"+prefix+"tmpwebsite` (SELECT min(website_id) AS id1, website_name AS name1 FROM `"+prefix+"website` GROUP BY name1 HAVING COUNT(name1)>1)")
}

// Info 添加/编辑网址（镜像 PHP Website::info）。
func (c *WebsiteController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.Save(r)
		return
	}

	id := r.Get("id").Int()
	info := g.Map{
		"website_id":     0,
		"website_level":  0,
		"website_status": 0,
		"website_lock":   0,
		"type_id":        "",
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "website"
			record, err := db.Model(tableName).Where("website_id", id).One()
			if err == nil && record != nil {
				info = g.Map{}
				for k, v := range record {
					info[k] = v.String()
				}
				info["website_id"] = record["website_id"].Int()
				info["website_level"] = record["website_level"].Int()
				info["website_lock"] = record["website_lock"].Int()
				info["website_status"] = record["website_status"].Int()
			}
		}
	}

	RenderAdminTpl(r, "admin/website/info.html", g.Map{
		"info":      info,
		"type_tree": GetTypeTree(),
	})
}

// Save 保存网址（新增或更新），镜像 PHP Website::saveData。
func (c *WebsiteController) Save(r *ghttp.Request) {
	id := r.Get("website_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "website"

	websiteName := r.Get("website_name").String()
	if websiteName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "网址名称不能为空"})
		return
	}

	// website_content 中 protocol: 替换为 mac:（镜像 PHP）
	websiteContent := strings.ReplaceAll(r.Get("website_content").String(), "://", "mac://")

	data := g.Map{
		"website_name":   websiteName,
		"website_sub":    r.Get("website_sub").String(),
		"website_en":     r.Get("website_en").String(),
		"website_letter": r.Get("website_letter").String(),
		"website_color":  r.Get("website_color").String(),
		"website_jumpurl": r.Get("website_jumpurl").String(),
		"website_area":   r.Get("website_area").String(),
		"website_lang":   r.Get("website_lang").String(),
		"website_tag":    r.Get("website_tag").String(),
		"website_class":  r.Get("website_class").String(),
		"website_remarks": r.Get("website_remarks").String(),
		"website_logo":   r.Get("website_logo").String(),
		"website_pic":    r.Get("website_pic").String(),
		"website_pic_screenshot": r.Get("website_pic_screenshot").String(),
		"website_blurb":  r.Get("website_blurb").String(),
		"website_content": websiteContent,
		"website_tpl":    r.Get("website_tpl").String(),
		"website_referer":       r.Get("website_referer").Int(),
		"website_referer_month": r.Get("website_referer_month").Int(),
		"website_referer_week":  r.Get("website_referer_week").Int(),
		"website_referer_day":   r.Get("website_referer_day").Int(),
		"website_up":     r.Get("website_up").Int(),
		"website_down":   r.Get("website_down").Int(),
		"website_hits":   r.Get("website_hits").Int(),
		"website_hits_month": r.Get("website_hits_month").Int(),
		"website_hits_week":  r.Get("website_hits_week").Int(),
		"website_hits_day":   r.Get("website_hits_day").Int(),
		"website_score":       r.Get("website_score").String(),
		"website_score_all":   r.Get("website_score_all").Int(),
		"website_score_num":   r.Get("website_score_num").Int(),
		"type_id":        r.Get("type_id").Int(),
		"website_level":  r.Get("website_level").Int(),
		"website_status": r.Get("website_status").Int(),
		"website_lock":   r.Get("website_lock").Int(),
	}

	// 同步 type_id_1（父分类）
	if tid := gconv.Int(data["type_id"]); tid > 0 {
		typeTable := cfg.Database.Prefix + "type"
		tr, _ := db.Model(typeTable).Where("type_id", tid).One()
		pid := 0
		if tr != nil {
			pid = tr["type_pid"].Int()
		}
		data["type_id_1"] = pid
	}

	now := time.Now().Unix()
	if id > 0 {
		if r.Get("uptime").String() == "1" {
			data["website_time"] = now
		}
		_, err = db.Model(tableName).Where("website_id", id).Data(data).Update()
	} else {
		data["website_time"] = now
		data["website_time_add"] = now
		data["website_time_hits"] = now
		data["website_time_make"] = now
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除网址（镜像 PHP Website::del）。
// ids 方式: 彻底删除。
// repeat 方式: 按 tmpwebsite 重名表删除，retain=max 保留一条，否则全删。
func (c *WebsiteController) Del(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "website"

	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}

	if ids != "" {
		_, _ = db.Model(tableName).WhereIn("website_id", strings.Split(ids, ",")).Delete()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
		return
	}

	// 重名删除
	if r.Get("repeat").String() != "" {
		prefix := cfg.Database.Prefix
		ensureWebsiteRepeatTable(db, prefix)
		retain := r.Get("retain").String()
		st := " not in "
		if retain == "max" {
			st = " in "
		}
		sql := "delete from `" + prefix + "website` where website_name in(select name1 from `" + prefix + "tmpwebsite`) and website_id " + st + "(select id1 from `" + prefix + "tmpwebsite`)"
		_, _ = db.Exec(gctx.New(), sql)
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
}

// Field 批量修改单个字段（镜像 PHP Website::field）。
// col 白名单: website_status/website_lock/website_level/website_hits/type_id。
// type_id 校验 type_mid=11（网址模块）。start/end 存在时按区间随机值。
func (c *WebsiteController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	start := r.Get("start").String()
	end := r.Get("end").String()

	allowed := map[string]bool{
		"website_status": true, "website_lock": true, "website_level": true,
		"website_hits": true, "type_id": true,
	}
	if ids == "" || !allowed[col] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "website"

	// 校验目标分类属于网址模块(type_mid=11)
	typePid := 0
	if col == "type_id" {
		tid := gconv.Int(val)
		tr, _ := db.Model(cfg.Database.Prefix+"type").Where("type_id", tid).One()
		if tid < 1 || tr == nil || tr["type_mid"].Int() != 11 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择网址分类"})
			return
		}
		typePid = tr["type_pid"].Int()
	}

	idList := strings.Split(ids, ",")
	if start == "" {
		update := g.Map{col: val}
		if col == "type_id" {
			update["type_id_1"] = typePid
		}
		_, err = db.Model(tableName).WhereIn("website_id", idList).Data(update).Update()
	} else {
		startInt := gconv.Int(start)
		endInt := 9999
		if end != "" {
			endInt = gconv.Int(end)
		}
		for _, id := range idList {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			rnd := rand.Intn(endInt-startInt+1) + startInt
			_, _ = db.Model(tableName).Where("website_id", id).Data(g.Map{col: rnd}).Update()
		}
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// BatchPage 渲染批量操作表单页（镜像 PHP Website::batch GET）。
func (c *WebsiteController) BatchPage(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/website/batch.html", g.Map{
		"type_tree": GetTypeTree(),
		"param":     websiteParamMap(r),
	})
}

// Batch 批量操作（镜像 PHP Website::batch POST）。
// 支持: ck_del(1删除)、ck_level、ck_status、ck_lock、ck_hits(随机)。无 type/replace。
func (c *WebsiteController) Batch(r *ghttp.Request) {
	if r.Get("ck_del").String() == "" && r.Get("ck_level").String() == "" &&
		r.Get("ck_status").String() == "" && r.Get("ck_lock").String() == "" &&
		r.Get("ck_hits").String() == "" {
		r.Response.Write(`<p style="color:red">参数错误</p>`)
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.Write(`<p style="color:red">数据库连接失败</p>`)
		return
	}
	tableName := cfg.Database.Prefix + "website"

	// 批量删除
	if r.Get("ck_del").String() == "1" {
		model := websiteFilterWhere(r, db.Model(tableName), true)
		_, _ = model.Delete()
		c.batchRedirect(r, "删除成功")
		return
	}

	// 分页参数
	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit <= 0 {
		limit = 100
	}

	model := websiteFilterWhere(r, db.Model(tableName), true)
	total, _ := model.Count()
	pageCount := (total + limit - 1) / limit
	if pageCount < 1 {
		pageCount = 1
	}
	if page > pageCount {
		c.batchRedirect(r, "批量设置完成")
		return
	}

	records, _ := model.Order("website_id desc").Limit(limit).Offset((page - 1) * limit).All()

	var sb strings.Builder
	sb.WriteString(`<style>body{font-size:12px;color:#333;line-height:21px}span{font-weight:bold;color:#FF0000}</style>`)
	sb.WriteString(fmt.Sprintf(`<p><font color=red>共 %d 条 / 每页 %d 条 / 共 %d 页 / 当前第 %d 页</font></p>`, total, limit, pageCount, page))

	for _, v := range records {
		websiteID := v["website_id"].String()
		update := g.Map{}
		des := websiteID + "," + v["website_name"].String()

		if r.Get("ck_level").String() != "" && r.Get("val_level").String() != "" {
			update["website_level"] = r.Get("val_level").Int()
			des += " 等级：" + r.Get("val_level").String() + "；"
		}
		if r.Get("ck_status").String() != "" && r.Get("val_status").String() != "" {
			update["website_status"] = r.Get("val_status").Int()
			des += " 状态：" + r.Get("val_status").String() + "；"
		}
		if r.Get("ck_lock").String() != "" && r.Get("val_lock").String() != "" {
			update["website_lock"] = r.Get("val_lock").Int()
			des += " 锁定：" + r.Get("val_lock").String() + "；"
		}
		if r.Get("ck_hits").String() != "" && r.Get("val_hits_min").String() != "" && r.Get("val_hits_max").String() != "" {
			min := gconv.Int(r.Get("val_hits_min").String())
			max := gconv.Int(r.Get("val_hits_max").String())
			hits := rand.Intn(max-min+1) + min
			update["website_hits"] = hits
			des += fmt.Sprintf(" 点击：%d；", hits)
		}

		if len(update) > 0 {
			_, _ = db.Model(tableName).Where("website_id", websiteID).Data(update).Update()
		}
		sb.WriteString("<p>" + des + "</p>")
	}

	// 下一页跳转
	nextPage := page + 1
	sb.WriteString(fmt.Sprintf(`<script>setTimeout(function(){location.href='?%s'},800);</script>`, buildWebsiteBatchNextQuery(r, nextPage, limit)))
	r.Response.Write(sb.String())
}

// batchRedirect 输出提示并跳转回批量页。
func (c *WebsiteController) batchRedirect(r *ghttp.Request, msg string) {
	r.Response.Write(fmt.Sprintf(`<p>%s</p><script>setTimeout(function(){location.href='%s/website/batch'},1500);</script>`, msg, consts.AdminPath))
}

// buildWebsiteBatchNextQuery 构造下一页 URL 查询串。
func buildWebsiteBatchNextQuery(r *ghttp.Request, page, limit int) string {
	params := []string{fmt.Sprintf("page=%d", page), fmt.Sprintf("limit=%d", limit)}
	for _, k := range []string{"type", "level", "status", "lock", "pic", "wd",
		"ck_del", "ck_level", "val_level", "ck_status", "val_status", "ck_lock", "val_lock",
		"ck_hits", "val_hits_min", "val_hits_max"} {
		if v := r.Get(k).String(); v != "" {
			params = append(params, k+"="+v)
		}
	}
	return strings.Join(params, "&")
}