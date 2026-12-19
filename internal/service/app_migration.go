package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"maccms-go/internal/config"
)

// MigrateAppUserTables moves legacy APP-only favorite/like records into the
// PHP-compatible `ulog` table. It is intentionally idempotent and best-effort:
// a failure must never prevent the server from starting.
//
// The old `user_favorites` / `user_digg` tables are kept for installations that
// still share data with older Go builds; new writes no longer touch them.
func MigrateAppUserTables(ctx context.Context) {
	db, err := GetDB()
	if err != nil || db == nil {
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	favorites := quoteIdentifier(prefix + "user_favorites")
	digg := quoteIdentifier(prefix + "user_digg")
	ulog := quoteIdentifier(prefix + "ulog")
	comment := quoteIdentifier(prefix + "comment")
	gbook := quoteIdentifier(prefix + "gbook")
	migrateCommunityPostTable(ctx, db, prefix)
	migrateDramaTypeDefaults(ctx, db, prefix)
	migrateUserRewardColumns(ctx, db, prefix)
	migrateDefaultWatchAdTasks(ctx, db, prefix)

	if tableExists(ctx, db, prefix+"user_favorites") {
		sql := fmt.Sprintf(`
INSERT INTO %s (user_id, ulog_mid, ulog_type, ulog_rid, ulog_time)
SELECT f.user_id, 1, 2, f.vod_id, f.create_time
FROM %s f
WHERE NOT EXISTS (
  SELECT 1 FROM %s u
  WHERE u.user_id = f.user_id AND u.ulog_mid = 1
    AND u.ulog_type = 2 AND u.ulog_rid = f.vod_id
)`, ulog, favorites, ulog)
		if _, err := db.Exec(ctx, sql); err != nil {
			// Logged by the caller bootstrap as a warning; do not stop startup.
			_ = err
		}
	}

	if tableExists(ctx, db, prefix+"user_digg") {
		sql := fmt.Sprintf(`
INSERT INTO %s (user_id, ulog_mid, ulog_type, ulog_rid, ulog_time)
SELECT d.user_id, 1, 6, d.vod_id, d.create_time
FROM %s d
WHERE d.digg_type = 1 AND NOT EXISTS (
  SELECT 1 FROM %s u
  WHERE u.user_id = d.user_id AND u.ulog_mid = 1
    AND u.ulog_type = 6 AND u.ulog_rid = d.vod_id
)`, ulog, digg, ulog)
		_, _ = db.Exec(ctx, sql)
	}

	// Old APP comments were written to gbook by mistake. Copy them into the
	// real comment table once, matching on content+user+time to avoid dupes.
	if tableExists(ctx, db, prefix+"gbook") && tableExists(ctx, db, prefix+"comment") {
		sql := fmt.Sprintf(`
INSERT INTO %s (comment_mid, comment_rid, comment_pid, user_id,
                comment_status, comment_name, comment_ip, comment_time,
                comment_content, comment_up, comment_down)
SELECT 1, g.gbook_rid, g.gbook_pid, g.user_id,
       g.gbook_status, g.gbook_name, g.gbook_ip, g.gbook_time,
       g.gbook_content, g.gbook_up, g.gbook_down
FROM %s g
WHERE NOT EXISTS (
  SELECT 1 FROM %s c
  WHERE c.comment_rid = g.gbook_rid AND c.user_id = g.user_id
    AND c.comment_time = g.gbook_time AND c.comment_content = g.gbook_content
)`, comment, gbook, comment)
		_, _ = db.Exec(ctx, sql)
	}
}

func tableExists(ctx context.Context, db gdb.DB, name string) bool {
	rows, err := db.Query(ctx,
		"SELECT COUNT(*) AS cnt FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?",
		name)
	return err == nil && len(rows) > 0 && rows[0]["cnt"].Int() > 0
}

func quoteIdentifier(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func migrateCommunityPostTable(ctx context.Context, db gdb.DB, prefix string) {
	table := quoteIdentifier(prefix + "community_post")
	sql := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
  post_id INT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id INT UNSIGNED NOT NULL DEFAULT 0,
  post_type VARCHAR(20) NOT NULL DEFAULT 'daily',
  post_title VARCHAR(255) NOT NULL DEFAULT '',
  post_content TEXT,
  post_images TEXT,
  share_type VARCHAR(20) NOT NULL DEFAULT '',
  share_id INT UNSIGNED NOT NULL DEFAULT 0,
  share_title VARCHAR(255) NOT NULL DEFAULT '',
  share_pic VARCHAR(500) NOT NULL DEFAULT '',
  share_url VARCHAR(1000) NOT NULL DEFAULT '',
  post_status TINYINT NOT NULL DEFAULT 1,
  post_up INT UNSIGNED NOT NULL DEFAULT 0,
  post_down INT UNSIGNED NOT NULL DEFAULT 0,
  comment_num INT UNSIGNED NOT NULL DEFAULT 0,
  post_time INT UNSIGNED NOT NULL DEFAULT 0,
  post_update_time INT UNSIGNED NOT NULL DEFAULT 0,
  post_ip VARCHAR(64) NOT NULL DEFAULT '',
  user_name VARCHAR(100) NOT NULL DEFAULT '',
  user_avatar VARCHAR(500) NOT NULL DEFAULT '',
  PRIMARY KEY (post_id),
  KEY idx_user_id (user_id),
  KEY idx_post_type (post_type),
  KEY idx_post_status (post_status),
  KEY idx_post_time (post_time),
  KEY idx_share (share_type, share_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`, table)
	_, _ = db.Exec(ctx, sql)
}

func migrateDefaultWatchAdTasks(ctx context.Context, db gdb.DB, prefix string) {
	tableName := prefix + "task"
	if !tableExists(ctx, db, tableName) {
		return
	}
	table := quoteIdentifier(tableName)
	now := time.Now().Unix()
	tasks := []map[string]interface{}{
		{"task_name": "观看广告获取会员", "task_desc": "观看激励广告后可领取会员奖励", "task_action": "watch_ad_member", "task_points": 1, "task_type": 1, "task_target": 1, "task_sort": 90, "task_status": 0},
		{"task_name": "观看广告获取积分", "task_desc": "观看激励广告后可领取积分奖励", "task_action": "watch_ad_points", "task_points": 10, "task_type": 1, "task_target": 1, "task_sort": 91, "task_status": 0},
		{"task_name": "观看广告获取积分(2)", "task_desc": "观看激励广告后可领取积分奖励", "task_action": "watch_ad_points_2", "task_points": 20, "task_type": 1, "task_target": 2, "task_sort": 92, "task_status": 0},
		{"task_name": "观看广告获取积分(3)", "task_desc": "观看激励广告后可领取积分奖励", "task_action": "watch_ad_points_3", "task_points": 30, "task_type": 1, "task_target": 3, "task_sort": 93, "task_status": 0},
	}
	for _, t := range tasks {
		action := t["task_action"].(string)
		row, err := db.Query(ctx, fmt.Sprintf("SELECT task_id FROM %s WHERE task_action=? LIMIT 1", table), action)
		if err == nil && len(row) > 0 {
			continue
		}
		_, _ = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (task_name,task_desc,task_action,task_points,task_type,task_target,task_sort,task_status,task_icon,task_time,task_update_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)", table),
			t["task_name"], t["task_desc"], t["task_action"], t["task_points"], t["task_type"], t["task_target"], t["task_sort"], t["task_status"], "", now, now)
	}
}

func migrateUserRewardColumns(ctx context.Context, db gdb.DB, prefix string) {
	tableName := prefix + "user"
	if !tableExists(ctx, db, tableName) {
		return
	}
	table := quoteIdentifier(tableName)
	// best-effort: ignore errors if column already exists
	_, _ = db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN user_noad_end_time INT UNSIGNED NOT NULL DEFAULT 0", table))
}

func migrateDramaTypeDefaults(ctx context.Context, db gdb.DB, prefix string) {
	tableName := prefix + "drama_type"
	if !tableExists(ctx, db, tableName) {
		return
	}
	table := quoteIdentifier(tableName)
	classList := "都市,复仇,乡村,伦理,正能量,家庭,异能,古装,职场,年代,修仙,言情,爱情,玄幻,神豪,悬疑,高武,民国,奇幻,喜剧,末世,传统文化,娱乐圈,虐恋,灵异,宅斗,宫斗,青春,科幻,诡异,游戏,强者回归,后悔流,古代,仙侠,惊悚,冒险,解说,战争"
	now := time.Now().Unix()

	rows, err := db.Query(ctx, fmt.Sprintf("SELECT type_id,type_name,type_extend FROM %s ORDER BY type_sort ASC, type_id ASC", table))
	if err != nil {
		return
	}

	ensureNames := []string{"真人剧", "AI剧", "漫剧"}
	existingByName := map[string]bool{}
	for _, row := range rows {
		name := strings.TrimSpace(row["type_name"].String())
		if name != "" {
			existingByName[name] = true
		}
	}

	// 如果目标分类都不存在但已有短剧分类，则按排序把前3个重命名为目标分类
	hasAnyTarget := false
	for _, n := range ensureNames {
		if existingByName[n] {
			hasAnyTarget = true
			break
		}
	}
	if !hasAnyTarget && len(rows) > 0 {
		for i, row := range rows {
			if i >= len(ensureNames) {
				break
			}
			id := row["type_id"].Int()
			if id > 0 {
				_, _ = db.Exec(ctx, fmt.Sprintf("UPDATE %s SET type_name=? WHERE type_id=?", table), ensureNames[i], id)
			}
		}
		rows, _ = db.Query(ctx, fmt.Sprintf("SELECT type_id,type_name,type_extend FROM %s ORDER BY type_sort ASC, type_id ASC", table))
		existingByName = map[string]bool{}
		for _, row := range rows {
			name := strings.TrimSpace(row["type_name"].String())
			if name != "" {
				existingByName[name] = true
			}
		}
	}

	// 如果还没有这三个分类，则补齐（不删除已有分类，避免破坏已有数据绑定）
	for i, name := range ensureNames {
		if existingByName[name] {
			continue
		}
		extend := map[string]string{
			"class": classList, "area": "", "lang": "", "year": "",
			"star": "", "director": "", "state": "", "version": "",
		}
		b, _ := json.Marshal(extend)
		_, _ = db.Exec(ctx, fmt.Sprintf("INSERT INTO %s (type_name,type_en,type_sort,type_status,type_mid,type_pid,type_extend) VALUES (?,?,?,?,?,?,?)", table),
			name, strings.ToLower(fmt.Sprintf("drama_%d", i+1)), i+1, 1, 13, 0, string(b))
		existingByName[name] = true
	}

	// 统一刷新所有短剧分类的扩展分类(class)为指定列表
	rows, err = db.Query(ctx, fmt.Sprintf("SELECT type_id,type_extend FROM %s", table))
	if err != nil {
		return
	}
	for _, row := range rows {
		id := row["type_id"].Int()
		if id <= 0 {
			continue
		}
		ext := map[string]string{
			"class": "", "area": "", "lang": "", "year": "",
			"star": "", "director": "", "state": "", "version": "",
		}
		raw := strings.TrimSpace(row["type_extend"].String())
		if raw != "" {
			var m map[string]interface{}
			if json.Unmarshal([]byte(raw), &m) == nil {
				for k := range ext {
					if v, ok := m[k]; ok {
						ext[k] = strings.TrimSpace(fmt.Sprint(v))
					}
				}
			}
		}
		ext["class"] = classList
		b, _ := json.Marshal(ext)
		_, _ = db.Exec(ctx, fmt.Sprintf("UPDATE %s SET type_extend=?, type_status=1 WHERE type_id=?", table), string(b), id)
	}
	_ = now
}

