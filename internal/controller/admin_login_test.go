package controller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoginAndInstallerUseBundledTemplates(t *testing.T) {
	for _, path := range []string{"admin/index/login.html", "install/step3.html"} {
		if !useBundledAuthTemplate(path) {
			t.Errorf("%s must use its bundled template", path)
		}
	}
	if useBundledAuthTemplate("admin/vod/index.html") {
		t.Fatal("regular admin pages should retain normal template lookup")
	}

	for _, path := range []string{"admin/index/login.html", "install/step3.html"} {
		if _, err := os.Stat(filepath.Join("..", "..", "resource", "template", filepath.FromSlash(path))); err != nil {
			t.Fatalf("expected template file %s: %v", path, err)
		}
	}
}

func TestLoginTemplateDoesNotLoadAdminCommonExternalUpdater(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "resource", "template", "admin", "index", "login.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "/static/js/admin_common.js") {
		t.Fatal("login page must not load admin_common.js, which injects the external updater request")
	}
	if !strings.Contains(string(content), `url: "{{url "index/login"}}"`) {
		t.Fatal("login form must submit to the local admin login route")
	}
}
