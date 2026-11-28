package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// GbookListItem 留言列表项
type GbookListItem struct {
	GbookId      int64  `json:"gbook_id"      dc:"留言ID"`
	GbookContent string `json:"gbook_content" dc:"留言内容"`
	GbookTime    int64  `json:"gbook_time"    dc:"留言时间"`
	GbookName    string `json:"gbook_name"    dc:"留言人名称"`
	UserId       int    `json:"user_id"       dc:"用户ID"`
}

// GbookListInfo 留言列表信息
type GbookListInfo struct {
	Offset int               `json:"offset"`
	Limit  int               `json:"limit"`
	Total  int               `json:"total"`
	Rows   []GbookListItem   `json:"rows"`
}

// ==================== API Definitions ====================

// GetListReq 留言列表
type GetListReq struct {
	g.Meta `path:"/gbook/get_list" method:"get" tags:"Gbook" summary:"留言列表"`
	Page   int `json:"page"  dc:"页码"`
	Limit  int `json:"limit" dc:"每页数量"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info GbookListInfo `json:"info"`
}

// SubmitReq 提交留言
type SubmitReq struct {
	g.Meta  `path:"/gbook/submit" method:"post" tags:"Gbook" summary:"提交留言"`
	Content string `json:"content" v:"required" dc:"留言内容"`
}

type SubmitRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// ReportReq 举报留言
type ReportReq struct {
	g.Meta `path:"/gbook/report" method:"post" tags:"Gbook" summary:"举报留言"`
	Id     int `json:"id" v:"required" dc:"留言ID"`
}

type ReportRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}
