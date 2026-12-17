package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"maccms-go/internal/config"
)

var (
	redisClient *redis.Client
	redisCtx    = context.Background()
)

// InitRedis initializes the Redis client. Redis is optional: every helper
// below degrades to a no-op when the client is unavailable.
func InitRedis(addr, password string, db int) error {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	_, err := client.Ping(redisCtx).Result()
	if err != nil {
		_ = client.Close()
		return fmt.Errorf("redis connection failed: %w", err)
	}
	old := redisClient
	redisClient = client
	if old != nil {
		_ = old.Close()
	}
	return nil
}

// ReinitRedisFromConfig reinitializes Redis using current config.
func ReinitRedisFromConfig() error {
	cfg := config.GetInstance()
	addr := fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)
	return InitRedis(addr, cfg.Redis.Password, cfg.Redis.DB)
}

// CloseRedis closes the current Redis client.
func CloseRedis() {
	if redisClient != nil {
		_ = redisClient.Close()
		redisClient = nil
	}
}

// GetRedis returns the Redis client (nil when Redis is disabled/down).
func GetRedis() *redis.Client {
	return redisClient
}

// IsRedisAvailable checks if Redis is connected.
func IsRedisAvailable() bool {
	if redisClient == nil {
		return false
	}
	_, err := redisClient.Ping(redisCtx).Result()
	return err == nil
}

// ========== Hot Data Cache ==========
//
// This is the only cache shape actually used by the APP APIs. User/session
// caches were removed because APP tokens are stateless HMAC tokens; caching
// them would only create a second source of truth that nobody reads.

// hotDataCacheKey and hotDataTTL read the values saved in 网站参数 so changing
// cache_flag or cache_time takes effect without recompiling.
func hotDataCacheKey(key string) string {
	flag := strings.TrimSpace(config.GetInstance().App.CacheFlag)
	if flag == "" {
		flag = "hot"
	}
	return flag + ":" + key
}

func hotDataTTL() time.Duration {
	seconds := config.GetInstance().App.CacheTime
	if seconds <= 0 {
		seconds = 300
	}
	return time.Duration(seconds) * time.Second
}

func cacheCoreEnabled() bool {
	v := strings.TrimSpace(config.GetInstance().App.CacheCore)
	// Default enabled (redis-only install / follow install).
	return v == "" || v == "1" || strings.EqualFold(v, "on") || strings.EqualFold(v, "true")
}

func cachePageEnabled() bool {
	v := strings.TrimSpace(config.GetInstance().App.CachePage)
	return v == "" || v == "1" || strings.EqualFold(v, "on") || strings.EqualFold(v, "true")
}

// CacheCoreEnabled reports whether Redis data cache is enabled.
func CacheCoreEnabled() bool { return cacheCoreEnabled() }

// CachePageEnabled reports whether Redis page cache is enabled.
func CachePageEnabled() bool { return cachePageEnabled() }

func pageCacheTTL() time.Duration {
	seconds := config.GetInstance().App.CacheTimePage
	if seconds <= 0 {
		seconds = config.GetInstance().App.CacheTime
	}
	if seconds <= 0 {
		seconds = 300
	}
	return time.Duration(seconds) * time.Second
}

func pageCacheKey(key string) string {
	flag := strings.TrimSpace(config.GetInstance().App.CacheFlag)
	if flag == "" {
		flag = "hot"
	}
	return flag + ":page:" + key
}

// GetPageCache gets cached HTML page.
func GetPageCache(key string) (string, error) {
	if !cachePageEnabled() || !IsRedisAvailable() {
		return "", fmt.Errorf("page cache not available")
	}
	return redisClient.Get(redisCtx, pageCacheKey(key)).Result()
}

// SetPageCache caches rendered HTML page.
func SetPageCache(key string, html string) error {
	if !cachePageEnabled() || !IsRedisAvailable() || strings.TrimSpace(html) == "" {
		return nil
	}
	return redisClient.Set(redisCtx, pageCacheKey(key), html, pageCacheTTL()).Err()
}

// CacheHotData caches frequently accessed data.
func CacheHotData(key string, data interface{}) error {
	if !cacheCoreEnabled() || !IsRedisAvailable() {
		return nil
	}
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return redisClient.Set(redisCtx, hotDataCacheKey(key), jsonData, hotDataTTL()).Err()
}

// GetHotData retrieves cached hot data.
func GetHotData(key string, dest interface{}) error {
	if !cacheCoreEnabled() || !IsRedisAvailable() {
		return fmt.Errorf("redis cache not available")
	}
	data, err := redisClient.Get(redisCtx, hotDataCacheKey(key)).Result()
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(data), dest)
}

// InvalidateHotData removes cached hot data.
func InvalidateHotData(key string) error {
	if !IsRedisAvailable() {
		return nil
	}
	return redisClient.Del(redisCtx, hotDataCacheKey(key)).Err()
}

// ========== APP user history/favorites mirror ==========
//
// MySQL's {prefix}ulog remains the authoritative store. These helpers keep a
// compact per-user mirror in Redis so each write is immediately reflected in
// `{cache_flag}:app:history|favorites:{userID}:{mid}` instead of relying only
// on the old page-list cache.

// AppUserList is the mirrored first page plus its authoritative total count.
type AppUserList struct {
	List  []interface{} `json:"list"`
	Total int           `json:"total"`
}

func appUserListKey(kind string, userID, mid int) string {
	return fmt.Sprintf("app:%s:%d:%d", kind, userID, mid)
}

// CacheAppUserList writes the user/content-model mirror.
func CacheAppUserList(kind string, userID, mid int, data AppUserList) error {
	if userID <= 0 {
		return nil
	}
	return CacheHotData(appUserListKey(kind, userID, mid), data)
}

// GetAppUserList reads the user/content-model mirror.
func GetAppUserList(kind string, userID, mid int) (AppUserList, error) {
	var result AppUserList
	if userID <= 0 {
		return result, fmt.Errorf("invalid user")
	}
	err := GetHotData(appUserListKey(kind, userID, mid), &result)
	return result, err
}

// InvalidateAppUserList removes the user/content-model mirror.
func InvalidateAppUserList(kind string, userID, mid int) error {
	if userID <= 0 {
		return nil
	}
	return InvalidateHotData(appUserListKey(kind, userID, mid))
}
