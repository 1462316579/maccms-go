package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// SearchModuleResult 搜索模块结果
type SearchModuleResult struct {
	Total int                    `json:"total"`
	List  []map[string]interface{} `json:"list"`
}

// SearchIndexInfo 搜索信息
type SearchIndexInfo struct {
	Wd     string             `json:"wd"`
	Module string             `json:"module"`
	Page   int                `json:"page"`
	Limit  int                `json:"limit"`
	Vod    SearchModuleResult `json:"vod"`
	Art    SearchModuleResult `json:"art"`
}

// SearchSuggestItem 搜索建议项
type SearchSuggestItem struct {
	Id         int64  `json:"id"          dc:"ID"`
	Name       string `json:"name"        dc:"名称"`
	Pic        string `json:"pic"         dc:"图片"`
	Link       string `json:"link"        dc:"链接"`
	Module     string `json:"module"      dc:"模块标识"`
	ModuleName string `json:"module_name" dc:"模块名称"`
}

// SearchSuggestInfo 搜索建议信息
type SearchSuggestInfo struct {
	Wd    string               `json:"wd"`
	Total int                  `json:"total"`
	List  []SearchSuggestItem  `json:"list"`
}

// ==================== API Definitions ====================

// IndexReq 搜索
type IndexReq struct {
	g.Meta `path:"/search/index" method:"get" tags:"Search" summary:"搜索"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Page   int    `json:"page"               dc:"页码(默认1)"`
	Limit  int    `json:"limit"              dc:"每页数量(默认10,最大50)"`
	Type   string `json:"type"               dc:"搜索类型: all/vod/art"`
}

type IndexRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info SearchIndexInfo  `json:"info"`
}

// SuggestReq 搜索建议
type SuggestReq struct {
	g.Meta `path:"/search/suggest" method:"get" tags:"Search" summary:"搜索建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认5,最大10)"`
}

type SuggestRes struct {
	Code int                `json:"code"`
	Msg  string             `json:"msg"`
	Info SearchSuggestInfo  `json:"info"`
}
