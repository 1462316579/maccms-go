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

// defaultDramaCategories is the canonical short-drama category tree. The
// Class field becomes type_extend.class and is used by collection/class filters.
var defaultDramaCategories = []struct {
	Name  string
	En    string
	Class string
}{
	{
		Name: "真人剧", En: "zhenrenju",
		Class: "爱情,年代,逆袭,传奇,成长,家庭,家族,萌宝,悬疑,惊悚,恐怖,志怪,古装,玄幻,奇幻,都市,青春,喜剧,科幻,灾难,战争,综艺,剧情,动作,冒险",
	},
	{
		Name: "漫剧", En: "manju",
		Class: "玄幻,剧情,奇幻,科幻,冒险,动作,综艺,爱情,年代,逆袭,传奇,成长,家庭,萌宝,悬疑,惊悚,恐怖,志怪,古装,都市,青春,喜剧,灾难,战争,魔幻",
	},
	{
		Name: "AI剧", En: "aiju",
		Class: "玄幻,剧情,奇幻,科幻,冒险,动作,爱情,年代,逆袭,传奇,成长,家庭,萌宝,悬疑,惊悚,恐怖,志怪,古装,都市,青春,喜剧,灾难,战争,魔幻",
	},
}

// legacyDramaSeedEn values were inserted by the first version of
// migrateDramaCategories. migrateDramaCategoriesV2 converts/removes them.
var legacyDramaSeedEn = []string{
	"dushiqinggan", "tianchonglianai", "nixishuangju", "haomenzongcai",
	"guzhuangyanqing", "xuanyituili", "jiatinglunli", "xijigaoxiao",
	"kehuanqihuan", "qitaduanju",
}

func dramaTypeExtend(class string) string {
	return `{"class":"` + class + `","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}`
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
	_, err := db.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s)
		SELECT %s
		FROM %s v INNER JOIN %s t ON t.type_id = v.type_id AND t.type_mid = 13
		WHERE NOT EXISTS (SELECT 1 FROM %s d WHERE d.vod_id = v.vod_id)`,
		quoteIdentifier(dramaTable), columns, strings.Join(selects, ", "),
		quoteIdentifier(prefix+"vod"), quoteIdentifier(prefix+"type"), quoteIdentifier(dramaTable)))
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

// migrateClearSeededTaskDefaults removes the demo tasks/milestones that older
// installs shipped with. The task center is empty until administrators create
// tasks in the backend, and all data comes from /v1/task/* at runtime.
func migrateClearSeededTaskDefaults(ctx context.Context, db gdb.DB, prefix string) error {
	statements := []string{
		fmt.Sprintf("DELETE FROM %s WHERE task_action IN ('daily_sign','watch_vod','share_vod','post_comment','bind_phone','bind_email','set_portrait','complete_profile','first_pay')",
			quoteIdentifier(prefix+"task")),
		fmt.Sprintf("DELETE FROM %s WHERE milestone_name IN ('连续签到3天','连续签到10天','连续签到20天','连续签到35天','连续签到55天','连续签到85天')",
			quoteIdentifier(prefix+"sign_milestone")),
	}
	for _, stmt := range statements {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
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

// migrateDramaCategoriesV2 把旧版默认短剧分类转换成“真人剧/漫剧/AI剧”三类。
// 只会处理旧迁移写入的固定 type_en 或目标分类名，不会动用户自建分类。
func migrateDramaCategoriesV2(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "type"
	if !tableExists(ctx, db, table) {
		return nil
	}

	// 目标分类已经齐全时，只校正扩展分类/排序，保证与当前定义一致。
	allPresent := true
	for _, item := range defaultDramaCategories {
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
	for i, item := range defaultDramaCategories {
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
	targetNames := make(map[string]bool, len(defaultDramaCategories))
	for _, item := range defaultDramaCategories {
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
	for i, item := range defaultDramaCategories {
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
