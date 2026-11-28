package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type UrlsendController struct{}

func NewUrlsendController() *UrlsendController {
	return &UrlsendController{}
}

// Index GET 渲染配置页；POST 保存 urlsend 配置
func (c *UrlsendController) Index(r *ghttp.Request) {
	if r.Method == "POST" {
		cfgData := loadMaccmsConfig()
		if cfgData == nil {
			cfgData = g.Map{}
		}
		cfgData["urlsend"] = parseFormSection(r, "urlsend")
		if err := saveMaccmsConfig(cfgData); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	cfgData := loadMaccmsConfig()
	urlsendCfg := g.Map{}
	if cfgData != nil {
		if u, ok := cfgData["urlsend"].(map[string]interface{}); ok {
			urlsendCfg = u
		}
	}
	RenderAdminTpl(r, "admin/urlsend/index.html", g.Map{
		"config": urlsendCfg,
		"title":  "URL推送",
	})
}

// urlInfo 各 mid 对应的表与字段
var urlsendMids = map[int]struct {
	table  string
	idCol  string
	nameCol string
	statusCol string
	timeCol string
	urlPrefix string
}{
	1:  {"vod", "vod_id", "vod_name", "vod_status", "vod_time", "/vod/detail/id/"},
	2:  {"art", "art_id", "art_name", "art_status", "art_time", "/art/detail/id/"},
	3:  {"topic", "topic_id", "topic_name", "topic_status", "topic_time", "/topic/detail/id/"},
	8:  {"actor", "actor_id", "actor_name", "actor_status", "actor_time", "/actor/detail/id/"},
	11: {"website", "website_id", "website_name", "website_status", "website_time", "/website/detail/id/"},
	12: {"manga", "manga_id", "manga_name", "manga_status", "manga_time", "/manga/detail/id/"},
}

// Data 收集待推送 URL 列表，返回 JSON（含分页）
func (c *UrlsendController) Data(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	info, ok := urlsendMids[mid]
	if !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 50
	}
	ids := r.Get("ids").String()
	ac2 := r.Get("ac2").String()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + info.table
	model := db.Model(tableName).Where(info.statusCol, 1)
	if ac2 == "today" {
		model = model.WhereGT(info.timeCol, todayStart())
	}
	if ids != "" {
		model = model.WhereIn(info.idCol, strings.Split(ids, ","))
	}
	total, _ := model.Count()
	pagecount := (total + limit - 1) / limit
	records, _ := model.OrderAsc(info.idCol).Limit(limit).Offset((page - 1) * limit).All()

	siteURL := getSiteURL()
	urls := []interface{}{}
	items := []interface{}{}
	for _, v := range records {
		id := v[info.idCol].String()
		u := siteURL + info.urlPrefix + id + ".html"
		urls = append(urls, u)
		items = append(items, g.Map{"id": id, "name": v[info.nameCol].String(), "url": u})
	}
	r.Response.WriteJson(g.Map{
		"code": 1, "total": total, "page": page, "pagecount": pagecount,
		"urls": urls, "list": items,
	})
}

// Push 推送到指定渠道（baidu/baidufast）
func (c *UrlsendController) Push(r *ghttp.Request) {
	ac := r.Get("ac").String()
	if ac != "baidu" && ac != "baidufast" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不支持的推送渠道"})
		return
	}

	// 收集本页 URL
	mid := r.Get("mid").Int()
	info, ok := urlsendMids[mid]
	if !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := 50
	tableName := cfg.Database.Prefix + info.table
	model := db.Model(tableName).Where(info.statusCol, 1)
	if r.Get("ac2").String() == "today" {
		model = model.WhereGT(info.timeCol, todayStart())
	}
	if ids := r.Get("ids").String(); ids != "" {
		model = model.WhereIn(info.idCol, strings.Split(ids, ","))
	}
	total, _ := model.Count()
	pagecount := (total + limit - 1) / limit
	records, _ := model.OrderAsc(info.idCol).Limit(limit).Offset((page - 1) * limit).All()
	if len(records) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "没有数据"})
		return
	}
	siteURL := getSiteURL()
	urls := []string{}
	for _, v := range records {
		urls = append(urls, siteURL+info.urlPrefix+v[info.idCol].String()+".html")
	}

	// 读取 token
	cfgData := loadMaccmsConfig()
	token := ""
	if cfgData != nil {
		if u, ok := cfgData["urlsend"].(map[string]interface{}); ok {
			if b, ok := u[ac].(map[string]interface{}); ok {
				token = fmt.Sprintf("%v", b["token"])
			}
		}
	}
	if token == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "推送 token 未配置"})
		return
	}

	var api string
	if ac == "baidufast" {
		api = "http://data.zz.baidu.com/urls?site=" + siteURL + "&token=" + token + "&type=daily"
	} else {
		api = "http://data.zz.baidu.com/urls?site=" + siteURL + "&token=" + token
	}
	body := strings.Join(urls, "\n")
	req, _ := http.NewRequest("POST", api, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "text/plain")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请求失败: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	var res map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "解析响应失败"})
		return
	}
	if e, ok := res["error"]; ok && e != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("推送错误: %v %v", e, res["message"])})
		return
	}
	nextPage := 0
	if page < pagecount {
		nextPage = page + 1
	}
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  fmt.Sprintf("推送成功 %v 条；当天剩余 %v 条", res["success"], res["remain"]),
		"next_page": nextPage, "pagecount": pagecount,
	})
}

func todayStart() int64 {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
}

func getSiteURL() string {
	cfgData := loadMaccmsConfig()
	if cfgData != nil {
		if site, ok := cfgData["site"].(map[string]interface{}); ok {
			if u, ok := site["site_url"]; ok {
				s := fmt.Sprintf("%v", u)
				if s != "" {
					if !strings.HasPrefix(s, "http") {
						s = "http://" + s
					}
					return strings.TrimRight(s, "/")
				}
			}
		}
	}
	return "http://localhost"
}