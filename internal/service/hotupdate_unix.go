//go:build !windows

package service

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

// replaceExecutable renames the new executable onto the current executable
// path. On the same filesystem this rename is atomic.
func replaceExecutable(newExePath string) error {
	currentExe, err := os.Executable()
	if err != nil {
		return err
	}
	return os.Rename(newExePath, currentExe)
}

// restartServer triggers a graceful restart by starting a new process and
// shutting down the old one. This provides zero-downtime restart.
func restartServer() error {
	ctx := gctx.New()

	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	args := os.Args[1:]

	cmd := exec.Command(exePath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start new process: %w", err)
	}
	newPid := cmd.Process.Pid
	g.Log().Infof(ctx, "[HotUpdate] new process started (pid=%d), waiting for it to serve HTTP", newPid)

	// Detach child process so it keeps running after parent exits
	go func() {
		time.Sleep(1 * time.Second)
		_ = cmd.Process.Release()
	}()

	// Wait for the new process to become HTTP-ready
	timeout := 30 * time.Second
	deadline := time.Now().Add(timeout)
	healthy := false
	client := &http.Client{Timeout: 2 * time.Second}
	healthURL := buildHealthCheckURLUnix()
	g.Log().Infof(ctx, "[HotUpdate] probing %s for new-process readiness", healthURL)

	for time.Now().Before(deadline) {
		resp, err := client.Get(healthURL)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 500 {
				healthy = true
				break
			}
			g.Log().Infof(ctx, "[HotUpdate] new process returned %d, waiting for 2xx", resp.StatusCode)
		} else {
			g.Log().Debugf(ctx, "[HotUpdate] health probe not ready: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !healthy {
		g.Log().Warningf(ctx, "[HotUpdate] new process (pid=%d) did not become ready within %v, keeping old process alive", newPid, timeout)
		return fmt.Errorf("new process not ready after %v", timeout)
	}

	g.Log().Infof(ctx, "[HotUpdate] new process is serving HTTP. Shutting down old server gracefully")

	// Shut down the old HTTP server
	huMgr := GetHotUpdateManager()
	huMgr.mu.Lock()
	server := huMgr.server
	huMgr.mu.Unlock()
	if server != nil {
		g.Log().Info(ctx, "[HotUpdate] old HTTP server shutting down (graceful)")
		if err := server.Shutdown(); err != nil {
			g.Log().Warningf(ctx, "[HotUpdate] old server shutdown warning: %v", err)
		}
		g.Log().Info(ctx, "[HotUpdate] old HTTP server stopped")
	}

	g.Log().Infof(ctx, "[HotUpdate] zero-downtime restart complete. New pid=%d. Old process exiting.", newPid)

	os.Exit(0)
	return nil
}

func buildHealthCheckURLUnix() string {
	port := "80"
	if p := lookupAppPortUnix(); p != 0 {
		port = fmt.Sprintf("%d", p)
	}
	return "http://127.0.0.1:" + port + "/"
}

func lookupAppPortUnix() int {
	if v := os.Getenv("MACCMS_LISTEN_PORT"); v != "" {
		if p := parseIntSafeUnix(v); p > 0 {
			return p
		}
	}
	if isPortListeningUnix(80) {
		return 80
	}
	if isPortListeningUnix(8080) {
		return 8080
	}
	return 0
}

func parseIntSafeUnix(s string) int {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func isPortListeningUnix(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+fmt.Sprintf("%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
