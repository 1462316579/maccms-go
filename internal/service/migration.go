package service

import (
	"context"
	"fmt"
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
}

func RunMigrations(ctx context.Context) error {
	if ctx == nil {
		ctx = gctx.New()
	}
	db, err := GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("get db: %w", err)
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	if err := ensureMigrationsTable(ctx, db, prefix); err != nil {
		return err
	}

	applied, err := loadAppliedMigrations(ctx, db, prefix)
	if err != nil {
		return err
	}

	sorted := append([]Migration(nil), migrations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	for _, m := range sorted {
		if applied[m.ID] {
			continue
		}
		g.Log().Infof(ctx, "[Migration] applying %s %s", m.ID, m.Name)
		if err := m.Up(ctx, db, prefix); err != nil {
			return fmt.Errorf("migration %s (%s): %w", m.ID, m.Name, err)
		}
		if err := markMigrationApplied(ctx, db, prefix, m); err != nil {
			return fmt.Errorf("record migration %s: %w", m.ID, err)
		}
		g.Log().Infof(ctx, "[Migration] applied %s %s", m.ID, m.Name)
	}

	// Keep app version in config file aligned with binary version when installed.
	if cfg.App.Version != consts.AppVersion {
		cfg.App.Version = consts.AppVersion
		_ = cfg.Save()
	}
	return nil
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
	rows, err := db.Query(ctx, "SHOW COLUMNS FROM "+quoteIdentifier(table)+" LIKE ?", column)
	return err == nil && len(rows) > 0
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

	defaults := []struct {
		name string
		en   string
	}{
		{"都市情感", "dushiqinggan"},
		{"甜宠恋爱", "tianchonglianai"},
		{"逆袭爽剧", "nixishuangju"},
		{"豪门总裁", "haomenzongcai"},
		{"古装言情", "guzhuangyanqing"},
		{"悬疑推理", "xuanyituili"},
		{"家庭伦理", "jiatinglunli"},
		{"喜剧搞笑", "xijigaoxiao"},
		{"科幻奇幻", "kehuanqihuan"},
		{"其他短剧", "qitaduanju"},
	}
	extend := `{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}`
	for i, item := range defaults {
		_, err = db.Model(table).Insert(g.Map{
			"type_name":   item.name,
			"type_en":     item.en,
			"type_sort":   i + 1,
			"type_mid":    13,
			"type_pid":    0,
			"type_status": 1,
			"type_extend": extend,
		})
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
