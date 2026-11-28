package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// langSpec describes one language file to convert.
type langSpec struct {
	phpFile string
	goFile  string
	varName string
}

var langs = []langSpec{
	{"zh-cn.php", "zh-cn.go", "ZhCnMap"},
	{"zh-tw.php", "zh-tw.go", "ZhTwMap"},
	{"en-us.php", "en-us.go", "EnUsMap"},
	{"ja-jp.php", "ja-jp.go", "JaJpMap"},
	{"ko-kr.php", "ko-kr.go", "KoKrMap"},
	{"fr-fr.php", "fr-fr.go", "FrFrMap"},
	{"de-de.php", "de-de.go", "DeDeMap"},
	{"es-es.php", "es-es.go", "EsEsMap"},
	{"pt-pt.php", "pt-pt.go", "PtPtMap"},
}

const (
	srcDir = `d:\Desktop\maccms\maccms10-master\application\lang`
	outDir = `d:\Desktop\maccms\maccms-go\lang`
)

func main() {
	for _, lang := range langs {
		phpPath := filepath.Join(srcDir, lang.phpFile)
		goPath := filepath.Join(outDir, lang.goFile)

		content, err := os.ReadFile(phpPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", phpPath, err)
			continue
		}

		pairs, err := parsePHP(string(content))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing %s: %v\n", phpPath, err)
			continue
		}

		goContent := generateGo(lang.varName, pairs)
		if err := os.WriteFile(goPath, []byte(goContent), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", goPath, err)
			continue
		}

		fmt.Printf("Converted %s -> %s (%d entries)\n", lang.phpFile, lang.goFile, len(pairs))
	}
}

// kv holds a single key-value pair.
type kv struct {
	Key   string
	Value string
}

// parser is a simple character cursor over the PHP source.
type parser struct {
	s string
	i int
}

func (p *parser) eof() bool  { return p.i >= len(p.s) }
func (p *parser) peek() byte { return p.s[p.i] }
func (p *parser) peekAt(n int) byte {
	if p.i+n >= len(p.s) {
		return 0
	}
	return p.s[p.i+n]
}
func (p *parser) next() byte {
	c := p.s[p.i]
	p.i++
	return c
}

// parsePHP extracts all key-value pairs from a PHP language file.
func parsePHP(content string) ([]kv, error) {
	// Strip UTF-8 BOM if present.
	content = strings.TrimPrefix(content, "\uFEFF")

	// Find the start of the array body. Support both
	// "return array (" / "return array(" and the short "return [" syntax.
	startIdx := -1
	for _, marker := range []string{"return array (", "return array(", "return ["} {
		if idx := strings.Index(content, marker); idx >= 0 {
			candidate := idx + len(marker)
			if candidate > startIdx {
				startIdx = candidate
			}
		}
	}
	if startIdx < 0 {
		return nil, fmt.Errorf("could not find 'return array (' or 'return ['")
	}

	p := &parser{s: content, i: startIdx}
	result := make(map[string]string)
	order := make([]string, 0, 512)

	for {
		p.skipSpaceAndComments()
		if p.eof() {
			break
		}
		c := p.peek()
		// End of array.
		if c == ')' || c == ']' {
			break
		}
		// Each entry must start with a quoted key (single or double).
		if c != '\'' && c != '"' {
			p.next()
			continue
		}
		key, ok := p.readQuoted()
		if !ok {
			break
		}
		p.skipSpaceAndComments()
		if !p.consume("=>") {
			break
		}
		p.skipSpaceAndComments()
		if p.eof() || (p.peek() != '\'' && p.peek() != '"') {
			break
		}
		value, ok := p.readQuoted()
		if !ok {
			break
		}
		if _, exists := result[key]; !exists {
			order = append(order, key)
		}
		result[key] = value

		// Consume optional trailing comma.
		p.skipSpaceAndComments()
		if !p.eof() && p.peek() == ',' {
			p.next()
		}
	}

	// Sort keys alphabetically for stable output.
	sort.Strings(order)
	pairs := make([]kv, 0, len(order))
	for _, k := range order {
		pairs = append(pairs, kv{Key: k, Value: result[k]})
	}
	return pairs, nil
}

// readQuoted reads a PHP single- or double-quoted string starting at the
// current position and returns the unescaped value.
//
// PHP single-quote escaping rules:
//
//	\'  -> '
//	\\  -> \
//	any other \x is a literal backslash followed by x
//	actual newlines in the source are preserved as real newline characters
//
// PHP double-quote escaping rules:
//
//	\"  -> "
//	\\  -> \
//	\n  -> newline
//	\t  -> tab
//	\r  -> carriage return
//	\$  -> $
//	any other \x is a literal backslash followed by x
func (p *parser) readQuoted() (string, bool) {
	quote := p.next() // consume opening quote
	var sb strings.Builder
	for !p.eof() {
		c := p.next()
		if c == '\\' {
			if p.eof() {
				sb.WriteByte('\\')
				break
			}
			next := p.next()
			if quote == '\'' {
				// Single-quote: only \' and \\ are special.
				switch next {
				case '\'':
					sb.WriteByte('\'')
				case '\\':
					sb.WriteByte('\\')
				default:
					sb.WriteByte('\\')
					sb.WriteByte(next)
				}
			} else {
				// Double-quote: handle escape sequences.
				switch next {
				case '"':
					sb.WriteByte('"')
				case '\\':
					sb.WriteByte('\\')
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				case 'r':
					sb.WriteByte('\r')
				case '$':
					sb.WriteByte('$')
				default:
					sb.WriteByte('\\')
					sb.WriteByte(next)
				}
			}
		} else if c == quote {
			return sb.String(), true
		} else {
			sb.WriteByte(c)
		}
	}
	return sb.String(), false // unterminated string
}

// consume checks whether the upcoming characters match the given token and
// advances past them if so.
func (p *parser) consume(token string) bool {
	if p.i+len(token) > len(p.s) {
		return false
	}
	if p.s[p.i:p.i+len(token)] != token {
		return false
	}
	p.i += len(token)
	return true
}

// skipSpaceAndComments skips whitespace, // and # line comments, and /* */
// block comments.
func (p *parser) skipSpaceAndComments() {
	for !p.eof() {
		c := p.peek()
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.next()
		case c == '/' && p.peekAt(1) == '/':
			for !p.eof() && p.peek() != '\n' {
				p.next()
			}
		case c == '#':
			for !p.eof() && p.peek() != '\n' {
				p.next()
			}
		case c == '/' && p.peekAt(1) == '*':
			p.next() // /
			p.next() // *
			for !p.eof() {
				if p.peek() == '*' && p.peekAt(1) == '/' {
					p.next()
					p.next()
					break
				}
				p.next()
			}
		default:
			return
		}
	}
}

// generateGo builds the Go source for a language map.
func generateGo(varName string, pairs []kv) string {
	var sb strings.Builder
	sb.WriteString("package lang\n\n")
	sb.WriteString(fmt.Sprintf("var %s = map[string]string{\n", varName))
	for _, p := range pairs {
		sb.WriteString("\t\"")
		sb.WriteString(goEscape(p.Key))
		sb.WriteString("\": \"")
		sb.WriteString(goEscape(p.Value))
		sb.WriteString("\",\n")
	}
	sb.WriteString("}\n")
	return sb.String()
}

// goEscape escapes a string for use inside a Go double-quoted string literal.
func goEscape(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '"':
			sb.WriteString("\\\"")
		case '\\':
			sb.WriteString("\\\\")
		case '\n':
			sb.WriteString("\\n")
		case '\t':
			sb.WriteString("\\t")
		case '\r':
			sb.WriteString("\\r")
		default:
			sb.WriteRune(r)
		}
		i += size
	}
	return sb.String()
}
