package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

	"maccms-go/internal/config"
	"maccms-go/internal/consts"
	"maccms-go/internal/i18n"
)

// HotUpdateStatus describes the current state of the hot update manager.
type HotUpdateStatus struct {
	WatcherStatus       string
	Enabled             bool
	PendingUpdate       bool
	LastError           string
	LastReloadConfig    string
	LastReloadTemplates string
	LastReloadLang      string
	LastAutoRestart     string
	TemplateReloadCount int64
	ConfigReloadCount   int64
	LangReloadCount     int64
	AutoRestartCount    int64
}

// ReloadCallback registers functions that should be invoked when a hot reload
// occurs (template change, config change, lang change, etc.).
type ReloadCallback func(ctx interface{})

// HotUpdateManager watches for staged executable updates and applies them.
// It also watches templates / configuration / lang files for in-place hot
// reloading that does not require a process restart.
type HotUpdateManager struct {
	server      *ghttp.Server
	status      HotUpdateStatus
	watcher     *fsnotify.Watcher
	mu          sync.Mutex
	callbacks   []ReloadCallback
	debounceMap map[string]time.Time
}

var (
	hotUpdateManager     *HotUpdateManager
	hotUpdateManagerOnce sync.Once
)

// GetHotUpdateManager returns the singleton HotUpdateManager instance.
func GetHotUpdateManager() *HotUpdateManager {
	hotUpdateManagerOnce.Do(func() {
		hotUpdateManager = &HotUpdateManager{
			debounceMap: make(map[string]time.Time),
		}
	})
	return hotUpdateManager
}

// RegisterCallback registers a callback that fires after any non-restart
// hot-reload event (templates, config, language) so callers can invalidate
// their own caches.
func (m *HotUpdateManager) RegisterCallback(fn ReloadCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = append(m.callbacks, fn)
}

// fireCallbacksLocked runs all registered callbacks under the assumption the
// caller already holds m.mu.
func (m *HotUpdateManager) fireCallbacksLocked(event string) {
	ctx := gctx.New()
	g.Log().Infof(ctx, "[HotUpdate] firing %s reload callbacks (%d registered)", event, len(m.callbacks))
	for _, cb := range m.callbacks {
		func() {
			defer func() {
				if r := recover(); r != nil {
					g.Log().Warningf(ctx, "[HotUpdate] reload callback panicked: %v", r)
				}
			}()
			cb(event)
		}()
	}
}

// SetServer associates the running HTTP server with the manager so it can be
// gracefully shut down during a restart.
func (m *HotUpdateManager) SetServer(s *ghttp.Server) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.server = s
}

// pendingDir returns the directory watched for staged executable updates.
// It resolves relative to the executable's directory so it works regardless
// of the current working directory.
func pendingDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "updates", "pending")
	}
	return filepath.Join("updates", "pending")
}

// PendingDir is the exported version of pendingDir for use by controllers.
func PendingDir() string {
	return pendingDir()
}

// appListenPort 返回服务实际监听端口。优先使用显式热更新端口，否则与
// consts.GetAppPort() 保持一致，避免健康检查探测到 80/8080 上的其他服务。
func appListenPort() int {
	if v := strings.TrimSpace(os.Getenv("MACCMS_LISTEN_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return consts.GetAppPort()
}

var newProcessReadyTimeout = 30 * time.Second

// waitForNewProcessReady 等待“新 PID”自己返回就绪响应。旧进程的 / 页面即使
// 仍然可访问也不能算通过，否则会出现磁盘上是新二进制、内存中仍是旧进程。
func waitForNewProcessReady(newPid int, port int) bool {
	ctx := gctx.New()
	url := fmt.Sprintf("http://127.0.0.1:%d/__maccms_ready?pid=%d", port, newPid)
	deadline := time.Now().Add(newProcessReadyTimeout)
	client := &http.Client{Timeout: 2 * time.Second}

	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var payload struct {
					Pid int `json:"pid"`
				}
				if json.Unmarshal(body, &payload) == nil && payload.Pid == newPid {
					return true
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	g.Log().Warningf(ctx, "[HotUpdate] new process (pid=%d) did not report ready via %s", newPid, url)
	return false
}

// isExeFile reports whether name looks like a Windows executable.
func isExeFile(name string) bool {
	return strings.ToLower(filepath.Ext(name)) == ".exe"
}

// resolveWatchDirs returns a list of candidate directories to watch:
// - exe directory (deployed mode)
// - working directory (dev mode with go run)
// - CWD parent (if exe runs inside a nested dir like hellogf/)
func resolveWatchDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" {
			return
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		cleaned := filepath.Clean(abs)
		if !seen[cleaned] {
			seen[cleaned] = true
			dirs = append(dirs, cleaned)
		}
	}
	if exe, err := os.Executable(); err == nil {
		add(filepath.Dir(exe))
		add(filepath.Join(filepath.Dir(exe), ".."))
	}
	if wd, err := os.Getwd(); err == nil {
		add(wd)
		add(filepath.Join(wd, ".."))
	}
	return dirs
}

// tryResolveCandidate checks if any candidate directory contains the
// specified relative path and returns the full path if found.
func tryResolveCandidate(rel string) string {
	for _, d := range resolveWatchDirs() {
		full := filepath.Join(d, rel)
		if _, err := os.Stat(full); err == nil {
			return full
		}
	}
	// Fallback to wd/rel even if missing so watcher.Add fails predictably.
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, rel)
	}
	return rel
}

// Start begins watching for updates: staged executables, template changes,
// config changes, and language file changes.
func (m *HotUpdateManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.watcher != nil {
		return nil
	}

	dir := pendingDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		m.status.LastError = fmt.Sprintf("mkdir %s: %v", dir, err)
		m.status.WatcherStatus = "error"
		return err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		m.status.LastError = err.Error()
		m.status.WatcherStatus = "error"
		return err
	}

	// --- 1) Staged executable updates directory ---
	_ = w.Add(dir)
	// Detect any update already staged before the watcher started.
	m.scanPendingLocked(dir)

	// --- 2) Config files (App Config + maccms_config.json) ---------------
	configCandidates := []string{
		"maccms_config.json",
		filepath.Join("manifest", "config", "config.yaml"),
		filepath.Join("manifest", "config", "config.yaml"),
		"config.yaml",
	}
	for _, rel := range configCandidates {
		full := tryResolveCandidate(rel)
		_ = w.Add(full)
		// Also add the parent directory for robust detection on Windows where
		// writing to a watched file often only emits directory events.
		_ = w.Add(filepath.Dir(full))
	}

	// --- 3) Templates (admin/ + install/ sub-trees) ----------------------
	templateCandidates := []string{
		filepath.Join("resource", "template"),
	}
	for _, rel := range templateCandidates {
		full := tryResolveCandidate(rel)
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			_ = addTree(w, full)
		}
	}

	// --- 4) Language resource directory (external JSON files, if any) ----
	langCandidates := []string{
		filepath.Join("resource", "lang"),
		"lang_json",
		"i18n",
	}
	for _, rel := range langCandidates {
		full := tryResolveCandidate(rel)
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			_ = addTree(w, full)
		}
	}

	m.watcher = w
	m.status.Enabled = true
	m.status.WatcherStatus = "running"

	go m.watchLoop(w)
	// Fallback poller: fsnotify on Windows sometimes silently misses events
	// (e.g. when the parent directory is re-created or when writes go
	// through MoveFile across volume boundaries). A 5s scan ensures the
	// update is applied even when the file system watcher does not fire.
	go m.pollPendingLoop(dir)
	return nil
}

// pollPendingLoop re-scans dir every 5 seconds for staged executables. This
// guarantees we never miss an update even if fsnotify drops events.
func (m *HotUpdateManager) pollPendingLoop(dir string) {
	ctx := gctx.New()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		hasStaged := false
		for _, e := range entries {
			if !e.IsDir() && isExeFile(e.Name()) {
				hasStaged = true
				break
			}
		}
		if hasStaged {
			m.mu.Lock()
			already := m.status.PendingUpdate
			m.status.PendingUpdate = true
			m.mu.Unlock()
			if !already {
				g.Log().Infof(ctx, "[HotUpdate] poller detected staged update in %s, applying", dir)
				go m.ApplyPendingUpdate()
			}
		}
	}
}

// addTree recursively adds every sub-directory of root to the watcher. This
// is required because fsnotify does not watch child directories on Windows by
// default.
func addTree(w *fsnotify.Watcher, root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			_ = w.Add(path)
		}
		return nil
	})
}

// scanPendingLocked marks PendingUpdate if a staged executable already exists.
// The caller must hold m.mu.
func (m *HotUpdateManager) scanPendingLocked(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if isExeFile(e.Name()) {
			m.status.PendingUpdate = true
			// Apply the pending update automatically. We run this in a
			// goroutine so we don't block Start() on process exit.
			go m.ApplyPendingUpdate()
			return
		}
	}
}

// debounce returns true if this event should be skipped because a very
// similar event was processed recently. Editors tend to emit rapid bursts of
// WRITE/CREATE/RENAME events when saving files.
func (m *HotUpdateManager) debounce(key string, d time.Duration) bool {
	now := time.Now()
	prev, ok := m.debounceMap[key]
	m.debounceMap[key] = now
	// Every few seconds prune the map to prevent unbounded growth.
	if len(m.debounceMap) > 2048 {
		for k, t := range m.debounceMap {
			if now.Sub(t) > 20*time.Second {
				delete(m.debounceMap, k)
			}
		}
	}
	return ok && now.Sub(prev) < d
}

// watchLoop processes fsnotify events until the watcher is closed.
func (m *HotUpdateManager) watchLoop(w *fsnotify.Watcher) {
	ctx := gctx.New()
	for {
		select {
		case event, ok := <-w.Events:
			if !ok {
				return
			}
			if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
				// Re-add removed directories so future creation is seen.
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					_ = w.Add(event.Name)
				}
				continue
			}
			if !(event.Has(fsnotify.Create) || event.Has(fsnotify.Write) || event.Has(fsnotify.Rename)) {
				continue
			}

			lowerName := strings.ToLower(event.Name)
			pendingDirPath := strings.ToLower(filepath.Clean(pendingDir()))

			// --- Executable staged in updates/pending/ ----------------
			if isExeFile(event.Name) {
				eventDir := strings.ToLower(filepath.Clean(filepath.Dir(event.Name)))
				if eventDir == pendingDirPath {
					g.Log().Infof(ctx, "[HotUpdate] detected staged update: %s", event.Name)
					m.mu.Lock()
					m.status.PendingUpdate = true
					m.mu.Unlock()
					go m.ApplyPendingUpdate()
					continue
				}
			}

			// --- Config file updates (no restart needed) --------------
			base := filepath.Base(event.Name)
			lowerBase := strings.ToLower(base)
			if lowerBase == "maccms_config.json" || lowerBase == "config.yaml" || lowerBase == "config.json" {
				m.handleConfigChange(lowerBase)
				continue
			}

			// --- Template file updates (no restart needed) ------------
			relTemplatePath := ""
			for _, root := range []string{"resource" + string(filepath.Separator) + "template", "template"} {
				absRoot := tryResolveCandidate(root)
				if strings.HasPrefix(event.Name, absRoot) {
					relTemplatePath = strings.TrimLeft(strings.TrimPrefix(event.Name, absRoot), string(filepath.Separator))
					break
				}
			}
			if strings.HasSuffix(lowerName, ".html") || strings.HasSuffix(lowerName, ".tpl") || relTemplatePath != "" {
				m.handleTemplateChange(event.Name)
				continue
			}

			// --- Language file updates --------------------------------
			if strings.HasSuffix(lowerName, ".json") || strings.HasSuffix(lowerName, ".lang") || strings.HasSuffix(lowerName, ".po") {
				parentDir := strings.ToLower(filepath.Base(filepath.Dir(event.Name)))
				if parentDir == "lang_json" || parentDir == "i18n" || parentDir == "lang" {
					m.handleLangChange(event.Name)
					continue
				}
			}

		case err, ok := <-w.Errors:
			if !ok {
				return
			}
			g.Log().Warningf(ctx, "[HotUpdate] watcher error: %v", err)
			m.mu.Lock()
			m.status.LastError = err.Error()
			m.mu.Unlock()
		}
	}
}

// handleConfigChange reloads Config singleton and broadcasts an event so
// listeners (the controller package, which cannot be imported here due to
// the service <- controller dependency direction) can drop their caches.
func (m *HotUpdateManager) handleConfigChange(name string) {
	m.mu.Lock()
	if m.debounce("cfg:"+name, 2*time.Second) {
		m.mu.Unlock()
		return
	}
	ctx := gctx.New()
	g.Log().Infof(ctx, "[HotUpdate] config changed: %s, reloading", name)

	// 1) Reload App/Database Config (manifest/config/config.yaml etc.)
	config.ResetInstance()
	_ = config.GetInstance().Load()

	// 2) If language changed, instruct i18n singleton to switch.
	cfg := config.GetInstance()
	if cfg.App.Lang != "" {
		i18n.GetInstance().SetLang(cfg.App.Lang)
	}

	// 3) Drop the light-weight process-wide reload cache. The controller
	//    package reads this flag on every render.
	advanceReloadEpoch()

	now := time.Now().Format("2006-01-02 15:04:05")
	m.status.LastReloadConfig = now
	m.status.ConfigReloadCount++
	m.fireCallbacksLocked("config")
	m.mu.Unlock()
}

// handleTemplateChange clears every template cache known to the system so the
// next request parses fresh content from disk.
func (m *HotUpdateManager) handleTemplateChange(name string) {
	m.mu.Lock()
	if m.debounce("tpl:"+name, 800*time.Millisecond) {
		m.mu.Unlock()
		return
	}
	ctx := gctx.New()
	g.Log().Infof(ctx, "[HotUpdate] template changed: %s, clearing caches", name)

	// GoFrame's default View auto-re-reads template files when a file's
	// modification time moves forward, but the `RenderAdminTpl` helper has
	// its own template.Cache map and its own on-first-init func bindings.
	// We simply bump the shared epoch -- the next call to RenderAdminTpl
	// will unconditionally drop both caches and re-register helpers.
	advanceReloadEpoch()

	now := time.Now().Format("2006-01-02 15:04:05")
	m.status.LastReloadTemplates = now
	m.status.TemplateReloadCount++
	m.fireCallbacksLocked("template")
	m.mu.Unlock()
}

// ------- Cross-package cache invalidation epoch ---------------------------
//
// service.HotUpdateManager cannot import internal/controller because that
// would create an import cycle (controller already imports service). We
// therefore communicate cache-invalidation requests via a shared, process-
// wide atomic counter the controller package polls on every render.
//
// This scheme is effectively a very small "event bus":
//
//   service           -> bumps ReloadEpoch (on config/template/lang change)
//   controller render -> sees epoch moved forward, drops its local caches.

var (
	reloadEpochMu sync.Mutex
	reloadEpochV  uint64
)

// advanceReloadEpoch increments the shared invalidation counter. Service
// code calls this whenever a cache-clearing event occurs.
func advanceReloadEpoch() uint64 {
	reloadEpochMu.Lock()
	defer reloadEpochMu.Unlock()
	reloadEpochV++
	return reloadEpochV
}

// GetReloadEpoch returns the current invalidation epoch. The controller
// package compares it against the last-observed epoch to decide whether
// local caches must be refreshed.
func GetReloadEpoch() uint64 {
	reloadEpochMu.Lock()
	defer reloadEpochMu.Unlock()
	return reloadEpochV
}

// handleLangChange reloads i18n data from external files (if configured). A
// pure-Go build with embedded maps will be a no-op from the file watcher;
// however we call i18n Reload() so the external-file feature works.
func (m *HotUpdateManager) handleLangChange(name string) {
	m.mu.Lock()
	if m.debounce("lang:"+name, 1*time.Second) {
		m.mu.Unlock()
		return
	}
	ctx := gctx.New()
	g.Log().Infof(ctx, "[HotUpdate] lang resource changed: %s, reloading", name)
	if err := i18n.GetInstance().Reload(); err != nil {
		g.Log().Warningf(ctx, "[HotUpdate] i18n reload warning: %v", err)
	}
	// Bump epoch so controller re-evaluates any render-time derived data.
	advanceReloadEpoch()
	now := time.Now().Format("2006-01-02 15:04:05")
	m.status.LastReloadLang = now
	m.status.LangReloadCount++
	m.fireCallbacksLocked("lang")
	m.mu.Unlock()
}

// Stop stops watching for updates.
func (m *HotUpdateManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.watcher != nil {
		_ = m.watcher.Close()
		m.watcher = nil
	}
	m.status.Enabled = false
	m.status.WatcherStatus = "stopped"
}

// GetStatus returns a snapshot of the current hot update status.
func (m *HotUpdateManager) GetStatus() HotUpdateStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// ApplyPendingUpdate replaces the current executable with the staged one from
// updates/pending/, and then triggers a restart.
func (m *HotUpdateManager) ApplyPendingUpdate() error {
	stagedPath, err := findPendingExecutable()
	if err != nil {
		return err
	}
	return m.ApplyStagedUpdate(stagedPath)
}

// ApplyStagedUpdate applies a specific staged file. It is used by the
// authorization-center updater after the release has been downloaded and its
// SQL updates have been applied. The file does not need an .exe suffix, which
// keeps the filesystem watcher from racing the database update step.
func (m *HotUpdateManager) ApplyStagedUpdate(stagedPath string) error {
	if strings.TrimSpace(stagedPath) == "" {
		return fmt.Errorf("staged update path is empty")
	}
	if _, err := os.Stat(stagedPath); err != nil {
		return fmt.Errorf("staged update not found: %v", err)
	}

	ctx := gctx.New()
	g.Log().Infof(ctx, "[HotUpdate] applying staged update from %s", stagedPath)

	// Keep a copy of the old executable for rollback. On Windows
	// replaceExecutable additionally leaves a .old file.
	if backup, err := backupCurrentExecutable(); err != nil {
		g.Log().Warningf(ctx, "[HotUpdate] backup old executable failed: %v", err)
	} else {
		g.Log().Infof(ctx, "[HotUpdate] old executable backed up to %s", backup)
	}

	// Replace the on-disk running executable with the staged one. This does
	// not touch the currently running process's in-memory image.
	if err := replaceExecutable(stagedPath); err != nil {
		m.mu.Lock()
		m.status.LastError = err.Error()
		m.mu.Unlock()
		return fmt.Errorf("replace executable: %v", err)
	}

	// Remove the staged file immediately after a successful replace. Without
	// this, the NEW process would see the same staged file and restart again.
	_ = os.Remove(stagedPath)

	// Do NOT run built-in migrations here: this function still executes the
	// OLD binary's in-memory code. Release SQL is executed by the caller
	// before this method runs; built-in migrations run on process startup.

	m.mu.Lock()
	m.status.PendingUpdate = false
	m.status.AutoRestartCount++
	m.status.LastAutoRestart = time.Now().Format("2006-01-02 15:04:05")
	m.mu.Unlock()

	return m.TriggerRestart()
}

func findPendingExecutable() (string, error) {
	dir := pendingDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read pending dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if isExeFile(e.Name()) {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("no staged update found in %s", dir)
}

func backupCurrentExecutable() (string, error) {
	currentExe, err := os.Executable()
	if err != nil {
		return "", err
	}
	src, err := os.Open(currentExe)
	if err != nil {
		return "", err
	}
	defer src.Close()

	dir := filepath.Join(filepath.Dir(currentExe), "updates", "backup")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s.bak", filepath.Base(currentExe), time.Now().Format("20060102_150405"))
	dstPath := filepath.Join(dir, name)
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return "", err
	}
	if err := dst.Close(); err != nil {
		return "", err
	}
	return dstPath, nil
}

// TriggerRestart triggers a zero-downtime restart. The platform-specific
// restartServer implementation takes care of:
//  1. Spawning a new process (which binds the same port thanks to
//     SO_REUSEADDR / SO_REUSEPORT without closing the old listener first).
//  2. HTTP health-checking the new process until it is ready.
//  3. Only then shutting down the old HTTP server gracefully and exiting.
//
// This ordering guarantees the HTTP service is never fully closed: new
// connections already reach the new process before the old server stops.
func (m *HotUpdateManager) TriggerRestart() error {
	ctx := gctx.New()
	g.Log().Info(ctx, "[HotUpdate] triggering zero-downtime restart")
	return restartServer()
}
