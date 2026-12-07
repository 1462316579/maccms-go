package service

import (
	"context"
	"fmt"
	"os"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/mysql/v2"
	"github.com/gogf/gf/v2/database/gdb"

	"maccms-go/internal/config"
)

var db gdb.DB

func GetDB() (gdb.DB, error) {
	if db != nil {
		return db, nil
	}

	cfg := config.GetInstance()
	node := gdb.ConfigNode{
		Type: "mysql",
		Link: fmt.Sprintf("mysql:%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=true&loc=Local",
			cfg.Database.User, cfg.Database.Password, cfg.Database.Host, cfg.Database.Port,
			cfg.Database.Database, cfg.Database.Charset),
		Debug: cfg.App.Debug,
	}
	// Ensure global g.DB() also works (some code paths use it).
	gdb.SetConfigGroup("default", gdb.ConfigGroup{node})

	d, err := gdb.New(node)
	if err != nil {
		return nil, err
	}

	db = d
	return db, nil
}

func TestDBConnection(host string, port int, user, password, database string) error {
	dsn := fmt.Sprintf("mysql:%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=true&loc=Local&timeout=5s&readTimeout=5s&writeTimeout=5s",
		user, password, host, port, database)
	d, err := gdb.New(gdb.ConfigNode{
		Type: "mysql",
		Link: dsn,
	})
	if err != nil {
		return err
	}
	ctx := context.Background()
	_, err = d.Exec(ctx, "select version()")
	return err
}

// CreateDatabase creates a MySQL database if it doesn't exist
func CreateDatabase(host string, port int, user, password, database string) error {
	// Connect without specifying database
	d, err := gdb.New(gdb.ConfigNode{
		Type: "mysql",
		Link: fmt.Sprintf("mysql:%s:%s@tcp(%s:%d)/?charset=utf8mb4&parseTime=true&loc=Local&timeout=5s&readTimeout=5s&writeTimeout=5s",
			user, password, host, port),
	})
	if err != nil {
		return err
	}
	ctx := context.Background()
	dbQuoted := "`" + strings.ReplaceAll(database, "`", "``") + "`"
	_, err = d.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+dbQuoted+" DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")
	return err
}

func ExecuteSQLFile(ctx context.Context, d gdb.DB, filePath string) error {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	return ExecuteSQLContent(ctx, d, string(content))
}

// ExecuteSQLContent executes SQL statements from a string content. Statement
// failures are fatal: silently ignoring them let a partially installed schema
// be reported as a successful installation. All statements are still attempted
// so the returned error lists every problem at once.
func ExecuteSQLContent(ctx context.Context, d gdb.DB, content string) error {
	statements := splitSQL(content)
	failures := make([]string, 0, 5)
	failed := 0
	for i, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := d.Exec(ctx, stmt); err != nil {
			if isIgnorableInstallSQLError(stmt, err) {
				continue
			}
			failed++
			if len(failures) < 5 {
				preview := stmt
				if len(preview) > 120 {
					preview = preview[:120] + "..."
				}
				failures = append(failures, fmt.Sprintf("[%d] %v (SQL: %s)", i+1, err, preview))
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d 条 SQL 执行失败: %s", failed, strings.Join(failures, "; "))
	}
	return nil
}

func isIgnorableInstallSQLError(stmt string, err error) bool {
	msg := strings.ToLower(err.Error())
	upper := strings.ToUpper(strings.TrimSpace(stmt))
	// Re-install/partial install: table/index/column already exists.
	if strings.Contains(msg, "error 1050") || strings.Contains(msg, "already exists") {
		if strings.HasPrefix(upper, "CREATE TABLE") || strings.HasPrefix(upper, "CREATE INDEX") || strings.HasPrefix(upper, "ALTER TABLE") {
			return true
		}
	}
	if strings.Contains(msg, "error 1061") || strings.Contains(msg, "duplicate key name") {
		return true
	}
	if strings.Contains(msg, "error 1060") || strings.Contains(msg, "duplicate column name") {
		return true
	}
	// INSERTs may hit duplicate keys when rerunning install.
	if strings.HasPrefix(upper, "INSERT") && (strings.Contains(msg, "error 1062") || strings.Contains(msg, "duplicate entry")) {
		return true
	}
	// DROP TABLE IF EXISTS should generally not fail, but ignore missing-table on drop.
	if strings.HasPrefix(upper, "DROP TABLE") && (strings.Contains(msg, "error 1051") || strings.Contains(msg, "unknown table")) {
		return true
	}
	return false
}

func splitSQL(sql string) []string {
	var statements []string
	var current strings.Builder
	inComment := false
	inQuote := false
	inDoubleQuote := false
	inBacktick := false

	for i := 0; i < len(sql); i++ {
		ch := sql[i]

		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}

		if !inQuote && !inDoubleQuote && !inBacktick {
			if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
				inComment = true
				i++
				continue
			}
		}

		switch ch {
		case '\'':
			if !inDoubleQuote && !inBacktick {
				inQuote = !inQuote
			}
		case '"':
			if !inQuote && !inBacktick {
				inDoubleQuote = !inDoubleQuote
			}
		case '`':
			if !inQuote && !inDoubleQuote {
				inBacktick = !inBacktick
			}
		}

		if ch == ';' && !inQuote && !inDoubleQuote && !inBacktick {
			statements = append(statements, current.String())
			current.Reset()
		} else {
			current.WriteByte(ch)
		}
	}

	if current.Len() > 0 {
		statements = append(statements, current.String())
	}

	return statements
}

func ResetDB() {
	db = nil
}

var _ context.Context
