package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// RoleItem 角色列表项
type RoleItem struct {
	RoleId      int64  `json:"role_id"      dc:"角色ID"`
	RoleName    string `json:"role_name"    dc:"角色名称"`
	RoleEn      string `json:"role_en"      dc:"角色英文名"`
	RoleActor   string `json:"role_actor"   dc:"扮演演员"`
	RoleRid     int    `json:"role_rid"     dc:"关联视频ID"`
	RolePic     string `json:"role_pic"     dc:"封面图"`
	RoleContent string `json:"role_content" dc:"角色内容"`
	RoleRemarks string `json:"role_remarks" dc:"备注"`
	RoleHits    int64  `json:"role_hits"    dc:"点击量"`
	RoleTime    string `json:"role_time"    dc:"更新时间"`
	TypeId      int    `json:"type_id"      dc:"分类ID"`
}

// RoleListInfo 角色列表信息
type RoleListInfo struct {
	Offset int        `json:"offset"`
	Limit  int        `json:"limit"`
	Total  int        `json:"total"`
	Rows   []RoleItem `json:"rows"`
}

// RoleRowsInfo 角色行列表信息
type RoleRowsInfo struct {
	Total int        `json:"total"`
	Rows  []RoleItem `json:"rows"`
}

// RoleSuggestInfo 角色建议信息
type RoleSuggestInfo struct {
	Total int        `json:"total"`
	Rows  []RoleItem `json:"rows"`
}

// ==================== API Definitions ====================

// GetListReq 角色列表
type GetListReq struct {
	g.Meta  `path:"/role/get_list" method:"get" tags:"Role" summary:"角色列表"`
	Offset  int    `json:"offset"  dc:"偏移量"`
	Limit   int    `json:"limit"   dc:"每页数量(最大100)"`
	Name    string `json:"name"    dc:"角色名称(模糊搜索)"`
	Orderby string `json:"orderby" dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Info RoleListInfo `json:"info"`
}

// GetDetailReq 角色详情
type GetDetailReq struct {
	g.Meta `path:"/role/get_detail" method:"get" tags:"Role" summary:"角色详情"`
	Id     int `json:"id" v:"required" dc:"角色ID"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetRecommendReq 推荐角色
type GetRecommendReq struct {
	g.Meta `path:"/role/get_recommend" method:"get" tags:"Role" summary:"推荐角色"`
	Num    int `json:"num" dc:"数量(默认6,最大20)"`
}

type GetRecommendRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Info RoleRowsInfo `json:"info"`
}

// SuggestReq 角色建议
type SuggestReq struct {
	g.Meta `path:"/role/suggest" method:"get" tags:"Role" summary:"角色建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大20)"`
}

type SuggestRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Info RoleSuggestInfo `json:"info"`
}
