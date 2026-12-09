package controller

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"
)

// ArtSourceController manages novel (art) source configuration entries stored in
// maccms_config.json. Mirrors the MangaSourceController pattern.
type ArtSourceController struct{}

func NewArtSourceController() *ArtSourceController {
	return &ArtSourceController{}
}

// sourceConfigKey returns the maccms_config.json key for this controller's sources.
func (c *ArtSourceController) sourceConfigKey() string { return "artsource" }

// sourceTitle returns the display title.
func (c *ArtSourceController) sourceTitle() string { return "小说源" }

// sourceTplDir returns the template directory.
func (c *ArtSourceController) sourceTplDir() string { return "admin/artsource" }

// sourceMid returns the collect mid for this module (2=art).
func (c *ArtSourceController) sourceMid() int { return 2 }

// Index lists all artsource entries.
func (c *ArtSourceController) Index(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	if sources == nil {
		sources = map[string]interface{}{}
	}

	var list []interface{}
	var sortVals []int
	for k, v := range sources {
		if m, ok := v.(map[string]interface{}); ok {
			sortVal := 0
			if sv, ok := m["sort"]; ok {
				switch val := sv.(type) {
				case float64:
					sortVal = int(val)
				case int:
					sortVal = val
				case string:
					fmt.Sscanf(val, "%d", &sortVal)
				}
			}
			sortVals = append(sortVals, sortVal)
			item := g.Map{"from": k}
			for ck, cv := range m {
				item[ck] = cv
			}
			list = append(list, item)
		}
	}

	sort.SliceStable(list, func(i, j int) bool {
		if sortVals[i] != sortVals[j] {
			return sortVals[i] < sortVals[j]
		}
		return false
	})

	if list == nil {
		list = []interface{}{}
	}

	RenderAdminTpl(r, c.sourceTplDir()+"/index.html", g.Map{
		"list":  list,
		"title": c.sourceTitle(),
	})
}

// Info shows the add/edit form for an artsource.
func (c *ArtSourceController) Info(r *ghttp.Request) {
	id := r.Get("id").String()

	cfgData := loadMaccmsConfig()
	info := sourceInfoDefaults()
	if cfgData != nil {
		sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
		if sources != nil {
			if data, ok := sources[id]; ok {
				if m, ok := data.(map[string]interface{}); ok {
					for k, v := range m {
						info[k] = v
					}
					info["from"] = id
				}
			}
		}
	}

	RenderAdminTpl(r, c.sourceTplDir()+"/info.html", g.Map{
		"info":  info,
		"title": c.sourceTitle(),
	})
}

// Save creates or updates an artsource entry.
func (c *ArtSourceController) Save(r *ghttp.Request) {
	from := r.Get("from").String()
	if from == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "标识不能为空"})
		return
	}

	if strings.Contains(from, ".") || strings.Contains(from, "/") || strings.Contains(from, "\\") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if isNumeric(from) {
		from = from + "_"
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		cfgData = g.Map{}
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	if sources == nil {
		sources = map[string]interface{}{}
	}

	sourceData := g.Map{}
	for _, field := range collectSourceFields() {
		if v := r.Get(field); v != nil {
			sourceData[field] = v.String()
		}
	}
	// Set defaults
	if _, ok := sourceData["status"]; !ok {
		sourceData["status"] = "0"
	}
	if _, ok := sourceData["ps"]; !ok {
		sourceData["ps"] = "0"
	}
	if _, ok := sourceData["target"]; !ok {
		sourceData["target"] = "_self"
	}
	if _, ok := sourceData["sort"]; !ok {
		sourceData["sort"] = "0"
	}
	if _, ok := sourceData["api_type"]; !ok {
		sourceData["api_type"] = "json"
	}

	sources[from] = sourceData
	cfgData[c.sourceConfigKey()] = sources

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存配置失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes artsource entries by ids (comma-separated).
func (c *ArtSourceController) Del(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	if sources == nil {
		sources = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		delete(sources, id)
	}

	cfgData[c.sourceConfigKey()] = sources

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates a single field (only ps and status allowed) for one or more entries.
func (c *ArtSourceController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" || col == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if col != "ps" && col != "status" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	if sources == nil {
		sources = map[string]interface{}{}
	}

	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		if data, ok := sources[id]; ok {
			if m, ok := data.(map[string]interface{}); ok {
				m[col] = val
				sources[id] = m
			}
		}
	}

	cfgData[c.sourceConfigKey()] = sources

	if err := saveMaccmsConfig(cfgData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Test tests the connection to a source's API/web URL and returns a summary.
func (c *ArtSourceController) Test(r *ghttp.Request) {
	from := r.Get("from").String()
	if from == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少源标识"})
		return
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "配置加载失败"})
		return
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	source, ok := sources[from].(map[string]interface{})
	if !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "源不存在"})
		return
	}

	cfg := extractSourceCollectConfig(source)
	result := TestSourceConnection(cfg)
	r.Response.WriteJson(g.Map{
		"code": result.Code,
		"msg":  result.Msg,
		"data": g.Map{
			"type_count": len(result.TypeList),
			"data_count": len(result.DataList),
			"page_info":  result.PageInfo,
		},
	})
}

// Collect fetches data from a source's API/web URL and renders the collection
// interface, allowing the user to select and import content.
func (c *ArtSourceController) Collect(r *ghttp.Request) {
	from := r.Get("from").String()
	page := r.Get("page").Int()
	wd := r.Get("wd").String()
	t := r.Get("t").String()
	if page < 1 {
		page = 1
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		r.Response.Write("配置加载失败")
		return
	}

	sources, _ := cfgData[c.sourceConfigKey()].(map[string]interface{})
	source, ok := sources[from].(map[string]interface{})
	if !ok {
		r.Response.Write("源不存在: " + from)
		return
	}

	sc := extractSourceCollectConfig(source)
	result := FetchSourceData(sc, page, wd)
	if result.Code != 1 {
		r.Response.Write("采集失败: " + result.Msg)
		return
	}

	// Build data list for template
	dataList := make([]interface{}, len(result.DataList))
	for i, item := range result.DataList {
		// Normalize field names for template rendering
		entry := g.Map{}
		for k, v := range item {
			entry[k] = v
		}
		// Ensure common fields exist as strings
		entry["vod_id"] = gconv.String(entry["vod_id"])
		entry["vod_name"] = gconv.String(entry["vod_name"])
		entry["type_id"] = gconv.String(entry["type_id"])
		dataList[i] = entry
	}
	if len(dataList) == 0 {
		dataList = []interface{}{}
	}

	typeList := make([]interface{}, len(result.TypeList))
	for i, item := range result.TypeList {
		typeList[i] = item
	}

	total := gconv.String(result.PageInfo["recordcount"])
	pageCount := gconv.String(result.PageInfo["pagecount"])
	if total == "" {
		total = fmt.Sprintf("%d", len(result.DataList))
	}
	if pageCount == "" {
		pageCount = "1"
	}

	RenderAdminTpl(r, "admin/collect/source.html", g.Map{
		"list":       dataList,
		"type_list":  typeList,
		"page":       page,
		"total":      total,
		"pagecount":  pageCount,
		"wd":         wd,
		"t":          t,
		"from":       from,
		"source":     source,
		"source_mid": c.sourceMid(),
		"title":      c.sourceTitle() + "采集",
	})
}
