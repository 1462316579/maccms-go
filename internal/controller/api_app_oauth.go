package controller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"
	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type AppOAuthController struct{}

func NewAppOAuthController() *AppOAuthController { return &AppOAuthController{} }

type appOAuthState struct {
	provider, redirect string
	expires            time.Time
	userID             int
}

var appOAuthStates = struct {
	sync.Mutex
	values map[string]appOAuthState
}{values: map[string]appOAuthState{}}

func appOAuthProvider(provider string) (authURL, tokenURL, userURL, scope, idField, nameField string, ok bool) {
	switch strings.ToLower(provider) {
	case "github":
		return "https://github.com/login/oauth/authorize", "https://github.com/login/oauth/access_token", "https://api.github.com/user", "read:user user:email", "id", "login", true
	case "gitee":
		return "https://gitee.com/oauth/authorize", "https://gitee.com/oauth/token", "https://gitee.com/api/v5/user", "user_info emails", "id", "login", true
	case "google":
		return "https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://openidconnect.googleapis.com/v1/userinfo", "openid email profile", "sub", "name", true
	default:
		return "", "", "", "", "", "", false
	}
}

func oauthProviderConfig(provider string) (map[string]interface{}, bool) {
	root := loadMaccmsConfig()
	if root == nil {
		return nil, false
	}
	connect, _ := root["connect"].(map[string]interface{})
	providerConfig, _ := connect[provider].(map[string]interface{})
	registrationEnabled := idsappConfigValue("oauth_"+provider+"_register") == "1"
	return providerConfig, registrationEnabled && providerConfig != nil && gconv.Int(providerConfig["status"]) == 1 && gconv.String(providerConfig["key"]) != "" && gconv.String(providerConfig["secret"]) != ""
}

func (c *AppOAuthController) Config(r *ghttp.Request) {
	providers := make([]g.Map, 0, 3)
	for _, name := range []string{"github", "gitee", "google"} {
		_, enabled := oauthProviderConfig(name)
		providers = append(providers, g.Map{"provider": name, "enabled": enabled})
	}
	r.Response.WriteJson(g.Map{"code": 1, "data": g.Map{"providers": providers}})
}

func (c *AppOAuthController) Poll(r *ghttp.Request) {
	stateKey := r.Get("state").String()
	appOAuthStates.Lock()
	state, ok := appOAuthStates.values[stateKey]
	appOAuthStates.Unlock()
	if !ok || time.Now().After(state.expires) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "登录状态无效或已过期"})
		return
	}
	if state.userID == 0 {
		r.Response.WriteJson(g.Map{"code": 2, "msg": "等待用户完成授权"})
		return
	}
	userData := g.Map{"user_id": state.userID, "token": issueAppToken(state.userID)}
	if db, err := service.GetDB(); err == nil && db != nil {
		user, _ := db.Model(config.GetInstance().Database.Prefix+"user").Where("user_id", state.userID).One()
		if user != nil {
			userData["user_name"] = gconv.String(user["user_name"])
			userData["user_nick_name"] = gconv.String(user["user_nick_name"])
			userData["user_portrait"] = gconv.String(user["user_portrait"])
			userData["user_qq"] = gconv.String(user["user_qq"])
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "data": userData})
	appOAuthStates.Lock()
	delete(appOAuthStates.values, stateKey)
	appOAuthStates.Unlock()
}

func (c *AppOAuthController) Start(r *ghttp.Request) {
	provider := strings.ToLower(r.Get("provider").String())
	authURL, _, _, scope, _, _, supported := appOAuthProvider(provider)
	settings, enabled := oauthProviderConfig(provider)
	if !supported || !enabled {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "该第三方登录未启用"})
		return
	}
	callback := strings.TrimRight(appOAuthSiteURL(), "/") + "/api/v1/user/oauth/callback/" + provider
	if _, err := url.ParseRequestURI(callback); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请先配置有效的网站域名"})
		return
	}
	randomState := make([]byte, 24)
	if _, err := rand.Read(randomState); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "OAuth state 生成失败"})
		return
	}
	state := hex.EncodeToString(randomState)
	appOAuthStates.Lock()
	appOAuthStates.values[state] = appOAuthState{provider: provider, redirect: r.Get("redirect_uri").String(), expires: time.Now().Add(5 * time.Minute)}
	appOAuthStates.Unlock()
	query := url.Values{"client_id": {gconv.String(settings["key"])}, "redirect_uri": {callback}, "state": {state}, "scope": {scope}, "response_type": {"code"}}
	r.Response.WriteJson(g.Map{"code": 1, "data": g.Map{"auth_url": authURL + "?" + query.Encode(), "state": state}})
}

func (c *AppOAuthController) Callback(r *ghttp.Request) {
	provider := strings.ToLower(r.Get("provider").String())
	stateKey := r.Get("state").String()
	appOAuthStates.Lock()
	saved, exists := appOAuthStates.values[stateKey]
	appOAuthStates.Unlock()
	if !exists || saved.provider != provider || time.Now().After(saved.expires) {
		appOAuthStates.Lock()
		delete(appOAuthStates.values, stateKey)
		appOAuthStates.Unlock()
		r.Response.WriteJson(g.Map{"code": 0, "msg": "登录状态无效或已过期"})
		return
	}
	if r.Get("error").String() != "" {
		appOAuthStates.Lock()
		delete(appOAuthStates.values, stateKey)
		appOAuthStates.Unlock()
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户取消授权"})
		return
	}
	settings, enabled := oauthProviderConfig(provider)
	if !enabled {
		appOAuthStates.Lock()
		delete(appOAuthStates.values, stateKey)
		appOAuthStates.Unlock()
		r.Response.WriteJson(g.Map{"code": 0, "msg": "该第三方登录未启用"})
		return
	}
	_, tokenURL, userURL, _, idField, nameField, _ := appOAuthProvider(provider)
	form := url.Values{"client_id": {gconv.String(settings["key"])}, "client_secret": {gconv.String(settings["secret"])}, "code": {r.Get("code").String()}, "grant_type": {"authorization_code"}}
	callback := strings.TrimRight(appOAuthSiteURL(), "/") + "/api/v1/user/oauth/callback/" + provider
	form.Set("redirect_uri", callback)
	client := &http.Client{Timeout: 12 * time.Second}
	tokenReq, _ := http.NewRequest(http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")
	tokenResp, err := client.Do(tokenReq)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "第三方授权请求失败"})
		return
	}
	defer tokenResp.Body.Close()
	var tokenData map[string]interface{}
	if json.NewDecoder(tokenResp.Body).Decode(&tokenData) != nil || gconv.String(tokenData["access_token"]) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "获取第三方访问令牌失败"})
		return
	}
	userReq, _ := http.NewRequest(http.MethodGet, userURL, nil)
	userReq.Header.Set("Authorization", "Bearer "+gconv.String(tokenData["access_token"]))
	userReq.Header.Set("Accept", "application/json")
	userReq.Header.Set("User-Agent", "MacCMS-App")
	userResp, err := client.Do(userReq)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "获取第三方用户信息失败"})
		return
	}
	defer userResp.Body.Close()
	var profile map[string]interface{}
	if json.NewDecoder(userResp.Body).Decode(&profile) != nil || profile[idField] == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "第三方用户资料无效"})
		return
	}
	if provider == "github" && gconv.String(profile["email"]) == "" {
		emailReq, _ := http.NewRequest(http.MethodGet, "https://api.github.com/user/emails", nil)
		emailReq.Header.Set("Authorization", "Bearer "+gconv.String(tokenData["access_token"]))
		emailReq.Header.Set("Accept", "application/json")
		emailReq.Header.Set("User-Agent", "MacCMS-App")
		if emailResp, requestErr := client.Do(emailReq); requestErr == nil {
			var emails []map[string]interface{}
			if json.NewDecoder(emailResp.Body).Decode(&emails) == nil {
				for _, entry := range emails {
					if gconv.Bool(entry["primary"]) && gconv.Bool(entry["verified"]) {
						profile["email"] = entry["email"]
						break
					}
				}
			}
			_ = emailResp.Body.Close()
		}
	}
	uid, err := oauthFindOrCreateUser(provider, gconv.String(profile[idField]), gconv.String(profile[nameField]), gconv.String(profile["email"]))
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Session.Set("user_id", uid)
	appOAuthStates.Lock()
	saved.userID = uid
	appOAuthStates.values[stateKey] = saved
	appOAuthStates.Unlock()
	result := g.Map{"code": 1, "msg": "授权成功，请返回 APP 完成登录"}
	if saved.redirect != "" {
		target, parseErr := url.Parse(saved.redirect)
		if parseErr == nil && (target.Scheme == "ovofun" || target.Scheme == "https") {
			query := target.Query()
			query.Set("token", issueAppToken(uid))
			query.Set("user_id", fmt.Sprint(uid))
			target.RawQuery = query.Encode()
			r.Response.RedirectTo(target.String())
			return
		}
	}
	r.Response.WriteJson(result)
}

func appOAuthSiteURL() string {
	root := loadMaccmsConfig()
	if root == nil {
		return ""
	}
	site, _ := root["site"].(map[string]interface{})
	return gconv.String(site["site_url"])
}

func oauthFindOrCreateUser(provider, externalID, displayName, email string) (int, error) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return 0, fmt.Errorf("数据库连接失败")
	}
	prefix := config.GetInstance().Database.Prefix
	linkTable := prefix + "user_oauth"
	_, _ = db.Exec(context.Background(), fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (`provider` varchar(24) NOT NULL, `external_id` varchar(191) NOT NULL, `user_id` int NOT NULL, `created_at` bigint NOT NULL, UNIQUE KEY `uniq_provider_user` (`provider`,`external_id`), KEY `idx_user_id` (`user_id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4", linkTable))
	link, _ := db.Model(linkTable).Where("provider", provider).Where("external_id", externalID).One()
	if link != nil {
		userID := gconv.Int(link["user_id"])
		user, _ := db.Model(prefix+"user").Where("user_id", userID).Where("user_status", 1).One()
		if user == nil {
			return 0, fmt.Errorf("账号已被禁用或不存在")
		}
		return userID, nil
	}
	base := provider + "_" + externalID
	username := base
	for n := 0; n < 4; n++ {
		existing, _ := db.Model(prefix+"user").Where("user_name", username).One()
		if existing == nil {
			break
		}
		username = fmt.Sprintf("%s_%d", base, n+1)
	}
	password, err := utils.HashPassword(utils.GenRandomString(40))
	if err != nil {
		return 0, fmt.Errorf("用户初始化失败")
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = username
	}
	insert, err := db.Model(prefix + "user").Data(g.Map{"user_name": username, "user_pwd": password, "user_nick_name": name, "user_email": email, "user_status": 1, "group_id": 1, "user_points": 0, "user_reg_time": time.Now().Unix(), "user_reg_ip": 0}).Insert()
	if err != nil {
		return 0, fmt.Errorf("APP第三方账号创建失败")
	}
	userID := gconv.Int(insert)
	_, err = db.Model(linkTable).Data(g.Map{"provider": provider, "external_id": externalID, "user_id": userID, "created_at": time.Now().Unix()}).Insert()
	if err != nil {
		return 0, fmt.Errorf("关联第三方账号失败")
	}
	return userID, nil
}
