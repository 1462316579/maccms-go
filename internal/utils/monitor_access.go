package utils

import (
	"sync"
	"time"
)

// AccessMetric 是单个 IP 在一分钟内的访问聚合。
// 与请求指标一样，请求路径只写内存，cron 再按阈值决定是否落库。
type AccessMetric struct {
	Hits     int
	Err4     int
	Err5     int
	Scan     int
	BadUA    int
	Blocked  int
	LastUA   string
	LastPath string
}

var (
	accessMetricsMu      sync.Mutex
	accessMetricsRecords = map[int64]map[string]*AccessMetric{}
)

// RecordAccess 记录一次访问，不做任何数据库操作。
func RecordAccess(ip, path, userAgent string, status int) {
	if ip == "" {
		ip = "unknown"
	}
	minute := time.Now().Unix() / 60 * 60

	accessMetricsMu.Lock()
	bucket := accessMetricsRecords[minute]
	if bucket == nil {
		bucket = map[string]*AccessMetric{}
		accessMetricsRecords[minute] = bucket
	}
	item := bucket[ip]
	if item == nil {
		item = &AccessMetric{}
		bucket[ip] = item
	}
	item.Hits++
	if status >= 400 && status < 500 {
		item.Err4++
	}
	if status >= 500 {
		item.Err5++
	}
	if status == 429 {
		item.Blocked++
	}
	if suspiciousPath(path) {
		item.Scan++
	}
	if suspiciousUA(userAgent) {
		item.BadUA++
	}
	item.LastUA = truncateAccessText(userAgent, 255)
	item.LastPath = truncateAccessText(path, 255)
	accessMetricsMu.Unlock()
}

// FlushAccessRecords 取出并清空所有尚未处理的 IP×分钟访问记录。
func FlushAccessRecords() map[int64]map[string]AccessMetric {
	accessMetricsMu.Lock()
	records := accessMetricsRecords
	accessMetricsRecords = map[int64]map[string]*AccessMetric{}
	accessMetricsMu.Unlock()

	out := make(map[int64]map[string]AccessMetric, len(records))
	for minute, bucket := range records {
		items := make(map[string]AccessMetric, len(bucket))
		for ip, item := range bucket {
			items[ip] = *item
		}
		out[minute] = items
	}
	return out
}

func suspiciousPath(path string) bool {
	needles := []string{
		"/.env", "/.git/", "/wp-admin/", "/wp-login.php", "/phpmyadmin/",
		"/xmlrpc.php", "/config.json", "/actuator/", "/sql/", "/shell.php",
	}
	for _, needle := range needles {
		if containsFold(path, needle) {
			return true
		}
	}
	return false
}

func suspiciousUA(ua string) bool {
	uaLower := lowerASCII(ua)
	if uaLower == "" {
		return true
	}
	for _, needle := range []string{"sqlmap", "nikto", "acunetix", "nessus", "wpscan", "python-requests", "curl/", "wget/", "masscan", "nmap"} {
		if containsFold(uaLower, needle) {
			return true
		}
	}
	return false
}

func containsFold(s, needle string) bool {
	return stringsContainsLower(lowerASCII(s), lowerASCII(needle))
}

func stringsContainsLower(s, needle string) bool {
	if needle == "" {
		return true
	}
	for i := 0; i+len(needle) <= len(s); i++ {
		if s[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func truncateAccessText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
