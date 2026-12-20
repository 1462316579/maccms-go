package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/controller"
	"maccms-go/internal/i18n"
	"maccms-go/internal/middleware"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// debugEndpointAllowed limits debug routes to explicit debug mode and loopback
// clients. Debug endpoints leak configuration and template internals.
func debugEndpointAllowed(r *ghttp.Request) bool {
	cfg := config.GetInstance()
	if !cfg.App.Debug && strings.TrimSpace(os.Getenv("MACCMS_DEBUG")) != "1" {
		return false
	}
	ip := net.ParseIP(r.GetClientIp())
	return ip != nil && ip.IsLoopback()
}

func denyDebugEndpoint(r *ghttp.Request) {
	r.Response.WriteStatus(http.StatusNotFound)
}

var (
	StartTime = time.Now()
	Main      = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "start MacCMS Go server",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			fmt.Println("=== MacCMS Go starting ===")

			// Change working directory to the executable directory when it
			// actually contains runtime resources (production single-binary).
			// `go run .` uses a temp exe dir; staying in the original working
			// directory preserves access to `template/`, `resource/`, etc.
			if exe, err := os.Executable(); err == nil {
				exeDir := filepath.Dir(exe)
				if _, statErr := os.Stat(filepath.Join(exeDir, "resource", "template")); statErr == nil {
					os.Chdir(exeDir)
				} else if _, statErr := os.Stat(filepath.Join(exeDir, "template")); statErr == nil {
					os.Chdir(exeDir)
				}
			}

			// Extract embedded resources to disk if needed
			if err := service.SyncEmbeddedResources(); err != nil {
				g.Log().Warningf(ctx, "[Bootstrap] failed to sync embedded resources: %v", err)
			}

			// Allow `maccms-go migrate` / `maccms-go --migrate` to run database
			// migrations only. Useful when an upgraded binary is uploaded over
			// an existing installation and the service manager restarts it.
			if parser.GetArg(0).String() == "migrate" || parser.GetOpt("migrate").Bool() {
				fmt.Println("=== MacCMS Go migrate ===")
				if err := service.RunMigrations(ctx); err != nil {
					fmt.Println("[Migration] failed:", err)
					return err
				}
				fmt.Println("[Migration] completed successfully")
				return nil
			}

			// Set template path AFTER chdir and resource extraction.
			// This must not be called in init() because the working
			// directory hasn't been changed yet at that point.
			controller.SetTemplatePath()

			// Initialize Redis if enabled
			cfg := config.GetInstance()
			config.SetDefaultAdminPath(cfg.GetAdminPath())
			consts.SetAdminPath(cfg.GetAdminPath())
			if cfg.Redis.Enabled {
				redisAddr := fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)
				if err := service.InitRedis(redisAddr, cfg.Redis.Password, cfg.Redis.DB); err != nil {
					g.Log().Warning(ctx, "[Redis] 初始化失败:", err)
				} else {
					g.Log().Info(ctx, "[Redis] 连接成功:", redisAddr)
				}
			}

			// One-time, idempotent migration of legacy APP favorite/like/comment
			// rows into the PHP-compatible ulog/comment tables, then run DB
			// migrations so upgrades apply schema changes automatically.
			// install.lock 可能在部署时被误删；只要数据库配置存在就必须迁移。
			if utils.IsInstalled() || utils.IsConfigured() {
				service.MigrateAppUserTables(ctx)
				if err := service.RunMigrations(ctx); err != nil {
					g.Log().Errorf(ctx, "[Migration] failed: %v", err)
				} else {
					g.Log().Infof(ctx, "[Migration] database schema is up to date; status file: %s", service.MigrationStatusPath())
				}
			} else {
				g.Log().Warning(ctx, "[Migration] skipped: no config.yaml or install.lock found; run installer first")
			}

			s := g.Server()

			// Get port from config
			port := consts.GetAppPort()

			// Create a listener with SO_REUSEADDR (and SO_REUSEPORT on Linux)
			// so a new process can bind to the same port while the old process
			// is still serving traffic. This enables zero-downtime hot-updates:
			// the new process starts listening first, the old process shuts
			// down gracefully afterwards.
			ln, err := createReusableListener(":" + strconv.Itoa(port))
			if err != nil {
				g.Log().Fatalf(ctx, "[Bootstrap] failed to create reusable listener: %v", err)
			}
			// Multiplex: JSON-first-byte connections -> watch TCP; others -> HTTP
			ln = controller.NewWatchMuxListener(ln)
			_ = s.SetListener(ln)

			s.SetDumpRouterMap(false)
			s.SetServerRoot(".")
			// Chapter payloads can exceed framework defaults; impose no application
			// request-body cap. Reverse proxies must also disable their body cap.
			s.SetClientMaxBodySize(0)

			s.Group("/", func(group *ghttp.RouterGroup) {
				// The site root has no admin or installer handler.
				group.Middleware(middleware.CorsMiddleware)
				group.ALL("/*", func(r *ghttp.Request) { controller.NewFrontendController().Dispatch(r) })

				// Hot-update readiness probe. It reports the real PID so the old
				// process cannot satisfy the new process's health check by itself.
				group.ALL("/__maccms_ready", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{
						"pid":     os.Getpid(),
						"version": consts.AppVersion,
					})
				})

				// Public payment gateway callbacks. They verify gateway signatures
				// themselves and must remain reachable without an admin session.
				payPublic := controller.NewPaymentController()
				group.ALL("/payment/notify/:pay_type", payPublic.Notify)
				group.ALL("/payment/return/:pay_type", payPublic.Return)
				// PHP-compatible callback paths.
				group.ALL("/index.php/payment/notify/pay_type/:pay_type", payPublic.Notify)
				group.ALL("/index.php/payment/return/pay_type/:pay_type", payPublic.Return)

				// Temporary debug endpoint to verify rendered HTML
				group.ALL("/debug/rendered", func(r *ghttp.Request) {
					if !debugEndpointAllowed(r) {
						denyDebugEndpoint(r)
						return
					}
					html, err := g.View().ParseContent(r.GetCtx(), `
{{range $k, $v := .menus}}
MENU_ITEM:{{$k}}={{index $v "name"}}
{{end}}
`, g.Map{"menus": controller.GetMenus()})
					if err != nil {
						r.Response.Write("Error: " + err.Error())
						return
					}
					r.Response.Write(html)
				})
			})

			// Captcha route group: no MiddlewareHandlerResponse because it returns PNG binary.
			registerAdminPrefix := func(prefix string) {
				s.Group(prefix, func(group *ghttp.RouterGroup) {
					group.Middleware(middleware.CorsMiddleware)
					group.Middleware(middleware.CSRFMiddleware)
					group.ALL("/verify", func(r *ghttp.Request) {
						ctrl := controller.NewCaptchaController()
						ctrl.Index(r)
					})
					group.ALL("/debug/captcha", func(r *ghttp.Request) {
						if !debugEndpointAllowed(r) {
							denyDebugEndpoint(r)
							return
						}
						code := r.Session.MustGet("captcha_code").String()
						r.Response.WriteJson(g.Map{"captcha": code})
					})
					group.ALL("/debug/template", func(r *ghttp.Request) {
						if !debugEndpointAllowed(r) {
							denyDebugEndpoint(r)
							return
						}
						tplPath := filepath.Clean(strings.TrimSpace(r.Get("path").String()))
						if tplPath == "." || tplPath == "" || filepath.IsAbs(tplPath) ||
							tplPath == ".." || strings.HasPrefix(tplPath, ".."+string(filepath.Separator)) {
							denyDebugEndpoint(r)
							return
						}
						content, err := os.ReadFile(filepath.Join("resource/template", tplPath))
						if err != nil {
							r.Response.Write("read error: " + err.Error())
							return
						}
						converted := utils.TranslateTemplateSyntax(string(content))
						// Support offset and limit query params
						offset := r.Get("offset").Int()
						limit := r.Get("limit").Int()
						if limit <= 0 || limit > 50000 {
							limit = 50000
						}
						if offset > 0 && offset < len(converted) {
							converted = converted[offset:]
						}
						if len(converted) > limit {
							converted = converted[:limit]
						}
						r.Response.Write("<pre>" + converted + "</pre>")
					})
					group.ALL("/debug/config", func(r *ghttp.Request) {
						if !debugEndpointAllowed(r) {
							denyDebugEndpoint(r)
							return
						}
						cfg := controller.LoadMaccmsConfigForDebug()
						r.Response.WriteJson(cfg)
					})
					group.ALL("/debug/i18n", func(r *ghttp.Request) {
						if !debugEndpointAllowed(r) {
							denyDebugEndpoint(r)
							return
						}
						inst := i18n.GetInstance()
						r.Response.WriteJson(g.Map{
							"lang":  inst.GetLang(),
							"test1": inst.T("admin/index/login/tip_welcome"),
							"test2": inst.T("menu/monitor"),
							"test3": inst.T("admin/index/index/name"),
						})
					})
					group.ALL("/debug/menus", func(r *ghttp.Request) {
						if !debugEndpointAllowed(r) {
							denyDebugEndpoint(r)
							return
						}
						defer func() {
							if err := recover(); err != nil {
								r.Response.WriteJson(g.Map{"error": fmt.Sprintf("%v", err)})
							}
						}()
						menus := controller.GetMenus()
						names := make([]string, len(menus))
						for i, m := range menus {
							if n, ok := m["name"].(string); ok {
								names[i] = n
							}
						}
						r.Response.WriteJson(g.Map{"count": len(menus), "names": names})
					})
				})
			}
			registerAdminRoutes := func(prefix string) {
				s.Group(prefix, func(group *ghttp.RouterGroup) {
					group.Middleware(middleware.CorsMiddleware)
					group.Middleware(middleware.CSRFMiddleware)
					// The configured secret prefix is the only entry to admin and install.
					group.ALL("/", func(r *ghttp.Request) {
						if !utils.IsInstalled() {
							controller.NewInstallController().Index(r)
							return
						}
						if r.Session.MustGet("admin_id").Int64() > 0 {
							r.Response.RedirectTo(consts.GetAdminPath() + "/index/index")
							return
						}
						controller.NewAdminController().Login(r)
					})

					group.ALL("/index/login", func(r *ghttp.Request) {
						if !utils.IsInstalled() {
							r.Response.RedirectTo(prefix)
							return
						}
						if r.Method == http.MethodGet && r.Session.MustGet("admin_id").Int64() > 0 {
							r.Response.RedirectTo(consts.GetAdminPath() + "/index/index")
							return
						}
						controller.NewAdminController().Login(r)
					})

					group.ALL("/index/logout", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Logout(r)
					})

					// Cache clearing is registered below inside the authenticated admin group.

					group.Group("", func(adminGroup *ghttp.RouterGroup) {
						adminGroup.Middleware(middleware.AuthMiddleware)

						adminGroup.ALL("/index/index", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/index/clear", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ClearCache(r)
						})

						adminGroup.ALL("/index/welcome", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Welcome(r)
						})

						adminGroup.ALL("/index/iframe", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Iframe(r)
						})

						adminGroup.ALL("/index/select", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Select(r)
						})

						adminGroup.ALL("/index/checkcache", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.CheckCache(r)
						})
						adminGroup.ALL("/index/checkcache.html", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.CheckCache(r)
						})

						adminGroup.ALL("/checkcache", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.CheckCache(r)
						})

						adminGroup.ALL("/system/config", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.SystemConfig(r)
						})

						adminGroup.ALL("/system/configlang", func(r *ghttp.Request) {
							lang := r.Get("lang").String()
							if lang != "" {
								i18n.GetInstance().SetLang(lang)
								cfg := config.GetInstance()
								cfg.App.Lang = lang
								_ = cfg.Save()
							}
							r.Response.WriteJson(g.Map{"code": 1, "msg": i18n.GetInstance().T("admin/system/configlang/ok")})
						})

						// Email configuration
						adminGroup.ALL("/system/configemail", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigEmail(r)
						})
						adminGroup.ALL("/system/test_email", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.TestEmail(r)
						})

						// API configuration (开放API接口)
						adminGroup.ALL("/system/configapi", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigApi(r)
						})
						idsappCtrl := controller.NewIdsappController()
						adminGroup.ALL("/idsapp/system_form", func(r *ghttp.Request) { idsappCtrl.ViewSystemForm(r) })
						adminGroup.ALL("/idsapp/view_version", func(r *ghttp.Request) { idsappCtrl.ViewVersion(r) })
						adminGroup.ALL("/idsapp/view_version_form", func(r *ghttp.Request) { idsappCtrl.ViewVersionForm(r) })
						adminGroup.ALL("/idsapp/view_version_list_json", func(r *ghttp.Request) { idsappCtrl.ViewVersionListJson(r) })
						adminGroup.ALL("/idsapp/view_system_form", func(r *ghttp.Request) { idsappCtrl.ViewSystemForm(r) })
						adminGroup.ALL("/idsapp/view_custom_menu_list", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuList(r) })
						adminGroup.ALL("/idsapp/view_custom_menu_form", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuForm(r) })
						adminGroup.ALL("/idsapp/view_custom_menu_list_json", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuListJson(r) })
						adminGroup.ALL("/idsapp/view_advert_config_form", func(r *ghttp.Request) { idsappCtrl.ViewAdvertConfigForm(r) })
						adminGroup.ALL("/idsapp/view_advert_list_banner", func(r *ghttp.Request) { idsappCtrl.ViewAdvertListBanner(r) })
						adminGroup.ALL("/idsapp/view_advert_list_json", func(r *ghttp.Request) { idsappCtrl.ViewAdvertListJson(r) })
						adminGroup.ALL("/idsapp/view_advert_third", func(r *ghttp.Request) { idsappCtrl.ViewAdvertThird(r) })
						adminGroup.ALL("/idsapp/view_advert_form", func(r *ghttp.Request) { idsappCtrl.ViewAdvertForm(r) })
						adminGroup.ALL("/idsapp/view_advert_form_sort", func(r *ghttp.Request) { idsappCtrl.ViewAdvertFormSort(r) })
						adminGroup.ALL("/idsapp/view_watch_room_list", func(r *ghttp.Request) { idsappCtrl.ViewWatchRoomList(r) })
						adminGroup.ALL("/idsapp/view_watch_room_list_json", func(r *ghttp.Request) { idsappCtrl.ViewWatchRoomListJson(r) })
						adminGroup.ALL("/idsapp/watch_room_delete", func(r *ghttp.Request) { idsappCtrl.WatchRoomDelete(r) })
						adminGroup.ALL("/idsapp/watch_room_status", func(r *ghttp.Request) { idsappCtrl.WatchRoomStatus(r) })
						adminGroup.ALL("/idsapp/save_system_form", func(r *ghttp.Request) { idsappCtrl.SaveSystemForm(r) })
						adminGroup.ALL("/idsapp/save_custom_menu_form", func(r *ghttp.Request) { idsappCtrl.SaveCustomMenuForm(r) })
						adminGroup.ALL("/idsapp/custom_menu_delete", func(r *ghttp.Request) { idsappCtrl.CustomMenuDelete(r) })
						adminGroup.ALL("/idsapp/save_advert_config_form", func(r *ghttp.Request) { idsappCtrl.SaveAdvertConfigForm(r) })
						adminGroup.ALL("/idsapp/version_form_delete", func(r *ghttp.Request) { idsappCtrl.VersionFormDelete(r) })
						adminGroup.ALL("/idsapp/custom_menu_status", func(r *ghttp.Request) { idsappCtrl.CustomMenuStatus(r) })
						adminGroup.ALL("/idsapp/save_version_form", func(r *ghttp.Request) { idsappCtrl.SaveVersionForm(r) })
						adminGroup.ALL("/idsapp/save_advert_third_form", func(r *ghttp.Request) { idsappCtrl.SaveAdvertThirdForm(r) })
						adminGroup.ALL("/idsapp/advert_form_save", func(r *ghttp.Request) { idsappCtrl.AdvertFormSave(r) })
						adminGroup.ALL("/idsapp/advert_form_save_sort", func(r *ghttp.Request) { idsappCtrl.AdvertFormSaveSort(r) })
						adminGroup.ALL("/idsapp/advert_form_delete", func(r *ghttp.Request) { idsappCtrl.AdvertFormDelete(r) })
						adminGroup.ALL("/idsapp/advert_form_status_enable", func(r *ghttp.Request) { idsappCtrl.AdvertFormStatusEnable(r) })
						adminGroup.ALL("/idsapp/advert_form_status_disable", func(r *ghttp.Request) { idsappCtrl.AdvertFormStatusDisable(r) })
						adminGroup.ALL("/idsapp/upload", func(r *ghttp.Request) { idsappCtrl.Upload(r) })

						// Interface configuration (站外入库接口)
						adminGroup.ALL("/system/configinterface", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigInterface(r)
						})

						// Collect configuration (采集参数配置)
						adminGroup.ALL("/system/configcollect", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigCollect(r)
						})

						// SMS configuration (短信发送配置)
						adminGroup.ALL("/system/configsms", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigSms(r)
						})
						adminGroup.ALL("/system/test_sms", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.TestSms(r)
						})

						adminGroup.ALL("/system/test_cache", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.SystemTestCache(r)
						})

						// 会员参数配置
						adminGroup.ALL("/system/configuser", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigUser(r)
						})

						// 支付参数配置
						adminGroup.ALL("/system/configpay", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigPay(r)
						})

						// 资源、链接与播放
						adminGroup.ALL("/system/configupload", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigUpload(r)
						})
						// 通用上传（页面/接口）
						adminGroup.ALL("/upload/index", func(r *ghttp.Request) {
							ctrl := controller.NewUploadController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/upload/upload", func(r *ghttp.Request) {
							ctrl := controller.NewUploadController()
							ctrl.Upload(r)
						})
						adminGroup.ALL("/system/configplay", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigPlay(r)
						})
						adminGroup.ALL("/system/configurl", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigUrl(r)
						})
						adminGroup.ALL("/system/configseo", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigSeo(r)
						})
						adminGroup.ALL("/system/configaiseo", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigAiSeo(r)
						})
						adminGroup.ALL("/system/configaicover", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigAiCover(r)
						})

						// AI 搜索配置
						adminGroup.ALL("/system/configaisearch", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigAiSearch(r)
						})

						// Meilisearch 配置
						adminGroup.ALL("/meilisearch/index", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Meilisearch(r)
						})
						adminGroup.ALL("/meilisearch/status", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.MeilisearchStatus(r)
						})
						adminGroup.ALL("/meilisearch/selfcheck", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.MeilisearchSelfcheck(r)
						})
						adminGroup.ALL("/meilisearch/setup", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.MeilisearchSetup(r)
						})
						adminGroup.ALL("/meilisearch/sync", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.MeilisearchSync(r)
						})

						// 后台助手配置
						adminGroup.ALL("/system/configassistant", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigAssistant(r)
						})
						adminGroup.ALL("/assistant/chat", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.AssistantChat(r)
						})

						// 主题AI

						// AI 内容
						adminGroup.ALL("/system/configaicontent", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigAiContent(r)
						})

						// 对接与账号
						adminGroup.ALL("/system/configconnect", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ConfigConnect(r)
						})

						// 调度任务
						adminGroup.ALL("/timming/index", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Timming(r)
						})
						adminGroup.ALL("/timming/run", func(r *ghttp.Request) {
							controller.NewAdminController().TimmingRun(r)
						})
						adminGroup.ALL("/timming/info", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Timming(r)
						})
						adminGroup.ALL("/timming/save", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.TimmingSave(r)
						})
						adminGroup.ALL("/timming/del", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.TimmingDel(r)
						})
						adminGroup.ALL("/timming/field", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.TimmingField(r)
						})

						// 站群管理
						adminGroup.ALL("/domain/index", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.Domain(r)
						})
						adminGroup.ALL("/domain/del", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.DomainDel(r)
						})
						adminGroup.ALL("/domain/export", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.DomainExport(r)
						})
						adminGroup.ALL("/domain/import", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.DomainImport(r)
						})

						// API 文档
						adminGroup.ALL("/apidoc/index", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ApiDoc(r)
						})
						adminGroup.ALL("/apidoc/openapi", func(r *ghttp.Request) {
							ctrl := controller.NewAdminController()
							ctrl.ApiDocOpenapi(r)
						})

						adminGroup.ALL("/api/stats", func(r *ghttp.Request) {
							ctrl := controller.NewApiController()
							ctrl.Stats(r)
						})

						adminGroup.ALL("/api/recent", func(r *ghttp.Request) {
							ctrl := controller.NewApiController()
							ctrl.Recent(r)
						})

						adminGroup.ALL("/vod/data", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/vod/info", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Info(r)
						})

						adminGroup.ALL("/vod/save", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Save(r)
						})

						adminGroup.ALL("/vod/del", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Del(r)
						})

						adminGroup.ALL("/vod/field", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Field(r)
						})

						adminGroup.ALL("/vod/batch_page", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.BatchPage(r)
						})
						adminGroup.ALL("/vod/batch", func(r *ghttp.Request) {
							ctrl := controller.NewVodController()
							ctrl.Batch(r)
						})

						// 服务器组(vodserver) - 配置存储在 maccms_config.json
						adminGroup.ALL("/vodserver/index", func(r *ghttp.Request) {
							ctrl := controller.NewVodServerController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/vodserver/info", func(r *ghttp.Request) {
							ctrl := controller.NewVodServerController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/vodserver/save", func(r *ghttp.Request) {
							ctrl := controller.NewVodServerController()
							ctrl.Save(r)
						})
						adminGroup.ALL("/vodserver/del", func(r *ghttp.Request) {
							ctrl := controller.NewVodServerController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/vodserver/field", func(r *ghttp.Request) {
							ctrl := controller.NewVodServerController()
							ctrl.Field(r)
						})

						// 下载器(voddowner) - 配置存储在 maccms_config.json
						adminGroup.ALL("/voddowner/index", func(r *ghttp.Request) {
							ctrl := controller.NewVodDownerController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/voddowner/info", func(r *ghttp.Request) {
							ctrl := controller.NewVodDownerController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/voddowner/save", func(r *ghttp.Request) {
							ctrl := controller.NewVodDownerController()
							ctrl.Save(r)
						})
						adminGroup.ALL("/voddowner/del", func(r *ghttp.Request) {
							ctrl := controller.NewVodDownerController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/voddowner/field", func(r *ghttp.Request) {
							ctrl := controller.NewVodDownerController()
							ctrl.Field(r)
						})

						// 演员库(actor)
						adminGroup.ALL("/actor/data", func(r *ghttp.Request) {
							ctrl := controller.NewActorController()
							ctrl.Data(r)
						})
						adminGroup.ALL("/actor/info", func(r *ghttp.Request) {
							ctrl := controller.NewActorController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/actor/save", func(r *ghttp.Request) {
							ctrl := controller.NewActorController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/actor/del", func(r *ghttp.Request) {
							ctrl := controller.NewActorController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/actor/field", func(r *ghttp.Request) {
							ctrl := controller.NewActorController()
							ctrl.Field(r)
						})

						// 角色库(role)
						adminGroup.ALL("/role/data", func(r *ghttp.Request) {
							ctrl := controller.NewRoleController()
							ctrl.Data(r)
						})
						adminGroup.ALL("/role/info", func(r *ghttp.Request) {
							ctrl := controller.NewRoleController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/role/save", func(r *ghttp.Request) {
							ctrl := controller.NewRoleController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/role/del", func(r *ghttp.Request) {
							ctrl := controller.NewRoleController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/role/field", func(r *ghttp.Request) {
							ctrl := controller.NewRoleController()
							ctrl.Field(r)
						})

						// 播放失败统计(vodplayfail)
						adminGroup.ALL("/vodplayfail/index", func(r *ghttp.Request) {
							ctrl := controller.NewVodPlayFailController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/vodplayfail/del", func(r *ghttp.Request) {
							ctrl := controller.NewVodPlayFailController()
							ctrl.Del(r)
						})

						// 短剧(drama)路由 - 使用独立的mac_drama表
						adminGroup.ALL("/drama/data", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/drama/info", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Info(r)
						})

						adminGroup.ALL("/drama/save", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Save(r)
						})

						adminGroup.ALL("/drama/del", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Del(r)
						})

						adminGroup.ALL("/drama/field", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Field(r)
						})

						adminGroup.ALL("/drama/batch", func(r *ghttp.Request) {
							ctrl := controller.NewDramaController()
							ctrl.Batch(r)
						})



						adminGroup.ALL("/art/data", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/art/info", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.Info(r)
						})

						adminGroup.ALL("/art/save", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.Save(r)
						})

						adminGroup.ALL("/art/del", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.Del(r)
						})

						adminGroup.ALL("/art/field", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.Field(r)
						})

						adminGroup.ALL("/art/batch", func(r *ghttp.Request) {
							if r.Method == http.MethodGet {
								(func(r *ghttp.Request) {
									ctrl := controller.NewArtController()
									ctrl.BatchPage(r)
								})(r)
								return
							}
							(func(r *ghttp.Request) {
								ctrl := controller.NewArtController()
								ctrl.Batch(r)
							})(r)
						})
						adminGroup.ALL("/art/batch_page", func(r *ghttp.Request) {
							ctrl := controller.NewArtController()
							ctrl.BatchPage(r)
						})

						// Manga management routes — registered before catch-all so specific handlers take precedence.
						adminGroup.ALL("/manga/data", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/manga/info", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/manga/save", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.Save(r)
						})
						adminGroup.ALL("/manga/del", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/manga/field", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.Field(r)
						})
						adminGroup.ALL("/manga/batch", func(r *ghttp.Request) {
							if r.Method == http.MethodGet {
								(func(r *ghttp.Request) {
									ctrl := controller.NewMangaController()
									ctrl.BatchPage(r)
								})(r)
								return
							}
							(func(r *ghttp.Request) {
								ctrl := controller.NewMangaController()
								ctrl.Batch(r)
							})(r)
						})
						adminGroup.ALL("/manga/batch_page", func(r *ghttp.Request) {
							ctrl := controller.NewMangaController()
							ctrl.BatchPage(r)
						})

						// 直播频道管理 + 分类管理
						adminGroup.ALL("/live/index", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Index(r)
						})
						adminGroup.ALL("/live/info", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Info(r)
						})
						adminGroup.ALL("/live/save", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Save(r)
						})
						adminGroup.ALL("/live/del", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Del(r)
						})
						adminGroup.ALL("/live/field", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Field(r)
						})
						adminGroup.ALL("/live/category", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.Category(r)
						})
						adminGroup.ALL("/live/category_info", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.CategoryInfo(r)
						})
						adminGroup.ALL("/live/category_save", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.CategorySave(r)
						})
						adminGroup.ALL("/live/category_del", func(r *ghttp.Request) {
							ctrl := controller.NewLiveController()
							ctrl.CategoryDel(r)
						})

						adminGroup.ALL("/type/index", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/type/info", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Info(r)
						})

						adminGroup.ALL("/type/save", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Save(r)
						})

						adminGroup.ALL("/type/del", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Del(r)
						})

						adminGroup.ALL("/type/field", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Field(r)
						})

						adminGroup.ALL("/type/batch", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Batch(r)
						})

						adminGroup.ALL("/type/move", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Move(r)
						})

						adminGroup.ALL("/type/extend", func(r *ghttp.Request) {
							ctrl := controller.NewTypeController()
							ctrl.Extend(r)
						})


						// ===== 基础模块 =====
						// 专题管理
						adminGroup.ALL("/topic/index", func(r *ghttp.Request) { controller.NewTopicController().Data(r) })
						adminGroup.ALL("/topic/data", func(r *ghttp.Request) { controller.NewTopicController().Data(r) })
						adminGroup.ALL("/topic/info", func(r *ghttp.Request) { controller.NewTopicController().Info(r) })
						adminGroup.ALL("/topic/save", func(r *ghttp.Request) { controller.NewTopicController().Save(r) })
						adminGroup.ALL("/topic/del", func(r *ghttp.Request) { controller.NewTopicController().Del(r) })
						adminGroup.ALL("/topic/field", func(r *ghttp.Request) { controller.NewTopicController().Field(r) })

						// 友链管理
						adminGroup.ALL("/link/index", func(r *ghttp.Request) { controller.NewLinkController().Index(r) })
						adminGroup.ALL("/link/info", func(r *ghttp.Request) { controller.NewLinkController().Info(r) })
						adminGroup.ALL("/link/save", func(r *ghttp.Request) { controller.NewLinkController().Save(r) })
						adminGroup.ALL("/link/del", func(r *ghttp.Request) { controller.NewLinkController().Del(r) })
						adminGroup.ALL("/link/batch", func(r *ghttp.Request) { controller.NewLinkController().Batch(r) })

						// 留言管理
						adminGroup.ALL("/gbook/index", func(r *ghttp.Request) { controller.NewGbookController().Data(r) })
						adminGroup.ALL("/gbook/data", func(r *ghttp.Request) { controller.NewGbookController().Data(r) })
						adminGroup.ALL("/gbook/info", func(r *ghttp.Request) { controller.NewGbookController().Info(r) })
						adminGroup.ALL("/gbook/save", func(r *ghttp.Request) { controller.NewGbookController().Save(r) })
						adminGroup.ALL("/gbook/del", func(r *ghttp.Request) { controller.NewGbookController().Del(r) })
						adminGroup.ALL("/gbook/field", func(r *ghttp.Request) { controller.NewGbookController().Field(r) })
						adminGroup.ALL("/community/index", func(r *ghttp.Request) { controller.NewCommunityController().Index(r) })
						adminGroup.ALL("/community/data", func(r *ghttp.Request) { controller.NewCommunityController().Data(r) })
						adminGroup.ALL("/community/info", func(r *ghttp.Request) { controller.NewCommunityController().Info(r) })
						adminGroup.ALL("/community/save", func(r *ghttp.Request) { controller.NewCommunityController().Save(r) })
						adminGroup.ALL("/community/del", func(r *ghttp.Request) { controller.NewCommunityController().Del(r) })
						adminGroup.ALL("/community/field", func(r *ghttp.Request) { controller.NewCommunityController().Field(r) })
						adminGroup.ALL("/gbook/app_reply", idsappCtrl.AppMailboxReply)
						adminGroup.POST("/gbook/app_save_reply", idsappCtrl.AppMailboxSaveReply)
						adminGroup.ALL("/gbook/app_del", idsappCtrl.AppMailboxDelete)

						// 评论管理
						adminGroup.ALL("/comment/index", func(r *ghttp.Request) { controller.NewCommentController().Data(r) })
						adminGroup.ALL("/comment/data", func(r *ghttp.Request) { controller.NewCommentController().Data(r) })
						adminGroup.ALL("/comment/review", func(r *ghttp.Request) { controller.NewCommentController().ReviewData(r) })
						adminGroup.ALL("/comment/reviewdata", func(r *ghttp.Request) { controller.NewCommentController().ReviewData(r) })
						adminGroup.ALL("/comment/info", func(r *ghttp.Request) { controller.NewCommentController().Info(r) })
						adminGroup.ALL("/comment/save", func(r *ghttp.Request) { controller.NewCommentController().Save(r) })
						adminGroup.ALL("/comment/del", func(r *ghttp.Request) { controller.NewCommentController().Del(r) })
						adminGroup.ALL("/comment/field", func(r *ghttp.Request) { controller.NewCommentController().Field(r) })
						adminGroup.ALL("/comment/blacklist", func(r *ghttp.Request) { controller.NewCommentController().Blacklist(r) })
						adminGroup.ALL("/comment/blacklist_ip", func(r *ghttp.Request) { controller.NewCommentController().BlacklistIp(r) })

						// 聊天室管理
						adminGroup.ALL("/chatroom/index", func(r *ghttp.Request) { controller.NewChatroomController().Data(r) })
						adminGroup.ALL("/chatroom/data", func(r *ghttp.Request) { controller.NewChatroomController().Data(r) })
						adminGroup.ALL("/chatroom/del", func(r *ghttp.Request) { controller.NewChatroomController().Del(r) })
						adminGroup.ALL("/chatroom/field", func(r *ghttp.Request) { controller.NewChatroomController().Field(r) })

						// 弹幕管理

						// 任务管理
						adminGroup.ALL("/task/index", func(r *ghttp.Request) { controller.NewTaskController().Data(r) })
						adminGroup.ALL("/task/data", func(r *ghttp.Request) { controller.NewTaskController().Data(r) })
						adminGroup.ALL("/task/info", func(r *ghttp.Request) { controller.NewTaskController().Info(r) })
						adminGroup.ALL("/task/save", func(r *ghttp.Request) { controller.NewTaskController().Save(r) })
						adminGroup.ALL("/task/del", func(r *ghttp.Request) { controller.NewTaskController().Del(r) })
						adminGroup.ALL("/task/field", func(r *ghttp.Request) { controller.NewTaskController().Field(r) })
						adminGroup.ALL("/task/log", func(r *ghttp.Request) { controller.NewTaskController().Log(r) })
						adminGroup.ALL("/task/add_default", func(r *ghttp.Request) { controller.NewTaskController().AddDefault(r) })
						adminGroup.ALL("/task/log_del", func(r *ghttp.Request) { controller.NewTaskController().LogDel(r) })

						// 签到里程碑
						adminGroup.ALL("/sign_milestone/index", func(r *ghttp.Request) { controller.NewSignMilestoneController().Data(r) })
						adminGroup.ALL("/sign_milestone/data", func(r *ghttp.Request) { controller.NewSignMilestoneController().Data(r) })
						adminGroup.ALL("/sign_milestone/info", func(r *ghttp.Request) { controller.NewSignMilestoneController().Info(r) })
						adminGroup.ALL("/sign_milestone/save", func(r *ghttp.Request) { controller.NewSignMilestoneController().Save(r) })
						adminGroup.ALL("/sign_milestone/del", func(r *ghttp.Request) { controller.NewSignMilestoneController().Del(r) })
						adminGroup.ALL("/sign_milestone/field", func(r *ghttp.Request) { controller.NewSignMilestoneController().Field(r) })

						// 附件管理
						adminGroup.ALL("/annex/index", func(r *ghttp.Request) { controller.NewAnnexController().Data(r) })
						adminGroup.ALL("/annex/data", func(r *ghttp.Request) { controller.NewAnnexController().Data(r) })
						adminGroup.ALL("/annex/file", func(r *ghttp.Request) { controller.NewAnnexController().File(r) })
						adminGroup.ALL("/annex/info", func(r *ghttp.Request) { controller.NewAnnexController().Info(r) })
						adminGroup.ALL("/annex/del", func(r *ghttp.Request) { controller.NewAnnexController().Del(r) })
						adminGroup.ALL("/annex/check", func(r *ghttp.Request) { controller.NewAnnexController().Check(r) })
						adminGroup.ALL("/annex/init", func(r *ghttp.Request) { controller.NewAnnexController().Init(r) })

						adminGroup.ALL("/user/data", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.Index(r)
						})

						adminGroup.ALL("/user/info", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.Info(r)
						})

						adminGroup.ALL("/user/save", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.Save(r)
						})

						adminGroup.ALL("/user/del", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.Del(r)
						})

						adminGroup.ALL("/user/field", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.Field(r)
						})

						adminGroup.ALL("/user/generateInviteCode", func(r *ghttp.Request) {
							ctrl := controller.NewUserController()
							ctrl.GenerateInviteCode(r)
						})

						// 本地管理员管理（对齐 PHP Admin 控制器）
						adminGroup.ALL("/admin/index", func(r *ghttp.Request) {
							controller.NewAdminManageController().Index(r)
						})
						adminGroup.ALL("/admin/info", func(r *ghttp.Request) {
							controller.NewAdminManageController().Info(r)
						})
						adminGroup.ALL("/admin/save", func(r *ghttp.Request) {
							controller.NewAdminManageController().Save(r)
						})
						adminGroup.ALL("/admin/del", func(r *ghttp.Request) {
							controller.NewAdminManageController().Del(r)
						})
						adminGroup.ALL("/admin/field", func(r *ghttp.Request) {
							controller.NewAdminManageController().Field(r)
						})

						// Group management routes
						adminGroup.ALL("/group/index", func(r *ghttp.Request) {
							controller.NewGroupController().Index(r)
						})
						adminGroup.ALL("/group/info", func(r *ghttp.Request) {
							controller.NewGroupController().Info(r)
						})
						adminGroup.ALL("/group/save", func(r *ghttp.Request) {
							cfg := config.GetInstance()
							db, err := service.GetDB()
							if err != nil || db == nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
								return
							}
							tableName := cfg.Database.Prefix + "group"
							id := r.Get("group_id").Int()
							data := g.Map{
								"group_name":         strings.TrimSpace(r.Get("group_name").String()),
								"group_points_day":   r.Get("group_points_day").Int(),
								"group_points_week":  r.Get("group_points_week").Int(),
								"group_points_month": r.Get("group_points_month").Int(),
								"group_points_year":  r.Get("group_points_year").Int(),
								"group_status":       r.Get("group_status").Int(),
							}
							// 活动积分
							data["group_activity_points_day"] = r.Get("group_activity_points_day").Int()
							data["group_activity_points_week"] = r.Get("group_activity_points_week").Int()
							data["group_activity_points_month"] = r.Get("group_activity_points_month").Int()
							data["group_activity_points_year"] = r.Get("group_activity_points_year").Int()
							// 活动时间（datetime-local -> unix）
							parseDT := func(name string) int64 {
								s := strings.TrimSpace(r.Get(name).String())
								if s == "" {
									return 0
								}
								t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local)
								if err != nil {
									return 0
								}
								return t.Unix()
							}
							data["group_activity_start_time_day"] = parseDT("group_activity_start_time_day_input")
							data["group_activity_end_time_day"] = parseDT("group_activity_end_time_day_input")
							data["group_activity_start_time_week"] = parseDT("group_activity_start_time_week_input")
							data["group_activity_end_time_week"] = parseDT("group_activity_end_time_week_input")
							data["group_activity_start_time_month"] = parseDT("group_activity_start_time_month_input")
							data["group_activity_end_time_month"] = parseDT("group_activity_end_time_month_input")
							data["group_activity_start_time_year"] = parseDT("group_activity_start_time_year_input")
							data["group_activity_end_time_year"] = parseDT("group_activity_end_time_year_input")

							// VIP/游客不需要套餐积分与活动价功能
							if id <= 1 || strings.TrimSpace(r.Get("group_name").String()) == "VIP会员" {
								data["group_points_day"] = 0
								data["group_points_week"] = 0
								data["group_points_month"] = 0
								data["group_points_year"] = 0
								data["group_activity_points_day"] = 0
								data["group_activity_points_week"] = 0
								data["group_activity_points_month"] = 0
								data["group_activity_points_year"] = 0
								data["group_activity_start_time_day"] = 0
								data["group_activity_end_time_day"] = 0
								data["group_activity_start_time_week"] = 0
								data["group_activity_end_time_week"] = 0
								data["group_activity_start_time_month"] = 0
								data["group_activity_end_time_month"] = 0
								data["group_activity_start_time_year"] = 0
								data["group_activity_end_time_year"] = 0
							}

							// group_type[] -> comma-separated
							typeIDs := r.Get("group_type[]").Strings()
							if len(typeIDs) == 0 {
								// 兼容：有些表单可能不带 []
								typeIDs = r.Get("group_type").Strings()
							}
							data["group_type"] = strings.Join(typeIDs, ",")

							// group_popedom[typeId][perm] -> nested JSON {"typeId":{"perm":"perm"}}
							popedom := g.Map{}
							for k, v := range r.GetMap() {
								if !strings.HasPrefix(k, "group_popedom[") {
									continue
								}
								// format: group_popedom[1][2]
								trimmed := strings.TrimPrefix(k, "group_popedom[")
								trimmed = strings.TrimSuffix(trimmed, "]")
								parts := strings.SplitN(trimmed, "][", 2)
								if len(parts) != 2 {
									continue
								}
								typeID := parts[0]
								perm := parts[1]
								if typeID == "" || perm == "" {
									continue
								}
								inner, _ := popedom[typeID].(g.Map)
								if inner == nil {
									inner = g.Map{}
								}
								inner[perm] = fmt.Sprintf("%v", v)
								popedom[typeID] = inner
							}
							if jsonBytes, err := json.Marshal(popedom); err == nil {
								data["group_popedom"] = string(jsonBytes)
							}

							if id > 0 {
								_, err = db.Model(tableName).Where("group_id", id).Data(data).Update()
							} else {
								_, err = db.Model(tableName).Data(data).Insert()
							}
							if err != nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
								return
							}
							r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
						})

						adminGroup.ALL("/group/del", func(r *ghttp.Request) {
							ids := r.Get("ids").Strings()
							if len(ids) == 0 {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "请选择要删除的记录"})
								return
							}
							cfg := config.GetInstance()
							db, err := service.GetDB()
							if err != nil || db == nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
								return
							}
							tableName := cfg.Database.Prefix + "group"
							// Don't allow deleting system groups (id <= 2)
							var validIDs []interface{}
							for _, id := range ids {
								if i, err := strconv.Atoi(id); err == nil && i > 2 {
									validIDs = append(validIDs, id)
								}
							}
							if len(validIDs) == 0 {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "系统用户组不可删除"})
								return
							}
							_, err = db.Model(tableName).WhereIn("group_id", validIDs).Delete()
							if err != nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
								return
							}
							r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
						})

						adminGroup.ALL("/group/field", func(r *ghttp.Request) {
							ids := r.Get("ids").String()
							col := r.Get("col").String()
							val := r.Get("val").Int()
							if ids == "" || col == "" {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
								return
							}
							cfg := config.GetInstance()
							db, err := service.GetDB()
							if err != nil || db == nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
								return
							}
							tableName := cfg.Database.Prefix + "group"
							idList := strings.Split(ids, ",")
							_, err = db.Model(tableName).WhereIn("group_id", idList).Data(g.Map{col: val}).Update()
							if err != nil {
								r.Response.WriteJson(g.Map{"code": 0, "msg": "更新失败: " + err.Error()})
								return
							}
							r.Response.WriteJson(g.Map{"code": 1, "msg": "更新成功"})
						})

						// 充值卡 Card
						adminGroup.ALL("/card/index", func(r *ghttp.Request) { controller.NewCardController().Index(r) })
						adminGroup.ALL("/card/export", func(r *ghttp.Request) { controller.NewCardController().Index(r) })
						adminGroup.ALL("/card/info", func(r *ghttp.Request) { controller.NewCardController().Info(r) })
						adminGroup.ALL("/card/del", func(r *ghttp.Request) { controller.NewCardController().Del(r) })

						// 会员订单 Order
						adminGroup.ALL("/order/index", func(r *ghttp.Request) { controller.NewOrderController().Index(r) })
						adminGroup.ALL("/order/del", func(r *ghttp.Request) { controller.NewOrderController().Del(r) })

						// 积分日志 Plog
						adminGroup.ALL("/plog/index", func(r *ghttp.Request) { controller.NewPlogController().Index(r) })
						adminGroup.ALL("/plog/del", func(r *ghttp.Request) { controller.NewPlogController().Del(r) })

						// 访问日志 Ulog
						adminGroup.ALL("/ulog/index", func(r *ghttp.Request) { controller.NewUlogController().Index(r) })
						adminGroup.ALL("/ulog/del", func(r *ghttp.Request) { controller.NewUlogController().Del(r) })

						// 访问风控日志 UserAccessLog
						adminGroup.ALL("/user_access_log/index", func(r *ghttp.Request) { controller.NewUserAccessLogController().Index(r) })
						adminGroup.ALL("/user_access_log/del", func(r *ghttp.Request) { controller.NewUserAccessLogController().Del(r) })

						// 提现记录 Cash
						adminGroup.ALL("/cash/index", func(r *ghttp.Request) { controller.NewCashController().Index(r) })
						adminGroup.ALL("/cash/del", func(r *ghttp.Request) { controller.NewCashController().Del(r) })

						// 消息中心 Notify
						adminGroup.ALL("/notify/index", func(r *ghttp.Request) { controller.NewNotifyController().Index(r) })
						adminGroup.ALL("/notify/info", func(r *ghttp.Request) { controller.NewNotifyController().Info(r) })
						adminGroup.ALL("/notify/broadcast", func(r *ghttp.Request) { controller.NewNotifyController().Broadcast(r) })
						adminGroup.ALL("/notify/del", func(r *ghttp.Request) { controller.NewNotifyController().Del(r) })

						// 操作审计 Adminaudit
						adminGroup.ALL("/adminaudit/index", func(r *ghttp.Request) { controller.NewAdminauditController().Index(r) })
						adminGroup.ALL("/adminaudit/info", func(r *ghttp.Request) { controller.NewAdminauditController().Info(r) })

						// 优惠券 Coupon
						adminGroup.ALL("/coupon/index", func(r *ghttp.Request) { controller.NewCouponController().Index(r) })
						adminGroup.ALL("/coupon/info", func(r *ghttp.Request) { controller.NewCouponController().Info(r) })
						adminGroup.ALL("/coupon/save", func(r *ghttp.Request) { controller.NewCouponController().Info(r) })
						adminGroup.ALL("/coupon/del", func(r *ghttp.Request) { controller.NewCouponController().Del(r) })
						adminGroup.ALL("/coupon/field", func(r *ghttp.Request) { controller.NewCouponController().Field(r) })

						// 秒杀 Seckill
						adminGroup.ALL("/seckill/index", func(r *ghttp.Request) { controller.NewSeckillController().Index(r) })
						adminGroup.ALL("/seckill/info", func(r *ghttp.Request) { controller.NewSeckillController().Info(r) })
						adminGroup.ALL("/seckill/save", func(r *ghttp.Request) { controller.NewSeckillController().Info(r) })
						adminGroup.ALL("/seckill/del", func(r *ghttp.Request) { controller.NewSeckillController().Del(r) })
						adminGroup.ALL("/seckill/field", func(r *ghttp.Request) { controller.NewSeckillController().Field(r) })

						// 积分商城 MallGoods
						adminGroup.ALL("/mall_goods/index", func(r *ghttp.Request) { controller.NewMallGoodsController().Index(r) })
						adminGroup.ALL("/mall_goods/info", func(r *ghttp.Request) { controller.NewMallGoodsController().Info(r) })
						adminGroup.ALL("/mall_goods/save", func(r *ghttp.Request) { controller.NewMallGoodsController().Info(r) })
						adminGroup.ALL("/mall_goods/del", func(r *ghttp.Request) { controller.NewMallGoodsController().Del(r) })
						adminGroup.ALL("/mall_goods/field", func(r *ghttp.Request) { controller.NewMallGoodsController().Field(r) })

						// AI标注 AiAnnotation
						adminGroup.ALL("/ai_annotation/index", func(r *ghttp.Request) { controller.NewAiAnnotationController().Index(r) })
						adminGroup.ALL("/ai_annotation/generate", func(r *ghttp.Request) { controller.NewAiAnnotationController().Generate(r) })
						adminGroup.ALL("/ai_annotation/adopt", func(r *ghttp.Request) { controller.NewAiAnnotationController().Adopt(r) })
						adminGroup.ALL("/ai_annotation/reject", func(r *ghttp.Request) { controller.NewAiAnnotationController().Reject(r) })

						// 内容质量 ContentQuality
						adminGroup.ALL("/content_quality/index", func(r *ghttp.Request) { controller.NewContentQualityController().Index(r) })
						adminGroup.ALL("/content_quality/markRecommend", func(r *ghttp.Request) { controller.NewContentQualityController().MarkRecommend(r) })

						// 运营统计 Analytics
						adminGroup.ALL("/analytics/index", func(r *ghttp.Request) { controller.NewAnalyticsController().Index(r) })

						// 数据库管理 Database
						adminGroup.ALL("/database/index", func(r *ghttp.Request) { controller.NewDatabaseController().Index(r) })
						adminGroup.ALL("/database/export", func(r *ghttp.Request) { controller.NewDatabaseController().Export(r) })
						adminGroup.ALL("/database/import", func(r *ghttp.Request) { controller.NewDatabaseController().Import(r) })
						adminGroup.ALL("/database/optimize", func(r *ghttp.Request) { controller.NewDatabaseController().Optimize(r) })
						adminGroup.ALL("/database/repair", func(r *ghttp.Request) { controller.NewDatabaseController().Repair(r) })
						adminGroup.ALL("/database/del", func(r *ghttp.Request) { controller.NewDatabaseController().Del(r) })
						adminGroup.ALL("/database/columns", func(r *ghttp.Request) { controller.NewDatabaseController().Columns(r) })
						adminGroup.ALL("/database/sql", func(r *ghttp.Request) { controller.NewDatabaseController().Sql(r) })
						adminGroup.ALL("/database/rep", func(r *ghttp.Request) { controller.NewDatabaseController().Rep(r) })
						adminGroup.ALL("/database/uploadstorage", func(r *ghttp.Request) { controller.NewDatabaseController().UploadStorage(r) })

						// 数据批量替换 DataReplace
						adminGroup.ALL("/data_replace/index", func(r *ghttp.Request) { controller.NewDataReplaceController().Index(r) })
						adminGroup.ALL("/data_replace/getFields", func(r *ghttp.Request) { controller.NewDataReplaceController().GetFields(r) })
						adminGroup.ALL("/data_replace/doReplace", func(r *ghttp.Request) { controller.NewDataReplaceController().DoReplace(r) })

						// 安全检测 Safety
						adminGroup.ALL("/safety/checkup", func(r *ghttp.Request) { controller.NewSafetyController().Checkup(r) })
						adminGroup.ALL("/safety/fix", func(r *ghttp.Request) { controller.NewSafetyController().Fix(r) })
						adminGroup.ALL("/safety/file", func(r *ghttp.Request) { controller.NewSafetyController().File(r) })
						adminGroup.ALL("/safety/data", func(r *ghttp.Request) { controller.NewSafetyController().Data(r) })

						// 静态化生成 Make
						adminGroup.ALL("/make/opt", func(r *ghttp.Request) { controller.NewMakeController().Opt(r) })
						adminGroup.ALL("/make/make", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })
						adminGroup.ALL("/make/index", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })
						adminGroup.ALL("/make/map", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })

						// 采集日志 ResourceCheck
						adminGroup.ALL("/resource_check/index", func(r *ghttp.Request) { controller.NewResourceCheckController().Index(r) })
						adminGroup.ALL("/resource_check/enable", func(r *ghttp.Request) { controller.NewResourceCheckController().Enable(r) })
						adminGroup.ALL("/resource_check/disable", func(r *ghttp.Request) { controller.NewResourceCheckController().Disable(r) })

						// 自定义规则 Cj
						cjCtrl := controller.NewCjController()
						adminGroup.ALL("/cj/index", func(r *ghttp.Request) { cjCtrl.Index(r) })
						adminGroup.ALL("/cj/info", func(r *ghttp.Request) { cjCtrl.Info(r) })
						adminGroup.ALL("/cj/program", func(r *ghttp.Request) { cjCtrl.Program(r) })
						adminGroup.ALL("/cj/publish", func(r *ghttp.Request) { cjCtrl.Publish(r) })
						adminGroup.ALL("/cj/show", func(r *ghttp.Request) { cjCtrl.Show(r) })
						adminGroup.ALL("/cj/show_url", func(r *ghttp.Request) { cjCtrl.ShowUrl(r) })
						adminGroup.ALL("/cj/col_all", func(r *ghttp.Request) { cjCtrl.ColAll(r) })
						adminGroup.ALL("/cj/col_url", func(r *ghttp.Request) { cjCtrl.ColUrl(r) })
						adminGroup.ALL("/cj/col_url_list", func(r *ghttp.Request) { cjCtrl.ColUrl(r) })
						adminGroup.ALL("/cj/col_content", func(r *ghttp.Request) { cjCtrl.ColContent(r) })
						adminGroup.ALL("/cj/content_del", func(r *ghttp.Request) { cjCtrl.ContentDel(r) })
						adminGroup.ALL("/cj/content_into", func(r *ghttp.Request) { cjCtrl.ContentInto(r) })
						adminGroup.ALL("/cj/export", func(r *ghttp.Request) { cjCtrl.Export(r) })
						adminGroup.ALL("/cj/import", func(r *ghttp.Request) { cjCtrl.Import(r) })
						adminGroup.ALL("/cj/del", func(r *ghttp.Request) { cjCtrl.Del(r) })

						// 资源中心 ResourceHub
						rhCtrl := controller.NewResourceHubController()
						adminGroup.ALL("/resource_hub/index", func(r *ghttp.Request) { rhCtrl.Index(r) })
						adminGroup.ALL("/resource_hub/check", func(r *ghttp.Request) { rhCtrl.Check(r) })
						adminGroup.ALL("/resource_hub/quickCollect", func(r *ghttp.Request) { rhCtrl.QuickCollect(r) })
						adminGroup.ALL("/resource_hub/getTypes", func(r *ghttp.Request) { rhCtrl.GetTypes(r) })
						adminGroup.ALL("/resource_hub/syncTypes", func(r *ghttp.Request) { rhCtrl.SyncTypes(r) })
						adminGroup.ALL("/resource_hub/autoBind", func(r *ghttp.Request) { rhCtrl.AutoBind(r) })
						adminGroup.ALL("/resource_hub/autoPlayer", func(r *ghttp.Request) { rhCtrl.AutoPlayer(r) })
						adminGroup.ALL("/resource_hub/addToCollect", func(r *ghttp.Request) { rhCtrl.AddToCollect(r) })
						adminGroup.ALL("/resource_hub/addTimming", func(r *ghttp.Request) { rhCtrl.AddTimming(r) })
						adminGroup.ALL("/resource_hub/addCustomSite", func(r *ghttp.Request) { rhCtrl.AddCustomSite(r) })
						adminGroup.ALL("/resource_hub/delCustomSite", func(r *ghttp.Request) { rhCtrl.DelCustomSite(r) })
						adminGroup.ALL("/resource_hub/multiCollect", func(r *ghttp.Request) { rhCtrl.MultiCollect(r) })
						adminGroup.ALL("/resource_hub/multi_collect", func(r *ghttp.Request) { rhCtrl.MultiCollect(r) })
						adminGroup.ALL("/resource_hub/poster", func(r *ghttp.Request) { rhCtrl.Poster(r) })
						adminGroup.ALL("/resource_hub/setRecommend", func(r *ghttp.Request) { rhCtrl.SetRecommend(r) })
						adminGroup.ALL("/resource_hub/previewDuplicateTypes", func(r *ghttp.Request) { rhCtrl.PreviewDuplicateTypes(r) })
						adminGroup.ALL("/resource_hub/cleanDuplicateTypes", func(r *ghttp.Request) { rhCtrl.CleanDuplicateTypes(r) })

						// 模板菜单：模板管理 / 广告位管理 / 标签向导 / 主题配置（无 AI 主题生成）
						templateCtrl := controller.NewTemplateController()
						adminGroup.ALL("/template/index", func(r *ghttp.Request) { templateCtrl.Index(r) })
						adminGroup.ALL("/template/browse", func(r *ghttp.Request) { templateCtrl.Browse(r) })
						adminGroup.ALL("/template/info", func(r *ghttp.Request) { templateCtrl.Info(r) })
						adminGroup.ALL("/template/save", func(r *ghttp.Request) { templateCtrl.Save(r) })
						adminGroup.ALL("/template/del", func(r *ghttp.Request) { templateCtrl.Del(r) })
						adminGroup.ALL("/template/enable", func(r *ghttp.Request) { templateCtrl.Enable(r) })
						adminGroup.ALL("/template/site_switch", func(r *ghttp.Request) { templateCtrl.SiteSwitch(r) })
						adminGroup.ALL("/template/ads", func(r *ghttp.Request) { templateCtrl.Ads(r) })
						adminGroup.ALL("/template/ads_info", func(r *ghttp.Request) { templateCtrl.AdsInfo(r) })
						adminGroup.ALL("/template/ads_save", func(r *ghttp.Request) { templateCtrl.AdsSave(r) })
						adminGroup.ALL("/template/ads_del", func(r *ghttp.Request) { templateCtrl.AdsDel(r) })
						adminGroup.ALL("/template/wizard", func(r *ghttp.Request) { templateCtrl.Wizard(r) })
						adminGroup.ALL("/template_market/index", func(r *ghttp.Request) { templateCtrl.Index(r) })
						tplConfigCtrl := controller.NewTplConfigController()
						adminGroup.ALL("/tpl_config/theme", func(r *ghttp.Request) { tplConfigCtrl.Theme(r) })
						adminGroup.ALL("/tpl_config/save", func(r *ghttp.Request) { tplConfigCtrl.Theme(r) })

						// API 文档：Swagger UI 页面
						adminGroup.ALL("/api_doc/index", func(r *ghttp.Request) {
							controller.RenderAdminTpl(r, "admin/apidoc/index.html", g.Map{
								"title":    "API 文档",
								"api_base": "/api/index",
							})
						})

						// API 文档：OpenAPI 3.0 JSON 规范
						adminGroup.ALL("/api_doc/openapi", func(r *ghttp.Request) {
							r.Response.WriteJson(controller.BuildOpenAPISpec())
						})

						// Collect controller: custom interface management and testing.
						// These must be registered BEFORE the catch-all /*action route,
						// otherwise /collect/test would try to render admin/collect/test.html.
						collectCtrl := controller.NewCollectController()
						adminGroup.ALL("/collect/index", func(r *ghttp.Request) {
							collectCtrl.Index(r)
						})
						adminGroup.ALL("/collect/info", func(r *ghttp.Request) {
							collectCtrl.Info(r)
						})
						adminGroup.ALL("/collect/save", func(r *ghttp.Request) {
							collectCtrl.Save(r)
						})
						adminGroup.ALL("/collect/del", func(r *ghttp.Request) {
							collectCtrl.Del(r)
						})
						adminGroup.ALL("/collect/test", func(r *ghttp.Request) {
							collectCtrl.Test(r)
						})
						adminGroup.ALL("/collect/clearbind", func(r *ghttp.Request) {
							collectCtrl.ClearBind(r)
						})
						adminGroup.ALL("/collect/bind", func(r *ghttp.Request) {
							collectCtrl.Bind(r)
						})
						adminGroup.ALL("/collect/load", func(r *ghttp.Request) {
							collectCtrl.Load(r)
						})
						adminGroup.ALL("/collect/api", func(r *ghttp.Request) {
							collectCtrl.Api(r)
						})
						adminGroup.ALL("/collect/timing", func(r *ghttp.Request) { collectCtrl.Timing(r) })
						adminGroup.ALL("/collect/healthtoggle", func(r *ghttp.Request) { collectCtrl.HealthToggle(r) })
						adminGroup.ALL("/collect/healthlog", func(r *ghttp.Request) { collectCtrl.HealthLog(r) })

						// VodPlayer controller routes
						vodPlayerCtrl := controller.NewVodPlayerController()
						adminGroup.ALL("/vodplayer/index", func(r *ghttp.Request) {
							vodPlayerCtrl.Index(r)
						})
						adminGroup.ALL("/vodplayer/info", func(r *ghttp.Request) {
							vodPlayerCtrl.Info(r)
						})
						adminGroup.ALL("/vodplayer/save", func(r *ghttp.Request) {
							vodPlayerCtrl.Save(r)
						})
						adminGroup.ALL("/vodplayer/del", func(r *ghttp.Request) {
							vodPlayerCtrl.Del(r)
						})
						adminGroup.ALL("/vodplayer/field", func(r *ghttp.Request) {
							vodPlayerCtrl.Field(r)
						})

						// DramaPlayer controller routes (shares video player code with a separate config key)
						dramaPlayerCtrl := controller.NewDramaPlayerController()
						adminGroup.ALL("/dramaplayer/index", func(r *ghttp.Request) {
							dramaPlayerCtrl.Index(r)
						})
						adminGroup.ALL("/dramaplayer/info", func(r *ghttp.Request) {
							dramaPlayerCtrl.Info(r)
						})
						adminGroup.ALL("/dramaplayer/save", func(r *ghttp.Request) {
							dramaPlayerCtrl.Save(r)
						})
						adminGroup.ALL("/dramaplayer/del", func(r *ghttp.Request) {
							dramaPlayerCtrl.Del(r)
						})
						adminGroup.ALL("/dramaplayer/field", func(r *ghttp.Request) {
							dramaPlayerCtrl.Field(r)
						})

						// MangaSource (漫画源) routes
						mangaSourceCtrl := controller.NewMangaSourceController()
						adminGroup.ALL("/mangasource/index", func(r *ghttp.Request) {
							mangaSourceCtrl.Index(r)
						})
						adminGroup.ALL("/mangasource/info", func(r *ghttp.Request) {
							mangaSourceCtrl.Info(r)
						})
						adminGroup.ALL("/mangasource/save", func(r *ghttp.Request) {
							mangaSourceCtrl.Save(r)
						})
						adminGroup.ALL("/mangasource/del", func(r *ghttp.Request) {
							mangaSourceCtrl.Del(r)
						})
						adminGroup.ALL("/mangasource/field", func(r *ghttp.Request) {
							mangaSourceCtrl.Field(r)
						})
						adminGroup.ALL("/mangasource/test", func(r *ghttp.Request) {
							mangaSourceCtrl.Test(r)
						})
						adminGroup.ALL("/mangasource/collect", func(r *ghttp.Request) {
							mangaSourceCtrl.Collect(r)
						})

						// ArtSource (小说源) routes
						artSourceCtrl := controller.NewArtSourceController()
						adminGroup.ALL("/artsource/index", func(r *ghttp.Request) {
							artSourceCtrl.Index(r)
						})
						adminGroup.ALL("/artsource/info", func(r *ghttp.Request) {
							artSourceCtrl.Info(r)
						})
						adminGroup.ALL("/artsource/save", func(r *ghttp.Request) {
							artSourceCtrl.Save(r)
						})
						adminGroup.ALL("/artsource/del", func(r *ghttp.Request) {
							artSourceCtrl.Del(r)
						})
						adminGroup.ALL("/artsource/field", func(r *ghttp.Request) {
							artSourceCtrl.Field(r)
						})
						adminGroup.ALL("/artsource/test", func(r *ghttp.Request) {
							artSourceCtrl.Test(r)
						})
						adminGroup.ALL("/artsource/collect", func(r *ghttp.Request) {
							artSourceCtrl.Collect(r)
						})

						// JSON 数据接口
						// 保存方法
						// 删除/状态操作
						// 广告管理
						// 公告排序/置顶
						// 评论/用户管理
						// 找片/反馈
						// 解析规则
						// 通用上传（广告图、分享图、欢迎页背景图等）
						// 自定义菜单
						// 更新检查

						// Catch-all route for admin pages - renders original MacCMS templates
						// GoFrame's /*action also matches an empty suffix and would
						// send the installer entry through AuthMiddleware.
						adminGroup.ALL("/:section/*action", func(r *ghttp.Request) {
							path := r.URL.Path
							path = strings.TrimPrefix(path, prefix+"/")
							// Filter out empty segments (e.g. from double slashes)
							var parts []string
							for _, p := range strings.Split(path, "/") {
								if p != "" {
									parts = append(parts, p)
								}
							}
							if len(parts) >= 2 {
								if parts[0] == "monitor" || parts[0] == "template_market" || parts[0] == "addon" || parts[0] == "urlsend" || parts[0] == "tpl_config" || parts[0] == "idsapp" || parts[0] == "danmaku" {
									r.Response.WriteStatus(http.StatusNotFound)
									return
								}
								// Map controller aliases (PHP controller name → template dir)
								controllerAlias := map[string]string{
									"api_doc":    "apidoc",
									"tpl_config": "tplconfig",
								}
								ctrlDir := parts[0]
								if alias, ok := controllerAlias[ctrlDir]; ok {
									ctrlDir = alias
								}
								// Map action aliases (PHP action → template name)
								// Many PHP controllers use data() action but render index template
								actionAlias := map[string]string{
									"data": "index",
								}
								tplAction := parts[1]
								if alias, ok := actionAlias[tplAction]; ok {
									tplAction = alias
								}
								tplPath := fmt.Sprintf("admin/%s/%s.html", ctrlDir, tplAction)

								// Make controller: all actions except opt are static page generation
								// actions in PHP (index, map, rss, type, info, etc.), not view templates.
								// Redirect them all to opt (the actual options page).
								if ctrlDir == "make" && tplAction != "opt" {
									r.Response.RedirectTo(consts.GetAdminPath() + "/make/opt")
									return
								}

								// resource_hub/collect doesn't exist in PHP; redirect to collect management
								if ctrlDir == "resource_hub" && tplAction == "collect" {
									r.Response.RedirectTo(consts.GetAdminPath() + "/collect/index")
									return
								}

								// database/index: PHP renders export or import based on group param;
								// redirect to export (default) when no group specified
								if ctrlDir == "database" && tplAction == "index" {
									group := r.Get("group").String()
									if group == "import" {
										r.Response.RedirectTo(consts.GetAdminPath() + "/database/import")
									} else {
										r.Response.RedirectTo(consts.GetAdminPath() + "/database/export")
									}
									return
								}

								// safety/index: PHP Safety::index() is empty; redirect to checkup
								if ctrlDir == "safety" && tplAction == "index" {
									r.Response.RedirectTo(consts.GetAdminPath() + "/safety/checkup")
									return
								}

								// For info pages, set default int values to avoid nil vs int comparison errors
								tplData := g.Map{}
								if tplAction == "info" {
									infoData := g.Map{
										ctrlDir + "_id":     0,
										ctrlDir + "_level":  0,
										ctrlDir + "_status": 0,
										ctrlDir + "_lock":   0,
									}
									// Special cases for non-standard field names
									if ctrlDir == "vod" {
										infoData["vod_publish_time"] = 0
									}
									if ctrlDir == "annex" || ctrlDir == "actor" {
										infoData["actor_id"] = 0
									}
									if ctrlDir == "group" {
										infoData["group_id"] = 0
										infoData["group_type"] = ""
										infoData["group_popedom"] = g.Map{}
									}
									if ctrlDir == "mall_goods" {
										infoData["mall_goods_ext_arr"] = g.Map{
											"group_id":    "",
											"days":        1,
											"card_mode":   "generate",
											"card_money":  0,
											"card_points": 0,
											"role_no":     "",
											"role_pwd":    "",
											"quota":       1,
										}
									}

									// Try to load from database if id is provided
									id := r.Get("id").Int()
									if id > 0 {
										cfg := config.GetInstance()
										db, dbErr := service.GetDB()
										if dbErr == nil && db != nil {
											tableName := cfg.Database.Prefix + ctrlDir
											idCol := ctrlDir + "_id"
											record, err := db.Model(tableName).Where(idCol, id).One()
											if err == nil && record != nil {
												for k, v := range record {
													val := v.String()
													infoData[k] = val
												}
												// Decode JSON-encoded fields back to maps;
												// if the DB value is empty/invalid, keep the default map from above.
												jsonFields := []string{"mall_goods_ext_arr", "collect_param", "movie_ext_arr", "vod_play_from"}
												for _, jf := range jsonFields {
													if raw, ok := infoData[jf]; ok {
														if rawStr, ok := raw.(string); ok && rawStr != "" {
															var decoded map[string]interface{}
															if err := json.Unmarshal([]byte(rawStr), &decoded); err == nil && decoded != nil && len(decoded) > 0 {
																infoData[jf] = decoded
															}
															// If decode fails or is empty, keep the default map value
														}
													}
												}
												// Override int-compared fields
												infoData[idCol] = record[idCol].Int()
												if levelCol := record[ctrlDir+"_level"]; levelCol != nil {
													infoData[ctrlDir+"_level"] = levelCol.Int()
												}
												if statusCol := record[ctrlDir+"_status"]; statusCol != nil {
													infoData[ctrlDir+"_status"] = statusCol.Int()
												}
												if lockCol := record[ctrlDir+"_lock"]; lockCol != nil {
													infoData[ctrlDir+"_lock"] = lockCol.Int()
												}
											}
										}
									}
									tplData["info"] = infoData
									tplData["type_tree"] = controller.GetTypeTree()
								}

								// cj controller's info template uses .data (not .info) with
								// various keys like sourcecharset, sourcetype, customize_config, etc.
								// Provide defaults to avoid nil index errors.
								if ctrlDir == "cj" && tplAction == "info" {
									cjData := g.Map{
										"nodeid":             "",
										"name":               "",
										"sourcecharset":      "UTF-8",
										"mid":                "1",
										"sourcetype":         "1",
										"urlpage":            "",
										"pagesize_start":     "",
										"pagesize_end":       "",
										"par_num":            "",
										"url_contain":        "",
										"url_except":         "",
										"url_start":          "",
										"url_end":            "",
										"title_rule":         "",
										"title_html_rule":    "",
										"type_rule":          "",
										"type_html_rule":     "",
										"content_rule":       "",
										"content_html_rule":  "",
										"content_page_rule":  "1",
										"content_nextpage":   "",
										"content_page_start": "",
										"content_page_end":   "",
										"customize_config":   []interface{}{},
									}
									// Try to load from database if id is provided
									cjID := r.Get("id").Int()
									if cjID > 0 {
										cfg := config.GetInstance()
										db, dbErr := service.GetDB()
										if dbErr == nil && db != nil {
											tableName := cfg.Database.Prefix + "cj"
											record, err := db.Model(tableName).Where("cj_id", cjID).One()
											if err == nil && record != nil {
												for k, v := range record {
													cjData[k] = v.String()
												}
											}
										}
									}
									tplData["data"] = cjData
								}

								if ctrlDir == "group" {
									fmt.Printf("[DEBUG catch-all] group page: tplAction=%s, tplPath=%s, info=%+v\n", tplAction, tplPath, tplData["info"])
									// Load group list from database for index page
									if tplAction == "index" {
										cfg := config.GetInstance()
										db, dbErr := service.GetDB()
										if dbErr == nil && db != nil {
											tableName := cfg.Database.Prefix + "group"
											records, _ := db.Model(tableName).Order("group_id").All()
											var list []interface{}
											for _, record := range records {
												item := g.Map{}
												for k, v := range record {
													item[k] = v.String()
												}
												list = append(list, item)
											}
											if list == nil {
												list = []interface{}{}
											}
											tplData["list"] = list
										}
									}
									// Load type_tree for group info page (permissions)
									if tplAction == "info" {
										tplData["type_tree"] = controller.GetTypeTree()
									}
								}

								// Make controller: load data for the static generation options page
								if ctrlDir == "make" && tplAction == "opt" {
									cfg := config.GetInstance()
									db, dbErr := service.GetDB()
									if dbErr == nil && db != nil {
										// Load all types and split by type_mid
										typeTable := cfg.Database.Prefix + "type"
										typeRecords, _ := db.Model(typeTable).OrderAsc("type_sort").OrderAsc("type_id").All()
										var vodTypeList, artTypeList []interface{}
										var vodTypeIDs, artTypeIDs []string
										for _, record := range typeRecords {
											item := g.Map{
												"type_id":   record["type_id"].String(),
												"type_name": record["type_name"].String(),
												"type_mid":  record["type_mid"].Int(),
											}
											if record["type_mid"].Int() == 1 {
												vodTypeList = append(vodTypeList, item)
												vodTypeIDs = append(vodTypeIDs, record["type_id"].String())
											} else if record["type_mid"].Int() == 2 {
												artTypeList = append(artTypeList, item)
												artTypeIDs = append(artTypeIDs, record["type_id"].String())
											}
										}
										if vodTypeList == nil {
											vodTypeList = []interface{}{}
										}
										if artTypeList == nil {
											artTypeList = []interface{}{}
										}
										tplData["vod_type_list"] = vodTypeList
										tplData["art_type_list"] = artTypeList
										tplData["vod_type_ids"] = strings.Join(vodTypeIDs, ",")
										tplData["art_type_ids"] = strings.Join(artTypeIDs, ",")
										tplData["vod_type_ids_today"] = strings.Join(vodTypeIDs, ",")
										tplData["art_type_ids_today"] = strings.Join(artTypeIDs, ",")

										// Load topic list
										topicTable := cfg.Database.Prefix + "topic"
										topicRecords, _ := db.Model(topicTable).Where("topic_status", 1).OrderDesc("topic_id").Limit(999).All()
										var topicList []interface{}
										var topicIDs []string
										for _, record := range topicRecords {
											item := g.Map{
												"topic_id":   record["topic_id"].String(),
												"topic_name": record["topic_name"].String(),
											}
											topicList = append(topicList, item)
											topicIDs = append(topicIDs, record["topic_id"].String())
										}
										if topicList == nil {
											topicList = []interface{}{}
										}
										tplData["topic_list"] = topicList
										tplData["topic_ids"] = strings.Join(topicIDs, ",")

										// Load actor list
										actorTable := cfg.Database.Prefix + "actor"
										actorRecords, _ := db.Model(actorTable).Where("actor_status", 1).OrderDesc("actor_id").Limit(999).All()
										var actorList []interface{}
										var actorIDs []string
										for _, record := range actorRecords {
											item := g.Map{
												"actor_id":   record["actor_id"].String(),
												"actor_name": record["actor_name"].String(),
											}
											actorList = append(actorList, item)
											actorIDs = append(actorIDs, record["actor_id"].String())
										}
										if actorList == nil {
											actorList = []interface{}{}
										}
										tplData["actor_list"] = actorList
										tplData["actor_ids"] = strings.Join(actorIDs, ",")

										// Load role list
										roleTable := cfg.Database.Prefix + "role"
										roleRecords, _ := db.Model(roleTable).Where("role_status", 1).OrderDesc("role_id").Limit(999).All()
										var roleList []interface{}
										var roleIDs []string
										for _, record := range roleRecords {
											item := g.Map{
												"role_id":   record["role_id"].String(),
												"role_name": record["role_name"].String(),
											}
											roleList = append(roleList, item)
											roleIDs = append(roleIDs, record["role_id"].String())
										}
										if roleList == nil {
											roleList = []interface{}{}
										}
										tplData["role_list"] = roleList
										tplData["role_ids"] = strings.Join(roleIDs, ",")
									}

									// Load label list from template label directory
									labelDir := filepath.Join("resource", "template", "label")
									var labelList []string
									if entries, err := os.ReadDir(labelDir); err == nil {
										for _, entry := range entries {
											if !entry.IsDir() {
												labelList = append(labelList, entry.Name())
											}
										}
									}
									if labelList == nil {
										labelList = []string{}
									}
									tplData["label_list"] = labelList
									tplData["label_ids"] = strings.Join(labelList, ",")
								}

								// Resource Hub controller: load data for index/poster pages
								if ctrlDir == "resource_hub" {
									if tplAction == "index" {
										// 云端拉取资源站列表（对齐 PHP fetchCloudSites）
										cloudSites := utils.FetchCloudSites()

										cfg := config.GetInstance()
										db, dbErr := service.GetDB()
										// Build grouped sites structure
										sitesMap := g.Map{}
										categoryNames := g.Map{
											"main":     "综合资源站（推荐）",
											"vod":      "影视资源站",
											"short":    "短剧资源站",
											"anime":    "动漫资源站",
											"art":      "资讯资源站",
											"midnight": "午夜资源站",
											"custom":   "自定义资源站",
										}

										// 整合云端站点（按分类分组）
										for _, site := range cloudSites {
											cat := site.Category
											if cat == "" {
												cat = "vod"
											}
											catKey := cat
											zone, exists := sitesMap[catKey]
											var zoneMap g.Map
											if !exists {
												zoneMap = g.Map{
													"title": categoryNames[catKey],
													"sites": []interface{}{},
												}
											} else {
												zoneMap = zone.(g.Map)
											}
											zoneMap["sites"] = append(zoneMap["sites"].([]interface{}), g.Map{
												"name": site.Name,
												"url":  site.URL,
												"type": site.Type,
												"mid":  "1",
												"desc": site.Remark,
											})
											sitesMap[catKey] = zoneMap
										}

										// 整合自定义站点（从 collect 表读取）
										if dbErr == nil && db != nil {
											collectTable := cfg.Database.Prefix + "collect"
											collectRecords, _ := db.Model(collectTable).Where("collect_opt", 1).OrderDesc("collect_id").Limit(50).All()
											var customSites []interface{}
											for _, record := range collectRecords {
												customSites = append(customSites, g.Map{
													"name": record["collect_name"].String(),
													"url":  record["collect_url"].String(),
													"type": record["collect_type"].String(),
													"mid":  record["collect_mid"].String(),
													"desc": "采集源ID: " + record["collect_id"].String(),
												})
											}
											if customSites != nil {
												sitesMap["custom"] = g.Map{
													"title": categoryNames["custom"],
													"sites": customSites,
												}
											}
										}

										// 按固定顺序排列
										orderedSites := g.Map{}
										for _, key := range []string{"main", "vod", "short", "anime", "art", "midnight", "custom"} {
											if zone, exists := sitesMap[key]; exists {
												orderedSites[key] = zone
											}
										}

										tplData["sites"] = orderedSites
										// 云端拉取失败提示：仅当云端和自定义都为空时才显示
										tplData["cloud_error"] = len(cloudSites) == 0 && len(orderedSites) == 0
									} else if tplAction == "poster" {
										cfg := config.GetInstance()
										db, dbErr := service.GetDB()
										// Parse query params
										page := r.Get("page").Int()
										if page < 1 {
											page = 1
										}
										limit := r.Get("limit").Int()
										if limit < 1 {
											limit = 40
										}
										if limit > 200 {
											limit = 200
										}
										filter := r.Get("filter").String()
										if filter == "" {
											filter = "all"
										}

										var list []interface{}
										var total, recommendedCount int
										if dbErr == nil && db != nil {
											vodTable := cfg.Database.Prefix + "vod"
											model := db.Model(vodTable).Where("vod_status", 1).Where("vod_pic != ?", "")

											// Count recommended first
											recommendedCount, _ = db.Model(vodTable).Where("vod_status", 1).Where("vod_pic != ?", "").Where("vod_level > ?", 0).Count()

											if filter == "recommended" {
												model = model.Where("vod_level > ?", 0)
											} else if filter == "not_recommended" {
												model = model.Where("vod_level", 0)
											}

											total, _ = model.Count()
											records, _ := model.Order("vod_level desc, vod_hits desc").Page(page, limit).All()
											for _, record := range records {
												item := g.Map{}
												for k, v := range record {
													item[k] = v.String()
												}
												list = append(list, item)
											}
										}
										if list == nil {
											list = []interface{}{}
										}
										tplData["list"] = list
										tplData["total"] = fmt.Sprintf("%d", total)
										tplData["page"] = fmt.Sprintf("%d", page)
										tplData["limit"] = fmt.Sprintf("%d", limit)
										tplData["filter"] = filter
										tplData["recommended_count"] = fmt.Sprintf("%d", recommendedCount)
									}
								}

								// Guard: mistyped/dynamic URLs should 404, not "模板渲染失败: not found".
								tplExists := false
								pwd, _ := os.Getwd()
								for _, cand := range []string{
									filepath.Join(pwd, "template", tplPath),
									filepath.Join(pwd, "resource", "template", tplPath),
								} {
									if st, err := os.Stat(cand); err == nil && !st.IsDir() {
										tplExists = true
										break
									}
								}
								if !tplExists {
									if _, err := service.GetEmbeddedTemplateContent("template/" + tplPath); err == nil {
										tplExists = true
									}
								}
								if !tplExists {
									r.Response.WriteStatus(http.StatusNotFound)
									return
								}

								controller.RenderAdminTpl(r, tplPath, tplData)
								return
							}
							r.Response.WriteStatus(http.StatusNotFound)
						})
					})
				})
			}
			registerAdminPrefix(consts.GetAdminPath())
			registerAdminRoutes(consts.GetAdminPath())

			s.Group(consts.ApiPath, func(group *ghttp.RouterGroup) {
				group.Middleware(middleware.CorsMiddleware)
				group.Middleware(ghttp.MiddlewareHandlerResponse)
				group.Middleware(middleware.VPNBlockMiddleware)

				// /api index - returns API metadata
				group.ALL("/index", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{
						"code": 1,
						"msg":  "MacCMS API",
						"data": g.Map{
							"version": consts.AppVersion,
							"time":    time.Now().Format("2006-01-02 15:04:05"),
						},
					})
				})

				// ---- Vod routes (api.php/vod/*) ----
				vodCtrl := func(r *ghttp.Request) { controller.NewApiController().ApiVodList(r) }
				group.ALL("/vod", vodCtrl)
				group.ALL("/vod/index", vodCtrl)
				group.ALL("/vod/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetList(r) })
				group.ALL("/vod/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetDetail(r) })
				group.ALL("/vod/get_year", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetYear(r) })
				group.ALL("/vod/get_class", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetClass(r) })
				group.ALL("/vod/get_area", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetArea(r) })
				group.ALL("/vod/get_banner", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetBanner(r) })
				group.ALL("/vod/get_hot", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetHot(r) })
				group.ALL("/vod/get_latest_by_type", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetLatestByType(r) })
				group.ALL("/vod/get_rank", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetRank(r) })
				group.ALL("/vod/update_hits", func(r *ghttp.Request) { controller.NewApiController().ApiVodUpdateHits(r) })
				group.ALL("/vod/digg", func(r *ghttp.Request) { controller.NewApiController().ApiVodDigg(r) })
				group.ALL("/vod/update_score", func(r *ghttp.Request) { controller.NewApiController().ApiVodUpdateScore(r) })
				group.ALL("/vod/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiVodSuggest(r) })
				group.ALL("/vod/get_play_info", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetPlayInfo(r) })
				group.ALL("/vod/get_down_info", func(r *ghttp.Request) { controller.NewApiController().ApiVodGetDownInfo(r) })

				// ---- Art routes (api.php/art/*) ----
				artCtrl := func(r *ghttp.Request) { controller.NewApiController().ApiArtGetList(r) }
				group.ALL("/art", artCtrl)
				group.ALL("/art/index", artCtrl)
				group.ALL("/art/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiArtGetList(r) })
				group.ALL("/art/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiArtGetDetail(r) })
				group.ALL("/art/get_hot", func(r *ghttp.Request) { controller.NewApiController().ApiArtGetHot(r) })
				group.ALL("/art/get_latest", func(r *ghttp.Request) { controller.NewApiController().ApiArtGetLatest(r) })
				group.ALL("/art/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiArtSuggest(r) })
				group.ALL("/art/digg", func(r *ghttp.Request) { controller.NewApiController().ApiArtDigg(r) })
				group.ALL("/art/update_hits", func(r *ghttp.Request) { controller.NewApiController().ApiArtUpdateHits(r) })
				group.ALL("/art/update_score", func(r *ghttp.Request) { controller.NewApiController().ApiArtUpdateScore(r) })

				// ---- Type routes (api.php/type/*) ----
				typeCtrl := func(r *ghttp.Request) { controller.NewApiController().ApiTypeGetList(r) }
				group.ALL("/type", typeCtrl)
				group.ALL("/type/index", typeCtrl)
				group.ALL("/type/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiTypeGetList(r) })
				group.ALL("/type/get_all_list", func(r *ghttp.Request) { controller.NewApiController().ApiTypeGetAllList(r) })
				group.ALL("/type/get_nav_types", func(r *ghttp.Request) { controller.NewApiController().ApiTypeGetNavTypes(r) })
				group.ALL("/type/get_type_with_children", func(r *ghttp.Request) { controller.NewApiController().ApiTypeGetTypeWithChildren(r) })

				// ---- User routes (api.php/user/*) ----
				group.ALL("/user/login", func(r *ghttp.Request) { controller.NewApiController().ApiUserLogin(r) })
				group.ALL("/user/register", func(r *ghttp.Request) { controller.NewApiController().ApiUserRegister(r) })
				group.ALL("/user/logout", func(r *ghttp.Request) { controller.NewApiController().ApiUserLogout(r) })
				group.ALL("/user/get_info", func(r *ghttp.Request) { controller.NewApiController().ApiUserGetInfo(r) })
				group.ALL("/user/update_info", func(r *ghttp.Request) { controller.NewApiController().ApiUserUpdateInfo(r) })
				group.ALL("/user/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiUserGetList(r) })
				group.ALL("/user/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiUserGetDetail(r) })
				group.ALL("/user/get_ulog", func(r *ghttp.Request) { controller.NewApiController().ApiUserGetUlog(r) })
				group.ALL("/user/add_ulog", func(r *ghttp.Request) { controller.NewApiController().ApiUserAddUlog(r) })
				group.ALL("/user/del_ulog", func(r *ghttp.Request) { controller.NewApiController().ApiUserDelUlog(r) })
				group.ALL("/user/get_favorites_status", func(r *ghttp.Request) { controller.NewApiController().ApiUserGetFavoritesStatus(r) })

				// ---- Auth routes (api.php/auth/*) ----
				group.ALL("/auth/me", func(r *ghttp.Request) { controller.NewApiController().ApiAuthMe(r) })
				group.ALL("/auth/permission", func(r *ghttp.Request) { controller.NewApiController().ApiAuthPermission(r) })

				// ---- Search routes (api.php/search/*) ----
				searchCtrl := func(r *ghttp.Request) { controller.NewApiController().ApiSearchIndex(r) }
				group.ALL("/search", searchCtrl)
				group.ALL("/search/index", searchCtrl)
				group.ALL("/search/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiSearchSuggest(r) })

				// ---- Provide routes (api.php/provide/*) - 采集 API ----
				group.ALL("/provide/vod", func(r *ghttp.Request) { controller.NewApiController().ApiProvideVod(r) })
				group.ALL("/provide/art", func(r *ghttp.Request) { controller.NewApiController().ApiProvideArt(r) })
				group.ALL("/provide/actor", func(r *ghttp.Request) { controller.NewApiController().ApiProvideActor(r) })
				group.ALL("/provide/role", func(r *ghttp.Request) { controller.NewApiController().ApiProvideRole(r) })
				group.ALL("/provide/manga", func(r *ghttp.Request) { controller.NewApiController().ApiProvideManga(r) })
				group.ALL("/provide/website", func(r *ghttp.Request) { controller.NewApiController().ApiProvideWebsite(r) })

				// ---- Receive routes (api.php/receive/*) - 站外入库 API ----
				group.ALL("/receive/vod", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveVod(r) })
				group.ALL("/receive/art", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveArt(r) })
				group.ALL("/receive/actor", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveActor(r) })
				group.ALL("/receive/role", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveRole(r) })
				group.ALL("/receive/manga", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveManga(r) })
				group.ALL("/receive/website", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveWebsite(r) })
				group.ALL("/receive/drama", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveDrama(r) })

				// ---- Comment routes (api.php/comment/*) ----
				group.ALL("/comment/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiCommentGetList(r) })
				group.ALL("/community/list", func(r *ghttp.Request) { controller.NewAppApiController().ApiCommunityList(r) })
				group.ALL("/community/detail", func(r *ghttp.Request) { controller.NewAppApiController().ApiCommunityDetail(r) })
				group.ALL("/community/create", func(r *ghttp.Request) { controller.NewAppApiController().ApiCommunityCreate(r) })
				group.ALL("/community/delete", func(r *ghttp.Request) { controller.NewAppApiController().ApiCommunityDelete(r) })
				group.ALL("/comment/submit", func(r *ghttp.Request) { controller.NewApiController().ApiCommentSubmit(r) })
				group.ALL("/comment/report", func(r *ghttp.Request) { controller.NewApiController().ApiCommentReport(r) })
				group.ALL("/comment/digg", func(r *ghttp.Request) { controller.NewApiController().ApiCommentDigg(r) })

				// ---- Gbook routes (api.php/gbook/*) ----
				group.ALL("/gbook/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiGbookGetList(r) })
				group.ALL("/gbook/submit", func(r *ghttp.Request) { controller.NewApiController().ApiGbookSubmit(r) })
				group.ALL("/gbook/report", func(r *ghttp.Request) { controller.NewApiController().ApiGbookReport(r) })

				// ---- Timming routes (api.php/timming/*) - 定时任务触发 ----
				group.ALL("/timming/index", func(r *ghttp.Request) { controller.NewAdminController().TimmingRun(r) })
				group.ALL("/timming/index.html", func(r *ghttp.Request) { controller.NewAdminController().TimmingRun(r) })

				// ---- Topic routes (api.php/topic/*) ----
				group.ALL("/topic/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiTopicGetList(r) })
				group.ALL("/topic/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiTopicGetDetail(r) })
				group.ALL("/topic/get_recommend", func(r *ghttp.Request) { controller.NewApiController().ApiTopicGetRecommend(r) })
				group.ALL("/topic/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiTopicSuggest(r) })

				// ---- Actor routes (api.php/actor/*) ----
				group.ALL("/actor/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiActorGetList(r) })
				group.ALL("/actor/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiActorGetDetail(r) })
				group.ALL("/actor/get_recommend", func(r *ghttp.Request) { controller.NewApiController().ApiActorGetRecommend(r) })
				group.ALL("/actor/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiActorSuggest(r) })

				// ---- Role routes (api.php/role/*) ----
				group.ALL("/role/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiRoleGetList(r) })
				group.ALL("/role/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiRoleGetDetail(r) })
				group.ALL("/role/get_recommend", func(r *ghttp.Request) { controller.NewApiController().ApiRoleGetRecommend(r) })
				group.ALL("/role/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiRoleSuggest(r) })

				// ---- Manga routes (api.php/manga/*) ----
				group.ALL("/manga/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiMangaGetList(r) })
				group.ALL("/manga/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiMangaGetDetail(r) })
				group.ALL("/manga/get_chapter", func(r *ghttp.Request) { controller.NewApiController().ApiMangaGetChapter(r) })
				group.ALL("/manga/get_hot", func(r *ghttp.Request) { controller.NewApiController().ApiMangaGetHot(r) })
				group.ALL("/manga/get_latest", func(r *ghttp.Request) { controller.NewApiController().ApiMangaGetLatest(r) })
				group.ALL("/manga/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiMangaSuggest(r) })

				// ---- Website routes (api.php/website/*) ----
				group.ALL("/website/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiWebsiteGetList(r) })
				group.ALL("/website/get_detail", func(r *ghttp.Request) { controller.NewApiController().ApiWebsiteGetDetail(r) })
				group.ALL("/website/suggest", func(r *ghttp.Request) { controller.NewApiController().ApiWebsiteSuggest(r) })

				// ---- Recommend routes (api.php/recommend/*) ----
				group.ALL("/recommend/list", func(r *ghttp.Request) { controller.NewApiController().ApiRecommendList(r) })
				group.ALL("/recommend", func(r *ghttp.Request) { controller.NewApiController().ApiRecommendList(r) })

				// ---- App v1 API routes (Flutter app /api/v1/*) ----
				appApi := controller.NewAppApiController()

				// Banner & home
				group.ALL("/v1/banners", appApi.GetBanners)
				group.ALL("/v1/bootstrap", appApi.GetBootstrap)
				group.ALL("/v1/advert/config", appApi.GetAdvertConfig)
				group.ALL("/v1/advert/reward_callback", appApi.AdvertRewardCallback)
				group.ALL("/v1/advert/event", appApi.AdvertEventReport)
				group.ALL("/v1/hotvedios", appApi.GetHotvedios)
				group.ALL("/v1/top_day", appApi.GetTopDay)
				group.ALL("/v1/caicai", appApi.GetCaicai)

				// Search
				group.ALL("/v1/search", appApi.Search)
				group.ALL("/v1/search_hot", appApi.SearchHot)
				group.ALL("/v1/tv/qrsearch/create", controller.TvQrSearchCreate)
				group.ALL("/v1/tv/qrsearch/poll", controller.TvQrSearchPoll)
				group.ALL("/v1/tv/qrsearch/push", controller.TvQrSearchPush)
				group.ALL("/tvsearch", controller.TvQrSearchPage)

				// Categories
				group.ALL("/v1/types", appApi.GetTypes)
				group.ALL("/v1/classify", appApi.GetClassify)

				// Video detail - supports /v1/videos/{id} via catch or query param
				group.ALL("/v1/videos", appApi.GetVideoDetail)
				group.ALL("/v1/videos/{id}", appApi.GetVideoDetail)

				// Comments
				group.ALL("/v1/comment/getComments", appApi.GetComments)
				group.ALL("/v1/comment/addComment", appApi.AddComment)
				group.ALL("/v1/comment/likeComment", appApi.LikeComment)
				group.ALL("/v1/comment/deleteComment", appApi.DeleteComment)

				// Task center
				group.ALL("/v1/task/list", appApi.GetTaskCenter)
				group.ALL("/v1/task/sign", appApi.DailySign)
				group.ALL("/v1/task/claim", appApi.ClaimTask)
				group.ALL("/v1/task/claim_milestone", appApi.ClaimMilestone)
				group.ALL("/v1/task/report", appApi.ReportTaskProgress)

				// Scores
				group.ALL("/v1/score/average", appApi.GetScoreAverage)
				group.ALL("/v1/score/details", appApi.GetScoreDetails)
				group.ALL("/v1/score/list", appApi.GetScoreReviews)
				group.ALL("/v1/score/add", appApi.AddScore)
				group.ALL("/v1/score/like", appApi.LikeScoreReview)
				group.ALL("/v1/score/report", appApi.ReportScoreReview)

				// User
				group.ALL("/v1/user/register_config", appApi.GetRegisterConfig)
				group.ALL("/v1/user/send_code", appApi.SendRegisterCode)
				group.ALL("/v1/user/register", appApi.Register)
				group.ALL("/v1/user/profile", appApi.UpdateProfile)
				group.ALL("/v1/user/booklist", func(r *ghttp.Request) {
					if r.Method == "GET" {
						appApi.ApiBooklistMyList(r)
						return
					}
					appApi.ApiBooklistCreate(r)
				})
				group.ALL("/v1/user/booklist/list", appApi.ApiBooklistMyList)
				group.ALL("/v1/user/booklist/detail", appApi.ApiBooklistDetail)
				group.ALL("/v1/user/booklist/delete", appApi.ApiBooklistDelete)
				group.ALL("/v1/user/booklist/update", appApi.ApiBooklistUpdate)
				group.ALL("/v1/user/booklist/sort", appApi.ApiBooklistSaveSort)
				group.ALL("/v1/user/booklist/add_comics", appApi.ApiBooklistAddComics)
				group.ALL("/v1/user/booklist/toggle_comic", appApi.ApiBooklistToggleComic)
				group.ALL("/v1/user/password", appApi.ChangePassword)
				group.ALL("/v1/user/reset_password", appApi.ResetPassword)
				group.ALL("/v1/user/devices", func(r *ghttp.Request) {
					if r.Method == http.MethodGet {
						appApi.ListDevices(r)
						return
					}
					appApi.DeleteDevice(r)
				})
				group.ALL("/v1/user/devices/{id}", appApi.DeleteDevice)
				group.ALL("/v1/user/avatar", appApi.UploadAvatar)
				group.ALL("/v1/user/history", func(r *ghttp.Request) {
					if r.Method == http.MethodGet {
						(appApi.GetHistory)(r)
						return
					}
					(appApi.AddHistory)(r)
				})
				group.GET("/v1/user/history/stream", appApi.HistoryStream)
				group.ALL("/v1/user/history/{id}", appApi.DeleteHistoryItem)
				group.ALL("/v1/user/history/all", appApi.DeleteAllHistory)
				group.ALL("/v1/user/favorites", func(r *ghttp.Request) {
					if r.Method == http.MethodGet {
						(appApi.GetFavorites)(r)
						return
					}
					(appApi.AddFavorite)(r)
				})
				group.ALL("/v1/user/favorites/{id}", appApi.RemoveFavorite)
				group.ALL("/v1/user/likes", appApi.GetLikes)
				group.ALL("/v1/user/isliked", appApi.IsLiked)
				group.ALL("/v1/user/like", appApi.LikeVideo)
				group.ALL("/v1/user/isfavorite", appApi.IsFavorite)
				group.ALL("/v1/user/watching", appApi.GetWatchingCount)
				group.ALL("/v1/user/messages/unread-count", appApi.GetUserMessagesUnreadCount)
				group.ALL("/v1/user/messages/read-all", appApi.MarkUserMessagesReadAll)
				group.ALL("/v1/user/messages/read", appApi.MarkUserMessageRead)
				group.ALL("/v1/user/messages", appApi.GetUserMessages)
				group.ALL("/v1/user/feedback", appApi.GetUserFeedback)

				// Live & schedule
				group.ALL("/v1/live/category", appApi.GetLiveCategories)
				group.ALL("/v1/live/list", appApi.GetLiveList)
				group.ALL("/v1/live/detail", appApi.GetLiveDetail)
				group.ALL("/v1/schedule", appApi.GetSchedule)
				group.ALL("/v1/user/danmaku", func(r *ghttp.Request) {
					if r.Method == http.MethodGet {
						(appApi.GetDanmaku)(r)
						return
					}
					(appApi.SendDanmaku)(r)
				})

				// Feedback
				group.GET("/v1/notice/list", appApi.NoticeList)
				group.GET("/v1/notice/detail", appApi.NoticeDetail)
				group.ALL("/v1/feedback", appApi.SendFeedback)
				group.ALL("/v1/request_update", appApi.RequestUpdate)
				group.ALL("/v1/user_find", appApi.SubmitUserFind)

				// Extended APIs
				group.ALL("/v1/xp_lv", appApi.GetXpLv)
				group.ALL("/v1/vod_extends", appApi.GetVodExtends)
				group.ALL("/v1/vod_extend_list", appApi.GetVodExtendList)
				group.ALL("/v1/top", appApi.GetTop)

				// Extended utilities used by APP video player & image loading:
				//   /v1/image - image proxy (bypasses image host hotlink protection)
				//   /v1/parse - JSON parse endpoint (decodes PLAYER-CODE-base64(url)
				//               used by cycani/jciyuan crawlers, returns
				//               {code,msg,url} — this is what the player's
				//               "ps=1 JSON解析" configuration actually points to.
				group.ALL("/v1/image", appApi.ImageProxy)
				group.ALL("/v1/parse", appApi.ParseURL)

				// Module config API - returns enable/disable status for each module

				// Announcements and ad slot configuration (admin-configured).

				// User login returns a signed token used by all user-scoped APIs.
				group.ALL("/v1/user/login", appApi.Login)
				// Frontend-app analytics feeds admin welcome statistics.
				group.ALL("/v1/analytics/track", appApi.AppAnalyticsTrack)
				group.ALL("/v1/analytics/pageview", appApi.AppAnalyticsTrack)
				group.ALL("/v1/play/report_fail", appApi.AppPlayFailReport)
				group.ALL("/v1/play/fail", appApi.AppPlayFailReport)
				group.ALL("/v1/user/info", appApi.GetUserInfo)
				group.ALL("/v1/user/member", appApi.GetMemberInfo)
				group.ALL("/v1/user/card_redeem", appApi.RedeemCard)
				group.ALL("/v1/mall/buy", appApi.MallBuy)

				// TV 扫码登录：TV 创建票据并轮询，手机登录态扫码确认。
				tvLoginApi := controller.NewTvLoginController()
				group.ALL("/v1/tv/ticket/create", tvLoginApi.Create)
				group.ALL("/v1/tv/ticket/status", tvLoginApi.Status)
				group.ALL("/v1/tv/ticket/detail", tvLoginApi.Detail)
				group.ALL("/v1/tv/ticket/confirm", tvLoginApi.Confirm)

				group.ALL("/v1/system/disclaimer", func(r *ghttp.Request) { controller.NewIdsappController().ApiDisclaimer(r) })

				// Content APIs for the non-video modules.
				group.ALL("/v1/novel/list", appApi.NovelList)
				group.ALL("/v1/novel/detail", appApi.NovelDetail)
				group.ALL("/v1/novel/chapters", appApi.NovelChapters)
				group.ALL("/v1/comic/list", appApi.ComicList)
				group.ALL("/v1/comic/detail", appApi.ComicDetail)
				group.ALL("/v1/comic/chapters", appApi.ComicChapters)
				group.ALL("/v1/drama/list", appApi.DramaList)
				group.ALL("/v1/drama/detail", appApi.DramaDetail)
				group.ALL("/v1/community/list", appApi.ApiCommunityList)
				group.ALL("/v1/community/detail", appApi.ApiCommunityDetail)
				group.ALL("/v1/community/create", appApi.ApiCommunityCreate)
				group.ALL("/v1/community/delete", appApi.ApiCommunityDelete)

				// Server binary update endpoints are only exposed under /admin/update/*
				// with AuthMiddleware. They must never be reachable from the public /api group.

				// ---- Watch room (一起看) API routes ----
				watchApi := controller.NewWatchRoomApiController()
				group.ALL("/v1/watch/create", watchApi.CreateRoom)
				group.ALL("/v1/watch/time", watchApi.ServerTime)
				group.ALL("/v1/watch/resolve_cache", watchApi.GetResolvedPlayCache)
				group.POST("/v1/watch/resolve_cache", watchApi.SetResolvedPlayCache)
				group.ALL("/v1/watch/ws", watchApi.WatchWS)
				// 支付：仅返回配置状态、下单和订单查询，不返回密钥。
				payApi := controller.NewPaymentController()
				group.ALL("/v1/payment/config", payApi.PaymentConfig)
				group.ALL("/v1/payment/create", payApi.CreatePaymentOrder)
				group.ALL("/v1/payment/gopay", payApi.GoPay)
				group.ALL("/v1/payment/orders", payApi.PaymentOrders)
				group.ALL("/v1/payment/order_status", payApi.PaymentOrderStatus)
				oauthApi := controller.NewAppOAuthController()
				group.ALL("/v1/module_config", appApi.ModuleConfig)
				group.ALL("/v1/custom_menus", appApi.CustomMenus)
				group.ALL("/v1/check_update", appApi.CheckUpdate)
				group.ALL("/v1/user/oauth/config", oauthApi.Config)
				group.ALL("/v1/user/oauth/poll", oauthApi.Poll)
				group.ALL("/v1/user/oauth/:provider", oauthApi.Start)
				group.ALL("/v1/user/oauth/callback/:provider", oauthApi.Callback)

				group.ALL("/v1/watch/list", watchApi.RoomList)
				group.ALL("/v1/watch/detail", watchApi.RoomDetail)
				group.ALL("/v1/watch/join", watchApi.JoinRoom)
				group.ALL("/v1/watch/room/:room_id/join", watchApi.JoinRoom)
				group.ALL("/v1/watch/room/:room_id", watchApi.RoomDetail)
				group.ALL("/v1/watch/close", watchApi.CloseRoom)
			})

			// Serve static files from embedded filesystem
			// This allows serving without extracting files to disk
			// Use custom handler for embedded static files
			registerStatic := func(prefix, routePrefix string) {
				s.Group(prefix, func(group *ghttp.RouterGroup) {
					group.ALL("/*", func(r *ghttp.Request) {
						path := r.URL.Path
						filePath := strings.TrimPrefix(path, routePrefix)
						filePath = strings.TrimPrefix(filePath, "/")
						if strings.Contains(filePath, "..") || strings.HasPrefix(filePath, "/") {
							r.Response.WriteStatus(404)
							return
						}

						// Try to read from embedded filesystem
						data, err := service.GetEmbeddedTemplateContent("public/static_new/" + filePath)
						if err != nil {
							// Try without static_new
							data, err = service.GetEmbeddedTemplateContent("public/" + filePath)
						}
						if err != nil {
							// Uploaded files are written to disk at runtime and are not
							// part of the embedded filesystem.
							for _, candidate := range []string{
								filepath.Join("static", filePath),
								filepath.Join("public", "static", filePath),
							} {
								if diskData, readErr := os.ReadFile(candidate); readErr == nil {
									data, err = diskData, nil
									break
								}
							}
						}
						if err != nil {
							r.Response.WriteStatus(404)
							r.Response.Write("File not found")
							return
						}

						// Set content type based on file extension
						ext := filepath.Ext(filePath)
						contentType := "application/octet-stream"
						switch ext {
						case ".css":
							contentType = "text/css"
						case ".js":
							contentType = "application/javascript"
						case ".png":
							contentType = "image/png"
						case ".jpg", ".jpeg":
							contentType = "image/jpeg"
						case ".gif":
							contentType = "image/gif"
						case ".svg":
							contentType = "image/svg+xml"
						case ".woff", ".woff2":
							contentType = "font/woff"
						case ".ttf":
							contentType = "font/ttf"
						case ".eot":
							contentType = "application/vnd.ms-fontobject"
						}

						r.Response.Header().Set("Content-Type", contentType)
						r.Response.Write(data)
					})
				})
			}
			adminStaticPath := consts.GetAdminPath() + "/static"
			// GoFrame exits when AddStaticPath receives a missing directory.
			// Single-binary deployments only have the embedded assets.
			for _, dir := range []string{"resource/public/static_new", "resource/public/static"} {
				if info, err := os.Stat(dir); err == nil && info.IsDir() {
					s.AddStaticPath("/static", dir)
					s.AddStaticPath(adminStaticPath, dir)
				}
			}
			registerStatic("/static", "/static/")
			registerStatic(adminStaticPath, adminStaticPath+"/")

			// ---- 数据库结构已完整嵌入 install.sql，无需启动时迁移 ----

			// ---- 启动热更新管理器 ----
			huMgr := service.GetHotUpdateManager()
			huMgr.SetServer(s)
			if err := huMgr.Start(); err != nil {
				g.Log().Warningf(ctx, "[Bootstrap] Hot update manager failed to start: %v", err)
			}

			fmt.Printf("========================================\n")
			fmt.Printf("  MacCMS Go Server Starting\n")
			fmt.Printf("========================================\n")
			fmt.Printf("  Port: %d\n", port)
			fmt.Printf("  后台访问路径前缀: %s\n", strings.TrimPrefix(consts.GetAdminPath(), "/"))
			fmt.Printf("  后台地址示例: https://域名/%s\n", strings.TrimPrefix(consts.GetAdminPath(), "/"))
			fmt.Printf("  Go Version: %s\n", runtime.Version())
			fmt.Printf("  Hot Update: enabled (%s)\n", huMgr.GetStatus().WatcherStatus)
			fmt.Printf("  Watch TCP: same port (multiplexed)\n")
			fmt.Printf("========================================\n")

			// With SO_REUSEADDR on the listener the new process can bind to the
			// port immediately even while the old process is still listening,
			// so we no longer need the 15s port-release wait loop.

			controller.StartTimmingScheduler()

			s.Run()
			return nil
		},
	}
)

// createReusableListener creates a TCP listener with SO_REUSEADDR enabled so
// two processes can bind to the same port simultaneously (used for zero-
// downtime hot-updates). On Unix we also set SO_REUSEPORT for load-aware
// distribution; on Windows only SO_REUSEADDR is required.
func createReusableListener(address string) (net.Listener, error) {
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			err := c.Control(func(fd uintptr) {
				sockErr = setSockOpt(fd)
			})
			if err != nil {
				return err
			}
			return sockErr
		},
	}
	return lc.Listen(context.Background(), "tcp", address)
}

func init() {
	cfg := config.GetInstance()
	i18nInst := i18n.GetInstance()
	// Restore the saved language so that menus and UI strings are translated
	// correctly after a server restart or hot-update.
	if cfg.App.Lang != "" {
		i18nInst.SetLang(cfg.App.Lang)
	}
}
