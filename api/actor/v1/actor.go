package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// ActorItem 演员列表项
type ActorItem struct {
	ActorId       int64  `json:"actor_id"       dc:"演员ID"`
	ActorName     string `json:"actor_name"     dc:"演员名称"`
	ActorEn       string `json:"actor_en"       dc:"演员英文名"`
	ActorSub      string `json:"actor_sub"      dc:"副标题"`
	ActorPic      string `json:"actor_pic"      dc:"封面图"`
	ActorSex      string `json:"actor_sex"      dc:"性别"`
	ActorBlood    string `json:"actor_blood"    dc:"血型"`
	ActorStarsign string `json:"actor_starsign" dc:"星座"`
	ActorBirthday string `json:"actor_birthday" dc:"生日"`
	ActorArea     string `json:"actor_area"     dc:"地区"`
	ActorLevel    string `json:"actor_level"    dc:"推荐级别"`
	ActorBlurb    string `json:"actor_blurb"    dc:"简介"`
	ActorRemarks  string `json:"actor_remarks"  dc:"备注"`
	ActorHits     int64  `json:"actor_hits"     dc:"点击量"`
	ActorTime     string `json:"actor_time"     dc:"更新时间"`
	TypeId        int    `json:"type_id"        dc:"分类ID"`
}

// ActorListInfo 演员列表信息
type ActorListInfo struct {
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
	Total  int         `json:"total"`
	Rows   []ActorItem `json:"rows"`
}

// ActorRowsInfo 演员行列表信息
type ActorRowsInfo struct {
	Total int         `json:"total"`
	Rows  []ActorItem `json:"rows"`
}

// ActorSuggestInfo 演员建议信息
type ActorSuggestInfo struct {
	Total int         `json:"total"`
	Rows  []ActorItem `json:"rows"`
}

// ==================== API Definitions ====================

// GetListReq 演员列表
type GetListReq struct {
	g.Meta  `path:"/actor/get_list" method:"get" tags:"Actor" summary:"演员列表"`
	Offset  int    `json:"offset"  dc:"偏移量"`
	Limit   int    `json:"limit"   dc:"每页数量(最大100)"`
	Name    string `json:"name"    dc:"演员名称(模糊搜索)"`
	Orderby string `json:"orderby" dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info ActorListInfo `json:"info"`
}

// GetDetailReq 演员详情
type GetDetailReq struct {
	g.Meta `path:"/actor/get_detail" method:"get" tags:"Actor" summary:"演员详情"`
	Id     int `json:"id" v:"required" dc:"演员ID"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetRecommendReq 推荐演员
type GetRecommendReq struct {
	g.Meta `path:"/actor/get_recommend" method:"get" tags:"Actor" summary:"推荐演员"`
	Num    int `json:"num" dc:"数量(默认6,最大20)"`
}

type GetRecommendRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info ActorRowsInfo `json:"info"`
}

// SuggestReq 演员建议
type SuggestReq struct {
	g.Meta `path:"/actor/suggest" method:"get" tags:"Actor" summary:"演员建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大20)"`
}

type SuggestRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info ActorSuggestInfo `json:"info"`
}
