package controller

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/i18n"
)

// VodPlayerController mirrors the original maccmsv10 VodPlayer controller.
// ConfigKey determines which section of maccms_config.json is read/written.
// For video it is "vodplayer"; for drama it is "dramaplayer".
type VodPlayerController struct {
	ConfigKey string
}

func NewVodPlayerController() *VodPlayerController {
	return &VodPlayerController{ConfigKey: "vodplayer"}
}

// NewDramaPlayerController returns a player controller that reads/writes
// the "dramaplayer" config section, keeping drama players separate from
// video players.
func NewDramaPlayerController() *VodPlayerController {
	return &VodPlayerController{ConfigKey: "dramaplayer"}
}

// Index lists all vodplayer entries.
func (c *VodPlayerController) Index(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	players, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if players == nil {
		players = map[string]interface{}{}
	}

	// Convert to sorted list (sort by sort desc, like PHP)
	var list []interface{}
	var sortVals []int
	for k, v := range players {
		if m, ok := v.(map[string]interface{}); ok {
			sortVal := 0
			if sv, ok := m["sort"]; ok {
				switch val := sv.(type) {
				case float64:
					sortVal = int(val)
				case int:
					sortVal = val
				case string:
					fmt.Sscanf(val, "%d", &sortVal)
				}
			}
			sortVals = append(sortVals, sortVal)
			item := g.Map{"from": k}
			for ck, cv := range m {
				item[ck] = cv
			}
			list = append(list, item)
		}
	}

	// Sort by sort asc (number larger goes later)
	sort.SliceStable(list, func(i, j int) bool {
		if sortVals[i] != sortVals[j] {
			return sortVals[i] < sortVals[j]
		}
		return false
	})

	if list == nil {
		list = []interface{}{}
	}

	tplData := g.Map{
		"list":  list,
		"title": i18n.LangT("vodplayer/title"),
	}

	RenderAdminTpl(r, "admin/"+c.ConfigKey+"/index.html", tplData)
}

// Info shows the add/edit form for a vodplayer.
func (c *VodPlayerController) Info(r *ghttp.Request) {
	id := r.Get("id").String()

	cfgData := loadMaccmsConfig()
	// Initialize info with default empty values to avoid nil comparisons in template
	info := g.Map{
		"from":       "",
		"show":       "",
		"des":        "",
		"status":     "0",
		"ps":         "0",
		"parse_mode": "0",
		"target":     "_self",
		"parse":      "",
		"sort":       "0",
		"tip":        "",
		"header":     "",
		"exclude":    "",
		"conditions": "{\"m3u8\":\".m3u8\",\"mp4\":\".mp4\",\"flv\":\".flv\"}",
	}
	if cfgData != nil {
		players, _ := cfgData[c.ConfigKey].(map[string]interface{})
		if players != nil {
			if data, ok := players[id]; ok {
				if m, ok := data.(map[string]interface{}); ok {
					for k, v := range m {
						info[k] = v
					}
					info["from"] = id
				}
			}
		}
	}

	tplData := g.Map{
		"info":  info,
		"title": i18n.LangT("vodplayer/title"),
	}

	RenderAdminTpl(r, "admin/"+c.ConfigKey+"/info.html", tplData)
}

// Save creates or updates a vodplayer entry.
func (c *VodPlayerController) Save(r *ghttp.Request) {
	from := r.Get("from").String()
	if from == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "播放器标识不能为空"})
		return
	}

	// Validate: no dots, slashes, or backslashes in from
	if strings.Contains(from, ".") || strings.Contains(from, "/") || strings.Contains(from, "\\") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	// If from is numeric, append underscore (like PHP)
	if isNumeric(from) {
		from = from + "_"
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	players, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if players == nil {
		players = map[string]interface{}{}
	}

	// Build player data from form
	playerData := g.Map{}
	for _, field := range []string{"show", "des", "status", "ps", "parse_mode", "target", "parse", "sort", "tip", "header", "exclude", "conditions"} {
		if v := r.Get(field); v != nil {
			playerData[field] = v.String()
		}
	}
	// Set defaults
	if _, ok := playerData["status"]; !ok {
		playerData["status"] = "0"
	}
	if _, ok := playerData["ps"]; !ok {
		playerData["ps"] = "0"
	}
	if _, ok := playerData["parse_mode"]; !ok {
		playerData["parse_mode"] = "0"
	}
	if _, ok := playerData["target"]; !ok {
		playerData["target"] = "_self"
	}
	if _, ok := playerData["sort"]; !ok {
		playerData["sort"] = "0"
	}

	players[from] = playerData
	cfgData[c.ConfigKey] = players

	// Save config
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存配置失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes a vodplayer entry.
func (c *VodPlayerController) Del(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	players, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if players == nil {
		players = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		delete(players, id)
	}

	cfgData[c.ConfigKey] = players

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates a single field for one or more vodplayer entries.
func (c *VodPlayerController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" || col == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	// Only allow updating ps and status fields
	if col != "ps" && col != "status" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	players, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if players == nil {
		players = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		if data, ok := players[id]; ok {
			if m, ok := data.(map[string]interface{}); ok {
				m[col] = val
				players[id] = m
			}
		}
	}

	cfgData[c.ConfigKey] = players

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}
