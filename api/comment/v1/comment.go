package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// CommentListItem 评论列表项
type CommentListItem struct {
	CommentId      int64                    `json:"comment_id"      dc:"评论ID"`
	CommentMid     int                      `json:"comment_mid"     dc:"模块ID"`
	CommentRid     int                      `json:"comment_rid"     dc:"资源ID"`
	CommentPid     int                      `json:"comment_pid"     dc:"父评论ID"`
	CommentContent string                   `json:"comment_content" dc:"评论内容"`
	CommentScore   int                      `json:"comment_score"   dc:"影评分值(1-10)，0为普通评论"`
	CommentTime    int64                    `json:"comment_time"    dc:"评论时间"`
	UserId         int                      `json:"user_id"         dc:"用户ID"`
	CommentName    string                   `json:"comment_name"    dc:"评论人名称"`
	UserPortrait   string                   `json:"user_portrait"   dc:"用户头像"`
	Sub            []map[string]interface{} `json:"sub"           dc:"子评论"`
}

// CommentListInfo 评论列表信息
type CommentListInfo struct {
	Offset    int               `json:"offset"`
	Limit     int               `json:"limit"`
	Total     int               `json:"total"`
	Page      int               `json:"page"`
	Pagecount int               `json:"pagecount"`
	Rows      []CommentListItem `json:"rows"`
}

// CommentDiggData 评论点赞数据
type CommentDiggData struct {
	Up   int `json:"up"`
	Down int `json:"down"`
}

// ==================== API Definitions ====================

// GetListReq 评论列表
type GetListReq struct {
	g.Meta `path:"/comment/get_list" method:"get" tags:"Comment" summary:"评论列表"`
	Mid    int `json:"mid"   v:"required" dc:"模块ID"`
	Rid    int `json:"rid"   v:"required" dc:"资源ID"`
	Page   int `json:"page"              dc:"页码"`
	Limit  int `json:"limit"             dc:"每页数量"`
}

type GetListRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Info CommentListInfo `json:"info"`
}

// SubmitReq 提交评论
type SubmitReq struct {
	g.Meta  `path:"/comment/submit" method:"post" tags:"Comment" summary:"提交评论"`
	Mid     int    `json:"mid"     v:"required" dc:"模块ID"`
	Rid     int    `json:"rid"                  dc:"资源ID"`
	Content string `json:"content" v:"required" dc:"评论内容"`
}

type SubmitRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// ReportReq 举报评论
type ReportReq struct {
	g.Meta `path:"/comment/report" method:"post" tags:"Comment" summary:"举报评论"`
	Id     int `json:"id" v:"required" dc:"评论ID"`
}

type ReportRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// DiggReq 评论点赞
type DiggReq struct {
	g.Meta `path:"/comment/digg" method:"post" tags:"Comment" summary:"评论点赞"`
	Id     int    `json:"id"   v:"required" dc:"评论ID"`
	Type   string `json:"type"              dc:"操作类型: up/down"`
}

type DiggRes struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data CommentDiggData `json:"data"`
}
