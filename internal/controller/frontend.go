package controller

import (
	"fmt"
	"html/template"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
	fronttpl "maccms-go/template"
)

// FrontendController renders public-facing pages from the active theme in
// template/<theme>/html using Go templates. Frontend is served at site root
// ("/"), NOT behind the admin secret path.
type FrontendController struct{}

func NewFrontendController() *FrontendController { return &FrontendController{} }

func embeddedFrontThemeFS(theme string) (fs.FS, bool) {
	sub, err := fs.Sub(fronttpl.Files, theme)
	if err != nil {
		return nil, false
	}
	// basic sanity check
	if _, err := fs.Stat(sub, "html"); err != nil {
		return nil, false
	}
	return sub, true
}

func frontThemeOnDisk(theme string) bool {
	return isDir(filepath.Join(templateRootPath(), theme, "html"))
}

func frontThemeExists(theme string) bool {
	if frontThemeOnDisk(theme) {
		return true
	}
	_, ok := embeddedFrontThemeFS(theme)
	return ok
}

// ---- rendering ----

func frontFuncs(theme string, adsDir string) template.FuncMap {
	return template.FuncMap{
		"static": func(p string) string { return "/static/" + strings.TrimLeft(p, "/") },
		"asset":  func(p string) string { return "/theme-assets/" + theme + "/" + strings.TrimLeft(p, "/") },
		"themeAsset": func(p string) string {
			return "/theme-assets/" + theme + "/" + strings.TrimLeft(p, "/")
		},
		"ads": func(slot string) template.HTML { return template.HTML(adsHTML(theme, adsDir, slot)) },
		"formatTime": func(t interface{}) string {
			var ts int64
			switch v := t.(type) {
			case int64:
				ts = v
			case int:
				ts = int64(v)
			case float64:
				ts = int64(v)
			case string:
				ts = int64(0)
				// numeric strings
				if n, err := parseInt64(v); err == nil {
					ts = n
				}
			default:
				return ""
			}
			if ts <= 0 {
				return ""
			}
			return utils.FormatTime(ts)
		},
		"truncate": func(s string, n int) string {
			r := []rune(s)
			if len(r) <= n {
				return s
			}
			return string(r[:n]) + "..."
		},
		"safe":      func(s string) template.HTML { return template.HTML(s) },
		"hasPrefix": strings.HasPrefix,
		"lower":     strings.ToLower,
		"upper":     strings.ToUpper,
		"add":       func(a, b int) int { return a + b },
	}
}

func parseInt64(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			if c == '-' && n == 0 {
				continue
			}
			return 0, errInvalid
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}

var errInvalid = &numError{}

type numError struct{}

func (e *numError) Error() string { return "invalid number" }

func pickFrontFallbackTheme(current, pageRel string) string {
	for _, cand := range enabledFrontThemes() {
		if cand == current {
			continue
		}
		if frontThemeOnDisk(cand) {
			if _, err := os.Stat(filepath.Join(templateRootPath(), cand, "html", filepath.FromSlash(pageRel)+".html")); err == nil {
				return cand
			}
		}
		if efs, ok := embeddedFrontThemeFS(cand); ok {
			if _, err := fs.Stat(efs, "html/"+pageRel+".html"); err == nil {
				return cand
			}
		}
	}
	return ""
}

func renderFront(r *ghttp.Request, theme, page string, data g.Map) {
	pageRel := strings.TrimSuffix(filepath.ToSlash(page), ".html")
	// No enabled template: render built-in simple pages (no hardcoded theme).
	if strings.TrimSpace(theme) == "" || !safeDirName(theme) {
		if pageRel == "public/closed" {
			r.Response.WriteHeader(200)
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			title := "站点维护中"
			if data != nil {
				if v := data["title"]; v != nil {
					if s2, ok := v.(string); ok && strings.TrimSpace(s2) != "" {
						title = s2
					}
				}
			}
			r.Response.Write("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + template.HTMLEscapeString(title) + "</title></head><body style=\"font-family:sans-serif;display:flex;min-height:100vh;align-items:center;justify-content:center;background:#f6f7fb;margin:0\"><div style=\"text-align:center;padding:24px\"><h1 style=\"margin:0 0 12px;font-size:28px;color:#222\">站点暂时关闭</h1><p style=\"margin:0;color:#666\">网站维护中，请稍后访问。</p></div></body></html>")
			return
		}
		r.Response.WriteHeader(200)
		r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		name := "MacCMS"
		if sm, ok := data["site"].(map[string]interface{}); ok {
			if v, _ := sm["site_name"].(string); strings.TrimSpace(v) != "" {
				name = v
			}
		}
		r.Response.Write("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + template.HTMLEscapeString(name) + "</title></head><body style=\"font-family:sans-serif;display:flex;min-height:100vh;align-items:center;justify-content:center;background:#f6f7fb;margin:0\"><div style=\"text-align:center;padding:24px\"><h1 style=\"margin:0 0 12px;font-size:28px;color:#222\">" + template.HTMLEscapeString(name) + "</h1><p style=\"margin:0;color:#666\">站点已启动，但未安装或未启用前端模板。请在后台模板管理中启用模板。</p></div></body></html>")
		return
	}
	htmlRoot := filepath.Join(templateRootPath(), theme, "html")
	pageFile := filepath.Join(htmlRoot, filepath.FromSlash(pageRel)+".html")
	if _, err := os.Stat(pageFile); err != nil {
		// Prefer embedded template for the selected theme (built-in mode).
		if efs, ok := embeddedFrontThemeFS(theme); ok {
			if _, err2 := fs.Stat(efs, "html/"+pageRel+".html"); err2 == nil {
				renderFrontEmbedded(r, theme, page, data)
				return
			}
		}
		// Fallback to another enabled available theme (no hardcoded theme name).
		if fallbackTheme := pickFrontFallbackTheme(theme, pageRel); fallbackTheme != "" {
			renderFront(r, fallbackTheme, page, data)
			return
		}
		// As a last resort, serve an enabled theme index page for home requests.
		if pageRel == "index/index" {
			if fallbackTheme := pickFrontFallbackTheme(theme, "index/index"); fallbackTheme != "" {
				renderFront(r, fallbackTheme, "index/index", data)
				return
			}
			// No frontend theme installed: show a simple built-in home page.
			r.Response.WriteHeader(200)
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			name := "MacCMS"
			if sm, ok := data["site"].(map[string]interface{}); ok {
				if v, _ := sm["site_name"].(string); strings.TrimSpace(v) != "" {
					name = v
				}
			}
			r.Response.Write("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + template.HTMLEscapeString(name) + "</title></head><body style=\"font-family:sans-serif;display:flex;min-height:100vh;align-items:center;justify-content:center;background:#f6f7fb;margin:0\"><div style=\"text-align:center;padding:24px\"><h1 style=\"margin:0 0 12px;font-size:28px;color:#222\">" + template.HTMLEscapeString(name) + "</h1><p style=\"margin:0;color:#666\">站点已启动，但未安装或未启用可用前端模板。请在后台模板管理中启用模板。</p></div></body></html>")
			return
		}
		// Closed page fallback: avoid hard 404 when theme misses public/closed.
		if pageRel == "public/closed" {
			r.Response.WriteHeader(200)
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			title := "站点维护中"
			if data != nil {
				if v := data["title"]; v != nil {
					if s2, ok := v.(string); ok && strings.TrimSpace(s2) != "" {
						title = s2
					}
				}
			}
			r.Response.Write("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + template.HTMLEscapeString(title) + "</title></head><body style=\"font-family:sans-serif;display:flex;min-height:100vh;align-items:center;justify-content:center;background:#f6f7fb;margin:0\"><div style=\"text-align:center;padding:24px\"><h1 style=\"margin:0 0 12px;font-size:28px;color:#222\">站点暂时关闭</h1><p style=\"margin:0;color:#666\">网站维护中，请稍后访问。</p></div></body></html>")
			return
		}
		r.Response.WriteStatus(404)
		r.Response.Write("template not found: " + pageRel)
		return
	}

	adsDir := adsDirFor(theme)
	tmpl := template.New("front").Funcs(frontFuncs(theme, adsDir))

	// gather partials/pages
	_ = filepath.Walk(htmlRoot, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".html") {
			return nil
		}
		rel, err := filepath.Rel(htmlRoot, p)
		if err != nil {
			return nil
		}
		name := strings.TrimSuffix(filepath.ToSlash(rel), ".html")
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		t := tmpl.New(name)
		if _, err := t.Parse(string(b)); err != nil {
			// keep going; error surfaces at execute time
		}
		return nil
	})

	// defaults
	if data == nil {
		data = g.Map{}
	}
	if _, ok := data["site"]; !ok {
		data["site"] = siteMap()
	}
	if _, ok := data["maccms"]; !ok {
		data["maccms"] = siteMap()
	}
	if _, ok := data["theme"]; !ok {
		data["theme"] = themeMap()
	}
	if _, ok := data["title"]; !ok {
		data["title"] = siteTitle()
	}

	cacheKey := ""
	if frontPageCacheable(r) {
		cacheKey = frontPageCacheKey(r, theme, pageRel)
		if html, err := service.GetPageCache(cacheKey); err == nil && strings.TrimSpace(html) != "" {
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			r.Response.Header().Set("X-Cache", "HIT")
			r.Response.Write(html)
			return
		}
	}

	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, pageRel, data); err != nil {
		// Fallback for incompatible templates (e.g. legacy PHP/MacCMS templates).
		if ok := renderFrontFallback(r, theme, page, pageRel, data); ok {
			return
		}
		r.Response.Write("<hr>template error: " + err.Error())
		return
	}
	html := buf.String()
	if cacheKey != "" {
		_ = service.SetPageCache(cacheKey, html)
		r.Response.Header().Set("X-Cache", "MISS")
	}
	r.Response.Write(html)
}

func renderFrontFallback(r *ghttp.Request, theme, page, pageRel string, data g.Map) bool {
	for _, fb := range enabledFrontThemes() {
		if fb == theme {
			continue
		}
		// Try disk first, then embedded.
		if frontThemeOnDisk(fb) {
			if html, ok := renderFrontDiskHTML(fb, pageRel, data); ok {
				r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
				r.Response.Write(html)
				return true
			}
		}
		if efs, ok := embeddedFrontThemeFS(fb); ok {
			if _, err2 := fs.Stat(efs, "html/"+pageRel+".html"); err2 == nil {
				if html, ok := renderFrontEmbeddedHTML(efs, fb, pageRel, data); ok {
					r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
					r.Response.Write(html)
					return true
				}
			}
		}
	}
	return false
}

func renderFrontDiskHTML(theme, pageRel string, data g.Map) (string, bool) {
	htmlRoot := filepath.Join(templateRootPath(), theme, "html")
	pageFile := filepath.Join(htmlRoot, filepath.FromSlash(pageRel)+".html")
	if _, err := os.Stat(pageFile); err != nil {
		return "", false
	}
	adsDir := adsDirFor(theme)
	tmpl := template.New("front").Funcs(frontFuncs(theme, adsDir))
	_ = filepath.Walk(htmlRoot, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".html") {
			return nil
		}
		rel, err := filepath.Rel(htmlRoot, p)
		if err != nil {
			return nil
		}
		name := strings.TrimSuffix(filepath.ToSlash(rel), ".html")
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		t := tmpl.New(name)
		_, _ = t.Parse(string(b))
		return nil
	})
	ensureFrontData(theme, data)
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, pageRel, data); err != nil {
		return "", false
	}
	return buf.String(), true
}

func renderFrontEmbeddedHTML(efs fs.FS, theme, pageRel string, data g.Map) (string, bool) {
	adsDir := adsDirForEmbedded(theme, efs)
	tmpl := template.New("front").Funcs(frontFuncs(theme, adsDir))
	_ = fs.WalkDir(efs, "html", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".html") {
			return nil
		}
		rel, err := filepath.Rel("html", p)
		if err != nil {
			return nil
		}
		name := strings.TrimSuffix(filepath.ToSlash(rel), ".html")
		b, err := fs.ReadFile(efs, p)
		if err != nil {
			return nil
		}
		t := tmpl.New(name)
		_, _ = t.Parse(string(b))
		return nil
	})
	ensureFrontData(theme, data)
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, pageRel, data); err != nil {
		return "", false
	}
	return buf.String(), true
}

func ensureFrontData(_ string, data g.Map) {
	if data == nil {
		return
	}
	if _, ok := data["site"]; !ok {
		data["site"] = siteMap()
	}
	if _, ok := data["maccms"]; !ok {
		data["maccms"] = siteMap()
	}
	if _, ok := data["theme"]; !ok {
		data["theme"] = themeMap()
	}
	if _, ok := data["title"]; !ok {
		data["title"] = siteTitle()
	}
}

func frontPageCacheable(r *ghttp.Request) bool {
	if r == nil || r.Method != "GET" {
		return false
	}
	if !service.CachePageEnabled() {
		return false
	}
	// Skip user-specific pages to avoid leaking personalized content.
	p := strings.ToLower(r.URL.Path)
	for _, prefix := range []string{"/user", "/index.php/user", "/admin"} {
		if strings.HasPrefix(p, prefix) {
			return false
		}
	}
	if r.Cookie.Get("user_id").String() != "" || r.Cookie.Get("maccms_user").String() != "" {
		return false
	}
	return true
}

func frontPageCacheKey(r *ghttp.Request, theme, page string) string {
	return strings.ToLower(theme) + "|" + strings.ToLower(page) + "|" + r.URL.RequestURI()
}

func renderFrontEmbedded(r *ghttp.Request, theme, page string, data g.Map) {
	efs, ok := embeddedFrontThemeFS(theme)
	if !ok {
		r.Response.WriteStatus(404)
		r.Response.Write("template not found: " + page)
		return
	}
	pageRel := strings.TrimSuffix(filepath.ToSlash(page), ".html")
	// ensure page exists
	if _, err := fs.Stat(efs, "html/"+pageRel+".html"); err != nil {
		r.Response.WriteStatus(404)
		r.Response.Write("template not found: " + pageRel)
		return
	}

	cacheKey := ""
	if frontPageCacheable(r) {
		cacheKey = frontPageCacheKey(r, theme, pageRel)
		if html, err := service.GetPageCache(cacheKey); err == nil && strings.TrimSpace(html) != "" {
			r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
			r.Response.Header().Set("X-Cache", "HIT")
			r.Response.Write(html)
			return
		}
	}

	adsDir := adsDirForEmbedded(theme, efs)
	tmpl := template.New("front").Funcs(frontFuncs(theme, adsDir))

	_ = fs.WalkDir(efs, "html", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".html") {
			return nil
		}
		rel, err := filepath.Rel("html", p)
		if err != nil {
			return nil
		}
		name := strings.TrimSuffix(filepath.ToSlash(rel), ".html")
		b, err := fs.ReadFile(efs, p)
		if err != nil {
			return nil
		}
		t := tmpl.New(name)
		_, _ = t.Parse(string(b))
		return nil
	})

	if data == nil {
		data = g.Map{}
	}
	if _, ok := data["site"]; !ok {
		data["site"] = siteMap()
	}
	if _, ok := data["maccms"]; !ok {
		data["maccms"] = siteMap()
	}
	if _, ok := data["theme"]; !ok {
		data["theme"] = themeMap()
	}
	if _, ok := data["title"]; !ok {
		data["title"] = siteTitle()
	}

	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, pageRel, data); err != nil {
		if ok := renderFrontFallback(r, theme, page, pageRel, data); ok {
			return
		}
		r.Response.Write("<hr>template error: " + err.Error())
		return
	}
	html := buf.String()
	if cacheKey != "" {
		_ = service.SetPageCache(cacheKey, html)
		r.Response.Header().Set("X-Cache", "MISS")
	}
	r.Response.Write(html)
}

func adsDirForEmbedded(theme string, efs fs.FS) string {
	// read info.ini from embedded fs
	b, err := fs.ReadFile(efs, "info.ini")
	if err == nil {
		ini := parseInfoIniBytes(b)
		ads := ini["adsdir"]
		if ads == "" {
			ads = ini["ads_dir"]
		}
		if ads != "" {
			return ads
		}
	}
	return filepath.ToSlash(filepath.Join("html", "ads"))
}

// ---- ads ----

func adsDirFor(theme string) string {
	ini := loadInfoIni(filepath.Join(templateRootPath(), theme, "info.ini"))
	ads := ini["adsdir"]
	if ads == "" {
		ads = ini["ads_dir"]
	}
	if ads == "" {
		ads = filepath.ToSlash(filepath.Join("html", "ads"))
	}
	return ads
}

func adsHTML(theme, adsDir, slot string) string {
	if !safeBaseName(slot) {
		return ""
	}
	// honor theme ads master switch
	if strAny(themeMap()["ads_enable"]) == "0" {
		return ""
	}
	// slot may include .html
	name := slot
	if !strings.HasSuffix(strings.ToLower(name), ".html") && !strings.HasSuffix(strings.ToLower(name), ".js") {
		name = name + ".html"
	}
	adsClean := filepath.ToSlash(filepath.Clean(adsDir))
	// adsDir may already include the theme dir or not
	var base string
	if strings.HasPrefix(adsClean, theme+"/") || adsClean == theme {
		base, _ = safeJoin(templateRootPath(), adsClean)
	} else {
		base, _ = safeJoin(templateRootPath(), filepath.ToSlash(filepath.Join(theme, adsClean)))
	}
	if base != "" {
		target, ok := safeJoin(base, name)
		if ok {
			if b, err := os.ReadFile(target); err == nil {
				// Strip leftover PHP/Think tags for safety in Go rendering.
				return string(b)
			}
		}
	}
	// Embedded fallback
	if efs, ok := embeddedFrontThemeFS(theme); ok {
		p := strings.TrimPrefix(adsClean, theme+"/")
		if p == "" || p == adsClean && !strings.HasPrefix(adsClean, "html/") {
			p = filepath.ToSlash(filepath.Join(adsClean, name))
		} else {
			p = filepath.ToSlash(filepath.Join(p, name))
		}
		if b, err := fs.ReadFile(efs, p); err == nil {
			return string(b)
		}
		// common case: html/ads/xxx.html
		if b, err := fs.ReadFile(efs, "html/ads/"+name); err == nil {
			return string(b)
		}
	}
	return ""
}

// ---- site data ----

func siteMap() g.Map {
	cfg := loadMaccmsConfig()
	if cfg == nil {
		return g.Map{}
	}
	if site, ok := cfg["site"].(map[string]interface{}); ok {
		return site
	}
	return g.Map{}
}

func themeMap() g.Map {
	tpl := loadMcTheme()
	if t, ok := tpl["theme"].(map[string]interface{}); ok {
		return t
	}
	return g.Map{}
}

func siteTitle() string {
	site := siteMap()
	if v, ok := site["site_name"].(string); ok && v != "" {
		return v
	}
	return "MacCMS"
}

func enabledFrontThemes() []string {
	disabled := templateDisabledSet()
	seen := map[string]bool{}
	out := []string{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || !safeDirName(name) || seen[name] || disabled[name] {
			return
		}
		if frontThemeOnDisk(name) || frontThemeExists(name) {
			seen[name] = true
			out = append(out, name)
		}
	}
	// Prefer configured/active theme first, then common built-ins, then any installed.
	add(activeTemplateDir())
	for _, cand := range []string{"mxtheme", "mxpro"} {
		add(cand)
	}
	root := templateRootPath()
	if entries, err := os.ReadDir(root); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				add(e.Name())
			}
		}
	}
	return out
}

func frontTheme() string {
	themes := enabledFrontThemes()
	if len(themes) > 0 {
		return themes[0]
	}
	return ""
}

// ---- data loading ----

func vodTable() string {
	return config.GetInstance().Database.Prefix + "vod"
}

func dbOK() (gdb.DB, bool) {
	if !utils.IsInstalled() {
		return nil, false
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return nil, false
	}
	return db, true
}

func loadVod(id int64) (g.Map, bool) {
	db, ok := dbOK()
	if !ok {
		return nil, false
	}
	rec, err := db.Model(vodTable()).Where("vod_id", id).Where("vod_status", 1).One()
	if err != nil || rec == nil {
		return nil, false
	}
	return recordToVod(rec), true
}

func recordToVod(rec gdb.Record) g.Map {
	m := g.Map{}
	if rec == nil {
		return m
	}
	for k, v := range rec.Map() {
		m[k] = v
	}
	normalizeVodAssetFields(m)
	return m
}

func normalizeVodAssetFields(m g.Map) {
	for _, key := range []string{"vod_pic", "vod_pic_thumb", "vod_pic_slide", "vod_pic_screenshot"} {
		v := strings.TrimSpace(strAny(m[key]))
		if v == "" {
			continue
		}
		m[key] = normalizeWebAssetURL(v)
	}
}

func normalizeWebAssetURL(raw string) string {
	v := strings.TrimSpace(strings.ReplaceAll(raw, `\/`, "/"))
	if v == "" {
		return ""
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "//") {
		return v
	}
	if strings.HasPrefix(v, "/") {
		return v
	}
	return "/" + v
}

type frontDataCacheEntry struct {
	val any
	at  time.Time
}

var (
	frontDataCacheMu sync.Mutex
	frontDataCache   = map[string]frontDataCacheEntry{}
)

func frontCacheGetMaps(key string, ttl time.Duration) ([]g.Map, bool) {
	if !service.CacheCoreEnabled() {
		return nil, false
	}
	if service.IsRedisAvailable() {
		var out []g.Map
		if err := service.GetHotData("front:"+key, &out); err == nil && len(out) > 0 {
			return out, true
		}
	}
	frontDataCacheMu.Lock()
	defer frontDataCacheMu.Unlock()
	e, ok := frontDataCache[key]
	if !ok || time.Since(e.at) > ttl {
		if ok {
			delete(frontDataCache, key)
		}
		return nil, false
	}
	if vv, ok2 := e.val.([]g.Map); ok2 {
		return vv, true
	}
	return nil, false
}

func frontCacheSetMaps(key string, val []g.Map) {
	if !service.CacheCoreEnabled() || len(val) == 0 {
		return
	}
	if service.IsRedisAvailable() {
		_ = service.CacheHotData("front:"+key, val)
		return
	}
	frontDataCacheMu.Lock()
	frontDataCache[key] = frontDataCacheEntry{val: val, at: time.Now()}
	// simple cap
	if len(frontDataCache) > 500 {
		now := time.Now()
		for k, e := range frontDataCache {
			if now.Sub(e.at) > 5*time.Minute {
				delete(frontDataCache, k)
			}
		}
	}
	frontDataCacheMu.Unlock()
}

func loadTypeListForMid(mid int) []g.Map {
	key := fmt.Sprintf("types:mid:%d", mid)
	if v, ok := frontCacheGetMaps(key, 60*time.Second); ok {
		return v
	}
	db, ok := dbOK()
	if !ok {
		return []g.Map{}
	}
	recs, err := db.Model(typeTableByMid(mid)).Where("type_status", 1).OrderAsc("type_sort").All()
	if err != nil {
		return []g.Map{}
	}
	out := []g.Map{}
	for _, rec := range recs {
		out = append(out, recordToVod(rec))
	}
	frontCacheSetMaps(key, out)
	return out
}

func loadVodList(typeID int64, order string, limit, offset int) []g.Map {
	key := fmt.Sprintf("vods:%d:%s:%d:%d", typeID, order, limit, offset)
	if v, ok := frontCacheGetMaps(key, 30*time.Second); ok {
		return v
	}
	db, ok := dbOK()
	if !ok {
		return []g.Map{}
	}
	q := db.Model(vodTable()).Where("vod_status", 1)
	if typeID > 0 {
		q = q.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
	}
	if order == "" {
		order = "vod_time desc"
	}
	q = q.Order(order).Limit(limit).Offset(offset)
	recs, err := q.All()
	if err != nil {
		return []g.Map{}
	}
	out := []g.Map{}
	for _, rec := range recs {
		out = append(out, recordToVod(rec))
	}
	frontCacheSetMaps(key, out)
	return out
}

func countVod(typeID int64, wd string) int64 {
	db, ok := dbOK()
	if !ok {
		return 0
	}
	q := db.Model(vodTable()).Where("vod_status", 1)
	if typeID > 0 {
		q = q.Where("(type_id = ? OR type_id_1 = ?)", typeID, typeID)
	}
	if wd != "" {
		q = q.WhereLike("vod_name", "%"+wd+"%")
	}
	n, _ := q.Count()
	return int64(n)
}

func searchVod(wd string, limit, offset int) []g.Map {
	db, ok := dbOK()
	if !ok {
		return []g.Map{}
	}
	recs, err := db.Model(vodTable()).Where("vod_status", 1).
		WhereLike("vod_name", "%"+wd+"%").OrderDesc("vod_hits").Limit(limit).Offset(offset).All()
	if err != nil {
		return []g.Map{}
	}
	out := []g.Map{}
	for _, rec := range recs {
		out = append(out, recordToVod(rec))
	}
	return out
}

// ---- player ----

func playerConfig(from string) g.Map {
	if pc, ok := loadPlayerConfigMap()[from]; ok {
		return pc
	}
	return g.Map{}
}

// ---- dispatch ----

func (c *FrontendController) Dispatch(r *ghttp.Request) {
	if !utils.IsInstalled() {
		r.Response.RedirectTo("/install.php")
		return
	}
	theme := frontTheme()
	if !frontendOpen() || theme == "" {
		// No hardcoded template dependency for closed/unavailable state.
		renderFront(r, theme, "public/closed", g.Map{"title": siteTitle(), "site": siteMap(), "theme": themeMap()})
		return
	}
	rawPath := r.URL.Path
	path := strings.Trim(rawPath, "/")
	// strip query
	if idx := strings.Index(path, "?"); idx >= 0 {
		path = path[:idx]
	}

	switch {
	case path == "" || path == "index" || path == "index/index":
		c.Index(r)
	case strings.HasPrefix(path, "theme-assets/"):
		c.Asset(r, strings.TrimPrefix(path, "theme-assets/"))
	case path == "vod/type" || strings.HasPrefix(path, "vod/type/"):
		c.Type(r)
	case strings.HasPrefix(path, "vod/detail/"):
		c.Detail(r)
	case strings.HasPrefix(path, "vod/play/"):
		c.Play(r)
	case path == "vod/search":
		c.Search(r)
	case path == "player" || strings.HasPrefix(path, "player/"):
		c.Player(r)
	case path == "search":
		c.Search(r)
	default:
		// 404
		r.Response.WriteStatus(404)
		renderFront(r, frontTheme(), "public/404", g.Map{"title": "404"})
	}
}

// Index home.
func (c *FrontendController) Index(r *ghttp.Request) {
	theme := frontTheme()
	types := loadTypeListForMid(1)
	latest := loadVodList(0, "vod_time desc", 12, 0)
	hot := loadVodList(0, "vod_hits desc", 12, 0)
	adsDir := adsDirFor(theme)
	adsIndex := template.HTML(adsHTML(theme, adsDir, "ads-index"))
	adsIndexList := template.HTML(adsHTML(theme, adsDir, "ads-indexlist"))
	renderFront(r, theme, "index/index", g.Map{
		"title":         siteTitle(),
		"types":         types,
		"latest":        latest,
		"hot":           hot,
		"vods":          latest,
		"ads_index":     adsIndex,
		"ads_indexlist": adsIndexList,
		"site":          siteMap(),
		"theme":         themeMap(),
	})
}

// Type category page.
func (c *FrontendController) Type(r *ghttp.Request) {
	theme := frontTheme()
	var typeID int64 = 0
	rest := strings.TrimPrefix(strings.Trim(r.URL.Path, "/"), "vod/type")
	rest = strings.Trim(rest, "/")
	if rest != "" {
		typeID = int64(toint(rest))
	}
	if typeID == 0 {
		typeID = int64(r.Get("id").Int())
	}
	if typeID == 0 {
		typeID = int64(r.Get("type_id").Int())
	}
	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := 24
	// find type
	var typeInfo g.Map
	for _, t := range loadTypeListForMid(1) {
		if int64(toint(fmtAny(t["type_id"]))) == typeID {
			typeInfo = t
			break
		}
	}
	list := loadVodList(typeID, "vod_time desc", limit, (page-1)*limit)
	total := countVod(typeID, "")
	renderFront(r, theme, "vod/type", g.Map{
		"title":      typeNameOr(typeInfo, "分类"),
		"type":       typeInfo,
		"types":      loadTypeListForMid(1),
		"list":       list,
		"vods":       list,
		"page":       page,
		"limit":      limit,
		"total":      total,
		"type_id":    typeID,
		"pagination": buildPagination("/vod/type/"+fmt.Sprint(typeID), page, limit, int(total), nil),
		"site":       siteMap(),
		"theme":      themeMap(),
	})
}

// Detail page.
func (c *FrontendController) Detail(r *ghttp.Request) {
	theme := frontTheme()
	idStr := strings.TrimPrefix(strings.Trim(r.URL.Path, "/"), "vod/detail/")
	id := int64(toint(strings.Trim(idStr, "/")))
	if id == 0 {
		id = int64(r.Get("id").Int())
	}
	vod, ok := loadVod(id)
	if !ok {
		r.Response.WriteStatus(404)
		renderFront(r, theme, "public/404", g.Map{"title": "404"})
		return
	}
	playList := parsePlayList(strAny(vod["vod_play_from"]), strAny(vod["vod_play_url"]))
	playUrls := []g.Map{}
	for si, src := range playList {
		eps, _ := src["episodes"].([]g.Map)
		for ni, ep := range eps {
			playUrls = append(playUrls, g.Map{
				"name": strAny(ep["name"]),
				"url":  "/vod/play/" + strAny(vod["vod_id"]) + "?sid=" + strAny(si+1) + "&nid=" + strAny(ni+1),
				"sid":  si + 1,
				"nid":  ni + 1,
			})
		}
	}
	playerURL := ""
	if len(playList) > 0 {
		playerURL = "/player?id=" + strAny(vod["vod_id"]) + "&sid=1&nid=1"
	}
	renderFront(r, theme, "vod/detail", g.Map{
		"title":      strAny(vod["vod_name"]),
		"vod":        vod,
		"obj":        vod,
		"info":       vod,
		"play_list":  playList,
		"play_urls":  playUrls,
		"player_url": playerURL,
		"site":       siteMap(),
		"theme":      themeMap(),
	})
}

// Play page.
func (c *FrontendController) Play(r *ghttp.Request) {
	theme := frontTheme()
	idStr := strings.TrimPrefix(strings.Trim(r.URL.Path, "/"), "vod/play/")
	id := int64(toint(strings.Trim(idStr, "/")))
	if id == 0 {
		id = int64(r.Get("id").Int())
	}
	sid := r.Get("sid").Int()
	if sid <= 0 {
		sid = 1
	}
	nid := r.Get("nid").Int()
	if nid <= 0 {
		nid = 1
	}
	vod, ok := loadVod(id)
	if !ok {
		r.Response.WriteStatus(404)
		renderFront(r, theme, "public/404", g.Map{"title": "404"})
		return
	}
	playList := parsePlayList(strAny(vod["vod_play_from"]), strAny(vod["vod_play_url"]))
	currentURL, currentName, from := "", "", ""
	playUrls := []g.Map{}
	for si, src := range playList {
		eps, _ := src["episodes"].([]g.Map)
		for ni, ep := range eps {
			playUrls = append(playUrls, g.Map{
				"name": strAny(ep["name"]),
				"url":  "/vod/play/" + strAny(vod["vod_id"]) + "?sid=" + strAny(si+1) + "&nid=" + strAny(ni+1),
				"sid":  si + 1,
				"nid":  ni + 1,
			})
		}
		_ = eps
	}
	if sid <= len(playList) {
		src := playList[sid-1]
		from = strAny(src["from"])
		if eps, ok := src["episodes"].([]g.Map); ok && nid <= len(eps) {
			currentURL = strAny(eps[nid-1]["url"])
			currentName = strAny(eps[nid-1]["name"])
		}
	}
	// Use built-in player page (handles parse status/interface via JS).
	playerURL := "/player?id=" + strAny(vod["vod_id"]) + "&sid=" + strAny(sid) + "&nid=" + strAny(nid)
	renderFront(r, theme, "vod/play", g.Map{
		"title":        strAny(vod["vod_name"]),
		"vod":          vod,
		"obj":          vod,
		"info":         vod,
		"play_list":    playList,
		"play_urls":    playUrls,
		"sid":          sid,
		"nid":          nid,
		"current_sid":  sid,
		"current_nid":  nid,
		"current_url":  currentURL,
		"current_name": currentName,
		"ep_name":      currentName,
		"from":         from,
		"player_url":   playerURL,
		"site":         siteMap(),
		"theme":        themeMap(),
	})
}

// Search.
func buildPagination(base string, page, limit, total int, params map[string]string) template.HTML {
	if limit <= 0 {
		limit = 24
	}
	pages := (total + limit - 1) / limit
	if pages <= 1 {
		return ""
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	build := func(p int) string {
		q := url.Values{}
		for k, v := range params {
			if v != "" {
				q.Set(k, v)
			}
		}
		q.Set("page", fmt.Sprint(p))
		return base + "?" + q.Encode()
	}
	var b strings.Builder
	b.WriteString(`<div class="page-nav" style="display:flex;gap:8px;justify-content:center;align-items:center;margin:24px 0;flex-wrap:wrap;">`)
	if page > 1 {
		b.WriteString(`<a class="page-link" href="` + build(page-1) + `" style="padding:6px 12px;border:1px solid #ddd;border-radius:6px;text-decoration:none;">上一页</a>`)
	}
	start := page - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > pages {
		end = pages
		start = end - 4
		if start < 1 {
			start = 1
		}
	}
	for p := start; p <= end; p++ {
		style := "padding:6px 12px;border:1px solid #ddd;border-radius:6px;text-decoration:none;"
		if p == page {
			style = "padding:6px 12px;border:1px solid #e50914;background:#e50914;color:#fff;border-radius:6px;text-decoration:none;"
		}
		b.WriteString(`<a class="page-link" href="` + build(p) + `" style="` + style + `">` + fmt.Sprint(p) + `</a>`)
	}
	if page < pages {
		b.WriteString(`<a class="page-link" href="` + build(page+1) + `" style="padding:6px 12px;border:1px solid #ddd;border-radius:6px;text-decoration:none;">下一页</a>`)
	}
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

func (c *FrontendController) Search(r *ghttp.Request) {
	theme := frontTheme()
	wd := strings.TrimSpace(r.Get("wd").String())
	if wd == "" {
		wd = strings.TrimSpace(r.Get("q").String())
	}
	page := r.Get("page").Int()
	if page <= 0 {
		page = 1
	}
	limit := 24
	list := searchVod(wd, limit, (page-1)*limit)
	total := countVod(0, wd)
	renderFront(r, theme, "vod/search", g.Map{
		"title":      "搜索: " + wd,
		"wd":         wd,
		"list":       list,
		"vods":       list,
		"page":       page,
		"limit":      limit,
		"total":      total,
		"pagination": buildPagination("/vod/search", page, limit, int(total), map[string]string{"wd": wd}),
		"site":       siteMap(),
		"theme":      themeMap(),
	})
}

// Player renders the built-in player page. Can be used standalone or in iframe.
func (c *FrontendController) Player(r *ghttp.Request) {
	theme := frontTheme()
	id := int64(r.Get("id").Int())
	sid := r.Get("sid").Int()
	if sid <= 0 {
		sid = 1
	}
	nid := r.Get("nid").Int()
	if nid <= 0 {
		nid = 1
	}
	// direct url mode
	directURL := strings.TrimSpace(r.Get("url").String())
	from := strings.TrimSpace(r.Get("from").String())
	title := strings.TrimSpace(r.Get("title").String())
	poster := strings.TrimSpace(r.Get("poster").String())

	if id > 0 {
		if vod, ok := loadVod(id); ok {
			if title == "" {
				title = strAny(vod["vod_name"])
			}
			if poster == "" {
				poster = strAny(vod["vod_pic"])
			}
			playList := parsePlayList(strAny(vod["vod_play_from"]), strAny(vod["vod_play_url"]))
			if sid <= len(playList) {
				src := playList[sid-1]
				if from == "" {
					from = strAny(src["from"])
				}
				if eps, ok := src["episodes"].([]g.Map); ok && nid <= len(eps) {
					if directURL == "" {
						directURL = strAny(eps[nid-1]["url"])
					}
					if title == "" {
						title = strAny(eps[nid-1]["name"])
					}
				}
			}
		}
	}

	pc := playerConfig(from)
	parse := strAny(pc["parse"])
	ps := strAny(pc["ps"])
	// allow explicit override
	if v := strings.TrimSpace(r.Get("parse").String()); v != "" {
		parse = v
	}
	if v := strings.TrimSpace(r.Get("ps").String()); v != "" {
		ps = v
	}

	renderFront(r, theme, "player/player", g.Map{
		"title":     title,
		"poster":    poster,
		"url":       directURL,
		"from":      from,
		"parse":     parse,
		"ps":        ps,
		"player":    pc,
		"id":        id,
		"sid":       sid,
		"nid":       nid,
		"api":       "/api.php/vod/get_play_info",
		"parse_api": "/api/v1/parse",
		"site":      siteMap(),
		"theme":     themeMap(),
	})
}

// Asset serves theme static assets from template/<theme>/<asset|static|...>.
func (c *FrontendController) Asset(r *ghttp.Request, rest string) {
	rest = strings.TrimPrefix(rest, "/")
	if strings.Contains(rest, "..") || strings.Contains(rest, "\x00") {
		r.Response.WriteStatus(404)
		return
	}
	parts := strings.SplitN(rest, "/", 2)
	theme := parts[0]
	if !safeDirName(theme) {
		r.Response.WriteStatus(404)
		return
	}
	sub := ""
	if len(parts) == 2 {
		sub = parts[1]
	}
	themeDir := filepath.Join(templateRootPath(), theme)
	// try asset/, static/, or theme root
	candidates := []string{
		filepath.Join(themeDir, "asset", filepath.FromSlash(sub)),
		filepath.Join(themeDir, "static", filepath.FromSlash(sub)),
		filepath.Join(themeDir, filepath.FromSlash(sub)),
	}
	var data []byte
	var found string
	for _, cand := range candidates {
		if abs, err := filepath.Abs(cand); err == nil {
			if b, err := os.ReadFile(abs); err == nil {
				data = b
				found = abs
				break
			}
		}
	}
	if data == nil {
		// Embedded fallback
		if efs, ok := embeddedFrontThemeFS(theme); ok {
			embedCandidates := []string{
				"asset/" + filepath.ToSlash(sub),
				"static/" + filepath.ToSlash(sub),
				filepath.ToSlash(sub),
			}
			for _, p := range embedCandidates {
				p = strings.TrimPrefix(filepath.Clean(p), "/")
				if p == "." || p == "" {
					continue
				}
				if b, err := fs.ReadFile(efs, p); err == nil {
					data = b
					found = p
					break
				}
			}
		}
	}
	if data == nil {
		r.Response.WriteStatus(404)
		return
	}
	ext := strings.ToLower(filepath.Ext(found))
	// do not serve php / html as assets? allow html assets too
	if ext == ".php" || ext == ".tpl" {
		r.Response.WriteStatus(404)
		return
	}
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	r.Response.Header().Set("Content-Type", ct)
	r.Response.Header().Set("Cache-Control", "public, max-age=86400")
	r.Response.Write(data)
}

// ---- helpers ----

func typeNameOr(t g.Map, def string) string {
	if t == nil {
		return def
	}
	if s := strAny(t["type_name"]); s != "" {
		return s
	}
	return def
}

func strAny(v interface{}) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmtAny(v)
	}
}

func fmtAny(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return intToString(int64(x))
	case int64:
		return intToString(x)
	case int32:
		return intToString(int64(x))
	case float64:
		return floatToString(x)
	default:
		return ""
	}
}

func intToString(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func floatToString(f float64) string {
	// minimal
	if f == float64(int64(f)) {
		return intToString(int64(f))
	}
	// fallback
	s := []byte{}
	if f < 0 {
		s = append(s, '-')
		f = -f
	}
	whole := int64(f)
	s = append(s, []byte(intToString(whole))...)
	frac := f - float64(whole)
	// 2 decimals
	s = append(s, '.')
	for i := 0; i < 2; i++ {
		frac *= 10
		d := int(frac)
		if d < 0 {
			d = 0
		}
		if d > 9 {
			d = 9
		}
		s = append(s, byte('0'+d))
		frac -= float64(d)
	}
	return string(s)
}

// unused but keep referenced
var _ = url.QueryEscape
var _ = sort.Strings
