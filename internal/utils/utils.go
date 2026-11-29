package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
)

func GenRandomString(length int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}

func GenRandomNumbers(length int) string {
	const chars = "0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}

func Md5Hash(input string) string {
	h := md5.New()
	h.Write([]byte(input))
	return hex.EncodeToString(h.Sum(nil))
}

// HashPassword 使用 bcrypt 哈希密码，对齐 PHP 版 mac_hash_password (password_hash + PASSWORD_BCRYPT)。
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// VerifyPassword 校验明文密码是否匹配存储哈希，对齐 PHP 版 mac_verify_password。
// 兼容三种形态：
//   - bcrypt（$2y$/$2a$/$2b$ 前缀）→ bcrypt.CompareHashAndPassword
//   - md5（32 位十六进制）→ subtle.ConstantTimeCompare
//   - 明文 → 直接比较
func VerifyPassword(password, hash string) bool {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return false
	}

	// bcrypt：PHP 生成 $2y$ 前缀，Go 生成 $2a$ 前缀，两者算法兼容。
	// Go 的 bcrypt 只识别 $2a$/$2b$，需把 $2y$ 替换为 $2a$。
	if strings.HasPrefix(hash, "$2") {
		normalized := hash
		if strings.HasPrefix(hash, "$2y$") {
			normalized = "$2a$" + hash[4:]
		}
		return bcrypt.CompareHashAndPassword([]byte(normalized), []byte(password)) == nil
	}

	// md5：32 位十六进制（遗留形态）
	if len(hash) == 32 && isHex(hash) {
		inputHash := Md5Hash(strings.TrimSpace(password))
		return subtle.ConstantTimeCompare([]byte(inputHash), []byte(hash)) == 1
	}

	// 明文兜底
	return subtle.ConstantTimeCompare([]byte(password), []byte(hash)) == 1
}

// isHex 判断字符串是否为 32 位十六进制字符。
func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func GetExecDir() string {
	// Use executable file directory to ensure consistent checking across working directories
	execPath, err := os.Executable()
	if err != nil {
		// Fallback to current working directory
		execPath, _ = filepath.Abs(".")
	}
	return filepath.Dir(execPath)
}

// IsDirWritable probes a directory by creating and removing a temporary file.
// It is used by the installer's environment check and preflight validation so
// permission problems are reported before any database changes are made.
func IsDirWritable(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".maccms_write_test_")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func FileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// existingFilePath 在可执行文件目录、当前目录及其上级目录中查找已存在的文件。
func existingFilePath(name string) string {
	var candidates []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		p := filepath.Join(dir, name)
		if !seen[p] {
			seen[p] = true
			candidates = append(candidates, p)
		}
	}
	exeDir := GetExecDir()
	add(exeDir)
	if exeDir != "" {
		add(filepath.Dir(exeDir))
	}
	if wd, err := os.Getwd(); err == nil {
		add(wd)
		add(filepath.Dir(wd))
	}
	for _, p := range candidates {
		if FileExists(p) {
			return p
		}
	}
	return ""
}

func InstallLockPath() string {
	if p := existingFilePath(consts.InstallLockFile); p != "" {
		return p
	}
	return filepath.Join(GetExecDir(), consts.InstallLockFile)
}

func IsInstalled() bool {
	return FileExists(InstallLockPath())
}

// ConfigPath 返回数据库配置文件路径。
func ConfigPath() string {
	return config.ResolveConfigPath()
}

// IsConfigured 判断是否存在数据库配置。升级时 install.lock 可能丢失，
// 或新二进制被放到另一个目录，但 config.json 仍在；此时也必须执行数据库迁移。
func IsConfigured() bool {
	return config.ConfigExists()
}

func CreateInstallLock() error {
	return os.WriteFile(InstallLockPath(), []byte("installed"), 0644)
}

func FormatTime(t int64) string {
	if t == 0 {
		return ""
	}
	return time.Unix(t, 0).Format("2006-01-02 15:04:05")
}

func Lang(key string) string {
	langMap := map[string]string{
		"install/agreement":         "安装协议",
		"install/environment":       "环境检测",
		"install/database":          "数据库配置",
		"install/data":              "数据创建",
		"install/complete":          "安装完成",
		"install/next":              "下一步",
		"install/prev":              "上一步",
		"install/submit":            "提交",
		"install/install":           "立即安装",
		"install/test":              "测试连接",
		"install/fail":              "安装失败",
		"install/success":           "安装成功",
		"install/agree":             "我已阅读并同意",
		"install/agreement_content": "安装协议内容",
		"login/title":               "后台登录",
		"login/username":            "用户名",
		"login/password":            "密码",
		"login/captcha":             "验证码",
		"login/login":               "登 录",
		"login/remember":            "记住密码",
		"login/forgot":              "忘记密码",
		"login/error":               "用户名或密码错误",
		"log/in/success":            "登录成功",
		"login/logout":              "退出登录",
		"menu/index":                "后台首页",
		"menu/system":               "系统设置",
		"menu/base":                 "基础管理",
		"menu/vod":                  "视频管理",
		"menu/art":                  "小说管理",
		"menu/website":              "网址管理",
		"menu/users":                "用户管理",
		"menu/template":             "模板管理",
		"menu/make":                 "生成管理",
		"menu/cjs":                  "采集管理",
		"menu/db":                   "数据库",
		"menu/apps":                 "应用管理",
		"menu/monitor":              "监控模块",
	}

	if val, ok := langMap[key]; ok {
		return val
	}
	return key
}

func Sprintf(format string, args ...interface{}) string {
	return fmt.Sprintf(format, args...)
}

func Contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

func ReplaceAll(s, old, new string) string {
	return strings.ReplaceAll(s, old, new)
}

// MacReplaceText 对齐 PHP 版 mac_replace_text 函数。
// type=1: 展示时，将 # 替换为回车符 \r（chr(13)）
// type=2: 保存时，将回车符 \r 替换为 #，并清除换行符 \n
func MacReplaceText(text string, typ int) string {
	if typ == 1 {
		return strings.ReplaceAll(text, "#", "\r")
	}
	// type=2
	text = strings.ReplaceAll(text, "\r", "#")
	text = strings.ReplaceAll(text, "\n", "")
	return text
}

// ─── 云端资源站目录配置（对齐 PHP ResourceHub） ─────────────────────────────

const (
	// CloudAPIURL 云端接口地址（返回加密 JSON）
	CloudAPIURL = "https://api.maccms.ai/sites.json"
	// CloudEncryptKey AES-256-CBC 加密密钥，与云端脚本对齐
	CloudEncryptKey = "maccms_rh_2024_s3cr3t_k3y!@#$%^&"
	// CloudCacheTTL 本地缓存时间（秒），预设 3 小时
	CloudCacheTTL = 10800
)

// CloudSite 云端资源站条目
type CloudSite struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category"`
	Remark   string `json:"remark"`
	Type     string `json:"type"`
}

// cloudCacheEntry 缓存条目
type cloudCacheEntry struct {
	Sites     []CloudSite
	FetchedAt time.Time
	Hash      string
}

var (
	cloudCache      *cloudCacheEntry
	cloudCacheMutex sync.Mutex
)

// FetchCloudSites 从云端拉取资源站目录（加密传输 + 本地缓存）。
// 对齐 PHP 版 ResourceHub::fetchCloudSites() 逻辑：
//  1. 缓存未过期时直接返回，不请求远端
//  2. 缓存过期后请求远端，通过 hash 比对判断数据是否有更新
//  3. 严格验证远端数据格式，格式错误时保留旧缓存数据
func FetchCloudSites() []CloudSite {
	cloudCacheMutex.Lock()
	defer cloudCacheMutex.Unlock()

	// 缓存有效时直接返回
	if cloudCache != nil && time.Since(cloudCache.FetchedAt) < time.Duration(CloudCacheTTL)*time.Second {
		return cloudCache.Sites
	}

	// 尝试从远端拉取
	sites, hash, ok := fetchFromRemote()
	if !ok || len(sites) == 0 {
		// 远端失败，返回旧缓存（若有）
		if cloudCache != nil {
			return cloudCache.Sites
		}
		return []CloudSite{}
	}

	// Hash 比对：远端没更新就不覆盖
	if cloudCache != nil && cloudCache.Hash == hash {
		// 数据未变化，仅延长缓存时间
		cloudCache.FetchedAt = time.Now()
		return cloudCache.Sites
	}

	// 数据有更新或首次拉取，写入缓存
	cloudCache = &cloudCacheEntry{
		Sites:     sites,
		FetchedAt: time.Now(),
		Hash:      hash,
	}
	return sites
}

// fetchFromRemote 从远端 API 拉取并解密资源站数据
func fetchFromRemote() (sites []CloudSite, hash string, ok bool) {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(CloudAPIURL)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", false
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil || len(raw) == 0 {
		return nil, "", false
	}

	// 解析外层 JSON 结构: {data: "...", iv: "..."}
	var payload struct {
		Data string `json:"data"`
		IV   string `json:"iv"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Data == "" || payload.IV == "" {
		return nil, "", false
	}

	// AES-256-CBC 解密
	ciphertext, err := base64.StdEncoding.DecodeString(payload.Data)
	if err != nil {
		return nil, "", false
	}
	iv, err := base64.StdEncoding.DecodeString(payload.IV)
	if err != nil {
		return nil, "", false
	}

	block, err := aes.NewCipher([]byte(CloudEncryptKey))
	if err != nil {
		return nil, "", false
	}
	if len(ciphertext) < aes.BlockSize || len(ciphertext)%aes.BlockSize != 0 {
		return nil, "", false
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plaintext := make([]byte, len(ciphertext))
	mode.CryptBlocks(plaintext, ciphertext)

	// 去除 PKCS7 填充
	if len(plaintext) > 0 {
		padLen := int(plaintext[len(plaintext)-1])
		if padLen > 0 && padLen <= aes.BlockSize && padLen <= len(plaintext) {
			plaintext = plaintext[:len(plaintext)-padLen]
		}
	}

	// 解析资源站列表
	if err := json.Unmarshal(plaintext, &sites); err != nil {
		return nil, "", false
	}

	// 格式验证
	if !validateCloudSites(sites) {
		return nil, "", false
	}

	hash = fmt.Sprintf("%x", md5.Sum(plaintext))
	return sites, hash, true
}

// validateCloudSites 严格验证云端资源站数据格式
func validateCloudSites(sites []CloudSite) bool {
	if len(sites) == 0 {
		return false
	}
	for _, s := range sites {
		if s.Name == "" || s.URL == "" {
			return false
		}
		if !strings.HasPrefix(strings.ToLower(s.URL), "http://") &&
			!strings.HasPrefix(strings.ToLower(s.URL), "https://") {
			return false
		}
	}
	return true
}
