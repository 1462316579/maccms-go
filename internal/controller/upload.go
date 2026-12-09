package controller

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// UploadController handles admin generic upload page/action.
type UploadController struct{}

func NewUploadController() *UploadController { return &UploadController{} }

// Index renders the simple upload form (admin/upload/index.html).
func (c *UploadController) Index(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/upload/index.html", g.Map{
		"path": r.Get("path").String(),
		"id":   r.Get("id").String(),
	})
}

// Upload handles file upload for admin pages/editors.
func (c *UploadController) Upload(r *ghttp.Request) {
	file := r.GetUploadFile("file")
	if file == nil {
		file = r.GetUploadFile("file1")
	}
	if file == nil {
		file = r.GetUploadFile("imgFile")
	}
	if file == nil {
		file = r.GetUploadFile("upfile")
	}
	if file == nil {
		file = r.GetUploadFile("editormd-image-file")
	}
	if file == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "未选择文件"})
		return
	}

	flag := strings.TrimSpace(r.Get("flag").String())
	if flag == "" {
		flag = "file"
	}
	// sanitize flag to a safe single path segment-ish token
	flag = strings.ReplaceAll(flag, "\\", "_")
	flag = strings.ReplaceAll(flag, "/", "_")
	flag = strings.ReplaceAll(flag, "..", "_")
	if flag == "" {
		flag = "file"
	}

	name := filepath.Base(file.Filename)
	name = strings.ReplaceAll(name, " ", "_")
	ext := strings.ToLower(filepath.Ext(name))
	// basic extension allowlist
	allowed := map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".svg": true,
		".ico": true, ".txt": true, ".md": true, ".pdf": true, ".zip": true, ".rar": true, ".7z": true,
		".mp4": true, ".m3u8": true, ".mp3": true, ".wav": true, ".woff": true, ".woff2": true, ".ttf": true,
	}
	if ext != "" && !allowed[ext] {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "不支持的文件类型"})
		return
	}

	day := time.Now().Format("20060102")
	relDir := filepath.ToSlash(filepath.Join("upload", flag, day))
	absDir := filepath.Join("public", "static", relDir)
	if err := os.MkdirAll(absDir, 0755); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建目录失败: " + err.Error()})
		return
	}

	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base = "file"
	}
	// keep filename short/safe
	if len(base) > 80 {
		base = base[:80]
	}
	finalName := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), base, ext)
	absPath := filepath.Join(absDir, finalName)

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

	relFile := relDir + "/" + finalName // upload/flag/day/file.ext
	url := "/static/" + relFile
	// Compatibility: layui/admin pages use data.file; some editors expect url/path.
	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "上传成功",
		"data": g.Map{"file": url, "path": relFile},
		"url":  url,
		"path": url,
		"link": url,
	})
}
