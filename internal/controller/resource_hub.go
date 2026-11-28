package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type ResourceHubController struct{}

func NewResourceHubController() *ResourceHubController {
	return &ResourceHubController{}
}

type rhSite struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Type     string `json:"type"`
	Mid      string `json:"mid"`
	Desc     string `json:"desc"`
	Category string `json:"category"`
}

const rhCustomFile = "runtime/resource_sites_custom.json"

func rhLoadCustom() []rhSite {
	sites := []rhSite{}
	b, err := os.ReadFile(rhCustomFile)
	if err == nil {
		json.Unmarshal(b, &sites)
	}
	return sites
}

func rhSaveCustom(sites []rhSite) error {
	os.MkdirAll(filepath.Dir(rhCustomFile), 0755)
	b, _ := json.MarshalIndent(sites, "", "  ")
	return os.WriteFile(rhCustomFile, b, 0644)
}

// Index 资源中心首页：分组列出自定义站点
func (c *ResourceHubController) Index(r *ghttp.Request) {
	custom := rhLoadCustom()
	grouped := g.Map{}
	catNames := map[string]string{
		"main": "综合资源站（推荐）", "vod": "影视资源站", "short": "短剧资源站",
		"anime": "动漫资源站", "art": "资讯资源站", "midnight": "午夜资源站", "custom": "自定义资源站",
	}
	if len(custom) > 0 {
		sites := []interface{}{}
		for _, s := range custom {
			sites = append(sites, g.Map{
				"name": s.Name, "url": s.URL, "type": s.Type, "mid": s.Mid, "desc": s.Desc,
				"recommend": 0, "verified": false,
			})
		}
		grouped["custom"] = g.Map{"title": catNames["custom"], "sites": sites}
	}
	RenderAdminTpl(r, "admin/resourcehub/index.html", g.Map{
		"sites":       grouped,
		"cloud_error": len(custom) == 0,
		"title":       "资源中心",
	})
}

// Check 检测资源站 API 可用性
func (c *ResourceHubController) Check(r *ghttp.Request) {
	apiURL := r.Get("url").String()
	if !strings.HasPrefix(apiURL, "http") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "URL 非法"})
		return
	}
	client := &http.Client{Timeout: 15 * time.Second}
	req, _ := http.NewRequest("GET", apiURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "连接失败: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var res map[string]interface{}
	if err := json.Unmarshal(body, &res); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非有效的采集 API 响应"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "接口可用", "data": g.Map{"total": res["total"]}})
}

// AddToCollect 加入采集接口
func (c *ResourceHubController) AddToCollect(r *ghttp.Request) {
	name := r.Get("name").String()
	siteURL := r.Get("url").String()
	typ := r.Get("type").String()
	if typ == "" {
		typ = "2"
	}
	mid := r.Get("mid").String()
	if mid == "" {
		mid = "1"
	}
	if name == "" || !strings.HasPrefix(siteURL, "http") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "collect"
	exists, _ := db.Model(tableName).Where("collect_url", siteURL).One()
	if exists != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "该接口已存在"})
		return
	}
	_, err = db.Model(tableName).Data(g.Map{
		"collect_name": name, "collect_url": siteURL, "collect_type": typ,
		"collect_mid": mid, "collect_opt": "1", "collect_filter": "0",
		"collect_sync_pic_opt": "0", "collect_param": "",
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已加入采集接口"})
}

// AddCustomSite 添加自定义资源站
func (c *ResourceHubController) AddCustomSite(r *ghttp.Request) {
	name := r.Get("name").String()
	siteURL := r.Get("url").String()
	if name == "" || !strings.HasPrefix(siteURL, "http") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	sites := rhLoadCustom()
	for _, s := range sites {
		if s.URL == siteURL {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "该站点已存在"})
			return
		}
	}
	typ := r.Get("type").String()
	if typ == "" {
		typ = "2"
	}
	mid := r.Get("mid").String()
	if mid == "" {
		mid = "1"
	}
	sites = append(sites, rhSite{Name: name, URL: siteURL, Type: typ, Mid: mid, Desc: r.Get("desc").String(), Category: "custom"})
	if err := rhSaveCustom(sites); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "添加成功"})
}

// DelCustomSite 删除自定义资源站
func (c *ResourceHubController) DelCustomSite(r *ghttp.Request) {
	siteURL := r.Get("url").String()
	sites := rhLoadCustom()
	out := []rhSite{}
	for _, s := range sites {
		if s.URL != siteURL {
			out = append(out, s)
		}
	}
	rhSaveCustom(out)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// MultiCollect 批量采集（跳转到采集入口）
func (c *ResourceHubController) MultiCollect(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 1, "msg": "请在采集接口中执行批量采集"})
}

// Poster 海报设置（占位）
func (c *ResourceHubController) Poster(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 1, "msg": "海报功能"})
}

// GetTypes 获取资源站分类（远程）
func (c *ResourceHubController) GetTypes(r *ghttp.Request) {
	apiURL := r.Get("url").String()
	if !strings.HasPrefix(apiURL, "http") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "URL 非法"})
		return
	}
	sep := "?"
	if strings.Contains(apiURL, "?") {
		sep = "&"
	}
	full := apiURL + sep + "ac=list"
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(full)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var res map[string]interface{}
	if err := json.Unmarshal(body, &res); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "解析失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "data": res["class"]})
}

var _ = url.Values{}
