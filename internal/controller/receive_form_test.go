package controller

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
)

func TestReceiveFormValuesLargeURLencodedChapters(t *testing.T) {
	const key = "vod_play_url"
	chapters := strings.Repeat("x", 11<<20) // larger than net/http's 10 MB form cap

	form := url.Values{}
	form.Set("vod_name", "大型小说")
	form.Set(key, chapters)
	form.Set("pass", "secret")

	req := httptest.NewRequest("POST", "/api/receive/art", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Simulate a framework/pre-parser having populated a truncated value. The
	// complete raw body must take precedence.
	req.PostForm = url.Values{key: {chapters[:100]}}

	values := receiveFormValues(&ghttp.Request{Request: req})
	gotVals := values[key]
	if len(gotVals) != 1 {
		t.Fatalf("expected one %s value, got %d", key, len(gotVals))
	}
	if gotVals[0] != chapters {
		t.Fatalf("large chapter payload changed: got %d bytes, want %d", len(gotVals[0]), len(chapters))
	}
}

func TestPostGetFullLargeURLencodedData(t *testing.T) {
	data := `{"vod_name":"x","vod_play_url":"` + strings.Repeat("x", 11<<20) + `"}`
	form := url.Values{}
	form.Set("data", data)
	form.Set("pass", "secret")

	req := httptest.NewRequest("POST", "/api/receive/manga", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if got := postGetFull(&ghttp.Request{Request: req}, "data"); got != data {
		t.Fatalf("large data payload changed: got %d bytes, want %d", len(got), len(data))
	}
}
