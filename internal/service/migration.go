package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
)

// Migration represents a single database migration.
type Migration struct {
	ID   string
	Name string
	Up   func(ctx context.Context, db gdb.DB, prefix string) error
}

// defaultDramaCategories is the canonical short-drama category tree.
var defaultDramaCategories = []struct {
	Name  string
	En    string
	Class string
}{
	{Name: "剧集", En: "juji", Class: "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"},
}
var dramaCategoriesV2Legacy = []struct {
	Name  string
	En    string
	Class string
}{
	{Name: "真人剧", En: "zhenrenju", Class: "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"},
	{Name: "漫剧", En: "manju", Class: "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"},
	{Name: "AI剧", En: "aiju", Class: "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"},
}

// legacyDramaSeedEn values were inserted by the first version of
// migrateDramaCategories. migrateDramaCategoriesV2 converts/removes them.
var legacyDramaSeedEn = []string{
	"dushiqinggan", "tianchonglianai", "nixishuangju", "haomenzongcai",
	"guzhuangyanqing", "xuanyituili", "jiatinglunli", "xijigaoxiao",
	"kehuanqihuan", "qitaduanju",
}

func dramaTypeExtend(class string) string {
	return `{"class":"` + class + `"}`
}

var migrations = []Migration{
	{
		ID:   "20260401_000001",
		Name: "create_migrations_table_baseline",
		Up:   migrateBaseline,
	},
	{
		ID:   "20260401_000002",
		Name: "ensure_vod_version_columns_and_indexes",
		Up:   migrateVodVersionColumns,
	},
	{
		ID:   "20260401_000003",
		Name: "ensure_drama_version_column",
		Up:   migrateDramaVersionColumn,
	},
	{
		ID:   "20261205_000016",
		Name: "ensure_novel_categories_v2",
		Up:   migrateNovelTypeExtendClass,
	},
	{
		ID:   "20260401_000004",
		Name: "ensure_idsapp_update_browser_download_url",
		Up:   migrateIdsappUpdateColumns,
	},
	{
		ID:   "20261129_000005",
		Name: "ensure_task_probability_column",
		Up:   migrateTaskProbabilityColumn,
	},
	{
		ID:   "20261129_000006",
		Name: "ensure_idsapp_feedback_columns",
		Up:   migrateIdsappFeedbackColumns,
	},
	{
		ID:   "20261130_000007",
		Name: "ensure_user_digg_score_column",
		Up:   migrateUserDiggScoreColumn,
	},
	{
		ID:   "20261130_000008",
		Name: "ensure_comment_score_column",
		Up:   migrateCommentScoreColumn,
	},
	{
		ID:   "20261205_000015",
		Name: "ensure_idsapp_advert_platform_column",
		Up:   migrateIdsappAdvertPlatformColumn,
	},
	{
		ID:   "20261130_000009",
		Name: "seed_default_drama_categories",
		Up:   migrateDramaCategories,
	},
	{
		ID:   "20261130_000010",
		Name: "set_canonical_drama_categories",
		Up:   migrateDramaCategoriesV2,
	},
	{
		ID:   "20261201_000014",
		Name: "create_tv_login_ticket_table",
		Up:   migrateTvLoginTicketTable,
	},
	{
		ID:   "20261209_000029",
		Name: "ensure_drama_categories_v3_ai",
		Up:   migrateDramaCategoriesV3,
	},

	{
		ID:   "20261210_000031",
		Name: "ensure_drama_categories_v4_names",
		Up:   migrateDramaCategoriesV4,
	},
	{
		ID:   "20261210_000032",
		Name: "ensure_drama_category_juji",
		Up:   migrateDramaCategoriesV5,
	},
	{
		ID:   "20261210_000033",
		Name: "cleanup_drama_categories_only_juji",
		Up:   migrateDramaCategoriesV6,
	},

	{
		ID:   "20261201_000015",
		Name: "clear_seeded_task_center_defaults",
		Up:   migrateClearSeededTaskDefaults,
	},
	{
		ID:   "20261201_000016",
		Name: "merge_legacy_danmaku_into_comments",
		Up:   migrateAppCommunity,
	},
	{
		ID:   "20261201_000017",
		Name: "add_announcement_display_fields",
		Up:   migrateAnnouncementDisplayFields,
	},
	{
		ID:   "20261201_000018",
		Name: "ensure_independent_drama_table",
		Up:   migrateIndependentDramaTable,
	},
	{
		ID:   "20261203_000019",
		Name: "split_type_table_per_module",
		Up:   migrateSplitTypeTablePerModule,
	},
	{
		ID:   "20261203_000020",
		Name: "prefix_idsapp_tables",
		Up:   migratePrefixIdsappTables,
	},

	{
		ID:   "20261211_000034",
		Name: "create_config_kv_table",
		Up:   migrateConfigKVTable,
	},
	{
		ID:   "20261204_000021",
		Name: "create_user_device_table",
		Up:   migrateUserDeviceTable,
	},
	{
		ID:   "20261206_000022",
		Name: "seed_default_task_center_tasks",
		Up:   migrateSeedDefaultTaskCenterTasks,
	},
	{
		ID:   "20261206_000023",
		Name: "normalize_member_groups_guest_vip",
		Up:   migrateNormalizeMemberGroups,
	},
	{
		ID:   "20261205_000022",
		Name: "add_watch_room_synctv_columns",
		Up:   migrateWatchRoomSyncTVColumns,
	},
	{
		ID:   "20261205_000023",
		Name: "add_watch_room_episode_index",
		Up:   migrateWatchRoomEpisodeIndex,
	},
	{
		ID:   "20261218_000001",
		Name: "add_watch_room_play_headers",
		Up:   migrateWatchRoomPlayHeaders,
	},
	{
		ID:   "20261205_000024",
		Name: "update_novel_type_extend_class",
		Up:   migrateNovelTypeExtendClass,
	},
	{
		ID:   "20261205_000025",
		Name: "clear_drama_type_extend_area",
		Up:   migrateClearDramaTypeExtendArea,
	},
	{
		ID:   "20261208_000026",
		Name: "rename_legacy_vod_prefix_columns_for_manga_art",
		Up:   migrateLegacyVodPrefixColumnsForMangaArt,
	},
	{
		ID:   "20261208_000027",
		Name: "enlarge_novel_manga_chapter_columns",
		Up:   migrateEnlargeNovelMangaChapterColumns,
	},
	{
		ID:   "20261208_000028",
		Name: "enlarge_novel_manga_chapter_columns_to_longtext",
		Up:   migrateNovelMangaChapterColumnsToLongtext,
	},
	{
		ID:   "20261217_000029",
		Name: "ensure_ulog_progress_sync_columns",
		Up:   migrateUlogProgressSyncColumns,
	},
}

func migrateUlogProgressSyncColumns(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "ulog"
	if !tableExists(ctx, db, table) {
		return nil
	}
	if err := addColumnIfMissing(ctx, db, table, "ulog_client_ts", "bigint NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, table, "ulog_version", "bigint NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, table, "ulog_req_id", "varchar(64) NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	return nil
}

func migrateIndependentDramaTable(ctx context.Context, db gdb.DB, prefix string) error {
	if err := migrateReconcileSchemaFromInstallSQL(ctx, db, prefix); err != nil {
		return err
	}
	dramaTable := prefix + "drama"
	if !tableExists(ctx, db, dramaTable) || !tableExists(ctx, db, prefix+"vod") {
		return nil
	}
	// Older deployments stored short dramas in vod. Copy only records assigned
	// to short-drama categories; leave video rows untouched. A NOT EXISTS guard
	// makes restarts and retries safe.
	dramaColumns := []string{
		"type_id", "type_id_1", "drama_name", "drama_sub", "drama_en", "drama_status", "drama_audit_remark", "drama_letter", "drama_color", "drama_tag", "drama_class", "drama_pic", "drama_pic_thumb", "drama_pic_slide", "drama_pic_original", "drama_pic_screenshot", "drama_actor", "drama_director", "drama_writer", "drama_behind", "drama_blurb", "drama_remarks", "drama_pubdate", "drama_publish_time", "drama_total", "drama_serial", "drama_tv", "drama_weekday", "drama_area", "drama_lang", "drama_year", "drama_version", "drama_state", "drama_author", "drama_jumpurl", "drama_tpl", "drama_tpl_play", "drama_tpl_down", "drama_isend", "drama_lock", "drama_level", "drama_copyright", "drama_points", "drama_points_play", "drama_points_down", "drama_hits", "drama_hits_day", "drama_hits_week", "drama_hits_month", "drama_duration", "drama_up", "drama_down", "drama_score", "drama_score_all", "drama_score_num", "drama_trysee", "drama_douban_id", "drama_douban_score", "drama_reurl", "drama_rel_vod", "drama_rel_art", "drama_pwd", "drama_pwd_url", "drama_pwd_play", "drama_pwd_play_url", "drama_pwd_down", "drama_pwd_down_url", "drama_content", "drama_play_from", "drama_play_server", "drama_play_note", "drama_play_url", "drama_down_from", "drama_down_server", "drama_down_note", "drama_down_url", "drama_plot", "drama_plot_name", "drama_plot_detail", "drama_share_count",
		"vod_id", "vod_name", "vod_sub", "vod_en", "vod_status", "vod_audit_remark", "vod_letter", "vod_color", "vod_tag", "vod_class", "vod_pic", "vod_pic_thumb", "vod_pic_slide", "vod_pic_original", "vod_pic_screenshot", "vod_actor", "vod_director", "vod_writer", "vod_behind", "vod_blurb", "vod_remarks", "vod_pubdate", "vod_publish_time", "vod_total", "vod_serial", "vod_tv", "vod_weekday", "vod_area", "vod_lang", "vod_year", "vod_version", "vod_state", "vod_author", "vod_jumpurl", "vod_tpl", "vod_tpl_play", "vod_tpl_down", "vod_isend", "vod_lock", "vod_level", "vod_copyright", "vod_points", "vod_points_play", "vod_points_down", "vod_hits", "vod_hits_day", "vod_hits_week", "vod_hits_month", "vod_duration", "vod_up", "vod_down", "vod_score", "vod_score_all", "vod_score_num", "vod_trysee", "vod_douban_id", "vod_douban_score", "vod_reurl", "vod_rel_vod", "vod_rel_art", "vod_pwd", "vod_pwd_url", "vod_pwd_play", "vod_pwd_play_url", "vod_pwd_down", "vod_pwd_down_url", "vod_content", "vod_play_from", "vod_play_server", "vod_play_note", "vod_play_url", "vod_down_from", "vod_down_server", "vod_down_note", "vod_down_url", "vod_plot", "vod_plot_name", "vod_plot_detail", "vod_share_count",
	}
	if !tableHasColumn(ctx, db, dramaTable, "drama_publish_time") {
		return fmt.Errorf("独立短剧表 %s 缺少预期的 drama_* 字段", dramaTable)
	}
	columns := strings.Join(dramaColumns, ", ")
	selects := make([]string, len(dramaColumns))
	for i, column := range dramaColumns {
		if column == "type_id" || column == "type_id_1" || column == "vod_id" || column == "vod_share_count" {
			selects[i] = "v." + column
			continue
		}
		if strings.HasPrefix(column, "drama_") {
			selects[i] = "v.vod_" + strings.TrimPrefix(column, "drama_")
			continue
		}
		selects[i] = "v." + column
	}
	typeTable := prefix + "type"
	typeWhere := "t.type_mid = 13"
	if !tableExists(ctx, db, typeTable) {
		typeTable = prefix + "drama_type"
		typeWhere = "1=1"
	}
	if !tableExists(ctx, db, typeTable) {
		return nil
	}
	_, err := db.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s)
		SELECT %s
		FROM %s v INNER JOIN %s t ON t.type_id = v.type_id AND %s
		WHERE NOT EXISTS (SELECT 1 FROM %s d WHERE d.vod_id = v.vod_id)`,
		quoteIdentifier(dramaTable), columns, strings.Join(selects, ", "),
		quoteIdentifier(prefix+"vod"), quoteIdentifier(typeTable), typeWhere, quoteIdentifier(dramaTable)))
	return err
}

func migrateConfigKVTable(ctx context.Context, db gdb.DB, prefix string) error {
	_, err := db.Exec(ctx, fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %sconfig (
  config_name varchar(64) NOT NULL DEFAULT '' COMMENT '配置键',
  config_value text COMMENT '配置值',
  PRIMARY KEY (config_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='系统键值配置表'`, prefix))
	return err
}

func migrateAnnouncementDisplayFields(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "notify"
	if !tableExists(ctx, db, table) {
		return nil
	}
	if err := addColumnIfMissing(ctx, db, table, "notify_display", "varchar(20) NOT NULL DEFAULT 'center'"); err != nil {
		return err
	}
	return addColumnIfMissing(ctx, db, table, "notify_position", "varchar(10) NOT NULL DEFAULT 'top'")
}

func migrateAppCommunity(ctx context.Context, db gdb.DB, prefix string) error {
	comment := prefix + "comment"
	if tableExists(ctx, db, comment) {
		for _, column := range [][2]string{
			{"comment_danmaku_episode", "smallint unsigned DEFAULT NULL"},
			{"comment_danmaku_time", "double unsigned NOT NULL DEFAULT 0"},
			{"comment_danmaku_mode", "tinyint unsigned NOT NULL DEFAULT 0"},
			{"comment_danmaku_color", "varchar(10) NOT NULL DEFAULT ''"},
		} {
			if err := addColumnIfMissing(ctx, db, comment, column[0], column[1]); err != nil {
				return err
			}
		}
		if legacy := prefix + "danmaku"; tableExists(ctx, db, legacy) {
			_, err := db.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s
				(comment_mid, comment_rid, user_id, comment_status, comment_name, comment_ip, comment_time, comment_content,
				 comment_danmaku_episode, comment_danmaku_time, comment_danmaku_mode, comment_danmaku_color)
				SELECT DISTINCT 1, d.vod_id, d.user_id, d.danmaku_status, d.user_name, d.danmaku_ip, d.danmaku_send_time,
				 d.danmaku_text, d.vod_nid, d.danmaku_time, d.danmaku_type, d.danmaku_color
				FROM %[2]s d WHERE NOT EXISTS (SELECT 1 FROM %[1]s c WHERE c.comment_mid=1 AND c.comment_rid=d.vod_id
				 AND c.user_id=d.user_id AND c.comment_time=d.danmaku_send_time AND c.comment_content=d.danmaku_text
				 AND c.comment_danmaku_episode=d.vod_nid AND c.comment_danmaku_time=d.danmaku_time)`, quoteIdentifier(comment), quoteIdentifier(legacy)))
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// MigrationStatus 记录最近一次迁移结果，便于部署后确认数据库是否真的更新。
type MigrationStatus struct {
	LastRun    string   `json:"last_run"`
	Success    bool     `json:"success"`
	Applied    int      `json:"applied"`
	Failed     int      `json:"failed"`
	AppliedIDs []string `json:"applied_ids,omitempty"`
	Errors     []string `json:"errors,omitempty"`
	Version    string   `json:"version"`
}

func RunMigrations(ctx context.Context) (err error) {
	if ctx == nil {
		ctx = gctx.New()
	}

	status := MigrationStatus{
		LastRun:    time.Now().Format("2006-01-02 15:04:05"),
		AppliedIDs: []string{},
		Version:    consts.AppVersion,
	}
	defer func() {
		status.Success = err == nil
		if err != nil {
			status.Errors = append(status.Errors, err.Error())
		}
		writeMigrationStatus(status)
	}()

	db, err := GetDB()
	if err != nil || db == nil {
		if err == nil {
			err = fmt.Errorf("database unavailable")
		}
		return fmt.Errorf("get db: %w", err)
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	if err = ensureMigrationsTable(ctx, db, prefix); err != nil {
		return err
	}

	applied, err := loadAppliedMigrations(ctx, db, prefix)
	if err != nil {
		return err
	}

	sorted := append([]Migration(nil), migrations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	// 一条迁移失败不能阻塞后续迁移。老库经常因为历史字段差异在某条迁移上
	// 报错，如果直接 return，最关键的监控表迁移永远不会执行。
	var failed []string
	for _, m := range sorted {
		if applied[m.ID] {
			continue
		}
		g.Log().Infof(ctx, "[Migration] applying %s %s", m.ID, m.Name)
		upErr := m.Up(ctx, db, prefix)
		if upErr == nil {
			upErr = markMigrationApplied(ctx, db, prefix, m)
		}
		if upErr != nil {
			status.Failed++
			msg := fmt.Sprintf("migration %s (%s): %v", m.ID, m.Name, upErr)
			failed = append(failed, msg)
			g.Log().Errorf(ctx, "[Migration] %s", msg)
			continue
		}
		status.Applied++
		status.AppliedIDs = append(status.AppliedIDs, m.ID)
		g.Log().Infof(ctx, "[Migration] applied %s %s", m.ID, m.Name)
	}

	// Keep app version in config file aligned with binary version when installed.
	if cfg.App.Version != consts.AppVersion {
		cfg.App.Version = consts.AppVersion
		_ = cfg.Save()
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "; "))
	}
	return nil
}

// MigrationStatusPath 返回迁移诊断文件路径。部署后可直接查看该文件确认
// 新二进制是否真的执行过数据库迁移、是否存在失败项。
func MigrationStatusPath() string {
	exe, err := os.Executable()
	if err != nil {
		return filepath.Join("runtime", "migration_status.json")
	}
	return filepath.Join(filepath.Dir(exe), "runtime", "migration_status.json")
}

func writeMigrationStatus(status MigrationStatus) {
	path := MigrationStatusPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	b, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0644)
}

func ensureMigrationsTable(ctx context.Context, db gdb.DB, prefix string) error {
	table := quoteIdentifier(prefix + "migrations")
	sql := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  id varchar(32) NOT NULL,
  name varchar(255) NOT NULL DEFAULT '',
  applied_at int(10) unsigned NOT NULL DEFAULT 0,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`, table)
	_, err := db.Exec(ctx, sql)
	return err
}

// migrateTvLoginTicketTable 创建 TV 扫码登录票据表。票据是手机确认 TV 登录的
// 唯一服务端状态；secret 只在创建响应中返回给 TV，数据库只保存 sha256。
func migrateTvLoginTicketTable(ctx context.Context, db gdb.DB, prefix string) error {
	table := quoteIdentifier(prefix + "tv_login_ticket")
	sql := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  id bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  ticket varchar(64) NOT NULL COMMENT '二维码公开票据',
  secret_hash char(64) NOT NULL COMMENT 'sha256(secret)',
  status tinyint(3) unsigned NOT NULL DEFAULT 0 COMMENT '0=pending 1=confirmed 2=consumed 3=expired 4=canceled',
  user_id int(10) unsigned NOT NULL DEFAULT 0,
  client_id varchar(64) NOT NULL DEFAULT '',
  device_name varchar(128) NOT NULL DEFAULT '',
  login_ip bigint(20) NOT NULL DEFAULT 0,
  user_agent varchar(255) NOT NULL DEFAULT '',
  created_at int(10) unsigned NOT NULL DEFAULT 0,
  expires_at int(10) unsigned NOT NULL DEFAULT 0,
  scanned_at int(10) unsigned NOT NULL DEFAULT 0,
  confirmed_at int(10) unsigned NOT NULL DEFAULT 0,
  consumed_at int(10) unsigned NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_ticket (ticket),
  KEY idx_status_expires (status, expires_at),
  KEY idx_user_created (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='TV扫码登录票据'`, table)
	_, err := db.Exec(ctx, sql)
	return err
}

func migrateUserDeviceTable(ctx context.Context, db gdb.DB, prefix string) error {
	table := quoteIdentifier(prefix + "user_device")
	sql := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  id bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  user_id int(10) unsigned NOT NULL DEFAULT 0,
  token_hash char(64) NOT NULL DEFAULT '' COMMENT 'sha256(token)',
  device_name varchar(128) NOT NULL DEFAULT '',
  device_type varchar(32) NOT NULL DEFAULT '',
  user_agent varchar(255) NOT NULL DEFAULT '',
  login_ip bigint(20) NOT NULL DEFAULT 0,
  last_active_time int(10) unsigned NOT NULL DEFAULT 0,
  created_at int(10) unsigned NOT NULL DEFAULT 0,
  is_revoked tinyint(3) unsigned NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_user_id (user_id),
  KEY idx_token_hash (token_hash),
  KEY idx_user_revoked (user_id, is_revoked)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户登录设备'`, table)
	_, err := db.Exec(ctx, sql)
	return err
}

func migrateWatchRoomSyncTVColumns(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "idsapp_watch_room"
	if !tableExists(ctx, db, t) {
		return nil
	}
	if err := addColumnIfMissing(ctx, db, t, "sync_tv_room_id", "varchar(128) NOT NULL DEFAULT '' COMMENT 'SyncTV房间ID'"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, t, "play_url", "text COMMENT '解析后的播放地址(可选缓存)'"); err != nil {
		return err
	}
	return nil
}

func migrateWatchRoomEpisodeIndex(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "idsapp_watch_room"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "episode_index", "int(11) NOT NULL DEFAULT 0 COMMENT '当前集数索引'")
}

// migrateWatchRoomPlayHeaders 保存复用播放地址所需的请求头，避免进房后因缺少 Referer 等请求头无法播放。
func migrateWatchRoomPlayHeaders(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "idsapp_watch_room"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "play_headers", "text COMMENT '播放地址复用的请求头(JSON)'")
}

// migrateClearSeededTaskDefaults used to remove demo task defaults.
// Keep as no-op so built-in tasks remain available (maccms10-compatible).
func migrateClearSeededTaskDefaults(_ context.Context, _ gdb.DB, _ string) error {
	return nil
}

// migrateSeedDefaultTaskCenterTasks restores maccms10 built-in task defaults
// when task table is empty (or missing these default actions).
func migrateSeedDefaultTaskCenterTasks(ctx context.Context, db gdb.DB, prefix string) error {
	taskTable := quoteIdentifier(prefix + "task")
	now := time.Now().Unix()
	rows := []struct {
		name   string
		typ    int
		action string
		desc   string
		points int
		target int
		sort   int
	}{
		{"每日签到", 1, "daily_sign", "每天签到获得积分奖励", 5, 1, 1},
		{"观看影片", 1, "watch_vod", "每日观看3部影片", 3, 3, 2},
		{"分享影片", 1, "share_vod", "每日分享1次影片到社交平台", 2, 1, 3},
		{"发表评论", 1, "post_comment", "每日发表1条评论", 2, 1, 4},
		{"绑定手机", 2, "bind_phone", "绑定手机号码", 20, 1, 1},
		{"绑定邮箱", 2, "bind_email", "绑定电子邮箱", 20, 1, 2},
		{"设置头像", 2, "set_portrait", "上传个人头像", 10, 1, 3},
		{"完善资料", 2, "complete_profile", "填写个人昵称等资料", 10, 1, 4},
		{"首次充值", 2, "first_pay", "完成首次充值", 50, 1, 5},
	}
	for _, r := range rows {
		// Insert only when action does not exist.
		q := fmt.Sprintf("SELECT task_id FROM %s WHERE task_action=? LIMIT 1", taskTable)
		exists, err := db.Query(ctx, q, r.action)
		if err != nil {
			return err
		}
		if len(exists) > 0 {
			continue
		}
		_, err = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (task_name,task_type,task_action,task_desc,task_points,task_target,task_sort,task_status,task_time_add,task_time) VALUES (?,?,?,?,?,?,?,?,?,?)", taskTable),
			r.name, r.typ, r.action, r.desc, r.points, r.target, r.sort, 1, now, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func migrateNormalizeMemberGroups(ctx context.Context, db gdb.DB, prefix string) error {
	table := quoteIdentifier(prefix + "group")
	// Ensure guest group exists (id=1).
	_, _ = db.Exec(ctx, fmt.Sprintf("UPDATE %s SET group_name='游客', group_status=1 WHERE group_id=1", table))
	// Remove default member group (name=默认会员) if it is not guest/vip special id.
	_, _ = db.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE group_name='默认会员' AND group_id<>1", table))
	// Ensure VIP group exists.
	rows, err := db.Query(ctx, fmt.Sprintf("SELECT group_id FROM %s WHERE group_name='VIP会员' LIMIT 1", table))
	if err != nil {
		return nil
	}
	if len(rows) == 0 {
		// Reuse id=2 if free, else insert new.
		id2, err2 := db.Query(ctx, fmt.Sprintf("SELECT group_id, group_name FROM %s WHERE group_id=2 LIMIT 1", table))
		if err2 == nil && len(id2) == 0 {
			_, _ = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (group_id, group_name, group_status, group_type, group_popedom, group_points_day, group_points_week, group_points_month, group_points_year) VALUES (2,'VIP会员',1,'', '',0,0,0,0)", table))
		} else if err2 == nil && len(id2) > 0 {
			name := strings.TrimSpace(id2[0]["group_name"].String())
			if name == "" || name == "默认会员" {
				_, _ = db.Exec(ctx, fmt.Sprintf("UPDATE %s SET group_name='VIP会员', group_status=1 WHERE group_id=2", table))
			} else {
				_, _ = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (group_name, group_status, group_type, group_popedom, group_points_day, group_points_week, group_points_month, group_points_year) VALUES ('VIP会员',1,'','',0,0,0,0)", table))
			}
		} else {
			_, _ = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (group_name, group_status, group_type, group_popedom, group_points_day, group_points_week, group_points_month, group_points_year) VALUES ('VIP会员',1,'','',0,0,0,0)", table))
		}
	}
	return nil
}
func loadAppliedMigrations(ctx context.Context, db gdb.DB, prefix string) (map[string]bool, error) {
	table := quoteIdentifier(prefix + "migrations")
	rows, err := db.Query(ctx, fmt.Sprintf("SELECT id FROM %s", table))
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		id := strings.TrimSpace(r["id"].String())
		if id != "" {
			out[id] = true
		}
	}
	return out, nil
}

func markMigrationApplied(ctx context.Context, db gdb.DB, prefix string, m Migration) error {
	table := quoteIdentifier(prefix + "migrations")
	_, err := db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (id,name,applied_at) VALUES (?,?,?) ON DUPLICATE KEY UPDATE name=VALUES(name), applied_at=VALUES(applied_at)", table), m.ID, m.Name, time.Now().Unix())
	return err
}

func migrateBaseline(_ context.Context, _ gdb.DB, _ string) error {
	// Baseline marker. Actual schema changes are in subsequent migrations.
	return nil
}

func tableHasColumn(ctx context.Context, db gdb.DB, table, column string) bool {
	rows, err := db.Query(ctx,
		"SELECT COUNT(*) AS cnt FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?",
		table, column)
	return err == nil && len(rows) > 0 && rows[0]["cnt"].Int() > 0
}

func tableHasIndex(ctx context.Context, db gdb.DB, table, index string) bool {
	rows, err := db.Query(ctx, "SHOW INDEX FROM "+quoteIdentifier(table)+" WHERE Key_name=?", index)
	return err == nil && len(rows) > 0
}

func addColumnIfMissing(ctx context.Context, db gdb.DB, table, column, definition string) error {
	if tableHasColumn(ctx, db, table, column) {
		return nil
	}
	_, err := db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", quoteIdentifier(table), quoteIdentifier(column), definition))
	return err
}

func addIndexIfMissing(ctx context.Context, db gdb.DB, table, index, definition string) error {
	if tableHasIndex(ctx, db, table, index) {
		return nil
	}
	_, err := db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD INDEX %s %s", quoteIdentifier(table), quoteIdentifier(index), definition))
	return err
}

func migrateVodVersionColumns(ctx context.Context, db gdb.DB, prefix string) error {
	for _, t := range []string{prefix + "vod", prefix + "vod_repeat"} {
		if !tableExists(ctx, db, t) {
			continue
		}
		if err := addColumnIfMissing(ctx, db, t, "vod_version", "varchar(30) NOT NULL DEFAULT ''"); err != nil {
			return err
		}
		if err := addIndexIfMissing(ctx, db, t, "vod_version", "(`vod_version`)"); err != nil {
			return err
		}
	}
	return nil
}

func migrateDramaVersionColumn(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "drama"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "drama_version", "varchar(30) NOT NULL DEFAULT ''")
}

// migrateTaskProbabilityColumn 为老库补充任务几率配置列，默认 100% 保持原有行为。
func migrateTaskProbabilityColumn(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "task"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "task_probability", "tinyint(3) unsigned NOT NULL DEFAULT 100 COMMENT '任务几率 1-100'")
}

// migrateIdsappFeedbackColumns 统一 APP 反馈/催更表字段，保证后台可正常展示与回复。

func migrateIdsappAdvertPlatformColumn(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "idsapp_advert"
	return addColumnIfMissing(ctx, db, table, "platform", "varchar(32) NOT NULL DEFAULT '' COMMENT '平台:mobile,pc,tv 逗号分隔;空=全部'")
}
func migrateIdsappFeedbackColumns(ctx context.Context, db gdb.DB, prefix string) error {
	suggest := prefix + "idsapp_user_suggest"
	if tableExists(ctx, db, suggest) {
		for column, definition := range map[string]string{
			"email":  "varchar(255) NOT NULL DEFAULT '' COMMENT '联系邮箱'",
			"ip":     "varchar(50) NOT NULL DEFAULT '' COMMENT 'IP地址'",
			"status": "tinyint(1) NOT NULL DEFAULT 0 COMMENT '处理状态'",
		} {
			if err := addColumnIfMissing(ctx, db, suggest, column, definition); err != nil {
				return err
			}
		}
	}
	requestUpdate := prefix + "idsapp_request_update"
	if tableExists(ctx, db, requestUpdate) {
		if err := addColumnIfMissing(ctx, db, requestUpdate, "content", "varchar(500) NOT NULL DEFAULT '' COMMENT '催更内容'"); err != nil {
			return err
		}
	}
	return nil
}

func migrateUserDiggScoreColumn(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "user_digg"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "score", "tinyint(3) unsigned NOT NULL DEFAULT 0 COMMENT '评分分值(1-10)'")
}

func migrateCommentScoreColumn(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "comment"
	if !tableExists(ctx, db, t) {
		return nil
	}
	return addColumnIfMissing(ctx, db, t, "comment_score", "tinyint(3) unsigned NOT NULL DEFAULT 0 COMMENT '影评分值(1-10)'")
}

// migrateDramaCategories 给老库补一套默认短剧分类，避免后台“短剧分类”和 APP 短剧页为空。
// 已有任意 type_mid=13 分类时不做任何改动，尊重用户自定义数据。
func migrateDramaCategories(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}

	count, err := db.Model(table).Where("type_mid", 13).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	for i, item := range defaultDramaCategories {
		_, err = db.Model(table).Insert(g.Map{
			"type_name":   item.Name,
			"type_en":     item.En,
			"type_sort":   i + 1,
			"type_mid":    13,
			"type_pid":    0,
			"type_status": 1,
			"type_extend": dramaTypeExtend(item.Class),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// migrateDramaCategoriesV2 把旧版默认短剧分类转换成“真人剧/漫剧”两类。
// 只会处理旧迁移写入的固定 type_en 或目标分类名，不会动用户自建分类。
func migrateDramaCategoriesV2(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}

	// 目标分类已经齐全时，只校正扩展分类/排序，保证与当前定义一致。
	allPresent := true
	for _, item := range dramaCategoriesV2Legacy {
		n, err := db.Model(table).Where("type_mid", 13).Where("type_name", item.Name).Count()
		if err != nil {
			return err
		}
		if n == 0 {
			allPresent = false
			break
		}
	}
	if allPresent {
		return syncDefaultDramaCategories(db, table)
	}

	// 用旧默认分类的行来承载新分类，保留已有短剧数据引用的 type_id。
	for i, item := range dramaCategoriesV2Legacy {
		exists, err := db.Model(table).Where("type_mid", 13).Where("type_name", item.Name).Count()
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		if i < len(legacyDramaSeedEn) {
			legacyEn := legacyDramaSeedEn[i]
			legacy, _ := db.Model(table).Where("type_mid", 13).Where("type_en", legacyEn).One()
			if legacy != nil {
				_, err = db.Model(table).Where("type_id", legacy["type_id"]).Data(g.Map{
					"type_name":   item.Name,
					"type_en":     item.En,
					"type_sort":   i + 1,
					"type_pid":    0,
					"type_status": 1,
					"type_extend": dramaTypeExtend(item.Class),
				}).Update()
				if err != nil {
					return err
				}
				continue
			}
		}
		_, err = db.Model(table).Insert(g.Map{
			"type_name":   item.Name,
			"type_en":     item.En,
			"type_sort":   i + 1,
			"type_mid":    13,
			"type_pid":    0,
			"type_status": 1,
			"type_extend": dramaTypeExtend(item.Class),
		})
		if err != nil {
			return err
		}
	}

	// 剩余旧默认分类：没有数据引用就删除，有引用则仅停用，避免短剧丢失分类。
	dramaTable := prefix + "drama"
	targetNames := make(map[string]bool, len(dramaCategoriesV2Legacy))
	for _, item := range dramaCategoriesV2Legacy {
		targetNames[item.Name] = true
	}
	for _, en := range legacyDramaSeedEn {
		record, _ := db.Model(table).Where("type_mid", 13).Where("type_en", en).One()
		if record == nil || targetNames[record["type_name"].String()] {
			continue
		}
		id := record["type_id"].Int()
		used := 0
		if tableExists(ctx, db, dramaTable) {
			used, _ = db.Model(dramaTable).Where("type_id", id).WhereOr("type_id_1", id).Count()
		}
		if used == 0 {
			if _, err := db.Model(table).Where("type_id", id).Delete(); err != nil {
				return err
			}
		} else {
			if _, err := db.Model(table).Where("type_id", id).Data(g.Map{"type_status": 0}).Update(); err != nil {
				return err
			}
		}
	}
	return syncDefaultDramaCategories(db, table)
}

func syncDefaultDramaCategories(db gdb.DB, table string) error {
	for i, item := range dramaCategoriesV2Legacy {
		_, err := db.Model(table).
			Where("type_mid", 13).
			Where("type_name", item.Name).
			Data(g.Map{
				"type_en":     item.En,
				"type_sort":   i + 1,
				"type_pid":    0,
				"type_status": 1,
				"type_extend": dramaTypeExtend(item.Class),
			}).
			Update()
		if err != nil {
			return err
		}
	}
	return nil
}

// migrateDramaCategoriesV3 ensures the canonical drama categories include AI剧 and
// refreshes class/extend config for existing canonical categories.

func migrateDramaCategoriesV4(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}
	count, err := db.Model(table).Where("type_mid", 13).Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	// Ensure requested drama categories exist; keep existing rows to avoid breaking data references.
	for i, item := range defaultDramaCategories {
		exists, err := db.Model(table).Where("type_mid", 13).Where("type_name", item.Name).Count()
		if err != nil {
			return err
		}
		if exists > 0 {
			_, _ = db.Model(table).Where("type_mid", 13).Where("type_name", item.Name).Data(g.Map{
				"type_en":     item.En,
				"type_sort":   i + 1,
				"type_pid":    0,
				"type_status": 1,
				"type_extend": dramaTypeExtend(item.Class),
			}).Update()
			continue
		}
		_, err = db.Model(table).Insert(g.Map{
			"type_name":   item.Name,
			"type_en":     item.En,
			"type_sort":   i + 1,
			"type_mid":    13,
			"type_pid":    0,
			"type_status": 1,
			"type_extend": dramaTypeExtend(item.Class),
		})
		if err != nil {
			return err
		}
	}
	return nil
}
func migrateDramaCategoriesV3(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}

	count, err := db.Model(table).Where("type_mid", 13).Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}

	for i, item := range dramaCategoriesV2Legacy {
		record, _ := db.Model(table).Where("type_mid", 13).Where("type_name", item.Name).One()
		if record == nil && item.Name == "AI剧" {
			// best-effort match by legacy/custom en
			record, _ = db.Model(table).Where("type_mid", 13).Where("type_en", item.En).One()
		}
		if record == nil {
			// only auto-create missing AI剧 for existing drama-type installs; do not force-create others unexpectedly
			if item.Name != "AI剧" {
				continue
			}
			_, err = db.Model(table).Insert(g.Map{
				"type_name":   item.Name,
				"type_en":     item.En,
				"type_sort":   i + 1,
				"type_mid":    13,
				"type_pid":    0,
				"type_status": 1,
				"type_extend": dramaTypeExtend(item.Class),
			})
			if err != nil {
				return err
			}
			continue
		}
		_, err = db.Model(table).Where("type_id", record["type_id"].Int()).Data(g.Map{
			"type_name":   item.Name,
			"type_en":     item.En,
			"type_sort":   i + 1,
			"type_pid":    0,
			"type_status": 1,
			"type_extend": dramaTypeExtend(item.Class),
		}).Update()
		if err != nil {
			return err
		}
	}
	return nil
}

func migrateDramaCategoriesV5(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}
	count, err := db.Model(table).Where("type_mid", 13).Count()
	if err != nil || count == 0 {
		return err
	}

	class := "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"
	extend := dramaTypeExtend(class)

	// Prefer existing "剧集"; else reuse type_id=1 when it's a drama type; else first drama type.
	var jujiID int
	rec, _ := db.Model(table).Where("type_mid", 13).Where("type_name", "剧集").One()
	if rec != nil {
		jujiID = rec["type_id"].Int()
	}
	if jujiID == 0 {
		rec1, _ := db.Model(table).Where("type_mid", 13).Where("type_id", 1).One()
		if rec1 != nil {
			jujiID = 1
		}
	}
	if jujiID == 0 {
		first, _ := db.Model(table).Where("type_mid", 13).OrderAsc("type_id").One()
		if first != nil {
			jujiID = first["type_id"].Int()
		}
	}
	if jujiID == 0 {
		res, err := db.Model(table).Insert(g.Map{
			"type_name": "剧集", "type_en": "juji", "type_sort": 1, "type_mid": 13,
			"type_pid": 0, "type_status": 1, "type_extend": extend,
		})
		if err != nil {
			return err
		}
		id64, _ := res.LastInsertId()
		jujiID = int(id64)
	}
	if jujiID > 0 {
		if _, err := db.Model(table).Where("type_id", jujiID).Data(g.Map{
			"type_name": "剧集", "type_en": "juji", "type_sort": 1, "type_pid": 0,
			"type_status": 1, "type_extend": extend,
		}).Update(); err != nil {
			return err
		}
	}

	// Disable other drama categories and repoint drama rows to 剧集 to avoid orphaned data.
	rows, err := db.Model(table).Where("type_mid", 13).WhereNot("type_id", jujiID).All()
	if err != nil {
		return err
	}
	oldIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		id := row["type_id"].Int()
		if id > 0 {
			oldIDs = append(oldIDs, id)
		}
	}
	if len(oldIDs) > 0 {
		dramaTable := prefix + "drama"
		if tableExists(ctx, db, dramaTable) {
			if tableHasColumn(ctx, db, dramaTable, "type_id") {
				_, _ = db.Model(dramaTable).WhereIn("type_id", oldIDs).Data(g.Map{"type_id": jujiID}).Update()
			}
			if tableHasColumn(ctx, db, dramaTable, "type_id_1") {
				_, _ = db.Model(dramaTable).WhereIn("type_id_1", oldIDs).Data(g.Map{"type_id_1": 0}).Update()
			}
		}
		if _, err := db.Model(table).WhereIn("type_id", oldIDs).Data(g.Map{"type_status": 0}).Update(); err != nil {
			return err
		}
	}
	return nil
}

func migrateDramaCategoriesV6(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		table = prefix + "drama_type"
	}
	if !tableExists(ctx, db, table) {
		return nil
	}
	// Ensure 剧集 exists (reuse V5).
	if err := migrateDramaCategoriesV5(ctx, db, prefix); err != nil {
		return err
	}
	rec, _ := db.Model(table).Where("type_mid", 13).Where("type_name", "剧集").One()
	if rec == nil {
		return nil
	}
	jujiID := rec["type_id"].Int()
	if jujiID <= 0 {
		return nil
	}
	rows, err := db.Model(table).Where("type_mid", 13).WhereNot("type_id", jujiID).All()
	if err != nil {
		return err
	}
	oldIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		if id := row["type_id"].Int(); id > 0 {
			oldIDs = append(oldIDs, id)
		}
	}
	if len(oldIDs) == 0 {
		return nil
	}
	dramaTable := prefix + "drama"
	if tableExists(ctx, db, dramaTable) {
		if tableHasColumn(ctx, db, dramaTable, "type_id") {
			_, _ = db.Model(dramaTable).WhereIn("type_id", oldIDs).Data(g.Map{"type_id": jujiID}).Update()
		}
		if tableHasColumn(ctx, db, dramaTable, "type_id_1") {
			_, _ = db.Model(dramaTable).WhereIn("type_id_1", oldIDs).Data(g.Map{"type_id_1": 0}).Update()
		}
	}
	_, err = db.Model(table).Where("type_mid", 13).WhereIn("type_id", oldIDs).Delete()
	return err
}

func migrateIdsappUpdateColumns(ctx context.Context, db gdb.DB, prefix string) error {
	t := prefix + "idsapp_update"
	if !tableExists(ctx, db, t) {
		return nil
	}
	if err := addColumnIfMissing(ctx, db, t, "browser_download_url", "VARCHAR(500) NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, t, "update_platform", "int(2) NULL DEFAULT 1 COMMENT '0全部1安卓2苹果'"); err != nil {
		return err
	}
	return nil
}

func migrateSplitTypeTablePerModule(ctx context.Context, db gdb.DB, prefix string) error {
	modules := []struct {
		mid   int
		table string
		data  string
	}{
		{1, prefix + "vod_type", prefix + "vod"},
		{2, prefix + "art_type", prefix + "art"},
		{8, prefix + "actor_type", prefix + "actor"},
		{9, prefix + "role_type", prefix + "role"},
		{11, prefix + "website_type", prefix + "website"},
		{12, prefix + "manga_type", prefix + "manga"},
		{13, prefix + "drama_type", prefix + "drama"},
	}
	for _, m := range modules {
		if err := ensureModuleTypeTable(ctx, db, m.table, m.mid); err != nil {
			return err
		}
	}

	oldType := prefix + "type"
	if !tableExists(ctx, db, oldType) {
		return nil
	}

	for _, m := range modules {
		rows, err := db.Model(oldType).Where("type_mid", m.mid).OrderAsc("type_id").All()
		if err != nil || len(rows) == 0 {
			continue
		}
		// Skip if target already has data (idempotent safety).
		cnt, _ := db.Model(m.table).Count()
		if cnt > 0 {
			continue
		}

		// Build old->new id mapping in type_id order.
		idMap := map[int]int{}
		nextID := 1
		for _, row := range rows {
			oldID := row["type_id"].Int()
			if oldID <= 0 {
				continue
			}
			idMap[oldID] = nextID
			nextID++
		}

		// Insert into module table with remapped IDs.
		for _, row := range rows {
			oldID := row["type_id"].Int()
			newID := idMap[oldID]
			if newID <= 0 {
				continue
			}
			oldPID := row["type_pid"].Int()
			newPID := 0
			if oldPID > 0 {
				if mapped, ok := idMap[oldPID]; ok {
					newPID = mapped
				}
			}
			data := g.Map{
				"type_id":         newID,
				"type_name":       row["type_name"].String(),
				"type_en":         row["type_en"].String(),
				"type_sort":       row["type_sort"].Int(),
				"type_mid":        m.mid,
				"type_pid":        newPID,
				"type_status":     row["type_status"].Int(),
				"type_tpl":        row["type_tpl"].String(),
				"type_tpl_list":   row["type_tpl_list"].String(),
				"type_tpl_detail": row["type_tpl_detail"].String(),
				"type_tpl_play":   row["type_tpl_play"].String(),
				"type_tpl_down":   row["type_tpl_down"].String(),
				"type_key":        row["type_key"].String(),
				"type_des":        row["type_des"].String(),
				"type_title":      row["type_title"].String(),
				"type_union":      row["type_union"].String(),
				"type_extend":     row["type_extend"].String(),
				"type_logo":       row["type_logo"].String(),
				"type_pic":        row["type_pic"].String(),
				"type_jumpurl":    row["type_jumpurl"].String(),
			}
			if _, err := db.Model(m.table).Data(data).Insert(); err != nil {
				return fmt.Errorf("migrate type %s old_id=%d: %w", m.table, oldID, err)
			}
		}

		// Remap content table type_id/type_id_1.
		if tableExists(ctx, db, m.data) {
			for oldID, newID := range idMap {
				if oldID == newID {
					continue
				}
				if _, err := db.Exec(ctx, fmt.Sprintf("UPDATE %s SET type_id=%d WHERE type_id=%d", quoteIdentifier(m.data), newID, oldID)); err != nil {
					return err
				}
				if _, err := db.Exec(ctx, fmt.Sprintf("UPDATE %s SET type_id_1=%d WHERE type_id_1=%d", quoteIdentifier(m.data), newID, oldID)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func ensureModuleTypeTable(ctx context.Context, db gdb.DB, table string, mid int) error {
	if tableExists(ctx, db, table) {
		return nil
	}
	sql := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s ("+
		"`type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,"+
		"`type_name` varchar(60) NOT NULL DEFAULT '',"+
		"`type_en` varchar(60) NOT NULL DEFAULT '',"+
		"`type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',"+
		"`type_mid` smallint(6) unsigned NOT NULL DEFAULT '%d',"+
		"`type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',"+
		"`type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',"+
		"`type_tpl` varchar(30) NOT NULL DEFAULT '',"+
		"`type_tpl_list` varchar(30) NOT NULL DEFAULT '',"+
		"`type_tpl_detail` varchar(30) NOT NULL DEFAULT '',"+
		"`type_tpl_play` varchar(30) NOT NULL DEFAULT '',"+
		"`type_tpl_down` varchar(30) NOT NULL DEFAULT '',"+
		"`type_key` varchar(255) NOT NULL DEFAULT '',"+
		"`type_des` varchar(255) NOT NULL DEFAULT '',"+
		"`type_title` varchar(255) NOT NULL DEFAULT '',"+
		"`type_union` varchar(255) NOT NULL DEFAULT '',"+
		"`type_extend` text NOT NULL,"+
		"`type_logo` varchar(255) NOT NULL DEFAULT '',"+
		"`type_pic` varchar(1024) NOT NULL DEFAULT '',"+
		"`type_jumpurl` varchar(150) NOT NULL DEFAULT '',"+
		"PRIMARY KEY (`type_id`),"+
		"KEY `type_sort` (`type_sort`),"+
		"KEY `type_pid` (`type_pid`),"+
		"KEY `type_name` (`type_name`),"+
		"KEY `type_en` (`type_en`),"+
		"KEY `type_mid` (`type_mid`)"+
		") ENGINE=MyISAM DEFAULT CHARSET=utf8", quoteIdentifier(table), mid)
	_, err := db.Exec(ctx, sql)
	return err
}

func migratePrefixIdsappTables(ctx context.Context, db gdb.DB, prefix string) error {
	if prefix == "" {
		return nil
	}
	tables := []string{
		"idsapp_advert",
		"idsapp_config",
		"idsapp_request_update",
		"idsapp_update",
		"idsapp_user",
		"idsapp_user_find",
		"idsapp_user_suggest",
		"idsapp_vod_collect",
		"idsapp_vod_comment",
		"idsapp_vod_danmu",
		"idsapp_mac_user_extra",
		"idsapp_user_notice",
		"idsapp_watch_reward_ad_logs",
		"idsapp_vod_third_report",
		"idsapp_invite_logs",
		"idsapp_watch_room",
		"idsapp_feedback",
		"idsapp_custom_menu",
		"idsapp_player_parse",
		"idsapp_danmu",
	}
	for _, t := range tables {
		oldName := t
		newName := prefix + t
		if oldName == newName {
			continue
		}
		if tableExists(ctx, db, newName) || !tableExists(ctx, db, oldName) {
			continue
		}
		if _, err := db.Exec(ctx, fmt.Sprintf("RENAME TABLE `%s` TO `%s`", oldName, newName)); err != nil {
			return err
		}
	}
	return nil
}

func migrateNovelTypeExtendClass(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "art_type"
	if !tableExists(ctx, db, table) {
		return nil
	}
	names := []string{"玄幻", "都市", "言情", "穿越", "青春", "仙侠", "灵异", "悬疑", "历史", "军事", "游戏", "竞技", "科幻", "职场", "官场", "现言", "审美", "网游", "武侠", "侦探"}
	emptyExt := `{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}`

	// 仅当还是默认 男频/女频 结构时做替换，避免覆盖用户自定义分类
	records, err := db.Model(table).OrderAsc("type_id").All()
	if err != nil {
		return err
	}
	isDefault := false
	if len(records) == 2 {
		n1 := strings.TrimSpace(records[0]["type_name"].String())
		n2 := strings.TrimSpace(records[1]["type_name"].String())
		if (n1 == "男频" && n2 == "女频") || (n1 == "爱情" && n2 == "都市") {
			isDefault = true
		}
	}
	if !isDefault {
		oldDefaults := [][]string{
			{"爱情", "都市", "青春", "奇幻", "武侠", "古装", "科幻", "猎奇"},
			{"爱情", "都市", "青春", "奇幻", "武侠", "古装", "科幻", "猎奇", "竞技", "传奇", "逆袭", "军旅", "家庭", "喜剧", "悬疑", "谋权", "革命", "现实", "刑侦", "民国", "IP改编", "动作", "犯罪", "冒险", "恐怖", "动画", "战争", "灾难"},
		}
		for _, def := range oldDefaults {
			if len(records) != len(def) {
				continue
			}
			ok := true
			for i, n := range def {
				if strings.TrimSpace(records[i]["type_name"].String()) != n {
					ok = false
					break
				}
			}
			if ok {
				isDefault = true
				break
			}
		}
	}
	if !isDefault {
		// 非默认结构：只把扩展分类清空（按用户要求）
		for _, rec := range records {
			ext := strings.TrimSpace(rec["type_extend"].String())
			m := map[string]interface{}{}
			if ext != "" {
				_ = json.Unmarshal([]byte(ext), &m)
			}
			if m == nil {
				m = map[string]interface{}{}
			}
			m["class"] = ""
			b, _ := json.Marshal(m)
			_, _ = db.Model(table).Where("type_id", rec["type_id"].Int()).Data(g.Map{"type_extend": string(b)}).Update()
		}
		return nil
	}

	// 默认结构：复用前两个ID（保留已有文章关联），新增剩余分类
	for i, name := range names {
		id := i + 1
		en := fmt.Sprintf("cat%d", id)
		existing, _ := db.Model(table).Where("type_id", id).One()
		if existing != nil {
			_, _ = db.Model(table).Where("type_id", id).Data(g.Map{
				"type_name":   name,
				"type_en":     en,
				"type_sort":   id,
				"type_extend": emptyExt,
			}).Update()
		} else {
			_, _ = db.Model(table).Data(g.Map{
				"type_id":         id,
				"type_name":       name,
				"type_en":         en,
				"type_sort":       id,
				"type_mid":        2,
				"type_pid":        0,
				"type_status":     1,
				"type_tpl":        "type.html",
				"type_tpl_list":   "show.html",
				"type_tpl_detail": "detail.html",
				"type_tpl_play":   "play.html",
				"type_tpl_down":   "down.html",
				"type_key":        "",
				"type_des":        "",
				"type_title":      "",
				"type_union":      "",
				"type_extend":     emptyExt,
				"type_logo":       "",
				"type_pic":        "",
				"type_jumpurl":    "",
			}).Insert()
		}
	}
	// 若旧数据有多余行（不应出现），清空其extend.class
	all, _ := db.Model(table).OrderAsc("type_id").All()
	for _, rec := range all {
		ext := strings.TrimSpace(rec["type_extend"].String())
		m := map[string]interface{}{}
		if ext != "" {
			_ = json.Unmarshal([]byte(ext), &m)
		}
		if m == nil {
			m = map[string]interface{}{}
		}
		if fmt.Sprint(m["class"]) != "" {
			m["class"] = ""
			b, _ := json.Marshal(m)
			_, _ = db.Model(table).Where("type_id", rec["type_id"].Int()).Data(g.Map{"type_extend": string(b)}).Update()
		}
	}
	return nil
}

func migrateClearDramaTypeExtendArea(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "drama_type"
	if !tableExists(ctx, db, table) {
		// legacy single-table installs
		table = prefix + "type"
		if !tableExists(ctx, db, table) {
			return nil
		}
	}
	q := db.Model(table)
	if table == prefix+"type" {
		q = q.Where("type_mid", 13)
	}
	records, err := q.All()
	if err != nil {
		return err
	}
	for _, rec := range records {
		ext := strings.TrimSpace(rec["type_extend"].String())
		if ext == "" {
			continue
		}
		m := map[string]interface{}{}
		if err := json.Unmarshal([]byte(ext), &m); err != nil {
			continue
		}
		area, _ := m["area"].(string)
		if strings.TrimSpace(area) == "" {
			continue
		}
		m["area"] = ""
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		_, _ = db.Model(table).Where("type_id", rec["type_id"].Int()).Data(g.Map{"type_extend": string(b)}).Update()
	}
	return nil
}

func migrateLegacyVodPrefixColumnsForMangaArt(ctx context.Context, db gdb.DB, prefix string) error {
	// Fix legacy installs where manga/art tables were created with vod_* column names.
	type pair struct {
		table  string
		oldPre string
		newPre string
	}
	pairs := []pair{
		{table: prefix + "manga", oldPre: "vod_", newPre: "manga_"},
		{table: prefix + "art", oldPre: "vod_", newPre: "art_"},
	}
	for _, p := range pairs {
		if !tableExists(ctx, db, p.table) {
			continue
		}
		rows, err := db.Query(ctx,
			"SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT, EXTRA, COLUMN_COMMENT FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME LIKE ? ORDER BY ORDINAL_POSITION",
			p.table, p.oldPre+"%")
		if err != nil || len(rows) == 0 {
			continue
		}
		for _, row := range rows {
			oldName := row["COLUMN_NAME"].String()
			if !strings.HasPrefix(oldName, p.oldPre) {
				continue
			}
			newName := p.newPre + strings.TrimPrefix(oldName, p.oldPre)
			if tableHasColumn(ctx, db, p.table, newName) {
				continue
			}
			colType := row["COLUMN_TYPE"].String()
			if colType == "" {
				continue
			}
			nullable := "NOT NULL"
			if strings.ToUpper(row["IS_NULLABLE"].String()) == "YES" {
				nullable = "NULL"
			}
			def := ""
			if v, ok := row["COLUMN_DEFAULT"]; ok && v != nil {
				d := v.String()
				// keep DEFAULT NULL / numeric / string defaults
				if strings.EqualFold(d, "NULL") {
					def = " DEFAULT NULL"
				} else if d != "" {
					// numeric?
					if _, err := fmt.Sscanf(d, "%f", new(float64)); err == nil && !strings.ContainsAny(d, "'\\") {
						def = " DEFAULT " + d
					} else {
						def = " DEFAULT '" + strings.ReplaceAll(d, "'", "''") + "'"
					}
				}
			} else if nullable == "NULL" {
				def = " DEFAULT NULL"
			}
			extra := strings.ToUpper(row["EXTRA"].String())
			extraSQL := ""
			if strings.Contains(extra, "AUTO_INCREMENT") {
				extraSQL = " AUTO_INCREMENT"
			}
			comment := row["COLUMN_COMMENT"].String()
			commentSQL := ""
			if comment != "" {
				commentSQL = " COMMENT '" + strings.ReplaceAll(comment, "'", "''") + "'"
			}
			sql := fmt.Sprintf("ALTER TABLE %s CHANGE COLUMN %s %s %s %s%s%s%s",
				quoteIdentifier(p.table),
				quoteIdentifier(oldName),
				quoteIdentifier(newName),
				colType,
				nullable,
				def,
				extraSQL,
				commentSQL,
			)
			if _, err := db.Exec(ctx, sql); err != nil {
				g.Log().Warningf(ctx, "migration rename %s.%s -> %s failed: %v", p.table, oldName, newName, err)
				continue
			}
			g.Log().Infof(ctx, "migration renamed column %s.%s -> %s", p.table, oldName, newName)
		}
	}
	return nil
}

func migrateNovelMangaChapterColumnsToLongtext(ctx context.Context, db gdb.DB, prefix string) error {
	alter := []struct {
		table  string
		column string
		def    string
	}{
		{prefix + "art", "art_play_from", "LONGTEXT NULL COMMENT '小说播放源(JSON格式)'"},
		{prefix + "art", "art_play_url", "LONGTEXT NULL COMMENT '小说章节地址(兼容字段)'"},
		{prefix + "art", "art_play_server", "LONGTEXT NULL COMMENT '小说播放源服务器(兼容字段)'"},
		{prefix + "art", "art_play_note", "LONGTEXT NULL COMMENT '小说播放源备注(兼容字段)'"},
		{prefix + "art", "art_chapter_from", "LONGTEXT NULL COMMENT '小说源(JSON格式)'"},
		{prefix + "art", "art_chapter_url", "LONGTEXT NULL COMMENT '小说章节地址(兼容字段)'"},
		{prefix + "art", "art_chapter_note", "LONGTEXT NULL COMMENT '小说源备注(兼容字段)'"},
		{prefix + "manga", "manga_chapter_from", "LONGTEXT NULL COMMENT '章节来源'"},
		{prefix + "manga", "manga_chapter_url", "LONGTEXT NULL COMMENT '章节URL列表'"},
		{prefix + "manga", "manga_chapter_note", "LONGTEXT NULL COMMENT '章节备注(采集)'"},
	}
	for _, a := range alter {
		if !tableExists(ctx, db, a.table) || !tableHasColumn(ctx, db, a.table, a.column) {
			continue
		}
		sql := fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s", quoteIdentifier(a.table), quoteIdentifier(a.column), a.def)
		if _, err := db.Exec(ctx, sql); err != nil {
			return fmt.Errorf("migration enlarge column %s.%s failed: %w", a.table, a.column, err)
		}
	}
	return nil
}

func migrateEnlargeNovelMangaChapterColumns(ctx context.Context, db gdb.DB, prefix string) error {
	alter := []struct {
		table  string
		column string
		def    string
	}{
		{prefix + "art", "art_chapter_from", "MEDIUMTEXT NULL COMMENT '小说源(JSON格式)'"},
		{prefix + "art", "art_chapter_url", "MEDIUMTEXT NULL COMMENT '小说章节地址(兼容字段)'"},
		{prefix + "art", "art_chapter_note", "MEDIUMTEXT NULL COMMENT '小说源备注(兼容字段)'"},
		{prefix + "manga", "manga_chapter_from", "MEDIUMTEXT NULL COMMENT '章节来源'"},
	}
	for _, a := range alter {
		if !tableExists(ctx, db, a.table) || !tableHasColumn(ctx, db, a.table, a.column) {
			continue
		}
		sql := fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s", quoteIdentifier(a.table), quoteIdentifier(a.column), a.def)
		if _, err := db.Exec(ctx, sql); err != nil {
			g.Log().Warningf(ctx, "migration enlarge column %s.%s failed: %v", a.table, a.column, err)
		}
	}
	return nil
}
