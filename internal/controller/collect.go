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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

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
		healthAll := collectHealthAll()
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
			hk := collectHealthKey(record["collect_url"].String())
			item["health_key"] = hk
			if h, ok := healthAll[hk]; ok {
				item["health"] = h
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

func collectHealthFile() string   { return "runtime/collect_health.json" }
func collectHealthLogDir() string { return "runtime/collect_log" }

func collectHealthDateRe(date string) bool {
	if len(date) != 10 {
		return false
	}
	for i, ch := range date {
		if i == 4 || i == 7 {
			if ch != '-' {
				return false
			}
		} else if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func collectHealthKey(urlStr string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(strings.TrimSpace(urlStr))))
}

func collectHealthAll() map[string]interface{} {
	out := map[string]interface{}{}
	b, err := os.ReadFile(collectHealthFile())
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func collectHealthSave(all map[string]interface{}) error {
	os.MkdirAll(filepath.Dir(collectHealthFile()), 0755)
	b, _ := json.MarshalIndent(all, "", "  ")
	return os.WriteFile(collectHealthFile(), b, 0644)
}

func collectHealthSetStatus(urlStr string, status bool, name, source, admin string) error {
	all := collectHealthAll()
	key := collectHealthKey(urlStr)
	row, _ := all[key].(map[string]interface{})
	if row == nil {
		row = map[string]interface{}{"url": urlStr, "fail_count": 0}
	}
	if name != "" {
		row["name"] = name
	}
	if source != "" {
		row["source"] = source
	}
	if status {
		row["status"] = "1"
		row["disabled_by"] = ""
		row["reason"] = ""
		row["fail_count"] = 0
	} else {
		row["status"] = "0"
		row["disabled_by"] = "admin"
		row["reason"] = "管理员 " + admin + " 手动停用"
	}
	row["updated"] = time.Now().Unix()
	all[key] = row
	return collectHealthSave(all)
}

func collectHealthLogDates() []string {
	entries, err := os.ReadDir(collectHealthLogDir())
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".log") {
			out = append(out, strings.TrimSuffix(name, ".log"))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

func collectHealthReadLogs(date string, filter g.Map, page, limit int) ([]interface{}, int) {
	file := filepath.Join(collectHealthLogDir(), date+".log")
	b, err := os.ReadFile(file)
	if err != nil {
		return []interface{}{}, 0
	}
	lines := strings.Split(string(b), "\n")
	items := []interface{}{}
	key := strings.TrimSpace(fmt.Sprint(filter["key"]))
	kind := strings.TrimSpace(fmt.Sprint(filter["kind"]))
	result := strings.TrimSpace(fmt.Sprint(filter["result"]))
	wd := strings.ToLower(strings.TrimSpace(fmt.Sprint(filter["wd"])))
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var m map[string]interface{}
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if key != "" && fmt.Sprint(m["key"]) != key {
			continue
		}
		if kind != "" && fmt.Sprint(m["kind"]) != kind {
			continue
		}
		if result != "" && fmt.Sprint(m["result"]) != result {
			continue
		}
		if wd != "" {
			hay := strings.ToLower(fmt.Sprint(m["name"]) + " " + fmt.Sprint(m["url"]) + " " + fmt.Sprint(m["msg"]))
			if !strings.Contains(hay, wd) {
				continue
			}
		}
		items = append(items, m)
	}
	total := len(items)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	return items[start:end], total
}

// HealthToggle toggles collect endpoint availability (mirrors Collect::healthtoggle).
func (c *CollectController) HealthToggle(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法请求"})
		return
	}
	urlStr := strings.TrimSpace(r.Get("url").String())
	status := r.Get("status").String() == "1"
	name := strings.TrimSpace(r.Get("name").String())
	source := r.Get("source").String()
	if source != "hub" {
		source = "custom"
	}
	if urlStr == "" || (!strings.HasPrefix(urlStr, "http://") && !strings.HasPrefix(urlStr, "https://")) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	adminName := ""
	if a := r.GetCtxVar("admin_name"); a != nil {
		adminName = fmt.Sprint(a.Val())
	}
	if err := collectHealthSetStatus(urlStr, status, name, source, adminName); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
		return
	}
	msg := "已启用"
	if !status {
		msg = "已停用"
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": msg})
}

// HealthLog shows collect health logs (mirrors Collect::healthlog).
func (c *CollectController) HealthLog(r *ghttp.Request) {
	param := r.GetMap()
	if param == nil {
		param = g.Map{}
	}
	page := gconv.Int(param["page"])
	if page < 1 {
		page = 1
	}
	limit := gconv.Int(param["limit"])
	if limit < 1 {
		limit = 50
	}
	date := fmt.Sprint(param["date"])
	if !collectHealthDateRe(date) {
		date = time.Now().Format("2006-01-02")
	}
	filterKey := strings.TrimSpace(fmt.Sprint(param["key"]))
	filter := g.Map{
		"key":    filterKey,
		"kind":   fmt.Sprint(param["kind"]),
		"result": fmt.Sprint(param["result"]),
		"wd":     strings.TrimSpace(fmt.Sprint(param["wd"])),
	}
	list, total := collectHealthReadLogs(date, filter, page, limit)
	dates := collectHealthLogDates()
	var endpoint g.Map
	if filterKey != "" {
		all := collectHealthAll()
		if v, ok := all[filterKey]; ok {
			if m, ok2 := v.(map[string]interface{}); ok2 {
				endpoint = g.Map(m)
			} else if m2, ok3 := v.(g.Map); ok3 {
				endpoint = m2
			}
		}
	}
	filter["date"] = date
	p2 := g.Map{}
	for k, v := range filter {
		p2[k] = v
	}
	p2["page"] = "{page}"
	p2["limit"] = "{limit}"
	RenderAdminTpl(r, "admin/collect/healthlog.html", g.Map{
		"list": list, "total": total, "page": page, "limit": limit,
		"dates": dates, "endpoint": endpoint, "filter": filter, "param": p2,
		"title": "采集接口日志",
	})
}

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
		// try all mids; prefer exact match
		localType, ok := typeList[val]
		if !ok {
			for _, m := range []string{"1", "2", "8", "9", "11", "12", "13"} {
				if lt, ok2 := typeList[m+":"+val]; ok2 {
					localType, ok = lt, true
					break
				}
			}
		}
		if ok {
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

		// Collection filtering (mirrors PHP params built by admin/collect
		// index and forwarded by vod_data()).
		"filter":       r.Get("filter").String(),
		"filter_from":  r.Get("filter_from").String(),
		"filter_year":  r.Get("filter_year").String(),
		"opt":          r.Get("opt").String(),
		"sync_pic_opt": r.Get("sync_pic_opt").String(),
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
func (c *CollectController) applyBindLogic(typeList []interface{}, cjflag string, mid ...string) []interface{} {
	bindList := loadBindConfig()
	typeCache := loadTypeList(mid...)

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

func matchLocalTypeIDByName(param g.Map, remoteTypeName string) int {
	name := strings.TrimSpace(remoteTypeName)
	if name == "" {
		return 0
	}
	mid := strings.TrimSpace(gconv.String(param["mid"]))
	if mid == "" {
		mid = "1"
	}
	for _, lt := range loadTypeList(mid) {
		if strings.TrimSpace(gconv.String(lt["type_name"])) == name {
			return gconv.Int(lt["type_id"])
		}
	}
	return 0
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
	typeList := c.applyBindLogic(typeListRaw, gconv.String(param["cjflag"]), gconv.String(param["mid"]))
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
	typeList := loadTypeList(mid)
	if mid == "13" {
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

	// Load collection config and prepare filters (mirrors the head of
	// Collect::vod_data()).
	cfgSection := "vod"
	if gconv.String(param["mid"]) == "13" {
		cfgSection = "drama"
	}
	vodCfg := collectSettingsBySection(cfgSection)
	filterArr := make([]string, 0)
	for _, word := range strings.Split(gconv.String(vodCfg["filter"]), ",") {
		if !phpEmpty(word) {
			filterArr = append(filterArr, word)
		}
	}
	filterYearList := collectUniqueIntList(gconv.String(param["filter_year"]))
	filterFrom := gconv.String(param["filter_from"])
	paramFilter := gconv.Int(param["filter"])
	paramOpt := gconv.Int(param["opt"])
	syncPicOpt := gconv.Int(param["sync_pic_opt"])
	configSyncPic := gconv.Int(vodCfg["pic"])
	if syncPicOpt > 0 {
		configSyncPic = syncPicOpt
	}
	pseName := parseCollectPse(gconv.String(vodCfg["namewords"]), true)
	pseSyn := parseCollectPse(gconv.String(vodCfg["thesaurus"]), true)
	psePlayer := parseCollectPse(gconv.String(vodCfg["playerwords"]), true)
	pseArea := parseCollectPse(gconv.String(vodCfg["areawords"]), true)
	pseLang := parseCollectPse(gconv.String(vodCfg["langwords"]), true)
	pseRnd := make([]string, 0)
	for _, word := range strings.Split(gconv.String(vodCfg["words"]), "#") {
		if word != "" {
			pseRnd = append(pseRnd, word)
		}
	}
	uprule := "," + gconv.String(vodCfg["uprule"])
	upruleA := strings.Contains(uprule, "a")
	upruleB := strings.Contains(uprule, "b")
	upruleC := strings.Contains(uprule, "c")
	upruleD := strings.Contains(uprule, "d")
	upruleE := strings.Contains(uprule, "e")
	upruleF := strings.Contains(uprule, "f")
	upruleG := strings.Contains(uprule, "g")
	upruleH := strings.Contains(uprule, "h")
	upruleI := strings.Contains(uprule, "i")
	upruleJ := strings.Contains(uprule, "j")
	upruleK := strings.Contains(uprule, "k")
	upruleL := strings.Contains(uprule, "l")
	upruleM := strings.Contains(uprule, "m")
	upruleN := strings.Contains(uprule, "n")
	upruleO := strings.Contains(uprule, "o")
	upruleP := strings.Contains(uprule, "p")
	upruleQ := strings.Contains(uprule, "q")
	upruleR := strings.Contains(uprule, "r")
	upruleS := strings.Contains(uprule, "s")
	upruleT := strings.Contains(uprule, "t")
	upruleU := strings.Contains(uprule, "u")
	upruleV := strings.Contains(uprule, "v")
	upruleW := strings.Contains(uprule, "w")
	urlroleMerge := gconv.Int(vodCfg["urlrole"]) == 1

	// Process each video item (type_id already set by collectVodXML/JSON)
	for idx, raw := range dataList {
		v, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}

		// Work on a copy: PHP's vod_data() mutates $v for every record and
		// the same field set is then used for insert or update.
		item := g.Map{}
		for key, value := range v {
			item[key] = value
		}
		delete(item, "vod_id")

		vodName := gconv.String(item["vod_name"])
		typeID := gconv.Int(item["type_id"])
		color := "red"
		des := ""
		skipMsg := ""
		skipPlayFrom := make([]string, 0)
		insertedOrUpdated := false

		switch {
		case typeID == 0:
			des = collectLang("model/collect/type_err")
		case phpEmpty(item["vod_name"]):
			des = collectLang("model/collect/name_err")
		case macArrayFilter(filterArr, vodName):
			des = collectLang("model/collect/name_in_filter_err")
		case len(filterYearList) > 0 && !collectContainsInt(filterYearList, gconv.Int(item["vod_year"])):
			color = "orange"
			des = fmt.Sprintf("year [%d] not in: %s", gconv.Int(item["vod_year"]), joinIntList(filterYearList))
		default:
			// Strip tags from every field except long body/plot fields.
			for key, value := range item {
				if !strings.Contains(key, "_content") && key != "vod_plot_detail" {
					item[key] = macStripTags(gconv.String(value))
				}
			}
			vodName = gconv.String(item["vod_name"])

			typeID1 := 0
			if localType, ok := typeList[fmt.Sprintf("%d", typeID)]; ok {
				typeID1 = gconv.Int(localType["type_pid"])
			}
			item["type_id_1"] = typeID1
			if phpEmpty(item["vod_en"]) {
				item["vod_en"] = typeToPinyin(vodName)
			}
			if phpEmpty(item["vod_letter"]) {
				en := gconv.String(item["vod_en"])
				if en != "" {
					first, _ := utf8.DecodeRuneInString(en)
					item["vod_letter"] = strings.ToUpper(string(first))
				} else {
					item["vod_letter"] = ""
				}
			}

			now := time.Now().Unix()
			timeAdd := gconv.String(item["vod_time_add"])
			if timeAdd == "" || len(timeAdd) != 10 {
				item["vod_time_add"] = now
			} else {
				item["vod_time_add"] = gconv.Int(timeAdd)
			}
			item["vod_time"] = now
			if timeUpdate := gconv.String(item["vod_time_update"]); len(timeUpdate) == 10 {
				item["vod_time"] = gconv.Int(timeUpdate)
			}
			// Collected content is published immediately; it must not default to
			// "unreviewed". (PHP uses collect.vod.status, but a missing/empty
			// value previously collapsed to 0.) Always mark collected rows as
			// reviewed (vod_status/drama_status = 1).
			item["vod_status"] = 1
			item["vod_lock"] = gconv.Int(item["vod_lock"])
			item["vod_year"] = gconv.Int(item["vod_year"])
			item["vod_level"] = gconv.Int(item["vod_level"])
			item["vod_hits"] = gconv.Int(item["vod_hits"])
			item["vod_hits_day"] = gconv.Int(item["vod_hits_day"])
			item["vod_hits_week"] = gconv.Int(item["vod_hits_week"])
			item["vod_hits_month"] = gconv.Int(item["vod_hits_month"])
			item["vod_stint_play"] = gconv.Int(item["vod_stint_play"])
			item["vod_stint_down"] = gconv.Int(item["vod_stint_down"])
			item["vod_total"] = gconv.Int(item["vod_total"])
			item["vod_serial"] = gconv.Int(item["vod_serial"])
			item["vod_isend"] = gconv.Int(item["vod_isend"])
			item["vod_up"] = gconv.Int(item["vod_up"])
			item["vod_down"] = gconv.Int(item["vod_down"])
			item["vod_score_all"] = gconv.Int(item["vod_score_all"])
			item["vod_score_num"] = gconv.Int(item["vod_score_num"])
			item["vod_weekday"] = gconv.Int(item["vod_weekday"])
			item["vod_douban_id"] = gconv.Int(item["vod_douban_id"])

			item["vod_class"] = macTxtMerge(gconv.String(item["vod_class"]), gconv.String(item["type_name"]))
			item["vod_actor"] = macFormatText(gconv.String(item["vod_actor"]), true)
			item["vod_director"] = macFormatText(gconv.String(item["vod_director"]), true)
			item["vod_class"] = macFormatText(gconv.String(item["vod_class"]), true)
			item["vod_tag"] = macFormatText(gconv.String(item["vod_tag"]), true)

			item["vod_plot_name"] = gconv.String(item["vod_plot_name"])
			item["vod_plot_detail"] = gconv.String(item["vod_plot_detail"])
			item["vod_content"] = gconv.String(item["vod_content"])
			if !phpEmpty(item["vod_plot_name"]) {
				item["vod_plot"] = 1
				item["vod_plot_name"] = strings.Trim(gconv.String(item["vod_plot_name"]), "$")
			}
			if !phpEmpty(item["vod_plot_detail"]) {
				item["vod_plot_detail"] = strings.Trim(gconv.String(item["vod_plot_detail"]), "$")
			}

			if phpEmpty(item["vod_isend"]) && !phpEmpty(item["vod_serial"]) {
				item["vod_isend"] = 0
			}

			if hitsStart, hitsEnd := gconv.Int(vodCfg["hits_start"]), gconv.Int(vodCfg["hits_end"]); hitsStart > 0 && hitsEnd > 0 {
				item["vod_hits"] = collectRandomInt(hitsStart, hitsEnd)
				item["vod_hits_day"] = collectRandomInt(hitsStart, hitsEnd)
				item["vod_hits_week"] = collectRandomInt(hitsStart, hitsEnd)
				item["vod_hits_month"] = collectRandomInt(hitsStart, hitsEnd)
			}
			if upStart, upEnd := gconv.Int(vodCfg["updown_start"]), gconv.Int(vodCfg["updown_end"]); upStart > 0 && upEnd != 0 {
				item["vod_up"] = collectRandomInt(upStart, upEnd)
				item["vod_down"] = collectRandomInt(upStart, upEnd)
			}
			if gconv.Int(vodCfg["score"]) == 1 {
				item["vod_score_num"] = collectRandomInt(1, 1000)
				item["vod_score_all"] = gconv.Int(item["vod_score_num"]) * collectRandomInt(1, 10)
				item["vod_score"] = collectRound1(float64(gconv.Int(item["vod_score_all"])) / float64(gconv.Int(item["vod_score_num"])))
			} else {
				item["vod_score"] = gconv.Float64(item["vod_score"])
			}

			if gconv.Int(vodCfg["psename"]) == 1 {
				item["vod_name"] = pseName.apply(gconv.String(item["vod_name"]))
				vodName = gconv.String(item["vod_name"])
			}
			if gconv.Int(vodCfg["psernd"]) == 1 && len(pseRnd) > 0 {
				item["vod_content"] = applyRandomWords(pseRnd, gconv.String(item["vod_content"]))
			}
			if gconv.Int(vodCfg["psesyn"]) == 1 {
				item["vod_content"] = pseSyn.apply(gconv.String(item["vod_content"]))
			}
			if gconv.Int(vodCfg["pseplayer"]) == 1 {
				item["vod_play_from"] = psePlayer.apply(gconv.String(item["vod_play_from"]))
			}
			if gconv.Int(vodCfg["psearea"]) == 1 {
				item["vod_area"] = pseArea.apply(gconv.String(item["vod_area"]))
			}
			if gconv.Int(vodCfg["pselang"]) == 1 {
				item["vod_lang"] = pseLang.apply(gconv.String(item["vod_lang"]))
			}
			item["vod_blurb"] = cleanCollectBlurb(gconv.String(item["vod_blurb"]), gconv.String(item["vod_content"]))

			// Filter play groups by configured players and download groups by
			// configured downers. Missing groups are dropped but the record is
			// still inserted/updated, exactly like PHP.
			playGroups := collectSplitGroups(
				gconv.String(item["vod_play_from"]), gconv.String(item["vod_play_url"]),
				gconv.String(item["vod_play_server"]), gconv.String(item["vod_play_note"]),
			)
			downGroups := collectSplitGroups(
				gconv.String(item["vod_down_from"]), gconv.String(item["vod_down_url"]),
				gconv.String(item["vod_down_server"]), gconv.String(item["vod_down_note"]),
			)
			playConfig := loadPlayerConfigMap()
			if mid == "13" {
				playConfig = loadConfigMapByKey("dramaplayer")
			}
			playGroups, skipPlayFrom = collectGroupsByPlayer(playGroups, playConfig, true)
			downGroups, _ = collectGroupsByPlayer(downGroups, loadDownerConfigMap(), false)

			playFrom, playURL, playServer, playNote := collectJoinGroups(playGroups)
			downFrom, downURL, downServer, downNote := collectJoinGroups(downGroups)
			item["vod_play_from"] = playFrom
			item["vod_play_url"] = playURL
			item["vod_play_server"] = playServer
			item["vod_play_note"] = playNote
			item["vod_down_from"] = downFrom
			item["vod_down_url"] = downURL
			item["vod_down_server"] = downServer
			item["vod_down_note"] = downNote

			filterPlayGroups := collectGroupsByCodes(playGroups, filterFrom)
			filterDownGroups := collectGroupsByCodes(downGroups, filterFrom)

			record, findErr := findCollectVodRecord(db, vodTable, item, vodCfg)
			if findErr == nil && gconv.Int(vodCfg["tag"]) == 1 && phpEmpty(item["vod_tag"]) &&
				(record == nil || record.IsEmpty() || phpEmpty(collectRecStr(record, "vod_tag"))) {
				item["vod_tag"] = macFilterXSS(macGetTag(gconv.String(item["vod_name"]), gconv.String(item["vod_content"])))
			}
			if findErr != nil {
				des = "查询失败: " + findErr.Error()
			} else if record == nil || record.IsEmpty() {
				// INSERT (mirrors PHP "新增")
				if paramOpt == 2 {
					des = collectLang("model/collect/not_check_add")
				} else {
					if paramFilter == 1 || paramFilter == 2 {
						item["vod_play_from"], item["vod_play_url"], item["vod_play_server"], item["vod_play_note"] = collectJoinGroups(filterPlayGroups)
						item["vod_down_from"], item["vod_down_url"], item["vod_down_server"], item["vod_down_note"] = collectJoinGroups(filterDownGroups)
					}
					item["vod_remarks"] = macVodEpisodeRemarks(gconv.String(item["vod_remarks"]), gconv.String(item["vod_play_url"]))
					item["vod_pic"] = syncCollectImage(configSyncPic, gconv.String(item["vod_pic"]), "vod")

					insertData := buildCollectInsertData(item)
					insertData = formatVodDataBeforeDB(insertData)
					if mid == "13" {
						insertData = withDramaFields(insertData)
					}
					result, insertErr := db.Model(vodTable).Data(insertData).Insert()
					if insertErr != nil {
						des = "新增失败: " + insertErr.Error()
					} else {
						if mid == "13" {
							syncDramaVodID(db, vodTable, result)
						}
						color = "green"
						des = collectLang("model/collect/add_ok")
						insertedOrUpdated = true
					}
				}
			} else {
				// UPDATE (mirrors PHP "更新")
				if phpEmpty(vodCfg["uprule"]) {
					des = collectLang("model/collect/uprule_empty")
				} else if collectRecInt(record, "vod_lock") == 1 {
					des = collectLang("model/collect/data_lock")
				} else if paramOpt == 1 {
					des = collectLang("model/collect/not_check_update")
				} else {
					update := g.Map{}
					episodeCounts := make([]collectEpisodeCount, 0)
					setEpisodeCount := func(from string, count int) {
						for i := range episodeCounts {
							if episodeCounts[i].From == from {
								episodeCounts[i].Count = count
								return
							}
						}
						episodeCounts = append(episodeCounts, collectEpisodeCount{From: from, Count: count})
					}

					updatePlayGroups := playGroups
					updateDownGroups := downGroups
					if paramFilter == 1 || paramFilter == 3 {
						updatePlayGroups = filterPlayGroups
						updateDownGroups = filterDownGroups
					}

					// uprule a: play groups
					ec := false
					if upruleA && !phpEmpty(item["vod_play_from"]) {
						oldFrom := collectRecStr(record, "vod_play_from")
						oldURL := collectRecStr(record, "vod_play_url")
						oldServer := collectRecStr(record, "vod_play_server")
						oldNote := collectRecStr(record, "vod_play_note")
						infoFrom := oldFrom
						for _, group := range updatePlayGroups {
							cjFrom := group.From
							cjURL := group.URL
							cjServer := group.Server
							cjNote := group.Note
							episodeCount := 0
							if cjURL != "" {
								episodeCount = len(strings.Split(cjURL, "#"))
							}
							setEpisodeCount(cjFrom, episodeCount)

							if cjURL == collectRecStr(record, "vod_play_url") {
								des += collectLang("model/collect/playurl_same")
							} else if cjFrom == "" {
								des += collectLang("model/collect/playfrom_empty")
							} else if !strings.Contains("$$$"+infoFrom+"$$$", "$$$"+cjFrom+"$$$") {
								color = "green"
								des += collectLang("model/collect/playgroup_add_ok", cjFrom)
								if oldFrom != "" {
									oldURL += "$$$"
									oldFrom += "$$$"
									oldServer += "$$$"
									oldNote += "$$$"
								}
								oldURL += cjURL
								oldFrom += cjFrom
								oldServer += cjServer
								oldNote += cjNote
								ec = true
							} else if cjURL != "" {
								arr1 := strings.Split(oldURL, "$$$")
								arr2 := strings.Split(oldFrom, "$$$")
								arrNote := strings.Split(oldNote, "$$$")
								playKey := indexOfString(arr2, cjFrom)
								if playKey < 0 {
									continue
								}
								oldGroupURL := ""
								if playKey < len(arr1) {
									oldGroupURL = arr1[playKey]
								}
								if oldGroupURL == cjURL {
									des += collectLang("model/collect/playgroup_same", cjFrom)
								} else {
									color = "green"
									des += collectLang("model/collect/playgroup_update_ok", cjFrom)
									if urlroleMerge {
										merged := uniqueStrings(append(strings.Split(oldGroupURL, "#"), strings.Split(cjURL, "#")...))
										cjURL = strings.Join(merged, "#")
									}
									arr1 = setCollectGroupValue(arr1, playKey, cjURL)
									// PHP assigns the note unconditionally, even when
									// the stored note list is shorter.
									arrNote = setCollectGroupValue(arrNote, playKey, cjNote)
									ec = true
								}
								oldURL = strings.Join(arr1, "$$$")
								oldNote = strings.Join(arrNote, "$$$")
							}
						}
						if ec {
							update["vod_play_from"] = oldFrom
							update["vod_play_url"] = oldURL
							update["vod_play_server"] = oldServer
							update["vod_play_note"] = oldNote
						}
					}

					// uprule b: download groups
					ec = false
					if upruleB && !phpEmpty(item["vod_down_from"]) {
						oldFrom := collectRecStr(record, "vod_down_from")
						oldURL := collectRecStr(record, "vod_down_url")
						oldServer := collectRecStr(record, "vod_down_server")
						oldNote := collectRecStr(record, "vod_down_note")
						infoFrom := oldFrom
						for _, group := range updateDownGroups {
							cjFrom := group.From
							cjURL := group.URL
							cjServer := group.Server
							cjNote := group.Note
							if cjURL == collectRecStr(record, "vod_down_url") {
								des += collectLang("model/collect/downurl_same")
							} else if cjFrom == "" {
								des += collectLang("model/collect/downfrom_empty")
							} else if !strings.Contains("$$$"+infoFrom+"$$$", "$$$"+cjFrom+"$$$") {
								color = "green"
								des += collectLang("model/collect/downgroup_add_ok", cjFrom)
								if oldFrom != "" {
									oldURL += "$$$"
									oldFrom += "$$$"
									oldServer += "$$$"
									oldNote += "$$$"
								}
								oldURL += cjURL
								oldFrom += cjFrom
								oldServer += cjServer
								oldNote += cjNote
								ec = true
							} else if cjURL != "" {
								arr1 := strings.Split(oldURL, "$$$")
								arr2 := strings.Split(oldFrom, "$$$")
								downKey := indexOfString(arr2, cjFrom)
								if downKey < 0 {
									continue
								}
								oldGroupURL := ""
								if downKey < len(arr1) {
									oldGroupURL = arr1[downKey]
								}
								if oldGroupURL == cjURL {
									des += collectLang("model/collect/downgroup_same", cjFrom)
								} else {
									color = "green"
									des += collectLang("model/collect/downgroup_update_ok", cjFrom)
									if urlroleMerge {
										merged := uniqueStrings(append(strings.Split(oldGroupURL, "#"), strings.Split(cjURL, "#")...))
										cjURL = strings.Join(merged, "#")
									}
									arr1 = setCollectGroupValue(arr1, downKey, cjURL)
									ec = true
								}
								oldURL = strings.Join(arr1, "$$$")
							}
						}
						if ec {
							update["vod_down_from"] = oldFrom
							update["vod_down_url"] = oldURL
							update["vod_down_server"] = oldServer
							update["vod_down_note"] = oldNote
						}
					}

					if upruleC && !phpEmpty(item["vod_serial"]) && gconv.Int(item["vod_serial"]) != collectRecInt(record, "vod_serial") {
						serial := gconv.Int(item["vod_serial"])
						if infoSerial := collectRecInt(record, "vod_serial"); infoSerial > serial {
							serial = infoSerial
						}
						update["vod_serial"] = serial
					}
					if upruleD {
						if remarks, ok := handleCollectVodRemarks(item, record, update, episodeCounts); ok {
							update["vod_remarks"] = remarks
						}
					}
					if upruleE && !phpEmpty(item["vod_director"]) && gconv.String(item["vod_director"]) != collectRecStr(record, "vod_director") {
						update["vod_director"] = gconv.String(item["vod_director"])
					}
					if upruleF && !phpEmpty(item["vod_actor"]) && gconv.String(item["vod_actor"]) != collectRecStr(record, "vod_actor") {
						update["vod_actor"] = gconv.String(item["vod_actor"])
					}
					if upruleG && !phpEmpty(item["vod_year"]) && gconv.Int(item["vod_year"]) != collectRecInt(record, "vod_year") {
						update["vod_year"] = gconv.Int(item["vod_year"])
					}
					if upruleH && !phpEmpty(item["vod_area"]) && gconv.String(item["vod_area"]) != collectRecStr(record, "vod_area") {
						update["vod_area"] = gconv.String(item["vod_area"])
					}
					if upruleI && !phpEmpty(item["vod_lang"]) && gconv.String(item["vod_lang"]) != collectRecStr(record, "vod_lang") {
						update["vod_lang"] = gconv.String(item["vod_lang"])
					}
					if upruleJ {
						infoPic := collectRecStr(record, "vod_pic")
						newPic := gconv.String(item["vod_pic"])
						if (strings.HasPrefix(infoPic, "http") || infoPic == "") && (newPic != infoPic || strings.Contains(infoPic, "#err")) {
							update["vod_pic"] = syncCollectImage(configSyncPic, newPic, "vod")
						}
					}
					if upruleK && !phpEmpty(item["vod_content"]) && gconv.String(item["vod_content"]) != collectRecStr(record, "vod_content") {
						update["vod_content"] = gconv.String(item["vod_content"])
					}
					if upruleL && !phpEmpty(item["vod_tag"]) && gconv.String(item["vod_tag"]) != collectRecStr(record, "vod_tag") {
						update["vod_tag"] = gconv.String(item["vod_tag"])
					}
					if upruleM && !phpEmpty(item["vod_sub"]) && gconv.String(item["vod_sub"]) != collectRecStr(record, "vod_sub") {
						update["vod_sub"] = gconv.String(item["vod_sub"])
					}
					if upruleN && !phpEmpty(item["vod_class"]) && gconv.String(item["vod_class"]) != collectRecStr(record, "vod_class") {
						update["vod_class"] = macTxtMerge(collectRecStr(record, "vod_class"), gconv.String(item["vod_class"]))
					}
					if upruleO && !phpEmpty(item["vod_writer"]) && gconv.String(item["vod_writer"]) != collectRecStr(record, "vod_writer") {
						update["vod_writer"] = gconv.String(item["vod_writer"])
					}
					if upruleP && !phpEmpty(item["vod_version"]) && gconv.String(item["vod_version"]) != collectRecStr(record, "vod_version") {
						update["vod_version"] = gconv.String(item["vod_version"])
					}
					if upruleQ && !phpEmpty(item["vod_state"]) && gconv.String(item["vod_state"]) != collectRecStr(record, "vod_state") {
						update["vod_state"] = gconv.String(item["vod_state"])
					}
					if upruleR && !phpEmpty(item["vod_blurb"]) && gconv.String(item["vod_blurb"]) != collectRecStr(record, "vod_blurb") {
						update["vod_blurb"] = gconv.String(item["vod_blurb"])
					}
					if upruleS && !phpEmpty(item["vod_tv"]) && gconv.String(item["vod_tv"]) != collectRecStr(record, "vod_tv") {
						update["vod_tv"] = gconv.String(item["vod_tv"])
					}
					if upruleT && !phpEmpty(item["vod_weekday"]) && gconv.Int(item["vod_weekday"]) != collectRecInt(record, "vod_weekday") {
						update["vod_weekday"] = gconv.Int(item["vod_weekday"])
					}
					if upruleU && !phpEmpty(item["vod_total"]) && gconv.Int(item["vod_total"]) != collectRecInt(record, "vod_total") {
						update["vod_total"] = gconv.Int(item["vod_total"])
					}
					if upruleV && gconv.Int(item["vod_isend"]) != collectRecInt(record, "vod_isend") {
						update["vod_isend"] = gconv.Int(item["vod_isend"])
					}
					if upruleW && !phpEmpty(item["vod_plot_name"]) && gconv.String(item["vod_plot_name"]) != collectRecStr(record, "vod_plot_name") {
						update["vod_plot"] = 1
						update["vod_plot_name"] = gconv.String(item["vod_plot_name"])
						update["vod_plot_detail"] = gconv.String(item["vod_plot_detail"])
					}

					if len(update) > 0 {
						curRemarks := collectRecStr(record, "vod_remarks")
						if remarks, ok := update["vod_remarks"]; ok {
							curRemarks = gconv.String(remarks)
						}
						curPlayURL := collectRecStr(record, "vod_play_url")
						if playURLValue, ok := update["vod_play_url"]; ok {
							curPlayURL = gconv.String(playURLValue)
						}
						fixedRemarks := macVodEpisodeRemarks(curRemarks, curPlayURL)
						if fixedRemarks == collectRecStr(record, "vod_remarks") {
							delete(update, "vod_remarks")
						} else {
							update["vod_remarks"] = fixedRemarks
						}
					}

					if len(update) > 0 {
						update["vod_time"] = now
						update = formatVodDataBeforeDB(update)
						if mid == "13" {
							update = withDramaFields(update)
						}
						if _, updateErr := db.Model(vodTable).Where("vod_id", collectRecInt(record, "vod_id")).Data(update).Update(); updateErr != nil {
							color = "red"
							des = "更新失败: " + updateErr.Error()
						} else {
							color = "green"
							insertedOrUpdated = true
						}
					} else {
						des = collectLang("model/collect/not_need_update")
					}
				}
			}
		}

		if len(skipPlayFrom) > 0 {
			seen := map[string]bool{}
			unique := make([]string, 0, len(skipPlayFrom))
			for _, code := range skipPlayFrom {
				if !seen[code] {
					seen[code] = true
					unique = append(unique, code)
				}
			}
			skipMsg += " <font color='orange'>" + fmt.Sprintf(collectLang("model/collect/playfrom_skip"), html.EscapeString(strings.Join(unique, ","))) + "</font>"
		}
		_ = insertedOrUpdated
		r.Response.Write(fmt.Sprintf("%d、%s <font color='%s'>%s</font>%s<br>", idx+1, vodName, color, des, skipMsg))
		r.Response.Flush()
	}

	// Auto-pagination logic (mirrors PHP vod_data tail)
	r.Response.Write("<hr>")
	r.Response.Flush()

	collectIDStr := gconv.String(param["id"])
	timespan := collectTimespan()

	if ac == "cjsel" {
		// cjsel: single page done, redirect back to list (or referer like PHP)
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		// PHP prefers HTTP_REFERER for cjsel redirect
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		writeCollectJumpHTML(r, redirectURL, timespan)
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}

	// cjday / cjall: auto-paginate
	if pageNow < pageCount {
		nextPage := pageNow + 1
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		writeCollectJumpHTML(r, redirectURL, timespan)
	} else {
		// Last page, done
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		writeCollectJumpHTML(r, redirectURL, timespan)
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

	typeList := loadTypeList("2")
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
	timespan := collectTimespan()
	if ac == "cjsel" {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		writeCollectJumpHTML(r, redirectURL, timespan)
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}
	if pageNow < pageCount {
		nextPage := pageNow + 1
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		writeCollectJumpHTML(r, redirectURL, timespan)
	} else {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		writeCollectJumpHTML(r, redirectURL, timespan)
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

	typeList := loadTypeList("12")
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
	timespan := collectTimespan()
	if ac == "cjsel" {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		if ref := r.GetHeader("Referer"); ref != "" {
			redirectURL = ref
		}
		writeCollectJumpHTML(r, redirectURL, timespan)
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}
	if pageNow < pageCount {
		nextPage := pageNow + 1
		redirectURL := buildCollectRedirectURL(collectIDStr, param, ac)
		redirectURL = setQueryParam(redirectURL, "page", fmt.Sprintf("%d", nextPage))
		writeCollectJumpHTML(r, redirectURL, timespan)
	} else {
		r.Response.Write("<span>采集完成</span><br>")
		r.Response.Flush()
		redirectURL := buildCollectRedirectURL(collectIDStr, param, "list")
		writeCollectJumpHTML(r, redirectURL, timespan)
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

// Timing renders the auto-task (timed collection/generation) page.
func (c *CollectController) Timing(r *ghttp.Request) {
	typeIDs := ""
	db, ok := dbOK()
	if ok {
		now := time.Now()
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
		recs, err := db.Model(vodTable()).Fields("DISTINCT type_id").Where("vod_time >=", start).All()
		if err == nil {
			parts := []string{}
			for _, rec := range recs {
				id := gconv.String(rec["type_id"])
				if id != "" && id != "0" {
					parts = append(parts, id)
				}
			}
			typeIDs = strings.Join(parts, ",")
		}
	}
	RenderAdminTpl(r, "admin/collect/timing.html", g.Map{
		"title":              "定时挂机",
		"vod_type_ids_today": typeIDs,
	})
}

func collectTimespan() int {

	cfg := loadMaccmsConfig()
	if cfg != nil {
		if app, ok := cfg["app"].(map[string]interface{}); ok {
			v := gconv.Int(app["collect_timespan"])
			if v > 0 {
				return v
			}
		}
	}
	return 1
}

// writeCollectJumpHTML outputs the same jump UX as maccms10 (pause N seconds then continue, with manual link).
func writeCollectJumpHTML(r *ghttp.Request, redirectURL string, timespan int) {
	if timespan < 1 {
		timespan = 1
	}
	sec := fmt.Sprintf("%d", timespan)
	r.Response.Write("<br><span>暂停" + sec + "秒后继续  >>>  </span>")
	r.Response.Write("<a href=\"" + html.EscapeString(redirectURL) + "\" id=\"page_next_link\">如果您的浏览器没有自动跳转，请点击这里</a><br>")
	r.Response.Write("<script type=\"text/javascript\">")
	r.Response.Write("var time = " + sec + ";")
	r.Response.Write("var _t = setInterval(function(){time--; if(time<=0){clearInterval(_t); location.href='" + jsEscapeString(redirectURL) + "';}},1000);")
	r.Response.Write("</script>")
	r.Response.Flush()
}

func jsEscapeString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "'", "\\'")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	return s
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
	// Preserve all other params (mirrors PHP http_build_query($param)), so
	// filters and collection options survive page 2+ and the final redirect.
	for _, k := range []string{"mid", "cjflag", "cjurl", "t", "h", "type", "param", "wd", "limit",
		"filter", "filter_from", "filter_year", "opt", "sync_pic_opt"} {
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
// collectUserAgent matches maccms10's mac_curl_get(): some collection APIs
// (e.g. api.ffzyapi.com) reject Go's default "Go-http-client" User-Agent.
const collectUserAgent = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/45.0.2454.101 Safari/537.36"

// collectFetchTimeout bounds the complete request, including reading a slowly
// streamed response body. Collection APIs sometimes need longer than 30s.
const collectFetchTimeout = 120 * time.Second

func fetchURL(rawURL string) (string, error) {
	return fetchURLWithTimeout(rawURL, collectFetchTimeout)
}

func fetchURLWithTimeout(rawURL string, timeout time.Duration) (string, error) {
	if err := checkCjURL(rawURL); err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", collectUserAgent)
	// PHP mac_curl_get(): CURLOPT_REFERER = $url.
	req.Header.Set("Referer", rawURL)
	// PHP mac_curl_get(): no redirect following when verify_ssl=true.
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, http.StatusText(resp.StatusCode))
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
				// 未绑定时按分类名自动匹配本地同模块分类（避免入库后分类为空）
				remoteTypeName := strings.TrimSpace(gconv.String(item["type_name"]))
				if remoteTypeName != "" {
					if localID := matchLocalTypeIDByName(param, remoteTypeName); localID > 0 {
						item["type_id"] = localID
					}
				}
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
		XMLName xml.Name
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
		} else {
			// 未绑定时按分类名自动匹配本地同模块分类（避免入库后分类为空）
			remoteTypeName := strings.TrimSpace(v.Type)
			if remoteTypeName != "" {
				if localID := matchLocalTypeIDByName(param, remoteTypeName); localID > 0 {
					typeID = localID
				}
			}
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
