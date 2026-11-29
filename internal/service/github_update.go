package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const GitHubReleaseRepo = "1462316579/maccms10-go"

type GitHubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type GitHubReleaseInfo struct {
	TagName string               `json:"tag_name"`
	Body    string               `json:"body"`
	HTMLURL string               `json:"html_url"`
	Assets  []GitHubReleaseAsset `json:"assets"`
}

type UpdateCheckResult struct {
	HasUpdate     bool   `json:"has_update"`
	Current       string `json:"current"`
	Latest        string `json:"latest"`
	Tag           string `json:"tag"`
	Body          string `json:"body"`
	ReleaseURL    string `json:"release_url"`
	DownloadURL   string `json:"download_url"`
	CheckedAt     string `json:"checked_at"`
	Error         string `json:"error,omitempty"`
}

var (
	updateCacheMu sync.Mutex
	updateCache   *UpdateCheckResult
	updateCacheAt time.Time
)

func CheckGitHubUpdate(current string) UpdateCheckResult {
	current = strings.TrimSpace(strings.TrimPrefix(current, "v"))
	if current == "" {
		current = "0.0.0"
	}

	updateCacheMu.Lock()
	if updateCache != nil && time.Since(updateCacheAt) < 10*time.Minute {
		cached := *updateCache
		cached.Current = current
		cached.HasUpdate = CompareVersion(cached.Latest, current) > 0
		updateCacheMu.Unlock()
		return cached
	}
	updateCacheMu.Unlock()

	res := UpdateCheckResult{Current: current, CheckedAt: time.Now().Format("2006-01-02 15:04:05")}
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", GitHubReleaseRepo), nil)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "maccms-go-updater")
	resp, err := client.Do(req)
	if err != nil {
		res.Error = err.Error()
		return cacheUpdateResult(res)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		res.Error = fmt.Sprintf("github status %d", resp.StatusCode)
		return cacheUpdateResult(res)
	}
	var rel GitHubReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		res.Error = err.Error()
		return cacheUpdateResult(res)
	}
	latest := strings.TrimSpace(strings.TrimPrefix(rel.TagName, "v"))
	res.Latest = latest
	res.Tag = rel.TagName
	res.Body = rel.Body
	res.ReleaseURL = rel.HTMLURL
	res.DownloadURL = pickReleaseAsset(rel.Assets)
	res.HasUpdate = CompareVersion(latest, current) > 0
	return cacheUpdateResult(res)
}

func cacheUpdateResult(res UpdateCheckResult) UpdateCheckResult {
	updateCacheMu.Lock()
	copy := res
	updateCache = &copy
	updateCacheAt = time.Now()
	updateCacheMu.Unlock()
	return res
}

func pickReleaseAsset(assets []GitHubReleaseAsset) string {
	// Prefer linux amd64 for this deployment target; fallback to any asset.
	prefer := []string{"linux-amd64", "linux_amd64", "amd64", ".exe", "arm64"}
	for _, p := range prefer {
		for _, a := range assets {
			if strings.Contains(strings.ToLower(a.Name), p) {
				return a.BrowserDownloadURL
			}
		}
	}
	if len(assets) > 0 {
		return assets[0].BrowserDownloadURL
	}
	return ""
}

// CompareVersion compares semantic-like dot versions. Returns 1 if a>b, -1 if a<b, 0 equal.
func CompareVersion(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(pa) { ai = pa[i] }
		if i < len(pb) { bi = pb[i] }
		if ai > bi { return 1 }
		if ai < bi { return -1 }
	}
	return 0
}

func parseVersionParts(v string) []int {
	v = strings.TrimSpace(strings.TrimPrefix(v, "v"))
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.FieldsFunc(v, func(r rune) bool { return r < '0' || r > '9' })
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if p == "" { continue }
		n, err := strconv.Atoi(p)
		if err != nil { n = 0 }
		out = append(out, n)
	}
	if len(out) == 0 { out = []int{0} }
	return out
}
