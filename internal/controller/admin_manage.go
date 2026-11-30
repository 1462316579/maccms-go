package controller

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/consts"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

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
		item = strings.TrimSpace(strings.ToLower(item))
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		result = append(result, item)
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
	db, err := service.GetDB()
	if err != nil || db == nil {
		RenderAdminTpl(r, "admin/admin/index.html", g.Map{
			"list": []g.Map{}, "total": 0, "page": 1,
			"param": baseParamMap(r, "status", "wd"),
		})
		return
	}
	model := db.Model(baseTableName("admin"))
	if status := r.Get("status").String(); status != "" {
		model = model.Where("admin_status", status)
	}
	if wd := strings.TrimSpace(r.Get("wd").String()); wd != "" {
		model = model.Where("admin_name like ?", "%"+wd+"%")
	}
	list, total, page := basePaginateModel(r, model, "admin_id desc", 20)
	for i := range list {
		list[i]["admin_pwd"] = ""
	}
	RenderAdminTpl(r, "admin/admin/index.html", g.Map{
		"list":  list,
		"total": total,
		"page":  page,
		"limit": 20,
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
	RenderAdminTpl(r, "admin/admin/info.html", g.Map{
		"info":    info,
		"menus":   consts.MenuItems,
		"checked": checked,
	})
}

func gconvString(value interface{}) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", value)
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
	if name == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员账号不能为空"})
		return
	}
	id := r.Get("admin_id").Int()
	password := r.Get("admin_pwd").String()
	if id <= 0 && len(password) < 6 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "管理员密码至少 6 位"})
		return
	}

	data := g.Map{
		"admin_name":   name,
		"admin_status": r.Get("admin_status").Int(),
		"admin_auth":   adminAuthString(r),
	}
	if password != "" {
		hashed, hashErr := utils.HashPassword(password)
		if hashErr != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "密码加密失败"})
			return
		}
		data["admin_pwd"] = hashed
	}

	table := baseTableName("admin")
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
	ids := r.Get("ids").String()
	if ids == "" {
		ids = r.Get("id").String()
	}
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少ID"})
		return
	}
	current := r.Session.MustGet("admin_id").Int64()
	for _, raw := range strings.Split(ids, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 {
			continue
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
	if _, err = db.Model(baseTableName("admin")).Where("admin_id in (?)", ids).Delete(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates admin_status, mirroring PHP Admin::field().
func (c *AdminManageController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").String()
	if val == "" {
		val = r.Get("value").String()
	}
	if ids == "" || col != "admin_status" || (val != "0" && val != "1") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库未就绪"})
		return
	}
	if _, err = db.Model(baseTableName("admin")).Where("admin_id in (?)", ids).Data(g.Map{col: val}).Update(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}
