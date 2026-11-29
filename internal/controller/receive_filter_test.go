package controller

import (
	"reflect"
	"testing"
)

func TestFilterCollectGroupSetNoPlayers(t *testing.T) {
	from, urls, servers, notes, skipped := filterCollectGroupSet(
		"m3u8$$$dplayer",
		"u1#u2$$$u3###",
		"no$$$no",
		"$$$",
		map[string]map[string]interface{}{},
	)
	if from != "" || urls != "" || servers != "" || notes != "" {
		t.Fatalf("expected all groups to be dropped, got from=%q url=%q server=%q note=%q", from, urls, servers, notes)
	}
	if !reflect.DeepEqual(skipped, []string{"m3u8", "dplayer"}) {
		t.Fatalf("unexpected skipped list: %#v", skipped)
	}
}

func TestFilterCollectGroupSetKeepsConfiguredCodeRegardlessOfStatus(t *testing.T) {
	cfg := map[string]map[string]interface{}{
		"m3u8": {"status": "0"},
	}
	from, urls, servers, notes, skipped := filterCollectGroupSet(
		"m3u8$$$unknown",
		"u1#u2$$$u3###",
		"no$$$no",
		"note1$$$",
		cfg,
	)
	if from != "m3u8" || urls != "u1#u2" || servers != "no" || notes != "note1" {
		t.Fatalf("unexpected filtered result: from=%q url=%q server=%q note=%q", from, urls, servers, notes)
	}
	if !reflect.DeepEqual(skipped, []string{"unknown"}) {
		t.Fatalf("unexpected skipped list: %#v", skipped)
	}
}
