package controller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArtAndMangaInfoTemplatesMatchVodTabLayout(t *testing.T) {
	templateRoot := filepath.Join("..", "..", "resource", "template", "admin")
	for _, section := range []string{"art", "manga"} {
		content, err := os.ReadFile(filepath.Join(templateRoot, section, "info.html"))
		if err != nil {
			t.Fatal(err)
		}
		page := string(content)
		if strings.Count(page, `id="movementTable"`) != 2 {
			t.Errorf("%s info template should mark both tab panes like vod/info.html", section)
		}
		if strings.Count(page, `class="layui-tab-item layui-show" id="movementTable"`) != 1 {
			t.Errorf("%s info template should mark its initial tab pane like vod/info.html", section)
		}
	}
}

func TestClickingExistingAdminTabDoesNotReloadItsIframe(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "resource", "template", "admin", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(content)
	start := strings.Index(page, `if ($('iframe[lay-id="' + id + '"]')[0])`)
	if start < 0 {
		t.Fatal("existing-tab lookup is missing")
	}
	end := strings.Index(page[start:], "return false;")
	if end < 0 {
		t.Fatal("existing-tab handler does not return after activating the tab")
	}
	if strings.Contains(page[start:start+end], "location.reload") {
		t.Fatal("activating an existing tab must not reload its iframe")
	}
}
