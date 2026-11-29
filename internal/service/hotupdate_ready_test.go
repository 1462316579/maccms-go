package service

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestWaitForNewProcessReadyChecksPID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"pid": 12345})
	}))
	defer srv.Close()

	hostPort := srv.Listener.Addr().String()
	_, portStr, err := net.SplitHostPort(hostPort)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	oldTimeout := newProcessReadyTimeout
	newProcessReadyTimeout = 300 * time.Millisecond
	defer func() { newProcessReadyTimeout = oldTimeout }()

	if !waitForNewProcessReady(12345, port) {
		t.Fatal("waitForNewProcessReady() = false for matching PID, want true")
	}
	if waitForNewProcessReady(99999, port) {
		t.Fatal("waitForNewProcessReady() = true for mismatched PID, want false")
	}
}
