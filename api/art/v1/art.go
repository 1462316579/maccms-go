package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// ArtItem 小说列表项
type ArtItem struct {
	ArtId      int64  `json:"art_id"      dc:"小说ID"`
	ArtName    string `json:"art_name"    dc:"小说名称"`
	ArtSub     string `json:"art_sub"     dc:"副标题"`
	ArtEn      string `json:"art_en"      dc:"英文名"`
	ArtPic     string `json:"art_pic"     dc:"封面图"`
	ArtBlurb   string `json:"art_blurb"   dc:"简介"`
	ArtTime    string `json:"art_time"    dc:"更新时间"`
	ArtHits    int64  `json:"art_hits"    dc:"总点击"`
	ArtPoints  int64  `json:"art_points"  dc:"积分"`
	ArtRemarks string `json:"art_remarks" dc:"备注"`
	ArtAuthor  string `json:"art_author"  dc:"作者"`
	TypeId     int    `json:"type_id"     dc:"分类ID"`
}

// ArtListInfo 小说列表信息
type ArtListInfo struct {
	Offset int       `json:"offset"`
	Limit  int       `json:"limit"`
	Total  int       `json:"total"`
	Rows   []ArtItem `json:"rows"`
}

// ArtRowsInfo 小说行列表信息
type ArtRowsInfo struct {
	Total int       `json:"total"`
	Rows  []ArtItem `json:"rows"`
}

// ArtSuggestInfo 小说搜索建议信息
type ArtSuggestInfo struct {
	Total int       `json:"total"`
	Rows  []ArtItem `json:"rows"`
}

// ArtDiggData 顶踩数据
type ArtDiggData struct {
	Up   int `json:"up"`
	Down int `json:"down"`
}

// ArtHitsData 点击数据
type ArtHitsData struct {
	Hits      int `json:"hits"`
	HitsDay   int `json:"hits_day"`
	HitsWeek  int `json:"hits_week"`
	HitsMonth int `json:"hits_month"`
}

// ArtScoreData 评分数据
type ArtScoreData struct {
	Score    float64 `json:"score"`
	ScoreNum int     `json:"score_num"`
	ScoreAll int     `json:"score_all"`
}

// ==================== API Definitions ====================

// GetListReq 小说列表
type GetListReq struct {
	g.Meta  `path:"/art/get_list" method:"get" tags:"Art" summary:"小说列表"`
	Offset  int    `json:"offset"   dc:"偏移量"`
	Limit   int    `json:"limit"    dc:"每页数量(最大100)"`
	TypeId  int    `json:"type_id"  dc:"分类ID"`
	ArtName string `json:"art_name" dc:"小说名称(模糊搜索)"`
	Orderby string `json:"orderby"  dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Info ArtListInfo `json:"info"`
}

// GetDetailReq 小说详情
type GetDetailReq struct {
	g.Meta `path:"/art/get_detail" method:"get" tags:"Art" summary:"小说详情"`
	ArtId  int `json:"art_id" dc:"小说ID"`
	Id     int `json:"id"     dc:"小说ID(兼容字段)"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetHotReq 热门小说
type GetHotReq struct {
	g.Meta `path:"/art/get_hot" method:"get" tags:"Art" summary:"热门小说"`
	Num    int    `json:"num"     dc:"数量(默认6)"`
	TypeId int    `json:"type_id" dc:"分类ID"`
	Start  int    `json:"start"   dc:"起始位置"`
	Level  string `json:"level"   dc:"推荐级别"`
	By     string `json:"by"      dc:"排序字段: hits/hits_day/hits_week/hits_month/time"`
}

type GetHotRes struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Info ArtRowsInfo `json:"info"`
}

// GetLatestReq 最新小说
type GetLatestReq struct {
	g.Meta `path:"/art/get_latest" method:"get" tags:"Art" summary:"最新小说"`
	Num    int `json:"num"     dc:"数量(默认24)"`
	TypeId int `json:"type_id" dc:"分类ID"`
	Start  int `json:"start"   dc:"起始位置"`
}

type GetLatestRes struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Info ArtRowsInfo `json:"info"`
}

// SuggestReq 搜索建议
type SuggestReq struct {
	g.Meta `path:"/art/suggest" method:"get" tags:"Art" summary:"小说搜索建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大50)"`
}

type SuggestRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Info ArtSuggestInfo  `json:"info"`
}

// DiggReq 顶/踩
type DiggReq struct {
	g.Meta `path:"/art/digg" method:"get,post" tags:"Art" summary:"顶/踩"`
	Id     int    `json:"id"   v:"required" dc:"小说ID"`
	Type   string `json:"type"              dc:"操作类型: up/down"`
}

type DiggRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Data ArtDiggData  `json:"data"`
}

// UpdateHitsReq 更新点击
type UpdateHitsReq struct {
	g.Meta `path:"/art/update_hits" method:"get,post" tags:"Art" summary:"更新点击"`
	Id     int    `json:"id"   v:"required" dc:"小说ID"`
	Type   string `json:"type"              dc:"操作类型: update(更新点击)"`
}

type UpdateHitsRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Data ArtHitsData  `json:"data"`
}

// UpdateScoreReq 更新评分
type UpdateScoreReq struct {
	g.Meta `path:"/art/update_score" method:"get,post" tags:"Art" summary:"更新评分"`
	Id    int `json:"id"    v:"required"         dc:"小说ID"`
	Score int `json:"score" v:"required|min:1|max:10" dc:"评分(1-10)"`
}

type UpdateScoreRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Data ArtScoreData  `json:"data"`
}
