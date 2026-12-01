package controller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveTemplatesUseRootCategoryListAndEditURLs(t *testing.T) {
	templateRoot := filepath.Join("..", "..", "resource", "template", "admin", "live")

	indexTemplate, err := os.ReadFile(filepath.Join(templateRoot, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	indexContent := string(indexTemplate)
	if !strings.Contains(indexContent, `{{$categories := .cate_list}}`) ||
		!strings.Contains(indexContent, `{{range $cate := $categories}}`) {
		t.Fatal("live channel rows must iterate categories from the root template context")
	}

	categoryTemplate, err := os.ReadFile(filepath.Join(templateRoot, "category.html"))
	if err != nil {
		t.Fatal(err)
	}
	categoryContent := string(categoryTemplate)
	if !strings.Contains(categoryContent, `data-href="{{url "category_info"}}?id={{index $vo "cate_id"}}"`) {
		t.Fatal("live category edit link must include its local edit URL and category id")
	}
	if !strings.Contains(categoryContent, `data-href="{{url "category_del"}}?ids={{index $vo "cate_id"}}"`) {
		t.Fatal("live category delete link must include its local delete URL and category id")
	}
}
