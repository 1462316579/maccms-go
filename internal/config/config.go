package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
	"maccms-go/internal/consts"
)

type Config struct {
	App       AppConfig      `json:"app" yaml:"app"`
	Database  DatabaseConfig `json:"database" yaml:"database"`
	Redis     RedisConfig    `json:"redis" yaml:"redis"`
	Admin     AdminConfig    `json:"admin" yaml:"admin"`
	System    SystemConfig   `json:"system" yaml:"system"`
	AdminPath string         `json:"admin_path" yaml:"admin_path"`
}

type AppConfig struct {
	Name             string `json:"name" yaml:"name"`
	Version          string `json:"version" yaml:"version"`
	Debug            bool   `json:"debug" yaml:"debug"`
	Lang             string `json:"lang" yaml:"lang"`
	AppKey           string `json:"app_key" yaml:"app_key"`
	ImageHosts       string `json:"image_hosts" yaml:"image_hosts"`
	WSOrigins        string `json:"ws_origins" yaml:"ws_origins"`
	CacheType        string `json:"cache_type" yaml:"cache_type"`
	CacheTime        int    `json:"cache_time" yaml:"cache_time"`
	CacheFlag        string `json:"cache_flag" yaml:"cache_flag"`
	CacheCore        string `json:"cache_core" yaml:"cache_core"`
	CachePage        string `json:"cache_page" yaml:"cache_page"`
	CacheTimePage    int    `json:"cache_time_page" yaml:"cache_time_page"`
	AdminLoginVerify string `json:"admin_login_verify" yaml:"admin_login_verify"`
	WatchTCPPort     int    `json:"watch_tcp_port" yaml:"watch_tcp_port"`
}

type DatabaseConfig struct {
	Host     string `json:"host" yaml:"host"`
	Port     int    `json:"port" yaml:"port"`
	User     string `json:"user" yaml:"user"`
	Password string `json:"password" yaml:"password"`
	Database string `json:"database" yaml:"database"`
	Prefix   string `json:"prefix" yaml:"prefix"`
	Charset  string `json:"charset" yaml:"charset"`
}

type RedisConfig struct {
	Enabled  bool   `json:"enabled" yaml:"enabled"`
	Host     string `json:"host" yaml:"host"`
	Port     int    `json:"port" yaml:"port"`
	Password string `json:"password" yaml:"password"`
	DB       int    `json:"db" yaml:"db"`
}


type AdminConfig struct {
	Name     string `json:"name" yaml:"name"`
	Password string `json:"password" yaml:"password"`
	Email    string `json:"email" yaml:"email"`
}

type SystemConfig struct {
	NewVersion bool   `json:"new_version" yaml:"new_version"`
	AdminTitle string `json:"admin_title" yaml:"admin_title"`
}

var (
	instance         *Config
	once             sync.Once
	mu               sync.RWMutex
	defaultAdminPath atomic.Value

	configPathOnce     sync.Once
	resolvedConfigPath string
)

var adminPathPattern = regexp.MustCompile(`^[A-Za-z0-9]{6,8}$`)

func init() {
	defaultAdminPath.Store("/abcdef")
}

func ResetInstance() {
	mu.Lock()
	defer mu.Unlock()
	instance = nil
	defaultAdminPath.Store("/abcdef")
}

func GetInstance() *Config {
	mu.RLock()
	if instance != nil {
		mu.RUnlock()
		return instance
	}
	mu.RUnlock()

	mu.Lock()
	defer mu.Unlock()
	if instance == nil {
		instance = &Config{
			App: AppConfig{
				Name:             consts.AppName,
				Version:          consts.AppVersion,
				Debug:            false,
				Lang:             consts.DefaultLang,
				CacheType:        "redis",
				CacheTime:        300,
				CacheFlag:        "maccms",
				CacheTimePage:    3600,
				AdminLoginVerify: "",
				WatchTCPPort:     18888,
			},
			Database: DatabaseConfig{
				Host:     "127.0.0.1",
				Port:     3306,
				User:     "root",
				Password: "",
				Database: "maccms10",
				Prefix:   "mac_",
				Charset:  "utf8mb4",
			},
			Redis: RedisConfig{
				Enabled:  false,
				Host:     "127.0.0.1",
				Port:     6379,
				Password: "",
				DB:       0,
			},
			Admin: AdminConfig{
				Name:     "admin",
				Password: "admin",
				Email:    "",
			},
			System: SystemConfig{
				NewVersion: true,
				AdminTitle: "MacCMS",
			},
		}
		_ = instance.Load()
		adminPathInvalid := !adminPathPattern.MatchString(strings.TrimSpace(instance.AdminPath))
		if adminPathInvalid {
			instance.AdminPath = GenerateAdminPath()
		}
		if adminPathInvalid && ConfigExists() {
			_ = instance.saveLocked()
		}
	}
	return instance
}

func GenerateAdminPath() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var random [1]byte
	lengthByte := [1]byte{}
	if _, err := rand.Read(lengthByte[:]); err != nil {
		return "abcdef"
	}
	length := 6 + int(lengthByte[0])%3
	path := make([]byte, length)
	for i := range path {
		if _, err := rand.Read(random[:]); err != nil {
			return "abcdef"
		}
		path[i] = alphabet[int(random[0])%len(alphabet)]
	}
	return string(path)
}

func (c *Config) GetAdminPath() string {
	mu.RLock()
	defer mu.RUnlock()
	value := strings.TrimSpace(c.AdminPath)
	if !adminPathPattern.MatchString(value) {
		return defaultAdminPath.Load().(string)
	}
	return "/" + value
}

// SetAdminPath updates the in-memory prefix without persisting it. Install
// setup uses this before saving config.yaml for the first time.
func (c *Config) SetAdminPath(path string) {
	mu.Lock()
	defer mu.Unlock()
	c.AdminPath = strings.TrimSpace(path)
}

func SetDefaultAdminPath(path string) {
	path = strings.Trim(path, "/")
	if adminPathPattern.MatchString(path) {
		defaultAdminPath.Store("/" + path)
	}
}

func (c *Config) UpdateAdminPath(path string) error {
	path, err := ValidateAdminPath(path)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	activePath := c.AdminPath
	c.AdminPath = path
	if err := c.saveLocked(); err != nil {
		c.AdminPath = activePath
		return err
	}
	return nil
}

func ValidateAdminPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if strings.Trim(path, "/") != path || !adminPathPattern.MatchString(path) {
		return "", fmt.Errorf("后台访问前缀必须是 6-8 位英文字母或数字")
	}
	return path, nil
}

// configCandidates 返回 config.yaml 的候选位置。
// 升级部署时常见情况是：新二进制被放到另一个目录，而配置文件还在旧目录；
// 或者 systemd 从符号链接启动，os.Executable() 指向真实路径。这里同时兼容
// 可执行文件目录、当前工作目录、它们的上级目录以及显式环境变量。
func configCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = filepath.Clean(p)
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}

	for _, envName := range []string{"MACCMS_CONFIG", "MACCMS_CONFIG_PATH"} {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			add(v)
			return out
		}
	}

	exeDir := ""
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeDir = filepath.Dir(exe)
		if real, err := filepath.EvalSymlinks(exe); err == nil && real != "" {
			add(filepath.Join(filepath.Dir(real), consts.ConfigFile))
		}
	}
	add(filepath.Join(exeDir, consts.ConfigFile))
	if exeDir != "" {
		add(filepath.Join(filepath.Dir(exeDir), consts.ConfigFile))
	}

	wd, _ := os.Getwd()
	add(filepath.Join(wd, consts.ConfigFile))
	if wd != "" {
		add(filepath.Join(filepath.Dir(wd), consts.ConfigFile))
	}
	return out
}

// ResolveConfigPath 返回实际存在的配置文件路径；都不存在时返回首选路径，
// 保证安装流程仍能把新配置写到可执行文件旁边。
func ResolveConfigPath() string {
	configPathOnce.Do(func() {
		candidates := configCandidates()
		resolvedConfigPath = candidates[0]
		for _, p := range candidates {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				resolvedConfigPath = p
				return
			}
		}
	})
	return resolvedConfigPath
}

// ResetConfigPath allows tests to isolate environment-based path discovery.
func ResetConfigPath() {
	configPathOnce = sync.Once{}
	resolvedConfigPath = ""
}

// ConfigExists 判断当前选定的配置文件是否存在。
func ConfigExists() bool {
	info, err := os.Stat(ResolveConfigPath())
	return err == nil && !info.IsDir()
}

func configFilePath() string {
	return ResolveConfigPath()
}

func (c *Config) Load() error {
	configPath := configFilePath()

	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, c)
}

func (c *Config) Save() error {
	mu.Lock()
	defer mu.Unlock()
	return c.saveLocked()
}

func (c *Config) saveLocked() error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(configFilePath(), data, 0600)
}

// EnsureAppKey returns a persistent APP token signing key. Environment
// overrides are resolved by callers; this method only manages the config-file
// key and generates it once when missing so tokens survive process restarts.
func (c *Config) EnsureAppKey() string {
	mu.Lock()
	defer mu.Unlock()
	if v := strings.TrimSpace(c.App.AppKey); v != "" {
		return v
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err == nil {
		c.App.AppKey = hex.EncodeToString(buf)
	} else {
		c.App.AppKey = fmt.Sprintf("app-key-%d", time.Now().UnixNano())
	}
	// A failed write still gives us a stable in-process key.
	_ = c.saveLocked()
	return c.App.AppKey
}

// UpdateSecuritySettings persists the security-related config values. An
// empty appKey keeps the current key; regenerateAppKey creates a new one.
func (c *Config) UpdateSecuritySettings(appKey, imageHosts, wsOrigins string, debug bool, regenerateAppKey bool) error {
	mu.Lock()
	defer mu.Unlock()

	if regenerateAppKey {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return fmt.Errorf("生成 APP Key 失败: %v", err)
		}
		c.App.AppKey = hex.EncodeToString(buf)
	} else if v := strings.TrimSpace(appKey); v != "" {
		c.App.AppKey = v
	}
	c.App.ImageHosts = strings.TrimSpace(imageHosts)
	c.App.WSOrigins = strings.TrimSpace(wsOrigins)
	c.App.Debug = debug
	return c.saveLocked()
}

// UpdateCacheSettings persists the Redis-only cache settings. An empty flag
// is replaced with a unique identifier so multiple sites sharing one Redis
// server cannot collide.
func (c *Config) UpdateCacheSettings(cacheType string, cacheTime int, cacheFlag, cacheCore, cachePage string, cacheTimePage int) error {
	mu.Lock()
	defer mu.Unlock()

	if cacheTime <= 0 {
		cacheTime = 300
	}
	if cacheTimePage <= 0 {
		cacheTimePage = 3600
	}
	cacheFlag = strings.TrimSpace(cacheFlag)
	if cacheFlag == "" {
		buf := make([]byte, 12)
		if _, err := rand.Read(buf); err == nil {
			cacheFlag = hex.EncodeToString(buf)
		} else {
			cacheFlag = fmt.Sprintf("cache-%d", time.Now().UnixNano())
		}
	}

	c.App.CacheType = "redis"
	c.App.CacheTime = cacheTime
	c.App.CacheFlag = cacheFlag
	c.App.CacheCore = strings.TrimSpace(cacheCore)
	c.App.CachePage = strings.TrimSpace(cachePage)
	c.App.CacheTimePage = cacheTimePage
	return c.saveLocked()
}

// UpdateRedisSettings persists Redis connection settings (same as install page config).
func (c *Config) UpdateRedisSettings(host string, port int, password string, db int) error {
	mu.Lock()
	defer mu.Unlock()
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 {
		port = 6379
	}
	if db < 0 {
		db = 0
	}
	c.Redis.Host = host
	c.Redis.Port = port
	c.Redis.Password = password
	c.Redis.DB = db
	c.Redis.Enabled = true
	c.App.CacheType = "redis"
	if strings.TrimSpace(c.App.CacheCore) == "" {
		c.App.CacheCore = "1"
	}
	if strings.TrimSpace(c.App.CachePage) == "" {
		c.App.CachePage = "1"
	}
	return c.saveLocked()
}

// UpdateAdminLoginVerify persists whether administrator login requires CAPTCHA.
func (c *Config) UpdateAdminLoginVerify(enabled bool) error {
	mu.Lock()
	defer mu.Unlock()
	if enabled {
		c.App.AdminLoginVerify = "1"
	} else {
		c.App.AdminLoginVerify = "0"
	}
	return c.saveLocked()
}

// SecuritySettings returns a copy safe for admin templates; the signing key is
// deliberately not exposed.
func (c *Config) SecuritySettings() map[string]interface{} {
	mu.RLock()
	defer mu.RUnlock()
	return map[string]interface{}{
		"app_key_configured": c.App.AppKey != "",
		"image_hosts":        c.App.ImageHosts,
		"ws_origins":         c.App.WSOrigins,
		"debug":              c.App.Debug,
	}
}

func (c *Config) ImageHostAllowlist() string {
	mu.RLock()
	defer mu.RUnlock()
	return c.App.ImageHosts
}

func (c *Config) WSOriginAllowlist() string {
	mu.RLock()
	defer mu.RUnlock()
	return c.App.WSOrigins
}

func (c *Config) SetLang(lang string) {
	c.App.Lang = lang
}
