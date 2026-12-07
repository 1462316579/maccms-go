package controller

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type MakeController struct{}

func NewMakeController() *MakeController {
	return &MakeController{}
}

func getSiteURL() string {
	if site, ok := loadMaccmsConfig()["site"].(map[string]interface{}); ok {
		if url, ok := site["site_url"].(string); ok && url != "" {
			return strings.TrimRight(url, "/")
		}
	}
	return ""
}

func getActiveTemplateDir() string {
	if site, ok := loadMaccmsConfig()["site"].(map[string]interface{}); ok {
		if dir, ok := site["template_dir"].(string); ok && dir != "" {
			return dir
		}
	}
	return "default"
}

// htmlOutDir 静态文件输出目录
func htmlOutDir() string {
	dir := "html"
	os.MkdirAll(dir, 0755)
	return dir
}

// Opt 生成选项页：填充分类/专题数据
func (c *MakeController) Opt(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	vodTypeList := []interface{}{}
	artTypeList := []interface{}{}
	vodTypeIds := []string{}
	artTypeIds := []string{}
	topicList := []interface{}{}
	topicIds := []string{}

	if err == nil && db != nil {
		for _, mid := range []int{1,2} {
			typeTable := typeTableByMid(mid)
			types, _ := db.Model(typeTable).Where("type_status", 1).OrderAsc("type_sort").All()
			for _, t := range types {
				item := g.Map{"type_id": t["type_id"].String(), "type_name": t["type_name"].String(), "type_mid": t["type_mid"].String()}
				switch mid {
				case 1:
					vodTypeList = append(vodTypeList, item)
					vodTypeIds = append(vodTypeIds, t["type_id"].String())
				case 2:
					artTypeList = append(artTypeList, item)
					artTypeIds = append(artTypeIds, t["type_id"].String())
				}
			}
		}
		topicTable := cfg.Database.Prefix + "topic"
		topics, _ := db.Model(topicTable).Where("topic_status", 1).OrderDesc("topic_id").Limit(999).All()
		for _, t := range topics {
			topicList = append(topicList, g.Map{"topic_id": t["topic_id"].String(), "topic_name": t["topic_name"].String()})
			topicIds = append(topicIds, t["topic_id"].String())
		}
	}

	RenderAdminTpl(r, "admin/make/opt.html", g.Map{
		"vod_type_list":      vodTypeList,
		"art_type_list":      artTypeList,
		"vod_type_ids":       strings.Join(vodTypeIds, ","),
		"art_type_ids":       strings.Join(artTypeIds, ","),
		"vod_type_ids_today": strings.Join(vodTypeIds, ","),
		"art_type_ids_today": strings.Join(artTypeIds, ","),
		"topic_list":         topicList,
		"topic_ids":          strings.Join(topicIds, ","),
		"label_list":         []interface{}{},
		"title":              "生成选项",
	})
}

// Make 生成任务分发：按 ac 参数路由到具体生成器
func (c *MakeController) Make(r *ghttp.Request) {
	ac := r.Get("ac").String()
	if ac == "" {
		// 从 URL 路径推断（/make/index、/make/map 等）
		ac = strings.TrimPrefix(r.URL.Path, config.GetInstance().GetAdminPath()+"/make/")
	}
	switch ac {
	case "index":
		c.genIndex(r)
	case "map":
		c.genMap(r)
	case "rss":
		c.genRss(r)
	case "type":
		c.genType(r)
	case "info":
		c.genInfo(r)
	case "topic_index", "topic_info":
		c.genTopic(r)
	default:
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未知的生成类型: " + ac})
	}
}

// genIndex 生成首页静态 HTML
func (c *MakeController) genIndex(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	vods := []interface{}{}
	if db != nil {
		records, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1).OrderDesc("vod_time").Limit(30).All()
		for _, v := range records {
			vods = append(vods, g.Map{"id": v["vod_id"].String(), "name": v["vod_name"].String()})
		}
	}
	html := renderSimplePage("首页", "<h1>最新视频</h1><ul>"+listItems(vods, "/vod/detail/id/")+"</ul>")
	out := filepath.Join(htmlOutDir(), "index.html")
	os.WriteFile(out, []byte(html), 0644)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "首页生成成功: " + out})
}

// genMap 生成站点地图 sitemap.xml + baidu sitemap
func (c *MakeController) genMap(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	site := getSiteURL()
	type entry struct{ loc, lastmod string }
	entries := []entry{{site + "/", time.Now().Format("2006-01-02")}}
	if db != nil {
		records, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1).OrderDesc("vod_id").Limit(5000).All()
		for _, v := range records {
			lm := time.Now().Format("2006-01-02")
			if t := v["vod_time"].Int64(); t > 0 {
				lm = time.Unix(t, 0).Format("2006-01-02")
			}
			entries = append(entries, entry{site + "/vod/detail/id/" + v["vod_id"].String() + ".html", lm})
		}
	}
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sb.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, e := range entries {
		sb.WriteString("<url><loc>" + e.loc + "</loc><lastmod>" + e.lastmod + "</lastmod></url>\n")
	}
	sb.WriteString("</urlset>\n")
	out := filepath.Join(htmlOutDir(), "sitemap.xml")
	os.WriteFile(out, []byte(sb.String()), 0644)

	// 百度地图 txt
	var tb strings.Builder
	for _, e := range entries {
		tb.WriteString(e.loc + "\n")
	}
	os.WriteFile(filepath.Join(htmlOutDir(), "baidu_sitemap.txt"), []byte(tb.String()), 0644)

	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("地图生成成功，共 %d 条: %s", len(entries), out)})
}

// genRss 生成 RSS 订阅
func (c *MakeController) genRss(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	site := getSiteURL()
	var items strings.Builder
	if db != nil {
		records, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1).OrderDesc("vod_time").Limit(50).All()
		for _, v := range records {
			link := site + "/vod/detail/id/" + v["vod_id"].String() + ".html"
			items.WriteString("<item><title>" + template.HTMLEscapeString(v["vod_name"].String()) + "</title><link>" + link + "</link></item>\n")
		}
	}
	rss := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<rss version="2.0"><channel><title>最新视频</title><link>` + site + `</link>` + items.String() + `</channel></rss>`
	out := filepath.Join(htmlOutDir(), "rss.xml")
	os.WriteFile(out, []byte(rss), 0644)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "RSS 生成成功: " + out})
}

// genType 生成分类页
func (c *MakeController) genType(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	count := 0
	if db != nil {
		type typeRow struct {
			mid int
			rec gdb.Record
		}
		var all []typeRow
		for _, mid := range []int{1, 2, 8, 9, 11, 12, 13} {
			rows, _ := db.Model(typeTableByMid(mid)).Where("type_status", 1).All()
			for _, row := range rows {
				all = append(all, typeRow{mid: mid, rec: row})
			}
		}
		for _, t := range all {
			tid := t.rec["type_id"].String()
			// 兼容：视频仍生成 type/{tid}.html；其他模块生成 type/{mid}_{tid}.html 避免ID冲突。
			fileName := tid + ".html"
			if t.mid != 1 {
				fileName = fmt.Sprintf("%d_%s.html", t.mid, tid)
			}
			vodTable := cfg.Database.Prefix + "vod"
			if t.mid == 2 {
				vodTable = cfg.Database.Prefix + "art"
			} else if t.mid == 12 {
				vodTable = cfg.Database.Prefix + "manga"
			} else if t.mid == 13 {
				vodTable = cfg.Database.Prefix + "drama"
			} else if t.mid != 1 {
				vodTable = ""
			}
			items := []interface{}{}
			if vodTable != "" {
				idCol := "vod_id"
				nameCol := "vod_name"
				statusCol := "vod_status"
				timeCol := "vod_time"
				if t.mid == 2 {
					idCol, nameCol, statusCol, timeCol = "art_id", "art_name", "art_status", "art_time"
				} else if t.mid == 12 {
					idCol, nameCol, statusCol, timeCol = "manga_id", "manga_name", "manga_status", "manga_time"
				} else if t.mid == 13 {
					idCol, nameCol, statusCol, timeCol = "drama_id", "drama_name", "drama_status", "drama_time"
				}
				recs, _ := db.Model(vodTable).Where("type_id", tid).Where(statusCol, 1).OrderDesc(timeCol).Limit(50).All()
				for _, v := range recs {
					items = append(items, g.Map{"id": v[idCol].String(), "name": v[nameCol].String()})
				}
			}
			html := renderSimplePage(t.rec["type_name"].String(), "<h1>"+template.HTMLEscapeString(t.rec["type_name"].String())+"</h1><ul>"+listItems(items, "/vod/detail/id/")+"</ul>")
			dir := filepath.Join(htmlOutDir(), "type")
			os.MkdirAll(dir, 0755)
			os.WriteFile(filepath.Join(dir, fileName), []byte(html), 0644)
			count++
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("分类页生成完成，共 %d 个", count)})
}

// genInfo 生成内容页
func (c *MakeController) genInfo(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	count := 0
	if db != nil {
		limit := 200
		vods, _ := db.Model(cfg.Database.Prefix+"vod").Where("vod_status", 1).OrderDesc("vod_id").Limit(limit).All()
		dir := filepath.Join(htmlOutDir(), "vod", "detail")
		os.MkdirAll(dir, 0755)
		for _, v := range vods {
			body := "<h1>" + template.HTMLEscapeString(v["vod_name"].String()) + "</h1>" +
				"<p>" + template.HTMLEscapeString(v["vod_blurb"].String()) + "</p>"
			html := renderSimplePage(v["vod_name"].String(), body)
			os.WriteFile(filepath.Join(dir, v["vod_id"].String()+".html"), []byte(html), 0644)
			count++
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("内容页生成完成，共 %d 个", count)})
}

// genTopic 生成专题页
func (c *MakeController) genTopic(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, _ := service.GetDB()
	count := 0
	if db != nil {
		topics, _ := db.Model(cfg.Database.Prefix+"topic").Where("topic_status", 1).All()
		dir := filepath.Join(htmlOutDir(), "topic")
		os.MkdirAll(dir, 0755)
		for _, t := range topics {
			body := "<h1>" + template.HTMLEscapeString(t["topic_name"].String()) + "</h1><p>" + template.HTMLEscapeString(t["topic_des"].String()) + "</p>"
			html := renderSimplePage(t["topic_name"].String(), body)
			os.WriteFile(filepath.Join(dir, t["topic_id"].String()+".html"), []byte(html), 0644)
			count++
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("专题页生成完成，共 %d 个", count)})
}

// 渲染一个简单 HTML 页面
func renderSimplePage(title, body string) string {
	return "<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>" +
		template.HTMLEscapeString(title) + "</title></head><body>" + body + "</body></html>"
}

func listItems(items []interface{}, prefix string) string {
	var sb strings.Builder
	for _, it := range items {
		m, ok := it.(g.Map)
		if !ok {
			continue
		}
		id := fmt.Sprintf("%v", m["id"])
		name := fmt.Sprintf("%v", m["name"])
		sb.WriteString("<li><a href=\"" + prefix + id + ".html\">" + template.HTMLEscapeString(name) + "</a></li>")
	}
	return sb.String()
}
