package controller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type TplConfigController struct{}

func NewTplConfigController() *TplConfigController {
	return &TplConfigController{}
}

const mcthemeFile = "runtime/mctheme.json"

func loadMcTheme() g.Map {
	out := g.Map{"theme": g.Map{}}
	b, err := os.ReadFile(mcthemeFile)
	if err == nil {
		var m map[string]interface{}
		if json.Unmarshal(b, &m) == nil && m != nil {
			out = m
		}
	}
	return out
}

func saveMcTheme(data g.Map) error {
	os.MkdirAll(filepath.Dir(mcthemeFile), 0755)
	b, _ := json.MarshalIndent(data, "", "  ")
	return os.WriteFile(mcthemeFile, b, 0644)
}

// Theme 主题配置：GET 渲染；POST 保存
func (c *TplConfigController) Theme(r *ghttp.Request) {
	if r.Method == "POST" {
		theme := parseFormSection(r, "theme")
		// 归一化 banner 样式
		if banner, ok := theme["banner"].(map[string]interface{}); ok {
			for _, k := range []string{"style_pc", "style_h5"} {
				v := strOf(banner[k])
				if v != "1" && v != "2" && v != "3" && v != "4" {
					banner[k] = "1"
				}
			}
		}
		old := loadMcTheme()
		old["theme"] = theme
		if err := saveMcTheme(old); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	tplconfig := loadMcTheme()
	ensureThemeDefaults(tplconfig)
	typeTree := loadTypeTree("")
	RenderAdminTpl(r, "admin/tplconfig/theme.html", g.Map{
		"tplconfig":          tplconfig,
		"type_tree":          typeTree,
		"theme_type_options": typeTree,
		"title":              "主题配置",
	})
}

// ensureThemeDefaults 为模板中按下标访问的数组字段填充占位，避免 index of untyped nil
func ensureThemeDefaults(tplconfig g.Map) {
	theme, ok := tplconfig["theme"].(map[string]interface{})
	if !ok || theme == nil {
		theme = map[string]interface{}{}
		tplconfig["theme"] = theme
	}
	// 占位 map 数组
	mkRows := func(n int) []interface{} {
		rows := make([]interface{}, n)
		for i := range rows {
			rows[i] = map[string]interface{}{}
		}
		return rows
	}
	// 保证数组至少有 n 个元素
	ensureArr := func(parent map[string]interface{}, key string, n int) {
		arr, _ := parent[key].([]interface{})
		if len(arr) < n {
			arr = mkRows(n)
		}
		// 元素必须是 map
		for i := range arr {
			if arr[i] == nil {
				arr[i] = map[string]interface{}{}
			}
		}
		parent[key] = arr
	}
	ensureArr(theme, "bnav", 4)

	// type.hom
	typeMap, ok := theme["type"].(map[string]interface{})
	if !ok || typeMap == nil {
		typeMap = map[string]interface{}{}
		theme["type"] = typeMap
	}
	ensureArr(typeMap, "hom", 4)

	// topic.cells
	topicMap, ok := theme["topic"].(map[string]interface{})
	if !ok || topicMap == nil {
		topicMap = map[string]interface{}{}
		theme["topic"] = topicMap
	}
	ensureArr(topicMap, "cells", 5)

	// 模板以 index (index theme) "section" 链式访问的段必须是非 nil map
	sections := []string{
		"actor", "ads", "allmenu", "app_dl", "art", "badge", "banner", "color",
		"contact", "foot", "gbook", "head", "hotvod", "links", "list_cover",
		"logo", "manga", "nav", "play", "playlink", "rank", "seos", "show",
		"site_card", "user", "vod",
	}
	for _, s := range sections {
		if m, ok := theme[s].(map[string]interface{}); !ok || m == nil {
			theme[s] = map[string]interface{}{}
		}
	}

	// 主题配置扁平字段默认值（Go 模板直接读取，避免 missing key）
	for _, k := range []string{
		"logo1", "logo2", "ico", "style", "lazy", "head_text", "foot_text", "contact_url",
		"indexhot", "indexlist", "slide", "search_hot", "nav_ids", "week", "gbook", "ads_enable",
		"cover_ratio", "list_limit", "seo_title", "seo_keywords", "seo_description",
	} {
		if _, ok := theme[k]; !ok {
			theme[k] = ""
		}
	}

	// 三级嵌套：theme.ads.<sub> 必须为 map（其下还有 btn/pic/title/content 等）
	adsMap, _ := theme["ads"].(map[string]interface{})
	for _, sub := range []string{"all", "artlist", "art_r", "art_w", "double", "play", "search_v", "vod_r", "vod_w"} {
		if m, ok := adsMap[sub].(map[string]interface{}); !ok || m == nil {
			adsMap[sub] = map[string]interface{}{}
		}
	}
}

func strOf(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return strings.Trim(string(b), "\"")
}
