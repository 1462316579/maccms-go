package controller

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/i18n"
)

// VodServerController mirrors the original maccmsv10 VodServer controller.
// ConfigKey determines which section of maccms_config.json is read/written.
// For video servers it is "vodserver".
type VodServerController struct {
	ConfigKey string
}

func NewVodServerController() *VodServerController {
	return &VodServerController{ConfigKey: "vodserver"}
}

// Index lists all vodserver entries sorted by sort desc.
func (c *VodServerController) Index(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	servers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if servers == nil {
		servers = map[string]interface{}{}
	}

	var list []interface{}
	var sortVals []int
	for k, v := range servers {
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

	sort.SliceStable(list, func(i, j int) bool {
		if sortVals[i] != sortVals[j] {
			return sortVals[i] < sortVals[j]
		}
		return false
	})

	if list == nil {
		list = []interface{}{}
	}

	RenderAdminTpl(r, "admin/"+c.ConfigKey+"/index.html", g.Map{
		"list":  list,
		"title": i18n.LangT("admin/vodserver/title"),
	})
}

// Info shows the add/edit form for a vodserver.
func (c *VodServerController) Info(r *ghttp.Request) {
	id := r.Get("id").String()

	cfgData := loadMaccmsConfig()
	info := g.Map{
		"from":   "",
		"show":   "",
		"des":    "",
		"status": "0",
		"sort":   "0",
		"tip":    "",
	}
	if cfgData != nil {
		servers, _ := cfgData[c.ConfigKey].(map[string]interface{})
		if servers != nil {
			if data, ok := servers[id]; ok {
				if m, ok := data.(map[string]interface{}); ok {
					for k, v := range m {
						info[k] = v
					}
					info["from"] = id
				}
			}
		}
	}

	RenderAdminTpl(r, "admin/"+c.ConfigKey+"/info.html", g.Map{
		"info":  info,
		"title": i18n.LangT("admin/vodserver/title"),
	})
}

// Save creates or updates a vodserver entry.
func (c *VodServerController) Save(r *ghttp.Request) {
	from := r.Get("from").String()
	if from == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "服务器标识不能为空"})
		return
	}

	if strings.Contains(from, ".") || strings.Contains(from, "/") || strings.Contains(from, "\\") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if isNumeric(from) {
		from = from + "_"
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	servers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if servers == nil {
		servers = map[string]interface{}{}
	}

	serverData := g.Map{}
	for _, field := range []string{"show", "des", "status", "sort", "tip"} {
		if v := r.Get(field); v != nil {
			serverData[field] = v.String()
		}
	}
	if _, ok := serverData["status"]; !ok {
		serverData["status"] = "0"
	}
	if _, ok := serverData["sort"]; !ok {
		serverData["sort"] = "0"
	}

	servers[from] = serverData
	cfgData[c.ConfigKey] = servers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存配置失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes a vodserver entry.
func (c *VodServerController) Del(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	servers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if servers == nil {
		servers = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		delete(servers, id)
	}

	cfgData[c.ConfigKey] = servers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates the status field for vodserver entries.
// PHP applies the value to all entries when ids is non-empty.
func (c *VodServerController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" || (col != "status" && col != "parse_status") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	servers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if servers == nil {
		servers = map[string]interface{}{}
	}

	for k, v := range servers {
		if m, ok := v.(map[string]interface{}); ok {
			m[col] = val
			servers[k] = m
		}
	}

	cfgData[c.ConfigKey] = servers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}
