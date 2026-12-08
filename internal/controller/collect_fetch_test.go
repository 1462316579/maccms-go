package controller

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

type collectRoundTripFunc func(*http.Request) (*http.Response, error)

func (f collectRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type collectSlowBody struct {
	stage int
	delay time.Duration
	ctx   context.Context
}

func (b *collectSlowBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	switch b.stage {
	case 0:
		b.stage++
		p[0] = 'a'
		return 1, nil
	case 1:
		b.stage++
		time.Sleep(b.delay)
		if err := b.ctx.Err(); err != nil {
			return 0, err
		}
		p[0] = 'b'
		return 1, nil
	default:
		return 0, io.EOF
	}
}

func (b *collectSlowBody) Close() error { return nil }

func TestFetchURLWithTimeoutSlowBody(t *testing.T) {
	if collectFetchTimeout < 120*time.Second {
		t.Fatalf("collectFetchTimeout=%s, want at least 120s", collectFetchTimeout)
	}

	oldTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = oldTransport }()

	http.DefaultTransport = collectRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Header:        make(http.Header),
			Body:          &collectSlowBody{delay: 50 * time.Millisecond, ctx: req.Context()},
			ContentLength: -1,
			Request:       req,
		}, nil
	})

	if _, err := fetchURLWithTimeout("http://example.com/slow", 20*time.Millisecond); err == nil {
		t.Fatal("short timeout unexpectedly read complete slow body")
	}

	body, err := fetchURLWithTimeout("http://example.com/slow", 500*time.Millisecond)
	if err != nil {
		t.Fatalf("long timeout failed reading slow body: %v", err)
	}
	if body != "ab" {
		t.Fatalf("body=%q, want %q", body, "ab")
	}
}
