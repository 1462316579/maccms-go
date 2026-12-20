package controller

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/redis/go-redis/v9"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/i18n"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
	fronttpl "maccms-go/template"
)

// ------- maccms_config.json cache with hot-reload invalidation ------------
// loadMaccmsConfig is called from every admin page render (many times per
// request), so we cache the computed g.Map result and invalidate it only when
// the HotUpdate manager observes a file change.
var (
	maccmsConfigCacheMu sync.RWMutex
	maccmsConfigCache   g.Map
	maccmsConfigModTime time.Time
)

// ResetMaccmsConfigCache drops the cached maccms_config result so the next
// render reads fresh content from disk. Called by the HotUpdate watcher.
func ResetMaccmsConfigCache() {
	maccmsConfigCacheMu.Lock()
	defer maccmsConfigCacheMu.Unlock()
	maccmsConfigCache = nil
	maccmsConfigModTime = time.Time{}
}

type AdminController struct{}

func NewAdminController() *AdminController {
	return &AdminController{}
}

// localAdminAccount is a PHP-compatible administrator record from {prefix}admin.
// admin_id = 1 is the super administrator and bypasses permission checks.
type localAdminAccount struct {
	ID            int64
	Name          string
	Password      string
	Auth          string
	Random        string
	LoginTime     int64
	LoginIP       int64
	LoginNum      int64
	LastLoginTime int64
	LastLoginIP   int64
}

// adminIPToLong matches PHP's mac_get_ip_long(): IPv4 stored as unsigned int.
func adminIPToLong(ip string) int64 {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return 0
	}
	v4 := parsed.To4()
	if v4 == nil {
		return 0
	}
	return int64(binary.BigEndian.Uint32(v4))
}

// adminLongToIP renders the PHP-style integer IP for display in templates.
func adminLongToIP(value interface{}) string {
	n := gconv.Int64(value)
	if n <= 0 || n > 4294967295 {
		return ""
	}
	return net.IPv4(byte(n>>24), byte(n>>16), byte(n>>8), byte(n)).String()
}

// verifyLocalAdmin validates credentials against the local admin table using
// the same password verifier as PHP (bcrypt with legacy md5/plain fallback).
func verifyLocalAdmin(username, password string) (*localAdminAccount, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, fmt.Errorf("账号或密码错误")
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return nil, fmt.Errorf("数据库连接失败")
	}
	cfg := config.GetInstance()
	row, err := db.Model(cfg.Database.Prefix+"admin").
		Where("admin_name", username).
		Where("admin_status", 1).
		One()
	if err != nil {
		return nil, fmt.Errorf("查询管理员失败")
	}
	if row == nil {
		return nil, fmt.Errorf("账号或密码错误")
	}
	stored := gconv.String(row["admin_pwd"])
	if !utils.VerifyPassword(password, stored) {
		return nil, fmt.Errorf("账号或密码错误")
	}
	return &localAdminAccount{
		ID:            gconv.Int64(row["admin_id"]),
		Name:          gconv.String(row["admin_name"]),
		Password:      stored,
		Auth:          gconv.String(row["admin_auth"]),
		Random:        gconv.String(row["admin_random"]),
		LoginTime:     gconv.Int64(row["admin_login_time"]),
		LoginIP:       gconv.Int64(row["admin_login_ip"]),
		LoginNum:      gconv.Int64(row["admin_login_num"]),
		LastLoginTime: gconv.Int64(row["admin_last_login_time"]),
		LastLoginIP:   gconv.Int64(row["admin_last_login_ip"]),
	}, nil
}

func (c *AdminController) Login(r *ghttp.Request) {
	adminLoginVerify := config.GetInstance().App.AdminLoginVerify
	if adminLoginVerify == "" {
		adminLoginVerify = "1"
	}
	verifyCaptcha := adminLoginVerify != "0"
	loginCfg := loadMaccmsConfig()
	if loginCfg == nil {
		loginCfg = g.Map{}
	}
	appCfg, _ := loginCfg["app"].(map[string]interface{})
	if appCfg == nil {
		appCfg = map[string]interface{}{}
	}
	appCfg["admin_login_verify"] = adminLoginVerify
	loginCfg["app"] = appCfg
	if r.Method == "POST" {
		username := r.Get("admin_name").String()
		password := r.Get("admin_pwd").String()

		if username == "" || password == "" {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名或密码不能为空", "refresh_captcha": verifyCaptcha})
			return
		}

		// Captcha verification
		if verifyCaptcha && !VerifyCaptcha(r, r.Get("verify").String()) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "验证码错误", "refresh_captcha": true})
			return
		}

		admin, err := verifyLocalAdmin(username, password)
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error(), "refresh_captcha": verifyCaptcha})
			return
		}

		clientIP := r.GetClientIp()
		now := time.Now().Unix()
		randomStr := utils.GenRandomString(32)
		update := g.Map{
			"admin_random":          randomStr,
			"admin_login_time":      now,
			"admin_login_ip":        adminIPToLong(clientIP),
			"admin_login_num":       admin.LoginNum + 1,
			"admin_last_login_time": admin.LoginTime,
			"admin_last_login_ip":   admin.LoginIP,
		}
		// PHP upgrades md5/plain passwords to bcrypt on successful login.
		if !strings.HasPrefix(strings.TrimSpace(admin.Password), "$2") {
			if hashed, hashErr := utils.HashPassword(password); hashErr == nil {
				update["admin_pwd"] = hashed
			}
		}
		db, dbErr := service.GetDB()
		if dbErr == nil && db != nil {
			_, _ = db.Model(config.GetInstance().Database.Prefix+"admin").
				Where("admin_id", admin.ID).Data(update).Update()
		}

		session := r.Session
		session.Set("admin_id", admin.ID)
		session.Set("admin_name", admin.Name)
		session.Set("admin_auth", admin.Auth)
		session.Set("admin_login_time", now)
		session.Set("admin_login_ip", clientIP)
		session.Set("admin_last_login_time", admin.LoginTime)
		session.Set("admin_last_login_ip", adminLongToIP(admin.LoginIP))

		r.Response.WriteJson(g.Map{
			"code": 1,
			"msg":  "登录成功",
			"url":  config.GetInstance().GetAdminPath() + "/index/index",
		})
		return
	}

	RenderAdminTpl(r, "admin/index/login.html", g.Map{
		"title":         "管理后台登录",
		"verifyCaptcha": verifyCaptcha,
		"config":        loginCfg,
		"adminPath":     config.GetInstance().GetAdminPath(),
	})
}

func (c *AdminController) Logout(r *ghttp.Request) {
	r.Session.RemoveAll()
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/index/login")
}

func (c *AdminController) Index(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/index/index.html", g.Map{
		"title": "后台首页",
	})
}

// Iframe toggles the is_iframe cookie to switch between new (tab) and old (iframe) layouts.
// Mirrors the original maccmsv10 Index::iframe() action.
func (c *AdminController) Iframe(r *ghttp.Request) {
	val := r.Get("val").Int()
	if val == 1 {
		r.Cookie.SetCookie("is_iframe", "yes", "/", "", 365*24*time.Hour)
	} else {
		r.Cookie.SetCookie("is_iframe", "", "/", "", -1*time.Second)
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "布局切换成功"})
}

func (c *AdminController) Welcome(r *ghttp.Request) {
	data := buildWelcomeData(r)
	data["adminPath"] = config.GetInstance().GetAdminPath()
	data["show_os_guide"] = false
	data["update_sql"] = ""
	data["version"] = g.Map{"code": consts.AppVersion}
	data["go_version"] = runtime.Version()
	data["server_time"] = time.Now().Format("2006-01-02 15:04:05")
	data["db_status"] = "已连接"
	data["title"] = "欢迎页面"
	data["dashboard_data"] = getAdminDashboardData()
	data["timming_list"] = timmingRows()
	// 任务执行接口；不要指向后台 timming/index 列表页
	data["timming_api"] = config.GetInstance().GetAdminPath() + "/timming/run"
	RenderAdminTpl(r, "admin/index/welcome.html", data)
}

func formatAdminLoginTime(value interface{}) string {
	seconds := gconv.Int64(value)
	if seconds <= 0 {
		return ""
	}
	return time.Unix(seconds, 0).Format("2006-01-02 15:04:05")
}

// buildWelcomeData collects dashboard stats, admin info and system (os) data
// expected by the original MacCMS v10 welcome template.
func buildWelcomeData(r *ghttp.Request) g.Map {
	cfg := config.GetInstance()
	adminID := r.Session.MustGet("admin_id").Int64()
	adminInfo := g.Map{
		"admin_id":              adminID,
		"admin_name":            r.Session.MustGet("admin_name").String(),
		"admin_login_num":       0,
		"admin_last_login_time": formatAdminLoginTime(r.Session.MustGet("admin_last_login_time").Val()),
		"admin_last_login_ip":   r.Session.MustGet("admin_last_login_ip").String(),
	}
	if db, err := service.GetDB(); err == nil && db != nil && adminID > 0 {
		if row, err := db.Model(cfg.Database.Prefix+"admin").Where("admin_id", adminID).One(); err == nil && row != nil {
			adminInfo["admin_login_num"] = gconv.Int64(row["admin_login_num"])
			adminInfo["admin_last_login_time"] = formatAdminLoginTime(row["admin_last_login_time"])
			adminInfo["admin_last_login_ip"] = adminLongToIP(row["admin_last_login_ip"])
		}
	}

	return g.Map{
		"admin":   adminInfo,
		"os_data": buildWelcomeSystemStatus(),
	}
}

func hostOSName() string {
	switch runtime.GOOS {
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "freebsd":
		return "FreeBSD"
	default:
		return runtime.GOOS
	}
}

// Select renders a popup selection form. Mirrors Index::select() in PHP.
// Used by collect page bind links (j-select class) to show a type dropdown.
func (c *AdminController) Select(r *ghttp.Request) {
	tpl := r.Get("tpl").String()
	tab := r.Get("tab").String()
	col := r.Get("col").String()
	ids := r.Get("ids").String()
	urlParam := r.Get("url").String()
	val := r.Get("val").String()
	refresh := r.Get("refresh").String()

	if tpl == "" || tab == "" || col == "" || ids == "" || urlParam == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if refresh == "" {
		refresh = "yes"
	}

	// Determine mid from tab/request. Numeric tab values are used by custom collect
	// pages so that non-video resources bind to their own categories.
	mid := strings.TrimSpace(r.Get("mid").String())
	if mid == "" {
		mid = "1"
		if n := gconv.Int(tab); n > 0 {
			mid = gconv.String(n)
		} else {
			switch tab {
			case "art":
				mid = "2"
			case "actor":
				mid = "8"
			case "role":
				mid = "9"
			case "website":
				mid = "11"
			case "manga":
				mid = "12"
			case "drama":
				mid = "13"
			}
		}
	}
	targetURL := config.GetInstance().GetAdminPath() + "/" + urlParam
	if mid != "" && !strings.Contains(targetURL, "mid=") {
		if strings.Contains(targetURL, "?") {
			targetURL += "&mid=" + mid
		} else {
			targetURL += "?mid=" + mid
		}
	}

	tplData := g.Map{
		"refresh": refresh,
		"url":     targetURL,
		"tab":     tab,
		"col":     col,
		"ids":     ids,
		"val":     val,
		"mid":     mid,
	}

	// If select_type, load the type tree from database
	if tpl == "select_type" {
		typeTree := loadTypeTree(mid)
		tplData["type_tree"] = typeTree
	}

	RenderAdminTpl(r, "admin/public/"+tpl+".html", tplData)
}

// generateCacheFlag returns a short unique Redis key prefix for this site.
func generateCacheFlag() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err == nil {
		return base64.RawURLEncoding.EncodeToString(buf)
	}
	return fmt.Sprintf("maccms-%d", time.Now().UnixNano())
}

// applyAppCacheDefaults keeps the 网站参数 cache fields visible even on an
// upgraded installation whose maccms_config.json predates Redis-only caching.
func applyAppCacheDefaults(result map[string]interface{}) {
	if result == nil {
		return
	}
	app, _ := result["app"].(map[string]interface{})
	if app == nil {
		app = map[string]interface{}{}
		result["app"] = app
	}
	if v, ok := app["cache_type"].(string); !ok || v == "" {
		app["cache_type"] = "redis"
	}
	if v, ok := app["cache_time"].(string); !ok || v == "" {
		app["cache_time"] = "300"
	}
	if v, ok := app["cache_flag"].(string); !ok || v == "" {
		flag := strings.TrimSpace(config.GetInstance().App.CacheFlag)
		if flag == "" {
			flag = generateCacheFlag()
		}
		app["cache_flag"] = flag
	}
	if v, ok := app["cache_time_page"].(string); !ok || v == "" {
		app["cache_time_page"] = "3600"
	}
	// Default to 1 (user requirement); maccms10 default is 3.
	if v := strings.TrimSpace(gconv.String(app["collect_timespan"])); v == "" {
		app["collect_timespan"] = "1"
	}
	// Follow install/redis: when Redis is the backend, enable data/page cache by default.
	if v := strings.TrimSpace(gconv.String(app["cache_core"])); v == "" {
		app["cache_core"] = "1"
	}
	if v := strings.TrimSpace(gconv.String(app["cache_page"])); v == "" {
		app["cache_page"] = "1"
	}
}

// systemConfigFormValue reads a config field from either a flat form name
// (site_name) or the PHP-style bracket name (site[site_name]) used by the
// admin templates. GoFrame does not expand bracket names into nested params,
// so both spellings must be checked explicitly.
func systemConfigFormValue(r *ghttp.Request, section, key string) string {
	for _, name := range []string{key, section + "[" + key + "]", section + "." + key} {
		if value := r.Get(name); value != nil {
			v := strings.TrimSpace(value.String())
			if v == "" {
				continue
			}
			return v
		}
	}
	if raw := r.Get(section); raw != nil {
		if m := raw.Map(); m != nil {
			if v := strings.TrimSpace(gconv.String(m[key])); v != "" {
				return v
			}
		}
	}
	return ""
}

func (c *AdminController) SystemConfig(r *ghttp.Request) {
	if r.Method == "POST" {
		currentAdminPath := strings.TrimPrefix(config.GetInstance().GetAdminPath(), "/")
		newAdminPath := systemConfigFormValue(r, "site", "admin_path")
		if newAdminPath == "" {
			newAdminPath = r.Get("admin_path").String()
		}
		oldAdminPath := config.GetInstance().GetAdminPath()
		adminPathChanged := strings.TrimSpace(newAdminPath) != "" && strings.TrimSpace(newAdminPath) != currentAdminPath
		if !adminPathChanged {
			newAdminPath = currentAdminPath
		}
		if adminPathChanged {
			if _, err := config.ValidateAdminPath(newAdminPath); err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
				return
			}
		}
		validatedAdminPath := strings.TrimPrefix(oldAdminPath, "/")
		if adminPathChanged {
			validatedAdminPath = strings.TrimSpace(newAdminPath)
		}
		// Save config from form POST
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		// Generic merge: for any submitted form field that matches an existing
		// key in a top-level config section, update that section value.
		// This keeps all sections/tabs (site/app/upload/interface/play/seo/etc.)
		// editable instead of only a hardcoded whitelist.
		formMap := r.GetFormMap()
		skipKeys := map[string]bool{
			"__token__": true, "security_submit": true, "app_key": true,
			"image_hosts": true, "ws_origins": true, "regenerate_app_key": true,
			"admin_path": true, "domain": true,
		}
		for sectionName, sectionVal := range cfgData {
			sectionMap, ok := sectionVal.(map[string]interface{})
			if !ok {
				continue
			}
			for k := range sectionMap {
				if skipKeys[k] {
					continue
				}
				if v := r.Get(sectionName + "[" + k + "]"); v != nil {
					posted := false
					if r.Request != nil {
						if r.Request.PostForm != nil {
							_, posted = r.Request.PostForm[sectionName+"["+k+"]"]
						}
						if !posted && r.Request.MultipartForm != nil && r.Request.MultipartForm.Value != nil {
							_, posted = r.Request.MultipartForm.Value[sectionName+"["+k+"]"]
						}
					}
					if posted || strings.TrimSpace(v.String()) != "" {
						sectionMap[k] = strings.TrimSpace(v.String())
						continue
					}
				}
				if v := r.Get(sectionName + "." + k); v != nil {
					posted := false
					if r.Request != nil {
						if r.Request.PostForm != nil {
							_, posted = r.Request.PostForm[sectionName+"."+k]
						}
						if !posted && r.Request.MultipartForm != nil && r.Request.MultipartForm.Value != nil {
							_, posted = r.Request.MultipartForm.Value[sectionName+"."+k]
						}
					}
					if posted || strings.TrimSpace(v.String()) != "" {
						sectionMap[k] = strings.TrimSpace(v.String())
						continue
					}
				}
				if raw, exists := formMap[k]; exists {
					sectionMap[k] = strings.TrimSpace(gconv.String(raw))
				}
			}
			cfgData[sectionName] = sectionMap
		}
		// Also accept flat keys that belong to known sections even if missing from current config.
		knownSectionByKey := map[string]string{}
		for sectionName, sectionVal := range cfgData {
			sectionMap, ok := sectionVal.(map[string]interface{})
			if !ok {
				continue
			}
			for k := range sectionMap {
				knownSectionByKey[k] = sectionName
			}
		}
		for k, raw := range formMap {
			if skipKeys[k] {
				continue
			}
			sec, ok := knownSectionByKey[k]
			if !ok {
				continue
			}
			sectionMap, _ := cfgData[sec].(map[string]interface{})
			if sectionMap == nil {
				sectionMap = map[string]interface{}{}
			}
			sectionMap[k] = strings.TrimSpace(gconv.String(raw))
			cfgData[sec] = sectionMap
		}

		siteMap, _ := cfgData["site"].(map[string]interface{})
		if siteMap == nil {
			siteMap = map[string]interface{}{}
		}
		if v := r.Get("domain").String(); v != "" {
			siteMap["site_url"] = strings.TrimSpace(v)
		}
		siteMap["admin_path"] = validatedAdminPath
		// 热搜配置（允许新增/清空，兼容 site/app 两种字段名）
		for _, k := range []string{"search_hot_vod", "search_hot_drama", "search_hot_novel", "search_hot_comic"} {
			if v := r.Get("site[" + k + "]"); v != nil && !v.IsNil() {
				siteMap[k] = strings.TrimSpace(v.String())
			} else if v := r.Get("site." + k); v != nil && !v.IsNil() {
				siteMap[k] = strings.TrimSpace(v.String())
			} else if v := r.Get("app[" + k + "]"); v != nil && !v.IsNil() {
				siteMap[k] = strings.TrimSpace(v.String())
			} else if v := r.Get("app." + k); v != nil && !v.IsNil() {
				siteMap[k] = strings.TrimSpace(v.String())
			}
		}
		// 同步写入数据库（go版本采用DB存储）
		for _, k := range []string{"search_hot_vod", "search_hot_drama", "search_hot_novel", "search_hot_comic"} {
			_ = service.SetConfigValue(r.Context(), k, gconv.String(siteMap[k]))
		}
		cfgData["site"] = siteMap

		appMap, _ := cfgData["app"].(map[string]interface{})
		if appMap == nil {
			appMap = map[string]interface{}{}
		}
		// Redis is the only cache backend in the Go build. Keep all three
		// displayed fields consistent and generate an identifier when blank.
		cacheTime := gconv.Int(systemConfigFormValue(r, "app", "cache_time"))
		if cacheTime <= 0 {
			cacheTime = 300
		}
		cacheFlag := systemConfigFormValue(r, "app", "cache_flag")
		if cacheFlag == "" {
			cacheFlag = generateCacheFlag()
		}
		cacheTimePage := gconv.Int(systemConfigFormValue(r, "app", "cache_time_page"))
		if cacheTimePage <= 0 {
			cacheTimePage = 3600
		}
		appMap["cache_type"] = "redis"
		appMap["cache_time"] = fmt.Sprintf("%d", cacheTime)
		appMap["cache_flag"] = cacheFlag
		appMap["cache_time_page"] = fmt.Sprintf("%d", cacheTimePage)
		newLang := systemConfigFormValue(r, "app", "lang")
		if newLang != "" {
			appMap["lang"] = newLang
		}
		debugValue := systemConfigFormValue(r, "app", "debug")
		if debugValue == "" {
			debugValue = gconv.String(appMap["debug"])
		} else {
			appMap["debug"] = debugValue
		}
		// maccms10-compatible normalization for common multi-select/rule fields.
		joinIfArray := func(key string) {
			if arr := r.Get(key).Strings(); len(arr) > 0 {
				appMap[key] = strings.Join(arr, "|")
				return
			}
			if arr := r.Get("app[" + key + "]").Strings(); len(arr) > 0 {
				appMap[key] = strings.Join(arr, "|")
			}
		}
		joinIfArray("search_vod_rule")
		joinIfArray("search_art_rule")
		joinIfArray("vod_search_optimise")
		joinIfArray("copyright_type")
		if v := strings.TrimSpace(gconv.String(appMap["vod_search_optimise_cache_minutes"])); v == "" {
			// keep existing
		} else {
			appMap["vod_search_optimise_cache_minutes"] = fmt.Sprintf("%d", gconv.Int(v))
		}
		// Default content language (maccms10-like).
		contentLangKnown := map[string]bool{"zh-cn": true, "zh-tw": true, "en-us": true, "ja-jp": true, "ko-kr": true, "de-de": true, "fr-fr": true, "es-es": true, "pt-pt": true}
		defLang := strings.TrimSpace(gconv.String(appMap["content_lang_default"]))
		if defLang == "" || !contentLangKnown[defLang] {
			appMap["content_lang_default"] = "zh-cn"
			defLang = "zh-cn"
		}
		if arr := r.Get("content_lang_list").Strings(); len(arr) > 0 {
			found := false
			for _, x := range arr {
				if x == defLang {
					found = true
					break
				}
			}
			if !found {
				arr = append(arr, defLang)
			}
			appMap["content_lang_list"] = strings.Join(arr, "|")
		} else if arr := r.Get("app[content_lang_list]").Strings(); len(arr) > 0 {
			found := false
			for _, x := range arr {
				if x == defLang {
					found = true
					break
				}
			}
			if !found {
				arr = append(arr, defLang)
			}
			appMap["content_lang_list"] = strings.Join(arr, "|")
		}

		// Redis-only build: persist redis connection from system config (same source as install page config).
		cacheHost := systemConfigFormValue(r, "app", "cache_host")
		if cacheHost == "" {
			cacheHost = config.GetInstance().Redis.Host
		}
		cachePort := gconv.Int(systemConfigFormValue(r, "app", "cache_port"))
		if cachePort <= 0 {
			cachePort = config.GetInstance().Redis.Port
		}
		if cachePort <= 0 {
			cachePort = 6379
		}
		cachePass := systemConfigFormValue(r, "app", "cache_password")
		if cachePass == "" {
			// empty password is valid; keep as-is
			cachePass = r.Get("app[cache_password]").String()
		}
		cacheDB := gconv.Int(systemConfigFormValue(r, "app", "cache_db"))
		if cacheDB < 0 {
			cacheDB = 0
		}
		appMap["cache_type"] = "redis"
		appMap["cache_host"] = cacheHost
		appMap["cache_port"] = fmt.Sprintf("%d", cachePort)
		appMap["cache_password"] = cachePass
		appMap["cache_db"] = fmt.Sprintf("%d", cacheDB)
		cfgData["app"] = appMap

		// Security settings live in config.yaml, not in maccms_config.json.
		securitySubmit := r.Get("security_submit").String() == "1"
		if securitySubmit {
			cfg := config.GetInstance()
			debugEnabled := debugValue == "1" || strings.EqualFold(debugValue, "on") || strings.EqualFold(debugValue, "true")
			if err := cfg.UpdateSecuritySettings(
				r.Get("app_key").String(),
				r.Get("image_hosts").String(),
				r.Get("ws_origins").String(),
				debugEnabled,
				r.Get("regenerate_app_key").String() == "1",
			); err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "安全配置保存失败: " + err.Error()})
				return
			}
		}

		if err := config.GetInstance().UpdateRedisSettings(cacheHost, cachePort, cachePass, cacheDB); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "Redis配置保存失败: " + err.Error()})
			return
		}
		_ = config.GetInstance().UpdateCacheSettings("redis", cacheTime, cacheFlag, gconv.String(appMap["cache_core"]), gconv.String(appMap["cache_page"]), cacheTimePage)
		if err := service.ReinitRedisFromConfig(); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "Redis配置已保存，但连接失败: " + err.Error()})
			return
		}

		// DB持久化（站点/预留参数等配置）
		if err := service.SetConfigJSON(r.Context(), "cfg_site", siteMap); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败(DB): " + err.Error()})
			return
		}
		if appMapFinal, ok := cfgData["app"].(map[string]interface{}); ok {
			if err := service.SetConfigJSON(r.Context(), "cfg_app", appMapFinal); err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败(DB): " + err.Error()})
				return
			}
		}
		if newLang != "" {
			i18n.GetInstance().SetLang(newLang)
			config.GetInstance().SetLang(newLang)
		}
		// Mirror the Redis cache settings into config.yaml so the running
		// process uses the new prefix/TTL immediately.
		_ = config.GetInstance().UpdateCacheSettings(
			"redis", cacheTime, cacheFlag,
			systemConfigFormValue(r, "app", "cache_core"),
			systemConfigFormValue(r, "app", "cache_page"),
			cacheTimePage,
		)
		if v := systemConfigFormValue(r, "app", "admin_login_verify"); v != "" {
			_ = config.GetInstance().UpdateAdminLoginVerify(v == "1")
		}
		msg := "保存成功"
		if adminPathChanged && oldAdminPath != config.GetInstance().GetAdminPath() {
			msg += "；后台访问前缀已更改，请从新地址重新登录"
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": msg})
		return
	}

	// Load config from maccms_config.json
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	// DB 配置覆盖（DB优先）
	if siteSection, _ := cfgData["site"].(map[string]interface{}); siteSection != nil {
		if dbSite, ok := service.GetConfigJSON(r.Context(), "cfg_site"); ok {
			for k, v := range dbSite {
				siteSection[k] = v
			}
		}
		for _, k := range []string{"search_hot_vod", "search_hot_drama", "search_hot_novel", "search_hot_comic"} {
			if v, ok, _ := service.GetConfigValue(r.Context(), k); ok {
				siteSection[k] = v
			}
		}
		cfgData["site"] = siteSection
	}
	if appSection0, _ := cfgData["app"].(map[string]interface{}); appSection0 != nil {
		if dbApp, ok := service.GetConfigJSON(r.Context(), "cfg_app"); ok {
			for k, v := range dbApp {
				appSection0[k] = v
			}
		}
		cfgData["app"] = appSection0
	}

	// config.html 模板使用大写键 App.Domain / AppName / Version，
	// 这里从现有小写配置补齐，避免模板链式取值遇到 untyped nil。
	appSection, _ := cfgData["app"].(map[string]interface{})
	if appSection == nil {
		appSection = map[string]interface{}{}
	}
	// 后台登录验证码：优先 maccms_config.json，缺失时回退到运行时配置（安装向导写入 config.yaml）。
	if _, ok := appSection["admin_login_verify"]; !ok || strings.TrimSpace(gconv.String(appSection["admin_login_verify"])) == "" {
		v := strings.TrimSpace(config.GetInstance().App.AdminLoginVerify)
		if v == "" {
			v = "1"
		}
		appSection["admin_login_verify"] = v
		cfgData["app"] = appSection
	}
	// Redis-only build: always show real Redis config from config.yaml (install page config).
	rc := config.GetInstance().Redis
	appSection["cache_type"] = "redis"
	appSection["cache_host"] = rc.Host
	appSection["cache_port"] = fmt.Sprintf("%d", rc.Port)
	appSection["cache_password"] = rc.Password
	appSection["cache_db"] = fmt.Sprintf("%d", rc.DB)
	if strings.TrimSpace(gconv.String(appSection["cache_flag"])) == "" {
		appSection["cache_flag"] = generateCacheFlag()
	}
	cfgData["app"] = appSection
	cfgData["App"] = appSection
	if cfgData["AppName"] == nil {
		siteSection, _ := cfgData["site"].(map[string]interface{})
		name := ""
		if siteSection != nil {
			name = gconv.String(siteSection["site_name"])
		}
		cfgData["AppName"] = name
	}
	if cfgData["Version"] == nil {
		cfgData["Version"] = consts.AppVersion
	}

	// Get available templates
	templates := getAvailableTemplates()

	// Get available languages
	langs := getAvailableLangs()

	// Get available editors (matches PHP mac_extends_list('editor'))
	editors := g.Map{
		"ext_list": g.Map{
			"ckeditor":   "CKEditor",
			"kindeditor": "KindEditor",
			"tinymce":    "TinyMCE",
			"ueditor":    "UEditor",
			"umeditor":   "UMEditor",
		},
		"ext_html": "",
	}

	aiSeo := gconv.Map(cfgData["ai_seo"])
	aiKey := strings.TrimSpace(gconv.String(aiSeo["api_key"]))
	RenderAdminTpl(r, "admin/system/config.html", g.Map{
		"title":                      "网站参数",
		"config":                     cfgData,
		"security":                   config.GetInstance().SecuritySettings(),
		"admin_path":                 strings.TrimPrefix(config.GetInstance().GetAdminPath(), "/"),
		"adminPath":                  config.GetInstance().GetAdminPath(),
		"admin_path_q":               url.QueryEscape(config.GetInstance().GetAdminPath()),
		"templates":                  templates,
		"langs":                      langs,
		"editors":                    editors,
		"tab":                        r.Get("tab").String(),
		"config_merge_tab":           r.Get("tab").String(),
		"audit_crypto_gcm_supported": 0,
		"api_jwt_secret_strong":      1,
		"form_action_configseo":      config.GetInstance().GetAdminPath() + "/system/configseo",
		"form_action_configaiseo":    config.GetInstance().GetAdminPath() + "/system/configaiseo",
		"form_action_configaicover":  config.GetInstance().GetAdminPath() + "/system/configaicover",
		"ai_seo_key_saved": func() int {
			if aiKey != "" {
				return 1
			}
			return 0
		}(),
		"ai_seo_key_tail": func() string {
			if len(aiKey) > 6 {
				return aiKey[len(aiKey)-6:]
			}
			if aiKey != "" {
				return aiKey
			}
			return ""
		}(),
	})
}

// LoadMaccmsConfigForDebug exposes loadMaccmsConfig for debug endpoint
func LoadMaccmsConfigForDebug() g.Map {
	// Return debug info about config loading
	debugInfo := g.Map{
		"exe_path":       "",
		"config_path":    "",
		"pwd":            gfile.Pwd(),
		"file_exists":    false,
		"content_length": 0,
		"config":         nil,
		"parse_error":    "",
	}
	if exe, err := os.Executable(); err == nil {
		debugInfo["exe_path"] = exe
		configPath := filepath.Join(filepath.Dir(exe), "maccms_config.json")
		debugInfo["config_path"] = configPath
		debugInfo["file_exists"] = gfile.Exists(configPath)
		content := gfile.GetContents(configPath)
		debugInfo["content_length"] = len(content)
		// Try parsing directly to see the error
		var result g.Map
		if err := json.Unmarshal([]byte(content), &result); err != nil {
			debugInfo["parse_error"] = err.Error()
		} else {
			debugInfo["config"] = result
			debugInfo["config_keys"] = func() []string {
				keys := make([]string, 0, len(result))
				for k := range result {
					keys = append(keys, k)
				}
				return keys
			}()
		}
		// Also show processed config (from loadMaccmsConfig)
		processed := loadMaccmsConfig()
		if processed != nil {
			debugInfo["processed_config_keys"] = func() []string {
				keys := make([]string, 0, len(processed))
				for k := range processed {
					keys = append(keys, k)
				}
				return keys
			}()
			if v, ok := processed["admin_assistant"]; ok {
				debugInfo["admin_assistant"] = v
			} else {
				debugInfo["admin_assistant"] = "MISSING"
			}
		}
	}
	return debugInfo
}

// loadMaccmsConfig reads the maccms_config.json file. Results are cached per
// file-modification so we don't re-parse 50KB of JSON on every page render.
func loadMaccmsConfig() g.Map {
	// Resolve the actual config path we're going to read.
	var configPath string
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "maccms_config.json")
		if gfile.IsFile(p) {
			configPath = p
		}
	}
	if configPath == "" {
		p := filepath.Join(gfile.Pwd(), "maccms_config.json")
		if gfile.IsFile(p) {
			configPath = p
		}
	}
	if configPath == "" {
		return defaultMaccmsConfig()
	}

	info, err := os.Stat(configPath)
	if err != nil {
		return defaultMaccmsConfig()
	}
	mt := info.ModTime()

	// Fast path: cached result still valid for this modification time.
	maccmsConfigCacheMu.RLock()
	if maccmsConfigCache != nil && maccmsConfigModTime.Equal(mt) {
		cached := maccmsConfigCache
		maccmsConfigCacheMu.RUnlock()
		return cached
	}
	maccmsConfigCacheMu.RUnlock()

	content := gfile.GetContents(configPath)
	if content == "" {
		return defaultMaccmsConfig()
	}
	// Strip UTF-8 BOM if present
	content = strings.TrimPrefix(content, "\uFEFF")
	contentBytes := []byte(content)
	if len(contentBytes) >= 3 && contentBytes[0] == 0xEF && contentBytes[1] == 0xBB && contentBytes[2] == 0xBF {
		contentBytes = contentBytes[3:]
	}
	var result g.Map
	if err := json.Unmarshal(contentBytes, &result); err != nil {
		return defaultMaccmsConfig()
	}
	// Ensure required top-level keys exist as maps
	requiredKeys := []string{"site", "app", "upload", "interface", "pay", "collect", "api", "connect", "weixin", "view", "path", "rewrite", "email", "play", "sms", "extra", "seo", "analytics", "ai_content", "ai_search", "ai_seo", "ai_cover", "user", "gbook", "comment", "admin_assistant", "theme_ai", "db", "meilisearch", "push", "trusted_proxies"}
	for _, k := range requiredKeys {
		if result[k] == nil {
			result[k] = map[string]interface{}{}
		}
	}
	// Ensure required nested sub-keys exist as maps (templates access these via index chains)
	ensureNestedMaps(result)
	// Recursively convert all numeric values to strings so eq/ne comparisons
	// with quoted numbers in templates work consistently
	normalizeConfigValues(result)
	applyAppCacheDefaults(result)

	// Cache the final computed map against the current modification time so
	// next render skips the full parse / normalize step.
	maccmsConfigCacheMu.Lock()
	maccmsConfigCache = result
	maccmsConfigModTime = mt
	maccmsConfigCacheMu.Unlock()
	return result
}

// defaultMaccmsConfig 返回一个完成全部默认段/嵌套 map 初始化的空配置，
// 用于配置文件缺失或解析失败时，保证模板链式 index 不会遇到 untyped nil。
func defaultMaccmsConfig() g.Map {
	result := g.Map{}
	requiredKeys := []string{"site", "app", "upload", "interface", "pay", "collect", "api", "connect", "weixin", "view", "path", "rewrite", "email", "play", "sms", "extra", "seo", "analytics", "ai_content", "ai_search", "ai_seo", "ai_cover", "user", "gbook", "comment", "admin_assistant", "theme_ai", "db", "meilisearch", "push", "trusted_proxies"}
	for _, k := range requiredKeys {
		if result[k] == nil {
			result[k] = map[string]interface{}{}
		}
	}
	ensureNestedMaps(result)
	applyAppCacheDefaults(result)
	return result
}

// ensureNestedMaps ensures that specific sub-keys referenced by templates exist as maps.
func ensureNestedMaps(result map[string]interface{}) {
	// Define required nested structure: topKey -> subKey -> {leaf keys}
	// For deeper nesting, use ensureConfigPath
	paths := []struct {
		path  []string
		leafs []string
	}{
		{[]string{"ai_search", "module"}, []string{"vod", "art", "manga", "topic", "actor", "role", "plot", "website"}},
		{[]string{"ai_search", "external_sources"}, []string{"enabled", "use_live", "use_cache"}},
		{[]string{"ai_search", "external_sources", "sources", "tmdb"}, []string{"enabled"}},
		{[]string{"ai_search", "external_sources", "sources", "douban"}, []string{"enabled"}},
		{[]string{"ai_search", "external_sources", "sources", "imdb"}, []string{"enabled"}},
		// Two-level nested config maps (top.sub as map)
		{[]string{"api", "vod"}, nil},
		{[]string{"api", "art"}, nil},
		{[]string{"api", "actor"}, nil},
		{[]string{"api", "role"}, nil},
		{[]string{"api", "manga"}, nil},
		{[]string{"api", "website"}, nil},
		{[]string{"api", "publicapi"}, nil},
		{[]string{"collect", "vod"}, nil},
		{[]string{"collect", "art"}, nil},
		{[]string{"collect", "actor"}, nil},
		{[]string{"collect", "role"}, nil},
		{[]string{"collect", "website"}, nil},
		{[]string{"collect", "comment"}, nil},
		{[]string{"collect", "manga"}, nil},
		{[]string{"seo", "vod"}, nil},
		{[]string{"seo", "art"}, nil},
		{[]string{"seo", "actor"}, nil},
		{[]string{"seo", "role"}, nil},
		{[]string{"seo", "plot"}, nil},
		{[]string{"seo", "website"}, nil},
		{[]string{"pay", "alipay"}, nil},
		{[]string{"pay", "card"}, nil},
		{[]string{"pay", "codepay"}, nil},
		{[]string{"pay", "epay"}, nil},
		{[]string{"pay", "jeepay"}, nil},
		{[]string{"pay", "weixin"}, nil},
		{[]string{"pay", "zhapay"}, nil},
		{[]string{"connect", "qq"}, nil},
		{[]string{"connect", "weixin"}, nil},
		{[]string{"interface"}, nil},
		{[]string{"sms"}, nil},
		{[]string{"email", "phpmailer"}, nil},
		{[]string{"email", "tpl"}, nil},
		{[]string{"sms", "aliyun"}, nil},
		{[]string{"sms", "qcloud"}, nil},
		{[]string{"upload", "api"}, nil},
	}
	for _, p := range paths {
		m := ensureConfigPath(result, p.path)
		for _, leaf := range p.leafs {
			if m[leaf] == nil {
				m[leaf] = "0"
			}
		}
	}
	// Also ensure upload.api sub-maps (for upload extend templates)
	if uploadApi, ok := result["upload"].(map[string]interface{}); ok {
		if apiMap, ok := uploadApi["api"].(map[string]interface{}); ok {
			for _, sub := range []string{"weibo", "upyun", "uomg", "s3", "qiniu", "ftp", "alioss", "txcos", "jsdelivr", "git"} {
				if apiMap[sub] == nil {
					apiMap[sub] = map[string]interface{}{}
				}
			}
		}
	}
}

// ensureConfigPath walks a path of keys, creating empty maps as needed, and returns the final map.
func ensureConfigPath(root map[string]interface{}, path []string) map[string]interface{} {
	current := root
	for _, key := range path {
		next, ok := current[key].(map[string]interface{})
		if !ok {
			next = map[string]interface{}{}
			current[key] = next
		}
		current = next
	}
	return current
}

// normalizeConfigValues recursively converts float64/int values to strings in a map.
func normalizeConfigValues(m map[string]interface{}) {
	for k, v := range m {
		switch val := v.(type) {
		case float64:
			if val == float64(int64(val)) {
				m[k] = fmt.Sprintf("%d", int64(val))
			} else {
				m[k] = fmt.Sprintf("%g", val)
			}
		case int:
			m[k] = fmt.Sprintf("%d", val)
		case int64:
			m[k] = fmt.Sprintf("%d", val)
		case map[string]interface{}:
			normalizeConfigValues(val)
		}
	}
}

// loadBindConfig loads the bind map from maccms_config.json["bind"] or
// from an external bind.json file. Returns a map keyed by
// "<cjflag>_<type_id>" with local type id values (as string).
func loadBindConfig() map[string]string {
	bind := map[string]string{}

	// Try to load from maccms_config.json first
	cfgData := loadMaccmsConfig()
	if cfgData != nil {
		if b, ok := cfgData["bind"].(map[string]interface{}); ok {
			for k, v := range b {
				switch val := v.(type) {
				case string:
					bind[k] = val
				case float64:
					bind[k] = fmt.Sprintf("%d", int64(val))
				case int:
					bind[k] = fmt.Sprintf("%d", val)
				case int64:
					bind[k] = fmt.Sprintf("%d", val)
				}
			}
		}
	}

	// If no bind in main config, try loading from bind.json file
	if len(bind) == 0 {
		var bindPath string
		if exe, err := os.Executable(); err == nil {
			bindPath = filepath.Join(filepath.Dir(exe), "bind.json")
		} else {
			bindPath = "bind.json"
		}
		if content := gfile.GetContents(bindPath); content != "" {
			var m map[string]interface{}
			if err := json.Unmarshal([]byte(content), &m); err == nil {
				for k, v := range m {
					switch val := v.(type) {
					case string:
						bind[k] = val
					case float64:
						bind[k] = fmt.Sprintf("%d", int64(val))
					case int:
						bind[k] = fmt.Sprintf("%d", val)
					case int64:
						bind[k] = fmt.Sprintf("%d", val)
					}
				}
			}
		}
	}
	return bind
}

// loadTypeList loads the cached type list (id => {type_id, type_name, ...})
// from the database. Returns a map[string]map[string]interface{}.
func loadTypeList(mids ...string) map[string]map[string]interface{} {
	typeList := map[string]map[string]interface{}{}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return typeList
	}

	midSet := map[string]bool{}
	for _, m := range mids {
		m = strings.TrimSpace(m)
		if m != "" {
			midSet[m] = true
		}
	}

	loadMid := func(mid int) {
		midStr := fmt.Sprintf("%d", mid)
		if len(midSet) > 0 && !midSet[midStr] {
			return
		}
		tableName := typeTableByMid(mid)
		records, err := db.Model(tableName).OrderAsc("type_sort").OrderAsc("type_id").All()
		if err != nil || len(records) == 0 {
			return
		}
		for _, record := range records {
			id := record["type_id"].String()
			key := id
			if _, exists := typeList[key]; exists {
				// per-module split can have same type_id in different modules; disambiguate
				key = midStr + ":" + id
			}
			item := map[string]interface{}{}
			for k, v := range record {
				item[k] = v.Val()
			}
			if _, ok := item["type_mid"]; !ok || gconv.Int(item["type_mid"]) == 0 {
				item["type_mid"] = mid
			}
			typeList[key] = item
			// also keep plain id lookup if not conflicting
			if _, exists := typeList[id]; !exists {
				typeList[id] = item
			}
		}
	}

	if len(midSet) > 0 {
		for m := range midSet {
			loadMid(gconv.Int(m))
		}
	} else {
		for _, mid := range []int{1, 2, 8, 9, 11, 12, 13} {
			loadMid(mid)
		}

	}
	return typeList
}

// loadTypeTree loads types from database as a tree structure (parent -> children).
// Mirrors model('Type')->getCache('type_tree') in PHP.
// Returns a slice of top-level types, each with a "child" key containing sub-types.
func loadTypeTree(mid string) []interface{} {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return []interface{}{}
	}

	mids := []int{}
	if strings.TrimSpace(mid) != "" {
		if m := gconv.Int(mid); m > 0 {
			mids = []int{m}
		}
	}
	if len(mids) == 0 {
		mids = []int{1, 2, 8, 9, 11, 12, 13}
	}

	allTypes := map[string]map[string]interface{}{}
	var topOrder []string
	childMap := map[string][]map[string]interface{}{}

	for _, m := range mids {
		tableName := typeTableByMid(m)
		records, err := db.Model(tableName).OrderAsc("type_sort").OrderAsc("type_id").All()
		if err != nil {
			continue
		}
		for _, record := range records {
			id := record["type_id"].String()
			parentId := record["type_pid"].String()
			item := map[string]interface{}{}
			for k, v := range record {
				item[k] = v.Val()
			}
			item["type_id"] = id
			item["type_name"] = record["type_name"].String()
			if _, ok := item["type_mid"]; !ok || gconv.Int(item["type_mid"]) <= 0 {
				item["type_mid"] = m
			}
			item["type_pid"] = parentId

			key := fmt.Sprintf("%d:%s", m, id)
			allTypes[key] = item
			if parentId == "0" || parentId == "" {
				topOrder = append(topOrder, key)
			} else {
				childMap[fmt.Sprintf("%d:%s", m, parentId)] = append(childMap[fmt.Sprintf("%d:%s", m, parentId)], item)
			}
		}
	}

	var tree []interface{}
	for _, key := range topOrder {
		t := allTypes[key]
		children := []interface{}{}
		for _, child := range childMap[key] {
			children = append(children, child)
		}
		t["child"] = children
		tree = append(tree, t)
	}
	if tree == nil {
		tree = []interface{}{}
	}
	return tree
}

// saveMaccmsConfig writes the config to maccms_config.json
func saveMaccmsConfig(data g.Map) error {
	var configPath string
	if exe, err := os.Executable(); err == nil {
		configPath = filepath.Join(filepath.Dir(exe), "maccms_config.json")
	} else {
		configPath = gfile.Pwd() + string(filepath.Separator) + "maccms_config.json"
	}
	jsonBytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := gfile.PutBytes(configPath, jsonBytes); err != nil {
		return err
	}
	// Readers cache by modification time; clearing here guarantees the next
	// load sees the values that were just written (player configs included).
	ResetMaccmsConfigCache()
	return nil
}

// ensureConfigSections 确保 cfgData 中指定的段为非 nil map，避免模板链式 index 报 untyped nil
func ensureConfigSections(cfgData g.Map, keys ...string) g.Map {
	if cfgData == nil {
		cfgData = g.Map{}
	}
	for _, k := range keys {
		if m, ok := cfgData[k].(map[string]interface{}); !ok || m == nil {
			cfgData[k] = g.Map{}
		}
	}
	return cfgData
}

// getAvailableTemplates returns list of available template directories
func getAvailableTemplates() []string {
	seen := map[string]bool{}
	result := make([]string, 0, 4)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		result = append(result, name)
	}

	// Built-in embedded frontend templates (no external template dir required).
	if entries, err := fs.ReadDir(fronttpl.Files, "."); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if _, err := fs.Stat(fronttpl.Files, name+"/html"); err == nil {
				add(name)
			}
		}
	}

	// Optional external template dir (dev/override).
	root := templateRootPath()
	if dirs, err := os.ReadDir(root); err == nil {
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			name := d.Name()
			if isDir(filepath.Join(root, name, "html")) {
				add(name)
			}
		}
	}

	sort.Strings(result)
	if len(result) == 0 {
		return []string{"default"}
	}
	return result
}

// getAvailableLangs returns list of available languages
func getAvailableLangs() []string {
	langPath := gfile.Pwd() + string(filepath.Separator) + ".." + string(filepath.Separator) + "maccms10-master" + string(filepath.Separator) + "application" + string(filepath.Separator) + "lang"
	if !gfile.Exists(langPath) {
		return []string{"zh-cn", "en"}
	}
	files, _ := gfile.ScanDir(langPath, "*.php", false)
	result := make([]string, 0, len(files))
	for _, f := range files {
		name := gfile.Basename(f)
		name = strings.TrimSuffix(name, ".php")
		result = append(result, name)
	}
	if len(result) == 0 {
		return []string{"zh-cn", "en"}
	}
	return result
}

func buildLoginPage() string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>后台登录 - MacCMS v10</title>
    <link rel="stylesheet" href="/static/layui/css/layui.css">
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            min-height: 100vh;
            display: flex;
            align-items: center;
            justify-content: center;
            background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
            font-family: "Microsoft YaHei", Arial, sans-serif;
        }
        .login-container {
            background: #fff;
            border-radius: 8px;
            box-shadow: 0 10px 40px rgba(0,0,0,0.2);
            padding: 40px;
            width: 400px;
        }
        .login-header {
            text-align: center;
            margin-bottom: 30px;
        }
        .login-header .logo-icon {
            font-size: 48px;
            color: #ffb800;
        }
        .login-header h1 {
            font-size: 24px;
            color: #333;
            margin-top: 10px;
        }
        .login-header p {
            color: #999;
            font-size: 14px;
            margin-top: 5px;
        }
        .form-group {
            margin-bottom: 20px;
        }
        .form-group label {
            display: block;
            margin-bottom: 8px;
            color: #666;
            font-size: 14px;
        }
        .form-group input {
            width: 100%%;
            padding: 12px 15px;
            border: 1px solid #ddd;
            border-radius: 4px;
            font-size: 14px;
            transition: border-color 0.3s;
        }
        .form-group input:focus {
            outline: none;
            border-color: #ffb800;
        }
        .btn-login {
            width: 100%%;
            padding: 12px;
            background: linear-gradient(135deg, #ffb800 0%%, #ff9500 100%%);
            color: #fff;
            border: none;
            border-radius: 4px;
            font-size: 16px;
            cursor: pointer;
            transition: transform 0.2s;
        }
        .btn-login:hover {
            transform: translateY(-2px);
        }
        .login-footer {
            text-align: center;
            margin-top: 20px;
            color: #999;
            font-size: 12px;
        }
    </style>
</head>
<body>
    <div class="login-container">
        <div class="login-header">
            <i class="layui-icon layui-icon-home logo-icon"></i>
            <h1>MacCMS v10</h1>
            <p>内容管理系统</p>
        </div>
        <form id="login-form" onsubmit="return doLogin(event)">
            <div class="form-group">
                <label>用户名</label>
                <input type="text" name="username" placeholder="请输入用户名" required>
            </div>
            <div class="form-group">
                <label>密码</label>
                <input type="password" name="password" placeholder="请输入密码" required>
            </div>
            <button type="submit" class="btn-login">登 录</button>
        </form>
        <div class="login-footer">
            <p>&copy; %d MacCMS. All rights reserved.</p>
        </div>
    </div>
    <script>
        function doLogin(e) {
            e.preventDefault();
            var form = document.getElementById('login-form');
            var formData = new FormData(form);
            fetch('', {
                method: 'POST',
                body: formData
            }).then(r => r.json()).then(data => {
                if (data.code === 1) {
                    window.location.href = data.url;
                } else {
                    alert(data.msg);
                }
            });
            return false;
        }
    </script>
</body>
</html>`, time.Now().Year())
}

func buildDashboardPage() string {
	cfg := config.GetInstance()
	adminPath := cfg.GetAdminPath()
	statsContent := ""

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			stats := make(map[string]int)
			vodCount, _ := db.Model(cfg.Database.Prefix + "vod").Count()
			stats["视频"] = vodCount
			artCount, _ := db.Model(cfg.Database.Prefix + "art").Count()
			stats["小说"] = artCount
			userCount, _ := db.Model(cfg.Database.Prefix + "user").Count()
			stats["用户"] = userCount
			typeCount := 0
			for _, mid := range []int{1, 2, 8, 9, 11, 12, 13} {
				c, _ := db.Model(typeTableByMid(mid)).Count()
				typeCount += c
			}
			stats["分类"] = typeCount

			labels := []string{"视频", "小说", "用户", "分类"}
			values := []int{vodCount, artCount, userCount, typeCount}

			for i, label := range labels {
				statsContent += fmt.Sprintf(`
                <div class="stat-card">
                    <div class="stat-value">%d</div>
                    <div class="stat-label">%s</div>
                </div>`, values[i], label)
			}
		}
	}

	if statsContent == "" {
		statsContent = `
        <div class="stat-card">
            <div class="stat-value">0</div>
            <div class="stat-label">视频</div>
        </div>
        <div class="stat-card">
            <div class="stat-value">0</div>
            <div class="stat-label">小说</div>
        </div>
        <div class="stat-card">
            <div class="stat-value">0</div>
            <div class="stat-label">用户</div>
        </div>
        <div class="stat-card">
            <div class="stat-value">0</div>
            <div class="stat-label">分类</div>
        </div>`
	}

	return fmt.Sprintf(`<div class="stats-grid">
    %s
</div>
<div class="content-card">
    <div class="card-header">
        <h3>快捷操作</h3>
    </div>
    <div style="display:flex;gap:15px;flex-wrap:wrap;">
        <a href="%s/vod/info" class="btn btn-primary"><i class="layui-icon layui-icon-add-1"></i> 添加视频</a>
        <a href="%s/art/info" class="btn btn-primary"><i class="layui-icon layui-icon-add-1"></i> 添加小说</a>
        <a href="%s/type/index" class="btn btn-default"><i class="layui-icon layui-icon-list"></i> 分类管理</a>
        <a href="%s/user/data" class="btn btn-default"><i class="layui-icon layui-icon-group"></i> 用户管理</a>
        <a href="%s/system/config" class="btn btn-default"><i class="layui-icon layui-icon-set"></i> 系统设置</a>
    </div>
</div>
<div class="content-card">
    <div class="card-header">
        <h3>系统信息</h3>
    </div>
    <div style="line-height:2;">
        <p><strong>系统版本：</strong>MacCMS v10 %s</p>
        <p><strong>Go版本：</strong>%s</p>
        <p><strong>服务器时间：</strong>%s</p>
        <p><strong>服务器软件：</strong>GoFrame HTTP Server</p>
    </div>
</div>`,
		html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath), html.EscapeString(adminPath),
		statsContent,
		html.EscapeString(consts.AppVersion),
		html.EscapeString(runtime.Version()),
		time.Now().Format("2006-01-02 15:04:05"),
	)
}

func buildWelcomePage() string {
	return buildDashboardPage()
}

func buildSystemConfigPage() string {
	cfg := config.GetInstance()
	debugChecked := ""
	if cfg.App.Debug {
		debugChecked = "checked"
	}

	return fmt.Sprintf(`<div class="content-card">
    <div class="card-header">
        <h3>基本设置</h3>
    </div>
    <form id="config-form" onsubmit="return saveConfig(event)">
        <div class="form-group">
            <label>站点名称</label>
            <input type="text" name="site_name" value="%s">
        </div>
        <div class="form-group">
            <label>调试模式</label>
            <label style="display:flex;align-items:center;gap:10px;">
                <input type="checkbox" name="debug" %s style="width:auto;">
                <span>开启调试模式</span>
            </label>
        </div>
        <div class="form-actions">
            <button type="submit" class="btn btn-primary">保存设置</button>
        </div>
    </form>
</div>
<script>
    function saveConfig(e) {
        e.preventDefault();
        var form = document.getElementById('config-form');
        var formData = new FormData(form);
        var data = { debug: formData.get('debug') !== null };
        fetch('', {
            method: 'POST',
            headers: {'Content-Type': 'application/x-www-form-urlencoded'},
            body: 'debug=' + (data.debug ? '1' : '0')
        }).then(r => r.json()).then(result => {
            if (result.code === 1) alert('保存成功');
            else alert(result.msg);
        });
        return false;
    }
</script>`,
		html.EscapeString(cfg.App.Name),
		debugChecked,
	)
}

// SystemTestCache tests Redis connection from admin performance settings.
func (c *AdminController) SystemTestCache(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "method not allowed"})
		return
	}
	host := strings.TrimSpace(r.Get("host").String())
	if host == "" {
		host = strings.TrimSpace(systemConfigFormValue(r, "app", "cache_host"))
	}
	if host == "" {
		host = config.GetInstance().Redis.Host
	}
	port := gconv.Int(r.Get("port").Int())
	if port <= 0 {
		port = gconv.Int(systemConfigFormValue(r, "app", "cache_port"))
	}
	if port <= 0 {
		port = config.GetInstance().Redis.Port
	}
	if port <= 0 {
		port = 6379
	}
	password := r.Get("password").String()
	if password == "" && r.Get("password").IsNil() {
		password = config.GetInstance().Redis.Password
	}
	username := strings.TrimSpace(r.Get("username").String())
	dbNum := gconv.Int(r.Get("db").Int())
	if dbNum < 0 {
		dbNum = 0
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", host, port),
		Username: username,
		Password: password,
		DB:       dbNum,
	})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "连接失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "连接成功"})
}

// ConfigEmail handles the email configuration page (GET) and saving (POST).
// Mirrors the PHP maccmsv10 System::configemail controller.
func (c *AdminController) ConfigEmail(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		// Build email config from form POST
		emailCfg := g.Map{
			"type": r.Get("email[type]").String(),
			"time": r.Get("email[time]").String(),
			"nick": r.Get("email[nick]").String(),
			"test": r.Get("email[test]").String(),
			"tpl": g.Map{
				"test_title":          r.Get("email[tpl][test_title]").String(),
				"test_body":           r.Get("email[tpl][test_body]").String(),
				"user_reg_title":      r.Get("email[tpl][user_reg_title]").String(),
				"user_reg_body":       r.Get("email[tpl][user_reg_body]").String(),
				"user_bind_title":     r.Get("email[tpl][user_bind_title]").String(),
				"user_bind_body":      r.Get("email[tpl][user_bind_body]").String(),
				"user_findpass_title": r.Get("email[tpl][user_findpass_title]").String(),
				"user_findpass_body":  r.Get("email[tpl][user_findpass_body]").String(),
			},
			"phpmailer": g.Map{
				"host":     r.Get("email[phpmailer][host]").String(),
				"port":     r.Get("email[phpmailer][port]").String(),
				"secure":   r.Get("email[phpmailer][secure]").String(),
				"username": r.Get("email[phpmailer][username]").String(),
				"password": r.Get("email[phpmailer][password]").String(),
			},
		}

		// Merge with existing email config to preserve any extra fields
		oldEmail, _ := cfgData["email"].(map[string]interface{})
		if oldEmail != nil {
			if oldPhpmailer, ok := oldEmail["phpmailer"].(map[string]interface{}); ok {
				newPhpmailer, _ := emailCfg["phpmailer"].(g.Map)
				for k, v := range oldPhpmailer {
					if newV, exists := newPhpmailer[k]; !exists || newV == "" {
						if v != "" {
							newPhpmailer[k] = v
						}
					}
				}
			}
		}
		cfgData["email"] = emailCfg

		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	// GET: render config page
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	emailCfg, _ := cfgData["email"].(map[string]interface{})
	if emailCfg == nil {
		emailCfg = map[string]interface{}{}
	}

	// Ensure phpmailer sub-config exists
	if _, ok := emailCfg["phpmailer"]; !ok {
		emailCfg["phpmailer"] = map[string]interface{}{
			"host":     "smtp.qq.com",
			"port":     "587",
			"secure":   "tls",
			"username": "",
			"password": "",
		}
	}
	if _, ok := emailCfg["tpl"]; !ok {
		emailCfg["tpl"] = map[string]interface{}{
			"test_title":          "【测试邮件标题】",
			"test_body":           "当您看到这封邮件说明邮件配置正确了！",
			"user_reg_title":      "注册验证码",
			"user_reg_body":       "注册验证码为：{$code}，请在{$time}分钟内完成验证。",
			"user_bind_title":     "绑定验证码",
			"user_bind_body":      "绑定验证码为：{$code}，请在{$time}分钟内完成验证。",
			"user_findpass_title": "找回密码验证码",
			"user_findpass_body":  "找回验证码为：{$code}，请在{$time}分钟内完成验证。",
		}
	}

	// Build extends list (only Phpmailer supported)
	extList := g.Map{
		"phpmailer": "PhpMailer",
	}

	RenderAdminTpl(r, "admin/system/configemail.html", g.Map{
		"config": ensureConfigSections(loadMaccmsConfig(), "email"),
		"extends": g.Map{
			"ext_list": extList,
			"ext_html": "",
		},
		"title": "邮件发送配置",
	})
}

// TestEmail handles the test email sending.
// Mirrors the PHP maccmsv10 System::test_email controller.
func (c *AdminController) TestEmail(r *ghttp.Request) {
	emailType := strings.ToLower(r.Get("type").String())
	to := r.Get("test").String()
	nick := r.Get("nick").String()

	if emailType == "" {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "请先选择发送方式"})
		return
	}
	if to == "" {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "请填写测试收件地址"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "配置文件不存在"})
		return
	}
	emailCfg, _ := cfgData["email"].(map[string]interface{})
	if emailCfg == nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "邮件配置不存在，请先保存配置"})
		return
	}

	// Get SMTP config from email[type] sub-config
	typeCfg, _ := emailCfg[emailType].(map[string]interface{})
	if typeCfg == nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "发送方式配置不存在"})
		return
	}

	// Get email templates
	tplCfg, _ := emailCfg["tpl"].(map[string]interface{})
	title := "测试邮件"
	body := "这是一封测试邮件"
	if tplCfg != nil {
		if t, ok := tplCfg["test_title"].(string); ok && t != "" {
			title = t
		}
		if b, ok := tplCfg["test_body"].(string); ok && b != "" {
			body = b
		}
	}

	// Get site name for template variable replacement
	siteCfg, _ := cfgData["site"].(map[string]interface{})
	siteName := "MacCMS"
	if siteCfg != nil {
		if sn, ok := siteCfg["site_name"].(string); ok && sn != "" {
			siteName = sn
		}
	}

	// Replace template variables
	title = strings.ReplaceAll(title, "{$maccms.site_name}", siteName)
	body = strings.ReplaceAll(body, "{$maccms.site_name}", siteName)
	if nick == "" {
		nick = siteName
	}

	// Build email config
	emailConfig := utils.EmailConfig{
		Host:     getStr(typeCfg, "host"),
		Port:     getStr(typeCfg, "port"),
		Username: getStr(typeCfg, "username"),
		Password: getStr(typeCfg, "password"),
		Secure:   getStr(typeCfg, "secure"),
		Nick:     nick,
	}

	// Send email
	err := utils.SendMail(to, title, body, emailConfig)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "发送失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "发送成功"})
}

// ConfigCollect handles the collect configuration page with embedded API and interface forms.
func (c *AdminController) ConfigCollect(r *ghttp.Request) {
	if r.Method == "POST" {
		// Determine which sub-form was submitted
		action := r.Get("action").String()
		if action == "api" {
			c.ConfigApi(r)
			return
		}
		if action == "interface" {
			c.ConfigInterface(r)
			return
		}
		// Default: save collect config
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		collectMap := mergeCollectPostConfig(r, gconv.Map(cfgData["collect"]))
		collectMap["_rules_v2"] = "1"
		cfgData["collect"] = collectMap

		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		ResetMaccmsConfigCache()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	// GET: render config page with config, api, and interface sub-forms
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	// Ensure all three sub-configs have all sections/keys set to default ""
	// so nested `index (index (index .config X) section) key` in templates
	// never fails with "index of untyped nil" on first load.
	collectMap := ensureCfgTopLevel(cfgData, "collect")
	ensureCollectDefaults(collectMap)
	apiMap := ensureCfgTopLevel(cfgData, "api")
	ensureSectionDefaults(apiMap, apiSections, apiDefaults)
	ifaceMap := ensureCfgTopLevel(cfgData, "interface")
	ensureFlatDefaults(ifaceMap, ifaceDefaults)

	RenderAdminTpl(r, "admin/system/configcollect.html", g.Map{
		"title":                       "采集参数配置",
		"config":                      cfgData,
		"form_action_configapi":       config.GetInstance().GetAdminPath() + "/system/configapi",
		"form_action_configinterface": config.GetInstance().GetAdminPath() + "/system/configinterface",
	})
}

// ConfigApi handles the API configuration page (GET renders template, POST saves config).
// Mirrors the PHP maccmsv10 System::configapi controller.
func (c *AdminController) ConfigApi(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		// Build api config from form POST
		apiCfg := g.Map{}
		apiSections := []string{"vod", "art", "actor", "role", "website", "manga", "publicapi"}
		for _, section := range apiSections {
			dataformat := strings.ToLower(strings.TrimSpace(getPostStr(r, "api["+section+"][dataformat]")))
			if dataformat != "xml" {
				dataformat = "json"
			}
			apiCfg[section] = g.Map{
				"status":     getPostStr(r, "api["+section+"][status]"),
				"charge":     getPostStr(r, "api["+section+"][charge]"),
				"pagesize":   getPostStr(r, "api["+section+"][pagesize]"),
				"imgurl":     getPostStr(r, "api["+section+"][imgurl]"),
				"typefilter": getPostStr(r, "api["+section+"][typefilter]"),
				"datafilter": getPostStr(r, "api["+section+"][datafilter]"),
				"cachetime":  getPostStr(r, "api["+section+"][cachetime]"),
				"auth":       getPostStr(r, "api["+section+"][auth]"),
				"dataformat": dataformat,
			}
			if section == "vod" {
				vodMap := apiCfg[section].(g.Map)
				vodMap["detail_inc_hits"] = getPostStr(r, "api["+section+"][detail_inc_hits]")
				vodMap["from"] = getPostStr(r, "api["+section+"][from]")
			}
		}
		cfgData["api"] = apiCfg

		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	// GET: render config page
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	// Ensure api section defaults exist, otherwise nested index access in
	// configapi.html fails with "index of untyped nil".
	apiMap := ensureCfgTopLevel(cfgData, "api")
	ensureSectionDefaults(apiMap, apiSections, apiDefaults)

	RenderAdminTpl(r, "admin/system/configapi.html", g.Map{
		"title":  "开放API接口",
		"config": cfgData,
	})
}

// AppSystemForm renders and saves the APP module switches and disclaimer in
// maccms_config.json, preserving unrelated APP configuration keys.
func (c *AdminController) AppSystemForm(r *ghttp.Request) {
	settings := g.Map{}
	if r.Method == http.MethodPost {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		for key, value := range r.GetMap() {
			name := gconv.String(key)
			if strings.HasPrefix(name, "system_") && (strings.HasSuffix(name, "_status") || name == "system_disclaimer") {
				settings[name] = gconv.String(value)
			}
		}
		for _, key := range []string{"system_vod_status", "system_drama_status", "system_live_status", "system_novel_status", "system_manga_status", "system_disclaimer"} {
			if _, exists := settings[key]; !exists {
				if key == "system_disclaimer" {
					settings[key] = ""
				} else {
					settings[key] = "0"
				}
			}
		}
		for key, value := range settings {
			cfgData[key] = value
		}
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		ResetMaccmsConfigCache()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	if cfgData := loadMaccmsConfig(); cfgData != nil {
		for _, key := range []string{"system_vod_status", "system_drama_status", "system_live_status", "system_novel_status", "system_manga_status", "system_disclaimer"} {
			settings[key] = gconv.String(cfgData[key])
		}
	}
	for _, key := range []string{"system_vod_status", "system_drama_status", "system_live_status", "system_novel_status", "system_manga_status"} {
		if settings[key] == "" {
			settings[key] = "1"
		}
	}
	modules := []g.Map{
		{"key": "vod", "label": "视频模块"},
		{"key": "drama", "label": "短剧模块"},
		{"key": "live", "label": "直播模块"},
		{"key": "novel", "label": "小说模块"},
		{"key": "manga", "label": "漫画模块"},
	}
	RenderAdminTpl(r, "admin/idsapp/system_form.html", g.Map{
		"title":    "APP 系统配置",
		"settings": settings,
		"modules":  modules,
		"save_url": config.GetInstance().GetAdminPath() + "/idsapp/save_system_form",
	})
}

// ConfigInterface handles the interface configuration page (GET renders template, POST saves config).
// Mirrors the PHP maccmsv10 System::configinterface controller.
func (c *AdminController) ConfigInterface(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		// Build interface config from form POST
		interfaceCfg := g.Map{
			"status":      getPostStr(r, "interface[status]"),
			"pass":        getPostStr(r, "interface[pass]"),
			"mid":         getPostStr(r, "interface[mid]"),
			"vodtype":     getPostStr(r, "interface[vodtype]"),
			"dramatype":   getPostStr(r, "interface[dramatype]"),
			"arttype":     getPostStr(r, "interface[arttype]"),
			"actortype":   getPostStr(r, "interface[actortype]"),
			"websitetype": getPostStr(r, "interface[websitetype]"),
			"mangatype":   getPostStr(r, "interface[mangatype]"),
		}

		// 密码长度验证：启用状态下密码至少16位，对齐 PHP 版 strlen($pass) < 16
		if interfaceCfg["status"] == "1" && len(interfaceCfg["pass"].(string)) < 16 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "启用状态下密码长度不能少于16位"})
			return
		}

		// 文本替换处理：保存时将 \r 替换为 #，清除 \n，对齐 PHP mac_replace_text($text, 2)
		interfaceCfg["vodtype"] = utils.MacReplaceText(interfaceCfg["vodtype"].(string), 2)
		interfaceCfg["dramatype"] = utils.MacReplaceText(interfaceCfg["dramatype"].(string), 2)
		interfaceCfg["arttype"] = utils.MacReplaceText(interfaceCfg["arttype"].(string), 2)
		interfaceCfg["actortype"] = utils.MacReplaceText(interfaceCfg["actortype"].(string), 2)
		interfaceCfg["websitetype"] = utils.MacReplaceText(interfaceCfg["websitetype"].(string), 2)
		interfaceCfg["mangatype"] = utils.MacReplaceText(interfaceCfg["mangatype"].(string), 2)

		cfgData["interface"] = interfaceCfg

		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}

		// 刷新接口类型缓存，对齐 PHP mac_interface_type()
		refreshInterfaceTypeCache(cfgData)

		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	// GET: render config page
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	// Ensure interface defaults exist, otherwise nested index access and
	// {{.config.interface.xxx}} dot access fail.
	ifaceMap := ensureCfgTopLevel(cfgData, "interface")
	ensureFlatDefaults(ifaceMap, ifaceDefaults)

	RenderAdminTpl(r, "admin/system/configinterface.html", g.Map{
		"title":  "站外入库接口",
		"config": cfgData,
	})
}

// refreshInterfaceTypeCache 刷新接口类型缓存，对齐 PHP 版 mac_interface_type()。
// 解析 interface 配置中的类型映射，构建 type_id 索引缓存。
func refreshInterfaceTypeCache(cfgData g.Map) {
	// 读取接口配置
	ifaceCfg, ok := cfgData["interface"].(map[string]interface{})
	if !ok {
		return
	}

	// 解析类型映射
	typeMap := g.Map{
		"vodtype":     parseInterfaceTypes(getStr(ifaceCfg, "vodtype")),
		"dramatype":   parseInterfaceTypes(getStr(ifaceCfg, "dramatype")),
		"arttype":     parseInterfaceTypes(getStr(ifaceCfg, "arttype")),
		"actortype":   parseInterfaceTypes(getStr(ifaceCfg, "actortype")),
		"websitetype": parseInterfaceTypes(getStr(ifaceCfg, "websitetype")),
		"mangatype":   parseInterfaceTypes(getStr(ifaceCfg, "mangatype")),
	}

	// 从数据库获取分类名到ID的映射
	typeList := loadTypeList()
	typeNames := map[string]string{}
	for _, v := range typeList {
		if name, ok := v["type_name"].(string); ok {
			if id, ok := v["type_id"].(string); ok {
				typeNames[name] = id
			}
		}
	}

	// 将类型名转换为类型ID
	for key, mapping := range typeMap {
		if m, ok := mapping.(map[string]string); ok {
			for k, v := range m {
				if id, exists := typeNames[v]; exists {
					m[k] = id
				}
			}
			typeMap[key] = m
		}
	}

	// 缓存到配置中（实际 PHP 版本缓存到 Cache，这里简化处理）
	cfgData["_interface_type_cache"] = typeMap
}

// parseInterfaceTypes 解析接口类型配置字符串。
// 格式：type_name=type_id#type_name=type_id#...
// 对齐 PHP 版 mac_interface_type() 中的 explode('#', $type) 和 explode('=', $v)。
func parseInterfaceTypes(text string) map[string]string {
	result := map[string]string{}
	text = strings.ReplaceAll(text, "\r", "")
	text = strings.ReplaceAll(text, "\n", "")
	parts := strings.Split(text, "#")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			key := strings.TrimSpace(kv[0])
			val := strings.TrimSpace(kv[1])
			if key != "" && val != "" {
				result[val] = key
			}
		}
	}
	return result
}

// getPostStr extracts a string value from POST form data.
func getPostStr(r *ghttp.Request, key string) string {
	// GoFrame v2's parseForm uses gstr.Parse to convert PHP-style array
	// params (e.g. interface[status]=1) into nested maps ({interface:{status:"1"}}).
	// So r.Get("interface[status]") returns empty because it looks for the
	// literal key "interface[status]" in the nested map.
	// Fix: access r.Request.PostForm directly which preserves original key names.
	// Calling r.GetForm() triggers parseForm() which populates r.Request.PostForm.
	r.GetForm("_")
	if r.Request.PostForm != nil {
		if v := r.Request.PostForm.Get(key); v != "" {
			return v
		}
	}
	return r.Get(key).String()
}

// ensureCfgTopLevel ensures cfgData has the named top-level key as a non-nil
// g.Map, returning that map so the caller can fill further defaults.
func ensureCfgTopLevel(cfgData g.Map, key string) g.Map {
	if _, ok := cfgData[key]; !ok {
		cfgData[key] = g.Map{}
	}
	top, isMap := cfgData[key].(g.Map)
	if !isMap {
		top = g.Map{}
		cfgData[key] = top
	}
	return top
}

// ensureSectionDefaults ensures that every section (e.g. "vod", "art") inside
// `rootMap` (a map returned by ensureCfgTopLevel) is itself a g.Map and that
// every key listed in `defaults` is present, defaulting to "".  This prevents
// Go templates from failing with "index of untyped nil" when a config key has
// never been explicitly saved.
func ensureSectionDefaults(rootMap g.Map, sections []string, defaults []string) {
	for _, section := range sections {
		if _, has := rootMap[section]; !has {
			rootMap[section] = g.Map{}
		}
		sectionMap, isMap := rootMap[section].(g.Map)
		if !isMap {
			sectionMap = g.Map{}
			rootMap[section] = sectionMap
		}
		for _, key := range defaults {
			if _, hasKey := sectionMap[key]; !hasKey {
				sectionMap[key] = ""
			}
		}
	}
}

func ensureCollectDefaults(rootMap g.Map) {
	forceDefaults := gconv.String(rootMap["_rules_v2"]) != "1"
	for _, section := range collectSections {
		if _, has := rootMap[section]; !has {
			rootMap[section] = g.Map{}
		}
		sectionMap, isMap := rootMap[section].(g.Map)
		if !isMap {
			sectionMap = g.Map{}
			rootMap[section] = sectionMap
		}
		for _, key := range collectDefaults {
			if _, hasKey := sectionMap[key]; !hasKey {
				if rules, ok := collectRuleDefaults[section]; ok {
					if dv, ok2 := rules[key]; ok2 {
						sectionMap[key] = dv
						continue
					}
				}
				if key == "score" {
					sectionMap[key] = "0"
					continue
				}
				sectionMap[key] = ""
			}
		}

		// Apply maccms10 defaults when rule config is missing/empty/legacy-broken.
		rules, ok := collectRuleDefaults[section]
		if !ok {
			continue
		}
		normalizeRuleDefault := func(key string) {
			def := rules[key]
			val, _ := sectionMap[key].(string)
			val = strings.TrimSpace(val)
			if forceDefaults {
				sectionMap[key] = def
				return
			}
			if val == "" {
				sectionMap[key] = def
				return
			}
			// Legacy broken global defaults.
			if key == "inrule" && val == ",a" && def != ",a" {
				sectionMap[key] = def
			}
			if key == "uprule" && val == "," && def != "," {
				sectionMap[key] = def
			}
			// Migrate old single-value vod uprule default to the new default set.
			if key == "uprule" && val == ",a" && def != ",a" {
				sectionMap[key] = def
			}
		}
		normalizeRuleDefault("inrule")
		normalizeRuleDefault("uprule")
	}
}

// ensureFlatDefaults ensures every key listed in `defaults` is present in
// `rootMap` with an empty string default value.  Used for single-level maps
// like .config.interface.
func ensureFlatDefaults(rootMap g.Map, defaults []string) {
	for _, key := range defaults {
		if _, has := rootMap[key]; !has {
			rootMap[key] = ""
		}
	}
}

var (
	collectSections = []string{"vod", "art", "actor", "role", "website", "comment", "manga", "drama", "words"}
	collectDefaults = []string{"status", "hits_rnd", "hits_start", "hits_end",
		"updown_rnd", "updown_start", "updown_end",
		"score_rnd", "score_start", "score_end", "score",
		"auto_tag", "tag", "class_filter", "psename", "psernd",
		"psesyn", "pseplayer", "psearea", "pselang", "pic", "sync_pic", "url",
		"inrule", "uprule", "urlrole", "filter", "namewords", "thesaurus",
		"playerwords", "areawords", "langwords", "words"}
	// maccms10 default selections for collect inrule/uprule (per section).
	collectRuleDefaults = map[string]map[string]string{
		"vod":     {"inrule": ",f,g", "uprule": ",a,j,k,u,v"},
		"art":     {"inrule": ",b", "uprule": ",a,d"},
		"actor":   {"inrule": ",a", "uprule": ",a,b,c"},
		"role":    {"inrule": ",a", "uprule": ",a,b,c"},
		"website": {"inrule": ",a", "uprule": ","},
		"comment": {"inrule": ",b", "uprule": ","},
		"manga":   {"inrule": ",a", "uprule": ",a"},
		"drama":   {"inrule": ",a", "uprule": ",a"},
	}
	apiSections = []string{"vod", "art", "actor", "role", "website", "manga", "publicapi"}
	apiDefaults = []string{"status", "charge", "pagesize", "imgurl", "typefilter",
		"datafilter", "cachetime", "auth", "detail_inc_hits", "from", "dataformat"}
	ifaceDefaults = []string{"status", "pass", "mid", "vodtype",
		"dramatype", "arttype", "actortype", "websitetype", "mangatype"}
)

// ConfigSms handles the SMS configuration page (GET renders template, POST saves config).
// Mirrors the PHP maccmsv10 System::configsms controller.
func (c *AdminController) ConfigSms(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}

		// Build sms config from form POST
		smsCfg := g.Map{
			"type":              getPostStr(r, "sms[type]"),
			"sign":              getPostStr(r, "sms[sign]"),
			"tpl_code_reg":      getPostStr(r, "sms[tpl_code_reg]"),
			"tpl_code_bind":     getPostStr(r, "sms[tpl_code_bind]"),
			"tpl_code_findpass": getPostStr(r, "sms[tpl_code_findpass]"),
			"aliyun": g.Map{
				"appid":  getPostStr(r, "sms[aliyun][appid]"),
				"appkey": getPostStr(r, "sms[aliyun][appkey]"),
			},
		}
		cfgData["sms"] = smsCfg

		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	// GET: render config page
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	if _, ok := cfgData["sms"]; !ok {
		cfgData["sms"] = g.Map{
			"type":              "aliyun",
			"sign":              "",
			"tpl_code_reg":      "",
			"tpl_code_bind":     "",
			"tpl_code_findpass": "",
			"aliyun": g.Map{
				"appid":  "",
				"appkey": "",
			},
		}
	}

	// Build extends list (only Aliyun SMS supported)
	extList := g.Map{
		"aliyun": "阿里云短信",
	}

	RenderAdminTpl(r, "admin/system/configsms.html", g.Map{
		"extends": g.Map{
			"ext_list": extList,
			"ext_html": "",
		},
		"title":  "短信发送配置",
		"config": cfgData,
	})
}

// TestSms handles the test SMS sending.
func (c *AdminController) TestSms(r *ghttp.Request) {
	smsType := strings.ToLower(r.Get("type").String())
	phone := r.Get("phone").String()
	templateCode := r.Get("template_code").String()

	if smsType == "" {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "请先选择短信服务商"})
		return
	}
	if phone == "" {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "请填写测试手机号"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "配置文件不存在"})
		return
	}
	smsCfg, _ := cfgData["sms"].(map[string]interface{})
	if smsCfg == nil {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "短信配置不存在，请先保存配置"})
		return
	}

	// Determine which template code to use
	if templateCode == "" {
		switch r.Get("tpl_type").String() {
		case "reg":
			templateCode = getStr(smsCfg, "tpl_code_reg")
		case "bind":
			templateCode = getStr(smsCfg, "tpl_code_bind")
		case "findpass":
			templateCode = getStr(smsCfg, "tpl_code_findpass")
		default:
			templateCode = getStr(smsCfg, "tpl_code_reg")
		}
	}

	if templateCode == "" {
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "模板编号未配置"})
		return
	}

	// Build template params
	code := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	templateParams := fmt.Sprintf(`{"code":"%s"}`, code)

	// Get sign
	sign := getStr(smsCfg, "sign")

	switch smsType {
	case "aliyun":
		aliyunCfg, _ := smsCfg["aliyun"].(map[string]interface{})
		if aliyunCfg == nil {
			r.Response.WriteJson(g.Map{"code": 1001, "msg": "阿里云短信配置不存在"})
			return
		}
		smsConfig := utils.AliyunSMSConfig{
			AppKey:    getStr(aliyunCfg, "appid"),
			AppSecret: getStr(aliyunCfg, "appkey"),
			Sign:      sign,
		}
		result, err := utils.SendAliyunSMS(phone, templateCode, templateParams, smsConfig)
		if err != nil {
			msg := err.Error()
			if result != nil {
				msg = result.Message
			}
			r.Response.WriteJson(g.Map{"code": 1001, "msg": "发送失败: " + msg})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "发送成功，验证码：" + code})
	default:
		r.Response.WriteJson(g.Map{"code": 1001, "msg": "不支持的短信服务商: " + smsType})
	}
}

// getStr safely extracts a string from a map[string]interface{}.
func getStr(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// ===================== 欢迎页面 (对齐 PHP admin/Index/welcome) =====================

// welcomeDashboardCache 缓存仪表盘统计数据，避免每次刷新都查库
var (
	welcomeDashboardCacheMu sync.Mutex
	welcomeDashboardCache   g.Map
	welcomeDashboardCacheAt time.Time
)

// getAdminDashboardData 汇总仪表盘统计数据（用户/订单/访问/注册）
func getAdminDashboardData() g.Map {
	welcomeDashboardCacheMu.Lock()
	defer welcomeDashboardCacheMu.Unlock()
	if welcomeDashboardCache != nil && time.Since(welcomeDashboardCacheAt) < 60*time.Second {
		return welcomeDashboardCache
	}

	data := g.Map{
		"total_user":              0,
		"audit_user":              0,
		"today_income":            "0.00",
		"today_money_get":         "0.00",
		"today_visit":             0,
		"today_visit_count":       0,
		"visit_dates":             []string{},
		"visit_counts":            []int{},
		"reg_dates":               []string{},
		"reg_counts":              []int{},
		"reg_change":              "0.00%",
		"analytics_table_missing": 0,
		"analytics_enabled":       0,
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		welcomeDashboardCache = data
		welcomeDashboardCacheAt = time.Now()
		return data
	}
	ctx := context.Background()

	prefix := config.GetInstance().Database.Prefix

	// 用户总数 / 已审核
	if cnt, e := db.Model(prefix + "user").Count(); e == nil {
		data["total_user"] = cnt
	}
	if cnt, e := db.Model(prefix+"user").Where("user_status", 1).Count(); e == nil {
		data["audit_user"] = cnt
	}

	// 本日入金
	todayStart := time.Now().Truncate(24 * time.Hour).Unix()
	if row, e := db.Model(prefix+"order").Where("order_pay_time>=?", todayStart).Where("order_status", 1).Fields("SUM(order_price) as total").One(); e == nil && row != nil {
		if v := row["total"]; v != nil {
			val := fmt.Sprintf("%.2f", toFloat(v))
			data["today_income"] = val
			data["today_money_get"] = val
		}
	}

	// 近 7 日访问 UV（带缓存，优先聚合表，缺失回查明细）
	dates, counts := cachedDailyUv(db, ctx, 7)
	data["visit_dates"] = dates
	data["visit_counts"] = counts
	if len(counts) > 0 {
		data["today_visit"] = counts[len(counts)-1]
		data["today_visit_count"] = counts[len(counts)-1]
	}

	// 近 7 日注册量
	regDates, regCounts, regChange := dailyRegistrations(db, ctx, 7)
	data["reg_dates"] = regDates
	data["reg_counts"] = regCounts
	data["reg_change"] = regChange

	welcomeDashboardCache = data
	welcomeDashboardCacheAt = time.Now()
	return data
}

// cachedDailyUv 返回近 n 天的 UV（日期+数量），优先聚合表，缺失回退明细表
func cachedDailyUv(db gdb.DB, ctx context.Context, n int) ([]string, []int) {
	dates := make([]string, 0, n)
	counts := make([]int, 0, n)
	now := time.Now()
	for i := n - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		dates = append(dates, d)
		counts = append(counts, 0)
	}
	prefix := config.GetInstance().Database.Prefix
	// 尝试聚合表
	if rows, err := db.Model(prefix + "analytics_day_overview").Fields("stat_date as date, uv").All(); err == nil && len(rows) > 0 {
		m := map[string]int{}
		for _, row := range rows {
			m[row["date"].String()] = row["uv"].Int()
		}
		for i, d := range dates {
			if v, ok := m[d]; ok {
				counts[i] = v
			}
		}
		return dates, counts
	}
	// 回退明细表
	if rows, err := db.Model(prefix + "analytics_pageview").Fields("stat_date as d, COUNT(DISTINCT visitor_id) as uv").Group("d").All(); err == nil && len(rows) > 0 {
		m := map[string]int{}
		for _, row := range rows {
			m[row["d"].String()] = row["uv"].Int()
		}
		for i, d := range dates {
			if v, ok := m[d]; ok {
				counts[i] = v
			}
		}
	}
	return dates, counts
}

// dailyRegistrations 返回近 n 天注册量及环比
func dailyRegistrations(db gdb.DB, ctx context.Context, n int) ([]string, []int, string) {
	dates := make([]string, 0, n)
	counts := make([]int, 0, n)
	now := time.Now()
	for i := n - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		dates = append(dates, d)
		counts = append(counts, 0)
	}
	prefix := config.GetInstance().Database.Prefix
	if rows, err := db.Model(prefix + "user").Fields("DATE(FROM_UNIXTIME(user_reg_time)) as d, COUNT(*) as c").Group("d").All(); err == nil && len(rows) > 0 {
		m := map[string]int{}
		for _, row := range rows {
			m[row["d"].String()] = row["c"].Int()
		}
		for i, d := range dates {
			if v, ok := m[d]; ok {
				counts[i] = v
			}
		}
	}
	change := "0.00%"
	if len(counts) >= 2 {
		prev, cur := counts[len(counts)-2], counts[len(counts)-1]
		if prev > 0 {
			change = fmt.Sprintf("%+.2f%%", float64(cur-prev)/float64(prev)*100)
		} else if cur > 0 {
			change = "+100.00%"
		}
	}
	return dates, counts, change
}

// buildWelcomeSystemStatus collects the operating system and Go runtime data for the welcome page.
func readMemInfoMB() (used, total int) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	var memTotal, memAvailable int
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "MemTotal:")), "%d", &memTotal)
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "MemAvailable:")), "%d", &memAvailable)
		}
	}
	if memTotal > 0 {
		total = memTotal / 1024
		used = (memTotal - memAvailable) / 1024
	}
	return
}

func buildWelcomeSystemStatus() g.Map {
	hostname, _ := os.Hostname()
	disks := []g.Map{}
	for _, mount := range []string{"/", "/home"} {
		pct := diskUsedPct(mount)
		if pct > 0 {
			disks = append(disks, g.Map{"name": mount, "total": "", "free": "", "used": int(pct), "color": "#1E9FFF"})
		}
	}
	memUsed, memTotal := readMemInfoMB()
	memUsage := 0
	if memTotal > 0 {
		memUsage = memUsed * 100 / memTotal
	}
	return g.Map{
		"os_name":             hostOSName() + " (" + runtime.GOARCH + ")",
		"hostname":            hostname,
		"os_date":             time.Now().Format("2006-01-02 15:04:05"),
		"upload_max_filesize": "不限",
		"cpu":                 0,
		"cpu_usage":           0,
		"memory":              memUsage,
		"mem_usage":           memUsage,
		"mem_used":            memUsed,
		"mem_total":           memTotal,
		"disk":                disks,
		"go_version":          runtime.Version(),
		"server":              "Go " + runtime.Version(),
		"curl_status":         "开启",
		"gd_status":           "开启",
	}
}

// CheckCache 检查是否存在配置缓存（AJAX）
// 返回值兼容后台 index 页轮询：有缓存返回 "haved"，否则返回 "no"。
func (c *AdminController) CheckCache(r *ghttp.Request) {
	exists := false
	for _, p := range []string{"runtime/cache", "runtime/temp"} {
		if gfile.Exists(p) {
			exists = true
			break
		}
	}
	if exists {
		r.Response.Write("haved")
		return
	}
	r.Response.Write("no")
}

// ClearCache 清理运行时缓存（AJAX）
func (c *AdminController) ClearCache(r *ghttp.Request) {
	for _, p := range []string{"runtime/cache", "runtime/temp"} {
		if gfile.Exists(p) {
			gfile.Remove(p)
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "缓存已清理"})
}

// ===================== 自定义菜单配置 (对齐 PHP admin/Index/quickmenu) =====================

// toFloat 将任意值转为 float64
func toFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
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

// ConfigPay 支付参数配置（GET 读取 / POST 保存 pay 段）。
func preservePaymentSecrets(oldPay, newPay map[string]interface{}) {
	secretKeys := []string{"appkey", "app_private_key", "alipay_public_key", "appsecret", "secret_key"}
	for provider, oldVal := range oldPay {
		oldChannel, _ := oldVal.(map[string]interface{})
		newVal, exists := newPay[provider]
		if !exists || oldChannel == nil {
			continue
		}
		newChannel, _ := newVal.(map[string]interface{})
		if newChannel == nil {
			continue
		}
		for _, secret := range secretKeys {
			oldSecret := strings.TrimSpace(gconv.String(oldChannel[secret]))
			if oldSecret == "" {
				continue
			}
			if strings.TrimSpace(gconv.String(newChannel[secret])) == "" {
				newChannel[secret] = oldChannel[secret]
			}
		}
	}
}

func (c *AdminController) ConfigPay(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		newPay := parseFormSection(r, "pay")
		if len(newPay) == 0 {
			newPay["open"] = "0"
		}
		oldPay, _ := cfgData["pay"].(map[string]interface{})
		if oldPay != nil {
			preservePaymentSecrets(oldPay, newPay)
			// Preserve channel/section maps not present in this POST to avoid wiping
			// configs (e.g. codepay/zhapay/jeepay or future channels).
			for k, oldVal := range oldPay {
				if _, exists := newPay[k]; exists {
					continue
				}
				if _, isMap := oldVal.(map[string]interface{}); isMap {
					newPay[k] = oldVal
				}
			}
		}
		cfgData["pay"] = newPay
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	// 对齐 maccms10：支付配置页重定向到“对接与账号”中的支付 tab。
	r.Response.RedirectTo(config.GetInstance().AdminPath + "/system/configconnect?tab=pay")
}

// ===================== 会员参数配置 (对齐 PHP System/configuser) =====================

// ConfigUser 会员参数配置（GET 读取 / POST 保存 user 段）
func (c *AdminController) ConfigUser(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		userCfg := parseFormSection(r, "user")
		oldUserCfg, _ := cfgData["user"].(map[string]interface{})
		if oldUserCfg != nil {
			for _, key := range []string{"status", "reg_open", "reg_status", "reg_verify", "login_verify", "reg_num", "trysee", "vod_points_type", "art_points_type", "manga_points_type", "drama_points_type", "filter_words"} {
				if _, exists := userCfg[key]; !exists {
					userCfg[key] = oldUserCfg[key]
				}
			}
		}
		cfgData["user"] = userCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configuser.html", g.Map{
		"config": cfgData,
		"title":  "会员参数配置",
	})
}

// ===================== 资源、链接与播放 (ConfigUpload + ConfigPlay + ConfigUrl) =====================

// ConfigUpload 资源、链接与播放页面。GET 渲染三个 tab，POST 保存 upload 段。
func (c *AdminController) ConfigUpload(r *ghttp.Request) {
	if r.Method == http.MethodPost {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		cfgData["upload"] = parseFormSection(r, "upload")
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	tempOK := false
	if f, err := os.CreateTemp("", "maccms-write-*"); err == nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		tempOK = true
	}
	RenderAdminTpl(r, "admin/system/configupload.html", g.Map{
		"config": ensureConfigSections(loadMaccmsConfig(), "upload", "url", "play"),
		"extends": g.Map{
			"ext_html": "",
		},
		"form_action_configupload": config.GetInstance().GetAdminPath() + "/system/configupload",
		"form_action_configurl":    config.GetInstance().GetAdminPath() + "/system/configurl",
		"form_action_configplay":   config.GetInstance().GetAdminPath() + "/system/configplay",
		"temp_write_ok":            tempOK,
		"title":                    "资源、链接与播放",
	})
}

// ConfigPlay 播放器配置（POST 保存 play 段）
func (c *AdminController) ConfigPlay(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		cfgData["play"] = parseFormSection(r, "play")
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
}

// ConfigUrl URL 规则配置（POST 保存 url 段）
func (c *AdminController) ConfigSeo(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		seoPost := gconv.Map(r.Get("seo").Map())
		if len(seoPost) == 0 {
			// fallback: flat
			seoPost = gconv.Map(r.Get("seo"))
		}
		// normalize nested maps
		seo := g.Map{}
		for k, v := range seoPost {
			seo[k] = gconv.Map(v)
		}
		// also accept direct keys
		for _, k := range []string{"site_name", "site_keywords", "site_description"} {
			if seo[k] == nil {
				if v := r.Get("seo[" + k + "]").String(); v != "" {
					seo[k] = v
				}
			}
		}
		cfgData["seo"] = seo
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		ResetMaccmsConfigCache()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/system/config?tab=seo")
}

func (c *AdminController) ConfigAiSeo(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		old, _ := cfgData["ai_seo"].(map[string]interface{})
		if old == nil {
			old = map[string]interface{}{}
		}
		post := gconv.Map(r.Get("ai_seo").Map())
		row := g.Map{}
		for k, v := range post {
			row[k] = gconv.String(v)
		}
		// keep existing key if not submitted
		if strings.TrimSpace(gconv.String(row["api_key"])) == "" {
			if v, ok := old["api_key"].(string); ok {
				row["api_key"] = v
			} else {
				row["api_key"] = ""
			}
		}
		cfgData["ai_seo"] = row
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		ResetMaccmsConfigCache()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/system/config?tab=aiseo")
}

func (c *AdminController) ConfigAiCover(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		old, _ := cfgData["ai_cover"].(map[string]interface{})
		if old == nil {
			old = map[string]interface{}{}
		}
		post := gconv.Map(r.Get("ai_cover").Map())
		row := g.Map{}
		for k, v := range post {
			row[k] = gconv.String(v)
		}
		if strings.TrimSpace(gconv.String(row["api_key"])) == "" {
			if v, ok := old["api_key"].(string); ok {
				row["api_key"] = v
			} else {
				row["api_key"] = ""
			}
		}
		cfgData["ai_cover"] = row
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		ResetMaccmsConfigCache()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/system/config?tab=aicover")
}

func (c *AdminController) ConfigUrl(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		cfgData["url"] = parseFormSection(r, "url")
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
}

// ===================== AI 搜索配置 (对齐 PHP System/configaisearch) =====================

// ConfigAiSearch AI 智能搜索 + 外部数据源联邦配置
func (c *AdminController) ConfigAiSearch(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		aiCfg := parseFormSection(r, "ai_search")
		// api_key 留空保留旧值
		if aiCfg["api_key"] == "" {
			if old, ok := cfgData["ai_search"].(map[string]interface{}); ok {
				if v, ok := old["api_key"]; ok {
					aiCfg["api_key"] = v
				}
			}
		}
		// 数值钳制
		aiCfg["timeout"] = clampStr(fmt.Sprintf("%v", aiCfg["timeout"]), 1, 120, "30")
		aiCfg["rate_limit_window"] = clampStr(fmt.Sprintf("%v", aiCfg["rate_limit_window"]), 1, 3600, "60")
		aiCfg["rate_limit_max"] = clampStr(fmt.Sprintf("%v", aiCfg["rate_limit_max"]), 1, 1000, "20")
		aiCfg["max_question_chars"] = clampStr(fmt.Sprintf("%v", aiCfg["max_question_chars"]), 1, 10000, "500")
		aiCfg["external_max_links"] = clampStr(fmt.Sprintf("%v", aiCfg["external_max_links"]), 1, 20, "5")
		cfgData["ai_search"] = aiCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configaisearch.html", g.Map{
		"config": ensureConfigSections(cfgData, "ai_search"),
		"title":  "AI 搜索配置",
	})
}

// ===================== 后台助手配置 (对齐 PHP System/configassistant + Assistant/chat) =====================

// ConfigAssistant 后台 AI 助手配置（admin_assistant 段）
func (c *AdminController) ConfigAssistant(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		asstCfg := parseFormSection(r, "admin_assistant")
		if asstCfg["api_key"] == "" {
			if old, ok := cfgData["admin_assistant"].(map[string]interface{}); ok {
				if v, ok := old["api_key"]; ok {
					asstCfg["api_key"] = v
				}
			}
		}
		cfgData["admin_assistant"] = asstCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configassistant.html", g.Map{
		"config": ensureConfigSections(cfgData, "admin_assistant"),
		"title":  "后台助手配置",
	})
}

// AssistantChat 后台助手对话接口（OpenAI 兼容 /chat/completions）
func (c *AdminController) AssistantChat(r *ghttp.Request) {
	msg := r.Get("message").String()
	if msg == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "消息不能为空"})
		return
	}
	cfgData := loadMaccmsConfig()
	asst, _ := cfgData["admin_assistant"].(map[string]interface{})
	if asst == nil {
		asst = map[string]interface{}{}
	}
	if gconv.String(asst["enabled"]) == "0" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "后台助手未启用"})
		return
	}

	apiKey := strings.TrimSpace(gconv.String(asst["api_key"]))
	if apiKey == "" && gconv.String(asst["use_ai_search_credentials"]) == "1" {
		if ai, ok := cfgData["ai_search"].(map[string]interface{}); ok {
			apiKey = strings.TrimSpace(gconv.String(ai["api_key"]))
		}
	}
	if apiKey == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未配置助手 API Key"})
		return
	}

	apiBase := strings.TrimRight(strings.TrimSpace(gconv.String(asst["api_base"])), "/")
	if apiBase == "" {
		apiBase = "https://api.openai.com/v1"
	}
	model := strings.TrimSpace(gconv.String(asst["model"]))
	if model == "" {
		model = "gpt-4o-mini"
	}
	maxTokens := gconv.Int(asst["max_tokens"])
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	timeout := gconv.Int(asst["timeout"])
	if timeout <= 0 {
		timeout = 30
	}

	payload := g.Map{
		"model": model,
		"messages": []g.Map{
			{"role": "system", "content": "你是 MacCMS Go 后台助手，请简洁、准确地回答运维和内容管理问题。"},
			{"role": "user", "content": msg},
		},
		"max_tokens": maxTokens,
	}
	body, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeout)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建助手请求失败: " + err.Error()})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "助手请求失败: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("助手接口返回 %d: %s", resp.StatusCode, string(respBody))})
		return
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "解析助手响应失败"})
		return
	}
	if result.Error != nil && result.Error.Message != "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": result.Error.Message})
		return
	}
	if len(result.Choices) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "助手未返回内容"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "success", "reply": result.Choices[0].Message.Content})
}

// ===================== 主题AI (对齐 PHP System/configthemeai) =====================

// ConfigThemeAi 主题设计 AI 配置（theme_ai 段）
func (c *AdminController) ConfigThemeAi(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		themeAiCfg := parseFormSection(r, "theme_ai")
		if themeAiCfg["api_key"] == "" {
			if old, ok := cfgData["theme_ai"].(map[string]interface{}); ok {
				if v, ok := old["api_key"]; ok {
					themeAiCfg["api_key"] = v
				}
			}
		}
		cfgData["theme_ai"] = themeAiCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configthemeai.html", g.Map{
		"config": ensureConfigSections(cfgData, "theme_ai"),
		"title":  "主题AI",
	})
}

// ===================== AI 内容 (对齐 PHP System/configaicontent) =====================

// ConfigAiContent AI 内容标注/生成配置（ai_content 段）
func (c *AdminController) ConfigAiContent(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		aiContentCfg := parseFormSection(r, "ai_content")
		if aiContentCfg["api_key"] == "" {
			if old, ok := cfgData["ai_content"].(map[string]interface{}); ok {
				if v, ok := old["api_key"]; ok {
					aiContentCfg["api_key"] = v
				}
			}
		}
		cfgData["ai_content"] = aiContentCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configaicontent.html", g.Map{
		"config": ensureConfigSections(cfgData, "ai_content"),
		"title":  "AI 内容",
	})
}

// ===================== 对接与账号 (对齐 PHP System/configconnect) =====================

// ConfigConnect 第三方对接配置（connect 段）
func (c *AdminController) ConfigConnect(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		connectCfg := parseFormSection(r, "connect")
		if oldConnect, ok := cfgData["connect"].(map[string]interface{}); ok {
			for provider, oldValue := range oldConnect {
				if newValue, exists := connectCfg[provider]; exists {
					oldProvider, _ := oldValue.(map[string]interface{})
					newProvider, _ := newValue.(map[string]interface{})
					if oldProvider != nil && newProvider != nil && newProvider["secret"] == "" {
						newProvider["secret"] = oldProvider["secret"]
					}
				}
			}
		}
		cfgData["connect"] = connectCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	payCfg := ensureConfigSections(cfgData, "pay", "site")
	channelOrder := []string{"alipay", "alipay_f2f", "weixin", "epay", "codepay", "zhapay", "jeepay"}
	channelNames := map[string]string{
		"alipay":     "支付宝",
		"alipay_f2f": "支付宝当面付",
		"weixin":     "微信支付",
		"epay":       "易支付",
		"codepay":    "码支付",
		"zhapay":     "幻兮支付",
		"jeepay":     "JeePay",
	}
	extList := make([]g.Map, 0, len(channelOrder))
	for _, name := range channelOrder {
		extList = append(extList, g.Map{"key": name, "name": channelNames[name]})
	}
	extHTML := ""
	for _, name := range channelOrder {
		content := renderTemplateWithIncludes("admin/extend/pay/"+name+".html", g.Map{
			"config":    payCfg,
			"http_type": r.GetSchema() + "://",
		})
		if strings.TrimSpace(content) != "" {
			extHTML += content
		} else {
			// fallback: keep page functional even if manual render misses
			if parsed, err := g.View().Parse(r.Context(), "admin/extend/pay/"+name+".html", g.Map{
				"config":    payCfg,
				"http_type": r.GetSchema() + "://",
			}); err == nil {
				extHTML += parsed
			}
		}
	}
	tab := r.Get("tab").String()
	allowTab := map[string]bool{"": true, "weixin": true, "pay": true}
	if !allowTab[tab] {
		tab = ""
	}
	RenderAdminTpl(r, "admin/system/configconnect.html", g.Map{
		"config": ensureConfigSections(cfgData, "connect", "weixin", "pay", "site"),
		"oauth_providers": []g.Map{
			{"key": "github", "title": "GitHub 登录"},
			{"key": "gitee", "title": "Gitee 登录"},
			{"key": "google", "title": "Google 登录"},
		},
		"title":                    "对接与账号",
		"http_type":                r.GetSchema() + "://",
		"extends":                  g.Map{"ext_list": extList, "ext_html": template.HTML(extHTML)},
		"form_action_configweixin": config.GetInstance().AdminPath + "/system/configweixin",
		"form_action_configpay":    config.GetInstance().AdminPath + "/system/configpay",
		"config_merge_tab":         tab,
	})
}

// ===================== Web推送配置 (对齐 PHP System/configpush) =====================

// ConfigPush Web Push 配置（push 段），op=genkey 生成 VAPID 密钥
func (c *AdminController) ConfigPush(r *ghttp.Request) {
	if r.Get("op").String() == "genkey" {
		// VAPID uses an uncompressed P-256 public key and the raw 32-byte
		// private scalar, both base64url encoded without padding.
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "生成 VAPID 密钥失败: " + err.Error()})
			return
		}
		privBytes := make([]byte, 32)
		key.D.FillBytes(privBytes)
		r.Response.WriteJson(g.Map{
			"code": 1,
			"data": g.Map{
				"private_key": base64.RawURLEncoding.EncodeToString(privBytes),
				"public_key":  base64.RawURLEncoding.EncodeToString(elliptic.Marshal(elliptic.P256(), key.X, key.Y)),
			},
		})
		return
	}
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		cfgData["push"] = parseFormSection(r, "push")
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	RenderAdminTpl(r, "admin/system/configpush.html", g.Map{
		"config": ensureConfigSections(cfgData, "push"),
		"title":  "Web推送配置",
	})
}

// ===================== Meilisearch 配置 (对齐 PHP Meilisearch 控制器) =====================

// Meilisearch 全文检索配置（GET 读取 / POST 保存 meilisearch 段）
func (c *AdminController) Meilisearch(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		meiliCfg := parseFormSection(r, "meilisearch")
		// api_key 留空保留旧值
		if meiliCfg["api_key"] == "" {
			if old, ok := cfgData["meilisearch"].(map[string]interface{}); ok {
				if v, ok := old["api_key"]; ok {
					meiliCfg["api_key"] = v
				}
			}
		}
		cfgData["meilisearch"] = meiliCfg
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	meiliCfg, _ := cfgData["meilisearch"].(map[string]interface{})
	if meiliCfg == nil {
		meiliCfg = map[string]interface{}{
			"enabled":    "0",
			"host":       "http://127.0.0.1:7700",
			"index_uid":  "vod",
			"api_key":    "",
			"timeout":    "10",
			"ssl_verify": "1",
		}
	}
	meiliKeySaved := 0
	meiliKeyTail := ""
	if k, ok := meiliCfg["api_key"].(string); ok && k != "" {
		meiliKeySaved = 1
		if len(k) > 4 {
			meiliKeyTail = k[len(k)-4:]
		}
	}
	RenderAdminTpl(r, "admin/meilisearch/index.html", g.Map{
		"cfg":             meiliCfg,
		"meili_key_saved": meiliKeySaved,
		"meili_key_tail":  meiliKeyTail,
		"title":           "Meilisearch 配置",
	})
}

// meiliSettings resolves the saved Meilisearch connection settings.
func meiliSettings() (host, key, uid string, timeout time.Duration) {
	cfgData := loadMaccmsConfig()
	meiliCfg, _ := cfgData["meilisearch"].(map[string]interface{})
	if meiliCfg == nil {
		meiliCfg = map[string]interface{}{}
	}
	host = strings.TrimRight(strings.TrimSpace(gconv.String(meiliCfg["host"])), "/")
	if host == "" {
		host = "http://127.0.0.1:7700"
	}
	key = strings.TrimSpace(gconv.String(meiliCfg["api_key"]))
	uid = strings.TrimSpace(gconv.String(meiliCfg["index_uid"]))
	if uid == "" {
		uid = "vod"
	}
	timeout = time.Duration(gconv.Int(meiliCfg["timeout"])) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return
}

func meiliRequest(method, url, key string, body []byte, timeout time.Duration) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-Meili-API-Key", key)
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, data, nil
}

// MeilisearchStatus Meilisearch 健康检查（AJAX）
func (c *AdminController) MeilisearchStatus(r *ghttp.Request) {
	host, key, _, timeout := meiliSettings()
	status, body, err := meiliRequest(http.MethodGet, host+"/health", key, nil, timeout)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "host": host, "status": "unavailable", "msg": err.Error()})
		return
	}
	if status < 200 || status >= 300 {
		r.Response.WriteJson(g.Map{"code": 0, "host": host, "status": "unavailable", "msg": string(body)})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "host": host, "status": "available"})
}

// MeilisearchSelfcheck Meilisearch 一键自检（AJAX）
func (c *AdminController) MeilisearchSelfcheck(r *ghttp.Request) {
	host, key, uid, timeout := meiliSettings()
	healthCode, healthBody, err := meiliRequest(http.MethodGet, host+"/health", key, nil, timeout)
	if err != nil || healthCode < 200 || healthCode >= 300 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "Meilisearch 不可用", "health": string(healthBody), "error": errString(err)})
		return
	}
	indexCode, indexBody, err := meiliRequest(http.MethodGet, host+"/indexes/"+url.PathEscape(uid), key, nil, timeout)
	if err != nil || indexCode < 200 || indexCode >= 300 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "索引不存在或无法访问", "index": string(indexBody), "error": errString(err)})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "自检通过", "index": uid})
}

// MeilisearchSetup 一键初始化索引（AJAX）
func (c *AdminController) MeilisearchSetup(r *ghttp.Request) {
	host, key, uid, timeout := meiliSettings()
	payload, _ := json.Marshal(g.Map{"uid": uid, "primaryKey": "id"})
	status, body, err := meiliRequest(http.MethodPost, host+"/indexes", key, payload, timeout)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	if status >= 300 && !strings.Contains(string(body), "already_exists") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": string(body)})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "索引已就绪", "index": uid})
}

// MeilisearchSync 全量重建索引（AJAX）
func (c *AdminController) MeilisearchSync(r *ghttp.Request) {
	host, key, uid, timeout := meiliSettings()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	cfg := config.GetInstance()
	records, err := db.Model(cfg.Database.Prefix+"vod").
		Fields("vod_id", "vod_name", "vod_sub", "vod_content", "vod_remarks", "vod_year", "vod_area", "vod_class", "vod_pic", "vod_time").
		Limit(0, 5000).All()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	docs := make([]g.Map, 0, len(records))
	for _, rec := range records {
		docs = append(docs, g.Map{
			"id":          gconv.Int(rec["vod_id"]),
			"vod_id":      gconv.Int(rec["vod_id"]),
			"vod_name":    gconv.String(rec["vod_name"]),
			"vod_sub":     gconv.String(rec["vod_sub"]),
			"vod_content": gconv.String(rec["vod_content"]),
			"vod_remarks": gconv.String(rec["vod_remarks"]),
			"vod_year":    gconv.String(rec["vod_year"]),
			"vod_area":    gconv.String(rec["vod_area"]),
			"vod_class":   gconv.String(rec["vod_class"]),
			"vod_pic":     gconv.String(rec["vod_pic"]),
			"vod_time":    gconv.String(rec["vod_time"]),
		})
	}
	payload, _ := json.Marshal(docs)
	status, body, err := meiliRequest(http.MethodPost, host+"/indexes/"+url.PathEscape(uid)+"/documents", key, payload, timeout)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	if status < 200 || status >= 300 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": string(body)})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "同步完成", "count": len(docs)})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ===================== 调度任务 (对齐 PHP Timming 控制器) =====================

// loadTimmingStore stores scheduled tasks in maccms_config.json under
// extra.timming. It never drops unrelated extra settings.
func loadTimmingStore() (map[string]interface{}, g.Map) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	extra, _ := ensureConfigSections(cfgData, "extra")["extra"].(map[string]interface{})
	if extra == nil {
		extra = map[string]interface{}{}
		cfgData["extra"] = extra
	}
	store, _ := extra["timming"].(map[string]interface{})
	if store == nil {
		store = map[string]interface{}{}
		extra["timming"] = store
	}
	return store, cfgData
}

func timmingIntervalText(seconds int) string {
	if seconds <= 0 {
		return "—"
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%d小时%d分钟", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%d小时", h)
	}
	if m > 0 {
		return fmt.Sprintf("%d分钟", m)
	}
	return fmt.Sprintf("%d秒", seconds)
}

func timmingRows() []g.Map {
	store, _ := loadTimmingStore()
	names := make([]string, 0, len(store))
	for name := range store {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := make([]g.Map, 0, len(names))
	for _, name := range names {
		row, ok := store[name].(map[string]interface{})
		if !ok {
			continue
		}
		if gconv.String(row["name"]) == "" {
			row["name"] = name
		}
		m := gconv.Map(row)
		nameStr := gconv.String(m["name"])
		m["name_encoded"] = url.QueryEscape(nameStr)
		m["interval_text"] = timmingIntervalText(gconv.Int(m["interval"]))
		rt := gconv.Int64(m["runtime"])
		if rt > 0 {
			m["runtime_text"] = time.Unix(rt, 0).Format("2006-01-02 15:04:05")
		} else {
			m["runtime_text"] = "---"
		}
		rows = append(rows, m)
	}
	return rows
}

// Timming 定时任务列表 / 信息编辑
func (c *AdminController) Timming(r *ghttp.Request) {
	if r.URL.Path != "" && strings.HasSuffix(r.URL.Path, "/info") {
		name := r.Get("id").String()
		if name == "" {
			name = r.Get("name").String()
		}
		info := g.Map{}
		store, _ := loadTimmingStore()
		if row, ok := store[name].(map[string]interface{}); ok {
			info = gconv.Map(row)
		}
		if info["name"] == nil || info["name"] == "" {
			info["name"] = name
		}
		sec := gconv.Int(info["interval"])
		if sec < 0 {
			sec = 0
		}
		info["interval_hour"] = sec / 3600
		info["interval_minute"] = (sec % 3600) / 60
		RenderAdminTpl(r, "admin/timming/info.html", g.Map{"info": info, "title": "定时任务", "adminPath": config.GetInstance().GetAdminPath()})
		return
	}
	if r.Method == http.MethodPost {
		switch r.Get("action").String() {
		case "del":
			c.TimmingDel(r)
			return
		case "field":
			c.TimmingField(r)
			return
		case "info", "save":
			c.TimmingSave(r)
			return
		}
	}
	RenderAdminTpl(r, "admin/timming/index.html", g.Map{
		"list":        timmingRows(),
		"title":       "定时任务",
		"adminPath":   config.GetInstance().GetAdminPath(),
		// 任务执行接口；不要指向后台 timming/index 列表页
		"timming_api": config.GetInstance().GetAdminPath() + "/timming/run",
	})
}

// TimmingSave 新增或修改定时任务
func (c *AdminController) TimmingSave(r *ghttp.Request) {
	name := strings.TrimSpace(r.Get("name").String())
	oldID := strings.TrimSpace(r.Get("id").String())
	if name == "" {
		name = oldID
	}
	if name == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "任务标识不能为空"})
		return
	}
	store, cfgData := loadTimmingStore()
	weeks := strings.Join(formStringValues(r, "weeks"), ",")
	hours := strings.Join(formStringValues(r, "hours"), ",")
	interval := gconv.Int(r.Get("interval").String())
	if r.Get("interval_hour").String() != "" || r.Get("interval_minute").String() != "" {
		ih := gconv.Int(r.Get("interval_hour").String())
		im := gconv.Int(r.Get("interval_minute").String())
		if ih < 0 {
			ih = 0
		}
		if im < 0 {
			im = 0
		}
		interval = ih*3600 + im*60
	}
	if interval > 0 && interval < 60 {
		interval = 60
	}
	oldRow := g.Map{}
	if oldID != "" {
		if v, ok := store[oldID].(map[string]interface{}); ok {
			oldRow = gconv.Map(v)
		}
	}
	if oldID != "" && oldID != name {
		delete(store, oldID)
	}
	row := g.Map{
		"name":     name,
		"des":      r.Get("des").String(),
		"file":     r.Get("file").String(),
		"param":    r.Get("param").String(),
		"weeks":    weeks,
		"hours":    hours,
		"interval": interval,
		"status":   gconv.Int(r.Get("status").String()),
	}
	// 保留原有运行时间，避免重命名后被重置
	if rt, ok := oldRow["runtime"]; ok && rt != nil {
		row["runtime"] = rt
	}
	store[name] = row
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// TimmingDel 删除定时任务
func (c *AdminController) TimmingDel(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少任务标识"})
		return
	}
	store, cfgData := loadTimmingStore()
	for _, name := range strings.Split(ids, ",") {
		delete(store, strings.TrimSpace(name))
	}
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// TimmingField 修改定时任务状态
func (c *AdminController) TimmingField(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少任务标识"})
		return
	}
	status := gconv.Int(r.Get("val").String())
	if r.Get("value").String() != "" {
		status = gconv.Int(r.Get("value").String())
	}
	if r.Get("status").String() != "" {
		status = gconv.Int(r.Get("status").String())
	}
	store, cfgData := loadTimmingStore()
	for _, name := range strings.Split(ids, ",") {
		name = strings.TrimSpace(name)
		row, ok := store[name].(map[string]interface{})
		if !ok {
			row = g.Map{}
			store[name] = row
		}
		row["status"] = status
	}
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "状态已更新"})
}

func timmingTaskDue(task g.Map, now time.Time, enforce bool) bool {
	if gconv.Int(task["status"]) != 1 {
		return false
	}
	if enforce {
		return true
	}
	runtime := gconv.Int64(task["runtime"])
	if runtime <= 0 {
		return true
	}
	last := time.Unix(runtime, 0)
	week := now.Weekday().String()
	_ = week
	curWeek := fmt.Sprintf("%d", int(now.Weekday())) // Sunday=0
	weeks := strings.TrimSpace(gconv.String(task["weeks"]))
	if weeks != "" && !strings.Contains(weeks, curWeek) {
		return false
	}
	interval := gconv.Int(task["interval"])
	if interval > 0 {
		return now.Sub(last) >= time.Duration(interval)*time.Second
	}
	// hour-level: run when current hour is selected and not same hour as last run
	curHour := now.Format("15")
	oldHour := last.Format("15")
	oldWeek := fmt.Sprintf("%d", int(last.Weekday()))
	if oldWeek == curWeek && oldHour == curHour {
		return false
	}
	hours := strings.TrimSpace(gconv.String(task["hours"]))
	if hours == "" {
		return true
	}
	return strings.Contains(hours, curHour)
}

func timmingSetParams(r *ghttp.Request, param string) {
	param = strings.TrimSpace(param)
	// 兼容误填完整 URL：自动提取 query 参数
	if strings.Contains(param, "?") {
		if u, err := url.Parse(param); err == nil && u.RawQuery != "" {
			param = u.RawQuery
		} else {
			param = param[strings.Index(param, "?")+1:]
		}
	}
	values, err := url.ParseQuery(strings.TrimPrefix(param, "?"))
	if err != nil {
		return
	}
	q := r.URL.Query()
	for k, vs := range values {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	r.URL.RawQuery = q.Encode()
	if r.Request != nil && r.Request.URL != nil {
		r.Request.URL.RawQuery = r.URL.RawQuery
	}
}

func timmingExecuteTask(r *ghttp.Request, task g.Map) string {
	file := strings.TrimSpace(gconv.String(task["file"]))
	param := strings.TrimSpace(gconv.String(task["param"]))
	name := strings.TrimSpace(gconv.String(task["name"]))
	switch file {
	case "cache":
		for _, p := range []string{"runtime/cache", "runtime/temp"} {
			if gfile.Exists(p) {
				_ = gfile.Remove(p)
			}
		}
		return fmt.Sprintf("任务[%s]执行成功：缓存已清理", name)
	case "collect":
		if param == "" {
			return fmt.Sprintf("任务[%s]已跳过：collect 缺少参数", name)
		}
		if r != nil {
			timmingSetParams(r, param)
			NewCollectController().Api(r)
			return "__HANDLED__"
		}
		return fmt.Sprintf("任务[%s]已触发：collect(%s)", name, param)
	case "make":
		if r != nil && param != "" {
			timmingSetParams(r, param)
			NewMakeController().Make(r)
			return "__HANDLED__"
		}
		return fmt.Sprintf("任务[%s]已触发：%s(%s)", name, file, param)
	case "cj":
		if r != nil && param != "" {
			timmingSetParams(r, param)
			// maccms10 cj() calls admin/cj col_all
			NewCjController().ColAll(r)
			return "__HANDLED__"
		}
		return fmt.Sprintf("任务[%s]已触发：%s(%s)", name, file, param)
	case "urlsend", "extsync", "vodpublish", "analytics", "notify", "pushbroadcast", "user_access_purge":
		return fmt.Sprintf("任务[%s]已触发：%s(%s)", name, file, param)
	default:
		if file == "" {
			file = "unknown"
		}
		return fmt.Sprintf("任务[%s]已跳过：暂不支持执行类型 %s", name, file)
	}
}

func runDueTimmingTasks(r *ghttp.Request, targetName string, enforce bool) (string, bool) {
	store, cfgData := loadTimmingStore()
	if len(store) == 0 {
		return "没有可执行的任务", false
	}
	// stable order by name, but prefer least-recently-run when auto
	type item struct {
		name string
		task g.Map
	}
	items := make([]item, 0, len(store))
	names := make([]string, 0, len(store))
	for n := range store {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		row, ok := store[n].(map[string]interface{})
		if !ok {
			continue
		}
		m := gconv.Map(row)
		if strings.TrimSpace(gconv.String(m["name"])) == "" {
			m["name"] = n
		}
		items = append(items, item{name: n, task: m})
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri := gconv.Int64(items[i].task["runtime"])
		rj := gconv.Int64(items[j].task["runtime"])
		if ri == rj {
			return items[i].name < items[j].name
		}
		return ri < rj
	})
	now := time.Now()
	for _, it := range items {
		task := it.task
		name := strings.TrimSpace(gconv.String(task["name"]))
		if targetName != "" && name != targetName {
			continue
		}
		if !timmingTaskDue(task, now, enforce) {
			if targetName != "" {
				return fmt.Sprintf("任务[%s]未到执行时间", name), false
			}
			continue
		}
		// mark runtime first to avoid concurrent duplicate runs
		task["runtime"] = now.Unix()
		store[it.name] = task
		if err := saveMaccmsConfig(cfgData); err != nil {
			return "写入任务运行时间失败: " + err.Error(), false
		}
		msg := timmingExecuteTask(r, task)
		logCtx := context.Background()
		if r != nil {
			logCtx = r.Context()
		}
		g.Log().Infof(logCtx, "[Timming] %s", msg)
		return msg, true
	}
	if targetName != "" {
		return fmt.Sprintf("任务[%s]不存在或未启用", targetName), false
	}
	return "没有到期任务", false
}

// TimmingRun 手动/定时触发调度任务（兼容 maccms10: api.php/timming/index?name=...&enforce=1）
func (c *AdminController) TimmingRun(r *ghttp.Request) {
	name := strings.TrimSpace(r.Get("name").String())
	enforce := r.Get("enforce").String() == "1"
	// enforce 仅允许后台已登录管理员触发，避免匿名刷执行（兼容 MacCMS10：校验后台管理员登录）
	if enforce {
		loggedIn := gconv.Bool(r.GetCtxVar("isLoggedIn"))
		if !loggedIn && r.Session != nil {
			loggedIn = r.Session.MustGet("admin_id").Int64() > 0
		}
		if !loggedIn {
			enforce = false
		}
	}
	msg, _ := runDueTimmingTasks(r, name, enforce)
	if msg == "__HANDLED__" {
		return
	}
	r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	r.Response.Write([]byte(msg))
}

// StartTimmingScheduler 启动后台调度任务自动执行（每30秒检查一次到期任务）。
// 与 maccms10 一样通过访问 timming API 触发；这里用本地回环请求复用同一执行链路。
func StartTimmingScheduler() {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if !utils.IsInstalled() {
				continue
			}
			port := consts.DefaultPort
			// 调用公共执行入口（TimmingRun），不要调用后台列表页
			url := fmt.Sprintf("http://127.0.0.1:%d/timming/index", port)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			r, err := g.Client().Get(ctx, url)
			if err == nil && r != nil {
				_ = r.Close()
			}
			cancel()
		}
	}()
}

// ===================== 站群管理 (对齐 PHP Domain 控制器) =====================

// loadDomainRows reads the site group list from maccms_config.json.
func loadDomainRows() ([]g.Map, g.Map) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}
	rows := []g.Map{}
	if list, ok := cfgData["domain_list"].([]interface{}); ok {
		for _, item := range list {
			if row, ok := item.(map[string]interface{}); ok {
				rows = append(rows, gconv.Map(row))
			}
		}
	}
	if len(rows) == 0 {
		if old, ok := cfgData["domain"].(map[string]interface{}); ok {
			row := gconv.Map(old)
			if gconv.String(row["site_url"]) != "" {
				rows = append(rows, row)
			}
		}
	}
	return rows, cfgData
}

// parseDomainRows reads PHP-style domain[field][] arrays from the form.
func parseDomainRows(r *ghttp.Request) []g.Map {
	fields := []string{"site_url", "site_name", "site_keywords", "site_description", "template_dir", "html_dir", "ads_dir", "map_dir"}
	values := make(map[string][]string, len(fields))
	maxLen := 0
	for _, field := range fields {
		values[field] = formStringValues(r, "domain["+field+"]")
		if len(values[field]) > maxLen {
			maxLen = len(values[field])
		}
	}
	rows := make([]g.Map, 0, maxLen)
	for i := 0; i < maxLen; i++ {
		row := g.Map{}
		valid := false
		for _, field := range fields {
			v := ""
			if i < len(values[field]) {
				v = strings.TrimSpace(values[field][i])
			}
			row[field] = v
			if v != "" {
				valid = true
			}
		}
		if valid {
			rows = append(rows, row)
		}
	}
	return rows
}

// Domain 站群管理
func (c *AdminController) Domain(r *ghttp.Request) {
	rows, cfgData := loadDomainRows()
	if r.Method == http.MethodPost {
		cfgData["domain_list"] = parseDomainRows(r)
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	RenderAdminTpl(r, "admin/domain/index.html", g.Map{
		"domain_list":  rows,
		"domain_count": len(rows),
		"templates":    getAvailableTemplates(),
		"title":        "站群管理",
	})
}

// DomainDel 删除站群（按行序号）
func (c *AdminController) DomainDel(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		// PHP template may submit the site URL instead of an index.
		ids = r.Get("url").String()
	}
	rows, cfgData := loadDomainRows()
	remove := map[string]bool{}
	for _, raw := range strings.Split(ids, ",") {
		remove[strings.TrimSpace(raw)] = true
	}
	kept := make([]g.Map, 0, len(rows))
	for i, row := range rows {
		if remove[fmt.Sprintf("%d", i)] || remove[gconv.String(row["site_url"])] {
			continue
		}
		kept = append(kept, row)
	}
	cfgData["domain_list"] = kept
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// DomainExport 导出站群 JSON
func (c *AdminController) DomainExport(r *ghttp.Request) {
	rows, _ := loadDomainRows()
	content, _ := json.MarshalIndent(rows, "", "  ")
	r.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", "attachment; filename=mac_domains.json")
	r.Response.Write(content)
}

// DomainImport 导入站群 JSON 或每行一个网址
func (c *AdminController) DomainImport(r *ghttp.Request) {
	file, _, err := r.Request.FormFile("file")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "读取上传文件失败: " + err.Error()})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8<<20))
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "读取上传内容失败: " + err.Error()})
		return
	}
	var rows []g.Map
	if json.Unmarshal(data, &rows) != nil {
		rows = []g.Map{}
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Split(line, "|")
			row := g.Map{"site_url": strings.TrimSpace(parts[0])}
			if len(parts) > 1 {
				row["site_name"] = strings.TrimSpace(parts[1])
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未解析到站群数据"})
		return
	}
	_, cfgData := loadDomainRows()
	cfgData["domain_list"] = rows
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "导入成功", "count": len(rows)})
}

// ===================== API 文档 (对齐 PHP ApiDoc 控制器) =====================

// ApiDoc 渲染 Swagger UI 页面
func (c *AdminController) ApiDoc(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/apidoc/index.html", g.Map{
		"title": "API 文档",
	})
}

// ApiDocOpenapi 返回 OpenAPI 3.0 JSON（带 1 小时缓存）
func (c *AdminController) ApiDocOpenapi(r *ghttp.Request) {
	spec := BuildOpenAPISpec()
	if host := strings.TrimSpace(r.Get("host").String()); host != "" {
		spec["servers"] = []g.Map{{"url": strings.TrimSuffix(host, "/") + "/api.php"}}
	}
	r.Response.WriteJson(spec)
}

// ===================== 辅助函数 =====================

// formStringValues reads both "name" and PHP-style "name[]" form fields.
func formStringValues(r *ghttp.Request, name string) []string {
	values := append([]string{}, r.Get(name).Strings()...)
	values = append(values, r.Get(name+"[]").Strings()...)
	return values
}

// parseFormSection 从 POST 表单解析形如 section[key] 的字段为 map
func parseFormSection(r *ghttp.Request, section string) g.Map {
	result := g.Map{}
	prefix := section + "["
	// 触发表单解析
	r.GetForm("_")
	// 遍历 POST 参数
	if r.Request != nil && r.Request.PostForm != nil {
		for key, vals := range r.Request.PostForm {
			if strings.HasPrefix(key, prefix) && strings.HasSuffix(key, "]") {
				inner := strings.TrimSuffix(strings.TrimPrefix(key, prefix), "]")
				if inner == "" {
					continue
				}
				if strings.Contains(inner, "][") {
					parts := strings.Split(inner, "][")
					current := result
					for i, p := range parts {
						if i == len(parts)-1 {
							if len(vals) > 0 {
								// Use last value: supports hidden+checkbox patterns (0 then 1).
								current[p] = vals[len(vals)-1]
							}
						} else {
							next, ok := current[p].(g.Map)
							if !ok {
								next = g.Map{}
								current[p] = next
							}
							current = next
						}
					}
				} else {
					if len(vals) > 0 {
						// Use last value: supports hidden+checkbox patterns (0 then 1).
						result[inner] = vals[len(vals)-1]
					}
				}
			}
		}
	}
	return result
}

// clampStr 将字符串数值钳制到 [min, max] 范围，无效时返回 default
func clampStr(s string, min, max int, def string) string {
	n := toint(s)
	if n < min {
		n = min
	}
	if n > max {
		n = max
	}
	return fmt.Sprintf("%d", n)
}

// toint 将字符串转为 int
func toint(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

// mergeCollectPostConfig mirrors maccms10's System::configcollect(): every
// submitted collect[section][key] pair is kept (including collect[vod][inrule][]
// and collect[vod][uprule][] arrays), untouched sections are preserved, and
// submitted sections get PHP's empty-array defaults.
func mergeCollectPostConfig(r *ghttp.Request, existing g.Map) g.Map {
	result := g.Map{}
	for key, value := range existing {
		result[key] = value
	}
	if existing == nil {
		result = g.Map{}
	}

	// Read the raw form fields; GoFrame would otherwise rebuild nested maps and
	// collapse "collect[vod][inrule][]" array entries.
	_ = r.Request.ParseForm()
	form := r.Request.PostForm

	submitted := map[string]map[string]interface{}{}
	submittedSections := map[string]bool{}
	textMergeFields := map[string]bool{
		"namewords":   true,
		"thesaurus":   true,
		"playerwords": true,
		"areawords":   true,
		"langwords":   true,
		"words":       true,
	}

	for rawKey, values := range form {
		if !strings.HasPrefix(rawKey, "collect[") || !strings.HasSuffix(rawKey, "]") {
			continue
		}
		inner := rawKey[len("collect[") : len(rawKey)-1]
		parts := strings.Split(inner, "][")
		if len(parts) < 2 {
			// collect[words] / collect[section] style: treat as scalar payload.
			section := parts[0]
			submittedSections[section] = true
			if submitted[section] == nil {
				submitted[section] = map[string]interface{}{}
			}
			v := ""
			if len(values) > 0 {
				v = values[0]
			}
			submitted[section]["_scalar"] = v
			continue
		}
		section := parts[0]
		field := parts[1]
		isArray := len(parts) >= 3 && parts[len(parts)-1] == ""
		submittedSections[section] = true
		if submitted[section] == nil {
			submitted[section] = map[string]interface{}{}
		}
		if isArray {
			items := make([]string, 0, len(values))
			items = append(items, values...)
			submitted[section][field] = items
		} else {
			v := ""
			if len(values) > 0 {
				v = values[0]
			}
			if textMergeFields[field] {
				v = phpMacReplaceText(v, 2)
			}
			submitted[section][field] = v
		}
	}

	for section := range submittedSections {
		fields := submitted[section]
		sectionMap := g.Map{}
		for key, value := range fields {
			if key == "_scalar" {
				continue
			}
			switch typed := value.(type) {
			case []string:
				joined := "," + strings.Join(typed, ",")
				if joined == "," && (key == "inrule" || key == "uprule") {
					joined = ""
				}
				sectionMap[key] = joined
			default:
				sectionMap[key] = typed
			}
		}
		// Match maccms10: missing/unchecked rule list means no selection.
		if _, ok := sectionMap["inrule"]; !ok {
			sectionMap["inrule"] = ""
		}
		if _, ok := sectionMap["uprule"]; !ok {
			sectionMap["uprule"] = ""
		}
		result[section] = sectionMap
	}

	return result
}

// phpMacReplaceText ports mac_replace_text($txt, 2): drop newlines then turn
// carriage returns into '#' separators for namewords/thesaurus/words fields.
func phpMacReplaceText(s string, mode int) string {
	if mode == 1 {
		return strings.ReplaceAll(s, "#", "\r")
	}
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "#")
	return s
}
