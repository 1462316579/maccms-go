package controller

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// CollectController mirrors the original maccmsv10 application\admin\controller\Collect.
type CollectController struct{}

func NewCollectController() *CollectController {
	return &CollectController{}
}

var legacyCollectBindMigrationOnce sync.Once

// collectBindFlag returns the bind key prefix for a collection source.
// Bindings must be isolated per source: several sources may share the same
// collection URL but must not share category bindings. Sources opened without
// an id (the "add collection interface" preview) keep the legacy URL hash so
// that bindings already configured for that URL are still displayed there.
func collectBindFlag(collectID string) string {
	if collectID == "" || collectID == "0" {
		return ""
	}
	return "c" + collectID
}

// migrateLegacyCollectBindings copies URL-hash bindings to the per-source
// namespace for sources whose URL is unique. Sources sharing a URL are left
// untouched so their bindings can no longer leak into each other.
func migrateLegacyCollectBindings() {
	legacyCollectBindMigrationOnce.Do(func() {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			return
		}
		bind, ok := cfgData["bind"].(map[string]interface{})
		if !ok || len(bind) == 0 {
			return
		}

		cfg := config.GetInstance()
		db, err := service.GetDB()
		if err != nil || db == nil {
			return
		}
		records, err := db.Model(cfg.Database.Prefix+"collect").Fields("collect_id", "collect_url").All()
		if err != nil {
			return
		}

		type source struct {
			id  string
			url string
		}
		sources := make([]source, 0, len(records))
		urlCount := map[string]int{}
		for _, record := range records {
			u := record["collect_url"].String()
			if u == "" {
				continue
			}
			id := record["collect_id"].String()
			sources = append(sources, source{id: id, url: u})
			urlCount[u]++
		}

		changed := false
		for _, s := range sources {
			if urlCount[s.url] != 1 {
				continue
			}
			legacyPrefix := fmt.Sprintf("%x_", md5.Sum([]byte(s.url)))
			targetPrefix := collectBindFlag(s.id) + "_"
			for key, value := range bind {
				if !strings.HasPrefix(key, legacyPrefix) {
					continue
				}
				newKey := targetPrefix + strings.TrimPrefix(key, legacyPrefix)
				if _, exists := bind[newKey]; exists {
					continue
				}
				bind[newKey] = value
				changed = true
			}
		}
		if changed {
			cfgData["bind"] = bind
			if saveMaccmsConfig(cfgData) == nil {
				ResetMaccmsConfigCache()
			}
		}
	})
}

// Index lists all collect sources. Mirrors Collect::index() in PHP.
func (c *CollectController) Index(r *ghttp.Request) {
	migrateLegacyCollectBindings()

	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 100
	}

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "collect"
		model := db.Model(tableName)
		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("collect_id").Limit(limit).Offset(offset).All()
		for _, record := range records {
			item := g.Map{}
			for k, v := range record {
				item[k] = v.Val()
			}
			// Use string values for template eq/ne comparisons (template converter
			// quotes numeric literals as strings, so values must also be strings)
			item["collect_type"] = record["collect_type"].String()
			item["collect_mid"] = record["collect_mid"].String()
			if item["collect_mid"] == "11" {
				item["collect_mid"] = "1"
			}
			item["collect_opt"] = record["collect_opt"].String()
			item["collect_filter"] = record["collect_filter"].String()
			item["collect_sync_pic_opt"] = record["collect_sync_pic_opt"].String()
			// Bindings are scoped to the source id. Sources sharing the same
			// URL must not display each other's bound categories.
			item["cjflag"] = collectBindFlag(record["collect_id"].String())
			// Base64 encode collect_param (matches PHP base64_encode($vo.collect_param))
			cp := record["collect_param"].String()
			if cp != "" {
				item["collect_param_b64"] = base64.StdEncoding.EncodeToString([]byte(cp))
			} else {
				item["collect_param_b64"] = ""
			}
			list = append(list, item)
		}
	}
	if list == nil {
		list = []interface{}{}
	}

	paramMap := r.GetMap()
	if paramMap == nil {
		paramMap = g.Map{}
	}
	paramMap["page"] = page
	paramMap["limit"] = limit

	RenderAdminTpl(r, "admin/collect/index.html", g.Map{
		"list":                  list,
		"total":                 total,
		"page":                  page,
		"limit":                 limit,
		"param":                 paramMap,
		"collect_break_vod":     "",
		"collect_break_art":     "",
		"collect_break_actor":   "",
		"collect_break_role":    "",
		"collect_break_website": "",
		"collect_break_manga":   "",
	})
}

// Info shows the edit form for a collect source. Mirrors Collect::info().
func (c *CollectController) Info(r *ghttp.Request) {
	infoData := g.Map{
		"collect_id":           0,
		"collect_name":         "",
		"collect_url":          "",
		"collect_param":        "",
		"collect_type":         1,
		"collect_mid":          1,
		"collect_opt":          0,
		"collect_filter":       0,
		"collect_filter_from":  "",
		"collect_filter_year":  "",
		"collect_sync_pic_opt": 0,
	}

	id := r.Get("id").Int()
	if id > 0 {
		cfg := config.GetInstance()
		db, dbErr := service.GetDB()
		if dbErr == nil && db != nil {
			tableName := cfg.Database.Prefix + "collect"
			record, err := db.Model(tableName).Where("collect_id", id).One()
			if err == nil && record != nil {
				for k, v := range record {
					infoData[k] = v.Val()
				}
				infoData["collect_id"] = record["collect_id"].Int()
				infoData["collect_type"] = record["collect_type"].Int()
				infoData["collect_mid"] = record["collect_mid"].Int()
				infoData["collect_opt"] = record["collect_opt"].Int()
				infoData["collect_filter"] = record["collect_filter"].Int()
				infoData["collect_sync_pic_opt"] = record["collect_sync_pic_opt"].Int()
			}
		}
	}
	if gconv.Int(infoData["collect_mid"]) == 11 {
		infoData["collect_mid"] = 1
	}

	RenderAdminTpl(r, "admin/collect/info.html", g.Map{
		"info": infoData,
	})
}

// Save creates or updates a collect source. Mirrors Collect::info() POST.
func (c *CollectController) Save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "collect"

	id := r.Get("collect_id").Int()
	collectMid := r.Get("collect_mid").Int()
	if collectMid == 11 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "网站资源请使用网站采集功能"})
		return
	}
	data := g.Map{
		"collect_name":         r.Get("collect_name").String(),
		"collect_url":          r.Get("collect_url").String(),
		"collect_param":        r.Get("collect_param").String(),
		"collect_type":         r.Get("collect_type").Int(),
		"collect_mid":          collectMid,
		"collect_opt":          r.Get("collect_opt").Int(),
		"collect_filter":       r.Get("collect_filter").Int(),
		"collect_filter_from":  r.Get("collect_filter_from").String(),
		"collect_filter_year":  r.Get("collect_filter_year").String(),
		"collect_sync_pic_opt": r.Get("collect_sync_pic_opt").Int(),
	}

	if id > 0 {
		_, err = db.Model(tableName).Where("collect_id", id).Data(data).Update()
	} else {
		_, err = db.Model(tableName).Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del removes collect sources by ids. Mirrors Collect::del().
func (c *CollectController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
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
	tableName := cfg.Database.Prefix + "collect"
	var idInterfaces []interface{}
	for _, id := range ids {
		idInterfaces = append(idInterfaces, id)
	}
	_, err = db.Model(tableName).WhereIn("collect_id", idInterfaces).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// ClearBind clears category bindings. Mirrors Collect::clearbind().
func (c *CollectController) ClearBind(r *ghttp.Request) {
	rawIDs := append(r.Get("ids").Strings(), r.Get("ids[]").Strings()...)
	ids := make([]string, 0, len(rawIDs))
	for _, raw := range rawIDs {
		for _, id := range strings.Split(raw, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
	}
	cjflag := r.Get("cjflag").String()
	if len(ids) == 0 && cjflag == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要清空绑定的采集接口"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData != nil {
		if bind, ok := cfgData["bind"].(map[string]interface{}); ok {
			for _, id := range ids {
				prefix := collectBindFlag(strings.TrimSpace(id)) + "_"
				for k := range bind {
					if strings.HasPrefix(k, prefix) {
						delete(bind, k)
					}
				}
			}
			if cjflag != "" {
				prefix := cjflag + "_"
				for k := range bind {
					if strings.HasPrefix(k, prefix) {
						delete(bind, k)
					}
				}
			}
			cfgData["bind"] = bind
			if err := saveMaccmsConfig(cfgData); err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "清空失败: " + err.Error()})
				return
			}
			ResetMaccmsConfigCache()
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "分类绑定已清空"})
}

// Bind saves a category binding. Mirrors Collect::bind() in PHP.
// Receives col (bind key) and val (local type id) from POST.
// Saves to maccms_config.json["bind"] and returns JSON with status.
func (c *CollectController) Bind(r *ghttp.Request) {
	col := r.Get("col").String()
	val := r.Get("val").String()

	if col == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	// Load current config
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	// Get or create bind map
	bind, ok := cfgData["bind"].(map[string]interface{})
	if !ok {
		bind = map[string]interface{}{}
	}

	// Set the binding value
	if val != "" && val != "0" {
		bind[col] = val
	} else {
		delete(bind, col)
	}
	cfgData["bind"] = bind

	// Save config
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
		return
	}

	// Build response data (mirrors PHP)
	data := g.Map{
		"id":              col,
		"st":              0,
		"local_type_id":   val,
		"local_type_name": "",
	}
	if val != "" && val != "0" {
		data["st"] = 1
		typeList := loadTypeList()
		if localType, ok := typeList[val]; ok {
			if name, ok := localType["type_name"]; ok {
				data["local_type_name"] = fmt.Sprintf("%v", name)
			} else {
				data["local_type_name"] = "未知分类"
			}
		} else {
			data["local_type_name"] = "未知分类"
		}
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "保存成功",
		"data": data,
	})
}

// Load redirects to the break-point collection URL. Mirrors Collect::load().
func (c *CollectController) Load(r *ghttp.Request) {
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/collect/index")
}

// Api shows the collection interface: fetches data from the CJ URL and
// displays a list of videos/articles for the user to select and collect.
// Mirrors Collect::api() in PHP. Dispatches by mid to type-specific handlers
// (vod=1, art=2, actor=8, role=9, website=11, manga=12).
func (c *CollectController) Api(r *ghttp.Request) {
	// PREFER looking up cjurl from database by collect_id.
	cjurl := ""
	collectID := r.Get("id").Int()
	dbStatus := "not_attempted"
	if collectID > 0 {
		cfg := config.GetInstance()
		db, err := service.GetDB()
		if err != nil {
			dbStatus = "GetDB_error: " + err.Error()
		} else if db == nil {
			dbStatus = "db_nil"
		} else {
			tableName := cfg.Database.Prefix + "collect"
			record, err := db.Model(tableName).Where("collect_id", collectID).One()
			if err != nil {
				dbStatus = "query_error: " + err.Error()
			} else if record == nil {
				dbStatus = "record_nil"
			} else if record.IsEmpty() {
				dbStatus = "record_empty"
			} else {
				cjurl = record["collect_url"].String()
				dbStatus = "ok, cjurl_len=" + gconv.String(len(cjurl))
			}
		}
	} else {
		dbStatus = "id_le_0 (id=" + gconv.String(collectID) + ")"
	}

	// Fallback: use cjurl parameter if id lookup failed
	if cjurl == "" {
		cjurl = r.Get("cjurl").String()
	}

	if cjurl == "" {
		r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		r.Response.Write(fmt.Sprintf(
			"采集地址为空<br>--- 诊断信息 ---<br>"+
				"URL: %s<br>"+
				"id参数: %d<br>"+
				"DB状态: %s<br>"+
				"cjurl参数: %s<br>",
			r.URL.String(),
			collectID,
			dbStatus,
			r.Get("cjurl").String(),
		))
		return
	}

	mid := r.Get("mid").String()
	if mid == "" {
		mid = r.Get("tab").String()
	}
	// Default to vod
	if mid == "" || mid == "0" {
		mid = "1"
	}
	if mid == "11" || mid == "website" {
		r.Response.Write("网站资源请使用网站采集功能")
		return
	}

	// Dispatch by mid to type-specific handler
	switch mid {
	case "1", "vod":
		c.apiVod(r, cjurl)
	case "2", "art":
		c.apiArt(r, cjurl)
	case "8", "actor":
		c.apiActor(r, cjurl)
	case "9", "role":
		c.apiRole(r, cjurl)
	case "12", "manga":
		c.apiManga(r, cjurl)
	case "13", "drama":
		c.apiDrama(r, cjurl)
	default:
		// Unknown mid, default to vod
		c.apiVod(r, cjurl)
	}
}

// buildCollectParam builds the param map from request for a given type.
func (c *CollectController) buildCollectParam(r *ghttp.Request, cjurl, defaultType string) g.Map {
	pageStr := r.Get("page").String()
	if pageStr == "" {
		pageStr = r.Get("pg").String()
	}
	// Treat non-numeric page (e.g. "{page}" placeholder) as empty -> defaults to "1"
	// Mirrors PHP: $url_param['pg'] = is_numeric($param['page']) ? $param['page'] : '';
	if !isNumeric(pageStr) {
		pageStr = ""
	}
	if pageStr == "" {
		pageStr = "1"
	}
	limitStr := r.Get("limit").String()
	// Also treat non-numeric limit as empty
	if !isNumeric(limitStr) {
		limitStr = ""
	}

	cjflag := r.Get("cjflag").String()

	// Only an explicit id scopes the bindings to one source. Requests without
	// an id (the add/preview flow) keep the URL-hash binding namespace.
	collectIDStr := r.Get("id").String()
	if collectIDStr == "0" {
		collectIDStr = ""
	}
	if flag := collectBindFlag(collectIDStr); flag != "" {
		cjflag = flag
	} else if cjflag == "" && cjurl != "" {
		h := md5.Sum([]byte(cjurl))
		cjflag = fmt.Sprintf("%x", h)
	}

	param := g.Map{
		"cjurl":  cjurl,
		"cjflag": cjflag,
		"id":     collectIDStr,
		"ac":     r.Get("ac").String(),
		"t":      r.Get("t").String(),
		"page":   pageStr,
		"h":      r.Get("h").String(),
		"ids":    r.Get("ids").String(),
		"wd":     r.Get("wd").String(),
		"param":  r.Get("param").String(),
		"type":   r.Get("type").String(),
		"mid":    r.Get("mid").String(),
		"limit":  limitStr,
	}
	if param["type"] == "" {
		param["type"] = defaultType
	}
	// The module default also applies to mid (drama uses 13, not the video 1).
	if param["mid"] == "" || param["mid"] == "0" {
		param["mid"] = defaultType
	}
	return param
}

// filterTypeListByMid keeps only local categories belonging to one module.
// Collection binding must never resolve a novel/comic/drama category from a
// different module.
func filterTypeListByMid(typeList map[string]map[string]interface{}, mid string) {
	for id, item := range typeList {
		if gconv.String(item["type_mid"]) != mid {
			delete(typeList, id)
		}
	}
}

// applyBindLogic applies the bind configuration to the type list, marking
// isbind=1 for categories that have been bound, and setting local_type_id
// and local_type_name. Mirrors the PHP logic in Collect::vod/art/etc.
func (c *CollectController) applyBindLogic(typeList []interface{}, cjflag string) []interface{} {
	bindList := loadBindConfig()
	typeCache := loadTypeList()

	for i, v := range typeList {
		item, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		typeID := ""
		if id, ok := item["type_id"]; ok {
			typeID = fmt.Sprintf("%v", id)
		}
		key := cjflag + "_" + typeID
		localID := bindList[key]
		if localID != "" && localID != "0" {
			item["isbind"] = "1"
			item["local_type_id"] = localID
			if localType, ok := typeCache[localID]; ok {
				if name, ok := localType["type_name"]; ok {
					item["local_type_name"] = fmt.Sprintf("%v", name)
				} else {
					item["local_type_name"] = "未知分类"
				}
			} else {
				item["local_type_name"] = "未知分类"
			}
		} else {
			item["isbind"] = "0"
		}
		typeList[i] = item
	}
	return typeList
}

// apiVod handles the collection interface for vod (video) type.
func (c *CollectController) apiVod(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	param["mid"] = "1"

	// When ac != "list", we are in collection mode (cjsel/cjday/cjall/cj):
	// fetch data from remote API and save to database, streaming progress.
	ac := gconv.String(param["ac"])
	if ac != "list" && ac != "" {
		c.collectVodData(r, param)
		return
	}

	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/vod.html")
}

// apiArt handles the collection interface for art (article) type.
func (c *CollectController) apiArt(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	param["mid"] = "2"

	ac := gconv.String(param["ac"])
	if ac != "list" && ac != "" {
		c.collectArtData(r, param)
		return
	}

	res := c.collectVod(param) // use generic collector
	c.renderCollectResponse(r, param, res, "admin/collect/art.html")
}

// apiActor handles the collection interface for actor type.
func (c *CollectController) apiActor(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/actor.html")
}

// apiRole handles the collection interface for role type.
func (c *CollectController) apiRole(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/role.html")
}

// apiWebsite handles the collection interface for website type.
func (c *CollectController) apiWebsite(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/website.html")
}

// apiManga handles the collection interface for manga type.
func (c *CollectController) apiManga(r *ghttp.Request, cjurl string) {
	param := c.buildCollectParam(r, cjurl, "1")
	param["mid"] = "12"

	ac := gconv.String(param["ac"])
	if ac != "list" && ac != "" {
		c.collectMangaData(r, param)
		return
	}

	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/manga.html")
}

// apiDrama handles the collection interface for drama (短剧) type.
func (c *CollectController) apiDrama(r *ghttp.Request, cjurl string) {
	// Drama categories are type_mid=13 and data is written to {prefix}drama
	// using vod_* fields, but the collection mid must not default to video (1).
	param := c.buildCollectParam(r, cjurl, "13")
	param["mid"] = "13"

	ac := gconv.String(param["ac"])
	if ac != "list" && ac != "" {
		c.collectVodData(r, param) // drama uses same field structure as vod
		return
	}

	res := c.collectVod(param)
	c.renderCollectResponse(r, param, res, "admin/collect/vod.html")
}

// renderCollectResponse renders the collection interface template with
// bind logic applied to the type list.
func (c *CollectController) renderCollectResponse(r *ghttp.Request, param g.Map, res g.Map, tplPath string) {
	code, _ := res["code"].(int)
	if code != 1 {
		msg, _ := res["msg"].(string)
		r.Response.Write("采集失败: " + msg)
		return
	}

	pageInfo := g.Map{}
	if p, ok := res["page"].(map[string]interface{}); ok {
		pageInfo = p
	} else if p, ok := res["page"].(g.Map); ok {
		pageInfo = p
	}

	var dataList []interface{}
	if d, ok := res["data"].([]interface{}); ok {
		dataList = d
	}
	if dataList == nil {
		dataList = []interface{}{}
	}

	typeListRaw := []interface{}{}
	if t, ok := res["type"].([]interface{}); ok {
		typeListRaw = t
	}
	// Apply bind logic to the type list (mirrors PHP behavior)
	typeList := c.applyBindLogic(typeListRaw, gconv.String(param["cjflag"]))
	if typeList == nil {
		typeList = []interface{}{}
	}

	page := gconv.String(param["page"])
	if page == "" {
		page = "1"
	}
	// Note: Do NOT override page from API response (pageInfo["page"]).
	// The remote API may return page=1 even when requesting page 2.
	// Use the requested page value to ensure pagination works correctly.

	limit := gconv.String(param["limit"])
	total := "0"
	pageCount := "1"
	if v, ok := pageInfo["recordcount"]; ok {
		total = gconv.String(v)
	}
	if v, ok := pageInfo["pagecount"]; ok {
		pageCount = gconv.String(v)
	}
	// If limit not set in param, use pagesize from page info (mirrors PHP: $res['page']['pagesize'])
	if limit == "" {
		if v, ok := pageInfo["pagesize"]; ok {
			limit = gconv.String(v)
		}
	}
	if limit == "" {
		limit = "20"
	}

	// Build param_str with {page} and {limit} placeholders (mirrors PHP)
	paramForURL := g.Map{}
	for k, v := range param {
		paramForURL[k] = v
	}
	paramForURL["page"] = "{page}"
	paramForURL["limit"] = "{limit}"
	paramStr := buildQueryParam(paramForURL)

	// Build p1_str: param with 'ac' and 'cjurl' removed (mirrors PHP template inline code).
	// cjurl is excluded because Go uses collect_id for DB lookup (avoids URL encoding issues).
	// page/limit are kept as {page}/{limit} placeholders; the backend treats non-numeric
	// page as page 1 (mirrors PHP is_numeric() check).
	p1ForURL := g.Map{}
	for k, v := range param {
		if k == "ac" || k == "cjurl" {
			continue
		}
		p1ForURL[k] = v
	}
	p1ForURL["page"] = "{page}"
	p1ForURL["limit"] = "{limit}"
	p1Str := buildQueryParam(p1ForURL)

	// Also build param with {page}/{limit} for template use (mirrors PHP $param assignment)
	paramForTpl := g.Map{}
	for k, v := range param {
		paramForTpl[k] = v
	}
	paramForTpl["page"] = "{page}"
	paramForTpl["limit"] = "{limit}"

	cjurlRaw := gconv.String(param["cjurl"])
	collectID := gconv.String(param["id"])

	RenderAdminTpl(r, tplPath, g.Map{
		"list":       dataList,
		"type":       typeList,
		"page":       page,
		"pageNow":    page,
		"pageCount":  pageCount,
		"limit":      limit,
		"total":      total,
		"param":      paramForTpl,
		"param_str":  paramStr,
		"p1_str":     p1Str,
		"cjurl":      cjurlRaw,
		"collect_id": collectID,
		"mid":        gconv.String(param["mid"]),
		"type_list":  typeList,
	})
}

// buildQueryParam builds a URL query string from a map.
func buildQueryParam(m g.Map) string {
	q := url.Values{}
	for k, v := range m {
		s := gconv.String(v)
		if s != "" {
			q.Set(k, s)
		}
	}
	return q.Encode()
}

// Test tests a custom interface URL. Mirrors Collect::test() in PHP.
// It calls model('Collect')->vod($param) which tries JSON first, then XML.
// Returns JSON {code:1, msg:"json"/"xml"} on success or {code:>1, msg:err} on failure.
func (c *CollectController) Test(r *ghttp.Request) {
	param := g.Map{
		"cjurl":  r.Get("cjurl").String(),
		"cjflag": r.Get("cjflag").String(),
		"ac":     r.Get("ac").String(),
		"t":      r.Get("t").String(),
		"page":   r.Get("page").String(),
		"h":      r.Get("h").String(),
		"ids":    r.Get("ids").String(),
		"wd":     r.Get("wd").String(),
		"param":  r.Get("param").String(),
		"type":   r.Get("type").String(),
	}
	res := c.collectVod(param)
	r.Response.WriteJson(res)
}

// dramaColumnSuffixes lists vod_* fields that have a canonical drama_* column
// in install.sql. The drama table keeps vod_* columns for APP APIs but MySQL
// requires the drama_* text columns to be populated explicitly on INSERT.
var dramaColumnSuffixes = []string{
	"name", "sub", "en", "status", "audit_remark", "letter", "color", "tag",
	"class", "pic", "pic_thumb", "pic_slide", "pic_original", "pic_screenshot",
	"actor", "director", "writer", "behind", "blurb", "remarks", "pubdate",
	"publish_time", "total", "serial", "tv", "weekday", "area", "lang", "year",
	"version", "state", "author", "jumpurl", "tpl", "tpl_play", "tpl_down",
	"isend", "lock", "level", "copyright", "points", "points_play",
	"points_down", "hits", "hits_day", "hits_week", "hits_month", "duration",
	"up", "down", "score", "score_all", "score_num", "time", "time_add",
	"time_hits", "time_make", "recycle_time", "trysee", "douban_id",
	"douban_score", "reurl", "rel_vod", "rel_art", "pwd", "pwd_url", "pwd_play",
	"pwd_play_url", "pwd_down", "pwd_down_url", "content", "play_from",
	"play_server", "play_note", "play_url", "down_from", "down_server",
	"down_note", "down_url", "plot", "plot_name", "plot_detail", "share_count",
}

// withDramaFields mirrors vod_* values into the corresponding drama_* columns
// without removing the vod_* values (the APP drama APIs read vod_* fields).
func withDramaFields(data g.Map) g.Map {
	out := make(g.Map, len(data)*2)
	for key, value := range data {
		out[key] = value
	}
	for _, suffix := range dramaColumnSuffixes {
		if value, ok := data["vod_"+suffix]; ok {
			out["drama_"+suffix] = value
		}
	}
	// These drama_* columns are NOT NULL without a default value. Supply them
	// even when the remote API returns an empty string.
	for _, suffix := range []string{"content", "play_url", "down_url", "plot_name", "plot_detail"} {
		if _, ok := out["drama_"+suffix]; !ok {
			out["drama_"+suffix] = ""
		}
	}
	return out
}

// collectVodData mirrors PHP model('Collect')->vod_data(). It fetches data
// from the remote API, saves each video to the database, streams progress
// to the browser, and auto-paginates for cjday/cjall.
//
// Key differences from previous Go implementation (now fixed to mirror PHP):
//   - type_id is already set by collectVodXML/collectVodJSON via bind config,
//     so we use v["type_id"] directly (no re-application needed).
//   - cjsel filtering is done at the REMOTE API level (via ids param), not
//     locally. PHP sends ids to the remote API which returns only matching items.
//   - cjday passes h=24 to the remote API to limit results to last 24 hours.
//   - cjall paginates through all pages via auto-jump.
func (c *CollectController) collectVodData(r *ghttp.Request, param g.Map) {
	// Fetch data from remote API
	res := c.collectVod(param)
	code, _ := res["code"].(int)
	if code != 1 {
		msg, _ := res["msg"].(string)
		r.Response.Write("<html><body><p style='color:red'>采集失败: " + msg + "</p></body></html>")
		return
	}

	// Extract page info
	pageInfo, _ := res["page"].(g.Map)
	if pageInfo == nil {
		if p, ok := res["page"].(map[string]interface{}); ok {
			pageInfo = g.Map{}
			for k, v := range p {
				pageInfo[k] = v
			}
		}
	}

	pageNow := gconv.Int(pageInfo["page"])
	pageCount := gconv.Int(pageInfo["pagecount"])
	ac := gconv.String(param["ac"])

	// Stream HTML header (mirrors PHP mac_echo header)
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write("<!DOCTYPE html><html><head><meta charset='utf-8'>")
	r.Response.Write("<title>" + fmt.Sprintf("%d/%d", pageNow, pageCount) + " 采集中..</title>")
	r.Response.Write("<style>body{font-size:12px;color:#333;line-height:21px;}span{font-weight:bold;color:#FF0000}</style>")
	r.Response.Write("</head><body>")
	r.Response.Flush()

	// Print progress header (mirrors PHP mac_echo data_tip1)
	mid := gconv.String(param["mid"])
	dataLabel := "vod_data"
	if mid == "13" {
		dataLabel = "drama_data"
	}
	r.Response.Write(fmt.Sprintf("[%s] 第 %d/%d 页，URL: %s<br>", dataLabel, pageNow, pageCount, gconv.String(pageInfo["url"])))
	r.Response.Flush()

	// Load type list for type_id_1 lookup (mirrors PHP $type_list)
	typeList := loadTypeList()
	if mid == "13" {
		// Drama only resolves its own (type_mid=13) categories.
		filterTypeListByMid(typeList, "13")
	}

	// Get database
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.Write("<p style='color:red'>数据库连接失败</p></body></html>")
		r.Response.Flush()
		return
	}

	// Select target table based on mid (1=vod, 13=drama; both use vod_ field prefix)
	vodTable := cfg.Database.Prefix + "vod"
	if mid == "13" {
		vodTable = cfg.Database.Prefix + "drama"
	}

	// Process each video item (type_id already set by collectVodXML/JSON)
	var dataList []interface{}
	if d, ok := res["data"].([]interface{}); ok {
		dataList = d
	}

	for idx, raw := range dataList {
		v, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}

		vodName := gconv.String(v["vod_name"])
		// type_id is already the LOCAL bound id (or 0 if unbound), set by
		// collectVodXML/collectVodJSON via bind config.
		typeID := gconv.Int(v["type_id"])

		color := "red"
		des := ""
		skipMsg := ""

		// Check type_id (must be bound) - mirrors PHP $v['type_id']==0 check
		if typeID == 0 {
			des = "未绑定分类"
		} else if vodName == "" {
			des = "名称为空"
		} else {
			// Prepare data for insert/update
			now := time.Now().Unix()
			typeID1 := 0
			if localType, ok := typeList[fmt.Sprintf("%d", typeID)]; ok {
				typeID1 = gconv.Int(localType["type_pid"])
			}

			vodPic := gconv.String(v["vod_pic"])
			vodRemarks := gconv.String(v["vod_remarks"])
			vodLang := gconv.String(v["vod_lang"])
			vodArea := gconv.String(v["vod_area"])
			vodYear := gconv.Int(v["vod_year"])
			vodActor := gconv.String(v["vod_actor"])
			vodDirector := gconv.String(v["vod_director"])
			vodContent := gconv.String(v["vod_content"])
			vodPlayFrom := gconv.String(v["vod_play_from"])
			vodPlayURL := gconv.String(v["vod_play_url"])
			vodPlayServer := gconv.String(v["vod_play_server"])
			vodPlayNote := gconv.String(v["vod_play_note"])
			vodDownFrom := gconv.String(v["vod_down_from"])
			vodDownURL := gconv.String(v["vod_down_url"])
			vodDownServer := gconv.String(v["vod_down_server"])
			vodDownNote := gconv.String(v["vod_down_note"])
			vodSub := gconv.String(v["vod_sub"])
			vodClass := gconv.String(v["vod_class"])
			vodTag := gconv.String(v["vod_tag"])
			vodState := gconv.String(v["vod_state"])
			vodVersion := gconv.String(v["vod_version"])
			vodWriter := gconv.String(v["vod_writer"])
			vodTv := gconv.String(v["vod_tv"])
			vodWeekday := gconv.Int(v["vod_weekday"])
			// 采集接口可能直接下发推荐值：1-7 对应排期，9 对应轮播。
			vodLevel := gconv.Int(v["vod_level"])
			if vodLevel < 0 || vodLevel > 9 {
				vodLevel = 0
			}
			vodTotal := gconv.Int(v["vod_total"])
			vodIsend := gconv.Int(v["vod_isend"])
			vodPlotName := gconv.String(v["vod_plot_name"])
			vodPlotDetail := gconv.String(v["vod_plot_detail"])
			// PHP: $v['vod_serial'] = intval($v['vod_serial']); (convert to int)
			vodSerial := gconv.Int(v["vod_serial"])

			// Filter play groups by configured player/downer codes. Unlike PHP,
			// this deployment requires a playable source: when no source has a
			// matching player, skip the whole record instead of inserting an
			// empty/no-line video.
			originalPlayFrom := vodPlayFrom
			playerConfig := loadPlayerConfigMap()
			if mid == "13" {
				playerConfig = loadConfigMapByKey("dramaplayer")
			}
			filtered := filterCollectPlayDataWithConfig(
				vodPlayFrom, vodPlayURL, vodPlayServer, vodPlayNote,
				vodDownFrom, vodDownURL, vodDownServer, vodDownNote,
				playerConfig,
			)
			vodPlayFrom = filtered.PlayFrom
			vodPlayURL = filtered.PlayURL
			vodPlayServer = filtered.PlayServer
			vodPlayNote = filtered.PlayNote
			vodDownFrom = filtered.DownFrom
			vodDownURL = filtered.DownURL
			vodDownServer = filtered.DownServer
			vodDownNote = filtered.DownNote

			if originalPlayFrom != "" && vodPlayFrom == "" {
				r.Response.Write(fmt.Sprintf("%d、%s <font color='red'>播放器未配置，跳过</font><br>", idx+1, vodName))
				r.Response.Flush()
				continue
			}

			if len(filtered.Skipped) > 0 {
				skipMsg = fmt.Sprintf(
					" <font color='orange'>播放组(%s)未配置同编码的播放器，已跳过；请先在“播放器管理”添加后重新采集。</font>",
					html.EscapeString(strings.Join(filtered.Skipped, ",")),
				)
			}

			// Look up existing record by vod_name
			record, _ := db.Model(vodTable).Where("vod_name", vodName).One()
			if record == nil || record.IsEmpty() {
				// INSERT new record
				insertData := g.Map{
					"type_id":         typeID,
					"type_id_1":       typeID1,
					"vod_name":        vodName,
					"vod_sub":         vodSub,
					"vod_en":          "",
					"vod_letter":      "",
					"vod_class":       vodClass,
					"vod_tag":         vodTag,
					"vod_state":       vodState,
					"vod_version":     vodVersion,
					"vod_writer":      vodWriter,
					"vod_tv":          vodTv,
					"vod_weekday":     vodWeekday,
					"vod_remarks":     vodRemarks,
					"vod_pic":         vodPic,
					"vod_lang":        vodLang,
					"vod_area":        vodArea,
					"vod_year":        vodYear,
					"vod_actor":       vodActor,
					"vod_director":    vodDirector,
					"vod_content":     vodContent,
					"vod_blurb":       "",
					"vod_play_from":   vodPlayFrom,
					"vod_play_url":    vodPlayURL,
					"vod_play_server": vodPlayServer,
					"vod_play_note":   vodPlayNote,
					"vod_down_from":   vodDownFrom,
					"vod_down_url":    vodDownURL,
					"vod_down_server": vodDownServer,
					"vod_down_note":   vodDownNote,
					"vod_plot":        0,
					"vod_plot_name":   vodPlotName,
					"vod_plot_detail": vodPlotDetail,
					"vod_status":      1,
					"vod_isend":       vodIsend,
					"vod_serial":      vodSerial,
					"vod_total":       vodTotal,
					"vod_lock":        0,
					"vod_level":       vodLevel,
					"vod_up":          0,
					"vod_down":        0,
					"vod_score":       0,
					"vod_score_all":   0,
					"vod_score_num":   0,
					"vod_hits":        0,
					"vod_hits_day":    0,
					"vod_hits_week":   0,
					"vod_hits_month":  0,
					"vod_stint_play":  0,
					"vod_stint_down":  0,
					"vod_points":      0,
					"vod_points_play": 0,
					"vod_points_down": 0,
					"vod_time":        now,
					"vod_time_add":    now,
					"vod_time_update": now,
				}
				// If vod_isend is empty but vod_serial is non-zero, series is ongoing
				// Mirrors PHP: if(empty($v['vod_isend']) && !empty($v['vod_serial'])){ $v['vod_isend'] = 0; }
				if vodIsend == 0 && vodSerial > 0 {
					insertData["vod_isend"] = 0
				} else if vodIsend == 0 {
					insertData["vod_isend"] = 1
				}
				if mid == "13" {
					insertData = withDramaFields(insertData)
				}
				result, insertErr := db.Model(vodTable).Data(insertData).Insert()
				err = insertErr
				if err == nil {
					if mid == "13" {
						syncDramaVodID(db, vodTable, result)
					}
					color = "green"
					des = "新增成功"
				} else {
					des = "新增失败: " + err.Error()
				}
			} else {
				// UPDATE existing record - merge play URLs
				existPlayFrom := record["vod_play_from"].String()
				existPlayURL := record["vod_play_url"].String()
				existPlayServer := record["vod_play_server"].String()
				existPlayNote := record["vod_play_note"].String()
				existRemarks := record["vod_remarks"].String()

				mergedFrom, mergedURL, mergedServer, mergedNote, changed := mergePlayURLs(
					existPlayFrom, existPlayURL, existPlayServer, existPlayNote,
					vodPlayFrom, vodPlayURL, vodPlayServer, vodPlayNote,
				)

				updateData := g.Map{
					"vod_time":        now,
					"vod_time_update": now,
				}
				if changed {
					updateData["vod_play_from"] = mergedFrom
					updateData["vod_play_url"] = mergedURL
					updateData["vod_play_server"] = mergedServer
					updateData["vod_play_note"] = mergedNote
					color = "green"
					des = "更新播放地址"
				}
				if vodRemarks != "" && vodRemarks != existRemarks {
					updateData["vod_remarks"] = vodRemarks
					color = "green"
					if des == "" {
						des = "更新备注"
					} else {
						des += ",备注"
					}
				}
				if vodSerial > 0 {
					updateData["vod_serial"] = vodSerial
				}
				if vodContent != "" && vodContent != record["vod_content"].String() {
					updateData["vod_content"] = vodContent
				}
				if vodPic != "" && vodPic != record["vod_pic"].String() {
					updateData["vod_pic"] = vodPic
				}
				if vodActor != "" && vodActor != record["vod_actor"].String() {
					updateData["vod_actor"] = vodActor
				}
				if vodDirector != "" && vodDirector != record["vod_director"].String() {
					updateData["vod_director"] = vodDirector
				}

				if des == "" {
					des = "无需更新"
				}

				if mid == "13" {
					updateData = withDramaFields(updateData)
				}
				_, err := db.Model(vodTable).Where("vod_id", record["vod_id"]).Data(updateData).Update()
				if err != nil {
					des = "更新失败: " + err.Error()
				}
			}
		}

		r.Response.Write(fmt.Sprintf("%d、%s <font color='%s'>%s</font>%s<br>", idx+1, vodName, color, des, skipMsg))
		r.Response.Flush()
	}

	// Auto-pagination logic (mirrors PHP vod_data tail)
	r.Response.Write("<hr>")
	r.Response.Flush()

	collectIDStr := gconv.String(param["id"])
	timespan := 3 // seconds before auto-jump (mirrors PHP collect_timespan)

	if ac == "cjsel" {
		// cjsel: single page done, redirect back to list (or referer like PHP)
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		// PHP prefers HTTP_REFERER for cjsel redirect
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}

	// cjday / cjall: auto-paginate
	if pageNow < pageCount {
		nextPage := pageNow + 1
		r.Response.Write(fmt.Sprintf("<span>正在跳转到第 %d 页...</span><br>", nextPage))
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	} else {
		// Last page, done
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	}
	r.Response.Write("</body></html>")
	r.Response.Flush()
}

// collectArtData fetches data from remote API and inserts into the art (novel) table.
// Maps vod-style API fields to art_ prefixed fields.
func (c *CollectController) collectArtData(r *ghttp.Request, param g.Map) {
	res := c.collectVod(param)
	code, _ := res["code"].(int)
	if code != 1 {
		msg, _ := res["msg"].(string)
		r.Response.Write("<html><body><p style='color:red'>采集失败: " + msg + "</p></body></html>")
		return
	}

	pageInfo, _ := res["page"].(g.Map)
	if pageInfo == nil {
		if p, ok := res["page"].(map[string]interface{}); ok {
			pageInfo = g.Map{}
			for k, v := range p {
				pageInfo[k] = v
			}
		}
	}

	pageNow := gconv.Int(pageInfo["page"])
	pageCount := gconv.Int(pageInfo["pagecount"])
	ac := gconv.String(param["ac"])

	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write("<!DOCTYPE html><html><head><meta charset='utf-8'>")
	r.Response.Write("<title>" + fmt.Sprintf("%d/%d", pageNow, pageCount) + " 采集中..</title>")
	r.Response.Write("<style>body{font-size:12px;color:#333;line-height:21px;}span{font-weight:bold;color:#FF0000}</style>")
	r.Response.Write("</head><body>")
	r.Response.Write(fmt.Sprintf("[art_data] 第 %d/%d 页，URL: %s<br>", pageNow, pageCount, gconv.String(pageInfo["url"])))
	r.Response.Flush()

	typeList := loadTypeList()
	filterTypeListByMid(typeList, "2")
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.Write("<p style='color:red'>数据库连接失败</p></body></html>")
		r.Response.Flush()
		return
	}
	artTable := cfg.Database.Prefix + "art"

	var dataList []interface{}
	if d, ok := res["data"].([]interface{}); ok {
		dataList = d
	}

	for idx, raw := range dataList {
		v, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}

		artTitle := gconv.String(v["vod_name"])
		typeID := gconv.Int(v["type_id"])

		color := "red"
		des := ""

		if typeID == 0 {
			des = "未绑定分类"
		} else if artTitle == "" {
			des = "标题为空"
		} else {
			typeID1 := 0
			if localType, ok := typeList[fmt.Sprintf("%d", typeID)]; ok {
				typeID1 = gconv.Int(localType["type_pid"])
			}

			// Map vod fields to art fields
			artPic := gconv.String(v["vod_pic"])
			artContent := gconv.String(v["vod_content"])
			artRemarks := gconv.String(v["vod_remarks"])
			artTag := gconv.String(v["vod_tag"])
			artSub := gconv.String(v["vod_sub"])
			artEn := gconv.String(v["vod_en"])
			chapterFrom := gconv.String(v["vod_play_from"])
			chapterURL := gconv.String(v["vod_play_url"])
			chapterNote := gconv.String(v["vod_play_note"])
			chapterFrom, chapterURL, _, chapterNote = SerializeSourceFields(
				strings.Split(chapterFrom, "$$$"), strings.Split(chapterURL, "$$$"), nil, strings.Split(chapterNote, "$$$"),
			)

			now := time.Now().Unix()
			record, _ := db.Model(artTable).Where("art_name", artTitle).One()
			if record == nil || record.IsEmpty() {
				record, _ = db.Model(artTable).Where("art_title", artTitle).One()
			}
			if record == nil || record.IsEmpty() {
				insertData := g.Map{
					"type_id":          typeID,
					"type_id_1":        typeID1,
					"art_name":         artTitle,
					"art_title":        artTitle,
					"art_note":         "",
					"art_sub":          artSub,
					"art_en":           artEn,
					"art_tag":          artTag,
					"art_remarks":      artRemarks,
					"art_pic":          artPic,
					"art_content":      artContent,
					"art_chapter_from": chapterFrom,
					"art_chapter_url":  chapterURL,
					"art_chapter_note": chapterNote,
					"art_play_from":    chapterFrom,
					"art_play_url":     chapterURL,
					"art_play_server":  "",
					"art_play_note":    chapterNote,
					"art_status":       1,
					"art_hits":         0,
					"art_level":        0,
					"art_lock":         0,
					"art_score":        0,
					"art_score_all":    0,
					"art_score_num":    0,
					"art_time":         now,
					"art_time_add":     now,
					"art_time_update":  now,
				}
				_, err := db.Model(artTable).Data(insertData).Insert()
				if err == nil {
					color = "green"
					des = "新增成功"
				} else {
					des = "新增失败: " + err.Error()
				}
			} else {
				updateData := g.Map{
					"type_id":          typeID,
					"type_id_1":        typeID1,
					"art_name":         artTitle,
					"art_title":        artTitle,
					"art_remarks":      artRemarks,
					"art_pic":          artPic,
					"art_content":      artContent,
					"art_chapter_from": chapterFrom,
					"art_chapter_url":  chapterURL,
					"art_chapter_note": chapterNote,
					"art_play_from":    chapterFrom,
					"art_play_url":     chapterURL,
					"art_play_server":  "",
					"art_play_note":    chapterNote,
					"art_time_update":  now,
				}
				_, err := db.Model(artTable).Where("art_id", record["art_id"]).Data(updateData).Update()
				if err == nil {
					color = "blue"
					des = "更新成功"
				} else {
					des = "更新失败: " + err.Error()
				}
			}
		}

		r.Response.Write(fmt.Sprintf("%d、%s <font color='%s'>%s</font><br>", idx+1, artTitle, color, des))
		r.Response.Flush()
	}

	r.Response.Write("<hr>")
	r.Response.Flush()
	collectIDStr := gconv.String(param["id"])
	timespan := 3
	if ac == "cjsel" {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}
	if pageNow < pageCount {
		nextPage := pageNow + 1
		r.Response.Write(fmt.Sprintf("<span>正在跳转到第 %d 页...</span><br>", nextPage))
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	} else {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	}
	r.Response.Write("</body></html>")
	r.Response.Flush()
}

// collectMangaData fetches data from remote API and inserts into the manga table.
// Maps vod-style API fields to manga_ prefixed fields.
func (c *CollectController) collectMangaData(r *ghttp.Request, param g.Map) {
	res := c.collectVod(param)
	code, _ := res["code"].(int)
	if code != 1 {
		msg, _ := res["msg"].(string)
		r.Response.Write("<html><body><p style='color:red'>采集失败: " + msg + "</p></body></html>")
		return
	}

	pageInfo, _ := res["page"].(g.Map)
	if pageInfo == nil {
		if p, ok := res["page"].(map[string]interface{}); ok {
			pageInfo = g.Map{}
			for k, v := range p {
				pageInfo[k] = v
			}
		}
	}

	pageNow := gconv.Int(pageInfo["page"])
	pageCount := gconv.Int(pageInfo["pagecount"])
	ac := gconv.String(param["ac"])

	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write("<!DOCTYPE html><html><head><meta charset='utf-8'>")
	r.Response.Write("<title>" + fmt.Sprintf("%d/%d", pageNow, pageCount) + " 采集中..</title>")
	r.Response.Write("<style>body{font-size:12px;color:#333;line-height:21px;}span{font-weight:bold;color:#FF0000}</style>")
	r.Response.Write("</head><body>")
	r.Response.Write(fmt.Sprintf("[manga_data] 第 %d/%d 页，URL: %s<br>", pageNow, pageCount, gconv.String(pageInfo["url"])))
	r.Response.Flush()

	typeList := loadTypeList()
	filterTypeListByMid(typeList, "12")
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.Write("<p style='color:red'>数据库连接失败</p></body></html>")
		r.Response.Flush()
		return
	}
	mangaTable := cfg.Database.Prefix + "manga"

	var dataList []interface{}
	if d, ok := res["data"].([]interface{}); ok {
		dataList = d
	}

	for idx, raw := range dataList {
		v, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}

		mangaName := gconv.String(v["vod_name"])
		typeID := gconv.Int(v["type_id"])

		color := "red"
		des := ""

		if typeID == 0 {
			des = "未绑定分类"
		} else if mangaName == "" {
			des = "名称为空"
		} else {
			typeID1 := 0
			if localType, ok := typeList[fmt.Sprintf("%d", typeID)]; ok {
				typeID1 = gconv.Int(localType["type_pid"])
			}

			// Map vod fields to manga fields
			mangaSub := gconv.String(v["vod_sub"])
			mangaEn := gconv.String(v["vod_en"])
			mangaTag := gconv.String(v["vod_tag"])
			mangaClass := gconv.String(v["vod_class"])
			mangaPic := gconv.String(v["vod_pic"])
			mangaActor := gconv.String(v["vod_actor"])
			mangaDirector := gconv.String(v["vod_director"])
			mangaContent := gconv.String(v["vod_content"])
			mangaRemarks := gconv.String(v["vod_remarks"])
			mangaYear := gconv.String(v["vod_year"])
			mangaArea := gconv.String(v["vod_area"])
			mangaLang := gconv.String(v["vod_lang"])
			mangaAuthor := gconv.String(v["vod_director"])
			mangaSerial := gconv.String(v["vod_serial"])
			mangaTotal := gconv.Int(v["vod_total"])
			chapterFrom := gconv.String(v["vod_play_from"])
			chapterURL := gconv.String(v["vod_play_url"])
			chapterNote := gconv.String(v["vod_play_note"])
			chapterFrom, chapterURL, _, chapterNote = SerializeSourceFields(
				strings.Split(chapterFrom, "$$$"), strings.Split(chapterURL, "$$$"), nil, strings.Split(chapterNote, "$$$"),
			)

			now := time.Now().Unix()
			record, _ := db.Model(mangaTable).Where("manga_name", mangaName).One()
			if record == nil || record.IsEmpty() {
				insertData := g.Map{
					"type_id":            typeID,
					"type_id_1":          typeID1,
					"manga_name":         mangaName,
					"manga_sub":          mangaSub,
					"manga_en":           mangaEn,
					"manga_tag":          mangaTag,
					"manga_class":        mangaClass,
					"manga_pic":          mangaPic,
					"manga_actor":        mangaActor,
					"manga_director":     mangaDirector,
					"manga_content":      mangaContent,
					"manga_remarks":      mangaRemarks,
					"manga_year":         mangaYear,
					"manga_area":         mangaArea,
					"manga_lang":         mangaLang,
					"manga_author":       mangaAuthor,
					"manga_serial":       mangaSerial,
					"manga_total":        mangaTotal,
					"manga_chapter_from": chapterFrom,
					"manga_chapter_url":  chapterURL,
					"manga_chapter_note": chapterNote,
					"manga_status":       1,
					"manga_hits":         0,
					"manga_level":        0,
					"manga_lock":         0,
					"manga_score":        0,
					"manga_score_all":    0,
					"manga_score_num":    0,
					"manga_time":         now,
					"manga_time_add":     now,
					"manga_time_update":  now,
				}
				_, err := db.Model(mangaTable).Data(insertData).Insert()
				if err == nil {
					color = "green"
					des = "新增成功"
				} else {
					des = "新增失败: " + err.Error()
				}
			} else {
				updateData := g.Map{
					"type_id":            typeID,
					"type_id_1":          typeID1,
					"manga_remarks":      mangaRemarks,
					"manga_pic":          mangaPic,
					"manga_content":      mangaContent,
					"manga_chapter_from": chapterFrom,
					"manga_chapter_url":  chapterURL,
					"manga_chapter_note": chapterNote,
					"manga_total":        mangaTotal,
					"manga_time_update":  now,
				}
				_, err := db.Model(mangaTable).Where("manga_id", record["manga_id"]).Data(updateData).Update()
				if err == nil {
					color = "blue"
					des = "更新成功"
				} else {
					des = "更新失败: " + err.Error()
				}
			}
		}

		r.Response.Write(fmt.Sprintf("%d、%s <font color='%s'>%s</font><br>", idx+1, mangaName, color, des))
		r.Response.Flush()
	}

	r.Response.Write("<hr>")
	r.Response.Flush()
	collectIDStr := gconv.String(param["id"])
	timespan := 3
	if ac == "cjsel" {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}
	if pageNow < pageCount {
		nextPage := pageNow + 1
		r.Response.Write(fmt.Sprintf("<span>正在跳转到第 %d 页...</span><br>", nextPage))
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	} else {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		r.Response.Write(fmt.Sprintf("<script>setTimeout(function(){location.href='%s';},%d);</script>", redirectURL, timespan*1000))
	}
	r.Response.Write("</body></html>")
	r.Response.Flush()
}

// normalizePlayFieldsForMerge converts stored JSON or legacy $$$ fields into
// aligned legacy fields and drops empty/placeholder groups. This prevents an
// old blank row ("no" or "[]") from becoming a bogus player after re-collect.
func normalizePlayFieldsForMerge(from, url, server, note string) (string, string, string, string) {
	from = strings.TrimSpace(from)

	froms := make([]string, 0)
	urls := make([]string, 0)
	servers := make([]string, 0)
	notes := make([]string, 0)

	if strings.HasPrefix(from, "[") {
		var groups []sourceGroup
		if err := json.Unmarshal([]byte(from), &groups); err != nil {
			return "", "", "", ""
		}
		for _, g := range groups {
			if isPlaceholderPlayCode(g.From) {
				continue
			}
			froms = append(froms, strings.TrimSpace(g.From))
			urls = append(urls, strings.ReplaceAll(strings.ReplaceAll(g.URL, "\r", ""), "\n", "#"))
			servers = append(servers, g.Server)
			notes = append(notes, g.Note)
		}
		return strings.Join(froms, "$$$"), strings.Join(urls, "$$$"),
			strings.Join(servers, "$$$"), strings.Join(notes, "$$$")
	}

	rawFroms := strings.Split(from, "$$$")
	rawURLs := strings.Split(url, "$$$")
	rawServers := strings.Split(server, "$$$")
	rawNotes := strings.Split(note, "$$$")
	for i, f := range rawFroms {
		f = strings.TrimSpace(f)
		if isPlaceholderPlayCode(f) {
			continue
		}
		u := ""
		if i < len(rawURLs) {
			u = strings.ReplaceAll(strings.ReplaceAll(rawURLs[i], "\r", ""), "\n", "#")
		}
		s := "no"
		if i < len(rawServers) && strings.TrimSpace(rawServers[i]) != "" {
			s = strings.TrimSpace(rawServers[i])
		}
		n := ""
		if i < len(rawNotes) {
			n = rawNotes[i]
		}
		froms = append(froms, f)
		urls = append(urls, u)
		servers = append(servers, s)
		notes = append(notes, n)
	}

	return strings.Join(froms, "$$$"), strings.Join(urls, "$$$"),
		strings.Join(servers, "$$$"), strings.Join(notes, "$$$")
}

// mergePlayURLs merges new play URLs into existing ones.
// New play groups are appended; existing play groups are updated.
// Returns merged from/url/server/note and whether anything changed.
func mergePlayURLs(existFrom, existURL, existServer, existNote, newFrom, newURL, newServer, newNote string) (string, string, string, string, bool) {
	existFrom, existURL, existServer, existNote = normalizePlayFieldsForMerge(existFrom, existURL, existServer, existNote)
	newFrom, newURL, newServer, newNote = normalizePlayFieldsForMerge(newFrom, newURL, newServer, newNote)
	if newFrom == "" {
		return existFrom, existURL, existServer, existNote, false
	}

	oldFroms := []string{}
	oldURLs := []string{}
	oldServers := []string{}
	oldNotes := []string{}
	if existFrom != "" {
		oldFroms = strings.Split(existFrom, "$$$")
		oldURLs = strings.Split(existURL, "$$$")
		oldServers = strings.Split(existServer, "$$$")
		oldNotes = strings.Split(existNote, "$$$")
	}

	newFroms := strings.Split(newFrom, "$$$")
	newURLs := strings.Split(newURL, "$$$")
	newServers := strings.Split(newServer, "$$$")
	newNotes := strings.Split(newNote, "$$$")

	changed := false

	for i, from := range newFroms {
		if from == "" {
			continue
		}
		newU := ""
		if i < len(newURLs) {
			newU = newURLs[i]
		}
		newS := "no"
		if i < len(newServers) {
			newS = newServers[i]
		}
		newN := ""
		if i < len(newNotes) {
			newN = newNotes[i]
		}

		// Check if this play group already exists
		found := false
		for j, oldFrom := range oldFroms {
			if oldFrom == from {
				// Update existing group
				if j < len(oldURLs) && oldURLs[j] != newU {
					oldURLs[j] = newU
					changed = true
				}
				if j < len(oldServers) {
					oldServers[j] = newS
				}
				if j < len(oldNotes) {
					oldNotes[j] = newN
				}
				found = true
				break
			}
		}
		if !found {
			// Append new play group
			oldFroms = append(oldFroms, from)
			oldURLs = append(oldURLs, newU)
			oldServers = append(oldServers, newS)
			oldNotes = append(oldNotes, newN)
			changed = true
		}
	}

	return strings.Join(oldFroms, "$$$"), strings.Join(oldURLs, "$$$"), strings.Join(oldServers, "$$$"), strings.Join(oldNotes, "$$$"), changed
}

// buildCollectRedirectURL builds a URL for the collect/api endpoint, preserving
// all relevant params from the original request (mirrors PHP http_build_query($param)).
// Excludes cjurl (Go uses id for DB lookup), page (set by caller), and ids (cjsel only).
func buildCollectRedirectURL(collectID string, param g.Map, ac string) string {
	q := url.Values{}
	q.Set("ac", ac)
	if collectID != "" {
		q.Set("id", collectID)
	}
	// Preserve all other params (mirrors PHP http_build_query($param))
	for _, k := range []string{"mid", "cjflag", "t", "h", "type", "param", "wd"} {
		if v := gconv.String(param[k]); v != "" {
			q.Set(k, v)
		}
	}
	return config.GetInstance().GetAdminPath() + "/collect/api?" + q.Encode()
}

// setQueryParam adds or replaces a query parameter in a URL string
func setQueryParam(rawURL, key, value string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

// collectVod mirrors model('Collect')->vod($param). If type==1 use XML,
// if type==2 use JSON, otherwise try JSON first then fall back to XML.
func (c *CollectController) collectVod(param g.Map) g.Map {
	cjType := gconv.String(param["type"])
	if cjType == "1" {
		return c.collectVodXML(param)
	}
	if cjType == "2" {
		return c.collectVodJSON(param)
	}
	// Auto-detect: try JSON first, fall back to XML
	data := c.collectVodJSON(param)
	if code, ok := data["code"].(int); ok && code == 1 {
		return data
	}
	return c.collectVodXML(param)
}

// checkCjURL mirrors Collect::checkCjUrl(). Rejects empty hosts, localhost, 127.0.0.1.
func checkCjURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("无效的URL: %s", rawURL)
	}
	host := u.Hostname()
	if host == "" || host == "127.0.0.1" || host == "localhost" {
		return fmt.Errorf("无效的采集地址: %s", rawURL)
	}
	return nil
}

// buildCjURL builds the full request URL with query parameters.
func buildCjURL(param g.Map) (string, error) {
	cjurl := gconv.String(param["cjurl"])
	if cjurl == "" {
		return "", fmt.Errorf("采集地址为空")
	}
	ac := gconv.String(param["ac"])
	if ac != "list" {
		ac = "videolist"
	}

	q := url.Values{}
	q.Set("ac", ac)
	if v := gconv.String(param["t"]); v != "" {
		q.Set("t", v)
	}
	// Only send pg for numeric page values (mirrors PHP is_numeric check)
	if v := gconv.String(param["page"]); v != "" && isNumeric(v) {
		q.Set("pg", v)
	}
	if v := gconv.String(param["h"]); v != "" {
		q.Set("h", v)
	}
	if v := gconv.String(param["ids"]); v != "" {
		q.Set("ids", v)
	}
	if v := gconv.String(param["wd"]); v != "" {
		q.Set("wd", v)
	}

	separator := "?"
	if strings.Contains(cjurl, "?") {
		separator = "&"
	}
	fullURL := cjurl + separator + q.Encode()
	// Append base64-decoded extra param (the PHP version appends base64_decode($param['param']))
	if enc := gconv.String(param["param"]); enc != "" {
		if dec, err := base64.StdEncoding.DecodeString(enc); err == nil {
			fullURL += string(dec)
		}
	}
	return fullURL, nil
}

// fetchURL performs an HTTP GET and returns the response body as a string.
func fetchURL(rawURL string) (string, error) {
	if err := checkCjURL(rawURL); err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// collectVodJSON mirrors Collect::vod_json(). Fetches the URL, parses JSON,
// returns {code:1, msg:"json"} on success or {code:>1, msg:err} on failure.
func (c *CollectController) collectVodJSON(param g.Map) g.Map {
	fullURL, err := buildCjURL(param)
	if err != nil {
		return g.Map{"code": 1001, "msg": err.Error()}
	}
	htmlBody, err := fetchURL(fullURL)
	if err != nil {
		return g.Map{"code": 1001, "msg": "获取远程数据失败: " + err.Error() + ", url: " + fullURL}
	}
	if htmlBody == "" {
		return g.Map{"code": 1001, "msg": "获取远程数据为空, url: " + fullURL}
	}
	var jsonResult map[string]interface{}
	if err := json.Unmarshal([]byte(htmlBody), &jsonResult); err != nil {
		snippet := htmlBody
		if len(snippet) > 30 {
			snippet = snippet[:30]
		}
		return g.Map{"code": 1002, "msg": "JSON解析失败, url: " + fullURL + ", response: " + snippet}
	}

	// Apply bind config: map remote type_id to local type_id (mirrors PHP vod_json)
	// PHP: $bind_key = $param['cjflag'] .'_'.$v['type_id'];
	//      if($bind_list[$bind_key] >0){ $array_data[$key]['type_id'] = $bind_list[$bind_key]; }
	//      else{ $array_data[$key]['type_id'] = 0; }
	cjflag := gconv.String(param["cjflag"])
	bindList := loadBindConfig()

	// Process the list data: extract vod_play_from from dl object (mirrors PHP)
	var dataList []interface{}
	if rawList, ok := jsonResult["list"].([]interface{}); ok {
		for _, raw := range rawList {
			item, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			// Apply bind config to remap type_id to local bound id (or 0)
			remoteTypeID := gconv.String(item["type_id"])
			bindKey := cjflag + "_" + remoteTypeID
			if localID, ok := bindList[bindKey]; ok && localID != "" && localID != "0" {
				item["type_id"] = gconv.Int(localID)
			} else {
				item["type_id"] = 0
			}
			// Extract vod_play_from from dl object
			// In JSON API, dl is an object like {"m3u8": "url1#url2", "mp4": "url3#url4"}
			// The keys are the play from flags
			if dl, ok := item["dl"].(map[string]interface{}); ok {
				var froms, urls, servers, notes []string
				for from, urlVal := range dl {
					froms = append(froms, from)
					urls = append(urls, gconv.String(urlVal))
					servers = append(servers, "no")
					notes = append(notes, "")
				}
				item["vod_play_from"] = strings.Join(froms, "$$$")
				item["vod_play_url"] = strings.Join(urls, "$$$")
				item["vod_play_server"] = strings.Join(servers, "$$$")
				item["vod_play_note"] = strings.Join(notes, "$$$")
			}
			dataList = append(dataList, item)
		}
	}
	if dataList == nil {
		dataList = []interface{}{}
	}

	// Extract page info
	pageInfo := g.Map{}
	if p, ok := jsonResult["page"]; ok {
		pageInfo["page"] = p
	}
	if v, ok := jsonResult["pagecount"]; ok {
		pageInfo["pagecount"] = v
	}
	if v, ok := jsonResult["limit"]; ok {
		pageInfo["pagesize"] = v
	}
	if v, ok := jsonResult["total"]; ok {
		pageInfo["recordcount"] = v
	}
	pageInfo["url"] = fullURL

	return g.Map{"code": 1, "msg": "json", "page": pageInfo, "data": dataList, "type": jsonResult["class"]}
}

// collectVodXML mirrors Collect::vod_xml(). Fetches the URL, parses XML,
// returns {code:1, msg:"xml"} on success or {code:>1, msg:err} on failure.
func (c *CollectController) collectVodXML(param g.Map) g.Map {
	fullURL, err := buildCjURL(param)
	if err != nil {
		return g.Map{"code": 1001, "msg": err.Error()}
	}
	htmlBody, err := fetchURL(fullURL)
	if err != nil {
		return g.Map{"code": 1001, "msg": "获取远程数据失败: " + err.Error() + ", url: " + fullURL}
	}
	if htmlBody == "" {
		return g.Map{"code": 1001, "msg": "获取远程数据为空, url: " + fullURL}
	}

	// Parse the XML response. The maccms XML API returns <rss><list ...><video>...</video></list></rss>
	type dd struct {
		Flag    string `xml:"flag,attr"`
		Content string `xml:",chardata"`
	}
	type dl struct {
		DDs []dd `xml:"dd"`
	}
	type video struct {
		ID       string `xml:"id"`
		Tid      string `xml:"tid"`
		Name     string `xml:"name"`
		Sub      string `xml:"subname"`
		Type     string `xml:"type"`
		Pic      string `xml:"pic"`
		Lang     string `xml:"lang"`
		Area     string `xml:"area"`
		Year     string `xml:"year"`
		State    string `xml:"state"`
		Note     string `xml:"note"`
		Actor    string `xml:"actor"`
		Director string `xml:"director"`
		Des      string `xml:"des"`
		Last     string `xml:"last"`
		Dt       string `xml:"dt"`
		DL       dl     `xml:"dl"`
	}
	type classTy struct {
		ID   string `xml:"id,attr"`
		Name string `xml:",chardata"`
	}
	type list struct {
		Page        string  `xml:"page,attr"`
		PageCount   string  `xml:"pagecount,attr"`
		PageSize    string  `xml:"pagesize,attr"`
		RecordCount string  `xml:"recordcount,attr"`
		Videos      []video `xml:"video"`
	}
	type rss struct {
		XMLName xml.Name  `xml:"rss"`
		Classes []classTy `xml:"class>ty"`
		List    list      `xml:"list"`
	}

	var feed rss
	if err := xml.Unmarshal([]byte(htmlBody), &feed); err != nil {
		snippet := htmlBody
		if len(snippet) > 30 {
			snippet = snippet[:30]
		}
		return g.Map{"code": 1002, "msg": "XML解析失败: " + err.Error() + ", response: " + snippet}
	}

	// Check if this is a download request (ct=1 in param)
	isDown := false
	if enc := gconv.String(param["param"]); enc != "" {
		if dec, err := base64.StdEncoding.DecodeString(enc); err == nil {
			if strings.Contains(string(dec), "ct=1") {
				isDown = true
			}
		}
	}

	// Apply bind config (mirrors PHP vod_xml)
	// PHP: $bind_key = $param['cjflag'] .'_'.(string)$video->tid;
	//      if($bind_list[$bind_key] >0){ $array_data[$key]['type_id'] = $bind_list[$bind_key]; }
	//      else{ $array_data[$key]['type_id'] = 0; }
	cjflag := gconv.String(param["cjflag"])
	bindList := loadBindConfig()

	var dataList []interface{}
	for _, v := range feed.List.Videos {
		// Extract play from flags and URLs from dl/dd elements
		var froms, urls, servers, notes []string
		if len(v.DL.DDs) > 0 {
			for _, dd := range v.DL.DDs {
				froms = append(froms, dd.Flag)
				urls = append(urls, dd.Content)
				servers = append(servers, "no")
				notes = append(notes, "")
			}
		} else {
			// Fallback: use dt element
			froms = append(froms, v.Dt)
			urls = append(urls, "")
			servers = append(servers, "")
			notes = append(notes, "")
		}

		// Apply bind config: map remote tid to local type_id (or 0 if unbound)
		bindKey := cjflag + "_" + v.Tid
		typeID := 0
		if localID, ok := bindList[bindKey]; ok && localID != "" && localID != "0" {
			typeID = gconv.Int(localID)
		}

		item := g.Map{
			"vod_id":       v.ID,
			"type_id":      typeID,
			"vod_name":     v.Name,
			"vod_sub":      v.Sub,
			"vod_remarks":  v.Note,
			"type_name":    v.Type,
			"vod_pic":      v.Pic,
			"vod_lang":     v.Lang,
			"vod_area":     v.Area,
			"vod_year":     v.Year,
			"vod_serial":   v.State,
			"vod_actor":    v.Actor,
			"vod_director": v.Director,
			"vod_content":  v.Des,
			"vod_time":     v.Last,
			"vod_status":   1,
			"vod_total":    0,
			"vod_isend":    1,
		}
		if v.State != "" {
			item["vod_isend"] = 0
		}

		if isDown {
			item["vod_down_from"] = strings.Join(froms, "$$$")
			item["vod_down_url"] = strings.Join(urls, "$$$")
			item["vod_down_server"] = strings.Join(servers, "$$$")
			item["vod_down_note"] = strings.Join(notes, "$$$")
		} else {
			item["vod_play_from"] = strings.Join(froms, "$$$")
			item["vod_play_url"] = strings.Join(urls, "$$$")
			item["vod_play_server"] = strings.Join(servers, "$$$")
			item["vod_play_note"] = strings.Join(notes, "$$$")
		}

		dataList = append(dataList, item)
	}
	if dataList == nil {
		dataList = []interface{}{}
	}

	var typeList []interface{}
	for _, ty := range feed.Classes {
		typeList = append(typeList, g.Map{
			"type_id":   ty.ID,
			"type_name": ty.Name,
			"isbind":    "0",
		})
	}
	if typeList == nil {
		typeList = []interface{}{}
	}

	return g.Map{
		"code": 1,
		"msg":  "xml",
		"page": g.Map{
			"page":        feed.List.Page,
			"pagecount":   feed.List.PageCount,
			"pagesize":    feed.List.PageSize,
			"recordcount": feed.List.RecordCount,
			"url":         fullURL,
		},
		"data": dataList,
		"type": typeList,
	}
}
