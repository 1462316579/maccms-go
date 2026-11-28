package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// WebsiteItem 网站列表项
type WebsiteItem struct {
	WebsiteId      int64  `json:"website_id"      dc:"网站ID"`
	WebsiteName    string `json:"website_name"    dc:"网站名称"`
	WebsiteEn      string `json:"website_en"      dc:"网站英文名"`
	WebsiteSub     string `json:"website_sub"     dc:"副标题"`
	WebsitePic     string `json:"website_pic"     dc:"封面图"`
	WebsiteUrl     string `json:"website_url"     dc:"网址"`
	WebsiteRemarks string `json:"website_remarks" dc:"备注"`
	WebsiteScore   string `json:"website_score"   dc:"评分"`
	WebsiteYear    string `json:"website_year"    dc:"年份"`
	WebsiteArea    string `json:"website_area"    dc:"地区"`
	WebsiteClass   string `json:"website_class"   dc:"分类标签"`
	WebsiteLang    string `json:"website_lang"    dc:"语言"`
	WebsiteState   string `json:"website_state"   dc:"状态"`
	WebsiteBlurb   string `json:"website_blurb"   dc:"简介"`
	WebsiteHits    int64  `json:"website_hits"    dc:"点击量"`
	WebsiteTime    string `json:"website_time"    dc:"更新时间"`
	TypeId         int    `json:"type_id"         dc:"分类ID"`
	TypeId1        int    `json:"type_id_1"       dc:"父分类ID"`
}

// WebsiteListInfo 网站列表信息
type WebsiteListInfo struct {
	Offset int            `json:"offset"`
	Limit  int            `json:"limit"`
	Total  int            `json:"total"`
	Rows   []WebsiteItem  `json:"rows"`
}

// WebsiteSuggestInfo 网站建议信息
type WebsiteSuggestInfo struct {
	Total int            `json:"total"`
	Rows  []WebsiteItem  `json:"rows"`
}

// ==================== API Definitions ====================

// GetListReq 网站列表
type GetListReq struct {
	g.Meta  `path:"/website/get_list" method:"get" tags:"Website" summary:"网站列表"`
	Offset  int    `json:"offset"  dc:"偏移量"`
	Limit   int    `json:"limit"   dc:"每页数量(最大100)"`
	Name    string `json:"name"    dc:"网站名称(模糊搜索)"`
	Orderby string `json:"orderby" dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info WebsiteListInfo  `json:"info"`
}

// GetDetailReq 网站详情
type GetDetailReq struct {
	g.Meta `path:"/website/get_detail" method:"get" tags:"Website" summary:"网站详情"`
	Id     int `json:"id" v:"required" dc:"网站ID"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// SuggestReq 网站建议
type SuggestReq struct {
	g.Meta `path:"/website/suggest" method:"get" tags:"Website" summary:"网站建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大20)"`
}

type SuggestRes struct {
	Code int                 `json:"code"`
	Msg  string              `json:"msg"`
	Info WebsiteSuggestInfo  `json:"info"`
}
