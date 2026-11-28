package utils

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// AliyunSMSConfig holds Aliyun SMS configuration.
type AliyunSMSConfig struct {
	AppKey    string // AccessKey ID
	AppSecret string // AccessKey Secret
	Sign      string // SMS signature (签名)
}

// AliyunSMSResponse represents the API response from Aliyun SMS.
type AliyunSMSResponse struct {
	RequestID string `json:"RequestId"`
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	BizID     string `json:"BizId,omitempty"`
}

// SendAliyunSMS sends an SMS via Aliyun Dysmsapi HTTP API.
// phone: recipient phone number (e.g. 13800138000)
// templateCode: SMS template code (e.g. SMS_123456789)
// templateParams: JSON string of template variables (e.g. {"code":"123456"})
func SendAliyunSMS(phone, templateCode, templateParams string, cfg AliyunSMSConfig) (*AliyunSMSResponse, error) {
	if cfg.AppKey == "" || cfg.AppSecret == "" {
		return nil, fmt.Errorf("阿里云短信配置不完整，请先配置AppKey和AppSecret")
	}
	if cfg.Sign == "" {
		return nil, fmt.Errorf("阿里云短信签名未配置")
	}
	if phone == "" {
		return nil, fmt.Errorf("手机号不能为空")
	}
	if templateCode == "" {
		return nil, fmt.Errorf("模板编号不能为空")
	}

	apiURL := "https://dysmsapi.aliyuncs.com/"

	params := map[string]string{
		"Action":          "SendSms",
		"Version":         "2017-05-25",
		"Format":          "JSON",
		"AccessKeyId":     cfg.AppKey,
		"SignatureMethod": "HMAC-SHA1",
		"SignatureVersion": "1.0",
		"SignatureNonce":  fmt.Sprintf("%d", time.Now().UnixNano()),
		"Timestamp":       time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"PhoneNumbers":    phone,
		"SignName":        cfg.Sign,
		"TemplateCode":    templateCode,
		"TemplateParam":   templateParams,
	}

	// Generate signature
	signature := aliyunSign(params, cfg.AppSecret)
	params["Signature"] = signature

	// Build query string
	query := url.Values{}
	for k, v := range params {
		query.Set(k, v)
	}

	req, err := http.NewRequest("POST", apiURL, strings.NewReader(query.Encode()))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求阿里云短信API失败: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %v", err)
	}

	var result AliyunSMSResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %v", err)
	}

	if result.Code != "OK" {
		return &result, fmt.Errorf("阿里云短信错误: %s - %s", result.Code, result.Message)
	}

	return &result, nil
}

// aliyunSign generates HMAC-SHA1 signature for Aliyun API request.
func aliyunSign(params map[string]string, secret string) string {
	// Sort parameter keys
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Build canonicalized query
	var queryParts []string
	for _, k := range keys {
		queryParts = append(queryParts,
			url.QueryEscape(k)+"="+url.QueryEscape(params[k]))
	}
	canonicalizedQuery := strings.Join(queryParts, "&")

	// Build string to sign
	stringToSign := "GET&" + url.QueryEscape("/") + "&" + url.QueryEscape(canonicalizedQuery)

	// HMAC-SHA1
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	return signature
}
