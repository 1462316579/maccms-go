package controller

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestAvatarSettingMovedToAppSystemWithRuntimeDefault(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	appSystem := read("../../resource/template/admin/idsapp/system_form.html")
	for _, want := range []string{
		`name="portrait_status"`, `name="portrait"`, `id="portraitUpload"`, `>上传</button>`, `idsapp/upload`, `$('#portrait').val(path)`, `.config.portrait`, `.config.portrait_status`,
	} {
		if !strings.Contains(appSystem, want) {
			t.Errorf("APP system form missing %q", want)
		}
	}
	if strings.Contains(appSystem, `name="portrait_size"`) {
		t.Fatal("portrait_size must be removed")
	}

	member := read("../../resource/template/admin/system/configuser.html")
	for _, unwanted := range []string{`name="user[portrait_status]"`, `name="user[portrait_size]"`, `name="user[portrait]"`} {
		if strings.Contains(member, unwanted) {
			t.Errorf("member interaction still has %q", unwanted)
		}
	}

	apiApp := read("api_app.go")
	for _, want := range []string{`"portrait_status"`, `"portrait"`, `idsappConfigValue("portrait_status") != "1"`, `UploadAvatar`, `user_portrait`} {
		if !strings.Contains(apiApp, want) {
			t.Errorf("api_app.go missing %q", want)
		}
	}
	if strings.Contains(apiApp, "portrait_size") {
		t.Fatal("portrait_size enforcement must be removed")
	}
}

func TestAppSystemFormRendersPortraitControls(t *testing.T) {
	rendered := renderTemplateWithIncludes("admin/idsapp/system_form.html", g.Map{
		"config": g.Map{"portrait_status": "1", "portrait": "/static/upload/avatar/a.jpg"},
	})
	if rendered == "" {
		t.Fatal("template render returned empty output")
	}
	for _, want := range []string{`value="/static/upload/avatar/a.jpg"`, `id="portrait"`, `id="portraitUpload"`, `>上传</button>`} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered template missing %q", want)
		}
	}
}
