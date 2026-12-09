package controller

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/i18n"
)

// VodDownerController mirrors the original maccmsv10 VodDowner controller.
// ConfigKey determines which section of maccms_config.json is read/written.
// For video downloaders it is "voddowner".
type VodDownerController struct {
	ConfigKey string
}

func NewVodDownerController() *VodDownerController {
	return &VodDownerController{ConfigKey: "voddowner"}
}

// Index lists all voddowner entries sorted by sort desc.
func (c *VodDownerController) Index(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	downers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if downers == nil {
		downers = map[string]interface{}{}
	}

	var list []interface{}
	var sortVals []int
	for k, v := range downers {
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
		"title": i18n.LangT("admin/voddowner/title"),
	})
}

// Info shows the add/edit form for a voddowner.
func (c *VodDownerController) Info(r *ghttp.Request) {
	id := r.Get("id").String()

	cfgData := loadMaccmsConfig()
	info := g.Map{
		"from":   "",
		"show":   "",
		"des":    "",
		"status": "0",
		"ps":     "0",
		"target": "_self",
		"parse":  "",
		"sort":   "0",
		"tip":    "",
	}
	if cfgData != nil {
		downers, _ := cfgData[c.ConfigKey].(map[string]interface{})
		if downers != nil {
			if data, ok := downers[id]; ok {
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
		"title": i18n.LangT("admin/voddowner/title"),
	})
}

// Save creates or updates a voddowner entry.
func (c *VodDownerController) Save(r *ghttp.Request) {
	from := r.Get("from").String()
	if from == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "下载器标识不能为空"})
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

	downers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if downers == nil {
		downers = map[string]interface{}{}
	}

	downerData := g.Map{}
	for _, field := range []string{"show", "des", "status", "ps", "target", "parse", "sort", "tip"} {
		if v := r.Get(field); v != nil {
			downerData[field] = v.String()
		}
	}
	if _, ok := downerData["status"]; !ok {
		downerData["status"] = "0"
	}
	if _, ok := downerData["ps"]; !ok {
		downerData["ps"] = "0"
	}
	if _, ok := downerData["target"]; !ok {
		downerData["target"] = "_self"
	}
	if _, ok := downerData["sort"]; !ok {
		downerData["sort"] = "0"
	}

	downers[from] = downerData
	cfgData[c.ConfigKey] = downers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存配置失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes a voddowner entry.
func (c *VodDownerController) Del(r *ghttp.Request) {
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

	downers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if downers == nil {
		downers = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		delete(downers, id)
	}

	cfgData[c.ConfigKey] = downers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates a single field (ps/status) for the selected voddowner entries.
func (c *VodDownerController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" || (col != "ps" && col != "status") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	downers, _ := cfgData[c.ConfigKey].(map[string]interface{})
	if downers == nil {
		downers = map[string]interface{}{}
	}

	idSet := map[string]bool{}
	for _, id := range strings.Split(ids, ",") {
		idSet[strings.TrimSpace(id)] = true
	}

	for k, v := range downers {
		if idSet[k] {
			if m, ok := v.(map[string]interface{}); ok {
				m[col] = val
				downers[k] = m
			}
		}
	}

	cfgData[c.ConfigKey] = downers

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}
