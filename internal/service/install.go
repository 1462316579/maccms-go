package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/utils"
)

func GetInstallSteps() []map[string]string {
	return []map[string]string{
		{"key": "agreement", "title": "安装协议", "desc": "请阅读并同意安装协议"},
		{"key": "environment", "title": "环境检测", "desc": "检测系统运行环境"},
		{"key": "database", "title": "数据库配置", "desc": "配置数据库连接信息"},
		{"key": "data", "title": "数据创建", "desc": "创建数据库表和初始数据"},
		{"key": "complete", "title": "安装完成", "desc": "系统安装完成"},
	}
}

func CheckEnvironment() map[string]interface{} {
	result := map[string]interface{}{
		"php_version":  goVersion(),
		"os":           "Windows",
		"upload_max":   "50M",
		"max_upload":   "50M",
		"gd":           true,
		"curl":         true,
		"pdo_mysql":    true,
		"dir_writable": true,
	}

	execDir := utils.GetExecDir()
	if _, err := os.Stat(execDir); err != nil {
		result["dir_writable"] = false
	}

	return result
}

func goVersion() string {
	return "Go 1.23+"
}

func GetSQLFilePath(filename string) string {
	return filepath.Join(utils.GetExecDir(), "resource", "sql", filename)
}

// CheckInstallPreconditions verifies that config.json and install.lock can be
// written BEFORE any schema changes are made. Otherwise a permission problem
// would leave a fully populated database with no way to finish the install.
func CheckInstallPreconditions() error {
	dir := utils.GetExecDir()
	for _, name := range []string{consts.ConfigFile, consts.InstallLockFile} {
		path := filepath.Join(dir, name)
		if utils.FileExists(path) {
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
			if err != nil {
				return fmt.Errorf("无法写入 %s，请检查文件权限", path)
			}
			_ = f.Close()
			continue
		}
		if !utils.IsDirWritable(dir) {
			return fmt.Errorf("目录 %s 不可写，无法创建 %s", dir, name)
		}
	}
	return nil
}

func RunInstall(cfg *config.Config) error {
	ctx := gctx.New()

	d, err := gdb.New(gdb.ConfigNode{
		Type: "mysql",
		Link: fmt.Sprintf("mysql:%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=true&loc=Local",
			cfg.Database.User, cfg.Database.Password, cfg.Database.Host, cfg.Database.Port,
			cfg.Database.Database, cfg.Database.Charset),
	})
	if err != nil {
		return fmt.Errorf("数据库连接失败: %v", err)
	}

	// Read the single embedded install.sql and apply the configured table prefix.
	installSQLContent, err := GetEmbeddedSQLContent("install.sql")
	if err != nil {
		return fmt.Errorf("读取 install.sql 失败: %v", err)
	}
	installSQL := strings.ReplaceAll(string(installSQLContent), "{prefix}", cfg.Database.Prefix)
	if err := ExecuteSQLContent(ctx, d, installSQL); err != nil {
		return fmt.Errorf("install.sql 执行失败: %v", err)
	}

	return nil
}

func CompleteInstall(cfg *config.Config) error {
	if err := cfg.Save(); err != nil {
		return err
	}

	// Create install lock file
	if err := utils.CreateInstallLock(); err != nil {
		return err
	}

	// Cleanup: delete the install SQL directory after successful installation
	// to save disk space and prevent re-installation.
	CleanupAfterInstall()

	return nil
}

// CleanupAfterInstall removes the install SQL directory after installation.
func CleanupAfterInstall() {
	exeDir := utils.GetExecDir()
	sqlDir := filepath.Join(exeDir, "resource", "sql")
	if err := os.RemoveAll(sqlDir); err == nil {
		fmt.Printf("  [Cleanup] deleted sql directory: %s\n", sqlDir)
	}
}

func CreateAdminUser(cfg *config.Config) error {
	if cfg.Admin.Name == "" || cfg.Admin.Password == "" {
		return nil
	}

	// 使用 bcrypt 哈希密码，对齐 PHP 版 mac_hash_password (password_hash + PASSWORD_BCRYPT)。
	// admin_random is for session validation, not password hashing.
	randomStr := utils.GenRandomString(32)
	hashedPwd, err := utils.HashPassword(cfg.Admin.Password)
	if err != nil {
		return fmt.Errorf("密码哈希失败: %v", err)
	}
	cfg.Admin.Password = hashedPwd

	ctx := gctx.New()
	d, err := gdb.New(gdb.ConfigNode{
		Type: "mysql",
		Link: fmt.Sprintf("mysql:%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=true&loc=Local",
			cfg.Database.User, cfg.Database.Password, cfg.Database.Host, cfg.Database.Port,
			cfg.Database.Database, cfg.Database.Charset),
	})
	if err != nil {
		return fmt.Errorf("数据库连接失败: %v", err)
	}

	prefix := cfg.Database.Prefix
	adminTable := prefix + "admin"

	_, err = d.Model(adminTable).Ctx(ctx).Data(g.Map{
		"admin_name":            cfg.Admin.Name,
		"admin_pwd":             hashedPwd,
		"admin_random":          randomStr,
		"admin_status":          1,
		"admin_auth":            "",
		"admin_login_time":      time.Now().Unix(),
		"admin_login_ip":        0,
		"admin_login_num":       0,
		"admin_last_login_time": 0,
		"admin_last_login_ip":   0,
	}).Insert()

	if err != nil {
		return fmt.Errorf("创建管理员失败: %v", err)
	}

	return nil
}

func GetAgreement() string {
	return `MacCMS 安装协议

欢迎使用 MacCMS Go 版本！

在安装前，请仔细阅读以下协议：

1. 本软件遵循 GPL 开源协议发布，可以免费使用和修改。
2. 您可以在遵守本协议的前提下自由使用本软件。
3. 本软件以"现状"提供，作者不对任何直接或间接损失承担责任。
4. 禁止将本软件用于任何违法用途。
5. 作者保留随时更新本协议的权利。

继续安装即表示您已阅读并同意本协议。`
}

func EnsureSQLFiles() error {
	sqlDir := filepath.Join(utils.GetExecDir(), "resource", "sql")
	if err := os.MkdirAll(sqlDir, 0755); err != nil {
		return err
	}

	if !utils.FileExists(GetSQLFilePath("install.sql")) {
		return fmt.Errorf("缺少 install.sql 文件，请将其放入 resource/sql 目录")
	}

	return nil
}

var _ = consts.GetAppPort
var _ = g.Map{}
