package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"maccms-go/internal/consts"
)

type Config struct {
	App      AppConfig      `json:"app"`
	Database DatabaseConfig `json:"database"`
	Redis    RedisConfig    `json:"redis"`
	Auth     AuthConfig     `json:"auth"`
	Admin    AdminConfig    `json:"admin"`
	System   SystemConfig   `json:"system"`
}

type AppConfig struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Debug      bool   `json:"debug"`
	Lang       string `json:"lang"`
	AppKey     string `json:"app_key"`
	ImageHosts string `json:"image_hosts"`
	WSOrigins  string `json:"ws_origins"`
}

type DatabaseConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	Prefix   string `json:"prefix"`
	Charset  string `json:"charset"`
}

type RedisConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Password string `json:"password"`
	DB       int    `json:"db"`
}

// AuthConfig points Go's admin login at the standalone Go authorization center.
// Registered users there are the only Go backend administrators.
type AuthConfig struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	Timeout int    `json:"timeout"`
}

type AdminConfig struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Email    string `json:"email"`
}

type SystemConfig struct {
	NewVersion bool   `json:"new_version"`
	AdminTitle string `json:"admin_title"`
}

var (
	instance *Config
	once     sync.Once
	mu       sync.RWMutex
)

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
				Name:    consts.AppName,
				Version: consts.AppVersion,
				Debug:   false,
				Lang:    consts.DefaultLang,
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
			Auth: AuthConfig{
				URL:     "http://154.37.212.194:2004",
				Token:   "",
				Timeout: 5,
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
		instance.Load()
	}
	return instance
}

func configFilePath() string {
	execDir, _ := os.Executable()
	return filepath.Join(filepath.Dir(execDir), consts.ConfigFile)
}

func (c *Config) Load() error {
	configPath := configFilePath()

	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, c)
}

func (c *Config) Save() error {
	mu.Lock()
	defer mu.Unlock()
	return c.saveLocked()
}

func (c *Config) saveLocked() error {
	data, err := json.MarshalIndent(c, "", "  ")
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

func ResetInstance() {
	mu.Lock()
	defer mu.Unlock()
	instance = nil
}
