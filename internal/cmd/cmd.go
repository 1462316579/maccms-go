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

			// Change working directory to project root (where go.mod is)
			if exe, err := os.Executable(); err == nil {
				exeDir := filepath.Dir(exe)
				os.Chdir(exeDir)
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
				g.Log().Warning(ctx, "[Migration] skipped: no config.json or install.lock found; run installer first")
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
			_ = s.SetListener(ln)

			s.SetDumpRouterMap(false)
			s.SetServerRoot(".")

			// 请求指标只走内存计数器，监控 cron 负责每分钟落库。
			s.Use(middleware.MonitorMetricsMiddleware)

			s.Group("/", func(group *ghttp.RouterGroup) {
				// Only CORS middleware - handleIndex writes HTML (install page) or redirects,
				// MiddlewareHandlerResponse would wrap HTML responses as JSON.
				group.Middleware(middleware.CorsMiddleware)

				group.Bind(
					handleIndex,
				)

				// Hot-update readiness probe. It reports the real PID so the old
				// process cannot satisfy the new process's health check by itself.
				group.GET("/__maccms_ready", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{
						"pid":     os.Getpid(),
						"version": consts.AppVersion,
					})
				})

				// Monitor cron endpoint is protected by a rotatable token instead of
				// an admin session, so crontab can call it without login.
				group.GET("/monitor/cron", func(r *ghttp.Request) {
					controller.NewMonitorController().Cron(r)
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
				group.GET("/debug/rendered", func(r *ghttp.Request) {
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

			s.Group("/install", func(group *ghttp.RouterGroup) {
				// Install pages render HTML templates directly, so no response
				// wrapper middleware. CSRF protects the state-changing steps.
				group.Middleware(middleware.CorsMiddleware)
				group.Middleware(middleware.CSRFMiddleware)

				// All steps handled by Index method via ?step= parameter
				group.ALL("/", func(r *ghttp.Request) {
					ctrl := controller.NewInstallController()
					ctrl.Index(r)
				})
				group.ALL("/index", func(r *ghttp.Request) {
					ctrl := controller.NewInstallController()
					ctrl.Index(r)
				})
			})

			// Captcha route group: no MiddlewareHandlerResponse because it returns PNG binary,
			// not JSON. Placed before /admin group so it takes precedence.
			s.Group(consts.AdminPath, func(group *ghttp.RouterGroup) {
				group.Middleware(middleware.CorsMiddleware)
				group.Middleware(middleware.CSRFMiddleware)
				group.GET("/verify", func(r *ghttp.Request) {
					ctrl := controller.NewCaptchaController()
					ctrl.Index(r)
				})
				group.GET("/debug/captcha", func(r *ghttp.Request) {
					if !debugEndpointAllowed(r) {
						denyDebugEndpoint(r)
						return
					}
					code := r.Session.MustGet("captcha_code").String()
					r.Response.WriteJson(g.Map{"captcha": code})
				})
				group.GET("/debug/template", func(r *ghttp.Request) {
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
				group.GET("/debug/config", func(r *ghttp.Request) {
					if !debugEndpointAllowed(r) {
						denyDebugEndpoint(r)
						return
					}
					cfg := controller.LoadMaccmsConfigForDebug()
					r.Response.WriteJson(cfg)
				})
				group.GET("/debug/i18n", func(r *ghttp.Request) {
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
				group.GET("/debug/menus", func(r *ghttp.Request) {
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

			s.Group(consts.AdminPath, func(group *ghttp.RouterGroup) {
				group.Middleware(middleware.CorsMiddleware)
				group.Middleware(middleware.CSRFMiddleware)

				// Redirect /admin and /admin/ to the dashboard.
				// AuthMiddleware on /admin/index/index will redirect to login if needed.
				group.ALL("/", func(r *ghttp.Request) {
					r.Response.RedirectTo(consts.AdminPath + "/index/index")
				})

				group.GET("/index/login", func(r *ghttp.Request) {
					// If not installed, redirect to install page
					if !utils.IsInstalled() {
						r.Session.RemoveAll()
						r.Response.RedirectTo("/install")
						return
					}
					// If already logged in, redirect to dashboard
					session := r.Session
					if session.MustGet("admin_id") != nil {
						r.Response.RedirectTo(consts.AdminPath + "/index/index")
						return
					}
					ctrl := controller.NewAdminController()
					ctrl.Login(r)
				})

				group.POST("/index/login", func(r *ghttp.Request) {
					ctrl := controller.NewAdminController()
					ctrl.Login(r)
				})

				group.GET("/index/logout", func(r *ghttp.Request) {
					ctrl := controller.NewAdminController()
					ctrl.Logout(r)
				})

				// Cache clearing is registered below inside the authenticated admin group.

				group.Group("", func(adminGroup *ghttp.RouterGroup) {
					adminGroup.Middleware(middleware.AuthMiddleware)

					adminGroup.GET("/index/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Index(r)
					})

					adminGroup.GET("/index/clear", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ClearCache(r)
					})

					adminGroup.GET("/index/welcome", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Welcome(r)
					})

					adminGroup.GET("/index/quickmenu", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Quickmenu(r)
					})
					adminGroup.POST("/index/quickmenu", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Quickmenu(r)
					})

					adminGroup.GET("/index/botlog", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.BotLog(r)
					})
					adminGroup.GET("/index/rangeDateDailyVisit", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.RangeDateDailyVisit(r)
					})
					adminGroup.GET("/index/get_system_status", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.SystemStatus(r)
					})

					adminGroup.POST("/index/iframe", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Iframe(r)
					})

					adminGroup.POST("/index/select", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Select(r)
					})
					adminGroup.GET("/index/select", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Select(r)
					})

					adminGroup.GET("/checkcache", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.CheckCache(r)
					})

					adminGroup.GET("/system/config", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.SystemConfig(r)
					})

					adminGroup.POST("/system/config", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.SystemConfig(r)
					})

					adminGroup.POST("/system/configlang", func(r *ghttp.Request) {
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
					adminGroup.GET("/system/configemail", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigEmail(r)
					})
					adminGroup.POST("/system/configemail", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigEmail(r)
					})
					adminGroup.POST("/system/test_email", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.TestEmail(r)
					})

					// API configuration (开放API接口)
					adminGroup.GET("/system/configapi", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigApi(r)
					})
					adminGroup.POST("/system/configapi", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigApi(r)
					})

					// Interface configuration (站外入库接口)
					adminGroup.GET("/system/configinterface", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigInterface(r)
					})
					adminGroup.POST("/system/configinterface", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigInterface(r)
					})

					// Collect configuration (采集参数配置)
					adminGroup.GET("/system/configcollect", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigCollect(r)
					})
					adminGroup.POST("/system/configcollect", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigCollect(r)
					})

					// SMS configuration (短信发送配置)
					adminGroup.GET("/system/configsms", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigSms(r)
					})
					adminGroup.POST("/system/configsms", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigSms(r)
					})
					adminGroup.POST("/system/test_sms", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.TestSms(r)
					})

					// 会员参数配置
					adminGroup.GET("/system/configuser", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigUser(r)
					})
					adminGroup.POST("/system/configuser", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigUser(r)
					})

					// 支付参数配置
					adminGroup.GET("/system/configpay", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigPay(r)
					})
					adminGroup.POST("/system/configpay", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigPay(r)
					})

					// 访问风控日志
					adminGroup.GET("/system/configuseraccess", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigUserAccess(r)
					})
					adminGroup.POST("/system/configuseraccess", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigUserAccess(r)
					})
					adminGroup.GET("/visit/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Visit(r)
					})
					adminGroup.POST("/visit/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Visit(r)
					})
					adminGroup.POST("/visit/del", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Visit(r)
					})

					// 资源、链接与播放
					adminGroup.POST("/system/configplay", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigPlay(r)
					})
					adminGroup.POST("/system/configurl", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigUrl(r)
					})

					// AI 搜索配置
					adminGroup.GET("/system/configaisearch", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAiSearch(r)
					})
					adminGroup.POST("/system/configaisearch", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAiSearch(r)
					})

					// Meilisearch 配置
					adminGroup.GET("/meilisearch/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Meilisearch(r)
					})
					adminGroup.POST("/meilisearch/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Meilisearch(r)
					})
					adminGroup.GET("/meilisearch/status", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.MeilisearchStatus(r)
					})
					adminGroup.POST("/meilisearch/selfcheck", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.MeilisearchSelfcheck(r)
					})
					adminGroup.POST("/meilisearch/setup", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.MeilisearchSetup(r)
					})
					adminGroup.POST("/meilisearch/sync", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.MeilisearchSync(r)
					})

					// 后台助手配置
					adminGroup.GET("/system/configassistant", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAssistant(r)
					})
					adminGroup.POST("/system/configassistant", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAssistant(r)
					})
					adminGroup.POST("/assistant/chat", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.AssistantChat(r)
					})

					// 主题AI
					adminGroup.GET("/system/configthemeai", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigThemeAi(r)
					})
					adminGroup.POST("/system/configthemeai", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigThemeAi(r)
					})

					// AI 内容
					adminGroup.GET("/system/configaicontent", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAiContent(r)
					})
					adminGroup.POST("/system/configaicontent", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigAiContent(r)
					})

					// 对接与账号
					adminGroup.GET("/system/configconnect", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigConnect(r)
					})
					adminGroup.POST("/system/configconnect", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigConnect(r)
					})

					// Web推送配置
					adminGroup.GET("/system/configpush", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigPush(r)
					})
					adminGroup.POST("/system/configpush", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ConfigPush(r)
					})

					// 调度任务
					adminGroup.GET("/timming/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Timming(r)
					})
					adminGroup.POST("/timming/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Timming(r)
					})
					adminGroup.POST("/timming/info", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Timming(r)
					})
					adminGroup.POST("/timming/del", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Timming(r)
					})
					adminGroup.POST("/timming/field", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Timming(r)
					})

					// 站群管理
					adminGroup.GET("/domain/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Domain(r)
					})
					adminGroup.POST("/domain/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.Domain(r)
					})
					adminGroup.POST("/domain/del", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.DomainDel(r)
					})
					adminGroup.GET("/domain/export", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.DomainExport(r)
					})
					adminGroup.POST("/domain/import", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.DomainImport(r)
					})

					// API 文档
					adminGroup.GET("/apidoc/index", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ApiDoc(r)
					})
					adminGroup.GET("/apidoc/openapi", func(r *ghttp.Request) {
						ctrl := controller.NewAdminController()
						ctrl.ApiDocOpenapi(r)
					})

					adminGroup.GET("/api/stats", func(r *ghttp.Request) {
						ctrl := controller.NewApiController()
						ctrl.Stats(r)
					})

					adminGroup.GET("/api/recent", func(r *ghttp.Request) {
						ctrl := controller.NewApiController()
						ctrl.Recent(r)
					})

					adminGroup.GET("/vod/data", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Index(r)
					})

					adminGroup.GET("/vod/info", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Info(r)
					})

					adminGroup.POST("/vod/save", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Save(r)
					})

					adminGroup.POST("/vod/del", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Del(r)
					})

					adminGroup.ALL("/vod/field", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Field(r)
					})

					adminGroup.GET("/vod/batch_page", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.BatchPage(r)
					})
					adminGroup.POST("/vod/batch", func(r *ghttp.Request) {
						ctrl := controller.NewVodController()
						ctrl.Batch(r)
					})

					// 服务器组(vodserver) - 配置存储在 maccms_config.json
					adminGroup.GET("/vodserver/index", func(r *ghttp.Request) {
						ctrl := controller.NewVodServerController()
						ctrl.Index(r)
					})
					adminGroup.GET("/vodserver/info", func(r *ghttp.Request) {
						ctrl := controller.NewVodServerController()
						ctrl.Info(r)
					})
					adminGroup.POST("/vodserver/info", func(r *ghttp.Request) {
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
					adminGroup.GET("/voddowner/index", func(r *ghttp.Request) {
						ctrl := controller.NewVodDownerController()
						ctrl.Index(r)
					})
					adminGroup.GET("/voddowner/info", func(r *ghttp.Request) {
						ctrl := controller.NewVodDownerController()
						ctrl.Info(r)
					})
					adminGroup.POST("/voddowner/info", func(r *ghttp.Request) {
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
					adminGroup.GET("/drama/data", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Index(r)
					})

					adminGroup.GET("/drama/info", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Info(r)
					})

					adminGroup.POST("/drama/save", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Save(r)
					})

					adminGroup.POST("/drama/del", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Del(r)
					})

					adminGroup.POST("/drama/field", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Field(r)
					})

					adminGroup.POST("/drama/batch", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Batch(r)
					})

					adminGroup.POST("/drama/audit", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.Audit(r)
					})

					adminGroup.GET("/drama/selectStatus", func(r *ghttp.Request) {
						ctrl := controller.NewDramaController()
						ctrl.SelectStatus(r)
					})

					adminGroup.GET("/art/data", func(r *ghttp.Request) {
						ctrl := controller.NewArtController()
						ctrl.Index(r)
					})

					adminGroup.GET("/art/info", func(r *ghttp.Request) {
						ctrl := controller.NewArtController()
						ctrl.Info(r)
					})

					adminGroup.POST("/art/save", func(r *ghttp.Request) {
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

					adminGroup.GET("/art/batch", func(r *ghttp.Request) {
						ctrl := controller.NewArtController()
						ctrl.BatchPage(r)
					})
					adminGroup.POST("/art/batch", func(r *ghttp.Request) {
						ctrl := controller.NewArtController()
						ctrl.Batch(r)
					})
					adminGroup.GET("/art/batch_page", func(r *ghttp.Request) {
						ctrl := controller.NewArtController()
						ctrl.BatchPage(r)
					})

					// 网址(website) - type_mid=11
					adminGroup.ALL("/website/data", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Index(r)
					})
					adminGroup.ALL("/website/info", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Info(r)
					})
					adminGroup.ALL("/website/save", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Save(r)
					})
					adminGroup.ALL("/website/del", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Del(r)
					})
					adminGroup.ALL("/website/field", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Field(r)
					})
					adminGroup.GET("/website/batch", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.BatchPage(r)
					})
					adminGroup.POST("/website/batch", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
						ctrl.Batch(r)
					})
					adminGroup.GET("/website/batch_page", func(r *ghttp.Request) {
						ctrl := controller.NewWebsiteController()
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
					adminGroup.GET("/manga/batch", func(r *ghttp.Request) {
						ctrl := controller.NewMangaController()
						ctrl.BatchPage(r)
					})
					adminGroup.POST("/manga/batch", func(r *ghttp.Request) {
						ctrl := controller.NewMangaController()
						ctrl.Batch(r)
					})
					adminGroup.GET("/manga/batch_page", func(r *ghttp.Request) {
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

					adminGroup.GET("/type/index", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Index(r)
					})

					adminGroup.GET("/type/info", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Info(r)
					})

					adminGroup.POST("/type/save", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Save(r)
					})

					adminGroup.ALL("/type/del", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Del(r)
					})

					adminGroup.POST("/type/field", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Field(r)
					})

					adminGroup.POST("/type/batch", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Batch(r)
					})

					adminGroup.POST("/type/move", func(r *ghttp.Request) {
						ctrl := controller.NewTypeController()
						ctrl.Move(r)
					})

					adminGroup.GET("/vodauditrule/index", func(r *ghttp.Request) {
						ctrl := controller.NewVodAuditRuleController()
						ctrl.Index(r)
					})

					adminGroup.GET("/vodauditrule/info", func(r *ghttp.Request) {
						ctrl := controller.NewVodAuditRuleController()
						ctrl.Info(r)
					})

					adminGroup.POST("/vodauditrule/save", func(r *ghttp.Request) {
						ctrl := controller.NewVodAuditRuleController()
						ctrl.Save(r)
					})

					adminGroup.POST("/vodauditrule/del", func(r *ghttp.Request) {
						ctrl := controller.NewVodAuditRuleController()
						ctrl.Del(r)
					})

					adminGroup.POST("/vodauditrule/field", func(r *ghttp.Request) {
						ctrl := controller.NewVodAuditRuleController()
						ctrl.Field(r)
					})

					// ===== 基础模块 =====
					// 专题管理
					adminGroup.GET("/topic/index", func(r *ghttp.Request) { controller.NewTopicController().Data(r) })
					adminGroup.POST("/topic/data", func(r *ghttp.Request) { controller.NewTopicController().Data(r) })
					adminGroup.GET("/topic/info", func(r *ghttp.Request) { controller.NewTopicController().Info(r) })
					adminGroup.POST("/topic/save", func(r *ghttp.Request) { controller.NewTopicController().Save(r) })
					adminGroup.POST("/topic/del", func(r *ghttp.Request) { controller.NewTopicController().Del(r) })
					adminGroup.POST("/topic/field", func(r *ghttp.Request) { controller.NewTopicController().Field(r) })

					// 友链管理
					adminGroup.GET("/link/index", func(r *ghttp.Request) { controller.NewLinkController().Index(r) })
					adminGroup.GET("/link/info", func(r *ghttp.Request) { controller.NewLinkController().Info(r) })
					adminGroup.POST("/link/save", func(r *ghttp.Request) { controller.NewLinkController().Save(r) })
					adminGroup.POST("/link/del", func(r *ghttp.Request) { controller.NewLinkController().Del(r) })
					adminGroup.POST("/link/batch", func(r *ghttp.Request) { controller.NewLinkController().Batch(r) })

					// 留言管理
					adminGroup.GET("/gbook/index", func(r *ghttp.Request) { controller.NewGbookController().Data(r) })
					adminGroup.POST("/gbook/data", func(r *ghttp.Request) { controller.NewGbookController().Data(r) })
					adminGroup.GET("/gbook/info", func(r *ghttp.Request) { controller.NewGbookController().Info(r) })
					adminGroup.POST("/gbook/save", func(r *ghttp.Request) { controller.NewGbookController().Save(r) })
					adminGroup.POST("/gbook/del", func(r *ghttp.Request) { controller.NewGbookController().Del(r) })
					adminGroup.POST("/gbook/field", func(r *ghttp.Request) { controller.NewGbookController().Field(r) })

					// 评论管理
					adminGroup.GET("/comment/index", func(r *ghttp.Request) { controller.NewCommentController().Data(r) })
					adminGroup.POST("/comment/data", func(r *ghttp.Request) { controller.NewCommentController().Data(r) })
					adminGroup.GET("/comment/info", func(r *ghttp.Request) { controller.NewCommentController().Info(r) })
					adminGroup.POST("/comment/save", func(r *ghttp.Request) { controller.NewCommentController().Save(r) })
					adminGroup.POST("/comment/del", func(r *ghttp.Request) { controller.NewCommentController().Del(r) })
					adminGroup.POST("/comment/field", func(r *ghttp.Request) { controller.NewCommentController().Field(r) })
					adminGroup.GET("/comment/blacklist", func(r *ghttp.Request) { controller.NewCommentController().Blacklist(r) })
					adminGroup.POST("/comment/blacklist", func(r *ghttp.Request) { controller.NewCommentController().Blacklist(r) })
					adminGroup.GET("/comment/blacklist_ip", func(r *ghttp.Request) { controller.NewCommentController().BlacklistIp(r) })
					adminGroup.POST("/comment/blacklist_ip", func(r *ghttp.Request) { controller.NewCommentController().BlacklistIp(r) })

					// 聊天室管理
					adminGroup.GET("/chatroom/index", func(r *ghttp.Request) { controller.NewChatroomController().Data(r) })
					adminGroup.POST("/chatroom/data", func(r *ghttp.Request) { controller.NewChatroomController().Data(r) })
					adminGroup.POST("/chatroom/del", func(r *ghttp.Request) { controller.NewChatroomController().Del(r) })
					adminGroup.POST("/chatroom/field", func(r *ghttp.Request) { controller.NewChatroomController().Field(r) })

					// 弹幕管理
					adminGroup.GET("/danmaku/index", func(r *ghttp.Request) { controller.NewDanmakuController().Data(r) })
					adminGroup.POST("/danmaku/data", func(r *ghttp.Request) { controller.NewDanmakuController().Data(r) })
					adminGroup.POST("/danmaku/del", func(r *ghttp.Request) { controller.NewDanmakuController().Del(r) })
					adminGroup.POST("/danmaku/field", func(r *ghttp.Request) { controller.NewDanmakuController().Field(r) })

					// 任务管理
					adminGroup.GET("/task/index", func(r *ghttp.Request) { controller.NewTaskController().Data(r) })
					adminGroup.POST("/task/data", func(r *ghttp.Request) { controller.NewTaskController().Data(r) })
					adminGroup.GET("/task/info", func(r *ghttp.Request) { controller.NewTaskController().Info(r) })
					adminGroup.POST("/task/save", func(r *ghttp.Request) { controller.NewTaskController().Save(r) })
					adminGroup.POST("/task/del", func(r *ghttp.Request) { controller.NewTaskController().Del(r) })
					adminGroup.POST("/task/field", func(r *ghttp.Request) { controller.NewTaskController().Field(r) })
					adminGroup.GET("/task/log", func(r *ghttp.Request) { controller.NewTaskController().Log(r) })
					adminGroup.POST("/task/log_del", func(r *ghttp.Request) { controller.NewTaskController().LogDel(r) })

					// 签到里程碑
					adminGroup.GET("/sign_milestone/index", func(r *ghttp.Request) { controller.NewSignMilestoneController().Data(r) })
					adminGroup.POST("/sign_milestone/data", func(r *ghttp.Request) { controller.NewSignMilestoneController().Data(r) })
					adminGroup.GET("/sign_milestone/info", func(r *ghttp.Request) { controller.NewSignMilestoneController().Info(r) })
					adminGroup.POST("/sign_milestone/save", func(r *ghttp.Request) { controller.NewSignMilestoneController().Save(r) })
					adminGroup.POST("/sign_milestone/del", func(r *ghttp.Request) { controller.NewSignMilestoneController().Del(r) })
					adminGroup.POST("/sign_milestone/field", func(r *ghttp.Request) { controller.NewSignMilestoneController().Field(r) })

					// 附件管理
					adminGroup.GET("/annex/index", func(r *ghttp.Request) { controller.NewAnnexController().Data(r) })
					adminGroup.POST("/annex/data", func(r *ghttp.Request) { controller.NewAnnexController().Data(r) })
					adminGroup.GET("/annex/file", func(r *ghttp.Request) { controller.NewAnnexController().File(r) })
					adminGroup.GET("/annex/info", func(r *ghttp.Request) { controller.NewAnnexController().Info(r) })
					adminGroup.POST("/annex/del", func(r *ghttp.Request) { controller.NewAnnexController().Del(r) })
					adminGroup.GET("/annex/check", func(r *ghttp.Request) { controller.NewAnnexController().Check(r) })
					adminGroup.GET("/annex/init", func(r *ghttp.Request) { controller.NewAnnexController().Init(r) })

					adminGroup.GET("/user/data", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.Index(r)
					})

					adminGroup.GET("/user/info", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.Info(r)
					})

					adminGroup.POST("/user/save", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.Save(r)
					})

					adminGroup.POST("/user/del", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.Del(r)
					})

					adminGroup.POST("/user/field", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.Field(r)
					})

					adminGroup.POST("/user/generateInviteCode", func(r *ghttp.Request) {
						ctrl := controller.NewUserController()
						ctrl.GenerateInviteCode(r)
					})

					// Go 后台账号来自授权 PHP，本地管理员管理入口已移除。

					// Group management routes
					adminGroup.GET("/group/index", func(r *ghttp.Request) {
						controller.NewGroupController().Index(r)
					})
					adminGroup.ALL("/group/info", func(r *ghttp.Request) {
						controller.NewGroupController().Info(r)
					})
					adminGroup.POST("/group/save", func(r *ghttp.Request) {
						cfg := config.GetInstance()
						db, err := service.GetDB()
						if err != nil || db == nil {
							r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
							return
						}
						tableName := cfg.Database.Prefix + "group"
						id := r.Get("group_id").Int()
						data := g.Map{
							"group_name":         r.Get("group_name").String(),
							"group_points_day":   r.Get("group_points_day").Int(),
							"group_points_week":  r.Get("group_points_week").Int(),
							"group_points_month": r.Get("group_points_month").Int(),
							"group_points_year":  r.Get("group_points_year").Int(),
							"group_status":       r.Get("group_status").Int(),
							"group_type":         r.Get("group_type[]").Strings(),
							"group_popedom":      r.Get("group_popedom").Map(),
						}
						// Serialize group_type[] array to comma-separated string
						typeIDs := r.Get("group_type[]").Strings()
						data["group_type"] = strings.Join(typeIDs, ",")
						// Serialize group_popedom to JSON
						popedomMap := r.GetMap()
						popedom := g.Map{}
						for k, v := range popedomMap {
							if strings.HasPrefix(k, "group_popedom[") {
								popedom[k] = v
							}
						}
						if len(popedom) > 0 {
							if jsonBytes, err := json.Marshal(popedom); err == nil {
								data["group_popedom"] = string(jsonBytes)
							}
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

					adminGroup.POST("/group/del", func(r *ghttp.Request) {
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

					adminGroup.POST("/group/field", func(r *ghttp.Request) {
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
					adminGroup.GET("/card/index", func(r *ghttp.Request) { controller.NewCardController().Index(r) })
					adminGroup.GET("/card/export", func(r *ghttp.Request) { controller.NewCardController().Index(r) })
					adminGroup.ALL("/card/info", func(r *ghttp.Request) { controller.NewCardController().Info(r) })
					adminGroup.POST("/card/del", func(r *ghttp.Request) { controller.NewCardController().Del(r) })

					// 会员订单 Order
					adminGroup.GET("/order/index", func(r *ghttp.Request) { controller.NewOrderController().Index(r) })
					adminGroup.POST("/order/del", func(r *ghttp.Request) { controller.NewOrderController().Del(r) })

					// 积分日志 Plog
					adminGroup.GET("/plog/index", func(r *ghttp.Request) { controller.NewPlogController().Index(r) })
					adminGroup.POST("/plog/del", func(r *ghttp.Request) { controller.NewPlogController().Del(r) })

					// 访问日志 Ulog
					adminGroup.GET("/ulog/index", func(r *ghttp.Request) { controller.NewUlogController().Index(r) })
					adminGroup.POST("/ulog/del", func(r *ghttp.Request) { controller.NewUlogController().Del(r) })

					// 访问风控日志 UserAccessLog
					adminGroup.GET("/user_access_log/index", func(r *ghttp.Request) { controller.NewUserAccessLogController().Index(r) })
					adminGroup.POST("/user_access_log/del", func(r *ghttp.Request) { controller.NewUserAccessLogController().Del(r) })

					// 提现记录 Cash
					adminGroup.GET("/cash/index", func(r *ghttp.Request) { controller.NewCashController().Index(r) })
					adminGroup.POST("/cash/del", func(r *ghttp.Request) { controller.NewCashController().Del(r) })
					adminGroup.POST("/cash/audit", func(r *ghttp.Request) { controller.NewCashController().Audit(r) })

					// 消息中心 Notify
					adminGroup.GET("/notify/index", func(r *ghttp.Request) { controller.NewNotifyController().Index(r) })
					adminGroup.GET("/notify/info", func(r *ghttp.Request) { controller.NewNotifyController().Info(r) })
					adminGroup.POST("/notify/broadcast", func(r *ghttp.Request) { controller.NewNotifyController().Broadcast(r) })
					adminGroup.POST("/notify/del", func(r *ghttp.Request) { controller.NewNotifyController().Del(r) })

					// 操作审计 Adminaudit
					adminGroup.GET("/adminaudit/index", func(r *ghttp.Request) { controller.NewAdminauditController().Index(r) })
					adminGroup.GET("/adminaudit/info", func(r *ghttp.Request) { controller.NewAdminauditController().Info(r) })

					// 优惠券 Coupon
					adminGroup.GET("/coupon/index", func(r *ghttp.Request) { controller.NewCouponController().Index(r) })
					adminGroup.ALL("/coupon/info", func(r *ghttp.Request) { controller.NewCouponController().Info(r) })
					adminGroup.POST("/coupon/save", func(r *ghttp.Request) { controller.NewCouponController().Info(r) })
					adminGroup.POST("/coupon/del", func(r *ghttp.Request) { controller.NewCouponController().Del(r) })
					adminGroup.POST("/coupon/field", func(r *ghttp.Request) { controller.NewCouponController().Field(r) })

					// 秒杀 Seckill
					adminGroup.GET("/seckill/index", func(r *ghttp.Request) { controller.NewSeckillController().Index(r) })
					adminGroup.ALL("/seckill/info", func(r *ghttp.Request) { controller.NewSeckillController().Info(r) })
					adminGroup.POST("/seckill/save", func(r *ghttp.Request) { controller.NewSeckillController().Info(r) })
					adminGroup.POST("/seckill/del", func(r *ghttp.Request) { controller.NewSeckillController().Del(r) })
					adminGroup.POST("/seckill/field", func(r *ghttp.Request) { controller.NewSeckillController().Field(r) })

					// 积分商城 MallGoods
					adminGroup.GET("/mall_goods/index", func(r *ghttp.Request) { controller.NewMallGoodsController().Index(r) })
					adminGroup.ALL("/mall_goods/info", func(r *ghttp.Request) { controller.NewMallGoodsController().Info(r) })
					adminGroup.POST("/mall_goods/save", func(r *ghttp.Request) { controller.NewMallGoodsController().Info(r) })
					adminGroup.POST("/mall_goods/del", func(r *ghttp.Request) { controller.NewMallGoodsController().Del(r) })
					adminGroup.POST("/mall_goods/field", func(r *ghttp.Request) { controller.NewMallGoodsController().Field(r) })

					// AI标注 AiAnnotation
					adminGroup.GET("/ai_annotation/index", func(r *ghttp.Request) { controller.NewAiAnnotationController().Index(r) })
					adminGroup.POST("/ai_annotation/generate", func(r *ghttp.Request) { controller.NewAiAnnotationController().Generate(r) })
					adminGroup.POST("/ai_annotation/adopt", func(r *ghttp.Request) { controller.NewAiAnnotationController().Adopt(r) })
					adminGroup.POST("/ai_annotation/reject", func(r *ghttp.Request) { controller.NewAiAnnotationController().Reject(r) })

					// 内容质量 ContentQuality
					adminGroup.GET("/content_quality/index", func(r *ghttp.Request) { controller.NewContentQualityController().Index(r) })
					adminGroup.POST("/content_quality/markRecommend", func(r *ghttp.Request) { controller.NewContentQualityController().MarkRecommend(r) })

					// 运营统计 Analytics
					adminGroup.GET("/analytics/index", func(r *ghttp.Request) { controller.NewAnalyticsController().Index(r) })

					// 数据库管理 Database
					adminGroup.GET("/database/index", func(r *ghttp.Request) { controller.NewDatabaseController().Index(r) })
					adminGroup.ALL("/database/export", func(r *ghttp.Request) { controller.NewDatabaseController().Export(r) })
					adminGroup.ALL("/database/import", func(r *ghttp.Request) { controller.NewDatabaseController().Import(r) })
					adminGroup.POST("/database/optimize", func(r *ghttp.Request) { controller.NewDatabaseController().Optimize(r) })
					adminGroup.POST("/database/repair", func(r *ghttp.Request) { controller.NewDatabaseController().Repair(r) })
					adminGroup.POST("/database/del", func(r *ghttp.Request) { controller.NewDatabaseController().Del(r) })
					adminGroup.GET("/database/columns", func(r *ghttp.Request) { controller.NewDatabaseController().Columns(r) })
					adminGroup.ALL("/database/sql", func(r *ghttp.Request) { controller.NewDatabaseController().Sql(r) })
					adminGroup.ALL("/database/rep", func(r *ghttp.Request) { controller.NewDatabaseController().Rep(r) })
					adminGroup.POST("/database/uploadstorage", func(r *ghttp.Request) { controller.NewDatabaseController().UploadStorage(r) })

					// 数据批量替换 DataReplace
					adminGroup.GET("/data_replace/index", func(r *ghttp.Request) { controller.NewDataReplaceController().Index(r) })
					adminGroup.GET("/data_replace/getFields", func(r *ghttp.Request) { controller.NewDataReplaceController().GetFields(r) })
					adminGroup.POST("/data_replace/doReplace", func(r *ghttp.Request) { controller.NewDataReplaceController().DoReplace(r) })

					// URL推送 Urlsend
					adminGroup.ALL("/urlsend/index", func(r *ghttp.Request) { controller.NewUrlsendController().Index(r) })
					adminGroup.GET("/urlsend/data", func(r *ghttp.Request) { controller.NewUrlsendController().Data(r) })
					adminGroup.POST("/urlsend/push", func(r *ghttp.Request) { controller.NewUrlsendController().Push(r) })

					// 安全检测 Safety
					adminGroup.GET("/safety/checkup", func(r *ghttp.Request) { controller.NewSafetyController().Checkup(r) })
					adminGroup.POST("/safety/fix", func(r *ghttp.Request) { controller.NewSafetyController().Fix(r) })
					adminGroup.ALL("/safety/file", func(r *ghttp.Request) { controller.NewSafetyController().File(r) })
					adminGroup.ALL("/safety/data", func(r *ghttp.Request) { controller.NewSafetyController().Data(r) })

					// 静态化生成 Make
					adminGroup.ALL("/make/opt", func(r *ghttp.Request) { controller.NewMakeController().Opt(r) })
					adminGroup.ALL("/make/make", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })
					adminGroup.ALL("/make/index", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })
					adminGroup.ALL("/make/map", func(r *ghttp.Request) { controller.NewMakeController().Make(r) })

					// 采集日志 ResourceCheck
					adminGroup.GET("/resource_check/index", func(r *ghttp.Request) { controller.NewResourceCheckController().Index(r) })
					adminGroup.POST("/resource_check/enable", func(r *ghttp.Request) { controller.NewResourceCheckController().Enable(r) })
					adminGroup.POST("/resource_check/disable", func(r *ghttp.Request) { controller.NewResourceCheckController().Disable(r) })

					// 自定义规则 Cj
					adminGroup.GET("/cj/index", func(r *ghttp.Request) { controller.NewCjController().Index(r) })
					adminGroup.ALL("/cj/info", func(r *ghttp.Request) { controller.NewCjController().Info(r) })
					adminGroup.POST("/cj/del", func(r *ghttp.Request) { controller.NewCjController().Del(r) })
					adminGroup.GET("/cj/export", func(r *ghttp.Request) { controller.NewCjController().Export(r) })
					adminGroup.ALL("/cj/col_url", func(r *ghttp.Request) { controller.NewCjController().ColUrl(r) })
					adminGroup.ALL("/cj/col_content", func(r *ghttp.Request) { controller.NewCjController().ColContent(r) })

					// 资源中心 ResourceHub
					adminGroup.GET("/resource_hub/index", func(r *ghttp.Request) { controller.NewResourceHubController().Index(r) })
					adminGroup.GET("/resource_hub/check", func(r *ghttp.Request) { controller.NewResourceHubController().Check(r) })
					adminGroup.POST("/resource_hub/addToCollect", func(r *ghttp.Request) { controller.NewResourceHubController().AddToCollect(r) })
					adminGroup.POST("/resource_hub/addCustomSite", func(r *ghttp.Request) { controller.NewResourceHubController().AddCustomSite(r) })
					adminGroup.POST("/resource_hub/delCustomSite", func(r *ghttp.Request) { controller.NewResourceHubController().DelCustomSite(r) })
					adminGroup.GET("/resource_hub/getTypes", func(r *ghttp.Request) { controller.NewResourceHubController().GetTypes(r) })
					adminGroup.POST("/resource_hub/multi_collect", func(r *ghttp.Request) { controller.NewResourceHubController().MultiCollect(r) })
					adminGroup.POST("/resource_hub/poster", func(r *ghttp.Request) { controller.NewResourceHubController().Poster(r) })

					// 监控告警 Monitor
					adminGroup.GET("/monitor/index", func(r *ghttp.Request) { controller.NewMonitorController().Index(r) })
					adminGroup.GET("/monitor/realtime", func(r *ghttp.Request) { controller.NewMonitorController().Realtime(r) })
					adminGroup.GET("/monitor/setting", func(r *ghttp.Request) { controller.NewMonitorController().Setting(r) })
					adminGroup.POST("/monitor/setting_save", func(r *ghttp.Request) { controller.NewMonitorController().SettingSave(r) })
					adminGroup.POST("/monitor/cron_token_reset", func(r *ghttp.Request) { controller.NewMonitorController().CronTokenReset(r) })
					adminGroup.GET("/monitor/series", func(r *ghttp.Request) { controller.NewMonitorController().Series(r) })
					adminGroup.GET("/monitor/live", func(r *ghttp.Request) { controller.NewMonitorController().Live(r) })
					adminGroup.GET("/monitor/rule", func(r *ghttp.Request) { controller.NewMonitorController().Rule(r) })
					adminGroup.GET("/monitor/rule_info", func(r *ghttp.Request) { controller.NewMonitorController().RuleInfo(r) })
					adminGroup.POST("/monitor/rule_save", func(r *ghttp.Request) { controller.NewMonitorController().RuleSave(r) })
					adminGroup.POST("/monitor/rule_del", func(r *ghttp.Request) { controller.NewMonitorController().RuleDel(r) })
					adminGroup.POST("/monitor/rule_field", func(r *ghttp.Request) { controller.NewMonitorController().RuleField(r) })
					adminGroup.POST("/monitor/rule_enable_recommended", func(r *ghttp.Request) { controller.NewMonitorController().RuleEnableRecommended(r) })
					adminGroup.POST("/monitor/rule_test", func(r *ghttp.Request) { controller.NewMonitorController().RuleTest(r) })
					adminGroup.GET("/monitor/event", func(r *ghttp.Request) { controller.NewMonitorController().Event(r) })
					adminGroup.POST("/monitor/event_ack", func(r *ghttp.Request) { controller.NewMonitorController().EventAck(r) })
					adminGroup.GET("/monitor/access", func(r *ghttp.Request) { controller.NewMonitorController().Access(r) })
					adminGroup.POST("/monitor/access_ban", func(r *ghttp.Request) { controller.NewMonitorController().AccessBan(r) })
					adminGroup.POST("/monitor/access_unban", func(r *ghttp.Request) { controller.NewMonitorController().AccessUnban(r) })

					// 模板管理 Template
					adminGroup.GET("/template/index", func(r *ghttp.Request) { controller.NewTemplateController().Index(r) })
					adminGroup.GET("/template/ads", func(r *ghttp.Request) { controller.NewTemplateController().Ads(r) })
					adminGroup.ALL("/template/info", func(r *ghttp.Request) { controller.NewTemplateController().Info(r) })
					adminGroup.POST("/template/del", func(r *ghttp.Request) { controller.NewTemplateController().Del(r) })
					adminGroup.GET("/template/wizard", func(r *ghttp.Request) { controller.NewTemplateController().Wizard(r) })

					// 主题配置 TplConfig
					adminGroup.ALL("/tpl_config/theme", func(r *ghttp.Request) { controller.NewTplConfigController().Theme(r) })

					// 模板市场 TemplateMarket
					adminGroup.GET("/template_market/index", func(r *ghttp.Request) { controller.NewTemplateMarketController().Index(r) })
					adminGroup.POST("/template_market/activate", func(r *ghttp.Request) { controller.NewTemplateMarketController().Activate(r) })
					adminGroup.POST("/template_market/refresh", func(r *ghttp.Request) { controller.NewTemplateMarketController().Refresh(r) })
					adminGroup.POST("/template_market/install", func(r *ghttp.Request) { controller.NewTemplateMarketController().Install(r) })

					// AI 主题生成 ThemeGen
					adminGroup.GET("/theme_gen/index", func(r *ghttp.Request) { controller.NewThemeGenController().Index(r) })

					// 主题设计 ThemeDesign
					adminGroup.GET("/theme_design/design", func(r *ghttp.Request) { controller.NewThemeDesignController().Design(r) })
					adminGroup.GET("/theme_design/load", func(r *ghttp.Request) { controller.NewThemeDesignController().Load(r) })
					adminGroup.POST("/theme_design/save_step", func(r *ghttp.Request) { controller.NewThemeDesignController().SaveStep(r) })
					adminGroup.POST("/theme_design/publish", func(r *ghttp.Request) { controller.NewThemeDesignController().Publish(r) })
					adminGroup.GET("/theme_design/history", func(r *ghttp.Request) { controller.NewThemeDesignController().History(r) })
					adminGroup.POST("/theme_design/rollback", func(r *ghttp.Request) { controller.NewThemeDesignController().Rollback(r) })
					adminGroup.GET("/theme_design/preview", func(r *ghttp.Request) { controller.NewThemeDesignController().Preview(r) })
					adminGroup.POST("/theme_design/upload", func(r *ghttp.Request) { controller.NewThemeDesignController().Upload(r) })
					adminGroup.POST("/theme_design/activate_site_theme", func(r *ghttp.Request) { controller.NewThemeDesignController().ActivateSiteTheme(r) })
					adminGroup.POST("/theme_design/generate", func(r *ghttp.Request) { controller.NewThemeDesignController().Generate(r) })
					adminGroup.POST("/theme_design/detect", func(r *ghttp.Request) { controller.NewThemeDesignController().Detect(r) })
					adminGroup.POST("/theme_design/generate_apply", func(r *ghttp.Request) { controller.NewThemeDesignController().GenerateApply(r) })
					adminGroup.POST("/theme_design/gen_image", func(r *ghttp.Request) { controller.NewThemeDesignController().GenImage(r) })

					// API 文档：Swagger UI 页面
					adminGroup.GET("/api_doc/index", func(r *ghttp.Request) {
						controller.RenderAdminTpl(r, "admin/apidoc/index.html", g.Map{
							"title":    "API 文档",
							"api_base": "/api/index",
						})
					})

					// API 文档：OpenAPI 3.0 JSON 规范
					adminGroup.GET("/api_doc/openapi", func(r *ghttp.Request) {
						r.Response.WriteJson(controller.BuildOpenAPISpec())
					})

					// Collect controller: custom interface management and testing.
					// These must be registered BEFORE the catch-all /*action route,
					// otherwise /collect/test would try to render admin/collect/test.html.
					collectCtrl := controller.NewCollectController()
					adminGroup.GET("/collect/index", func(r *ghttp.Request) {
						collectCtrl.Index(r)
					})
					adminGroup.GET("/collect/info", func(r *ghttp.Request) {
						collectCtrl.Info(r)
					})
					adminGroup.POST("/collect/save", func(r *ghttp.Request) {
						collectCtrl.Save(r)
					})
					adminGroup.POST("/collect/del", func(r *ghttp.Request) {
						collectCtrl.Del(r)
					})
					adminGroup.POST("/collect/test", func(r *ghttp.Request) {
						collectCtrl.Test(r)
					})
					adminGroup.POST("/collect/clearbind", func(r *ghttp.Request) {
						collectCtrl.ClearBind(r)
					})
					adminGroup.POST("/collect/bind", func(r *ghttp.Request) {
						collectCtrl.Bind(r)
					})
					adminGroup.GET("/collect/load", func(r *ghttp.Request) {
						collectCtrl.Load(r)
					})
					adminGroup.GET("/collect/api", func(r *ghttp.Request) {
						collectCtrl.Api(r)
					})

					// VodPlayer controller routes
					vodPlayerCtrl := controller.NewVodPlayerController()
					adminGroup.GET("/vodplayer/index", func(r *ghttp.Request) {
						vodPlayerCtrl.Index(r)
					})
					adminGroup.GET("/vodplayer/info", func(r *ghttp.Request) {
						vodPlayerCtrl.Info(r)
					})
					adminGroup.POST("/vodplayer/save", func(r *ghttp.Request) {
						vodPlayerCtrl.Save(r)
					})
					adminGroup.ALL("/vodplayer/del", func(r *ghttp.Request) {
						vodPlayerCtrl.Del(r)
					})
					adminGroup.POST("/vodplayer/field", func(r *ghttp.Request) {
						vodPlayerCtrl.Field(r)
					})

					// DramaPlayer controller routes (shares video player code with a separate config key)
					dramaPlayerCtrl := controller.NewDramaPlayerController()
					adminGroup.GET("/dramaplayer/index", func(r *ghttp.Request) {
						dramaPlayerCtrl.Index(r)
					})
					adminGroup.GET("/dramaplayer/info", func(r *ghttp.Request) {
						dramaPlayerCtrl.Info(r)
					})
					adminGroup.POST("/dramaplayer/save", func(r *ghttp.Request) {
						dramaPlayerCtrl.Save(r)
					})
					adminGroup.ALL("/dramaplayer/del", func(r *ghttp.Request) {
						dramaPlayerCtrl.Del(r)
					})
					adminGroup.POST("/dramaplayer/field", func(r *ghttp.Request) {
						dramaPlayerCtrl.Field(r)
					})

					// MangaSource (漫画源) routes
					mangaSourceCtrl := controller.NewMangaSourceController()
					adminGroup.GET("/mangasource/index", func(r *ghttp.Request) {
						mangaSourceCtrl.Index(r)
					})
					adminGroup.GET("/mangasource/info", func(r *ghttp.Request) {
						mangaSourceCtrl.Info(r)
					})
					adminGroup.POST("/mangasource/save", func(r *ghttp.Request) {
						mangaSourceCtrl.Save(r)
					})
					adminGroup.POST("/mangasource/del", func(r *ghttp.Request) {
						mangaSourceCtrl.Del(r)
					})
					adminGroup.POST("/mangasource/field", func(r *ghttp.Request) {
						mangaSourceCtrl.Field(r)
					})
					adminGroup.GET("/mangasource/test", func(r *ghttp.Request) {
						mangaSourceCtrl.Test(r)
					})
					adminGroup.GET("/mangasource/collect", func(r *ghttp.Request) {
						mangaSourceCtrl.Collect(r)
					})

					// ArtSource (小说源) routes
					artSourceCtrl := controller.NewArtSourceController()
					adminGroup.GET("/artsource/index", func(r *ghttp.Request) {
						artSourceCtrl.Index(r)
					})
					adminGroup.GET("/artsource/info", func(r *ghttp.Request) {
						artSourceCtrl.Info(r)
					})
					adminGroup.POST("/artsource/save", func(r *ghttp.Request) {
						artSourceCtrl.Save(r)
					})
					adminGroup.POST("/artsource/del", func(r *ghttp.Request) {
						artSourceCtrl.Del(r)
					})
					adminGroup.POST("/artsource/field", func(r *ghttp.Request) {
						artSourceCtrl.Field(r)
					})
					adminGroup.GET("/artsource/test", func(r *ghttp.Request) {
						artSourceCtrl.Test(r)
					})
					adminGroup.GET("/artsource/collect", func(r *ghttp.Request) {
						artSourceCtrl.Collect(r)
					})

					// Addon (插件管理) routes — 对齐 PHP Addon 控制器
					addonCtrl := controller.NewAddonController()
					adminGroup.GET("/addon/index", func(r *ghttp.Request) {
						addonCtrl.Index(r)
					})
					adminGroup.GET("/addon/add", func(r *ghttp.Request) {
						addonCtrl.Add(r)
					})
					adminGroup.GET("/addon/downloaded", func(r *ghttp.Request) {
						addonCtrl.Downloaded(r)
					})
					adminGroup.GET("/addon/cloudCatalog", func(r *ghttp.Request) {
						addonCtrl.CloudCatalog(r)
					})
					adminGroup.POST("/addon/cloudRefresh", func(r *ghttp.Request) {
						addonCtrl.CloudRefresh(r)
					})
					adminGroup.POST("/addon/cloudInstall", func(r *ghttp.Request) {
						addonCtrl.CloudInstall(r)
					})
					adminGroup.POST("/addon/local", func(r *ghttp.Request) {
						addonCtrl.Local(r)
					})
					adminGroup.POST("/addon/uninstall", func(r *ghttp.Request) {
						addonCtrl.Uninstall(r)
					})
					adminGroup.POST("/addon/state", func(r *ghttp.Request) {
						addonCtrl.State(r)
					})
					adminGroup.GET("/addon/config", func(r *ghttp.Request) {
						addonCtrl.Config(r)
					})
					adminGroup.POST("/addon/config", func(r *ghttp.Request) {
						addonCtrl.Config(r)
					})

					// ==== idsapp（APP管理）路由 ====
					// 注册在 catch-all 之前，确保 idsapp 控制器方法优先匹配。
					idsappCtrl := controller.NewIdsappController()
					// 视图页面
					adminGroup.GET("/idsapp/view_app_build_form", func(r *ghttp.Request) { idsappCtrl.ViewAppBuildForm(r) })
					adminGroup.GET("/idsapp/view_version", func(r *ghttp.Request) { idsappCtrl.ViewVersion(r) })
					adminGroup.GET("/idsapp/view_version_form", func(r *ghttp.Request) { idsappCtrl.ViewVersionForm(r) })
					adminGroup.GET("/idsapp/view_system_form", func(r *ghttp.Request) { idsappCtrl.ViewSystemForm(r) })
					adminGroup.GET("/idsapp/view_player_parse", func(r *ghttp.Request) { idsappCtrl.ViewPlayerParse(r) })
					adminGroup.GET("/idsapp/view_advert_config_form", func(r *ghttp.Request) { idsappCtrl.ViewAdvertConfigForm(r) })
					adminGroup.GET("/idsapp/view_advert_list_banner", func(r *ghttp.Request) { idsappCtrl.ViewAdvertListBanner(r) })
					adminGroup.GET("/idsapp/view_notice_list", func(r *ghttp.Request) { idsappCtrl.ViewNoticeList(r) })
					adminGroup.GET("/idsapp/view_notice_form", func(r *ghttp.Request) { idsappCtrl.ViewNoticeForm(r) })
					adminGroup.GET("/idsapp/view_notice_sort", func(r *ghttp.Request) { idsappCtrl.ViewNoticeSort(r) })
					adminGroup.GET("/idsapp/view_notice_top", func(r *ghttp.Request) { idsappCtrl.ViewNoticeTop(r) })
					adminGroup.GET("/idsapp/view_danmu_list", func(r *ghttp.Request) { idsappCtrl.ViewDanmuList(r) })
					adminGroup.GET("/idsapp/view_piece_list", func(r *ghttp.Request) { idsappCtrl.ViewPieceList(r) })
					adminGroup.GET("/idsapp/view_feedback_list", func(r *ghttp.Request) { idsappCtrl.ViewFeedbackList(r) })
					adminGroup.GET("/idsapp/view_update_list", func(r *ghttp.Request) { idsappCtrl.ViewUpdateList(r) })
					adminGroup.GET("/idsapp/view_user_list", func(r *ghttp.Request) { idsappCtrl.ViewUserList(r) })
					adminGroup.GET("/idsapp/view_comment_list", func(r *ghttp.Request) { idsappCtrl.ViewCommentList(r) })
					adminGroup.GET("/idsapp/view_watch_room_list", func(r *ghttp.Request) { idsappCtrl.ViewWatchRoomList(r) })
					adminGroup.GET("/idsapp/view_watch_room_list_json", func(r *ghttp.Request) { idsappCtrl.ViewWatchRoomListJson(r) })
					adminGroup.POST("/idsapp/watch_room_delete", func(r *ghttp.Request) { idsappCtrl.WatchRoomDelete(r) })
					adminGroup.POST("/idsapp/watch_room_status", func(r *ghttp.Request) { idsappCtrl.WatchRoomStatus(r) })
					adminGroup.GET("/idsapp/view_advert_form", func(r *ghttp.Request) { idsappCtrl.ViewAdvertForm(r) })
					adminGroup.GET("/idsapp/view_advert_form_sort", func(r *ghttp.Request) { idsappCtrl.ViewAdvertFormSort(r) })
					adminGroup.GET("/idsapp/view_advert_list_start", func(r *ghttp.Request) { idsappCtrl.ViewAdvertListStart(r) })
					adminGroup.GET("/idsapp/view_advert_third", func(r *ghttp.Request) { idsappCtrl.ViewAdvertThird(r) })
					adminGroup.GET("/idsapp/view_feedback_form", func(r *ghttp.Request) { idsappCtrl.ViewFeedbackForm(r) })
					adminGroup.GET("/idsapp/view_piece_form", func(r *ghttp.Request) { idsappCtrl.ViewPieceForm(r) })
					adminGroup.GET("/idsapp/view_player_parse_form", func(r *ghttp.Request) { idsappCtrl.ViewPlayerParseForm(r) })
					adminGroup.GET("/idsapp/view_rank_form", func(r *ghttp.Request) { idsappCtrl.ViewRankForm(r) })
					adminGroup.GET("/idsapp/view_reg_form", func(r *ghttp.Request) { idsappCtrl.ViewRegForm(r) })
					adminGroup.GET("/idsapp/view_secret_form", func(r *ghttp.Request) { idsappCtrl.ViewSecretForm(r) })
					adminGroup.GET("/idsapp/view_share_form", func(r *ghttp.Request) { idsappCtrl.ViewShareForm(r) })
					adminGroup.GET("/idsapp/view_vip_points_form", func(r *ghttp.Request) { idsappCtrl.ViewVipPointsForm(r) })
					adminGroup.GET("/idsapp/view_navbar_form", func(r *ghttp.Request) { idsappCtrl.ViewNavbarForm(r) })
					// JSON 数据接口
					adminGroup.GET("/idsapp/view_version_list_json", func(r *ghttp.Request) { idsappCtrl.ViewVersionListJson(r) })
					adminGroup.GET("/idsapp/view_notice_list_json", func(r *ghttp.Request) { idsappCtrl.ViewNoticeListJson(r) })
					adminGroup.GET("/idsapp/view_advert_list_json", func(r *ghttp.Request) { idsappCtrl.ViewAdvertListJson(r) })
					adminGroup.GET("/idsapp/view_danmu_list_json", func(r *ghttp.Request) { idsappCtrl.ViewDanmuListJson(r) })
					adminGroup.GET("/idsapp/view_piece_list_json", func(r *ghttp.Request) { idsappCtrl.ViewPieceListJson(r) })
					adminGroup.GET("/idsapp/view_feedback_list_json", func(r *ghttp.Request) { idsappCtrl.ViewFeedbackListJson(r) })
					adminGroup.GET("/idsapp/view_update_list_json", func(r *ghttp.Request) { idsappCtrl.ViewUpdateListJson(r) })
					adminGroup.GET("/idsapp/view_user_list_json", func(r *ghttp.Request) { idsappCtrl.ViewUserListJson(r) })
					adminGroup.GET("/idsapp/view_comment_list_json", func(r *ghttp.Request) { idsappCtrl.ViewCommentListJson(r) })
					adminGroup.GET("/idsapp/view_player_parse_list_json", func(r *ghttp.Request) { idsappCtrl.ViewPlayerParseListJson(r) })
					// 保存方法
					adminGroup.POST("/idsapp/save_system_form", func(r *ghttp.Request) { idsappCtrl.SaveSystemForm(r) })
					adminGroup.POST("/idsapp/save_advert_config_form", func(r *ghttp.Request) { idsappCtrl.SaveAdvertConfigForm(r) })
					adminGroup.POST("/idsapp/save_app_build_form", func(r *ghttp.Request) { idsappCtrl.SaveAppBuildForm(r) })
					adminGroup.POST("/idsapp/save_version_form", func(r *ghttp.Request) { idsappCtrl.SaveVersionForm(r) })
					adminGroup.POST("/idsapp/save_notice_form", func(r *ghttp.Request) { idsappCtrl.SaveNoticeForm(r) })
					adminGroup.POST("/idsapp/save_advert_third_form", func(r *ghttp.Request) { idsappCtrl.SaveAdvertThirdForm(r) })
					adminGroup.POST("/idsapp/save_rank_form", func(r *ghttp.Request) { idsappCtrl.SaveRankForm(r) })
					adminGroup.POST("/idsapp/save_reg_form", func(r *ghttp.Request) { idsappCtrl.SaveRegForm(r) })
					adminGroup.POST("/idsapp/save_secret_form", func(r *ghttp.Request) { idsappCtrl.SaveSecretForm(r) })
					adminGroup.POST("/idsapp/save_share_form", func(r *ghttp.Request) { idsappCtrl.SaveShareForm(r) })
					adminGroup.POST("/idsapp/save_vip_points_form", func(r *ghttp.Request) { idsappCtrl.SaveVipPointsForm(r) })
					adminGroup.POST("/idsapp/save_navbar_form", func(r *ghttp.Request) { idsappCtrl.SaveNavbarForm(r) })
					// 删除/状态操作
					adminGroup.POST("/idsapp/version_form_delete", func(r *ghttp.Request) { idsappCtrl.VersionFormDelete(r) })
					adminGroup.POST("/idsapp/notice_form_delete", func(r *ghttp.Request) { idsappCtrl.NoticeFormDelete(r) })
					adminGroup.POST("/idsapp/notice_form_status_disable", func(r *ghttp.Request) { idsappCtrl.NoticeFormStatusDisable(r) })
					adminGroup.POST("/idsapp/notice_form_status_enable", func(r *ghttp.Request) { idsappCtrl.NoticeFormStatusEnable(r) })
					adminGroup.POST("/idsapp/danmu_form_delete", func(r *ghttp.Request) { idsappCtrl.DanmuFormDelete(r) })
					adminGroup.POST("/idsapp/danmu_form_status", func(r *ghttp.Request) { idsappCtrl.DanmuFormStatus(r) })
					adminGroup.POST("/idsapp/update_form_delete", func(r *ghttp.Request) { idsappCtrl.UpdateFormDelete(r) })
					// 广告管理
					adminGroup.POST("/idsapp/advert_form_save", func(r *ghttp.Request) { idsappCtrl.AdvertFormSave(r) })
					adminGroup.POST("/idsapp/advert_form_save_sort", func(r *ghttp.Request) { idsappCtrl.AdvertFormSaveSort(r) })
					adminGroup.POST("/idsapp/advert_form_delete", func(r *ghttp.Request) { idsappCtrl.AdvertFormDelete(r) })
					adminGroup.POST("/idsapp/advert_form_status_enable", func(r *ghttp.Request) { idsappCtrl.AdvertFormStatusEnable(r) })
					adminGroup.POST("/idsapp/advert_form_status_disable", func(r *ghttp.Request) { idsappCtrl.AdvertFormStatusDisable(r) })
					// 公告排序/置顶
					adminGroup.POST("/idsapp/notice_form_save_sort", func(r *ghttp.Request) { idsappCtrl.NoticeFormSaveSort(r) })
					adminGroup.POST("/idsapp/notice_form_save_top", func(r *ghttp.Request) { idsappCtrl.NoticeFormSaveTop(r) })
					// 评论/用户管理
					adminGroup.POST("/idsapp/comment_form_delete", func(r *ghttp.Request) { idsappCtrl.CommentFormDelete(r) })
					adminGroup.POST("/idsapp/comment_form_status_enable", func(r *ghttp.Request) { idsappCtrl.CommentFormStatusEnable(r) })
					adminGroup.POST("/idsapp/comment_form_status_disable", func(r *ghttp.Request) { idsappCtrl.CommentFormStatusDisable(r) })
					adminGroup.POST("/idsapp/user_form_delete", func(r *ghttp.Request) { idsappCtrl.UserFormDelete(r) })
					adminGroup.POST("/idsapp/user_form_status_enable", func(r *ghttp.Request) { idsappCtrl.UserFormStatusEnable(r) })
					adminGroup.POST("/idsapp/user_form_status_disable", func(r *ghttp.Request) { idsappCtrl.UserFormStatusDisable(r) })
					// 找片/反馈
					adminGroup.POST("/idsapp/piece_form_save", func(r *ghttp.Request) { idsappCtrl.PieceFormSave(r) })
					adminGroup.POST("/idsapp/piece_form_delete", func(r *ghttp.Request) { idsappCtrl.PieceFormDelete(r) })
					adminGroup.POST("/idsapp/feedback_form_save", func(r *ghttp.Request) { idsappCtrl.FeedbackFormSave(r) })
					adminGroup.POST("/idsapp/feedback_form_delete", func(r *ghttp.Request) { idsappCtrl.FeedbackFormDelete(r) })
					// 解析规则
					adminGroup.POST("/idsapp/player_parse_form_save", func(r *ghttp.Request) { idsappCtrl.PlayerParseFormSave(r) })
					adminGroup.POST("/idsapp/player_parse_form_delete", func(r *ghttp.Request) { idsappCtrl.PlayerParseFormDelete(r) })
					adminGroup.POST("/idsapp/player_parse_form_status", func(r *ghttp.Request) { idsappCtrl.PlayerParseFormStatus(r) })
					// 通用上传（广告图、分享图、欢迎页背景图等）
					adminGroup.POST("/idsapp/upload", func(r *ghttp.Request) { idsappCtrl.Upload(r) })
					// 自定义菜单
					adminGroup.GET("/idsapp/view_custom_menu_list", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuList(r) })
					adminGroup.GET("/idsapp/view_custom_menu_list_json", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuListJson(r) })
					adminGroup.GET("/idsapp/view_custom_menu_form", func(r *ghttp.Request) { idsappCtrl.ViewCustomMenuForm(r) })
					adminGroup.POST("/idsapp/save_custom_menu_form", func(r *ghttp.Request) { idsappCtrl.SaveCustomMenuForm(r) })
					adminGroup.POST("/idsapp/custom_menu_delete", func(r *ghttp.Request) { idsappCtrl.CustomMenuDelete(r) })
					adminGroup.POST("/idsapp/custom_menu_status", func(r *ghttp.Request) { idsappCtrl.CustomMenuStatus(r) })
					// 更新检查
					adminGroup.GET("/idsapp/checkUpdate", func(r *ghttp.Request) { idsappCtrl.CheckUpdate(r) })
					adminGroup.GET("/idsapp/update", func(r *ghttp.Request) { idsappCtrl.Update(r) })

					// Catch-all route for admin pages - renders original MacCMS templates
					adminGroup.ALL("/*action", func(r *ghttp.Request) {
						path := r.URL.Path
						path = strings.TrimPrefix(path, consts.AdminPath+"/")
						// Filter out empty segments (e.g. from double slashes)
						var parts []string
						for _, p := range strings.Split(path, "/") {
							if p != "" {
								parts = append(parts, p)
							}
						}
						if len(parts) >= 2 {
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
								r.Response.RedirectTo(consts.AdminPath + "/make/opt")
								return
							}

							// resource_hub/collect doesn't exist in PHP; redirect to collect management
							if ctrlDir == "resource_hub" && tplAction == "collect" {
								r.Response.RedirectTo(consts.AdminPath + "/collect/index")
								return
							}

							// database/index: PHP renders export or import based on group param;
							// redirect to export (default) when no group specified
							if ctrlDir == "database" && tplAction == "index" {
								group := r.Get("group").String()
								if group == "import" {
									r.Response.RedirectTo(consts.AdminPath + "/database/import")
								} else {
									r.Response.RedirectTo(consts.AdminPath + "/database/export")
								}
								return
							}

							// safety/index: PHP Safety::index() is empty; redirect to checkup
							if ctrlDir == "safety" && tplAction == "index" {
								r.Response.RedirectTo(consts.AdminPath + "/safety/checkup")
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

							// Monitor controller: provide default heartbeat data to avoid nil index errors
							if ctrlDir == "monitor" {
								if _, ok := tplData["heartbeat"]; !ok {
									tplData["heartbeat"] = g.Map{
										"alive": "0",
										"last":  "0",
										"age":   "0",
									}
								}
								if _, ok := tplData["cron_url"]; !ok {
									tplData["cron_url"] = ""
								}
								// Provide default cfg for setting page (all string values for template compatibility)
								if _, ok := tplData["cfg"]; !ok {
									tplData["cfg"] = g.Map{
										"enabled":               "0",
										"req_metrics_enabled":   "0",
										"req_sample_rate":       "10",
										"slow_ms":               "500",
										"retain_min_days":       "3",
										"retain_hour_days":      "30",
										"disk_mounts":           "",
										"heartbeat_url":         "",
										"access_track_enabled":  "0",
										"access_cc_threshold":   "120",
										"access_err4_threshold": "20",
										"access_track_max_ip":   "500",
										"ban_whitelist":         "",
										"notify_user_ids":       "",
										"alert_emails":          "",
										"webhook_url":           "",
										"webhook_secret":        "",
										"webhook_allow_private": "0",
										"telegram_token":        "",
										"telegram_chat_id":      "",
										"dingtalk_token":        "",
										"dingtalk_secret":       "",
										"wecom_key":             "",
										"serverchan_key":        "",
										"notify_budget_hour":    "60",
									}
								}
								// Provide defaults for event page
								if _, ok := tplData["firing"]; !ok {
									tplData["firing"] = 0
								}
								if _, ok := tplData["status"]; !ok {
									tplData["status"] = 0
								}
								if _, ok := tplData["list"]; !ok {
									tplData["list"] = []interface{}{}
								}
								if _, ok := tplData["total"]; !ok {
									tplData["total"] = 0
								}
								if _, ok := tplData["limit"]; !ok {
									tplData["limit"] = 20
								}
								if _, ok := tplData["page"]; !ok {
									tplData["page"] = 1
								}
							}

							controller.RenderAdminTpl(r, tplPath, tplData)
							return
						}
						// len(parts) < 2: redirect /admin and /admin/ to dashboard
						r.Response.RedirectTo(consts.AdminPath + "/index/index")
					})
				})
			})

			s.Group(consts.ApiPath, func(group *ghttp.RouterGroup) {
				group.Middleware(ghttp.MiddlewareHandlerResponse)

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
				group.ALL("/comment/submit", func(r *ghttp.Request) { controller.NewApiController().ApiCommentSubmit(r) })
				group.ALL("/comment/report", func(r *ghttp.Request) { controller.NewApiController().ApiCommentReport(r) })
				group.ALL("/comment/digg", func(r *ghttp.Request) { controller.NewApiController().ApiCommentDigg(r) })

				// ---- Gbook routes (api.php/gbook/*) ----
				group.ALL("/gbook/get_list", func(r *ghttp.Request) { controller.NewApiController().ApiGbookGetList(r) })
				group.ALL("/gbook/submit", func(r *ghttp.Request) { controller.NewApiController().ApiGbookSubmit(r) })
				group.ALL("/gbook/report", func(r *ghttp.Request) { controller.NewApiController().ApiGbookReport(r) })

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
				group.GET("/v1/banners", appApi.GetBanners)
				group.GET("/v1/hotvedios", appApi.GetHotvedios)
				group.GET("/v1/top_day", appApi.GetTopDay)
				group.GET("/v1/caicai", appApi.GetCaicai)

				// Search
				group.GET("/v1/search", appApi.Search)

				// Categories
				group.GET("/v1/types", appApi.GetTypes)
				group.GET("/v1/classify", appApi.GetClassify)

				// Video detail - supports /v1/videos/{id} via catch or query param
				group.GET("/v1/videos", appApi.GetVideoDetail)
				group.GET("/v1/videos/{id}", appApi.GetVideoDetail)

				// Comments
				group.GET("/v1/comment/getComments", appApi.GetComments)
				group.POST("/v1/comment/addComment", appApi.AddComment)
				group.POST("/v1/comment/likeComment", appApi.LikeComment)
				group.POST("/v1/comment/deleteComment", appApi.DeleteComment)

				// Task center
				group.GET("/v1/task/list", appApi.GetTaskCenter)
				group.POST("/v1/task/sign", appApi.DailySign)
				group.POST("/v1/task/claim", appApi.ClaimTask)
				group.POST("/v1/task/claim_milestone", appApi.ClaimMilestone)
				group.POST("/v1/task/report", appApi.ReportTaskProgress)

				// Scores
				group.GET("/v1/score/average", appApi.GetScoreAverage)
				group.GET("/v1/score/details", appApi.GetScoreDetails)
				group.GET("/v1/score/list", appApi.GetScoreReviews)
				group.POST("/v1/score/add", appApi.AddScore)
				group.POST("/v1/score/like", appApi.LikeScoreReview)
				group.POST("/v1/score/report", appApi.ReportScoreReview)

				// User
				group.GET("/v1/user/register_config", appApi.GetRegisterConfig)
				group.POST("/v1/user/send_code", appApi.SendRegisterCode)
				group.POST("/v1/user/register", appApi.Register)
				group.POST("/v1/user/profile", appApi.UpdateProfile)
				group.POST("/v1/user/avatar", appApi.UploadAvatar)
				group.GET("/v1/user/history", appApi.GetHistory)
				group.POST("/v1/user/history", appApi.AddHistory)
				group.DELETE("/v1/user/history/{id}", appApi.DeleteHistoryItem)
				group.DELETE("/v1/user/history/all", appApi.DeleteAllHistory)
				group.GET("/v1/user/favorites", appApi.GetFavorites)
				group.POST("/v1/user/favorites", appApi.AddFavorite)
				group.DELETE("/v1/user/favorites/{id}", appApi.RemoveFavorite)
				group.GET("/v1/user/isliked", appApi.IsLiked)
				group.POST("/v1/user/like", appApi.LikeVideo)
				group.GET("/v1/user/isfavorite", appApi.IsFavorite)
				group.POST("/v1/user/watching", appApi.GetWatchingCount)
				group.GET("/v1/user/messages", appApi.GetUserMessages)
				group.GET("/v1/user/feedback", appApi.GetUserFeedback)

				// Schedule & danmaku
				group.GET("/v1/schedule", appApi.GetSchedule)
				group.GET("/v1/user/danmaku", appApi.GetDanmaku)
				group.POST("/v1/user/danmaku", appApi.SendDanmaku)

				// Feedback
				group.POST("/v1/feedback", appApi.SendFeedback)
				group.POST("/v1/request_update", appApi.RequestUpdate)
				group.POST("/v1/user_find", appApi.SubmitUserFind)

				// Extended APIs
				group.GET("/v1/xp_lv", appApi.GetXpLv)
				group.GET("/v1/vod_extends", appApi.GetVodExtends)
				group.GET("/v1/vod_extend_list", appApi.GetVodExtendList)
				group.GET("/v1/check_update", appApi.CheckUpdate)
				group.GET("/v1/top", appApi.GetTop)

				// Extended utilities used by APP video player & image loading:
				//   /v1/image - image proxy (bypasses image host hotlink protection)
				//   /v1/parse - JSON parse endpoint (decodes PLAYER-CODE-base64(url)
				//               used by cycani/jciyuan crawlers, returns
				//               {code,msg,url} — this is what the player's
				//               "ps=1 JSON解析" configuration actually points to.
				group.GET("/v1/image", appApi.ImageProxy)
				group.GET("/v1/parse", appApi.ParseURL)

				// Module config API - returns enable/disable status for each module
				group.GET("/v1/module_config", appApi.GetModuleConfig)
				group.GET("/v1/disclaimer", appApi.GetDisclaimer)
				group.GET("/v1/custom_menus", appApi.GetCustomMenus)

				// Announcements and ad slot configuration (admin-configured).
				group.GET("/v1/notice/list", appApi.NoticeList)
				group.GET("/v1/notice/detail", appApi.NoticeDetail)
				group.GET("/v1/advert/config", appApi.AdvertConfig)

				// User login returns a signed token used by all user-scoped APIs.
				group.POST("/v1/user/login", appApi.Login)
				group.GET("/v1/user/info", appApi.GetUserInfo)
				group.GET("/v1/user/member", appApi.GetMemberInfo)

				// Content APIs for the non-video modules.
				group.GET("/v1/novel/list", appApi.NovelList)
				group.GET("/v1/novel/detail", appApi.NovelDetail)
				group.GET("/v1/novel/chapters", appApi.NovelChapters)
				group.GET("/v1/comic/list", appApi.ComicList)
				group.GET("/v1/comic/detail", appApi.ComicDetail)
				group.GET("/v1/comic/chapters", appApi.ComicChapters)
				group.GET("/v1/drama/list", appApi.DramaList)
				group.GET("/v1/drama/detail", appApi.DramaDetail)

				// Server binary update endpoints are only exposed under /admin/update/*
				// with AuthMiddleware. They must never be reachable from the public /api group.

				// ---- Watch room (一起看) API routes ----
				watchApi := controller.NewWatchRoomApiController()
				group.POST("/v1/watch/create", watchApi.CreateRoom)
				// 支付：仅返回配置状态、下单和订单查询，不返回密钥。
				payApi := controller.NewPaymentController()
				group.GET("/v1/payment/config", payApi.PaymentConfig)
				group.POST("/v1/payment/create", payApi.CreatePaymentOrder)
				group.POST("/v1/payment/gopay", payApi.GoPay)
				group.GET("/v1/payment/orders", payApi.PaymentOrders)
				group.GET("/v1/payment/order_status", payApi.PaymentOrderStatus)

				group.GET("/v1/watch/list", watchApi.RoomList)
				group.GET("/v1/watch/detail", watchApi.RoomDetail)
				group.POST("/v1/watch/join", watchApi.JoinRoom)
				group.POST("/v1/watch/close", watchApi.CloseRoom)
				group.GET("/v1/watch/ws", controller.HandleWatchRoomWS)
			})

			// ---- api.php 兼容路由 (支持 PHP 版本爬虫) ----
			s.Group("/api.php", func(group *ghttp.RouterGroup) {
				group.Middleware(ghttp.MiddlewareHandlerResponse)

				// Receive routes (站外入库)
				group.ALL("/receive/vod", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveVod(r) })
				group.ALL("/receive/art", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveArt(r) })
				group.ALL("/receive/actor", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveActor(r) })
				group.ALL("/receive/role", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveRole(r) })
				group.ALL("/receive/manga", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveManga(r) })
				group.ALL("/receive/website", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveWebsite(r) })
				group.ALL("/receive/drama", func(r *ghttp.Request) { controller.NewReceiveController().ReceiveDrama(r) })

				// Provide routes (采集)
				group.ALL("/provide/vod", func(r *ghttp.Request) { controller.NewApiController().ApiProvideVod(r) })
				group.ALL("/provide/art", func(r *ghttp.Request) { controller.NewApiController().ApiProvideArt(r) })
			})

			// Serve static files from embedded filesystem
			// This allows serving without extracting files to disk
			// Use custom handler for embedded static files
			s.Group("/static", func(group *ghttp.RouterGroup) {
				group.ALL("/*", func(r *ghttp.Request) {
					path := r.URL.Path
					// Remove /static/ prefix
					filePath := strings.TrimPrefix(path, "/static/")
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
			fmt.Printf("  Admin URL: http://localhost:%d%s/index/login\n", port, consts.AdminPath)
			fmt.Printf("  Install URL: http://localhost:%d/install\n", port)
			fmt.Printf("  API URL: http://localhost:%d%s/index\n", port, consts.ApiPath)
			fmt.Printf("  Go Version: %s\n", runtime.Version())
			fmt.Printf("  Hot Update: enabled (%s)\n", huMgr.GetStatus().WatcherStatus)
			fmt.Printf("========================================\n")

			// With SO_REUSEADDR on the listener the new process can bind to the
			// port immediately even while the old process is still listening,
			// so we no longer need the 15s port-release wait loop.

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

func handleIndex(r *ghttp.Request) {
	if !utils.IsInstalled() {
		// Show install page directly without redirecting to /install
		// URL remains domain/IP+port (per MacCMS requirement)
		ctrl := controller.NewInstallController()
		ctrl.Index(r)
		return
	}

	session := r.Session
	if session.MustGet("admin_id") == nil {
		r.Response.RedirectTo(consts.AdminPath + "/index/login")
		return
	}
	r.Response.RedirectTo(consts.AdminPath + "/index/index")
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
