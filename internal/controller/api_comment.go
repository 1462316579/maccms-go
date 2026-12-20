package controller

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ApiCommentGetList 评论列表
func (c *ApiController) ApiCommentGetList(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	typeID := r.Get("type").Int()
	mid := r.Get("mid").Int()
	ids := r.Get("ids").Ints()
	wd := r.Get("wd").String()

	list := make([]g.Map, 0)
	total := 0
	pageCount := 0

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "comment"

			model := db.Model(tableName)

			if typeID > 0 {
				model = model.Where("type_id", typeID)
			}
			if mid > 0 {
				model = model.Where("comment_mid", mid)
			}
			if len(ids) > 0 {
				model = model.WhereIn("comment_id", ids)
			}
			if wd != "" {
				model = model.WhereLike("comment_content", "%"+wd+"%")
			}

			total, _ = model.Count()
			if limit > 0 && total > 0 {
				pageCount = (total + limit - 1) / limit
			}

			offset := (page - 1) * limit
			records, err := model.OrderDesc("comment_time").Limit(limit).Offset(offset).All()
			if err == nil {
				for _, record := range records {
					list = append(list, g.Map{
						"comment_id":      record["comment_id"],
						"comment_content": record["comment_content"],
						"comment_mid":     record["comment_mid"],
						"comment_rid":     record["comment_rid"],
						"comment_pid":     record["comment_pid"],
						"comment_up":      record["comment_up"],
						"comment_down":    record["comment_down"],
						"user_id":         record["user_id"],
						"comment_time":    utils.FormatTime(record["comment_time"].Int64()),
						"comment_ip":      record["comment_ip"],
					})
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{
		"code":      1,
		"msg":       "ok",
		"page":      page,
		"pagecount": pageCount,
		"limit":     limit,
		"total":     total,
		"list":      list,
	})
}

// ApiCommentSubmit 提交评论
func (c *ApiController) ApiCommentSubmit(r *ghttp.Request) {
	mid := r.Get("mid").Int()
	rid := r.Get("rid").Int()
	pid := r.Get("pid").Int()
	content := r.Get("content").String()

	if content == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "评论内容不能为空"})
		return
	}

	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		userId = appUserID(r)
	}
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请先登录"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "系统未安装"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "comment"

	_, err = db.Model(tableName).Data(g.Map{
		"comment_mid":     mid,
		"comment_rid":     rid,
		"comment_pid":     pid,
		"comment_content": content,
		"user_id":         userId,
		"comment_time":    time.Now().Unix(),
		"comment_ip":      r.GetClientIp(),
		"comment_status":  1,
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "评论失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "评论成功"})
}

// ApiCommentReport 举报评论
func (c *ApiController) ApiCommentReport(r *ghttp.Request) {
	userID := r.Session.MustGet("user_id").Int()
	if userID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请先登录"})
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "系统未安装"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	diggTable := cfg.Database.Prefix + "user_digg"
	count, _ := db.Model(diggTable).
		Where("vod_id", id).Where("user_id", userID).Where("digg_type", 5).Count()
	if count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "已举报"})
		return
	}
	if _, err = db.Model(diggTable).Data(g.Map{
		"vod_id":      id,
		"user_id":     userID,
		"digg_type":   5,
		"create_time": time.Now().Unix(),
	}).Insert(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "举报失败: " + err.Error()})
		return
	}

	_, err = db.Model(cfg.Database.Prefix+"comment").Where("comment_id", id).Increment("comment_report", 1)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "举报失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "举报成功"})
}

// ApiCommentDigg 评论点赞
func (c *ApiController) ApiCommentDigg(r *ghttp.Request) {
	userID := r.Session.MustGet("user_id").Int()
	if userID <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请先登录"})
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "系统未安装"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "comment"
	diggTable := cfg.Database.Prefix + "user_digg"

	record, err := db.Model(tableName).Where("comment_id", id).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "评论不存在"})
		return
	}

	count, _ := db.Model(diggTable).
		Where("vod_id", id).Where("user_id", userID).Where("digg_type", 4).Count()
	if count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "已点赞"})
		return
	}
	if _, err = db.Model(diggTable).Data(g.Map{
		"vod_id":      id,
		"user_id":     userID,
		"digg_type":   4,
		"create_time": time.Now().Unix(),
	}).Insert(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败: " + err.Error()})
		return
	}

	_, _ = db.Model(tableName).Where("comment_id", id).Increment("comment_up", 1)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}
