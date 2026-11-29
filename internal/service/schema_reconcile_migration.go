package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

var (
	createTableRe = regexp.MustCompile(`(?is)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?\` + "`" + `?([A-Za-z0-9_]+)\` + "`" + `?\s*\(`)
	columnDefRe   = regexp.MustCompile("^`([A-Za-z0-9_]+)`\\s+(.+)$")
	keyDefRe      = regexp.MustCompile("^(?:UNIQUE\\s+KEY|KEY|INDEX)\\s+`?([A-Za-z0-9_]+)`?\\s+(.+)$")
	insertIntoRe  = regexp.MustCompile(`(?i)^INSERT\s+INTO\s+`)
)

type schemaColumn struct {
	Name       string
	Definition string
}

type schemaIndex struct {
	Name       string
	Definition string
}

// parseCreateTableDefinition 从 install.sql 的一条 CREATE TABLE 语句中解析表名、
// 字段和索引定义。install.sql 的字段定义均为单行，因此按行解析即可。
func parseCreateTableDefinition(stmt string) (string, []schemaColumn, []schemaIndex, bool) {
	m := createTableRe.FindStringSubmatch(strings.TrimSpace(stmt))
	if len(m) != 2 {
		return "", nil, nil, false
	}
	table := m[1]

	open := strings.Index(stmt, "(")
	close := strings.LastIndex(stmt, ")")
	if open < 0 || close <= open {
		return table, nil, nil, false
	}

	var columns []schemaColumn
	var indexes []schemaIndex
	for _, raw := range strings.Split(stmt[open+1:close], "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), ","))
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		if cm := columnDefRe.FindStringSubmatch(line); len(cm) == 3 {
			columns = append(columns, schemaColumn{Name: cm[1], Definition: cm[2]})
			continue
		}
		upper := strings.ToUpper(line)
		if strings.HasPrefix(upper, "PRIMARY KEY") || strings.HasPrefix(upper, "CONSTRAINT") {
			continue
		}
		if km := keyDefRe.FindStringSubmatch(line); len(km) == 3 {
			indexes = append(indexes, schemaIndex{Name: km[1], Definition: line})
		}
	}
	return table, columns, indexes, true
}

// migrateReconcileSchemaFromInstallSQL 按 install.sql 对现有库做幂等对齐。
// 不执行 DROP TABLE，也不覆盖已有数据；只做三件事：
//  1. 缺少的表直接创建；
//  2. 已有表缺字段/索引则 ALTER 补齐；
//  3. 缺少的种子数据用 INSERT IGNORE 补入。
//
// 这样即使旧版本已经把某些迁移 ID 写入 mac_migrations，也能修复遗漏的结构。
func migrateReconcileSchemaFromInstallSQL(ctx context.Context, db gdb.DB, prefix string) error {
	content, err := GetEmbeddedSQLContent("install.sql")
	if err != nil {
		return fmt.Errorf("read embedded install.sql: %w", err)
	}
	sqlText := strings.ReplaceAll(string(content), "{prefix}", prefix)

	var failures []string
	createdTables, addedColumns, addedIndexes, seededRows := 0, 0, 0, 0

	for _, stmt := range splitSQL(sqlText) {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}

		if table, columns, indexes, ok := parseCreateTableDefinition(stmt); ok {
			if tableExists(ctx, db, table) {
				c, i, errs := reconcileExistingTable(ctx, db, table, columns, indexes)
				addedColumns += c
				addedIndexes += i
				failures = append(failures, errs...)
			} else if _, err := db.Exec(ctx, stmt); err != nil {
				if !isSchemaAlreadyExistsError(err) {
					failures = append(failures, fmt.Sprintf("create table %s: %v", table, err))
				}
			} else {
				createdTables++
			}
			continue
		}

		if insertIntoRe.MatchString(stmt) {
			// 监控规则由 migrateMonitorTables 负责播种；该表没有名称唯一键，
			// 再跑 install.sql 的 INSERT 会产生重复规则。
			if strings.Contains(strings.ToLower(stmt), "`monitor_alert_rule`") {
				continue
			}
			ignoreStmt := insertIntoRe.ReplaceAllString(stmt, "INSERT IGNORE INTO ")
			if _, err := db.Exec(ctx, ignoreStmt); err != nil {
				if !isSchemaAlreadyExistsError(err) {
					failures = append(failures, fmt.Sprintf("seed row: %v", err))
				}
			} else {
				seededRows++
			}
		}
	}

	g.Log().Infof(ctx, "[Migration] install.sql reconcile: tables=%d columns=%d indexes=%d rows=%d failures=%d",
		createdTables, addedColumns, addedIndexes, seededRows, len(failures))
	if len(failures) > 0 {
		preview := failures
		if len(preview) > 5 {
			preview = preview[:5]
		}
		return fmt.Errorf("%d schema reconcile errors: %s", len(failures), strings.Join(preview, "; "))
	}
	return nil
}

func reconcileExistingTable(ctx context.Context, db gdb.DB, table string, columns []schemaColumn, indexes []schemaIndex) (int, int, []string) {
	addedColumns, addedIndexes := 0, 0
	var errs []string

	for _, col := range columns {
		if tableHasColumn(ctx, db, table, col.Name) {
			continue
		}
		sql := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", quoteIdentifier(table), quoteIdentifier(col.Name), col.Definition)
		if _, err := db.Exec(ctx, sql); err != nil {
			if !isSchemaAlreadyExistsError(err) {
				errs = append(errs, fmt.Sprintf("add column %s.%s: %v", table, col.Name, err))
			}
			continue
		}
		addedColumns++
	}

	for _, idx := range indexes {
		if tableHasIndex(ctx, db, table, idx.Name) {
			continue
		}
		sql := fmt.Sprintf("ALTER TABLE %s ADD %s", quoteIdentifier(table), idx.Definition)
		if _, err := db.Exec(ctx, sql); err != nil {
			if !isSchemaAlreadyExistsError(err) {
				errs = append(errs, fmt.Sprintf("add index %s.%s: %v", table, idx.Name, err))
			}
			continue
		}
		addedIndexes++
	}
	return addedColumns, addedIndexes, errs
}

func isSchemaAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"error 1050", "error 1060", "error 1061", "error 1062",
		"already exists", "duplicate column", "duplicate key name", "duplicate entry",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
