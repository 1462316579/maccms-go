package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// TypeItem 分类项
type TypeItem struct {
	TypeId     int        `json:"type_id"     dc:"分类ID"`
	TypeName   string     `json:"type_name"   dc:"分类名称"`
	TypeEn     string     `json:"type_en"     dc:"分类英文名"`
	TypeSort   int        `json:"type_sort"   dc:"排序"`
	TypeMid    int        `json:"type_mid"    dc:"模块ID"`
	TypePid    int        `json:"type_pid"    dc:"父分类ID"`
	TypeStatus int        `json:"type_status" dc:"状态"`
	Child      []TypeItem `json:"child"       dc:"子分类"`
}

// TypeRowsInfo 分类列表信息
type TypeRowsInfo struct {
	Total int       `json:"total"`
	Rows  []TypeItem `json:"rows"`
}

// TypeSimpleItem 简单分类项
type TypeSimpleItem struct {
	TypeId   int    `json:"type_id"   dc:"分类ID"`
	TypeName string `json:"type_name" dc:"分类名称"`
	TypeEn   string `json:"type_en"   dc:"分类英文名"`
}

// TypeSimpleRowsInfo 简单分类列表信息
type TypeSimpleRowsInfo struct {
	Total int             `json:"total"`
	Rows  []TypeSimpleItem `json:"rows"`
}

// TypeWithChildrenInfo 分类及子分类信息
type TypeWithChildrenInfo struct {
	TypeItem
	Children []TypeItem `json:"children" dc:"子分类列表"`
}

// ==================== API Definitions ====================

// GetListReq 分类列表
type GetListReq struct {
	g.Meta  `path:"/type/get_list" method:"get" tags:"Type" summary:"分类列表"`
	TypeMid int    `json:"type_mid" dc:"模块ID"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info TypeRowsInfo  `json:"info"`
}

// GetAllListReq 全部分类
type GetAllListReq struct {
	g.Meta `path:"/type/get_all_list" method:"get" tags:"Type" summary:"全部分类"`
}

type GetAllListRes struct {
	Code int                  `json:"code"`
	Msg  string               `json:"msg"`
	Info TypeSimpleRowsInfo   `json:"info"`
}

// GetNavTypesReq 导航分类
type GetNavTypesReq struct {
	g.Meta `path:"/type/get_nav_types" method:"get" tags:"Type" summary:"导航分类"`
}

type GetNavTypesRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Info TypeRowsInfo `json:"info"`
}

// GetTypeWithChildrenReq 分类及子分类
type GetTypeWithChildrenReq struct {
	g.Meta `path:"/type/get_type_with_children" method:"get" tags:"Type" summary:"分类及子分类"`
	TypeId int `json:"type_id" v:"required" dc:"分类ID"`
}

type GetTypeWithChildrenRes struct {
	Code int                   `json:"code"`
	Msg  string                `json:"msg"`
	Info TypeWithChildrenInfo  `json:"info"`
}
