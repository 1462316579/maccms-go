package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type ThemeDesignController struct{}

func NewThemeDesignController() *ThemeDesignController {
	return &ThemeDesignController{}
}

func tdTheme(r *ghttp.Request) string {
	theme := r.Get("theme").String()
	if theme == "" {
		theme = getActiveTemplateDir()
	}
	if filepath.Base(theme) != theme {
		theme = "default"
	}
	return theme
}

func tdDataDir(theme string) string {
	dir := filepath.Join("runtime", "theme_design", theme)
	os.MkdirAll(dir, 0755)
	return dir
}

func tdReadJson(file string) g.Map {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var m map[string]interface{}
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

func tdWriteJson(file string, data interface{}) error {
	os.MkdirAll(filepath.Dir(file), 0755)
	b, _ := json.MarshalIndent(data, "", "  ")
	return os.WriteFile(file, b, 0644)
}

// Design 主题设计页
func (c *ThemeDesignController) Design(r *ghttp.Request) {
	theme := tdTheme(r)
	RenderAdminTpl(r, "admin/themedesign/design.html", g.Map{"theme": theme, "title": "主题设计"})
}

// Load 加载草稿与已发布配置
func (c *ThemeDesignController) Load(r *ghttp.Request) {
	theme := tdTheme(r)
	dir := tdDataDir(theme)
	draft := tdReadJson(filepath.Join(dir, "draft.json"))
	published := tdReadJson(filepath.Join(dir, "published.json"))
	_, statErr := os.Stat(filepath.Join(dir, "published.json"))
	r.Response.WriteJson(g.Map{
		"code":          1,
		"draft":         draft,
		"published":     published,
		"has_published": statErr == nil,
		"defaults":      g.Map{"theme": g.Map{}},
		"theme":         theme,
	})
}

// SaveStep 保存某一步骤到草稿
func (c *ThemeDesignController) SaveStep(r *ghttp.Request) {
	step := r.Get("step").String()
	allowed := map[string]bool{
		"attributes": true, "navbar": true, "footer": true, "site_chrome": true,
		"homepage": true, "page": true, "preset": true, "preset_reset": true, "auth_modal": true,
	}
	if !allowed[step] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	dataRaw := r.Get("data").String()
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(dataRaw), &data); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据格式错误"})
		return
	}
	theme := tdTheme(r)
	dir := tdDataDir(theme)
	draftFile := filepath.Join(dir, "draft.json")
	cfg := tdReadJson(draftFile)
	if cfg == nil {
		cfg = g.Map{}
	}
	cfg[step] = data
	cfg["updated_at"] = time.Now().Unix()
	if err := tdWriteJson(draftFile, cfg); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "草稿已保存", "draft": cfg})
}

// Publish 发布草稿：复制为 published 并写历史快照
func (c *ThemeDesignController) Publish(r *ghttp.Request) {
	theme := tdTheme(r)
	dir := tdDataDir(theme)
	draftFile := filepath.Join(dir, "draft.json")
	draft := tdReadJson(draftFile)
	if draft == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "没有可发布的草稿"})
		return
	}
	// 历史快照
	histDir := filepath.Join(dir, "history")
	os.MkdirAll(histDir, 0755)
	snapName := time.Now().Format("20060102_150405") + ".json"
	tdWriteJson(filepath.Join(histDir, snapName), draft)
	// 发布
	if err := tdWriteJson(filepath.Join(dir, "published.json"), draft); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "发布失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "发布成功", "snapshot": snapName})
}

// History 历史快照列表
func (c *ThemeDesignController) History(r *ghttp.Request) {
	theme := tdTheme(r)
	histDir := filepath.Join(tdDataDir(theme), "history")
	entries, _ := os.ReadDir(histDir)
	list := []interface{}{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		fi, _ := e.Info()
		mtime := ""
		var size int64
		if fi != nil {
			mtime = fi.ModTime().Format("2006-01-02 15:04:05")
			size = fi.Size()
		}
		list = append(list, g.Map{"file": e.Name(), "time": mtime, "size": size})
	}
	// 按时间倒序
	sort.Slice(list, func(i, j int) bool {
		return list[i].(g.Map)["file"].(string) > list[j].(g.Map)["file"].(string)
	})
	r.Response.WriteJson(g.Map{"code": 1, "list": list, "total": len(list)})
}

// Rollback 回滚到指定历史快照
func (c *ThemeDesignController) Rollback(r *ghttp.Request) {
	theme := tdTheme(r)
	file := filepath.Base(r.Get("file").String())
	if filepath.Ext(file) != ".json" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	histFile := filepath.Join(tdDataDir(theme), "history", file)
	snap := tdReadJson(histFile)
	if snap == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "快照不存在"})
		return
	}
	dir := tdDataDir(theme)
	tdWriteJson(filepath.Join(dir, "draft.json"), snap)
	tdWriteJson(filepath.Join(dir, "published.json"), snap)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已回滚到 " + file})
}

// Preview 返回预览地址
func (c *ThemeDesignController) Preview(r *ghttp.Request) {
	theme := tdTheme(r)
	r.Response.WriteJson(g.Map{
		"code":        1,
		"preview_url": fmt.Sprintf("/preview/theme/%s/?t=%d", theme, time.Now().Unix()),
		"theme":       theme,
	})
}

// Upload 上传主题资源（图片等）
func (c *ThemeDesignController) Upload(r *ghttp.Request) {
	file := r.GetUploadFile("file")
	if file == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未选择文件"})
		return
	}
	theme := tdTheme(r)
	uploadDir := filepath.Join("runtime", "theme_design", theme, "uploads")
	os.MkdirAll(uploadDir, 0755)
	name := filepath.Base(file.Filename)
	dst := filepath.Join(uploadDir, fmt.Sprintf("%d_%s", time.Now().Unix(), name))
	src, err := file.Open()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	defer src.Close()
	out, err := os.Create(dst)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	defer out.Close()
	io.Copy(out, src)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "上传成功", "url": "/" + filepath.ToSlash(dst)})
}

// ActivateSiteTheme 激活站点主题实例
func (c *ThemeDesignController) ActivateSiteTheme(r *ghttp.Request) {
	dir := r.Get("dir").String()
	if dir == "" || filepath.Base(dir) != dir {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	reserved := map[string]bool{"np2-starter": true, "pb-starter": true, "starter": true}
	if reserved[dir] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "该目录为保留目录，不能作为站点主题"})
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
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已激活主题 " + dir})
}

// Generate AI 生成主题（依赖 AI Provider，未配置时提示）
func (c *ThemeDesignController) Generate(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "AI 主题生成服务未启用，请配置 AI Provider"})
}

// Detect 检测主题（占位）
func (c *ThemeDesignController) Detect(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 1, "msg": "检测完成", "data": g.Map{}})
}

// GenerateApply 应用 AI 生成结果（占位）
func (c *ThemeDesignController) GenerateApply(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "AI 主题生成服务未启用"})
}

// GenImage 生成配图（占位）
func (c *ThemeDesignController) GenImage(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "AI 配图服务未启用"})
}
