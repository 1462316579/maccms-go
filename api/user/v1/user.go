package v1

import "github.com/gogf/gf/v2/frame/g"

// ==================== Shared Types ====================

// UserLoginInfo 用户登录信息
type UserLoginInfo struct {
	UserId       int    `json:"user_id"        dc:"用户ID"`
	UserName     string `json:"user_name"      dc:"用户名"`
	UserNickName string `json:"user_nick_name" dc:"用户昵称"`
	UserEmail    string `json:"user_email"     dc:"邮箱"`
	UserPhone    string `json:"user_phone"     dc:"手机号"`
	GroupId      int    `json:"group_id"       dc:"用户组ID"`
	UserPoints   int    `json:"user_points"    dc:"积分"`
	UserExp      int    `json:"user_exp"       dc:"经验"`
	UserRegTime  int    `json:"user_reg_time"  dc:"注册时间"`
	UserPortrait string `json:"user_portrait"  dc:"头像"`
}

// UserDetailInfo 用户详情信息
type UserDetailInfo struct {
	UserId          int    `json:"user_id"           dc:"用户ID"`
	UserName        string `json:"user_name"         dc:"用户名"`
	UserNickName    string `json:"user_nick_name"    dc:"用户昵称"`
	UserEmail       string `json:"user_email"        dc:"邮箱"`
	UserPhone       string `json:"user_phone"        dc:"手机号"`
	UserQq          string `json:"user_qq"           dc:"QQ号"`
	GroupId         int    `json:"group_id"          dc:"用户组ID"`
	UserPoints      int    `json:"user_points"       dc:"积分"`
	UserRegTime     int    `json:"user_reg_time"     dc:"注册时间"`
	UserLoginTime   int    `json:"user_login_time"   dc:"登录时间"`
	UserInviteCode  string `json:"user_invite_code"  dc:"邀请码"`
	UserPortrait    string `json:"user_portrait"     dc:"头像"`
}

// UserListItem 用户列表项
type UserListItem struct {
	UserId       int    `json:"user_id"        dc:"用户ID"`
	UserName     string `json:"user_name"      dc:"用户名"`
	UserNickName string `json:"user_nick_name" dc:"用户昵称"`
	UserPhone    string `json:"user_phone"     dc:"手机号"`
	UserRegTime  int    `json:"user_reg_time"  dc:"注册时间"`
}

// UserListInfo 用户列表信息
type UserListInfo struct {
	Offset int             `json:"offset"`
	Limit  int             `json:"limit"`
	Total  int             `json:"total"`
	Rows   []UserListItem  `json:"rows"`
}

// UlogItem 用户行为日志项
type UlogItem struct {
	UlogId   int `json:"ulog_id"   dc:"日志ID"`
	UserId   int `json:"user_id"   dc:"用户ID"`
	UlogMid  int `json:"ulog_mid"  dc:"模块ID"`
	UlogType int `json:"ulog_type" dc:"日志类型"`
	UlogRid  int `json:"ulog_rid"  dc:"资源ID"`
	UlogSid  int `json:"ulog_sid"  dc:"播放源序号"`
	UlogNid  int `json:"ulog_nid"  dc:"剧集序号"`
	UlogTime int `json:"ulog_time" dc:"记录时间"`
}

// UserUlogInfo 用户行为日志信息
type UserUlogInfo struct {
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
	Total int        `json:"total"`
	List  []UlogItem `json:"list"`
}

// UserFavoriteStatusItem 收藏状态项
type UserFavoriteStatusItem struct {
	Rid    int `json:"rid"     dc:"资源ID"`
	IsFav  int `json:"is_fav"  dc:"是否收藏: 0/1"`
	UlogId int `json:"ulog_id" dc:"日志ID"`
}

// UserFavoritesStatusInfo 收藏状态信息
type UserFavoritesStatusInfo struct {
	Total int                       `json:"total"`
	Rows  []UserFavoriteStatusItem  `json:"rows"`
}

// ==================== API Definitions ====================

// LoginReq 用户登录
type LoginReq struct {
	g.Meta   `path:"/user/login" method:"post" tags:"User" summary:"用户登录"`
	UserName string `json:"user_name" v:"required" dc:"用户名"`
	UserPwd  string `json:"user_pwd"  v:"required" dc:"用户密码"`
}

type LoginRes struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Info UserLoginInfo  `json:"info"`
}

// RegisterReq 用户注册
type RegisterReq struct {
	g.Meta    `path:"/user/register" method:"post" tags:"User" summary:"用户注册"`
	UserName  string `json:"user_name"  v:"required" dc:"用户名"`
	UserPwd   string `json:"user_pwd"   v:"required" dc:"用户密码"`
	UserPwd2  string `json:"user_pwd2"  v:"required" dc:"确认密码"`
	UserEmail string `json:"user_email"              dc:"邮箱"`
	UserPhone string `json:"user_phone"              dc:"手机号"`
}

type RegisterRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// LogoutReq 退出登录
type LogoutReq struct {
	g.Meta `path:"/user/logout" method:"get,post" tags:"User" summary:"退出登录"`
}

type LogoutRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// GetInfoReq 获取当前用户信息
type GetInfoReq struct {
	g.Meta `path:"/user/get_info" method:"get" tags:"User" summary:"获取当前用户信息"`
}

type GetInfoRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info UserDetailInfo   `json:"info"`
}

// UpdateInfoReq 更新用户资料
type UpdateInfoReq struct {
	g.Meta      `path:"/user/update_info" method:"post" tags:"User" summary:"更新用户资料"`
	UserNickName string `json:"user_nick_name" dc:"用户昵称"`
	UserEmail    string `json:"user_email"    dc:"邮箱"`
	UserPhone    string `json:"user_phone"    dc:"手机号"`
	UserQq       string `json:"user_qq"       dc:"QQ号"`
	UserOldPwd   string `json:"user_old_pwd"  dc:"旧密码"`
	UserNewPwd   string `json:"user_new_pwd"  dc:"新密码"`
}

type UpdateInfoRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// GetListReq 用户列表
type GetListReq struct {
	g.Meta    `path:"/user/get_list" method:"get" tags:"User" summary:"用户列表"`
	Offset    int    `json:"offset"    dc:"偏移量"`
	Limit     int    `json:"limit"     dc:"每页数量(最大100)"`
	Id        int    `json:"id"        dc:"用户ID"`
	GroupId   int    `json:"group_id"  dc:"用户组ID"`
	Phone     string `json:"phone"     dc:"手机号(模糊搜索)"`
	Qq        string `json:"qq"        dc:"QQ号(模糊搜索)"`
	Email     string `json:"email"     dc:"邮箱(模糊搜索)"`
	Nickname  string `json:"nickname"  dc:"昵称(模糊搜索)"`
	Name      string `json:"name"      dc:"用户名(模糊搜索)"`
	TimeStart int    `json:"time_start" dc:"注册开始时间"`
	TimeEnd   int    `json:"time_end"   dc:"注册结束时间"`
	Orderby   string `json:"orderby"   dc:"排序字段"`
}

type GetListRes struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info UserListInfo  `json:"info"`
}

// GetDetailReq 用户详情
type GetDetailReq struct {
	g.Meta `path:"/user/get_detail" method:"get" tags:"User" summary:"用户详情"`
	Id     int `json:"id" v:"required" dc:"用户ID"`
}

type GetDetailRes struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Info UserDetailInfo   `json:"info"`
}

// GetUlogReq 用户行为日志
type GetUlogReq struct {
	g.Meta `path:"/user/get_ulog" method:"get" tags:"User" summary:"用户行为日志"`
	Page   int `json:"page" dc:"页码(默认1)"`
	Limit  int `json:"limit" dc:"每页数量(默认20,最大100)"`
	Type   int `json:"type" dc:"日志类型"`
	Mid    int `json:"mid"  dc:"模块ID"`
}

type GetUlogRes struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Info UserUlogInfo   `json:"info"`
}

// AddUlogReq 添加行为日志
type AddUlogReq struct {
	g.Meta `path:"/user/add_ulog" method:"post" tags:"User" summary:"添加行为日志"`
	Mid    int `json:"mid"  v:"required" dc:"模块ID"`
	Rid    int `json:"rid"  v:"required" dc:"资源ID"`
	Type   int `json:"type" v:"required" dc:"日志类型"`
	Sid    int `json:"sid"              dc:"播放源序号"`
	Nid    int `json:"nid"              dc:"剧集序号"`
}

type AddUlogRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// DelUlogReq 删除行为日志
type DelUlogReq struct {
	g.Meta `path:"/user/del_ulog" method:"post" tags:"User" summary:"删除行为日志"`
	Ids    string `json:"ids"  dc:"日志ID(多个逗号分隔)"`
	All    int    `json:"all"  dc:"是否删除全部: 1"`
	Type   int    `json:"type" dc:"日志类型"`
}

type DelUlogRes struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// GetFavoritesStatusReq 收藏状态
type GetFavoritesStatusReq struct {
	g.Meta    `path:"/user/get_favorites_status" method:"get" tags:"User" summary:"收藏状态"`
	VodIds    string `json:"vod_ids"   dc:"视频ID(多个逗号分隔)"`
	Mid       int    `json:"mid"       dc:"模块ID"`
	UlogType  int    `json:"ulog_type" dc:"日志类型"`
}

type GetFavoritesStatusRes struct {
	Code int                      `json:"code"`
	Msg  string                   `json:"msg"`
	Info UserFavoritesStatusInfo  `json:"info"`
}
