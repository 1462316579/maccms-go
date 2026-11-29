package controller

import (
	"strings"
	"testing"
	"time"

	"maccms-go/internal/utils"
)

func TestMonitorTemplateOptions(t *testing.T) {
	opts := monitorTemplateOptions()
	for _, key := range []string{"agg_list", "op_list", "channels", "push_channels", "analytics_metrics"} {
		if opts[key] == nil {
			t.Fatalf("missing template option %s", key)
		}
	}
}

func TestMonitorCompareAndAggregate(t *testing.T) {
	if !compareMonitorValue(90, "gt", 85) || compareMonitorValue(85, "gt", 85) {
		t.Fatal("gt threshold comparison failed")
	}
	if !compareMonitorValue(50, "lte", 50) || !compareMonitorValue(50, "gte", 50) {
		t.Fatal("gte/lte threshold comparison failed")
	}
	if got := aggregateMonitorValues([]float64{1, 2, 3, 4}, "avg"); got != 2.5 {
		t.Fatalf("avg = %v", got)
	}
	if got := aggregateMonitorValues([]float64{1, 2, 3, 4}, "max"); got != 4 {
		t.Fatalf("max = %v", got)
	}
}

func TestMonitorHTTPMetricsFlush(t *testing.T) {
	utils.SetHTTPMetricsSampleRate(100)
	utils.RecordHTTPRequest(200, 20*time.Millisecond)
	utils.RecordHTTPRequest(500, 600*time.Millisecond)
	flushed := utils.FlushHTTPRequestMetrics()
	if len(flushed) == 0 {
		t.Fatal("expected flushed metrics")
	}
	found := false
	for _, metric := range flushed {
		if metric.Req >= 2 && metric.Err5 >= 1 && metric.Slow >= 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("unexpected metrics: %#v", flushed)
	}
}

func TestMonitorIPWhitelist(t *testing.T) {
	if !monitorIPWhitelisted("10.0.0.5", "10.0.0.0/8,192.168.1.2") {
		t.Fatal("expected CIDR whitelist match")
	}
	if monitorIPWhitelisted("8.8.8.8", "10.0.0.0/8,192.168.1.2") {
		t.Fatal("unexpected whitelist match")
	}
}

func TestAccessMetricsFlush(t *testing.T) {
	utils.RecordAccess("203.0.113.9", "/.env", "sqlmap/1.0", 404)
	flushed := utils.FlushAccessRecords()
	if len(flushed) == 0 {
		t.Fatal("expected flushed access records")
	}
	found := false
	for _, bucket := range flushed {
		if item, ok := bucket["203.0.113.9"]; ok && item.Scan > 0 && item.BadUA > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("unexpected access records: %#v", flushed)
	}
}

func TestRemovedAppSettingMenus(t *testing.T) {
	for _, group := range GetMenus() {
		sub, _ := group["sub"].([]map[string]string)
		for _, item := range sub {
			url := item["url"]
			if strings.HasSuffix(url, "/view_welcome_form") || strings.HasSuffix(url, "/view_app_page_setting") {
				t.Fatalf("removed APP page still in menu: %s", url)
			}
		}
	}
}
