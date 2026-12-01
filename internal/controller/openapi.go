package controller

import (
	"github.com/gogf/gf/v2/frame/g"
)

// BuildOpenAPISpec generates a minimal OpenAPI 3.0 specification for the API docs page.
func BuildOpenAPISpec() g.Map {
	baseURL := "/api/index"

	tags := []g.Map{
		{"name": "Vod", "description": "视频"},
		{"name": "Art", "description": "小说"},
		{"name": "Type", "description": "分类"},
		{"name": "User", "description": "用户"},
		{"name": "Auth", "description": "认证与权限"},
		{"name": "Search", "description": "搜索"},
		{"name": "Provide", "description": "采集聚合接口"},
	}

	paths := g.Map{
		"/vod/index": g.Map{
			"get": g.Map{
				"tags":    []string{"Vod"},
				"summary": "视频列表",
				"parameters": []g.Map{
					{"name": "page", "in": "query", "schema": g.Map{"type": "integer"}},
					{"name": "limit", "in": "query", "schema": g.Map{"type": "integer"}},
					{"name": "type", "in": "query", "schema": g.Map{"type": "integer"}},
				},
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/vod/get_detail": g.Map{
			"get": g.Map{
				"tags":    []string{"Vod"},
				"summary": "视频详情",
				"parameters": []g.Map{
					{"name": "ids", "in": "query", "required": true, "schema": g.Map{"type": "string"}},
				},
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/art/index": g.Map{
			"get": g.Map{
				"tags":    []string{"Art"},
				"summary": "小说列表",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/type/index": g.Map{
			"get": g.Map{
				"tags":    []string{"Type"},
				"summary": "分类列表",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/user/login": g.Map{
			"post": g.Map{
				"tags":    []string{"User"},
				"summary": "用户登录",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/user/register": g.Map{
			"post": g.Map{
				"tags":    []string{"User"},
				"summary": "用户注册",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/auth/me": g.Map{
			"get": g.Map{
				"tags":    []string{"Auth"},
				"summary": "当前登录用户信息",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/search/index": g.Map{
			"get": g.Map{
				"tags":    []string{"Search"},
				"summary": "搜索",
				"parameters": []g.Map{
					{"name": "wd", "in": "query", "required": true, "schema": g.Map{"type": "string"}},
				},
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
		"/provide/vod": g.Map{
			"get": g.Map{
				"tags":    []string{"Provide"},
				"summary": "采集视频接口",
				"responses": g.Map{
					"200": g.Map{"description": "成功"},
				},
			},
		},
	}

	return g.Map{
		"openapi": "3.0.3",
		"info": g.Map{
			"title":       "MacCMS V10 API",
			"description": "苹果CMS V10 对外 API",
			"version":     "2.0.0",
		},
		"servers": []g.Map{
			{"url": baseURL, "description": "当前站点 API 入口"},
		},
		"tags":  tags,
		"paths": paths,
	}
}
