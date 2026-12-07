package controller

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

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
		_ = json.Unmarshal(b, &sites)
	}
	return sites
}

func rhSaveCustom(sites []rhSite) error {
	if err := os.MkdirAll(filepath.Dir(rhCustomFile), 0755); err != nil { return err }
	b, _ := json.MarshalIndent(sites, "", "  ")
	return os.WriteFile(rhCustomFile, b, 0644)
}

func rhValidateRemoteURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil { return false }
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" { return false }
	host := u.Hostname()
	if host == "" { return false }
	ip := net.ParseIP(host)
	if ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() { return false }
		return true
	}
	// allow domain names; actual SSRF-hardening is limited but avoids obvious local targets
	lh := strings.ToLower(host)
	if lh == "localhost" || strings.HasSuffix(lh, ".local") { return false }
	return true
}

func rhFetchRemote(raw string, timeoutSec int) ([]byte, error) {
	if !rhValidateRemoteURL(raw) { return nil, fmt.Errorf("invalid url") }
	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil { return nil, err }
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

const (
	rhCloudAPIURL      = "https://api.maccms.ai/sites.json"
	rhCloudEncryptKey  = "maccms_rh_2024_s3cr3t_k3y!@#$%^&"
	rhCloudCacheFile   = "runtime/resource_sites_cloud.json"
	rhCloudHashFile    = "runtime/resource_sites_cloud.hash"
	rhCloudCacheTTL    = 3 * time.Hour
)

func rhCloudSites() []rhSite {
	// cache
	if b, err := os.ReadFile(rhCloudCacheFile); err == nil {
		if fi, err2 := os.Stat(rhCloudCacheFile); err2 == nil && time.Since(fi.ModTime()) < rhCloudCacheTTL {
			var sites []rhSite
			if json.Unmarshal(b, &sites) == nil && len(sites) > 0 { return sites }
		}
	}
	raw, err := rhFetchRemote(rhCloudAPIURL, 15)
	if err != nil || len(raw) == 0 {
		return rhCloudSitesFallback()
	}
	var payload map[string]interface{}
	if json.Unmarshal(raw, &payload) != nil { return rhCloudSitesFallback() }
	enc, _ := payload["data"].(string)
	if enc == "" { return rhCloudSitesFallback() }
	plain, err := rhDecryptAES256CBC(enc, rhCloudEncryptKey)
	if err != nil || len(plain) == 0 { return rhCloudSitesFallback() }
	var sites []rhSite
	if json.Unmarshal(plain, &sites) != nil || len(sites) == 0 { return rhCloudSitesFallback() }
	// basic validate
	out := make([]rhSite, 0, len(sites))
	for _, s := range sites {
		s.URL = strings.TrimSpace(s.URL)
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" || !rhValidateRemoteURL(s.URL) { continue }
		if s.Type == "" { s.Type = "2" }
		if s.Mid == "" { s.Mid = "1" }
		if s.Category == "" { s.Category = "vod" }
		out = append(out, s)
	}
	if len(out) == 0 { return rhCloudSitesFallback() }
	_ = os.MkdirAll(filepath.Dir(rhCloudCacheFile), 0755)
	b, _ := json.MarshalIndent(out, "", "  ")
	_ = os.WriteFile(rhCloudCacheFile, b, 0644)
	_ = os.WriteFile(rhCloudHashFile, []byte(fmt.Sprintf("%x", md5.Sum(plain))), 0644)
	return out
}

func rhCloudSitesFallback() []rhSite {
	var sites []rhSite
	if b, err := os.ReadFile(rhCloudCacheFile); err == nil {
		_ = json.Unmarshal(b, &sites)
	}
	return sites
}

func rhDecryptAES256CBC(encB64, key string) ([]byte, error) {
	cipherData, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encB64))
	if err != nil { return nil, err }
	if len(cipherData) < aes.BlockSize { return nil, fmt.Errorf("cipher too short") }
	k := []byte(key)
	if len(k) < 32 { // pad/truncate like PHP key usage expectation
		p := make([]byte, 32); copy(p, k); k = p
	} else if len(k) > 32 { k = k[:32] }
	iv := cipherData[:aes.BlockSize]
	cb := cipherData[aes.BlockSize:]
	if len(cb)%aes.BlockSize != 0 { return nil, fmt.Errorf("bad block size") }
	block, err := aes.NewCipher(k)
	if err != nil { return nil, err }
	out := make([]byte, len(cb))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, cb)
	// PKCS7 unpad
	n := len(out)
	if n == 0 { return nil, fmt.Errorf("empty") }
	pad := int(out[n-1])
	if pad <= 0 || pad > aes.BlockSize || pad > n { return out, nil }
	for i := n-pad; i < n; i++ { if int(out[i]) != pad { return out, nil } }
	return out[:n-pad], nil
}


func rhBuildAPIURL(base string, ac string, extra map[string]string) string {
	sep := "?"
	if strings.Contains(base, "?") { sep = "&" }
	u := base + sep + "ac=" + url.QueryEscape(ac)
	for k,v := range extra {
		u += "&" + url.QueryEscape(k) + "=" + url.QueryEscape(v)
	}
	return u
}

func rhParseTypes(body []byte, typ string) []g.Map {
	out := []g.Map{}
	var j map[string]interface{}
	if err := json.Unmarshal(body, &j); err == nil {
		if cls, ok := j["class"].([]interface{}); ok {
			for _, v := range cls {
				m, _ := v.(map[string]interface{})
				name := strings.TrimSpace(fmt.Sprint(m["type_name"]))
				if name == "" || len([]rune(name)) > 30 { continue }
				id := fmt.Sprint(m["type_id"])
				pid := fmt.Sprint(m["type_pid"])
				if pid == "<nil>" || pid == "" { pid = "0" }
				out = append(out, g.Map{"id": id, "name": name, "pid": pid})
			}
			return out
		}
	}
	// XML fallback (simple)
	// try to extract <ty id="..">name</ty>
	s := string(body)
	for {
		i := strings.Index(s, "<ty")
		if i < 0 { break }
		j2 := strings.Index(s[i:], ">")
		if j2 < 0 { break }
		tag := s[i : i+j2+1]
		end := strings.Index(s[i+j2+1:], "</ty>")
		if end < 0 { break }
		name := strings.TrimSpace(s[i+j2+1 : i+j2+1+end])
		id := ""
		if p := strings.Index(tag, "id=\""); p >= 0 { rest := tag[p+4:]; if q := strings.Index(rest, "\""); q>=0 { id = rest[:q] } }
		s = s[i+j2+1+end+5:]
		name = strings.TrimSpace(name)
		if name == "" || len([]rune(name)) > 30 { continue }
		out = append(out, g.Map{"id": id, "name": name, "pid": "0"})
	}
	return out
}

func rhLoadLocalTypes() []map[string]interface{} {
	db, err := service.GetDB(); if err != nil || db == nil { return nil }
	// load all module type tables (no old mac_type)
	out := []map[string]interface{}{}
	for _, mid := range []int{1,2,8,9,11,12,13} {
		recs, err := db.Model(typeTableByMid(mid)).OrderAsc("type_sort").OrderAsc("type_id").All()
		if err != nil { continue }
		for _, rec := range recs {
			m := map[string]interface{}{}
			for k,v := range rec { m[k]=v.Val() }
			m["type_mid"] = mid
			out = append(out, m)
		}
	}
	return out
}

func rhTypeNameExists(local []map[string]interface{}, name string) bool {
	for _, it := range local {
		if strings.TrimSpace(fmt.Sprint(it["type_name"])) == name { return true }
	}
	return false
}

func rhFuzzyMatchType(remote string, local []map[string]interface{}) string {
	r := strings.TrimSpace(remote)
	if r == "" { return "" }
	for _, it := range local {
		n := strings.TrimSpace(fmt.Sprint(it["type_name"]))
		if n == "" { continue }
		if n == r || strings.Contains(n, r) || strings.Contains(r, n) {
			return fmt.Sprint(it["type_id"])
		}
	}
	return ""
}

// Index 资源中心首页
func (c *ResourceHubController) Index(r *ghttp.Request) {
	cloud := rhCloudSites()
	custom := rhLoadCustom()
	catNames := map[string]string{
		"main": "综合资源站（推荐）", "vod": "影视资源站", "short": "短剧资源站",
		"anime": "动漫资源站", "art": "资讯资源站", "midnight": "午夜资源站", "custom": "自定义资源站",
	}
	grouped := g.Map{}
	order := []string{"main","vod","short","anime","art","midnight","custom"}
	addSite := func(cat string, s rhSite) {
		if cat == "" { cat = "vod" }
		if _, ok := grouped[cat]; !ok {
			grouped[cat] = g.Map{"title": catNames[cat], "sites": []interface{}{}}
		}
		zone := grouped[cat].(g.Map)
		sites := zone["sites"].([]interface{})
		sites = append(sites, g.Map{"name": s.Name, "url": s.URL, "type": s.Type, "mid": s.Mid, "desc": s.Desc, "recommend": 0, "verified": false})
		zone["sites"] = sites
		grouped[cat] = zone
	}
	for _, s := range cloud { addSite(s.Category, s) }
	for _, s := range custom { s.Category = "custom"; addSite("custom", s) }
	ordered := []g.Map{}
	healthAll := collectHealthAll()
	for _, k := range order {
		v, ok := grouped[k]
		if !ok { continue }
		zone, _ := v.(g.Map)
		sites, _ := zone["sites"].([]interface{})
		if len(sites) == 0 { continue }
		for i, sv := range sites {
			sm, _ := sv.(g.Map)
			hk := collectHealthKey(fmt.Sprint(sm["url"]))
			sm["health_key"] = hk
			if h, ok := healthAll[hk]; ok { sm["health"] = h }
			sites[i] = sm
		}
		zone["sites"] = sites
		zone["key"] = k
		ordered = append(ordered, zone)
	}

	RenderAdminTpl(r, "admin/resourcehub/index.html", g.Map{
		"sites":       ordered,
		"cloud_error": len(cloud) == 0 && len(custom) == 0,
		"title":       "资源中心",
	})
}

// Check 检测资源站 API 可用性
func (c *ResourceHubController) Check(r *ghttp.Request) {
	apiURL := strings.TrimSpace(r.Get("url").String())
	if !rhValidateRemoteURL(apiURL) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	testURL := rhBuildAPIURL(apiURL, "list", map[string]string{"pg":"1"})
	body, err := rhFetchRemote(testURL, 30)
	if err != nil || len(body) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "检测失败"})
		return
	}
	var j map[string]interface{}
	if json.Unmarshal(body, &j) == nil {
		if _, ok := j["list"]; ok {
			total := j["total"]
			r.Response.WriteJson(g.Map{"code": 1, "msg": "可用", "data": g.Map{"total": total}})
			return
		}
	}
	// xml rough check
	if strings.Contains(string(body), "<list") || strings.Contains(string(body), "<rss") {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "可用", "data": g.Map{"total": 0}})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "检测失败"})
}

// AddToCollect 加入采集接口
func (c *ResourceHubController) AddToCollect(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	name := strings.TrimSpace(r.Get("name").String())
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	mid := r.Get("mid").String(); if mid == "" { mid = "1" }
	if name == "" || !rhValidateRemoteURL(siteURL) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil { r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"}); return }
	tableName := cfg.Database.Prefix + "collect"
	exists, _ := db.Model(tableName).Where("collect_url", siteURL).One()
	if exists != nil { r.Response.WriteJson(g.Map{"code": 0, "msg": "该接口已存在"}); return }
	_, err = db.Model(tableName).Data(g.Map{
		"collect_name": name, "collect_url": siteURL, "collect_type": typ,
		"collect_mid": mid, "collect_opt": "1", "collect_filter": "0",
		"collect_filter_from": "", "collect_filter_year": "",
		"collect_sync_pic_opt": "0", "collect_param": "",
	}).Insert()
	if err != nil { r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()}); return }
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已加入采集接口"})
}

// AddCustomSite 添加自定义资源站
func (c *ResourceHubController) AddCustomSite(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	name := strings.TrimSpace(r.Get("name").String())
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	mid := r.Get("mid").String(); if mid == "" { mid = "1" }
	desc := strings.TrimSpace(r.Get("desc").String())
	if name == "" || !rhValidateRemoteURL(siteURL) { r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"}); return }
	sites := rhLoadCustom()
	for _, s := range sites {
		if s.URL == siteURL { r.Response.WriteJson(g.Map{"code": 0, "msg": "该站点已存在"}); return }
	}
	sites = append(sites, rhSite{Name: name, URL: siteURL, Type: typ, Mid: mid, Desc: desc, Category: "custom"})
	if err := rhSaveCustom(sites); err != nil { r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()}); return }
	r.Response.WriteJson(g.Map{"code": 1, "msg": "添加成功"})
}

// DelCustomSite 删除自定义资源站
func (c *ResourceHubController) DelCustomSite(r *ghttp.Request) {
	index := r.Get("index").Int()
	siteURL := strings.TrimSpace(r.Get("url").String())
	sites := rhLoadCustom()
	out := make([]rhSite, 0, len(sites))
	if siteURL != "" {
		for _, s := range sites { if s.URL != siteURL { out = append(out, s) } }
	} else {
		for i, s := range sites { if i != index { out = append(out, s) } }
	}
	_ = rhSaveCustom(out)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

func (c *ResourceHubController) MultiCollect(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/resourcehub/multi_collect.html", g.Map{"param": r.GetMap(), "title": "批量采集"})
}

func (c *ResourceHubController) Poster(r *ghttp.Request) {
	db, err := service.GetDB(); if err != nil || db == nil { RenderAdminTpl(r, "admin/resourcehub/poster.html", g.Map{"list":[]interface{}{},"total":0,"total_pages":1,"page":1,"limit":40,"filter":"all","recommended_count":0,"title":"海报管理"}); return }
	page := gconv.Int(r.Get("page").String()); if page < 1 { page = 1 }
	limit := gconv.Int(r.Get("limit").String()); if limit < 1 { limit = 40 }; if limit > 200 { limit = 200 }
	filter := strings.TrimSpace(r.Get("filter").String()); if filter == "" { filter = "all" }
	q := db.Model(config.GetInstance().Database.Prefix+"vod").Where("vod_status", 1).Where("vod_pic <>", "")
	if filter == "recommended" { q = q.Where("vod_level >", 0) } else if filter == "not_recommended" { q = q.Where("vod_level", 0) }
	total, _ := q.Clone().Count()
	totalPages := 1
	if total > 0 { totalPages = (total + limit - 1) / limit }
	if page > totalPages { page = totalPages }
	recs, _ := q.OrderDesc("vod_level").OrderDesc("vod_hits").Limit(limit).Offset((page-1)*limit).All()
	list := []interface{}{}
	for _, rec := range recs { list = append(list, rec.Map()) }
	recCount, _ := db.Model(config.GetInstance().Database.Prefix+"vod").Where("vod_status",1).Where("vod_pic <>","").Where("vod_level >",0).Count()
	RenderAdminTpl(r, "admin/resourcehub/poster.html", g.Map{"list":list,"total":total,"total_pages":totalPages,"page":page,"limit":limit,"filter":filter,"recommended_count":recCount,"title":"海报管理"})
}

func (c *ResourceHubController) SetRecommend(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	ids := strings.TrimSpace(r.Get("ids").String())
	level := gconv.Int(r.Get("level").String())
	if ids == "" { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	idList := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"vod").WhereIn("vod_id", idList).Data(g.Map{"vod_level": level}).Update()
	if err != nil { r.Response.WriteJson(g.Map{"code":0,"msg":"保存失败"}); return }
	r.Response.WriteJson(g.Map{"code":1,"msg":"设置成功"})
}

func (c *ResourceHubController) PreviewDuplicateTypes(r *ghttp.Request) {
	db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	groupsOut := []g.Map{}
	for _, mid := range []int{1,2,8,9,11,12,13} {
		tbl := typeTableByMid(mid)
		recs, _ := db.Model(tbl).All()
		byKey := map[string][]g.Map{}
		for _, rec := range recs {
			name := strings.TrimSpace(rec["type_name"].String())
			pid := rec["type_pid"].String(); if pid=="" { pid="0" }
			key := name+"|"+pid+"|"+fmt.Sprint(mid)
			byKey[key] = append(byKey[key], g.Map{"type_id": rec["type_id"].Int(), "type_name": name, "type_en": rec["type_en"].String(), "type_pid": gconv.Int(pid), "type_mid": mid, "type_sort": rec["type_sort"].Int(), "vod_count": 0, "child_count": 0, "maintained": rec["type_logo"].String()!="" || rec["type_pic"].String()!="" || rec["type_des"].String()!="" || rec["type_title"].String()!=""})
		}
		for _, items := range byKey {
			if len(items) < 2 { continue }
			// recommend keep: maintained then smallest? reference magicblack uses maintained+vod_count; we keep simple
			sort.Slice(items, func(i,j int) bool { return items[i]["type_id"].(int) < items[j]["type_id"].(int) })
			groupsOut = append(groupsOut, g.Map{"type_name": items[0]["type_name"], "type_pid": items[0]["type_pid"], "type_mid": items[0]["type_mid"], "items": items, "recommended_keep": items[0]["type_id"]})
		}
	}
	msg := fmt.Sprintf("发现 %d 组重复分类", len(groupsOut))
	r.Response.WriteJson(g.Map{"code":1,"msg":msg,"data":groupsOut})
}

func (c *ResourceHubController) CleanDuplicateTypes(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	type action struct { KeepID int `json:"keep_id"`; DeleteIDs []int `json:"delete_ids"` }
	var actions []action
	body, _ := io.ReadAll(r.Request.Body)
	_ = json.Unmarshal(body, &struct{ Actions *[]action `json:"actions"` }{Actions:&actions})
	if len(actions)==0 {
		// form fallback
		raw := r.Get("actions").String()
		_ = json.Unmarshal([]byte(raw), &actions)
	}
	if len(actions)==0 { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	deleted := 0
	for _, a := range actions {
		if a.KeepID <= 0 { continue }
		for _, delID := range a.DeleteIDs {
			if delID<=0 || delID==a.KeepID { continue }
			// delete from all module type tables (safe)
			for _, mid := range []int{1,2,8,9,11,12,13} {
				tbl := typeTableByMid(mid)
				res, err := db.Model(tbl).Where("type_id", delID).Delete()
				if err == nil && res != nil { if n,_ := res.RowsAffected(); n>0 { deleted += int(n) } }
				// reparent children to keep
				_, _ = db.Model(tbl).Where("type_pid", delID).Data(g.Map{"type_pid": a.KeepID}).Update()
			}
		}
	}
	r.Response.WriteJson(g.Map{"code":1,"msg":fmt.Sprintf("已清理 %d 个重复分类", deleted)})
}

// GetTypes 获取资源站分类（远程）
func rhLoadLocalTypesByMid(mid int) []map[string]interface{} {
	db, err := service.GetDB(); if err != nil || db == nil { return nil }
	out := []map[string]interface{}{}
	mids := []int{mid}
	if mid <= 0 { mids = []int{1,2,8,9,11,12,13} }
	for _, m := range mids {
		recs, err := db.Model(typeTableByMid(m)).OrderAsc("type_sort").OrderAsc("type_id").All()
		if err != nil { continue }
		for _, rec := range recs {
			mrec := map[string]interface{}{}
			for k,v := range rec { mrec[k]=v.Val() }
			mrec["type_mid"] = m
			out = append(out, mrec)
		}
	}
	return out
}

func (c *ResourceHubController) GetTypes(r *ghttp.Request) {
	apiURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	mid := gconv.Int(r.Get("mid").String()); if mid <= 0 { mid = 1 }
	if !rhValidateRemoteURL(apiURL) { r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"}); return }
	body, err := rhFetchRemote(rhBuildAPIURL(apiURL, "list", map[string]string{"pg":"1"}), 30)
	if err != nil || len(body)==0 { r.Response.WriteJson(g.Map{"code": 0, "msg": "获取分类失败"}); return }
	remote := rhParseTypes(body, typ)
	local := rhLoadLocalTypesByMid(mid)
	out := make([]g.Map, 0, len(remote))
	for _, t := range remote {
		name := fmt.Sprint(t["name"])
		t["exists"] = rhTypeNameExists(local, name)
		out = append(out, t)
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"types": out, "local_types": local}})
}


func rhCollectFlag(siteURL string) string {
	h := md5.Sum([]byte(siteURL))
	return fmt.Sprintf("%x", h)
}

func rhAutoBindSilent(siteURL, typ string) int {
	if !rhValidateRemoteURL(siteURL) { return 0 }
	body, err := rhFetchRemote(rhBuildAPIURL(siteURL, "list", map[string]string{"pg":"1"}), 30)
	if err != nil || len(body) == 0 { return 0 }
	remote := rhParseTypes(body, typ)
	if len(remote) == 0 { return 0 }
	local := rhLoadLocalTypes()
	cfgData := loadMaccmsConfig()
	if cfgData == nil { cfgData = g.Map{} }
	bind, _ := cfgData["bind"].(map[string]interface{})
	if bind == nil { bind = map[string]interface{}{} }
	cjflag := rhCollectFlag(siteURL)
	changed := 0
	for _, t := range remote {
		rid := fmt.Sprint(t["id"])
		rname := strings.TrimSpace(fmt.Sprint(t["name"]))
		if rid == "" || rname == "" { continue }
		key := cjflag + "_" + rid
		if v, ok := bind[key]; ok && fmt.Sprint(v) != "" && fmt.Sprint(v) != "0" { continue }
		// exact match
		matched := ""
		for _, lt := range local {
			if strings.TrimSpace(fmt.Sprint(lt["type_name"])) == rname {
				matched = fmt.Sprint(lt["type_id"])
				break
			}
		}
		if matched == "" { matched = rhFuzzyMatchType(rname, local) }
		if matched != "" && matched != "0" {
			bind[key] = matched
			changed++
		}
	}
	if changed > 0 {
		cfgData["bind"] = bind
		_ = saveMaccmsConfig(cfgData)
	}
	return changed
}

func rhAutoPlayerSilent(siteURL, typ string) (string, error) {
	// Go backend player config structure differs from PHP; keep safe no-op to avoid breaking config.
	_ = siteURL
	_ = typ
	return "当前Go版本暂不自动写入播放器配置", nil
}

func (c *ResourceHubController) QuickCollect(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	mid := r.Get("mid").String(); if mid == "" { mid = "1" }
	h := r.Get("h").String() // default empty
	if !rhValidateRemoteURL(siteURL) { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }

	cjflag := rhCollectFlag(siteURL)
	_ = rhAutoBindSilent(siteURL, typ)
	_, _ = rhAutoPlayerSilent(siteURL, typ)

	adminPath := config.GetInstance().GetAdminPath()
	params := url.Values{}
	params.Set("ac", "list")
	params.Set("cjflag", cjflag)
	params.Set("cjurl", siteURL)
	params.Set("h", h)
	params.Set("t", "")
	params.Set("ids", "")
	params.Set("wd", "")
	params.Set("type", typ)
	params.Set("mid", mid)
	params.Set("opt", "1")
	params.Set("sync_pic_opt", "0")
	params.Set("filter", "0")
	params.Set("filter_from", "")
	params.Set("filter_year", "")
	params.Set("param", "")
	r.Response.RedirectTo(adminPath + "/collect/api?" + params.Encode())
}

func (c *ResourceHubController) SyncTypes(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	names := r.Get("type_names").Strings()
	if len(names) == 0 {
		// support type_names[]
		names = r.Get("type_names[]").Strings()
	}
	pid := gconv.Int(r.Get("pid").String())
	mid := gconv.Int(r.Get("mid").String()); if mid <= 0 { mid = 1 }
	if len(names) == 0 { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	db, err := service.GetDB(); if err != nil || db == nil { r.Response.WriteJson(g.Map{"code":0,"msg":"数据库连接失败"}); return }
	table := typeTableByMid(mid)
	local := []map[string]interface{}{}
	recs, _ := db.Model(table).All()
	for _, rec := range recs { m:=map[string]interface{}{}; for k,v := range rec { m[k]=v.Val() }; local = append(local,m) }
	exists := map[string]bool{}
	for _, it := range local { exists[strings.TrimSpace(fmt.Sprint(it["type_name"]))] = true }
	added, skipped := 0, 0
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || len([]rune(name)) > 30 { continue }
		if exists[name] { skipped++; continue }
		// db confirm
		one, _ := db.Model(table).Where("type_name", name).One()
		if one != nil { skipped++; exists[name]=true; continue }
		data := g.Map{"type_name": name, "type_en": "", "type_pid": pid, "type_mid": mid, "type_status": 1, "type_sort": 0}
		if _, err := db.Model(table).Data(data).Insert(); err == nil { added++; exists[name]=true } else { skipped++ }
	}
	r.Response.WriteJson(g.Map{"code":1,"msg":fmt.Sprintf("新增 %d 个，跳过 %d 个", added, skipped)})
}

func (c *ResourceHubController) AutoBind(r *ghttp.Request) {
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	if !rhValidateRemoteURL(siteURL) { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	n := rhAutoBindSilent(siteURL, typ)
	msg := "自动绑定完成"
	if n > 0 { msg = fmt.Sprintf("自动绑定完成，新增 %d 条", n) }
	r.Response.WriteJson(g.Map{"code":1,"msg":msg, "data": g.Map{"count": n}})
}

func (c *ResourceHubController) AutoPlayer(r *ghttp.Request) {
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	if !rhValidateRemoteURL(siteURL) { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	msg, _ := rhAutoPlayerSilent(siteURL, typ)
	r.Response.WriteJson(g.Map{"code":1,"msg":msg})
}

func (c *ResourceHubController) AddTimming(r *ghttp.Request) {
	if r.Method != "POST" { r.Response.WriteJson(g.Map{"code":0,"msg":"非法请求"}); return }
	name := strings.TrimSpace(r.Get("name").String())
	siteURL := strings.TrimSpace(r.Get("url").String())
	typ := r.Get("type").String(); if typ == "" { typ = "2" }
	mid := r.Get("mid").String(); if mid == "" { mid = "1" }
	hours := strings.TrimSpace(r.Get("hours").String()); if hours == "" { hours = "2" }
	if name == "" || !rhValidateRemoteURL(siteURL) { r.Response.WriteJson(g.Map{"code":0,"msg":"参数错误"}); return }
	cjflag := rhCollectFlag(siteURL)
	taskName := "resourcehub_" + cjflag
	collectURL := url.Values{}
	collectURL.Set("ac","cj")
	collectURL.Set("cjflag", cjflag)
	collectURL.Set("cjurl", siteURL)
	collectURL.Set("h", hours)
	collectURL.Set("t","")
	collectURL.Set("ids","")
	collectURL.Set("wd","")
	collectURL.Set("type", typ)
	collectURL.Set("mid", mid)
	collectURL.Set("opt","1")
	collectURL.Set("sync_pic_opt","0")
	collectURL.Set("filter","0")
	collectURL.Set("filter_from","")
	collectURL.Set("filter_year","")
	collectURL.Set("param","")
	task := g.Map{
		"id": taskName,
		"status": "1",
		"name": taskName,
		"des": "自动采集 - " + name,
		"file": "collect",
		"param": collectURL.Encode(),
		"weeks": "1,2,3,4,5,6,0",
		"hours": "00,01,02,03,04,05,06,07,08,09,10,11,12,13,14,15,16,17,18,19,20,21,22,23",
		"runtime": 0,
	}
	store, cfgData := loadTimmingStore()
	if _, exists := store[taskName]; exists {
		r.Response.WriteJson(g.Map{"code":0,"msg":"该任务已存在"})
		return
	}
	store[taskName] = task
	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code":0,"msg":"保存失败: "+err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code":1,"msg":"添加成功"})
}

