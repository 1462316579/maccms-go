package controller

import (
	"html/template"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedMxthemeRenderAndAssets(t *testing.T) {
	efs, ok := embeddedFrontThemeFS("mxtheme")
	if !ok {
		t.Fatal("mxtheme embedded FS unavailable")
	}
	data := map[string]interface{}{
		"title":  "首页",
		"site":   map[string]interface{}{"site_name": "测试站"},
		"theme":  map[string]interface{}{},
		"types":  []interface{}{},
		"hot":    []interface{}{},
		"latest": []interface{}{},
	}
	out, ok := renderFrontEmbeddedHTML(efs, "mxtheme", "index/index", data)
	if !ok {
		t.Fatal("mxtheme index failed to render")
	}
	for _, want := range []string{
		"/theme-assets/mxtheme/css/style.css",
		"/theme-assets/mxtheme/css/mobile-fix.css",
		"/theme-assets/mxtheme/css/white.css",
		"/theme-assets/mxtheme/css/swiper-bundle.min.css",
		"/theme-assets/mxtheme/js/jquery.min.js",
		"/theme-assets/mxtheme/js/swiper-bundle.min.js",
		"/theme-assets/mxtheme/js/script.js",
		"/theme-assets/mxtheme/js/home.js",
		"正在热播",
		"最新更新",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered output missing %q", want)
		}
	}
	if !strings.Contains(out, "<main") || !strings.Contains(out, "</main>") {
		t.Fatal("rendered output has unclosed main element")
	}
	if strings.Contains(out, "template error") {
		t.Fatalf("template error output: %s", out)
	}
}

func TestAllEmbeddedTemplatePagesRender(t *testing.T) {
	for _, theme := range []string{"mxtheme", "mxpro"} {
		efs, ok := embeddedFrontThemeFS(theme)
		if !ok {
			t.Fatalf("%s embedded FS unavailable", theme)
		}
		err := fs.WalkDir(efs, "html", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".html") {
				return nil
			}
			rel, _ := filepath.Rel("html", p)
			pageRel := strings.TrimSuffix(filepath.ToSlash(rel), ".html")
			if _, ok := renderFrontEmbeddedHTML(efs, theme, pageRel, map[string]interface{}{
				"info":       map[string]interface{}{"vod_name": "测试", "vod_pic": "/x.jpg", "vod_id": 1},
				"play_urls":  []interface{}{map[string]interface{}{"name": "第1集", "url": "/vod/play/1?sid=1&nid=1", "sid": 1, "nid": 1}},
				"sid":        1,
				"nid":        1,
				"ep_name":    "第1集",
				"player_url": "/player?id=1&sid=1&nid=1",
			}); !ok {
				t.Errorf("%s: %s failed to render", theme, pageRel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestMxproAdsRendering(t *testing.T) {
	efs, ok := embeddedFrontThemeFS("mxpro")
	if !ok {
		t.Fatal("mxpro embedded FS unavailable")
	}
	adsDir := adsDirForEmbedded("mxpro", efs)
	for _, slot := range []string{"ads-index", "ads-indexlist", "ads-detail", "ads-play", "ads-search"} {
		if got := adsHTML("mxpro", adsDir, slot); got == "" {
			t.Errorf("adsHTML slot %s returned empty", slot)
		}
	}
}

func TestMxproPaginationRendering(t *testing.T) {
	efs, ok := embeddedFrontThemeFS("mxpro")
	if !ok {
		t.Fatal("mxpro embedded FS unavailable")
	}
	for _, pageRel := range []string{"vod/type", "vod/search"} {
		out, ok := renderFrontEmbeddedHTML(efs, "mxpro", pageRel, map[string]interface{}{
			"pagination": template.HTML(`<nav class="page-nav">1 2</nav>`),
		})
		if !ok {
			t.Fatalf("mxpro %s failed to render", pageRel)
		}
		if !strings.Contains(out, `<nav class="page-nav">1 2</nav>`) {
			t.Errorf("mxpro %s did not render pagination", pageRel)
		}
	}
}

func TestDiskMxthemeRenderHome(t *testing.T) {
	oldTemplateRoot := templateRoot
	templateRoot = "../../template"
	defer func() { templateRoot = oldTemplateRoot }()
	if !frontThemeOnDisk("mxtheme") {
		t.Fatal("mxtheme disk theme unavailable")
	}
	out, ok := renderFrontDiskHTML("mxtheme", "index/index", map[string]interface{}{})
	if !ok {
		t.Fatal("disk mxtheme index failed to render")
	}
	if !strings.Contains(out, "/theme-assets/mxtheme/css/style.css") {
		t.Fatal("disk mxtheme stylesheet missing")
	}
	if !strings.Contains(out, "</main>") {
		t.Fatal("disk mxtheme main element not closed")
	}
}

func TestEmbeddedMxproRenderHome(t *testing.T) {
	efs, ok := embeddedFrontThemeFS("mxpro")
	if !ok {
		t.Fatal("mxpro embedded FS unavailable")
	}
	_, ok = renderFrontEmbeddedHTML(efs, "mxpro", "index/index", map[string]interface{}{})
	if !ok {
		t.Fatal("mxpro index failed to render")
	}
}
