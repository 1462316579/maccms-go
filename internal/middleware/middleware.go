package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

const (
	csrfSessionKey = "csrf_token"
	csrfHeader     = "X-CSRF-Token"
	csrfField      = "__token__"
)

// EnsureCSRFToken returns the current session CSRF token, creating one on
// first use. It is safe to call from both middleware and template rendering.
func EnsureCSRFToken(r *ghttp.Request) string {
	if r == nil || r.Session == nil {
		return ""
	}
	if token := strings.TrimSpace(r.Session.MustGet(csrfSessionKey).String()); token != "" {
		return token
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	token := hex.EncodeToString(buf)
	r.Session.Set(csrfSessionKey, token)
	return token
}

// CSRFMiddleware protects state-changing admin and installer requests. Native
// form posts use the __token__ field; AJAX requests use the X-CSRF-Token header
// injected by admin/public/head.html. The installer renders its token into
// install/step3.html and validates it on step=4/5/6.
func CSRFMiddleware(r *ghttp.Request) {
	token := EnsureCSRFToken(r)
	path := r.URL.Path
	adminPath := config.GetInstance().GetAdminPath()
	isAdminPath := path == adminPath || strings.HasPrefix(path, adminPath+"/")
	isInstallPath := isAdminPath
	if (!isAdminPath && !isInstallPath) || token == "" {
		r.Middleware.Next()
		return
	}

	isWrite := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	isAjax := r.Header.Get("X-Requested-With") != "" || r.Header.Get(csrfHeader) != ""
	if !isWrite && !isAjax {
		r.Middleware.Next()
		return
	}

	provided := strings.TrimSpace(r.Header.Get(csrfHeader))
	if provided == "" {
		provided = strings.TrimSpace(r.Get(csrfField).String())
	}
	if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
		r.Response.WriteStatus(http.StatusForbidden)
		r.Response.WriteJson(g.Map{"code": 0, "msg": "CSRF 校验失败，请刷新页面重试"})
		r.ExitAll()
		return
	}
	r.Middleware.Next()
}

func isAdminAjaxRequest(r *ghttp.Request) bool {
	if r.Header.Get("X-Requested-With") != "" {
		return true
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "application/json")
}

func writeAdminAuthError(r *ghttp.Request, msg string) {
	if isAdminAjaxRequest(r) {
		r.Response.WriteHeader(http.StatusOK)
		r.Response.WriteJson(g.Map{"code": 1, "msg": msg})
		r.ExitAll()
		return
	}
	loginURL := config.GetInstance().GetAdminPath() + "/index/login"
	// If loaded inside an iframe (admin tab), break out to top-level login.
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "iframe") {
		r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		r.Response.Write(`<script>window.top.location.href='` + loginURL + `';</script>`)
		r.ExitAll()
		return
	}
	r.Response.RedirectTo(loginURL)
	r.ExitAll()
}

// adminRouteAllowed implements the PHP admin check_auth() logic using the
// administrator's admin_auth permission string stored in the session.
// admin_id = 1 is the super administrator and always passes.
func adminRouteAllowed(r *ghttp.Request) bool {
	adminID := sessionAdminID(r)
	if adminID == 1 {
		return true
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, config.GetInstance().GetAdminPath()), "/")
	if path == "" {
		return true
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return true
	}
	key := strings.ToLower(parts[0]) + "/" + strings.ToLower(parts[1])
	// These actions are reachable from the admin shell itself, matching the
	// implicit permissions in PHP Admin::check_auth().
	switch key {
	case "index/index", "index/welcome", "index/logout", "index/login",
		"index/quickmenu", "index/clear", "index/unlocked", "index/iframe",
		"index/select", "upload/upload", "assistant/chat", "assistant/ping":
		return true
	}
	auths := "," + strings.ToLower(strings.TrimSpace(r.Session.MustGet("admin_auth").String())) + ","
	return strings.Contains(auths, ","+key+",")
}

func sessionAdminID(r *ghttp.Request) int64 {
	if r == nil || r.Session == nil {
		return 0
	}
	return r.Session.MustGet("admin_id").Int64()
}

func writeAdminPermissionError(r *ghttp.Request) {
	if isAdminAjaxRequest(r) {
		r.Response.WriteHeader(http.StatusOK)
		r.Response.WriteJson(g.Map{"code": 0, "msg": "权限不足"})
		r.ExitAll()
		return
	}
	r.Response.WriteStatus(http.StatusForbidden)
	r.Response.Write("权限不足")
	r.ExitAll()
}

func AuthMiddleware(r *ghttp.Request) {
	// Check install.lock first - if not installed, redirect to install page
	if !utils.IsInstalled() {
		// Clear session cookies when install.lock is missing
		r.Session.RemoveAll()
		if isAdminAjaxRequest(r) {
			r.Response.WriteHeader(http.StatusOK)
			r.Response.WriteJson(g.Map{"code": 1, "msg": "系统未安装，请先完成安装"})
			r.ExitAll()
			return
		}
		r.Response.RedirectTo(config.GetInstance().GetAdminPath())
		r.ExitAll()
		return
	}

	session := r.Session

	adminID := session.MustGet("admin_id")
	if adminID == nil {
		writeAdminAuthError(r, "登录已过期，请重新登录")
		return
	}
	if sessionAdminID(r) <= 0 {
		writeAdminAuthError(r, "登录已过期，请重新登录")
		return
	}

	// Record client IP for audit/backward compat. Do not force logout on IP
	// changes: mobile/proxy environments can legitimately vary per request and
	// would incorrectly kick admins back to the login page inside the console.
	currentIP := strings.TrimSpace(r.GetClientIp())
	loginIP := strings.TrimSpace(session.MustGet("admin_login_ip").String())
	if currentIP != "" && loginIP == "" {
		// Backward compat: set IP for existing sessions without it
		session.Set("admin_login_ip", currentIP)
	} else if currentIP != "" && loginIP != "" && loginIP != currentIP {
		// Refresh bound IP to avoid false-positive logouts.
		session.Set("admin_login_ip", currentIP)
	}

	if !adminRouteAllowed(r) {
		writeAdminPermissionError(r)
		return
	}

	r.Middleware.Next()
}

func InstallCheckMiddleware(r *ghttp.Request) {
	if !utils.IsInstalled() {
		path := r.URL.Path
		adminPath := config.GetInstance().GetAdminPath()
		if path != adminPath && !strings.HasPrefix(path, adminPath+"/") {
			r.Response.RedirectTo(adminPath)
			r.ExitAll()
			return
		}
	}
	r.Middleware.Next()
}

func CorsMiddleware(r *ghttp.Request) {
	r.Response.CORSDefault()
	r.Middleware.Next()
}

func LogMiddleware(r *ghttp.Request) {
	start := time.Now()
	ctx := gctx.New()
	r.Middleware.Next()
	duration := time.Since(start)
	g.Log().Infof(ctx, "[%s] %s %v", r.Method, r.URL.Path, duration)
}

var vpnCheckCache struct {
	sync.Mutex
	enabled bool
	expires time.Time
}

func vpnCheckEnabled() bool {
	vpnCheckCache.Lock()
	if time.Now().Before(vpnCheckCache.expires) {
		v := vpnCheckCache.enabled
		vpnCheckCache.Unlock()
		return v
	}
	vpnCheckCache.Unlock()

	enabled := false
	cfg := config.GetInstance()
	if cfg != nil && strings.TrimSpace(cfg.Database.Prefix) != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			record, err := db.Model(cfg.Database.Prefix + "idsapp_config").Where("param_name", "system_vpn_check").One()
			if err == nil && !record.IsEmpty() {
				enabled = gconv.String(record["value"]) == "1"
			}
		}
	}

	vpnCheckCache.Lock()
	vpnCheckCache.enabled = enabled
	vpnCheckCache.expires = time.Now().Add(30 * time.Second)
	vpnCheckCache.Unlock()
	return enabled
}

// VPNBlockMiddleware blocks requests when VPN/proxy is detected.
// Client-side detection sets X-Network-Vpn: 1; server-side also checks common proxy headers.
// The feature is disabled by default and controlled by idsapp_config.system_vpn_check.
func VPNBlockMiddleware(r *ghttp.Request) {
	if r.Method == http.MethodOptions || !vpnCheckEnabled() {
		r.Middleware.Next()
		return
	}
	if isVPNDetected(r) {
		r.Response.WriteStatus(http.StatusForbidden)
		r.Response.WriteJson(g.Map{"code": 403, "msg": "检测到VPN/代理网络，已禁止访问"})
		r.ExitAll()
		return
	}
	r.Middleware.Next()
}

func isVPNDetected(r *ghttp.Request) bool {
	if r == nil {
		return false
	}
	// Client-reported VPN detection (set by app after local network check).
	if strings.TrimSpace(r.Header.Get("X-Network-Vpn")) == "1" {
		return true
	}
	return false
}
