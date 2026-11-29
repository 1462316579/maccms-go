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
		ID:   "20261130_000011",
		Name: "ensure_monitor_tables",
		Up:   migrateMonitorTables,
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
