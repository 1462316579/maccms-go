package controller

import (
	"github.com/gogf/gf/v2/util/gconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// buildTypeItem builds a type map from a database record.
func buildTypeItem(record gdb.Record) g.Map {
	return g.Map{
		"type_id":     record["type_id"],
		"type_name":   record["type_name"],
		"type_en":     record["type_en"],
		"type_sort":   record["type_sort"],
		"type_mid":    record["type_mid"],
		"type_pid":    record["type_pid"],
		"type_status": record["type_status"],
	}
}

// ApiTypeGetList returns a category tree with child categories.
func (c *ApiController) ApiTypeGetList(r *ghttp.Request) {
	rows := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			typeMid := r.Get("type_mid").Int()
			if typeMid <= 0 {
				typeMid = r.Get("mid").Int()
			}
			mids := []int{}
			if typeMid > 0 { mids = []int{typeMid} } else { mids = []int{1,2,8,9,11,12,13} }
			for _, m := range mids {
				tableName := typeTableByMid(m)
				records, err := db.Model(tableName).Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
				if err != nil { continue }
				for _, record := range records {
					item := buildTypeItem(record)
					if gconv.Int(item["type_mid"]) <= 0 { item["type_mid"] = m }
					children, err := db.Model(tableName).Where("type_pid", record["type_id"]).OrderAsc("type_sort").OrderAsc("type_id").All()
					if err == nil {
						childList := make([]g.Map, 0, len(children))
						for _, child := range children {
							citem := buildTypeItem(child)
							if gconv.Int(citem["type_mid"]) <= 0 { citem["type_mid"] = m }
							childList = append(childList, citem)
						}
						item["child"] = childList
					}
					rows = append(rows, item)
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiTypeGetAllList returns top-level navigation categories (type_id, type_name, type_en).
func (c *ApiController) ApiTypeGetAllList(r *ghttp.Request) {
	rows := make([]g.Map, 0)

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			typeMid := r.Get("type_mid").Int(); if typeMid <= 0 { typeMid = r.Get("mid").Int() }
			mids := []int{}; if typeMid>0 { mids=[]int{typeMid} } else { mids=[]int{1,2,8,9,11,12,13} }
			for _, m := range mids {
				records, err := db.Model(typeTableByMid(m)).Fields("type_id, type_name, type_en, type_mid").Where("type_pid", 0).OrderAsc("type_sort").OrderAsc("type_id").All()
				if err != nil { continue }
				for _, record := range records {
					rows = append(rows, g.Map{"type_id": record["type_id"], "type_name": record["type_name"], "type_en": record["type_en"], "type_mid": m})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiTypeGetNavTypes returns navigation categories with optional children.
// Parameters: ids (comma separated), num, mid, parent (1=only parent).
func (c *ApiController) ApiTypeGetNavTypes(r *ghttp.Request) {
	ids := r.Get("ids").String()
	num := r.Get("num").Int()
	mid := r.Get("mid").Int()
	parent := r.Get("parent").Int()

	rows := make([]g.Map, 0)

	if utils.IsInstalled() && ids != "" {
		db, err := service.GetDB()
		if err == nil && db != nil {
			idList := strings.Split(ids, ",")
			mids := []int{}; if mid>0 { mids=[]int{mid} } else { mids=[]int{1,2,8,9,11,12,13} }
			count := 0
			for _, m := range mids {
				tableName := typeTableByMid(m)
				records, err := db.Model(tableName).WhereIn("type_id", idList).OrderAsc("type_sort").OrderAsc("type_id").All()
				if err != nil { continue }
				for _, record := range records {
					if num > 0 && count >= num { break }
					item := buildTypeItem(record)
					if gconv.Int(item["type_mid"]) <= 0 { item["type_mid"] = m }
					if parent != 1 {
						children, err := db.Model(tableName).Where("type_pid", record["type_id"]).OrderAsc("type_sort").OrderAsc("type_id").All()
						if err == nil {
							childList := make([]g.Map, 0, len(children))
							for _, child := range children { citem:=buildTypeItem(child); if gconv.Int(citem["type_mid"])<=0 { citem["type_mid"]=m }; childList = append(childList, citem) }
							item["children"] = childList
						}
					}
					rows = append(rows, item)
					count++
				}
				if num>0 && count>=num { break }
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": g.Map{
		"total": len(rows),
		"rows":  rows,
	}})
}

// ApiTypeGetTypeWithChildren returns a single category and its children.
func (c *ApiController) ApiTypeGetTypeWithChildren(r *ghttp.Request) {
	typeID := r.Get("type_id").Int()
	if typeID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	result := g.Map{
		"children": make([]g.Map, 0),
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			mid := r.Get("mid").Int(); if mid <= 0 { mid = 1 }
			tableName := typeTableByMid(mid)
			record, err := db.Model(tableName).Where("type_id", typeID).One()
			if err == nil && record != nil {
				result = buildTypeItem(record)

				children, err := db.Model(tableName).
					Where("type_pid", typeID).
					OrderAsc("type_sort").
					OrderAsc("type_id").
					All()
				if err == nil {
					childList := make([]g.Map, 0, len(children))
					for _, child := range children {
						childList = append(childList, buildTypeItem(child))
					}
					result["children"] = childList
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}
