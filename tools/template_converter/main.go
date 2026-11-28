package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reLang            = regexp.MustCompile(`\{:lang\(['"]([^'"]+)['"]\)\}`)
	reAddSlashesLang  = regexp.MustCompile(`\{:addslashes\(lang\(['"]([^'"]+)['"]\)\)\}`)
	reUrl             = regexp.MustCompile(`\{:url\(['"]([^'"]+)['"]\)\}`)
	reCsrf            = regexp.MustCompile(`\{:mac_admin_csrf_token\(\)\}`)
	reVar             = regexp.MustCompile(`\{\$([a-zA-Z_][a-zA-Z0-9_]*)\}`)
	reVarKey          = regexp.MustCompile(`\{\$([a-zA-Z_][a-zA-Z0-9_]*)\['([^']+)'\]\}`)
	reVarKey2         = regexp.MustCompile(`\{\$([a-zA-Z_][a-zA-Z0-9_]*)\['([^']+)'\]\['([^']+)'\]\}`)
	reMacVersion      = regexp.MustCompile(`\{\$MAC_VERSION\}`)
	reServerScript    = regexp.MustCompile(`\{\$_SERVER\['SCRIPT_NAME'\]\}`)
	reStatic          = regexp.MustCompile(`__STATIC__`)
	reRoot            = regexp.MustCompile(`__ROOT__`)
	reInclude         = regexp.MustCompile(`\{include\s+file="([^"]+)"\s*/?\}`)
	reVolistK         = regexp.MustCompile(`\{volist\s+name="([^"]+)"\s+id="(\w+)"\s+key="(\w+)"\s*\}`)
	reVolist          = regexp.MustCompile(`\{volist\s+name="([^"]+)"\s+id="(\w+)"\s*\}`)
	reVolistEnd       = regexp.MustCompile(`\{/volist\}`)
	reIf              = regexp.MustCompile(`\{if\s+condition="([^"]+)"\s*\}`)
	reElseif          = regexp.MustCompile(`\{elseif\s+condition="([^"]+)"\s*\}`)
	reElse            = regexp.MustCompile(`\{else\}`)
	reIfEnd           = regexp.MustCompile(`\{/if\}`)
	reEq              = regexp.MustCompile(`\{eq\s+name="(\w+)"\s+value="([^"]+)"\s*\}`)
	reEqEnd           = regexp.MustCompile(`\{/eq\}`)
	reNeq             = regexp.MustCompile(`\{neq\s+name="(\w+)"\s+value="([^"]+)"\s*\}`)
	reNeqEnd          = regexp.MustCompile(`\{/neq\}`)
	rePhp             = regexp.MustCompile(`\{php\}.*?\{/php\}`)
	reFunc            = regexp.MustCompile(`\{:([^}]+)\}`)
	reNotempty        = regexp.MustCompile(`\{notempty\s+name="(\w+)"\s*\}`)
	reNotemptyEnd     = regexp.MustCompile(`\{/notempty\}`)
	reEmpty           = regexp.MustCompile(`\{empty\s+name="(\w+)"\s*\}`)
	reEmptyEnd        = regexp.MustCompile(`\{/empty\}`)
	// Match {$var['key']} or {$var['key1']['key2']} for volist vars
	reVolistVarKey  = regexp.MustCompile(`\{\$(\w+)\['([^']+)'\]\}`)
	reVolistVarKey2 = regexp.MustCompile(`\{\$(\w+)\['([^']+)'\]\['([^']+)'\]\}`)
	// Match {$var.field} style
	reVarDot = regexp.MustCompile(`\{\$([a-zA-Z_]\w*)\.([a-zA-Z_]\w*)\}`)
)

func convertThinkToGo(content string) string {
	result := content

	// Track volist variable names for $ prefix conversion
	volistVars := make(map[string]bool)

	// Remove PHP blocks first
	result = rePhp.ReplaceAllString(result, "")

	// Convert {$MAC_VERSION}
	result = reMacVersion.ReplaceAllString(result, "v10")

	// Convert {$_SERVER['SCRIPT_NAME']}
	result = reServerScript.ReplaceAllString(result, "/admin")

	// Convert addslashes(lang('key'))
	result = reAddSlashesLang.ReplaceAllString(result, `{{lang "$1"}}`)

	// Convert {:lang('key')}
	result = reLang.ReplaceAllString(result, `{{lang "$1"}}`)

	// Convert {:url('controller/action')}
	result = reUrl.ReplaceAllString(result, `{{url "$1"}}`)

	// Convert {:mac_admin_csrf_token()}
	result = reCsrf.ReplaceAllString(result, "csrf_token")

	// Convert __STATIC__ and __ROOT__
	result = reStatic.ReplaceAllString(result, "/static")
	result = reRoot.ReplaceAllString(result, "")

	// Convert includes
	result = reInclude.ReplaceAllStringFunc(result, func(match string) string {
		sub := reInclude.FindStringSubmatch(match)
		path := sub[1]
		path = strings.ReplaceAll(path, "../../../application/admin/view_new/", "admin/")
		path = strings.ReplaceAll(path, "application/admin/view_new/", "admin/")
		return fmt.Sprintf(`{{template "%s.html" .}}`, path)
	})

	// Convert volist with key - track variable names
	result = reVolistK.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVolistK.FindStringSubmatch(match)
		name := sub[1]
		id := sub[2]
		key := sub[3]
		volistVars[id] = true
		volistVars[key] = true
		goName := convertVarName(name)
		return fmt.Sprintf(`{{range $%s, $%s := %s}}`, key, id, goName)
	})

	// Convert volist without key
	result = reVolist.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVolist.FindStringSubmatch(match)
		name := sub[1]
		id := sub[2]
		volistVars[id] = true
		goName := convertVarName(name)
		return fmt.Sprintf(`{{range $%s := %s}}`, id, goName)
	})

	// Convert {/volist}
	result = reVolistEnd.ReplaceAllString(result, `{{end}}`)

	// Now convert volist variables: {$v['key']} -> {{$v.key}}
	// First handle two-level: {$v['key1']['key2']}
	result = reVolistVarKey2.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVolistVarKey2.FindStringSubmatch(match)
		varName := sub[1]
		key1 := sub[2]
		key2 := sub[3]
		if volistVars[varName] {
			return fmt.Sprintf(`{{index (index $%s "%s") "%s"}}`, varName, key1, key2)
		}
		return fmt.Sprintf(`{{.$%s.%s.%s}}`, varName, key1, key2)
	})

	// Then handle one-level: {$v['key']}
	result = reVolistVarKey.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVolistVarKey.FindStringSubmatch(match)
		varName := sub[1]
		key := sub[2]
		if volistVars[varName] {
			return fmt.Sprintf(`{{index $%s "%s"}}`, varName, key)
		}
		return fmt.Sprintf(`{{.$%s.%s}}`, varName, key)
	})

	// Convert {$var.field} style
	result = reVarDot.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVarDot.FindStringSubmatch(match)
		varName := sub[1]
		field := sub[2]
		if volistVars[varName] {
			return fmt.Sprintf(`{{index $%s "%s"}}`, varName, field)
		}
		return fmt.Sprintf(`{{.%s.%s}}`, varName, field)
	})

	// Convert {$variable['key1']['key2']} for non-volist vars
	result = reVarKey2.ReplaceAllString(result, `{{.$1.$2.$3}}`)

	// Convert {$variable['key']} for non-volist vars
	result = reVarKey.ReplaceAllString(result, `{{.$1.$2}}`)

	// Convert {$variable} - check if it's a volist var
	result = reVar.ReplaceAllStringFunc(result, func(match string) string {
		sub := reVar.FindStringSubmatch(match)
		varName := sub[1]
		if volistVars[varName] {
			return "{{$" + varName + "}}"
		}
		return fmt.Sprintf(`{{.%s}}`, varName)
	})

	// Convert if conditions
	result = reIf.ReplaceAllStringFunc(result, func(match string) string {
		sub := reIf.FindStringSubmatch(match)
		cond := sub[1]
		goCond := convertCondition(cond, volistVars)
		return fmt.Sprintf(`{{if %s}}`, goCond)
	})

	// Convert elseif
	result = reElseif.ReplaceAllStringFunc(result, func(match string) string {
		sub := reElseif.FindStringSubmatch(match)
		cond := sub[1]
		goCond := convertCondition(cond, volistVars)
		return fmt.Sprintf(`{{else if %s}}`, goCond)
	})

	// Convert else
	result = reElse.ReplaceAllString(result, `{{else}}`)

	// Convert {/if}
	result = reIfEnd.ReplaceAllString(result, `{{end}}`)

	// Convert eq/neq
	result = reEq.ReplaceAllStringFunc(result, func(match string) string {
		sub := reEq.FindStringSubmatch(match)
		name := sub[1]
		value := sub[2]
		if volistVars[name] {
			return fmt.Sprintf(`{{if eq $%s "%s"}}`, name, value)
		}
		return fmt.Sprintf(`{{if eq .%s "%s"}}`, name, value)
	})
	result = reEqEnd.ReplaceAllString(result, `{{end}}`)

	result = reNeq.ReplaceAllStringFunc(result, func(match string) string {
		sub := reNeq.FindStringSubmatch(match)
		name := sub[1]
		value := sub[2]
		if volistVars[name] {
			return fmt.Sprintf(`{{if ne $%s "%s"}}`, name, value)
		}
		return fmt.Sprintf(`{{if ne .%s "%s"}}`, name, value)
	})
	result = reNeqEnd.ReplaceAllString(result, `{{end}}`)

	// Convert notempty/empty
	result = reNotempty.ReplaceAllStringFunc(result, func(match string) string {
		sub := reNotempty.FindStringSubmatch(match)
		name := sub[1]
		if volistVars[name] {
			return fmt.Sprintf(`{{if $%s}}`, name)
		}
		return fmt.Sprintf(`{{if .%s}}`, name)
	})
	result = reNotemptyEnd.ReplaceAllString(result, `{{end}}`)

	result = reEmpty.ReplaceAllStringFunc(result, func(match string) string {
		sub := reEmpty.FindStringSubmatch(match)
		name := sub[1]
		if volistVars[name] {
			return fmt.Sprintf(`{{if not $%s}}`, name)
		}
		return fmt.Sprintf(`{{if not .%s}}`, name)
	})
	result = reEmptyEnd.ReplaceAllString(result, `{{end}}`)

	// Convert remaining {:function()} calls
	result = reFunc.ReplaceAllString(result, "")

	return result
}

func convertVarName(name string) string {
	name = strings.ReplaceAll(name, "['", ".")
	name = strings.ReplaceAll(name, "']", "")
	name = strings.ReplaceAll(name, "$", "")
	return "." + name
}

func convertCondition(cond string, volistVars map[string]bool) string {
	result := cond

	// Replace $variable with $variable (for volist vars) or .variable (for regular vars)
	result = regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)`).ReplaceAllStringFunc(result, func(match string) string {
		sub := regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)`).FindStringSubmatch(match)
		varName := sub[1]
		if volistVars[varName] {
			return "$" + varName
		}
		return "." + varName
	})

	// Convert PHP operators to Go template functions
	// Pattern: .var eq "value" -> eq .var "value"
	result = regexp.MustCompile(`\.(\w+)\s+eq\s+"([^"]+)"`).ReplaceAllString(result, `eq .$1 "$2"`)
	result = regexp.MustCompile(`\.(\w+)\s+neq\s+"([^"]+)"`).ReplaceAllString(result, `ne .$1 "$2"`)
	result = regexp.MustCompile(`\.(\w+)\s+gt\s+"?(\d+)"?`).ReplaceAllString(result, `gt .$1 $2`)
	result = regexp.MustCompile(`\.(\w+)\s+lt\s+"?(\d+)"?`).ReplaceAllString(result, `lt .$1 $2`)
	result = regexp.MustCompile(`\.(\w+)\s+ge\s+"?(\d+)"?`).ReplaceAllString(result, `ge .$1 $2`)
	result = regexp.MustCompile(`\.(\w+)\s+le\s+"?(\d+)"?`).ReplaceAllString(result, `le .$1 $2`)

	// Also handle $var eq "value"
	result = regexp.MustCompile(`\$(\w+)\s+eq\s+"([^"]+)"`).ReplaceAllString(result, `eq $$$1 "$2"`)
	result = regexp.MustCompile(`\$(\w+)\s+neq\s+"([^"]+)"`).ReplaceAllString(result, `ne $$$1 "$2"`)

	// Convert remaining operators
	result = strings.ReplaceAll(result, " eq ", " == ")
	result = strings.ReplaceAll(result, " neq ", " != ")
	result = strings.ReplaceAll(result, " gt ", " > ")
	result = strings.ReplaceAll(result, " lt ", " < ")
	result = strings.ReplaceAll(result, " ge ", " >= ")
	result = strings.ReplaceAll(result, " le ", " <= ")

	// Convert 'value' to "value"
	result = strings.ReplaceAll(result, "'", "\"")

	// PHP style array access: .var["key"] -> (index .var "key")
	result = regexp.MustCompile(`\.([a-zA-Z_]+)\["([^"]+)"\]`).ReplaceAllString(result, `(index .$1 "$2")`)

	return result
}

func main() {
	srcDir := `d:\Desktop\maccms\maccms10-master\application\admin\view_new`
	dstDir := `d:\Desktop\maccms\maccms-go\hellogf\resource\template\admin`

	count := 0
	err := filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".html") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			fmt.Printf("Error reading %s: %v\n", path, err)
			return nil
		}

		converted := convertThinkToGo(string(content))

		relPath, _ := filepath.Rel(srcDir, path)
		dstPath := filepath.Join(dstDir, relPath)

		os.MkdirAll(filepath.Dir(dstPath), 0755)
		err = os.WriteFile(dstPath, []byte(converted), 0644)
		if err != nil {
			fmt.Printf("Error writing %s: %v\n", dstPath, err)
			return nil
		}
		count++
		return nil
	})

	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("Converted %d template files\n", count)
}
