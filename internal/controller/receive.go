package controller

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/i18n"
	"maccms-go/internal/service"
)

// ReceiveController handles external collection data import (站外入库).
// External crawlers POST data to /api.php/receive/{type} with a password.
// The interface.mid config determines which module the data is imported to,
// overriding the URL type if needed.
type ReceiveController struct{}

func NewReceiveController() *ReceiveController {
	return &ReceiveController{}
}

// receiveResponse is the JSON response sent back to the crawler.
type receiveResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (c *ReceiveController) writeResp(r *ghttp.Request, code int, msg string) {
	r.Response.WriteJson(receiveResponse{Code: code, Msg: msg})
}

func postGet(r *ghttp.Request, key string) string {
	v := strings.TrimSpace(r.Get(key).String())
	if v != "" {
		return v
	}
	return postGetFull(r, key)
}

// checkPass verifies the collection password against the interface.pass config.
func (c *ReceiveController) checkPass(r *ghttp.Request) bool {
	pass := postGet(r, "pass")
	if pass == "" {
		pass = postGet(r, "mmkey")
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return false
	}

	iface, ok := cfgData["interface"].(map[string]interface{})
	if !ok {
		return false
	}

	status := gconv.String(iface["status"])
	if status != "1" {
		return false
	}

	correctPass := gconv.String(iface["pass"])
	return pass == correctPass
}

// resolveMid determines the actual import target module based on the URL endpoint.
// This matches the original maccmsv10 behavior: the module is determined by
// which API endpoint the crawler posts to, NOT by a config field.
// URL type → mid: vod=1, art=2, actor=8, role=9, website=11, manga=12, drama=13.
func (c *ReceiveController) resolveMid(urlType string) string {
	switch urlType {
	case "vod":
		return "1"
	case "art":
		return "2"
	case "actor":
		return "8"
	case "role":
		return "9"
	case "website":
		return "11"
	case "manga":
		return "12"
	case "drama":
		return "13"
	default:
		return "1"
	}
}

// ReceiveVod handles /api.php/receive/vod - imports video data.
func (c *ReceiveController) ReceiveVod(r *ghttp.Request) {
	c.receiveData(r, "vod")
}

// ReceiveArt handles /api.php/receive/art - imports novel/article data.
func (c *ReceiveController) ReceiveArt(r *ghttp.Request) {
	c.receiveData(r, "art")
}

// ReceiveActor handles /api.php/receive/actor - imports actor data.
func (c *ReceiveController) ReceiveActor(r *ghttp.Request) {
	c.receiveData(r, "actor")
}

// ReceiveRole handles /api.php/receive/role - imports role data.
func (c *ReceiveController) ReceiveRole(r *ghttp.Request) {
	c.receiveData(r, "role")
}

// ReceiveManga handles /api.php/receive/manga - imports manga data.
func (c *ReceiveController) ReceiveManga(r *ghttp.Request) {
	c.receiveData(r, "manga")
}

// ReceiveWebsite handles /api.php/receive/website - imports website data.
func (c *ReceiveController) ReceiveWebsite(r *ghttp.Request) {
	c.receiveData(r, "website")
}

// ReceiveDrama handles /api.php/receive/drama - imports drama data.
func (c *ReceiveController) ReceiveDrama(r *ghttp.Request) {
	c.receiveData(r, "drama")
}

// receiveData is the core import handler. It:
// 1. Verifies the password
// 2. Determines the target module from the URL endpoint
// 3. Parses the POST data (JSON or form-encoded)
// 4. Imports the data to the appropriate table
func (c *ReceiveController) receiveData(r *ghttp.Request, urlType string) {
	i18nInst := i18n.GetInstance()

	// Check password
	if !c.checkPass(r) {
		c.writeResp(r, 0, i18nInst.T("receive/pass_err"))
		return
	}

	// Determine target module from URL endpoint (matches maccmsv10 behavior)
	mid := c.resolveMid(urlType)

	// ---------- 1) Try "data" JSON payload parameter ----------
	dataStr := postGet(r, "data")

	// ---------- 2) If no "data" param, try raw POST body as JSON ----------
	if dataStr == "" {
		body := r.GetBody()
		if len(body) > 0 {
			trimmed := strings.TrimSpace(string(body))
			if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
				dataStr = trimmed
			}
		}
	}

	// ---------- 3) Parse items ----------
	var items []map[string]interface{}
	if dataStr != "" {
		dataStr = strings.TrimSpace(dataStr)
		if strings.HasPrefix(dataStr, "[") {
			if err := json.Unmarshal([]byte(dataStr), &items); err != nil {
				c.writeResp(r, 0, i18nInst.Tf("receive/json_parse_err", err.Error()))
				return
			}
		} else if strings.HasPrefix(dataStr, "{") {
			var item map[string]interface{}
			if err := json.Unmarshal([]byte(dataStr), &item); err != nil {
				c.writeResp(r, 0, i18nInst.Tf("receive/json_parse_err", err.Error()))
				return
			}
			items = []map[string]interface{}{item}
		}
	}

	// ---------- 4) Fallback: parse individual POST form fields (single item) ----------
	// This is the main mode used by 喵物动漫 caiji.php / jcy cms-style crawlers
	if len(items) == 0 {
		formValues := receiveFormValues(r)
		item := g.Map{}
		g.Log().Debugf(r.GetCtx(), "[Receive] method=%s ct=%s form_fields=%d body_len=%d", r.Method, r.Header.Get("Content-Type"), len(formValues), len(r.GetBody()))
		for k, vals := range formValues {
			// Skip control keys that aren't data
			if k == "pass" || k == "mmkey" || k == "data" || k == "mid" || k == "ac" {
				continue
			}
			if len(vals) > 0 && vals[0] != "" {
				item[k] = vals[0]
			}
		}
		// Some clients send fields as query params or in non-standard bodies.
		if len(item) == 0 {
			for k, v := range r.GetRequestMap() {
				if k == "pass" || k == "mmkey" || k == "data" || k == "mid" || k == "ac" {
					continue
				}
				s := strings.TrimSpace(gconv.String(v))
				if s != "" {
					item[k] = v
				}
			}
		}
		g.Log().Debugf(r.GetCtx(), "[Receive] Parsed item with %d fields, name=%v", len(item), item["vod_name"])
		if len(item) > 0 {
			items = []map[string]interface{}{item}
		}
	}

	if len(items) == 0 {
		c.writeResp(r, 0, i18nInst.T("receive/data_empty"))
		return
	}

	// Import data to the appropriate table based on mid
	successCount := 0
	failCount := 0
	for _, item := range items {
		err := c.importItem(item, mid)
		if err != nil {
			g.Log().Errorf(r.GetCtx(), "[Receive] import FAILED mid=%s name=%v err=%v", mid, item["vod_name"], err)
			failCount++
		} else {
			successCount++
		}
	}

	c.writeResp(r, 1, i18nInst.Tf("receive/result", successCount, failCount))
}

// truncateStr truncates a string to maxLen runes (UTF-8 safe).
func truncateStr(s string, maxLen int) string {
	if maxLen <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

// normalizeUrl fixes common URL escaping issues that appear when external APIs
// (or crawlers via form fields) pass JSON-encoded strings without decoding.
// Typical symptom: image URLs stored as `https:\/\/img.example.com\/a.jpg`
// with literal backslash-slash sequences instead of plain slashes.
func normalizeUrl(s string) string {
	if s == "" {
		return s
	}
	// Handle PHP / JSON style `\/` literal escape sequences that sometimes leak
	// through when a crawler sends already-JSON-encoded data via form fields.
	s = strings.ReplaceAll(s, `\/`, `/`)
	// Collapse any leftover escaped backslashes
	s = strings.ReplaceAll(s, `\\`, `\`)
	return strings.TrimSpace(s)
}

// normalizePicFields applies normalizeUrl to all picture-related fields in an
// item map, modifying the map in place and also returning the fixed values.
func normalizePicFields(item map[string]interface{}) (pic, slide, thumb, screenshot string) {
	pic = normalizeUrl(gconv.String(item["vod_pic"]))
	slide = normalizeUrl(gconv.String(item["vod_pic_slide"]))
	thumb = normalizeUrl(gconv.String(item["vod_pic_thumb"]))
	screenshot = normalizeUrl(gconv.String(item["vod_pic_screenshot"]))
	// If slide/thumb are empty but pic exists, default them to pic (mirrors caiji.php behavior).
	if slide == "" {
		slide = pic
	}
	if thumb == "" {
		thumb = pic
	}
	item["vod_pic"] = pic
	item["vod_pic_slide"] = slide
	item["vod_pic_thumb"] = thumb
	item["vod_pic_screenshot"] = screenshot
	return
}

// importItem imports a single data item to the appropriate table based on mid.
func (c *ReceiveController) importItem(item map[string]interface{}, mid string) error {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		return err
	}

	now := time.Now().Unix()

	// Fix escaped-slash image URLs (e.g. "https:\/\/img.example.com\/a.jpg")
	// for modules that use vod_pic_* fields.  Also falls back slide/thumb to
	// vod_pic if empty, matching what caiji.php already does on the crawler
	// side so the DB ends up consistent even if the crawler skips them.
	normalizePicFields(item)

	switch mid {
	case "1":
		// Video (vod table)
		return c.importVodData(db, cfg, item, now)
	case "13":
		// Drama (drama table, same field structure as vod)
		return c.importDramaData(db, cfg, item, now)
	case "2":
		// Novel/Art (art table)
		return c.importArtData(db, cfg, item, now)
	case "12":
		// Manga (manga table)
		return c.importMangaData(db, cfg, item, now)
	case "8":
		// Actor (actor table)
		return c.importActorData(db, cfg, item, now)
	case "9":
		// Role (role table)
		return c.importRoleData(db, cfg, item, now)
	case "11":
		// Website (website table)
		return c.importWebsiteData(db, cfg, item, now)
	default:
		// Default to vod
		return c.importVodData(db, cfg, item, now)
	}
}

// importActorData imports an actor item to the actor table.
func (c *ReceiveController) importActorData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "actor"
	name := gconv.String(item["vod_name"])
	if name == "" {
		name = gconv.String(item["actor_name"])
	}
	if name == "" {
		return errEmptyName
	}

	typeID, _ := resolveReceiveTypeID(db, "8", item)
	data := g.Map{
		"type_id":       typeID,
		"actor_name":    name,
		"actor_en":      gconv.String(item["vod_en"]),
		"actor_pic":     gconv.String(item["vod_pic"]),
		"actor_sex":     gconv.Int(item["vod_sex"]),
		"actor_blood":   gconv.String(item["vod_blood"]),
		"actor_height":  gconv.String(item["vod_height"]),
		"actor_weight":  gconv.String(item["vod_weight"]),
		"actor_birth":   gconv.String(item["vod_year"]),
		"actor_area":    gconv.String(item["vod_area"]),
		"actor_content": gconv.String(item["vod_content"]),
		"actor_status":  1,
	}

	record, _ := db.Model(tableName).Where("actor_name", name).One()
	if record == nil || record.IsEmpty() {
		data["actor_time"] = now
		data["actor_time_add"] = now
		data["actor_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	data["actor_time_update"] = now
	_, err := db.Model(tableName).Where("actor_name", name).Data(data).Update()
	return err
}

// importRoleData imports a role item to the role table.
func (c *ReceiveController) importRoleData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "role"
	name := gconv.String(item["vod_name"])
	if name == "" {
		name = gconv.String(item["role_name"])
	}
	if name == "" {
		return errEmptyName
	}

	typeID, _ := resolveReceiveTypeID(db, "9", item)
	data := g.Map{
		"type_id":      typeID,
		"role_name":    name,
		"role_en":      gconv.String(item["vod_en"]),
		"role_pic":     gconv.String(item["vod_pic"]),
		"role_actor":   gconv.String(item["vod_actor"]),
		"role_content": gconv.String(item["vod_content"]),
		"role_status":  1,
	}

	record, _ := db.Model(tableName).Where("role_name", name).One()
	if record == nil || record.IsEmpty() {
		data["role_time"] = now
		data["role_time_add"] = now
		data["role_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	data["role_time_update"] = now
	_, err := db.Model(tableName).Where("role_name", name).Data(data).Update()
	return err
}

// importWebsiteData imports a website item to the website table.
func (c *ReceiveController) importWebsiteData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "website"
	name := gconv.String(item["vod_name"])
	if name == "" {
		name = gconv.String(item["website_name"])
	}
	if name == "" {
		return errEmptyName
	}

	typeID, _ := resolveReceiveTypeID(db, "11", item)
	data := g.Map{
		"type_id":         typeID,
		"website_name":    name,
		"website_en":      gconv.String(item["vod_en"]),
		"website_pic":     gconv.String(item["vod_pic"]),
		"website_url":     gconv.String(item["vod_jumpurl"]),
		"website_grade":   gconv.Int(item["vod_score"]),
		"website_tag":     gconv.String(item["vod_tag"]),
		"website_content": gconv.String(item["vod_content"]),
		"website_status":  1,
	}

	record, _ := db.Model(tableName).Where("website_name", name).One()
	if record == nil || record.IsEmpty() {
		data["website_time"] = now
		data["website_time_add"] = now
		data["website_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	data["website_time_update"] = now
	_, err := db.Model(tableName).Where("website_name", name).Data(data).Update()
	return err
}

// collectPlayerFilterResult mirrors the play/down fields produced by PHP
// Collect::vod_data() after it drops groups without a matching player/downer.
type collectPlayerFilterResult struct {
	PlayFrom   string
	PlayURL    string
	PlayServer string
	PlayNote   string
	DownFrom   string
	DownURL    string
	DownServer string
	DownNote   string
	Skipped    []string
}

// filterCollectPlayData mirrors the array handling in application/common/model/Collect.php:681-957.
// PHP checks only whether config('vodplayer') has the same code as the source
// flag. It ignores status/parse and removes the whole group when the code is
// missing. Empty source flags are removed silently; callers decide whether to
// skip the whole item when no playable group remains.
func filterCollectPlayData(
	playFrom, playURL, playServer, playNote string,
	downFrom, downURL, downServer, downNote string,
) collectPlayerFilterResult {
	return filterCollectPlayDataWithConfig(playFrom, playURL, playServer, playNote, downFrom, downURL, downServer, downNote, loadPlayerConfigMap())
}

func filterCollectPlayDataWithConfig(
	playFrom, playURL, playServer, playNote string,
	downFrom, downURL, downServer, downNote string,
	players map[string]map[string]interface{},
) collectPlayerFilterResult {
	playFrom = applyCollectPlayerSynonyms(playFrom)

	filteredPlayFrom, filteredPlayURL, filteredPlayServer, filteredPlayNote, skipped := filterCollectGroupSet(
		playFrom, playURL, playServer, playNote, players,
	)
	filteredDownFrom, filteredDownURL, filteredDownServer, filteredDownNote, _ := filterCollectGroupSet(
		downFrom, downURL, downServer, downNote, loadDownerConfigMap(),
	)

	return collectPlayerFilterResult{
		PlayFrom:   filteredPlayFrom,
		PlayURL:    filteredPlayURL,
		PlayServer: filteredPlayServer,
		PlayNote:   filteredPlayNote,
		DownFrom:   filteredDownFrom,
		DownURL:    filteredDownURL,
		DownServer: filteredDownServer,
		DownNote:   filteredDownNote,
		Skipped:    skipped,
	}
}

// filterCollectGroupSet keeps only groups whose code exists in cfg. It mirrors
// the $$$-separated array handling in Collect::vod_data().
func filterCollectGroupSet(from, urls, servers, notes string, cfg map[string]map[string]interface{}) (string, string, string, string, []string) {
	if from == "" {
		return "", "", "", "", nil
	}

	fromList := strings.Split(from, "$$$")
	urlList := strings.Split(urls, "$$$")
	serverList := strings.Split(servers, "$$$")
	noteList := strings.Split(notes, "$$$")

	keptFrom := make([]string, 0, len(fromList))
	keptURL := make([]string, 0, len(fromList))
	keptServer := make([]string, 0, len(fromList))
	keptNote := make([]string, 0, len(fromList))
	skipped := make([]string, 0)
	seenSkipped := map[string]bool{}

	for i, code := range fromList {
		if code == "" {
			continue
		}
		if _, ok := cfg[code]; !ok {
			if !seenSkipped[code] {
				skipped = append(skipped, code)
				seenSkipped[code] = true
			}
			continue
		}

		url := ""
		if i < len(urlList) {
			// PHP rtrim($url, '#') before joining the group back together.
			url = strings.TrimRight(urlList[i], "#")
		}
		server := ""
		if i < len(serverList) {
			server = serverList[i]
		}
		note := ""
		if i < len(noteList) {
			note = noteList[i]
		}

		keptFrom = append(keptFrom, code)
		keptURL = append(keptURL, url)
		keptServer = append(keptServer, server)
		keptNote = append(keptNote, note)
	}

	return strings.Join(keptFrom, "$$$"),
		strings.Join(keptURL, "$$$"),
		strings.Join(keptServer, "$$$"),
		strings.Join(keptNote, "$$$"),
		skipped
}

// applyCollectPlayerSynonyms mirrors $config['pseplayer'] / playerwords in
// Collect::vod_data(). Only vod_play_from is rewritten by PHP, not down_from.
func applyCollectPlayerSynonyms(from string) string {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return from
	}
	collectCfg := gconv.Map(cfgData["collect"])
	vodCfg := gconv.Map(collectCfg["vod"])
	if gconv.Int(vodCfg["pseplayer"]) != 1 {
		return from
	}

	replacements := make([]string, 0)
	for _, item := range strings.Split(gconv.String(vodCfg["playerwords"]), "#") {
		pair := strings.SplitN(item, "=", 2)
		if len(pair) != 2 {
			continue
		}
		oldValue := strings.TrimSpace(pair[0])
		if oldValue == "" {
			continue
		}
		replacements = append(replacements, oldValue, strings.TrimSpace(pair[1]))
	}
	if len(replacements) == 0 {
		return from
	}
	return strings.NewReplacer(replacements...).Replace(from)
}

// importVodData imports a video item to the vod table.
func receiveInterfaceTypeKey(mid string) string {
	switch mid {
	case "1":
		return "vodtype"
	case "2":
		return "arttype"
	case "8":
		return "actortype"
	case "11":
		return "websitetype"
	case "12":
		return "mangatype"
	case "13":
		return "dramatype"
	default:
		return ""
	}
}

func resolveReceiveTypeID(db gdb.DB, mid string, item map[string]interface{}) (int, int) {
	midInt := gconv.Int(mid)
	if midInt <= 0 {
		midInt = 1
	}
	tbl := typeTableByMid(midInt)
	typeID := gconv.Int(item["type_id"])

	resolveLocal := func(local string) (int, int, bool) {
		local = strings.TrimSpace(local)
		if local == "" {
			return 0, 0, false
		}
		// local can be a name or a numeric ID
		if rec, _ := db.Model(tbl).Where("type_name", local).One(); rec != nil && !rec.IsEmpty() {
			tid := rec["type_id"].Int()
			pid := rec["type_pid"].Int()
			if pid > 0 {
				return tid, pid, true
			}
			return tid, 0, true
		}
		if lid := gconv.Int(local); lid > 0 {
			if rec, _ := db.Model(tbl).Where("type_id", lid).One(); rec != nil && !rec.IsEmpty() {
				tid := rec["type_id"].Int()
				pid := rec["type_pid"].Int()
				if pid > 0 {
					return tid, pid, true
				}
				return tid, 0, true
			}
		}
		return 0, 0, false
	}

	// 1) explicit configinterface mapping: local=external, parseInterfaceTypes returns external->local
	if cfgData := loadMaccmsConfig(); cfgData != nil {
		if iface, ok := cfgData["interface"].(map[string]interface{}); ok {
			key := receiveInterfaceTypeKey(mid)
			if key != "" {
				mapping := parseInterfaceTypes(gconv.String(iface[key]))
				candidates := []string{
					strings.TrimSpace(gconv.String(item["type_name"])),
					strings.TrimSpace(gconv.String(item["type"])),
					strings.TrimSpace(gconv.String(item["tid"])),
					strings.TrimSpace(gconv.String(item["type_id"])),
				}
				for _, ext := range candidates {
					if ext == "" || ext == "0" {
						continue
					}
					if local, ok := mapping[ext]; ok {
						if tid, pid, found := resolveLocal(local); found {
							return tid, pid
						}
					}
				}
			}
		}
	}

	// 2) direct type_id in module table
	if typeID > 0 {
		if rec, _ := db.Model(tbl).Where("type_id", typeID).One(); rec != nil && !rec.IsEmpty() {
			pid := rec["type_pid"].Int()
			if pid > 0 {
				return typeID, pid
			}
			return typeID, 0
		}
	}

	// 3) match by incoming type name in module table
	for _, nameKey := range []string{"type_name", "type", "vod_class"} {
		name := strings.TrimSpace(gconv.String(item[nameKey]))
		if name == "" {
			continue
		}
		if rec, _ := db.Model(tbl).Where("type_name", name).One(); rec != nil && !rec.IsEmpty() {
			tid := rec["type_id"].Int()
			pid := rec["type_pid"].Int()
			if pid > 0 {
				return tid, pid
			}
			return tid, 0
		}
	}

	if typeID > 0 {
		return typeID, 0
	}
	return 0, 0
}

func (c *ReceiveController) importVodData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "vod"
	name := gconv.String(item["vod_name"])
	if name == "" {
		return errEmptyName
	}

	// Normalize remaining URL fields that may also contain JSON-style `\/` escapes.
	// Image fields (vod_pic etc) are handled already by normalizePicFields in importItem.
	jumpurl := normalizeUrl(gconv.String(item["vod_jumpurl"]))
	reurl := normalizeUrl(gconv.String(item["vod_reurl"]))
	playFrom := normalizeUrl(gconv.String(item["vod_play_from"]))
	playServer := normalizeUrl(gconv.String(item["vod_play_server"]))
	playNote := normalizeUrl(gconv.String(item["vod_play_note"]))
	// play_url may have legitimate `$` and `#` separators; only fix escaped slashes.
	playUrl := normalizeUrl(gconv.String(item["vod_play_url"]))
	downFrom := normalizeUrl(gconv.String(item["vod_down_from"]))
	downServer := normalizeUrl(gconv.String(item["vod_down_server"]))
	downNote := normalizeUrl(gconv.String(item["vod_down_note"]))
	downUrl := normalizeUrl(gconv.String(item["vod_down_url"]))

	// 站外入库：有播放器配置时优先按配置过滤；若过滤后为空则保留原始播放数据，避免外部推送被误拦截。
	originalPlayFrom := playFrom
	filtered := filterCollectPlayData(
		playFrom, playUrl, playServer, playNote,
		downFrom, downUrl, downServer, downNote,
	)
	if strings.TrimSpace(filtered.PlayFrom) != "" || strings.TrimSpace(originalPlayFrom) == "" {
		playFrom, playUrl = filtered.PlayFrom, filtered.PlayURL
		playServer, playNote = filtered.PlayServer, filtered.PlayNote
		downFrom, downUrl = filtered.DownFrom, filtered.DownURL
		downServer, downNote = filtered.DownServer, filtered.DownNote
	}

	typeID, typeID1 := resolveReceiveTypeID(db, "1", item)
	data := g.Map{
		"type_id":            typeID,
		"type_id_1":          typeID1,
		"vod_name":           name,
		"vod_sub":            gconv.String(item["vod_sub"]),
		"vod_en":             gconv.String(item["vod_en"]),
		"vod_letter":         gconv.String(item["vod_letter"]),
		"vod_color":          gconv.String(item["vod_color"]),
		"vod_tag":            gconv.String(item["vod_tag"]),
		"vod_class":          gconv.String(item["vod_class"]),
		"vod_pic":            gconv.String(item["vod_pic"]),
		"vod_pic_slide":      gconv.String(item["vod_pic_slide"]),
		"vod_pic_thumb":      gconv.String(item["vod_pic_thumb"]),
		"vod_pic_screenshot": gconv.String(item["vod_pic_screenshot"]),
		"vod_actor":          gconv.String(item["vod_actor"]),
		"vod_director":       gconv.String(item["vod_director"]),
		"vod_writer":         gconv.String(item["vod_writer"]),
		"vod_behind":         gconv.String(item["vod_behind"]),
		"vod_blurb":          truncateStr(gconv.String(item["vod_blurb"]), 500),
		"vod_remarks":        truncateStr(gconv.String(item["vod_remarks"]), 255),
		"vod_pubdate":        gconv.String(item["vod_pubdate"]),
		"vod_total":          gconv.Int(item["vod_total"]),
		"vod_serial":         "",
		"vod_tv":             "",
		"vod_weekday":        "",
		"vod_title":          gconv.String(item["vod_title"]),
		"vod_keywords":       truncateStr(gconv.String(item["vod_keywords"]), 255),
		"vod_description":    truncateStr(gconv.String(item["vod_description"]), 500),
		"vod_duration":       gconv.String(item["vod_duration"]),
		"vod_year":           gconv.String(item["vod_year"]),
		"vod_area":           gconv.String(item["vod_area"]),
		"vod_lang":           gconv.String(item["vod_lang"]),
		"vod_version":        gconv.String(item["vod_version"]),
		"vod_state":          gconv.String(item["vod_state"]),
		"vod_author":         gconv.String(item["vod_author"]),
		"vod_jumpurl":        jumpurl,
		"vod_tpl":            gconv.String(item["vod_tpl"]),
		"vod_tpl_play":       gconv.String(item["vod_tpl_play"]),
		"vod_tpl_down":       gconv.String(item["vod_tpl_down"]),
		"vod_isend":          gconv.Int(item["vod_isend"]),
		"vod_lock":           gconv.Int(item["vod_lock"]),
		"vod_level":          gconv.Int(item["vod_level"]),
		"vod_copyright":      gconv.Int(item["vod_copyright"]),
		"vod_points":         gconv.Int(item["vod_points"]),
		"vod_points_play":    gconv.Int(item["vod_points_play"]),
		"vod_points_down":    gconv.Int(item["vod_points_down"]),
		"vod_hits":           gconv.Int(item["vod_hits"]),
		"vod_hits_day":       gconv.Int(item["vod_hits_day"]),
		"vod_hits_week":      gconv.Int(item["vod_hits_week"]),
		"vod_hits_month":     gconv.Int(item["vod_hits_month"]),
		"vod_up":             0,
		"vod_down":           0,
		"vod_score":          gconv.Float64(item["vod_score"]),
		"vod_score_all":      gconv.Int(item["vod_score_all"]),
		"vod_score_num":      gconv.Int(item["vod_score_num"]),
		"vod_upurl":          gconv.String(item["vod_upurl"]),
		"vod_content":        truncateStr(gconv.String(item["vod_content"]), 5000),
		"vod_play_from":      playFrom,
		"vod_play_server":    playServer,
		"vod_play_note":      playNote,
		"vod_play_url":       playUrl,
		"vod_down_from":      downFrom,
		"vod_down_server":    downServer,
		"vod_down_note":      downNote,
		"vod_down_url":       downUrl,
		"vod_reurl":          reurl,
		"vod_rel_vod":        gconv.String(item["vod_rel_vod"]),
		"vod_rel_art":        gconv.String(item["vod_rel_art"]),
		"vod_extend":         gconv.String(item["vod_extend"]),
		"vod_douban_id":      gconv.Int(item["vod_douban_id"]),
		"vod_douban_score":   gconv.Float64(item["vod_douban_score"]),
		"vod_trysee":         gconv.Int(item["vod_trysee"]),
		"vod_plot":           gconv.Int(item["vod_plot"]),
		"vod_plot_name":      gconv.String(item["vod_plot_name"]),
		"vod_plot_detail":    gconv.String(item["vod_plot_detail"]),
	}
	if receiveHasField(item, "vod_status") {
		data["vod_status"] = gconv.Int(item["vod_status"])
	}
	if receiveHasField(item, "vod_pic_original") {
		data["vod_pic_original"] = gconv.String(item["vod_pic_original"])
	}

	// type_id/type_id_1 已通过 resolveReceiveTypeID 解析

	record, _ := db.Model(tableName).Where("vod_name", name).One()
	if record == nil || record.IsEmpty() {
		if !receiveHasField(item, "vod_status") {
			data["vod_status"] = 1
		}
		data["vod_recycle_time"] = 0
		data["vod_share_count"] = 0
		data["vod_time"] = now
		data["vod_time_add"] = now
		data["vod_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	// Update existing
	data["vod_time_update"] = now
	_, err := db.Model(tableName).Where("vod_name", name).Data(receiveNonEmpty(data)).Update()
	return err
}

// importDramaData imports a drama item to the drama table (same structure as vod).
func (c *ReceiveController) importDramaData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "drama"
	name := gconv.String(item["vod_name"])
	if name == "" {
		return errEmptyName
	}

	jumpurl := normalizeUrl(gconv.String(item["vod_jumpurl"]))
	reurl := normalizeUrl(gconv.String(item["vod_reurl"]))
	playFrom := normalizeUrl(gconv.String(item["vod_play_from"]))
	playServer := normalizeUrl(gconv.String(item["vod_play_server"]))
	playNote := normalizeUrl(gconv.String(item["vod_play_note"]))
	playUrl := normalizeUrl(gconv.String(item["vod_play_url"]))
	downFrom := normalizeUrl(gconv.String(item["vod_down_from"]))
	downServer := normalizeUrl(gconv.String(item["vod_down_server"]))
	downNote := normalizeUrl(gconv.String(item["vod_down_note"]))
	downUrl := normalizeUrl(gconv.String(item["vod_down_url"]))

	// 站外入库：有播放器配置时优先按配置过滤；若过滤后为空则保留原始播放数据，避免外部推送被误拦截。
	originalPlayFrom := playFrom
	filtered := filterCollectPlayData(
		playFrom, playUrl, playServer, playNote,
		downFrom, downUrl, downServer, downNote,
	)
	if strings.TrimSpace(filtered.PlayFrom) != "" || strings.TrimSpace(originalPlayFrom) == "" {
		playFrom, playUrl = filtered.PlayFrom, filtered.PlayURL
		playServer, playNote = filtered.PlayServer, filtered.PlayNote
		downFrom, downUrl = filtered.DownFrom, filtered.DownURL
		downServer, downNote = filtered.DownServer, filtered.DownNote
	}

	typeID, typeID1 := resolveReceiveTypeID(db, "13", item)
	data := g.Map{
		"type_id":            typeID,
		"type_id_1":          typeID1,
		"vod_name":           name,
		"vod_sub":            gconv.String(item["vod_sub"]),
		"vod_en":             gconv.String(item["vod_en"]),
		"vod_tag":            gconv.String(item["vod_tag"]),
		"vod_class":          gconv.String(item["vod_class"]),
		"vod_pic":            gconv.String(item["vod_pic"]),
		"vod_pic_slide":      gconv.String(item["vod_pic_slide"]),
		"vod_pic_thumb":      gconv.String(item["vod_pic_thumb"]),
		"vod_pic_screenshot": gconv.String(item["vod_pic_screenshot"]),
		"vod_actor":          gconv.String(item["vod_actor"]),
		"vod_director":       gconv.String(item["vod_director"]),
		"vod_writer":         gconv.String(item["vod_writer"]),
		"vod_blurb":          truncateStr(gconv.String(item["vod_blurb"]), 500),
		"vod_remarks":        truncateStr(gconv.String(item["vod_remarks"]), 255),
		"vod_pubdate":        gconv.String(item["vod_pubdate"]),
		"vod_year":           gconv.String(item["vod_year"]),
		"vod_area":           gconv.String(item["vod_area"]),
		"vod_lang":           gconv.String(item["vod_lang"]),
		"vod_version":        gconv.String(item["vod_version"]),
		"vod_state":          gconv.String(item["vod_state"]),
		"vod_author":         gconv.String(item["vod_author"]),
		"vod_jumpurl":        jumpurl,
		"vod_tpl":            gconv.String(item["vod_tpl"]),
		"vod_tpl_play":       gconv.String(item["vod_tpl_play"]),
		"vod_tpl_down":       gconv.String(item["vod_tpl_down"]),
		"vod_isend":          gconv.Int(item["vod_isend"]),
		"vod_lock":           gconv.Int(item["vod_lock"]),
		"vod_level":          gconv.Int(item["vod_level"]),
		"vod_copyright":      gconv.Int(item["vod_copyright"]),
		"vod_points":         gconv.Int(item["vod_points"]),
		"vod_points_play":    gconv.Int(item["vod_points_play"]),
		"vod_points_down":    gconv.Int(item["vod_points_down"]),
		"vod_hits":           gconv.Int(item["vod_hits"]),
		"vod_score":          gconv.Float64(item["vod_score"]),
		"vod_score_all":      gconv.Int(item["vod_score_all"]),
		"vod_score_num":      gconv.Int(item["vod_score_num"]),
		"vod_content":        truncateStr(gconv.String(item["vod_content"]), 5000),
		"vod_play_from":      playFrom,
		"vod_play_server":    playServer,
		"vod_play_note":      playNote,
		"vod_play_url":       playUrl,
		"vod_down_from":      downFrom,
		"vod_down_server":    downServer,
		"vod_down_note":      downNote,
		"vod_down_url":       downUrl,
		"vod_reurl":          reurl,
		"vod_extend":         gconv.String(item["vod_extend"]),
		"vod_douban_id":      gconv.Int(item["vod_douban_id"]),
		"vod_douban_score":   gconv.Float64(item["vod_douban_score"]),
		"vod_trysee":         gconv.Int(item["vod_trysee"]),
		"vod_plot":           gconv.Int(item["vod_plot"]),
		"vod_plot_name":      gconv.String(item["vod_plot_name"]),
		"vod_plot_detail":    gconv.String(item["vod_plot_detail"]),
	}
	if receiveHasField(item, "vod_status") {
		data["vod_status"] = gconv.Int(item["vod_status"])
	}

	// type_id/type_id_1 已通过 resolveReceiveTypeID 解析

	data = withDramaFields(data)

	record, _ := db.Model(tableName).Where("vod_name", name).One()
	if record == nil || record.IsEmpty() {
		if !receiveHasField(item, "vod_status") {
			data["vod_status"] = 1
		}
		data["vod_time"] = now
		data["vod_time_add"] = now
		data["vod_time_update"] = now
		data["drama_time"] = now
		data["drama_time_add"] = now
		result, err := db.Model(tableName).Data(data).Insert()
		if err == nil {
			syncDramaVodID(db, tableName, result)
		}
		return err
	}
	data["vod_time_update"] = now
	_, err := db.Model(tableName).Where("vod_name", name).Data(receiveNonEmpty(data)).Update()
	return err
}

// importArtData imports a novel/article item to the art table.
func receiveField(item map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if val, ok := item[key]; ok {
			str := strings.TrimSpace(gconv.String(val))
			if str != "" {
				return str
			}
		}
	}
	return ""
}

func receiveNonEmpty(data g.Map) g.Map {
	filtered := g.Map{}
	for k, v := range data {
		if str, ok := v.(string); ok && strings.TrimSpace(str) == "" {
			continue
		}
		filtered[k] = v
	}
	return filtered
}

func receiveHasField(item map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		if _, ok := item[key]; ok {
			return true
		}
	}
	return false
}
func (c *ReceiveController) importArtData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "art"
	title := gconv.String(item["vod_name"])
	if title == "" {
		title = gconv.String(item["art_title"])
	}
	if title == "" {
		return errEmptyName
	}

	chapterFrom := normalizeUrl(receiveField(item, "vod_play_from", "manga_chapter_from", "manga_play_from"))
	chapterUrl := normalizeUrl(receiveField(item, "vod_play_url", "manga_chapter_url", "manga_play_url"))
	chapterNote := normalizeUrl(receiveField(item, "vod_play_note", "manga_chapter_note", "manga_play_note"))
	// 单源且来源码为空时默认 direct，避免入库后来源显示/解析异常。
	if strings.TrimSpace(chapterFrom) == "" && strings.TrimSpace(chapterUrl) != "" {
		chapterFrom = "direct"
	}

	// 站外入库：若本地配置了小说源则按源过滤；未配置/未匹配时保留原始章节数据，避免外部推送被误拦截。
	if strings.TrimSpace(chapterFrom) != "" {
		if srcCfg := loadConfigMapByKey("artsource"); len(srcCfg) > 0 {
			keptFrom, keptURL, _, keptNote, _ := filterCollectGroupSet(chapterFrom, chapterUrl, "", chapterNote, srcCfg)
			if strings.TrimSpace(keptFrom) != "" {
				chapterFrom, chapterUrl, chapterNote = keptFrom, keptURL, keptNote
			}
		}
	}

	artPic := normalizeUrl(receiveField(item, "vod_pic", "art_pic", "vod_pic_thumb", "vod_pic_slide", "art_pic_thumb", "art_pic_slide", "image", "pic", "cover"))
	artPicSlide := normalizeUrl(receiveField(item, "vod_pic_slide", "art_pic_slide"))
	if artPicSlide == "" {
		artPicSlide = artPic
	}
	artPicThumb := normalizeUrl(receiveField(item, "vod_pic_thumb", "art_pic_thumb"))
	if artPicThumb == "" {
		artPicThumb = artPic
	}
	artPicScreenshot := normalizeUrl(receiveField(item, "vod_pic_screenshot", "art_pic_screenshot", "vod_screenshot", "art_screenshot", "screenshot"))

	artBlurb := receiveField(item, "vod_blurb", "art_blurb", "vod_content", "art_content", "vod_remarks", "description", "intro", "book_intro", "art_intro")
	artContent := receiveField(item, "vod_content", "art_content", "vod_blurb", "art_blurb", "vod_remarks", "description", "intro", "book_intro", "art_intro")
	artAuthor := receiveField(item, "vod_director", "vod_actor", "art_author", "author", "art_director", "vod_artist", "artist", "vod_author")
	artTag := receiveField(item, "vod_tag", "art_tag", "vod_class", "art_class", "type_name", "vod_type")
	artClass := receiveField(item, "vod_class", "art_class", "vod_tag", "art_tag")
	artRemarks := receiveField(item, "vod_remarks", "art_remarks", "vod_sub", "art_sub", "vod_note", "art_note")
	artSub := receiveField(item, "vod_sub", "art_sub", "vod_remarks", "art_remarks")
	artNote := receiveField(item, "vod_note", "art_note", "vod_remarks", "art_remarks")
	artEn := receiveField(item, "vod_en", "art_en")
	artFrom := receiveField(item, "art_from", "vod_from", "source", "source_name", "vod_play_from")

	typeID, typeID1 := resolveReceiveTypeID(db, "2", item)
	data := g.Map{
		"type_id":            typeID,
		"type_id_1":          typeID1,
		"art_name":           title,
		"art_title":          title,
		"art_note":           artNote,
		"art_sub":            artSub,
		"art_en":             artEn,
		"art_tag":            artTag,
		"art_class":          artClass,
		"art_remarks":        artRemarks,
		"art_pic":            artPic,
		"art_pic_slide":      artPicSlide,
		"art_pic_thumb":      artPicThumb,
		"art_pic_screenshot": artPicScreenshot,
		"art_blurb":          artBlurb,
		"art_content":        artContent,
		"art_author":         artAuthor,
		"art_from":           artFrom,
		"art_chapter_from":   chapterFrom,
		"art_chapter_url":    chapterUrl,
		"art_chapter_note":   chapterNote,
		"art_play_from":      chapterFrom,
		"art_play_url":       chapterUrl,
		"art_play_server":    "",
		"art_play_note":      chapterNote,
		"art_status":         1,
		"art_level":          gconv.Int(item["vod_level"]),
		"art_points":         gconv.Int(item["vod_points"]),
		"art_hits":           gconv.Int(item["vod_hits"]),
		"art_score":          gconv.Float64(item["vod_score"]),
	}

	// type_id/type_id_1 已通过 resolveReceiveTypeID 解析

	record, _ := db.Model(tableName).Where("art_name", title).One()
	if record == nil || record.IsEmpty() {
		record, _ = db.Model(tableName).Where("art_title", title).One()
	}
	if record == nil || record.IsEmpty() {
		data["art_time"] = now
		data["art_time_add"] = now
		data["art_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	data["art_time_update"] = now
	_, err := db.Model(tableName).Where("art_id", record["art_id"]).Data(receiveNonEmpty(data)).Update()
	return err
}

// importMangaData imports a manga item to the manga table.
func (c *ReceiveController) importMangaData(db gdb.DB, cfg *config.Config, item map[string]interface{}, now int64) error {
	tableName := cfg.Database.Prefix + "manga"
	name := gconv.String(item["vod_name"])
	if name == "" {
		name = gconv.String(item["manga_name"])
	}
	if name == "" {
		return errEmptyName
	}

	chapterFrom := normalizeUrl(gconv.String(item["vod_play_from"]))
	chapterUrl := normalizeUrl(gconv.String(item["vod_play_url"]))
	chapterNote := normalizeUrl(gconv.String(item["vod_play_note"]))

	// 站外入库：若本地配置了漫画源则按源过滤；未配置/未匹配时保留原始章节数据，避免外部推送被误拦截。
	if strings.TrimSpace(chapterFrom) != "" {
		if srcCfg := loadConfigMapByKey("mangasource"); len(srcCfg) > 0 {
			keptFrom, keptURL, _, keptNote, _ := filterCollectGroupSet(chapterFrom, chapterUrl, "", chapterNote, srcCfg)
			if strings.TrimSpace(keptFrom) != "" {
				chapterFrom, chapterUrl, chapterNote = keptFrom, keptURL, keptNote
			}
		}
	}

	typeID, typeID1 := resolveReceiveTypeID(db, "12", item)
	data := g.Map{
		"type_id":            typeID,
		"type_id_1":          typeID1,
		"manga_name":         name,
		"manga_sub":          gconv.String(item["vod_sub"]),
		"manga_en":           gconv.String(item["vod_en"]),
		"manga_tag":          gconv.String(item["vod_tag"]),
		"manga_class":        gconv.String(item["vod_class"]),
		"manga_pic":          gconv.String(item["vod_pic"]),
		"manga_pic_slide":    gconv.String(item["vod_pic_slide"]),
		"manga_pic_thumb":    gconv.String(item["vod_pic_thumb"]),
		"manga_actor":        gconv.String(item["vod_actor"]),
		"manga_director":     gconv.String(item["vod_director"]),
		"manga_author":       gconv.String(item["vod_director"]),
		"manga_content":      gconv.String(item["vod_content"]),
		"manga_remarks":      gconv.String(item["vod_remarks"]),
		"manga_year":         gconv.String(item["vod_year"]),
		"manga_area":         gconv.String(item["vod_area"]),
		"manga_lang":         gconv.String(item["vod_lang"]),
		"manga_chapter_from": chapterFrom,
		"manga_chapter_url":  chapterUrl,
		"manga_chapter_note": chapterNote,
		"manga_total":        gconv.Int(item["vod_total"]),
		"manga_status":       1,
		"manga_level":        gconv.Int(item["vod_level"]),
		"manga_points":       gconv.Int(item["vod_points"]),
		"manga_hits":         gconv.Int(item["vod_hits"]),
		"manga_score":        gconv.Float64(item["vod_score"]),
	}

	// type_id/type_id_1 已通过 resolveReceiveTypeID 解析

	record, _ := db.Model(tableName).Where("manga_name", name).One()
	if record == nil || record.IsEmpty() {
		data["manga_time"] = now
		data["manga_time_add"] = now
		data["manga_time_update"] = now
		_, err := db.Model(tableName).Data(data).Insert()
		return err
	}
	data["manga_time_update"] = now
	_, err := db.Model(tableName).Where("manga_name", name).Data(data).Update()
	return err
}

var (
	errEmptyName                = &receiveErr{msg: i18n.GetInstance().T("receive/empty_name")}
	errPlayerNotConfigured      = &receiveErr{msg: "播放器未配置，跳过入库"}
	errArtSourceNotConfigured   = &receiveErr{msg: "小说源未配置，跳过入库"}
	errMangaSourceNotConfigured = &receiveErr{msg: "漫画源未配置，跳过入库"}
)

type receiveErr struct{ msg string }

func (e *receiveErr) Error() string { return e.msg }
