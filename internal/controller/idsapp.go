package controller

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// IdsappController 对齐 PHP addons/idsapp Idsapp 控制器，管理 APP 打包、版本、广告、公告等。
type IdsappController struct{}

func NewIdsappController() *IdsappController {
	return &IdsappController{}
}

// idsappDB 返回数据库连接
func idsappDB() (gdb.DB, error) {
	return service.GetDB()
}

func advertPositionText(position int) string {
	switch position {
	case 0:
		return "首页轮播下方广告"
	case 1:
		return "首页轮播下方图标"
	case 2:
		return "首页轮播"
	case 3:
		return "播放页选集下方"
	case 4:
		return "播放页详情顶部"
	case 5:
		return "播放页评论顶部"
	case 6:
		return "启动页广告"
	default:
		return "未知"
	}
}

func advertUIModeText(mode int) string {
	switch mode {
	case 1:
		return "正常模式"
	case 2:
		return "深色模式"
	default:
		return "不区分"
	}
}

// parseAdminTime 把后台表单的 yyyy-MM-dd HH:mm:ss 转成 Unix 秒；空值返回 0。
func parseAdminTime(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if ts, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err == nil {
		return ts.Unix()
	}
	return gconv.Int64(value)
}

// idsappConfigMap 读取 idsapp_config 表，返回 param_name => value 的映射
func idsappConfigMap() map[string]string {
	result := make(map[string]string)
	db, err := idsappDB()
	if err != nil || db == nil {
		return result
	}
	records, _ := db.Model(config.GetInstance().Database.Prefix + "idsapp_config").All()
	for _, r := range records {
		result[r["param_name"].String()] = r["value"].String()
	}
	return result
}

// idsappConfigValue 读取单个配置值
func idsappConfigValue(name string) string {
	db, err := idsappDB()
	if err != nil || db == nil {
		return ""
	}
	record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_config").Where("param_name", name).One()
	if record == nil {
		return ""
	}
	return record["value"].String()
}

// setappConfigValue 设置单个配置值（不存在则插入）。
func setappConfigValue(name, value string) error {
	db, err := idsappDB()
	if err != nil {
		return err
	}
	if db == nil {
		return fmt.Errorf("数据库连接失败")
	}
	record, err := db.Model(config.GetInstance().Database.Prefix+"idsapp_config").Where("param_name", name).One()
	if err != nil {
		return err
	}
	if len(record) > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_config").Where("id", record["id"].Int()).Update(g.Map{"value": value})
		return err
	}
	_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_config").Data(g.Map{
		"name":       name,
		"desc":       "",
		"param_name": name,
		"value":      value,
	}).Insert()
	return err
}

// ─── 视图页面方法 ──────────────────────────────────────────────

// ViewAppBuildForm 应用打包表单页（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewAppBuildForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	RenderAdminTpl(r, "admin/idsapp/app_build_form.html", g.Map{
		"title":  "应用打包",
		"config": cfg,
	})
}

// ViewPlayerParse 解析规则列表（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewPlayerParse(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/player_parse_list.html", g.Map{
		"title": "解析规则",
	})
}

// ViewDanmuList 弹幕列表（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewDanmuList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/danmu_list.html", g.Map{
		"title": "弹幕管理",
	})
}

// ViewPlayerParseForm 解析规则编辑表单（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewPlayerParseForm(r *ghttp.Request) {
	info := g.Map{"id": 0, "name": "", "url": "", "sort": 0, "status": 0}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			rec, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_player_parse").Where("id", id).One()
			if rec != nil {
				for k, v := range rec {
					info[k] = v
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/player_parse_form.html", g.Map{
		"title": "解析规则",
		"info":  info,
	})
}

// ViewDanmuListJson 弹幕列表JSON（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewDanmuListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 20
	}
	out := g.Map{"code": 0, "msg": "", "count": 0, "data": g.Slice{}}
	db, err := idsappDB()
	if err == nil && db != nil {
		m := db.Model(config.GetInstance().Database.Prefix + "idsapp_danmu")
		total, _ := m.Count()
		rows, _ := m.OrderDesc("id").Page(page, limit).All()
		out["count"] = total
		out["data"] = rows
	}
	r.Response.WriteJson(out)
}

// ViewPlayerParseListJson 解析规则列表JSON（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) ViewPlayerParseListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	if page < 1 {
		page = 1
	}
	limit := r.Get("limit").Int()
	if limit < 1 {
		limit = 20
	}
	out := g.Map{"code": 0, "msg": "", "count": 0, "data": g.Slice{}}
	db, err := idsappDB()
	if err == nil && db != nil {
		m := db.Model(config.GetInstance().Database.Prefix + "idsapp_player_parse")
		total, _ := m.Count()
		rows, _ := m.Page(page, limit).All()
		out["count"] = total
		out["data"] = rows
	}
	r.Response.WriteJson(out)
}

// saveIdsappFormByPrefix 按参数前缀批量保存 idsapp_config
func (c *IdsappController) saveIdsappFormByPrefix(r *ghttp.Request, prefix string) {
	form := r.GetMapStrStr()
	for k, v := range form {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			setappConfigValue(k, v)
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok"})
}

// SaveAppBuildForm 保存 APP 打包配置。
func (c *IdsappController) SaveAppBuildForm(r *ghttp.Request) {
	c.saveIdsappFormByPrefix(r, "build_")
}

// PlayerParseFormSave 新增/编辑解析规则。
func (c *IdsappController) PlayerParseFormSave(r *ghttp.Request) {
	name := strings.TrimSpace(r.Get("name").String())
	url := strings.TrimSpace(r.Get("url").String())
	if name == "" || url == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "名称和规则地址不能为空"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	data := g.Map{
		"name":   name,
		"url":    url,
		"sort":   r.Get("sort").Int(),
		"status": r.Get("status").Int(),
	}
	id := r.Get("id").Int()
	if id > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_player_parse").Where("id", id).Data(data).Update()
	} else {
		_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_player_parse").Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// PlayerParseFormDelete 删除解析规则。
func (c *IdsappController) PlayerParseFormDelete(r *ghttp.Request) {
	ids := strings.Trim(r.Get("ids").String(), ",")
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少 ids"})
		return
	}
	db, err := idsappDB()
	if err == nil && db != nil {
		_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_player_parse").Where("id IN (?)", strings.Split(ids, ",")).Delete()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// PlayerParseFormStatus 修改解析规则状态。
func (c *IdsappController) PlayerParseFormStatus(r *ghttp.Request) {
	ids := strings.Trim(r.Get("ids").String(), ",")
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少 ids"})
		return
	}
	db, err := idsappDB()
	if err == nil && db != nil {
		_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_player_parse").Where("id IN (?)", strings.Split(ids, ",")).
			Data(g.Map{"status": r.Get("status").Int()}).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}

// Upload 处理 APP 后台模板通用图片上传（upload?flag=app）。
func (c *IdsappController) Upload(r *ghttp.Request) {
	file := r.GetUploadFile("file")
	if file == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未选择文件"})
		return
	}
	name := filepath.Base(file.Filename)
	name = strings.ReplaceAll(name, " ", "_")
	day := time.Now().Format("20060102")
	relDir := filepath.ToSlash(filepath.Join("upload", "app", day))
	absDir := filepath.Join("resource", "public", "static", relDir)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建目录失败: " + err.Error()})
		return
	}
	absPath := filepath.Join(absDir, fmt.Sprintf("%d_%s", time.Now().Unix(), name))
	src, err := file.Open()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	defer src.Close()
	out, err := os.Create(absPath)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	defer out.Close()
	if _, err = io.Copy(out, src); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	url := "/static/" + relDir + "/" + filepath.Base(absPath)
	r.Response.WriteJson(g.Map{"code": 1, "msg": "上传成功", "data": g.Map{"file": url}, "url": url})
}

// DanmuFormDelete 删除弹幕（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) DanmuFormDelete(r *ghttp.Request) {
	ids := r.GetForm("ids").String()
	out := g.Map{"code": 1, "msg": "ok"}
	if ids == "" {
		out["code"] = 0
		out["msg"] = "缺少 ids"
		r.Response.WriteJson(out)
		return
	}
	db, err := idsappDB()
	if err == nil && db != nil {
		idList := strings.Split(strings.Trim(ids, ","), ",")
		_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_danmu").Where("id IN (?)", idList).Delete()
	}
	r.Response.WriteJson(out)
}

// DanmuFormStatus 批量切换弹幕状态（缺失方法占位，保证编译与路由匹配）
func (c *IdsappController) DanmuFormStatus(r *ghttp.Request) {
	ids := r.GetForm("ids").String()
	status := r.GetForm("status").Int()
	out := g.Map{"code": 1, "msg": "ok"}
	if ids == "" {
		out["code"] = 0
		out["msg"] = "缺少 ids"
		r.Response.WriteJson(out)
		return
	}
	db, err := idsappDB()
	if err == nil && db != nil {
		idList := strings.Split(strings.Trim(ids, ","), ",")
		_, _ = db.Model(config.GetInstance().Database.Prefix+"idsapp_danmu").Where("id IN (?)", idList).Update(g.Map{"status": status})
	}
	r.Response.WriteJson(out)
}

// ViewVersion 版本管理列表页面
func (c *IdsappController) ViewVersion(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/version_list.html", g.Map{
		"title": "版本管理",
	})
}

// ViewVersionForm 版本表单页面（添加/编辑）
func (c *IdsappController) ViewVersionForm(r *ghttp.Request) {
	info := g.Map{
		"id":              0,
		"version_name":    "",
		"version_code":    "",
		"version_code2":   "",
		"version_code3":   "",
		"download_url":    "",
		"description":     "",
		"is_force":        0,
		"update_platform": 1,
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_update").Where("id", id).One()
			if record != nil {
				versionName := record["version_name"].String()
				parts := strings.Split(versionName, ".")
				info["id"] = record["id"].Int()
				info["version_name"] = versionName
				info["download_url"] = record["download_url"].String()
				info["description"] = record["description"].String()
				info["is_force"] = record["is_force"].Int()
				info["update_platform"] = record["update_platform"].Int()
				if len(parts) >= 3 {
					info["version_code"] = parts[0]
					info["version_code2"] = parts[1]
					info["version_code3"] = parts[2]
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/version_form.html", g.Map{
		"title": "版本管理",
		"info":  info,
	})
}

// ViewSystemForm 系统配置
func (c *IdsappController) ViewSystemForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	userConfig := loadMaccmsConfig()
	if userConfig == nil {
		userConfig = g.Map{}
	}
	// 模块状态优先读 idsapp_config，兼容旧版 maccms_config.json 顶层/app_modules。
	moduleDefaults := map[string]string{
		"system_vod_status":   "1",
		"system_drama_status": "0",
		"system_live_status":  "0",
		"system_novel_status": "0",
		"system_manga_status": "0",
		"system_vpn_check":    "0",
		"system_vod_parse":    "0",
		"system_drama_parse":  "0",
		"system_novel_parse":  "0",
		"system_manga_parse":  "0",
	}
	appModules, _ := userConfig["app_modules"].(map[string]interface{})
	for k, defaultVal := range moduleDefaults {
		if strings.TrimSpace(cfg[k]) != "" {
			continue
		}
		if v := strings.TrimSpace(gconv.String(userConfig[k])); v != "" {
			cfg[k] = v
			continue
		}
		if appModules != nil {
			if v := strings.TrimSpace(gconv.String(appModules[k])); v != "" {
				cfg[k] = v
				continue
			}
		}
		cfg[k] = defaultVal
	}
	if strings.TrimSpace(cfg["system_disclaimer"]) == "" {
		cfg["system_disclaimer"] = gconv.String(userConfig["system_disclaimer"])
	}
	userSection, _ := userConfig["user"].(map[string]interface{})
	if userSection == nil {
		userSection = map[string]interface{}{}
	}
	if strings.TrimSpace(cfg["portrait_status"]) == "" {
		cfg["portrait_status"] = strings.TrimSpace(gconv.String(userSection["portrait_status"]))
		if cfg["portrait_status"] == "" {
			cfg["portrait_status"] = "0"
		}
	}
	if strings.TrimSpace(cfg["portrait"]) == "" {
		cfg["portrait"] = strings.TrimSpace(gconv.String(userSection["portrait"]))
	}
	for _, key := range []string{"reg_phone_sms", "reg_email_sms"} {
		cfg["user_"+key] = gconv.String(userSection[key])
	}
	for _, provider := range []string{"github", "gitee", "google"} {
		key := "oauth_" + provider + "_register"
		if strings.TrimSpace(cfg[key]) == "" {
			cfg[key] = "0"
		}
	}
	RenderAdminTpl(r, "admin/idsapp/system_form.html", g.Map{
		"title":           "系统配置",
		"config":          cfg,
		"oauth_providers": map[string]string{"github": "GitHub", "gitee": "Gitee", "google": "Google"},
	})
}

// ViewAdvertConfigForm 广告配置
func (c *IdsappController) ViewAdvertConfigForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	// Load SDK ad config from idsapp_config table
	db, err := idsappDB()
	sdkCfg := map[string]string{}
	if err == nil && db != nil {
		records, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_config").Where("param_name LIKE ?", "advert_third_%").All()
		for _, r := range records {
			sdkCfg[r["param_name"].String()] = r["value"].String()
		}
	}
	RenderAdminTpl(r, "admin/idsapp/advert_config.html", g.Map{
		"title":   "广告配置",
		"config":  cfg,
		"sdk_cfg": sdkCfg,
	})
}

// ViewAdvertListBanner 自定义广告
func (c *IdsappController) ViewAdvertListBanner(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/advert_list_banner.html", g.Map{
		"title": "自定义广告",
	})
}

// ViewNoticeList 公告管理
func (c *IdsappController) ViewNoticeList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/notice_list.html", g.Map{
		"title": "公告管理",
	})
}

// ViewNoticeForm 公告表单（添加/编辑）
func (c *IdsappController) ViewNoticeForm(r *ghttp.Request) {
	info := g.Map{
		"id":       0,
		"title":    "",
		"intro":    "",
		"content":  "",
		"is_top":   0,
		"sort":     0,
		"status":   0,
		"is_force": 0,
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["title"] = record["title"].String()
				info["intro"] = record["intro"].String()
				info["content"] = record["content"].String()
				info["is_top"] = record["is_top"].Int()
				info["sort"] = record["sort"].Int()
				pf := strings.TrimSpace(record["platform"].String())
				if pf == "" { pf = "mobile,pc,tv" }
				info["platform"] = pf
				info["status"] = record["status"].Int()
				info["is_force"] = record["is_force"].Int()
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/notice_form.html", g.Map{
		"title": "公告管理",
		"info":  info,
	})
}

// ViewPieceList 求片找片
func (c *IdsappController) ViewPieceList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/gbook/idsapp_piece_list.html", g.Map{
		"title": "求片找片",
	})
}

// ViewFeedbackList 意见反馈
func (c *IdsappController) ViewFeedbackList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/gbook/idsapp_feedback_list.html", g.Map{
		"title": "意见反馈",
	})
}

// ViewUpdateList 催更列表
func (c *IdsappController) ViewUpdateList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/update_list.html", g.Map{
		"title": "催更列表",
	})
}

// ViewUserList APP用户列表
func (c *IdsappController) ViewUserList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/user_list.html", g.Map{
		"title": "APP用户",
	})
}

// ViewCommentList 评论列表
func (c *IdsappController) ViewCommentList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/comment_list.html", g.Map{
		"title": "评论列表",
	})
}

// ViewAdvertForm 广告详情表单（添加/编辑）
func (c *IdsappController) ViewAdvertForm(r *ghttp.Request) {
	info := g.Map{
		"id":          0,
		"status":      1,
		"ui_mode":     0,
		"platform":    "mobile,pc,tv",
		"position":    0,
		"name":        "",
		"content":     "",
		"req_content": "",
		"start_time":  "",
		"end_time":    "",
		"sort":        0,
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["status"] = record["status"].Int()
				info["ui_mode"] = record["ui_mode"].Int()
				info["position"] = record["position"].Int()
				info["name"] = record["name"].String()
				info["content"] = record["content"].String()
				info["req_content"] = record["req_content"].String()
				info["req_type"] = record["req_type"].Int()
				info["start_time"] = utils.FormatTime(record["start_time"].Int64())
				info["end_time"] = utils.FormatTime(record["end_time"].Int64())
				info["sort"] = record["sort"].Int()
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/advert_form_banner.html", g.Map{
		"title": "广告详情",
		"info":  info,
	})
}

// ViewAdvertFormSort 广告排序表单
func (c *IdsappController) ViewAdvertFormSort(r *ghttp.Request) {
	info := g.Map{
		"id":   0,
		"sort": 0,
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["sort"] = record["sort"].Int()
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/advert_form_sort.html", g.Map{
		"title": "广告排序",
		"info":  info,
	})
}

// ViewAdvertListStart 开屏广告列表
func (c *IdsappController) ViewAdvertListStart(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/advert_list_start.html", g.Map{
		"title": "开屏广告",
	})
}

// ViewAdvertThird 第三方广告配置
func (c *IdsappController) ViewAdvertThird(r *ghttp.Request) {
	db, err := idsappDB()
	saved := map[string]string{}
	if err == nil && db != nil {
		records, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_config").Where("param_name LIKE ?", "advert_third_%").All()
		for _, r := range records {
			saved[r["param_name"].String()] = r["value"].String()
		}
	}
	adList := []interface{}{
		g.Map{"sdkId": "1", "adOpen": "0", "appId": "", "splashId": "", "bannerId": "", "nativeId": "", "interstitialId": "", "interstitialId2": "", "rewardId": "", "drawId": "", "patchId": "", "ksContentId": ""},
		g.Map{"sdkId": "2", "adOpen": "0", "appId": "", "splashId": "", "bannerId": "", "nativeId": "", "interstitialId": "", "interstitialId2": "", "rewardId": "", "drawId": "", "patchId": "", "ksContentId": ""},
		g.Map{"sdkId": "3", "adOpen": "1", "appId": "", "splashId": "", "bannerId": "", "nativeId": "", "interstitialId": "", "interstitialId2": "", "rewardId": "", "drawId": "", "patchId": "", "ksContentId": ""},
		g.Map{"sdkId": "4", "adOpen": "0", "appId": "", "splashId": "", "bannerId": "", "nativeId": "", "interstitialId": "", "interstitialId2": "", "rewardId": "", "drawId": "", "patchId": "", "ksContentId": ""},
		g.Map{"sdkId": "5", "adOpen": "0", "appId": "", "splashId": "", "bannerId": "", "nativeId": "", "interstitialId": "", "interstitialId2": "", "rewardId": "", "drawId": "", "patchId": "", "ksContentId": ""},
	}
	for i, ad := range adList {
		m := ad.(g.Map)
		sid := m["sdkId"].(string)
		m["adOpen"] = saved["advert_third_adOpen"+sid]
		m["appId"] = saved["advert_third_appId"+sid]
		m["splashId"] = saved["advert_third_splashId"+sid]
		m["bannerId"] = saved["advert_third_bannerId"+sid]
		m["nativeId"] = saved["advert_third_nativeId"+sid]
		m["interstitialId"] = saved["advert_third_interstitialId"+sid]
		m["interstitialId2"] = saved["advert_third_interstitialId2"+sid]
		m["rewardId"] = saved["advert_third_rewardId"+sid]
		m["drawId"] = saved["advert_third_drawId"+sid]
		m["patchId"] = saved["advert_third_patchId"+sid]
		m["ksContentId"] = saved["advert_third_ksContentId"+sid]
		adList[i] = m
	}
	RenderAdminTpl(r, "admin/idsapp/advert_third.html", g.Map{
		"title":   "第三方广告",
		"ad_list": adList,
	})
}

// ViewFeedbackForm 意见反馈表单
func (c *IdsappController) ViewFeedbackForm(r *ghttp.Request) {
	info := g.Map{
		"id":            0,
		"user_name":     "",
		"content":       "",
		"reply_content": "",
		"reply_link":    "",
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_suggest").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["content"] = record["content"].String()
				if record["user_id"].Int() > 0 {
					user, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user").Where("id", record["user_id"].Int()).One()
					if user != nil {
						info["user_name"] = user["user_name"].String()
					}
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/feedback_form.html", g.Map{
		"title": "意见反馈",
		"info":  info,
	})
}

// AppMailboxReply serves the single mailbox reply form for legacy APP records.
func (c *IdsappController) AppMailboxReply(r *ghttp.Request) {
	kind := r.Get("kind").String()
	id := r.Get("id").Int()
	if id <= 0 || (kind != "feedback" && kind != "request") {
		r.Response.WriteStatusExit(400)
		return
	}
	db, err := idsappDB()
	if err != nil {
		r.Response.WriteStatusExit(500)
		return
	}
	table, fromType := "idsapp_user_suggest", 1
	if kind == "request" {
		table, fromType = "idsapp_user_find", 2
	}
	prefix := config.GetInstance().Database.Prefix
	record, err := db.Model(prefix+table).Where("id", id).One()
	if err != nil || len(record) == 0 {
		r.Response.WriteStatusExit(404)
		return
	}
	content, title := record["content"].String(), "反馈"
	if kind == "request" {
		content, title = record["name"].String()+" "+record["remark"].String(), "求片"
	}
	var notice gdb.Record
	if serviceTableExists(r.Context(), db, prefix+"idsapp_user_notice") {
		notice, _ = db.Model(prefix+"idsapp_user_notice").Where("from_id", id).Where("from_type", fromType).Where("user_id", record["user_id"]).OrderDesc("id").One()
	}
	reply, link := "", ""
	if notice != nil {
		reply, link = notice["reply_content"].String(), notice["reply_link"].String()
	}
	RenderAdminTpl(r, "admin/gbook/app_reply.html", g.Map{
		"title": title, "kind": kind, "id": id, "content": content,
		"reply_content": reply, "reply_link": link,
	})
}

func (c *IdsappController) AppMailboxSaveReply(r *ghttp.Request) {
	kind, id := r.Get("kind").String(), r.Get("id").Int()
	if id == 0 {
		parts := strings.Split(r.Get("gbook_id").String(), ":")
		if len(parts) == 3 && parts[0] == "app" {
			kind, id = parts[1], gconv.Int(parts[2])
		}
	}
	replyContent, replyLink := strings.TrimSpace(r.Get("reply_content").String()), strings.TrimSpace(r.Get("reply_link").String())
	if id <= 0 || replyContent == "" || (kind != "feedback" && kind != "request") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	prefix := config.GetInstance().Database.Prefix
	table, fromType := "idsapp_user_suggest", 1
	if kind == "request" {
		table, fromType = "idsapp_user_find", 2
	}
	db, err := idsappDB()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	if !serviceTableExists(r.Context(), db, prefix+"idsapp_user_notice") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "APP 消息表不存在，无法发送回复"})
		return
	}
	record, err := db.Model(prefix+table).Where("id", id).One()
	if err != nil || len(record) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "记录不存在"})
		return
	}
	data := g.Map{"reply_content": replyContent, "reply_link": replyLink, "is_read": 0, "create_time": time.Now().Unix()}
	noticeModel := db.Model(prefix+"idsapp_user_notice").Where("from_id", id).Where("from_type", fromType).Where("user_id", record["user_id"])
	notice, _ := noticeModel.OrderDesc("id").One()
	if notice != nil {
		_, err = db.Model(prefix+"idsapp_user_notice").Where("id", notice["id"]).Data(data).Update()
	} else {
		data["user_id"], data["from_id"], data["from_type"] = record["user_id"], id, fromType
		_, err = db.Model(prefix + "idsapp_user_notice").Data(data).Insert()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "回复保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "回复已保存"})
}

func (c *IdsappController) AppMailboxDelete(r *ghttp.Request) {
	kind := r.Get("kind").String()
	ids := strings.Trim(r.Get("ids").String(), ",")
	id := r.Get("id").Int()
	if ids != "" {
		appIDs := make([]int, 0)
		websiteIDs := make([]string, 0)
		for _, rawID := range strings.Split(ids, ",") {
			if strings.HasPrefix(rawID, "app:") {
				parts := strings.Split(rawID, ":")
				if len(parts) == 3 && (parts[1] == "feedback" || parts[1] == "request") {
					if kind != "" && kind != parts[1] {
						r.Response.WriteJson(g.Map{"code": 0, "msg": "请按类型分别删除"})
						return
					}
					kind = parts[1]
					appIDs = append(appIDs, gconv.Int(parts[2]))
				}
			} else {
				websiteIDs = append(websiteIDs, rawID)
			}
		}
		if len(appIDs) == 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择 APP 反馈或求片记录"})
			return
		}
		if len(appIDs) == 1 {
			id = appIDs[0]
		}
		if len(appIDs) > 0 && kind == "" {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "反馈和求片不能混合批量删除"})
			return
		}
		if len(websiteIDs) > 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请分开删除网站留言与 APP 记录"})
			return
		}
		if len(appIDs) > 1 {
			prefix := config.GetInstance().Database.Prefix
			table, fromType := "idsapp_user_suggest", 1
			if kind == "request" {
				table, fromType = "idsapp_user_find", 2
			}
			db, err := idsappDB()
			if err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
				return
			}
			_, err = db.Model(prefix+table).WhereIn("id", appIDs).Delete()
			if err == nil && serviceTableExists(r.Context(), db, prefix+"idsapp_user_notice") {
				_, err = db.Model(prefix+"idsapp_user_notice").WhereIn("from_id", appIDs).Where("from_type", fromType).Delete()
			}
			if err != nil {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败"})
				return
			}
			r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
			return
		}
	}
	if id <= 0 || (kind != "feedback" && kind != "request") {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	prefix := config.GetInstance().Database.Prefix
	table, fromType := "idsapp_user_suggest", 1
	if kind == "request" {
		table, fromType = "idsapp_user_find", 2
	}
	db, err := idsappDB()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(prefix+table).Where("id", id).Delete()
	if err == nil && serviceTableExists(r.Context(), db, prefix+"idsapp_user_notice") {
		_, err = db.Model(prefix+"idsapp_user_notice").Where("from_id", id).Where("from_type", fromType).Delete()
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// ViewPieceForm 求片找片表单
func (c *IdsappController) ViewPieceForm(r *ghttp.Request) {
	info := g.Map{
		"id":            0,
		"user_name":     "",
		"name":          "",
		"remark":        "",
		"reply_content": "",
		"reply_link":    "",
	}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_find").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["name"] = record["name"].String()
				info["remark"] = record["remark"].String()
				if record["user_id"].Int() > 0 {
					user, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user").Where("id", record["user_id"].Int()).One()
					if user != nil {
						info["user_name"] = user["user_name"].String()
					}
				}
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/piece_form.html", g.Map{
		"title": "求片找片",
		"info":  info,
	})
}

// ViewRankForm 排行榜配置
func (c *IdsappController) ViewRankForm(r *ghttp.Request) {
	var typeList []interface{}
	db, err := idsappDB()
	if err == nil && db != nil {
		typeTable := typeTableByMid(1)
		records, _ := db.Model(typeTable).OrderAsc("type_sort").All()
		for _, record := range records {
			typeList = append(typeList, g.Map{
				"type_id":   record["type_id"].String(),
				"type_name": record["type_name"].String(),
			})
		}
	}
	if typeList == nil {
		typeList = []interface{}{}
	}
	RenderAdminTpl(r, "admin/idsapp/rank_form.html", g.Map{
		"title":     "排行榜配置",
		"type_list": typeList,
	})
}

// ViewRegForm 注册配置
func (c *IdsappController) ViewRegForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	info := g.Map{
		"reg_status":  gconv.Int(cfg["reg_status"]),
		"reg_type":    gconv.Int(cfg["reg_type"]),
		"reg_points":  cfg["reg_points"],
		"reg_vip_day": cfg["reg_vip_day"],
	}
	RenderAdminTpl(r, "admin/idsapp/reg_form.html", g.Map{
		"title": "注册配置",
		"info":  info,
	})
}

// ViewSecretForm 加密接口配置
func (c *IdsappController) ViewSecretForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	apiList := []interface{}{
		g.Map{"key": "search", "name": "搜索", "checked": cfg["app_api_list_config[search]"]},
		g.Map{"key": "index_video", "name": "首页推荐", "checked": cfg["app_api_list_config[index_video]"]},
		g.Map{"key": "nav", "name": "顶部导航", "checked": cfg["app_api_list_config[nav]"]},
		g.Map{"key": "video", "name": "视频列表", "checked": cfg["app_api_list_config[video]"]},
		g.Map{"key": "video_detail", "name": "视频详情", "checked": cfg["app_api_list_config[video_detail]"]},
		g.Map{"key": "register", "name": "注册", "checked": cfg["app_api_list_config[register]"]},
		g.Map{"key": "login", "name": "登录", "checked": cfg["app_api_list_config[login]"]},
		g.Map{"key": "logout", "name": "注销", "checked": cfg["app_api_list_config[logout]"]},
		g.Map{"key": "user_info", "name": "用户详情", "checked": cfg["app_api_list_config[user_info]"]},
		g.Map{"key": "recharge", "name": "充值卡充值", "checked": cfg["app_api_list_config[recharge]"]},
		g.Map{"key": "advert", "name": "广告", "checked": cfg["app_api_list_config[advert]"]},
		g.Map{"key": "notice", "name": "公告消息列表", "checked": cfg["app_api_list_config[notice]"]},
	}
	configMap := g.Map{
		"secret_key": cfg["secret_key"],
	}
	RenderAdminTpl(r, "admin/idsapp/secret_form.html", g.Map{
		"title":    "加密接口",
		"config":   configMap,
		"api_list": apiList,
	})
}

// ViewShareForm 分享配置
func (c *IdsappController) ViewShareForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	info := g.Map{
		"share_domain":       cfg["share_domain"],
		"app_share_img":      cfg["app_share_img"],
		"dowload_url":        cfg["dowload_url"],
		"video_url_template": cfg["video_url_template"],
		"video_share_mode":   gconv.Int(cfg["video_share_mode"]),
	}
	RenderAdminTpl(r, "admin/idsapp/share_form.html", g.Map{
		"title": "分享配置",
		"info":  info,
	})
}

// ViewVipPointsForm 积分配置
func (c *IdsappController) ViewVipPointsForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	info := g.Map{
		"user_reg_points":            cfg["user_reg_points"],
		"user_reg_num":               cfg["user_reg_num"],
		"user_invite_install_points": cfg["user_invite_install_points"],
		"user_invite_install_num":    cfg["user_invite_install_num"],
		"user_invite_reg_points":     cfg["user_invite_reg_points"],
		"user_invite_reg_num":        cfg["user_invite_reg_num"],
	}
	RenderAdminTpl(r, "admin/idsapp/vip_points_form.html", g.Map{
		"title": "积分配置",
		"info":  info,
	})
}

// ViewNavbarForm 导航栏配置
func (c *IdsappController) ViewNavbarForm(r *ghttp.Request) {
	cfg := idsappConfigMap()
	bannerList := []interface{}{
		g.Map{"name": "1-首页", "check": "true"},
		g.Map{"name": "2-排行榜", "check": "true"},
		g.Map{"name": "3-发现/专题", "check": "true"},
		g.Map{"name": "4-我的", "check": "true"},
	}
	configMap := g.Map{
		"discovery_url": cfg["discovery_url"],
	}
	RenderAdminTpl(r, "admin/idsapp/navbar_form.html", g.Map{
		"title":       "导航栏配置",
		"config":      configMap,
		"banner_list": bannerList,
	})
}

// ─── JSON 数据接口 ──────────────────────────────────────────────

// ViewVersionListJson 版本列表数据
func (c *IdsappController) ViewVersionListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_update")
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":              record["id"].Int(),
			"version_name":    record["version_name"].String(),
			"version_code":    record["version_code"].Int(),
			"download_url":    record["download_url"].String(),
			"app_size":        record["app_size"].Float64(),
			"description":     record["description"].String(),
			"is_force":        record["is_force"].Int(),
			"update_platform": record["update_platform"].Int(),
			"create_time":     record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewNoticeListJson 公告列表数据
func (c *IdsappController) ViewNoticeListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_notice")
	title := r.Get("title").String()
	isTop := r.Get("is_top").String()
	status := r.Get("status").String()
	if title != "" {
		model = model.WhereLike("title", "%"+title+"%")
	}
	if isTop != "" {
		model = model.Where("is_top", isTop)
	}
	if status != "" {
		model = model.Where("status", status)
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":          record["id"].Int(),
			"title":       record["title"].String(),
			"intro":       record["intro"].String(),
			"content":     record["content"].String(),
			"create_time": record["create_time"].Int(),
			"is_top":      record["is_top"].Int(),
			"sort":        record["sort"].Int(),
			"status":      record["status"].Int(),
			"is_force":    record["is_force"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewAdvertListJson 广告列表数据
func (c *IdsappController) ViewAdvertListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_advert")
	if name := r.Get("name").String(); name != "" {
		model = model.WhereLike("name", "%"+name+"%")
	}
	if status := r.Get("status").String(); status != "" {
		model = model.Where("status", status)
	}
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":            record["id"].Int(),
			"name":          record["name"].String(),
			"position":      record["position"].Int(),
			"position_text": advertPositionText(record["position"].Int()),
			"content":       record["content"].String(),
			"pic":           record["content"].String(),
			"req_type":      record["req_type"].Int(),
			"req_content":   record["req_content"].String(),
			"start_time":    utils.FormatTime(record["start_time"].Int64()),
			"end_time":      utils.FormatTime(record["end_time"].Int64()),
			"status":        record["status"].Int(),
			"sort":          record["sort"].Int(),
			"ui_mode":       record["ui_mode"].Int(),
			"ui_mode_text":  advertUIModeText(record["ui_mode"].Int()),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewPieceListJson 求片找片列表数据
func (c *IdsappController) ViewPieceListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	prefix := config.GetInstance().Database.Prefix
	model := db.Model(prefix + "idsapp_user_find")
	if name := r.Get("name").String(); name != "" {
		model = model.WhereLike("name", "%"+name+"%")
	}
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		userID := record["user_id"].Int()
		userName := ""
		if userID > 0 {
			user, _ := db.Model(prefix+"idsapp_user").Where("id", userID).One()
			if user != nil {
				userName = user["user_name"].String()
			}
		}
		replyContent := ""
		notice, _ := db.Model(prefix+"idsapp_user_notice").Where("from_id", record["id"].Int()).Where("from_type", 2).OrderDesc("id").One()
		if notice != nil {
			replyContent = notice["reply_content"].String()
		}
		list = append(list, g.Map{
			"id":            record["id"].Int(),
			"user_id":       userID,
			"user_name":     userName,
			"name":          record["name"].String(),
			"remark":        record["remark"].String(),
			"reply_content": replyContent,
			"create_time":   record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewFeedbackListJson 意见反馈列表数据
func (c *IdsappController) ViewFeedbackListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	prefix := config.GetInstance().Database.Prefix
	model := db.Model(prefix + "idsapp_user_suggest")
	if content := r.Get("content").String(); content != "" {
		model = model.WhereLike("content", "%"+content+"%")
	}
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		userID := record["user_id"].Int()
		userName := ""
		if userID > 0 {
			user, _ := db.Model(prefix+"idsapp_user").Where("id", userID).One()
			if user != nil {
				userName = user["user_name"].String()
			}
		}
		replyContent := ""
		notice, _ := db.Model(prefix+"idsapp_user_notice").Where("from_id", record["id"].Int()).Where("from_type", 1).OrderDesc("id").One()
		if notice != nil {
			replyContent = notice["reply_content"].String()
		}
		list = append(list, g.Map{
			"id":            record["id"].Int(),
			"user_id":       userID,
			"user_name":     userName,
			"content":       record["content"].String(),
			"reply_content": replyContent,
			"create_time":   record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewUpdateListJson 催更列表数据
func (c *IdsappController) ViewUpdateListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_request_update")
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":          record["id"].Int(),
			"vod_id":      record["vod_id"].Int(),
			"user_id":     record["user_id"].Int(),
			"update_time": record["update_time"].Int(),
			"times":       record["times"].Int(),
			"content":     record["content"].String(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewUserListJson APP用户列表数据
func (c *IdsappController) ViewUserListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_user")
	wd := r.Get("wd").String()
	if wd != "" {
		model = model.WhereLike("user_name", "%"+wd+"%")
	}
	status := r.Get("status").String()
	if status != "" {
		model = model.Where("status", status)
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":          record["id"].Int(),
			"status":      record["status"].Int(),
			"user_name":   record["user_name"].String(),
			"user_avatar": record["user_avatar"].String(),
			"create_time": record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewCommentListJson 评论列表数据
func (c *IdsappController) ViewCommentListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_vod_comment")
	status := r.Get("status").String()
	if status != "" {
		model = model.Where("status", status)
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":          record["id"].Int(),
			"status":      record["status"].Int(),
			"user_id":     record["user_id"].Int(),
			"vod_id":      record["vod_id"].Int(),
			"comment":     record["comment"].String(),
			"create_time": record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ─── 保存方法 ──────────────────────────────────────────────

// SaveSystemForm 保存系统配置
func (c *IdsappController) SaveSystemForm(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	params := r.GetMap()
	configData := loadMaccmsConfig()
	if configData == nil {
		configData = g.Map{}
	}
	userSection, _ := configData["user"].(map[string]interface{})
	if userSection == nil {
		userSection = g.Map{}
	}
	for k, v := range params {
		if k == "__token__" {
			continue
		}
		value := gconv.String(v)
		if k == "user_reg_phone_sms" || k == "user_reg_email_sms" {
			userSection[strings.TrimPrefix(k, "user_")] = value
			continue
		}
		if err := setappConfigValue(k, value); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		// 兼容旧版：模块状态/免责声明/第三方注册开关同时写入 maccms_config.json，
		// 避免其他读取路径或旧数据导致前端显示未开启。
		if k == "system_disclaimer" || k == "system_vpn_check" ||
			(strings.HasPrefix(k, "system_") && (strings.HasSuffix(k, "_status") || strings.HasSuffix(k, "_parse"))) ||
			(strings.HasPrefix(k, "oauth_") && strings.HasSuffix(k, "_register")) {
			configData[k] = value
		}
	}
	configData["user"] = userSection
	if err := saveMaccmsConfig(configData); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	ResetMaccmsConfigCache()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// SaveAdvertConfigForm 保存广告配置
func (c *IdsappController) SaveAdvertConfigForm(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	params := r.GetMap()
	for k, v := range params {
		if k == "__token__" {
			continue
		}
		if err := setappConfigValue(k, gconv.String(v)); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

// SaveVersionForm 保存版本
func (c *IdsappController) SaveVersionForm(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	vc1 := r.Get("version_code").String()
	vc2 := r.Get("version_code2").String()
	vc3 := r.Get("version_code3").String()
	versionName := fmt.Sprintf("%s.%s.%s", vc1, vc2, vc3)
	versionCode := gconv.Int(vc1)

	data := g.Map{
		"version_name":    versionName,
		"version_code":    versionCode,
		"download_url":    r.Get("download_url").String(),
		"description":     r.Get("description").String(),
		"is_force":        r.Get("is_force").Int(),
		"update_platform": r.Get("update_platform").Int(),
		"create_time":     time.Now().Unix(),
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}

	if id > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_update").Where("id", id).Update(data)
	} else {
		_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_update").Insert(data)
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "保存成功"})
}

// SaveNoticeForm 保存公告
func (c *IdsappController) SaveNoticeForm(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	data := g.Map{
		"title":       r.Get("title").String(),
		"intro":       r.Get("intro").String(),
		"content":     r.Get("content").String(),
		"is_top":      r.Get("is_top").Int(),
		"sort":        r.Get("sort").Int(),
		"status":      r.Get("status").Int(),
		"is_force":    r.Get("is_force").Int(),
		"create_time": time.Now().Unix(),
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}

	if id > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).Update(data)
	} else {
		_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_notice").Insert(data)
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "保存成功"})
}

// ─── 删除方法 ──────────────────────────────────────────────

// VersionFormDelete 删除版本
func (c *IdsappController) VersionFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择数据"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_update").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "删除成功"})
}

// NoticeFormDelete 删除公告
func (c *IdsappController) NoticeFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择数据"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "删除成功"})
}

// NoticeFormStatusDisable 禁用公告
func (c *IdsappController) NoticeFormStatusDisable(r *ghttp.Request) {
	c.noticeFormStatus(r, 0)
}

// NoticeFormStatusEnable 启用公告
func (c *IdsappController) NoticeFormStatusEnable(r *ghttp.Request) {
	c.noticeFormStatus(r, 1)
}

func (c *IdsappController) noticeFormStatus(r *ghttp.Request, status int) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择数据"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").WhereIn("id", gconv.SliceAny(idArr)).Update(g.Map{"status": status})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "操作成功"})
}

// ViewCustomMenuList 自定义菜单列表页面
func (c *IdsappController) ViewCustomMenuList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/custom_menu_list.html", g.Map{
		"title": "自定义菜单管理",
	})
}

// ViewCustomMenuListJson 自定义菜单列表数据
func (c *IdsappController) ViewCustomMenuListJson(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_custom_menu")
	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderAsc("sort").OrderDesc("id").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		list = append(list, g.Map{
			"id":          record["id"].Int(),
			"name":        record["name"].String(),
			"icon":        record["icon"].String(),
			"url":         record["url"].String(),
			"sort":        record["sort"].Int(),
			"status":      record["status"].Int(),
			"create_time": record["create_time"].Int(),
		})
	}
	if list == nil {
		list = []interface{}{}
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "", "count": total, "data": list})
}

// ViewCustomMenuForm 自定义菜单表单页面
func (c *IdsappController) ViewCustomMenuForm(r *ghttp.Request) {
	id := r.Get("id").Int()
	info := g.Map{"id": 0, "name": "", "icon": "", "url": "", "sort": 0, "status": 1}

	if id > 0 {
		db, _ := idsappDB()
		if db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_custom_menu").Where("id", id).One()
			if record != nil {
				info = g.Map{
					"id":     record["id"].Int(),
					"name":   record["name"].String(),
					"icon":   record["icon"].String(),
					"url":    record["url"].String(),
					"sort":   record["sort"].Int(),
					"status": record["status"].Int(),
				}
			}
		}
	}

	RenderAdminTpl(r, "admin/idsapp/custom_menu_form.html", g.Map{
		"title": "自定义菜单",
		"info":  info,
	})
}

// SaveCustomMenuForm 保存自定义菜单表单
func (c *IdsappController) SaveCustomMenuForm(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}

	id := r.Get("id").Int()
	name := r.Get("name").String()
	icon := r.Get("icon").String()
	url := r.Get("url").String()
	sort := r.Get("sort").Int()
	status := r.Get("status").Int()

	if name == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "菜单名称不能为空"})
		return
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}

	data := g.Map{
		"name":   name,
		"icon":   icon,
		"url":    url,
		"sort":   sort,
		"status": status,
	}

	if id > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_custom_menu").Where("id", id).Data(data).Update()
	} else {
		data["create_time"] = time.Now().Unix()
		_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_custom_menu").Data(data).Insert()
	}

	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "保存成功"})
}

// CustomMenuDelete 删除自定义菜单
func (c *IdsappController) CustomMenuDelete(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_custom_menu").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "删除成功"})
}

// CustomMenuStatus 更新自定义菜单状态
func (c *IdsappController) CustomMenuStatus(r *ghttp.Request) {
	ids := r.Get("ids").String()
	status := r.Get("status").Int()

	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_custom_menu").WhereIn("id", gconv.SliceAny(idArr)).Update(g.Map{"status": status})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "操作成功"})
}

// UpdateFormDelete 删除催更记录
func (c *IdsappController) UpdateFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择数据"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_request_update").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": "删除成功"})
}

// CheckUpdate 检查idsapp插件更新
func (c *IdsappController) CheckUpdate(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "已是最新版本",
		"data": g.Map{
			"is_update":   0,
			"new_version": "1.0.0",
		},
	})
}

// Update 执行idsapp插件更新
func (c *IdsappController) Update(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{
		"code": 0,
		"msg":  "更新成功",
	})
}

// ─── 公告排序/置顶 ──────────────────────────────────────────

// ViewNoticeSort 公告排序页面
func (c *IdsappController) ViewNoticeSort(r *ghttp.Request) {
	info := g.Map{"id": 0, "sort": 0}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["sort"] = record["sort"].Int()
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/notice_form_sort.html", g.Map{
		"title": "排序",
		"info":  info,
	})
}

// ViewNoticeTop 公告置顶页面
func (c *IdsappController) ViewNoticeTop(r *ghttp.Request) {
	info := g.Map{"id": 0, "is_top": 0}
	id := r.Get("id").Int()
	if id > 0 {
		db, err := idsappDB()
		if err == nil && db != nil {
			record, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).One()
			if record != nil {
				info["id"] = record["id"].Int()
				info["is_top"] = record["is_top"].Int()
			}
		}
	}
	RenderAdminTpl(r, "admin/idsapp/notice_form_top.html", g.Map{
		"title": "置顶",
		"info":  info,
	})
}

// NoticeFormSaveSort 保存公告排序
func (c *IdsappController) NoticeFormSaveSort(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).Update(g.Map{"sort": r.Get("sort").Int()})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// NoticeFormSaveTop 保存公告置顶
func (c *IdsappController) NoticeFormSaveTop(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_notice").Where("id", id).Update(g.Map{"is_top": r.Get("is_top").Int()})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ─── 广告保存/删除/状态 ──────────────────────────────────────

// AdvertFormSave 保存广告
func (c *IdsappController) AdvertFormSave(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	platform := strings.TrimSpace(r.Get("platform").String())
	if platform == "" {
		// 兼容：从数组/多值获取
		plats := r.Get("platform[]").Strings()
		if len(plats) > 0 { platform = strings.Join(plats, ",") }
	}
	if platform == "" { platform = "mobile,pc,tv" }
	data := g.Map{
		"name":        r.Get("name").String(),
		"platform":    platform,
		"position":    r.Get("position").Int(),
		"ui_mode":     r.Get("ui_mode").Int(),
		"content":     r.Get("content").String(),
		"req_type":    r.Get("req_type").Int(),
		"req_content": r.Get("req_content").String(),
		"sort":        r.Get("sort").Int(),
		"status":      r.Get("status").Int(),
		"start_time":  parseAdminTime(r.Get("start_time").String()),
		"end_time":    parseAdminTime(r.Get("end_time").String()),
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	if id > 0 {
		_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").Where("id", id).Update(data)
	} else {
		_, err = db.Model(config.GetInstance().Database.Prefix + "idsapp_advert").Insert(data)
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// AdvertFormSaveSort 保存广告排序
func (c *IdsappController) AdvertFormSaveSort(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").Where("id", id).Update(g.Map{"sort": r.Get("sort").Int()})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// AdvertFormDelete 删除广告
func (c *IdsappController) AdvertFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// AdvertFormStatusEnable 广告启用
func (c *IdsappController) AdvertFormStatusEnable(r *ghttp.Request) {
	c.advertFormStatus(r, 1)
}

// AdvertFormStatusDisable 广告禁用
func (c *IdsappController) AdvertFormStatusDisable(r *ghttp.Request) {
	c.advertFormStatus(r, 0)
}

func (c *IdsappController) advertFormStatus(r *ghttp.Request, status int) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_advert").WhereIn("id", gconv.SliceAny(idArr)).Update(g.Map{"status": status})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ─── 评论删除/状态 ──────────────────────────────────────────

// CommentFormDelete 删除评论
func (c *IdsappController) CommentFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_vod_comment").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// CommentFormStatusEnable 评论通过
func (c *IdsappController) CommentFormStatusEnable(r *ghttp.Request) {
	c.commentFormStatus(r, 1)
}

// CommentFormStatusDisable 评论驳回
func (c *IdsappController) CommentFormStatusDisable(r *ghttp.Request) {
	c.commentFormStatus(r, 2)
}

func (c *IdsappController) commentFormStatus(r *ghttp.Request, status int) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_vod_comment").WhereIn("id", gconv.SliceAny(idArr)).Update(g.Map{"status": status})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ─── 用户删除/状态 ──────────────────────────────────────────

// UserFormDelete 删除用户
func (c *IdsappController) UserFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_user").WhereIn("id", gconv.SliceAny(idArr)).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "删除失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// UserFormStatusEnable 用户启用（status=0）
func (c *IdsappController) UserFormStatusEnable(r *ghttp.Request) {
	c.userFormStatus(r, 0)
}

// UserFormStatusDisable 用户禁用（status=1）
func (c *IdsappController) UserFormStatusDisable(r *ghttp.Request) {
	c.userFormStatus(r, 1)
}

func (c *IdsappController) userFormStatus(r *ghttp.Request, status int) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	_, err = db.Model(config.GetInstance().Database.Prefix+"idsapp_user").WhereIn("id", gconv.SliceAny(idArr)).Update(g.Map{"status": status})
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ─── 求片/反馈 保存/删除 ────────────────────────────────────

// PieceFormDelete 删除求片
func (c *IdsappController) PieceFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	for _, idStr := range idArr {
		idVal := gconv.Int64(idStr)
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_find").Where("id", idVal).Delete()
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("from_id", idVal).Where("from_type", 2).Delete()
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// PieceFormSave 保存求片回复
func (c *IdsappController) PieceFormSave(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	replyContent := r.Get("reply_content").String()
	if id <= 0 || replyContent == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	findRecord, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_find").Where("id", id).One()
	if findRecord == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "记录不存在"})
		return
	}
	userID := findRecord["user_id"].Int()
	noticeRecord, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("from_id", id).Where("from_type", 2).One()
	replyLink := r.Get("reply_link").String()
	if noticeRecord != nil {
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("id", noticeRecord["id"]).Update(g.Map{
			"reply_content": replyContent,
			"reply_link":    replyLink,
			"is_read":       0,
			"create_time":   time.Now().Unix(),
		})
	} else {
		db.Model(config.GetInstance().Database.Prefix + "idsapp_user_notice").Insert(g.Map{
			"user_id":       userID,
			"from_id":       id,
			"from_type":     2,
			"reply_content": replyContent,
			"reply_link":    replyLink,
			"create_time":   time.Now().Unix(),
		})
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// FeedbackFormDelete 删除反馈
func (c *IdsappController) FeedbackFormDelete(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	idArr := strings.Split(ids, ",")
	for _, idStr := range idArr {
		idVal := gconv.Int64(idStr)
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_suggest").Where("id", idVal).Delete()
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("from_id", idVal).Where("from_type", 1).Delete()
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// FeedbackFormSave 保存反馈回复
func (c *IdsappController) FeedbackFormSave(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	id := r.Get("id").Int()
	replyContent := r.Get("reply_content").String()
	if id <= 0 || replyContent == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
		return
	}
	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}
	suggestRecord, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_suggest").Where("id", id).One()
	if suggestRecord == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "记录不存在"})
		return
	}
	userID := suggestRecord["user_id"].Int()
	noticeRecord, _ := db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("from_id", id).Where("from_type", 1).One()
	replyLink := r.Get("reply_link").String()
	if noticeRecord != nil {
		db.Model(config.GetInstance().Database.Prefix+"idsapp_user_notice").Where("id", noticeRecord["id"]).Update(g.Map{
			"reply_content": replyContent,
			"reply_link":    replyLink,
			"is_read":       0,
			"create_time":   time.Now().Unix(),
		})
	} else {
		db.Model(config.GetInstance().Database.Prefix + "idsapp_user_notice").Insert(g.Map{
			"user_id":       userID,
			"from_id":       id,
			"from_type":     1,
			"reply_content": replyContent,
			"reply_link":    replyLink,
			"create_time":   time.Now().Unix(),
		})
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ─── 配置保存方法（各配置子表单） ────────────────────────────

// SaveVipPointsForm 保存积分配置。表单字段名与查看页一致（user_*），不再额外加前缀。
func (c *IdsappController) SaveVipPointsForm(r *ghttp.Request) {
	c.saveConfigForm(r, "")
}

// SaveRankForm 保存排行配置
func (c *IdsappController) SaveRankForm(r *ghttp.Request) {
	c.saveConfigForm(r, "rank")
}

// SaveRegForm 保存注册配置。表单字段名与查看页一致（reg_*），不再额外加前缀。
func (c *IdsappController) SaveRegForm(r *ghttp.Request) {
	c.saveConfigForm(r, "")
}

// SaveSecretForm 保存密钥配置
func (c *IdsappController) SaveSecretForm(r *ghttp.Request) {
	c.saveConfigForm(r, "secret")
}

// SaveShareForm 保存分享配置
func (c *IdsappController) SaveShareForm(r *ghttp.Request) {
	c.saveConfigForm(r, "share")
}

// SaveNavbarForm 保存导航栏配置
func (c *IdsappController) SaveNavbarForm(r *ghttp.Request) {
	c.saveConfigForm(r, "navbar")
}

// SaveAdvertThirdForm 保存第三方广告配置
func (c *IdsappController) SaveAdvertThirdForm(r *ghttp.Request) {
	c.saveConfigForm(r, "advert_third")
}

// saveConfigForm 通用配置保存：将表单字段逐一写入 idsapp_config 表
func (c *IdsappController) saveConfigForm(r *ghttp.Request, prefix string) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "参数错误"})
		return
	}
	params := r.GetMap()
	for k, v := range params {
		if k == "__token__" {
			continue
		}
		configKey := k
		if prefix != "" {
			configKey = fmt.Sprintf("%s_%s", prefix, k)
		}
		setappConfigValue(configKey, gconv.String(v))
	}
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ClearSystemCache 清除系统缓存
func (c *IdsappController) ClearSystemCache(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": ""})
}

// ── 一起看(Watch Room) 管理方法 ──────────────────────────────

// ViewWatchRoomList 一起看房间列表页面
func (c *IdsappController) ViewWatchRoomList(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/idsapp/view_watch_room_list.html", g.Map{
		"title": "一起看",
	})
}

// ViewWatchRoomListJson 一起看房间列表JSON数据
func (c *IdsappController) ViewWatchRoomListJson(r *ghttp.Request) {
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

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败", "count": 0, "data": []interface{}{}})
		return
	}

	model := db.Model(config.GetInstance().Database.Prefix + "idsapp_watch_room")
	if wd != "" {
		model = model.WhereLike("room_name", "%"+wd+"%")
	}
	if status != "" {
		model = model.Where("status", status)
	}

	total, _ := model.Count()
	offset := (page - 1) * limit
	records, _ := model.OrderDesc("create_time").Limit(limit).Offset(offset).All()

	var list []interface{}
	for _, record := range records {
		item := g.Map{
			"id":              record["id"].Int(),
			"room_name":       record["room_name"].String(),
			"vod_id":          record["vod_id"].Int(),
			"vod_name":        record["vod_name"].String(),
			"creator_id":      record["creator_id"].Int(),
			"creator_name":    record["creator_name"].String(),
			"max_users":       record["max_users"].Int(),
			"current_users":   record["current_users"].Int(),
			"status":          record["status"].Int(),
			"online_count":    GetWatchRoomHub().GetRoomOnlineCount(record["id"].Int()),
			"create_time":     record["create_time"].Int64(),
			"create_time_str": utils.FormatTime(record["create_time"].Int64()),
		}
		list = append(list, item)
	}
	if list == nil {
		list = []interface{}{}
	}

	r.Response.WriteJson(g.Map{
		"code":  0,
		"msg":   "",
		"count": total,
		"data":  list,
	})
}

// WatchRoomDelete 删除一起看房间
func (c *IdsappController) WatchRoomDelete(r *ghttp.Request) {
	ids := r.Get("ids").String()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择要删除的记录"})
		return
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}

	for _, idStr := range strings.Split(ids, ",") {
		idStr = strings.TrimSpace(idStr)
		if idStr == "" {
			continue
		}
		id := gconv.Int(idStr)
		if id > 0 {
			db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", id).Delete()
		}
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "删除成功"})
}

// WatchRoomStatus 修改房间状态
func (c *IdsappController) WatchRoomStatus(r *ghttp.Request) {
	ids := r.Get("ids").String()
	status := r.Get("val").Int()
	if ids == "" {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "请选择要操作的记录"})
		return
	}

	db, err := idsappDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "数据库连接失败"})
		return
	}

	for _, idStr := range strings.Split(ids, ",") {
		idStr = strings.TrimSpace(idStr)
		if idStr == "" {
			continue
		}
		id := gconv.Int(idStr)
		if id > 0 {
			db.Model(config.GetInstance().Database.Prefix+"idsapp_watch_room").Where("id", id).Update(g.Map{"status": status})
		}
	}

	r.Response.WriteJson(g.Map{"code": 0, "msg": "操作成功"})
}

// ApiDisclaimer 返回系统免责声明（用户协议内容）及APP基础配置
func (c *IdsappController) ApiDisclaimer(r *ghttp.Request) {
	disclaimer := ""
	cfg := idsappConfigMap()
	disclaimer = strings.TrimSpace(gconv.String(cfg["system_disclaimer"]))
	userConfig := loadMaccmsConfig()
	if disclaimer == "" && userConfig != nil {
		disclaimer = strings.TrimSpace(gconv.String(userConfig["system_disclaimer"]))
	}
	portrait := strings.TrimSpace(gconv.String(cfg["portrait"]))
	portraitStatus := strings.TrimSpace(gconv.String(cfg["portrait_status"]))
	bgImage := strings.TrimSpace(gconv.String(cfg["bg_image"]))
	bgImageStatus := strings.TrimSpace(gconv.String(cfg["bg_image_status"]))
	regPhoneSms := strings.TrimSpace(gconv.String(cfg["user_reg_phone_sms"]))
	regEmailSms := strings.TrimSpace(gconv.String(cfg["user_reg_email_sms"]))
	if userConfig != nil {
		if us, ok := userConfig["user"].(map[string]interface{}); ok {
			if portrait == "" {
				portrait = strings.TrimSpace(gconv.String(us["portrait"]))
			}
			if portraitStatus == "" {
				portraitStatus = strings.TrimSpace(gconv.String(us["portrait_status"]))
			}
			if bgImage == "" {
				bgImage = strings.TrimSpace(gconv.String(us["bg_image"]))
			}
			if bgImageStatus == "" {
				bgImageStatus = strings.TrimSpace(gconv.String(us["bg_image_status"]))
			}
			if regPhoneSms == "" {
				regPhoneSms = strings.TrimSpace(gconv.String(us["reg_phone_sms"]))
			}
			if regEmailSms == "" {
				regEmailSms = strings.TrimSpace(gconv.String(us["reg_email_sms"]))
			}
		}
	}
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "ok",
		"data": g.Map{
			"disclaimer":      disclaimer,
			"portrait":        portrait,
			"portrait_status": portraitStatus,
			"bg_image":        bgImage,
			"bg_image_status": bgImageStatus,
			"reg_phone_sms":   regPhoneSms,
			"reg_email_sms":   regEmailSms,
		},
	})
}

