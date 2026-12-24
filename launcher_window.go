package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const launcherWindowTitle = "Areo DeskTop Launcher"

// LauncherConfigPayload carries live hotkey & appearance settings to the standalone Launcher window.
type LauncherConfigPayload struct {
	HotkeyLabel          string `json:"hotkeyLabel"`
	Theme                string `json:"theme"`
	SelectionStyle       string `json:"selectionStyle"`
	Radius               string `json:"radius"`
	Width                int    `json:"width"`
	MaxResults           int    `json:"maxResults"`
	ShowSubtitle         bool   `json:"showSubtitle"`
	DefaultSearchEngine  string `json:"defaultSearchEngine"`
	FallbackSearchEngine string `json:"fallbackSearchEngine"`
}

func launcherConfigFromSettings(s AppSettings) LauncherConfigPayload {
	cfg := LauncherConfigPayload{
		HotkeyLabel:          s.LauncherHotkey,
		Theme:                s.LauncherTheme,
		SelectionStyle:       s.LauncherSelectionStyle,
		Radius:               s.LauncherRadius,
		Width:                s.LauncherWidth,
		MaxResults:           s.LauncherMaxResults,
		ShowSubtitle:         s.LauncherShowSubtitle,
		DefaultSearchEngine:  s.LauncherDefaultSearchEngine,
		FallbackSearchEngine: s.LauncherFallbackSearchEngine,
	}
	if cfg.HotkeyLabel == "" {
		cfg.HotkeyLabel = "Ctrl+Space"
	}
	if cfg.Theme == "" {
		cfg.Theme = "heroui-default"
	}
	if cfg.SelectionStyle == "" {
		cfg.SelectionStyle = "accent-fill"
	}
	if cfg.Radius == "" {
		cfg.Radius = "full"
	}
	if cfg.Width < 500 || cfg.Width > 860 {
		cfg.Width = 660
	}
	if cfg.MaxResults < 3 || cfg.MaxResults > 10 {
		cfg.MaxResults = 7
	}
	if cfg.DefaultSearchEngine == "" {
		cfg.DefaultSearchEngine = "bing"
	}
	if cfg.FallbackSearchEngine == "" {
		cfg.FallbackSearchEngine = "bing"
	}
	return cfg
}

// LauncherShowPayload is emitted atomically to the standalone Launcher window right before it reveals.
type LauncherShowPayload struct {
	Config LauncherConfigPayload `json:"config"`
}

// LauncherBridge runs inside the main Areo DeskTop process and manages the
// dedicated standalone Launcher subprocess + local loopback IPC.
type LauncherBridge struct {
	app *App

	mu          sync.Mutex
	server      *http.Server
	parentURL   string
	launcherURL string
	childCmd    *exec.Cmd
	indexCount  int
	closed      bool
	httpClient  *http.Client
}

func NewLauncherBridge(app *App) *LauncherBridge {
	return &LauncherBridge{
		app: app,
		httpClient: &http.Client{
			Timeout: 1200 * time.Millisecond,
		},
	}
}

func pickFreeLocalAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	_, port, splitErr := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	if splitErr != nil {
		return "", splitErr
	}
	return "localhost:" + port, nil
}

func (b *LauncherBridge) Start(hotkeySpec string) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.parentURL = "http://" + ln.Addr().String()
	b.mu.Unlock()

	mux := http.NewServeMux()
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			URL        string `json:"url"`
			IndexCount int    `json:"indexCount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b.mu.Lock()
		b.launcherURL = body.URL
		if body.IndexCount > 0 {
			b.indexCount = body.IndexCount
		}
		b.mu.Unlock()
		b.app.logEvent("standalone launcher registered url=%s indexCount=%d", body.URL, body.IndexCount)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/index-count", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Count int `json:"count"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			b.mu.Lock()
			b.indexCount = body.Count
			b.mu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/navigate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Target string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		go b.app.handleExternalNavigate(body.Target)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/trigger-screenshot", func(w http.ResponseWriter, r *http.Request) {
		go b.app.TriggerScreenshot()
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/record-launch", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.ID != "" {
			go b.app.recordLauncherUsage(body.ID)
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/hide-item", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.ID != "" {
			go b.app.persistHideLauncherItem(body.ID)
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/toggle-pin", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
			ID    string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Query != "" && body.ID != "" {
			go b.app.persistTogglePinLauncherItem(body.Query, body.ID)
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Handler: mux}
	b.mu.Lock()
	b.server = srv
	b.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	return b.spawnChildLocked(hotkeySpec)
}

func (b *LauncherBridge) spawnChildLocked(hotkeySpec string) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	parentURL := b.parentURL
	if b.childCmd != nil && b.childCmd.Process != nil {
		_ = b.childCmd.Process.Kill()
		b.childCmd = nil
	}
	b.launcherURL = ""
	b.mu.Unlock()

	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	args := []string{
		"--launcher-window",
		"--parent-ipc=" + parentURL,
		"--parent-pid=" + strconv.Itoa(os.Getpid()),
		"--hotkey=" + hotkeySpec,
	}

	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)

	// Inherit environment (including Vite frontenddevserverurl in `wails dev`),
	// while assigning a free ephemeral port for `devserver` so child never collides with 34115.
	env := make([]string, 0, len(os.Environ())+2)
	hasDevServer := false
	for _, kv := range os.Environ() {
		lower := strings.ToLower(kv)
		if strings.HasPrefix(lower, "devserver=") {
			hasDevServer = true
			if freeAddr, err := pickFreeLocalAddr(); err == nil {
				env = append(env, "devserver="+freeAddr)
				continue
			}
		}
		env = append(env, kv)
	}
	if hasDevServer {
		cmd.Env = env
	} else {
		cmd.Env = os.Environ()
	}

	if err := cmd.Start(); err != nil {
		b.app.logEvent("failed to start standalone launcher process: %v", err)
		return err
	}
	b.app.logEvent("spawned standalone launcher pid=%d", cmd.Process.Pid)

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		_ = cmd.Process.Kill()
		return nil
	}
	b.childCmd = cmd
	b.mu.Unlock()

	go func() {
		_ = cmd.Wait()
		b.mu.Lock()
		if b.childCmd == cmd {
			b.childCmd = nil
			b.launcherURL = ""
		}
		b.mu.Unlock()
	}()

	return nil
}

func (b *LauncherBridge) ensureRunningAndPost(path string, payload any) (*http.Response, error) {
	b.mu.Lock()
	url := b.launcherURL
	closed := b.closed
	b.mu.Unlock()

	if closed {
		return nil, fmt.Errorf("bridge closed")
	}

	if url == "" {
		hotkey := b.app.ensureStore().Snapshot().Settings.LauncherHotkey
		b.mu.Lock()
		needSpawn := b.childCmd == nil
		b.mu.Unlock()
		if needSpawn {
			_ = b.spawnChildLocked(hotkey)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			b.mu.Lock()
			url = b.launcherURL
			b.mu.Unlock()
			if url != "" {
				break
			}
			time.Sleep(40 * time.Millisecond)
		}
		if url == "" {
			return nil, fmt.Errorf("launcher window not ready")
		}
	}

	var bodyBuf bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&bodyBuf).Encode(payload)
	}
	resp, err := b.httpClient.Post(url+path, "application/json", &bodyBuf)
	if err != nil {
		// Child might have crashed; respawn once and retry
		hotkey := b.app.ensureStore().Snapshot().Settings.LauncherHotkey
		_ = b.spawnChildLocked(hotkey)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			b.mu.Lock()
			url = b.launcherURL
			b.mu.Unlock()
			if url != "" {
				break
			}
			time.Sleep(40 * time.Millisecond)
		}
		if url == "" {
			return nil, err
		}
		bodyBuf.Reset()
		if payload != nil {
			_ = json.NewEncoder(&bodyBuf).Encode(payload)
		}
		return b.httpClient.Post(url+path, "application/json", &bodyBuf)
	}
	return resp, nil
}

func (b *LauncherBridge) Toggle() {
	resp, err := b.ensureRunningAndPost("/toggle", nil)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func (b *LauncherBridge) Open() {
	resp, err := b.ensureRunningAndPost("/open", nil)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func (b *LauncherBridge) ClearHidden() {
	b.mu.Lock()
	url := b.launcherURL
	b.mu.Unlock()
	if url == "" {
		return
	}
	resp, err := b.httpClient.Post(url+"/clear-hidden", "application/json", nil)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func (b *LauncherBridge) SyncConfig(settings AppSettings) {
	b.mu.Lock()
	url := b.launcherURL
	b.mu.Unlock()
	if url == "" {
		return
	}
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(launcherConfigFromSettings(settings))
	resp, err := b.httpClient.Post(url+"/config", "application/json", &buf)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func (b *LauncherBridge) RebuildIndex() int {
	resp, err := b.ensureRunningAndPost("/rebuild", nil)
	if err != nil || resp == nil {
		return b.IndexCount()
	}
	defer resp.Body.Close()
	var body struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err == nil {
		b.mu.Lock()
		b.indexCount = body.Count
		b.mu.Unlock()
		return body.Count
	}
	return b.IndexCount()
}

func (b *LauncherBridge) IndexCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.indexCount
}

func (b *LauncherBridge) Stop() {
	b.mu.Lock()
	b.closed = true
	cmd := b.childCmd
	b.childCmd = nil
	srv := b.server
	b.server = nil
	b.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if srv != nil {
		_ = srv.Close()
	}
}

// --- Standalone Launcher Process Logic (runs when --launcher-window is passed) ---

func (a *App) startupLauncherProcess() {
	// Exit automatically the exact millisecond the main Areo DeskTop process terminates
	WatchParentProcessExit(a.parentPID, func() {
		os.Exit(0)
	})

	// Hide launcher from Windows Taskbar / Alt+Tab
	go func() {
		for i := 0; i < 15; i++ {
			if findAppWindow(launcherWindowTitle) != 0 {
				ApplyToolWindowStyle(launcherWindowTitle)
				HideWindowByTitle(launcherWindowTitle)
				return
			}
			time.Sleep(60 * time.Millisecond)
		}
	}()

	// Initialize dedicated in-memory search index & live appearance config
	state := a.ensureStore().Snapshot()
	a.launcher = NewLauncherEngine(state.LauncherCounts)
	a.launcher.SetHiddenAndPinned(state.LauncherHiddenIDs, state.LauncherPinnedByQuery)
	cfg := launcherConfigFromSettings(state.Settings)
	a.launcher.SetSearchEngines(cfg.DefaultSearchEngine, cfg.FallbackSearchEngine)
	if a.launcherHotkeyLabel != "" {
		cfg.HotkeyLabel = a.launcherHotkeyLabel
	}
	a.mu.Lock()
	a.launcherConfig = cfg
	a.mu.Unlock()

	// Start local HTTP control endpoint so main process can toggle us in <1ms
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		localURL := "http://" + ln.Addr().String()
		mux := http.NewServeMux()
		mux.HandleFunc("/toggle", func(w http.ResponseWriter, r *http.Request) {
			go a.toggleStandaloneLauncher()
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/open", func(w http.ResponseWriter, r *http.Request) {
			go a.showStandaloneLauncher()
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/hide", func(w http.ResponseWriter, r *http.Request) {
			go a.hideStandaloneLauncher()
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
			var next LauncherConfigPayload
			if err := json.NewDecoder(r.Body).Decode(&next); err == nil {
				a.mu.Lock()
				a.launcherConfig = next
				if next.HotkeyLabel != "" {
					a.launcherHotkeyLabel = next.HotkeyLabel
				}
				a.mu.Unlock()
				a.ensureLauncher().SetSearchEngines(next.DefaultSearchEngine, next.FallbackSearchEngine)
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "areo:launcher-config", next)
				}
			}
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/hotkey", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Hotkey string `json:"hotkey"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Hotkey != "" {
				a.mu.Lock()
				a.launcherHotkeyLabel = body.Hotkey
				a.launcherConfig.HotkeyLabel = body.Hotkey
				cfgCopy := a.launcherConfig
				a.mu.Unlock()
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "areo:launcher-config", cfgCopy)
				}
			}
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/rebuild", func(w http.ResponseWriter, r *http.Request) {
			count := a.ensureLauncher().RebuildIndex()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]int{"count": count})
		})
		mux.HandleFunc("/clear-hidden", func(w http.ResponseWriter, r *http.Request) {
			a.ensureLauncher().ClearHidden()
			w.WriteHeader(http.StatusOK)
		})

		srv := &http.Server{Handler: mux}
		a.mu.Lock()
		a.launcherControlSrv = srv
		a.mu.Unlock()
		go func() {
			_ = srv.Serve(ln)
		}()

		// Register with main process immediately, then build full app index asynchronously
		go func() {
			a.postToParent("/register", map[string]any{
				"url":        localURL,
				"indexCount": a.launcher.IndexCount(),
			})
			count := a.launcher.RebuildIndex()
			a.postToParent("/index-count", map[string]int{"count": count})

			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-a.stopCh:
					return
				case <-ticker.C:
					c := a.launcher.RebuildIndex()
					a.postToParent("/index-count", map[string]int{"count": c})
				}
			}
		}()
	}

	// Lightweight focus-loss watcher: clicking outside onto any other window closes Launcher instantly
	go a.launcherFocusWatcherLoop()
}

func (a *App) postToParent(path string, payload any) {
	if a.parentIPCURL == "" {
		return
	}
	var buf bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&buf).Encode(payload)
	}
	client := &http.Client{Timeout: 1200 * time.Millisecond}
	resp, err := client.Post(a.parentIPCURL+path, "application/json", &buf)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func (a *App) standaloneLauncherRect() (x, y, w, h int) {
	scale := GetWindowScaleFactor(launcherWindowTitle)
	work, ok := GetWorkAreaForCursor(launcherWindowTitle)
	// Fixed 820x640 transparent canvas centered on screen (accommodates up to 740px capsules + shadow margin)
	w = scalePx(820, scale)
	h = scalePx(640, scale)
	if !ok {
		return scalePx(240, scale), scalePx(100, scale), w, h
	}
	// Center horizontally AND vertically on the active monitor; search capsule sits dead-center when empty
	// and smoothly glides slightly upward once search results appear.
	x = int(work.Left) + (work.Width()-w)/2
	y = int(work.Top) + (work.Height()-h)/2
	return x, y, w, h
}

func (a *App) toggleStandaloneLauncher() {
	a.mu.Lock()
	vis := a.launcherVisible && IsWindowVisibleByTitle(launcherWindowTitle)
	a.mu.Unlock()

	if vis {
		a.hideStandaloneLauncher()
		return
	}
	a.showStandaloneLauncher()
}

func (a *App) showStandaloneLauncher() {
	if a.ctx == nil {
		return
	}

	a.mu.Lock()
	a.launcherVisible = true
	a.launcherOpenedAt = time.Now()
	cfg := a.launcherConfig
	a.mu.Unlock()

	if cfg.HotkeyLabel == "" {
		cfg = launcherConfigFromSettings(a.ensureStore().Snapshot().Settings)
	}

	// 1. Ensure WS_EX_TOOLWINDOW & topmost z-order, and invisibly center window on active cursor monitor
	wailsRuntime.WindowSetAlwaysOnTop(a.ctx, true)
	ApplyToolWindowStyle(launcherWindowTitle)
	tx, ty, tw, th := a.standaloneLauncherRect()
	PositionWindowHidden(launcherWindowTitle, tx, ty, tw, th)

	// 2. Sync latest config & reset to centered empty state while HWND is still hidden (opacity 0)
	wailsRuntime.EventsEmit(a.ctx, "areo:launcher-show", LauncherShowPayload{
		Config: cfg,
	})

	time.Sleep(24 * time.Millisecond)

	// Guard in case user hit Esc/toggle during the prep frame
	a.mu.Lock()
	stillVisible := a.launcherVisible
	a.mu.Unlock()
	if !stillVisible {
		return
	}

	// 3. Single atomic Win32 reveal + focus + topmost re-assertion, then trigger GPU fade/scale-in
	ShowAndFocusWindow(launcherWindowTitle)
	EnsureWindowTopmost(launcherWindowTitle)
	wailsRuntime.EventsEmit(a.ctx, "areo:launcher-animate", time.Now().UnixNano())
}

func (a *App) hideStandaloneLauncher() {
	a.mu.Lock()
	if !a.launcherVisible && !IsWindowVisibleByTitle(launcherWindowTitle) {
		a.mu.Unlock()
		return
	}
	a.launcherVisible = false
	a.mu.Unlock()

	HideWindowByTitle(launcherWindowTitle)
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:launcher-hide", true)
	}
}

func (a *App) launcherFocusWatcherLoop() {
	ticker := time.NewTicker(45 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
			a.mu.Lock()
			vis := a.launcherVisible
			openedAt := a.launcherOpenedAt
			a.mu.Unlock()

			if !vis {
				continue
			}
			if time.Since(openedAt) < 280*time.Millisecond {
				continue
			}
			if !IsWindowVisibleByTitle(launcherWindowTitle) {
				a.mu.Lock()
				a.launcherVisible = false
				a.mu.Unlock()
				continue
			}
			// Keep Quick Launcher strictly topmost over all desktop windows while visible
			EnsureWindowTopmost(launcherWindowTitle)
			if !IsAppForeground(launcherWindowTitle) {
				a.hideStandaloneLauncher()
			}
		}
	}
}
