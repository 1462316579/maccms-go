package utils

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// HTTPRequestMetric 是一分钟内的 HTTP 请求聚合数据。
// 请求路径只更新内存计数器，真正的落库由监控 cron 每分钟完成。
type HTTPRequestMetric struct {
	Req        float64
	Err4       float64
	Err5       float64
	Slow       float64
	MaxLatency float64
	P95Latency float64
}

type httpRequestBucket struct {
	req     int64
	err4    int64
	err5    int64
	slow    int64
	maxMS   float64
	latency []float64
	scale   float64
}

var (
	httpMetricsMu      sync.Mutex
	httpMetricsBuckets = map[int64]*httpRequestBucket{}
	httpMetricsCounter atomic.Int64
	httpMetricsRate    atomic.Int64 // 采样百分比，默认 100
)

func init() {
	httpMetricsRate.Store(100)
}

// SetHTTPMetricsSampleRate 设置请求指标采样百分比（1-100）。
func SetHTTPMetricsSampleRate(rate int) {
	if rate < 1 {
		rate = 1
	}
	if rate > 100 {
		rate = 100
	}
	httpMetricsRate.Store(int64(rate))
}

// RecordHTTPRequest 记录一次请求。调用方不要在请求路径里做数据库写入。
func RecordHTTPRequest(status int, duration time.Duration) {
	rate := httpMetricsRate.Load()
	if rate < 100 {
		seq := httpMetricsCounter.Add(1)
		if seq%100 > rate {
			return
		}
	}

	ms := float64(duration) / float64(time.Millisecond)
	minute := time.Now().Unix() / 60 * 60

	httpMetricsMu.Lock()
	bucket := httpMetricsBuckets[minute]
	if bucket == nil {
		bucket = &httpRequestBucket{scale: 100.0 / float64(rate)}
		httpMetricsBuckets[minute] = bucket
	}
	bucket.req++
	if status >= 400 && status < 500 {
		bucket.err4++
	}
	if status >= 500 {
		bucket.err5++
	}
	if ms >= 500 {
		bucket.slow++
	}
	if ms > bucket.maxMS {
		bucket.maxMS = ms
	}
	if len(bucket.latency) < 10000 {
		bucket.latency = append(bucket.latency, ms)
	}
	httpMetricsMu.Unlock()
}

// FlushHTTPRequestMetrics 取出并清空所有尚未落库的分钟桶。
func FlushHTTPRequestMetrics() map[int64]HTTPRequestMetric {
	httpMetricsMu.Lock()
	buckets := httpMetricsBuckets
	httpMetricsBuckets = map[int64]*httpRequestBucket{}
	httpMetricsMu.Unlock()

	out := make(map[int64]HTTPRequestMetric, len(buckets))
	for minute, bucket := range buckets {
		sort.Float64s(bucket.latency)
		p95 := 0.0
		if n := len(bucket.latency); n > 0 {
			idx := int(float64(n)*0.95) - 1
			if idx < 0 {
				idx = 0
			}
			if idx >= n {
				idx = n - 1
			}
			p95 = bucket.latency[idx]
		}
		out[minute] = HTTPRequestMetric{
			Req:        float64(bucket.req) * bucket.scale,
			Err4:       float64(bucket.err4) * bucket.scale,
			Err5:       float64(bucket.err5) * bucket.scale,
			Slow:       float64(bucket.slow) * bucket.scale,
			MaxLatency: bucket.maxMS,
			P95Latency: p95,
		}
	}
	return out
}
