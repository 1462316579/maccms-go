package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	redisClient *redis.Client
	redisCtx    = context.Background()
)

// InitRedis initializes the Redis client. Redis is optional: every helper
// below degrades to a no-op when the client is unavailable.
func InitRedis(addr, password string, db int) error {
	redisClient = redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	_, err := redisClient.Ping(redisCtx).Result()
	if err != nil {
		redisClient = nil
		return fmt.Errorf("redis connection failed: %w", err)
	}
	return nil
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

const hotDataCachePrefix = "hot:"
const hotDataCacheTTL = 5 * time.Minute

// CacheHotData caches frequently accessed data.
func CacheHotData(key string, data interface{}) error {
	if !IsRedisAvailable() {
		return nil
	}
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return redisClient.Set(redisCtx, hotDataCachePrefix+key, jsonData, hotDataCacheTTL).Err()
}

// GetHotData retrieves cached hot data.
func GetHotData(key string, dest interface{}) error {
	if !IsRedisAvailable() {
		return fmt.Errorf("redis not available")
	}
	data, err := redisClient.Get(redisCtx, hotDataCachePrefix+key).Result()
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
	return redisClient.Del(redisCtx, hotDataCachePrefix+key).Err()
}
