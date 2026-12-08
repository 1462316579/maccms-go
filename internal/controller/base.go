package controller

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/i18n"
	"maccms-go/internal/middleware"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

func init() {
	// Register template functions early so that install controller
	// (which uses r.Response.WriteTpl directly) can render templates
	// correctly. The template PATH is set later in Cmd.Run after the
	// working directory has been switched to the executable directory.
	registerTemplateFuncs()
	templateFuncsRegistered = true
}

func registerTemplateFuncs() {
	// Register ALL template functions BEFORE SetPath
	// because SetPath triggers parsing of all templates
	g.View().BindFunc("lang", func(key string) string {
		return i18n.GetInstance().T(key)
	})
	g.View().BindFunc("url", func(path string) string {
		return config.GetInstance().GetAdminPath() + "/" + path
	})
	g.View().BindFunc("default", func(def interface{}, val ...interface{}) interface{} {
		if len(val) == 0 || val[0] == nil || val[0] == "" {
			return def
		}
		return val[0]
	})
	g.View().BindFunc("md5", func(s string) string {
		h := md5.Sum([]byte(s))
		return fmt.Sprintf("%x", h)
	})
	// PHP strpos: returns true if needle is found in haystack
	// Accepts interface{} for haystack to handle nil/missing values gracefully
	g.View().BindFunc("strpos", func(haystack interface{}, needle string) bool {
		if haystack == nil {
			return false
		}
		return strings.Contains(fmt.Sprintf("%v", haystack), needle)
	})
	// PHP explode: splits string by delimiter
	g.View().BindFunc("explode", func(delimiter, str string) []string {
		return strings.Split(str, delimiter)
	})
	// PHP in_array: checks if value exists in array
	g.View().BindFunc("in_array", func(val string, arr []string) bool {
		for _, v := range arr {
			if v == val {
				return true
			}
		}
		return false
	})
	// PHP str_replace
	g.View().BindFunc("str_replace", func(search, replace, subject string) string {
		return strings.ReplaceAll(subject, search, replace)
	})
	// mac_replace_text 对齐 PHP 模板过滤器，type=1 展示时将 # 转为 \r
	g.View().BindFunc("mac_replace_text", func(text string, typ int) string {
		return utils.MacReplaceText(text, typ)
	})
	// mac_get_mid_text 对齐 PHP mac_get_mid_text，将资源类型ID转为文字
	g.View().BindFunc("mac_get_mid_text", func(mid interface{}) string {
		midStr := fmt.Sprintf("%v", mid)
		midMap := map[string]string{
			"1":  i18n.GetInstance().T("vod"),
			"2":  i18n.GetInstance().T("art"),
			"3":  i18n.GetInstance().T("topic"),
			"4":  i18n.GetInstance().T("comment"),
			"5":  i18n.GetInstance().T("gbook"),
			"6":  i18n.GetInstance().T("user"),
			"7":  i18n.GetInstance().T("label"),
			"8":  i18n.GetInstance().T("actor"),
			"9":  i18n.GetInstance().T("role"),
			"10": i18n.GetInstance().T("plot"),
			"11": i18n.GetInstance().T("website"),
			"12": i18n.GetInstance().T("manga"),
			"13": i18n.GetInstance().T("drama_module"),
		}
		if text, ok := midMap[midStr]; ok {
			return text
		}
		return midStr
	})
	// PHP empty: checks if value is empty
	g.View().BindFunc("empty", func(val interface{}) bool {
		if val == nil {
			return true
		}
		switch v := val.(type) {
		case string:
			return v == ""
		case []interface{}:
			return len(v) == 0
		case map[string]interface{}:
			return len(v) == 0
		default:
			return false
		}
	})
	// PHP isset: checks if value is not nil
	g.View().BindFunc("isset", func(val interface{}) bool {
		return val != nil
	})
	// PHP date
	g.View().BindFunc("date", func(format string, timestamp int64) string {
		t := time.Unix(timestamp, 0)
		// Simple conversion of PHP date format to Go
		result := format
		result = strings.ReplaceAll(result, "Y", t.Format("2006"))
		result = strings.ReplaceAll(result, "m", t.Format("01"))
		result = strings.ReplaceAll(result, "d", t.Format("02"))
		result = strings.ReplaceAll(result, "H", t.Format("15"))
		result = strings.ReplaceAll(result, "i", t.Format("04"))
		result = strings.ReplaceAll(result, "s", t.Format("05"))
		return result
	})
	// PHP strtoupper
	g.View().BindFunc("strtoupper", strings.ToUpper)
	// PHP is_array
	g.View().BindFunc("is_array", func(val interface{}) bool {
		switch val.(type) {
		case []interface{}, []string, []map[string]interface{}:
			return true
		default:
			return false
		}
	})
	// PHP 数字比较/运算：模板里的数据可能来自 map(string)/int/int64，
	// 统一转成 int64，避免 "wrong type for value; expected int; got int64"。
	g.View().BindFunc("gt", func(a, b interface{}) bool { return templateInt64(a) > templateInt64(b) })
	g.View().BindFunc("lt", func(a, b interface{}) bool { return templateInt64(a) < templateInt64(b) })
	g.View().BindFunc("ge", func(a, b interface{}) bool { return templateInt64(a) >= templateInt64(b) })
	g.View().BindFunc("le", func(a, b interface{}) bool { return templateInt64(a) <= templateInt64(b) })
	g.View().BindFunc("egt", func(a, b interface{}) bool { return templateInt64(a) >= templateInt64(b) })
	g.View().BindFunc("mod", func(a, b interface{}) int64 {
		vb := templateInt64(b)
		if vb == 0 {
			return 0
		}
		return templateInt64(a) % vb
	})
	g.View().BindFunc("add", func(a, b interface{}) int64 { return templateInt64(a) + templateInt64(b) })
	g.View().BindFunc("sub", func(a, b interface{}) int64 { return templateInt64(a) - templateInt64(b) })
	g.View().BindFunc("mul", func(a, b interface{}) int64 { return templateInt64(a) * templateInt64(b) })
	g.View().BindFunc("div", func(a, b interface{}) int64 {
		vb := templateInt64(b)
		if vb == 0 {
			return 0
		}
		return templateInt64(a) / vb
	})
	// PHP print
	g.View().BindFunc("print", func(args ...interface{}) string {
		result := ""
		for _, arg := range args {
			result += fmt.Sprintf("%v", arg)
		}
		return result
	})
	// safehtml marks a string as safe HTML so it won't be escaped by html/template
	g.View().BindFunc("safehtml", func(s string) template.HTML {
		return template.HTML(s)
	})
	g.View().BindFunc("toint", func(v interface{}) int64 {
		return gconv.Int64(v)
	})
	g.View().BindFunc("nestedIndex", func(m interface{}, keys ...interface{}) interface{} {
		current := m
		for _, key := range keys {
			if current == nil {
				return nil
			}
			mapVal, ok := current.(map[string]interface{})
			if !ok {
				return nil
			}
			keyStr := fmt.Sprintf("%v", key)
			val, exists := mapVal[keyStr]
			if !exists {
				return nil
			}
			current = val
		}
		return current
	})
}

// SetTemplatePath configures the GoFrame view engine to look for templates
// under "resource/template". This MUST be called after the working directory
// has been changed to the executable directory (via os.Chdir).
func SetTemplatePath() {
	// In single-file mode templates stay embedded; setting a missing disk path
	// would only produce a misleading GoFrame error.
	if gfile.Exists("resource/template") {
		g.View().SetPath("resource/template")
	}
}

type BasePageData struct {
	Title       string
	Content     string
	Menus       []map[string]interface{}
	Languages   []g.Map
	CurrentLang string
	Version     string
}

func NewBasePageData(title string) *BasePageData {
	return &BasePageData{
		Title:       title,
		Menus:       consts.MenuItems,
		Languages:   getLanguagesList(),
		CurrentLang: i18n.GetInstance().GetLang(),
		Version:     consts.AppVersion,
	}
}

func BuildAdminPage(data *BasePageData) string {
	menusHTML := buildMenusHTML(data.Menus)
	langHTML := buildLangSwitchHTML(data.Languages, data.CurrentLang)
	adminPath := config.GetInstance().GetAdminPath()

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>%s - MacCMS v10</title>
    <link rel="stylesheet" href="%s/static/layui/css/layui.css">
    <style>
        body { background-color: #f2f2f2; margin: 0; padding: 0; font-family: "Microsoft YaHei", Arial, sans-serif; }
        .admin-layout { display: flex; min-height: 100vh; }
        .admin-sidebar { width: 220px; background-color: #23262e; color: #fff; position: fixed; top: 0; left: 0; bottom: 0; overflow-y: auto; z-index: 100; }
        .admin-sidebar .logo { height: 60px; line-height: 60px; text-align: center; font-size: 18px; font-weight: bold; color: #fff; background-color: #1e2127; border-bottom: 1px solid #333; }
        .admin-sidebar .logo .logo-icon { color: #ffb800; margin-right: 8px; }
        .admin-menu { list-style: none; padding: 0; margin: 0; }
        .admin-menu li { border-bottom: 1px solid #2d3139; }
        .admin-menu .menu-item { display: block; padding: 12px 15px; color: #c2c2c2; cursor: pointer; transition: all 0.2s; }
        .admin-menu .menu-item:hover { background-color: #2d3139; color: #fff; }
        .admin-menu .menu-item i { margin-right: 8px; }
        .admin-menu .submenu { list-style: none; padding: 0; margin: 0; display: none; background-color: #1e2127; }
        .admin-menu .submenu.show { display: block; }
        .admin-menu .submenu li a { display: block; padding: 10px 15px 10px 45px; color: #a0a0a0; text-decoration: none; font-size: 13px; transition: all 0.2s; }
        .admin-menu .submenu li a:hover { color: #ffb800; background-color: #2d3139; }
        .admin-menu .submenu li a.active { color: #ffb800; }
        .admin-main { margin-left: 220px; flex: 1; }
        .admin-header { height: 60px; background-color: #fff; box-shadow: 0 2px 5px rgba(0,0,0,0.05); display: flex; align-items: center; justify-content: space-between; padding: 0 20px; position: sticky; top: 0; z-index: 50; }
        .admin-header .breadcrumb { color: #666; font-size: 14px; }
        .admin-header .breadcrumb i { color: #ffb800; margin-right: 5px; }
        .admin-header .header-right { display: flex; align-items: center; gap: 20px; }
        .admin-header .lang-switch { padding: 4px 10px; border: 1px solid #ddd; border-radius: 3px; cursor: pointer; background: #fff; }
        .admin-header .user-info { display: flex; align-items: center; gap: 10px; }
        .admin-header .user-info .avatar { width: 30px; height: 30px; border-radius: 50%%; background-color: #ffb800; display: flex; align-items: center; justify-content: center; color: #fff; font-weight: bold; }
        .admin-content { padding: 20px; }
        .content-card { background: #fff; border-radius: 4px; box-shadow: 0 1px 3px rgba(0,0,0,0.05); padding: 20px; margin-bottom: 20px; }
        .content-card .card-header { border-bottom: 1px solid #eee; padding-bottom: 10px; margin-bottom: 15px; display: flex; align-items: center; justify-content: space-between; }
        .content-card .card-header h3 { margin: 0; font-size: 16px; font-weight: 600; }
        .data-table { width: 100%%; border-collapse: collapse; }
        .data-table th { background-color: #f5f5f5; padding: 12px 10px; text-align: left; font-weight: 600; font-size: 13px; color: #333; border-bottom: 2px solid #e0e0e0; }
        .data-table td { padding: 12px 10px; border-bottom: 1px solid #eee; font-size: 13px; }
        .data-table tr:hover { background-color: #fafafa; }
        .btn { display: inline-block; padding: 6px 15px; border-radius: 3px; cursor: pointer; font-size: 13px; border: none; transition: all 0.2s; text-decoration: none; }
        .btn-primary { background-color: #ffb800; color: #fff; }
        .btn-primary:hover { background-color: #e6a600; }
        .btn-default { background-color: #fff; color: #666; border: 1px solid #ddd; }
        .btn-default:hover { border-color: #ffb800; color: #ffb800; }
        .btn-danger { background-color: #e74c3c; color: #fff; }
        .btn-danger:hover { background-color: #c0392b; }
        .btn-sm { padding: 3px 10px; font-size: 12px; }
        .pagination { display: flex; justify-content: center; align-items: center; gap: 5px; padding: 15px 0; }
        .pagination a, .pagination span { display: inline-block; padding: 5px 10px; border: 1px solid #ddd; border-radius: 3px; cursor: pointer; font-size: 13px; text-decoration: none; color: #666; }
        .pagination a:hover, .pagination .current { background-color: #ffb800; color: #fff; border-color: #ffb800; }
        .search-form { display: flex; gap: 10px; align-items: center; margin-bottom: 15px; flex-wrap: wrap; }
        .search-form input, .search-form select { padding: 6px 10px; border: 1px solid #ddd; border-radius: 3px; font-size: 13px; }
        .search-form input { width: 200px; }
        .table-toolbar { display: flex; gap: 10px; margin-bottom: 15px; }
        .form-group { margin-bottom: 15px; }
        .form-group label { display: block; margin-bottom: 5px; font-weight: 500; }
        .form-group input, .form-group textarea, .form-group select { width: 100%%; padding: 8px 10px; border: 1px solid #ddd; border-radius: 3px; font-size: 14px; box-sizing: border-box; }
        .form-group textarea { min-height: 120px; resize: vertical; }
        .form-actions { padding-top: 15px; border-top: 1px solid #eee; }
        .stats-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 20px; margin-bottom: 20px; }
        .stat-card { background: #fff; border-radius: 4px; padding: 20px; box-shadow: 0 1px 3px rgba(0,0,0,0.05); text-align: center; }
        .stat-card .stat-value { font-size: 28px; font-weight: bold; color: #ffb800; }
        .stat-card .stat-label { color: #999; font-size: 13px; margin-top: 5px; }
    </style>
</head>
<body>
<div class="admin-layout">
    <aside class="admin-sidebar">
        <div class="logo">
            <i class="layui-icon layui-icon-home logo-icon"></i>
            MacCMS v10
        </div>
        <ul class="admin-menu">
            %s
        </ul>
    </aside>
    <div class="admin-main">
        <header class="admin-header">
            <div class="breadcrumb">
                <i class="layui-icon layui-icon-home"></i>
                %s
            </div>
            <div class="header-right">
                %s
                <div class="user-info">
                    <div class="avatar">A</div>
                    <span>admin</span>
                    <a href="%s/index/logout" class="btn btn-default btn-sm">退出</a>
                </div>
            </div>
        </header>
        <main class="admin-content">
            %s
        </main>
    </div>
</div>
<script>
    function toggleMenu(id) {
        var el = document.getElementById(id);
        if (el) el.classList.toggle('show');
    }
    function switchLang(lang) {
        fetch('%s/system/configlang', {
            method: 'POST',
            headers: {'Content-Type': 'application/x-www-form-urlencoded'},
            body: 'lang=' + lang
        }).then(r => r.json()).then(data => {
            if (data.code === 1) location.reload();
        });
    }
</script>
</body>
</html>`,
		html.EscapeString(data.Title),
		html.EscapeString(adminPath),
		menusHTML,
		html.EscapeString(data.Title),
		langHTML,
		html.EscapeString(adminPath),
		data.Content,
		html.EscapeString(adminPath),
	)
}

func buildMenusHTML(menus []map[string]interface{}) string {
	var result string
	for i, menu := range menus {
		icon := getString(menu, "icon")
		name := getString(menu, "name")
		sub := getSubMenu(menu)

		result += fmt.Sprintf(`<li>
                <span class="menu-item" data-menu="%d" onclick="toggleMenu('submenu_%d')">
                    <i class="layui-icon %s"></i>
                    %s
                </span>`,
			i, i, icon, html.EscapeString(name),
		)

		if len(sub) > 0 {
			result += fmt.Sprintf(`<ul class="submenu" id="submenu_%d">`, i)
			for _, s := range sub {
				controller := getString(s, "controller")
				action := getString(s, "action")
				subName := getString(s, "name")
				result += fmt.Sprintf(`<li>
                        <a href="%s/%s/%s">
                            %s
                        </a>
                    </li>`,
					html.EscapeString(config.GetInstance().GetAdminPath()), html.EscapeString(controller), html.EscapeString(action), html.EscapeString(subName),
				)
			}
			result += "</ul>"
		}
		result += "</li>"
	}
	return result
}

func buildLangSwitchHTML(languages []g.Map, currentLang string) string {
	result := `<select class="lang-switch" onchange="switchLang(this.value)">`
	for _, lang := range languages {
		code := lang["code"]
		name := lang["name"]
		selected := ""
		if code == currentLang {
			selected = "selected"
		}
		result += fmt.Sprintf(`<option value="%s" %s>%s</option>`,
			html.EscapeString(fmt.Sprintf("%v", code)), selected, html.EscapeString(fmt.Sprintf("%v", name)),
		)
	}
	result += "</select>"
	return result
}

func getString(m map[string]interface{}, key string) string {
	if val, ok := m[key]; ok {
		if s, ok := val.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", val)
	}
	return ""
}

func getInt(m map[string]interface{}, key string) int {
	if val, ok := m[key]; ok {
		switch v := val.(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		case string:
			n := 0
			fmt.Sscanf(v, "%d", &n)
			return n
		}
	}
	return 0
}

func getSubMenu(m map[string]interface{}) []map[string]interface{} {
	if val, ok := m["sub"]; ok {
		if sub, ok := val.([]map[string]interface{}); ok {
			return sub
		}
		if sub, ok := val.([]interface{}); ok {
			result := make([]map[string]interface{}, len(sub))
			for i, item := range sub {
				if m, ok := item.(map[string]interface{}); ok {
					result[i] = m
				}
			}
			return result
		}
	}
	return nil
}

func WriteAdminPage(r *ghttp.Request, title string, contentHTML string) {
	cfg := config.GetInstance()
	tplData := g.Map{
		"title":    title,
		"menus":    GetMenusForRequest(r),
		"langs":    GetLangs(),
		"config":   g.Map{"app": g.Map{"lang": cfg.App.Lang}},
		"version":  g.Map{"code": consts.AppVersion},
		"mac_lang": cfg.App.Lang,
		"key":      "",
	}
	tplData["adminPath"] = cfg.GetAdminPath()

	// Render head.html and foot.html separately, then combine with content.
	// This matches the original maccmsv10 iframe page structure.
	headContent, err := g.View().Parse(r.Context(), "admin/public/head.html", tplData)
	if err != nil {
		r.Response.Write("模板渲染失败: " + err.Error())
		return
	}
	footContent, _ := g.View().Parse(r.Context(), "admin/public/foot.html", tplData)

	r.Response.Write(headContent + "\n<div class=\"page-container p10\">\n" + contentHTML + "\n</div>\n" + footContent)
}

// GetMenus returns the admin menu structure matching the original MacCMS v10 format.
// The result is keyed by integer (starting from 1) and each entry contains
// "name" (module name) and "sub" (list of sub-menu items with name/url/icon).
// Menu names are translated via i18n so they follow the active language.
func GetMenus() []map[string]interface{} {
	i18nInst := i18n.GetInstance()
	result := make([]map[string]interface{}, 0, len(consts.MenuItems))
	for _, menu := range consts.MenuItems {
		item := map[string]interface{}{
			"name": i18nInst.T(getString(menu, "name")),
			"icon": menu["icon"],
		}
		if sub, ok := menu["sub"].([]map[string]interface{}); ok {
			subList := make([]map[string]string, 0, len(sub))
			for _, s := range sub {
				// Only show items where show=1 (matches PHP auth.php behavior)
				if getInt(s, "show") != 1 {
					continue
				}
				controller := getString(s, "controller")
				action := getString(s, "action")
				url := fmt.Sprintf("%s/%s/%s", config.GetInstance().GetAdminPath(), controller, action)
				// Support param field (e.g. "lock=1", "status=0")
				if param := getString(s, "param"); param != "" {
					url += "?" + param
				}
				subItem := map[string]string{
					"name":       i18nInst.T(getString(s, "name")),
					"url":        url,
					"icon":       getString(s, "icon"),
					"controller": controller,
					"action":     action,
				}
				subList = append(subList, subItem)
			}
			item["sub"] = subList
		}
		result = append(result, item)
	}
	return result
}

// GetMenusForRequest filters the admin menu by the logged-in administrator's
// admin_auth, matching PHP Index::index(). admin_id = 1 is the super admin and
// sees every menu item; unauthenticated requests (login page) keep the full
// structure because the sidebar is not rendered there.
func GetMenusForRequest(r *ghttp.Request) []map[string]interface{} {
	menus := GetMenus()
	if r == nil || r.Session == nil {
		return menus
	}
	adminID := r.Session.MustGet("admin_id").Int64()
	if adminID <= 1 {
		return menus
	}

	auths := "," + strings.ToLower(strings.TrimSpace(r.Session.MustGet("admin_auth").String())) + ","
	implicit := map[string]bool{
		"index/index":    true,
		"index/welcome":  true,
		"index/logout":   true,
		"index/login":    true,
		"index/clear":    true,
		"index/unlocked": true,
		"index/iframe":   true,
		"index/select":   true,
		"upload/upload":  true,
		"assistant/chat": true,
		"assistant/ping": true,
	}

	result := make([]map[string]interface{}, 0, len(menus))
	for _, menu := range menus {
		sub, ok := menu["sub"].([]map[string]string)
		if !ok {
			result = append(result, menu)
			continue
		}
		allowed := make([]map[string]string, 0, len(sub))
		for _, item := range sub {
			controller := strings.ToLower(strings.TrimSpace(item["controller"]))
			action := strings.ToLower(strings.TrimSpace(item["action"]))
			// Custom quick links have no controller/action; PHP keeps them.
			if controller == "" && action == "" {
				allowed = append(allowed, item)
				continue
			}
			key := controller + "/" + action
			if implicit[key] || strings.Contains(auths, ","+key+",") {
				allowed = append(allowed, item)
			}
		}
		if len(allowed) == 0 {
			continue
		}
		menu["sub"] = allowed
		result = append(result, menu)
	}
	return result
}

// GetLangs returns the list of supported language codes.
func GetLangs() []string {
	return []string{"zh-cn", "zh-tw", "en-us", "ja-jp", "ko-kr", "fr-fr", "de-de", "es-es", "pt-pt"}
}

// RenderAdminTpl renders an admin template file using GoFrame's view engine.
// It automatically injects menus, langs, config, title and other common variables
// needed by the original MacCMS v10 templates. Extra data passed via `data` will
// be merged on top of the defaults.
var (
	templateFuncsRegistered = false
	lastObservedReloadEpoch uint64
	adminTemplateCacheMu    sync.RWMutex
	adminTemplateCache      = map[string]*template.Template{}
	adminTemplateCacheEpoch uint64
)

// ResetTemplateFuncsRegistered invalidates the "template funcs already bound"
// flag so the next call to RenderAdminTpl re-registers all helpers. Used by
// the hot-update manager when templates are cleared to pick up any new funcs.
func ResetTemplateFuncsRegistered() {
	templateFuncsRegistered = false
}

// refreshForHotReload observes the service package's shared ReloadEpoch and,
// whenever it has advanced, drops process-local caches that must be invalidated
// when external files (templates / config / lang) are edited.
func refreshForHotReload() {
	cur := service.GetReloadEpoch()
	if cur == lastObservedReloadEpoch {
		return
	}
	// Drop our local caches in a deterministic order.
	templateFuncsRegistered = false
	ResetMaccmsConfigCache()
	adminTemplateCacheMu.Lock()
	adminTemplateCache = map[string]*template.Template{}
	adminTemplateCacheEpoch = cur
	adminTemplateCacheMu.Unlock()
	lastObservedReloadEpoch = cur
}

func RenderAdminTpl(r *ghttp.Request, tplPath string, data ...g.Map) {
	refreshForHotReload()

	if !templateFuncsRegistered {
		registerTemplateFuncs()
		templateFuncsRegistered = true
	}

	cfg := config.GetInstance()

	// Load full maccms config so all config keys (site, app, user, etc.) are available.
	// Clone before mutation: loadMaccmsConfig() returns a shared cached map.
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	} else {
		cloned := make(g.Map, len(cfgData))
		for k, v := range cfgData {
			cloned[k] = v
		}
		cfgData = cloned
	}
	// Ensure dynamic values are up to date
	appCfg, _ := cfgData["app"].(map[string]interface{})
	if appCfg == nil {
		appCfg = map[string]interface{}{}
	} else {
		clonedApp := make(map[string]interface{}, len(appCfg))
		for k, v := range appCfg {
			clonedApp[k] = v
		}
		appCfg = clonedApp
	}
	appCfg["lang"] = cfg.App.Lang
	appCfg["admin_login_verify"] = cfg.App.AdminLoginVerify
	cfgData["app"] = appCfg

	paramMap := r.GetMap()
	if paramMap == nil {
		paramMap = g.Map{}
	}
	tplData := g.Map{
		"title":       "MacCMS 管理后台",
		"menus":       GetMenusForRequest(r),
		"langs":       GetLangs(),
		"config":      cfgData,
		"version":     g.Map{"code": consts.AppVersion},
		"MAC_VERSION": consts.AppVersion,
		"mac_lang":    cfg.App.Lang,
		"key":         "",
		"is_iframe":   r.Cookie.Get("is_iframe").String(),
		"Request":     g.Map{"token": middleware.EnsureCSRFToken(r)},
		"param":       paramMap,
		"info":        g.Map{},
		"list":        []interface{}{},
		"total":       0,
		"limit":       10,
		"page":        1,
		"type_tree":   []interface{}{},
		"group_list":  map[string]interface{}{},
	}

	// Extract config.app values as top-level variables for template compatibility.
	// Always coerce to string so template functions like explode receive a string.
	for _, key := range []string{"vod_extend_weekday", "vod_extend_area", "vod_extend_lang"} {
		tplData[key] = configString(cfgData, key)
	}
	// Player and downer lists from config
	tplData["player_list"] = loadPlayerList()
	tplData["downer_list"] = loadDownerList()

	for _, d := range data {
		for k, v := range d {
			tplData[k] = v
		}
	}
	tplData["adminPath"] = config.GetInstance().GetAdminPath()

	// Ensure HTML content is rendered by browser, not displayed as plain text
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Try manual rendering first (handles ThinkPHP syntax conversion + includes)
	content := renderTemplateWithIncludes(tplPath, tplData)
	if content == "" {
		// Fall back to g.View().Parse() if manual rendering fails
		var err error
		content, err = g.View().Parse(r.Context(), tplPath, tplData)
		if err != nil {
			r.Response.Write("模板渲染失败: " + err.Error())
			return
		}
	}
	r.Response.Write(content)
}

// renderTemplateWithIncludes manually resolves {{template "path" .}} includes
// by reading the file content and combining it with the main template.
// Applies translateTemplateSyntax to convert ThinkPHP template syntax to Go template syntax.
func renderTemplateWithIncludes(tplPath string, data g.Map) string {
	adminTemplateCacheMu.RLock()
	cachedTemplate := adminTemplateCache[tplPath]
	adminTemplateCacheMu.RUnlock()
	if cachedTemplate != nil {
		return executeAdminTemplate(cachedTemplate, tplPath, data, "")
	}

	// Pair installer and login forms with the handlers shipped in this binary.
	// An older deployment may still have incompatible templates on disk.
	if useBundledAuthTemplate(tplPath) {
		content, err := service.GetEmbeddedTemplateContent("template/" + tplPath)
		if err != nil {
			return ""
		}
		return renderTemplateContent(tplPath, string(content), data)
	}

	// Collect all candidate template directories to handle different deployment modes
	candidates := []string{}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates, filepath.Join(exeDir, "resource", "template"))
		// Also check one level up (for development mode where binary is in hellogf/)
		candidates = append(candidates, filepath.Join(filepath.Dir(exeDir), "resource", "template"))
	}
	// Always try working directory first (works in dev mode)
	if wd, err := os.Getwd(); err == nil {
		candidates = append([]string{filepath.Join(wd, "resource", "template")}, candidates...)
	}
	candidates = append(candidates, "resource/template")

	// Find the first template directory that contains the requested file
	var tplDir string
	for _, candidate := range candidates {
		testPath := filepath.Join(candidate, tplPath)
		if _, err := os.Stat(testPath); err == nil {
			tplDir = candidate
			break
		}
	}
	// When no on-disk template directory exists (single-file deployment), read
	// the template from the embedded filesystem instead.
	if tplDir == "" {
		content, err := service.GetEmbeddedTemplateContent("template/" + tplPath)
		if err != nil {
			return ""
		}
		return renderTemplateContent(tplPath, string(content), data)
	}

	// Read the main template file
	fullPath := filepath.Join(tplDir, tplPath)
	mainContent, err := os.ReadFile(fullPath)
	if err != nil {
		content, embErr := service.GetEmbeddedTemplateContent("template/" + tplPath)
		if embErr != nil {
			return ""
		}
		return renderTemplateContent(tplPath, string(content), data)
	}

	return renderTemplateContent(tplPath, string(mainContent), data)
}

// renderTemplateContent renders translated template content, resolving includes
// from either the on-disk template directory or the embedded filesystem.
func renderTemplateContent(tplPath, rawContent string, data g.Map) string {
	// Apply ThinkPHP to Go template syntax conversion
	content := utils.TranslateTemplateSyntax(rawContent)
	if !strings.HasPrefix(tplPath, "install/") {
		content = strings.ReplaceAll(content, "/static/", config.GetInstance().GetAdminPath()+"/static/")
	}
	content = strings.ReplaceAll(content, "/admin/", config.GetInstance().GetAdminPath()+"/")

	// Resolve {{template "path" .}} includes by replacing them with file content
	re := regexp.MustCompile(`\{\{template "([^"]+)" \.\}\}`)
	includeDir := ""
	if !useBundledAuthTemplate(tplPath) {
		includeDir = tplDirForInclude(tplPath)
	}
	for {
		match := re.FindStringSubmatch(content)
		if match == nil {
			break
		}
		includePath := match[1]
		var incContent []byte
		var err error
		if includeDir != "" {
			incContent, err = os.ReadFile(filepath.Join(includeDir, includePath))
		}
		if includeDir == "" || err != nil {
			incContent, err = service.GetEmbeddedTemplateContent("template/" + includePath)
		}
		if err != nil {
			content = strings.Replace(content, match[0], "", 1)
			continue
		}
		incConverted := utils.TranslateTemplateSyntax(string(incContent))
		if !strings.HasPrefix(tplPath, "install/") {
			incConverted = strings.ReplaceAll(incConverted, "/static/", config.GetInstance().GetAdminPath()+"/static/")
		}
		incConverted = strings.ReplaceAll(incConverted, "/admin/", config.GetInstance().GetAdminPath()+"/")
		content = strings.Replace(content, match[0], incConverted, 1)
	}

	// Extract controller dir from tplPath (e.g. "admin/vod/index.html" -> "vod")
	ctrlDir := ""
	parts := strings.Split(tplPath, "/")
	if len(parts) >= 3 && parts[0] == "admin" {
		ctrlDir = parts[1]
	}

	funcMap := getTemplateFuncMap()
	if ctrlDir != "" {
		funcMap["url"] = func(path string) string {
			if strings.Contains(path, "/") {
				return config.GetInstance().GetAdminPath() + "/" + path
			}
			if strings.HasPrefix(path, ctrlDir+"/") {
				return config.GetInstance().GetAdminPath() + "/" + path
			}
			return config.GetInstance().GetAdminPath() + "/" + ctrlDir + "/" + path
		}
	}

	adminTemplateCacheMu.RLock()
	t := adminTemplateCache[tplPath]
	adminTemplateCacheMu.RUnlock()
	if t == nil {
		parsed, err := template.New("page").Funcs(funcMap).Parse(content)
		if err != nil {
			debugPath := "debug_combined_template.txt"
			os.WriteFile(debugPath, []byte(content), 0644)
			return "模板解析错误[" + tplPath + "]: " + err.Error() + " (combined content written to debug_combined_template.txt)"
		}
		adminTemplateCacheMu.Lock()
		if existing := adminTemplateCache[tplPath]; existing != nil {
			t = existing
		} else {
			adminTemplateCache[tplPath] = parsed
			t = parsed
		}
		adminTemplateCacheMu.Unlock()
	}

	return executeAdminTemplate(t, tplPath, data, content)
}

func executeAdminTemplate(t *template.Template, tplPath string, data g.Map, content string) string {
	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		debugPath := "debug_combined_template.txt"
		if content != "" {
			os.WriteFile(debugPath, []byte(content), 0644)
		}
		return "模板执行错误: " + err.Error() + " (combined content written to debug_combined_template.txt)"
	}
	return buf.String()
}

func useBundledAuthTemplate(path string) bool {
	return strings.HasPrefix(path, "install/") || path == "admin/index/login.html"
}

// tplDirForInclude returns the first usable on-disk template directory.
func tplDirForInclude(tplPath string) string {
	candidates := []string{}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates, filepath.Join(exeDir, "resource", "template"))
		candidates = append(candidates, filepath.Join(filepath.Dir(exeDir), "resource", "template"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append([]string{filepath.Join(wd, "resource", "template")}, candidates...)
	}
	candidates = append(candidates, "resource/template")
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, tplPath)); err == nil {
			return candidate
		}
	}
	return ""
}

// configString reads a key from cfgData["app"] and coerces it to a string.
// Returns empty string if the key is missing, nil, or not a string.
func configString(cfgData g.Map, key string) string {
	appCfg, ok := cfgData["app"].(map[string]interface{})
	if !ok {
		return ""
	}
	val, exists := appCfg[key]
	if !exists || val == nil {
		return ""
	}
	if s, ok := val.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", val)
}

// loadGroupList loads user groups from database as a map keyed by group_id string.
// Returns empty map if DB is unavailable.
func loadGroupList() map[string]interface{} {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		return map[string]interface{}{}
	}
	tableName := cfg.Database.Prefix + "group"
	records, err := db.Model(tableName).Order("group_id").All()
	if err != nil {
		return map[string]interface{}{}
	}
	result := map[string]interface{}{}
	for _, record := range records {
		item := g.Map{}
		for k, v := range record {
			item[k] = v.Val()
		}
		gid := fmt.Sprintf("%v", record["group_id"].Val())
		result[gid] = item
	}
	return result
}

// loadPlayerList loads vodplayer config from maccms_config.json
func loadPlayerList() []interface{} {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return []interface{}{}
	}
	if players, ok := cfgData["vodplayer"].(map[string]interface{}); ok {
		var result []interface{}
		for _, v := range players {
			if m, ok := v.(map[string]interface{}); ok {
				if m["status"] == "1" || m["status"] == 1 {
					result = append(result, m)
				}
			}
		}
		if result == nil {
			return []interface{}{}
		}
		return result
	}
	return []interface{}{}
}

// loadDownerList loads voddowner config from maccms_config.json
func loadDownerList() []interface{} {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return []interface{}{}
	}
	if downers, ok := cfgData["voddowner"].(map[string]interface{}); ok {
		var result []interface{}
		for _, v := range downers {
			if m, ok := v.(map[string]interface{}); ok {
				if m["status"] == "1" || m["status"] == 1 {
					result = append(result, m)
				}
			}
		}
		if result == nil {
			return []interface{}{}
		}
		return result
	}
	return []interface{}{}
}

// templateInt64 normalizes values coming from controllers/config into one
// numeric type so PHP-style comparisons never fail on int vs int64.
func templateInt64(v interface{}) int64 {
	return gconv.Int64(v)
}

func getTemplateFuncMap() template.FuncMap {
	return template.FuncMap{
		"index": func(value interface{}, keys ...interface{}) interface{} {
			if value == nil {
				return nil
			}
			current := reflect.ValueOf(value)
			for _, key := range keys {
				for current.IsValid() && (current.Kind() == reflect.Interface || current.Kind() == reflect.Pointer) {
					if current.IsNil() {
						return nil
					}
					current = current.Elem()
				}
				if !current.IsValid() {
					return nil
				}
				switch current.Kind() {
				case reflect.Map:
					mapKey := reflect.ValueOf(key)
					if !mapKey.IsValid() {
						return nil
					}
					if !mapKey.Type().AssignableTo(current.Type().Key()) {
						if !mapKey.Type().ConvertibleTo(current.Type().Key()) {
							return nil
						}
						mapKey = mapKey.Convert(current.Type().Key())
					}
					current = current.MapIndex(mapKey)
				case reflect.Array, reflect.Slice:
					idx := templateInt64(key)
					if idx < 0 || idx >= int64(current.Len()) {
						return nil
					}
					current = current.Index(int(idx))
				default:
					return nil
				}
			}
			if !current.IsValid() {
				return nil
			}
			return current.Interface()
		},
		"lang": func(key string) string { return i18n.GetInstance().T(key) },
		"url":  func(path string) string { return config.GetInstance().GetAdminPath() + "/" + path },
		"md5":  func(s string) string { h := md5.Sum([]byte(s)); return fmt.Sprintf("%x", h) },
		"strpos": func(haystack interface{}, needle string) bool {
			if haystack == nil {
				return false
			}
			return strings.Contains(fmt.Sprintf("%v", haystack), needle)
		},
		"explode": func(d, s string) []string { return strings.Split(s, d) },
		"in_array": func(v string, a []string) bool {
			for _, x := range a {
				if x == v {
					return true
				}
			}
			return false
		},
		"str_replace":      func(s, r, sub string) string { return strings.ReplaceAll(sub, s, r) },
		"mac_replace_text": func(text string, typ int) string { return utils.MacReplaceText(text, typ) },
		"mac_get_mid_text": func(mid interface{}) string {
			midStr := fmt.Sprintf("%v", mid)
			midMap := map[string]string{
				"1":  i18n.GetInstance().T("vod"),
				"2":  i18n.GetInstance().T("art"),
				"3":  i18n.GetInstance().T("topic"),
				"4":  i18n.GetInstance().T("comment"),
				"5":  i18n.GetInstance().T("gbook"),
				"6":  i18n.GetInstance().T("user"),
				"7":  i18n.GetInstance().T("label"),
				"8":  i18n.GetInstance().T("actor"),
				"9":  i18n.GetInstance().T("role"),
				"10": i18n.GetInstance().T("plot"),
				"11": i18n.GetInstance().T("website"),
				"12": i18n.GetInstance().T("manga"),
				"13": i18n.GetInstance().T("drama_module"),
			}
			if text, ok := midMap[midStr]; ok {
				return text
			}
			return midStr
		},
		"empty":      func(v interface{}) bool { return v == nil },
		"isset":      func(v interface{}) bool { return v != nil },
		"date":       func(f string, t int64) string { return time.Unix(t, 0).Format("2006-01-02 15:04:05") },
		"strtoupper": strings.ToUpper,
		"is_array":   func(v interface{}) bool { return false },
		"gt":         func(a, b interface{}) bool { return templateInt64(a) > templateInt64(b) },
		"lt":         func(a, b interface{}) bool { return templateInt64(a) < templateInt64(b) },
		"ge":         func(a, b interface{}) bool { return templateInt64(a) >= templateInt64(b) },
		"le":         func(a, b interface{}) bool { return templateInt64(a) <= templateInt64(b) },
		"egt":        func(a, b interface{}) bool { return templateInt64(a) >= templateInt64(b) },
		"ne":         func(a, b interface{}) bool { return fmt.Sprintf("%v", a) != fmt.Sprintf("%v", b) },
		"eq":         func(a, b interface{}) bool { return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b) },
		"mod": func(a, b interface{}) int64 {
			vb := templateInt64(b)
			if vb == 0 {
				return 0
			}
			return templateInt64(a) % vb
		},
		"add": func(a, b interface{}) int64 { return templateInt64(a) + templateInt64(b) },
		"sub": func(a, b interface{}) int64 { return templateInt64(a) - templateInt64(b) },
		"mul": func(a, b interface{}) int64 { return templateInt64(a) * templateInt64(b) },
		"div": func(a, b interface{}) int64 {
			vb := templateInt64(b)
			if vb == 0 {
				return 0
			}
			return templateInt64(a) / vb
		},
		"print": func(args ...interface{}) string {
			r := ""
			for _, a := range args {
				r += fmt.Sprintf("%v", a)
			}
			return r
		},
		"safehtml": func(s string) template.HTML { return template.HTML(s) },
		"json": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"mac_filter_xss":         func(s string) string { return s },
		"mac_restore_htmlfilter": func(s string) string { return s },
		"addslashes":             func(s string) string { return s },
		"or": func(args ...interface{}) interface{} {
			if len(args) == 0 { return nil }
			for i, v := range args {
				if i == len(args)-1 { return v }
				if v == nil { continue }
				switch val := v.(type) {
				case bool:
					if val { return v }
				case string:
					if val != "" { return v }
				case int:
					if val != 0 { return v }
				case int64:
					if val != 0 { return v }
				case float64:
					if val != 0 { return v }
				default:
					return v
				}
			}
			return args[len(args)-1]
		},
		"toString": func(v interface{}) string { return fmt.Sprintf("%v", v) },
		"toint": func(v interface{}) int64 {
			switch val := v.(type) {
			case int:
				return int64(val)
			case int64:
				return val
			case float64:
				return int64(val)
			case string:
				var i int64
				fmt.Sscanf(val, "%d", &i)
				return i
			default:
				return 0
			}
		},
		"default": func(def interface{}, val ...interface{}) interface{} {
			if len(val) == 0 || val[0] == nil || val[0] == "" {
				return def
			}
			return val[0]
		},
		"nestedIndex": func(m interface{}, keys ...interface{}) interface{} {
			current := m
			for _, key := range keys {
				if current == nil {
					return nil
				}
				mapVal, ok := current.(map[string]interface{})
				if !ok {
					return nil
				}
				keyStr := fmt.Sprintf("%v", key)
				val, exists := mapVal[keyStr]
				if !exists {
					return nil
				}
				current = val
			}
			return current
		},
	}
}
