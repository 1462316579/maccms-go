package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// TemplateController implements the maccms10-style "模板" admin menu:
// 模板管理 / 广告位管理 / 标签向导 / (主题配置 lives in TplConfigController).
// No AI theme generation feature is provided.
type TemplateController struct{}

func NewTemplateController() *TemplateController {
	return &TemplateController{}
}

var templateRoot = "template"

// editableExts are file types that may be edited/created from the admin UI.
var editableExts = map[string]bool{
	".html": true, ".htm": true, ".js": true, ".xml": true,
	".css": true, ".txt": true, ".json": true, ".twig": true,
	".ini": true, ".md": true,
}

// adsExts are allowed advertisement file types.
var adsExts = map[string]bool{".html": true, ".htm": true, ".js": true, ".txt": true}

// ---- path safety ----

func safeJoin(root, rel string) (string, bool) {
	rel = strings.TrimSpace(rel)
	rel = strings.TrimPrefix(rel, "/")
	rel = strings.ReplaceAll(rel, "\\", "/")
	if rel == "" {
		return filepath.Clean(root), true
	}
	if strings.Contains(rel, "\x00") {
		return "", false
	}
	cleaned := filepath.Clean(filepath.FromSlash(rel))
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || strings.HasPrefix(cleaned, "..") {
		return "", false
	}
	absRoot, _ := filepath.Abs(root)
	target := filepath.Join(absRoot, cleaned)
	// ensure target stays inside root
	if target != absRoot && !strings.HasPrefix(target, absRoot+string(filepath.Separator)) {
		return "", false
	}
	return target, true
}

func safeRel(root, rel string) (string, bool) {
	target, ok := safeJoin(root, rel)
	if !ok {
		return "", false
	}
	absRoot, _ := filepath.Abs(root)
	r, err := filepath.Rel(absRoot, target)
	if err != nil {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// safeDirName ensures a single directory name with no separators / traversal.
func safeDirName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	if strings.ContainsAny(s, "/\\\x00") {
		return false
	}
	return true
}

// ---- info.ini ----

func loadInfoIni(path string) map[string]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}
	}
	return parseInfoIniBytes(b)
}

func parseInfoIniBytes(b []byte) map[string]string {
	out := map[string]string{}
	content := strings.TrimPrefix(string(b), "\uFEFF")
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, "\"'")
		out[key] = val
	}
	return out
}

// ---- template listing ----

func listTemplates(active string, disabled map[string]bool) []g.Map {
	root := templateRootPath()
	entries, err := os.ReadDir(root)
	if err != nil {
		return []g.Map{}
	}
	out := []g.Map{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		// underscore-prefixed dirs (e.g. _shared) are not themes
		if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			continue
		}
		dir := filepath.Join(root, name)
		infoPath := filepath.Join(dir, "info.ini")
		ini := loadInfoIni(infoPath)
		_, hasInfo := os.Stat(infoPath)
		preview := strings.TrimSpace(ini["preview"])
		if preview == "" {
			preview = strings.TrimSpace(ini["screenshot"])
		}
		if preview == "" {
			for _, cand := range []string{"preview.png", "preview.jpg", "preview.jpeg", "screenshot.png", "screenshot.jpg", "asset/preview.png", "asset/preview.jpg", "static/preview.png", "images/preview.png", "images/screenshot.png"} {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(cand))); err == nil {
					preview = "/theme-assets/" + name + "/" + cand
					break
				}
			}
		}
		if preview != "" && !strings.HasPrefix(preview, "http://") && !strings.HasPrefix(preview, "https://") && !strings.HasPrefix(preview, "/") {
			preview = "/theme-assets/" + name + "/" + strings.TrimLeft(preview, "/")
		}
		title := strings.TrimSpace(ini["name"])
		if title == "" {
			title = name
		}
		author := strings.TrimSpace(ini["author"])
		if author == "" {
			author = strings.TrimSpace(ini["designer"])
		}
		desc := strings.TrimSpace(ini["description"])
		if desc == "" {
			desc = strings.TrimSpace(ini["desc"])
		}
		version := strings.TrimSpace(ini["version"])
		adsDir := strings.TrimSpace(ini["adsdir"])
		if adsDir == "" {
			adsDir = strings.TrimSpace(ini["ads_dir"])
		}
		if adsDir == "" {
			adsDir = "html/ads"
		}
		engine := strings.TrimSpace(ini["engine"])
		if engine == "" {
			engine = "go"
		}
		enabled := !disabled[name]
		out = append(out, g.Map{
			"Dir":     name,
			"Name":    title,
			"Version": version,
			"Desc":    desc,
			"Author":  author,
			"Engine":  engine,
			"AdsDir":  adsDir,
			"Preview": preview,
			"Active":  name == active && enabled,
			"Enabled": enabled,
			"HasInfo": hasInfo == nil,
		})
	}
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]["Dir"]) < fmt.Sprint(out[j]["Dir"]) })
	return out
}

func activeTemplateDir() string {
	if site, ok := loadMaccmsConfig()["site"].(map[string]interface{}); ok {
		if dir, ok := site["template_dir"].(string); ok && dir != "" {
			return dir
		}
	}
	// No hardcoded "default": fallback to an actual available frontend theme.
	for _, cand := range []string{"mxtheme", "mxpro"} {
		if frontThemeExists(cand) {
			return cand
		}
	}
	// Last resort: first template directory found on disk.
	root := templateRootPath()
	if entries, err := os.ReadDir(root); err == nil {
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), "_") && !strings.HasPrefix(e.Name(), ".") {
				return e.Name()
			}
		}
	}
	return ""
}

func frontendOpen() bool {
	if site, ok := loadMaccmsConfig()["site"].(map[string]interface{}); ok {
		if v, ok := site["site_status"].(string); ok {
			return v == "1" || v == "open"
		}
		if v, ok := site["site_status"].(bool); ok {
			return v
		}
	}
	return true
}

func templateDisabledSet() map[string]bool {
	out := map[string]bool{}
	cfg := loadMaccmsConfig()
	if list, ok := cfg["template_disabled"].([]interface{}); ok {
		for _, it := range list {
			if s, ok := it.(string); ok {
				out[s] = true
			}
		}
	}
	return out
}

func saveTemplateDisabled(disabled map[string]bool) error {
	cfg := loadMaccmsConfig()
	if cfg == nil {
		cfg = g.Map{}
	}
	list := []string{}
	for k, v := range disabled {
		if v {
			list = append(list, k)
		}
	}
	sort.Strings(list)
	cfg["template_disabled"] = list
	return saveMaccmsConfig(cfg)
}

func setSiteField(key, value string) error {
	cfg := loadMaccmsConfig()
	if cfg == nil {
		cfg = g.Map{}
	}
	site, _ := cfg["site"].(map[string]interface{})
	if site == nil {
		site = map[string]interface{}{}
	}
	site[key] = value
	cfg["site"] = site
	return saveMaccmsConfig(cfg)
}

// ---- routes ----

// Index 模板管理首页（对齐 maccms10：模板文件浏览/编辑入口）。
func (c *TemplateController) Index(r *ghttp.Request) {
	active := activeTemplateDir()
	list := listTemplates(active, templateDisabledSet())
	path := strings.TrimSpace(r.Get("path").String())
	isFileView := path != ""
	if !isFileView {
		// 模板列表视图（原版 maccms10 风格）：不默认进入文件管理
		RenderAdminTpl(r, "admin/template/index.html", g.Map{
			"list":          list,
			"templates":     list,
			"active_dir":    active,
			"active_theme":  active,
			"frontend_open": frontendOpen(),
			"site_open":     frontendOpen(),
			"is_file_view":  false,
			"curpath":       "",
			"path":          "",
			"uppath":        "",
			"ischild":       false,
			"title":         "模板管理",
		})
		return
	}

	target, ok := safeJoin(templateRootPath(), path)
	if !ok {
		r.Response.WriteStatus(404)
		return
	}
	rel, _ := safeRel(templateRootPath(), path)
	files := []g.Map{}
	numPath, numFile, sumSize := 0, 0, int64(0)
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		entries, _ := os.ReadDir(target)
		for _, e := range entries {
			ei, _ := e.Info()
			size := int64(0)
			mod := ""
			if ei != nil {
				size = ei.Size()
				mod = ei.ModTime().Format("2006-01-02 15:04:05")
			}
			childRel := strings.TrimSuffix(rel, "/")
			if childRel != "" && childRel != "." {
				childRel = childRel + "/" + e.Name()
			} else {
				childRel = e.Name()
			}
			note := ""
			if !e.IsDir() {
				note = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			} else {
				numPath++
			}
			if !e.IsDir() {
				numFile++
				sumSize += size
			}
			pathDir := filepath.ToSlash(filepath.Dir(childRel))
			if pathDir == "." {
				pathDir = ""
			}
			files = append(files, g.Map{
				"Name": e.Name(), "IsFile": !e.IsDir(), "Size": size, "ModTime": mod, "Path": childRel, "PathDir": pathDir, "Note": note,
			})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		fi, _ := files[i]["IsFile"].(bool)
		fj, _ := files[j]["IsFile"].(bool)
		if fi != fj {
			return !fi
		}
		return fmt.Sprint(files[i]["Name"]) < fmt.Sprint(files[j]["Name"])
	})
	uppath := ""
	if rel != "." && rel != "" {
		p := filepath.ToSlash(filepath.Dir(rel))
		if p != "." {
			uppath = p
		}
	}
	RenderAdminTpl(r, "admin/template/index.html", g.Map{
		"list":          list,
		"templates":     list,
		"active_dir":    active,
		"active_theme":  active,
		"frontend_open": frontendOpen(),
		"site_open":     frontendOpen(),
		"is_file_view":  true,
		"files":         files,
		"curpath":       rel,
		"path":          rel,
		"uppath":        uppath,
		"ischild":       uppath != "" || (rel != activeTemplateDir() && rel != "."),
		"num_path":      numPath,
		"num_file":      numFile,
		"sum_size":      fmt.Sprintf("%.2f KB", float64(sumSize)/1024.0),
		"title":         "模板管理",
	})
}

// SwitchFrontend 开启/关闭前端站点。
func (c *TemplateController) SiteSwitch(r *ghttp.Request) {
	open := r.Get("open").String() == "1" || r.Get("site_status").String() == "1" || r.Get("open").Bool()
	val := "0"
	if open {
		val = "1"
	}
	if err := setSiteField("site_status", val); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已保存", "site_status": val})
}

// Enable 启用某个模板并打开前端；action=disable 则停用。
func (c *TemplateController) Enable(r *ghttp.Request) {
	dir := r.Get("dir").String()
	if dir == "" {
		dir = r.Get("template").String()
	}
	if !safeDirName(dir) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	target := filepath.Join(templateRootPath(), dir)
	if !isDir(target) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "模板不存在"})
		return
	}
	disable := r.Get("action").String() == "disable" || r.Get("enable").String() == "0" || r.Get("status").String() == "0"
	disabled := templateDisabledSet()
	if disable {
		disabled[dir] = true
		// 若停用当前启用模板，前台回退到其它可用模板；没有则关闭前端
		if activeTemplateDir() == dir {
			other := ""
			for _, t := range listTemplates(dir, disabled) {
				if enabled, _ := t["Enabled"].(bool); enabled && fmt.Sprint(t["Dir"]) != dir {
					other = fmt.Sprint(t["Dir"])
					break
				}
			}
			if other != "" {
				_ = setSiteField("template_dir", other)
			} else {
				_ = setSiteField("site_status", "0")
			}
		}
	} else {
		delete(disabled, dir)
		_ = setSiteField("template_dir", dir)
		_ = setSiteField("site_status", "1")
	}
	if err := saveTemplateDisabled(disabled); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已保存", "dir": dir, "disabled": disable})
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// templateRootPath resolves the runtime template directory. The server may
// chdir() to the executable directory (notably `go run .` uses a temp dir),
// so we search common locations before falling back to "template".
func templateRootPath() string {
	if templateRoot != "" && isDir(templateRoot) {
		return templateRoot
	}
	if isDir("template") {
		return "template"
	}
	if exe, err := os.Executable(); err == nil {
		if d := filepath.Join(filepath.Dir(exe), "template"); isDir(d) {
			return d
		}
	}
	if isDir("maccms-go/template") {
		return "maccms-go/template"
	}
	if templateRoot != "" {
		return templateRoot
	}
	return "template"
}

// Info 模板文件编辑页（GET 渲染；不在这里保存）。
func (c *TemplateController) Info(r *ghttp.Request) {
	fpath := r.Get("fpath").String()
	fname := r.Get("fname").String()
	dir := fpath
	if dir == "" {
		dir = activeTemplateDirPath()
	}
	target := ""
	if fname != "" {
		if t, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, fname))); ok {
			target = t
		}
	} else {
		// 新建文件
		if t, ok := safeJoin(templateRootPath(), filepath.ToSlash(dir)); ok {
			target = t
		}
	}
	absRoot, _ := filepath.Abs(templateRootPath())
	rel := "."
	if target != "" {
		if r, err := filepath.Rel(absRoot, target); err == nil {
			rel = filepath.ToSlash(r)
		}
	}
	content := ""
	if fname != "" {
		if b, err := os.ReadFile(target); err == nil {
			content = string(b)
		}
	}
	// 转义 </textarea>
	safeContent := strings.ReplaceAll(content, "</textarea>", "<\\/textarea>")
	RenderAdminTpl(r, "admin/template/info.html", g.Map{
		"fpath":    fpath,
		"dir":      dir,
		"fname":    fname,
		"filename": fname,
		"path":     rel,
		"content":  safeContent,
		"curpath":  fpath,
		"title":    "模板文件编辑",
	})
}

func activeTemplateDirPath() string {
	// 默认进入当前模板的 html 目录
	theme := activeTemplateDir()
	htmlDir := filepath.ToSlash(filepath.Join(theme, "html"))
	if isDir(filepath.Join(templateRootPath(), theme, "html")) {
		return htmlDir
	}
	return theme
}

// TemplateIndex 文件浏览模式（与 Index 不同的子路由兼容 maccms10 /template/index?path=）。
func (c *TemplateController) Browse(r *ghttp.Request) {
	path := r.Get("path").String()
	target, ok := safeJoin(templateRootPath(), path)
	if !ok {
		r.Response.WriteStatus(404)
		return
	}
	rel, _ := safeRel(templateRootPath(), path)
	files := []g.Map{}
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		entries, _ := os.ReadDir(target)
		for _, e := range entries {
			ei, _ := e.Info()
			size := int64(0)
			mod := ""
			if ei != nil {
				size = ei.Size()
				mod = ei.ModTime().Format("2006-01-02 15:04:05")
			}
			childRel := strings.TrimSuffix(rel, "/")
			if childRel != "" && childRel != "." {
				childRel = childRel + "/" + e.Name()
			} else {
				childRel = e.Name()
			}
			note := ""
			if !e.IsDir() {
				note = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			}
			files = append(files, g.Map{
				"Name": e.Name(), "IsFile": !e.IsDir(), "Size": size, "ModTime": mod, "Path": childRel, "Note": note,
			})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		fi, _ := files[i]["IsFile"].(bool)
		fj, _ := files[j]["IsFile"].(bool)
		if fi != fj {
			return !fi
		}
		return fmt.Sprint(files[i]["Name"]) < fmt.Sprint(files[j]["Name"])
	})
	RenderAdminTpl(r, "admin/template/browse.html", g.Map{
		"files":   files,
		"curpath": rel,
		"path":    rel,
		"title":   "模板管理",
	})
}

// Save 保存模板文件内容。
func (c *TemplateController) Save(r *ghttp.Request) {
	fpath := r.Get("fpath").String()
	fname := r.Get("fname").String()
	name := strings.TrimSpace(r.Get("filename").String())
	if name == "" {
		name = strings.TrimSpace(r.Get("name").String())
	}
	content := r.Get("content").String()

	// 目标路径
	dir := fpath
	if dir == "" {
		dir = activeTemplateDirPath()
	}
	var target string
	if fname != "" {
		// 编辑已有文件
		if t, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, fname))); ok {
			target = t
		}
		// 允许重命名
		if name != "" && name != fname {
			if !safeBaseName(name) || !editableExts[strings.ToLower(filepath.Ext(name))] {
				jsonErr(r, "文件名或扩展名不合法")
				return
			}
			newTarget, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, name)))
			if !ok {
				jsonErr(r, "路径不合法")
				return
			}
			if _, err := os.Stat(newTarget); err == nil {
				jsonErr(r, "目标文件已存在")
				return
			}
			os.MkdirAll(filepath.Dir(newTarget), 0755)
			// 先写临时再 rename
			if err := os.Rename(target, newTarget); err != nil {
				// 不存在的源：直接写新文件
				if werr := writeFile(newTarget, content); werr != nil {
					jsonErr(r, werr.Error())
					return
				}
			} else if err := writeFile(newTarget, content); err != nil {
				jsonErr(r, err.Error())
				return
			}
			jsonOK(r, "保存成功")
			return
		}
	} else {
		// 新建文件
		if !safeBaseName(name) || !editableExts[strings.ToLower(filepath.Ext(name))] {
			jsonErr(r, "文件名或扩展名不合法")
			return
		}
		if t, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, name))); ok {
			target = t
		}
	}
	if target == "" {
		jsonErr(r, "路径不合法")
		return
	}
	// 扩展名检查
	if !editableExts[strings.ToLower(filepath.Ext(target))] {
		jsonErr(r, "不允许编辑该类型文件")
		return
	}
	// 禁止写入 PHP
	if strings.EqualFold(filepath.Ext(target), ".php") {
		jsonErr(r, "禁止写入 PHP 文件")
		return
	}
	os.MkdirAll(filepath.Dir(target), 0755)
	if err := writeFile(target, content); err != nil {
		jsonErr(r, err.Error())
		return
	}
	jsonOK(r, "保存成功")
}

func safeBaseName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	if strings.EqualFold(filepath.Ext(name), ".php") {
		return false
	}
	return true
}

func writeFile(path, content string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Del 删除模板文件或目录。
func (c *TemplateController) Del(r *ghttp.Request) {
	rel := r.Get("path").String()
	if rel == "" {
		rel = filepath.ToSlash(filepath.Join(r.Get("fpath").String(), r.Get("fname").String()))
	}
	target, ok := safeJoin(templateRootPath(), rel)
	if !ok {
		jsonErr(r, "路径不合法")
		return
	}
	absRoot, _ := filepath.Abs(templateRootPath())
	if target == absRoot || target == filepath.Join(absRoot, ".") {
		jsonErr(r, "不能删除模板根目录")
		return
	}
	// 不能删除当前启用模板
	if activeTemplateDir() == filepath.Base(target) && isDir(target) {
		jsonErr(r, "不能删除正在启用的模板，请先停用")
		return
	}
	if _, err := os.Stat(target); err != nil {
		jsonErr(r, "文件不存在")
		return
	}
	if err := os.RemoveAll(target); err != nil {
		jsonErr(r, err.Error())
		return
	}
	jsonOK(r, "删除成功")
}

// ---- 广告位管理 ----

func (c *TemplateController) adsDir() string {
	theme := activeTemplateDir()
	ini := loadInfoIni(filepath.Join(templateRootPath(), theme, "info.ini"))
	adsDir := ini["adsdir"]
	if adsDir == "" {
		adsDir = ini["ads_dir"]
	}
	if adsDir == "" {
		// maccms10 默认广告目录为 html/ads；同时兼容 ads/
		if isDir(filepath.Join(templateRootPath(), theme, "html", "ads")) {
			adsDir = filepath.ToSlash(filepath.Join(theme, "html", "ads"))
		} else if isDir(filepath.Join(templateRootPath(), theme, "ads")) {
			adsDir = filepath.ToSlash(filepath.Join(theme, "ads"))
		} else {
			adsDir = filepath.ToSlash(filepath.Join(theme, "html", "ads"))
		}
	} else {
		adsDir = filepath.ToSlash(filepath.Join(theme, adsDir))
	}
	return adsDir
}

// Ads 广告位管理首页。
func (c *TemplateController) Ads(r *ghttp.Request) {
	dir := c.adsDir()
	target, _ := safeJoin(templateRootPath(), dir)
	if !isDir(target) {
		os.MkdirAll(target, 0755)
	}
	list := []g.Map{}
	if entries, err := os.ReadDir(target); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !adsExts[ext] {
				continue
			}
			ei, _ := e.Info()
			size := int64(0)
			mod := ""
			if ei != nil {
				size = ei.Size()
				mod = ei.ModTime().Format("2006-01-02 15:04:05")
			}
			list = append(list, g.Map{"Name": e.Name(), "Path": filepath.ToSlash(filepath.Join(dir, e.Name())), "Size": size, "ModTime": mod})
		}
	}
	sort.Slice(list, func(i, j int) bool { return fmt.Sprint(list[i]["Name"]) < fmt.Sprint(list[j]["Name"]) })
	RenderAdminTpl(r, "admin/template/ads.html", g.Map{
		"list":    list,
		"ads_dir": dir,
		"title":   "广告位管理",
	})
}

// AdsInfo 广告位编辑页。
func (c *TemplateController) AdsInfo(r *ghttp.Request) {
	name := r.Get("fname").String()
	if name == "" {
		name = r.Get("name").String()
	}
	dir := c.adsDir()
	content := ""
	if name != "" {
		if !safeBaseName(name) {
			r.Response.Write("参数错误")
			return
		}
		target, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, name)))
		if ok {
			if b, err := os.ReadFile(target); err == nil {
				content = string(b)
			}
		}
	}
	safeContent := strings.ReplaceAll(content, "</textarea>", "<\\/textarea>")
	RenderAdminTpl(r, "admin/template/ads_info.html", g.Map{
		"name":    name,
		"fname":   name,
		"ads_dir": dir,
		"content": safeContent,
		"title":   "广告位编辑",
	})
}

// AdsSave 保存广告位文件。
func (c *TemplateController) AdsSave(r *ghttp.Request) {
	name := strings.TrimSpace(r.Get("fname").String())
	if name == "" {
		name = strings.TrimSpace(r.Get("name").String())
	}
	content := r.Get("content").String()
	if !safeBaseName(name) || !adsExts[strings.ToLower(filepath.Ext(name))] {
		jsonErr(r, "文件名或扩展名不合法")
		return
	}
	dir := c.adsDir()
	target, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, name)))
	if !ok {
		jsonErr(r, "路径不合法")
		return
	}
	os.MkdirAll(filepath.Dir(target), 0755)
	if err := writeFile(target, content); err != nil {
		jsonErr(r, err.Error())
		return
	}
	jsonOK(r, "保存成功")
}

// AdsDel 删除广告位文件。
func (c *TemplateController) AdsDel(r *ghttp.Request) {
	name := r.Get("fname").String()
	if name == "" {
		name = r.Get("name").String()
	}
	if !safeBaseName(name) {
		jsonErr(r, "参数错误")
		return
	}
	dir := c.adsDir()
	target, ok := safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(dir, name)))
	if !ok {
		jsonErr(r, "路径不合法")
		return
	}
	if _, err := os.Stat(target); err != nil {
		jsonErr(r, "文件不存在")
		return
	}
	if err := os.Remove(target); err != nil {
		jsonErr(r, err.Error())
		return
	}
	jsonOK(r, "删除成功")
}

// Wizard 标签向导。
func (c *TemplateController) Wizard(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/template/wizard.html", g.Map{
		"title":    "标签向导",
		"now_year": time.Now().Year(),
	})
}

func jsonOK(r *ghttp.Request, msg string) {
	r.Response.WriteJson(g.Map{"code": 1, "msg": msg})
}

func jsonErr(r *ghttp.Request, msg string) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": msg})
}

var _ = fmt.Sprintf // keep fmt referenced
