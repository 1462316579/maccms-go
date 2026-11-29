package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// VodItem 视频列表项
type VodItem struct {
	VodId        int64  `json:"vod_id"              dc:"视频ID"`
	VodName      string `json:"vod_name"            dc:"视频名称"`
	VodSub       string `json:"vod_sub"             dc:"副标题"`
	VodEn        string `json:"vod_en"              dc:"英文名"`
	VodPic       string `json:"vod_pic"             dc:"封面图"`
	VodActor     string `json:"vod_actor"           dc:"演员"`
	VodHits      int64  `json:"vod_hits"            dc:"总点击"`
	VodHitsDay   int64  `json:"vod_hits_day"        dc:"日点击"`
	VodHitsWeek  int64  `json:"vod_hits_week"       dc:"周点击"`
	VodHitsMonth int64  `json:"vod_hits_month"      dc:"月点击"`
	VodTime      string `json:"vod_time"            dc:"更新时间"`
	VodRemarks   string `json:"vod_remarks"         dc:"备注"`
	VodScore     string `json:"vod_score"           dc:"评分"`
	VodScoreAll  int    `json:"vod_score_all"       dc:"评分总分"`
	VodScoreNum  int    `json:"vod_score_num"       dc:"评分人数"`
	VodArea      string `json:"vod_area"            dc:"地区"`
	VodYear      string `json:"vod_year"            dc:"年份"`
	VodClass     string `json:"vod_class"           dc:"分类标签"`
	VodLang      string `json:"vod_lang"            dc:"语言"`
	VodState     string `json:"vod_state"           dc:"状态"`
	VodBlurb     string `json:"vod_blurb"           dc:"简介"`
	VodIsend     int    `json:"vod_isend"           dc:"是否完结"`
	TypeId       int    `json:"type_id"             dc:"分类ID"`
	TypeId1      int    `json:"type_id_1"           dc:"父分类ID"`
}

// PlayEpisode 播放剧集
type PlayEpisode struct {
	Name string `json:"name" dc:"剧集名称"`
	URL  string `json:"url"  dc:"剧集地址"`
}

// PlaySource 播放源
type PlaySource struct {
	From     string        `json:"from"     dc:"播放源标识"`
	URL      string        `json:"url"      dc:"原始URL"`
	Episodes []PlayEpisode `json:"episodes" dc:"剧集列表"`
}

// ==================== API Definitions ====================

// GetListReq 获取视频列表
type GetListReq struct {
	g.Meta    `path:"/vod/get_list" method:"get" tags:"Vod" summary:"获取视频列表"`
	Offset    int    `json:"offset"      dc:"偏移量"`
	Limit     int    `json:"limit"       dc:"每页数量(最大100)"`
	TypeId    int    `json:"type_id"     dc:"分类ID"`
	VodName   string `json:"vod_name"    dc:"视频名称(模糊搜索)"`
	VodArea   string `json:"vod_area"    dc:"地区"`
	VodYear   string `json:"vod_year"    dc:"年份"`
	VodLang   string `json:"vod_lang"    dc:"语言"`
	VodClass  string `json:"vod_class"   dc:"分类标签(模糊搜索)"`
	VodActor  string `json:"vod_actor"   dc:"演员(模糊搜索)"`
	VodLevel  string `json:"vod_level"   dc:"推荐级别(逗号分隔)"`
	VodState  string `json:"vod_state"   dc:"状态"`
	VodIsend  int    `json:"vod_isend"   dc:"是否完结"`
	VodTag    string `json:"vod_tag"     dc:"标签"`
	VodLetter string `json:"vod_letter"  dc:"首字母"`
	Orderby   string `json:"orderby"     dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Info ListInfo `json:"info"`
}

type ListInfo struct {
	Offset int       `json:"offset"`
	Limit  int       `json:"limit"`
	Total  int       `json:"total"`
	Rows   []VodItem `json:"rows"`
}

// GetDetailReq 获取视频详情
type GetDetailReq struct {
	g.Meta `path:"/vod/get_detail" method:"get" tags:"Vod" summary:"获取视频详情"`
	VodId  int `json:"vod_id" dc:"视频ID"`
	Id     int `json:"id"     dc:"视频ID(兼容字段)"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetBannerReq 获取轮播视频
type GetBannerReq struct {
	g.Meta `path:"/vod/get_banner" method:"get" tags:"Vod" summary:"获取轮播视频"`
	Num    int    `json:"num"   dc:"数量(默认5)"`
	Start  int    `json:"start" dc:"起始位置"`
	Level  string `json:"level" dc:"推荐级别(默认9)"`
}

type GetBannerRes struct {
	Code int        `json:"code"`
	Msg  string     `json:"msg"`
	Info BannerInfo `json:"info"`
}

type BannerInfo struct {
	Total int       `json:"total"`
	Rows  []VodItem `json:"rows"`
}

// GetHotReq 获取热门视频
type GetHotReq struct {
	g.Meta `path:"/vod/get_hot" method:"get" tags:"Vod" summary:"获取热门视频"`
	Num    int    `json:"num"     dc:"数量(默认6)"`
	TypeId int    `json:"type_id" dc:"分类ID"`
	Start  int    `json:"start"   dc:"起始位置"`
	Level  string `json:"level"   dc:"推荐级别"`
	By     string `json:"by"      dc:"排序字段: hits/hits_day/hits_week/hits_month/score/time"`
}

type GetHotRes struct {
	Code int     `json:"code"`
	Msg  string  `json:"msg"`
	Info HotInfo `json:"info"`
}

type HotInfo struct {
	Total int       `json:"total"`
	Rows  []VodItem `json:"rows"`
}

// GetRankReq 获取排行视频
type GetRankReq struct {
	g.Meta `path:"/vod/get_rank" method:"get" tags:"Vod" summary:"获取排行视频"`
	Num    int    `json:"num"     dc:"数量(默认10)"`
	TypeId int    `json:"type_id" dc:"分类ID"`
	Start  int    `json:"start"   dc:"起始位置"`
	By     string `json:"by"      dc:"排序字段"`
}

type GetRankRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Info RankInfo `json:"info"`
}

type RankInfo struct {
	Total int       `json:"total"`
	Rows  []VodItem `json:"rows"`
}

// GetLatestByTypeReq 获取分类最新视频
type GetLatestByTypeReq struct {
	g.Meta `path:"/vod/get_latest_by_type" method:"get" tags:"Vod" summary:"获取分类最新视频"`
	TypeId int `json:"type_id" v:"required" dc:"分类ID"`
	Num    int `json:"num"                dc:"数量(默认24)"`
	Start  int `json:"start"              dc:"起始位置"`
}

type GetLatestByTypeRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info LatestByTypeInfo `json:"info"`
}

type LatestByTypeInfo struct {
	Total         int       `json:"total"`
	TodayNewCount int       `json:"today_new_count"`
	Rows          []VodItem `json:"rows"`
}

// UpdateHitsReq 更新点击量
type UpdateHitsReq struct {
	g.Meta `path:"/vod/update_hits" method:"get,post" tags:"Vod" summary:"更新点击量"`
	Id     int    `json:"id"   v:"required" dc:"视频ID"`
	Type   string `json:"type"              dc:"操作类型: update(更新点击)"`
}

type UpdateHitsRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Data HitsData `json:"data"`
}

type HitsData struct {
	Hits      int `json:"hits"`
	HitsDay   int `json:"hits_day"`
	HitsWeek  int `json:"hits_week"`
	HitsMonth int `json:"hits_month"`
}

// DiggReq 顶/踩
type DiggReq struct {
	g.Meta `path:"/vod/digg" method:"get,post" tags:"Vod" summary:"顶/踩"`
	Id     int    `json:"id"   v:"required" dc:"视频ID"`
	Type   string `json:"type"              dc:"操作类型: up/down"`
}

type DiggRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Data DiggData `json:"data"`
}

type DiggData struct {
	Up   int `json:"up"`
	Down int `json:"down"`
}

// UpdateScoreReq 更新评分
type UpdateScoreReq struct {
	g.Meta `path:"/vod/update_score" method:"get,post" tags:"Vod" summary:"更新评分"`
	Id     int `json:"id"    v:"required" dc:"视频ID"`
	Score  int `json:"score" v:"required|min:1|max:10" dc:"评分(1-10)"`
}

type UpdateScoreRes struct {
	Code int       `json:"code"`
	Msg  string    `json:"msg"`
	Data ScoreData `json:"data"`
}

type ScoreData struct {
	Score    float64 `json:"score"`
	ScoreNum int     `json:"score_num"`
	ScoreAll int     `json:"score_all"`
}

// SuggestReq 搜索建议
type SuggestReq struct {
	g.Meta `path:"/vod/suggest" method:"get" tags:"Vod" summary:"视频搜索建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大50)"`
}

type SuggestRes struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Info SuggestInfo `json:"info"`
}

type SuggestInfo struct {
	Total int       `json:"total"`
	Rows  []VodItem `json:"rows"`
}

// GetPlayInfoReq 获取播放信息
type GetPlayInfoReq struct {
	g.Meta `path:"/vod/get_play_info" method:"get" tags:"Vod" summary:"获取播放信息"`
	Id     int `json:"id"  v:"required" dc:"视频ID"`
	Sid    int `json:"sid"             dc:"播放源序号(默认1)"`
	Nid    int `json:"nid"             dc:"剧集序号(默认1)"`
}

type GetPlayInfoRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Info PlayInfoData `json:"info"`
}

type PlayInfoData struct {
	PlayList    []PlaySource `json:"play_list"`
	CurrentSid  int          `json:"current_sid"`
	CurrentNid  int          `json:"current_nid"`
	CurrentURL  string       `json:"current_url"`
	CurrentName string       `json:"current_name"`
}

// GetDownInfoReq 获取下载信息
type GetDownInfoReq struct {
	g.Meta `path:"/vod/get_down_info" method:"get" tags:"Vod" summary:"获取下载信息"`
	Id     int `json:"id"  v:"required" dc:"视频ID"`
	Sid    int `json:"sid"             dc:"下载源序号(默认1)"`
	Nid    int `json:"nid"             dc:"剧集序号(默认1)"`
}

type GetDownInfoRes struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Info DownInfoData `json:"info"`
}

type DownInfoData struct {
	DownList    []PlaySource `json:"down_list"`
	CurrentSid  int          `json:"current_sid"`
	CurrentNid  int          `json:"current_nid"`
	CurrentURL  string       `json:"current_url"`
	CurrentName string       `json:"current_name"`
}

// GetYearReq 获取年份列表
type GetYearReq struct {
	g.Meta  `path:"/vod/get_year" method:"get" tags:"Vod" summary:"获取年份列表"`
	TypeId1 int `json:"type_id_1" dc:"父分类ID"`
}

type GetYearRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Info YearInfo `json:"info"`
}

type YearInfo struct {
	Total int      `json:"total"`
	Rows  []string `json:"rows"`
}

// GetClassReq 获取分类标签列表
type GetClassReq struct {
	g.Meta  `path:"/vod/get_class" method:"get" tags:"Vod" summary:"获取分类标签列表"`
	TypeId1 int `json:"type_id_1" dc:"父分类ID"`
}

type GetClassRes struct {
	Code int       `json:"code"`
	Msg  string    `json:"msg"`
	Info ClassInfo `json:"info"`
}

type ClassInfo struct {
	Total int      `json:"total"`
	Rows  []string `json:"rows"`
}

// GetAreaReq 获取地区列表
type GetAreaReq struct {
	g.Meta  `path:"/vod/get_area" method:"get" tags:"Vod" summary:"获取地区列表"`
	TypeId1 int `json:"type_id_1" dc:"父分类ID"`
}

type GetAreaRes struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Info AreaInfo `json:"info"`
}

type AreaInfo struct {
	Total int      `json:"total"`
	Rows  []string `json:"rows"`
}
