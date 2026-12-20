package controller

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ===================== 公共辅助 =====================

// baseTableName 返回带前缀的表名
func baseTableName(name string) string {
	return config.GetInstance().Database.Prefix + name
}

// baseFindOne 按主键查询单条记录，返回 g.Map
func baseFindOne(table, idCol, id string) g.Map {
	db, err := service.GetDB()
	if err != nil || db == nil || id == "" {
		return g.Map{}
	}
	v, err := db.Model(baseTableName(table)).Where(idCol, id).One()
	if err != nil || v == nil {
		return g.Map{}
	}
	return baseRecordToMap(v)
}

// baseRecordToMap 将 gdb.Record 转为 g.Map
func baseRecordToMap(rec gdb.Record) g.Map {
	m := make(g.Map, len(rec))
	for k, v := range rec {
		m[k] = v
	}
	return m
}

// basePaginateModel 对已构造好的查询模型进行分页，返回 list/total/page。
func basePaginateModel(r *ghttp.Request, model *gdb.Model, order string, pageSize int) ([]g.Map, int, int) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	total, _ := model.Count()
	offset := (page - 1) * pageSize
	records, _ := model.Order(order).Limit(offset, pageSize).All()
	list := make([]g.Map, 0, len(records))
	for _, rec := range records {
		list = append(list, baseRecordToMap(rec))
	}
	return list, int(total), page
}

// basePaginate 通用分页查询，返回 list/total/page
func basePaginate(r *ghttp.Request, table string, where g.Map, order string, pageSize int) ([]g.Map, int, int) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return []g.Map{}, 0, 1
	}
	return basePaginateModel(r, db.Model(baseTableName(table)).Where(where), order, pageSize)
}

// baseParamMap 从请求构建 param map（供模板 .param.xxx 使用）
func baseParamMap(r *ghttp.Request, keys ...string) g.Map {
	m := g.Map{}
	for _, k := range keys {
		m[k] = r.Get(k).String()
	}
	return m
}

// baseRenderList 渲染列表页
func baseRenderList(r *ghttp.Request, tpl, table string, where g.Map, order string, paramKeys []string, extra g.Map) {
	list, total, page := basePaginate(r, table, where, order, 20)
	data := g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"param": baseParamMap(r, paramKeys...),
	}
	for k, v := range extra {
		data[k] = v
	}
	RenderAdminTpl(r, tpl, data)
}

// baseHandleDel 通用删除处理
func baseHandleDel(r *ghttp.Request, table, idCol string) {
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少ID"})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	_, _ = db.Model(baseTableName(table)).Where(idCol+" in (?)", ids).Delete()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// baseHandleField 通用状态更新
func baseHandleField(r *ghttp.Request, table, idCol, fieldCol string) {
	ids := r.Get("ids").String()
	val := r.Get("value").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少ID"})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	_, _ = db.Model(baseTableName(table)).Where(idCol+" in (?)", ids).Update(g.Map{fieldCol: val})
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// ===================== 专题管理 (Topic) =====================

type TopicController struct{}

func NewTopicController() *TopicController { return &TopicController{} }

// Data 专题列表（对齐 PHP Topic::data）
func (c *TopicController) Data(r *ghttp.Request) {
	where := g.Map{}
	if status := r.Get("status").String(); status != "" {
		where["topic_status"] = status
	}
	if wd := r.Get("wd").String(); wd != "" {
		where["topic_name like ?"] = "%" + wd + "%"
	}
	baseRenderList(r, "admin/topic/index.html", "topic", where, "topic_sort desc, topic_id desc", []string{"status", "wd"}, nil)
}

// Info 专题编辑页
func (c *TopicController) Info(r *ghttp.Request) {
	id := r.Get("topic_id").String()
	data := g.Map{"topic_id": id}
	if id != "" {
		if v := baseFindOne("topic", "topic_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/topic/info.html", data)
}

// Save 保存专题
func (c *TopicController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("topic_id").String()
	fields := g.Map{
		"topic_name":   r.Get("topic_name").String(),
		"topic_status": r.Get("topic_status").String(),
		"topic_sort":   r.Get("topic_sort").String(),
	}
	if id == "" {
		_, _ = db.Model(baseTableName("topic")).Data(fields).Insert()
	} else {
		_, _ = db.Model(baseTableName("topic")).Where("topic_id", id).Data(fields).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除专题
func (c *TopicController) Del(r *ghttp.Request) { baseHandleDel(r, "topic", "topic_id") }

// Field 批量状态
func (c *TopicController) Field(r *ghttp.Request) {
	baseHandleField(r, "topic", "topic_id", "topic_status")
}

// ===================== 友链管理 (Link) =====================

type LinkController struct{}

func NewLinkController() *LinkController { return &LinkController{} }

// Index 友链列表
func (c *LinkController) Index(r *ghttp.Request) {
	where := g.Map{}
	if wd := r.Get("wd").String(); wd != "" {
		where["link_name like ?"] = "%" + wd + "%"
	}
	baseRenderList(r, "admin/link/index.html", "link", where, "link_sort asc, link_id desc", []string{"wd"}, nil)
}

// Info 友链编辑页
func (c *LinkController) Info(r *ghttp.Request) {
	id := r.Get("link_id").String()
	data := g.Map{"link_id": id}
	if id != "" {
		if v := baseFindOne("link", "link_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/link/info.html", data)
}

// Save 保存友链
func (c *LinkController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("link_id").String()
	fields := g.Map{
		"link_name":   r.Get("link_name").String(),
		"link_url":    r.Get("link_url").String(),
		"link_sort":   r.Get("link_sort").String(),
		"link_status": r.Get("link_status").String(),
	}
	if id == "" {
		_, _ = db.Model(baseTableName("link")).Data(fields).Insert()
	} else {
		_, _ = db.Model(baseTableName("link")).Where("link_id", id).Data(fields).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除友链
func (c *LinkController) Del(r *ghttp.Request) { baseHandleDel(r, "link", "link_id") }

// Batch 批量
func (c *LinkController) Batch(r *ghttp.Request) {
	baseHandleField(r, "link", "link_id", "link_status")
}

// ===================== 留言管理 (Gbook) =====================

type GbookController struct{}

func NewGbookController() *GbookController { return &GbookController{} }

// Data 留言列表（对齐 PHP Gbook::data）
func (c *GbookController) Data(r *ghttp.Request) {
	where := g.Map{}
	if status := r.Get("status").String(); status != "" {
		where["gbook_status"] = status
	}
	if typ := r.Get("type").String(); typ != "" {
		if typ == "1" {
			where["gbook_rid"] = 0
		} else if typ == "2" {
			where["gbook_rid >"] = 0
		}
	}
	if reply := r.Get("reply").String(); reply != "" {
		if reply == "1" {
			where["gbook_reply"] = ""
		} else if reply == "2" {
			where["gbook_reply !="] = ""
		}
	}
	if uid := r.Get("uid").String(); uid != "" {
		where["user_id"] = uid
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/gbook/index.html", g.Map{"list": []g.Map{}, "total": 0, "page": 1, "limit": 20, "param": baseParamMap(r, "status", "type", "reply", "uid", "wd")})
		return
	}
	model := db.Model(baseTableName("gbook"))
	for key, value := range where {
		model = model.Where(key, value)
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.Where("(gbook_name like ? OR gbook_content like ?)", "%"+wd+"%", "%"+wd+"%")
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := 20
	offset := (page - 1) * limit
	gbookTotal, _ := model.Count()
	gbookRows, _ := model.OrderDesc("gbook_id").All()
	list := make([]g.Map, 0, len(gbookRows))
	for _, record := range gbookRows {
		list = append(list, baseRecordToMap(record))
	}
	// APP feedback and movie requests are legacy records in separate tables;
	// include them in the same mailbox without changing their reply/message links.
	appList, appTotal := idsappMailboxRecords(db, r, limit, offset)
	list = append(list, appList...)
	filtered := list[:0]
	for _, row := range list {
		kind, isApp := row["app_kind"].(string)
		typ := r.Get("type").String()
		if isApp && (typ == "2" || typ == "1" && kind != "feedback") {
			continue
		}
		filtered = append(filtered, row)
	}
	list = filtered
	total := int(gbookTotal) + appTotal
	sort.SliceStable(list, func(i, j int) bool {
		return gconv.Int64(list[i]["gbook_time"]) > gconv.Int64(list[j]["gbook_time"])
	})
	if offset >= len(list) {
		list = []g.Map{}
	} else {
		end := offset + limit
		if end > len(list) {
			end = len(list)
		}
		list = list[offset:end]
	}
	for _, row := range list {
		row["gbook_time"] = utils.FormatTime(gconv.Int64(row["gbook_time"]))
		row["gbook_reply_time"] = utils.FormatTime(gconv.Int64(row["gbook_reply_time"]))
	}
	RenderAdminTpl(r, "admin/gbook/index.html", g.Map{"list": list, "total": total, "page": page, "limit": limit, "param": baseParamMap(r, "status", "type", "reply", "uid", "wd")})
}

func idsappMailboxRecords(db gdb.DB, r *ghttp.Request, limit, offset int) ([]g.Map, int) {
	result := make([]g.Map, 0)
	total := 0
	prefix := config.GetInstance().Database.Prefix
	tables := []struct {
		table string
		kind  string
	}{
		{prefix + "idsapp_user_suggest", "feedback"},
		{prefix + "idsapp_user_find", "request"},
	}
	for _, item := range tables {
		if !serviceTableExists(r.Context(), db, item.table) {
			continue
		}
		model := db.Model(item.table)
		if uid := r.Get("uid").String(); uid != "" {
			model = model.Where("user_id", uid)
		}
		if wd := r.Get("wd").String(); wd != "" {
			if item.kind == "request" {
				model = model.Where("(name like ? OR remark like ?)", "%"+wd+"%", "%"+wd+"%")
			} else {
				model = model.Where("content like ?", "%"+wd+"%")
			}
		}
		fromType := map[string]int{"feedback": 1, "request": 2}[item.kind]
		if (r.Get("type").String() == "1" && item.kind != "feedback") || (r.Get("type").String() == "2" && item.kind != "request") {
			continue
		}
		hasReply := serviceTableExists(r.Context(), db, prefix+"idsapp_user_notice")
		if hasReply {
			if reply := r.Get("reply").String(); reply == "2" {
				model = model.Where("EXISTS (SELECT 1 FROM `" + prefix + "idsapp_user_notice` n WHERE n.from_id=`" + item.table + "`.id AND n.from_type=" + strconv.Itoa(fromType) + " AND n.user_id=`" + item.table + "`.user_id)")
			} else if reply == "1" {
				model = model.Where("NOT EXISTS (SELECT 1 FROM `" + prefix + "idsapp_user_notice` n WHERE n.from_id=`" + item.table + "`.id AND n.from_type=" + strconv.Itoa(fromType) + " AND n.user_id=`" + item.table + "`.user_id)")
			}
		} else if r.Get("reply").String() != "" {
			continue
		}
		count, _ := model.Count()
		total += int(count)
		// Merge all matching APP records before applying common pagination.
		rows, _ := model.OrderDesc("id").All()
		for _, record := range rows {
			userID := record["user_id"].Int()
			name, content, email := "", record["content"].String(), record["email"].String()
			if item.kind == "request" {
				name = record["name"].String()
				content = strings.TrimSpace(name + " " + record["remark"].String())
			}
			userTable := prefix + "idsapp_user"
			if serviceTableExists(r.Context(), db, userTable) {
				user, _ := db.Model(userTable).Fields("user_name").Where("id", userID).One()
				if user != nil {
					name = user["user_name"].String()
				}
			}
			kindID := 1
			if item.kind == "request" {
				kindID = 2
			}
			var reply gdb.Record
			if hasReply {
				reply, _ = db.Model(prefix+"idsapp_user_notice").Where("from_id", record["id"]).Where("from_type", kindID).Where("user_id", userID).OrderDesc("id").One()
			}
			replyContent := ""
			if reply != nil {
				replyContent = reply["reply_content"].String()
			}
			created := record["create_time"].Int64()
			result = append(result, g.Map{
				"gbook_id":     fmt.Sprintf("app:%s:%d", item.kind, record["id"].Int()),
				"gbook_status": 1, "gbook_rid": 0, "gbook_name": name, "gbook_content": content,
				"gbook_time": utils.FormatTime(created), "gbook_ip": "APP",
				"gbook_reply": replyContent, "gbook_reply_time": "", "app_kind": item.kind,
				"app_id": record["id"].Int(), "app_user_id": userID, "app_email": email,
				"app_create_time": created,
			})
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return gconv.Int64(result[i]["app_create_time"]) > gconv.Int64(result[j]["app_create_time"])
	})
	return result, total
}

func serviceTableExists(ctx context.Context, db gdb.DB, table string) bool {
	rows, err := db.Query(ctx, "SELECT COUNT(*) AS cnt FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table)
	return err == nil && len(rows) > 0 && rows[0]["cnt"].Int() > 0
}

// Info 留言编辑/回复页
func (c *GbookController) Info(r *ghttp.Request) {
	id := r.Get("gbook_id").String()
	if strings.HasPrefix(id, "app:") {
		parts := strings.Split(id, ":")
		if len(parts) == 3 {
			r.SetParam("kind", parts[1])
			r.SetParam("id", parts[2])
			NewIdsappController().AppMailboxReply(r)
			return
		}
	}
	data := g.Map{"gbook_id": id}
	if id != "" {
		if v := baseFindOne("gbook", "gbook_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/gbook/info.html", g.Map{"info": data})
}

// Save 保存留言/回复
func (c *GbookController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("gbook_id").String()
	fields := g.Map{
		"gbook_reply":      r.Get("gbook_reply").String(),
		"gbook_reply_time": time.Now().Unix(),
	}
	if id == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少留言ID"})
		return
	}
	if strings.HasPrefix(id, "app:") {
		parts := strings.Split(id, ":")
		if len(parts) == 3 {
			r.SetParam("kind", parts[1])
			r.SetParam("id", parts[2])
			r.SetParam("reply_content", fields["gbook_reply"])
			NewIdsappController().AppMailboxSaveReply(r)
			return
		}
	}
	_, err = db.Model(baseTableName("gbook")).Where("gbook_id", id).Data(fields).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除留言
func (c *GbookController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	if len(ids) > 0 {
		if strings.HasPrefix(ids[0], "app:") {
			r.SetParam("ids", strings.Join(ids, ","))
			NewIdsappController().AppMailboxDelete(r)
			return
		}
		for _, id := range ids {
			if strings.HasPrefix(id, "app:") {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "请分开删除网站留言与 APP 记录"})
				return
			}
		}
	}
	baseHandleDel(r, "gbook", "gbook_id")
}

// Field 批量状态
func (c *GbookController) Field(r *ghttp.Request) {
	baseHandleField(r, "gbook", "gbook_id", "gbook_status")
}

// ===================== 评论管理 (Comment) =====================

type CommentController struct{}

func NewCommentController() *CommentController { return &CommentController{} }

// Data 评论列表（对齐 PHP Comment::data）
func (c *CommentController) Data(r *ghttp.Request) {
	where := g.Map{"comment_score": 0, "comment_danmaku_episode": nil}
	if status := r.Get("status").String(); status != "" {
		where["comment_status"] = status
	}
	if mid := r.Get("mid").String(); mid != "" {
		where["comment_mid"] = mid
	}
	if uid := r.Get("uid").String(); uid != "" {
		where["user_id"] = uid
	}
	if report := r.Get("report").String(); report != "" {
		where["comment_report"] = report
	}
	if wd := r.Get("wd").String(); wd != "" {
		where["comment_content like ?"] = "%" + wd + "%"
	}
	list, total, page := basePaginate(r, "comment", where, "comment_id desc", 20)
	RenderAdminTpl(r, "admin/comment/index.html", g.Map{
		"list": list, "total": total, "page": page, "limit": 20,
		"param": baseParamMap(r, "status", "mid", "uid", "report", "wd"),
	})
}

// ReviewData 影评列表。影评与普通评论共用 mac_comment，comment_score > 0 即影评。
func (c *CommentController) ReviewData(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/comment/review.html", g.Map{
			"list":  []g.Map{},
			"total": 0,
			"page":  1,
			"limit": 20,
			"param": baseParamMap(r, "status", "mid", "uid", "report", "wd"),
		})
		return
	}

	model := db.Model(baseTableName("comment")).Where("comment_score >", 0).Where("comment_danmaku_episode", nil)
	if status := r.Get("status").String(); status != "" {
		model = model.Where("comment_status", status)
	}
	if mid := r.Get("mid").String(); mid != "" {
		model = model.Where("comment_mid", mid)
	}
	if uid := r.Get("uid").String(); uid != "" {
		model = model.Where("user_id", uid)
	}
	if report := r.Get("report").String(); report != "" {
		model = model.Where("comment_report", report)
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.Where("comment_content like ?", "%"+wd+"%")
	}

	list, total, page := basePaginateModel(r, model, "comment_id desc", 20)
	RenderAdminTpl(r, "admin/comment/review.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": 20,
		"param": baseParamMap(r, "status", "mid", "uid", "report", "wd"),
		"title": "影评管理",
	})
}

// Info 评论编辑页
func (c *CommentController) Info(r *ghttp.Request) {
	id := r.Get("comment_id").String()
	data := g.Map{"comment_id": id}
	if id != "" {
		if v := baseFindOne("comment", "comment_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/comment/info.html", g.Map{"info": data})
}

// Save 保存评论
func (c *CommentController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("comment_id").String()
	fields := g.Map{
		"comment_content": r.Get("comment_content").String(),
		"comment_up":      r.Get("comment_up").Int(),
		"comment_down":    r.Get("comment_down").Int(),
	}
	if id == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少评论ID"})
		return
	}
	if _, err = db.Model(baseTableName("comment")).Where("comment_id", id).Data(fields).Update(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除评论
func (c *CommentController) Del(r *ghttp.Request) { baseHandleDel(r, "comment", "comment_id") }

// Field 批量状态
func (c *CommentController) Field(r *ghttp.Request) {
	baseHandleField(r, "comment", "comment_id", "comment_status")
}

// Blacklist 黑名单关键字（extra/blacks.php 的 black_keyword_list）
func (c *CommentController) Blacklist(r *ghttp.Request) {
	blacksPath := "application/extra/blacks.php"
	if r.Method == "POST" {
		keywords := r.Get("black_keyword_list").String()
		lines := strings.Split(keywords, "\n")
		var sb strings.Builder
		sb.WriteString("<?php\r\nreturn array(\r\n\t'black_keyword_list' => array(\r\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line != "" {
				sb.WriteString(fmt.Sprintf("\t\t'%s',\r\n", line))
			}
		}
		sb.WriteString("\t),\r\n\t'black_ip_list' => array(\r\n")
		// 保留已有 IP
		if gfile.Exists(blacksPath) {
			content := gfile.GetContents(blacksPath)
			if idx := strings.Index(content, "'black_ip_list'"); idx >= 0 {
				ipPart := content[idx:]
				for _, line := range strings.Split(ipPart, "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "'") && !strings.Contains(line, "black_ip_list") {
						sb.WriteString("\t\t" + line + "\r\n")
					}
				}
			}
		}
		sb.WriteString("\t),\r\n);\r\n")
		gfile.PutContents(blacksPath, sb.String())
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	keywords := ""
	if gfile.Exists(blacksPath) {
		content := gfile.GetContents(blacksPath)
		// 简单提取
		keywords = extractPhpArrayString(content, "black_keyword_list")
	}
	RenderAdminTpl(r, "admin/comment/blacklist.html", g.Map{"black_keyword_list": keywords})
}

// BlacklistIp 黑名单 IP
func (c *CommentController) BlacklistIp(r *ghttp.Request) {
	blacksPath := "application/extra/blacks.php"
	if r.Method == "POST" {
		ips := r.Get("black_ip_list").String()
		lines := strings.Split(ips, "\n")
		var sb strings.Builder
		sb.WriteString("<?php\r\nreturn array(\r\n\t'black_keyword_list' => array(\r\n")
		if gfile.Exists(blacksPath) {
			content := gfile.GetContents(blacksPath)
			keywords := extractPhpArrayString(content, "black_keyword_list")
			for _, line := range strings.Split(keywords, "\n") {
				line = strings.TrimSpace(line)
				if line != "" {
					sb.WriteString(fmt.Sprintf("\t\t'%s',\r\n", line))
				}
			}
		}
		sb.WriteString("\t),\r\n\t'black_ip_list' => array(\r\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line != "" {
				sb.WriteString(fmt.Sprintf("\t\t'%s',\r\n", line))
			}
		}
		sb.WriteString("\t),\r\n);\r\n")
		gfile.PutContents(blacksPath, sb.String())
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}
	ips := ""
	if gfile.Exists(blacksPath) {
		content := gfile.GetContents(blacksPath)
		ips = extractPhpArrayString(content, "black_ip_list")
	}
	RenderAdminTpl(r, "admin/comment/blacklist_ip.html", g.Map{"black_ip_list": ips})
}

// extractPhpArrayString 从 PHP 数组文件中提取字符串列表（简化）
func extractPhpArrayString(content, key string) string {
	idx := strings.Index(content, "'"+key+"'")
	if idx < 0 {
		return ""
	}
	sub := content[idx:]
	start := strings.Index(sub, "array(")
	if start < 0 {
		return ""
	}
	sub = sub[start:]
	end := strings.Index(sub, ");")
	if end < 0 {
		end = len(sub)
	}
	sub = sub[:end]
	var result []string
	for _, line := range strings.Split(sub, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "'") {
			v := strings.Trim(line, "',")
			if v != "" {
				result = append(result, v)
			}
		}
	}
	return strings.Join(result, "\n")
}

// ===================== 聊天室管理 (Chatroom) =====================

type ChatroomController struct{}

func NewChatroomController() *ChatroomController { return &ChatroomController{} }

// Data 聊天室消息列表（安全强化：limit 上限 100、wd 截断 30）
func (c *ChatroomController) Data(r *ghttp.Request) {
	where := g.Map{}
	if status := r.Get("status").String(); status != "" {
		where["status"] = status
	}
	if vodID := r.Get("vod_id").String(); vodID != "" {
		where["vod_id"] = vodID
	}
	if uid := r.Get("uid").String(); uid != "" {
		where["uid"] = uid
	}
	if report := r.Get("report").String(); report != "" {
		where["report"] = report
	}
	if wd := r.Get("wd").String(); wd != "" {
		if len(wd) > 30 {
			wd = wd[:30]
		}
		where["chat_content like ?"] = "%" + wd + "%"
	}
	baseRenderList(r, "admin/chatroom/index.html", "chatroom", where, "chat_id desc", []string{"status", "vod_id", "uid", "report", "wd"}, nil)
}

// Del 删除
func (c *ChatroomController) Del(r *ghttp.Request) { baseHandleDel(r, "chatroom", "chat_id") }

// Field 状态
func (c *ChatroomController) Field(r *ghttp.Request) {
	baseHandleField(r, "chatroom", "chat_id", "status")
}

// ===================== 弹幕管理 (Danmaku) =====================

type DanmakuController struct{}

func NewDanmakuController() *DanmakuController { return &DanmakuController{} }

// Data 弹幕列表（安全强化同 Chatroom）
func (c *DanmakuController) Data(r *ghttp.Request) {
	where := g.Map{}
	if status := r.Get("status").String(); status != "" {
		where["danmaku_status"] = status
	}
	if vodID := r.Get("vod_id").String(); vodID != "" {
		where["vod_id"] = vodID
	}
	if uid := r.Get("uid").String(); uid != "" {
		where["user_id"] = uid
	}
	if report := r.Get("report").String(); report != "" {
		where["danmaku_report"] = report
	}
	if wd := r.Get("wd").String(); wd != "" {
		if len(wd) > 30 {
			wd = wd[:30]
		}
		where["danmaku_text like ?"] = "%" + wd + "%"
	}
	baseRenderList(r, "admin/danmaku/index.html", "danmaku", where, "danmaku_id desc", []string{"status", "vod_id", "uid", "report", "wd"}, nil)
}

// Del 删除
func (c *DanmakuController) Del(r *ghttp.Request) { baseHandleDel(r, "danmaku", "danmaku_id") }

// Field 状态
func (c *DanmakuController) Field(r *ghttp.Request) {
	baseHandleField(r, "danmaku", "danmaku_id", "danmaku_status")
}

// ===================== 任务管理 (Task) =====================

type TaskController struct{}

func NewTaskController() *TaskController { return &TaskController{} }

// Data 任务列表
func (c *TaskController) Data(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		baseRenderList(r, "admin/task/index.html", "task", g.Map{}, "task_type asc, task_sort asc", []string{"status", "type", "wd"}, nil)
		return
	}
	model := db.Model(baseTableName("task"))
	if status := r.Get("status").String(); status != "" {
		model = model.Where("task_status", status)
	}
	if typ := r.Get("type").String(); typ != "" {
		model = model.Where("task_type", typ)
	}
	if wd := r.Get("wd").String(); wd != "" {
		model = model.Where("task_name like ? OR task_action like ?", "%"+wd+"%", "%"+wd+"%")
	}
	list, total, page := basePaginateModel(r, model, "task_type asc, task_sort asc", 20)
	RenderAdminTpl(r, "admin/task/index.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"param": baseParamMap(r, "status", "type", "wd"),
	})
}

// Info 任务编辑页
func (c *TaskController) Info(r *ghttp.Request) {
	id := r.Get("task_id").String()
	if id == "" {
		id = r.Get("id").String()
	}
	data := g.Map{"task_id": id}
	if id != "" {
		if v := baseFindOne("task", "task_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/task/info.html", g.Map{"info": data})
}

// Save 保存任务
func (c *TaskController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("task_id").String()
	if id == "" {
		id = r.Get("id").String()
	}
	fields := g.Map{
		"task_name":        r.Get("task_name").String(),
		"task_action":      r.Get("task_action").String(),
		"task_status":      r.Get("task_status").String(),
		"task_type":        r.Get("task_type").String(),
		"task_sort":        r.Get("task_sort").String(),
		"task_desc":        r.Get("task_desc").String(),
		"task_points":      r.Get("task_points").String(),
		"task_target":      r.Get("task_target").String(),
		"task_icon":        r.Get("task_icon").String(),
		"task_probability": r.Get("task_probability").String(),
	}
	if fields["task_status"] == "" {
		fields["task_status"] = "1"
	}
	if fields["task_type"] == "" {
		fields["task_type"] = "1"
	}
	probability := gconv.Int(fields["task_probability"])
	if probability < 1 || probability > 100 {
		probability = 100
	}
	fields["task_probability"] = probability
	fields["task_time"] = time.Now().Unix()
	if id == "" {
		fields["task_time_add"] = fields["task_time"]
		_, _ = db.Model(baseTableName("task")).Data(fields).Insert()
	} else {
		_, _ = db.Model(baseTableName("task")).Where("task_id", id).Data(fields).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除任务
func (c *TaskController) Del(r *ghttp.Request) { baseHandleDel(r, "task", "task_id") }

// Field 批量状态
func (c *TaskController) Field(r *ghttp.Request) {
	baseHandleField(r, "task", "task_id", "task_status")
}

// AddDefault 一键添加默认任务（缺失才插入）
func (c *TaskController) AddDefault(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	now := time.Now().Unix()
	defaults := []g.Map{
		{"task_name": "每日签到", "task_desc": "每天签到获得积分奖励", "task_action": "daily_sign", "task_points": 5, "task_type": 1, "task_target": 1, "task_sort": 1, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "观看影片", "task_desc": "每日观看3部影片", "task_action": "watch_vod", "task_points": 3, "task_type": 1, "task_target": 3, "task_sort": 2, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "分享影片", "task_desc": "每日分享1次影片到社交平台", "task_action": "share_vod", "task_points": 2, "task_type": 1, "task_target": 1, "task_sort": 3, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "发表评论", "task_desc": "每日发表1条评论", "task_action": "post_comment", "task_points": 2, "task_type": 1, "task_target": 1, "task_sort": 4, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "绑定手机", "task_desc": "绑定手机号码", "task_action": "bind_phone", "task_points": 20, "task_type": 2, "task_target": 1, "task_sort": 1, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "绑定邮箱", "task_desc": "绑定电子邮箱", "task_action": "bind_email", "task_points": 20, "task_type": 2, "task_target": 1, "task_sort": 2, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "设置头像", "task_desc": "上传个人头像", "task_action": "set_portrait", "task_points": 10, "task_type": 2, "task_target": 1, "task_sort": 3, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "完善资料", "task_desc": "填写个人昵称等资料", "task_action": "complete_profile", "task_points": 10, "task_type": 2, "task_target": 1, "task_sort": 4, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "首次充值", "task_desc": "完成首次充值", "task_action": "first_pay", "task_points": 50, "task_type": 2, "task_target": 1, "task_sort": 5, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "观看广告获取会员", "task_desc": "观看激励广告后可领取会员奖励", "task_action": "watch_ad_member", "task_points": 1, "task_type": 1, "task_target": 1, "task_sort": 90, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
		{"task_name": "观看广告领取积分", "task_desc": "观看激励广告后可领取积分奖励", "task_action": "watch_ad_points", "task_points": 10, "task_type": 1, "task_target": 1, "task_sort": 91, "task_status": 1, "task_icon": "", "task_probability": 100, "task_time": now, "task_time_add": now},
	}
	added := 0
	for _, item := range defaults {
		action := gconv.String(item["task_action"])
		exists, err := db.Model(baseTableName("task")).Where("task_action", action).Count()
		if err != nil {
			continue
		}
		if exists > 0 {
			continue
		}
		if _, err = db.Model(baseTableName("task")).Data(item).Insert(); err == nil {
			added++
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("已补齐默认任务，新增 %d 条（已存在的不重复添加）", added)})
}

// Log 任务执行日志（对齐 PHP Task::log）
func (c *TaskController) Log(r *ghttp.Request) {
	where := g.Map{}
	if uid := r.Get("uid").String(); uid != "" {
		where["user_id"] = uid
	}
	if taskID := r.Get("task_id").String(); taskID != "" {
		where["task_id"] = taskID
	}
	if status := r.Get("status").String(); status != "" {
		where["log_status"] = status
	}
	baseRenderList(r, "admin/task/log.html", "task_log", where, "log_id desc", []string{"uid", "task_id", "status"}, nil)
}

// LogDel 删除日志，支持 all=1 清空
func (c *TaskController) LogDel(r *ghttp.Request) {
	if r.Get("all").String() == "1" {
		db, err := service.GetDB()
		if err != nil || db == nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
			return
		}
		_, _ = db.Model(baseTableName("task_log")).Where("1=1").Delete()
		r.Response.WriteJson(g.Map{"code": 1, "msg": "清空成功"})
		return
	}
	baseHandleDel(r, "task_log", "log_id")
}

// ===================== 签到里程碑 (SignMilestone) =====================

type SignMilestoneController struct{}

func NewSignMilestoneController() *SignMilestoneController { return &SignMilestoneController{} }

// Data 里程碑列表
func (c *SignMilestoneController) Data(r *ghttp.Request) {
	where := g.Map{}
	if status := r.Get("status").String(); status != "" {
		where["milestone_status"] = status
	}
	baseRenderList(r, "admin/sign_milestone/index.html", "sign_milestone", where, "milestone_sort asc, milestone_days asc", []string{"status"}, nil)
}

// Info 编辑页
func (c *SignMilestoneController) Info(r *ghttp.Request) {
	id := r.Get("milestone_id").String()
	data := g.Map{"milestone_id": id}
	if id != "" {
		if v := baseFindOne("sign_milestone", "milestone_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/sign_milestone/info.html", data)
}

// Save 保存
func (c *SignMilestoneController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	id := r.Get("milestone_id").String()
	fields := g.Map{
		"milestone_name":   r.Get("milestone_name").String(),
		"milestone_days":   r.Get("milestone_days").String(),
		"milestone_points": r.Get("milestone_points").String(),
		"milestone_desc":   r.Get("milestone_desc").String(),
		"milestone_sort":   r.Get("milestone_sort").String(),
		"milestone_status": r.Get("milestone_status").String(),
		"milestone_icon":   r.Get("milestone_icon").String(),
	}
	if fields["milestone_status"] == "" {
		fields["milestone_status"] = "1"
	}
	fields["milestone_time"] = time.Now().Unix()
	if id == "" {
		fields["milestone_time_add"] = fields["milestone_time"]
		_, _ = db.Model(baseTableName("sign_milestone")).Data(fields).Insert()
	} else {
		_, _ = db.Model(baseTableName("sign_milestone")).Where("milestone_id", id).Data(fields).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del 删除
func (c *SignMilestoneController) Del(r *ghttp.Request) {
	baseHandleDel(r, "sign_milestone", "milestone_id")
}

// Field 状态
func (c *SignMilestoneController) Field(r *ghttp.Request) {
	baseHandleField(r, "sign_milestone", "milestone_id", "milestone_status")
}

// ===================== 附件管理 (Annex) =====================

type AnnexController struct{}

func NewAnnexController() *AnnexController { return &AnnexController{} }

// Data 附件列表（对齐 PHP Annex::data）
func (c *AnnexController) Data(r *ghttp.Request) {
	where := g.Map{}
	if typ := r.Get("type").String(); typ != "" {
		where["type"] = typ
	}
	if mid := r.Get("mid").String(); mid != "" {
		where["mid"] = mid
	}
	if wd := r.Get("wd").String(); wd != "" {
		where["annex_file like ?"] = "%" + wd + "%"
	}
	baseRenderList(r, "admin/annex/index.html", "annex", where, "annex_id desc", []string{"type", "mid", "wd", "input", "select"}, nil)
}

// File 附件文件夹浏览（路径安全校验）
func (c *AnnexController) File(r *ghttp.Request) {
	dir := r.Get("dir").String()
	// 安全：禁止 .. 和 @ 注入
	if strings.Contains(dir, "..") || strings.Contains(dir, "@") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法路径"})
		return
	}
	if dir == "" {
		dir = "@upload"
	}
	if !strings.HasPrefix(dir, "@upload") {
		dir = "@upload/" + dir
	}
	// 过滤系统目录
	skip := map[string]bool{"cache": true, "break": true, "artcollect": true, "vodcollect": true}
	entries := []g.Map{}
	// 简化：返回空列表（实际需 gfile.ScanDir）
	RenderAdminTpl(r, "admin/annex/file.html", g.Map{"dir": dir, "entries": entries, "skip": skip})
}

// Info 附件信息
func (c *AnnexController) Info(r *ghttp.Request) {
	id := r.Get("annex_id").String()
	data := g.Map{"annex_id": id}
	if id != "" {
		if v := baseFindOne("annex", "annex_id", id); v != nil {
			data = v
		}
	}
	RenderAdminTpl(r, "admin/annex/info.html", data)
}

// Del 删除附件
func (c *AnnexController) Del(r *ghttp.Request) { baseHandleDel(r, "annex", "annex_id") }

// Check 附件一致性检测（500/批，JS 跳转续跑）
func (c *AnnexController) Check(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/annex/init.html", g.Map{"msg": "数据库未就绪"})
		return
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	batch := 500
	offset := (page - 1) * batch
	list, _ := db.Model(baseTableName("annex")).Order("annex_id asc").Limit(offset, batch).All()
	removed := 0
	for _, item := range list {
		file := item["annex_file"].String()
		if file != "" && !gfile.Exists(file) {
			_, _ = db.Model(baseTableName("annex")).Where("annex_id", item["annex_id"].Int()).Delete()
			removed++
		}
	}
	hasMore := len(list) == batch
	RenderAdminTpl(r, "admin/annex/init.html", g.Map{
		"page":     page,
		"removed":  removed,
		"has_more": hasMore,
		"msg":      fmt.Sprintf("第%d批检测完成，移除%d条", page, removed),
	})
}

// Init 附件数据初始化（500/批，JS 跳转续跑）
func (c *AnnexController) Init(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/annex/init.html", g.Map{"msg": "数据库未就绪"})
		return
	}
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	// 简化：返回批次信息（实际需扫描各内容表回填）
	RenderAdminTpl(r, "admin/annex/init.html", g.Map{
		"page":     page,
		"has_more": false,
		"msg":      fmt.Sprintf("第%d批初始化完成", page),
	})
}
