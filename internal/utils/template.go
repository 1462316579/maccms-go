package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"maccms-go/internal/config"
	"maccms-go/internal/i18n"
)

var funcMap = template.FuncMap{
	"json": func(v interface{}) template.JS {
		data, err := json.Marshal(v)
		if err != nil {
			return template.JS("null")
		}
		return template.JS(data)
	},
	"default": func(defaultValue, value interface{}) interface{} {
		if value == nil || value == "" {
			return defaultValue
		}
		return value
	},
	"lang": func(key string) string {
		return i18n.GetInstance().T(key)
	},
	"url": func(path string, params ...interface{}) string {
		result := config.GetInstance().GetAdminPath() + "/" + path
		if len(params) > 0 {
			result += "?"
			for i, p := range params {
				if i > 0 {
					result += "&"
				}
				result += fmt.Sprintf("%v", p)
			}
		}
		return result
	},
	"now": func() string {
		return FormatTime(time.Now().Unix())
	},
	"date": func(t int64) string {
		return FormatTime(t)
	},
	"toint": func(v interface{}) int64 {
		switch val := v.(type) {
		case int:
			return int64(val)
		case int64:
			return val
		case float64:
			return int64(val)
		case string:
			var i int64
			fmt.Sscanf(val, "%d", &i)
			return i
		default:
			return 0
		}
	},
	"tplURL": func(path string, params ...string) template.HTML {
		result := config.GetInstance().GetAdminPath() + "/" + path
		for _, p := range params {
			if p != "" {
				if strings.Contains(result, "?") {
					result += "&" + p
				} else {
					result += "?" + p
				}
			}
		}
		return template.HTML(result)
	},
	"addslashes": func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'")
	},
	"mac_url_img": func(s string) string {
		if strings.HasPrefix(s, "http") {
			return s
		}
		if s == "" {
			return "/static/images/nopic.gif"
		}
		return "/" + s
	},
	"mac_filter_xss": func(s string) string {
		replacer := strings.NewReplacer(
			"<", "",
			">", "",
			"'", "",
			"\"", "",
			"script", "",
			"javascript", "",
		)
		return replacer.Replace(s)
	},
	"mac_restore_htmlfilter": func(s string) string {
		return s
	},
	"mac_substring": func(s string, n int) string {
		runes := []rune(s)
		if len(runes) > n {
			return string(runes[:n])
		}
		return s
	},
	"mac_str_correct": func(s, old, new string) string {
		return strings.ReplaceAll(s, old, new)
	},
	"mac_day": func(t int64, color string) template.HTML {
		now := time.Now()
		target := time.Unix(t, 0)
		diff := now.Sub(target)
		seconds := int(diff.Seconds())

		if seconds < 60 {
			return template.HTML("<span class='layui-badge layui-bg-green'>刚刚</span>")
		} else if seconds < 3600 {
			minutes := seconds / 60
			return template.HTML(fmt.Sprintf("<span class='layui-badge layui-bg-blue'>%d分钟前</span>", minutes))
		} else if seconds < 86400 {
			hours := seconds / 3600
			return template.HTML(fmt.Sprintf("<span class='layui-badge layui-bg-orange'>%d小时前</span>", hours))
		} else if seconds < 604800 {
			days := seconds / 86400
			return template.HTML(fmt.Sprintf("<span class='layui-badge'>%d天前</span>", days))
		}
		return template.HTML(FormatTime(t))
	},
	"mac_url_content_img": func(s string) string {
		return s
	},
	"count": func(s string) int {
		return len(s)
	},
	"explode": func(sep, s string) []string {
		return strings.Split(s, sep)
	},
	"strpos": func(haystack, needle interface{}) bool {
		hStr := fmt.Sprintf("%v", haystack)
		nStr := fmt.Sprintf("%v", needle)
		return strings.Contains(hStr, nStr)
	},
	"strtoupper": func(s string) string {
		return strings.ToUpper(s)
	},
	"in_array": func(needle interface{}, haystack interface{}) bool {
		if haystack == nil {
			return false
		}
		switch h := haystack.(type) {
		case []interface{}:
			for _, v := range h {
				if fmt.Sprintf("%v", v) == fmt.Sprintf("%v", needle) {
					return true
				}
			}
		case []string:
			for _, v := range h {
				if v == fmt.Sprintf("%v", needle) {
					return true
				}
			}
		case string:
			return h == fmt.Sprintf("%v", needle)
		}
		return false
	},
	"isset": func(v interface{}) bool {
		return v != nil
	},
	"empty": func(v interface{}) bool {
		if v == nil {
			return true
		}
		switch val := v.(type) {
		case string:
			return val == "" || val == "0"
		case int:
			return val == 0
		case int64:
			return val == 0
		case float64:
			return val == 0
		case bool:
			return !val
		case []interface{}:
			return len(val) == 0
		case []string:
			return len(val) == 0
		case map[string]interface{}:
			return len(val) == 0
		}
		return false
	},
	"is_array": func(v interface{}) bool {
		switch v.(type) {
		case []interface{}, []string, []map[string]interface{}, []int, []int64, []float64:
			return true
		}
		return false
	},
	"mod": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a % b
	},
	"toString": func(v interface{}) string {
		return fmt.Sprintf("%v", v)
	},
	"add": func(a, b interface{}) int64 {
		va := toInt64(a)
		vb := toInt64(b)
		return va + vb
	},
	"sub": func(a, b interface{}) int64 {
		va := toInt64(a)
		vb := toInt64(b)
		return va - vb
	},
	"mul": func(a, b interface{}) int64 {
		va := toInt64(a)
		vb := toInt64(b)
		return va * vb
	},
	"div": func(a, b interface{}) int64 {
		va := toInt64(a)
		vb := toInt64(b)
		if vb == 0 {
			return 0
		}
		return va / vb
	},
	"egt": func(a, b interface{}) bool {
		va := toInt64(a)
		vb := toInt64(b)
		return va >= vb
	},
	"safehtml": func(s string) template.HTML {
		return template.HTML(s)
	},
	"mac_replace_text": func(text string, typ int) string {
		return MacReplaceText(text, typ)
	},
	"mac_get_mid_text": func(mid interface{}) string {
		midStr := fmt.Sprintf("%v", mid)
		midMap := map[string]string{
			"1":  i18n.GetInstance().T("vod"),
			"2":  i18n.GetInstance().T("art"),
			"3":  i18n.GetInstance().T("topic"),
			"4":  i18n.GetInstance().T("comment"),
			"5":  i18n.GetInstance().T("gbook"),
			"6":  i18n.GetInstance().T("user"),
			"7":  i18n.GetInstance().T("label"),
			"8":  i18n.GetInstance().T("actor"),
			"9":  i18n.GetInstance().T("role"),
			"10": i18n.GetInstance().T("plot"),
			"11": i18n.GetInstance().T("website"),
			"12": i18n.GetInstance().T("manga"),
			"13": i18n.GetInstance().T("drama_module"),
		}
		if text, ok := midMap[midStr]; ok {
			return text
		}
		return midStr
	},
	"nestedIndex": func(m interface{}, keys ...interface{}) interface{} {
		current := m
		for _, key := range keys {
			if current == nil {
				return nil
			}
			mapVal, ok := current.(map[string]interface{})
			if !ok {
				return nil
			}
			keyStr := fmt.Sprintf("%v", key)
			current = mapVal[keyStr]
		}
		return current
	},
	"str_replace": func(search, replace, subject string) string {
		return strings.ReplaceAll(subject, search, replace)
	},
}

type TemplateEngine struct {
	templates map[string]*template.Template
	viewPath  string
}

func NewTemplateEngine(viewPath string) *TemplateEngine {
	return &TemplateEngine{
		templates: make(map[string]*template.Template),
		viewPath:  viewPath,
	}
}

func (te *TemplateEngine) Parse(layout string, views ...string) (*template.Template, error) {
	name := views[0]
	if tpl, ok := te.templates[name]; ok {
		return tpl, nil
	}

	var paths []string
	if layout != "" {
		paths = append(paths, filepath.Join(te.viewPath, layout))
	}
	for _, v := range views {
		paths = append(paths, filepath.Join(te.viewPath, v))
	}

	tpl := template.New(name).Funcs(funcMap)
	for _, p := range paths {
		content, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		str := string(content)
		str = TranslateTemplateSyntax(str)
		tpl, err = tpl.Parse(str)
		if err != nil {
			return nil, fmt.Errorf("template parse error in %s: %v", p, err)
		}
	}

	te.templates[name] = tpl
	return tpl, nil
}

func (te *TemplateEngine) Render(writer interface{}, name string, data interface{}) error {
	tpl, ok := te.templates[name]
	if !ok {
		return fmt.Errorf("template %s not found", name)
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return err
	}

	if rw, ok := writer.(interface{ Write([]byte) (int, error) }); ok {
		_, err := rw.Write(buf.Bytes())
		return err
	}
	return nil
}

func TranslateTemplateSyntax(tpl string) string {
	result := tpl

	// 0a. Protect existing Go template actions {{...}} from being corrupted
	// by the ThinkPHP-to-Go conversion (e.g. {{$k1}} should not become {{{$.k1}}}).
	// We extract them before conversion and restore after.
	var savedActions []string
	reGoAction := regexp.MustCompile(`\{\{[^}]*\}\}`)
	result = reGoAction.ReplaceAllStringFunc(result, func(match string) string {
		idx := len(savedActions)
		savedActions = append(savedActions, match)
		return fmt.Sprintf("\x03ACT%d\x03", idx)
	})

	// 0. Handle {:url('path')} function calls - convert to {{url "path"}}
	reUrlFunc := regexp.MustCompile(`\{:url\('([^']*)'\)\}`)
	result = reUrlFunc.ReplaceAllStringFunc(result, func(match string) string {
		sub := reUrlFunc.FindStringSubmatch(match)
		return `{{url "` + sub[1] + `"}}`
	})
	reUrlFunc2 := regexp.MustCompile(`\{:url\("([^"]*)"\)\}`)
	result = reUrlFunc2.ReplaceAllStringFunc(result, func(match string) string {
		sub := reUrlFunc2.FindStringSubmatch(match)
		return `{{url "` + sub[1] + `"}}`
	})

	// 0b. Handle {:json_encode(...)} - replace with empty JSON value
	reJsonEncode := regexp.MustCompile(`\{:json_encode\([^}]*\)\}`)
	result = reJsonEncode.ReplaceAllString(result, `""`)

	// 1. Convert ThinkPHP {:lang('key')} and {:lang("key")} to Go template {{lang "key"}}
	reLang := regexp.MustCompile(`\{:lang\('([^']*)'\)\}`)
	result = reLang.ReplaceAllStringFunc(result, func(match string) string {
		sub := reLang.FindStringSubmatch(match)
		return `{{lang "` + sub[1] + `"}}`
	})
	reLang2 := regexp.MustCompile(`\{:lang\("([^"]*)"\)\}`)
	result = reLang2.ReplaceAllStringFunc(result, func(match string) string {
		sub := reLang2.FindStringSubmatch(match)
		return `{{lang "` + sub[1] + `"}}`
	})

	// 2. Convert ThinkPHP {volist name="var" id="vo"}...{/volist} to {{range $vo := .var}}...{{end}}
	// Handle both double-quoted (allowing single quotes inside) and single-quoted values
	reVolistOpen := regexp.MustCompile(`\{volist\s+name=("[^"]*"|'[^']*')\s+id=("[^"]*"|'[^']*')\s*\}`)
	// Collect range variable names for later replacement
	rangeVarSet := map[string]bool{}
	result = reVolistOpen.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVolistOpen.FindStringSubmatch(match)
		// Strip quotes and optional $ prefix from name
		nameVal := sub[1]
		if len(nameVal) >= 2 && (nameVal[0] == '"' || nameVal[0] == '\'') {
			nameVal = nameVal[1 : len(nameVal)-1]
		}
		nameVal = strings.TrimPrefix(nameVal, "$")
		// Strip quotes from id
		idVal := sub[2]
		if len(idVal) >= 2 && (idVal[0] == '"' || idVal[0] == '\'') {
			idVal = idVal[1 : len(idVal)-1]
		}
		varName := nameVal
		iterVar := idVal
		rangeVarSet[iterVar] = true
		// ThinkPHP volist provides $key as the array key; add it to range vars
		rangeVarSet["key"] = true
		if strings.Contains(varName, "[") {
			expr := convertThinkVarExpr("$" + varName)
			return `{{range $key, $` + iterVar + ` := ` + expr + `}}`
		}
		return `{{range $key, $` + iterVar + ` := .` + varName + `}}`
	})
	result = strings.ReplaceAll(result, `{/volist}`, `{{end}}`)
	// Replace {$iterVar} with a placeholder for range variables (before general variable conversion)
	// Use \x02 markers to prevent the general variable regex from matching
	for rv := range rangeVarSet {
		result = strings.ReplaceAll(result, "{$"+rv+"}", "\x02RV:"+rv+"\x02")
	}
	// Store range vars for use in convertThinkPHPExpr
	currentRangeVars = rangeVarSet

	// 3. Convert {else/} to {{else}}
	result = strings.ReplaceAll(result, `{else/}`, `{{else}}`)

	// 4. Convert {/if} to {{end}} (ThinkPHP closing tag)
	result = strings.ReplaceAll(result, `{/if}`, `{{end}}`)

	// 5. Convert {if condition="..."} and {elseif condition="..."} to Go template syntax
	// Use "([^"]*)" to match double-quoted conditions (which may contain single quotes inside)
	reThinkIf := regexp.MustCompile(`\{if\s+condition="([^"]*)"\s*\}`)
	result = reThinkIf.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkIf.FindStringSubmatch(match)
		return "{{if " + convertThinkPHPExpr(sub[1]) + "}}"
	})
	// Also handle {if condition='...'} with single quotes (when no single quotes inside condition)
	reThinkIfSingle := regexp.MustCompile(`\{if\s+condition='([^']*)'\s*\}`)
	result = reThinkIfSingle.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkIfSingle.FindStringSubmatch(match)
		return "{{if " + convertThinkPHPExpr(sub[1]) + "}}"
	})

	reThinkElseif := regexp.MustCompile(`\{elseif\s+condition="([^"]*)"\s*\}`)
	result = reThinkElseif.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkElseif.FindStringSubmatch(match)
		return "{{else if " + convertThinkPHPExpr(sub[1]) + "}}"
	})

	// 6. Convert ThinkPHP variable syntax with filters: {$var['key']|filter1|filter2='val'}
	// Must handle BEFORE the plain variable syntax (without filters)
	reThinkVarFilter := regexp.MustCompile(`\{\$([a-zA-Z_]\w*)((?:\['[^']*'\])*|(?:\.\w+)*)(\|[^}]*)\}`)
	result = reThinkVarFilter.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkVarFilter.FindStringSubmatch(match)
		varName := sub[1]
		accessors := sub[2]
		filters := sub[3]

		baseExpr := "$." + varName
		if strings.HasPrefix(accessors, "['") {
			reBracket := regexp.MustCompile(`\['([^']*)'\]`)
			keys := reBracket.FindAllStringSubmatch(accessors, -1)
			for _, k := range keys {
				baseExpr = "(index " + baseExpr + " \"" + k[1] + "\")"
			}
		} else if strings.HasPrefix(accessors, ".") {
			baseExpr = "$." + varName + accessors
		}

		result := applyFilters(baseExpr, filters)
		return "{{" + result + "}}"
	})

	// 7. Convert ThinkPHP variable syntax {$var['key1']['key2']} (no filters)
	reThinkVar := regexp.MustCompile(`\{\$([a-zA-Z_]\w*)((?:\['[^']*'\])*|(?:\.\w+)*)\}`)
	result = reThinkVar.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkVar.FindStringSubmatch(match)
		varName := sub[1]
		accessors := sub[2]

		if accessors == "" {
			return "{{$." + varName + "}}"
		}

		if strings.HasPrefix(accessors, "['") {
			reBracket := regexp.MustCompile(`\['([^']*)'\]`)
			keys := reBracket.FindAllStringSubmatch(accessors, -1)
			expr := "$." + varName
			for _, k := range keys {
				expr = "(index " + expr + " \"" + k[1] + "\")"
			}
			return "{{" + expr + "}}"
		}

		if strings.HasPrefix(accessors, ".") {
			return "{{$." + varName + accessors + "}}"
		}

		return match
	})

	// 8. Remove PHP code blocks {php}...{/php} (multi-line)
	rePhp := regexp.MustCompile(`(?s)\{php\}.*?\{/php\}`)
	result = rePhp.ReplaceAllString(result, "")

	// Remove <?php ... ?> PHP code blocks (multi-line)
	rePhpTags := regexp.MustCompile(`(?s)<\?php.*?\?>`)
	result = rePhpTags.ReplaceAllString(result, "")

	// 9. Convert ThinkPHP {include file="path" ...} to Go template {{template "path" .}}
	reInclude := regexp.MustCompile(`\{include\s+file="([^"]+)"[^}]*/?\}`)
	result = reInclude.ReplaceAllStringFunc(result, func(match string) string {
		sub := reInclude.FindStringSubmatch(match)
		path := sub[1]
		path = strings.ReplaceAll(path, "../../../application/admin/view_new/", "admin/")
		path = strings.ReplaceAll(path, "application/admin/view_new/", "admin/")
		if !strings.HasSuffix(path, ".html") {
			path += ".html"
		}
		return fmt.Sprintf(`{{template "%s" .}}`, path)
	})

	// 10. Convert {empty name="..."} and {notempty name="..."}
	reEmpty := regexp.MustCompile(`\{empty\s+name=['"]([^'"]+)['"]\s*\}`)
	result = reEmpty.ReplaceAllStringFunc(result, func(match string) string {
		sub := reEmpty.FindStringSubmatch(match)
		varName := convertThinkVarName(sub[1])
		return "{{if not " + varName + "}}"
	})

	reNotempty := regexp.MustCompile(`\{notempty\s+name=['"]([^'"]+)['"]\s*\}`)
	result = reNotempty.ReplaceAllStringFunc(result, func(match string) string {
		sub := reNotempty.FindStringSubmatch(match)
		varName := convertThinkVarName(sub[1])
		return "{{if " + varName + "}}"
	})

	// 11. Convert {eq name="..." value="..."} and {neq name="..." value="..."}
	reEqTag := regexp.MustCompile(`\{eq\s+name=['"]([^'"]+)['"]\s+value=['"]([^'"]+)['"]\s*\}`)
	result = reEqTag.ReplaceAllStringFunc(result, func(match string) string {
		sub := reEqTag.FindStringSubmatch(match)
		return "{{if eq " + convertThinkVarName(sub[1]) + " \"" + sub[2] + "\"}}"
	})

	reNeqTag := regexp.MustCompile(`\{neq\s+name=['"]([^'"]+)['"]\s+value=['"]([^'"]+)['"]\s*\}`)
	result = reNeqTag.ReplaceAllStringFunc(result, func(match string) string {
		sub := reNeqTag.FindStringSubmatch(match)
		return "{{if ne " + convertThinkVarName(sub[1]) + " \"" + sub[2] + "\"}}"
	})

	// 12. Restore range variable placeholders to {{$varName}}
	for rv := range currentRangeVars {
		result = strings.ReplaceAll(result, "\x02RV:"+rv+"\x02", "{{$"+rv+"}}")
	}

	// 13. Restore protected Go template actions BEFORE fixTemplateAction so that
	// pre-converted templates also get their eq/ne numbers quoted, etc.
	for i, action := range savedActions {
		result = strings.ReplaceAll(result, fmt.Sprintf("\x03ACT%d\x03", i), action)
	}

	// 14. Fix ThinkPHP/PHP syntax remnants within Go template actions {{ ... }}
	reAction := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	result = reAction.ReplaceAllStringFunc(result, fixTemplateAction)

	return result
}

// applyFilters applies ThinkPHP template variable filters to a Go template expression.
func applyFilters(baseExpr, filters string) string {
	filterList := strings.Split(strings.TrimPrefix(filters, "|"), "|")
	expr := baseExpr
	for _, f := range filterList {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		parts := strings.SplitN(f, "=", 2)
		filterName := parts[0]
		var arg string
		if len(parts) > 1 {
			arg = parts[1]
			if strings.HasPrefix(arg, "'") && strings.HasSuffix(arg, "'") {
				arg = "\"" + arg[1:len(arg)-1] + "\""
			}
		}

		switch filterName {
		case "default":
			if arg == "" {
				arg = `""`
			}
			expr = "(or " + expr + " " + arg + ")"
		case "mac_filter_xss":
			expr = "mac_filter_xss " + expr
		case "mac_restore_htmlfilter":
			expr = "mac_restore_htmlfilter " + expr
		case "addslashes":
			expr = "addslashes " + expr
		default:
			expr = filterName + " " + expr
		}
	}
	return expr
}

// convertThinkVarExpr converts a ThinkPHP variable expression like
// "$config['app']['key']" to Go template syntax "(index (index $.config \"app\") \"key\")"
// Uses $. prefix so variables refer to top-level data even inside range loops.
func convertThinkVarExpr(expr string) string {
	expr = strings.TrimSpace(expr)
	if !strings.HasPrefix(expr, "$") {
		return expr
	}
	rest := expr[1:]
	reBracketVar := regexp.MustCompile(`^([a-zA-Z_]\w*)((?:\['[^']*'\])*)$`)
	m := reBracketVar.FindStringSubmatch(rest)
	if m == nil {
		return "$." + rest
	}
	varName := m[1]
	accessors := m[2]
	if accessors == "" {
		return "$." + varName
	}
	reBracket := regexp.MustCompile(`\['([^']*)'\]`)
	keys := reBracket.FindAllStringSubmatch(accessors, -1)
	result := "$." + varName
	for _, k := range keys {
		result = "(index " + result + " \"" + k[1] + "\")"
	}
	return result
}

// convertThinkVarName converts a ThinkPHP variable name to Go template syntax
func convertThinkVarName(name string) string {
	if strings.HasPrefix(name, "$") {
		return convertThinkVarExpr(name)
	}
	return "$." + name
}

// convertThinkPHPExpr converts a ThinkPHP/PHP condition expression to Go template syntax.
func convertThinkPHPExpr(expr string) string {
	result := strings.TrimSpace(expr)

	// Handle isset(...) and !isset(...) calls first
	reIsset := regexp.MustCompile(`!?\s*isset\(([^)]+)\)`)
	result = reIsset.ReplaceAllStringFunc(result, func(match string) string {
		isNot := strings.HasPrefix(match, "!") || strings.HasPrefix(match, "! ")
		reInner := regexp.MustCompile(`isset\(([^)]+)\)`)
		sub := reInner.FindStringSubmatch(match)
		if sub == nil {
			return match
		}
		arg := strings.TrimSpace(sub[1])
		argExpr := convertThinkVarExpr(arg)
		if isNot {
			return "not (isset " + argExpr + ")"
		}
		return "isset " + argExpr
	})

	// Convert ThinkPHP variables $config['key']['key2'] to (index (index .config "key") "key2")
	reVarBracket := regexp.MustCompile(`\$([a-zA-Z_]\w*)((?:\['[^']*'\])+)`)
	result = reVarBracket.ReplaceAllStringFunc(result, func(match string) string {
		return convertThinkVarExpr(match)
	})

	// Convert simple $var (no brackets) to $.var or $var depending on context
	reSimpleVar := regexp.MustCompile(`\$([a-zA-Z_]\w*)`)
	result = reSimpleVar.ReplaceAllStringFunc(result, func(match string) string {
		varName := match[1:]
		if currentRangeVars[varName] {
			return "$" + varName
		}
		return "$." + varName
	})

	// Convert PHP single-quoted strings to double-quoted: 'value' -> "value"
	reSingleQuote := regexp.MustCompile(`'([^']*)'`)
	result = reSingleQuote.ReplaceAllString(result, `"$1"`)

	// Split by logical operators (||, &&, or, and) FIRST, then convert comparisons in each part
	result = convertLogicalOperatorsWithComparisons(result)

	return result
}

// convertLogicalOperatorsWithComparisons splits by logical operators,
// converts comparisons in each part, then rejoins with or/and functions
func convertLogicalOperatorsWithComparisons(expr string) string {
	// Replace logical operators with markers
	result := regexp.MustCompile(`\s+or\s+`).ReplaceAllString(expr, " \x01OR\x01 ")
	result = regexp.MustCompile(`\s+and\s+`).ReplaceAllString(result, " \x01AND\x01 ")
	result = strings.ReplaceAll(result, " || ", " \x01OR\x01 ")
	result = strings.ReplaceAll(result, " && ", " \x01AND\x01 ")
	result = strings.ReplaceAll(result, "||", " \x01OR\x01 ")
	result = strings.ReplaceAll(result, "&&", " \x01AND\x01 ")

	// If no logical operators, just convert comparisons and return
	if !strings.Contains(result, "\x01OR\x01") && !strings.Contains(result, "\x01AND\x01") {
		return convertComparisonsToPrefix(result)
	}

	// Split by markers
	parts := splitByLogicalOperators(result)
	if len(parts) == 1 {
		return convertComparisonsToPrefix(parts[0].expr)
	}

	// Convert comparisons in each expression part
	for i := range parts {
		if !parts[i].isOp {
			parts[i].expr = convertComparisonsToPrefix(parts[i].expr)
		}
	}

	// Rebuild with or/and functions
	return rebuildLogicalExpr(parts)
}

// convertComparisonsToPrefix converts infix comparisons (A eq B) to prefix (eq A B)
func convertComparisonsToPrefix(expr string) string {
	// Find comparison operators and rearrange to prefix notation
	// Operators: eq, neq, gt, lt, ge, le
	// We need to find: operand1 OP operand2
	// where operands can contain nested parentheses

	operators := []string{"eq", "neq", "gt", "lt", "ge", "le"}

	for _, op := range operators {
		result, changed := convertOneComparison(expr, op)
		if changed {
			expr = result
			// Try again with same operator for multiple comparisons
			for {
				result, changed = convertOneComparison(expr, op)
				if !changed {
					break
				}
				expr = result
			}
		}
	}
	return expr
}

// convertOneComparison finds and converts one instance of "A OP B" to "op A B"
func convertOneComparison(expr string, op string) (string, bool) {
	// Find the operator as a whole word surrounded by spaces
	searchStr := " " + op + " "
	idx := strings.Index(expr, searchStr)
	if idx < 0 {
		return expr, false
	}

	// Find the start of operand1 (go backwards from idx, respecting parens)
	opStart := idx + len(searchStr)
	leftStart := findOperandStart(expr, idx)
	if leftStart < 0 {
		return expr, false
	}
	left := strings.TrimSpace(expr[leftStart:idx])

	// Find the end of operand2 (go forwards from opStart, respecting parens)
	rightEnd := findOperandEnd(expr, opStart)
	if rightEnd < 0 {
		return expr, false
	}
	right := strings.TrimSpace(expr[opStart:rightEnd])

	// Convert operator
	goOp := op
	if op == "neq" {
		goOp = "ne"
	}

	// For eq/ne comparisons, quote numeric literals to avoid type mismatch
	// (config values from JSON are strings, so comparing with int fails)
	leftOperand := left
	rightOperand := right
	if goOp == "eq" || goOp == "ne" {
		if isNumericLiteral(rightOperand) {
			rightOperand = `"` + rightOperand + `"`
		}
		if isNumericLiteral(leftOperand) {
			leftOperand = `"` + leftOperand + `"`
		}
	}

	// Replace: left op right -> goOp left right
	result := expr[:leftStart] + goOp + " " + leftOperand + " " + rightOperand + expr[rightEnd:]
	return result, true
}

// isNumericLiteral returns true if s is a pure integer literal (optionally signed).
func isNumericLiteral(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s[0] == '-' || s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// findOperandStart finds the start of the operand before position pos
// by scanning backwards and respecting parenthesis nesting
func findOperandStart(s string, pos int) int {
	depth := 0
	i := pos - 1
	// Skip trailing whitespace
	for i >= 0 && (s[i] == ' ' || s[i] == '\t') {
		i--
	}
	if i < 0 {
		return 0
	}
	// Scan backwards
	for i >= 0 {
		if s[i] == ')' {
			depth++
		} else if s[i] == '(' {
			depth--
			if depth == 0 {
				// Found the opening paren of a balanced expression
				// Check if there's more before this (like "not" keyword)
				j := i - 1
				for j >= 0 && (s[j] == ' ' || s[j] == '\t') {
					j--
				}
				if j >= 0 {
					// Check for keyword like "not"
					wordStart := j
					for wordStart >= 0 && (isAlphaNum(s[wordStart])) {
						wordStart--
					}
					word := s[wordStart+1 : j+1]
					if word == "not" || word == "isset" {
						return wordStart + 1
					}
				}
				return i
			}
		} else if depth == 0 && !isOperandChar(s[i]) {
			return i + 1
		}
		i--
	}
	return 0
}

// findOperandEnd finds the end of the operand after position pos
// by scanning forwards and respecting parenthesis nesting
func findOperandEnd(s string, pos int) int {
	depth := 0
	i := pos
	// Skip leading whitespace
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) {
		return len(s)
	}
	// Scan forwards
	for i < len(s) {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				return i + 1
			}
		} else if depth == 0 && !isOperandChar(s[i]) {
			return i
		}
		i++
	}
	return len(s)
}

func isOperandChar(c byte) bool {
	return isAlphaNum(c) || c == '.' || c == '$' || c == '"' || c == '\'' || c == '_' || (c >= '0' && c <= '9')
}

func isAlphaNum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// convertLogicalOperators converts || and && to or and and functions
// Also handles PHP 'or' and 'and' keywords
func convertLogicalOperators(expr string) string {
	// Replace ' or ' and ' and ' keywords (word boundary) with markers
	result := regexp.MustCompile(`\s+or\s+`).ReplaceAllString(expr, " \x01OR\x01 ")
	result = regexp.MustCompile(`\s+and\s+`).ReplaceAllString(result, " \x01AND\x01 ")
	// Replace || and && with markers
	result = strings.ReplaceAll(result, " || ", " \x01OR\x01 ")
	result = strings.ReplaceAll(result, " && ", " \x01AND\x01 ")
	result = strings.ReplaceAll(result, "||", " \x01OR\x01 ")
	result = strings.ReplaceAll(result, "&&", " \x01AND\x01 ")

	// If no logical operators, return as-is
	if !strings.Contains(result, "\x01OR\x01") && !strings.Contains(result, "\x01AND\x01") {
		return result
	}

	// Split by markers and rebuild with or/and functions
	parts := splitByLogicalOperators(result)
	if len(parts) == 1 {
		return parts[0].expr
	}

	// Rebuild with or/and functions, handling AND precedence
	return rebuildLogicalExpr(parts)
}

type logicalPart struct {
	expr   string
	isOp   bool
	opKind string // "OR" or "AND"
}

func splitByLogicalOperators(s string) []logicalPart {
	var parts []logicalPart
	remaining := s
	for {
		orIdx := strings.Index(remaining, "\x01OR\x01")
		andIdx := strings.Index(remaining, "\x01AND\x01")

		if orIdx < 0 && andIdx < 0 {
			parts = append(parts, logicalPart{expr: strings.TrimSpace(remaining)})
			break
		}

		var idx int
		var opKind string
		if orIdx >= 0 && (andIdx < 0 || orIdx < andIdx) {
			idx = orIdx
			opKind = "OR"
		} else {
			idx = andIdx
			opKind = "AND"
		}

		parts = append(parts, logicalPart{expr: strings.TrimSpace(remaining[:idx])})
		parts = append(parts, logicalPart{isOp: true, opKind: opKind})
		remaining = remaining[idx+len("\x01OR\x01"):]
		if opKind == "AND" {
			remaining = s[idx+len("\x01AND\x01"):]
		}
		// Fix: need to recalculate from the correct position
		// Actually, let me just use strings.Split
		break
	}

	// Simpler approach: use strings.Split
	parts = nil
	orParts := strings.Split(s, "\x01OR\x01")
	for oi, orPart := range orParts {
		if oi > 0 {
			parts = append(parts, logicalPart{isOp: true, opKind: "OR"})
		}
		andParts := strings.Split(orPart, "\x01AND\x01")
		for ai, andPart := range andParts {
			if ai > 0 {
				parts = append(parts, logicalPart{isOp: true, opKind: "AND"})
			}
			parts = append(parts, logicalPart{expr: strings.TrimSpace(andPart)})
		}
	}

	return parts
}

func rebuildLogicalExpr(parts []logicalPart) string {
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0].expr
	}

	// Process AND operators first (higher precedence)
	// Group consecutive expressions joined by AND
	var groups []string
	currentGroup := []string{}
	for _, p := range parts {
		if p.isOp && p.opKind == "AND" {
			continue // skip the operator, we're collecting AND-grouped expressions
		} else if p.isOp && p.opKind == "OR" {
			// End current AND group
			if len(currentGroup) > 0 {
				if len(currentGroup) == 1 {
					groups = append(groups, currentGroup[0])
				} else {
					groups = append(groups, "and "+"("+strings.Join(currentGroup, ") (")+")")
				}
				currentGroup = nil
			}
		} else {
			currentGroup = append(currentGroup, p.expr)
		}
	}
	if len(currentGroup) > 0 {
		if len(currentGroup) == 1 {
			groups = append(groups, currentGroup[0])
		} else {
			groups = append(groups, "and "+"("+strings.Join(currentGroup, ") (")+")")
		}
	}

	if len(groups) == 1 {
		return groups[0]
	}

	// Join groups with or
	result := "or (" + groups[0] + ") (" + groups[1] + ")"
	for i := 2; i < len(groups); i++ {
		result = "or (" + result + ") (" + groups[i] + ")"
	}
	return result
}

// fixTemplateAction fixes PHP/ThinkPHP syntax remnants within a single {{ ... }} block
func fixTemplateAction(action string) string {
	result := action

	// 0. Convert dot-notation config access to nested index calls.
	// .config.key1.key2.key3 -> (index (index (index .config "key1") "key2") "key3")
	// $.config.key1.key2 -> (index (index $.config "key1") "key2") (preserve root $)
	// This is needed because config is map[string]interface{}, so dot access fails.
	reDotConfig := regexp.MustCompile(`(\$)?\.config((?:\.\w+)+)`)
	result = reDotConfig.ReplaceAllStringFunc(result, func(match string) string {
		sub := reDotConfig.FindStringSubmatch(match)
		prefix := sub[1]
		parts := strings.Split(strings.TrimPrefix(sub[2], "."), ".")
		expr := prefix + ".config"
		for _, p := range parts {
			expr = `(index ` + expr + ` "` + p + `")`
		}
		return expr
	})

	// 0b. Fix multi-argument index calls: (index .config "a" "b" "c") -> (index (index (index .config "a") "b") "c")
	// Go's index function only takes 2 args (map + key), so chains must be nested.
	reMultiIndex := regexp.MustCompile(`\(index (\S+) "(\w+)" "(\w+)"( "(\w+)")*\)`)
	for {
		newResult := reMultiIndex.ReplaceAllStringFunc(result, func(match string) string {
			sub := reMultiIndex.FindStringSubmatch(match)
			base := sub[1]
			keys := []string{sub[2], sub[3]}
			// sub[5], sub[7], etc. for additional keys (but regex only captures 5)
			// Use a different approach: find all "..." arguments
			allKeys := regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(match, -1)
			keys = nil
			for _, k := range allKeys {
				keys = append(keys, k[1])
			}
			expr := base
			for _, k := range keys {
				expr = `(index ` + expr + ` "` + k + `")`
			}
			return expr
		})
		if newResult == result {
			break
		}
		result = newResult
	}

	// 1. Remove PHP type casts: (string)(expr) -> (expr), (int)(expr) -> (expr), etc.
	reCast := regexp.MustCompile(`\((?:string|int|float|bool|array)\)\(`)
	result = reCast.ReplaceAllString(result, "(")

	// 2. Fix "str"["key"] -> "str" "key" (bracket access after string, inside index call)
	reStrKey := regexp.MustCompile(`"(\w+)"\["(\w+)"\]`)
	for {
		newResult := reStrKey.ReplaceAllString(result, `"$1" "$2"`)
		if newResult == result {
			break
		}
		result = newResult
	}

	// 3. Fix )["key"] -> merge into surrounding (index ...) call
	result = fixChainedIndexAccess(result)

	// 4. Fix empty( -> empty ( and is_array( -> is_array ( and isset( -> isset (
	result = strings.ReplaceAll(result, "empty(", "empty (")
	result = strings.ReplaceAll(result, "is_array(", "is_array (")
	result = strings.ReplaceAll(result, "isset(", "isset (")

	// 4b. Convert PHP function calls: strpos(expr1, expr2) -> strpos expr1 expr2
	result = convertPHPFuncCalls(result)

	// 4c. Fix PHP strict comparison: !==false -> remove (bool result is already correct)
	result = regexp.MustCompile(`\s*!==\s*false`).ReplaceAllString(result, "")
	result = regexp.MustCompile(`\s*!==\s*true`).ReplaceAllString(result, " not")

	// 5. Fix == and != operators: .x == "y" -> eq .x "y", .x == 0 -> eq .x "0"
	reEq := regexp.MustCompile(`(\.?\w+(?:\.\w+)*)\s*==\s*("[^"]*"|\d+)`)
	result = reEq.ReplaceAllStringFunc(result, func(match string) string {
		sub := reEq.FindStringSubmatch(match)
		right := sub[2]
		if isNumericLiteral(right) {
			right = `"` + right + `"`
		}
		return "eq " + sub[1] + " " + right
	})

	reNe := regexp.MustCompile(`(\.?\w+(?:\.\w+)*)\s*!=\s*("[^"]*"|\d+)`)
	result = reNe.ReplaceAllStringFunc(result, func(match string) string {
		sub := reNe.FindStringSubmatch(match)
		right := sub[2]
		if isNumericLiteral(right) {
			right = `"` + right + `"`
		}
		return "ne " + sub[1] + " " + right
	})

	// 6. Fix ThinkPHP infix comparison: $var eq 0 -> eq $var "0"
	// Require left operand to start with $ to avoid matching Go template keywords like "if eq"
	reThinkCmp := regexp.MustCompile(`(\$\w+(?:\.\w+)*)\s+(eq|neq|gt|lt|ge|le)\s+(\$?\w+(?:\.\w+)*|"[^"]*"|[-]?\d+)`)
	result = reThinkCmp.ReplaceAllStringFunc(result, func(match string) string {
		sub := reThinkCmp.FindStringSubmatch(match)
		left := sub[1]
		op := sub[2]
		right := sub[3]
		switch op {
		case "neq":
			op = "ne"
		}
		// Quote numeric literals for eq/ne to avoid string/int type mismatch
		if op == "eq" || op == "ne" {
			if isNumericLiteral(right) {
				right = `"` + right + `"`
			}
			if isNumericLiteral(left) {
				left = `"` + left + `"`
			}
		}
		return op + " " + left + " " + right
	})

	// 7. Quote numeric literals after ")" in eq/ne comparisons (pre-converted templates).
	// Pre-converted templates have patterns like: eq (index ...) 1  or  ne (index ...) 0
	// Config values from JSON are strings, so numbers must be quoted for eq/ne.
	// BUT skip when the expression involves data from controllers (not config),
	// which may use int types set by controllers/catch-all route.
	// Skip patterns: (index .info, (index $vo, (index $, (index .data, etc.
	if (strings.Contains(result, "eq ") || strings.Contains(result, "ne ")) && !isControllerDataComparison(result) {
		reParenNum := regexp.MustCompile(`(\))\s+(\d+)([\s)}\]])`)
		result = reParenNum.ReplaceAllString(result, `$1 "$2"$3`)
	}

	return result
}

// isControllerDataComparison checks if an eq/ne comparison involves
// controller-provided data (not config values). Config values are always
// strings (from JSON), while controller data may be int.
// Skip patterns like: (index .info, (index $vo, (index $, (index .data, etc.
func isControllerDataComparison(s string) bool {
	patterns := []string{
		"(index .info",
		"(index $vo",
		"(index $.",
		"(index .data",
		"(index .list",
		"(index .param",
		"(toint ",
	}
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// convertPHPFuncCalls converts PHP-style function calls funcname(arg1, arg2) to
// Go template style funcname arg1 arg2. Handles nested parentheses in arguments.
func convertPHPFuncCalls(s string) string {
	// Known PHP functions that should be converted
	phpFuncs := []string{"strpos", "str_replace", "strtolower", "strtoupper", "strlen",
		"substr", "count", "trim", "implode", "explode", "sprintf", "date"}
	for _, fn := range phpFuncs {
		s = convertOnePHPFunc(s, fn)
	}
	return s
}

// convertOnePHPFunc converts calls to a specific PHP function from parenthesized
// to Go template space-separated style.
func convertOnePHPFunc(s string, funcName string) string {
	search := funcName + "("
	idx := 0
	for {
		pos := strings.Index(s[idx:], search)
		if pos < 0 {
			break
		}
		pos += idx
		// Find the matching closing paren
		depth := 0
		argStart := pos + len(search)
		closePos := -1
		for i := argStart; i < len(s); i++ {
			if s[i] == '(' {
				depth++
			} else if s[i] == ')' {
				if depth == 0 {
					closePos = i
					break
				}
				depth--
			}
		}
		if closePos < 0 {
			idx = pos + 1
			continue
		}
		// Extract args and split by comma (respecting nested parens)
		argStr := s[argStart:closePos]
		args := splitArgsByComma(argStr)
		// Build Go template style: funcname arg1 arg2
		replacement := funcName
		for _, a := range args {
			a = strings.TrimSpace(a)
			if a != "" {
				replacement += " " + a
			}
		}
		s = s[:pos] + replacement + s[closePos+1:]
		idx = pos + len(replacement)
	}
	return s
}

// splitArgsByComma splits a string by commas, respecting nested parentheses.
func splitArgsByComma(s string) []string {
	var args []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
		} else if s[i] == ',' && depth == 0 {
			args = append(args, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		args = append(args, s[start:])
	}
	return args
}

// fixChainedIndexAccess converts )["key"] patterns by merging the key into the
// surrounding (index ...) call.
func fixChainedIndexAccess(s string) string {
	re := regexp.MustCompile(`\)\["(\w+)"\]`)

	for {
		loc := re.FindStringSubmatchIndex(s)
		if loc == nil {
			break
		}

		key := s[loc[2]:loc[3]]
		matchStart := loc[0]
		matchEnd := loc[1]
		closeParenIdx := matchStart

		exprStart := findMatchingParen(s, closeParenIdx)
		if exprStart < 0 {
			s = s[:matchStart] + "\x01" + s[matchStart+1:]
			continue
		}

		innerContent := s[exprStart+1 : closeParenIdx]
		trimmed := strings.TrimSpace(innerContent)

		if strings.HasPrefix(trimmed, "index ") {
			newExpr := "(" + innerContent + ` "` + key + `")`
			s = s[:exprStart] + newExpr + s[matchEnd:]
		} else {
			expr := s[exprStart : closeParenIdx+1]
			replacement := fmt.Sprintf(`(index %s "%s")`, expr, key)
			s = s[:exprStart] + replacement + s[matchEnd:]
		}

		s = strings.ReplaceAll(s, "\x01", ")")
	}

	s = strings.ReplaceAll(s, "\x01", ")")
	return s
}

// findMatchingParen finds the opening ( that matches the closing ) at position closeParen
func findMatchingParen(s string, closeParen int) int {
	depth := 0
	for i := closeParen; i >= 0; i-- {
		if s[i] == ')' {
			depth++
		} else if s[i] == '(' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (te *TemplateEngine) Clear() {
	te.templates = make(map[string]*template.Template)
}

func GetFuncMap() template.FuncMap {
	return funcMap
}

// toInt64 converts a value to int64 for arithmetic helpers.
func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int:
		return int64(val)
	case int8:
		return int64(val)
	case int16:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	case uint:
		return int64(val)
	case uint8:
		return int64(val)
	case uint16:
		return int64(val)
	case uint32:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		var i int64
		fmt.Sscanf(val, "%d", &i)
		return i
	case nil:
		return 0
	}
	return 0
}

// currentRangeVars tracks range variable names from volist tags for use in convertThinkPHPExpr
var currentRangeVars = map[string]bool{}
