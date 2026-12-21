package search

import (
	"strings"
	"unicode"

	"github.com/blevesearch/bleve/v2/analysis"
	"github.com/blevesearch/bleve/v2/registry"
	"github.com/go-ego/gse"
)

const analyzerName = "maccms_gse_zh"

var gseSegmenter = newGseSegmenter()

func newGseSegmenter() *gse.Segmenter {
	seg := &gse.Segmenter{SkipLog: true}
	// gse 内置简体/繁体词典：纯 Go 实现，不依赖外部词典文件，兼容 CGO_ENABLED=0。
	_ = seg.LoadDictEmbed("zh")
	seg.CalcToken()
	return seg
}

// gseTokenizer 使用 gse 搜索模式切词，并把 token 转成小写。
type gseTokenizer struct {
	seg *gse.Segmenter
}

func (t *gseTokenizer) Tokenize(input []byte) analysis.TokenStream {
	text := strings.ToLower(string(input))
	if strings.TrimSpace(text) == "" {
		return nil
	}

	parts := t.seg.CutSearch(text, true)
	tokens := make(analysis.TokenStream, 0, len(parts)+1)
	pos := 0
	for _, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" || isPunctuation(part) {
			continue
		}
		start := strings.Index(text[pos:], part)
		if start < 0 {
			start = 0
		} else {
			start += pos
		}
		end := start + len(part)
		if end > len(text) {
			end = len(text)
		}
		if start < end {
			tokens = append(tokens, &analysis.Token{
				Start:    start,
				End:      end,
				Term:     []byte(part),
				Position: len(tokens) + 1,
				Type:     analysis.AlphaNumeric,
			})
			pos = end
		}
	}

	// 追加整个归一化标题作为一个 term，提高完整关键词（含无空格中文）匹配度。
	full := strings.Join(strings.Fields(text), "")
	hasFull := false
	for _, tok := range tokens {
		if string(tok.Term) == full {
			hasFull = true
			break
		}
	}
	if full != "" && !hasFull {
		tokens = append(tokens, &analysis.Token{
			Start:    0,
			End:      len(text),
			Term:     []byte(full),
			Position: len(tokens) + 1,
			Type:     analysis.AlphaNumeric,
		})
	}

	return tokens
}

func isPunctuation(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

type gseAnalyzer struct {
	tokenizer analysis.Tokenizer
}

func (a *gseAnalyzer) Analyze(input []byte) analysis.TokenStream {
	return a.tokenizer.Tokenize(input)
}

func init() {
	_ = registry.RegisterAnalyzer(analyzerName, func(_ map[string]interface{}, _ *registry.Cache) (analysis.Analyzer, error) {
		return &gseAnalyzer{tokenizer: &gseTokenizer{seg: gseSegmenter}}, nil
	})
}
