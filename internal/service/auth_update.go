package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
)

// AuthReleaseInfo mirrors the release feed published by the authorization
// center. It is also returned to the admin update dialog.
type AuthReleaseInfo struct {
	Product     string `json:"product"`
	Version     string `json:"version"`
	DirectURL   string `json:"direct_url"`
	SHA256      string `json:"sha256"`
	Notes       string `json:"notes"`
	SQLUpdates  string `json:"sql_updates,omitempty"`
	Force       bool   `json:"force"`
	PublishedAt string `json:"published_at"`
	HasUpdate   bool   `json:"has_update"`
}

// AuthUpdateCheck is the result consumed by the admin update popup.
type AuthUpdateCheck struct {
	HasUpdate bool            `json:"has_update"`
	Current   string          `json:"current"`
	Latest    *AuthReleaseInfo `json:"latest,omitempty"`
	CheckedAt string          `json:"checked_at"`
	Error     string          `json:"error,omitempty"`
}

type authReleaseFeedResponse struct {
	Code int              `json:"code"`
	Msg  string           `json:"msg"`
	Data *AuthReleaseInfo `json:"data,omitempty"`
}

var (
	authUpdateCacheMu sync.Mutex
	authUpdateCache   *AuthUpdateCheck
	authUpdateCacheAt time.Time
)

const (
	authReleaseProduct    = "maccms10-go"
	authUpdateMaxFileSize = int64(512) << 20
)

// CheckAuthUpdate asks the authorization center whether a newer maccms-go
// backend package has been published. Results are cached briefly so the admin
// dialog does not hit the authorization center on every page load.
func CheckAuthUpdate() AuthUpdateCheck {
	current := strings.TrimSpace(strings.TrimPrefix(consts.AppVersion, "v"))
	if current == "" {
		current = "0.0.0"
	}

	authUpdateCacheMu.Lock()
	if authUpdateCache != nil && authUpdateCache.Current == current {
		ttl := 5 * time.Minute
		if authUpdateCache.Error != "" {
			ttl = 30 * time.Second
		}
		if time.Since(authUpdateCacheAt) < ttl {
			cached := *authUpdateCache
			authUpdateCacheMu.Unlock()
			return cached
		}
	}
	authUpdateCacheMu.Unlock()

	res := AuthUpdateCheck{
		Current:   current,
		CheckedAt: time.Now().Format("2006-01-02 15:04:05"),
	}

	cfg := config.GetInstance()
	authURL := strings.TrimSpace(cfg.Auth.URL)
	if v := strings.TrimSpace(os.Getenv("MACCMS_AUTH_URL")); v != "" {
		authURL = v
	}
	if authURL == "" {
		res.Error = "未配置授权中心地址"
		return cacheAuthUpdateCheck(res)
	}

	query := url.Values{}
	query.Set("product", authReleaseProduct)
	query.Set("current_version", current)
	if token := strings.TrimSpace(cfg.Auth.Token); token != "" {
		query.Set("token", token)
	}
	endpoint := strings.TrimRight(authURL, "/") + "/api/go/release/latest?" + query.Encode()

	timeout := cfg.Auth.Timeout
	if timeout <= 0 {
		timeout = 8
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		res.Error = err.Error()
		return cacheAuthUpdateCheck(res)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "maccms-go-updater/"+consts.AppVersion)

	client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		res.Error = "无法连接授权中心: " + err.Error()
		return cacheAuthUpdateCheck(res)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		res.Error = fmt.Sprintf("授权中心返回 HTTP %d", resp.StatusCode)
		return cacheAuthUpdateCheck(res)
	}

	var feed authReleaseFeedResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&feed); err != nil {
		res.Error = "授权中心响应格式错误: " + err.Error()
		return cacheAuthUpdateCheck(res)
	}
	if feed.Code != 1 {
		msg := strings.TrimSpace(feed.Msg)
		if msg == "" {
			msg = "获取发布版本失败"
		}
		res.Error = msg
		return cacheAuthUpdateCheck(res)
	}
	if feed.Data == nil {
		return cacheAuthUpdateCheck(res)
	}

	info := *feed.Data
	info.Version = strings.TrimSpace(strings.TrimPrefix(info.Version, "v"))
	info.HasUpdate = CompareVersion(info.Version, current) > 0
	res.HasUpdate = info.HasUpdate
	res.Latest = &info
	return cacheAuthUpdateCheck(res)
}

func cacheAuthUpdateCheck(res AuthUpdateCheck) AuthUpdateCheck {
	authUpdateCacheMu.Lock()
	copy := res
	authUpdateCache = &copy
	authUpdateCacheAt = time.Now()
	authUpdateCacheMu.Unlock()
	return res
}

// LatestAuthRelease returns the current release regardless of whether it is
// newer than the running binary. It re-fetches the feed to avoid trusting
// version data posted by the browser.
func LatestAuthRelease() (*AuthReleaseInfo, error) {
	check := CheckAuthUpdate()
	if check.Error != "" {
		return nil, fmt.Errorf("%s", check.Error)
	}
	if check.Latest == nil {
		return nil, fmt.Errorf("授权中心暂无发布版本")
	}
	return check.Latest, nil
}

// InstallAuthUpdate downloads the published backend binary, validates it,
// applies its SQL updates and stages the binary for restart. The restart is
// deliberately performed by the caller after the HTTP response has been sent.
// It returns the staged path that should be passed to ApplyStagedUpdate.
func InstallAuthUpdate(expectedVersion string) (string, *AuthReleaseInfo, error) {
	info, err := LatestAuthRelease()
	if err != nil {
		return "", nil, err
	}
	if info.DirectURL == "" {
		return "", info, fmt.Errorf("发布版本未配置直连地址")
	}
	parsed, err := url.Parse(info.DirectURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", info, fmt.Errorf("直连地址不是有效的 http/https 地址")
	}
	if expected := strings.TrimSpace(strings.TrimPrefix(expectedVersion, "v")); expected != "" &&
		expected != info.Version {
		return "", info, fmt.Errorf("发布版本已变化，请刷新后重试")
	}

	stagedPath, err := downloadAuthBinary(info)
	if err != nil {
		return "", info, err
	}
	if err := applyAuthReleaseSQL(info.Version, info.SHA256, info.SQLUpdates); err != nil {
		_ = os.Remove(stagedPath)
		return "", info, err
	}
	return stagedPath, info, nil
}

func downloadAuthBinary(info *AuthReleaseInfo) (string, error) {
	dir := PendingDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建更新目录失败: %v", err)
	}

	client := &http.Client{Timeout: 10 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, info.DirectURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "maccms-go-updater/"+consts.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载更新包失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载更新包返回 HTTP %d", resp.StatusCode)
	}

	safeVersion := safeReleaseName(info.Version)
	finalPath := filepath.Join(dir, fmt.Sprintf("maccms-auth-update-%s-%d.download", safeVersion, time.Now().UnixNano()))
	tmpPath := finalPath + ".tmp"
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return "", err
	}

	hasher := sha256.New()
	writer := io.MultiWriter(out, hasher)
	written, copyErr := io.CopyN(writer, resp.Body, authUpdateMaxFileSize+1)
	closeErr := out.Close()
	if copyErr != nil && copyErr != io.EOF {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("读取更新包失败: %v", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("关闭更新包失败: %v", closeErr)
	}
	if written <= 0 || written > authUpdateMaxFileSize {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("更新包为空或超过 %d MB", authUpdateMaxFileSize>>20)
	}

	actualSHA := strings.ToLower(hex.EncodeToString(hasher.Sum(nil)))
	expectedSHA := normalizeSHA256(info.SHA256)
	if expectedSHA != "" && actualSHA != expectedSHA {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("更新包 SHA256 校验失败，期望 %s，实际 %s", expectedSHA, actualSHA)
	}
	if !isLikelyExecutable(tmpPath) {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("下载内容不是可执行文件，请检查直连地址")
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}

func normalizeSHA256(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "sha256:")
	return strings.ReplaceAll(s, " ", "")
}

func isLikelyExecutable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 4)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	buf = buf[:n]
	return (len(buf) >= 4 && string(buf) == "\x7fELF") || (len(buf) >= 2 && string(buf[:2]) == "MZ")
}

func applyAuthReleaseSQL(version, sha, script string) error {
	script = strings.TrimSpace(script)
	if script == "" {
		return nil
	}

	cfg := config.GetInstance()
	for _, token := range []string{"{{prefix}}", "{prefix}", "__PREFIX__"} {
		script = strings.ReplaceAll(script, token, cfg.Database.Prefix)
	}

	sqlHash := sha256.Sum256([]byte(script))
	markerDir := filepath.Join(filepath.Dir(PendingDir()), "applied")
	markerPath := filepath.Join(markerDir, fmt.Sprintf("%s-%s.json", safeReleaseName(version), hex.EncodeToString(sqlHash[:8])))
	if _, err := os.Stat(markerPath); err == nil {
		return nil
	}

	db, err := GetDB()
	if err != nil {
		return fmt.Errorf("连接数据库失败，无法执行更新 SQL: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := ExecuteSQLContent(ctx, db, script); err != nil {
		return fmt.Errorf("数据库更新失败: %v", err)
	}

	if err := os.MkdirAll(markerDir, 0755); err == nil {
		payload, _ := json.Marshal(map[string]string{
			"version":    version,
			"sha256":     normalizeSHA256(sha),
			"sql_sha256": hex.EncodeToString(sqlHash[:]),
			"applied_at": time.Now().Format("2006-01-02 15:04:05"),
		})
		_ = os.WriteFile(markerPath, payload, 0644)
	}
	return nil
}

func safeReleaseName(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "v"))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := b.String()
	if out == "" {
		return "unknown"
	}
	return out
}
