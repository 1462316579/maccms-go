package controller

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/resource"
)

type TypeController struct{}

func NewTypeController() *TypeController {
	return &TypeController{}
}

// ─── 辅助函数 ──────────────────────────────────────────────────

// typeModuleTableName returns the module-specific category table suffix.
func typeModuleTableName(mid int) string {
	switch mid {
	case 1:
		return "vod_type"
	case 2:
		return "art_type"
	case 8:
		return "actor_type"
	case 9:
		return "role_type"
	case 11:
		return "website_type"
	case 12:
		return "manga_type"
	case 13:
		return "drama_type"
	default:
		return "type"
	}
}

// typeTableByMid 返回指定模块的分类表名（每模块独立分类表）。
func typeTableByMid(mid int) string {
	return config.GetInstance().Database.Prefix + typeModuleTableName(mid)
}

// typeTable 返回带前缀的 type 表名（兼容旧调用；优先使用 typeTableByMid）。
func typeTable() string {
	return config.GetInstance().Database.Prefix + "type"
}

// typeMidFromRequest resolves type_mid from request params (mid, tab, or type_mid).
func typeMidFromRequest(r *ghttp.Request) int {
	if r == nil {
		return 0
	}
	if mid := r.Get("mid").Int(); mid > 0 {
		return mid
	}
	if tab := strings.TrimSpace(r.Get("tab").String()); tab != "" {
		if mid := gconv.Int(adminSelectMid(tab)); mid > 0 {
			return mid
		}
	}
	if mid := r.Get("type_mid").Int(); mid > 0 {
		return mid
	}
	return 0
}

// adminSelectMid maps the admin module tab name to type_mid.
// tab=drama resolves to 13 (短剧), the same module id used by the drama table.
func adminSelectMid(tab string) string {
	switch tab {
	case "art":
		return "2"
	case "actor":
		return "8"
	case "role":
		return "9"
	case "website":
		return "11"
	case "manga":
		return "12"
	case "drama":
		return "13"
	default:
		return "1"
	}
}

// typeParseExtend 解析 type_extend JSON 字段，对齐 PHP json_decode($info['type_extend'])
func typeParseExtend(raw string) map[string]interface{} {
	empty := map[string]interface{}{
		"type":       "",
		"area":       "",
		"lang":       "",
		"year":       "",
		"star":       "",
		"director":   "",
		"state":      "",
		"version":    "",
		"class":      "",
		"setting":    "",
		"background": "",
		"audience":   "",
	}
	if raw == "" {
		return empty
	}
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result == nil {
		return empty
	}
	// 保证新增键存在，避免模板/旧数据缺字段
	for k, v := range empty {
		if _, ok := result[k]; !ok {
			result[k] = v
		}
	}
	return result
}

// typeBuildExtend 从 POST 参数构建 type_extend JSON 字符串，对齐 PHP json_encode($data['type_extend'])
func typeBuildExtend(r *ghttp.Request) string {
	extend := map[string]interface{}{
		"class":      r.Get("type_extend[class]").String(),
		"area":       r.Get("type_extend[area]").String(),
		"lang":       r.Get("type_extend[lang]").String(),
		"year":       r.Get("type_extend[year]").String(),
		"star":       r.Get("type_extend[star]").String(),
		"director":   r.Get("type_extend[director]").String(),
		"state":      r.Get("type_extend[state]").String(),
		"version":    r.Get("type_extend[version]").String(),
		"setting":    r.Get("type_extend[setting]").String(),
		"background": r.Get("type_extend[background]").String(),
		"audience":   r.Get("type_extend[audience]").String(),
	}
	b, _ := json.Marshal(extend)
	return string(b)
}

// typeToPinyin mirrors Pinyin::get($str) (ret_format "all"): Chinese
// characters become their full lowercase pinyin, ASCII letters/digits/spaces
// are kept, everything else is dropped, and the same punctuation list used by
// the upstream implementation is stripped from the result.
func typeToPinyin(s string) string {
	return pinyinGet(s, "all", "")
}

var (
	pinyinOnce sync.Once
	pinyinMap  map[rune]string
)

// pinyinGet mirrors app\common\util\Pinyin::get().
func pinyinGet(str, retFormat, placeholder string) string {
	str = strings.TrimSpace(str)
	if str == "" {
		return ""
	}
	pinyinOnce.Do(loadPinyinData)

	var rs strings.Builder
	for _, r := range str {
		if r < 0x80 {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == ' ' {
				rs.WriteRune(r)
			} else {
				rs.WriteString(placeholder)
			}
			continue
		}
		py, ok := pinyinMap[r]
		if !ok {
			rs.WriteString(placeholder)
			continue
		}
		if retFormat == "first" && py != "" {
			rs.WriteByte(py[0])
		} else {
			rs.WriteString(py)
		}
	}
	result := rs.String()
	if retFormat == "one" && result != "" {
		return result[:1]
	}
	// PHP: str_replace([' ','+','/','\\','|','\'','?','%','#','&','=','!','(',')',';',':','<','>'],'',$rs)
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '+', '/', '\\', '|', '\'', '?', '%', '#', '&', '=', '!', '(', ')', ';', ':', '<', '>':
			return -1
		}
		return r
	}, result)
}

func loadPinyinData() {
	pinyinMap = map[rune]string{}
	var data []byte
	for _, name := range []string{
		"public/static_new/data/pinyin.dat",
		"public/static/data/pinyin.dat",
	} {
		if b, err := resource.Files.ReadFile(name); err == nil {
			data = b
			break
		}
	}
	if len(data) == 0 {
		return
	}
	for _, row := range strings.Split(string(data), "|") {
		parts := strings.SplitN(row, ":", 2)
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		py := parts[0]
		for _, char := range strings.Split(parts[1], ",") {
			if char == "" {
				continue
			}
			r, size := utf8.DecodeRuneInString(char)
			if size == 0 || r == utf8.RuneError {
				continue
			}
			pinyinMap[r] = py
		}
	}
}

// ─── 控制器方法 ──────────────────────────────────────────────

// Index 分类列表页（对齐 PHP Type::index）
// PHP: listData($where, 'type_sort asc', 'tree') + 各模型数据计数
// 支持 mid 参数过滤指定模块的分类（如 mid=1 只显示视频分类）
func (c *TypeController) Index(r *ghttp.Request) {
	mid := typeMidFromRequest(r)
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/type/index.html", g.Map{
			"list":  []interface{}{},
			"total": 0,
			"mid":   mid,
		})
		return
	}

	var records []gdb.Record
	if mid > 0 {
		tbl := typeTableByMid(mid)
		records, _ = db.Model(tbl).OrderAsc("type_sort").OrderAsc("type_id").All()
	} else {
		// 兼容无 mid：聚合所有模块分类表
		for _, m := range []int{1, 2, 8, 9, 11, 12, 13} {
			tbl := typeTableByMid(m)
			rows, _ := db.Model(tbl).OrderAsc("type_sort").OrderAsc("type_id").All()
			for _, row := range rows {
				row["type_mid"] = gvar.New(m)
				records = append(records, row)
			}
		}
	}

	// 构建扁平列表和父子映射
	flatList := make(map[int]g.Map)
	var parentIDs []int
	for _, record := range records {
		id := record["type_id"].Int()
		pid := record["type_pid"].Int()
		typeMidVal := record["type_mid"].Int()
		if typeMidVal <= 0 {
			typeMidVal = mid
		}
		item := g.Map{
			"type_id":         record["type_id"].String(),
			"type_name":       record["type_name"].String(),
			"type_pid":        record["type_pid"].String(),
			"type_mid":        fmt.Sprintf("%d", typeMidVal),
			"type_tpl":        record["type_tpl"].String(),
			"type_tpl_list":   record["type_tpl_list"].String(),
			"type_tpl_detail": record["type_tpl_detail"].String(),
			"type_tpl_play":   record["type_tpl_play"].String(),
			"type_tpl_down":   record["type_tpl_down"].String(),
			"type_sort":       record["type_sort"].String(),
			"type_status":     record["type_status"].String(),
			"type_en":         record["type_en"].String(),
			"type_extend":     typeParseExtend(record["type_extend"].String()),
			"cc":              0,
			"child":           []g.Map{},
		}
		flatList[id] = item
		if pid == 0 {
			parentIDs = append(parentIDs, id)
		}
	}
	// 按 mid 过滤后，子分类的父分类可能不属于当前模块而被过滤掉。
	// 这类“孤儿”分类需要提升为根节点，否则后台列表会显示为空。
	for _, record := range records {
		id := record["type_id"].Int()
		pid := record["type_pid"].Int()
		if pid > 0 {
			if _, ok := flatList[pid]; !ok {
				parentIDs = append(parentIDs, id)
			}
		}
	}

	// 构建树形结构（对齐 PHP mac_list_to_tree）
	var treeList []g.Map
	childMap := make(map[int][]int)
	for _, record := range records {
		pid := record["type_pid"].Int()
		id := record["type_id"].Int()
		childMap[pid] = append(childMap[pid], id)
	}
	for _, pid := range parentIDs {
		if item, ok := flatList[pid]; ok {
			var children []g.Map
			for _, childID := range childMap[pid] {
				if child, ok := flatList[childID]; ok {
					children = append(children, child)
				}
			}
			item["child"] = children
			treeList = append(treeList, item)
		}
	}

	// 数据计数（按模块+分类ID统计，避免不同模块同ID分类计数串用）
	listCount := make(map[string]int) // key: mid_typeId
	addCount := func(moduleMid, id1, id, cc int) {
		if id1 > 0 {
			listCount[fmt.Sprintf("%d_%d", moduleMid, id1)] += cc
		}
		if id > 0 {
			listCount[fmt.Sprintf("%d_%d", moduleMid, id)] += cc
		}
	}
	countByTable := func(tableName string, moduleMid int) {
		rows, _ := db.Model(tableName).
			Fields("type_id_1, type_id, count(*) as cc").
			Group("type_id_1, type_id").
			All()
		for _, row := range rows {
			addCount(moduleMid, row["type_id_1"].Int(), row["type_id"].Int(), row["cc"].Int())
		}
	}
	countByTable(cfg.Database.Prefix+"vod", 1)
	countByTable(cfg.Database.Prefix+"art", 2)
	countByTable(cfg.Database.Prefix+"actor", 8)
	countByTable(cfg.Database.Prefix+"website", 11)
	countByTable(cfg.Database.Prefix+"manga", 12)
	countByTable(cfg.Database.Prefix+"drama", 13)

	// 将计数写入树形列表
	for i, item := range treeList {
		id := gconv.Int(item["type_id"])
		itemMid := gconv.Int(item["type_mid"])
		if itemMid <= 0 {
			itemMid = mid
		}
		treeList[i]["cc"] = listCount[fmt.Sprintf("%d_%d", itemMid, id)]
		if children, ok := item["child"].([]g.Map); ok {
			for j, child := range children {
				cid := gconv.Int(child["type_id"])
				childMid := gconv.Int(child["type_mid"])
				if childMid <= 0 {
					childMid = itemMid
				}
				children[j]["cc"] = listCount[fmt.Sprintf("%d_%d", childMid, cid)]
			}
		}
	}

	if treeList == nil {
		treeList = []g.Map{}
	}

	// 转换为 []interface{} 供模板使用
	list := make([]interface{}, len(treeList))
	for i, v := range treeList {
		list[i] = v
	}

	RenderAdminTpl(r, "admin/type/index.html", g.Map{
		"list":  list,
		"total": len(list),
		"mid":   mid,
	})
}

// Info 分类编辑/添加页面（对齐 PHP Type::info）
// PHP: GET 加载 info/infop/parent，POST 保存数据
// 支持 mid 参数预设分类类型（如从视频菜单进入时 mid=1）
func (c *TypeController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	pid := r.Get("pid").Int()
	mid := typeMidFromRequest(r)

	db, err := service.GetDB()

	var info g.Map
	if id > 0 && err == nil && db != nil {
		var record gdb.Record
		if mid > 0 {
			record, _ = db.Model(typeTableByMid(mid)).Where("type_id", id).One()
		} else {
			for _, m := range []int{1, 2, 8, 9, 11, 12, 13} {
				rec, _ := db.Model(typeTableByMid(m)).Where("type_id", id).One()
				if rec != nil {
					record = rec
					mid = m
					break
				}
			}
		}
		if record != nil {
			if record["type_mid"].Int() <= 0 && mid > 0 {
				record["type_mid"] = gvar.New(mid)
			}
			info = g.Map{}
			for k, v := range record {
				info[k] = v.String()
			}
			info["type_extend"] = typeParseExtend(gconv.String(info["type_extend"]))
		}
	}
	if info == nil {
		// 默认 type_mid：优先使用 mid 参数，其次默认为 1（视频）
		defaultMid := "1"
		if mid > 0 {
			defaultMid = fmt.Sprintf("%d", mid)
		}
		info = g.Map{
			"type_id":         "0",
			"type_mid":        defaultMid,
			"type_pid":        "0",
			"type_status":     "0",
			"type_sort":       "0",
			"type_name":       "",
			"type_en":         "",
			"type_tpl":        "",
			"type_tpl_list":   "",
			"type_tpl_detail": "",
			"type_tpl_play":   "",
			"type_tpl_down":   "",
			"type_title":      "",
			"type_key":        "",
			"type_des":        "",
			"type_logo":       "",
			"type_pic":        "",
			"type_jumpurl":    "",
			"type_extend":     typeParseExtend(""),
		}
	}

	// 加载父分类信息（对齐 PHP $infop）
	var infop g.Map
	if pid > 0 && err == nil && db != nil {
		pmid := mid
		if pmid <= 0 {
			pmid = 1
		}
		record, _ := db.Model(typeTableByMid(pmid)).Where("type_id", pid).One()
		if record != nil {
			infop = g.Map{}
			for k, v := range record {
				infop[k] = v.String()
			}
			if infop["type_mid"] == "" && pmid > 0 {
				infop["type_mid"] = fmt.Sprintf("%d", pmid)
			}
		}
	}
	if infop == nil {
		defaultMid := "1"
		if mid > 0 {
			defaultMid = fmt.Sprintf("%d", mid)
		}
		infop = g.Map{"type_mid": defaultMid}
	}

	// 加载父分类列表（对齐 PHP: type_pid=0, order by type_sort asc）
	var parent []interface{}
	if err == nil && db != nil && mid > 0 {
		records, _ := db.Model(typeTableByMid(mid)).Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
		for _, record := range records {
			parent = append(parent, g.Map{
				"type_id":   record["type_id"].String(),
				"type_name": record["type_name"].String(),
			})
		}
	}
	if parent == nil {
		parent = []interface{}{}
	}

	RenderAdminTpl(r, "admin/type/info.html", g.Map{
		"info":   info,
		"infop":  infop,
		"pid":    fmt.Sprintf("%d", pid),
		"parent": parent,
		"mid":    mid,
	})
}

// Save 保存分类（对齐 PHP Type::info POST → model('Type')->saveData）
// 支持 mid 参数强制指定分类类型，确保各模块只能添加对应分类
func (c *TypeController) Save(r *ghttp.Request) {
	id := r.Get("type_id").Int()
	mid := r.Get("mid").Int()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	// 自动生成 type_en（对齐 PHP: empty(type_en) → Pinyin::get(type_name)）
	typeEn := r.Get("type_en").String()
	if typeEn == "" {
		typeEn = typeToPinyin(r.Get("type_name").String())
	}

	// type_mid：优先使用 mid 参数（从模块菜单进入时强制指定），
	// 否则使用表单提交的 type_mid 值
	typeMid := r.Get("type_mid").Int()
	if mid > 0 {
		typeMid = mid
	}
	if typeMid <= 0 {
		typeMid = 1
	}
	tbl := typeTableByMid(typeMid)

	data := g.Map{
		"type_name":       r.Get("type_name").String(),
		"type_pid":        r.Get("type_pid").Int(),
		"type_mid":        typeMid,
		"type_status":     r.Get("type_status").Int(),
		"type_sort":       r.Get("type_sort").Int(),
		"type_en":         typeEn,
		"type_tpl":        r.Get("type_tpl").String(),
		"type_tpl_list":   r.Get("type_tpl_list").String(),
		"type_tpl_detail": r.Get("type_tpl_detail").String(),
		"type_tpl_play":   r.Get("type_tpl_play").String(),
		"type_tpl_down":   r.Get("type_tpl_down").String(),
		"type_title":      r.Get("type_title").String(),
		"type_key":        r.Get("type_key").String(),
		"type_des":        r.Get("type_des").String(),
		"type_logo":       r.Get("type_logo").String(),
		"type_pic":        r.Get("type_pic").String(),
		"type_jumpurl":    r.Get("type_jumpurl").String(),
		"type_extend":     typeBuildExtend(r),
	}

	if data["type_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "分类名称不能为空"})
		return
	}

	if id > 0 {
		_, err = db.Model(tbl).Where("type_id", id).Data(data).Update()
	} else {
		_, err = db.Model(tbl).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除分类（对齐 PHP Type::del → model('Type')->delData）
// PHP: 检查 Vod/Art 中是否有数据引用，有则拒绝删除
func (c *TypeController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Ints()
	if len(ids) == 0 {
		id := r.Get("id").Int()
		if id > 0 {
			ids = []int{id}
		}
	}
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	mid := typeMidFromRequest(r)
	if mid <= 0 {
		// 兼容旧请求：尝试在各模块表中定位
		for _, m := range []int{1, 2, 8, 9, 11, 12, 13} {
			rec, _ := db.Model(typeTableByMid(m)).Where("type_id", ids[0]).One()
			if rec != nil {
				mid = m
				break
			}
		}
	}
	if mid <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误：缺少模块类型"})
		return
	}
	tbl := typeTableByMid(mid)
	checkTable := ""
	switch mid {
	case 1:
		checkTable = cfg.Database.Prefix + "vod"
	case 2:
		checkTable = cfg.Database.Prefix + "art"
	case 8:
		checkTable = cfg.Database.Prefix + "actor"
	case 11:
		checkTable = cfg.Database.Prefix + "website"
	case 12:
		checkTable = cfg.Database.Prefix + "manga"
	case 13:
		checkTable = cfg.Database.Prefix + "drama"
	default:
		checkTable = cfg.Database.Prefix + "vod"
	}

	for _, id := range ids {
		record, _ := db.Model(tbl).Where("type_id", id).One()
		if record == nil {
			continue
		}
		typeName := record["type_name"].String()
		count, _ := db.Model(checkTable).Where("(type_id = ? OR type_id_1 = ?)", id, id).Count()
		if count > 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("删除失败：%s还有%d条数据，请先删除或转移", typeName, count)})
			return
		}
	}

	_, err = db.Model(tbl).WhereIn("type_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field 字段更新（对齐 PHP Type::field）
// PHP: 仅允许更新 type_status 字段
func (c *TypeController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()

	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	// 对齐 PHP: 仅允许 type_status 字段，值仅允许 0/1
	if col != "type_status" || (val != "0" && val != "1") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	mid := typeMidFromRequest(r)
	if mid <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误：缺少模块类型"})
		return
	}
	tbl := typeTableByMid(mid)
	idList := strings.Split(ids, ",")
	_, err = db.Model(tbl).WhereIn("type_id", idList).Data(g.Map{col: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "设置失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "设置成功"})
}

// Batch 批量编辑（对齐 PHP Type::batch）
// PHP: 遍历 ids，逐个更新 name/sort/en/tpl 字段
func (c *TypeController) Batch(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要操作的记录"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	mid := typeMidFromRequest(r)
	if mid <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误：缺少模块类型"})
		return
	}
	tbl := typeTableByMid(mid)

	for _, id := range ids {
		typeName := r.Get("type_name_" + id).String()
		if typeName == "" {
			typeName = "未知"
		}
		data := g.Map{
			"type_name":       typeName,
			"type_sort":       r.Get("type_sort_" + id).Int(),
			"type_en":         r.Get("type_en_" + id).String(),
			"type_tpl":        r.Get("type_tpl_" + id).String(),
			"type_tpl_list":   r.Get("type_tpl_list_" + id).String(),
			"type_tpl_detail": r.Get("type_tpl_detail_" + id).String(),
		}
		_, err = db.Model(tbl).Where("type_id", id).Data(data).Update()
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Move 转移分类数据（对齐 PHP Type::move → model('Type')->moveData）
// PHP: 将选定分类下的 Vod/Art 数据转移到目标分类
func (c *TypeController) Move(r *ghttp.Request) {
	ids := r.Get("ids").String()
	targetID := r.Get("val").Int()

	if ids == "" || targetID == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	mid := typeMidFromRequest(r)
	if mid <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误：缺少模块类型"})
		return
	}
	tbl := typeTableByMid(mid)

	// 获取目标分类信息
	targetRecord, _ := db.Model(tbl).Where("type_id", targetID).One()
	if targetRecord == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "目标分类不存在"})
		return
	}
	targetPid := targetRecord["type_pid"].Int()

	idList := strings.Split(ids, ",")
	for _, idStr := range idList {
		id := gconv.Int(idStr)
		if id == 0 {
			continue
		}

		// 获取源分类信息
		srcRecord, _ := db.Model(tbl).Where("type_id", id).One()
		if srcRecord == nil {
			continue
		}
		typeMid := srcRecord["type_mid"].Int()

		// 选择数据表（根据 type_mid 选择对应表）
		// type_mid: 1=视频(vod), 2=小说(art), 8=演员(actor),
		//           11=网址(website), 12=漫画(manga), 13=短剧(drama)
		var dataTable string
		switch typeMid {
		case 1:
			dataTable = cfg.Database.Prefix + "vod"
		case 2:
			dataTable = cfg.Database.Prefix + "art"
		case 8:
			dataTable = cfg.Database.Prefix + "actor"
		case 11:
			dataTable = cfg.Database.Prefix + "website"
		case 12:
			dataTable = cfg.Database.Prefix + "manga"
		case 13:
			dataTable = cfg.Database.Prefix + "drama"
		default:
			dataTable = cfg.Database.Prefix + "vod"
		}

		// 更新数据表的 type_id 和 type_id_1
		_, err := db.Model(dataTable).
			Where("(type_id = ? OR type_id_1 = ?)", id, id).
			Data(g.Map{
				"type_id":   targetID,
				"type_id_1": targetPid,
			}).
			Update()
		if err != nil {
			typeName := srcRecord["type_name"].String()
			r.Response.WriteJson(g.Map{
				"code": 0,
				"msg":  fmt.Sprintf("转移失败：%s %s", typeName, err.Error()),
			})
			return
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "转移成功"})
}

// Extend returns extend options for a selected type (used by admin vod/art/actor forms).
// Request: POST/GET id=<type_id>
// Response: {code:1,data:{class:[],area:[],lang:[],year:[],star:[],director:[],state:[],version:[]}}
func (c *TypeController) Extend(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	// Resolve module table. Admin forms post only {id}; category IDs may exist in
	// different module tables, so prefer explicit mid/tab, then referer hint, then search.
	mids := make([]int, 0, 8)
	if mid := typeMidFromRequest(r); mid > 0 {
		mids = append(mids, mid)
	}
	ref := strings.ToLower(r.Header.Get("Referer"))
	refHints := []struct {
		key string
		mid int
	}{
		{"/art/", 2}, {"/vod/", 1}, {"/drama/", 13}, {"/manga/", 12}, {"/actor/", 8}, {"/role/", 9}, {"/website/", 11},
	}
	for _, h := range refHints {
		if strings.Contains(ref, h.key) {
			exists := false
			for _, m := range mids {
				if m == h.mid {
					exists = true
					break
				}
			}
			if !exists {
				mids = append(mids, h.mid)
			}
		}
	}
	for _, m := range []int{1, 2, 13, 12, 8, 9, 11} {
		exists := false
		for _, x := range mids {
			if x == m {
				exists = true
				break
			}
		}
		if !exists {
			mids = append(mids, m)
		}
	}

	var record gdb.Record
	for _, mid := range mids {
		rec, _ := db.Model(typeTableByMid(mid)).Where("type_id", id).One()
		if rec != nil && !rec.IsEmpty() {
			record = rec
			break
		}
	}
	if record == nil || record.IsEmpty() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "分类不存在"})
		return
	}
	extend := typeParseExtend(gconv.String(record["type_extend"]))

	split := func(v interface{}) []string {
		s := strings.TrimSpace(gconv.String(v))
		if s == "" {
			return []string{}
		}
		// support comma/Chinese comma/newline
		s = strings.ReplaceAll(s, "，", ",")
		s = strings.ReplaceAll(s, "\r\n", ",")
		s = strings.ReplaceAll(s, "\n", ",")
		parts := strings.Split(s, ",")
		out := make([]string, 0, len(parts))
		seen := map[string]bool{}
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
		return out
	}

	data := g.Map{
		"class":    split(extend["class"]),
		"area":     split(extend["area"]),
		"lang":     split(extend["lang"]),
		"year":     split(extend["year"]),
		"star":     split(extend["star"]),
		"director": split(extend["director"]),
		"state":    split(extend["state"]),
		"version":  split(extend["version"]),
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}
