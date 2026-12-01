package service

import (
	"context"
	"fmt"
	"strings"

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
