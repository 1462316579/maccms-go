package controller

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type TemplateMarketController struct{}

func NewTemplateMarketController() *TemplateMarketController {
	return &TemplateMarketController{}
}

// Index 模板市场：列出本地模板目录
func (c *TemplateMarketController) Index(r *ghttp.Request) {
	local := map[string]interface{}{}
	items := []interface{}{}

	entries, _ := os.ReadDir(tplRoot)
	activeDir := getActiveTemplateDir()
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := e.Name()
		version := ""
		// 读取主题信息文件（如 info.json）
		if b, err := os.ReadFile(filepath.Join(tplRoot, dir, "info.json")); err == nil {
			var info map[string]interface{}
			if jsonUnmarshal(b, &info) == nil {
				version = fmt.Sprintf("%v", info["version"])
			}
		}
		local[dir] = g.Map{"version": version}
		items = append(items, g.Map{
			"dir": dir, "name": dir, "installed": true,
			"active": dir == activeDir, "local_version": version, "tags": []string{},
		})
	}

	RenderAdminTpl(r, "admin/template_market/index.html", g.Map{
		"items":           items,
		"local_templates": local,
		"active_dir":      activeDir,
		"cloud_error":     false,
		"cloud_enabled":   false,
		"title":           "模板市场",
	})
}

// Activate 启用指定模板目录
func (c *TemplateMarketController) Activate(r *ghttp.Request) {
	dir := r.Get("dir").String()
	if dir == "" || filepath.Base(dir) != dir {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	if fi, err := os.Stat(filepath.Join(tplRoot, dir)); err != nil || !fi.IsDir() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "模板目录不存在"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	site := map[string]interface{}{}
	if s, ok := cfgData["site"].(map[string]interface{}); ok {
		site = s
	}
	site["template_dir"] = dir
	cfgData["site"] = site
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已启用模板 " + dir})
}

// Refresh 刷新云端目录（占位）
func (c *TemplateMarketController) Refresh(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "云端目录服务未配置"})
}

// Install 安装主题包（占位）
func (c *TemplateMarketController) Install(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "云端安装服务未配置"})
}

func getActiveTemplateDir() string {
	cfgData := loadMaccmsConfig()
	if cfgData != nil {
		if site, ok := cfgData["site"].(map[string]interface{}); ok {
			if v := fmt.Sprintf("%v", site["template_dir"]); v != "" && v != "<nil>" {
				return v
			}
		}
	}
	return "default"
}

// ThemeGenController AI 主题生成
type ThemeGenController struct{}

func NewThemeGenController() *ThemeGenController {
	return &ThemeGenController{}
}

// Index AI 主题生成页
func (c *ThemeGenController) Index(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/themegen/index.html", g.Map{"title": "AI 主题生成"})
}