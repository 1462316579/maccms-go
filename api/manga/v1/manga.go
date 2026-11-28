package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// MangaItem 漫画列表项
type MangaItem struct {
	MangaId       int64  `json:"manga_id"       dc:"漫画ID"`
	MangaName     string `json:"manga_name"     dc:"漫画名称"`
	MangaEn       string `json:"manga_en"       dc:"漫画英文名"`
	MangaSub      string `json:"manga_sub"      dc:"副标题"`
	MangaPic      string `json:"manga_pic"      dc:"封面图"`
	MangaActor    string `json:"manga_actor"    dc:"演员"`
	MangaDirector string `json:"manga_director" dc:"导演"`
	MangaRemarks  string `json:"manga_remarks"  dc:"备注"`
	MangaScore    string `json:"manga_score"    dc:"评分"`
	MangaYear     string `json:"manga_year"     dc:"年份"`
	MangaArea     string `json:"manga_area"     dc:"地区"`
	MangaClass    string `json:"manga_class"    dc:"分类标签"`
	MangaLang     string `json:"manga_lang"     dc:"语言"`
	MangaState    string `json:"manga_state"    dc:"状态"`
	MangaBlurb    string `json:"manga_blurb"    dc:"简介"`
	MangaHits     int64  `json:"manga_hits"     dc:"总点击"`
	MangaTime     string `json:"manga_time"     dc:"更新时间"`
	MangaIsend    int    `json:"manga_isend"    dc:"是否完结"`
	TypeId        int    `json:"type_id"        dc:"分类ID"`
	TypeId1       int    `json:"type_id_1"      dc:"父分类ID"`
}

// MangaListInfo 漫画列表信息
type MangaListInfo struct {
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
	Total  int         `json:"total"`
	Rows   []MangaItem `json:"rows"`
}

// MangaRowsInfo 漫画行列表信息
type MangaRowsInfo struct {
	Total int         `json:"total"`
	Rows  []MangaItem `json:"rows"`
}

// MangaSuggestInfo 漫画建议信息
type MangaSuggestInfo struct {
	Total int         `json:"total"`
	Rows  []MangaItem `json:"rows"`
}

// MangaChapterInfo 漫画章节信息
type MangaChapterInfo struct {
	MangaId     int64    `json:"manga_id"     dc:"漫画ID"`
	MangaName   string   `json:"manga_name"   dc:"漫画名称"`
	Sid         int      `json:"sid"          dc:"章节源序号"`
	Nid         int      `json:"nid"          dc:"集序号"`
	ChapterName string   `json:"chapter_name" dc:"章节名称"`
	Images      []string `json:"images"       dc:"图片列表"`
}

// ==================== API Definitions ====================

// GetListReq 漫画列表
type GetListReq struct {
	g.Meta  `path:"/manga/get_list" method:"get" tags:"Manga" summary:"漫画列表"`
	Offset  int    `json:"offset"  dc:"偏移量"`
	Limit   int    `json:"limit"   dc:"每页数量(最大100)"`
	TypeId  int    `json:"type_id" dc:"分类ID"`
	Name    string `json:"name"    dc:"漫画名称(模糊搜索)"`
	Orderby string `json:"orderby" dc:"排序: time/hits/hits_day/hits_week/hits_month/score/up/down"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info MangaListInfo `json:"info"`
}

// GetDetailReq 漫画详情
type GetDetailReq struct {
	g.Meta `path:"/manga/get_detail" method:"get" tags:"Manga" summary:"漫画详情"`
	Id     int `json:"id" v:"required" dc:"漫画ID"`
}

type GetDetailRes struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Info map[string]interface{} `json:"info"`
}

// GetChapterReq 漫画章节
type GetChapterReq struct {
	g.Meta `path:"/manga/get_chapter" method:"get" tags:"Manga" summary:"漫画章节"`
	Id     int `json:"id"  v:"required" dc:"漫画ID"`
	Sid    int `json:"sid"             dc:"章节源序号(默认1)"`
	Nid    int `json:"nid"             dc:"集序号(默认1)"`
}

type GetChapterRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info MangaChapterInfo `json:"info"`
}

// GetHotReq 热门漫画
type GetHotReq struct {
	g.Meta `path:"/manga/get_hot" method:"get" tags:"Manga" summary:"热门漫画"`
	Num    int    `json:"num"     dc:"数量(默认6,最大20)"`
	TypeId int    `json:"type_id" dc:"分类ID"`
	Start  int    `json:"start"   dc:"起始位置"`
	By     string `json:"by"      dc:"排序字段: hits/hits_day/hits_week/hits_month/time/score"`
}

type GetHotRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info MangaRowsInfo `json:"info"`
}

// GetLatestReq 最新漫画
type GetLatestReq struct {
	g.Meta `path:"/manga/get_latest" method:"get" tags:"Manga" summary:"最新漫画"`
	Num    int `json:"num"     dc:"数量(默认24,最大60)"`
	TypeId int `json:"type_id" dc:"分类ID"`
	Start  int `json:"start"   dc:"起始位置"`
}

type GetLatestRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info MangaRowsInfo `json:"info"`
}

// SuggestReq 漫画建议
type SuggestReq struct {
	g.Meta `path:"/manga/suggest" method:"get" tags:"Manga" summary:"漫画建议"`
	Wd     string `json:"wd"    v:"required" dc:"搜索关键词"`
	Limit  int    `json:"limit"              dc:"数量(默认10,最大20)"`
}

type SuggestRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info MangaSuggestInfo `json:"info"`
}
