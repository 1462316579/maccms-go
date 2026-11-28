package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type TemplateController struct{}

func NewTemplateController() *TemplateController {
	return &TemplateController{}
}

const tplRoot = "./template"

// 安全路径：把 .@template@xxx 转为 ./template/xxx，并禁止越界
func tplSafePath(path string) (string, bool) {
	path = strings.ReplaceAll(path, "\\", "")
	if path == "" {
		path = ".@template"
	}
	if !strings.HasPrefix(path, ".@template") {
		path = ".@template"
	}
	if strings.Count(path, ".@") > 1 {
		return "", false
	}
	real := strings.ReplaceAll(path, "@", "/")
	real = strings.Replace(real, ".@", tplRoot, 1)
	// 防止目录穿越
	clean := filepath.Clean(real)
	if !strings.HasPrefix(clean, filepath.Clean(tplRoot)) {
		return "", false
	}
	return real, true
}

// Index 模板文件浏览
func (c *TemplateController) Index(r *ghttp.Request) {
	path := r.Get("path").String()
	if path == "" {
		path = ".@template"
	}
	real, ok := tplSafePath(path)
	if !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法路径"})
		return
	}
	uppath := path
	if idx := strings.LastIndex(path, "@"); idx >= 0 {
		uppath = path[:idx]
	}
	ischild := 0
	if path != ".@template" {
		ischild = 1
	}

	files := []interface{}{}
	numPath, numFile := 0, 0
	var sumSize int64

	entries, _ := os.ReadDir(real)
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		ftime := fi.ModTime().Unix()
		if e.IsDir() {
			numPath++
			tmpPath := strings.ReplaceAll(filepath.Join(real, e.Name()), "/", "@")
			tmpPath = strings.Replace(tmpPath, tplRoot, ".@template", 1)
			tmpName := strings.TrimPrefix(tmpPath, path+"@")
			files = append(files, g.Map{"isfile": 0, "name": tmpName, "path": tmpPath, "note": "目录", "time": ftime})
		} else {
			numFile++
			sumSize += fi.Size()
			fullname := filepath.Join(real, e.Name())
			files = append(files, g.Map{
				"isfile": 1, "name": e.Name(), "path": real, "fullname": fullname,
				"size": fi.Size(), "note": "文件", "time": ftime,
			})
		}
	}

	RenderAdminTpl(r, "admin/template/index.html", g.Map{
		"curpath":  path,
		"uppath":   uppath,
		"ischild":  ischild,
		"files":    files,
		"num_path": numPath,
		"num_file": numFile,
		"sum_size": sumSize,
		"title":    "模板管理",
	})
}

// Ads 广告位管理
func (c *TemplateController) Ads(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	tplDir, adsDir := "default", "ads"
	if cfgData != nil {
		if site, ok := cfgData["site"].(map[string]interface{}); ok {
			if v := fmt.Sprintf("%v", site["template_dir"]); v != "" && v != "<nil>" {
				tplDir = v
			}
			if v := fmt.Sprintf("%v", site["ads_dir"]); v != "" && v != "<nil>" {
				adsDir = v
			}
		}
	}
	path := filepath.Join(tplRoot, tplDir, adsDir)
	os.MkdirAll(path, 0755)

	files := []interface{}{}
	var sumSize int64
	numFile := 0
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		fi, _ := e.Info()
		if fi == nil {
			continue
		}
		numFile++
		sumSize += fi.Size()
		files = append(files, g.Map{
			"isfile": 1, "name": e.Name(), "path": path,
			"fullname": filepath.Join(path, e.Name()),
			"size":     fi.Size(), "note": "文件", "time": fi.ModTime().Unix(),
		})
	}
	RenderAdminTpl(r, "admin/template/ads.html", g.Map{
		"curpath": path, "files": files, "num_file": numFile, "sum_size": sumSize, "title": "广告位管理",
	})
}

// Info 文件编辑/保存
func (c *TemplateController) Info(r *ghttp.Request) {
	fname := r.Get("fname").String()
	fpath := r.Get("fpath").String()
	if fpath == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	fpath = strings.ReplaceAll(fpath, "@", "/")
	fullname := filepath.Clean(filepath.Join(fpath, fname))
	if !strings.HasPrefix(fullname, filepath.Clean(tplRoot)) || strings.Count(fullname, "./") > 2 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法路径"})
		return
	}
	if fname != "" {
		ext := strings.TrimPrefix(filepath.Ext(fullname), ".")
		allowed := map[string]bool{"html": true, "htm": true, "js": true, "xml": true}
		if !allowed[ext] {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "不允许编辑该类型文件"})
			return
		}
	}

	if r.Method == "POST" {
		fcontent := r.Get("fcontent").String()
		if strings.Contains(fcontent, "<?php") || strings.Contains(fcontent, "{php}") {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "不允许包含 PHP 代码"})
			return
		}
		if err := os.WriteFile(fullname, []byte(fcontent), 0644); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
		return
	}

	content := ""
	if b, err := os.ReadFile(fullname); err == nil {
		content = string(b)
	}
	content = strings.ReplaceAll(content, "</textarea>", "<&#47textarea>")
	RenderAdminTpl(r, "admin/template/info.html", g.Map{
		"fname": fname, "fpath": fpath, "fcontent": content,
		"filter": "不允许 PHP 代码", "title": "编辑模板",
	})
}

// Del 删除模板文件
func (c *TemplateController) Del(r *ghttp.Request) {
	fnames := r.Get("fname").Strings()
	for _, a := range fnames {
		a = strings.ReplaceAll(a, "\\", "/")
		a = strings.ReplaceAll(a, "@", "/")
		clean := filepath.Clean(a)
		if !strings.HasPrefix(clean, filepath.Clean(tplRoot)) || strings.Count(a, "./") > 2 {
			continue
		}
		os.Remove(clean)
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Wizard 标签向导
func (c *TemplateController) Wizard(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/template/wizard.html", g.Map{"title": "标签向导"})
}