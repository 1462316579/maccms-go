package controller

import (
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestCollectBindFlag(t *testing.T) {
	if got := collectBindFlag(""); got != "" {
		t.Fatalf("empty id flag = %q, want empty", got)
	}
	if got := collectBindFlag("0"); got != "" {
		t.Fatalf("zero id flag = %q, want empty", got)
	}
	if got := collectBindFlag("12"); got != "c12" {
		t.Fatalf("id flag = %q, want c12", got)
	}
}

func TestWithDramaFields(t *testing.T) {
	in := g.Map{
		"vod_name":     "断缘重掌上古仙盟",
		"vod_play_url": "第01集$https://example.com/1.m3u8",
		"vod_status":   1,
	}
	out := withDramaFields(in)

	if out["vod_name"] != in["vod_name"] {
		t.Fatal("vod_* fields must be preserved for APP APIs")
	}
	if out["drama_name"] != in["vod_name"] {
		t.Fatalf("drama_name = %v, want %v", out["drama_name"], in["vod_name"])
	}
	if out["drama_play_url"] != in["vod_play_url"] {
		t.Fatal("drama_play_url was not mirrored")
	}
	for _, key := range []string{"drama_content", "drama_down_url", "drama_plot_name", "drama_plot_detail"} {
		if value, ok := out[key]; !ok || value != "" {
			t.Fatalf("%s = %v (present=%v), want empty string", key, value, ok)
		}
	}
}

func TestCollectDramaUsesDramaPlayerConfig(t *testing.T) {
	players := map[string]map[string]interface{}{
		"dramaplayer-code": {"status": 1},
	}
	result := filterCollectPlayDataWithConfig(
		"dramaplayer-code", "第01集$https://example.com/1.m3u8", "", "",
		"", "", "", "", players,
	)
	if result.PlayFrom != "dramaplayer-code" || result.PlayURL == "" {
		t.Fatalf("drama player group was not kept: %#v", result)
	}
}

func TestFilterTypeListByMid(t *testing.T) {
	list := map[string]map[string]interface{}{
		"1": {"type_mid": "1"},
		"2": {"type_mid": "2"},
		"3": {"type_mid": "13"},
	}
	filterTypeListByMid(list, "2")
	if len(list) != 1 || list["2"] == nil {
		t.Fatalf("filtered type list = %#v, want only novel category", list)
	}
}
