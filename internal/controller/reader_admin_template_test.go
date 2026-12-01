package controller

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReaderAdminTemplatesUseSourceGroupsAndDetails(t *testing.T) {
	for _, module := range []string{"art", "manga"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "resource", "template", "admin", module, "info.html"))
		if err != nil {
			t.Fatal(err)
		}
		template := string(content)
		if !strings.Contains(template, "添加一组小说") && module == "art" {
			t.Fatal("novel editor must label source groups as novels")
		}
		if !strings.Contains(template, "添加一组漫画") && module == "manga" {
			t.Fatal("manga editor must label source groups as manga")
		}
		if !strings.Contains(template, "art_chapter_from[]") && module == "art" {
			t.Fatal("novel editor must submit novel chapter groups")
		}
		if !strings.Contains(template, "manga_chapter_from[]") && module == "manga" {
			t.Fatal("manga editor must submit manga chapter groups")
		}
		if !strings.Contains(template, module+"_content") {
			t.Fatalf("%s editor must show its content detail", module)
		}
		if strings.Contains(template, "j-editor-xz") || strings.Contains(template, "j-editor-order") || strings.Contains(template, "j-editor-dn") {
			t.Fatalf("%s source editor must not show video-source text actions", module)
		}
	}
}

func TestMangaListTemplateHandlesEmptyNestedMapValues(t *testing.T) {
	templatePath := filepath.Join("..", "..", "resource", "template", "admin", "manga", "index.html")
	content, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	functions := getTemplateFuncMap()
	functions["list"] = func() []interface{} { return nil }
	functions["addslashes"] = func(value string) string { return value }
	functions["tplURL"] = func(value string, args ...string) interface{} { return "" }
	functions["mac_url_img"] = func(value string) string { return value }
	combined := strings.ReplaceAll(string(content), `{{template "admin/public/head.html" .}}`, ``)
	combined = strings.ReplaceAll(combined, `{{template "admin/public/foot.html" .}}`, ``)
	tpl, err := template.New("manga").Funcs(functions).Parse(combined)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]interface{}{
		"info": map[string]interface{}{}, "param": map[string]interface{}{}, "type_tree": []interface{}{},
		"list": []interface{}{map[string]interface{}{
			"manga_id": 1, "manga_name": "Book", "manga_hits": 0, "manga_score": 0,
			"manga_level": 0, "manga_status": 1, "manga_lock": 0, "manga_author": "",
			"manga_time": "", "type": map[string]interface{}{"type_name": ""},
		}},
	}
	if err := tpl.Execute(new(strings.Builder), data); err != nil {
		t.Fatal(err)
	}
}

func TestReaderTemplatesRenderEmptySourceRows(t *testing.T) {
	functions := getTemplateFuncMap()
	functions["list"] = func() []interface{} { return nil }
	functions["addslashes"] = func(value string) string { return value }
	functions["tplURL"] = func(value string, args ...string) interface{} { return "" }
	functions["mac_url_img"] = func(value string) string { return value }

	for _, module := range []string{"art", "manga"} {
		templatePath := filepath.Join("..", "..", "resource", "template", "admin", module, "info.html")
		content, err := os.ReadFile(templatePath)
		if err != nil {
			t.Fatal(err)
		}
		combined := strings.ReplaceAll(string(content), `{{template "admin/public/head.html" .}}`, ``)
		combined = strings.ReplaceAll(combined, `{{template "admin/public/foot.html" .}}`, ``)
		combined = strings.ReplaceAll(combined, `{{template "admin/public/editor.html" .}}`, ``)
		tpl, err := template.New(module).Funcs(functions).Parse(combined)
		if err != nil {
			t.Fatalf("parse %s template: %v", module, err)
		}
		data := map[string]interface{}{
			"info": map[string]interface{}{}, "param": map[string]interface{}{}, "type_tree": []interface{}{},
			"art_chapter_list": []map[string]string{}, "artsource_list": []map[string]interface{}{},
			"manga_chapter_list": []map[string]string{}, "mangasource_list": []map[string]interface{}{},
			"editor": "ueditor", "cl": module,
		}
		if err := tpl.Execute(new(bytes.Buffer), data); err != nil {
			t.Fatalf("render %s template with empty source rows: %v", module, err)
		}
	}
}
