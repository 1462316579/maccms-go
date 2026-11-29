package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
)

// migrateMonitorTables 给老库补齐监控告警相关表。
// 新安装的库已经由 install.sql 建好这些表，这里全部用 CREATE TABLE IF NOT EXISTS，
// 不会覆盖已有数据；推荐规则只在规则表为空时写入。
func migrateMonitorTables(ctx context.Context, db gdb.DB, prefix string) error {
	tables := map[string]string{
		"monitor_metric_min": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `metric_key` varchar(64) NOT NULL,\n" +
			"  `stat_min` int(10) unsigned NOT NULL,\n" +
			"  `metric_type` tinyint(1) unsigned NOT NULL DEFAULT '1',\n" +
			"  `metric_value` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  PRIMARY KEY (`metric_key`,`stat_min`),\n" +
			"  KEY `idx_min` (`stat_min`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",

		"monitor_metric_hour": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `metric_key` varchar(64) NOT NULL,\n" +
			"  `stat_hour` int(10) unsigned NOT NULL,\n" +
			"  `metric_type` tinyint(1) unsigned NOT NULL DEFAULT '1',\n" +
			"  `val_avg` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `val_max` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `val_min` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `val_sum` decimal(20,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `sample_cnt` smallint(5) unsigned NOT NULL DEFAULT '0',\n" +
			"  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  PRIMARY KEY (`metric_key`,`stat_hour`),\n" +
			"  KEY `idx_hour` (`stat_hour`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",

		"monitor_state": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `state_key` varchar(64) NOT NULL,\n" +
			"  `state_num` bigint(20) NOT NULL DEFAULT '0',\n" +
			"  `state_val` varchar(1024) NOT NULL DEFAULT '',\n" +
			"  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  PRIMARY KEY (`state_key`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",

		"monitor_alert_rule": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `rule_id` int(10) unsigned NOT NULL AUTO_INCREMENT,\n" +
			"  `rule_name` varchar(100) NOT NULL DEFAULT '',\n" +
			"  `rule_status` tinyint(1) unsigned NOT NULL DEFAULT '0',\n" +
			"  `rule_source` varchar(16) NOT NULL DEFAULT 'metric',\n" +
			"  `rule_metric` varchar(64) NOT NULL DEFAULT '',\n" +
			"  `rule_agg` varchar(8) NOT NULL DEFAULT 'avg',\n" +
			"  `rule_window_min` smallint(5) unsigned NOT NULL DEFAULT '5',\n" +
			"  `rule_op` varchar(4) NOT NULL DEFAULT 'gt',\n" +
			"  `rule_threshold` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `rule_for_min` smallint(5) unsigned NOT NULL DEFAULT '3',\n" +
			"  `rule_severity` tinyint(1) unsigned NOT NULL DEFAULT '2',\n" +
			"  `rule_silence_min` smallint(5) unsigned NOT NULL DEFAULT '30',\n" +
			"  `rule_recover_min` smallint(5) unsigned NOT NULL DEFAULT '3',\n" +
			"  `rule_channels` varchar(255) NOT NULL DEFAULT '',\n" +
			"  `rule_detect_mode` varchar(16) NOT NULL DEFAULT 'threshold',\n" +
			"  `rule_detect_param` varchar(500) NOT NULL DEFAULT '',\n" +
			"  `rule_time_add` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `rule_time` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  PRIMARY KEY (`rule_id`),\n" +
			"  KEY `idx_status_source` (`rule_status`,`rule_source`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",

		"monitor_alert_event": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `event_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,\n" +
			"  `rule_id` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `rule_name` varchar(100) NOT NULL DEFAULT '',\n" +
			"  `event_metric` varchar(64) NOT NULL DEFAULT '',\n" +
			"  `event_severity` tinyint(1) unsigned NOT NULL DEFAULT '2',\n" +
			"  `event_status` tinyint(1) unsigned NOT NULL DEFAULT '1',\n" +
			"  `event_value` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `event_baseline` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `event_threshold` decimal(18,4) NOT NULL DEFAULT '0.0000',\n" +
			"  `event_summary` varchar(500) NOT NULL DEFAULT '',\n" +
			"  `event_fingerprint` char(32) NOT NULL DEFAULT '',\n" +
			"  `event_start_ts` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `event_last_ts` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `event_end_ts` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `event_notify_ts` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `event_notify_cnt` smallint(5) unsigned NOT NULL DEFAULT '0',\n" +
			"  `event_notify_result` varchar(500) NOT NULL DEFAULT '',\n" +
			"  PRIMARY KEY (`event_id`),\n" +
			"  UNIQUE KEY `uk_active` (`event_fingerprint`,`event_end_ts`),\n" +
			"  KEY `idx_rule_start` (`rule_id`,`event_start_ts`),\n" +
			"  KEY `idx_status_start` (`event_status`,`event_start_ts`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",

		"monitor_abnormal_access": "CREATE TABLE IF NOT EXISTS %s (\n" +
			"  `access_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,\n" +
			"  `access_ip` varchar(45) NOT NULL DEFAULT '',\n" +
			"  `stat_min` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `hit_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `err4_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `err5_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `scan_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `bad_ua_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `blocked_cnt` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  `risk_score` tinyint(3) unsigned NOT NULL DEFAULT '0',\n" +
			"  `access_level` tinyint(1) unsigned NOT NULL DEFAULT '0',\n" +
			"  `last_ua` varchar(255) NOT NULL DEFAULT '',\n" +
			"  `last_path` varchar(255) NOT NULL DEFAULT '',\n" +
			"  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',\n" +
			"  PRIMARY KEY (`access_id`),\n" +
			"  UNIQUE KEY `uk_ip_min` (`access_ip`,`stat_min`),\n" +
			"  KEY `idx_min_level` (`stat_min`,`access_level`),\n" +
			"  KEY `idx_score` (`risk_score`)\n" +
			") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
	}

	for suffix, schema := range tables {
		if _, err := db.Exec(ctx, fmt.Sprintf(schema, quoteIdentifier(prefix+suffix))); err != nil {
			return err
		}
	}

	// 只在规则表为空时播种推荐规则，避免覆盖用户自定义规则。
	count, err := db.Model(prefix + "monitor_alert_rule").Count()
	if err != nil || count > 0 {
		return err
	}
	seeds := []struct {
		name, source, metric, agg, op, mode        string
		window, forMin, severity, silence, recover int
		threshold                                  float64
		channels, detectParam                      string
	}{
		{"CPU 持续高负载", "metric", "sys.cpu.pct", "avg", "gt", "threshold", 5, 5, 2, 30, 3, 85, "notify", ""},
		{"内存即将耗尽", "metric", "sys.mem.used_pct", "avg", "gt", "threshold", 5, 5, 3, 30, 3, 90, "notify", ""},
		{"磁盘即将写满", "metric", "sys.disk.used_pct|/", "last", "gt", "threshold", 1, 1, 3, 60, 3, 90, "notify", ""},
		{"5xx 错误突增", "metric", "http.5xx", "sum", "gt", "threshold", 5, 2, 3, 15, 3, 20, "notify", ""},
		{"P95 延迟劣化", "metric", "http.lat", "p95", "gt", "threshold", 10, 5, 2, 30, 3, 2000, "notify", ""},
		{"MySQL 连接数过高", "metric", "db.threads_connected", "max", "gt", "threshold", 5, 3, 2, 30, 3, 100, "notify", ""},
		{"慢查询激增", "metric", "db.slow_queries", "sum", "gt", "threshold", 10, 5, 2, 30, 3, 50, "notify", ""},
		{"CC 攻击嫌疑", "metric", "sec.cc_max_hits", "max", "gt", "threshold", 3, 0, 3, 15, 3, 500, "notify", ""},
		{"扫描器活动", "metric", "sec.scan_hits", "sum", "gt", "threshold", 10, 0, 2, 60, 3, 50, "notify", ""},
		{"高危 IP 增多", "metric", "sec.abnormal_ip_high", "max", "gt", "threshold", 5, 2, 2, 30, 3, 5, "notify", ""},
		{"订单掉零", "analytics", "analytics.order_cnt", "last", "lt", "zerodrop", 60, 0, 3, 120, 60, 0, "notify", `{"baseline_days":14,"min_sample":7,"min_abs":3}`},
		{"PV 异常暴跌", "analytics", "analytics.pv", "last", "lt", "zscore", 60, 0, 2, 120, 60, 0, "notify", `{"k":3,"baseline_days":14,"min_sample":7,"min_abs":50}`},
	}
	table := quoteIdentifier(prefix + "monitor_alert_rule")
	for _, s := range seeds {
		_, err = db.Exec(ctx, "INSERT INTO "+table+" (`rule_name`,`rule_status`,`rule_source`,`rule_metric`,`rule_agg`,`rule_window_min`,`rule_op`,`rule_threshold`,`rule_for_min`,`rule_severity`,`rule_silence_min`,`rule_recover_min`,`rule_channels`,`rule_detect_mode`,`rule_detect_param`) VALUES (?,0,?,?,?,?,?,?,?,?,?,?,?,?,?)",
			s.name, s.source, s.metric, s.agg, s.window, s.op, s.threshold, s.forMin, s.severity, s.silence, s.recover, s.channels, s.mode, s.detectParam)
		if err != nil {
			return err
		}
	}
	return nil
}
