package controller

import "testing"

func TestSerializeSourceFieldsSkipsPlaceholderGroups(t *testing.T) {
	from, url, server, note := SerializeSourceFields(
		[]string{"no", "m3u8", ""},
		[]string{"", "ep1\nep2", "ignored"},
		[]string{"no", "no", "no"},
		[]string{"", "", ""},
	)
	if from != "m3u8" || url != "ep1#ep2" || server != "no" || note != "" {
		t.Fatalf("unexpected fields: from=%q url=%q server=%q note=%q", from, url, server, note)
	}
}

func TestMergePlayURLsNormalizesOldEmptyJSON(t *testing.T) {
	from, url, server, note, changed := mergePlayURLs(
		"[]", "", "", "",
		"m3u8$$$tx", "ep1#ep2$$$ep3", "no$$$no", "$$$",
	)
	if !changed {
		t.Fatal("expected merge to report a change")
	}
	if from != "m3u8$$$tx" || url != "ep1#ep2$$$ep3" || server != "no$$$no" || note != "$$$" {
		t.Fatalf("unexpected merged fields: from=%q url=%q server=%q note=%q", from, url, server, note)
	}
}

func TestParsePlayDownListSkipsPlaceholderGroups(t *testing.T) {
	list := ParsePlayDownList(
		"[]$$$no$$$m3u8",
		"old$$$blank$$$ep1#ep2",
		"no$$$no$$$no",
		"$$$$$$",
	)
	if len(list) != 1 {
		t.Fatalf("expected exactly one real player, got %d: %#v", len(list), list)
	}
	if list[0]["from"] != "m3u8" || list[0]["url"] != "ep1\nep2" {
		t.Fatalf("unexpected player: %#v", list[0])
	}
}
