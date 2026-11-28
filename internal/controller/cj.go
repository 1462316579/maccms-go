package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type CjController struct{}

func NewCjController() *CjController {
	return &CjController{}
}

// Index 自定义规则列表
func (c *CjController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 20
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	list := []interface{}{}
	total := 0
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "cj_node"
		total, _ = db.Model(tableName).Count()
		records, _ := db.Model(tableName).OrderDesc("nodeid").Limit(limit).Offset((page - 1) * limit).All()
		for _, v := range records {
			list = append(list, v.Map())
		}
	}
	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	RenderAdminTpl(r, "admin/cj/index.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"param": r.GetMap(),
		"title": "自定义规则",
	})
}

// Info GET 编辑页；POST 保存
func (c *CjController) Info(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "cj_node"

	if r.Method == "POST" {
		id := r.Get("nodeid").Int()
		data := g.Map{
			"name":          r.Get("name").String(),
			"sourcecharset": r.Get("sourcecharset").String(),
			"sourcetype":    r.Get("sourcetype").Int(),
			"urlpage":       r.Get("urlpage").String(),
			"page_base":     r.Get("page_base").String(),
			"url_contain":   r.Get("url_contain").String(),
			"url_except":    r.Get("url_except").String(),
			"url_start":     r.Get("url_start").String(),
			"url_end":       r.Get("url_end").String(),
			"title_rule":    r.Get("title_rule").String(),
			"title_html_rule": r.Get("title_html_rule").String(),
			"content_rule":  r.Get("content_rule").String(),
			"content_html_rule": r.Get("content_html_rule").String(),
			"coll_order":    r.Get("coll_order").Int(),
			"lastdate":      time.Now().Unix(),
		}
		var err2 error
		if id > 0 {
			_, err2 = db.Model(tableName).Where("nodeid", id).Data(data).Update()
		} else {
			_, err2 = db.Model(tableName).Data(data).Insert()
		}
		if err2 != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": err2.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	info := g.Map{}
	if id := r.Get("id").Int(); id > 0 {
		record, _ := db.Model(tableName).Where("nodeid", id).One()
		if record != nil {
			info = record.Map()
		}
	}
	RenderAdminTpl(r, "admin/cj/info.html", g.Map{"data": info, "info": info, "title": "自定义规则"})
}

// Del 删除规则
func (c *CjController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择记录"})
		return
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"cj_node").WhereIn("nodeid", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Export 导出规则 JSON
func (c *CjController) Export(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db != nil {
		_ = db
	}
	records, _ := db.Model(cfg.Database.Prefix + "cj_node").WhereIn("nodeid", ids).All()
	out, _ := json.MarshalIndent(records, "", "  ")
	r.Response.Header().Set("Content-Type", "application/json")
	r.Response.Header().Set("Content-Disposition", "attachment; filename=cj_rules.json")
	r.Response.Write(string(out))
}

// ColUrl 按规则采集列表页网址
func (c *CjController) ColUrl(r *ghttp.Request) {
	id := r.Get("id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	node, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).One()
	if node == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "规则不存在"})
		return
	}
	pageURL := node["urlpage"].String()
	body, err := cjFetch(pageURL)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "抓取失败: " + err.Error()})
		return
	}
	links := cjExtractLinks(body, node["url_start"].String(), node["url_end"].String(),
		node["url_contain"].String(), node["url_except"].String())
	r.Response.WriteJson(g.Map{"code": 1, "msg": "采集完成", "list": links, "count": len(links)})
}

// ColContent 按规则采集内容
func (c *CjController) ColContent(r *ghttp.Request) {
	id := r.Get("id").Int()
	targetURL := r.Get("url").String()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	node, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).One()
	if node == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "规则不存在"})
		return
	}
	body, err := cjFetch(targetURL)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "抓取失败: " + err.Error()})
		return
	}
	title := cjExtractBetween(body, node["title_rule"].String())
	content := cjExtractBetween(body, node["content_rule"].String())
	r.Response.WriteJson(g.Map{"code": 1, "data": g.Map{"title": title, "content": content}})
}

// cjFetch 抓取网页
func cjFetch(pageURL string) (string, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	req, _ := http.NewRequest("GET", pageURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// cjExtractBetween 按 start,end 标记提取中间文本（规则格式：start|||end 或单标记）
func cjExtractBetween(body, rule string) string {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		return ""
	}
	parts := strings.Split(rule, "|||")
	if len(parts) == 2 {
		s := strings.Index(body, parts[0])
		if s < 0 {
			return ""
		}
		s += len(parts[0])
		e := strings.Index(body[s:], parts[1])
		if e < 0 {
			return ""
		}
		return strings.TrimSpace(body[s : s+e])
	}
	idx := strings.Index(body, rule)
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(body[idx : idx+len(rule)+200])
}

// cjExtractLinks 提取链接
func cjExtractLinks(body, start, end, contain, except string) []interface{} {
	seg := body
	if start != "" {
		if i := strings.Index(seg, start); i >= 0 {
			seg = seg[i+len(start):]
		}
	}
	if end != "" {
		if i := strings.Index(seg, end); i >= 0 {
			seg = seg[:i]
		}
	}
	out := []interface{}{}
	seen := map[string]bool{}
	// 提取 href
	rest := seg
	for {
		i := strings.Index(rest, "href=\"")
		if i < 0 {
			break
		}
		rest = rest[i+6:]
		j := strings.Index(rest, "\"")
		if j < 0 {
			break
		}
		link := rest[:j]
		rest = rest[j:]
		if contain != "" && !strings.Contains(link, contain) {
			continue
		}
		if except != "" && strings.Contains(link, except) {
			continue
		}
		if !seen[link] {
			seen[link] = true
			out = append(out, g.Map{"url": link})
		}
	}
	return out
}