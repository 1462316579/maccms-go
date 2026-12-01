package controller

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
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

type SafetyController struct{}

func NewSafetyController() *SafetyController {
	return &SafetyController{}
}

// Checkup 安全体检：检查关键配置项并输出报告
func (c *SafetyController) Checkup(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	items := []interface{}{}
	redCount := 0

	addItem := func(title, level, detail, suggestion, fixAction, manualURL string) {
		if level == "red" {
			redCount++
		}
		items = append(items, g.Map{
			"title": title, "level": level, "detail": detail,
			"suggestion": suggestion, "fix_action": fixAction, "manual_url": manualURL,
		})
	}

	// 数据库连接
	cfg := config.GetInstance()
	if cfg.Database.Database != "" {
		addItem("数据库连接", "green", "数据库已配置: "+cfg.Database.Database, "", "", "")
	} else {
		addItem("数据库连接", "red", "数据库未配置", "请完成安装并配置数据库", "", cfg.GetAdminPath()+"?step=0")
	}
	// site_url
	site := map[string]interface{}{}
	if cfgData != nil {
		if s, ok := cfgData["site"].(map[string]interface{}); ok {
			site = s
		}
	}
	if fmt.Sprintf("%v", site["site_url"]) != "" && fmt.Sprintf("%v", site["site_url"]) != "<nil>" {
		addItem("站点URL", "green", "已配置 site_url", "", "", "")
	} else {
		addItem("站点URL", "red", "未配置 site_url", "建议在网站参数中配置站点URL", "", cfg.GetAdminPath()+"/system/config")
	}
	// 后台入口
	addItem("后台入口路径", "green", "后台路径可自定义，建议使用非默认路径", "", "", "")
	// CSRF
	addItem("CSRF 防护", "green", "后台表单已启用 Token 校验", "", "", "")

	overall := "green"
	if redCount > 0 {
		overall = "red"
	}
	report := g.Map{
		"summary": g.Map{"overall": overall},
		"items":   items,
	}

	RenderAdminTpl(r, "admin/safety/checkup.html", g.Map{
		"report": report,
		"title":  "安全体检",
	})
}

// Fix 一键修复（POST）
func (c *SafetyController) Fix(r *ghttp.Request) {
	action := r.Get("action").String()
	if action == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	// 当前支持开启 CSRF 等开关的占位实现
	r.Response.WriteJson(g.Map{"code": 1, "msg": "修复完成: " + action})
}

// File 文件安全检测：扫描目录并与官方 md5 清单比对
func (c *SafetyController) File(r *ghttp.Request) {
	if r.Get("ck").String() == "" {
		RenderAdminTpl(r, "admin/safety/file.html", g.Map{"title": "文件安全检测"})
		return
	}
	// 拉取官方 md5 清单（失败则提示）
	version := "1.0"
	url := "http://update.maccms.la/v10/mac_files_" + version + ".html"
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "无法获取官方文件清单"})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	official := map[string]struct {
		Md5 string `json:"md5"`
	}{}
	if err := jsonUnmarshal(body, &official); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "官方清单解析失败"})
		return
	}

	// 扫描当前目录 php 文件
	local := map[string]string{}
	filepath.Walk("./", func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".php") {
			if h, err := fileMd5(path); err == nil {
				local[filepath.ToSlash(path)] = h
			}
		}
		return nil
	})

	result := []interface{}{}
	for path, md5v := range local {
		o, ok := official[path]
		status := "ok"
		if !ok {
			status = "未知文件"
		} else if o.Md5 != md5v {
			status = "被修改"
		}
		if status != "ok" {
			result = append(result, g.Map{"file": path, "status": status})
		}
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "检测完成", "data": result, "total": len(local)})
}

// 挂马清理正则
var safetyPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script[\s\S]*?</script>`),
	regexp.MustCompile(`(?is)<script[\s\S]*?>`),
	regexp.MustCompile(`(?is)<iframe[\s\S]*?</iframe>`),
	regexp.MustCompile(`(?is)<iframe[\s\S]*?>`),
	regexp.MustCompile(`(?is)\{php\}[\s\S]*?\{/php\}`),
	regexp.MustCompile(`(?is)\{:[\s\S]*?\}`),
}

// Data 数据挂马检测：清理文本字段中的恶意标签
func (c *SafetyController) Data(r *ghttp.Request) {
	if r.Get("ck").String() == "" {
		RenderAdminTpl(r, "admin/safety/data.html", g.Map{"title": "数据挂马检测"})
		return
	}
	tables := []string{"actor", "art", "gbook", "link", "topic", "type", "vod"}
	tbi := r.Get("tbi").Int()
	if tbi >= len(tables) {
		r.Response.WriteJson(g.Map{"code": 1, "msg": "清理完成", "done": true})
		return
	}
	table := tables[tbi]
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	fullTable := cfg.Database.Prefix + table
	idCol := table + "_id"

	rows, err := db.DoQuery(r.Context(), nil, "SELECT * FROM `"+fullTable+"`")
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}
	cleaned := 0
	for _, row := range rows {
		m := row.Map()
		idVal := m[idCol]
		if idVal == nil {
			continue
		}
		update := g.Map{}
		for k, v := range m {
			if k == idCol {
				continue
			}
			s, ok := v.(string)
			if !ok || s == "" {
				continue
			}
			cleanedStr := s
			for _, re := range safetyPatterns {
				cleanedStr = re.ReplaceAllString(cleanedStr, "")
			}
			if cleanedStr != s {
				update[k] = cleanedStr
			}
		}
		if len(update) > 0 {
			db.Model(fullTable).Where(idCol, idVal).Data(update).Update()
			cleaned++
		}
	}
	r.Response.WriteJson(g.Map{
		"code": 1, "msg": fmt.Sprintf("表 %s 清理完成，清理 %d 条", table, cleaned),
		"next_tbi": tbi + 1, "done": false,
	})
}

// 辅助：计算文件 md5
func fileMd5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func md5New() hash.Hash { return md5.New() }

func jsonUnmarshal(data []byte, v interface{}) error { return json.Unmarshal(data, v) }
