package controller

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/consts"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

const (
	adminNameMinLen     = 4
	adminNameMaxLen     = 30
	adminPasswordMinLen = 6
	adminPasswordMaxLen = 20
)

var adminNamePattern = regexp.MustCompile(`^[A-Za-z0-9]{4,30}$`)

// adminFormatTime renders a PHP unix timestamp for the administrator list.
func adminFormatTime(value interface{}) string {
	ts := gconv.Int64(value)
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// adminRequestIDs normalizes both ids=1,2 and ids[]=1&ids[]=2 forms.
func adminRequestIDs(r *ghttp.Request) []string {
	raw := make([]string, 0, 4)
	raw = append(raw, r.Get("ids").Strings()...)
	raw = append(raw, r.Get("ids[]").Strings()...)
	if len(raw) == 0 {
		if id := strings.TrimSpace(r.Get("id").String()); id != "" {
			raw = append(raw, id)
		}
	}

	result := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			result = append(result, part)
		}
	}
	return result
}

// AdminManageController restores the native PHP-style administrator CRUD.
// Administrator records live in {prefix}admin; admin_id = 1 is super admin.
type AdminManageController struct{}

func NewAdminManageController() *AdminManageController { return &AdminManageController{} }

func adminListItems(r *ghttp.Request) []string {
	items := r.Get("admin_auth[]").Strings()
	if len(items) == 0 {
		items = r.Get("admin_auth").Strings()
	}
	result := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		for _, part := range strings.Split(item, ",") {
			part = strings.TrimSpace(strings.ToLower(part))
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			result = append(result, part)
		}
	}
	// PHP Admin::info() keeps safety/fix together with safety/checkup.
	if seen["safety/checkup"] && !seen["safety/fix"] {
		seen["safety/fix"] = true
		result = append(result, "safety/fix")
	}
	// PHP forces the welcome page permission for every administrator.
	if !seen["index/welcome"] {
		result = append([]string{"index/welcome"}, result...)
	}
	return result
}

func adminAuthString(r *ghttp.Request) string {
	items := adminListItems(r)
	if len(items) == 0 {
		return ""
	}
	return "," + strings.Join(items, ",") + ","
}

// Index renders the administrator list.
func (c *AdminManageController) Index(r *ghttp.Request) {
	adminInfo := g.Map{
		"admin_id":   r.Session.MustGet("admin_id").Int64(),
		"admin_name": r.Session.MustGet("admin_name").String(),
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/admin/index.html", g.Map{
			"title": "管理员",
			"list":  []g.Map{}, "total": 0, "page": 1, "limit": 20,
			"admin": adminInfo,
			"param": baseParamMap(r, "status", "wd"),
		})
		return
	}
	model := db.Model(baseTableName("admin"))
	if status := strings.TrimSpace(r.Get("status").String()); status != "" {
		model = model.Where("admin_status", status)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.Where("admin_name like ?", "%"+wd+"%")
	}
	limit := r.Get("limit").Int()
	if limit < 1 || limit > 100 {
		limit = 20
	}
	list, total, page := basePaginateModel(r, model, "admin_id desc", limit)
	for i := range list {
		list[i]["admin_pwd"] = ""
		list[i]["admin_last_login_time_text"] = adminFormatTime(list[i]["admin_last_login_time"])
		list[i]["admin_last_login_ip_text"] = adminLongToIP(list[i]["admin_last_login_ip"])
	}
	RenderAdminTpl(r, "admin/admin/index.html", g.Map{
		"title": "管理员",
		"list":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"admin": adminInfo,
		"param": baseParamMap(r, "status", "wd"),
	})
}

// Info renders the add/edit form with a permission checkbox tree.
func (c *AdminManageController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{
		"admin_id":     0,
		"admin_name":   "",
		"admin_pwd":    "",
		"admin_status": 1,
		"admin_auth":   "",
	}
	if id > 0 {
		if row := baseFindOne("admin", "admin_id", strconv.Itoa(id)); len(row) > 0 {
			for k, v := range row {
				info[k] = v
			}
		}
	}
	info["admin_pwd"] = ""

	checked := map[string]bool{}
	for _, item := range strings.Split(gconvString(info["admin_auth"]), ",") {
		item = strings.TrimSpace(strings.ToLower(item))
		if item != "" {
			checked[item] = true
		}
	}
	// Every administrator must keep the dashboard permission, matching PHP.
	checked["index/welcome"] = true
	RenderAdminTpl(r, "admin/admin/info.html", g.Map{
		"title":   "管理员",
		"info":    info,
		"menus":   consts.MenuItems,
		"checked": checked,
	})
}

func gconvString(value interface{}) string {
	return gconv.String(value)
}

// Save inserts or updates an administrator. Empty password on edit means
// "keep the current password", matching the PHP admin model.
func (c *AdminManageController) Save(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	name := strings.TrimSpace(r.Get("admin_name").String())
	if !adminNamePattern.MatchString(name) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("管理员账号只能包含字母和数字，长度 %d-%d 位", adminNameMinLen, adminNameMaxLen)})
		return
	}
	id := r.Get("admin_id").Int()
	password := r.Get("admin_pwd").String()
	if id <= 0 && password == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "新增管理员时必须填写密码"})
		return
	}
	if password != "" && (len(password) < adminPasswordMinLen || len(password) > adminPasswordMaxLen) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": fmt.Sprintf("管理员密码长度必须为 %d-%d 位", adminPasswordMinLen, adminPasswordMaxLen)})
		return
	}

	status := 1
	if rawStatus := strings.TrimSpace(r.Get("admin_status").String()); rawStatus != "" {
		if parsed := r.Get("admin_status").Int(); parsed == 0 || parsed == 1 {
			status = parsed
		}
	}
	currentID := r.Session.MustGet("admin_id").Int64()
	if status == 0 && (id == 1 || id == int(currentID)) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不能禁用超级管理员或当前登录账号"})
		return
	}

	table := baseTableName("admin")
	duplicate := db.Model(table).Where("admin_name", name)
	if id > 0 {
		duplicate = duplicate.Where("admin_id <> ?", id)
	}
	if count, countErr := duplicate.Count(); countErr == nil && count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员账号已存在"})
		return
	}

	// Administrator and frontend-user namespaces must not collide.
	userDuplicate := db.Model(baseTableName("user")).Where("user_name", name)
	if count, countErr := userDuplicate.Count(); countErr == nil && count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员用户名不能和用户用户名一样"})
		return
	}

	data := g.Map{
		"admin_name":   name,
		"admin_status": status,
	}
	// admin_id = 1 bypasses permission checks; keep its stored auth untouched so
	// editing the super administrator does not strip its permission string.
	if id != 1 {
		data["admin_auth"] = adminAuthString(r)
	}
	if password != "" {
		hashed, hashErr := utils.HashPassword(password)
		if hashErr != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "密码加密失败"})
			return
		}
		data["admin_pwd"] = hashed
	}

	if id > 0 {
		if _, err = db.Model(table).Where("admin_id", id).Data(data).Update(); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
	} else {
		data["admin_random"] = utils.GenRandomString(32)
		data["admin_login_time"] = 0
		data["admin_login_ip"] = 0
		data["admin_login_num"] = 0
		data["admin_last_login_time"] = 0
		data["admin_last_login_ip"] = 0
		if _, err = db.Model(table).Data(data).Insert(); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// Del deletes administrators but never the current account or admin_id = 1.
func (c *AdminManageController) Del(r *ghttp.Request) {
	idList := adminRequestIDs(r)
	if len(idList) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少ID"})
		return
	}
	current := r.Session.MustGet("admin_id").Int64()
	for _, raw := range idList {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
			return
		}
		if id == 1 || id == current {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "不能删除超级管理员或当前账号"})
			return
		}
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	ids := strings.Join(idList, ",")
	if _, err = db.Model(baseTableName("admin")).Where("admin_id in (?)", ids).Delete(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates admin_status, mirroring PHP Admin::field().
func (c *AdminManageController) Field(r *ghttp.Request) {
	idList := adminRequestIDs(r)
	col := r.Get("col").String()
	val := r.Get("val").String()
	if val == "" {
		val = r.Get("value").String()
	}
	if len(idList) == 0 || col != "admin_status" || (val != "0" && val != "1") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	current := r.Session.MustGet("admin_id").Int64()
	for _, raw := range idList {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
			return
		}
		if val == "0" && (id == 1 || id == current) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "不能禁用超级管理员或当前登录账号"})
			return
		}
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	ids := strings.Join(idList, ",")
	if _, err = db.Model(baseTableName("admin")).Where("admin_id in (?)", ids).Data(g.Map{col: val}).Update(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}
