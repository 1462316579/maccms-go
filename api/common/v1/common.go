package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// CommonIndexInfo API首页信息
type CommonIndexInfo struct {
	Version string `json:"version" dc:"API版本"`
	Time    string `json:"time"    dc:"当前时间"`
}

// CommonStatsInfo 统计信息
type CommonStatsInfo struct {
	VodCount  int `json:"vod_count"  dc:"视频总数"`
	ArtCount  int `json:"art_count"  dc:"小说总数"`
	UserCount int `json:"user_count" dc:"用户总数"`
	TodayHits int `json:"today_hits" dc:"今日点击"`
}

// CommonRecentItem 最近更新项
type CommonRecentItem struct {
	Id   int64  `json:"id"   dc:"资源ID"`
	Name string `json:"name" dc:"名称"`
	Type string `json:"type" dc:"类型"`
	Time string `json:"time" dc:"更新时间"`
}

// ==================== API Definitions ====================

// IndexReq API首页
type IndexReq struct {
	g.Meta `path:"/index" method:"get" tags:"Common" summary:"API首页"`
}

type IndexRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data CommonIndexInfo `json:"data"`
}

// StatsReq 统计信息
type StatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"Common" summary:"统计信息"`
}

type StatsRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data CommonStatsInfo `json:"data"`
}

// RecentReq 最近更新
type RecentReq struct {
	g.Meta `path:"/recent" method:"get" tags:"Common" summary:"最近更新"`
}

type RecentRes struct {
	Code int                   `json:"code"`
	Msg  string                `json:"msg"`
	Data []CommonRecentItem    `json:"data"`
}
