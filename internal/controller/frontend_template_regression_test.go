package controller

import (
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
