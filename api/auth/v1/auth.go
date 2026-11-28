package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// AuthMeInfo 当前用户认证信息
type AuthMeInfo struct {
	IsLogin       int    `json:"is_login"        dc:"是否登录: 0/1"`
	UserId        int    `json:"user_id"         dc:"用户ID"`
	UserName      string `json:"user_name"       dc:"用户名"`
	NickName      string `json:"nick_name"       dc:"用户昵称"`
	GroupId       int    `json:"group_id"        dc:"用户组ID"`
	GroupName     string `json:"group_name"      dc:"用户组名称"`
	Points        int    `json:"points"          dc:"积分"`
	UserPortrait  string `json:"user_portrait"   dc:"用户头像"`
	VipExpireTime int    `json:"vip_expire_time" dc:"VIP过期时间"`
}

// AuthPermissionResource 权限资源
type AuthPermissionResource struct {
	Mid int `json:"mid" dc:"模块ID"`
	Id  int `json:"id"  dc:"资源ID"`
}

// AuthPermissionInfo 权限检查信息
type AuthPermissionInfo struct {
	IsLogin     int                   `json:"is_login"     dc:"是否登录: 0/1"`
	IsVip       int                   `json:"is_vip"       dc:"是否VIP: 0/1"`
	Resource    AuthPermissionResource `json:"resource"    dc:"资源信息"`
	CanPlay     int                   `json:"can_play"     dc:"是否可播放: 0/1"`
	CanRead     int                   `json:"can_read"     dc:"是否可阅读: 0/1"`
	CanDownload int                   `json:"can_download" dc:"是否可下载: 0/1"`
	CanComment  int                   `json:"can_comment"  dc:"是否可评论: 0/1"`
	CanFavorite int                   `json:"can_favorite" dc:"是否可收藏: 0/1"`
	DenyReason  string                `json:"deny_reason"  dc:"拒绝原因"`
}

// ==================== API Definitions ====================

// MeReq 当前用户认证信息
type MeReq struct {
	g.Meta `path:"/auth/me" method:"get" tags:"Auth" summary:"当前用户认证信息"`
}

type MeRes struct {
	Code int        `json:"code"`
	Msg  string     `json:"msg"`
	Info AuthMeInfo `json:"info"`
}

// PermissionReq 权限检查
type PermissionReq struct {
	g.Meta      `path:"/auth/permission" method:"get" tags:"Auth" summary:"权限检查"`
	Permission  string `json:"permission" v:"required" dc:"权限标识"`
}

type PermissionRes struct {
	Code int                `json:"code"`
	Msg  string             `json:"msg"`
	Info AuthPermissionInfo `json:"info"`
}
