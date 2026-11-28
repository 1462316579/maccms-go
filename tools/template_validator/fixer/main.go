package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// applyBrackets applies bracket->index transforms to a single action body
// (the text between {{ and }}). It handles:
//   - (base)["k1"]["k2"]...  -> (index (index (base) "k1") "k2")
//   - .dotted.path[N]        -> (index .dotted.path N)
func applyBrackets(body string) string {
	re := regexp.MustCompile(`\(([^()]*)\)((?:\["[^"]+"\])+)`)
	keyRe := regexp.MustCompile(`"([^"]+)"`)
	for {
		changed := false
		body = re.ReplaceAllStringFunc(body, func(match string) string {
			sub := re.FindStringSubmatch(match)
			base := sub[1]
			keysStr := sub[2]
			keys := keyRe.FindAllStringSubmatch(keysStr, -1)
			result := "(" + base + ")"
			for _, k := range keys {
				result = `(index ` + result + ` "` + k[1] + `")`
			}
			changed = true
			return result
		})
		if !changed {
			break
		}
	}
	numRe := regexp.MustCompile(`(\.[A-Za-z_][\w.]*)\[(\d+)\]`)
	body = numRe.ReplaceAllString(body, `(index $1 $2)`)
	// Handle (index EXPR "str"["k1"]["k2"]) -> (index (index (index EXPR "str") "k1") "k2")
	idxRe := regexp.MustCompile(`\(index (\S+) "([^"]+)"((?:\["[^"]+"\])+)\)`)
	keyRe2 := regexp.MustCompile(`"([^"]+)"`)
	body = idxRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := idxRe.FindStringSubmatch(match)
		expr := sub[1]
		firstKey := sub[2]
		keysStr := sub[3]
		keys := keyRe2.FindAllStringSubmatch(keysStr, -1)
		result := `(index ` + expr + ` "` + firstKey + `")`
		for _, k := range keys {
			result = `(index ` + result + ` "` + k[1] + `")`
		}
		return result
	})
	// Remove PHP-style type casts like (string) inside actions.
	body = regexp.MustCompile(`\((string|int|integer|float|bool|boolean|array|object)\)`).ReplaceAllString(body, "")
	body = fixPhpFuncCalls(body)
	return body
}

// fixPhpFuncCalls rewrites PHP-style function calls to Go template syntax.
func fixPhpFuncCalls(body string) string {
	// Order matters: more specific patterns first.
	body = regexp.MustCompile(`not empty\(\((.+?)\)\)`).ReplaceAllString(body, `not (empty ($1))`)
	body = regexp.MustCompile(`not empty\(([^()]+)\)`).ReplaceAllString(body, `not (empty $1)`)
	body = regexp.MustCompile(`empty\(\((.+?)\)\)`).ReplaceAllString(body, `empty ($1)`)
	body = regexp.MustCompile(`is_array\(\((.+?)\)\)`).ReplaceAllString(body, `(not (empty ($1)))`)
	body = regexp.MustCompile(`in_array\("([^"]+)", \((.+?)\)\)`).ReplaceAllString(body, `in_array "$1" ($2)`)
	body = regexp.MustCompile(`empty\(([^()]+)\)`).ReplaceAllString(body, `empty $1`)
	// !( -> not (
	body = regexp.MustCompile(`!\(`).ReplaceAllString(body, `not (`)
	// ) followed immediately by " needs a space (e.g. strpos (index .x "y")"z")
	body = regexp.MustCompile(`\)"`).ReplaceAllString(body, `) "`)
	return body
}

// revertNumeric undoes prior bad (index .path N) -> .path[N] transformations
// that may have been applied outside template actions (in JS/HTML).
func revertNumeric(content string) string {
	re := regexp.MustCompile(`\(index (\.[A-Za-z_][\w.]*) (\d+)\)`)
	return re.ReplaceAllString(content, `$1[$2]`)
}

// processActionBodies finds every {{...}} action and applies bracket transforms
// only to the action body, leaving surrounding HTML/JS untouched.
func processActionBodies(content string) string {
	re := regexp.MustCompile(`\{\{(.*?)\}\}`)
	return re.ReplaceAllStringFunc(content, func(m string) string {
		inner := re.FindStringSubmatch(m)[1]
		newInner := applyBrackets(inner)
		return "{{" + newInner + "}}"
	})
}

func processFile(path string) bool {
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	orig := string(content)
	// First undo any numeric transforms that were applied outside actions.
	out := revertNumeric(orig)
	// Then apply transforms only inside {{...}}.
	out = processActionBodies(out)
	if out != orig {
		os.WriteFile(path, []byte(out), 0644)
		return true
	}
	return false
}

func main() {
	tplDir := `d:\Desktop\maccms\maccms-go\hellogf\resource\template\admin`
	count := 0
	filepath.Walk(tplDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		if processFile(path) {
			count++
			rel, _ := filepath.Rel(tplDir, path)
			fmt.Println("Fixed:", rel)
		}
		return nil
	})
	fmt.Println("Total files fixed:", count)
}
