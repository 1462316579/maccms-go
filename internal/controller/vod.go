package controller

import (
	"encoding/json"
	"fmt"
	"html"
	"math/rand"
	"net/url"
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
	"maccms-go/internal/search"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type VodController struct{}

func NewVodController() *VodController {
	return &VodController{}
}

func (c *VodController) Index(r *ghttp.Request) {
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

	typeID := r.Get("type_id").Int()
	if typeID <= 0 {
		typeID = r.Get("type").Int()
	}
	wd := r.Get("wd").String()
	status := r.Get("status").String()
	lock := r.Get("lock").String()
	level := r.Get("level").String()
	urlFilter := strings.TrimSpace(r.Get("url").String()) // 1=无地址视频；其它为播放器code
	pointsFilter := r.Get("points").Int()                 // 1=需积分视频
	repeatFilter := r.Get("repeat").Int()                 // 1=重名视频

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		vodTable := cfg.Database.Prefix + "vod"
		model := db.Model(vodTable)

		// 无地址视频: vod_play_from 为空（表示没有播放线路）；指定播放器则按 from 筛选
		if urlFilter == "1" {
			model = applyNoAddressFilter(model, "vod_play_from", "vod_play_url")
		} else if urlFilter != "" {
			model = model.Where("FIND_IN_SET(?, REPLACE(vod_play_from, '$$$', ',')) > 0", urlFilter)
		}

		// 需积分视频: 播放或下载积分 > 0
		if pointsFilter == 1 {
			model = model.Where("(vod_points_play > 0 OR vod_points_down > 0)")
		}

		// 重名视频: 需要关联 vod_repeat 表
		if repeatFilter == 1 {
			// 确保 vod_repeat 表存在并已填充
			ensureVodRepeatTable(db, cfg.Database.Prefix)
			repeatTable := cfg.Database.Prefix + "vod_repeat"
			model = model.LeftJoin(repeatTable, repeatTable+".name1 = "+vodTable+".vod_name").
				Where(repeatTable + ".name1 IS NOT NULL")
		}

		if typeID > 0 {
			model = model.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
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

		// Load type names for display (vod mid=1 only).
		typeNameMap := make(map[string]string)
		typeRecords, _ := db.Model(typeTableByMid(1)).All()
		for _, tr := range typeRecords {
			id := tr["type_id"].String()
			name := tr["type_name"].String()
			if id != "" && name != "" {
				typeNameMap[id] = name
			}
		}

		for _, record := range records {
			typeID := record["type_id"].String()
			item := g.Map{
				"vod_id":      record["vod_id"].String(),
				"vod_name":    record["vod_name"].String(),
				"vod_sub":     record["vod_sub"].String(),
				"type_id":     typeID,
				"type_name":   typeNameMap[typeID],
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

	RenderAdminTpl(r, "admin/vod/index.html", g.Map{
		"list":        list,
		"total":       total,
		"limit":       limit,
		"page":        page,
		"type_tree":   getTypeTree(),
		"player_list": LoadConfigList("vodplayer"),
		"param": g.Map{
			"level":   level,
			"wd":      wd,
			"status":  status,
			"lock":    lock,
			"url":     r.Get("url").String(),
			"points":  r.Get("points").String(),
			"repeat":  r.Get("repeat").String(),
			"pic":     r.Get("pic").String(),
			"type":    r.Get("type").String(),
			"type_id": fmt.Sprintf("%d", typeID),
			"order":   r.Get("order").String(),
		},
	})
}

// ensureVodRepeatTable creates and populates the vod_repeat helper table
// for detecting duplicate video names.
func ensureVodRepeatTable(db gdb.DB, prefix string) {
	ctx := gctx.New()

	// Create table if not exists
	createSQL := "CREATE TABLE IF NOT EXISTS `" + prefix + "vod_repeat` (" +
		"`id1` int(10) unsigned DEFAULT NULL," +
		"`name1` varchar(255) NOT NULL DEFAULT ''" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"
	_, _ = db.Exec(ctx, createSQL)

	// Add index
	idxSQL := "ALTER TABLE `" + prefix + "vod_repeat` ADD INDEX IF NOT EXISTS `idx_name1` (`name1`(100))"
	_, _ = db.Exec(ctx, idxSQL)

	// Clear and repopulate
	_, _ = db.Exec(ctx, "TRUNCATE TABLE `"+prefix+"vod_repeat`")

	insertSQL := "INSERT INTO `" + prefix + "vod_repeat` (" +
		"SELECT MIN(vod_id) AS id1, vod_name AS name1 " +
		"FROM `" + prefix + "vod` " +
		"WHERE vod_recycle_time = 0 " +
		"GROUP BY vod_name " +
		"HAVING COUNT(vod_name) > 1" +
		")"
	_, _ = db.Exec(ctx, insertSQL)
}

func (c *VodController) Info(r *ghttp.Request) {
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
			tableName := cfg.Database.Prefix + "vod"
			record, err := db.Model(tableName).Where("vod_id", id).One()
			if err == nil && record != nil {
				for k, v := range record {
					// type_id must stay integer for template comparison with type_tree
					if k == "type_id" {
						info[k] = v.Int()
					} else {
						info[k] = v.String()
					}
				}
			}
		}
	}

	// Parse play/down lists: try JSON format first, fallback to $$$-separated format
	vodPlayFrom := gconv.String(info["vod_play_from"])
	vodDownList_from := gconv.String(info["vod_down_from"])

	var vodPlayList []map[string]string
	if strings.HasPrefix(strings.TrimSpace(vodPlayFrom), "[") {
		vodPlayList = ParseSourceList(vodPlayFrom)
	} else {
		vodPlayList = ParsePlayDownList(
			vodPlayFrom,
			gconv.String(info["vod_play_url"]),
			gconv.String(info["vod_play_server"]),
			gconv.String(info["vod_play_note"]),
		)
	}

	var vodDownList []map[string]string
	if strings.HasPrefix(strings.TrimSpace(vodDownList_from), "[") {
		vodDownList = ParseSourceList(vodDownList_from)
	} else {
		vodDownList = ParsePlayDownList(
			vodDownList_from,
			gconv.String(info["vod_down_url"]),
			gconv.String(info["vod_down_server"]),
			gconv.String(info["vod_down_note"]),
		)
	}

	// Load player/downer/server lists from config
	playerList := LoadConfigList("vodplayer")
	downerList := LoadConfigList("voddowner")
	serverList := LoadConfigList("vodserver")

	RenderAdminTpl(r, "admin/vod/info.html", g.Map{
		"info":          info,
		"type_tree":     GetTypeTree(),
		"vod_play_list": vodPlayList,
		"vod_down_list": vodDownList,
		"player_list":   playerList,
		"downer_list":   downerList,
		"server_list":   serverList,
	})
}

// parsePlayDownList parses $$$-separated play/down fields into a list of maps.
// Mirrors PHP model Vod::infoData parsing of vod_play_list / vod_down_list.
// sid field starts from 1 to match PHP mac_play_list which uses $k+1 as key.
// isPlaceholderPlayCode reports whether a source code is not a real player.
// Empty rows, the "no" placeholder and JSON fragments left by older saves
// must never become a playable source or a merge target.
func isPlaceholderPlayCode(from string) bool {
	from = strings.TrimSpace(from)
	return from == "" || from == "no" || strings.HasPrefix(from, "[") || strings.HasPrefix(from, "{")
}

func ParsePlayDownList(fromStr, urlStr, serverStr, noteStr string) []map[string]string {
	if strings.TrimSpace(fromStr) == "" && strings.TrimSpace(urlStr) == "" && strings.TrimSpace(serverStr) == "" && strings.TrimSpace(noteStr) == "" {
		return []map[string]string{}
	}
	fromArr := strings.Split(fromStr, "$$$")
	urlArr := strings.Split(urlStr, "$$$")
	serverArr := strings.Split(serverStr, "$$$")
	noteArr := strings.Split(noteStr, "$$$")

	maxLen := len(fromArr)
	if len(urlArr) > maxLen {
		maxLen = len(urlArr)
	}

	var list []map[string]string
	for i := 0; i < maxLen; i++ {
		from := ""
		if i < len(fromArr) {
			from = strings.TrimSpace(fromArr[i])
		}
		if isPlaceholderPlayCode(from) {
			continue
		}
		url := ""
		if i < len(urlArr) {
			url = urlArr[i]
		}
		// Convert # to newlines for textarea display (mirrors PHP mac_str_correct)
		url = strings.ReplaceAll(url, "#", "\n")
		server := ""
		if i < len(serverArr) {
			server = serverArr[i]
		}
		note := ""
		if i < len(noteArr) {
			note = noteArr[i]
		}
		list = append(list, map[string]string{
			"sid":    fmt.Sprintf("%d", i+1),
			"from":   from,
			"url":    url,
			"server": server,
			"note":   note,
		})
	}
	if list == nil {
		list = []map[string]string{}
	}
	return list
}

// sourceGroup represents a single play/down/chapter source group in JSON format.
type sourceGroup struct {
	From   string `json:"from"`
	Server string `json:"server"`
	Note   string `json:"note"`
	URL    string `json:"url"`
}

// ParseSourceList parses a JSON string into a list of source group maps.
// Falls back to $$$-separated parsing if the string is not valid JSON.
// The jsonStr should be stored in the *_from field (e.g. vod_play_from, manga_chapter_from).
// For backward compatibility, if jsonStr is not JSON, it falls back to ParsePlayDownList
// using the four separate $$$-separated fields.
func ParseSourceList(jsonStr string) []map[string]string {
	jsonStr = strings.TrimSpace(jsonStr)
	if jsonStr == "" || jsonStr == "[]" {
		return []map[string]string{}
	}

	// Try JSON parsing first
	if strings.HasPrefix(jsonStr, "[") {
		var groups []sourceGroup
		if err := json.Unmarshal([]byte(jsonStr), &groups); err == nil {
			list := []map[string]string{}
			for _, g := range groups {
				if isPlaceholderPlayCode(g.From) {
					continue
				}
				url := g.URL
				// Remove any stray \r characters
				url = strings.ReplaceAll(url, "\r", "")
				// Convert # to newlines for textarea display
				url = strings.ReplaceAll(url, "#", "\n")
				list = append(list, map[string]string{
					"sid":    fmt.Sprintf("%d", len(list)+1),
					"from":   g.From,
					"url":    url,
					"server": g.Server,
					"note":   g.Note,
				})
			}
			return list
		}
	}

	// Fallback: parse as $$$-separated format (original maccmsv10 format)
	// This handles data imported via receive API or external crawlers
	if strings.Contains(jsonStr, "$$$") || !strings.HasPrefix(jsonStr, "[") {
		froms := strings.Split(jsonStr, "$$$")
		list := []map[string]string{}
		for _, from := range froms {
			from = strings.TrimSpace(from)
			if isPlaceholderPlayCode(from) {
				continue
			}
			list = append(list, map[string]string{
				"sid":    fmt.Sprintf("%d", len(list)+1),
				"from":   from,
				"url":    "",
				"server": "",
				"note":   "",
			})
		}
		if len(list) > 0 {
			return list
		}
	}

	return []map[string]string{}
}

// ParseSourceListLegacy provides backward-compatible parsing using $$$-separated fields.
// Used when data is stored in the old format (separate from/url/server/note fields).
func ParseSourceListLegacy(fromStr, urlStr, serverStr, noteStr string) []map[string]string {
	return ParsePlayDownList(fromStr, urlStr, serverStr, noteStr)
}

// SerializeSourceList converts parallel arrays of form fields into a JSON string.
// URL newlines are converted to # for storage (matching original maccms format).
func SerializeSourceList(froms, urls, servers, notes []string) string {
	maxLen := len(froms)
	if len(urls) > maxLen {
		maxLen = len(urls)
	}
	if len(servers) > maxLen {
		maxLen = len(servers)
	}
	if len(notes) > maxLen {
		maxLen = len(notes)
	}

	groups := []sourceGroup{}
	for i := 0; i < maxLen; i++ {
		g := sourceGroup{}
		if i < len(froms) {
			g.From = strings.TrimSpace(froms[i])
		}
		url := ""
		if i < len(urls) {
			url = strings.ReplaceAll(urls[i], "\r", "")
			url = strings.ReplaceAll(url, "\n", "#")
		}
		g.URL = url
		if i < len(servers) {
			g.Server = servers[i]
		}
		if i < len(notes) {
			g.Note = notes[i]
		}
		if isPlaceholderPlayCode(g.From) && strings.TrimSpace(strings.ReplaceAll(g.URL, "#", "")) == "" && strings.TrimSpace(g.Note) == "" {
			continue
		}
		groups = append(groups, g)
	}

	b, _ := json.Marshal(groups)
	return string(b)
}

// SerializeSourceFields converts parallel form arrays into aligned legacy $$$
// fields. The collection pipeline and the APP play parser both expect this
// format, so admin saves must keep all four fields in sync.
func SerializeSourceFields(froms, urls, servers, notes []string) (string, string, string, string) {
	maxLen := len(froms)
	if len(urls) > maxLen {
		maxLen = len(urls)
	}
	if len(servers) > maxLen {
		maxLen = len(servers)
	}
	if len(notes) > maxLen {
		maxLen = len(notes)
	}

	keptFroms := make([]string, 0, maxLen)
	keptURLs := make([]string, 0, maxLen)
	keptServers := make([]string, 0, maxLen)
	keptNotes := make([]string, 0, maxLen)

	for i := 0; i < maxLen; i++ {
		from := ""
		if i < len(froms) {
			from = strings.TrimSpace(froms[i])
		}
		url := ""
		if i < len(urls) {
			url = strings.ReplaceAll(urls[i], "\r", "")
			url = strings.ReplaceAll(url, "\n", "#")
		}
		server := ""
		if i < len(servers) {
			server = strings.TrimSpace(servers[i])
		}
		note := ""
		if i < len(notes) {
			note = notes[i]
		}
		// Skip fully empty placeholder rows, but keep rows that still have URL
		// content to avoid data loss when a player code is missing from config.
		if isPlaceholderPlayCode(from) && strings.TrimSpace(strings.ReplaceAll(url, "#", "")) == "" && strings.TrimSpace(note) == "" {
			continue
		}
		if isPlaceholderPlayCode(from) {
			// Preserve content but mark as unresolved instead of dropping it.
			if from == "" || from == "no" {
				// keep "no" as-is; template/config mismatch should not erase URLs
			}
		}
		if server == "" {
			server = "no"
		}
		keptFroms = append(keptFroms, from)
		keptURLs = append(keptURLs, url)
		keptServers = append(keptServers, server)
		keptNotes = append(keptNotes, note)
	}

	return strings.Join(keptFroms, "$$$"),
		strings.Join(keptURLs, "$$$"),
		strings.Join(keptServers, "$$$"),
		strings.Join(keptNotes, "$$$")
}

// SerializeSourceListSimple converts from/url/note arrays (no server) into JSON.
// Used by manga and novel modules which don't have a server field.
func SerializeSourceListSimple(froms, urls, notes []string) string {
	return SerializeSourceList(froms, urls, nil, notes)
}

// loadConfigList loads player/downer/server config from maccms_config.json
// and returns a sorted list (sorted by sort desc, status=1 first).
// Mirrors PHP assignBaseListByConfig().
func LoadConfigList(key string) []map[string]interface{} {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return []map[string]interface{}{}
	}
	items, _ := cfgData[key].(map[string]interface{})
	if items == nil {
		return []map[string]interface{}{}
	}

	var list []map[string]interface{}
	for k, v := range items {
		if m, ok := v.(map[string]interface{}); ok {
			m["from"] = k
			list = append(list, m)
		}
	}

	// Sort by sort asc (number larger goes later)
	sort.SliceStable(list, func(i, j int) bool {
		si := gconv.Int(list[i]["sort"])
		sj := gconv.Int(list[j]["sort"])
		if si != sj {
			return si < sj
		}
		return fmt.Sprintf("%v", list[i]["from"]) < fmt.Sprintf("%v", list[j]["from"])
	})

	if list == nil {
		list = []map[string]interface{}{}
	}
	return list
}

func (c *VodController) Save(r *ghttp.Request) {
	id := r.Get("vod_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "vod"

	// Ensure mediumtext NOT NULL fields have at least an empty string
	vodContent := r.Get("vod_content").String()
	vodPlotName := r.Get("vod_plot_name").String()
	vodPlotDetail := r.Get("vod_plot_detail").String()

	playFrom, playURL, playServer, playNote := SerializeSourceFields(
		r.Get("vod_play_from").Strings(),
		r.Get("vod_play_url").Strings(),
		r.Get("vod_play_server").Strings(),
		r.Get("vod_play_note").Strings(),
	)
	downFrom, downURL, downServer, downNote := SerializeSourceFields(
		r.Get("vod_down_from").Strings(),
		r.Get("vod_down_url").Strings(),
		r.Get("vod_down_server").Strings(),
		r.Get("vod_down_note").Strings(),
	)

	data := g.Map{
		"vod_name":           r.Get("vod_name").String(),
		"vod_sub":            r.Get("vod_sub").String(),
		"vod_en":             r.Get("vod_en").String(),
		"vod_letter":         r.Get("vod_letter").String(),
		"vod_color":          r.Get("vod_color").String(),
		"vod_tag":            r.Get("vod_tag").String(),
		"vod_class":          r.Get("vod_class").String(),
		"vod_remarks":        r.Get("vod_remarks").String(),
		"vod_director":       r.Get("vod_director").String(),
		"vod_actor":          r.Get("vod_actor").String(),
		"vod_writer":         r.Get("vod_writer").String(),
		"vod_behind":         r.Get("vod_behind").String(),
		"vod_blurb":          r.Get("vod_blurb").String(),
		"vod_pic":            r.Get("vod_pic").String(),
		"vod_pic_thumb":      r.Get("vod_pic_thumb").String(),
		"vod_pic_slide":      r.Get("vod_pic_slide").String(),
		"vod_pic_screenshot": r.Get("vod_pic_screenshot").String(),
		"vod_content":        vodContent,
		"vod_pic_original":   r.Get("vod_pic_original").String(),
		"vod_hits":           r.Get("vod_hits").Int(),
		"vod_hits_day":       r.Get("vod_hits_day").Int(),
		"vod_hits_week":      r.Get("vod_hits_week").Int(),
		"vod_hits_month":     r.Get("vod_hits_month").Int(),
		"vod_score":          r.Get("vod_score").Float64(),
		"vod_score_all":      r.Get("vod_score_all").Int(),
		"vod_score_num":      r.Get("vod_score_num").Int(),
		"vod_douban_id":      r.Get("vod_douban_id").Int(),
		"vod_douban_score":   r.Get("vod_douban_score").Float64(),
		"type_id":            r.Get("type_id").Int(),
		"type_id_1":          0,
		"vod_status":         r.Get("vod_status").Int(),
		"vod_lock":           r.Get("vod_lock").Int(),
		"vod_isend":          r.Get("vod_isend").Int(),
		"vod_level":          r.Get("vod_level").Int(),
		"vod_copyright":      r.Get("vod_copyright").Int(),
		"vod_total":          r.Get("vod_total").Int(),
		"vod_serial":         r.Get("vod_serial").String(),
		"vod_tv":             r.Get("vod_tv").String(),
		"vod_weekday":        r.Get("vod_weekday").String(),
		"vod_year":           r.Get("vod_year").String(),
		"vod_area":           r.Get("vod_area").String(),
		"vod_lang":           r.Get("vod_lang").String(),
		"vod_version":        r.Get("vod_version").String(),
		"vod_state":          r.Get("vod_state").String(),
		"vod_author":         r.Get("vod_author").String(),
		"vod_jumpurl":        r.Get("vod_jumpurl").String(),
		"vod_tpl":            r.Get("vod_tpl").String(),
		"vod_tpl_play":       r.Get("vod_tpl_play").String(),
		"vod_tpl_down":       r.Get("vod_tpl_down").String(),
		"vod_pubdate":        r.Get("vod_pubdate").String(),
		"vod_duration":       r.Get("vod_duration").String(),
		"vod_play_from":      playFrom,
		"vod_down_from":      downFrom,
		"vod_play_url":       playURL,
		"vod_down_url":       downURL,
		"vod_play_server":    playServer,
		"vod_play_note":      playNote,
		"vod_down_server":    downServer,
		"vod_down_note":      downNote,
		"vod_plot":           r.Get("vod_plot").Int(),
		"vod_plot_name":      vodPlotName,
		"vod_plot_detail":    vodPlotDetail,
		"vod_up":             r.Get("vod_up").Int(),
		"vod_down":           r.Get("vod_down").Int(),
		"vod_trysee":         r.Get("vod_trysee").Int(),
		"vod_points":         r.Get("vod_points").Int(),
		"vod_points_play":    r.Get("vod_points_play").Int(),
		"vod_points_down":    r.Get("vod_points_down").Int(),
		"vod_pwd":            r.Get("vod_pwd").String(),
		"vod_pwd_url":        r.Get("vod_pwd_url").String(),
		"vod_pwd_play":       r.Get("vod_pwd_play").String(),
		"vod_pwd_play_url":   r.Get("vod_pwd_play_url").String(),
		"vod_pwd_down":       r.Get("vod_pwd_down").String(),
		"vod_pwd_down_url":   r.Get("vod_pwd_down_url").String(),
		"vod_reurl":          r.Get("vod_reurl").String(),
		"vod_rel_vod":        r.Get("vod_rel_vod").String(),
		"vod_rel_art":        r.Get("vod_rel_art").String(),
	}
	post := r.GetMap()
	if _, ok := post["vod_status"]; ok {
		data["vod_status"] = r.Get("vod_status").Int()
	}
	if _, ok := post["vod_lock"]; ok {
		data["vod_lock"] = r.Get("vod_lock").Int()
	}

	if data["vod_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "视频名称不能为空"})
		return
	}

	// 查询父分类 ID (type_id_1)（视频分类表）
	typeID := data["type_id"].(int)
	if typeID > 0 {
		typeRecord, _ := db.Model(typeTableByMid(1)).Where("type_id", typeID).One()
		if typeRecord != nil {
			data["type_id_1"] = typeRecord["type_pid"].Int()
		}
	}

	var savedID int64
	if id > 0 {
		savedID = int64(id)
		data["vod_time"] = time.Now().Unix()
		_, err = db.Model(tableName).Where("vod_id", id).Data(data).Update()
	} else {
		data["vod_time"] = time.Now().Unix()
		data["vod_time_add"] = time.Now().Unix()
		result, insertErr := db.Model(tableName).Data(data).Insert()
		err = insertErr
		if err == nil && result != nil {
			savedID, _ = result.LastInsertId()
		}
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	if savedID > 0 {
		search.SyncOne(savedID)
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *VodController) Del(r *ghttp.Request) {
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

	tableName := cfg.Database.Prefix + "vod"
	_, err = db.Model(tableName).WhereIn("vod_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	for _, id := range ids {
		search.Delete(int64(id))
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates a single field for one or more vod records.
// Used by the admin list page switches (e.g. vod_level, vod_status).
func (c *VodController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	// Only allow safe columns
	allowedCols := map[string]bool{
		"vod_level":  true,
		"vod_status": true,
		"vod_lock":   true,
		"vod_isend":  true,
		"type_id":    true,
	}
	if !allowedCols[col] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不允许更新该字段"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "vod"
	idList := strings.Split(ids, ",")

	data := g.Map{col: val}

	// If updating type_id, also update type_id_1 (parent category, vod type table only)
	if col == "type_id" {
		typeID := gconv.Int(val)
		if typeID > 0 {
			typeRecord, _ := db.Model(typeTableByMid(1)).Where("type_id", typeID).One()
			if typeRecord != nil {
				data["type_id_1"] = typeRecord["type_pid"].Int()
			}
		}
	}

	_, err = db.Model(tableName).WhereIn("vod_id", idList).Data(data).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	for _, idStr := range idList {
		if id, convErr := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64); convErr == nil {
			search.SyncOne(id)
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

func batchJSEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "'", "\\'")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "<", "\\x3c")
	return s
}

func (c *VodController) batchFilterApply(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "vod"
	buildQ := func() *gdb.Model {
		q := db.Model(tableName).Where("vod_id > 0")
		if v := strings.TrimSpace(r.Get("type").String()); v != "" {
			q = q.Where("type_id", v)
		}
		if v := strings.TrimSpace(r.Get("level").String()); v != "" {
			q = q.Where("vod_level", v)
		}
		if v := strings.TrimSpace(r.Get("status").String()); v != "" {
			q = q.Where("vod_status", v)
		}
		if v := strings.TrimSpace(r.Get("lock").String()); v != "" {
			q = q.Where("vod_lock", v)
		}
		if v := strings.TrimSpace(r.Get("pic").String()); v == "1" {
			q = q.Where("vod_pic", "")
		} else if v == "2" {
			q = q.WhereLike("vod_pic", "http%")
		} else if v == "3" {
			q = q.WhereLike("vod_pic", "%#err%")
		}
		if v := strings.TrimSpace(r.Get("wd").String()); v != "" {
			q = q.WhereLike("vod_name", "%"+v+"%")
		}
		if v := strings.TrimSpace(r.Get("weekday").String()); v != "" {
			q = q.WhereLike("vod_weekday", "%"+v+"%")
		}
		if v := strings.TrimSpace(r.Get("area").String()); v != "" {
			q = q.Where("vod_area", v)
		}
		if v := strings.TrimSpace(r.Get("lang").String()); v != "" {
			q = q.Where("vod_lang", v)
		}
		if v := strings.TrimSpace(r.Get("isend").String()); v != "" {
			q = q.Where("vod_isend", v)
		}
		if v := strings.TrimSpace(r.Get("copyright").String()); v != "" {
			q = q.Where("vod_copyright", v)
		}
		if v := strings.TrimSpace(r.Get("player").String()); v == "no" {
			q = q.Where("vod_play_from", "")
		} else if v != "" {
			q = q.Where("FIND_IN_SET(?, REPLACE(vod_play_from, '$$$', ',')) > 0", v)
		}
		if v := strings.TrimSpace(r.Get("downer").String()); v == "no" {
			q = q.Where("vod_down_from", "")
		} else if v != "" {
			q = q.Where("FIND_IN_SET(?, REPLACE(vod_down_from, '$$$', ',')) > 0", v)
		}
		return q
	}

	// 删除（一次性执行）
	if del := r.Get("ck_del").String(); del == "4" {
		idRecords, _ := buildQ().Fields("vod_id").All()
		res, err := buildQ().Delete()
		if err != nil {
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			r.Response.Write("<p style='color:red'>删除失败: " + htmlEscape(err.Error()) + "</p>")
			return
		}
		for _, rec := range idRecords {
			search.Delete(rec["vod_id"].Int64())
		}
		n, _ := res.RowsAffected()
		r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		r.Response.Write(fmt.Sprintf("<p>批量删除完成，共影响 %d 条</p>", n))
		writeCollectJumpHTML(r, config.GetInstance().GetAdminPath()+"/vod/batch", collectTimespan())
		return
	}

	// 其余批量操作：分页逐条处理 + 进度输出（对齐 maccms10 mac_echo/mac_jump）
	hasAction := false
	for _, k := range []string{"ck_del", "ck_level", "ck_status", "ck_lock", "ck_hits", "ck_points", "ck_copyright", "ck_type", "ck_tag", "ck_play", "ck_replace"} {
		if strings.TrimSpace(r.Get(k).String()) != "" {
			hasAction = true
			break
		}
	}
	if !hasAction {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要执行的批量操作"})
		return
	}

	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 100
	}
	total := r.Get("total").Int()
	pageCount := r.Get("page_count").Int()
	if total <= 0 {
		total, _ = buildQ().Count()
		pageCount = int((total + limit - 1) / limit)
	}
	if pageCount <= 0 {
		pageCount = 1
	}

	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write("<!DOCTYPE html><html><head><meta charset='utf-8'>")
	r.Response.Write(fmt.Sprintf("<title>%d/%d 批量处理中..</title>", page, pageCount))
	r.Response.Write("<style>body{font-size:12px;color:#333;line-height:21px;}span{font-weight:bold;color:#FF0000}</style>")
	r.Response.Write("</head><body>")
	r.Response.Flush()

	if page > pageCount {
		r.Response.Write("批量操作完成")
		writeCollectJumpHTML(r, config.GetInstance().GetAdminPath()+"/vod/batch", collectTimespan())
		r.Response.Write("</body></html>")
		r.Response.Flush()
		return
	}

	r.Response.Write(fmt.Sprintf("<font color=red>共%d条数据，每页%d条，共%d页，当前第%d页</font><br>", total, limit, pageCount, page))
	r.Response.Flush()

	// 原版从后往前按页处理
	qPage := buildQ()
	records, err := qPage.OrderDesc("vod_id").Page(page, limit).All()
	if err != nil {
		r.Response.Write("<p style='color:red'>查询失败: " + htmlEscape(err.Error()) + "</p></body></html>")
		r.Response.Flush()
		return
	}

	for _, rec := range records {
		id := rec["vod_id"].Int()
		name := rec["vod_name"].String()
		update := g.Map{}
		des := fmt.Sprintf("%d,%s", id, name)

		if r.Get("ck_level").String() == "1" && strings.TrimSpace(r.Get("val_level").String()) != "" {
			update["vod_level"] = r.Get("val_level").Int()
			des += fmt.Sprintf("&nbsp;level：%d；", r.Get("val_level").Int())
		}
		if r.Get("ck_lock").String() == "1" && strings.TrimSpace(r.Get("val_lock").String()) != "" {
			update["vod_lock"] = r.Get("val_lock").Int()
			if r.Get("val_lock").Int() == 1 {
				des += "&nbsp;lock：[锁定]；"
			} else {
				des += "&nbsp;lock：[解锁]；"
			}
		}
		if r.Get("ck_status").String() == "1" && strings.TrimSpace(r.Get("val_status").String()) != "" {
			update["vod_status"] = r.Get("val_status").Int()
			des += fmt.Sprintf("&nbsp;status：[%d]；", r.Get("val_status").Int())
		}
		if r.Get("ck_copyright").String() == "1" && strings.TrimSpace(r.Get("val_copyright").String()) != "" {
			update["vod_copyright"] = r.Get("val_copyright").Int()
			if r.Get("val_copyright").Int() == 1 {
				des += "&nbsp;copyright：[开启]；"
			} else {
				des += "&nbsp;copyright：[关闭]；"
			}
		}
		if r.Get("ck_hits").String() == "1" {
			minV := r.Get("val_hits_min").Int()
			maxV := r.Get("val_hits_max").Int()
			if maxV >= minV && (r.Get("val_hits_min").String() != "" || r.Get("val_hits_max").String() != "") {
				v := minV
				if maxV > minV {
					v = minV + rand.Intn(maxV-minV+1)
				}
				update["vod_hits"] = v
				des += fmt.Sprintf("&nbsp;hits：%d；", v)
			}
		}
		if r.Get("ck_points").String() == "1" {
			if strings.TrimSpace(r.Get("val_points_play").String()) != "" {
				update["vod_points_play"] = r.Get("val_points_play").Int()
				des += fmt.Sprintf("&nbsp;points_play：%d；", r.Get("val_points_play").Int())
			}
			if strings.TrimSpace(r.Get("val_points_down").String()) != "" {
				update["vod_points_down"] = r.Get("val_points_down").Int()
				des += fmt.Sprintf("&nbsp;points_down：%d；", r.Get("val_points_down").Int())
			}
		}
		if r.Get("ck_type").String() == "1" {
			typeID := r.Get("val_type").Int()
			if typeID > 0 {
				update["type_id"] = typeID
				typeRecord, _ := db.Model(typeTableByMid(1)).Where("type_id", typeID).One()
				if typeRecord != nil {
					update["type_id_1"] = typeRecord["type_pid"].Int()
				}
				des += fmt.Sprintf("&nbsp;type：%d；", typeID)
			}
		}
		if r.Get("ck_tag").String() == "1" {
			update["vod_tag"] = strings.TrimSpace(r.Get("val_tag").String())
			des += "&nbsp;tag：" + htmlEscape(update["vod_tag"].(string)) + "；"
		}
		if r.Get("ck_play").String() == "1" {
			playFrom := strings.TrimSpace(r.Get("val_play").String())
			if playFrom == "no" || playFrom == "" {
				update["vod_play_from"] = ""
				update["vod_play_server"] = ""
				update["vod_play_note"] = ""
				update["vod_play_url"] = ""
				des += "&nbsp;play_group：empty；"
			} else {
				update["vod_play_from"] = playFrom
				des += "&nbsp;play_group：" + htmlEscape(playFrom) + "；"
			}
		}

		// ck_del==2/3：按记录移除指定播放组/下载组（对齐原版逐条处理）
		if r.Get("ck_del").String() == "2" || r.Get("ck_del").String() == "3" {
			pre := "vod_play"
			par := "player"
			label := "play_group"
			if r.Get("ck_del").String() == "3" {
				pre = "vod_down"
				par = "downer"
				label = "down_group"
			}
			target := strings.TrimSpace(r.Get(par).String())
			fromVal := rec[pre+"_from"].String()
			if target != "" && target == fromVal {
				update[pre+"_from"] = ""
				update[pre+"_server"] = ""
				update[pre+"_note"] = ""
				update[pre+"_url"] = ""
				des += "&nbsp;" + label + "：清空；"
			} else if target != "" {
				fromArr := strings.Split(fromVal, "$$$")
				serverArr := strings.Split(rec[pre+"_server"].String(), "$$$")
				noteArr := strings.Split(rec[pre+"_note"].String(), "$$$")
				urlArr := strings.Split(rec[pre+"_url"].String(), "$$$")
				key := -1
				for i, v := range fromArr {
					if v == target {
						key = i
						break
					}
				}
				if key >= 0 {
					removeAt := func(arr []string, idx int) []string {
						if idx < 0 || idx >= len(arr) {
							return arr
						}
						return append(arr[:idx], arr[idx+1:]...)
					}
					fromArr = removeAt(fromArr, key)
					if key < len(serverArr) {
						serverArr = removeAt(serverArr, key)
					}
					if key < len(noteArr) {
						noteArr = removeAt(noteArr, key)
					}
					if key < len(urlArr) {
						urlArr = removeAt(urlArr, key)
					}
					update[pre+"_from"] = strings.Join(fromArr, "$$$")
					update[pre+"_server"] = strings.Join(serverArr, "$$$")
					update[pre+"_note"] = strings.Join(noteArr, "$$$")
					update[pre+"_url"] = strings.Join(urlArr, "$$$")
					des += "&nbsp;" + label + "：删除；"
				} else {
					des += "&nbsp;" + label + "：跳过；"
				}
			}
		}

		// replace：逐条替换（原版语义）
		if r.Get("ck_replace").String() == "1" {
			field := strings.TrimSpace(r.Get("replace_field").String())
			searchWord := r.Get("replace_search").String()
			with := r.Get("replace_with").String()
			allowed := map[string]bool{"vod_name": true, "vod_sub": true, "vod_en": true, "vod_actor": true, "vod_director": true, "vod_blurb": true, "vod_remarks": true, "vod_content": true}
			if field != "" && allowed[field] && searchWord != "" {
				oldVal := rec[field].String()
				newVal := strings.ReplaceAll(oldVal, searchWord, with)
				if newVal != oldVal {
					update[field] = newVal
					des += "&nbsp;replace：" + field + "；"
				}
			}
		}

		if len(update) > 0 {
			_, _ = db.Model(tableName).Where("vod_id", id).Data(update).Update()
			search.SyncOne(int64(id))
		}
		r.Response.Write(des + "<br>")
		r.Response.Flush()
	}

	// 下一页
	next := page + 1
	params := r.GetQueryMap()
	params["page"] = fmt.Sprintf("%d", next)
	params["total"] = fmt.Sprintf("%d", total)
	params["page_count"] = fmt.Sprintf("%d", pageCount)
	params["limit"] = fmt.Sprintf("%d", limit)
	// preserve POST form values too
	for k, v := range r.GetRequestMap() {
		if _, ok := params[k]; !ok {
			params[k] = fmt.Sprint(v)
		}
	}
	q := make([]string, 0, len(params))
	for k, v := range params {
		q = append(q, url.QueryEscape(k)+"="+url.QueryEscape(fmt.Sprint(v)))
	}
	urlNext := config.GetInstance().GetAdminPath() + "/vod/batch?" + strings.Join(q, "&")
	r.Response.Write("<br>")
	writeCollectJumpHTML(r, urlNext, collectTimespan())
	r.Response.Write("</body></html>")
	r.Response.Flush()
}

// BatchPage renders the batch operations form page for vod (mid=1, 视频).
// Provides type_tree with video categories (type_mid=1), player_list and downer_list
// (already auto-injected by RenderAdminTpl from config).
func (c *VodController) BatchPage(r *ghttp.Request) {
	if r.Method == "POST" {
		c.batchFilterApply(r)
		return
	}
	// GET with batch action params = page continuation (mac_jump style)
	if hasVodBatchAction(r) {
		c.batchFilterApply(r)
		return
	}
	param := g.Map{}
	for _, k := range []string{"type", "status", "level", "lock", "weekday", "area", "lang", "player", "downer", "pic", "isend", "copyright", "wd"} {
		param[k] = strings.TrimSpace(r.Get(k).String())
	}
	RenderAdminTpl(r, "admin/vod/batch.html", g.Map{
		"type_tree": GetTypeTree(),
		"param":     param,
	})
}

func hasVodBatchAction(r *ghttp.Request) bool {
	if r.Get("page").Int() > 0 && (strings.TrimSpace(r.Get("ck_del").String()) != "" || strings.TrimSpace(r.Get("ck_level").String()) != "" || strings.TrimSpace(r.Get("ck_status").String()) != "" || strings.TrimSpace(r.Get("ck_lock").String()) != "" || strings.TrimSpace(r.Get("ck_hits").String()) != "" || strings.TrimSpace(r.Get("ck_points").String()) != "" || strings.TrimSpace(r.Get("ck_copyright").String()) != "" || strings.TrimSpace(r.Get("ck_type").String()) != "" || strings.TrimSpace(r.Get("ck_tag").String()) != "" || strings.TrimSpace(r.Get("ck_play").String()) != "" || strings.TrimSpace(r.Get("ck_replace").String()) != "") {
		return true
	}
	return false
}

// Batch POST handler for vod – applies field updates to a set of vod_id records.
// Mirrors DramaController.Batch: accepts ids[], ct (column), val (new value).
func (c *VodController) Batch(r *ghttp.Request) {
	if r.Method == "GET" && !hasVodBatchAction(r) {
		c.BatchPage(r)
		return
	}
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		ids = r.Get("ids[]").Strings()
	}
	if len(ids) == 0 {
		if raw := strings.TrimSpace(r.Get("ids").String()); raw != "" {
			for _, p := range strings.Split(raw, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					ids = append(ids, p)
				}
			}
		}
	}
	if len(ids) == 0 {
		// filter-form batch (same page as maccms10 vod batch), supports GET continuation.
		if r.Get("ck_del").String() != "" || r.Get("ck_level").String() != "" || r.Get("ck_status").String() != "" || r.Get("ck_lock").String() != "" || r.Get("ck_hits").String() != "" || r.Get("ck_points").String() != "" || r.Get("ck_copyright").String() != "" || r.Get("ck_type").String() != "" || r.Get("ck_tag").String() != "" || r.Get("ck_play").String() != "" || r.Get("ck_replace").String() != "" {
			c.batchFilterApply(r)
			return
		}
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要操作的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "vod"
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
	searchIDList := make([]int64, 0, len(ids))
	for _, id := range ids {
		if parsed, convErr := strconv.ParseInt(strings.TrimSpace(id), 10, 64); convErr == nil {
			searchIDList = append(searchIDList, parsed)
		}
	}
	search.SyncMany(searchIDList)

	r.Response.WriteJson(g.Map{"code": 1, "msg": "批量操作成功"})
}

func GetTypeTree() []g.Map {
	return GetTypeTreeByMid(1)
}

func GetTypeTreeByMid(mid int) []g.Map {
	var result []g.Map
	db, err := service.GetDB()
	if err != nil || db == nil {
		return result
	}
	typeTable := typeTableByMid(mid)
	records, _ := db.Model(typeTable).Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
	for _, record := range records {
		item := g.Map{
			"type_id":   record["type_id"].String(),
			"type_name": record["type_name"].String(),
			"type_mid":  record["type_mid"].Int(),
		}
		children, _ := db.Model(typeTable).Where("type_pid", record["type_id"]).OrderAsc("type_sort").OrderAsc("type_id").All()
		var childList []g.Map
		for _, child := range children {
			childList = append(childList, g.Map{
				"type_id":   child["type_id"].String(),
				"type_name": child["type_name"].String(),
				"type_mid":  child["type_mid"].Int(),
			})
		}
		item["child"] = childList
		result = append(result, item)
	}
	return result
}

func getTypeTree() []g.Map {
	var result []g.Map
	db, err := service.GetDB()
	if err != nil || db == nil {
		return result
	}

	typeTable := typeTableByMid(1)
	records, _ := db.Model(typeTable).Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
	for _, record := range records {
		item := g.Map{
			"type_id":   record["type_id"].String(),
			"type_name": record["type_name"].String(),
			"type_mid":  record["type_mid"].Int(),
		}
		children, _ := db.Model(typeTable).Where("type_pid", record["type_id"]).OrderAsc("type_sort").OrderAsc("type_id").All()
		var childList []g.Map
		for _, child := range children {
			childList = append(childList, g.Map{
				"type_id":   child["type_id"].String(),
				"type_name": child["type_name"].String(),
				"type_mid":  child["type_mid"].Int(),
			})
		}
		item["child"] = childList
		result = append(result, item)
	}
	return result
}

func buildVodListPage(list []g.Map, total, page, limit int, typeTree []g.Map, typeID int, wd string) string {
	adminPath := config.GetInstance().GetAdminPath()
	var typeOptions string
	typeOptions += `<option value="">全部分类</option>`
	for _, t := range typeTree {
		tid := t["type_id"]
		tname := html.EscapeString(fmt.Sprintf("%v", t["type_name"]))
		selected := ""
		if fmt.Sprintf("%v", tid) == fmt.Sprintf("%v", typeID) {
			selected = "selected"
		}
		typeOptions += fmt.Sprintf(`<option value="%v" %s>%v</option>`, tid, selected, tname)
		if children, ok := t["child"].([]g.Map); ok {
			for _, c := range children {
				cid := c["type_id"]
				cname := html.EscapeString(fmt.Sprintf("%v", c["type_name"]))
				childSelected := ""
				if fmt.Sprintf("%v", cid) == fmt.Sprintf("%v", typeID) {
					childSelected = "selected"
				}
				typeOptions += fmt.Sprintf(`<option value="%v" %s>└ %v</option>`, cid, childSelected, cname)
			}
		}
	}

	var rowsHTML string
	for _, item := range list {
		id := item["vod_id"]
		name := html.EscapeString(fmt.Sprintf("%v", item["vod_name"]))
		sub := item["vod_sub"]
		typeId := item["type_id"]
		pic := item["vod_pic"]
		hits := item["vod_hits"]
		score := item["vod_score"]

		picHTML := ""
		if pic != nil && fmt.Sprintf("%v", pic) != "" {
			picHTML = fmt.Sprintf(`<img src="%v" alt="" style="width:50px;height:50px;object-fit:cover;border-radius:3px;">`, pic)
		}

		subHTML := ""
		if sub != nil && fmt.Sprintf("%v", sub) != "" {
			subHTML = fmt.Sprintf(`<span style="color:#999;font-size:12px;">%v</span>`, html.EscapeString(fmt.Sprintf("%v", sub)))
		}

		rowsHTML += fmt.Sprintf(`<tr>
            <td><input type="checkbox" class="row-checkbox" value="%v"></td>
            <td>%v</td>
            <td><a href="%s/vod/info?id=%v" style="color:#ffb800;">%v</a> %v</td>
            <td>%v</td>
            <td>%s</td>
            <td>%v</td>
            <td>%v</td>
            <td>%v</td>
            <td>
                <a href="%s/vod/info?id=%v" class="btn btn-default btn-sm">编辑</a>
                <button class="btn btn-danger btn-sm" onclick="deleteVod(%v)">删除</button>
            </td>
        </tr>`, id, id, html.EscapeString(adminPath), id, name, subHTML, typeId, picHTML, hits, score, html.EscapeString(adminPath), id, id, id)
	}

	if rowsHTML == "" {
		rowsHTML = `<tr><td colspan="10" style="text-align:center;color:#999;padding:40px;">暂无数据</td></tr>`
	}

	totalPages := total / limit
	if total%limit > 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	var paginationHTML string
	if page > 1 {
		paginationHTML += fmt.Sprintf(`<a href="?page=%d&wd=%s&type_id=%d">上一页</a>`, page-1, html.EscapeString(wd), typeID)
	}
	if page < totalPages {
		paginationHTML += fmt.Sprintf(`<a href="?page=%d&wd=%s&type_id=%d">下一页</a>`, page+1, html.EscapeString(wd), typeID)
	}
	paginationHTML += fmt.Sprintf(`<span>共 %d 条记录 / 第 %d/%d 页</span>`, total, page, totalPages)

	return fmt.Sprintf(`<div class="content-card">
    <div class="card-header"><h3>视频管理</h3></div>
    <div class="search-form">
        <input type="text" id="search-wd" placeholder="请输入视频名称" value="%s">
        <select id="search-type">%s</select>
        <button class="btn btn-primary" onclick="searchVod()"><i class="layui-icon layui-icon-search"></i> 搜索</button>
        <button class="btn btn-default" onclick="resetSearch()">重置</button>
    </div>
    <div class="table-toolbar">
        <a href="%s/vod/info" class="btn btn-primary"><i class="layui-icon layui-icon-add-1"></i> 新增视频</a>
        <button class="btn btn-danger" onclick="batchDelete()"><i class="layui-icon layui-icon-delete"></i> 批量删除</button>
    </div>
    <table class="data-table">
        <thead>
            <tr>
                <th width="40"><input type="checkbox" id="select-all"></th>
                <th width="60">ID</th>
                <th>视频名称</th>
                <th width="100">分类</th>
                <th width="100">图片</th>
                <th width="80">点击</th>
                <th width="80">评分</th>
                <th width="100">备注</th>
                <th width="140">更新时间</th>
                <th width="140">操作</th>
            </tr>
        </thead>
        <tbody>%s</tbody>
    </table>
    <div class="pagination">%s</div>
</div>
<script>
    function searchVod() {
        var wd = document.getElementById('search-wd').value;
        var typeId = document.getElementById('search-type').value;
        var url = '%s/vod/data?page=1';
        if (wd) url += '&wd=' + encodeURIComponent(wd);
        if (typeId) url += '&type_id=' + typeId;
        window.location.href = url;
    }
    function resetSearch() { window.location.href = '%s/vod/data'; }
    function deleteVod(id) {
        if (confirm('确定删除此视频吗？')) {
            fetch('%s/vod/del', {
                method: 'POST',
                headers: {'Content-Type': 'application/x-www-form-urlencoded'},
                body: 'ids=' + id
            }).then(r => r.json()).then(data => {
                if (data.code === 1) location.reload();
                else alert(data.msg);
            });
        }
    }
    function batchDelete() {
        var ids = [];
        document.querySelectorAll('.row-checkbox:checked').forEach(cb => ids.push(cb.value));
        if (ids.length === 0) { alert('请先选择要删除的记录'); return; }
        if (confirm('确定删除选中的 ' + ids.length + ' 条记录吗？')) {
            fetch('%s/vod/del', {
                method: 'POST',
                headers: {'Content-Type': 'application/x-www-form-urlencoded'},
                body: 'ids=' + ids.join(',')
            }).then(r => r.json()).then(data => {
                if (data.code === 1) location.reload();
                else alert(data.msg);
            });
        }
    }
    document.getElementById('select-all').addEventListener('change', function(){
        document.querySelectorAll('.row-checkbox').forEach(cb => cb.checked = this.checked);
    });
</script>`, html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(wd), typeOptions, rowsHTML, paginationHTML)
}

func buildVodFormPage(info g.Map, typeTree []g.Map) string {
	adminPath := config.GetInstance().GetAdminPath()
	var typeOptions string
	for _, t := range typeTree {
		tid := t["type_id"]
		tname := html.EscapeString(fmt.Sprintf("%v", t["type_name"]))
		selected := ""
		if info != nil && info["type_id"] == tid {
			selected = "selected"
		}
		typeOptions += fmt.Sprintf(`<option value="%v" %s>%v</option>`, tid, selected, tname)
		if children, ok := t["child"].([]g.Map); ok {
			for _, c := range children {
				cid := c["type_id"]
				cname := html.EscapeString(fmt.Sprintf("%v", c["type_name"]))
				childSelected := ""
				if info != nil && info["type_id"] == cid {
					childSelected = "selected"
				}
				typeOptions += fmt.Sprintf(`<option value="%v" %s>└ %v</option>`, cid, childSelected, cname)
			}
		}
	}

	var id, name, sub, en, pic, picThumb, content, remarks, director, actor, year, area, lang string
	var hits int
	var score float64
	var status, lock, isend int

	if info != nil {
		id = fmt.Sprintf("%v", info["vod_id"])
		name = html.EscapeString(fmt.Sprintf("%v", info["vod_name"]))
		sub = html.EscapeString(fmt.Sprintf("%v", info["vod_sub"]))
		en = html.EscapeString(fmt.Sprintf("%v", info["vod_en"]))
		pic = html.EscapeString(fmt.Sprintf("%v", info["vod_pic"]))
		picThumb = html.EscapeString(fmt.Sprintf("%v", info["vod_pic_thumb"]))
		content = html.EscapeString(fmt.Sprintf("%v", info["vod_content"]))
		remarks = html.EscapeString(fmt.Sprintf("%v", info["vod_remarks"]))
		director = html.EscapeString(fmt.Sprintf("%v", info["vod_director"]))
		actor = html.EscapeString(fmt.Sprintf("%v", info["vod_actor"]))
		year = html.EscapeString(fmt.Sprintf("%v", info["vod_year"]))
		area = html.EscapeString(fmt.Sprintf("%v", info["vod_area"]))
		lang = html.EscapeString(fmt.Sprintf("%v", info["vod_lang"]))
		if v, ok := info["vod_hits"]; ok {
			hits = toInt(v)
		}
		if v, ok := info["vod_score"]; ok {
			score = toFloat64(v)
		}
		if v, ok := info["vod_status"]; ok {
			status = toInt(v)
		}
		if v, ok := info["vod_lock"]; ok {
			lock = toInt(v)
		}
		if v, ok := info["vod_isend"]; ok {
			isend = toInt(v)
		}
	}

	statusOptions := ""
	if status == 1 {
		statusOptions = `<option value="1" selected>正常</option><option value="0">禁用</option>`
	} else {
		statusOptions = `<option value="1">正常</option><option value="0" selected>禁用</option>`
	}

	lockOptions := ""
	if lock == 1 {
		lockOptions = `<option value="0">未锁定</option><option value="1" selected>已锁定</option>`
	} else {
		lockOptions = `<option value="0" selected>未锁定</option><option value="1">已锁定</option>`
	}

	isendOptions := ""
	if isend == 1 {
		isendOptions = `<option value="0">连载</option><option value="1" selected>完结</option>`
	} else {
		isendOptions = `<option value="0" selected>连载</option><option value="1">完结</option>`
	}

	title := "新增"
	if info != nil && info["vod_id"] != nil {
		title = "编辑"
	}

	return fmt.Sprintf(`<div class="content-card">
    <div class="card-header"><h3>%s视频</h3></div>
    <form id="vod-form" onsubmit="return saveVod(event)">
        <input type="hidden" name="vod_id" value="%s">
        <div style="display:grid;grid-template-columns:repeat(2,1fr);gap:20px;">
            <div>
                <div class="form-group"><label>视频名称 *</label><input type="text" name="vod_name" value="%s" required></div>
                <div class="form-group"><label>副标题</label><input type="text" name="vod_sub" value="%s"></div>
                <div class="form-group"><label>拼音</label><input type="text" name="vod_en" value="%s"></div>
                <div class="form-group"><label>分类</label><select name="type_id">%s</select></div>
                <div class="form-group"><label>视频图片</label><input type="text" name="vod_pic" value="%s"></div>
                <div class="form-group"><label>缩略图</label><input type="text" name="vod_pic_thumb" value="%s"></div>
            </div>
            <div>
                <div class="form-group"><label>导演</label><input type="text" name="vod_director" value="%s"></div>
                <div class="form-group"><label>演员</label><input type="text" name="vod_actor" value="%s"></div>
                <div class="form-group"><label>地区</label><input type="text" name="vod_area" value="%s"></div>
                <div class="form-group"><label>语言</label><input type="text" name="vod_lang" value="%s"></div>
                <div class="form-group"><label>年份</label><input type="text" name="vod_year" value="%s"></div>
                <div class="form-group"><label>评分</label><input type="number" step="0.1" name="vod_score" value="%.1f" style="width:100px;"></div>
                <div class="form-group"><label>点击量</label><input type="number" name="vod_hits" value="%d" style="width:100px;"></div>
            </div>
        </div>
        <div class="form-group"><label>状态</label><select name="vod_status">%s</select></div>
        <div class="form-group"><label>锁定</label><select name="vod_lock">%s</select></div>
        <div class="form-group"><label>是否完结</label><select name="vod_isend">%s</select></div>
        <div class="form-group"><label>备注</label><input type="text" name="vod_remarks" value="%s"></div>
        <div class="form-group"><label>视频介绍</label><textarea name="vod_content">%s</textarea></div>
        <div class="form-actions">
            <button type="submit" class="btn btn-primary">保存</button>
            <a href="%s/vod/data" class="btn btn-default">取消</a>
        </div>
    </form>
</div>
<script>
    function saveVod(e) {
        e.preventDefault();
        var form = document.getElementById('vod-form');
        var formData = new FormData(form);
        fetch('%s/vod/save', {
            method: 'POST',
            body: formData
        }).then(r => r.json()).then(data => {
            if (data.code === 1) {
                alert('保存成功');
                window.location.href = '%s/vod/data';
            } else {
                alert(data.msg);
            }
        });
        return false;
    }
</script>`, title, id, name, sub, en, typeOptions, pic, picThumb, director, actor, area, lang, year, score, hits, statusOptions, lockOptions, isendOptions, remarks, content, html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath))
}

func toInt(v interface{}) int {
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	case string:
		var i int
		fmt.Sscanf(val, "%d", &i)
		return i
	}
	return 0
}

func toFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		var f float64
		fmt.Sscanf(val, "%f", &f)
		return f
	}
	return 0
}

// applyNoAddressFilter filters "无地址" rows. maccms stores source codes in
// *_from (often JSON for novels/manga) and episode/chapter URLs in *_url; an
// empty *_from alone is not enough, and blank/whitespace/[]/{} debris must
// still count as no address. Both fields must be effectively empty.
func applyNoAddressFilter(model *gdb.Model, fromCol, urlCol string) *gdb.Model {
	from := "`" + strings.Trim(fromCol, "`") + "`"
	url := "`" + strings.Trim(urlCol, "`") + "`"
	emptyFrom := "(" + from + " IS NULL OR TRIM(" + from + ") = '' OR TRIM(" + from + ") IN ('[]','{}','null'))"
	emptyURL := "(" + url + " IS NULL OR TRIM(" + url + ") = '' OR TRIM(" + url + ") IN ('[]','{}','null'))"
	return model.Where("(" + emptyFrom + " AND " + emptyURL + ")")
}

// AiSeoGenerate AI生成SEO标题/关键词/描述
func (c *VodController) AiSeoGenerate(r *ghttp.Request) {
	handleAiSeoGenerate(r, "vod")
}
