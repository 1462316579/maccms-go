package controller

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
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

type ArtController struct{}

func NewArtController() *ArtController {
	return &ArtController{}
}

// artFilterWhere 构建小说列表/批量的筛选条件（镜像 PHP Art::data / artBatchFilterWhere）。
func artFilterWhere(r *ghttp.Request, model *gdb.Model, cfg *config.Config, forBatch bool) *gdb.Model {
	prefix := cfg.Database.Prefix

	if typeID := r.Get("type").String(); typeID != "" {
		if forBatch {
			model = model.Where("type_id", typeID)
		} else {
			model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
		}
	}
	if level := r.Get("level").String(); level != "" {
		model = model.Where("art_level", level)
	}
	if status := r.Get("status").String(); status == "0" || status == "1" {
		model = model.Where("art_status", status)
	}
	if lock := r.Get("lock").String(); lock != "" {
		model = model.Where("art_lock", lock)
	}
	switch r.Get("pic").String() {
	case "1":
		model = model.Where("art_pic", "")
	case "2":
		model = model.WhereLike("art_pic", "http%")
	case "3":
		model = model.WhereLike("art_pic", "%#err%")
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.WhereLike("art_name", "%"+wd+"%")
	}
	if r.Get("recycle").String() != "" {
		model = model.Where("art_recycle_time >", 0)
	} else {
		model = model.Where("art_recycle_time", 0)
	}
	// 无地址小说 / 需积分小说 仅在列表筛选（批量不含）
	if !forBatch {
		urlFilter := strings.TrimSpace(r.Get("url").String())
		if urlFilter == "1" {
			model = applyNoAddressFilter(model, "art_chapter_from", "art_chapter_url")
		} else if urlFilter != "" {
			model = model.Where("FIND_IN_SET(?, REPLACE(art_chapter_from, '$$$', ',')) > 0", urlFilter)
		}
		if r.Get("points").String() == "1" {
			model = model.Where("art_points >", 0)
		}
	}
	_ = prefix
	return model
}

// Index 小说数据列表（沿用 mac_art 表，镜像 PHP Art::data）。
// 筛选: check/type/level/status/lock/pic/wd/recycle/repeat。
func (c *ArtController) Index(r *ghttp.Request) {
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
		tableName := cfg.Database.Prefix + "art"
		model := artFilterWhere(r, db.Model(tableName), cfg, false)

		// 重名小说: 用临时表 tmpart（镜像 PHP）
		repeat := r.Get("repeat").String()
		if repeat != "" {
			ensureArtRepeatTable(db, cfg.Database.Prefix)
			repeatTable := cfg.Database.Prefix + "tmpart"
			model = model.LeftJoin(repeatTable, repeatTable+".name1 = "+tableName+".art_name").
				Where(repeatTable + ".name1 IS NOT NULL")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		order := "art_time desc"
		if repeat != "" {
			order = "art_name asc"
		}
		if v := strings.TrimSpace(r.Get("order").String()); v != "" {
			allowed := map[string]bool{"art_time": true, "art_id": true, "art_hits": true, "art_hits_month": true, "art_hits_week": true, "art_hits_day": true}
			if allowed[v] {
				order = v + " desc"
			}
		}
		records, _ := model.Order(order).Limit(limit).Offset(offset).All()

		// 分类名映射（小说/文章 mid=2），兼容旧表
		typeNameMap := map[string]string{}
		for _, tbl := range []string{typeTableByMid(2)} {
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
			// ismake: 静态生成状态（镜像 PHP）
			ismake := "1"
			if v, ok := record["art_time_make"]; ok {
				makeTime := gconv.Int64(v)
				artTime := gconv.Int64(record["art_time"])
				if makeTime < artTime {
					ismake = "0"
				}
			}
			item := g.Map{
				"art_id":     record["art_id"].String(),
				"art_name":   record["art_name"].String(),
				"art_sub":    record["art_sub"].String(),
				"art_en":     record["art_en"].String(),
				"type_id":    tid,
				"type_name":  typeNameMap[tid],
				"art_pic":    record["art_pic"].String(),
				"art_hits":   record["art_hits"].String(),
				"art_score":  record["art_score"].String(),
				"art_level":  record["art_level"].String(),
				"art_author": record["art_author"].String(),
				"art_time":   utils.FormatTime(gconv.Int64(record["art_time"])),
				"art_status": record["art_status"].String(),
				"art_lock":   record["art_lock"].String(),
				"ismake":     ismake,
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	param := artParamMap(r)
	param["order"] = r.Get("order").String()
	RenderAdminTpl(r, "admin/art/index.html", g.Map{
		"list":        list,
		"total":       total,
		"limit":       limit,
		"page":        page,
		"param":       param,
		"param_str":   r.URL.RawQuery,
		"type_tree":   GetTypeTreeByMid(2),
		"source_list": LoadConfigList("artsource"),
	})
}

// artParamMap 保留筛选参数供模板回显（page/limit 用占位符）。
func artParamMap(r *ghttp.Request) g.Map {
	param := g.Map{}
	for _, k := range []string{"type", "level", "status", "lock", "pic", "wd", "recycle", "repeat", "url", "points"} {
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

// ensureArtRepeatTable 创建并填充 tmpart 临时表用于重名检测（镜像 PHP Art::data repeat 分支）。
func ensureArtRepeatTable(db gdb.DB, prefix string) {
	ctx := gctx.New()
	_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS `"+prefix+"tmpart`")
	_, _ = db.Exec(ctx, "CREATE TABLE `"+prefix+"tmpart` (`id1` int unsigned DEFAULT NULL, `name1` varchar(1024) NOT NULL DEFAULT '') ENGINE=MyISAM")
	_, _ = db.Exec(ctx, "INSERT INTO `"+prefix+"tmpart` (SELECT min(art_id) AS id1, art_name AS name1 FROM `"+prefix+"art` WHERE art_recycle_time = 0 GROUP BY name1 HAVING COUNT(name1)>1)")
}

// Info 添加/编辑小说（镜像 PHP Art::info）。
func (c *ArtController) Info(r *ghttp.Request) {
	if r.Method == "POST" {
		c.Save(r)
		return
	}

	id := r.Get("id").Int()
	info := g.Map{
		"art_id":     0,
		"art_level":  0,
		"art_status": 0,
		"art_lock":   0,
		"type_id":    "",
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "art"
			record, err := db.Model(tableName).Where("art_id", id).One()
			if err == nil && record != nil {
				info = g.Map{}
				for k, v := range record {
					info[k] = v.String()
				}
				// 模板中与 int 字面量比较的字段保持 int
				info["art_id"] = record["art_id"].Int()
				info["art_level"] = record["art_level"].Int()
				info["art_lock"] = record["art_lock"].Int()
				info["art_status"] = record["art_status"].Int()
				info["type_id"] = record["type_id"].String()
			}
		}
	}

	chapters := parseReaderSources(gconv.String(info["art_chapter_from"]),
		gconv.String(info["art_chapter_url"]), "", gconv.String(info["art_chapter_note"]))
	if len(chapters) == 0 {
		chapters = parseReaderSources(gconv.String(info["art_play_from"]),
			gconv.String(info["art_play_url"]), gconv.String(info["art_play_server"]), gconv.String(info["art_play_note"]))
	}

	RenderAdminTpl(r, "admin/art/info.html", g.Map{
		"info":             info,
		"type_tree":        GetTypeTreeByMid(2),
		"art_chapter_list": chapters,
		"artsource_list":   LoadConfigList("artsource"),
	})
}

// Save 保存小说（新增或更新），镜像 PHP Art::saveData。
func (c *ArtController) Save(r *ghttp.Request) {
	id := r.Get("art_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "art"

	artName := r.Get("art_name").String()
	if artName == "" {
		// 兼容旧表单字段名
		artName = r.Get("art_title").String()
	}
	if artName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "小说标题不能为空"})
		return
	}

	playFroms := r.Get("art_chapter_from").Strings()
	playURLs := r.Get("art_chapter_url").Strings()
	playServers := r.Get("art_chapter_server").Strings()
	playNotes := r.Get("art_chapter_note").Strings()
	for i, from := range playFroms {
		playFroms[i] = normalizeSourceFrom(from)
	}
	playListJSON := SerializeSourceList(playFroms, playURLs, playServers, playNotes)
	_, playURL, playServer, playNote := SerializeSourceFields(playFroms, playURLs, playServers, playNotes)

	data := g.Map{
		"art_name":           artName,
		"art_sub":            r.Get("art_sub").String(),
		"art_en":             r.Get("art_en").String(),
		"art_letter":         r.Get("art_letter").String(),
		"art_color":          r.Get("art_color").String(),
		"art_from":           r.Get("art_from").String(),
		"art_tag":            r.Get("art_tag").String(),
		"art_class":          r.Get("art_class").String(),
		"art_remarks":        r.Get("art_remarks").String(),
		"art_pic":            r.Get("art_pic").String(),
		"art_pic_thumb":      r.Get("art_pic_thumb").String(),
		"art_pic_slide":      r.Get("art_pic_slide").String(),
		"art_pic_screenshot": r.Get("art_pic_screenshot").String(),
		"art_blurb":          r.Get("art_blurb").String(),
		"art_content":        r.Get("art_content").String(),
		"art_title":          r.Get("art_title").String(),
		"art_note":           r.Get("art_note").String(),
		"art_hits":           r.Get("art_hits").Int(),
		"art_hits_day":       r.Get("art_hits_day").Int(),
		"art_hits_week":      r.Get("art_hits_week").Int(),
		"art_hits_month":     r.Get("art_hits_month").Int(),
		"art_up":             r.Get("art_up").Int(),
		"art_down":           r.Get("art_down").Int(),
		"art_score":          r.Get("art_score").Float64(),
		"art_score_all":      r.Get("art_score_all").Int(),
		"art_score_num":      r.Get("art_score_num").Int(),
		"type_id":            r.Get("type_id").Int(),
		"art_level":          r.Get("art_level").Int(),
		"art_lock":           r.Get("art_lock").Int(),
		"art_jumpurl":        r.Get("art_jumpurl").String(),
		"art_tpl":            r.Get("art_tpl").String(),
		"art_author":         r.Get("art_author").String(),
		"art_rel_vod":        r.Get("art_rel_vod").String(),
		"art_rel_art":        r.Get("art_rel_art").String(),
		"art_pwd":            r.Get("art_pwd").String(),
		"art_pwd_url":        r.Get("art_pwd_url").String(),
		"art_points":         r.Get("art_points").Int(),
		"art_points_detail":  r.Get("art_points_detail").Int(),
		"art_douban_id":      r.Get("art_douban_id").Int(),
		"art_douban_score":   r.Get("art_douban_score").Float64(),
		"art_chapter_from":   playListJSON,
		"art_chapter_url":    playURL,
		"art_chapter_note":   playNote,
		"art_play_from":      playListJSON,
		"art_play_url":       playURL,
		"art_play_server":    playServer,
		"art_play_note":      playNote,
	}
	post := r.GetMap()
	if _, ok := post["art_status"]; ok {
		data["art_status"] = r.Get("art_status").Int()
	} else if id <= 0 {
		data["art_status"] = 1
	}

	// 同步 type_id_1（父分类）
	if tid := gconv.Int(data["type_id"]); tid > 0 {
		typeTable := typeTableByMid(2)
		tr, _ := db.Model(typeTable).Where("type_id", tid).One()
		pid := 0
		if tr != nil {
			pid = tr["type_pid"].Int()
		}
		data["type_id_1"] = pid
	}

	now := time.Now().Unix()
	if id > 0 {
		data["art_time"] = now
		_, err = db.Model(tableName).Where("art_id", id).Data(data).Update()
	} else {
		data["art_time"] = now
		data["art_time_add"] = now
		data["art_time_hits"] = now
		data["art_time_make"] = now
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// artIDsFromRequest accepts LayUI's ids[] checkboxes, comma-separated ids,
// repeated ids values, ids[] compatibility, or a single id. Only positive
// numeric article IDs are passed to the database.
func artIDsFromRequest(r *ghttp.Request) []int {
	rawValues := r.Get("ids").Strings()
	if r.Request != nil && r.Request.PostForm != nil {
		rawValues = append(rawValues, r.Request.PostForm["ids"]...)
		rawValues = append(rawValues, r.Request.PostForm["ids[]"]...)
	}
	if len(rawValues) == 0 {
		rawValues = r.Get("ids[]").Strings()
	}

	idList := make([]int, 0, len(rawValues))
	seen := make(map[int]bool)
	appendIDs := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.Atoi(part)
			if err != nil || id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			idList = append(idList, id)
		}
	}
	for _, raw := range rawValues {
		appendIDs(raw)
	}
	if len(idList) == 0 {
		appendIDs(r.Get("id").String())
	}
	sort.Ints(idList)
	return idList
}

// Del 删除小说（镜像 PHP Art::del）。
// ids 方式: 回收站或彻底删除（purge=1）。
// repeat 方式: 按 tmpart 重名表删除，retain=max 保留一条，否则全删。
func (c *ArtController) Del(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "art"

	idList := artIDsFromRequest(r)
	if len(idList) > 0 {
		result, err := db.Model(tableName).WhereIn("art_id", idList).Delete()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
			return
		}
		if result == nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: 数据库未返回结果"})
			return
		}
		affected, err := result.RowsAffected()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
			return
		}
		if affected == 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: 没有找到要删除的小说"})
			return
		}
		remaining, err := db.Model(tableName).WhereIn("art_id", idList).Count()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "删除校验失败: " + err.Error()})
			return
		}
		if remaining != 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("删除失败: 仍有 %d 条小说未删除", remaining)})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
		return
	}

	// 重名删除
	if r.Get("repeat").String() != "" {
		prefix := cfg.Database.Prefix
		ensureArtRepeatTable(db, prefix)
		retain := r.Get("retain").String()
		st := " not in "
		if retain == "max" {
			st = " in "
		}
		sql := "delete from `" + prefix + "art` where art_name in(select name1 from `" + prefix + "tmpart`) and art_id " + st + "(select id1 from `" + prefix + "tmpart`)"
		_, _ = db.Exec(gctx.New(), sql)
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
}

// Field 批量修改单个字段（镜像 PHP Art::field）。
// col 白名单: art_status/art_lock/art_level/art_hits/type_id。
// start/end 存在时按区间随机值。
func (c *ArtController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	start := r.Get("start").String()
	end := r.Get("end").String()

	allowed := map[string]bool{
		"art_status": true, "art_lock": true, "art_level": true,
		"art_hits": true, "type_id": true,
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
	tableName := cfg.Database.Prefix + "art"

	// 校验目标分类属于小说模块(type_mid=2)
	typePid := 0
	if col == "type_id" {
		tid := gconv.Int(val)
		tr, _ := db.Model(typeTableByMid(2)).Where("type_id", tid).One()
		if tid < 1 || tr == nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择小说分类"})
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
		_, err = db.Model(tableName).WhereIn("art_id", idList).Data(update).Update()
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
			_, _ = db.Model(tableName).Where("art_id", id).Data(g.Map{col: rnd}).Update()
		}
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// BatchPage 渲染批量操作表单页（镜像 PHP Art::batch GET）。
func (c *ArtController) BatchPage(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/art/batch.html", g.Map{
		"type_tree": GetTypeTreeByMid(2),
		"param":     artParamMap(r),
	})
}

// Batch 批量操作（镜像 PHP Art::batch POST）。
// 支持: ck_del(1回收/4删除)、ck_level、ck_status、ck_lock、ck_hits(随机)、ck_type、ck_replace。
// 分页循环处理，每页 limit 条，输出进度后跳转下一页（通过响应 HTML + JS 跳转）。
func (c *ArtController) Batch(r *ghttp.Request) {
	// 至少一个操作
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
	tableName := cfg.Database.Prefix + "art"

	// 批量删除 / 清空小说源
	if del := r.Get("ck_del").String(); del == "4" || del == "2" {
		model := artFilterWhere(r, db.Model(tableName), cfg, true).Where("art_id > 0")
		if del == "2" {
			_, err := model.Data(g.Map{"art_chapter_from": "", "art_chapter_url": "", "art_chapter_server": "", "art_chapter_note": "", "art_note": ""}).Update()
			if err != nil {
				c.batchRedirect(r, "清空小说源失败: "+err.Error())
				return
			}
			c.batchRedirect(r, "清空小说源成功")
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
		tr, _ := db.Model(typeTableByMid(2)).Where("type_id", batchTypeID).One()
		if batchTypeID < 1 || tr == nil {
			r.Response.Write(`<p style="color:red">请选择小说分类</p>`)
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

	model := artFilterWhere(r, db.Model(tableName), cfg, true)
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
	records, _ := model.Order("art_id desc").Limit(limit).Offset(offset).All()

	var sb strings.Builder
	sb.WriteString(`<style>body{font-size:12px;color:#333;line-height:21px}span{font-weight:bold;color:#FF0000}</style>`)
	sb.WriteString(fmt.Sprintf(`<p><font color=red>共 %d 条 / 每页 %d 条 / 共 %d 页 / 当前第 %d 页</font></p>`, total, limit, pageCount, page))

	for _, v := range records {
		artID := v["art_id"].String()
		update := g.Map{}
		des := artID + "," + v["art_name"].String()

		if r.Get("ck_level").String() != "" && r.Get("val_level").String() != "" {
			update["art_level"] = r.Get("val_level").Int()
			des += " 等级：" + r.Get("val_level").String() + "；"
		}
		if r.Get("ck_status").String() != "" && r.Get("val_status").String() != "" {
			update["art_status"] = r.Get("val_status").Int()
			des += " 状态：" + r.Get("val_status").String() + "；"
		}
		if r.Get("ck_lock").String() != "" && r.Get("val_lock").String() != "" {
			update["art_lock"] = r.Get("val_lock").Int()
			des += " 锁定：" + r.Get("val_lock").String() + "；"
		}
		if r.Get("ck_hits").String() != "" && r.Get("val_hits_min").String() != "" && r.Get("val_hits_max").String() != "" {
			min := gconv.Int(r.Get("val_hits_min").String())
			max := gconv.Int(r.Get("val_hits_max").String())
			hits := rand.Intn(max-min+1) + min
			update["art_hits"] = hits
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
			_, _ = db.Model(tableName).Where("art_id", artID).Data(update).Update()
		}
		sb.WriteString("<p>" + des + "</p>")
	}

	// 下一页跳转
	nextPage := page + 1
	nextURL := "?" + buildBatchNextQuery(r, nextPage, limit)
	r.Response.Write(sb.String())
	writeCollectJumpHTML(r, nextURL, collectTimespan())
}

// batchRedirect 输出提示并跳转回批量页。
func (c *ArtController) batchRedirect(r *ghttp.Request, msg string) {
	r.Response.Write(fmt.Sprintf(`<p>%s</p>`, msg))
	writeCollectJumpHTML(r, config.GetInstance().GetAdminPath()+"/art/batch", collectTimespan())
}

// buildBatchNextQuery 构造下一页 URL 查询串（保留筛选与操作参数）。
func buildBatchNextQuery(r *ghttp.Request, page, limit int) string {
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
func (c *ArtController) AiSeoGenerate(r *ghttp.Request) {
	handleAiSeoGenerate(r, "art")
}
