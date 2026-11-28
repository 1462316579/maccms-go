package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// RecommendItem 推荐列表项
type RecommendItem struct {
	VodId      int64  `json:"vod_id"      dc:"视频ID"`
	VodName    string `json:"vod_name"    dc:"视频名称"`
	VodSub     string `json:"vod_sub"     dc:"副标题"`
	VodPic     string `json:"vod_pic"     dc:"封面图"`
	VodRemarks string `json:"vod_remarks" dc:"备注"`
	VodScore   string `json:"vod_score"   dc:"评分"`
	VodYear    string `json:"vod_year"    dc:"年份"`
	VodArea    string `json:"vod_area"    dc:"地区"`
	TypeId     int    `json:"type_id"     dc:"分类ID"`
	VodTime    string `json:"vod_time"    dc:"更新时间"`
}

// RecommendListInfo 推荐列表信息
type RecommendListInfo struct {
	Total int             `json:"total"`
	Rows  []RecommendItem `json:"rows"`
}

// ==================== API Definitions ====================

// ListReq 推荐列表
type ListReq struct {
	g.Meta `path:"/recommend/list" method:"get" tags:"Recommend" summary:"推荐列表"`
	Type   string `json:"type" dc:"推荐类型"`
	Num    int    `json:"num"  dc:"数量(默认10,最大30)"`
	Page   int    `json:"page" dc:"页码"`
	Limit  int    `json:"limit" dc:"每页数量"`
}

type ListRes struct {
	Code int                `json:"code"`
	Msg  string             `json:"msg"`
	Info RecommendListInfo  `json:"info"`
}
