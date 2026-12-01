package controller

import (
	"fmt"
	"regexp"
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

type DramaController struct{}

func NewDramaController() *DramaController {
	return &DramaController{}
}

func (c *DramaController) Index(r *ghttp.Request) {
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

	// Scheduled items become live when their publish time is reached.
	PublishScheduledDramas()

	typeID := r.Get("type_id").Int()
	wd := r.Get("wd").String()
	status := r.Get("status").String()
	lock := r.Get("lock").String()
	level := r.Get("level").String()
	urlFilter := r.Get("url").String()       // 1=无播放地址
	pointsFilter := r.Get("points").String() // 1=需积分
	plotFilter := r.Get("plot").String()     // 1=有剧情
	repeatFilter := r.Get("repeat").String() // 1=重名

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		dramaTable := cfg.Database.Prefix + "drama"
		model := db.Model(dramaTable)

		// 无地址短剧: vod_play_from 为空（表示没有播放线路）
		if urlFilter == "1" {
			model = model.Where("(vod_play_from = '' OR vod_play_from IS NULL)")
		}

		// 需积分短剧
		if pointsFilter == "1" {
			model = model.Where("vod_points >", 0)
		}

		// 有剧情
		if plotFilter == "1" {
			model = model.Where("vod_plot", 1)
		}

		// 重名短剧: 关联 drama_repeat 辅助表
		if repeatFilter == "1" {
			ensureDramaRepeatTable(db, cfg.Database.Prefix)
			repeatTable := cfg.Database.Prefix + "drama_repeat"
			model = model.LeftJoin(repeatTable, repeatTable+".name1 = "+dramaTable+".vod_name").
				Where(repeatTable + ".name1 IS NOT NULL")
		}

		if typeID > 0 {
			model = model.Where("type_id", typeID)
		}
		if wd != "" {
			model = model.WhereLike("vod_name", "%"+wd+"%")
		}
		if status != "" {
			model = model.Where("vod_status", status)
		}
		if lock != "" {
			model = model.Where("vod_lock", lock)
		}
		if level != "" {
			model = model.Where("vod_level", level)
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("vod_time").Limit(limit).Offset(offset).All()

		for _, record := range records {
			item := g.Map{
				"vod_id":      record["vod_id"].String(),
				"vod_name":    record["vod_name"].String(),
				"vod_sub":     record["vod_sub"].String(),
				"type_id":     record["type_id"].String(),
				"vod_pic":     record["vod_pic"].String(),
				"vod_hits":    record["vod_hits"].String(),
				"vod_score":   record["vod_score"].String(),
				"vod_remarks": record["vod_remarks"].String(),
				"vod_level":   record["vod_level"].String(),
				"vod_status":  record["vod_status"].String(),
				"vod_lock":    record["vod_lock"].String(),
				"ismake":      record["vod_isend"].String(),
				"vod_time":    utils.FormatTime(record["vod_time"].Int64()),
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	param := g.Map{
		"status":  status,
		"lock":    lock,
		"level":   level,
		"wd":      wd,
		"type_id": r.Get("type_id").String(),
		"url":     urlFilter,
		"points":  pointsFilter,
		"plot":    plotFilter,
		"repeat":  repeatFilter,
	}

	RenderAdminTpl(r, "admin/drama/index.html", g.Map{
		"list":  list,
		"total": total,
		"limit": limit,
		"page":  page,
		"param": param,
	})
}

// ensureDramaRepeatTable creates and populates the drama_repeat helper table
// used by the "重名" (duplicate name) filter. Mirrors ensureVodRepeatTable.
func ensureDramaRepeatTable(db gdb.DB, prefix string) {
	ctx := gctx.New()

	createSQL := "CREATE TABLE IF NOT EXISTS `" + prefix + "drama_repeat` (" +
		"`id1` int(10) unsigned DEFAULT NULL," +
		"`name1` varchar(255) NOT NULL DEFAULT ''," +
		"KEY `idx_name1` (`name1`(100))" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"
	_, _ = db.Exec(ctx, createSQL)

	// Rebuild the duplicate-name index data on every request so newly added
	// dramas are immediately visible in the filter.
	_, _ = db.Exec(ctx, "TRUNCATE TABLE `"+prefix+"drama_repeat`")
	insertSQL := "INSERT INTO `" + prefix + "drama_repeat` (" +
		"SELECT MIN(vod_id) AS id1, vod_name AS name1 " +
		"FROM `" + prefix + "drama` " +
		"WHERE vod_recycle_time = 0 " +
		"GROUP BY vod_name " +
		"HAVING COUNT(vod_name) > 1" +
		")"
	_, _ = db.Exec(ctx, insertSQL)
}

// PublishScheduledDramas promotes dramas whose scheduled publish time has
// arrived. Called before list/batch operations so they show up immediately.
func PublishScheduledDramas() {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		return
	}
	_, _ = db.Model(cfg.Database.Prefix+"drama").
		Where("vod_status", 4).
		Where("vod_publish_time >", 0).
		Where("vod_publish_time <=", time.Now().Unix()).
		Data(g.Map{"vod_status": 1}).Update()
}

// applyDramaAuditRules applies active vod_audit_rule keyword/regex rules to
// drama saves. It is intentionally non-fatal: rule table errors are ignored.
func applyDramaAuditRules(db gdb.DB, prefix string, data g.Map) {
	if db == nil {
		return
	}
	records, err := db.Model(prefix+"vod_audit_rule").Where("rule_status", 1).OrderAsc("rule_sort").All()
	if err != nil {
		return
	}
	title := gconv.String(data["vod_name"])
	content := gconv.String(data["vod_content"])

	for _, record := range records {
		pattern := strings.TrimSpace(record["rule_pattern"].String())
		if pattern == "" {
			continue
		}
		matched := false
		switch record["rule_type"].String() {
		case "title_keyword":
			matched = strings.Contains(title, pattern)
		case "content_keyword":
			matched = strings.Contains(content, pattern)
		case "title_regex":
			re, err := regexp.Compile(pattern)
			matched = err == nil && re.MatchString(title)
		case "content_regex":
			re, err := regexp.Compile(pattern)
			matched = err == nil && re.MatchString(content)
		default:
			matched = strings.Contains(title, pattern) || strings.Contains(content, pattern)
		}
		if !matched {
			continue
		}

		remark := record["rule_name"].String()
		if remark == "" {
			remark = pattern
		}
		if detail := record["rule_remark"].String(); detail != "" {
			remark += "：" + detail
		}
		data["vod_status"] = 2
		data["vod_audit_remark"] = remark
		return
	}
}

// getDramaTypeTree returns only type_mid=13 (短剧) categories for drama forms.
// It queries the type table directly so categories whose parent belongs to
// another module are still shown instead of silently disappearing from the
// dropdown.
func getDramaTypeTree() []g.Map {
	result := []g.Map{}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return result
	}
	cfg := config.GetInstance()
	records, _ := db.Model(cfg.Database.Prefix+"type").
		Where("type_mid", 13).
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
			"type_mid":  record["type_mid"].String(),
			"type_pid":  record["type_pid"].String(),
			"child":     []g.Map{},
		}
		if pid == 0 {
			rootIDs = append(rootIDs, id)
		}
	}
	// 父分类不属于短剧模块时，把它当作顶级分类展示。
	for _, record := range records {
		id := record["type_id"].Int()
		pid := record["type_pid"].Int()
		if pid > 0 {
			if _, ok := items[pid]; !ok {
				rootIDs = append(rootIDs, id)
			}
		}
	}
	for _, record := range records {
		parentID := record["type_pid"].Int()
		childID := record["type_id"].Int()
		if parentID <= 0 {
			continue
		}
		if parent, ok := items[parentID]; ok {
			children, _ := parent["child"].([]g.Map)
			parent["child"] = append(children, items[childID])
		}
	}
	for _, id := range rootIDs {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	return result
}

// syncDramaVodID keeps the vod_* id aligned with the legacy auto-increment
// drama_id primary key after an insert.
func syncDramaVodID(db gdb.DB, tableName string, result interface{ LastInsertId() (int64, error) }) {
	if db == nil || result == nil {
		return
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return
	}
	_, _ = db.Model(tableName).Where("drama_id", id).Data(g.Map{"vod_id": id}).Update()
}

func (c *DramaController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{
		"vod_id":           "0",
		"vod_level":        "0",
		"vod_status":       "0",
		"vod_lock":         "0",
		"vod_publish_time": "0",
	}
	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "drama"
			record, err := db.Model(tableName).Where("vod_id", id).One()
			if err == nil && record != nil {
				for k, v := range record {
					info[k] = v.String()
				}
			}
		}
	}

	// Parse play/down lists from JSON stored in *_from fields
	vodPlayList := ParseSourceList(gconv.String(info["vod_play_from"]))
	vodDownList := ParseSourceList(gconv.String(info["vod_down_from"]))

	// Load player/downer/server lists from config
	playerList := LoadConfigList("dramaplayer")
	downerList := LoadConfigList("voddowner")
	serverList := LoadConfigList("vodserver")

	RenderAdminTpl(r, "admin/drama/info.html", g.Map{
		"info":          info,
		"type_tree":     getDramaTypeTree(),
		"vod_play_list": vodPlayList,
		"vod_down_list": vodDownList,
		"player_list":   playerList,
		"downer_list":   downerList,
		"server_list":   serverList,
	})
}

func (c *DramaController) Save(r *ghttp.Request) {
	id := r.Get("vod_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "drama"

	// Build data map from form
	data := g.Map{
		"vod_name":           r.Get("vod_name").String(),
		"vod_sub":            r.Get("vod_sub").String(),
		"vod_en":             r.Get("vod_en").String(),
		"vod_letter":         r.Get("vod_letter").String(),
		"vod_color":          r.Get("vod_color").String(),
		"vod_tag":            r.Get("vod_tag").String(),
		"vod_class":          r.Get("vod_class").String(),
		"vod_pic":            r.Get("vod_pic").String(),
		"vod_pic_thumb":      r.Get("vod_pic_thumb").String(),
		"vod_pic_slide":      r.Get("vod_pic_slide").String(),
		"vod_pic_original":   r.Get("vod_pic_original").String(),
		"vod_pic_screenshot": r.Get("vod_pic_screenshot").String(),
		"vod_actor":          r.Get("vod_actor").String(),
		"vod_director":       r.Get("vod_director").String(),
		"vod_writer":         r.Get("vod_writer").String(),
		"vod_behind":         r.Get("vod_behind").String(),
		"vod_blurb":          r.Get("vod_blurb").String(),
		"vod_remarks":        r.Get("vod_remarks").String(),
		"vod_pubdate":        r.Get("vod_pubdate").String(),
		"vod_total":          r.Get("vod_total").Int(),
		"vod_serial":         r.Get("vod_serial").String(),
		"vod_tv":             r.Get("vod_tv").String(),
		"vod_weekday":        r.Get("vod_weekday").String(),
		"vod_area":           r.Get("vod_area").String(),
		"vod_lang":           r.Get("vod_lang").String(),
		"vod_year":           r.Get("vod_year").String(),
		"vod_version":        r.Get("vod_version").String(),
		"vod_state":          r.Get("vod_state").String(),
		"vod_author":         r.Get("vod_author").String(),
		"vod_jumpurl":        r.Get("vod_jumpurl").String(),
		"vod_tpl":            r.Get("vod_tpl").String(),
		"vod_tpl_play":       r.Get("vod_tpl_play").String(),
		"vod_tpl_down":       r.Get("vod_tpl_down").String(),
		"vod_isend":          r.Get("vod_isend").Int(),
		"vod_lock":           r.Get("vod_lock").Int(),
		"vod_level":          r.Get("vod_level").Int(),
		"vod_copyright":      r.Get("vod_copyright").Int(),
		"vod_points":         r.Get("vod_points").Int(),
		"vod_points_play":    r.Get("vod_points_play").Int(),
		"vod_points_down":    r.Get("vod_points_down").Int(),
		"vod_hits":           r.Get("vod_hits").Int(),
		"vod_hits_day":       r.Get("vod_hits_day").Int(),
		"vod_hits_week":      r.Get("vod_hits_week").Int(),
		"vod_hits_month":     r.Get("vod_hits_month").Int(),
		"vod_duration":       r.Get("vod_duration").String(),
		"vod_up":             r.Get("vod_up").Int(),
		"vod_down":           r.Get("vod_down").Int(),
		"vod_score":          r.Get("vod_score").Float64(),
		"vod_score_all":      r.Get("vod_score_all").Int(),
		"vod_score_num":      r.Get("vod_score_num").Int(),
		"vod_trysee":         r.Get("vod_trysee").Int(),
		"vod_douban_id":      r.Get("vod_douban_id").Int(),
		"vod_douban_score":   r.Get("vod_douban_score").Float64(),
		"vod_reurl":          r.Get("vod_reurl").String(),
		"vod_rel_vod":        r.Get("vod_rel_vod").String(),
		"vod_rel_art":        r.Get("vod_rel_art").String(),
		"vod_pwd":            r.Get("vod_pwd").String(),
		"vod_pwd_url":        r.Get("vod_pwd_url").String(),
		"vod_pwd_play":       r.Get("vod_pwd_play").String(),
		"vod_pwd_play_url":   r.Get("vod_pwd_play_url").String(),
		"vod_pwd_down":       r.Get("vod_pwd_down").String(),
		"vod_pwd_down_url":   r.Get("vod_pwd_down_url").String(),
		"vod_content":        r.Get("vod_content").String(),
		"vod_play_from": SerializeSourceList(
			r.Get("vod_play_from").Strings(),
			r.Get("vod_play_url").Strings(),
			r.Get("vod_play_server").Strings(),
			r.Get("vod_play_note").Strings(),
		),
		"vod_down_from": SerializeSourceList(
			r.Get("vod_down_from").Strings(),
			r.Get("vod_down_url").Strings(),
			r.Get("vod_down_server").Strings(),
			r.Get("vod_down_note").Strings(),
		),
		"vod_plot":         r.Get("vod_plot").Int(),
		"vod_plot_name":    r.Get("vod_plot_name").String(),
		"vod_plot_detail":  r.Get("vod_plot_detail").String(),
		"type_id":          r.Get("type_id").Int(),
		"type_id_1":        r.Get("type_id_1").Int(),
		"group_id":         r.Get("group_id").Int(),
		"vod_status":       r.Get("vod_status").Int(),
		"vod_audit_remark": r.Get("vod_audit_remark").String(),
		"vod_publish_time": r.Get("vod_publish_time").Int64(),
	}

	if data["vod_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "短剧名称不能为空"})
		return
	}

	// 审核规则: 命中违禁词时转为驳回状态（不阻断保存）
	applyDramaAuditRules(db, cfg.Database.Prefix, data)

	// 父分类与视频模块保持一致，仅从短剧(type_mid=13)分类中查找
	if typeID := gconv.Int(data["type_id"]); typeID > 0 {
		typeRecord, _ := db.Model(cfg.Database.Prefix+"type").
			Where("type_id", typeID).Where("type_mid", 13).One()
		if typeRecord != nil {
			data["type_id_1"] = typeRecord["type_pid"].Int()
		}
	}
	// The drama table has its own canonical drama_* columns as well as
	// compatibility vod_* columns used by existing APP/API clients.
	data = withDramaFields(data)

	if id > 0 {
		data["vod_time"] = utils.GenRandomNumbers(10)
		_, err = db.Model(tableName).Where("vod_id", id).Data(data).Update()
	} else {
		data["vod_time"] = utils.GenRandomNumbers(10)
		data["vod_time_add"] = utils.GenRandomNumbers(10)
		var result interface{ LastInsertId() (int64, error) }
		result, err = db.Model(tableName).Data(data).Insert()
		if err == nil {
			syncDramaVodID(db, tableName, result)
		}
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *DramaController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Ints()
	if len(ids) == 0 {
		id := r.Get("id").Int()
		if id > 0 {
			ids = []int{id}
		}
	}

	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "drama"
	_, err = db.Model(tableName).WhereIn("vod_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

func (c *DramaController) Field(r *ghttp.Request) {
	col := r.Get("col").String()
	val := r.Get("val").String()
	ids := r.Get("ids").Strings()

	if col == "" || len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "drama"
	_, err = db.Model(tableName).WhereIn("vod_id", ids).Data(g.Map{col: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

func (c *DramaController) Batch(r *ghttp.Request) {
	// Make sure scheduled items are live before any batch operation.
	PublishScheduledDramas()

	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要操作的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "drama"
	ct := r.Get("ct").String()
	val := r.Get("val").String()

	if ct == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	_, err = db.Model(tableName).WhereIn("vod_id", ids).Data(g.Map{ct: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "批量操作失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "批量操作成功"})
}

func (c *DramaController) Audit(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	status := r.Get("status").Int()

	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要审核的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "drama"
	_, err = db.Model(tableName).WhereIn("vod_id", ids).Data(withDramaFields(g.Map{"vod_status": status})).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "审核失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "审核成功"})
}

func (c *DramaController) SelectStatus(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/drama/select_status.html", g.Map{})
}

// BatchPage renders the batch operations form page for drama (mid=13, 短剧).
// Overrides player_list to use dramaplayer config (default is vodplayer).
func (c *DramaController) BatchPage(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/drama/batch.html", g.Map{
		"type_tree":   getDramaTypeTree(),
		"player_list": LoadConfigList("dramaplayer"),
	})
}

// dramaBuildListPage builds the HTML for drama list (unused but reserved for future)
func dramaBuildListPage(list []g.Map, total, page, limit int, typeTree []g.Map, typeID int, wd string) string {
	_ = fmt.Sprintf("%d", total)
	return ""
}
