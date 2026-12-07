package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type aiSeoResult struct {
	Title       string `json:"title"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Status      int    `json:"status"`
}

func aiSeoConfig() (enabled bool, apiKey, apiBase, model string, timeout int, errMsg string) {
	cfgData := loadMaccmsConfig()
	seo, _ := cfgData["ai_seo"].(map[string]interface{})
	if seo == nil {
		seo = map[string]interface{}{}
	}
	if gconv.String(seo["enabled"]) != "1" {
		return false, "", "", "", 0, "AI SEO 未启用"
	}
	apiKey = strings.TrimSpace(gconv.String(seo["api_key"]))
	if apiKey == "" {
		// fallback to ai_search credentials? keep simple: require key
		return false, "", "", "", 0, "未配置 AI SEO API Key"
	}
	apiBase = strings.TrimRight(strings.TrimSpace(gconv.String(seo["api_base"])), "/")
	if apiBase == "" {
		apiBase = "https://api.openai.com/v1"
	}
	model = strings.TrimSpace(gconv.String(seo["model"]))
	if model == "" {
		model = "gpt-4o-mini"
	}
	timeout = gconv.Int(seo["timeout"])
	if timeout <= 0 {
		timeout = 30
	}
	return true, apiKey, apiBase, model, timeout, ""
}

func callAiSeoGenerate(ctx context.Context, apiKey, apiBase, model string, timeout int, name, content string) (*aiSeoResult, error) {
	name = strings.TrimSpace(name)
	content = strings.TrimSpace(content)
	if len([]rune(content)) > 1200 {
		content = string([]rune(content)[:1200])
	}
	prompt := fmt.Sprintf("请为以下内容生成SEO信息。只返回JSON对象，不要markdown，不要解释。字段：title(<=60字), keywords(3-8个，逗号分隔), description(<=160字)。\n名称：%s\n内容：%s", name, content)
	payload := g.Map{
		"model": model,
		"messages": []g.Map{
			{"role": "system", "content": "你是SEO助手。只输出JSON对象，键为title,keywords,description。"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.4,
	}
	body, _ := json.Marshal(payload)
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, apiBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AI接口返回 %d: %s", resp.StatusCode, string(respBody))
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("解析AI响应失败")
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("AI未返回内容")
	}
	raw := strings.TrimSpace(result.Choices[0].Message.Content)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	// try extract json object
	if i := strings.Index(raw, "{"); i >= 0 {
		if j := strings.LastIndex(raw, "}"); j > i {
			raw = raw[i : j+1]
		}
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("解析AI SEO JSON失败")
	}
	out := &aiSeoResult{
		Title:       strings.TrimSpace(gconv.String(parsed["title"])),
		Keywords:    strings.TrimSpace(gconv.String(parsed["keywords"])),
		Description: strings.TrimSpace(gconv.String(parsed["description"])),
		Status:      1,
	}
	return out, nil
}

func handleAiSeoGenerate(r *ghttp.Request, mid string) {
	id := gconv.Int(r.Get("id"))
	if id <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请先保存后再生成SEO"})
		return
	}
	ok, apiKey, apiBase, model, timeout, errMsg := aiSeoConfig()
	if !ok {
		r.Response.WriteJson(g.Map{"code": 0, "msg": errMsg})
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	cfg := config.GetInstance()
	var table, idField, nameField, tagField, blurbField, contentField string
	var titleField, keywordsField, descField string
	switch mid {
	case "art", "2":
		table = cfg.Database.Prefix + "art"
		idField, nameField, tagField, blurbField, contentField = "art_id", "art_name", "art_tag", "art_blurb", "art_content"
		titleField, keywordsField, descField = "art_title", "", ""
	case "manga", "12":
		table = cfg.Database.Prefix + "manga"
		idField, nameField, tagField, blurbField, contentField = "manga_id", "manga_name", "manga_tag", "manga_blurb", "manga_content"
		titleField, keywordsField, descField = "", "", ""
	case "drama", "13":
		table = cfg.Database.Prefix + "drama"
		idField, nameField, tagField, blurbField, contentField = "drama_id", "drama_name", "drama_tag", "drama_blurb", "drama_content"
		titleField, keywordsField, descField = "", "", ""
	default: // vod
		table = cfg.Database.Prefix + "vod"
		idField, nameField, tagField, blurbField, contentField = "vod_id", "vod_name", "vod_tag", "vod_blurb", "vod_content"
		titleField, keywordsField, descField = "", "", ""
	}
	rec, err := db.Model(table).Where(idField, id).One()
	if err != nil || rec == nil || rec.IsEmpty() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "记录不存在"})
		return
	}
	name := strings.TrimSpace(rec[nameField].String())
	tag := strings.TrimSpace(rec[tagField].String())
	blurb := strings.TrimSpace(rec[blurbField].String())
	content := strings.TrimSpace(rec[contentField].String())
	source := content
	if source == "" {
		source = blurb
	}
	if source == "" {
		source = tag
	}
	seo, err := callAiSeoGenerate(r.Context(), apiKey, apiBase, model, timeout, name, source)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "AI SEO生成失败: " + err.Error()})
		return
	}
	if seo.Title == "" {
		seo.Title = name
	}
	if seo.Keywords == "" {
		seo.Keywords = tag
	}
	if seo.Description == "" {
		seo.Description = blurb
	}
	// try persist to existing columns
	update := g.Map{}
	for col, val := range map[string]string{titleField: seo.Title, keywordsField: seo.Keywords, descField: seo.Description} {
		if col == "" || val == "" {
			continue
		}
		// only update if column is one of the known seo-like fields we intend to write
		update[col] = val
	}
	if len(update) > 0 {
		_, _ = db.Model(table).Where(idField, id).Data(update).Update()
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{
		"title":       seo.Title,
		"keywords":    seo.Keywords,
		"description": seo.Description,
		"status":      1,
	}})
}
