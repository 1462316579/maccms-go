package controller

import (
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

func TestMacFormatTextMatchesPhpSequentialReplace(t *testing.T) {
	cases := []struct {
		in       string
		allow    bool
		expected string
	}{
		{"动作/喜剧", false, "动作,喜剧"},
		{"动作，喜剧", false, "动作,喜剧"},
		{"a,,b", false, "a,b"},
		{"a  b", false, "a,,b"},
		{"a  b", true, "a  b"},
	}
	for _, tc := range cases {
		if got := macFormatText(tc.in, tc.allow); got != tc.expected {
			t.Errorf("macFormatText(%q, %v) = %q, want %q", tc.in, tc.allow, got, tc.expected)
		}
	}
}

func TestApplyRandomWordsInsertionMatchesPhp(t *testing.T) {
	// PHP drops the character before the first sentence boundary and inserts
	// the pseudo-random word there.
	if got := applyRandomWords([]string{"X"}, "你好。世界"); got != "你X。世界" {
		t.Fatalf("applyRandomWords = %q, want %q", got, "你X。世界")
	}
	if got := applyRandomWords([]string{"X"}, ""); got != "X" {
		t.Fatalf("empty content = %q, want X", got)
	}
	if got := applyRandomWords(nil, "abc"); got != "abc" {
		t.Fatalf("no words = %q, want abc", got)
	}
}

func TestMacVodEpisodeRemarks(t *testing.T) {
	if got := macVodEpisodeRemarks("全30集", "第1集$u1#第2集$u2#第3集$u3"); got != "全3集" {
		t.Fatalf("remarks = %q, want 全3集", got)
	}
	if got := macVodEpisodeRemarks("更新至20集", "第1集$u1#第2集$u2"); got != "更新至2集" {
		t.Fatalf("remarks = %q, want 更新至2集", got)
	}
	if got := macVodEpisodeRemarks("HD", "第1集$u1"); got != "HD" {
		t.Fatalf("unmatched remarks changed to %q", got)
	}
}

func TestHandleCollectVodRemarksAcrossGroups(t *testing.T) {
	record := gdb.Record{
		"vod_remarks":   gvar.New("旧备注"),
		"vod_play_note": gvar.New("备注一$$$备注二"),
	}
	v := g.Map{
		"vod_remarks":   "旧备注",
		"vod_play_from": "a$$$b",
		"vod_play_url":  "u1#u2$$$u3#u4#u5",
		"vod_play_note": "备注一$$$备注二",
	}
	update := g.Map{}
	remarks, ok := handleCollectVodRemarks(v, record, update, nil)
	if !ok || remarks != "备注二" {
		t.Fatalf("remarks = %q ok=%v, want 备注二", remarks, ok)
	}

	// A new API remark always wins.
	v["vod_remarks"] = "新备注"
	remarks, ok = handleCollectVodRemarks(v, record, update, nil)
	if !ok || remarks != "新备注" {
		t.Fatalf("api remarks = %q ok=%v, want 新备注", remarks, ok)
	}

	// All groups are empty: PHP returns null instead of re-using an unchanged
	// API remark.
	v = g.Map{
		"vod_remarks":   "旧备注",
		"vod_play_from": "a",
		"vod_play_url":  "",
		"vod_play_note": "",
	}
	if remarks, ok = handleCollectVodRemarks(v, record, update, nil); ok {
		t.Fatalf("empty groups returned remark %q, want none", remarks)
	}
}

func TestCollectGroupsByPlayerDropsOnlyUnknownGroups(t *testing.T) {
	groups := []collectSourceGroup{
		{From: "known", URL: "u1#u2###", Server: "no", Note: "n"},
		{From: "missing", URL: "u3", Server: "no", Note: ""},
		{From: "", URL: "u4", Server: "", Note: ""},
	}
	cfg := map[string]map[string]interface{}{"known": {"status": "0"}}
	kept, skipped := collectGroupsByPlayer(groups, cfg, true)
	if len(kept) != 1 || kept[0].From != "known" || kept[0].URL != "u1#u2" {
		t.Fatalf("kept = %#v", kept)
	}
	if !reflect.DeepEqual(skipped, []string{"missing"}) {
		t.Fatalf("skipped = %#v", skipped)
	}
}

func TestCollectGroupsByPlayerTrimsDownURLWhitespace(t *testing.T) {
	groups := []collectSourceGroup{{From: "known", URL: "u1 \t\r\n\x00\x0b"}}
	cfg := map[string]map[string]interface{}{"known": {"status": "1"}}
	kept, _ := collectGroupsByPlayer(groups, cfg, false)
	if len(kept) != 1 || kept[0].URL != "u1" {
		t.Fatalf("url = %q, want u1", kept[0].URL)
	}
}

func TestBuildCollectInsertDataWhitelistsColumns(t *testing.T) {
	data := buildCollectInsertData(g.Map{
		"type_id":     1,
		"type_id_1":   0,
		"vod_name":    "n",
		"vod_id":      99,
		"type_name":   "t",
		"vod_unknown": "x",
		"drama_name":  "d",
	})
	if data["vod_name"] != "n" || data["type_id"] != 1 {
		t.Fatalf("expected whitelisted fields, got %#v", data)
	}
	for _, key := range []string{"vod_id", "type_name", "vod_unknown", "drama_name"} {
		if _, ok := data[key]; ok {
			t.Fatalf("%s must not be inserted: %#v", key, data)
		}
	}
}

func TestTypeToPinyinMatchesPHPPinyin(t *testing.T) {
	if got := typeToPinyin("你好"); got != "nihao" {
		t.Fatalf("typeToPinyin(你好)=%q, want nihao", got)
	}
	if got := typeToPinyin("速度与激情"); got != "suduyujiqing" {
		t.Fatalf("typeToPinyin=%q, want suduyujiqing", got)
	}
	if got := typeToPinyin("速度 与激情7"); got != "suduyujiqing7" {
		t.Fatalf("space stripped: %q", got)
	}
}

func TestCollectGroupsByPlayerOnlyKeepsConfiguredCodes(t *testing.T) {
	groups := []collectSourceGroup{
		{From: "feifan", URL: "a#b"},
		{From: "m3u8", URL: "c#d"},
		{From: "unknown", URL: "e"},
		{From: "0", URL: "f"},
		{From: "", URL: "g"},
	}
	cfg := map[string]map[string]interface{}{
		"feifan": {"status": "0"},
		"m3u8":   {"status": "1"},
	}
	kept, skipped := collectGroupsByPlayer(groups, cfg, true)
	if len(kept) != 2 || kept[0].From != "feifan" || kept[1].From != "m3u8" {
		t.Fatalf("kept=%#v", kept)
	}
	// Unknown codes are skipped, never auto-added; empty/'0' codes are dropped silently.
	if !reflect.DeepEqual(skipped, []string{"unknown"}) {
		t.Fatalf("skipped=%#v", skipped)
	}
}
