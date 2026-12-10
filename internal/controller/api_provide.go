package controller

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// provideConfig describes how a provide (采集) API endpoint behaves.
type provideConfig struct {
	table        string // table suffix, e.g. "vod", "art"
	fieldPrefix  string // column prefix, e.g. "vod_", "art_"
	typeMid      int    // type_mid for class categories; 0 means no class output
	supportXML   bool   // whether XML output (at=xml) is supported
	apiKey       string // config key under "api", e.g. "vod"
	xmlItemTag   string // tag name for each list item in XML, e.g. "video"
	hasIsendYear bool   // whether isend/year filters apply (vod & manga)
}

// ApiProvideVod provides video data for external collection systems.
func (c *ApiController) ApiProvideVod(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:        "vod",
		fieldPrefix:  "vod_",
		typeMid:      1,
		supportXML:   true,
		apiKey:       "vod",
		xmlItemTag:   "video",
		hasIsendYear: true,
	})
}

// ApiProvideArt provides article data for external collection systems.
func (c *ApiController) ApiProvideArt(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:       "art",
		fieldPrefix: "art_",
		typeMid:     2,
		supportXML:  true,
		apiKey:      "art",
		xmlItemTag:  "video",
	})
}

// ApiProvideActor provides actor data for external collection systems.
func (c *ApiController) ApiProvideActor(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:       "actor",
		fieldPrefix: "actor_",
		typeMid:     8,
		supportXML:  true,
		apiKey:      "actor",
		xmlItemTag:  "video",
	})
}

// ApiProvideRole provides role data for external collection systems.
func (c *ApiController) ApiProvideRole(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:       "role",
		fieldPrefix: "role_",
		supportXML:  true,
		apiKey:      "role",
		xmlItemTag:  "video",
	})
}

// ApiProvideManga provides manga data for external collection systems.
func (c *ApiController) ApiProvideManga(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:        "manga",
		fieldPrefix:  "manga_",
		typeMid:      12,
		supportXML:   true,
		apiKey:       "manga",
		xmlItemTag:   "manga",
		hasIsendYear: true,
	})
}

// ApiProvideWebsite provides website data for external collection systems.
func (c *ApiController) ApiProvideWebsite(r *ghttp.Request) {
	provideList(r, provideConfig{
		table:       "website",
		fieldPrefix: "website_",
		typeMid:     11,
		supportXML:  true,
		apiKey:      "website",
		xmlItemTag:  "video",
	})
}

// provideList implements the shared logic for all provide endpoints.
func provideList(r *ghttp.Request, pc provideConfig) {
	ac := r.Get("ac").String()
	at := strings.ToLower(strings.TrimSpace(r.Get("at").String()))
	fullData := ac == "videolist" || ac == "detail"

	pg := r.Get("pg").Int()
	if pg <= 0 {
		pg = 1
	}

	// Load maccms config to check API status and default pagesize.
	cfgData := loadMaccmsConfig()
	apiCfg, _ := cfgData["api"].(map[string]interface{})
	apiKeyCfg, _ := apiCfg[pc.apiKey].(map[string]interface{})

	// If the API is explicitly disabled, refuse the request.
	if statusVal, ok := apiKeyCfg["status"]; ok && gconv.String(statusVal) != "1" {
		r.Response.Write("closed")
		return
	}

	// 输出格式：请求参数 at 优先，其次使用后台配置 dataformat（默认 json）
	if at == "" {
		at = strings.ToLower(strings.TrimSpace(gconv.String(apiKeyCfg["dataformat"])))
	}
	if at != "xml" {
		at = "json"
	}
	useXML := pc.supportXML && at == "xml"

	pagesize := r.Get("pagesize").Int()
	if pagesize <= 0 {
		pagesize = gconv.Int(apiKeyCfg["pagesize"])
	}
	if pagesize <= 0 {
		pagesize = 20
	}
	if pagesize > 100 {
		pagesize = 100
	}

	list := make([]g.Map, 0)
	total := 0
	classList := make([]g.Map, 0)
	typeNames := map[int64]string{}

	if utils.IsInstalled() {
		if db, err := service.GetDB(); err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + pc.table
			typeTable := typeTableByMid(pc.typeMid)
			prefix := pc.fieldPrefix

			if pc.typeMid > 0 {
				classList, typeNames = loadProvideClass(db, typeTable, pc.typeMid)
			}

			model := db.Model(tableName).Where(prefix+"status", 1)

			if typeID := r.Get("t").Int(); typeID > 0 {
				model = model.Where("type_id = ? OR type_id_1 = ?", typeID, typeID)
			}
			if ids := strings.TrimSpace(r.Get("ids").String()); ids != "" {
				model = model.WhereIn(prefix+"id", strings.Split(ids, ","))
			}
			if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
				model = model.WhereLike(prefix+"name", "%"+wd+"%")
			}
			if hours := r.Get("h").Int(); hours > 0 {
				model = model.Where(prefix+"time >= ?", time.Now().Add(-time.Duration(hours)*time.Hour).Unix())
			}
			if pc.hasIsendYear {
				if isend := r.Get("isend").Int(); isend > 0 {
					model = model.Where(prefix+"isend", isend)
				}
				if year := strings.TrimSpace(r.Get("year").String()); year != "" {
					model = model.Where(prefix+"year", year)
				}
			}
			if typefilter := strings.TrimSpace(gconv.String(apiKeyCfg["typefilter"])); typefilter != "" {
				model = model.WhereIn("type_id", strings.Split(typefilter, ","))
			}

			total, _ = model.Count()

			orderDir := strings.ToLower(strings.TrimSpace(r.Get("sort_direction").String()))
			if orderDir != "asc" {
				orderDir = "desc"
			}
			offset := (pg - 1) * pagesize
			records, err := model.Order(prefix + "time " + orderDir).Limit(pagesize).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, buildProvideItem(record, prefix, fullData))
				}
			}
		}
	}

	// Add type_name to list items for better compatibility
	for i := range list {
		typeID := gconv.Int64(list[i]["type_id"])
		if typeName, ok := typeNames[typeID]; ok {
			list[i]["type_name"] = typeName
		}
	}

	if useXML {
		writeProvideXML(r, pc, pg, pagesize, total, list, classList, typeNames)
	} else {
		writeProvideJSON(r, pg, pagesize, total, list, classList, pc.typeMid)
	}
}

// buildProvideItem converts a database record into a provide list item.
// When full is true all record fields are included; otherwise only a summary.
func buildProvideItem(record gdb.Record, prefix string, full bool) g.Map {
	timeField := prefix + "time"
	item := g.Map{
		prefix + "id":       record[prefix+"id"].Val(),
		prefix + "name":     record[prefix+"name"].Val(),
		prefix + "pic":      record[prefix+"pic"].Val(),
		prefix + "lang":     record[prefix+"lang"].Val(),
		prefix + "area":     record[prefix+"area"].Val(),
		prefix + "year":     record[prefix+"year"].Val(),
		prefix + "state":    record[prefix+"state"].Val(),
		prefix + "remarks":  record[prefix+"remarks"].Val(),
		prefix + "actor":    record[prefix+"actor"].Val(),
		prefix + "director": record[prefix+"director"].Val(),
		prefix + "des":      record[prefix+"des"].Val(),
		timeField:           utils.FormatTime(record[timeField].Int64()),
		"type_id":           record["type_id"].Val(),
	}
	// Always include play_from and play_url for video sources
	if prefix == "vod_" {
		item["vod_play_from"] = record["vod_play_from"].Val()
		item["vod_play_url"] = record["vod_play_url"].Val()
		item["vod_down_from"] = record["vod_down_from"].Val()
		item["vod_down_url"] = record["vod_down_url"].Val()
	}
	if full {
		for k, v := range record {
			if k == timeField {
				continue
			}
			if _, exists := item[k]; !exists {
				item[k] = v.Val()
			}
		}
	}
	return item
}

// loadProvideClass loads type categories filtered by type_mid, returning both
// the class list (type_id/type_pid/type_name) and a type_id -> type_name map.
func loadProvideClass(db gdb.DB, typeTable string, typeMid int) ([]g.Map, map[int64]string) {
	classList := make([]g.Map, 0)
	typeNames := map[int64]string{}
	records, err := db.Model(typeTable).
		Fields("type_id, type_pid, type_name").
		Where("type_mid", typeMid).
		OrderAsc("type_id").
		All()
	if err != nil {
		return classList, typeNames
	}
	for _, record := range records {
		tid := record["type_id"].Int64()
		classList = append(classList, g.Map{
			"type_id":   record["type_id"].Val(),
			"type_pid":  record["type_pid"].Val(),
			"type_name": record["type_name"].Val(),
		})
		typeNames[tid] = record["type_name"].String()
	}
	return classList, typeNames
}

// writeProvideJSON writes the provide response as JSON.
func writeProvideJSON(r *ghttp.Request, pg, pagesize, total int, list []g.Map, classList []g.Map, typeMid int) {
	r.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	pagecount := 0
	if pagesize > 0 {
		pagecount = (total + pagesize - 1) / pagesize
	}
	resp := g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      pg,
		"pagecount": pagecount,
		"pagesize":  pagesize,
		"limit":     pagesize,
		"total":     total,
		"list":      list,
	}
	if typeMid > 0 {
		resp["class"] = classList
	}
	if b, err := json.Marshal(resp); err == nil {
		r.Response.Write(b)
	} else {
		r.Response.Write(`{"code":0,"msg":"internal error"}`)
	}
}

// writeProvideXML writes the provide response as the MacCMS rss 5.1 XML format.
func writeProvideXML(r *ghttp.Request, pc provideConfig, pg, pagesize, total int, list []g.Map, classList []g.Map, typeNames map[int64]string) {
	r.Response.Header().Set("Content-Type", "text/xml; charset=utf-8")
	pagecount := 0
	if pagesize > 0 {
		pagecount = (total + pagesize - 1) / pagesize
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	b.WriteString("<rss version=\"5.1\">\n")
	fmt.Fprintf(&b, "<list page=\"%d\" pagecount=\"%d\" pagesize=\"%d\" recordcount=\"%d\">\n", pg, pagecount, pagesize, total)
	for _, item := range list {
		b.WriteString(buildProvideXMLItem(item, pc, typeNames))
	}
	b.WriteString("</list>\n")
	if pc.typeMid > 0 {
		b.WriteString("<class>\n")
		for _, c := range classList {
			fmt.Fprintf(&b, "<ty id=\"%s\">%s</ty>\n", gconv.String(c["type_id"]), gconv.String(c["type_name"]))
		}
		b.WriteString("</class>\n")
	}
	b.WriteString("</rss>")
	r.Response.Write(b.String())
}

// buildProvideXMLItem renders a single list item as an XML element.
func buildProvideXMLItem(item g.Map, pc provideConfig, typeNames map[int64]string) string {
	p := pc.fieldPrefix
	typeID := gconv.Int64(item["type_id"])
	return fmt.Sprintf("<%s>\n"+
		"<last>%s</last>\n"+
		"<id>%s</id>\n"+
		"<tid>%s</tid>\n"+
		"<name><![CDATA[%s]]></name>\n"+
		"<type>%s</type>\n"+
		"<pic>%s</pic>\n"+
		"<lang>%s</lang>\n"+
		"<area>%s</area>\n"+
		"<year>%s</year>\n"+
		"<state>%s</state>\n"+
		"<note><![CDATA[%s]]></note>\n"+
		"<actor><![CDATA[%s]]></actor>\n"+
		"<director><![CDATA[%s]]></director>\n"+
		"<dl><![CDATA[%s$$$%s]]></dl>\n"+
		"<des><![CDATA[%s]]></des>\n"+
		"<dt><![CDATA[%s]]></dt>\n"+
		"<dd><![CDATA[%s]]></dd>\n"+
		"</%s>\n",
		pc.xmlItemTag,
		gconv.String(item[p+"time"]),
		gconv.String(item[p+"id"]),
		gconv.String(item["type_id"]),
		gconv.String(item[p+"name"]),
		typeNames[typeID],
		gconv.String(item[p+"pic"]),
		gconv.String(item[p+"lang"]),
		gconv.String(item[p+"area"]),
		gconv.String(item[p+"year"]),
		gconv.String(item[p+"state"]),
		gconv.String(item[p+"remarks"]),
		gconv.String(item[p+"actor"]),
		gconv.String(item[p+"director"]),
		gconv.String(item[p+"down_from"]),
		gconv.String(item[p+"down_url"]),
		gconv.String(item[p+"content"]),
		gconv.String(item[p+"play_from"]),
		gconv.String(item[p+"play_url"]),
		pc.xmlItemTag,
	)
}
