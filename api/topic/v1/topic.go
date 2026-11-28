package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// TopicItem 话题列表项
type TopicItem struct {
	TopicId      int64  `json:"topic_id"      dc:"话题ID"`
	TopicName    string `json:"topic_name"    dc:"话题名称"`
	TopicEn      string `json:"topic_en"      dc:"话题英文名"`
	TopicSub     string `json:"topic_sub"     dc:"副标题"`
	TopicPic     string `json:"topic_pic"     dc:"封面图"`
	TopicBlurb   string `json:"topic_blurb"   dc:"简介"`
	TopicContent string `json:"topic_content" dc:"内容"`
	TopicTime    string `json:"topic_time"    dc:"更新时间"`
	TopicHits    int64  `json:"topic_hits"    dc:"点击量"`
	TopicUp      int    `json:"topic_up"      dc:"顶"`
	TopicDown    int    `json:"topic_down"    dc:"踩"`
	TypeId       int    `json:"type_id"       dc:"分类ID"`
}

// TopicListInfo 话题列表信息
type TopicListInfo struct {
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
	Total  int         `json:"total"`
	Rows   []TopicItem `json:"rows"`
}

// TopicRowsInfo 话题行列表信息
type TopicRowsInfo struct {
	Total int         `json:"total"`
	Rows  []TopicItem `json:"rows"`
}

// TopicSuggestInfo 话题建议信息
type TopicSuggestInfo struct {
	Total int         `json:"total"`
	Rows  []TopicItem `json:"rows"`
}

// ==================== API Definitions ====================

// GetListReq 话题列表
type GetListReq struct {
	g.Meta `path:"/topic/get_list" method:"get" tags:"Topic" summary:"话题列表"`
	Page   int `json:"page"  dc:"页码"`
	Limit  int `json:"limit" dc:"每页数量"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info TopicListInfo `json:"info"`
}

// GetDetailReq 话题详情
type GetDetailReq struct {
	g.Meta `path:"/topic/get_detail" method:"get" tags:"Topic" summary:"话题详情"`
	Id     int `json:"id" v:"required" dc:"话题ID"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetRecommendReq 推荐话题
type GetRecommendReq struct {
	g.Meta `path:"/topic/get_recommend" method:"get" tags:"Topic" summary:"推荐话题"`
	Num    int `json:"num" dc:"数量(默认5,最大20)"`
}

type GetRecommendRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info TopicRowsInfo `json:"info"`
}

// SuggestReq 话题建议
type SuggestReq struct {
	g.Meta `path:"/topic/suggest" method:"get" tags:"Topic" summary:"话题建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大20)"`
}

type SuggestRes struct {
	Code int               `json:"code"`
	Msg  string            `json:"msg"`
	Info TopicSuggestInfo  `json:"info"`
}
