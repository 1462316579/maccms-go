package controller

import (
	"fmt"
	"regexp"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type DataReplaceController struct{}

func NewDataReplaceController() *DataReplaceController {
	return &DataReplaceController{}
}

var dataReplaceTables = map[string]bool{"vod": true, "art": true, "manga": true}
var fieldNameRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (c *DataReplaceController) Index(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/datareplace/index.html", g.Map{"title": "数据批量替换"})
}

// GetFields 返回表白名单内字段
func (c *DataReplaceController) GetFields(r *ghttp.Request) {
	table := r.Get("table").String()
	if !dataReplaceTables[table] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不允许操作的表"})
		return
	}
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	rows, err := db.DoQuery(r.Context(), nil, "SHOW COLUMNS FROM `"+cfg.Database.Prefix+table+"`")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	result := []interface{}{}
	for _, row := range rows {
		result = append(result, g.Map{"field": row["Field"].String(), "type": row["Type"].String()})
	}
	r.Response.WriteJson(g.Map{"code": 1, "data": result})
}

// DoReplace 执行批量替换
func (c *DataReplaceController) DoReplace(r *ghttp.Request) {
	table := r.Get("table").String()
	field := r.Get("field").String()
	search := r.Get("search").String()
	replace := r.Get("replace").String()

	if table == "" || field == "" || search == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	if !dataReplaceTables[table] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不允许操作的表"})
		return
	}
	if !fieldNameRe.MatchString(field) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "字段名非法"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	fullTable := cfg.Database.Prefix + table

	// 校验字段存在
	cols, err := db.DoQuery(r.Context(), nil, "SHOW COLUMNS FROM `"+fullTable+"`")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	valid := false
	for _, col := range cols {
		if col["Field"].String() == field {
			valid = true
			break
		}
	}
	if !valid {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "字段不存在"})
		return
	}

	// 计数
	cnt, _ := db.Model(fullTable).WhereLike(field, "%"+search+"%").Count()
	if cnt == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "没有匹配的记录"})
		return
	}

	sqlText := fmt.Sprintf("UPDATE `%s` SET `%s` = REPLACE(`%s`, ?, ?) WHERE `%s` LIKE ?", fullTable, field, field, field)
	if _, err := db.DoExec(r.Context(), nil, sqlText, search, replace, "%"+search+"%"); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "替换失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": fmt.Sprintf("成功替换 %d 条记录", cnt)})
}
