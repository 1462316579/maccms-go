package search

import (
	"strings"
	"testing"
)

func TestGseTokenizerChinese(t *testing.T) {
	tokens := (&gseTokenizer{seg: gseSegmenter}).Tokenize([]byte("庆余年 第二季"))
	terms := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		terms = append(terms, string(tok.Term))
	}
	joined := strings.Join(terms, "|")
	if !strings.Contains(joined, "庆余年") || !strings.Contains(joined, "第二季") {
		t.Fatalf("unexpected tokens: %v", terms)
	}
}

func TestGseTokenizerASCIILowercase(t *testing.T) {
	tokens := (&gseTokenizer{seg: gseSegmenter}).Tokenize([]byte("The King S2"))
	for _, tok := range tokens {
		if string(tok.Term) != strings.ToLower(string(tok.Term)) {
			t.Fatalf("token not lowercased: %q", string(tok.Term))
		}
	}
}
