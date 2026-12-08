package controller

import "testing"

const suppliedNovelParseURL = "http://154.37.212.194:2004/%E5%B0%8F%E8%AF%B4/%E8%A7%A3%E6%9E%90.php?url=biqubee-aHR0cHM6Ly93d3cucXVhbmJlbi5pby9uL2Fvc2hpZGFuc2hlbi8xLmh0bWw="

func TestSuppliedNovelParseAPIURLMatching(t *testing.T) {
	if !looksLikeParseAPIURL(suppliedNovelParseURL) {
		t.Fatal("supplied novel parse API URL was not recognized")
	}
}

func TestParseJiexiBodyNovelContent(t *testing.T) {
	body := []byte(`{"code":1,"msg":"解析成功","content":"第一章 正文内容"}`)
	resolved, content, err := parseJiexiBody(body)
	if err != nil {
		t.Fatalf("parseJiexiBody error: %v", err)
	}
	if resolved != "" || content != "第一章 正文内容" {
		t.Fatalf("resolved=%q content=%q", resolved, content)
	}
}
