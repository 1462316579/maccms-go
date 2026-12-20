package controller

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type CommunityController struct{}

func NewCommunityController() *CommunityController { return &CommunityController{} }

func (c *CommunityController) communityTable() string {
	return config.GetInstance().Database.Prefix + "community_post"
}

func (c *CommunityController) Index(r *ghttp.Request) { c.Data(r) }

func (c *CommunityController) Data(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/community/index.html", g.Map{"list": []g.Map{}, "total": 0, "page": 1, "limit": 20, "param": baseParamMap(r, "status", "post_type", "wd")})
		return
	}
	model := db.Model(c.communityTable())
	if status := strings.TrimSpace(r.Get("status").String()); status != "" {
		model = model.Where("post_status", status)
	}
	if postType := strings.TrimSpace(r.Get("post_type").String()); postType != "" {
		model = model.Where("post_type", postType)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.Where("(post_title like ? OR post_content like ? OR user_name like ?)", "%"+wd+"%", "%"+wd+"%", "%"+wd+"%")
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	total, _ := model.Clone().Count()
	rows, _ := model.OrderDesc("post_time").OrderDesc("post_id").Limit(limit).Offset((page - 1) * limit).All()
	list := make([]g.Map, 0, len(rows))
	for _, rec := range rows {
		list = append(list, baseRecordToMap(rec))
	}
	RenderAdminTpl(r, "admin/community/index.html", g.Map{
		"list":     list,
		"total":    total,
		"page":     page,
		"limit":    limit,
		"param":    baseParamMap(r, "status", "post_type", "wd"),
		"paramStr": r.URL.RawQuery,
	})
}

func (c *CommunityController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}
	if id > 0 {
		if db, err := service.GetDB(); err == nil && db != nil {
			rec, err := db.Model(c.communityTable()).Where("post_id", id).One()
			if err == nil && rec != nil {
				info = baseRecordToMap(rec)
			}
		}
	}
	RenderAdminTpl(r, "admin/community/info.html", g.Map{"info": info})
}

func (c *CommunityController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	id := r.Get("post_id").Int()
	data := g.Map{
		"post_type":     normalizeCommunityType(r.Get("post_type").String()),
		"post_title":    strings.TrimSpace(r.Get("post_title").String()),
		"post_content":  strings.TrimSpace(r.Get("post_content").String()),
		"post_images":   strings.TrimSpace(r.Get("post_images").String()),
		"share_type":    strings.TrimSpace(r.Get("share_type").String()),
		"share_id":      r.Get("share_id").Int(),
		"share_title":   strings.TrimSpace(r.Get("share_title").String()),
		"share_pic":     strings.TrimSpace(r.Get("share_pic").String()),
		"share_url":     strings.TrimSpace(r.Get("share_url").String()),
		"post_status":   r.Get("post_status").Int(),
		"post_update_time": time.Now().Unix(),
	}
	if data["post_title"] == "" {
		content := data["post_content"].(string)
		runes := []rune(content)
		if len(runes) > 30 {
			data["post_title"] = string(runes[:30])
		} else {
			data["post_title"] = content
		}
	}
	if id > 0 {
		_, err = db.Model(c.communityTable()).Where("post_id", id).Data(data).Update()
	} else {
		data["post_time"] = time.Now().Unix()
		_, err = db.Model(c.communityTable()).Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJsonExit(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *CommunityController) Del(r *ghttp.Request) { baseHandleDel(r, "community_post", "post_id") }

func (c *CommunityController) Field(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	id := r.Get("id").Int()
	field := strings.TrimSpace(r.Get("field").String())
	val := r.Get("val").String()
	allowed := map[string]bool{"post_status": true, "post_type": true}
	if id <= 0 || !allowed[field] {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	_, err = db.Model(c.communityTable()).Where("post_id", id).Data(g.Map{field: val, "post_update_time": time.Now().Unix()}).Update()
	if err != nil {
		r.Response.WriteJsonExit(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	r.Response.WriteJsonExit(g.Map{"code": 1, "msg": "ok"})
}

func normalizeCommunityType(v string) string {
	switch strings.TrimSpace(v) {
	case "text", "daily", "request_novel", "request_comic", "share_vod", "share_drama", "share_novel", "share_comic":
		return strings.TrimSpace(v)
	default:
		return "daily"
	}
}

func communityShareType(postType string) string {
	switch postType {
	case "share_vod":
		return "vod"
	case "share_drama":
		return "drama"
	case "share_novel":
		return "novel"
	case "share_comic":
		return "comic"
	case "request_novel":
		return "novel"
	case "request_comic":
		return "comic"
	default:
		return ""
	}
}

func (c *AppApiController) ApiCommunityList(r *ghttp.Request) {
	page, limit := appContentPageParams(r)
	postType := normalizeCommunityTypeOrEmpty(r.Get("type").String())
	keyword := strings.TrimSpace(r.Get("wd").String())
	order := strings.TrimSpace(r.Get("order").String())
	userID := r.Get("user_id").Int()
	if userID <= 0 {
		// 兼容 mine=1
		if r.Get("mine").Int() == 1 {
			userID = appUserID(r)
		}
	}
	list := make([]g.Map, 0)
	total := 0
	if !utils.IsInstalled() {
		appWriteContentList(r, list, total, page, limit)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		appWriteContentList(r, list, total, page, limit)
		return
	}
	table := config.GetInstance().Database.Prefix + "community_post"
	q := db.Model(table).Where("post_status", 1)
	if postType != "" {
		q = q.Where("post_type", postType)
	}
	if keyword != "" {
		q = q.WhereLike("post_title", "%"+keyword+"%")
	}
	if userID > 0 {
		q = q.Where("user_id", userID)
	}
	total, _ = q.Clone().Count()
	query := q
	if order == "hot" {
		// 最热：按点赞/评论/时间综合排序
		query = query.OrderDesc("post_up").OrderDesc("comment_num").OrderDesc("post_time")
	} else {
		// 最新：按发布时间
		query = query.OrderDesc("post_time").OrderDesc("post_id")
	}
	records, err := query.Limit(limit).Offset((page - 1) * limit).All()
	if err == nil {
		for _, rec := range records {
			list = append(list, communityPostToMap(rec.Map()))
		}
	}
	appWriteContentList(r, list, total, page, limit)
}

func normalizeCommunityTypeOrEmpty(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "all" {
		return ""
	}
	return normalizeCommunityType(v)
}

func (c *AppApiController) ApiCommunityDetail(r *ghttp.Request) {
	id := appContentID(r, "post_id", "id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	if !utils.IsInstalled() {
		c.writeAppJSON(r, 0, "系统未安装", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	table := config.GetInstance().Database.Prefix + "community_post"
	rec, err := db.Model(table).Where("post_id", id).Where("post_status", 1).One()
	if err != nil || rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "内容不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", communityPostToMap(rec.Map()))
}

func (c *AppApiController) ApiCommunityDelete(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	id := appContentID(r, "post_id", "id")
	if id <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	table := config.GetInstance().Database.Prefix + "community_post"
	rec, err := db.Model(table).Where("post_id", id).One()
	if err != nil || rec == nil || len(rec) == 0 {
		c.writeAppJSON(r, 0, "内容不存在", nil)
		return
	}
	ownerID := rec["user_id"].Int()
	if ownerID != userID {
		c.writeAppJSON(r, 0, "无权删除", nil)
		return
	}
	_, err = db.Model(table).Where("post_id", id).Delete()
	if err != nil {
		c.writeAppJSON(r, 0, "删除失败", nil)
		return
	}
	c.writeAppJSON(r, 1, "删除成功", nil)
}

func (c *AppApiController) ApiCommunityCreate(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	if !utils.IsInstalled() {
		c.writeAppJSON(r, 0, "系统未安装", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	postType := normalizeCommunityType(r.Get("post_type", "type").String())
	title := strings.TrimSpace(r.Get("post_title", "title").String())
	content := strings.TrimSpace(r.Get("post_content", "content").String())
	images := strings.TrimSpace(r.Get("post_images", "images").String())
	shareType := strings.TrimSpace(r.Get("share_type").String())
	if shareType == "" {
		shareType = communityShareType(postType)
	}
	shareID := r.Get("share_id").Int()
	shareTitle := strings.TrimSpace(r.Get("share_title").String())
	sharePic := strings.TrimSpace(r.Get("share_pic").String())
	shareURL := strings.TrimSpace(r.Get("share_url").String())

	if content == "" && shareID <= 0 {
		c.writeAppJSON(r, 0, "请输入内容或选择要分享的内容", nil)
		return
	}
	if title == "" {
		runes := []rune(content)
		if len(runes) > 30 {
			title = string(runes[:30])
		} else {
			title = content
		}
		if title == "" {
			title = map[string]string{
				"request_novel": "求小说",
				"request_comic": "求漫画",
				"share_vod":     "分享视频",
				"share_drama":   "分享短剧",
				"share_novel":   "分享小说",
				"share_comic":   "分享漫画",
				"daily":         "日常",
				"text":          "动态",
			}[postType]
		}
	}

	now := time.Now().Unix()
	userName := ""
	userAvatar := ""
	userTable := config.GetInstance().Database.Prefix + "user"
	if rec, err := db.Model(userTable).Fields("user_name,user_portrait").Where("user_id", userID).One(); err == nil && rec != nil {
		userName = rec["user_name"].String()
		userAvatar = rec["user_portrait"].String()
	}
	if userName == "" {
		userName = "用户"
	}

	table := config.GetInstance().Database.Prefix + "community_post"
	_, err = db.Model(table).Insert(g.Map{
		"user_id":          userID,
		"user_name":        userName,
		"user_avatar":      userAvatar,
		"post_type":        postType,
		"post_title":       title,
		"post_content":     content,
		"post_images":      images,
		"share_type":       shareType,
		"share_id":         shareID,
		"share_title":      shareTitle,
		"share_pic":        sharePic,
		"share_url":        shareURL,
		"post_status":      1,
		"post_time":        now,
		"post_update_time": now,
		"post_ip":          r.GetClientIp(),
	})
	if err != nil {
		c.writeAppJSON(r, 0, "发布失败: "+err.Error(), nil)
		return
	}
	c.writeAppJSON(r, 1, "发布成功", nil)
}

func communityPostToMap(rec g.Map) g.Map {
	postType := strings.TrimSpace(anyToString(rec["post_type"]))
	return g.Map{
		"post_id":          rec["post_id"],
		"user_id":          rec["user_id"],
		"user_name":        rec["user_name"],
		"user_avatar":      rec["user_avatar"],
		"post_type":        postType,
		"post_type_name":   communityTypeName(postType),
		"post_title":       rec["post_title"],
		"post_content":     rec["post_content"],
		"post_images":      rec["post_images"],
		"share_type":       rec["share_type"],
		"share_id":         rec["share_id"],
		"share_title":      rec["share_title"],
		"share_pic":        rec["share_pic"],
		"share_url":        rec["share_url"],
		"post_status":      rec["post_status"],
		"post_up":          rec["post_up"],
		"post_down":        rec["post_down"],
		"comment_num":      rec["comment_num"],
		"post_time":        rec["post_time"],
		"post_update_time": rec["post_update_time"],
	}
}

func communityTypeName(t string) string {
	switch t {
	case "text":
		return "纯文字"
	case "daily":
		return "日常"
	case "request_novel":
		return "求小说"
	case "request_comic":
		return "求漫画"
	case "share_vod":
		return "分享视频"
	case "share_drama":
		return "分享短剧"
	case "share_novel":
		return "分享小说"
	case "share_comic":
		return "分享漫画"
	default:
		return "动态"
	}
}

func anyToString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	default:
		return strings.TrimSpace(strings.Trim(strings.TrimSpace(g.NewVar(v).String()), "\""))
	}
}

// Unused but keeps context import if we later extend.
var _ = context.Background
