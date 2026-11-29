package service

import (
	"testing"
)

func TestParseCreateTableDefinition(t *testing.T) {
	stmt := `CREATE TABLE ` + "`" + `mac_demo` + "`" + ` (
  ` + "`" + `demo_id` + "`" + ` int(10) unsigned NOT NULL AUTO_INCREMENT,
  ` + "`" + `demo_name` + "`" + ` varchar(50) NOT NULL DEFAULT '' COMMENT 'name',
  PRIMARY KEY (` + "`" + `demo_id` + "`" + `),
  KEY ` + "`" + `idx_name` + "`" + ` (` + "`" + `demo_name` + "`" + `)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

	table, columns, indexes, ok := parseCreateTableDefinition(stmt)
	if !ok {
		t.Fatal("parseCreateTableDefinition() ok = false")
	}
	if table != "mac_demo" {
		t.Fatalf("table = %q, want mac_demo", table)
	}
	if len(columns) != 2 || columns[0].Name != "demo_id" || columns[1].Name != "demo_name" {
		t.Fatalf("unexpected columns: %+v", columns)
	}
	if len(indexes) != 1 || indexes[0].Name != "idx_name" {
		t.Fatalf("unexpected indexes: %+v", indexes)
	}
}
