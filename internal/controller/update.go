package controller

import (
	"os"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/consts"
	"maccms-go/internal/service"
)

// cmdStartTime records the moment the server process started. It is set from
// the cmd package during bootstrap and exposed via GetCmdStartTime for use in
// status pages (e.g. calculating process uptime).
var cmdStartTime time.Time

// SetCmdStartTime records the server start time. Called once during bootstrap.
func SetCmdStartTime(t time.Time) {
	cmdStartTime = t
}

// GetCmdStartTime returns the previously recorded server start time.
func GetCmdStartTime() time.Time {
	return cmdStartTime
}

// UpdateController handles the admin system upgrade / hot-update page.
type UpdateController struct{}

// NewUpdateController returns a new UpdateController instance.
func NewUpdateController() *UpdateController {
	return &UpdateController{}
}

// Index renders the admin update page, passing the current hot update status.
func (c *UpdateController) Index(r *ghttp.Request) {
	status := service.GetHotUpdateManager().GetStatus()
	gh := service.CheckGitHubUpdate(consts.AppVersion)
	RenderAdminTpl(r, "admin/index/update.html", g.Map{
		"title": "系统升级",
		"hotupdate": g.Map{
			"watcher_status": status.WatcherStatus,
			"enabled":        status.Enabled,
			"pending_update": status.PendingUpdate,
			"last_error":     status.LastError,
		},
		"cmd_start_time": cmdStartTime,
		"github_update":  gh,
		"current_version": consts.AppVersion,
	})
}

// CheckStatus returns hot update status and runs pending DB migrations.
func (c *UpdateController) CheckStatus(r *ghttp.Request) {
	if err := service.RunMigrations(r.Context()); err != nil {
		r.Response.WriteJson(g.Map{
			"code": 0,
			"msg":  "数据库迁移失败: " + err.Error(),
		})
		return
	}
	status := service.GetHotUpdateManager().GetStatus()
	gh := service.CheckGitHubUpdate(consts.AppVersion)
	r.Response.WriteJson(g.Map{
		"code":              1,
		"hotupdate_enabled": status.Enabled,
		"watcher_status":    status.WatcherStatus,
		"pending_update":    status.PendingUpdate,
		"migrations":        "ok",
		"current_version":   consts.AppVersion,
		"github_update":     gh,
	})
}

// UploadAndStage handles the upload of a new binary and stages it under
// updates/pending/maccms-go.exe for the hot update watcher to pick up.
func (c *UpdateController) UploadAndStage(r *ghttp.Request) {
	file := r.GetUploadFile("file")
	if file == nil {
		if err := r.GetError(); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "上传失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 0, "msg": "请上传文件"})
		return
	}
	file.Filename = "maccms-go.exe"
	pendingDir := service.PendingDir()
	if err := os.MkdirAll(pendingDir, 0755); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "创建目录失败: " + err.Error()})
		return
	}
	if _, err := file.Save(pendingDir); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "上传失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "上传成功，热更新管理器将自动应用更新"})
}

// TriggerRestart triggers a graceful server restart via the hot update manager.
func (c *UpdateController) TriggerRestart(r *ghttp.Request) {
	if err := service.GetHotUpdateManager().TriggerRestart(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "重启失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "重启中"})
}

// FullUpdate runs the complete update flow: apply pending DB migrations,
// optionally stage an uploaded binary, replace the executable, then restart.
func (c *UpdateController) FullUpdate(r *ghttp.Request) {
	if err := service.RunMigrations(r.Context()); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库迁移失败: " + err.Error()})
		return
	}
	if file := r.GetUploadFile("file"); file != nil {
		file.Filename = "maccms-go.exe"
		pendingDir := service.PendingDir()
		if err := os.MkdirAll(pendingDir, 0755); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "创建目录失败: " + err.Error()})
			return
		}
		if _, err := file.Save(pendingDir); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "上传失败: " + err.Error()})
			return
		}
		// ApplyPendingUpdate handles: replace exe + restart
		if err := service.GetHotUpdateManager().ApplyPendingUpdate(); err != nil {
			r.Response.WriteJson(g.Map{"code": 0, "msg": "热更新失败: " + err.Error()})
			return
		}
		r.Response.WriteJson(g.Map{"code": 1, "msg": "升级完成，正在重启..."})
		return
	}

	if err := service.GetHotUpdateManager().TriggerRestart(); err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "重启失败: " + err.Error()})
		return
	}

	r.Response.WriteJson(g.Map{"code": 1, "msg": "升级完成"})
}
