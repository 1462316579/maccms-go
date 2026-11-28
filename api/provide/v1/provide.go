package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// ProvideListItem 采集列表项
type ProvideListItem struct {
	TypeName string `json:"type_name" dc:"分类名称"`
}

// ProvideClassItem 采集分类项
type ProvideClassItem struct {
	TypeId   int    `json:"type_id"   dc:"分类ID"`
	TypePid  int    `json:"type_pid"  dc:"父分类ID"`
	TypeName string `json:"type_name" dc:"分类名称"`
}

// ProvideInfo 采集信息
type ProvideInfo struct {
	Code      int                       `json:"code"`
	Msg       string                    `json:"msg"`
	Page      int                       `json:"page"`
	Limit     int                       `json:"limit"`
	Total     int                       `json:"total"`
	Pagecount int                       `json:"pagecount"`
	List      []map[string]interface{}  `json:"list"`
	Class     []ProvideClassItem        `json:"class"`
}

// ==================== API Definitions ====================

// VodReq 采集视频
type VodReq struct {
	g.Meta `path:"/provide/vod" method:"get" tags:"Provide" summary:"采集视频"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Rid    int    `json:"rid"   dc:"资源库ID"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	Gt     int    `json:"gt"    dc:"大于某时间"`
	Lt     int    `json:"lt"    dc:"小于某时间"`
	At     string `json:"at"    dc:"操作类型: list/detail/videolist"`
}

type VodRes struct {
	ProvideInfo
}

// ArtReq 采集小说
type ArtReq struct {
	g.Meta `path:"/provide/art" method:"get" tags:"Provide" summary:"采集小说"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	At     string `json:"at"    dc:"操作类型: list/detail"`
}

type ArtRes struct {
	ProvideInfo
}

// ActorReq 采集演员
type ActorReq struct {
	g.Meta `path:"/provide/actor" method:"get" tags:"Provide" summary:"采集演员"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	At     string `json:"at"    dc:"操作类型: list/detail"`
}

type ActorRes struct {
	ProvideInfo
}

// RoleReq 采集角色
type RoleReq struct {
	g.Meta `path:"/provide/role" method:"get" tags:"Provide" summary:"采集角色"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	At     string `json:"at"    dc:"操作类型: list/detail"`
}

type RoleRes struct {
	ProvideInfo
}

// MangaReq 采集漫画
type MangaReq struct {
	g.Meta `path:"/provide/manga" method:"get" tags:"Provide" summary:"采集漫画"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	At     string `json:"at"    dc:"操作类型: list/detail"`
}

type MangaRes struct {
	ProvideInfo
}

// WebsiteReq 采集网站
type WebsiteReq struct {
	g.Meta `path:"/provide/website" method:"get" tags:"Provide" summary:"采集网站"`
	Type   string `json:"type"  dc:"分类ID"`
	Ids    string `json:"ids"   dc:"指定ID(多个逗号分隔)"`
	Limit  int    `json:"limit" dc:"每页数量(默认20,最大100)"`
	Page   int    `json:"page"  dc:"页码(默认1)"`
	At     string `json:"at"    dc:"操作类型: list/detail"`
}

type WebsiteRes struct {
	ProvideInfo
}
