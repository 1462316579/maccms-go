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
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type MangaController struct{}

func NewMangaController() *MangaController {
	return &MangaController{}
}

// mangaFilterWhere 构建漫画列表/批量的筛选条件（镜像 PHP Manga::data / mangaBatchFilterWhere）。
func mangaFilterWhere(r *ghttp.Request, model *gdb.Model, forBatch bool) *gdb.Model {
	if typeID := r.Get("type").String(); typeID != "" {
		if forBatch {
			model = model.Where("type_id", typeID)
		} else {
			model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
		}
	}
	if level := r.Get("level").String(); level != "" {
		model = model.Where("manga_level", level)
	}
	if status := r.Get("status").String(); status == "0" || status == "1" {
		model = model.Where("manga_status", status)
	}
	if lock := r.Get("lock").String(); lock != "" {
		model = model.Where("manga_lock", lock)
	}
	switch r.Get("pic").String() {
	case "1":
		model = model.Where("manga_pic", "")
	case "2":
		model = model.WhereLike("manga_pic", "http%")
	case "3":
		model = model.WhereLike("manga_pic", "%#err%")
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("manga_name", "%"+wd+"%")
	}
	if r.Get("recycle").String() != "" {
		model = model.Where("manga_recycle_time >", 0)
	} else {
		model = model.Where("manga_recycle_time", 0)
	}
	// 无地址漫画 / 需积分漫画 仅在列表筛选（批量不含）
	if !forBatch {
		urlFilter := strings.TrimSpace(r.Get("url").String())
		if urlFilter == "1" {
			model = applyNoAddressFilter(model, "manga_chapter_from", "manga_chapter_url")
		} else if urlFilter != "" {
			model = model.Where("FIND_IN_SET(?, REPLACE(manga_chapter_from, '$$$', ',')) > 0", urlFilter)
		}
		if r.Get("points").String() == "1" {
			model = model.Where("manga_points >", 0)
		}
	}
	return model
}

// Index 漫画数据列表（镜像 PHP Manga::data）。
// 筛选: check/type/level/status/lock/pic/wd/recycle/url/points/repeat。
func (c *MangaController) Index(r *ghttp.Request) {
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
		tableName := cfg.Database.Prefix + "manga"
		model := mangaFilterWhere(r, db.Model(tableName), false)

		// 重名漫画: 用临时表 tmpmanga（镜像 PHP）
		repeat := r.Get("repeat").String()
		if repeat != "" {
			if page == 1 {
				ensureMangaRepeatTable(db, cfg.Database.Prefix)
			}
			repeatTable := cfg.Database.Prefix + "tmpmanga"
			model = model.LeftJoin(repeatTable, repeatTable+".name1 = "+tableName+".manga_name").
				Where(repeatTable + ".name1 IS NOT NULL")
		}

		// 排序
		order := "manga_time desc"
		if repeat != "" {
			order = "manga_name asc"
		}
		if v := strings.TrimSpace(r.Get("order").String()); v != "" {
			allowed := map[string]bool{"manga_time": true, "manga_id": true, "manga_hits": true, "manga_hits_month": true, "manga_hits_week": true, "manga_hits_day": true}
			if allowed[v] {
				order = v + " desc"
			}
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.Order(order).Limit(limit).Offset(offset).All()

		// 分类名映射（漫画 mid=12），兼容旧表
		typeNameMap := map[string]string{}
		for _, tbl := range []string{typeTableByMid(12)} {
			typeRecords, _ := db.Model(tbl).All()
			for _, tr := range typeRecords {
				id := tr["type_id"].String()
				name := tr["type_name"].String()
				if id != "" && name != "" {
					if _, exists := typeNameMap[id]; !exists {
						typeNameMap[id] = name
					}
				}
			}
		}

		for _, record := range records {
			tid := record["type_id"].String()
			ismake := "1"
			if makeTime := gconv.Int64(record["manga_time_make"]); makeTime < gconv.Int64(record["manga_time"]) {
				ismake = "0"
			}
			item := g.Map{
				"manga_id":      record["manga_id"].String(),
				"manga_name":    record["manga_name"].String(),
				"manga_sub":     record["manga_sub"].String(),
				"manga_en":      record["manga_en"].String(),
				"type_id":       tid,
				"type":          g.Map{"type_id": tid, "type_name": typeNameMap[tid]},
				"manga_pic":     record["manga_pic"].String(),
				"manga_hits":    record["manga_hits"].String(),
				"manga_score":   record["manga_score"].String(),
				"manga_remarks": record["manga_remarks"].String(),
				"manga_level":   record["manga_level"].String(),
				"manga_status":  record["manga_status"].String(),
				"manga_lock":    record["manga_lock"].String(),
				"manga_points":  record["manga_points"].String(),
				"manga_time":    utils.FormatTime(gconv.Int64(record["manga_time"])),
				"ismake":        ismake,
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	param := mangaParamMap(r)
	RenderAdminTpl(r, "admin/manga/index.html", g.Map{
		"list":        list,
		"total":       total,
		"limit":       limit,
		"page":        page,
		"param":       param,
		"param_str":   r.URL.RawQuery,
		"type_tree":   getMangaTypeTree(),
		"source_list": LoadConfigList("mangasource"),
	})
}

// mangaParamMap 保留筛选参数供模板回显。
func mangaParamMap(r *ghttp.Request) g.Map {
	param := g.Map{}
	for _, k := range []string{"type", "level", "status", "lock", "pic", "wd", "recycle", "url", "points", "repeat", "order", "select", "input"} {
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

// ensureMangaRepeatTable 创建并填充 tmpmanga 临时表用于重名检测（镜像 PHP）。
func ensureMangaRepeatTable(db gdb.DB, prefix string) {
	ctx := gctx.New()
	_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS `"+prefix+"tmpmanga`")
	_, _ = db.Exec(ctx, "CREATE TABLE `"+prefix+"tmpmanga` (`id1` int unsigned DEFAULT NULL, `name1` varchar(1024) NOT NULL DEFAULT '') ENGINE=MyISAM")
	_, _ = db.Exec(ctx, "INSERT INTO `"+prefix+"tmpmanga` (SELECT min(manga_id) AS id1, manga_name AS name1 FROM `"+prefix+"manga` WHERE manga_recycle_time = 0 GROUP BY name1 HAVING COUNT(name1)>1)")
}

func getMangaTypeTree() []g.Map {
	result := []g.Map{}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return result
	}
	records, _ := db.Model(typeTableByMid(12)).
		OrderAsc("type_sort").
		OrderAsc("type_id").
		All()
	items := make(map[int]g.Map, len(records))
	rootIDs := make([]int, 0, len(records))
	for _, record := range records {
		id := record["type_id"].Int()
		pid := record["type_pid"].Int()
		items[id] = g.Map{
			"type_id":   record["type_id"].String(),
			"type_name": record["type_name"].String(),
			"type_mid":  "12",
			"type_pid":  record["type_pid"].String(),
			"child":     []g.Map{},
		}
		if pid == 0 {
			rootIDs = append(rootIDs, id)
		}
	}
	for _, record := range records {
		id := record["type_id"].Int()
		pid := record["type_pid"].Int()
		if pid == 0 {
			continue
		}
		if parent, ok := items[pid]; ok {
			children, _ := parent["child"].([]g.Map)
			parent["child"] = append(children, items[id])
			items[pid] = parent
		} else {
			rootIDs = append(rootIDs, id)
		}
	}
	for _, id := range rootIDs {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	return result
}

// Info 添加/编辑漫画（镜像 PHP Manga::info）。
func (c *MangaController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.Save(r)
		return
	}

	id := r.Get("id").Int()
	info := g.Map{
		"manga_id":     0,
		"manga_level":  0,
		"manga_status": 0,
		"manga_lock":   0,
		"type_id":      "",
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "manga"
			record, err := db.Model(tableName).Where("manga_id", id).One()
			if err == nil && record != nil {
				info = g.Map{}
				for k, v := range record {
					info[k] = v.String()
				}
				info["manga_id"] = record["manga_id"].Int()
				info["manga_level"] = record["manga_level"].Int()
				info["manga_lock"] = record["manga_lock"].Int()
				info["manga_status"] = record["manga_status"].Int()
				info["manga_time"] = record["manga_time"].Int64()
				info["manga_time_add"] = record["manga_time_add"].Int64()
				info["manga_time_make"] = record["manga_time_make"].Int64()
				info["type_id"] = record["type_id"].String()
			}
		}
	}

	mangaChapterList := parseReaderSources(gconv.String(info["manga_chapter_from"]),
		gconv.String(info["manga_chapter_url"]), "", gconv.String(info["manga_chapter_note"]))
	mangaSourceConfigList := LoadConfigList("mangasource")

	RenderAdminTpl(r, "admin/manga/info.html", g.Map{
		"info":               info,
		"type_tree":          GetTypeTreeByMid(12),
		"param":              mangaParamMap(r),
		"manga_chapter_list": mangaChapterList,
		"mangasource_list":   mangaSourceConfigList,
		"editor":             "ueditor",
		"cl":                 "manga",
		"seo_ai_status":      0,
	})
}

// Save 保存漫画（新增或更新），镜像 PHP Manga::saveData。
func (c *MangaController) Save(r *ghttp.Request) {
	id := r.Get("manga_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "manga"

	mangaName := r.Get("manga_name").String()
	if mangaName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "漫画名称不能为空"})
		return
	}

	// 漫画源编码：空值/no 统一为 direct，支持无解析器的直链
	chapterFroms := r.Get("manga_chapter_from").Strings()
	for i, from := range chapterFroms {
		chapterFroms[i] = normalizeSourceFrom(from)
	}
	chapterFrom, chapterURL, _, chapterNote := SerializeSourceFields(chapterFroms,
		r.Get("manga_chapter_url").Strings(), nil, r.Get("manga_chapter_note").Strings())

	data := g.Map{
		"manga_name":           mangaName,
		"manga_sub":            r.Get("manga_sub").String(),
		"manga_en":             r.Get("manga_en").String(),
		"manga_letter":         r.Get("manga_letter").String(),
		"manga_color":          r.Get("manga_color").String(),
		"manga_tag":            r.Get("manga_tag").String(),
		"manga_class":          r.Get("manga_class").String(),
		"manga_pic":            r.Get("manga_pic").String(),
		"manga_pic_thumb":      r.Get("manga_pic_thumb").String(),
		"manga_pic_slide":      r.Get("manga_pic_slide").String(),
		"manga_pic_screenshot": r.Get("manga_pic_screenshot").String(),
		"manga_author":         r.Get("manga_author").String(),
		"manga_writer":         r.Get("manga_writer").String(),
		"manga_actor":          r.Get("manga_actor").String(),
		"manga_director":       r.Get("manga_director").String(),
		"manga_behind":         r.Get("manga_behind").String(),
		"manga_blurb":          r.Get("manga_blurb").String(),
		"manga_content":        r.Get("manga_content").String(),
		"manga_remarks":        r.Get("manga_remarks").String(),
		"manga_pubdate":        r.Get("manga_pubdate").String(),
		"manga_total":          r.Get("manga_total").Int(),
		"manga_serial":         r.Get("manga_serial").String(),
		"manga_tv":             r.Get("manga_tv").String(),
		"manga_weekday":        r.Get("manga_weekday").String(),
		"manga_year":           r.Get("manga_year").String(),
		"manga_area":           r.Get("manga_area").String(),
		"manga_lang":           r.Get("manga_lang").String(),
		"manga_version":        r.Get("manga_version").String(),
		"manga_state":          r.Get("manga_state").String(),
		"manga_isend":          r.Get("manga_isend").Int(),
		"manga_reurl":          r.Get("manga_reurl").String(),
		"manga_rel_artist":     r.Get("manga_rel_artist").String(),
		"manga_rel_vod":        r.Get("manga_rel_vod").String(),
		"manga_rel_art":        r.Get("manga_rel_art").String(),
		"manga_jumpurl":        r.Get("manga_jumpurl").String(),
		"manga_tpl":            r.Get("manga_tpl").String(),
		"manga_tpl_play":       r.Get("manga_tpl_play").String(),
		"manga_tpl_down":       r.Get("manga_tpl_down").String(),
		"manga_hits":           r.Get("manga_hits").Int(),
		"manga_hits_day":       r.Get("manga_hits_day").Int(),
		"manga_hits_week":      r.Get("manga_hits_week").Int(),
		"manga_hits_month":     r.Get("manga_hits_month").Int(),
		"manga_duration":       r.Get("manga_duration").String(),
		"manga_up":             r.Get("manga_up").Int(),
		"manga_down":           r.Get("manga_down").Int(),
		"manga_score":          r.Get("manga_score").Float64(),
		"manga_score_all":      r.Get("manga_score_all").Int(),
		"manga_score_num":      r.Get("manga_score_num").Int(),
		"manga_points":         r.Get("manga_points").Int(),
		"manga_points_play":    r.Get("manga_points_play").Int(),
		"manga_points_down":    r.Get("manga_points_down").Int(),
		"manga_trysee":         r.Get("manga_trysee").Int(),
		"manga_douban_id":      r.Get("manga_douban_id").Int(),
		"manga_douban_score":   r.Get("manga_douban_score").Float64(),
		"manga_plot":           r.Get("manga_plot").Int(),
		"manga_level":          r.Get("manga_level").Int(),
		"manga_lock":           r.Get("manga_lock").Int(),
		"manga_copyright":      r.Get("manga_copyright").Int(),
		"manga_status":         r.Get("manga_status").Int(),
		"type_id":              r.Get("type_id").Int(),
		"manga_chapter_from":   chapterFrom,
		"manga_chapter_url":    chapterURL,
		"manga_chapter_note":   chapterNote,
	}
	post := r.GetMap()
	if _, ok := post["manga_status"]; ok {
		data["manga_status"] = r.Get("manga_status").Int()
	} else if id <= 0 {
		data["manga_status"] = 1
	}

	// 同步 type_id_1（父分类）
	if tid := gconv.Int(data["type_id"]); tid > 0 {
		typeTable := typeTableByMid(12)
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
			data["manga_time"] = now
		}
		_, err = db.Model(tableName).Where("manga_id", id).Data(data).Update()
	} else {
		data["manga_time"] = now
		data["manga_time_add"] = now
		data["manga_time_hits"] = now
		data["manga_time_make"] = now
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除漫画（镜像 PHP Manga::del）。
// ids 方式: 回收站或彻底删除（purge=1）。
// repeat 方式: 按 tmpmanga 重名表删除，retain=max 保留一条，否则全删。
func (c *MangaController) Del(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "manga"

	ids := r.Get("ids").String()
	if r.Get("restore").Int() == 1 && ids != "" {
		_, err := db.Model(tableName).WhereIn("manga_id", strings.Split(ids, ",")).Data(g.Map{"manga_recycle_time": 0}).Update()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "恢复失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "恢复成功"})
		return
	}
	if ids == "" {
		ids = r.Get("id").String()
	}

	if ids != "" {
		idList := strings.Split(ids, ",")
		_, _ = db.Model(tableName).WhereIn("manga_id", idList).Delete()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
		return
	}

	// 重名删除
	if r.Get("repeat").String() != "" {
		prefix := cfg.Database.Prefix
		ensureMangaRepeatTable(db, prefix)
		retain := r.Get("retain").String()
		st := " not in "
		if retain == "max" {
			st = " in "
		}
		sql := "delete from `" + prefix + "manga` where manga_name in(select name1 from `" + prefix + "tmpmanga`) and manga_id " + st + "(select id1 from `" + prefix + "tmpmanga`)"
		_, _ = db.Exec(gctx.New(), sql)
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
}

// Field 批量修改单个字段（镜像 PHP Manga::field）。
// col 白名单: manga_status/manga_lock/manga_level/manga_hits/type_id。
// type_id 校验 type_mid=12（漫画模块）。start/end 存在时按区间随机值。
func (c *MangaController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	start := r.Get("start").String()
	end := r.Get("end").String()

	allowed := map[string]bool{
		"manga_status": true, "manga_lock": true, "manga_level": true,
		"manga_hits": true, "type_id": true,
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
	tableName := cfg.Database.Prefix + "manga"

	// 校验目标分类属于漫画模块(type_mid=12)
	typePid := 0
	if col == "type_id" {
		tid := gconv.Int(val)
		tr, _ := db.Model(typeTableByMid(12)).Where("type_id", tid).One()
		if tid < 1 || tr == nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择漫画分类"})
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
		_, err = db.Model(tableName).WhereIn("manga_id", idList).Data(update).Update()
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
			_, _ = db.Model(tableName).Where("manga_id", id).Data(g.Map{col: rnd}).Update()
		}
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// BatchPage 渲染批量操作表单页（镜像 PHP Manga::batch GET）。
func (c *MangaController) BatchPage(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/manga/batch.html", g.Map{
		"type_tree": GetTypeTreeByMid(12),
		"param":     mangaParamMap(r),
	})
}

// Batch 批量操作（镜像 PHP Manga::batch POST）。
// 支持: ck_del(1回收/4删除)、ck_level、ck_status、ck_lock、ck_hits(随机)、ck_type、ck_replace。
func (c *MangaController) Batch(r *ghttp.Request) {
	if r.Get("ck_del").String() == "" && r.Get("ck_level").String() == "" &&
		r.Get("ck_status").String() == "" && r.Get("ck_lock").String() == "" &&
		r.Get("ck_hits").String() == "" && r.Get("ck_type").String() == "" &&
		r.Get("ck_replace").String() == "" {
		r.Response.Write(`<p style="color:red">参数错误</p>`)
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.Write(`<p style="color:red">数据库连接失败</p>`)
		return
	}
	tableName := cfg.Database.Prefix + "manga"

	// 批量删除 / 清空漫画源
	if del := r.Get("ck_del").String(); del == "4" || del == "2" {
		model := mangaFilterWhere(r, db.Model(tableName), true).Where("manga_id > 0")
		if del == "2" {
			_, err := model.Data(g.Map{"manga_chapter_from": "", "manga_chapter_url": "", "manga_chapter_server": "", "manga_chapter_note": "", "manga_note": ""}).Update()
			if err != nil {
				c.batchRedirect(r, "清空漫画源失败: "+err.Error())
				return
			}
			c.batchRedirect(r, "清空漫画源成功")
			return
		}
		_, err := model.Delete()
		if err != nil {
			c.batchRedirect(r, "删除失败: "+err.Error())
			return
		}
		c.batchRedirect(r, "删除成功")
		return
	}

	// 批量改分类前校验
	batchTypeID := 0
	batchTypePid := 0
	if r.Get("ck_type").String() != "" && r.Get("val_type").String() != "" {
		batchTypeID = gconv.Int(r.Get("val_type").String())
		tr, _ := db.Model(typeTableByMid(12)).Where("type_id", batchTypeID).One()
		if batchTypeID < 1 || tr == nil {
			r.Response.Write(`<p style="color:red">请选择漫画分类</p>`)
			return
		}
		batchTypePid = tr["type_pid"].Int()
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

	model := mangaFilterWhere(r, db.Model(tableName), true)
	total, _ := model.Count()
	pageCount := (total + limit - 1) / limit
	if pageCount < 1 {
		pageCount = 1
	}
	if page > pageCount {
		c.batchRedirect(r, "批量设置完成")
		return
	}

	// 倒序取当前页（镜像 PHP: page = page_count - page + 1）
	realPage := pageCount - page + 1
	offset := (realPage - 1) * limit
	records, _ := model.Order("manga_id desc").Limit(limit).Offset(offset).All()

	var sb strings.Builder
	sb.WriteString(`<style>body{font-size:12px;color:#333;line-height:21px}span{font-weight:bold;color:#FF0000}</style>`)
	sb.WriteString(fmt.Sprintf(`<p><font color=red>共 %d 条 / 每页 %d 条 / 共 %d 页 / 当前第 %d 页</font></p>`, total, limit, pageCount, page))

	for _, v := range records {
		mangaID := v["manga_id"].String()
		update := g.Map{}
		des := mangaID + "," + v["manga_name"].String()

		if r.Get("ck_level").String() != "" && r.Get("val_level").String() != "" {
			update["manga_level"] = r.Get("val_level").Int()
			des += " 等级：" + r.Get("val_level").String() + "；"
		}
		if r.Get("ck_status").String() != "" && r.Get("val_status").String() != "" {
			update["manga_status"] = r.Get("val_status").Int()
			des += " 状态：" + r.Get("val_status").String() + "；"
		}
		if r.Get("ck_lock").String() != "" && r.Get("val_lock").String() != "" {
			update["manga_lock"] = r.Get("val_lock").Int()
			des += " 锁定：" + r.Get("val_lock").String() + "；"
		}
		if r.Get("ck_hits").String() != "" && r.Get("val_hits_min").String() != "" && r.Get("val_hits_max").String() != "" {
			min := gconv.Int(r.Get("val_hits_min").String())
			max := gconv.Int(r.Get("val_hits_max").String())
			hits := rand.Intn(max-min+1) + min
			update["manga_hits"] = hits
			des += fmt.Sprintf(" 点击：%d；", hits)
		}
		if batchTypeID > 0 {
			update["type_id"] = batchTypeID
			update["type_id_1"] = batchTypePid
			des += " 分类：" + r.Get("val_type").String() + "；"
		}
		if r.Get("ck_replace").String() != "" && r.Get("replace_field").String() != "" {
			field := r.Get("replace_field").String()
			search := r.Get("replace_search").String()
			with := r.Get("replace_with").String()
			if oldVal := v[field].String(); oldVal != "" || search == "" {
				newVal := strings.ReplaceAll(oldVal, search, with)
				update[field] = newVal
				des += " 替换 " + field + "；"
			}
		}

		if len(update) > 0 {
			_, _ = db.Model(tableName).Where("manga_id", mangaID).Data(update).Update()
		}
		sb.WriteString("<p>" + des + "</p>")
	}

	// 下一页跳转
	nextPage := page + 1
	nextURL := "?" + buildMangaBatchNextQuery(r, nextPage, limit)
	r.Response.Write(sb.String())
	writeCollectJumpHTML(r, nextURL, collectTimespan())
}

// batchRedirect 输出提示并跳转回批量页。
func (c *MangaController) batchRedirect(r *ghttp.Request, msg string) {
	r.Response.Write(fmt.Sprintf(`<p>%s</p>`, msg))
	writeCollectJumpHTML(r, config.GetInstance().GetAdminPath()+"/manga/batch", collectTimespan())
}

// buildMangaBatchNextQuery 构造下一页 URL 查询串（保留筛选与操作参数）。
func buildMangaBatchNextQuery(r *ghttp.Request, page, limit int) string {
	params := []string{fmt.Sprintf("page=%d", page), fmt.Sprintf("limit=%d", limit)}
	for _, k := range []string{"type", "level", "status", "lock", "pic", "wd", "recycle",
		"ck_del", "ck_level", "val_level", "ck_status", "val_status", "ck_lock", "val_lock",
		"ck_hits", "val_hits_min", "val_hits_max", "ck_type", "val_type", "ck_replace",
		"replace_field", "replace_search", "replace_with"} {
		if v := r.Get(k).String(); v != "" {
			params = append(params, k+"="+v)
		}
	}
	return strings.Join(params, "&")
}

// AiSeoGenerate AI生成SEO标题/关键词/描述
func (c *MangaController) AiSeoGenerate(r *ghttp.Request) {
	handleAiSeoGenerate(r, "manga")
}
