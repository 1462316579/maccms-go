package controller

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type DatabaseController struct{}

func NewDatabaseController() *DatabaseController {
	return &DatabaseController{}
}

var dbNameRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// backupDir 备份目录
func backupDir() string {
	dir := "runtime/backup"
	if !fileExists(dir) {
		os.MkdirAll(dir, 0755)
	}
	return dir
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Index 备份页（列出数据表）/ 还原页（列出备份文件）
func (c *DatabaseController) Index(r *ghttp.Request) {
	group := r.Get("group").String()
	if group == "import" {
		r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/database/import")
		return
	}
	r.Response.RedirectTo(config.GetInstance().GetAdminPath() + "/database/export")
}

// Export GET 列出所有表；POST 执行备份
func (c *DatabaseController) Export(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	if r.Method == "POST" {
		tables := r.Get("ids").Strings()
		if len(tables) == 0 {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要备份的表"})
			return
		}
		if err := c.doBackup(r, tables); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "备份失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "备份成功"})
		return
	}

	rows, _ := db.DoQuery(r.Context(), nil, "SHOW TABLE STATUS")
	list := []interface{}{}
	for _, row := range rows {
		list = append(list, g.Map{
			"Name":    row["Name"].String(),
			"Engine":  row["Engine"].String(),
			"Rows":    row["Rows"].String(),
			"Comment": row["Comment"].String(),
		})
	}
	RenderAdminTpl(r, "admin/database/export.html", g.Map{
		"list":  list,
		"title": "数据库备份",
		"cfg":   cfg,
	})
}

// doBackup 将指定表导出为单个 .sql 文件
func (c *DatabaseController) doBackup(r *ghttp.Request, tables []string) error {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("数据库连接失败")
	}
	fname := time.Now().Format("20060102-150405") + "-1.sql"
	path := filepath.Join(backupDir(), fname)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	w.WriteString("-- MacCMS Go Backup\n-- " + time.Now().Format("2006-01-02 15:04:05") + "\n\n")
	for _, t := range tables {
		if !dbNameRe.MatchString(t) {
			return fmt.Errorf("表名非法: %s", t)
		}
		// 表结构
		createRows, err := db.DoQuery(r.Context(), nil, "SHOW CREATE TABLE `"+t+"`")
		if err != nil {
			return err
		}
		if len(createRows) > 0 {
			createSQL := createRows[0]["Create Table"].String()
			if createSQL == "" {
				createSQL = createRows[0]["Create View"].String()
			}
			w.WriteString("DROP TABLE IF EXISTS `" + t + "`;\n")
			w.WriteString(createSQL + ";\n\n")
		}
		// 表数据
		dataRows, err := db.DoQuery(r.Context(), nil, "SELECT * FROM `"+t+"`")
		if err != nil {
			return err
		}
		for _, row := range dataRows {
			m := row.Map()
			cols := make([]string, 0, len(m))
			vals := make([]string, 0, len(m))
			for k, v := range m {
				cols = append(cols, "`"+k+"`")
				if v == nil {
					vals = append(vals, "NULL")
				} else {
					s := fmt.Sprintf("%v", v)
					s = strings.ReplaceAll(s, "\\", "\\\\")
					s = strings.ReplaceAll(s, "'", "\\'")
					vals = append(vals, "'"+s+"'")
				}
			}
			w.WriteString("INSERT INTO `" + t + "` (" + strings.Join(cols, ",") + ") VALUES (" + strings.Join(vals, ",") + ");\n")
		}
		w.WriteString("\n")
	}
	return nil
}

// Import GET 列出备份文件；POST 执行还原
func (c *DatabaseController) Import(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	if r.Method == "POST" {
		file := r.Get("file").String()
		if file == "" || !dbNameRe.MatchString(strings.TrimSuffix(file, ".sql")) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "文件名非法"})
			return
		}
		path := filepath.Join(backupDir(), file)
		if err := c.doRestore(r, path); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "还原失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "还原成功"})
		return
	}

	entries, _ := os.ReadDir(backupDir())
	list := []interface{}{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		fi, _ := e.Info()
		size := int64(0)
		mtime := ""
		if fi != nil {
			size = fi.Size()
			mtime = fi.ModTime().Format("2006-01-02 15:04:05")
		}
		list = append(list, g.Map{
			"name": e.Name(),
			"size": size,
			"time": mtime,
		})
	}
	RenderAdminTpl(r, "admin/database/import.html", g.Map{
		"list":  list,
		"title": "数据库还原",
	})
}

// doRestore 执行 SQL 文件还原
func (c *DatabaseController) doRestore(r *ghttp.Request, path string) error {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("数据库连接失败")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024)
	var stmt strings.Builder
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		stmt.WriteString(line)
		stmt.WriteString("\n")
		if strings.HasSuffix(trimmed, ";") {
			s := strings.TrimSpace(stmt.String())
			stmt.Reset()
			if s == "" {
				continue
			}
			if _, err := db.DoExec(r.Context(), nil, s); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// Optimize 优化表
func (c *DatabaseController) Optimize(r *ghttp.Request) {
	c.tableOp(r, "OPTIMIZE")
}

// Repair 修复表
func (c *DatabaseController) Repair(r *ghttp.Request) {
	c.tableOp(r, "REPAIR")
}

func (c *DatabaseController) tableOp(r *ghttp.Request, op string) {
	tables := r.Get("ids").Strings()
	if len(tables) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择表"})
		return
	}
	for _, t := range tables {
		if !dbNameRe.MatchString(t) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "表名非法"})
			return
		}
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	quoted := "`" + strings.Join(tables, "`,`") + "`"
	if _, err := db.DoExec(r.Context(), nil, op+" TABLE "+quoted); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": op + " 失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": op + " 成功"})
}

// Del 删除备份文件
func (c *DatabaseController) Del(r *ghttp.Request) {
	files := r.Get("ids").Strings()
	if len(files) == 0 {
		files = r.Get("file").Strings()
	}
	if len(files) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择文件"})
		return
	}
	for _, f := range files {
		base := filepath.Base(f)
		if !strings.HasSuffix(base, ".sql") {
			continue
		}
		os.Remove(filepath.Join(backupDir(), base))
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Columns 返回表字段信息
func (c *DatabaseController) Columns(r *ghttp.Request) {
	table := r.Get("table").String()
	if table == "" || !dbNameRe.MatchString(table) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "表名非法"})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	rows, err := db.DoQuery(r.Context(), nil, "SHOW COLUMNS FROM `"+table+"`")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	list := []interface{}{}
	for _, row := range rows {
		list = append(list, row.Map())
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "获取成功", "data": list})
}

// Sql GET 渲染执行页；POST 执行 SQL
func (c *DatabaseController) Sql(r *ghttp.Request) {
	if r.Method != "POST" {
		RenderAdminTpl(r, "admin/database/sql.html", g.Map{"title": "执行SQL语句"})
		return
	}
	sqlText := strings.TrimSpace(r.Get("sql").String())
	if sqlText == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "SQL 不能为空"})
		return
	}
	for _, kw := range []string{"into dumpfile", "into outfile", "load_file"} {
		if strings.Contains(strings.ToLower(sqlText), kw) {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "包含禁止的关键字"})
			return
		}
	}
	cfg := config.GetInstance()
	sqlText = strings.ReplaceAll(sqlText, "{pre}", cfg.Database.Prefix)

	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	if strings.HasPrefix(strings.ToLower(sqlText), "select") {
		rows, err := db.DoQuery(r.Context(), nil, sqlText)
		if err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
			return
		}
		list := []interface{}{}
		for _, row := range rows {
			list = append(list, row.Map())
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "查询成功", "data": list})
		return
	}
	if _, err := db.DoExec(r.Context(), nil, sqlText); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "执行成功"})
}

// Rep GET 渲染批量替换页；POST 执行 REPLACE
func (c *DatabaseController) Rep(r *ghttp.Request) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	if r.Method == "POST" {
		table := r.Get("table").String()
		field := r.Get("field").String()
		findstr := r.Get("findstr").String()
		tostr := r.Get("tostr").String()
		if !dbNameRe.MatchString(table) || !dbNameRe.MatchString(field) || findstr == "" {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "参数非法"})
			return
		}
		where := strings.TrimSpace(r.Get("where").String())
		whereSql := ""
		if where != "" {
			if strings.ContainsAny(where, ";\"") || strings.Contains(strings.ToLower(where), "drop ") {
				r.Response.WriteJson(g.Map{"code": 0, "msg": "WHERE 条件非法"})
				return
			}
			whereSql = " AND (" + where + ")"
		}
		sqlText := fmt.Sprintf("UPDATE `%s` SET `%s`=REPLACE(`%s`, ?, ?) WHERE 1=1%s", table, field, field, whereSql)
		if _, err := db.DoExec(r.Context(), nil, sqlText, findstr, tostr); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "执行成功"})
		return
	}
	rows, _ := db.DoQuery(r.Context(), nil, "SHOW TABLE STATUS")
	list := []interface{}{}
	for _, row := range rows {
		list = append(list, g.Map{"Name": row["Name"].String()})
	}
	RenderAdminTpl(r, "admin/database/rep.html", g.Map{
		"list":  list,
		"title": "数据批量替换",
	})
}

// UploadStorage 占位：对象存储上传需 S3 配置，未配置时提示
func (c *DatabaseController) UploadStorage(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{"code": 0, "msg": "对象存储未配置"})
}
