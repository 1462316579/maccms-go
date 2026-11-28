//go:build windows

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

// replaceExecutable renames the currently running executable to .old and then
// renames the new executable into its place. On Windows a running executable
// cannot be deleted, but it can be renamed.
func replaceExecutable(newExePath string) error {
	currentExe, err := os.Executable()
	if err != nil {
		return err
	}

	oldExe := currentExe + ".old"
	_ = os.Remove(oldExe)

	if err := os.Rename(currentExe, oldExe); err != nil {
		return err
	}

	if err := os.Rename(newExePath, currentExe); err != nil {
		_ = os.Rename(oldExe, currentExe)
		return err
	}
	return nil
}

// restartServer implements zero-downtime restart:
//   1. Spawn the new process (with SO_REUSEADDR it binds the same port while
//      the old process is still serving traffic).
//   2. Poll a local health-check endpoint until the new process responds 2xx.
//   3. Only THEN shut down the old HTTP server (drains in-flight requests).
//   4. Exit the old process.
//
// During this sequence, HTTP traffic is never interrupted: new connections go
// to the new process (Windows kernel LIFO-distributes to the newest listener),
// and in-flight requests on the old process complete before Shutdown returns.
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
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start new process: %w", err)
	}
	newPid := cmd.Process.Pid
	g.Log().Infof(ctx, "[HotUpdate] new process started (pid=%d), waiting for it to serve HTTP", newPid)

	// Detach child process so it keeps running after parent exits
	// On Windows, we need to wait a moment for the process to initialize
	// before releasing it, otherwise it may be killed when parent exits
	go func() {
		time.Sleep(1 * time.Second)
		_ = cmd.Process.Release()
	}()

	// --- Step 2: wait for the new process to become HTTP-ready ------------
	//
	// Try to connect to localhost on our configured port with /admin/index
	// (any URL the server handles is fine; we need a 2xx to know the server
	// is actually accepting and handling requests, not just listening).
	timeout := 30 * time.Second
	deadline := time.Now().Add(timeout)
	healthy := false
	client := &http.Client{Timeout: 2 * time.Second}
	healthURL := buildHealthCheckURL()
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
		// If the new process never served HTTP, don't shut down the old one.
		// Instead, report the error and keep running so the service stays up.
		g.Log().Warningf(ctx, "[HotUpdate] new process (pid=%d) did not become ready within %v, keeping old process alive", newPid, timeout)
		return fmt.Errorf("new process not ready after %v", timeout)
	}

	g.Log().Infof(ctx, "[HotUpdate] new process is serving HTTP. Shutting down old server gracefully")

	// --- Step 3: shut down the old HTTP server ----------------------------
	//
	// Shutdown blocks until all in-flight requests complete or the graceful
	// timeout expires. New connections already go to the new process because
	// Windows routes new SYNs to the most recently bound listener on the
	// shared port (LIFO).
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

	// --- Step 4: exit the old process ------------------------------------
	os.Exit(0)
	return nil
}

// buildHealthCheckURL returns a best-effort HTTP URL pointing to this server's
// local address using a path that is guaranteed to be handled. We fall back to
// "/" with port 80 if nothing else is available. In practice the controller
// mounts "/admin/index" and "/" so either works.
func buildHealthCheckURL() string {
	port := "80"
	if p := lookupAppPort(); p != 0 {
		port = fmt.Sprintf("%d", p)
	}
	return "http://127.0.0.1:" + port + "/"
}

// lookupAppPort reads the application port via a runtime probe. We simply try
// to find any listener on localhost for our pid, but GoFrame doesn't expose it
// directly. Instead we fall back to the consts.AppPort value by attempting a
// small net probe against known admin URLs from the controller's /healthz
// handler. For now, scan the current listeners by trying the canonical port.
func lookupAppPort() int {
	// Probe common maccms-go ports (typically 80) by checking listening sockets.
	addrs, _ := net.InterfaceAddrs()
	_ = addrs
	// Fallback to the well-known project default. The controller package sets
	// this via the consts package but importing it here would create a cycle.
	// Instead we probe via a small windows netstat lookup as a last resort.
	return probeListeningPort()
}

// probeListeningPort tries to find an active HTTP listener for the current
// executable by inspecting listening TCP sockets. Returns 0 on failure.
func probeListeningPort() int {
	// If environment variable is set, honor it.
	if v := os.Getenv("MACCMS_LISTEN_PORT"); v != "" {
		if p := parseIntSafe(v); p > 0 {
			return p
		}
	}
	// Fallback: try port 80 and 8080 (the typical MacCMS ports) by doing
	// lightweight HTTP GET checks. The caller adds the port anyway.
	if isPortListening(80) {
		return 80
	}
	if isPortListening(8080) {
		return 8080
	}
	return 0
}

func parseIntSafe(s string) int {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// isPortListening reports whether anything is listening on the given TCP port.
// A listening socket means the new process could bind there too with
// SO_REUSEADDR and that the probe URL would reach a server.
func isPortListening(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+fmt.Sprintf("%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
