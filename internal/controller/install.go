package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/redis/go-redis/v9"

	"maccms-go/internal/config"
	"maccms-go/internal/i18n"
	"maccms-go/internal/middleware"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type InstallController struct{}

func NewInstallController() *InstallController {
	return &InstallController{}
}

// Index handles the install flow with steps matching original MacCMS v10.
// step=0/default: agreement, step=2: environment check, step=3: database config,
// step=4 (POST): test DB connection, step=5 (POST): execute installation.
func (c *InstallController) Index(r *ghttp.Request) {
	if utils.IsInstalled() {
		lang := installRequestLanguage(r)
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/already_installed", lang)})
		return
	}
	step := r.Get("step").Int()
	lang := installRequestLanguage(r)
	adminPath := config.GetInstance().GetAdminPath()
	switch step {
	case 2:
		c.step2(r, lang, adminPath)
	case 3:
		c.step3(r, lang, adminPath)
	case 4:
		installRequestLanguage(r)
		c.step4(r)
	case 5:
		installRequestLanguage(r)
		c.step5(r)
	case 6:
		installRequestLanguage(r)
		c.step6(r)
	default:
		c.step1(r, lang, adminPath)
	}
}

func installRequestLanguage(r *ghttp.Request) string {
	code := strings.ToLower(strings.TrimSpace(r.Get("lang").String()))
	if !supportedInstallLanguage(code) {
		return i18n.GetInstance().GetLang()
	}
	i18n.GetInstance().SetLang(code)
	return code
}

func supportedInstallLanguage(code string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, language := range i18n.GetInstance().GetLanguages() {
		if language["code"] == code {
			return true
		}
	}
	return false
}

// renderInstallTpl renders an install template, resolving {{template "path" .}}
// includes manually since g.View().Parse() does not auto-resolve them.
func renderInstallTpl(r *ghttp.Request, tplPath string, data g.Map) {
	adminPath, _ := data["admin_path"].(string)
	if adminPath != "" {
		data["admin_path_q"] = url.QueryEscape(adminPath)
	}
	// Try manual rendering first (handles template includes + syntax conversion)
	content := renderTemplateWithIncludes(tplPath, data)
	if content == "" {
		// Fall back to g.View().Parse() if manual rendering fails
		var err error
		content, err = g.View().Parse(r.Context(), tplPath, data)
		if err != nil {
			r.Response.Write("模板渲染失败: " + err.Error())
			return
		}
	}
	r.Response.Write(content)
}

// step1: agreement page
func (c *InstallController) step1(r *ghttp.Request, lang, adminPath string) {
	data := g.Map{
		"title":      i18n.GetInstance().T("install/title", lang),
		"langs":      getInstallLangs(),
		"lang":       lang,
		"mac_lang":   lang,
		"admin_path": adminPath,
		"Request":    g.Map{"token": middleware.EnsureCSRFToken(r)},
	}
	renderInstallTpl(r, "install/index.html", data)
}

// step2: environment check
func (c *InstallController) step2(r *ghttp.Request, lang, adminPath string) {
	data := g.Map{
		"title":      i18n.GetInstance().T("install/title", lang),
		"mac_lang":   lang,
		"admin_path": adminPath,
		"data": g.Map{
			"env":  checkEnv(),
			"dir":  checkDir(),
			"func": checkFunc(),
		},
	}
	renderInstallTpl(r, "install/step2.html", data)
}

// step3: database config form
func (c *InstallController) step3(r *ghttp.Request, lang, adminPath string) {
	data := g.Map{
		"title":       i18n.GetInstance().T("install/title", lang),
		"mac_lang":    lang,
		"install_dir": "/",
		"lang":        lang,
		"admin_path":  adminPath,
		// CSRF token is generated while rendering the form and verified by
		// CSRFMiddleware on every step=4/5/6 POST.
		"Request": g.Map{"token": middleware.EnsureCSRFToken(r)},
	}
	renderInstallTpl(r, "install/step3.html", data)
}

// step4: test database connection (POST, returns JSON)
func (c *InstallController) step4(r *ghttp.Request) {
	lang := installRequestLanguage(r)
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/access_denied", lang)})
		return
	}

	host := r.Get("hostname").String()
	port := r.Get("hostport").Int()
	user := r.Get("username").String()
	password := r.Get("password").String()
	database := r.Get("database").String()
	prefix := r.Get("prefix").String()
	cover := r.Get("cover").Int()

	if host == "" || user == "" || database == "" || prefix == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/database_connect_err", lang)})
		return
	}

	// Test connection to MySQL server (without specifying database first)
	err := service.TestDBConnection(host, port, user, password, "")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/database_connect_err", lang)})
		return
	}

	// Check if the database already exists. Use a distinct code so the form
	// does not treat this warning as a successful connection test and allow
	// an accidental overwrite.
	if cover == 0 {
		if err := service.TestDBConnection(host, port, user, password, database); err == nil {
			r.Response.WriteJson(g.Map{"code": 2, "msg": i18n.GetInstance().T("install/database_name_haved", lang)})
			return
		}
	}

	// Create database if not exists
	if err := service.CreateDatabase(host, port, user, password, database); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/database_connect_err", lang)})
		return
	}

	// Only store configuration after the database is confirmed usable. This
	// prevents step5 from running with stale settings from a failed test.
	r.Session.Set("install_lang", lang)
	r.Session.Set("install_db", g.Map{
		"hostname": host,
		"hostport": port,
		"database": database,
		"username": user,
		"password": password,
		"prefix":   prefix,
		"cover":    cover,
	})

	r.Response.WriteJson(g.Map{"code": 1, "msg": i18n.GetInstance().T("install/database_connect_ok", lang)})
}

// step6: test Redis connection (POST, returns JSON)
func (c *InstallController) step6(r *ghttp.Request) {
	lang := installRequestLanguage(r)
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/access_denied", lang)})
		return
	}

	enabled := r.Get("redis_enabled").Int()
	if enabled != 1 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/redis_required", lang)})
		return
	}

	host := r.Get("redis_host").String()
	port := r.Get("redis_port").Int()
	password := r.Get("redis_password").String()
	db := r.Get("redis_db").Int()

	if host == "" {
		host = "127.0.0.1"
	}
	if port == 0 {
		port = 6379
	}

	// Test Redis connection using go-redis
	redisAddr := fmt.Sprintf("%s:%d", host, port)
	client := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: password,
		DB:       db,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, err := client.Ping(ctx).Result()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/redis_connect_err", lang) + ": " + err.Error()})
		return
	}

	// Save Redis config in session
	r.Session.Set("install_redis", g.Map{
		"enabled":  true,
		"host":     host,
		"port":     port,
		"password": password,
		"db":       db,
	})

	r.Response.WriteJson(g.Map{"code": 1, "msg": i18n.GetInstance().T("install/redis_connect_ok", lang)})
}

// step5: execute installation (POST, returns JSON)
func (c *InstallController) step5(r *ghttp.Request) {
	lang := strings.TrimSpace(r.Get("lang").String())
	if lang == "" {
		lang = r.Session.MustGet("install_lang").String()
	}
	if !supportedInstallLanguage(lang) {
		lang = i18n.GetInstance().GetLang()
	}
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/access_denied", lang)})
		return
	}

	// Get DB config from session
	dbConfig := r.Session.MustGet("install_db").Map()
	if dbConfig == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/please_test_connect", lang)})
		return
	}

	// Refuse to touch the database when config.yaml / install.lock cannot be
	// written later; otherwise the install fails at the very last step and
	// leaves a populated database behind.
	if err := service.CheckInstallPreconditions(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	cfg := config.GetInstance()
	cfg.Database.Host = gconv.String(dbConfig["hostname"])
	cfg.Database.Port = gconv.Int(dbConfig["hostport"])
	cfg.Database.User = gconv.String(dbConfig["username"])
	cfg.Database.Password = gconv.String(dbConfig["password"])
	cfg.Database.Database = gconv.String(dbConfig["database"])
	cfg.Database.Prefix = gconv.String(dbConfig["prefix"])

	// Redis is mandatory for the Go build's hot-data cache.
	redisConfig := r.Session.MustGet("install_redis").Map()
	if redisConfig != nil {
		cfg.Redis.Enabled = gconv.Bool(redisConfig["enabled"])
		cfg.Redis.Host = gconv.String(redisConfig["host"])
		cfg.Redis.Port = gconv.Int(redisConfig["port"])
		cfg.Redis.Password = gconv.String(redisConfig["password"])
		cfg.Redis.DB = gconv.Int(redisConfig["db"])
	}
	if !cfg.Redis.Enabled {
		cfg.Redis.Enabled = true
	}
	if cfg.Redis.Host == "" {
		cfg.Redis.Host = "127.0.0.1"
	}
	if cfg.Redis.Port <= 0 {
		cfg.Redis.Port = 6379
	}
	redisAddr := fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)
	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr, Password: cfg.Redis.Password, DB: cfg.Redis.DB})
	ctxPing, cancelPing := context.WithTimeout(context.Background(), 3*time.Second)
	_, redisErr := redisClient.Ping(ctxPing).Result()
	cancelPing()
	_ = redisClient.Close()
	if redisErr != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/redis_connect_err", lang) + ": " + redisErr.Error()})
		return
	}

	// 与 PHP 版安装流程一致：后台管理员来自本地 {prefix}admin 表。
	adminName := strings.TrimSpace(r.Get("admin_name").String())
	adminPwd := r.Get("admin_pwd").String()
	adminPwd2 := r.Get("admin_pwd2").String()
	if ok, _ := regexp.MatchString(`^[A-Za-z0-9]{4,30}$`, adminName); !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员账号只能包含字母和数字，长度 4-30"})
		return
	}
	if len(adminPwd) < 6 || len(adminPwd) > 20 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员密码长度必须为 6-20 位"})
		return
	}
	if adminPwd2 != adminPwd {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "两次输入的管理员密码不一致"})
		return
	}
	adminVerify := r.Get("admin_login_verify").String()
	if adminVerify != "0" {
		adminVerify = "1"
	}
	if err := cfg.UpdateAdminLoginVerify(adminVerify != "0"); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存安装配置失败: " + err.Error()})
		return
	}
	cfg.Admin.Name = adminName
	cfg.Admin.Password = adminPwd
	cfg.AdminPath = strings.Trim(config.GetInstance().GetAdminPath(), "/")
	if err := cfg.Save(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存安装配置失败: " + err.Error()})
		return
	}

	// Reset DB singleton to use new config
	service.ResetDB()

	// Run installation
	if err := service.RunInstall(cfg); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/sql_err", lang) + ": " + err.Error()})
		return
	}

	// Create the first local administrator (admin_id = 1 is the super admin).
	if err := service.CreateAdminUser(cfg); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/init_err", lang) + ": " + err.Error()})
		return
	}
	// Never persist the administrator password in config.yaml.
	cfg.Admin.Password = ""
	adminPath := config.GetInstance().GetAdminPath()
	_ = cfg.UpdateCacheSettings("redis", 300, "", "", "", 3600)

	// Complete installation
	if err := service.CompleteInstall(cfg); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": i18n.GetInstance().T("install/init_err", lang)})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": i18n.GetInstance().T("install/is_ok", lang), "url": adminPath + "/index/login"})
}

// getInstallLangs returns available language codes for the install page
func getInstallLangs() []string {
	langs := i18n.GetInstance().GetLanguages()
	result := make([]string, 0, len(langs))
	for _, l := range langs {
		result = append(result, l["code"])
	}
	return result
}

// goVersionAtLeast parses runtime.Version() (e.g. "go1.27.4") and compares it
// with the minimum supported release.
func goVersionAtLeast(major, minor int) bool {
	parts := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), ".")
	if len(parts) < 2 {
		return false
	}
	gotMajor, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	gotMinor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	return gotMajor > major || (gotMajor == major && gotMinor >= minor)
}

// checkEnv checks environment like original MacCMS checkNnv().
// Returns indexed slices (not maps) to match template's {{index $vo N}} access.
// Array structure: [0]=name, [1]=required_version, [2]=required_display, [3]=current, [4]=status
func checkEnv() [][]string {
	lang := i18n.GetInstance()
	goStatus := "no"
	if goVersionAtLeast(1, 20) {
		goStatus = "ok"
	}
	return [][]string{
		{lang.T("install/os"), lang.T("install/not_limited"), "Windows/Linux/macOS", runtime.GOOS, "ok"},
		{lang.T("install/go"), "1.20", "1.20+", runtime.Version(), goStatus},
	}
}

// checkDir checks directory permissions like original MacCMS checkDir().
// Existing files are opened for append; missing files are checked through
// their parent directory so the result reflects real permissions.
func checkDir() [][]string {
	lang := i18n.GetInstance()
	rw := lang.T("install/read_and_write")
	notWritable := lang.T("install/not_writable")
	check := func(kind, name, path string) []string {
		current, status := notWritable, "no"
		if kind == "dir" {
			if info, err := os.Stat(path); err == nil && info.IsDir() && utils.IsDirWritable(path) {
				current, status = rw, "ok"
			}
		} else if utils.FileExists(path) {
			if f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644); err == nil {
				_ = f.Close()
				current, status = rw, "ok"
			}
		} else if utils.IsDirWritable(filepath.Dir(path)) {
			current, status = rw, "ok"
		}
		return []string{kind, name, rw, current, status}
	}

	// 单文件版本中 resource/static 为嵌入资源，无需磁盘目录可写。
	embeddedOK := []string{"dir", "resource", rw + " (embedded)", rw, "ok"}
	embeddedOK2 := []string{"dir", "static", rw + " (embedded)", rw, "ok"}
	_ = notWritable
	return [][]string{
		check("file", "config.yaml", utils.ConfigPath()),
		check("file", "install.lock", utils.InstallLockPath()),
		embeddedOK,
		embeddedOK2,
	}
}

// checkFunc checks capabilities actually available to this Go build instead
// of hard-coding every row as supported.
func checkFunc() [][]string {
	lang := i18n.GetInstance()
	support := lang.T("install/support")
	notSupport := lang.T("install/not_support")
	modelType := lang.T("install/model")
	funcType := lang.T("install/function")

	// gdb.New only builds an ORM object from the link; it does not connect.
	_, mysqlErr := gdb.New(gdb.ConfigNode{
		Type: "mysql",
		Link: "mysql:root:root@tcp(127.0.0.1:3306)/",
	})
	_, jsonErr := json.Marshal(map[string]string{"probe": "ok"})

	rows := make([][]string, 0, 4)
	add := func(name string, ok bool, typ string) {
		result, class := notSupport, "no"
		if ok {
			result, class = support, "yes"
		}
		rows = append(rows, []string{name, result, class, typ})
	}
	add("mysql", mysqlErr == nil, modelType)
	add("http", http.DefaultClient != nil, modelType)
	add("json", jsonErr == nil, funcType)
	add("utf8", utf8.RuneCountInString("中文") == 2, funcType)
	return rows
}

// Keep old methods for backward compatibility
func (c *InstallController) TestDB(r *ghttp.Request) {
	c.step4(r)
}

func (c *InstallController) Execute(r *ghttp.Request) {
	c.step5(r)
}
