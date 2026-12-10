package controller

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"html"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/i18n"
)

func collectLang(key string, args ...interface{}) string {
	s := i18n.LangT(key)
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// This file ports the helper functions used by Collect::vod_data() in the
// upstream maccms10 PHP project. Keeping them separate from the controller
// makes the collection flow easier to compare line by line with PHP.

func phpEmpty(v interface{}) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return val == "" || val == "0"
	case bool:
		return !val
	case int:
		return val == 0
	case int8:
		return val == 0
	case int16:
		return val == 0
	case int32:
		return val == 0
	case int64:
		return val == 0
	case uint:
		return val == 0
	case uint8:
		return val == 0
	case uint16:
		return val == 0
	case uint32:
		return val == 0
	case uint64:
		return val == 0
	case float32:
		return val == 0
	case float64:
		return val == 0
	case []interface{}:
		return len(val) == 0
	case []string:
		return len(val) == 0
	case map[string]interface{}:
		return len(val) == 0
	}
	return false
}

var (
	collectTagRE       = regexp.MustCompile(`(?s)<[^>]*>`)
	collectHTMLTagRE   = regexp.MustCompile(`(?s)<!--.*?-->|</?[a-zA-Z][a-zA-Z0-9-]*(?:\s[^<>]*)?/?>`)
	collectSpaceRE     = regexp.MustCompile(`\s+`)
	collectURLProtoRE  = regexp.MustCompile(`(?i)^(https?://|ftp://|//|mac:)`)
	collectURLDomainRE = regexp.MustCompile(`(?i)^[a-zA-Z0-9][a-zA-Z0-9\-\.]*\.[a-zA-Z]{2,}(/|\?|&|=|$)`)
	collectRemarkRE    = regexp.MustCompile(`^\s*(全|共|更新至|连载至)\s*(第?)\s*(\d+)\s*集\s*$`)
)

// macStripTags mirrors mac_strip_tags(): decode the four common entities and
// then remove HTML tags.
func macStripTags(s string) string {
	s = strings.NewReplacer(
		"&lt;", "<",
		"&gt;", ">",
		"&nbsp;", " ",
		"&amp;", "&",
	).Replace(s)
	return collectTagRE.ReplaceAllString(s, "")
}

// macPlainText mirrors mac_plain_text(): repeatedly decode HTML entities, drop
// HTML-looking tags, normalise whitespace and trim.
func macPlainText(s string) string {
	s = phpTrim(s)
	if s == "" {
		return ""
	}
	for i := 0; i < 3; i++ {
		dec := html.UnescapeString(s)
		if dec == s {
			break
		}
		s = dec
	}
	s = collectHTMLTagRE.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\u3000", " ")
	s = collectSpaceRE.ReplaceAllString(s, " ")
	return phpTrim(s)
}

// phpTrim mirrors PHP trim(): strip " \t\n\r\0\x0B" from both ends.
func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0b")
}

// macFilterXSS mirrors mac_filter_xss(): URLs only have tags stripped, normal
// text is tag-stripped and HTML-escaped.
func macFilterXSS(s string) string {
	trimmed := phpTrim(s)
	if trimmed != "" {
		isURL := collectURLProtoRE.MatchString(trimmed) ||
			strings.Contains(trimmed, "://") ||
			collectURLDomainRE.MatchString(trimmed)
		if isURL {
			return phpTrim(collectTagRE.ReplaceAllString(trimmed, ""))
		}
	}
	trimmed = collectTagRE.ReplaceAllString(trimmed, "")
	// Match PHP htmlspecialchars(..., ENT_QUOTES) closely enough.
	trimmed = strings.ReplaceAll(trimmed, "&", "&amp;")
	trimmed = strings.ReplaceAll(trimmed, "<", "&lt;")
	trimmed = strings.ReplaceAll(trimmed, ">", "&gt;")
	trimmed = strings.ReplaceAll(trimmed, `"`, "&quot;")
	trimmed = strings.ReplaceAll(trimmed, "'", "&#039;")
	return phpTrim(trimmed)
}

// macSubstring mirrors mac_substring($str, $length): it walks runes, keeps at
// most length of them and replaces 4-byte UTF-8 characters with a space (the
// upstream project stores utf8, not utf8mb4).
func macSubstring(s string, length int) string {
	return macSubstringFrom(s, length, 0)
}

// macSubstringFrom is mac_substring($str, $length, $start).
func macSubstringFrom(s string, length, start int) string {
	if length <= 0 {
		return ""
	}
	r := []rune(s)
	out := make([]rune, 0, length)
	for i := start; i < len(r) && len(out) < length; i++ {
		if r[i] >= 0x10000 {
			out = append(out, ' ')
		} else {
			out = append(out, r[i])
		}
	}
	return string(out)
}

// macMBSubstr mirrors PHP mb_substr($str, 0, $length) for UTF-8 strings.
func macMBSubstr(s string, length int) string {
	if length <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= length {
		return s
	}
	return string(r[:length])
}

// macFormatText mirrors mac_format_text(): store PHP's sequential str_replace
// order, because ",," is collapsed only after the earlier replacements ran.
func macFormatText(s string, allowSpace bool) string {
	finder := []string{"/", "，", "|", "、", ",,", ",,,"}
	if !allowSpace {
		finder = append(finder, " ")
	}
	for _, from := range finder {
		s = strings.ReplaceAll(s, from, ",")
	}
	return s
}

// macTxtMerge mirrors mac_txt_merge().
func macTxtMerge(txt, str string) string {
	if phpEmpty(str) {
		return txt
	}
	vodCfg := collectVodSettings()
	if gconv.String(vodCfg["class_filter"]) != "0" {
		if utf8.RuneCountInString(str) > 2 {
			str = strings.ReplaceAll(str, "片", "")
		}
		if utf8.RuneCountInString(str) > 2 {
			str = strings.ReplaceAll(str, "剧", "")
		}
	}
	txt = macFormatText(txt, false)
	str = macFormatText(str, false)
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, v := range append(strings.Split(txt, ","), strings.Split(str, ",")...) {
		if phpEmpty(v) || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return strings.Join(out, ",")
}

// macArrayFilter mirrors mac_array_filter(): true when any filter word occurs.
func macArrayFilter(arr []string, str string) bool {
	for _, v := range arr {
		if !phpEmpty(v) && strings.Contains(str, v) {
			return true
		}
	}
	return false
}

type collectPse struct {
	from []string
	to   []string
}

// parseCollectPse mirrors mac_txt_explain().
func parseCollectPse(txt string, decode bool) collectPse {
	pse := collectPse{}
	// Protect numeric HTML entities containing '#' while splitting.
	const placeholder = "___HTML_ENTITY_HASH___"
	txt = regexp.MustCompile(`&#(\d+);`).ReplaceAllString(txt, placeholder+"$1;")
	txt = regexp.MustCompile(`&#x([0-9a-fA-F]+);`).ReplaceAllString(txt, placeholder+"x$1;")
	for _, item := range strings.Split(txt, "#") {
		item = strings.ReplaceAll(item, placeholder, "&#")
		idx := strings.Index(item, "=")
		if idx < 0 {
			continue
		}
		from := item[:idx]
		to := item[idx+1:]
		if decode {
			if strings.Contains(from, "&") && strings.Contains(from, ";") {
				from = html.UnescapeString(from)
			}
			if strings.Contains(to, "&") && strings.Contains(to, ";") {
				to = html.UnescapeString(to)
			}
		}
		pse.from = append(pse.from, from)
		pse.to = append(pse.to, to)
	}
	return pse
}

func (p collectPse) apply(s string) string {
	// PHP str_replace() with arrays replaces sequentially in array order.
	for i := range p.from {
		if p.from[i] == "" {
			continue
		}
		s = strings.ReplaceAll(s, p.from[i], p.to[i])
	}
	return s
}

func collectVodSettings() g.Map {
	return collectSettingsBySection("vod")
}

// collectSettingsBySection returns collect.<section> config with vod-style defaults.
// For drama, vod config is used as base fallback so existing behavior remains stable.
func collectSettingsBySection(section string) g.Map {
	defaults := g.Map{
		"status":       "1",
		"hits_start":   "1",
		"hits_end":     "1000",
		"updown_start": "1",
		"updown_end":   "1000",
		"score":        "1",
		"pic":          "0",
		"tag":          "0",
		"class_filter": "1",
		"psename":      "1",
		"psernd":       "0",
		"psesyn":       "0",
		"pseplayer":    "0",
		"psearea":      "0",
		"pselang":      "0",
		"urlrole":      "0",
		"inrule":       ",f,g",
		"uprule":       ",a",
		"filter":       "色戒,色即是空",
		"namewords":    "第1季=第一季#第2季=第二季#第3季=第三季#第4季=第四季",
		"thesaurus":    " =",
		"words":        "aaa#bbb#ccc#ddd#eee",
		"playerwords":  "",
		"areawords":    "",
		"langwords":    "",
	}

	cfgData := loadMaccmsConfig()
	if cfgData == nil {
		return defaults
	}
	collectCfg := gconv.Map(cfgData["collect"])

	// Base: defaults + vod (vod is the canonical source).
	base := g.Map{}
	for k, v := range defaults {
		base[k] = v
	}
	if vodCfg := gconv.Map(collectCfg["vod"]); vodCfg != nil {
		for k, v := range vodCfg {
			base[k] = v
		}
	}
	if section == "" || section == "vod" {
		for k, v := range defaults {
			if _, ok := base[k]; !ok {
				base[k] = v
			}
		}
		return base
	}

	// For drama/other sections: overlay explicit section values on top of vod/base.
	secCfg := gconv.Map(collectCfg[section])
	if secCfg == nil {
		return base
	}
	out := g.Map{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range secCfg {
		out[k] = v
	}
	return out
}

func collectContainsInt(list []int, v int) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func collectUniqueIntList(s string) []int {
	seen := map[int]bool{}
	out := make([]int, 0)
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n == 0 {
			continue
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func macMangaChapterTotal(urls string) int {
	max := 0
	for _, group := range strings.Split(urls, "$$$") {
		n := 0
		for _, one := range strings.Split(group, "#") {
			if one != "" {
				n++
			}
		}
		if n > max {
			max = n
		}
	}
	return max
}

// macVodEpisodeRemarks mirrors mac_vod_episode_remarks(): align "全N集" style
// remarks with the real number of episodes.
func macVodEpisodeRemarks(remarks, playURL string) string {
	m := collectRemarkRE.FindStringSubmatch(remarks)
	if m == nil {
		return remarks
	}
	total := macMangaChapterTotal(playURL)
	if total < 1 {
		return remarks
	}
	old, _ := strconv.Atoi(m[3])
	if old == total {
		return remarks
	}
	return m[1] + m[2] + strconv.Itoa(total) + "集"
}

// formatVodDataBeforeDB mirrors VodValidate::formatDataBeforeDb().
func formatVodDataBeforeDB(data g.Map) g.Map {
	lengths := map[string]int{
		"vod_name": 255, "vod_sub": 255, "vod_en": 255, "vod_color": 6,
		"vod_tag": 100, "vod_class": 255, "vod_pic": 1024,
		"vod_pic_thumb": 1024, "vod_pic_slide": 1024, "vod_pic_original": 1024,
		"vod_pic_screenshot": 65535, "vod_actor": 255, "vod_director": 255,
		"vod_writer": 100, "vod_behind": 100, "vod_blurb": 255,
		"vod_remarks": 100, "vod_pubdate": 100, "vod_serial": 20,
		"vod_tv": 30, "vod_weekday": 30, "vod_area": 20, "vod_lang": 10,
		"vod_year": 10, "vod_version": 30, "vod_state": 30, "vod_author": 60,
		"vod_jumpurl": 150, "vod_tpl": 30, "vod_tpl_play": 30,
		"vod_tpl_down": 30, "vod_duration": 10, "vod_reurl": 255,
		"vod_rel_vod": 255, "vod_rel_art": 255, "vod_pwd": 10,
		"vod_pwd_url": 255, "vod_pwd_play": 10, "vod_pwd_play_url": 255,
		"vod_pwd_down": 10, "vod_pwd_down_url": 255,
		"vod_play_from": 255, "vod_play_server": 255, "vod_play_note": 255,
		"vod_down_from": 255, "vod_down_server": 255, "vod_down_note": 255,
	}
	for field, max := range lengths {
		value, ok := data[field]
		if !ok {
			continue
		}
		s := macFilterXSS(gconv.String(value))
		data[field] = macMBSubstr(s, max)
	}
	return data
}

func cleanCollectBlurb(blurb, content string) string {
	b := macPlainText(gconv.String(blurb))
	if b == "" {
		b = macSubstring(macPlainText(strings.ReplaceAll(gconv.String(content), "$$$", " ")), 100)
	}
	return macFilterXSS(b)
}

// collectSourceGroup is one $$$-aligned play/download group.
type collectSourceGroup struct {
	From   string
	URL    string
	Server string
	Note   string
}

func collectSplitGroups(from, urls, servers, notes string) []collectSourceGroup {
	if from == "" {
		return nil
	}
	fromList := strings.Split(from, "$$$")
	urlList := strings.Split(urls, "$$$")
	serverList := strings.Split(servers, "$$$")
	noteList := strings.Split(notes, "$$$")
	groups := make([]collectSourceGroup, 0, len(fromList))
	for i, code := range fromList {
		if code == "" {
			continue
		}
		group := collectSourceGroup{From: code}
		if i < len(urlList) {
			group.URL = urlList[i]
		}
		if i < len(serverList) {
			group.Server = serverList[i]
		}
		if i < len(noteList) {
			group.Note = noteList[i]
		}
		groups = append(groups, group)
	}
	return groups
}

func collectJoinGroups(groups []collectSourceGroup) (string, string, string, string) {
	froms := make([]string, 0, len(groups))
	urls := make([]string, 0, len(groups))
	servers := make([]string, 0, len(groups))
	notes := make([]string, 0, len(groups))
	for _, group := range groups {
		froms = append(froms, group.From)
		urls = append(urls, group.URL)
		servers = append(servers, group.Server)
		notes = append(notes, group.Note)
	}
	return strings.Join(froms, "$$$"), strings.Join(urls, "$$$"),
		strings.Join(servers, "$$$"), strings.Join(notes, "$$$")
}

// collectGroupsByPlayer drops groups whose code is not configured. It is the
// same rule as Collect::vod_data(): empty code is removed, unknown code is
// removed and reported, everything else continues to be inserted/updated.
func collectGroupsByPlayer(groups []collectSourceGroup, cfg map[string]map[string]interface{}, rtrimHash bool) ([]collectSourceGroup, []string) {
	kept := make([]collectSourceGroup, 0, len(groups))
	skipped := make([]string, 0)
	seen := map[string]bool{}
	for _, group := range groups {
		// PHP uses empty($vv) to drop blank codes (and the string "0"), then
		// empty($players[$vv]) for unknown codes. Unknown codes are skipped,
		// never auto-added; remaining groups keep collecting.
		if phpEmpty(group.From) {
			continue
		}
		if entry, ok := cfg[group.From]; !ok || len(entry) == 0 {
			// PHP uses empty($players[$vv]), so an empty config entry counts as
			// a missing player too.
			if !seen[group.From] {
				skipped = append(skipped, group.From)
				seen[group.From] = true
			}
			continue
		}
		if rtrimHash {
			group.URL = strings.TrimRight(group.URL, "#")
		} else {
			// PHP rtrim() without a charlist trims " \t\n\r\0\x0B".
			group.URL = strings.TrimRight(group.URL, " \t\n\r\x00\x0b")
		}
		kept = append(kept, group)
	}
	return kept, skipped
}

// collectGroupsByCodes keeps only groups whose code is listed in
// ",filter_from," (the "地址过滤" feature).
func collectGroupsByCodes(groups []collectSourceGroup, filterFrom string) []collectSourceGroup {
	haystack := "," + filterFrom + ","
	out := make([]collectSourceGroup, 0, len(groups))
	for _, group := range groups {
		if strings.Contains(haystack, ","+group.From+",") {
			out = append(out, group)
		}
	}
	return out
}

func collectRecStr(rec gdb.Record, key string) string {
	if rec == nil {
		return ""
	}
	if v, ok := rec[key]; ok && v != nil {
		return v.String()
	}
	return ""
}

func collectRecInt(rec gdb.Record, key string) int {
	if rec == nil {
		return 0
	}
	if v, ok := rec[key]; ok && v != nil {
		return v.Int()
	}
	return 0
}

// findCollectVodRecord mirrors the $where construction in Collect::vod_data().
func findCollectVodRecord(db gdb.DB, table string, v g.Map, vodCfg g.Map) (gdb.Record, error) {
	inrule := "," + gconv.String(vodCfg["inrule"])
	where := map[string]interface{}{}
	if strings.Contains(inrule, "a") {
		where["vod_name"] = macFilterXSS(gconv.String(v["vod_name"]))
	}
	if strings.Contains(inrule, "b") && !phpEmpty(v["type_id"]) {
		where["type_id"] = gconv.Int(v["type_id"])
	}
	if strings.Contains(inrule, "c") && !phpEmpty(v["vod_year"]) {
		where["vod_year"] = gconv.String(v["vod_year"])
	}
	if strings.Contains(inrule, "d") && !phpEmpty(v["vod_area"]) {
		where["vod_area"] = gconv.String(v["vod_area"])
	}
	if strings.Contains(inrule, "e") && !phpEmpty(v["vod_lang"]) {
		where["vod_lang"] = gconv.String(v["vod_lang"])
	}
	if strings.Contains(inrule, "h") && !phpEmpty(v["vod_douban_id"]) {
		where["vod_douban_id"] = gconv.Int(v["vod_douban_id"])
	}

	actor := strings.TrimSpace(gconv.String(v["vod_actor"]))
	director := strings.TrimSpace(gconv.String(v["vod_director"]))
	var actorPatterns []string
	if strings.Contains(inrule, "f") && actor != "" {
		// mac_like_arr() keeps empty segments, which become the broad pattern
		// '%%'. Mirror that instead of silently dropping them.
		for _, part := range strings.Split(macFilterXSS(actor), ",") {
			actorPatterns = append(actorPatterns, "%"+part+"%")
		}
	}
	if strings.Contains(inrule, "g") && director != "" {
		where["vod_director"] = macFilterXSS(director)
	}

	// PHP only falls back to vod_name when the whole $where (including the
	// actor LIKE clause) ended up empty.
	if len(where) == 0 && len(actorPatterns) == 0 && !phpEmpty(v["vod_name"]) {
		where["vod_name"] = macFilterXSS(gconv.String(v["vod_name"]))
	}

	blend := len(actorPatterns) > 0 && strings.Contains(inrule, "g") && director != ""
	model := db.Model(table)
	if blend {
		delete(where, "vod_director")
	}
	for k, value := range where {
		model = model.Where(k, value)
	}

	if len(actorPatterns) > 0 {
		clause := "vod_actor LIKE ?"
		args := []interface{}{actorPatterns[0]}
		for _, pattern := range actorPatterns[1:] {
			clause += " OR vod_actor LIKE ?"
			args = append(args, pattern)
		}
		if blend {
			model = model.Where("(vod_director = ? OR ("+clause+"))", append([]interface{}{director}, args...)...)
		} else {
			model = model.Where("("+clause+")", args...)
		}
	}

	return model.One()
}

// sortPlayURLsList mirrors Collect::sortPlayUrls(): episode numbers are used
// as sort keys; date+上/中/下 entries keep only the highest priority part per
// date; URLs without a recognisable key keep their original order at the end.
func sortPlayURLsList(urls []string) []string {
	type datePart struct {
		priority int
		url      string
	}
	sorted := map[int]string{}
	datePartMap := map[string]datePart{}
	unmatched := make([]string, 0)
	episodeRE := regexp.MustCompile(`(?:第|EP|E)?(\d+)(?:集|话|回)?`)
	dateRE := regexp.MustCompile(`(\d{8})([上中下])`)
	priority := map[string]int{"上": 1, "中": 2, "下": 3}

	for _, raw := range urls {
		if raw == "" {
			continue
		}
		if m := episodeRE.FindStringSubmatch(raw); m != nil {
			n, _ := strconv.Atoi(m[1])
			sorted[n] = raw
			continue
		}
		if m := dateRE.FindStringSubmatch(raw); m != nil {
			date, part := m[1], m[2]
			if old, ok := datePartMap[date]; !ok || priority[part] > old.priority {
				datePartMap[date] = datePart{priority: priority[part], url: raw}
			}
			continue
		}
		unmatched = append(unmatched, raw)
	}

	keys := make([]int, 0, len(sorted))
	for k := range sorted {
		keys = append(keys, k)
	}
	// small slice, insertion sort keeps this dependency-free
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	out := make([]string, 0, len(sorted)+len(datePartMap)+len(unmatched))
	for _, k := range keys {
		out = append(out, sorted[k])
	}
	dates := make([]string, 0, len(datePartMap))
	for d := range datePartMap {
		dates = append(dates, d)
	}
	for i := 1; i < len(dates); i++ {
		for j := i; j > 0 && dates[j] < dates[j-1]; j-- {
			dates[j], dates[j-1] = dates[j-1], dates[j]
		}
	}
	for _, d := range dates {
		out = append(out, datePartMap[d].url)
	}
	out = append(out, unmatched...)
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// vodXMLReplace mirrors Collect::vod_xml_replace().
func vodXMLReplace(url string) string {
	parts := strings.Split(strings.ReplaceAll(url, "||", "//"), "#")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		fields := strings.Split(part, "$")
		if len(fields) > 1 {
			out = append(out, fields[0]+"$"+strings.TrimSpace(fields[1]))
		} else {
			out = append(out, strings.TrimSpace(fields[0]))
		}
	}
	return strings.Join(out, "#")
}

// syncCollectImage is a best-effort port of Image::down_load(). When image
// syncing is off it returns the original URL, which is the common case.
func syncCollectImage(picStatus int, picURL, flag string) string {
	if picStatus != 1 || !strings.HasPrefix(strings.ToLower(picURL), "http") {
		return picURL
	}
	cleanURL := strings.ReplaceAll(picURL, "#err", "")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(cleanURL)
	if err != nil {
		return picURL + "#err"
	}
	defer resp.Body.Close()
	data := make([]byte, 0)
	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			data = append(data, buf[:n]...)
		}
		if readErr != nil {
			break
		}
		if len(data) > 32*1024*1024 {
			return cleanURL + "#err"
		}
	}
	if len(data) < 10 {
		return picURL + "#err"
	}
	ext := strings.ToLower(filepath.Ext(cleanURL))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		ext = strings.TrimPrefix(ext, ".")
	default:
		ext = "jpg"
	}
	ymd := time.Now().Format("20060102")
	nDir := ymd + "-1"
	base := filepath.Join("upload", flag)
	for i := 1; i <= 100; i++ {
		nDir = ymd + "-" + strconv.Itoa(i)
		candidate := filepath.Join(base, nDir)
		entries, statErr := os.ReadDir(candidate)
		if statErr != nil || len(entries) <= 999 {
			break
		}
	}
	saveDir := filepath.Join(base, nDir)
	if err := os.MkdirAll(saveDir, 0755); err != nil {
		return cleanURL
	}
	name := fmt.Sprintf("%x.%s", md5.Sum([]byte(cleanURL+time.Now().String())), ext)
	if err := os.WriteFile(filepath.Join(saveDir, name), data, 0644); err != nil {
		return cleanURL
	}
	return filepath.ToSlash(filepath.Join("upload", flag, nDir, name))
}

type collectEpisodeCount struct {
	From  string
	Count int
}

// handleCollectVodRemarks mirrors Collect::handleVodRemarksUpdate().
func handleCollectVodRemarks(v g.Map, record gdb.Record, update g.Map, counts []collectEpisodeCount) (string, bool) {
	apiRemarks := gconv.String(v["vod_remarks"])
	infoRemarks := collectRecStr(record, "vod_remarks")
	if apiRemarks != "" && apiRemarks != infoRemarks {
		return apiRemarks, true
	}

	if len(counts) == 0 && !phpEmpty(v["vod_play_from"]) {
		froms := strings.Split(gconv.String(v["vod_play_from"]), "$$$")
		urls := strings.Split(gconv.String(v["vod_play_url"]), "$$$")
		for i, from := range froms {
			if from == "" || i >= len(urls) {
				continue
			}
			count := 0
			if urls[i] != "" {
				count = len(strings.Split(urls[i], "#"))
			}
			// PHP keys the array by play_from, so a repeated code keeps its
			// original position but the last episode count wins.
			found := false
			for idx := range counts {
				if counts[idx].From == from {
					counts[idx].Count = count
					found = true
					break
				}
			}
			if !found {
				counts = append(counts, collectEpisodeCount{From: from, Count: count})
			}
		}
	}

	if len(counts) > 0 {
		maxFrom := ""
		maxCount := 0
		for _, item := range counts {
			if item.Count > maxCount {
				maxCount = item.Count
				maxFrom = item.From
			}
		}
		// findMaxEpisodePlayGroup() returns '' when every group is empty;
		// getRemarksByPlayGroup() then returns null without looking at the API
		// remarks.
		if maxFrom != "" {
			currentNote := gconv.String(v["vod_play_note"])
			if note, ok := update["vod_play_note"]; ok {
				currentNote = gconv.String(note)
			}
			froms := strings.Split(gconv.String(v["vod_play_from"]), "$$$")
			notes := strings.Split(currentNote, "$$$")
			for idx, from := range froms {
				if from == maxFrom && idx < len(notes) && notes[idx] != "" {
					return notes[idx], true
				}
			}
			// getRemarksByPlayGroup() falls back to the API remarks even when
			// the value equals the stored one; the final alignment step drops
			// it again when it did not really change.
			if apiRemarks != "" {
				return apiRemarks, true
			}
		}
	}

	if apiRemarks != "" && apiRemarks != infoRemarks {
		return apiRemarks, true
	}
	return "", false
}

// collectRandomInt mirrors PHP rand($min, $max), including reversed ranges.
func collectRandomInt(min, max int) int {
	if min > max {
		min, max = max, min
	}
	if min == max {
		return min
	}
	return rand.Intn(max-min+1) + min
}

func collectRound1(v float64) float64 {
	return math.Round(v*10) / 10
}

// joinIntList renders a list of ids the way PHP's join(',', $list) does.
func joinIntList(list []int) string {
	parts := make([]string, 0, len(list))
	for _, n := range list {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ",")
}

// uniqueStrings mirrors PHP array_unique(): the first occurrence wins and the
// result is reindexed.
func uniqueStrings(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, v := range list {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// indexOfString mirrors array_search() for a plain string list.
func indexOfString(list []string, needle string) int {
	for i, v := range list {
		if v == needle {
			return i
		}
	}
	return -1
}

// setCollectGroupValue assigns list[index] after padding, matching PHP's
// permissive array assignment when the note/url lists are shorter than the
// play/download-from list.
func setCollectGroupValue(list []string, index int, value string) []string {
	for len(list) <= index {
		list = append(list, "")
	}
	list[index] = value
	return list
}

// applyRandomWords mirrors mac_rep_pse_rnd(): prepend a pseudo-random sentence
// to empty content or insert it after the first sentence boundary. crc32 keeps
// the choice stable for identical content, like the upstream implementation.
func applyRandomWords(words []string, txt string) string {
	if len(words) == 0 {
		return txt
	}
	if txt == "" {
		return words[collectRandomInt(0, len(words)-1)]
	}
	id := int(crc32.ChecksumIEEE([]byte(txt)))
	word := words[id%len(words)]

	pos := -1
	for _, delimiter := range []string{"<br>", "<br/>", "<br />", "</p>", "。", "！", "!", "？", "?"} {
		if idx := strings.Index(txt, delimiter); idx > 0 {
			// mb_strpos() counts characters, not bytes.
			pos = utf8.RuneCountInString(txt[:idx])
			break
		}
	}
	if pos > 0 {
		// PHP: mac_substring($txt,$j-1) . word . mac_substring($txt,$k-$j,$j)
		total := utf8.RuneCountInString(txt)
		return macSubstringFrom(txt, pos-1, 0) + word + macSubstringFrom(txt, total-pos, pos)
	}
	return word + txt
}

// macGetTag mirrors mac_get_tag() from application/common.php. It is a
// best-effort remote keyword suggestion endpoint; failures return "".
func macGetTag(title, content string) string {
	plain := collectTagRE.ReplaceAllString(content, "")
	rawURLEncode := func(s string) string {
		// rawurlencode() encodes spaces as %20, unlike url.QueryEscape().
		return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
	}
	endpoint := "http://api.dplayersstatic.com/keyword/index?name=" +
		rawURLEncode(title) + "&txt=" + rawURLEncode(title) +
		rawURLEncode(macSubstring(plain, 200))
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var payload struct {
		Code int      `json:"code"`
		Data []string `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ""
	}
	if payload.Code != 1 {
		return ""
	}
	return strings.Join(payload.Data, ",")
}

// collectVodColumns is the column whitelist of the vod/drama tables. PHP's
// ThinkPHP model silently drops keys that are not real columns; doing the same
// keeps a remote API from breaking the insert with an unknown vod_* field.
var collectVodColumns = map[string]bool{
	"type_id": true, "type_id_1": true, "group_id": true,
	"vod_name": true, "vod_sub": true, "vod_en": true, "vod_status": true,
	"vod_audit_remark": true, "vod_letter": true, "vod_color": true,
	"vod_tag": true, "vod_class": true, "vod_pic": true,
	"vod_pic_thumb": true, "vod_pic_slide": true, "vod_pic_original": true,
	"vod_pic_screenshot": true, "vod_actor": true, "vod_director": true,
	"vod_writer": true, "vod_behind": true, "vod_blurb": true,
	"vod_remarks": true, "vod_pubdate": true, "vod_publish_time": true,
	"vod_total": true, "vod_serial": true, "vod_tv": true,
	"vod_weekday": true, "vod_area": true, "vod_lang": true,
	"vod_year": true, "vod_version": true, "vod_state": true,
	"vod_author": true, "vod_jumpurl": true, "vod_tpl": true,
	"vod_tpl_play": true, "vod_tpl_down": true, "vod_isend": true,
	"vod_lock": true, "vod_level": true, "vod_copyright": true,
	"vod_points": true, "vod_points_play": true, "vod_points_down": true,
	"vod_hits": true, "vod_hits_day": true, "vod_hits_week": true,
	"vod_hits_month": true, "vod_duration": true, "vod_up": true,
	"vod_down": true, "vod_score": true, "vod_score_all": true,
	"vod_score_num": true, "vod_time": true, "vod_time_add": true,
	"vod_time_update": true, "vod_stint_play": true, "vod_stint_down": true,
	"vod_time_hits": true, "vod_time_make": true, "vod_recycle_time": true,
	"vod_trysee": true, "vod_douban_id": true, "vod_douban_score": true,
	"vod_reurl": true, "vod_rel_vod": true, "vod_rel_art": true,
	"vod_pwd": true, "vod_pwd_url": true, "vod_pwd_play": true,
	"vod_pwd_play_url": true, "vod_pwd_down": true, "vod_pwd_down_url": true,
	"vod_content": true, "vod_play_from": true, "vod_play_server": true,
	"vod_play_note": true, "vod_play_url": true, "vod_down_from": true,
	"vod_down_server": true, "vod_down_note": true, "vod_down_url": true,
	"vod_plot": true, "vod_plot_name": true, "vod_plot_detail": true,
	"vod_share_count": true,
}

// buildCollectInsertData mirrors PHP's "insert the whole $v" behaviour: every
// collected vod_* column (plus type_id/type_id_1) is written, while helper-only
// keys such as type_name and vod_id are dropped.
func buildCollectInsertData(item g.Map) g.Map {
	data := g.Map{}
	for key, value := range item {
		if key == "vod_id" {
			continue
		}
		if collectVodColumns[key] {
			data[key] = value
		}
	}

	intFields := []string{
		"vod_status", "vod_lock", "vod_level", "vod_hits", "vod_hits_day",
		"vod_hits_week", "vod_hits_month", "vod_up", "vod_down",
		"vod_score_all", "vod_score_num", "vod_stint_play", "vod_stint_down",
		"vod_total", "vod_serial", "vod_isend", "vod_weekday", "vod_douban_id",
		"vod_plot", "vod_time", "vod_time_add", "vod_time_update",
		"vod_points", "vod_points_play", "vod_points_down",
	}
	for _, key := range intFields {
		if _, ok := data[key]; ok {
			data[key] = gconv.Int(data[key])
		}
	}
	if _, ok := data["vod_score"]; ok {
		data["vod_score"] = gconv.Float64(data["vod_score"])
	}
	return data
}
