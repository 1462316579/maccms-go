package controller

import (
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// ipToLong converts an IPv4 string to its int64 representation (ip2long).
// Returns 0 for invalid or non-IPv4 addresses.
func ipToLong(ipStr string) int64 {
	parts := strings.Split(ipStr, ".")
	if len(parts) != 4 {
		return 0
	}
	var result int64
	for _, p := range parts {
		var n int64
		for _, c := range p {
			if c < '0' || c > '9' {
				return 0
			}
			n = n*10 + int64(c-'0')
			if n > 255 {
				return 0
			}
		}
		result = result*256 + n
	}
	return result
}

func longToIp(n int64) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.%d", (n>>24)&0xff, (n>>16)&0xff, (n>>8)&0xff, n&0xff)
}

// ApiUserLogin 用户登录
func (c *ApiController) ApiUserLogin(r *ghttp.Request) {
	userName := r.Get("user_name").String()
	userPwd := r.Get("user_pwd").String()

	if userName == "" || userPwd == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名或密码不能为空"})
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
	tableName := cfg.Database.Prefix + "user"

	record, err := db.Model(tableName).
		Where("user_name", userName).
		Where("user_status", 1).
		One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名或密码错误"})
		return
	}

	storedPwd := record["user_pwd"].String()
	if !utils.VerifyPassword(userPwd, storedPwd) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名或密码错误"})
		return
	}

	userId := record["user_id"].Int()
	nowTs := time.Now().Unix()

	loginNum := record["user_login_num"].Int()
	_, _ = db.Model(tableName).Where("user_id", userId).Data(g.Map{
		"user_login_ip":   ipToLong(r.GetClientIp()),
		"user_login_time": nowTs,
		"user_login_num":  loginNum + 1,
	}).Update()

	r.Session.Set("user_id", userId)
	r.Session.Set("user_name", record["user_name"].String())
	r.Session.Set("user_login_time", nowTs)

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "登录成功",
		"info": g.Map{
			"user_id":        userId,
			"user_name":      record["user_name"].String(),
			"user_nick_name": record["user_nick_name"].String(),
			"user_email":     record["user_email"].String(),
			"user_phone":     record["user_phone"].String(),
			"group_id":       record["group_id"].Int(),
			"user_points":    record["user_points"].Int(),
			"user_exp":       0,
			"user_reg_time":  record["user_reg_time"].Int(),
			"user_portrait":  record["user_portrait"].String(),
		},
	})
}

// ApiUserRegister 用户注册
func (c *ApiController) ApiUserRegister(r *ghttp.Request) {
	userName := r.Get("user_name").String()
	userPwd := r.Get("user_pwd").String()
	userPwd2 := r.Get("user_pwd2").String()
	userEmail := r.Get("user_email").String()
	userPhone := r.Get("user_phone").String()

	if userName == "" || userPwd == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名或密码不能为空"})
		return
	}

	if userPwd != userPwd2 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "两次输入的密码不一致"})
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
	tableName := cfg.Database.Prefix + "user"

	count, _ := db.Model(tableName).Where("user_name", userName).Count()
	if count > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "用户名已存在"})
		return
	}
	if adminCount, _ := db.Model(cfg.Database.Prefix+"admin").Where("admin_name", userName).Count(); adminCount > 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "账号已存在"})
		return
	}

	nowTs := time.Now().Unix()
	hashedPwd, err := utils.HashPassword(userPwd)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "密码加密失败"})
		return
	}
	_, err = db.Model(tableName).Data(g.Map{
		"user_name":        userName,
		"user_pwd":         hashedPwd,
		"user_email":       userEmail,
		"user_phone":       userPhone,
		"user_nick_name":   "",
		"user_status":      1,
		"group_id":         "1",
		"user_points":      0,
		"user_reg_time":    nowTs,
		"user_reg_ip":      ipToLong(r.GetClientIp()),
		"user_invite_code": utils.GenRandomString(8),
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "注册失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "注册成功"})
}

// ApiUserLogout 用户登出
func (c *ApiController) ApiUserLogout(r *ghttp.Request) {
	r.Session.Remove("user_id")
	r.Session.Remove("user_name")
	r.Response.WriteJson(g.Map{"code": 1, "msg": "已退出"})
}

// ApiUserGetInfo 获取当前用户信息
func (c *ApiController) ApiUserGetInfo(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "user"

	record, err := db.Model(tableName).Where("user_id", userId).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "获取成功",
		"info": g.Map{
			"user_id":           record["user_id"].Int(),
			"user_name":         record["user_name"].String(),
			"user_nick_name":    record["user_nick_name"].String(),
			"user_email":        record["user_email"].String(),
			"user_phone":        record["user_phone"].String(),
			"user_qq":           record["user_qq"].String(),
			"group_id":          record["group_id"].Int(),
			"user_points":       record["user_points"].Int(),
			"user_exp":          0,
			"user_invite_code":  record["user_invite_code"].String(),
			"user_invite_count": record["user_invite_count"].Int(),
			"user_reg_time":     record["user_reg_time"].Int(),
			"user_status":       record["user_status"].Int(),
			"user_portrait":     record["user_portrait"].String(),
		},
	})
}

// ApiUserUpdateInfo 更新用户资料
func (c *ApiController) ApiUserUpdateInfo(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "user"

	record, err := db.Model(tableName).Where("user_id", userId).One()
	if err != nil || record == nil {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	updateData := g.Map{
		"user_nick_name": r.Get("user_nick_name").String(),
		"user_email":     r.Get("user_email").String(),
		"user_phone":     r.Get("user_phone").String(),
		"user_qq":        r.Get("user_qq").String(),
	}

	oldPwd := r.Get("user_old_pwd").String()
	newPwd := r.Get("user_new_pwd").String()
	if newPwd != "" {
		if !utils.VerifyPassword(oldPwd, record["user_pwd"].String()) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "旧密码错误"})
			return
		}
		hashedNewPwd, err := utils.HashPassword(newPwd)
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "密码加密失败"})
			return
		}
		updateData["user_pwd"] = hashedNewPwd
	}

	_, err = db.Model(tableName).Where("user_id", userId).Data(updateData).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
}

// ApiUserGetList 用户列表
func (c *ApiController) ApiUserGetList(r *ghttp.Request) {
	offset := r.Get("offset").Int()
	limit := r.Get("limit").Int()
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	result := g.Map{
		"offset": offset,
		"limit":  limit,
		"total":  0,
		"rows":   make([]g.Map, 0),
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "user"

	model := db.Model(tableName)

	if id := r.Get("id").Int(); id > 0 {
		model = model.Where("user_id", id)
	}
	if groupId := r.Get("group_id").Int(); groupId > 0 {
		model = model.Where("group_id", groupId)
	}
	if phone := r.Get("phone").String(); phone != "" {
		model = model.WhereLike("user_phone", "%"+phone+"%")
	}
	if qq := r.Get("qq").String(); qq != "" {
		model = model.WhereLike("user_qq", "%"+qq+"%")
	}
	if email := r.Get("email").String(); email != "" {
		model = model.WhereLike("user_email", "%"+email+"%")
	}
	if nickname := r.Get("nickname").String(); nickname != "" {
		model = model.WhereLike("user_nick_name", "%"+nickname+"%")
	}
	if name := r.Get("name").String(); name != "" {
		model = model.WhereLike("user_name", "%"+name+"%")
	}
	if timeStart := r.Get("time_start").Int(); timeStart > 0 {
		model = model.Where("user_reg_time >= ?", timeStart)
	}
	if timeEnd := r.Get("time_end").Int(); timeEnd > 0 {
		model = model.Where("user_reg_time <= ?", timeEnd)
	}

	total, _ := model.Count()
	result["total"] = total

	orderby := r.Get("orderby").String()
	orderField := "user_id"
	orderDir := "desc"
	if orderby != "" {
		parts := strings.Fields(orderby)
		if len(parts) >= 1 {
			orderField = parts[0]
		}
		if len(parts) >= 2 && strings.ToLower(parts[1]) == "asc" {
			orderDir = "asc"
		}
	}

	query := model
	if orderDir == "asc" {
		query = query.OrderAsc(orderField)
	} else {
		query = query.OrderDesc(orderField)
	}

	records, err := query.Limit(limit).Offset(offset).All()
	if err == nil {
		rows := make([]g.Map, 0, len(records))
		for _, record := range records {
			rows = append(rows, g.Map{
				"user_id":        record["user_id"].Int(),
				"user_name":      record["user_name"].String(),
				"user_nick_name": record["user_nick_name"].String(),
				"user_phone":     record["user_phone"].String(),
				"user_reg_time":  record["user_reg_time"].Int(),
			})
		}
		result["rows"] = rows
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiUserGetDetail 用户详情
func (c *ApiController) ApiUserGetDetail(r *ghttp.Request) {
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	info := g.Map{}

	if utils.IsInstalled() {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			tableName := cfg.Database.Prefix + "user"

			record, err := db.Model(tableName).
				Where("user_id", id).
				Where("user_status", 1).
				One()
			if err == nil && record != nil {
				info = g.Map{
					"user_id":          record["user_id"].Int(),
					"user_name":        record["user_name"].String(),
					"user_nick_name":   record["user_nick_name"].String(),
					"user_email":       record["user_email"].String(),
					"user_phone":       record["user_phone"].String(),
					"user_qq":          record["user_qq"].String(),
					"group_id":         record["group_id"].Int(),
					"user_points":      record["user_points"].Int(),
					"user_reg_time":    record["user_reg_time"].Int(),
					"user_login_time":  record["user_login_time"].Int(),
					"user_invite_code": record["user_invite_code"].String(),
					"user_portrait":    record["user_portrait"].String(),
				}
			}
		}
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": info})
}

// ApiUserGetUlog 用户行为日志
func (c *ApiController) ApiUserGetUlog(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	result := g.Map{
		"page":  page,
		"limit": limit,
		"total": 0,
		"list":  make([]g.Map, 0),
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "ulog"

	model := db.Model(tableName).Where("user_id", userId)

	if ulogType := r.Get("type").Int(); ulogType > 0 {
		model = model.Where("ulog_type", ulogType)
	}
	if mid := r.Get("mid").Int(); mid > 0 {
		model = model.Where("ulog_mid", mid)
	}

	total, _ := model.Count()
	result["total"] = total

	offset := (page - 1) * limit
	records, err := model.OrderDesc("ulog_time").Limit(limit).Offset(offset).All()
	if err == nil {
		list := make([]g.Map, 0, len(records))
		for _, record := range records {
			list = append(list, g.Map{
				"ulog_id":   record["ulog_id"].Int(),
				"user_id":   record["user_id"].Int(),
				"ulog_mid":  record["ulog_mid"].Int(),
				"ulog_type": record["ulog_type"].Int(),
				"ulog_rid":  record["ulog_rid"].Int(),
				"ulog_sid":  record["ulog_sid"].Int(),
				"ulog_nid":  record["ulog_nid"].Int(),
				"ulog_time": record["ulog_time"].Int(),
			})
		}
		result["list"] = list
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}

// ApiUserAddUlog 添加行为日志
func (c *ApiController) ApiUserAddUlog(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	mid := r.Get("mid").Int()
	rid := r.Get("rid").Int()
	ulogType := r.Get("type").Int()
	sid := r.Get("sid").Int()
	nid := r.Get("nid").Int()

	if mid <= 0 || rid <= 0 || ulogType <= 0 {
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
	tableName := cfg.Database.Prefix + "ulog"

	_, err = db.Model(tableName).Data(g.Map{
		"user_id":   userId,
		"ulog_mid":  mid,
		"ulog_type": ulogType,
		"ulog_rid":  rid,
		"ulog_sid":  sid,
		"ulog_nid":  nid,
		"ulog_time": time.Now().Unix(),
	}).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "添加失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "添加成功"})
}

// ApiUserDelUlog 删除行为日志
func (c *ApiController) ApiUserDelUlog(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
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
	tableName := cfg.Database.Prefix + "ulog"

	all := r.Get("all").Int()
	ulogType := r.Get("type").Int()

	if all == 1 && ulogType > 0 {
		_, err = db.Model(tableName).
			Where("user_id", userId).
			Where("ulog_type", ulogType).
			Delete()
	} else {
		ids := r.Get("ids").Ints()
		if len(ids) == 0 {
			if ulogId := r.Get("ulog_id").Int(); ulogId > 0 {
				ids = []int{ulogId}
			}
		}
		if len(ids) == 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
			return
		}
		_, err = db.Model(tableName).
			Where("user_id", userId).
			WhereIn("ulog_id", ids).
			Delete()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// ApiUserGetFavoritesStatus 批量检查收藏状态
func (c *ApiController) ApiUserGetFavoritesStatus(r *ghttp.Request) {
	userId := r.Session.MustGet("user_id").Int()
	if userId <= 0 {
		r.Response.WriteJson(g.Map{"code": 1401, "msg": "请先登录"})
		return
	}

	vodIds := r.Get("vod_ids").String()
	mid := r.Get("mid").Int()
	if mid <= 0 {
		mid = 1
	}
	ulogType := r.Get("ulog_type").Int()
	if ulogType <= 0 {
		ulogType = 2
	}

	result := g.Map{
		"total": 0,
		"rows":  make([]g.Map, 0),
	}

	if vodIds == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	if !utils.IsInstalled() {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	cfg := config.GetInstance()
	tableName := cfg.Database.Prefix + "ulog"

	idStrs := strings.Split(vodIds, ",")
	ids := make([]int, 0, len(idStrs))
	for _, s := range idStrs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		n := 0
		valid := true
		for _, c := range s {
			if c < '0' || c > '9' {
				valid = false
				break
			}
			n = n*10 + int(c-'0')
		}
		if valid && n > 0 {
			ids = append(ids, n)
		}
	}

	if len(ids) == 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
		return
	}

	records, _ := db.Model(tableName).
		Where("user_id", userId).
		Where("ulog_mid", mid).
		Where("ulog_type", ulogType).
		WhereIn("ulog_rid", ids).
		All()

	favMap := make(map[int]g.Map)
	for _, record := range records {
		rid := record["ulog_rid"].Int()
		favMap[rid] = g.Map{
			"rid":     rid,
			"is_fav":  1,
			"ulog_id": record["ulog_id"].Int(),
		}
	}

	rows := make([]g.Map, 0, len(ids))
	for _, id := range ids {
		if fav, ok := favMap[id]; ok {
			rows = append(rows, fav)
		} else {
			rows = append(rows, g.Map{
				"rid":     id,
				"is_fav":  0,
				"ulog_id": 0,
			})
		}
	}

	result["total"] = len(rows)
	result["rows"] = rows

	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "info": result})
}
