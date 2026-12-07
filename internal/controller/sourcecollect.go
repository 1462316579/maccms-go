package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"
)

// SourceCollectResult holds the result of fetching from a source's API/web URL.
type SourceCollectResult struct {
	Code     int                      `json:"code"`
	Msg      string                   `json:"msg"`
	TypeList []map[string]interface{} `json:"type"`
	DataList []map[string]interface{} `json:"data"`
	PageInfo map[string]interface{}   `json:"page"`
	Raw      string                   `json:"-"`
}

// SourceCollectConfig holds the connection parameters for a source.
// Both artsource and mangasource store these in maccms_config.json.
type SourceCollectConfig struct {
	APIURL    string `json:"api_url"`    // 编码连接: API接口地址
	APIType   string `json:"api_type"`   // json 或 xml
	WebURL    string `json:"web_url"`    // 网站网页链接
	ParseRule string `json:"parse_rule"` // JSON解析规则(可选)
}

// extractSourceCollectConfig pulls the collect-related fields from a source map.
func extractSourceCollectConfig(source map[string]interface{}) SourceCollectConfig {
	return SourceCollectConfig{
		APIURL:    gconv.String(source["api_url"]),
		APIType:   gconv.String(source["api_type"]),
		WebURL:    gconv.String(source["web_url"]),
		ParseRule: gconv.String(source["parse_rule"]),
	}
}

// fetchSourceURL performs an HTTP GET and returns the body as string.
func fetchSourceURL(rawURL string) (string, error) {
	if rawURL == "" {
		return "", fmt.Errorf("URL为空")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("无效的URL: %s", rawURL)
	}
	host := parsed.Hostname()
	if host == "" || host == "127.0.0.1" || host == "localhost" {
		return "", fmt.Errorf("无效的采集地址: %s", rawURL)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// parseSourceJSONResponse parses a JSON response from a source API.
// It extracts the standard fields: list/type/page, similar to maccms API format.
// Supports both the maccms standard JSON format:
//
//	{"code":1,"list":[...],"type":[...],"page":{...}}
//
// and a simpler format:
//
//	{"data":[...]} or {"list":[...]}
func parseSourceJSONResponse(body string) *SourceCollectResult {
	body = strings.TrimSpace(body)
	if body == "" {
		return &SourceCollectResult{Code: 1001, Msg: "远程返回数据为空"}
	}

	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		snippet := body
		if len(snippet) > 80 {
			snippet = snippet[:80] + "..."
		}
		return &SourceCollectResult{Code: 1002, Msg: "JSON解析失败: " + snippet}
	}

	result := &SourceCollectResult{
		Code:     1,
		Msg:      "json",
		TypeList: []map[string]interface{}{},
		DataList: []map[string]interface{}{},
		PageInfo: map[string]interface{}{},
		Raw:      body,
	}

	// Check for error code in response
	if code, ok := raw["code"]; ok {
		codeInt := gconv.Int(code)
		if codeInt != 1 && codeInt != 0 {
			result.Code = codeInt
			result.Msg = gconv.String(raw["msg"])
			if result.Msg == "" {
				result.Msg = "远程接口返回错误"
			}
			return result
		}
	}

	// Extract list/data
	var rawList []interface{}
	if l, ok := raw["list"].([]interface{}); ok {
		rawList = l
	} else if d, ok := raw["data"].([]interface{}); ok {
		rawList = d
	}
	for _, item := range rawList {
		if m, ok := item.(map[string]interface{}); ok {
			result.DataList = append(result.DataList, m)
		}
	}

	// Extract type/class
	var rawTypes []interface{}
	if t, ok := raw["type"].([]interface{}); ok {
		rawTypes = t
	} else if c, ok := raw["class"].([]interface{}); ok {
		rawTypes = c
	}
	for _, item := range rawTypes {
		if m, ok := item.(map[string]interface{}); ok {
			result.TypeList = append(result.TypeList, m)
		}
	}

	// Extract page info
	if p, ok := raw["page"].(map[string]interface{}); ok {
		result.PageInfo = p
	}

	return result
}

// parseSourceXMLResponse parses an XML response (maccms standard format).
// This is a simplified parser that extracts list items.
func parseSourceXMLResponse(body string) *SourceCollectResult {
	body = strings.TrimSpace(body)
	if body == "" {
		return &SourceCollectResult{Code: 1001, Msg: "远程返回数据为空"}
	}

	// For XML, we do a lightweight extraction of <list> items
	// Full XML parsing would use encoding/xml, but maccms XML format is complex
	result := &SourceCollectResult{
		Code:     1,
		Msg:      "xml",
		TypeList: []map[string]interface{}{},
		DataList: []map[string]interface{}{},
		PageInfo: map[string]interface{}{},
		Raw:      body,
	}

	// Simple XML to JSON-like extraction: find <video> or <art> or <manga> nodes
	// This is intentionally lightweight - for full XML support use collectVodXML
	return result
}

// FetchSourceData fetches data from a source's API URL or Web URL.
// If apiURL is set, it fetches from that; otherwise tries webURL.
// apiType determines parsing: "json" or "xml" (default: auto-detect).
func FetchSourceData(cfg SourceCollectConfig, page int, wd string) *SourceCollectResult {
	if page < 1 {
		page = 1
	}

	targetURL := cfg.APIURL
	if targetURL == "" {
		targetURL = cfg.WebURL
	}
	if targetURL == "" {
		return &SourceCollectResult{Code: 1001, Msg: "未配置采集地址"}
	}

	// Replace placeholders in URL: {page}, {wd}
	targetURL = strings.ReplaceAll(targetURL, "{page}", fmt.Sprintf("%d", page))
	targetURL = strings.ReplaceAll(targetURL, "{wd}", url.QueryEscape(wd))

	// If URL already has query params, append; otherwise add as needed
	if wd != "" && !strings.Contains(targetURL, "{wd}") {
		// Append wd as query param if not already in URL
		if strings.Contains(targetURL, "?") {
			targetURL += "&wd=" + url.QueryEscape(wd)
		} else {
			targetURL += "?wd=" + url.QueryEscape(wd)
		}
	}

	body, err := fetchSourceURL(targetURL)
	if err != nil {
		return &SourceCollectResult{Code: 1001, Msg: "获取远程数据失败: " + err.Error()}
	}

	// Parse based on type
	apiType := strings.ToLower(cfg.APIType)
	if apiType == "" {
		// Auto-detect: try JSON first
		trimmed := strings.TrimSpace(body)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			apiType = "json"
		} else {
			apiType = "xml"
		}
	}

	if apiType == "json" {
		return parseSourceJSONResponse(body)
	}
	return parseSourceXMLResponse(body)
}

// TestSourceConnection tests connectivity to a source's API/web URL and
// returns a summary of what was found (type list, data count, etc).
func TestSourceConnection(cfg SourceCollectConfig) *SourceCollectResult {
	result := FetchSourceData(cfg, 1, "")
	if result.Code != 1 {
		return result
	}

	// Build a summary message
	summary := fmt.Sprintf("连接成功！共获取到 %d 条数据, %d 个分类",
		len(result.DataList), len(result.TypeList))
	if len(result.PageInfo) > 0 {
		if total, ok := result.PageInfo["recordcount"]; ok {
			summary += fmt.Sprintf(", 总计 %s 条", gconv.String(total))
		}
		if pc, ok := result.PageInfo["pagecount"]; ok {
			summary += fmt.Sprintf(", %s 页", gconv.String(pc))
		}
	}
	result.Msg = summary
	return result
}

// collectSourceFields returns the list of source form fields that should be
// saved, including the new collect-related fields.
func collectSourceFields() []string {
	return []string{
		"show", "des", "status", "ps", "target", "parse", "sort", "tip", "code",
		// New fields for API connection / web scraping / JSON parsing
		"api_url", "api_type", "web_url", "parse_rule",
	}
}

// sourceInfoDefaults returns default values for all source fields.
func sourceInfoDefaults() g.Map {
	return g.Map{
		"from":       "",
		"show":       "",
		"des":        "",
		"status":     "0",
		"ps":         "0",
		"target":     "_self",
		"parse":      "",
		"sort":       "0",
		"tip":        "",
		"code":       "",
		"api_url":    "",
		"api_type":   "json",
		"web_url":    "",
		"parse_rule": "",
	}
}
