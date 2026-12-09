package consts

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

const (
	AppName     = "MacCMS"
	AppVersion  = "1.0.0"
	DefaultPort = 9290

	InstallLockFile = "install.lock"
	ConfigFile      = "config.yaml"

	ApiPath = "/api"

	DefaultLang = "zh-cn"
)

var adminPath atomic.Value

func init() {
	adminPath.Store("/abcdef")
}

func GetAdminPath() string {
	return adminPath.Load().(string)
}

func SetAdminPath(path string) {
	path = strings.Trim(path, "/")
	if len(path) < 6 || len(path) > 8 || strings.Trim(path, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return
	}
	adminPath.Store("/" + path)
}

func parsePortValue(v interface{}) int {
	switch val := v.(type) {
	case float64:
		if p := int(val); p > 0 && p < 65536 {
			return p
		}
	case string:
		if p, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return 0
}

// GetAppPort returns the application port.
// Priority:
// 1. Command line arg --port=XXXX or -port=XXXX
// 2. Environment variables (PORT, APP_PORT, SERVER_PORT)
// 3. port.txt file
// 4. config.yaml / maccms_config.json (top-level port or app.port)
// 5. Default port 9290
func GetAppPort() int {
	// 1. Check command line args
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "--port=") {
			if p, err := strconv.Atoi(arg[7:]); err == nil && p > 0 && p < 65536 {
				return p
			}
		}
		if strings.HasPrefix(arg, "-port=") {
			if p, err := strconv.Atoi(arg[6:]); err == nil && p > 0 && p < 65536 {
				return p
			}
		}
	}

	// 2. Check environment variables
	envNames := []string{"PORT", "APP_PORT", "SERVER_PORT"}
	for _, envName := range envNames {
		if v := os.Getenv(envName); v != "" {
			if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
				return p
			}
		}
	}

	// 3. Check port.txt file
	if data, err := os.ReadFile("port.txt"); err == nil {
		content := strings.TrimSpace(string(data))
		if p, err := strconv.Atoi(content); err == nil && p > 0 && p < 65536 {
			return p
		}
	}

	// 4. Check config.yaml / maccms_config.json (top-level "port" or "app.port")
	for _, name := range []string{"config.yaml", "maccms_config.json"} {
		if data, err := os.ReadFile(name); err == nil {
			var cfg map[string]interface{}
			var unmarshalErr error
			if name == "config.yaml" {
				unmarshalErr = yaml.Unmarshal(data, &cfg)
			} else {
				unmarshalErr = json.Unmarshal(data, &cfg)
			}
			if unmarshalErr == nil {
				if p := parsePortValue(cfg["port"]); p > 0 {
					return p
				}
				if app, ok := cfg["app"].(map[string]interface{}); ok {
					if p := parsePortValue(app["port"]); p > 0 {
						return p
					}
				}
			}
		}
	}

	// 5. Default port
	return DefaultPort
}

// MenuItems 完全对齐原版 maccmsv10 application/admin/common/auth.php
// 菜单名称使用原版 lang() 翻译后的中文字符串
var MenuItems = []map[string]interface{}{
	{
		"name": "首页",
		"icon": "xe625",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "欢迎页面", "controller": "index", "action": "welcome"},
			{"show": 1, "name": "定时任务", "controller": "timming", "action": "index"},
			{"show": 0, "name": "--定时任务信息维护", "controller": "timming", "action": "info"},
			{"show": 0, "name": "--定时任务删除", "controller": "timming", "action": "del"},
			{"show": 0, "name": "--定时任务状态", "controller": "timming", "action": "field"},
			{"show": 0, "name": "--清理缓存", "controller": "index", "action": "clear"},
			{"show": 0, "name": "--锁屏解锁", "controller": "index", "action": "unlocked"},
			{"show": 0, "name": "--公共下拉选择框", "controller": "index", "action": "select"},
			{"show": 0, "name": "--文件上传", "controller": "upload", "action": "upload"},
		},
	},
	{
		"name": "系统",
		"icon": "xe62e",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "网站参数", "controller": "system", "action": "config"},
			{"show": 0, "name": "SEO参数配置", "controller": "system", "action": "configseo"},
			{"show": 1, "name": "会员互动", "controller": "system", "action": "configuser"},
			{"show": 0, "name": "评论留言配置", "controller": "system", "action": "configcomment"},
			{"show": 1, "name": "资源、链接与播放", "controller": "system", "action": "configupload"},
			{"show": 0, "name": "AI SEO配置", "controller": "system", "action": "configaiseo"},
			{"show": 0, "name": "AI 视频封面", "controller": "system", "action": "configaicover"},
			{"show": 1, "name": "AI 搜索配置", "controller": "system", "action": "configaisearch"},
			{"show": 0, "name": "--Meilisearch保存配置", "controller": "meilisearch", "action": "save"},
			{"show": 0, "name": "--Meilisearch健康状态", "controller": "meilisearch", "action": "status"},
			{"show": 0, "name": "--Meilisearch一键自检", "controller": "meilisearch", "action": "selfcheck"},
			{"show": 0, "name": "--Meilisearch全量同步", "controller": "meilisearch", "action": "sync"},
			{"show": 0, "name": "--Meilisearch一键初始化", "controller": "meilisearch", "action": "setup"},
			{"show": 1, "name": "Meilisearch配置", "controller": "meilisearch", "action": "index"},
			{"show": 1, "name": "后台助手配置", "controller": "system", "action": "configassistant"},
			{"show": 1, "name": "AI 标注设置", "controller": "system", "action": "configaicontent"},
			{"show": 0, "name": "URL地址配置", "controller": "system", "action": "configurl"},
			{"show": 0, "name": "播放器参数配置", "controller": "system", "action": "configplay"},
			{"show": 1, "name": "内容接入", "controller": "system", "action": "configcollect"},
			{"show": 0, "name": "站外入库配置", "controller": "system", "action": "configinterface"},
			{"show": 0, "name": "开放API配置", "controller": "system", "action": "configapi"},
			{"show": 1, "name": "对接与账号", "controller": "system", "action": "configconnect"},
			{"show": 1, "name": "支付配置", "controller": "system", "action": "configpay"},
			{"show": 0, "name": "微信对接配置", "controller": "system", "action": "configweixin"},
			{"show": 1, "name": "邮件与短信", "controller": "system", "action": "configemail"},
			{"show": 1, "name": "短信发送配置", "controller": "system", "action": "configsms"},
			{"show": 1, "name": "站群管理", "controller": "domain", "action": "index"},
			{"show": 0, "name": "--站群删除", "controller": "domain", "action": "del"},
			{"show": 0, "name": "--站群导出", "controller": "domain", "action": "export"},
			{"show": 0, "name": "--站群导入", "controller": "domain", "action": "import"},
		},
	},
	{
		"name": "基础",
		"icon": "xe64b",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "友链管理", "controller": "link", "action": "index"},
			{"show": 0, "name": "--友链信息维护", "controller": "link", "action": "info"},
			{"show": 0, "name": "--友链批量修改", "controller": "link", "action": "batch"},
			{"show": 0, "name": "--友链删除", "controller": "link", "action": "del"},
			{"show": 0, "name": "--友链状态", "controller": "link", "action": "field"},
			{"show": 1, "name": "留言管理", "controller": "gbook", "action": "data"},
			{"show": 1, "name": "公告管理", "controller": "notify", "action": "index"},
			{"show": 0, "name": "--公告详情", "controller": "notify", "action": "info"},
			{"show": 0, "name": "--删除公告", "controller": "notify", "action": "del"},
			{"show": 0, "name": "--发送公告", "controller": "notify", "action": "broadcast"},
			{"show": 0, "name": "--APP留言回复", "controller": "gbook", "action": "app_reply"},
			{"show": 0, "name": "--APP留言保存回复", "controller": "gbook", "action": "app_save_reply"},
			{"show": 0, "name": "--APP留言删除", "controller": "gbook", "action": "app_del"},
			{"show": 0, "name": "--留言信息维护", "controller": "gbook", "action": "info"},
			{"show": 0, "name": "--留言删除", "controller": "gbook", "action": "del"},
			{"show": 0, "name": "--留言状态", "controller": "gbook", "action": "field"},
			{"show": 1, "name": "评论管理", "controller": "comment", "action": "data"},
			{"show": 1, "name": "影评管理", "controller": "comment", "action": "review"},
			{"show": 0, "name": "--评论信息维护", "controller": "comment", "action": "info"},
			{"show": 0, "name": "--评论删除", "controller": "comment", "action": "del"},
			{"show": 0, "name": "--评论状态", "controller": "comment", "action": "field"},
		},
	},
	{
		"name": "小说",
		"icon": "xe616",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "小说分类", "controller": "type", "action": "index", "param": "mid=2"},
			{"show": 0, "name": "--小说分类信息维护", "controller": "type", "action": "info", "param": "mid=2"},
			{"show": 0, "name": "--小说分类批量修改", "controller": "type", "action": "batch", "param": "mid=2"},
			{"show": 0, "name": "--小说分类删除", "controller": "type", "action": "del", "param": "mid=2"},
			{"show": 0, "name": "--小说分类状态", "controller": "type", "action": "field", "param": "mid=2"},
			{"show": 1, "name": "小说数据", "controller": "art", "action": "data"},
			{"show": 1, "name": "小说源", "controller": "artsource", "action": "index"},
			{"show": 0, "name": "--小说源信息维护", "controller": "artsource", "action": "info"},
			{"show": 0, "name": "--小说源删除", "controller": "artsource", "action": "del"},
			{"show": 0, "name": "--小说源状态", "controller": "artsource", "action": "field"},
			{"show": 0, "name": "--小说信息维护", "controller": "art", "action": "info"},
			{"show": 0, "name": "--小说删除", "controller": "art", "action": "del"},
			{"show": 0, "name": "--小说状态", "controller": "art", "action": "field"},
			{"show": 1, "name": "添加小说", "controller": "art", "action": "info"},
			{"show": 1, "name": "未审核", "controller": "art", "action": "data", "param": "status=0"},
			{"show": 1, "name": "批量操作小说", "controller": "art", "action": "batch"},
			{"show": 1, "name": "重复数据", "controller": "art", "action": "data", "param": "repeat=1"},
			{"show": 1, "name": "无地址小说", "controller": "art", "action": "data", "param": "url=1"},
			{"show": 1, "name": "需积分小说", "controller": "art", "action": "data", "param": "points=1"},
			{"show": 1, "name": "已锁定小说", "controller": "art", "action": "data", "param": "lock=1"},
		},
	},
	{
		"name": "漫画",
		"icon": "xe616",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "漫画分类", "controller": "type", "action": "index", "param": "mid=12"},
			{"show": 0, "name": "--漫画分类信息维护", "controller": "type", "action": "info", "param": "mid=12"},
			{"show": 0, "name": "--漫画分类批量修改", "controller": "type", "action": "batch", "param": "mid=12"},
			{"show": 0, "name": "--漫画分类删除", "controller": "type", "action": "del", "param": "mid=12"},
			{"show": 0, "name": "--漫画分类状态", "controller": "type", "action": "field", "param": "mid=12"},
			{"show": 1, "name": "漫画数据", "controller": "manga", "action": "data"},
			{"show": 1, "name": "漫画源", "controller": "mangasource", "action": "index"},
			{"show": 0, "name": "--漫画源信息维护", "controller": "mangasource", "action": "info"},
			{"show": 0, "name": "--漫画源删除", "controller": "mangasource", "action": "del"},
			{"show": 0, "name": "--漫画源状态", "controller": "mangasource", "action": "field"},
			{"show": 0, "name": "--漫画信息维护", "controller": "manga", "action": "info"},
			{"show": 0, "name": "--漫画删除", "controller": "manga", "action": "del"},
			{"show": 0, "name": "--漫画状态", "controller": "manga", "action": "field"},
			{"show": 1, "name": "添加漫画", "controller": "manga", "action": "info"},
			{"show": 1, "name": "未审核", "controller": "manga", "action": "data", "param": "status=0"},
			{"show": 1, "name": "批量操作漫画", "controller": "manga", "action": "batch"},
			{"show": 1, "name": "重复数据", "controller": "manga", "action": "data", "param": "repeat=1"},
			{"show": 1, "name": "无地址漫画", "controller": "manga", "action": "data", "param": "url=1"},
			{"show": 1, "name": "需积分漫画", "controller": "manga", "action": "data", "param": "points=1"},
			{"show": 1, "name": "已锁定漫画", "controller": "manga", "action": "data", "param": "lock=1"},
		},
	},
	{
		"name": "视频",
		"icon": "xe639",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "视频分类", "controller": "type", "action": "index", "param": "mid=1"},
			{"show": 0, "name": "--视频分类信息维护", "controller": "type", "action": "info", "param": "mid=1"},
			{"show": 0, "name": "--视频分类批量修改", "controller": "type", "action": "batch", "param": "mid=1"},
			{"show": 0, "name": "--视频分类删除", "controller": "type", "action": "del", "param": "mid=1"},
			{"show": 0, "name": "--视频分类状态", "controller": "type", "action": "field", "param": "mid=1"},
			{"show": 1, "name": "服务器组", "controller": "vodserver", "action": "index"},
			{"show": 0, "name": "--服务器组信息维护", "controller": "vodserver", "action": "info"},
			{"show": 0, "name": "--服务器组删除", "controller": "vodserver", "action": "del"},
			{"show": 0, "name": "--服务器组状态", "controller": "vodserver", "action": "field"},
			{"show": 1, "name": "播放器", "controller": "vodplayer", "action": "index"},
			{"show": 0, "name": "--播放器信息维护", "controller": "vodplayer", "action": "info"},
			{"show": 0, "name": "--播放器删除", "controller": "vodplayer", "action": "del"},
			{"show": 0, "name": "--播放器组状态", "controller": "vodplayer", "action": "field"},
			{"show": 1, "name": "下载器", "controller": "voddowner", "action": "index"},
			{"show": 0, "name": "--下载器信息维护", "controller": "voddowner", "action": "info"},
			{"show": 0, "name": "--下载器删除", "controller": "voddowner", "action": "del"},
			{"show": 0, "name": "--下载器组状态", "controller": "voddowner", "action": "field"},
			{"show": 1, "name": "视频数据", "controller": "vod", "action": "data"},
			{"show": 0, "name": "--视频信息维护", "controller": "vod", "action": "info"},
			{"show": 0, "name": "--视频删除", "controller": "vod", "action": "del"},
			{"show": 0, "name": "--视频状态", "controller": "vod", "action": "field"},
			{"show": 0, "name": "--视频审核状态弹层", "controller": "vod", "action": "selectStatus"},
			{"show": 1, "name": "添加视频", "controller": "vod", "action": "info"},
			{"show": 1, "name": "无地址视频", "controller": "vod", "action": "data", "param": "url=1"},
			{"show": 1, "name": "已锁定视频", "controller": "vod", "action": "data", "param": "lock=1"},
			{"show": 1, "name": "未审核视频", "controller": "vod", "action": "data", "param": "status=0"},
			{"show": 0, "name": "--审核规则维护", "controller": "vodauditrule", "action": "info"},
			{"show": 0, "name": "--审核规则删除", "controller": "vodauditrule", "action": "del"},
			{"show": 0, "name": "--审核规则状态", "controller": "vodauditrule", "action": "field"},
			{"show": 0, "name": "--视频批量审核", "controller": "vod", "action": "audit"},
			{"show": 1, "name": "需积分视频", "controller": "vod", "action": "data", "param": "points=1"},
			{"show": 1, "name": "有分集剧情", "controller": "vod", "action": "data", "param": "plot=1"},
			{"show": 1, "name": "批量操作视频", "controller": "vod", "action": "batch"},
			{"show": 1, "name": "重名视频数据", "controller": "vod", "action": "data", "param": "repeat=1"},
			{"show": 1, "name": "演员库", "controller": "actor", "action": "data"},
			{"show": 0, "name": "--演员信息维护", "controller": "actor", "action": "info"},
			{"show": 0, "name": "--演员删除", "controller": "actor", "action": "del"},
			{"show": 0, "name": "--演员状态", "controller": "actor", "action": "field"},
			{"show": 0, "name": "--添加演员", "controller": "actor", "action": "info"},
			{"show": 1, "name": "角色库", "controller": "role", "action": "data"},
			{"show": 0, "name": "--角色信息维护", "controller": "role", "action": "info"},
			{"show": 0, "name": "--角色删除", "controller": "role", "action": "del"},
			{"show": 0, "name": "--角色状态", "controller": "role", "action": "field"},
			{"show": 0, "name": "--添加角色", "controller": "role", "action": "info"},
			{"show": 1, "name": "播放失败统计", "controller": "vodplayfail", "action": "index"},
			{"show": 0, "name": "--播放失败统计删除", "controller": "vodplayfail", "action": "del"},
		},
	},
	{
		"name": "短剧",
		"icon": "xe639",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "短剧分类", "controller": "type", "action": "index", "param": "mid=13"},
			{"show": 0, "name": "--短剧分类信息维护", "controller": "type", "action": "info", "param": "mid=13"},
			{"show": 0, "name": "--短剧分类批量修改", "controller": "type", "action": "batch", "param": "mid=13"},
			{"show": 0, "name": "--短剧分类删除", "controller": "type", "action": "del", "param": "mid=13"},
			{"show": 0, "name": "--短剧分类状态", "controller": "type", "action": "field", "param": "mid=13"},
			{"show": 1, "name": "服务器组", "controller": "vodserver", "action": "index"},
			{"show": 1, "name": "播放器", "controller": "dramaplayer", "action": "index"},
			{"show": 1, "name": "下载器", "controller": "voddowner", "action": "index"},
			{"show": 1, "name": "短剧数据", "controller": "drama", "action": "data"},
			{"show": 0, "name": "--短剧信息维护", "controller": "drama", "action": "info"},
			{"show": 0, "name": "--短剧删除", "controller": "drama", "action": "del"},
			{"show": 0, "name": "--短剧状态", "controller": "drama", "action": "field"},
			{"show": 0, "name": "--短剧审核状态弹层", "controller": "drama", "action": "selectStatus"},
			{"show": 1, "name": "添加短剧", "controller": "drama", "action": "info"},
			{"show": 1, "name": "无地址短剧", "controller": "drama", "action": "data", "param": "url=1"},
			{"show": 1, "name": "已锁定短剧", "controller": "drama", "action": "data", "param": "lock=1"},
			{"show": 1, "name": "未审核短剧", "controller": "drama", "action": "data", "param": "status=0"},
			{"show": 1, "name": "需积分短剧", "controller": "drama", "action": "data", "param": "points=1"},
			{"show": 1, "name": "有分集剧情", "controller": "drama", "action": "data", "param": "plot=1"},
			{"show": 1, "name": "批量操作短剧", "controller": "drama", "action": "batch"},
			{"show": 1, "name": "重名短剧数据", "controller": "drama", "action": "data", "param": "repeat=1"},
			{"show": 1, "name": "播放失败统计", "controller": "vodplayfail", "action": "index"},
		},
	},
	{
		"name": "用户",
		"icon": "xe62c",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "管理员", "controller": "admin", "action": "index"},
			{"show": 0, "name": "--管理员信息维护", "controller": "admin", "action": "info"},
			{"show": 0, "name": "--管理员删除", "controller": "admin", "action": "del"},
			{"show": 0, "name": "--管理员状态", "controller": "admin", "action": "field"},
			{"show": 1, "name": "会员组", "controller": "group", "action": "index"},
			{"show": 0, "name": "--会员组信息维护", "controller": "group", "action": "info"},
			{"show": 0, "name": "--会员组删除", "controller": "group", "action": "del"},
			{"show": 0, "name": "--会员组状态", "controller": "group", "action": "field"},
			{"show": 1, "name": "会员", "controller": "user", "action": "data"},
			{"show": 0, "name": "--会员信息维护", "controller": "user", "action": "info"},
			{"show": 0, "name": "--会员删除", "controller": "user", "action": "del"},
			{"show": 0, "name": "--会员状态", "controller": "user", "action": "field"},
			{"show": 1, "name": "充值卡", "controller": "card", "action": "index"},
			{"show": 0, "name": "--充值卡信息维护", "controller": "card", "action": "info"},
			{"show": 0, "name": "--充值卡删除", "controller": "card", "action": "del"},
			{"show": 1, "name": "会员套餐", "controller": "mall_goods", "action": "index"},
			{"show": 0, "name": "--添加", "controller": "mall_goods", "action": "info"},
			{"show": 0, "name": "--删除", "controller": "mall_goods", "action": "del"},
			{"show": 0, "name": "--状态", "controller": "mall_goods", "action": "field"},
			{"show": 1, "name": "会员订单", "controller": "order", "action": "index"},
			{"show": 0, "name": "--订单删除", "controller": "order", "action": "del"},
			{"show": 1, "name": "访问日志", "controller": "ulog", "action": "index"},
			{"show": 0, "name": "--访问日志删除", "controller": "ulog", "action": "del"},
			{"show": 1, "name": "积分日志", "controller": "plog", "action": "index"},
			{"show": 1, "name": "运营统计", "controller": "analytics", "action": "index"},
			{"show": 0, "name": "--行为分析设置", "controller": "system", "action": "configanalytics"},
			{"show": 0, "name": "--积分日志删除", "controller": "plog", "action": "del"},
			{"show": 1, "name": "任务管理", "controller": "task", "action": "data"},
			{"show": 0, "name": "--添加", "controller": "task", "action": "info"},
			{"show": 0, "name": "--删除", "controller": "task", "action": "del"},
			{"show": 0, "name": "--状态", "controller": "task", "action": "field"},
			{"show": 1, "name": "任务记录", "controller": "task", "action": "log"},
			{"show": 0, "name": "--删除", "controller": "task", "action": "log_del"},
			{"show": 1, "name": "签到里程碑", "controller": "sign_milestone", "action": "data"},
			{"show": 0, "name": "--添加", "controller": "sign_milestone", "action": "info"},
			{"show": 0, "name": "--删除", "controller": "sign_milestone", "action": "del"},
			{"show": 0, "name": "--状态", "controller": "sign_milestone", "action": "field"},
			{"show": 0, "name": "--运营统计趋势接口", "controller": "analytics", "action": "trend"},
			{"show": 0, "name": "--运营统计导出", "controller": "analytics", "action": "export"},
			{"show": 1, "name": "操作审计", "controller": "adminaudit", "action": "index"},
			{"show": 0, "name": "--审计详情", "controller": "adminaudit", "action": "info"},
			{"show": 1, "name": "AI标注", "controller": "ai_annotation", "action": "index"},
			{"show": 0, "name": "--批量生成", "controller": "ai_annotation", "action": "generate"},
			{"show": 0, "name": "--采纳", "controller": "ai_annotation", "action": "adopt"},
			{"show": 0, "name": "--拒绝", "controller": "ai_annotation", "action": "reject"},
			{"show": 1, "name": "内容质量", "controller": "content_quality", "action": "index"},
			{"show": 0, "name": "--标为推荐", "controller": "content_quality", "action": "markRecommend"},
			{"show": 1, "name": "提现记录", "controller": "cash", "action": "index"},
			{"show": 0, "name": "--提现删除", "controller": "cash", "action": "del"},
			{"show": 0, "name": "--提现审核", "controller": "cash", "action": "audit"},
			{"show": 1, "name": "优惠券", "controller": "coupon", "action": "index"},
			{"show": 0, "name": "--添加", "controller": "coupon", "action": "info"},
			{"show": 0, "name": "--删除", "controller": "coupon", "action": "del"},
			{"show": 0, "name": "--设置", "controller": "coupon", "action": "field"},
			{"show": 0, "name": "--保存", "controller": "coupon", "action": "save"},
			{"show": 1, "name": "秒杀", "controller": "seckill", "action": "index"},
			{"show": 0, "name": "--添加", "controller": "seckill", "action": "info"},
			{"show": 0, "name": "--删除", "controller": "seckill", "action": "del"},
			{"show": 0, "name": "--设置", "controller": "seckill", "action": "field"},
			{"show": 0, "name": "--保存", "controller": "seckill", "action": "save"},
		},
	},
	{
		"name": "生成",
		"icon": "xe63e",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "生成选项", "controller": "make", "action": "opt"},
			{"show": 1, "name": "生成首页", "controller": "make", "action": "index"},
			{"show": 1, "name": "生成WAP首页", "controller": "make", "action": "index?ac2=wap"},
			{"show": 1, "name": "生成地图", "controller": "make", "action": "map"},
			{"show": 0, "name": "--生成入口", "controller": "make", "action": "make"},
			{"show": 0, "name": "--生成RSS", "controller": "make", "action": "rss"},
			{"show": 0, "name": "--生成分类", "controller": "make", "action": "type"},
			{"show": 0, "name": "--生成专题首页", "controller": "make", "action": "topic_index"},
			{"show": 0, "name": "--生成专题内容", "controller": "make", "action": "topic_info"},
			{"show": 0, "name": "--生成内容页", "controller": "make", "action": "info"},
			{"show": 0, "name": "--生成自定义页", "controller": "make", "action": "label"},
		},
	},
	{
		"name": "采集",
		"icon": "xe727",
		"sub": []map[string]interface{}{
			{"show": 0, "name": "推荐资源", "controller": "collect", "action": "union"},
			{"show": 0, "name": "--采集入口", "controller": "collect", "action": "api"},
			{"show": 0, "name": "--断点采集", "controller": "collect", "action": "load"},
			{"show": 0, "name": "--绑定分类", "controller": "collect", "action": "bind"},
			{"show": 0, "name": "--采集视频", "controller": "collect", "action": "vod"},
			{"show": 0, "name": "--采集小说", "controller": "collect", "action": "art"},
			{"show": 0, "name": "定时挂机", "controller": "collect", "action": "timing"},
			{"show": 1, "name": "自定义接口", "controller": "collect", "action": "index"},
			{"show": 0, "name": "--自定义资源信息维护", "controller": "collect", "action": "info"},
			{"show": 0, "name": "--自定义资源删除", "controller": "collect", "action": "del"},
			{"show": 1, "name": "自定义规则", "controller": "cj", "action": "index"},
			{"show": 0, "name": "--自定义规则信息维护", "controller": "cj", "action": "info"},
			{"show": 0, "name": "--自定义规则删除", "controller": "cj", "action": "del"},
			{"show": 0, "name": "--自定义规则发布方案", "controller": "cj", "action": "program"},
			{"show": 0, "name": "--自定义规则采集网址", "controller": "cj", "action": "col_url"},
			{"show": 0, "name": "--自定义规则采集内容", "controller": "cj", "action": "col_content"},
			{"show": 0, "name": "--自定义规则发布内容", "controller": "cj", "action": "publish"},
			{"show": 0, "name": "--自定义规则导出", "controller": "cj", "action": "export"},
			{"show": 0, "name": "--自定义规则导入", "controller": "cj", "action": "import"},
			{"show": 1, "name": "资源站中心", "controller": "resource_hub", "action": "index"},
			{"show": 0, "name": "--多窗口采集", "controller": "resource_hub", "action": "multi_collect"},
			{"show": 0, "name": "--海报管理", "controller": "resource_hub", "action": "poster"},
			{"show": 0, "name": "批量播放器管理", "controller": "batch_player", "action": "index"},
			{"show": 0, "name": "--批量启禁用", "controller": "batch_player", "action": "batchStatus"},
			{"show": 0, "name": "--批量删除播放器", "controller": "batch_player", "action": "batchDel"},
			{"show": 0, "name": "数据批量替换", "controller": "data_replace", "action": "index"},
			{"show": 0, "name": "--执行替换", "controller": "data_replace", "action": "doReplace"},
		},
	},
	{
		"name": "数据库",
		"icon": "xe621",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "数据库管理", "controller": "database", "action": "index"},
			{"show": 0, "name": "--数据库备份", "controller": "database", "action": "export"},
			{"show": 0, "name": "--数据库还原", "controller": "database", "action": "import"},
			{"show": 0, "name": "--数据库优化", "controller": "database", "action": "optimize"},
			{"show": 0, "name": "--数据库修复", "controller": "database", "action": "repair"},
			{"show": 0, "name": "--数据库删除备份", "controller": "database", "action": "del"},
			{"show": 0, "name": "--数据库表信息", "controller": "database", "action": "columns"},
			{"show": 0, "name": "--数据库备份上传对象存储", "controller": "database", "action": "uploadstorage"},
			{"show": 1, "name": "执行SQL语句", "controller": "database", "action": "sql"},
			{"show": 1, "name": "数据批量替换", "controller": "database", "action": "rep"},
		},
	},
	{
		"name": "安全",
		"icon": "xe621",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "文件安全检测", "controller": "safety", "action": "file"},
			{"show": 1, "name": "安全体检", "controller": "safety", "action": "checkup"},
			{"show": 1, "name": "数据挂马检测", "controller": "safety", "action": "data"},
			{"show": 0, "name": "--安全体检一键修复", "controller": "safety", "action": "fix"},
		},
	},
	{
		"name": "直播",
		"icon": "xe62b",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "频道管理", "controller": "live", "action": "index"},
			{"show": 1, "name": "分类管理", "controller": "live", "action": "category"},
			{"show": 0, "name": "--直播频道添加/编辑", "controller": "live", "action": "info"},
			{"show": 0, "name": "--直播频道删除", "controller": "live", "action": "del"},
			{"show": 0, "name": "--直播频道字段更新", "controller": "live", "action": "field"},
			{"show": 0, "name": "--直播分类添加/编辑", "controller": "live", "action": "category_info"},
			{"show": 0, "name": "--直播分类删除", "controller": "live", "action": "category_del"},
		},
	},
	{
		"name": "APP管理",
		"icon": "xe6b8",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "版本管理", "controller": "idsapp", "action": "view_version"},
			{"show": 1, "name": "系统配置", "controller": "idsapp", "action": "view_system_form"},
			{"show": 1, "name": "自定义菜单", "controller": "idsapp", "action": "view_custom_menu_list"},
			{"show": 1, "name": "广告配置", "controller": "idsapp", "action": "view_advert_config_form"},
			{"show": 1, "name": "自定义广告", "controller": "idsapp", "action": "view_advert_list_banner"},
			{"show": 1, "name": "一起看", "controller": "idsapp", "action": "view_watch_room_list"},
		},
	},
	{
		// 模板菜单：复用 maccms10 原版模板分组风格。
		// 可见项只保留模板管理 / 广告位管理 / 标签向导 / 主题配置，
		// 已移除 AI 主题生成功能。
		"name": "模版",
		"icon": "xe72d",
		"sub": []map[string]interface{}{
			{"show": 1, "name": "模板管理", "controller": "template", "action": "index"},
			{"show": 0, "name": "--模板信息维护", "controller": "template", "action": "info"},
			{"show": 0, "name": "--模板删除", "controller": "template", "action": "del"},
			{"show": 0, "name": "--模板启用停用", "controller": "template", "action": "enable"},
			{"show": 0, "name": "--前端开关", "controller": "template", "action": "site_switch"},
			{"show": 1, "name": "广告位管理", "controller": "template", "action": "ads"},
			{"show": 0, "name": "--广告位信息维护", "controller": "template", "action": "ads_info"},
			{"show": 0, "name": "--广告位保存", "controller": "template", "action": "ads_save"},
			{"show": 0, "name": "--广告位删除", "controller": "template", "action": "ads_del"},
			{"show": 1, "name": "标签向导", "controller": "template", "action": "wizard"},
			{"show": 1, "name": "主题配置", "controller": "tpl_config", "action": "theme"},
		},
	},
}
