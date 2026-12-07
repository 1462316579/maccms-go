package controller

import (
	"strconv"
	"golang.org/x/text/transform"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding"
	"regexp"
	"bytes"
	"github.com/gogf/gf/v2/database/gdb"
	"crypto/md5"
	"github.com/gogf/gf/v2/os/gctx"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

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
			m := v.Map()
			if ts := gconv.Int64(m["lastdate"]); ts > 0 { m["lastdate_text"] = time.Unix(ts, 0).Format("2006-01-02 15:04:05") } else { m["lastdate_text"] = "" }
			list = append(list, m)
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

// Info GET 编辑页；POST 保存（对齐 magicblack maccms10 Cj::info 字段结构）
func (c *CjController) Info(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "cj_node"

	if r.Method == "POST" {
		// template posts as data[...]
		data := g.Map{}
		if d := r.Get("data"); d != nil {
			if m, ok := d.Val().(map[string]interface{}); ok {
				for k, v := range m { data[k] = v }
			}
		}
		// fallback flat fields
		for _, k := range []string{"nodeid","name","sourcecharset","sourcetype","urlpage","pagesize_start","pagesize_end","par_num","url_contain","url_except","url_start","url_end","title_rule","title_html_rule","type_rule","type_html_rule","content_rule","content_html_rule","content_page_rule","content_nextpage","content_page_start","content_page_end","content_page","coll_order","mid"} {
			if _, ok := data[k]; !ok {
				if v := r.Get(k); v != nil && v.String() != "" { data[k] = v.Val() }
			}
		}
		id := gconv.Int(data["nodeid"])
		// urlpage by sourcetype (like reference)
		st := gconv.String(data["sourcetype"])
		if st == "" { st = "1" }
		if v := r.Get("urlpage"+st).String(); v != "" { data["urlpage"] = v }
		// customize_config arrays -> json
		if cc, ok := data["customize_config"].(map[string]interface{}); ok {
			names, _ := cc["name"].([]interface{})
			enNames, _ := cc["en_name"].([]interface{})
			rules, _ := cc["rule"].([]interface{})
			htmlRules, _ := cc["html_rule"].([]interface{})
			out := []interface{}{}
			n := len(names)
			for i:=0;i<n;i++ {
				get := func(arr []interface{}, i int) string { if i < len(arr) { return strings.TrimSpace(fmt.Sprint(arr[i])) }; return "" }
				name := get(names,i); en := get(enNames,i); rule := get(rules,i); hr := get(htmlRules,i)
				if name=="" && en=="" && rule=="" && hr=="" { continue }
				out = append(out, g.Map{"name":name,"en_name":en,"rule":rule,"html_rule":hr})
			}
			b,_ := json.Marshal(out)
			data["customize_config"] = string(b)
		} else if cc2, ok2 := data["customize_config"].([]interface{}); ok2 {
			b,_ := json.Marshal(cc2); data["customize_config"] = string(b)
		}
		delete(data, "nodeid")
		data["lastdate"] = time.Now().Unix()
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

	info := g.Map{
		"nodeid":0,"name":"","sourcecharset":"UTF-8","sourcetype":"1","urlpage":"",
		"pagesize_start":"1","pagesize_end":"1","par_num":"1","url_contain":"","url_except":"",
		"url_start":"","url_end":"","title_rule":"","title_html_rule":"","type_rule":"","type_html_rule":"",
		"content_rule":"","content_html_rule":"","content_page_rule":"1","content_nextpage":"",
		"content_page_start":"","content_page_end":"","content_page":"0","coll_order":"0","mid":"1",
		"customize_config": []interface{}{},
	}
	if id := r.Get("id").Int(); id > 0 {
		record, _ := db.Model(tableName).Where("nodeid", id).One()
		if record != nil {
			for k,v := range record.Map() { info[k] = v }
		}
	}
	// decode customize_config JSON for template
	if scc, ok := info["customize_config"].(string); ok && strings.TrimSpace(scc) != "" {
		var arr []interface{}
		if json.Unmarshal([]byte(scc), &arr) == nil { info["customize_config"] = arr } else { info["customize_config"] = []interface{}{} }
	} else if info["customize_config"] == nil {
		info["customize_config"] = []interface{}{}
	}
	RenderAdminTpl(r, "admin/cj/info.html", g.Map{"data": info, "info": info, "title": "自定义规则"})
}

func (c *CjController) Program(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	id := r.Get("id").Int()
	tableName := cfg.Database.Prefix + "cj_node"
	node, _ := db.Model(tableName).Where("nodeid", id).One()
	if node == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"规则不存在"}); return }
	info := node.Map()
	if r.Method == "POST" {
		modelFields := r.Get("model_field").Strings()
		nodeFields := r.Get("node_field").Strings()
		funcs := r.Get("funcs").Strings()
		mapping := g.Map{}
		fmap := g.Map{}
		for i, mf := range modelFields {
			nf := ""
			if i < len(nodeFields) { nf = nodeFields[i] }
			if strings.TrimSpace(nf) == "" { continue }
			mapping[mf] = nf
			fn := ""
			if i < len(funcs) { fn = funcs[i] }
			fmap[mf] = fn
		}
		programConfig := g.Map{"map": mapping, "funcs": fmap}
		b, _ := json.Marshal(programConfig)
		_, err = db.Model(tableName).Where("nodeid", id).Data(g.Map{"program_config": string(b)}).Update()
		if err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":"保存失败"}); return }
		r.Response.WriteJson(g.Map{"code":1,"msg":"保存成功"})
		return
	}
	programConfig := g.Map{"map": g.Map{}, "funcs": g.Map{}}
	if s := strings.TrimSpace(fmt.Sprint(info["program_config"])); s != "" {
		_ = json.Unmarshal([]byte(s), &programConfig)
	}
	nodeField := g.Map{"title":"标题","type":"分类","content":"内容"}
	if s := strings.TrimSpace(fmt.Sprint(info["customize_config"])); s != "" {
		var arr []map[string]interface{}
		if json.Unmarshal([]byte(s), &arr) == nil {
			for _, it := range arr {
				en := strings.TrimSpace(fmt.Sprint(it["en_name"]))
				name := strings.TrimSpace(fmt.Sprint(it["name"]))
				if en != "" && name != "" { nodeField[en] = name }
			}
		}
	}
	mid := fmt.Sprint(info["mid"])
	table := "vod"
	if mid == "2" { table = "art" }
	cols, _ := db.Query(gctx.New(), "SHOW COLUMNS FROM "+cfg.Database.Prefix+table)
	columnList := []interface{}{}
	for _, c := range cols {
		m := gconv.Map(c)
		m["node_field"] = nodeField
		columnList = append(columnList, m)
	}
	RenderAdminTpl(r, "admin/cj/program.html", g.Map{"param": g.Map{"id": id}, "column_list": columnList, "node_field": nodeField, "program_config": programConfig, "title":"发布方案"})
}

func (c *CjController) Publish(r *ghttp.Request) {
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { RenderAdminTpl(r, "admin/cj/publish.html", g.Map{"list":[]interface{}{}, "total":0, "page":1, "limit":20, "param": g.Map{}, "title":"内容发布"}); return }
	id := r.Get("id").Int()
	page := r.Get("page").Int(); if page < 1 { page = 1 }
	limit := r.Get("limit").Int(); if limit < 1 { limit = 20 }
	status := r.Get("status").String()
	table := cfg.Database.Prefix + "cj_content"
	m := db.Model(table).Where("nodeid", id)
	if status != "" { m = m.Where("status", status) }
	total, _ := m.Clone().Count()
	recs, _ := m.OrderDesc("id").Limit(limit).Offset((page-1)*limit).All()
	list := []interface{}{}
	for _, rec := range recs { list = append(list, rec.Map()) }
	param := r.GetMap(); param["id"] = id; param["page"] = "{page}"; param["limit"] = "{limit}"
	// build curUrl compatible with front-end placeholder replacement
	q := url.Values{}
	q.Set("id", fmt.Sprint(id))
	if status != "" { q.Set("status", status) }
	q.Set("page", "{page}")
	q.Set("limit", "{limit}")
	curUrl := config.GetInstance().GetAdminPath()+"/cj/publish?"+q.Encode()
	RenderAdminTpl(r, "admin/cj/publish.html", g.Map{"list":list, "total":total, "page":page, "limit":limit, "param":param, "cur_url": curUrl, "title":"内容发布"})
}

func (c *CjController) Show(r *ghttp.Request) {
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { r.Response.Write("数据库连接失败"); return }
	id := r.Get("id").Int()
	rec, _ := db.Model(cfg.Database.Prefix+"cj_content").Where("id", id).One()
	info := g.Map{}
	if rec != nil { info = rec.Map(); if s,ok := info["data"].(string); ok && strings.TrimSpace(s)!="" { var m map[string]interface{}; if json.Unmarshal([]byte(s), &m)==nil { info["data"]=m } } }
	RenderAdminTpl(r, "admin/cj/show.html", g.Map{"info":info, "title":"内容详情"})
}

func cjNodeData(node gdb.Record) g.Map {
	data := g.Map{}
	for k, v := range node { data[k] = v.Val() }
	for _, k := range []string{"sourcetype","pagesize_start","pagesize_end","par_num","mid","nodeid"} {
		if vv, ok := data[k]; ok { data[k] = gconv.String(vv) }
	}
	if gconv.String(data["sourcetype"]) == "" { data["sourcetype"] = "1" }
	if gconv.String(data["sourcecharset"]) == "" { data["sourcecharset"] = "utf-8" }
	if gconv.String(data["urlpage"]) == "" { data["urlpage"] = "" }
	return data
}

func cjBuildURLList(node g.Map) []string {
	st := gconv.String(node["sourcetype"])
	urlpage := gconv.String(node["urlpage"])
	urls := []string{}
	switch st {
	case "2":
		for _, line := range strings.Split(strings.ReplaceAll(urlpage, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line != "" { urls = append(urls, line) }
		}
	case "3", "4":
		if strings.TrimSpace(urlpage) != "" { urls = append(urls, strings.TrimSpace(urlpage)) }
	default:
		start := gconv.Int(node["pagesize_start"]); if start <= 0 { start = 1 }
		end := gconv.Int(node["pagesize_end"]); if end < start { end = start }
		step := gconv.Int(node["par_num"]); if step <= 0 { step = 1 }
		for i := start; i <= end; i += step {
			u := strings.ReplaceAll(urlpage, "(*)", fmt.Sprintf("%d", i))
			if strings.TrimSpace(u) != "" { urls = append(urls, u) }
		}
	}
	return urls
}

func cjNormalizeRulePart(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	return strings.TrimSpace(s)
}

func cjCutHTML(html, start, end string) string {
	if html == "" { return "" }
	h := strings.ReplaceAll(strings.ReplaceAll(html, "\r", ""), "\n", "")
	start = cjNormalizeRulePart(start)
	end = cjNormalizeRulePart(end)
	seg := h
	if start != "" {
		parts := strings.SplitN(seg, start, 2)
		if len(parts) < 2 { return "" }
		seg = parts[1]
	}
	if end != "" {
		parts := strings.SplitN(seg, end, 2)
		seg = parts[0]
	}
	return strings.TrimSpace(seg)
}

func cjReplaceItem(html, conf string) string {
	conf = strings.TrimSpace(conf)
	if conf == "" || html == "" { return html }
	lines := strings.Split(strings.ReplaceAll(conf, "\r\n", "\n"), "\n")
	out := html
	applied := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" { continue }
		parts := strings.SplitN(line, "[|]", 2)
		if len(parts) != 2 { continue }
		pattern := parts[0]
		repl := parts[1]
		if pattern == "" { continue }
		re, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			if strings.Contains(out, pattern) { out = strings.ReplaceAll(out, pattern, repl); applied = true }
			continue
		}
		out2 := re.ReplaceAllString(out, repl)
		if out2 != out { applied = true }
		out = out2
	}
	if !applied { return html }
	return out
}

func cjExtractLinksInRange(seg string) []g.Map {
	out := []g.Map{}
	rest := seg
	for {
		ai := strings.Index(strings.ToLower(rest), "<a")
		if ai < 0 { break }
		tagEnd := strings.Index(rest[ai:], ">")
		if tagEnd < 0 { break }
		tag := rest[ai : ai+tagEnd+1]
		closeIdx := strings.Index(strings.ToLower(rest[ai+tagEnd+1:]), "</a>")
		if closeIdx < 0 { break }
		inner := rest[ai+tagEnd+1 : ai+tagEnd+1+closeIdx]
		rest = rest[ai+tagEnd+1+closeIdx+4:]
		href := ""
		low := strings.ToLower(tag)
		hp := strings.Index(low, "href=")
		if hp >= 0 {
			v := strings.TrimSpace(tag[hp+5:])
			if strings.HasPrefix(v, "\"") {
				v = v[1:]
				if j := strings.Index(v, "\""); j >= 0 { href = v[:j] }
			} else if strings.HasPrefix(v, "'") {
				v = v[1:]
				if j := strings.Index(v, "'"); j >= 0 { href = v[:j] }
			} else {
				fields := strings.Fields(v)
				if len(fields) > 0 { href = strings.TrimRight(fields[0], ">") }
			}
		}
		out = append(out, g.Map{"href": href, "text": cjStripHTML(inner)})
	}
	return out
}

func cjCollectContent(pageURL string, node g.Map) g.Map {
	return cjCollectContentDepth(pageURL, node, 0, map[string]bool{})
}

func cjNormalizeImgSrc(content, pageURL string, node g.Map) string {
	if content == "" { return content }
	re := regexp.MustCompile(`(?is)<img([^>]*?)src\s*=\s*(['"]?)([^>\'"\s]+)(['"]?)([^>]*)>`)
	return re.ReplaceAllStringFunc(content, func(tag string) string {
		m := re.FindStringSubmatch(tag)
		if len(m) < 6 { return tag }
		src := m[3]
		if src == "" || strings.Contains(src, "://") || strings.HasPrefix(src, "data:") { return tag }
		abs := cjAbsURL(pageURL, src, gconv.String(node["page_base"]))
		if abs == "" || abs == src { return tag }
		return strings.Replace(tag, src, abs, 1)
	})
}

func cjCollectContentDepth(pageURL string, node g.Map, depth int, seen map[string]bool) g.Map {
	if depth > 10 { return g.Map{} }
	if seen[pageURL] { return g.Map{} }
	seen[pageURL] = true
	body, err := cjFetch(pageURL, gconv.String(node["sourcecharset"]))
	if err != nil { return g.Map{} }
	row := g.Map{}
	if depth == 0 {
		row["title"] = cjStripHTML(cjReplaceItem(cjRuleExtract(body, gconv.String(node["title_rule"])), gconv.String(node["title_html_rule"])))
		row["type"] = cjStripHTML(cjReplaceItem(cjRuleExtract(body, gconv.String(node["type_rule"])), gconv.String(node["type_html_rule"])))
		row["content"] = cjReplaceItem(cjRuleExtract(body, gconv.String(node["content_rule"])), gconv.String(node["content_html_rule"]))
		if cs := strings.TrimSpace(gconv.String(node["customize_config"])); cs != "" {
			var arr []map[string]interface{}
			if json.Unmarshal([]byte(cs), &arr) == nil {
				for _, it := range arr {
					en := strings.TrimSpace(fmt.Sprint(it["en_name"]))
					rule := fmt.Sprint(it["rule"])
					htmlRule := fmt.Sprint(it["html_rule"])
					if en == "" || strings.TrimSpace(rule) == "" { continue }
					row[en] = cjReplaceItem(cjRuleExtract(body, rule), htmlRule)
				}
			}
		}
	} else {
		row["content"] = cjReplaceItem(cjRuleExtract(body, gconv.String(node["content_rule"])), gconv.String(node["content_html_rule"]))
	}

	// pagination
	pageStart := gconv.String(node["content_page_start"])
	pageEnd := gconv.String(node["content_page_end"])
	pageRule := gconv.String(node["content_page_rule"]) // 1 all, 2 next-page
	nextText := gconv.String(node["content_nextpage"])
	joinMode := gconv.String(node["content_page"]) // 1 => [page], else concat
	if (depth == 0 || pageRule == "2") && strings.TrimSpace(pageStart) != "" && strings.TrimSpace(pageEnd) != "" {
		pageSeg := cjCutHTML(body, pageStart, pageEnd)
		if pageSeg != "" {
			links := cjExtractLinksInRange(pageSeg)
			contents := []string{fmt.Sprint(row["content"])}
			addContent := func(u string) {
				u = cjAbsURL(pageURL, u, gconv.String(node["page_base"]))
				if u == "" || seen[u] { return }
				sub := cjCollectContentDepth(u, node, depth+1, seen)
				if c := strings.TrimSpace(fmt.Sprint(sub["content"])); c != "" {
					for _, ex := range contents { if ex == c { return } }
					contents = append(contents, c)
				}
			}
			if pageRule == "2" {
				for _, lk := range links {
					txt := strings.TrimSpace(fmt.Sprint(lk["text"]))
					href := strings.TrimSpace(fmt.Sprint(lk["href"]))
					if href == "" || href == "#" { continue }
					if nextText != "" && !strings.Contains(txt, nextText) { continue }
					addContent(href)
					break
				}
			} else if pageRule == "1" && depth == 0 {
				uniq := map[string]bool{}
				for _, lk := range links {
					href := strings.TrimSpace(fmt.Sprint(lk["href"]))
					if href == "" || href == "#" { continue }
					abs := cjAbsURL(pageURL, href, gconv.String(node["page_base"]))
					if abs == "" || uniq[abs] { continue }
					uniq[abs] = true
					addContent(href)
				}
			}
			if len(contents) > 1 {
				if joinMode == "1" {
					row["content"] = strings.Join(contents, "[page]")
				} else {
					row["content"] = strings.Join(contents, "")
				}
			}
		}
	}

	// reference: normalize img src to absolute url (download_img_callback / url_check)
	if depth == 0 {
		if c := fmt.Sprint(row["content"]); c != "" && c != "<nil>" {
			row["content"] = cjNormalizeImgSrc(c, pageURL, node)
		}
		// down_attachment in reference is present but empty; keep no-op for safety.
	}
	return row
}

func cjRuleExtract(html, rule string) string {
	rule = strings.TrimSpace(rule)
	if rule == "" { return "" }
	if !strings.Contains(rule, "[内容]") { return rule }
	parts := strings.SplitN(rule, "[内容]", 2)
	return cjCutHTML(html, parts[0], parts[1])
}

func cjStripHTML(s string) string {
	out := s
	for {
		i := strings.Index(out, "<")
		if i < 0 { break }
		j := strings.Index(out[i:], ">")
		if j < 0 { out = out[:i]; break }
		out = out[:i] + out[i+j+1:]
	}
	return strings.TrimSpace(out)
}

func cjAbsURL(baseURL, link string, pageBase ...string) string {
	link = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(link, "\r", ""), "\n", ""))
	if link == "" { return "" }
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "//") {
		if strings.HasPrefix(link, "//") { return "http:" + link }
		return link
	}
	bu, err := url.Parse(baseURL)
	if err != nil { return link }
	if strings.HasPrefix(link, "/") {
		return (&url.URL{Scheme: bu.Scheme, Host: bu.Host, Path: link}).String()
	}
	base := ""
	if len(pageBase) > 0 && strings.TrimSpace(pageBase[0]) != "" {
		base = strings.TrimSpace(pageBase[0])
	} else {
		// use directory of baseURL
		bp := bu.Path
		if bp == "" || strings.HasSuffix(bp, "/") {
			// keep
		} else {
			if i := strings.LastIndex(bp, "/"); i >= 0 { bp = bp[:i+1] } else { bp = "/" }
			bu.Path = bp
			bu.RawQuery = ""
			bu.Fragment = ""
		}
		base = bu.String()
	}
	b2, err := url.Parse(base)
	if err != nil { return link }
	lu, err := url.Parse(link)
	if err != nil { return link }
	return b2.ResolveReference(lu).String()
}

func cjParseURLLinks(listURL string, html string, node g.Map) []g.Map {
	seg := html
	urlStart := gconv.String(node["url_start"])
	urlEnd := gconv.String(node["url_end"])
	if strings.TrimSpace(urlStart) != "" || strings.TrimSpace(urlEnd) != "" {
		seg = cjCutHTML(html, urlStart, urlEnd)
	}
	out := []g.Map{}
	seen := map[string]bool{}
	for _, lk := range cjExtractLinksInRange(seg) {
		href := strings.TrimSpace(fmt.Sprint(lk["href"]))
		title := strings.TrimSpace(fmt.Sprint(lk["text"]))
		href = cjAbsURL(listURL, href, gconv.String(node["page_base"]))
		if href == "" || title == "" { continue }
		contain := gconv.String(node["url_contain"])
		except := gconv.String(node["url_except"])
		if contain != "" && !strings.Contains(href, contain) { continue }
		if except != "" && strings.Contains(href, except) { continue }
		if seen[href] { continue }
		seen[href] = true
		out = append(out, g.Map{"url": href, "title": title})
	}
	return out
}

func (c *CjController) ShowUrl(r *ghttp.Request) {
	data := g.Map{}
	if raw := r.Get("data"); raw != nil {
		if m, ok := raw.Val().(map[string]interface{}); ok {
			for k,v := range m { data[k]=v }
		}
	}
	st := gconv.String(data["sourcetype"])
	if st == "" { st = gconv.String(r.Get("data[sourcetype]").String()) ; if st != "" { data["sourcetype"] = st } }
	if up := strings.TrimSpace(r.Get("urlpage"+st).String()); up != "" { data["urlpage"] = up } else if up := strings.TrimSpace(r.Get("urlpage").String()); up != "" { data["urlpage"] = up }
	if gconv.String(data["urlpage"]) == "" {
		// try posted form map fallback
		for _, k := range []string{"urlpage1","urlpage2","urlpage3"} { if v := strings.TrimSpace(r.Get(k).String()); v != "" { data["urlpage"] = v; break } }
	}
	urls := cjBuildURLList(data)
	RenderAdminTpl(r, "admin/cj/show_url.html", g.Map{"urls": urls, "title": "网址列表"})
}

func (c *CjController) ContentDel(r *ghttp.Request) {
	cfg := config.GetInstance(); db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	ids := cjIDs(r); all := r.Get("all").String()
	nodeid := gconv.Int(r.Get("id").String())
	contentTable := cfg.Database.Prefix+"cj_content"
	historyTable := cfg.Database.Prefix+"cj_history"
	var rows gdb.Result
	q := db.Model(contentTable)
	if nodeid > 0 { q = q.Where("nodeid", nodeid) }
	if all == "1" {
		if nodeid > 0 { rows, _ = db.Model(contentTable).Where("nodeid", nodeid).All() } else { rows, _ = db.Model(contentTable).All() }
	} else {
		if len(ids)==0 { r.Response.WriteJson(g.Map{"code":0,"msg":"请选择记录"}); return }
		rows, _ = q.WhereIn("id", ids).All()
	}
	md5s := []string{}
	for _, row := range rows { md5s = append(md5s, fmt.Sprintf("%x", md5.Sum([]byte(row["url"].String())))) }
	if len(md5s) > 0 { _, _ = db.Model(historyTable).WhereIn("md5", md5s).Delete() }
	del := db.Model(contentTable)
	if nodeid > 0 { del = del.Where("nodeid", nodeid) }
	if all == "1" {
		_, err = del.Where("id >", 0).Delete()
	} else {
		_, err = del.WhereIn("id", ids).Delete()
	}
	if err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":err.Error()}); return }
	r.Response.WriteJson(g.Map{"code":1,"msg":"删除成功"})
}

func (c *CjController) ContentInto(r *ghttp.Request) {
	cfg := config.GetInstance(); db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	nodeid := r.Get("id").Int()
	all := r.Get("all").String()
	ids := cjIDs(r)
	page := r.Get("page").Int(); if page < 1 { page = 1 }
	limit := r.Get("limit").Int(); if limit < 1 { limit = 20 }
	nodeRec, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", nodeid).One()
	if nodeRec == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"规则不存在"}); return }
	node := cjNodeData(nodeRec)
	program := g.Map{"map": g.Map{}, "funcs": g.Map{}}
	if s := gconv.String(node["program_config"]); strings.TrimSpace(s) != "" { _ = json.Unmarshal([]byte(s), &program) }
	mapping, _ := program["map"].(map[string]interface{})
	if mapping == nil { mapping = map[string]interface{}{} }
	m := db.Model(cfg.Database.Prefix+"cj_content").Where("nodeid", nodeid).Where("status", 2)
	if all != "1" {
		if len(ids) == 0 { r.Response.WriteJson(g.Map{"code":0,"msg":"请选择记录"}); return }
		m = m.WhereIn("id", ids)
	}
	total, _ := m.Clone().Count()
	recs, _ := m.Limit(limit).Offset((page-1)*limit).OrderAsc("id").All()
	mid := gconv.String(node["mid"]); if mid == "" { mid = "1" }
	midInt := gconv.Int(mid); if midInt <= 0 { midInt = 1 }
	table := cfg.Database.Prefix + "vod"
	nameField, idField, timeField, timeAddField, statusField := "vod_name", "vod_id", "vod_time", "vod_time_add", "vod_status"
	switch midInt {
	case 2:
		table = cfg.Database.Prefix + "art"
		nameField, idField, timeField, timeAddField, statusField = "art_name", "art_id", "art_time", "art_time_add", "art_status"
	case 12:
		table = cfg.Database.Prefix + "manga"
		nameField, idField, timeField, timeAddField, statusField = "manga_name", "manga_id", "manga_time", "manga_time_add", "manga_status"
	case 13:
		table = cfg.Database.Prefix + "drama"
		nameField, idField, timeField, timeAddField, statusField = "vod_name", "vod_id", "vod_time", "vod_time_add", "vod_status"
	default:
		table = cfg.Database.Prefix + "vod"
		nameField, idField, timeField, timeAddField, statusField = "vod_name", "vod_id", "vod_time", "vod_time_add", "vod_status"
	}
	inserted := 0
	updatedIDs := []int{}
	now := time.Now().Unix()
	for _, rec := range recs {
		contentData := g.Map{}
		_ = json.Unmarshal([]byte(rec["data"].String()), &contentData)
		row := g.Map{}
		funcs, _ := program["funcs"].(map[string]interface{})
		if funcs == nil { funcs = map[string]interface{}{} }
		for target, src := range mapping {
			srcKey := fmt.Sprint(src)
			if srcKey == "" { continue }
			v, ok := contentData[srcKey]
			if !ok { continue }
			if fmt.Sprint(funcs[target]) == "trim" {
				if sv, ok2 := v.(string); ok2 { v = strings.TrimSpace(sv) } else { v = strings.TrimSpace(fmt.Sprint(v)) }
			}
			// reference: map type name to type id for selected module
			if srcKey == "type" {
				vs := strings.TrimSpace(fmt.Sprint(v))
				if vs != "" {
					if _, errNum := strconv.Atoi(vs); errNum != nil {
						typeRec, _ := db.Model(typeTableByMid(midInt)).Where("type_name", vs).Fields("type_id").One()
						if typeRec != nil && gconv.Int(typeRec["type_id"]) > 0 {
							v = gconv.Int(typeRec["type_id"])
						}
					}
				}
			}
			row[target] = v
		}
		name := strings.TrimSpace(fmt.Sprint(row[nameField]))
		if name == "" {
			name = strings.TrimSpace(rec["title"].String())
			if name != "" { row[nameField] = name }
		}
		if name == "" { continue }
		if row[timeAddField] == nil { row[timeAddField] = now }
		row[timeField] = now
		if row[statusField] == nil { row[statusField] = 1 }
		success := false
		exists, _ := db.Model(table).Where(nameField, name).One()
		if exists == nil {
			if _, err := db.Model(table).Data(row).Insert(); err == nil { inserted++; success = true }
		} else {
			if _, err := db.Model(table).Where(idField, exists[idField]).Data(row).Update(); err == nil { success = true }
		}
		if success { updatedIDs = append(updatedIDs, rec["id"].Int()) }
	}
	if len(updatedIDs) > 0 { _, _ = db.Model(cfg.Database.Prefix+"cj_content").WhereIn("id", updatedIDs).Data(g.Map{"status": 3}).Update() }
	totalPage := (total + limit - 1) / limit
	msg := fmt.Sprintf("本页处理 %d 条，新增 %d 条", len(recs), inserted)
	isall := gconv.String(r.Get("isall").String())
	if totalPage > page {
		vals := url.Values{"id":{fmt.Sprint(nodeid)},"page":{fmt.Sprint(page+1)},"limit":{fmt.Sprint(limit)},"all":{all},"isall":{isall}}
		for _, idv := range ids { vals.Add("ids[]", idv) }
		next := r.URL.Path + "?" + vals.Encode()
		r.Response.Write(fmt.Sprintf("<style>body{font-size:12px;line-height:22px;padding:10px}</style>%s<br>继续下一页...<script>setTimeout(function(){location.href='%s'},1200)</script>", msg, next))
		return
	}
	if isall == "1" {
		r.Response.Write(fmt.Sprintf("<style>body{font-size:12px;line-height:22px;padding:10px}</style>%s<br>入库完成。", msg))
		return
	}
	r.Response.Write(fmt.Sprintf("<style>body{font-size:12px;line-height:22px;padding:10px}</style>%s<br>入库完成。", msg))
}

func (c *CjController) Import(r *ghttp.Request) {
	if r.Method == "POST" {
		file := r.GetUploadFile("file")
		if file == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"请上传文件"}); return }
		f, err := file.Open(); if err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":err.Error()}); return }
		defer f.Close()
		b, _ := io.ReadAll(f)
		raw := strings.TrimSpace(string(b))
		if dec, err := base64.StdEncoding.DecodeString(raw); err == nil && len(dec) > 0 { raw = string(dec) }
		var node map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &node); err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":"导入格式错误"}); return }
		delete(node, "nodeid")
		cfg := config.GetInstance(); db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
		_, err = db.Model(cfg.Database.Prefix+"cj_node").Data(node).Insert()
		if err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":err.Error()}); return }
		r.Response.WriteJson(g.Map{"code":1,"msg":"导入成功"})
		return
	}
	r.Response.WriteJson(g.Map{"code":0,"msg":"请使用导入按钮上传txt规则文件"})
}

func (c *CjController) Del(r *ghttp.Request) {
	ids := cjIDs(r)
	if len(ids) == 0 { r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择记录"}); return }
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"}); return }
	_, err = db.Model(cfg.Database.Prefix+"cj_node").WhereIn("nodeid", ids).Delete()
	if err != nil { r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()}); return }
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

func (c *CjController) Export(r *ghttp.Request) {
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	id := r.Get("id").Int()
	if id <= 0 { ids := cjIDs(r); if len(ids) > 0 { id = gconv.Int(ids[0]) } }
	if id <= 0 { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	rec, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).One()
	if rec == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"规则不存在"}); return }
	m := rec.Map()
	name := gconv.String(m["name"]); if name == "" { name = fmt.Sprintf("node_%d", id) }
	out := base64.StdEncoding.EncodeToString([]byte(gconv.String(mustJSON(m))))
	r.Response.Header().Set("Content-Type", "application/octet-stream")
	r.Response.Header().Set("Content-Disposition", "attachment; filename=mac_cj_"+url.PathEscape(name)+".txt")
	r.Response.Write(out)
}

func cjIDs(r *ghttp.Request) []string {
	ids := r.Get("ids").Strings()
	if len(ids) == 0 { ids = r.Get("ids[]").Strings() }
	if len(ids) == 0 {
		raw := strings.TrimSpace(r.Get("ids").String())
		if raw != "" {
			for _, p := range strings.Split(raw, ",") { p = strings.TrimSpace(p); if p != "" { ids = append(ids, p) } }
		}
	}
	// also support single id
	if len(ids) == 0 {
		if id := strings.TrimSpace(r.Get("id").String()); id != "" && r.URL.Path != "" && strings.Contains(r.URL.Path, "/del") { ids = []string{id} }
	}
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids { id=strings.TrimSpace(id); if id==""||seen[id]{continue}; seen[id]=true; out=append(out,id) }
	return out
}

func mustJSON(v interface{}) string { b,_ := json.Marshal(v); return string(b) }

func (c *CjController) ColAll(r *ghttp.Request) {
	// reference: col_url -> col_content -> content_into
	q := r.URL.Query()
	q.Set("isall", "1")
	r.URL.RawQuery = q.Encode()
	r.Request.URL.RawQuery = q.Encode()
	c.ColUrl(r)
}

func cjParseRSSLinks(listURL string, body string, node g.Map) []g.Map {
	out := []g.Map{}
	seen := map[string]bool{}
	// simple RSS/Atom item parsing
	reItem := regexp.MustCompile(`(?is)<item\b[\s\S]*?</item>`)
	items := reItem.FindAllString(body, -1)
	if len(items) == 0 {
		reItem = regexp.MustCompile(`(?is)<entry\b[\s\S]*?</entry>`)
		items = reItem.FindAllString(body, -1)
	}
	for _, item := range items {
		link := ""
		// <link>...</link>
		if m := regexp.MustCompile(`(?is)<link[^>]*>([\s\S]*?)</link>`).FindStringSubmatch(item); len(m) > 1 {
			link = cjStripHTML(m[1])
		}
		// <link href="..."/>
		if link == "" {
			if m := regexp.MustCompile(`(?is)<link[^>]*href=["\']([^"\']+)["\']`).FindStringSubmatch(item); len(m) > 1 {
				link = strings.TrimSpace(m[1])
			}
		}
		title := ""
		if m := regexp.MustCompile(`(?is)<title[^>]*>([\s\S]*?)</title>`).FindStringSubmatch(item); len(m) > 1 {
			title = cjStripHTML(strings.ReplaceAll(strings.ReplaceAll(m[1], "<![CDATA[", ""), "]]>", ""))
		}
		link = cjAbsURL(listURL, link, gconv.String(node["page_base"]))
		if link == "" || title == "" { continue }
		if seen[link] { continue }
		seen[link] = true
		out = append(out, g.Map{"url": link, "title": title})
	}
	return out
}

func (c *CjController) ColUrl(r *ghttp.Request) {
	id := r.Get("id").Int()
	page := r.Get("page").Int(); if page < 1 { page = 1 }
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { r.Response.Write("数据库连接失败"); return }
	nodeRec, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).One()
	if nodeRec == nil { r.Response.Write("规则不存在"); return }
	node := cjNodeData(nodeRec)
	urls := cjBuildURLList(node)
	totalPage := len(urls)
	if totalPage == 0 { r.Response.Write("网址列表为空"); return }
	if page > totalPage { page = totalPage }
	listURL := urls[page-1]
	body, err := cjFetch(listURL, gconv.String(node["sourcecharset"]))
	if err != nil { r.Response.Write("抓取失败: "+err.Error()); return }
	var links []g.Map
	if gconv.String(node["sourcetype"]) == "4" {
		links = cjParseRSSLinks(listURL, body, node)
	} else {
		links = cjParseURLLinks(listURL, body, node)
	}
	historyTable := cfg.Database.Prefix+"cj_history"
	contentTable := cfg.Database.Prefix+"cj_content"
	re := 0
	for _, it := range links {
		u := strings.TrimSpace(fmt.Sprint(it["url"]))
		title := strings.TrimSpace(fmt.Sprint(it["title"]))
		if u == "" || title == "" { re++; continue }
		md5v := fmt.Sprintf("%x", md5.Sum([]byte(u)))
		exists, _ := db.Model(historyTable).Where("md5", md5v).One()
		if exists != nil { re++; continue }
		_, _ = db.Model(historyTable).Data(g.Map{"md5": md5v}).Insert()
		_, _ = db.Model(contentTable).Data(g.Map{"nodeid": id, "status": 1, "url": u, "title": title, "data": ""}).Insert()
	}
	if page >= totalPage {
		_, _ = db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).Data(g.Map{"lastdate": time.Now().Unix()}).Update()
	}
	isall := gconv.String(r.Get("isall").String())
	if isall == "1" {
		r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		r.Response.Write("<div style='padding:10px'>网址采集完成</div>")
		next := fmt.Sprintf("%s/cj/col_content?id=%d&isall=1", config.GetInstance().GetAdminPath(), id)
		r.Response.Write("<script>setTimeout(function(){location.href='"+next+"';},1200);</script>")
		return
	}
	RenderAdminTpl(r, "admin/cj/col_url.html", g.Map{
		"param": g.Map{"id": id, "page": page},
		"url_list": listURL,
		"total_page": totalPage,
		"re": re,
		"url": links,
		"page": page,
		"total": len(links),
		"title": "采集网址",
	})
	if totalPage > page {
		next := fmt.Sprintf("%s?id=%d&page=%d", r.URL.Path, id, page+1)
		r.Response.Write("<div style='padding:10px'>休息中...</div><script>setTimeout(function(){location.href='"+next+"';},3000);</script>")
	} else {
		r.Response.Write("<div style='padding:10px'>网址采集完成</div>")
	}
}

func (c *CjController) ColContent(r *ghttp.Request) {
	id := r.Get("id").Int()
	page := r.Get("page").Int(); if page < 1 { page = 1 }
	limit := r.Get("limit").Int(); if limit < 1 { limit = 20 }
	cfg := config.GetInstance(); db, err := service.GetDB()
	if err != nil || db == nil { r.Response.Write("数据库连接失败"); return }
	nodeRec, _ := db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).One()
	if nodeRec == nil { r.Response.Write("规则不存在"); return }
	node := cjNodeData(nodeRec)
	contentTable := cfg.Database.Prefix+"cj_content"
	total, _ := db.Model(contentTable).Where("nodeid", id).Where("status", 1).Count()
	totalPage := (total + limit - 1) / limit
	if totalPage < 1 { totalPage = 1 }
	recs, _ := db.Model(contentTable).Where("nodeid", id).Where("status", 1).OrderAsc("id").Limit(limit).All()
	isall := gconv.String(r.Get("isall").String())
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write("<style type=\"text/css\">body{font-size:12px;color:#333;line-height:21px;}span{font-weight:bold;color:#FF0000}</style>")
	if len(recs) == 0 {
		r.Response.Write("<div style='padding:10px'>内容采集完成</div>")
		if isall == "1" {
			next := fmt.Sprintf("%s/cj/content_into?id=%d&all=1&isall=1&limit=999", config.GetInstance().GetAdminPath(), id)
			r.Response.Write("<script>setTimeout(function(){location.href='"+next+"';},1200);</script>")
		}
		return
	}
	r.Response.Write(fmt.Sprintf("<div style='padding:10px'>总共<span>%d</span>条记录，每页<span>%d</span>条，共<span>%d</span>页，当前第<span>%d</span>页</div>", total, limit, totalPage, page))
	okCount := 0
	for _, rec := range recs {
		u := rec["url"].String()
		row := cjCollectContent(u, node)
		if len(row) == 0 {
			r.Response.Write("<div style='padding:2px 10px'>"+htmlEscape(u)+"&nbsp;&nbsp;fail</div>")
			continue
		}
		b, _ := json.Marshal(row)
		_, _ = db.Model(contentTable).Where("id", rec["id"].Int()).Data(g.Map{"status": 2, "data": string(b)}).Update()
		okCount++
		r.Response.Write("<div style='font-size:12px;line-height:20px;padding:2px 10px'>"+htmlEscape(u)+"&nbsp;&nbsp;ok</div>")
		r.Response.Flush()
	}
	remain, _ := db.Model(contentTable).Where("nodeid", id).Where("status", 1).Count()
	if remain > 0 {
		next := fmt.Sprintf("%s?id=%d&page=%d&limit=%d&isall=%s", r.URL.Path, id, page+1, limit, url.QueryEscape(isall))
		r.Response.Write(fmt.Sprintf("<div style='padding:10px'>本批处理 %d 条，剩余 %d 条，休息中...</div><script>setTimeout(function(){location.href='%s'},3000)</script>", okCount, remain, next))
		return
	}
	_, _ = db.Model(cfg.Database.Prefix+"cj_node").Where("nodeid", id).Data(g.Map{"lastdate": time.Now().Unix()}).Update()
	r.Response.Write("<div style='padding:10px'>内容采集完成</div>")
	if isall == "1" {
		next := fmt.Sprintf("%s/cj/content_into?id=%d&all=1&isall=1&limit=999", config.GetInstance().GetAdminPath(), id)
		r.Response.Write("<script>setTimeout(function(){location.href='"+next+"';},1200);</script>")
	}
}

func cjDecodeToUTF8(b []byte, charset string) string {
	cs := strings.ToUpper(strings.TrimSpace(charset))
	if cs == "" || cs == "UTF-8" || cs == "UTF8" {
		return string(b)
	}
	var enc encoding.Encoding
	switch cs {
	case "GBK", "GB2312", "GB18030":
		enc = simplifiedchinese.GBK
	case "BIG5":
		enc = traditionalchinese.Big5
	default:
		return string(b)
	}
	rd := transform.NewReader(bytes.NewReader(b), enc.NewDecoder())
	out, err := io.ReadAll(rd)
	if err != nil { return string(b) }
	return string(out)
}

func cjFetch(pageURL string, charset string) (string, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET", pageURL, nil)
	if err != nil { return "", err }
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil { return "", err }
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil { return "", err }
	return cjDecodeToUTF8(b, charset), nil
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&","&amp;","<","&lt;",">","&gt;","\"","&quot;")
	return r.Replace(s)
}
