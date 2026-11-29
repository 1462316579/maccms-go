//go:build windows

package service

import (
	"fmt"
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
//  1. Spawn the new process.
//  2. Poll /__maccms_ready until the NEW pid answers.
//  3. Only then shut down the old HTTP server gracefully.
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

	go func() {
		time.Sleep(1 * time.Second)
		_ = cmd.Process.Release()
	}()

	port := appListenPort()
	if port <= 0 {
		return fmt.Errorf("invalid listen port %d", port)
	}
	if !waitForNewProcessReady(newPid, port) {
		g.Log().Warningf(ctx, "[HotUpdate] new process (pid=%d) did not become ready, keeping old process alive", newPid)
		return fmt.Errorf("new process not ready after %s", newProcessReadyTimeout)
	}

	g.Log().Infof(ctx, "[HotUpdate] new process is serving HTTP. Shutting down old server gracefully")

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
