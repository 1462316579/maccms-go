package controller

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
)

func TestArtIDsFromRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []int
	}{
		{name: "layui ids checkboxes", body: "ids[]=1&ids[]=2&ids[]=3&ids[]=2&ids[]=0&ids[]=abc", want: []int{1, 2, 3}},
		{name: "comma separated ids", body: "ids=1,2, 3,2,0,abc", want: []int{1, 2, 3}},
		{name: "repeated ids", body: "ids=1&ids=2&ids=3", want: []int{1, 2, 3}},
		{name: "json ids", body: `ids=%5B%221%22%2C%222%22%5D`, want: []int{1, 2}},
		{name: "single id fallback", body: "id=7", want: []int{7}},
		{name: "empty", body: "ids[]=&ids[]=abc", want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/admin/art/del", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			got := artIDsFromRequest(&ghttp.Request{Request: req})
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("artIDsFromRequest()=%v, want %v", got, tt.want)
			}
		})
	}
}
