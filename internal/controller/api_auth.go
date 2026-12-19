package controller

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ApiAuthMe 获取当前登录用户基础信息
func (c *ApiController) ApiAuthMe(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()

	if userId <= 0 {
		r.Response.WriteJson(g.Map{
			"code": 1,
			"msg":  "ok",
			"info": g.Map{
				"is_login":        0,
				"user_id":         0,
				"user_name":       "",
				"nick_name":       "",
				"group_id":        0,
				"group_name":      "",
				"points":          0,
				"user_portrait":   "",
				"vip_expire_time": 0,
			},
		})
		return
	}

	info := g.Map{
		"is_login":        1,
		"user_id":         userId,
		"user_name":       r.Session.MustGet("user_name").String(),
		"nick_name":       "",
		"group_id":        0,
		"group_name":      "",
		"points":          0,
		"user_portrait":   "",
		"vip_expire_time": 0,
	}
	if cfgData := loadMaccmsConfig(); cfgData != nil {
		if m, ok := cfgData["user"].(map[string]interface{}); ok {
			info["member_mode"] = gconv.Int(m["status"]) == 1
			info["member_status"] = gconv.Int(m["status"])
		}
	}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "user"

			record, err := db.Model(tableName).Where("user_id", userId).One()
			if err == nil && record != nil {
				info["user_name"] = record["user_name"].String()
				info["user_nick_name"] = record["user_nick_name"].String()
				info["group_id"] = record["group_id"].Int()
				info["points"] = record["user_points"].Int()
				info["user_portrait"] = record["user_portrait"].String()
				info["vip_expire_time"] = record["user_end_time"].Int()
				info["user_end_time"] = record["user_end_time"].Int()
				info["user_noad_end_time"] = record["user_noad_end_time"].Int()
			}
		}
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"info": info,
	})
}

// ApiAuthPermission 资源权限判断
func (c *ApiController) ApiAuthPermission(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	id := r.Get("id").Int()
	action := r.Get("action").String()

	userId := r.Session.MustGet("user_id").Int()
	isLogin := 0
	if userId > 0 {
		isLogin = 1
	}

	canPlay := 1
	canRead := 1
	canDownload := 1
	canComment := 1
	canFavorite := 1
	denyReason := ""

	if isLogin == 0 {
		canComment = 0
		canFavorite = 0
		denyReason = "NOT_LOGIN"
	}

	_ = action

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"info": g.Map{
			"is_login":     isLogin,
			"is_vip":       0,
			"resource":     g.Map{"mid": mid, "id": id},
			"can_play":     canPlay,
			"can_read":     canRead,
			"can_download": canDownload,
			"can_comment":  canComment,
			"can_favorite": canFavorite,
			"deny_reason":  denyReason,
		},
	})
}
