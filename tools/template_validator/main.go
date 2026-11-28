package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

func main() {
	tplDir := `d:\Desktop\maccms\maccms-go\hellogf\resource\template\admin`

	// Register dummy functions that return empty strings
	noErr := func(args ...interface{}) string { return "" }
	noErrBool := func(args ...interface{}) bool { return false }
	noErrInt := func(args ...interface{}) int { return 0 }
	noErrInt64 := func(args ...interface{}) int64 { return 0 }
	noErrStrSlice := func(args ...interface{}) []string { return []string{} }
	funcMap := template.FuncMap{
		"lang":                 func(s string, a ...interface{}) string { return s },
		"url":                  func(s string, a ...interface{}) string { return s },
		"tplURL":               func(s string, a ...string) interface{} { return "" },
		"now":                  func() string { return "" },
		"date":                 func(a ...interface{}) string { return "" },
		"toint":                noErrInt64,
		"addslashes":           func(s string) string { return s },
		"mac_url_img":          func(s string) string { return s },
		"mac_filter_xss":       func(s string) string { return s },
		"mac_restore_htmlfilter": func(s string) string { return s },
		"mac_substring":        func(s string, n int) string { return s },
		"mac_str_correct":      func(s, o, n string) string { return s },
		"mac_day":              func(t int64, c string) interface{} { return "" },
		"mac_url_content_img":  func(s string) string { return s },
		"count":                func(s string) int { return 0 },
		"explode":              func(d, s string) []string { return []string{} },
		"strpos":               noErrBool,
		"strtoupper":           func(s string) string { return s },
		"in_array":             noErrBool,
		"isset":                func(v interface{}) bool { return v != nil },
		"empty":                func(v interface{}) bool { return false },
		"is_array":             func(v interface{}) bool { return false },
		"mod":                  func(a, b int) int { return 0 },
		"add":                  noErrInt64,
		"sub":                  noErrInt64,
		// Other common ThinkPHP-converted patterns may reference:
		"str_replace":          noErr,
		"print":                noErr,
		"sprintf":              fmt.Sprintf,
		"default":              func(d, v interface{}) interface{} { return d },
		"first":                func(v interface{}) interface{} { return nil },
		"last":                 func(v interface{}) interface{} { return nil },
		"uniqid":               func() string { return "" },
		"time":                 func() int64 { return 0 },
		"concat":               func(a ...string) string { return strings.Join(a, "") },
		"substr":               func(s string, i, j int) string { if len(s)==0{return ""}; if i<0{i=0}; if j>len(s){j=len(s)}; if i>=j{return ""}; return s[i:j] },
		"replace":              func(s, o, n string) string { return strings.ReplaceAll(s,o,n) },
		"split":                func(d, s string) []string { return strings.Split(s,d) },
		"join":                 func(d string, a []string) string { return strings.Join(a,d) },
		"md5":                  func(s string) string { return s },
		"sha1":                 func(s string) string { return s },
		"json_encode":          func(v interface{}) string { return "{}" },
		"json_decode":          func(s string) interface{} { return nil },
		"intval":               noErrInt,
		"strval":               func(v interface{}) string { return fmt.Sprintf("%v", v) },
		"floatval":             func(v interface{}) float64 { return 0 },
		"array_push":           func(a []interface{}, v ...interface{}) []interface{} { return append(a, v...) },
		"array_pop":            func(a []interface{}) interface{} { if len(a)==0{return nil}; return a[len(a)-1] },
		"array_shift":          func(a []interface{}) interface{} { if len(a)==0{return nil}; return a[0] },
		"array_unshift":        func(a []interface{}, v ...interface{}) []interface{} { return append(v, a...) },
		"array_merge":          func(a ...[]interface{}) []interface{} { var r []interface{}; for _,x:=range a{r=append(r,x...)}; return r },
		"array_keys":           func(m map[string]interface{}) []string { var r []string; for k:=range m{r=append(r,k)}; return r },
		"array_values":         func(m map[string]interface{}) []interface{} { var r []interface{}; for _,v:=range m{r=append(r,v)}; return r },
		"array_key_exists":     func(k string, m map[string]interface{}) bool { _,ok:=m[k]; return ok },
		"shuffle":              func(a []interface{}) []interface{} { return a },
		"sizeof":               func(v interface{}) int { return 0 },
		"range":                noErrStrSlice,
		"nl2br":                func(s string) string { return strings.ReplaceAll(s, "\n", "<br>") },
		"htmlspecialchars":     func(s string) string { return s },
		"htmlspecialchars_decode": func(s string) string { return s },
		"strip_tags":           func(s string) string { return s },
		"trim":                 func(s string) string { return strings.TrimSpace(s) },
		"ltrim":                func(s string) string { return strings.TrimLeft(s, " ") },
		"rtrim":                func(s string) string { return strings.TrimRight(s, " ") },
		"round":                func(f float64, p int) float64 { return f },
		"ceil":                 func(f float64) float64 { return f },
		"floor":                func(f float64) float64 { return f },
		"abs":                  func(f float64) float64 { if f<0{return -f}; return f },
		"max":                  func(a, b float64) float64 { if a>b{return a}; return b },
		"min":                  func(a, b float64) float64 { if a<b{return a}; return b },
		"pow":                  func(a, b float64) float64 { return 1 },
		"mt_rand":              func(a, b int) int { return a },
		"number_format":        func(f float64, d int) string { return fmt.Sprintf("%v", f) },
		"base64_encode":        func(s string) string { return s },
		"base64_decode":        func(s string) string { return s },
		"urlencode":            func(s string) string { return s },
		"urldecode":            func(s string) string { return s },
		"rawurlencode":         func(s string) string { return s },
		"rawurldecode":         func(s string) string { return s },
		"uniqarr":              func(a []string) []string { return a },
		"mul":                  func(a, b interface{}) int64 { return 0 },
		"div":                  func(a, b interface{}) int64 { return 0 },
		"egt":                  func(a, b interface{}) bool { return false },
		"safehtml":             func(s string) interface{} { return s },
		"mac_replace_text":     func(s string, t int) string { return s },
		"mac_get_mid_text":     func(mid interface{}) string { return fmt.Sprintf("%v", mid) },
		"nestedIndex":          func(m interface{}, keys ...interface{}) interface{} { return nil },
		"instring":             func(s, sub string) bool { return strings.Contains(s, sub) },
		"cut_str":              func(s string, i int, h string) string { return s },
		"get_word":             func(s string, i int) string { return s },
		"msubstr":              func(s string, s2, e int, h string) string { return s },
	}

	errors := 0
	total := 0

	filepath.Walk(tplDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		total++

		_, err = template.New("test").Funcs(funcMap).Parse(string(content))
		if err != nil {
			relPath, _ := filepath.Rel(tplDir, path)
			fmt.Printf("ERROR: %s\n  %v\n\n", relPath, err)
			errors++
		}
		return nil
	})

	fmt.Printf("\n========================================\n")
	fmt.Printf("Total templates: %d\n", total)
	fmt.Printf("Errors found: %d\n", errors)
	fmt.Printf("========================================\n")
}
