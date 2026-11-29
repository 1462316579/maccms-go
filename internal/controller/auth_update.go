package controller

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/service"
)

// AuthUpdateController exposes the authorization-center release feed to the
// admin UI. Both endpoints live under /admin so they inherit the admin session
// and CSRF middleware.
type AuthUpdateController struct{}

var authUpdateInstallMu sync.Mutex

func NewAuthUpdateController() *AuthUpdateController {
	return &AuthUpdateController{}
}

func (c *AuthUpdateController) Check(r *ghttp.Request) {
	check := service.CheckAuthUpdate()
	data := g.Map{
		"has_update": check.HasUpdate,
		"current":    check.Current,
		"checked_at": check.CheckedAt,
	}
	if check.Latest != nil {
		data["version"] = check.Latest.Version
		data["notes"] = check.Latest.Notes
		data["force"] = check.Latest.Force
		data["published_at"] = check.Latest.PublishedAt
		data["direct_url"] = check.Latest.DirectURL
	}
	if check.Error != "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": check.Error, "data": data})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": data})
}

// Install downloads the published package, applies its SQL updates and stages
// the new binary. Restart is delayed until after the JSON response has been
// written so the browser can show a success message before the process exits.
func (c *AuthUpdateController) Install(r *ghttp.Request) {
	if r.Method != http.MethodPost {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请求方法错误"})
		return
	}
	if !authUpdateInstallMu.TryLock() {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "已有更新任务正在执行，请稍候"})
		return
	}

	expected := strings.TrimSpace(r.Get("version").String())
	stagedPath, info, err := service.InstallAuthUpdate(expected)
	if err != nil {
		authUpdateInstallMu.Unlock()
		r.Response.WriteJson(g.Map{"code": 0, "msg": err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{
		"code": 1,
		"msg":  "更新包下载完成，数据库更新已执行，服务即将重启",
		"data": g.Map{
			"version":      info.Version,
			"direct_url":   info.DirectURL,
			"published_at": info.PublishedAt,
		},
	})

	go func(path string) {
		time.Sleep(1500 * time.Millisecond)
		if err := service.GetHotUpdateManager().ApplyStagedUpdate(path); err != nil {
			g.Log().Errorf(context.Background(), "[AuthUpdate] staged update failed: %v", err)
		}
		authUpdateInstallMu.Unlock()
	}(stagedPath)
}
