package controller

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type UserController struct{}

func NewUserController() *UserController {
	return &UserController{}
}

func (c *UserController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	wd := r.Get("wd").String()
	status := r.Get("status").String()
	group := r.Get("group").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "user"
		model := db.Model(tableName)

		if status == "0" || status == "1" {
			model = model.Where("user_status", status)
		}
		if group != "" {
			model = model.Where("group_id", group)
		}
		if wd != "" {
			model = model.WhereLike("user_name", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("user_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			item := g.Map{
				"user_id":                 record["user_id"].String(),
				"user_name":               record["user_name"].String(),
				"user_pwd":                record["user_pwd"].String(),
				"user_status":             record["user_status"].String(),
				"user_group_id":           record["user_group_id"].String(),
				"group_id":                record["group_id"].String(),
				"user_points":             record["user_points"].String(),
				"user_invite_code":        record["user_invite_code"].String(),
				"user_invite_count":       record["user_invite_count"].String(),
				"user_invite_reward_time": record["user_invite_reward_time"].String(),
				"user_login_time":         record["user_login_time"].String(),
				"user_login_ip":           record["user_login_ip"].String(),
				"user_login_num":          record["user_login_num"].String(),
				"user_portrait":           record["user_portrait"].String(),
				"user_nickname":           record["user_nickname"].String(),
				"user_email":              record["user_email"].String(),
				"user_mobile":             record["user_mobile"].String(),
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	// Build pagination URL with {page}/{limit} placeholders
	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	if wd != "" {
		params.Set("wd", wd)
	}
	if status != "" {
		params.Set("status", status)
	}
	if group != "" {
		params.Set("group", group)
	}
	curURL := config.GetInstance().GetAdminPath() + "/user/data?" + params.Encode()

	RenderAdminTpl(r, "admin/user/index.html", g.Map{
		"list":       list,
		"total":      total,
		"page":       page,
		"limit":      limit,
		"group_list": loadGroupList(),
		"cur_url":    curURL,
	})
}

func (c *UserController) Info(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "user"
			record, err := db.Model(tableName).Where("user_id", id).One()
			if err == nil && record != nil {
				for k, v := range record {
					info[k] = v.String()
				}
			}
		}
	}

	if len(info) == 0 {
		info["user_id"] = "0"
		info["user_status"] = "0"
	}

	RenderAdminTpl(r, "admin/user/info.html", g.Map{
		"info":       info,
		"group_list": loadGroupList(),
	})
}

func (c *UserController) Save(r *ghttp.Request) {
	id := r.Get("user_id").Int()
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "user"

	userName := strings.TrimSpace(r.Get("user_name").String())
	if userName == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名不能为空"})
		return
	}

	// A frontend username must not collide with an administrator account.
	adminDuplicate := db.Model(baseTableName("admin")).Where("admin_name", userName)
	if count, countErr := adminDuplicate.Count(); countErr == nil && count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "账号已存在"})
		return
	}

	// Collect group_id[] checkboxes into comma-separated string
	groupIDs := r.Get("group_id[]").Strings()
	groupIDStr := strings.Join(groupIDs, ",")

	data := g.Map{
		"user_name":     userName,
		"user_nickname": r.Get("user_nickname").String(),
		"user_email":    r.Get("user_email").String(),
		"user_mobile":   r.Get("user_mobile").String(),
		"user_points":   r.Get("user_points").Int(),
		"group_id":      groupIDStr,
		"user_portrait": r.Get("user_portrait").String(),
	}

	if id > 0 {
		updateData := g.Map{
			"user_nickname": data["user_nickname"],
			"user_email":    data["user_email"],
			"user_mobile":   data["user_mobile"],
			"user_points":   data["user_points"],
			"group_id":      data["group_id"],
			"user_portrait": data["user_portrait"],
		}
		// Update status
		updateData["user_status"] = r.Get("user_status").Int()

		// Do not rename a frontend user onto another user or admin name.
		userDuplicate := db.Model(tableName).Where("user_name", userName).Where("user_id <> ?", id)
		if count, countErr := userDuplicate.Count(); countErr == nil && count > 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名已存在"})
			return
		}
		updateData["user_name"] = userName

		pwd := r.Get("user_pwd").String()
		if pwd != "" {
			updateData["user_pwd"] = utils.Md5Hash(pwd)
		}
		_, err = db.Model(tableName).Where("user_id", id).Data(updateData).Update()
	} else {
		userDuplicate := db.Model(tableName).Where("user_name", userName)
		if count, countErr := userDuplicate.Count(); countErr == nil && count > 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名已存在"})
			return
		}
		pwd := r.Get("user_pwd").String()
		if pwd == "" {
			pwd = "123456"
		}
		data["user_pwd"] = utils.Md5Hash(pwd)
		data["user_status"] = r.Get("user_status").Int()
		data["user_reg_time"] = time.Now().Unix()
		data["user_login_num"] = 0
		_, err = db.Model(tableName).Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *UserController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Ints()
	if len(ids) == 0 {
		id := r.Get("id").Int()
		if id > 0 {
			ids = []int{id}
		}
	}

	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "user"
	_, err = db.Model(tableName).WhereIn("user_id", ids).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field updates a single field value (for toggle switches)
func (c *UserController) Field(r *ghttp.Request) {
	ids := r.Get("ids").String()
	col := r.Get("col").String()
	val := r.Get("val").Int()

	if ids == "" || col == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "user"
	idList := strings.Split(ids, ",")
	_, err = db.Model(tableName).WhereIn("user_id", idList).Data(g.Map{col: val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// GenerateInviteCode generates invite codes for selected users
func (c *UserController) GenerateInviteCode(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择用户"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "user"
	for _, id := range ids {
		code := fmt.Sprintf("%s%d", utils.GenRandomString(6), time.Now().Unix())
		db.Model(tableName).Where("user_id", id).Data(g.Map{"user_invite_code": code}).Update()
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "邀请码生成成功"})
}
