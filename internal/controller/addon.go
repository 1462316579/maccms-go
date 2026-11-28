package controller

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
)

// AddonController 对齐 PHP Addon 控制器，管理本地应用、云市场、离线安装。
type AddonController struct{}

func NewAddonController() *AddonController {
	return &AddonController{}
}

// addonPath 返回插件根目录（对齐 PHP ADDON_PATH）
func addonPath() string {
	return gfile.Pwd() + string(filepath.Separator) + "addons"
}

// addonValidName 对齐 PHP AddonSecureInstaller::isValidName：^[a-z][a-z0-9_]{0,31}$
var addonNameRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

func addonIsValidName(name string) bool {
	return addonNameRegex.MatchString(name)
}

// addonInfo 读取插件 info.ini（简易 INI 解析）
func addonInfo(name string) map[string]string {
	infoFile := filepath.Join(addonPath(), name, "info.ini")
	data := make(map[string]string)
	content := gfile.GetContents(infoFile)
	if content == "" {
		return data
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		data[strings.ToLower(key)] = val
	}
	return data
}

// addonList 扫描本地插件目录，返回列表（对齐 PHP get_addon_list）
func addonList() []map[string]interface{} {
	base := addonPath()
	var list []map[string]interface{}
	entries, err := os.ReadDir(base)
	if err != nil {
		return list
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !addonIsValidName(name) {
			continue
		}
		info := addonInfo(name)
		if len(info) == 0 {
			continue
		}
		state := 0
		if v, ok := info["state"]; ok && v == "1" {
			state = 1
		}
		item := map[string]interface{}{
			"name":       name,
			"title":      gconv.String(info["title"]),
			"intro":      gconv.String(info["intro"]),
			"author":     gconv.String(info["author"]),
			"version":    gconv.String(info["version"]),
			"image":      gconv.String(info["image"]),
			"price":      gconv.String(info["price"]),
			"state":      state,
			"install":    "1",
			"createtime": gfile.MTime(filepath.Join(base, name)),
		}
		list = append(list, item)
	}
	return list
}

// addonWriteInfo 写入插件 info.ini（简易 INI 序列化）
func addonWriteInfo(name string, info map[string]string) error {
	dir := filepath.Join(addonPath(), name)
	infoFile := filepath.Join(dir, "info.ini")
	var lines []string
	for k, v := range info {
		lines = append(lines, fmt.Sprintf("%s = %s", k, v))
	}
	content := strings.Join(lines, "\n") + "\n"
	return gfile.PutContents(infoFile, content)
}

// ─── 控制器方法 ──────────────────────────────────────────────

// Index 渲染插件管理首页（对齐 PHP Addon::index）
func (c *AddonController) Index(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	cloudEnabled := 0
	if cloudCfg, ok := cfgData["addon_cloud"].(map[string]interface{}); ok {
		if gconv.Int(cloudCfg["status"]) == 1 {
			cloudEnabled = 1
		}
	}

	RenderAdminTpl(r, "admin/addon/index.html", g.Map{
		"title":                "插件管理",
		"addon_cloud_enabled":  cloudEnabled,
		"addon_audit":          []interface{}{},
	})
}

// Add 渲染离线安装页面（对齐 PHP Addon::add）
func (c *AddonController) Add(r *ghttp.Request) {
	RenderAdminTpl(r, "admin/addon/add.html", g.Map{
		"title": "离线安装",
	})
}

// Downloaded 本地应用列表 API（对齐 PHP Addon::downloaded）
func (c *AddonController) Downloaded(r *ghttp.Request) {
	search := strings.TrimSpace(r.Get("search").String())
	if search == "" {
		search = strings.TrimSpace(r.Get("wd").String())
	}

	list := addonList()
	var filtered []map[string]interface{}
	for _, item := range list {
		if search != "" {
			name := gconv.String(item["name"])
			title := gconv.String(item["title"])
			intro := gconv.String(item["intro"])
			if !strings.Contains(strings.ToLower(name), strings.ToLower(search)) &&
				!strings.Contains(strings.ToLower(title), strings.ToLower(search)) &&
				!strings.Contains(strings.ToLower(intro), strings.ToLower(search)) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	if filtered == nil {
		filtered = []map[string]interface{}{}
	}

	r.Response.WriteJson(g.Map{
		"total":          len(filtered),
		"rows":           filtered,
		"legacy_catalog": 0,
	})
}

// CloudCatalog 云市场目录 API（对齐 PHP Addon::cloudCatalog）
func (c *AddonController) CloudCatalog(r *ghttp.Request) {
	cfgData := loadMaccmsConfig()
	cloudCfg, _ := cfgData["addon_cloud"].(map[string]interface{})
	if gconv.Int(cloudCfg["status"]) != 1 {
		r.Response.WriteJson(g.Map{
			"total":   0,
			"rows":    []interface{}{},
			"enabled": 0,
			"error":   "disabled",
			"mock":    0,
		})
		return
	}

	// 云市场默认未配置验签公钥，返回空列表
	r.Response.WriteJson(g.Map{
		"total":   0,
		"rows":    []interface{}{},
		"enabled": 1,
		"error":   "no_catalog",
		"mock":    0,
	})
}

// CloudRefresh 强制刷新云目录缓存（对齐 PHP Addon::cloudRefresh）
func (c *AddonController) CloudRefresh(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{
		"code": 0,
		"msg":  "云市场未启用或未配置",
	})
}

// CloudInstall 从云市场安装（对齐 PHP Addon::cloudInstall）
func (c *AddonController) CloudInstall(r *ghttp.Request) {
	r.Response.WriteJson(g.Map{
		"code": 0,
		"msg":  "云市场未启用或未配置",
	})
}

// Local 离线安装：上传 zip 包并解压安装（对齐 PHP Addon::local）
func (c *AddonController) Local(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	file := r.GetUploadFile("file")
	if file == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要上传的 zip 插件包"})
		return
	}

	// 保存到临时目录
	tmpDir := filepath.Join(gfile.Pwd(), "runtime", "addons")
	if err := gfile.Mkdir(tmpDir); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建临时目录失败"})
		return
	}

	tmpFile, err := file.Save(filepath.Join(tmpDir, "upload"))
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "上传失败: " + err.Error()})
		return
	}
	tmpPath := filepath.Join(tmpDir, "upload", tmpFile)
	defer os.Remove(tmpPath)

	// 安全解压到 staging 目录
	stageDir := filepath.Join(tmpDir, "stage_"+gfile.Name(tmpFile))
	defer os.RemoveAll(stageDir)

	if err := addonExtractZipSafe(tmpPath, stageDir); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "解压失败: " + err.Error()})
		return
	}

	// 读取 info.ini
	infoFile := filepath.Join(stageDir, "info.ini")
	if !gfile.Exists(infoFile) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "缺少插件配置文件 info.ini"})
		return
	}

	info := make(map[string]string)
	for _, line := range strings.Split(gfile.GetContents(infoFile), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		info[strings.ToLower(key)] = val
	}

	name := strings.ToLower(strings.TrimSpace(info["name"]))
	if name == "" || !addonIsValidName(name) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "插件名称不能为空或非法"})
		return
	}

	// 检查是否已存在
	newDir := filepath.Join(addonPath(), name)
	if gfile.Exists(newDir) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "已经存在插件"})
		return
	}

	// 确保 addons 目录存在
	if err := gfile.Mkdir(addonPath()); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建插件目录失败"})
		return
	}

	// 移动 staging 目录到正式目录
	if err := os.Rename(stageDir, newDir); err != nil {
		// rename 跨设备可能失败，回退到拷贝
		if err := gfile.Copy(stageDir, newDir); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "安装失败: " + err.Error()})
			return
		}
		os.RemoveAll(stageDir)
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "安装成功",
		"data": g.Map{
			"name":    name,
			"title":   info["title"],
			"version": info["version"],
			"state":   0,
		},
	})
}

// Uninstall 卸载插件（对齐 PHP Addon::uninstall）
func (c *AddonController) Uninstall(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	name := strings.ToLower(strings.TrimSpace(r.Get("name").String()))
	if name == "" || !addonIsValidName(name) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法目录请求"})
		return
	}

	dir := filepath.Join(addonPath(), name)
	if !gfile.IsDir(dir) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "插件不存在"})
		return
	}

	// 备份（对齐 PHP 先备份再卸载）
	bakDir := filepath.Join(gfile.Pwd(), "runtime", "addons_bak", name)
	os.RemoveAll(bakDir)
	gfile.Copy(dir, bakDir)

	if err := os.RemoveAll(dir); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "卸载失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "卸载成功"})
}

// State 启用/禁用插件（对齐 PHP Addon::state）
func (c *AddonController) State(r *ghttp.Request) {
	if r.Method != "POST" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	name := strings.ToLower(strings.TrimSpace(r.Get("name").String()))
	if name == "" || !addonIsValidName(name) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "非法目录请求"})
		return
	}

	action := r.Get("action").String()
	if action != "enable" && action != "disable" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	dir := filepath.Join(addonPath(), name)
	if !gfile.IsDir(dir) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "插件不存在"})
		return
	}

	// 更新 info.ini 中的 state 字段
	info := addonInfo(name)
	if len(info) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "获取插件信息失败"})
		return
	}
	if action == "enable" {
		info["state"] = "1"
	} else {
		info["state"] = "0"
	}
	if err := addonWriteInfo(name, info); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}

// Config 插件配置页面（对齐 PHP Addon::config）
func (c *AddonController) Config(r *ghttp.Request) {
	name := strings.ToLower(strings.TrimSpace(r.Get("name").String()))
	if name == "" || !addonIsValidName(name) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	dir := filepath.Join(addonPath(), name)
	if !gfile.IsDir(dir) {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "获取插件目录失败"})
		return
	}

	info := addonInfo(name)
	if len(info) == 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "获取插件信息失败"})
		return
	}

	if r.Method == "POST" {
		// 保存配置：读取 POST 中的 row 参数并写入 info.ini
		params := r.GetMap()
		for k, v := range params {
			if k == "__token__" || k == "name" {
				continue
			}
			info[strings.ToLower(k)] = gconv.String(v)
		}
		if err := addonWriteInfo(name, info); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "配置已保存"})
		return
	}

	// GET: 渲染配置页
	RenderAdminTpl(r, "admin/addon/config.html", g.Map{
		"title": "插件配置",
		"info":  info,
		"name":  name,
	})
}

// ─── 安全解压（对齐 PHP AddonSecureInstaller::extractZipSafe） ─────────

var addonBlockedExt = map[string]bool{
	".phtml": true, ".phar": true, ".php3": true, ".php4": true,
	".php5": true, ".php7": true, ".phps": true,
	".shtml": true, ".asp": true, ".aspx": true, ".jsp": true,
}

var addonBlockedBasename = map[string]bool{
	".htaccess": true, ".htpasswd": true, ".user.ini": true, "web.config": true,
}

const (
	addonMaxZipEntries    = 5000
	addonMaxZipUncompressed = 52428800 // 50MB
	addonMaxZipEntryBytes   = 10240000 // 10MB
)

// addonExtractZipSafe 安全解压 zip 文件，对齐 PHP AddonSecureInstaller::extractZipSafe。
// 防护：Zip Slip、危险扩展名、危险文件名、条目数/体积上限。
func addonExtractZipSafe(zipFile, destDir string) error {
	reader, err := zip.OpenReader(zipFile)
	if err != nil {
		return fmt.Errorf("无法打开 zip 包: %v", err)
	}
	defer reader.Close()

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("无法创建解压目录: %v", err)
	}

	entryCount := 0
	totalUncompressed := int64(0)

	for _, f := range reader.File {
		entryCount++
		if entryCount > addonMaxZipEntries {
			return fmt.Errorf("插件包内文件数量超过限制")
		}

		// Zip Slip 防护
		name := f.Name
		if strings.Contains(name, "..") {
			return fmt.Errorf("插件包路径越界（Zip Slip），已拒绝安装: %s", name)
		}

		// 清理路径
		cleanName := filepath.Clean(name)
		if strings.HasPrefix(cleanName, "\\") || strings.HasPrefix(cleanName, "/") {
			return fmt.Errorf("插件包路径越界（绝对路径），已拒绝: %s", name)
		}

		destPath := filepath.Join(destDir, cleanName)

		// 确保目标路径在 destDir 内
		if !strings.HasPrefix(filepath.Clean(destPath), filepath.Clean(destDir)+string(filepath.Separator)) &&
			filepath.Clean(destPath) != filepath.Clean(destDir) {
			return fmt.Errorf("插件包路径越界，已拒绝: %s", name)
		}

		// 检查文件扩展名
		ext := strings.ToLower(filepath.Ext(name))
		if addonBlockedExt[ext] {
			return fmt.Errorf("插件包包含禁止的文件类型: %s", ext)
		}

		// 检查文件名
		baseName := strings.ToLower(filepath.Base(name))
		if addonBlockedBasename[baseName] {
			return fmt.Errorf("插件包包含禁止的文件: %s", baseName)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0755); err != nil {
				return fmt.Errorf("解压写入失败: %v", err)
			}
			continue
		}

		// 体积检查
		if f.UncompressedSize64 > addonMaxZipEntryBytes {
			return fmt.Errorf("插件包内单文件体积超过限制: %s", name)
		}
		totalUncompressed += int64(f.UncompressedSize64)
		if totalUncompressed > addonMaxZipUncompressed {
			return fmt.Errorf("插件包未压缩体积超过限制")
		}

		// 确保父目录存在
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return fmt.Errorf("解压写入失败: %v", err)
		}

		// 解压文件
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("解压写入失败: %v", err)
		}

		out, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			rc.Close()
			return fmt.Errorf("解压写入失败: %v", err)
		}

		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return fmt.Errorf("解压写入失败: %v", err)
		}
	}

	return nil
}

// ─── 辅助：读取 maccms 配置 ──────────────────────────────────

// 确保 config 包被引用（避免 unused import）
var _ = config.GetInstance
var _ = json.Marshal
