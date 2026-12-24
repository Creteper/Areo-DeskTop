package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const appWindowTitle = "Areo DeskTop"

type App struct {
	ctx                 context.Context
	store               *Store
	tray                *TrayManager
	launcher            *LauncherEngine
	launcherBridge      *LauncherBridge
	deepseekOAuth       *DeepSeekOAuthManager
	startedInBackground bool
	openSettingsOnStart bool

	// Standalone Launcher window process fields (active when --launcher-window is passed)
	isLauncherProcess   bool
	parentIPCURL        string
	parentPID           int
	launcherHotkeyLabel string
	launcherConfig      LauncherConfigPayload
	launcherVisible     bool
	launcherControlSrv  *http.Server

	mu               sync.Mutex
	windowMode       string // "dashboard" | "popup" | "pill" | "launcher" | "ocr"
	launcherOpenedAt time.Time
	pillDock         string // "top-center" | "top-left" | "top-right" | "left" | "right"
	pillCollapsed    bool
	pillAnchorY      int // remembered physical Y for left/right edge docks
	pillLastHover    time.Time
	activePopup      *PopupPayload
	activeOCR        *OCRResult
	activeOCRPNG     []byte
	updateStatus     UpdateStatus
	updatingNow      bool
	triggeredToday   map[string]bool
	snoozeTimer      *time.Timer
	testTimer        *time.Timer
	stopCh           chan struct{}
	quitting         bool
}

func NewApp(startedInBackground bool) *App {
	return &App{
		startedInBackground: startedInBackground,
		deepseekOAuth:       &DeepSeekOAuthManager{},
		windowMode:          "dashboard",
		pillDock:            "top-center",
		pillCollapsed:       false,
		pillLastHover:       time.Now(),
		triggeredToday:      map[string]bool{},
		stopCh:              make(chan struct{}),
	}
}

func NewLauncherApp(parentIPCURL string, parentPID int, hotkeyLabel string) *App {
	return &App{
		isLauncherProcess:   true,
		parentIPCURL:        parentIPCURL,
		parentPID:           parentPID,
		launcherHotkeyLabel: hotkeyLabel,
		windowMode:          "launcher",
		pillDock:            "top-center",
		triggeredToday:      map[string]bool{},
		stopCh:              make(chan struct{}),
	}
}

func (a *App) ensureStore() *Store {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		s, _ := NewStore()
		a.store = s
	}
	return a.store
}

func (a *App) logEvent(format string, args ...any) {
	store := a.ensureStore()
	if store == nil || store.FilePath() == "" {
		return
	}
	logPath := filepath.Join(filepath.Dir(store.FilePath()), "scheduler.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
	_, _ = f.WriteString(line)
}

func (a *App) ensureLauncher() *LauncherEngine {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.launcher == nil {
		state := a.store.Snapshot()
		a.launcher = NewLauncherEngine(state.LauncherCounts)
		a.launcher.SetHiddenAndPinned(state.LauncherHiddenIDs, state.LauncherPinnedByQuery)
		a.launcher.SetSearchEngines(state.Settings.LauncherDefaultSearchEngine, state.Settings.LauncherFallbackSearchEngine)
	}
	return a.launcher
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Dedicated standalone Launcher window subprocess: zero dashboard/tray/scheduler overhead
	if a.isLauncherProcess {
		a.startupLauncherProcess()
		return
	}

	store := a.ensureStore()
	state := store.Snapshot()

	// Launch dedicated independent Launcher window subprocess (never morphs the main Settings window)
	a.launcherBridge = NewLauncherBridge(a)
	if err := a.launcherBridge.Start(state.Settings.LauncherHotkey); err != nil {
		a.logEvent("failed to spawn standalone launcher window: %v", err)
	}

	// Preload today's persisted triggered keys so rebooting doesn't double-nag an already shown slot
	todayStr := time.Now().Format("2006-01-02")
	if todayLog, ok := state.Logs[todayStr]; ok && todayLog != nil {
		a.mu.Lock()
		for _, k := range todayLog.TriggeredKeys {
			a.triggeredToday[k] = true
		}
		a.mu.Unlock()
	}

	a.logEvent("startup background=%v startDate=%s globalPopup=%v", a.startedInBackground, state.Settings.StartDate, state.Settings.GlobalPopupEnabled)

	// Apply native Windows 11 rounded corners shortly after window creation
	go func() {
		time.Sleep(120 * time.Millisecond)
		ApplyWindows11RoundedCorners(appWindowTitle)
	}()

	// Sync Windows startup registry if running from a real built binary and AutoStart is enabled
	exePath := strings.ToLower(getExecutablePath())
	isTempBinary := strings.Contains(exePath, `\temp\`) || strings.Contains(exePath, `go-build`)
	if !isTempBinary && state.Settings.AutoStart && !IsAutoStartEnabled() {
		_ = SetAutoStart(true)
	}

	// Start Windows System Tray + Global Hotkeys (Launcher & Screenshot)
	a.tray = StartTray(TrayCallbacks{
		OnOpenDashboard: func() {
			a.SetWindowMode("dashboard")
		},
		OnOpenPill: func() {
			a.SetWindowMode("pill")
		},
		OnToggleLauncher: func() {
			a.ToggleLauncher()
		},
		OnTriggerScreenshot: func() {
			a.TriggerScreenshot()
		},
		OnPreviewPopup: func() {
			a.TriggerPreviewPopup("")
		},
		OnQuit: func() {
			a.QuitApp()
		},
	}, state.Settings.LauncherEnabled, state.Settings.LauncherHotkey, state.Settings.ScreenshotEnabled, state.Settings.ScreenshotHotkey)

	// Start background scheduler loop (ticks every 1 second using wall-clock time)
	go a.schedulerLoop()

	// Start Dynamic Island magnetic snap & hover collapse watcher
	go a.pillMonitorLoop()

	// If launched by the installer (--open-settings), pop straight into Preferences panel
	if a.openSettingsOnStart {
		go func() {
			time.Sleep(450 * time.Millisecond)
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "areo:navigate", "preferences")
				BringWindowToFront(appWindowTitle, false)
			}
		}()
	}

	// Immediately evaluate current slot after UI finishes initial mount
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.evaluateSchedule(time.Now())
	}()

	// Automatic GitHub Release update check on startup (auto-downloads & SHA-256 verifies if enabled on installed binaries)
	if state.Settings.AutoUpdate {
		go func() {
			time.Sleep(3500 * time.Millisecond)
			st := a.CheckForUpdate()
			if st.State == "available" && !isTempBinary {
				_ = a.DownloadAndInstallUpdate()
			}
		}()
	}
}

// onSystemResume is called by Wails when Windows wakes up from sleep/standby.
func (a *App) onSystemResume() {
	a.logEvent("system resumed from sleep/standby, evaluating schedule")
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.evaluateSchedule(time.Now())
	}()
}

func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	a.mu.Lock()
	quitting := a.quitting
	a.mu.Unlock()

	if quitting {
		return false
	}

	if a.isLauncherProcess {
		a.hideStandaloneLauncher()
		return true
	}

	state := a.ensureStore().Snapshot()
	if state.Settings.CloseBehavior == "quit" {
		return false
	}
	if state.Settings.CloseBehavior == "tray" || state.Settings.MinimizeToTrayOnClose {
		wailsRuntime.WindowHide(ctx)
		return true
	}
	return false
}

func (a *App) shutdown(ctx context.Context) {
	if !a.isLauncherProcess {
		a.logEvent("shutdown")
	}
	select {
	case <-a.stopCh:
	default:
		close(a.stopCh)
	}
	if a.launcherBridge != nil {
		a.launcherBridge.Stop()
	}
	if a.launcherControlSrv != nil {
		_ = a.launcherControlSrv.Close()
	}
	if a.tray != nil {
		a.tray.Stop()
	}
}

func (a *App) onSecondInstance(args []string) {
	a.SetWindowMode("dashboard")
	for _, arg := range args {
		if strings.EqualFold(arg, "--open-settings") && a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "areo:navigate", "preferences")
			break
		}
	}
}

// --- Scheduler ---

func parseHHMM(base time.Time, hhmm string) (time.Time, bool) {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return time.Time{}, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return time.Time{}, false
	}
	return time.Date(base.Year(), base.Month(), base.Day(), h, m, 0, 0, base.Location()), true
}

func sortedBlocks(blocks []ScheduleBlock) []ScheduleBlock {
	cp := make([]ScheduleBlock, len(blocks))
	copy(cp, blocks)
	sort.Slice(cp, func(i, j int) bool {
		return cp[i].StartTime < cp[j].StartTime
	})
	return cp
}

// isScheduleActiveForDate now follows a simple all-day master toggle:
// when GlobalPopupEnabled is true (and today is not marked as Rested), reminders run all day every day;
// when GlobalPopupEnabled is false, no reminders fire.
func (a *App) isScheduleActiveForDate(now time.Time, settings AppSettings) (bool, int) {
	if !settings.GlobalPopupEnabled {
		return false, 0
	}
	state := a.ensureStore().Snapshot()
	todayStr := now.Format("2006-01-02")
	if log, ok := state.Logs[todayStr]; ok && log != nil && log.Rested {
		return false, 0
	}
	return true, 0
}

func (a *App) schedulerLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
			// Always fetch fresh wall-clock time (safe across Windows sleep/hibernation)
			a.evaluateSchedule(time.Now())
		}
	}
}

func (a *App) hasTriggeredKey(todayStr string, key string, state AppState) bool {
	a.mu.Lock()
	inMem := a.triggeredToday[key]
	a.mu.Unlock()
	if inMem {
		return true
	}
	if log, ok := state.Logs[todayStr]; ok && log != nil {
		for _, k := range log.TriggeredKeys {
			if k == key {
				return true
			}
		}
	}
	return false
}

func (a *App) markTriggeredKey(todayStr string, key string) {
	a.mu.Lock()
	a.triggeredToday[key] = true
	a.mu.Unlock()

	_, _ = a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(todayStr)
		for _, existing := range log.TriggeredKeys {
			if existing == key {
				return nil
			}
		}
		log.TriggeredKeys = append(log.TriggeredKeys, key)
		return nil
	})
}

func sliceContains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func removeFromSlice(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != target {
			out = append(out, item)
		}
	}
	return out
}

func isBlockCompletedToday(state AppState, todayStr string, blockID string) bool {
	if log, ok := state.Logs[todayStr]; ok && log != nil {
		return sliceContains(log.CompletedBlockIDs, blockID)
	}
	return false
}

func isBlockSkippedToday(state AppState, todayStr string, blockID string) bool {
	if log, ok := state.Logs[todayStr]; ok && log != nil {
		return sliceContains(log.SkippedBlockIDs, blockID)
	}
	return false
}

func isBlockUncheckedToday(state AppState, todayStr string, blockID string) bool {
	if log, ok := state.Logs[todayStr]; ok && log != nil {
		return sliceContains(log.UncheckedBlockIDs, blockID)
	}
	return false
}

func computeStudyStats(state AppState, now time.Time) (totalDays int, streakDays int) {
	activeDates := map[string]bool{}
	for dateStr, log := range state.Logs {
		if log != nil && len(log.CompletedBlockIDs) > 0 {
			activeDates[dateStr] = true
		}
	}
	totalDays = len(activeDates)
	if totalDays == 0 {
		return 0, 0
	}

	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !activeDates[day.Format("2006-01-02")] {
		// Allow streak to continue from yesterday if today hasn't completed a block yet
		day = day.AddDate(0, 0, -1)
	}
	for activeDates[day.Format("2006-01-02")] {
		streakDays++
		day = day.AddDate(0, 0, -1)
	}
	return totalDays, streakDays
}

func (a *App) evaluateSchedule(now time.Time) {
	state := a.ensureStore().Snapshot()
	if !state.Settings.GlobalPopupEnabled {
		return
	}
	todayStr := now.Format("2006-01-02")
	if todayLog, ok := state.Logs[todayStr]; ok && todayLog != nil && todayLog.Rested {
		return
	}

	allBlocks := sortedBlocks(state.Blocks)
	enabled := make([]ScheduleBlock, 0, len(allBlocks))
	for _, b := range allBlocks {
		if b.Enabled {
			enabled = append(enabled, b)
		}
	}

	// 0. Auto-check any enabled focus block whose end time has already passed today
	//    (unless explicitly skipped via "跳过此阶段" or manually unchecked by the user).
	autoCheckedIDs := make([]string, 0)
	for _, b := range enabled {
		_, ok1 := parseHHMM(now, b.StartTime)
		end, ok2 := parseHHMM(now, b.EndTime)
		if !ok1 || !ok2 {
			continue
		}
		if !now.Before(end) &&
			!isBlockCompletedToday(state, todayStr, b.ID) &&
			!isBlockSkippedToday(state, todayStr, b.ID) &&
			!isBlockUncheckedToday(state, todayStr, b.ID) {
			autoCheckedIDs = append(autoCheckedIDs, b.ID)
		}
	}
	if len(autoCheckedIDs) > 0 {
		updated, err := a.ensureStore().Update(func(st *AppState) error {
			log := a.ensureStore().ensureLogLocked(todayStr)
			for _, id := range autoCheckedIDs {
				if !sliceContains(log.CompletedBlockIDs, id) &&
					!sliceContains(log.SkippedBlockIDs, id) &&
					!sliceContains(log.UncheckedBlockIDs, id) {
					log.CompletedBlockIDs = append(log.CompletedBlockIDs, id)
				}
			}
			return nil
		})
		if err == nil {
			state = updated
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
			}
		}
	}

	for i, b := range enabled {
		start, ok1 := parseHHMM(now, b.StartTime)
		end, ok2 := parseHHMM(now, b.EndTime)
		if !ok1 || !ok2 {
			continue
		}

		// 1. Active slot reminder: triggers immediately at startTime, and catches up if PC woke up inside [start, end).
		if !now.Before(start) && now.Before(end) {
			if isBlockCompletedToday(state, todayStr, b.ID) || isBlockSkippedToday(state, todayStr, b.ID) {
				continue
			}
			key := fmt.Sprintf("%s:start:%s", todayStr, b.ID)
			if !a.hasTriggeredKey(todayStr, key, state) {
				a.markTriggeredKey(todayStr, key)
				kind := "start"
				if b.Category == "break" {
					kind = "break"
				}
				a.logEvent("trigger start popup key=%s title=%s", key, b.Title)
				a.showGlobalPopup(PopupPayload{
					TriggerID:   key,
					Block:       b,
					Kind:        kind,
					Title:       b.Title,
					Message:     b.Description,
					TriggeredAt: now.Format("15:04"),
					IsPreview:   false,
				})
				return
			}
		}

		// 2. End-of-slot reminder whenever a block finishes and is NOT immediately followed
		//    by another block within 2 minutes (e.g., 12:00 lunch break & 17:00 end of day).
		var nextBlock *ScheduleBlock
		hasImmediateNext := false
		if i+1 < len(enabled) {
			nb := enabled[i+1]
			nextBlock = &nb
			if nextStart, ok := parseHHMM(now, nb.StartTime); ok {
				if !nextStart.After(end.Add(2 * time.Minute)) {
					hasImmediateNext = true
				}
			}
		}

		if !hasImmediateNext && !now.Before(end) && now.Before(end.Add(15*time.Minute)) {
			key := fmt.Sprintf("%s:end:%s", todayStr, b.ID)
			if !a.hasTriggeredKey(todayStr, key, state) {
				a.markTriggeredKey(todayStr, key)
				if nextBlock != nil {
					endBlock := ScheduleBlock{
						ID:            "end-" + b.ID,
						StartTime:     b.StartTime,
						EndTime:       b.EndTime,
						Title:         fmt.Sprintf("「%s」已结束", b.Title),
						Subtitle:      "休息放松，为下一时段充电",
						Description:   fmt.Sprintf("%s–%s 时段已完成！现在可以安心休息一下，下一时段将于 %s（%s）准时弹窗提醒。", b.StartTime, b.EndTime, nextBlock.StartTime, nextBlock.Title),
						Tip:           "起身活动、补水休息，别在休息时间刷太耗神的短视频，让大脑把刚学的知识沉淀下来。",
						Category:      "break",
						AccentColor:   "#34C759",
						DurationLabel: "本段结束",
						Enabled:       true,
					}
					a.logEvent("trigger gap end popup key=%s next=%s", key, nextBlock.StartTime)
					a.showGlobalPopup(PopupPayload{
						TriggerID:   key,
						Block:       endBlock,
						Kind:        "break",
						Title:       endBlock.Title,
						Message:     endBlock.Description,
						TriggeredAt: now.Format("15:04"),
						IsPreview:   false,
					})
				} else {
					wrapBlock := ScheduleBlock{
						ID:            "daily-wrapup",
						StartTime:     b.EndTime,
						EndTime:       b.EndTime,
						Title:         "今日学习与复盘已全部结账",
						Subtitle:      "恭喜完成今天全部专注时段",
						Description:   "所有卡壳与错题是否都已重算打勾？确认结账后，今天就彻底放松休息吧。",
						Tip:           "保持节奏比单日拼命更重要，明天 10:00 继续保持清澈状态！",
						Category:      "review",
						AccentColor:   "#34C759",
						DurationLabel: "今日完成",
						Enabled:       true,
					}
					a.logEvent("trigger daily wrapup popup key=%s", key)
					a.showGlobalPopup(PopupPayload{
						TriggerID:   key,
						Block:       wrapBlock,
						Kind:        "wrapup",
						Title:       wrapBlock.Title,
						Message:     wrapBlock.Description,
						TriggeredAt: now.Format("15:04"),
						IsPreview:   false,
					})
				}
				return
			}
		}
	}
}

// --- Dynamic Island Geometry, Magnetic Snap & Smooth Transitions ---

func scalePx(dip int, scale float64) int {
	return int(math.Round(float64(dip) * scale))
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func (a *App) emitPillStateLocked() {
	if a.ctx == nil {
		return
	}
	wailsRuntime.EventsEmit(a.ctx, "areo:pill-state", PillState{
		Dock:      a.pillDock,
		Collapsed: a.pillCollapsed,
	})
}

func (a *App) computePillTargetRect(dock string, collapsed bool, anchorY int) (x, y, w, h int) {
	scale := GetWindowScaleFactor(appWindowTitle)
	work, ok := GetWorkAreaForWindow(appWindowTitle)
	if !ok {
		work = WinRect{Left: 0, Top: 0, Right: int32(scalePx(1920, scale)), Bottom: int32(scalePx(1040, scale))}
	}

	margin := scalePx(12, scale)
	expW := scalePx(360, scale)
	expH := scalePx(62, scale)
	topColW := scalePx(168, scale)
	topColH := scalePx(28, scale)
	// Keep HWND width >= 150 DIP (above Windows SM_CXMINTRACK ~136px); the interior is transparent
	// except for the sleek 14px edge strip flush against the screen border.
	sideColW := scalePx(150, scale)
	sideColH := scalePx(64, scale)

	workL := int(work.Left)
	workT := int(work.Top)
	workR := int(work.Right)
	workB := int(work.Bottom)
	workW := workR - workL
	workH := workB - workT

	if anchorY <= workT {
		anchorY = workT + (workH-expH)/3
	}

	switch dock {
	case "top-left":
		if collapsed {
			return workL + margin, workT, topColW, topColH
		}
		return workL + margin, workT + margin, expW, expH
	case "top-right":
		if collapsed {
			return workR - topColW - margin, workT, topColW, topColH
		}
		return workR - expW - margin, workT + margin, expW, expH
	case "left":
		if collapsed {
			cy := clampInt(anchorY+(expH-sideColH)/2, workT+margin, workB-sideColH-margin)
			return workL, cy, sideColW, sideColH
		}
		ey := clampInt(anchorY, workT+margin, workB-expH-margin)
		return workL + margin, ey, expW, expH
	case "right":
		if collapsed {
			cy := clampInt(anchorY+(expH-sideColH)/2, workT+margin, workB-sideColH-margin)
			return workR - sideColW, cy, sideColW, sideColH
		}
		ey := clampInt(anchorY, workT+margin, workB-expH-margin)
		return workR - expW - margin, ey, expW, expH
	default: // "top-center"
		if collapsed {
			return workL + (workW-topColW)/2, workT, topColW, topColH
		}
		return workL + (workW-expW)/2, workT + margin, expW, expH
	}
}

func (a *App) detectNearestDock(rect WinRect) (dock string, anchorY int) {
	scale := GetWindowScaleFactor(appWindowTitle)
	work, ok := GetWorkAreaForWindow(appWindowTitle)
	if !ok {
		return "top-center", int(rect.Top)
	}

	workL := int(work.Left)
	workT := int(work.Top)
	workR := int(work.Right)
	workW := workR - workL

	cx := int(rect.Left) + rect.Width()/2
	cy := int(rect.Top) + rect.Height()/2
	topZone := workT + scalePx(170, scale)

	// If released in the upper band, snap among top-left / top-center / top-right
	if cy <= topZone {
		relX := float64(cx-workL) / math.Max(1, float64(workW))
		if relX < 0.28 {
			return "top-left", int(rect.Top)
		}
		if relX > 0.72 {
			return "top-right", int(rect.Top)
		}
		return "top-center", int(rect.Top)
	}

	// Otherwise snap magnetically to the closer vertical screen edge (left or right)
	distLeft := cx - workL
	distRight := workR - cx
	if distLeft <= distRight {
		return "left", int(rect.Top)
	}
	return "right", int(rect.Top)
}

func (a *App) pillMonitorLoop() {
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()

	var (
		dragging     bool
		animating    bool
		lastRect     WinRect
		hasLastRect  bool
	)

	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
			a.mu.Lock()
			mode := a.windowMode
			dock := a.pillDock
			collapsed := a.pillCollapsed
			anchorY := a.pillAnchorY
			lastHover := a.pillLastHover
			a.mu.Unlock()

			if mode != "pill" || !IsWindowVisibleByTitle(appWindowTitle) {
				dragging = false
				hasLastRect = false
				continue
			}

			rect, ok := GetWindowRectByTitle(appWindowTitle)
			if !ok {
				continue
			}

			mouseDown := IsLeftMouseDown()
			cx, cy, hasCursor := GetCursorPoint()
			scale := GetWindowScaleFactor(appWindowTitle)
			cushion := scalePx(8, scale)
			cursorInside := false
			if hasCursor {
				if collapsed && dock == "left" {
					// Only trigger expansion when cursor actually reaches the sleek left edge strip
					stripW := scalePx(26, scale)
					cursorInside = cx >= int(rect.Left)-cushion &&
						cx <= int(rect.Left)+stripW &&
						cy >= int(rect.Top)-cushion &&
						cy <= int(rect.Bottom)+cushion
				} else if collapsed && dock == "right" {
					stripW := scalePx(26, scale)
					cursorInside = cx >= int(rect.Right)-stripW &&
						cx <= int(rect.Right)+cushion &&
						cy >= int(rect.Top)-cushion &&
						cy <= int(rect.Bottom)+cushion
				} else {
					cursorInside = cx >= int(rect.Left)-cushion &&
						cx <= int(rect.Right)+cushion &&
						cy >= int(rect.Top)-cushion &&
						cy <= int(rect.Bottom)+cushion
				}
			}

			if mouseDown {
				if !dragging && hasLastRect &&
					(math.Abs(float64(rect.Left-lastRect.Left)) >= 3 || math.Abs(float64(rect.Top-lastRect.Top)) >= 3) {
					dragging = true
					CancelWindowAnimation()
				}
				if dragging {
					a.mu.Lock()
					a.pillLastHover = time.Now()
					if a.pillCollapsed {
						a.pillCollapsed = false
						a.emitPillStateLocked()
					}
					a.mu.Unlock()
					lastRect = rect
					hasLastRect = true
					continue
				}
			} else if dragging {
				// Mouse just released after dragging the mini pill -> magnetic edge snap!
				dragging = false
				newDock, newAnchorY := a.detectNearestDock(rect)
				tx, ty, tw, th := a.computePillTargetRect(newDock, false, newAnchorY)

				a.mu.Lock()
				a.pillDock = newDock
				a.pillAnchorY = newAnchorY
				a.pillCollapsed = false
				a.pillLastHover = time.Now()
				a.emitPillStateLocked()
				a.mu.Unlock()

				animating = true
				go func(x, y, w, h int) {
					AnimateWindowRect(appWindowTitle, x, y, w, h, true, 220*time.Millisecond)
					animating = false
				}(tx, ty, tw, th)

				lastRect = rect
				hasLastRect = true
				continue
			}

			lastRect = rect
			hasLastRect = true

			if animating {
				continue
			}

			if cursorInside {
				a.mu.Lock()
				a.pillLastHover = time.Now()
				needExpand := a.pillCollapsed
				if needExpand {
					a.pillCollapsed = false
					a.emitPillStateLocked()
				}
				a.mu.Unlock()

				if needExpand {
					tx, ty, tw, th := a.computePillTargetRect(dock, false, anchorY)
					animating = true
					go func(x, y, w, h int) {
						AnimateWindowRect(appWindowTitle, x, y, w, h, true, 190*time.Millisecond)
						animating = false
					}(tx, ty, tw, th)
				}
			} else if !collapsed && time.Since(lastHover) >= 2400*time.Millisecond {
				// Auto-retract like Apple Dynamic Island when mouse leaves
				a.mu.Lock()
				if a.windowMode == "pill" && !a.pillCollapsed {
					a.pillCollapsed = true
					dock = a.pillDock
					anchorY = a.pillAnchorY
					a.emitPillStateLocked()
				} else {
					a.mu.Unlock()
					continue
				}
				a.mu.Unlock()

				tx, ty, tw, th := a.computePillTargetRect(dock, true, anchorY)
				animating = true
				go func(x, y, w, h int) {
					AnimateWindowRect(appWindowTitle, x, y, w, h, true, 230*time.Millisecond)
					animating = false
				}(tx, ty, tw, th)
			}
		}
	}
}

func (a *App) centeredWindowRect(dipW, dipH int) (x, y, w, h int) {
	scale := GetWindowScaleFactor(appWindowTitle)
	work, ok := GetWorkAreaForWindow(appWindowTitle)
	w = scalePx(dipW, scale)
	h = scalePx(dipH, scale)
	if !ok {
		return scalePx(200, scale), scalePx(120, scale), w, h
	}
	x = int(work.Left) + (work.Width()-w)/2
	y = int(work.Top) + (work.Height()-h)/2
	return x, y, w, h
}

func (a *App) toastWindowRect(pos string) (x, y, w, h int) {
	scale := GetWindowScaleFactor(appWindowTitle)
	work, ok := GetWorkAreaForWindow(appWindowTitle)
	w = scalePx(416, scale)
	h = scalePx(176, scale)
	margin := scalePx(18, scale)
	if !ok {
		return scalePx(200, scale), scalePx(24, scale), w, h
	}
	workL := int(work.Left)
	workT := int(work.Top)
	workR := int(work.Right)
	workB := int(work.Bottom)

	switch pos {
	case "top-left":
		return workL + margin, workT + margin, w, h
	case "top-right":
		return workR - w - margin, workT + margin, w, h
	case "bottom-left":
		return workL + margin, workB - h - margin, w, h
	case "bottom-right":
		return workR - w - margin, workB - h - margin, w, h
	default: // "top-center"
		return workL + (work.Width()-w)/2, workT + margin, w, h
	}
}

func (a *App) showGlobalPopup(payload PopupPayload) {
	CancelWindowAnimation()
	wasVisible := IsWindowVisibleByTitle(appWindowTitle)
	settings := a.ensureStore().Snapshot().Settings
	if payload.Style == "" {
		if settings.ReminderStyle == "toast" {
			payload.Style = "toast"
		} else {
			payload.Style = "modal"
		}
	}

	a.mu.Lock()
	a.activePopup = &payload
	a.windowMode = "popup"
	a.pillCollapsed = false
	a.mu.Unlock()

	if a.ctx == nil {
		return
	}

	wailsRuntime.WindowSetMinSize(a.ctx, 24, 24)
	wailsRuntime.EventsEmit(a.ctx, "areo:popup", payload)
	wailsRuntime.EventsEmit(a.ctx, "areo:mode", "popup")

	var tx, ty, tw, th int
	var dipW, dipH int
	if payload.Style == "toast" {
		tx, ty, tw, th = a.toastWindowRect(settings.ToastPosition)
		dipW, dipH = 416, 176
	} else {
		tx, ty, tw, th = a.centeredWindowRect(540, 440)
		dipW, dipH = 540, 440
	}

	if wasVisible {
		wailsRuntime.WindowUnminimise(a.ctx)
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, true)
		go func() {
			AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 220*time.Millisecond)
			BringWindowToFront(appWindowTitle, true)
			wailsRuntime.EventsEmit(a.ctx, "areo:popup", payload)
		}()
	} else {
		wailsRuntime.WindowShow(a.ctx)
		wailsRuntime.WindowUnminimise(a.ctx)
		wailsRuntime.WindowSetSize(a.ctx, dipW, dipH)
		if payload.Style != "toast" {
			wailsRuntime.WindowCenter(a.ctx)
		}
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, true)
		go func() {
			time.Sleep(60 * time.Millisecond)
			AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 0)
			BringWindowToFront(appWindowTitle, true)
			time.Sleep(140 * time.Millisecond)
			BringWindowToFront(appWindowTitle, true)
			wailsRuntime.EventsEmit(a.ctx, "areo:popup", payload)
		}()
	}
}

// --- Bound Methods Exposed to Frontend ---

func (a *App) GetAppState() AppState {
	return a.ensureStore().Snapshot()
}

func (a *App) GetRuntimeStatus() RuntimeStatus {
	now := time.Now()
	state := a.ensureStore().Snapshot()
	active, daysUntil := a.isScheduleActiveForDate(now, state.Settings)
	blocks := sortedBlocks(state.Blocks)

	var activeBlock *ScheduleBlock
	var activeProgress float64
	var remainingSeconds int
	var nextBlock *ScheduleBlock
	var secondsToNext int

	for i := range blocks {
		b := blocks[i]
		if !b.Enabled {
			continue
		}
		start, ok1 := parseHHMM(now, b.StartTime)
		end, ok2 := parseHHMM(now, b.EndTime)
		if !ok1 || !ok2 {
			continue
		}
		if !now.Before(start) && now.Before(end) {
			cp := b
			activeBlock = &cp
			total := end.Sub(start).Seconds()
			elapsed := now.Sub(start).Seconds()
			if total > 0 {
				activeProgress = math.Max(0, math.Min(1, elapsed/total))
			}
			remainingSeconds = int(end.Sub(now).Seconds())
		} else if now.Before(start) && nextBlock == nil {
			cp := b
			nextBlock = &cp
			secondsToNext = int(start.Sub(now).Seconds())
		}
	}

	weekdays := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

	a.mu.Lock()
	mode := a.windowMode
	pillState := PillState{
		Dock:      a.pillDock,
		Collapsed: a.pillCollapsed,
	}
	var popupCopy *PopupPayload
	if a.activePopup != nil {
		cp := *a.activePopup
		popupCopy = &cp
	}
	a.mu.Unlock()

	todayStr := now.Format("2006-01-02")
	restedToday := false
	if todayLog, ok := state.Logs[todayStr]; ok && todayLog != nil && todayLog.Rested {
		restedToday = true
	}
	totalStudyDays, currentStreakDays := computeStudyStats(state, now)

	return RuntimeStatus{
		NowISO:                   now.Format(time.RFC3339),
		TodayDate:                todayStr,
		WeekdayLabel:             weekdays[int(now.Weekday())],
		CurrentTime:              now.Format("15:04:05"),
		ScheduleActive:           active,
		RestedToday:              restedToday,
		TotalStudyDays:           totalStudyDays,
		CurrentStreakDays:        currentStreakDays,
		DaysUntilStart:           daysUntil,
		ActiveBlock:              activeBlock,
		ActiveProgress:           activeProgress,
		RemainingSeconds:         remainingSeconds,
		NextBlock:                nextBlock,
		SecondsToNext:            secondsToNext,
		WindowMode:               mode,
		PillState:                pillState,
		ActivePopup:              popupCopy,
		AutoStartReg:             IsAutoStartEnabled(),
		LauncherIndexCount:         a.getLauncherIndexCount(),
		LauncherHotkeyRegistered:   a.tray.IsHotkeyRegistered(),
		ScreenshotHotkeyRegistered: a.tray.IsScreenshotHotkeyRegistered(),
		ExecutablePath:             getExecutablePath(),
		DataFilePath:               a.ensureStore().FilePath(),
		AppVersion:                 appVersion,
	}
}

func (a *App) SaveSettings(settings AppSettings) (AppState, error) {
	if settings.SnoozeMinutes <= 0 {
		settings.SnoozeMinutes = 5
	}
	if err := SetAutoStart(settings.AutoStart); err != nil {
		return a.ensureStore().Snapshot(), err
	}
	if a.tray != nil {
		a.tray.UpdateHotkey(settings.LauncherEnabled, settings.LauncherHotkey)
		a.tray.UpdateScreenshotHotkey(settings.ScreenshotEnabled, settings.ScreenshotHotkey)
	}
	if a.launcherBridge != nil {
		go a.launcherBridge.SyncConfig(settings)
	}
	return a.ensureStore().Update(func(state *AppState) error {
		// Preserve server-only AccountToken/AccountLoggedIn/AccountLabel (scrubbed in frontend snapshots)
		prevTokens := make(map[string]AIProvider, len(state.Settings.AIProviders))
		for _, p := range state.Settings.AIProviders {
			prevTokens[p.ID] = p
		}
		for i := range settings.AIProviders {
			if prev, ok := prevTokens[settings.AIProviders[i].ID]; ok {
				settings.AIProviders[i].AccountToken = prev.AccountToken
				settings.AIProviders[i].AccountLoggedIn = prev.AccountToken != ""
				if settings.AIProviders[i].AccountLabel == "" {
					settings.AIProviders[i].AccountLabel = prev.AccountLabel
				}
			}
		}
		state.Settings = settings
		return nil
	})
}

func (a *App) SaveBlocks(blocks []ScheduleBlock) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		state.Blocks = sortedBlocks(blocks)
		return nil
	})
}

func (a *App) ResetDefaultBlocks() (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		state.Blocks = DefaultBlocks()
		return nil
	})
}

func (a *App) ToggleBlockCompleted(date string, blockID string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		if sliceContains(log.CompletedBlockIDs, blockID) {
			log.CompletedBlockIDs = removeFromSlice(log.CompletedBlockIDs, blockID)
			if !sliceContains(log.UncheckedBlockIDs, blockID) {
				log.UncheckedBlockIDs = append(log.UncheckedBlockIDs, blockID)
			}
		} else {
			log.CompletedBlockIDs = append(log.CompletedBlockIDs, blockID)
			log.SkippedBlockIDs = removeFromSlice(log.SkippedBlockIDs, blockID)
			log.UncheckedBlockIDs = removeFromSlice(log.UncheckedBlockIDs, blockID)
		}
		return nil
	})
}

// SkipCurrentBlock marks a focus block as skipped for today (won't auto-check or re-remind)
// and dismisses the active reminder popup/toast.
func (a *App) SkipCurrentBlock(blockID string) (AppState, error) {
	todayStr := time.Now().Format("2006-01-02")
	updated, err := a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(todayStr)
		if blockID != "" {
			if !sliceContains(log.SkippedBlockIDs, blockID) {
				log.SkippedBlockIDs = append(log.SkippedBlockIDs, blockID)
			}
			log.CompletedBlockIDs = removeFromSlice(log.CompletedBlockIDs, blockID)
		}
		return nil
	})

	a.mu.Lock()
	a.activePopup = nil
	if a.snoozeTimer != nil {
		a.snoozeTimer.Stop()
	}
	a.windowMode = "dashboard"
	a.mu.Unlock()

	if a.ctx != nil {
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowHide(a.ctx)
		wailsRuntime.EventsEmit(a.ctx, "areo:mode", "dashboard")
		if err == nil {
			wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
		}
	}
	return updated, err
}

// RestToday pauses all focus reminders and auto-checks for the rest of today only.
func (a *App) RestToday() (AppState, error) {
	todayStr := time.Now().Format("2006-01-02")
	updated, err := a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(todayStr)
		log.Rested = true
		return nil
	})

	a.mu.Lock()
	a.activePopup = nil
	if a.snoozeTimer != nil {
		a.snoozeTimer.Stop()
	}
	a.windowMode = "dashboard"
	a.mu.Unlock()

	if a.ctx != nil {
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowHide(a.ctx)
		wailsRuntime.EventsEmit(a.ctx, "areo:mode", "dashboard")
		if err == nil {
			wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
		}
	}
	return updated, err
}

// ResumeTodayFocus cancels "今日休息" for today and resumes focus reminders & auto-checks.
func (a *App) ResumeTodayFocus() (AppState, error) {
	todayStr := time.Now().Format("2006-01-02")
	updated, err := a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(todayStr)
		log.Rested = false
		return nil
	})
	if err == nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
	}
	return updated, err
}

func (a *App) AddTodo(date string, blockID string, title string) (AppState, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return a.ensureStore().Snapshot(), nil
	}
	if blockID == "" {
		blockID = "general"
	}
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		log.Todos = append(log.Todos, TodoItem{
			ID:        fmt.Sprintf("todo-%d", time.Now().UnixNano()),
			BlockID:   blockID,
			Title:     trimmed,
			Done:      false,
			CreatedAt: time.Now().Format("15:04"),
		})
		return nil
	})
}

func (a *App) ToggleTodo(date string, todoID string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		for i := range log.Todos {
			if log.Todos[i].ID == todoID {
				log.Todos[i].Done = !log.Todos[i].Done
				break
			}
		}
		return nil
	})
}

func (a *App) DeleteTodo(date string, todoID string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		out := make([]TodoItem, 0, len(log.Todos))
		for _, t := range log.Todos {
			if t.ID != todoID {
				out = append(out, t)
			}
		}
		log.Todos = out
		return nil
	})
}

func (a *App) AddReviewItem(date string, topic string, reason string) (AppState, error) {
	trimmedTopic := strings.TrimSpace(topic)
	if trimmedTopic == "" {
		return a.ensureStore().Snapshot(), nil
	}
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		log.Reviews = append(log.Reviews, ReviewItem{
			ID:        fmt.Sprintf("rev-%d", time.Now().UnixNano()),
			Date:      log.Date,
			Topic:     trimmedTopic,
			Reason:    strings.TrimSpace(reason),
			Resolved:  false,
			CreatedAt: time.Now().Format("15:04"),
		})
		return nil
	})
}

func (a *App) ToggleReviewResolved(date string, reviewID string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		for i := range log.Reviews {
			if log.Reviews[i].ID == reviewID {
				log.Reviews[i].Resolved = !log.Reviews[i].Resolved
				break
			}
		}
		return nil
	})
}

func (a *App) DeleteReviewItem(date string, reviewID string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		log := a.ensureStore().ensureLogLocked(date)
		out := make([]ReviewItem, 0, len(log.Reviews))
		for _, r := range log.Reviews {
			if r.ID != reviewID {
				out = append(out, r)
			}
		}
		log.Reviews = out
		return nil
	})
}

func (a *App) AddTimelineItem(title string, startDate string, endDate string, color string) (AppState, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return a.ensureStore().Snapshot(), nil
	}
	today := time.Now().Format("2006-01-02")
	if strings.TrimSpace(startDate) == "" {
		startDate = today
	}
	if strings.TrimSpace(endDate) == "" || endDate < startDate {
		endDate = startDate
	}
	if strings.TrimSpace(color) == "" {
		color = "#3B82F6"
	}
	return a.ensureStore().Update(func(state *AppState) error {
		state.TimelineItems = append(state.TimelineItems, TimelineItem{
			ID:        fmt.Sprintf("tl-%d", time.Now().UnixNano()),
			Title:     trimmed,
			StartDate: startDate,
			EndDate:   endDate,
			Color:     color,
			Done:      false,
		})
		return nil
	})
}

func (a *App) ToggleTimelineItem(id string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		for i := range state.TimelineItems {
			if state.TimelineItems[i].ID == id {
				state.TimelineItems[i].Done = !state.TimelineItems[i].Done
				break
			}
		}
		return nil
	})
}

func (a *App) DeleteTimelineItem(id string) (AppState, error) {
	return a.ensureStore().Update(func(state *AppState) error {
		out := make([]TimelineItem, 0, len(state.TimelineItems))
		for _, item := range state.TimelineItems {
			if item.ID != id {
				out = append(out, item)
			}
		}
		state.TimelineItems = out
		return nil
	})
}

func (a *App) TriggerPreviewPopup(blockID string) {
	state := a.ensureStore().Snapshot()
	blocks := sortedBlocks(state.Blocks)
	var chosen ScheduleBlock

	if blockID != "" {
		for _, b := range blocks {
			if b.ID == blockID {
				chosen = b
				break
			}
		}
	}
	if chosen.ID == "" {
		status := a.GetRuntimeStatus()
		if status.ActiveBlock != nil {
			chosen = *status.ActiveBlock
		} else if status.NextBlock != nil {
			chosen = *status.NextBlock
		} else if len(blocks) > 0 {
			chosen = blocks[0]
		}
	}

	kind := "preview"
	if chosen.Category == "break" {
		kind = "break"
	}

	a.showGlobalPopup(PopupPayload{
		TriggerID:   fmt.Sprintf("preview-%d", time.Now().UnixNano()),
		Block:       chosen,
		Kind:        kind,
		Title:       chosen.Title,
		Message:     chosen.Description,
		TriggeredAt: time.Now().Format("15:04"),
		IsPreview:   true,
	})
}

// ScheduleTestPopupInSeconds hides the window to tray and fires a real background timed popup
// after `seconds` so the user can verify global surfacing over other apps end-to-end.
func (a *App) ScheduleTestPopupInSeconds(seconds int) {
	if seconds <= 0 {
		seconds = 10
	}
	a.logEvent("scheduled background test popup in %d seconds", seconds)

	a.mu.Lock()
	if a.testTimer != nil {
		a.testTimer.Stop()
	}
	a.testTimer = time.AfterFunc(time.Duration(seconds)*time.Second, func() {
		a.TriggerPreviewPopup("")
	})
	a.mu.Unlock()

	a.HideToTray()
}

func (a *App) GetActivePopup() *PopupPayload {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.activePopup == nil {
		return nil
	}
	cp := *a.activePopup
	return &cp
}

func (a *App) DismissPopup(openMiniPill bool) {
	a.mu.Lock()
	a.activePopup = nil
	a.mu.Unlock()

	if openMiniPill {
		a.SetWindowMode("pill")
		return
	}

	a.mu.Lock()
	a.windowMode = "dashboard"
	a.mu.Unlock()

	if a.ctx != nil {
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowHide(a.ctx)
		wailsRuntime.EventsEmit(a.ctx, "areo:mode", "dashboard")
	}
}

func (a *App) SnoozePopup(minutes int) {
	if minutes <= 0 {
		minutes = a.ensureStore().Snapshot().Settings.SnoozeMinutes
	}
	if minutes <= 0 {
		minutes = 5
	}

	a.mu.Lock()
	var payloadCopy PopupPayload
	hasPayload := a.activePopup != nil
	if hasPayload {
		payloadCopy = *a.activePopup
	}
	a.activePopup = nil
	if a.snoozeTimer != nil {
		a.snoozeTimer.Stop()
	}
	if hasPayload {
		payloadCopy.Kind = "snooze"
		payloadCopy.IsPreview = false
		a.snoozeTimer = time.AfterFunc(time.Duration(minutes)*time.Minute, func() {
			payloadCopy.TriggerID = fmt.Sprintf("snooze-%d", time.Now().UnixNano())
			payloadCopy.TriggeredAt = time.Now().Format("15:04")
			a.showGlobalPopup(payloadCopy)
		})
	}
	a.windowMode = "dashboard"
	a.mu.Unlock()

	if a.ctx != nil {
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowHide(a.ctx)
		wailsRuntime.EventsEmit(a.ctx, "areo:mode", "dashboard")
	}
}

// --- Quick Launcher (Standalone Window, Flow Launcher inspired, Ctrl+Space global toggle) ---

func (a *App) getLauncherIndexCount() int {
	if a.launcherBridge != nil {
		return a.launcherBridge.IndexCount()
	}
	a.mu.Lock()
	l := a.launcher
	a.mu.Unlock()
	if l == nil {
		return 0
	}
	return l.IndexCount()
}

func (a *App) handleExternalNavigate(target string) {
	if target == "pill" {
		a.SetWindowMode("pill")
		return
	}
	a.SetWindowMode("dashboard")
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:navigate", target)
	}
}

func (a *App) recordLauncherUsage(id string) {
	if id == "" {
		return
	}
	_, _ = a.ensureStore().Update(func(state *AppState) error {
		if state.LauncherCounts == nil {
			state.LauncherCounts = map[string]int{}
		}
		state.LauncherCounts[id]++
		return nil
	})
}

func (a *App) persistHideLauncherItem(id string) {
	if id == "" {
		return
	}
	_, _ = a.ensureStore().Update(func(state *AppState) error {
		for _, existing := range state.LauncherHiddenIDs {
			if existing == id {
				return nil
			}
		}
		state.LauncherHiddenIDs = append(state.LauncherHiddenIDs, id)
		return nil
	})
}

func (a *App) persistTogglePinLauncherItem(query, id string) {
	nk := strings.ToLower(strings.TrimSpace(query))
	if nk == "" || id == "" {
		return
	}
	_, _ = a.ensureStore().Update(func(state *AppState) error {
		if state.LauncherPinnedByQuery == nil {
			state.LauncherPinnedByQuery = map[string]string{}
		}
		if state.LauncherPinnedByQuery[nk] == id {
			delete(state.LauncherPinnedByQuery, nk)
		} else {
			state.LauncherPinnedByQuery[nk] = id
		}
		return nil
	})
}

func (a *App) RestoreHiddenLauncherItems() (AppState, error) {
	updated, err := a.ensureStore().Update(func(state *AppState) error {
		state.LauncherHiddenIDs = []string{}
		return nil
	})
	if err == nil {
		if a.launcher != nil {
			a.launcher.ClearHidden()
		}
		if a.launcherBridge != nil {
			go a.launcherBridge.ClearHidden()
		}
	}
	return updated, err
}

// ExecuteLauncherAction handles the 4 More-Menu context actions:
// "runas" (以管理员身份运行), "open-folder" (打开文件所在文件夹), "hide" (隐藏), "toggle-pin" (在当前查询中置顶).
func (a *App) ExecuteLauncherAction(actionType string, item LauncherItem, currentQuery string) error {
	switch actionType {
	case "runas":
		if a.isLauncherProcess {
			a.hideStandaloneLauncher()
		}
		target := item.Action
		if resolved := ResolveFileLocationForExplorer(item.Action); resolved != "" {
			target = resolved
		}
		return ShellExecuteRunAs(target)

	case "open-folder":
		if a.isLauncherProcess {
			a.hideStandaloneLauncher()
		}
		target := ResolveFileLocationForExplorer(item.Action)
		if target == "" {
			target = item.Action
		}
		return RevealInExplorer(target)

	case "hide":
		if item.ID == "" {
			return nil
		}
		a.ensureLauncher().HideItem(item.ID)
		if a.isLauncherProcess {
			go a.postToParent("/hide-item", map[string]string{"id": item.ID})
		} else {
			a.persistHideLauncherItem(item.ID)
		}
		return nil

	case "toggle-pin":
		if item.ID == "" || strings.TrimSpace(currentQuery) == "" {
			return nil
		}
		a.ensureLauncher().TogglePinForQuery(currentQuery, item.ID)
		if a.isLauncherProcess {
			go a.postToParent("/toggle-pin", map[string]string{"query": currentQuery, "id": item.ID})
		} else {
			a.persistTogglePinLauncherItem(currentQuery, item.ID)
		}
		return nil
	}
	return nil
}

func (a *App) ToggleLauncher() {
	if a.isLauncherProcess {
		a.toggleStandaloneLauncher()
		return
	}
	if a.launcherBridge != nil {
		a.launcherBridge.Toggle()
	}
}

// TriggerScreenshot launches the native WeChat-style screen capture overlay with OCR & inline AI Translate.
func (a *App) TriggerScreenshot() {
	go StartScreenScreenshotWithCallbacks(
		func(pngBytes []byte, w, h int, mode string) {
			a.handleScreenshotOCR(pngBytes, w, h, mode)
		},
		func(pngBytes []byte, w, h int) ([]OCRLine, string) {
			return a.runInlineScreenshotTranslate(pngBytes, w, h)
		},
	)
}

func (a *App) runInlineScreenshotTranslate(pngBytes []byte, imgW, imgH int) ([]OCRLine, string) {
	ocrRes := RunWindowsOCR(pngBytes, imgW, imgH)
	if ocrRes.Error != "" {
		return nil, ocrRes.Error
	}
	if len(ocrRes.Lines) == 0 {
		return nil, "未检测到可翻译文字"
	}
	settings := a.ensureStore().Snapshot().Settings
	prov, ok := a.findTranslateProvider(settings)
	if !ok || strings.TrimSpace(settings.TranslateModel) == "" {
		return nil, "请先在设置中选择翻译模型"
	}
	targetLang := settings.TranslateTargetLang
	if targetLang == "" {
		targetLang = "简体中文"
	}
	translated, err := TranslateOCRLines(prov, settings.TranslateModel, targetLang, ocrRes.Lines)
	if err != nil {
		return nil, err.Error()
	}
	for i := range ocrRes.Lines {
		if i < len(translated) {
			ocrRes.Lines[i].TranslatedText = translated[i]
		}
	}
	return ocrRes.Lines, ""
}

func (a *App) FetchAllAIModels() []AIModelOption {
	state := a.ensureStore().Snapshot()
	// Inject server-side decrypted DeepSeek account token strictly in Go memory
	for i := range state.Settings.AIProviders {
		if tok := a.ensureStore().GetProviderAccountToken(state.Settings.AIProviders[i].ID); tok != "" {
			state.Settings.AIProviders[i].AccountToken = tok
			state.Settings.AIProviders[i].AccountLoggedIn = true
		}
	}
	return FetchAllAIModels(state.Settings.AIProviders)
}

func (a *App) StartDeepSeekLogin() error {
	if a.deepseekOAuth == nil {
		a.deepseekOAuth = &DeepSeekOAuthManager{}
	}
	return a.deepseekOAuth.StartLogin(
		"",
		func(ev DeepSeekAuthEvent) {
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "areo:deepseek-auth", ev)
			}
		},
		func(token string, label string) {
			updated, err := a.ensureStore().Update(func(state *AppState) error {
				state.Settings.AIProviders = mergeDefaultAIProviders(state.Settings.AIProviders)
				for i := range state.Settings.AIProviders {
					if state.Settings.AIProviders[i].ID == "deepseek" {
						state.Settings.AIProviders[i].AccountToken = token
						state.Settings.AIProviders[i].AccountLoggedIn = true
						state.Settings.AIProviders[i].AccountLabel = label
						break
					}
				}
				return nil
			})
			if err == nil && a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
			}
		},
	)
}

func (a *App) CancelDeepSeekLogin() {
	if a.deepseekOAuth != nil {
		a.deepseekOAuth.Cancel()
	}
}

func (a *App) LogoutDeepSeek() (AppState, error) {
	if a.deepseekOAuth != nil {
		a.deepseekOAuth.Cancel()
	}
	oldToken := a.ensureStore().GetProviderAccountToken("deepseek")
	updated, err := a.ensureStore().Update(func(state *AppState) error {
		for i := range state.Settings.AIProviders {
			if state.Settings.AIProviders[i].ID == "deepseek" {
				state.Settings.AIProviders[i].AccountToken = ""
				state.Settings.AIProviders[i].AccountLoggedIn = false
				state.Settings.AIProviders[i].AccountLabel = ""
				break
			}
		}
		return nil
	})
	if oldToken != "" {
		RevokeDeepSeekToken(oldToken)
	}
	if err == nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:state-updated", updated)
	}
	return updated, err
}

func (a *App) findTranslateProvider(settings AppSettings) (AIProvider, bool) {
	for _, p := range settings.AIProviders {
		if p.ID == settings.TranslateProviderID {
			p.AccountToken = a.ensureStore().GetProviderAccountToken(p.ID)
			p.AccountLoggedIn = p.AccountToken != ""
			return p, true
		}
	}
	return AIProvider{}, false
}

func (a *App) handleScreenshotOCR(pngBytes []byte, imgW, imgH int, mode string) {
	if len(pngBytes) == 0 {
		return
	}
	if mode != "translate" {
		mode = "ocr"
	}
	settings := a.ensureStore().Snapshot().Settings
	targetLang := settings.TranslateTargetLang
	if targetLang == "" {
		targetLang = "简体中文"
	}

	preview := &OCRResult{
		ImageDataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
		ImageWidth:   imgW,
		ImageHeight:  imgH,
		Lines:        []OCRLine{},
		Loading:      true,
		Translating:  mode == "translate",
		Mode:         mode,
		TargetLang:   targetLang,
	}

	a.mu.Lock()
	a.activeOCR = preview
	a.activeOCRPNG = pngBytes
	a.windowMode = "ocr"
	a.mu.Unlock()

	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:ocr-result", *preview)
		wailsRuntime.EventsEmit(a.ctx, "areo:mode", "ocr")
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowSetMinSize(a.ctx, 760, 480)
		wailsRuntime.WindowShow(a.ctx)
		wailsRuntime.WindowUnminimise(a.ctx)
		tx, ty, tw, th := a.centeredWindowRect(1020, 640)
		go func() {
			time.Sleep(35 * time.Millisecond)
			AnimateWindowRect(appWindowTitle, tx, ty, tw, th, false, 0)
			BringWindowToFront(appWindowTitle, false)
		}()
	}

	// Run offline native Windows OCR asynchronously and optionally pipe to AI translation
	go func() {
		res := RunWindowsOCR(pngBytes, imgW, imgH)
		res.Loading = false
		res.Mode = mode
		res.TargetLang = targetLang
		if mode == "translate" && res.Error == "" && len(res.Lines) > 0 {
			res.Translating = true
		}
		a.mu.Lock()
		a.activeOCR = &res
		a.mu.Unlock()
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "areo:ocr-result", res)
		}

		if mode == "translate" && res.Error == "" && len(res.Lines) > 0 {
			a.runTranslationOnActiveOCR(targetLang)
		}
	}()
}

func (a *App) runTranslationOnActiveOCR(targetLang string) OCRResult {
	a.mu.Lock()
	if a.activeOCR == nil {
		a.mu.Unlock()
		return OCRResult{}
	}
	cur := *a.activeOCR
	cur.Lines = append([]OCRLine(nil), a.activeOCR.Lines...)
	a.mu.Unlock()

	settings := a.ensureStore().Snapshot().Settings
	if targetLang == "" {
		targetLang = settings.TranslateTargetLang
	}
	if targetLang == "" {
		targetLang = "简体中文"
	}

	cur.Mode = "translate"
	cur.TargetLang = targetLang
	cur.Translating = true
	cur.TranslateError = ""
	a.mu.Lock()
	a.activeOCR = &cur
	a.mu.Unlock()
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:ocr-result", cur)
	}

	prov, ok := a.findTranslateProvider(settings)
	if !ok || strings.TrimSpace(settings.TranslateModel) == "" {
		cur.Translating = false
		cur.TranslateError = "请先在「屏幕截图」设置中选择翻译模型"
		a.mu.Lock()
		a.activeOCR = &cur
		a.mu.Unlock()
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "areo:ocr-result", cur)
		}
		return cur
	}

	translated, err := TranslateOCRLines(prov, settings.TranslateModel, targetLang, cur.Lines)
	cur.Translating = false
	if err != nil {
		cur.TranslateError = err.Error()
	} else {
		var joined []string
		for i := range cur.Lines {
			if i < len(translated) {
				cur.Lines[i].TranslatedText = translated[i]
				if strings.TrimSpace(translated[i]) != "" {
					joined = append(joined, translated[i])
				}
			}
		}
		cur.TranslatedFull = strings.Join(joined, "\n")
	}

	a.mu.Lock()
	a.activeOCR = &cur
	a.mu.Unlock()
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:ocr-result", cur)
	}
	return cur
}

func (a *App) TranslateCurrentOCR(targetLang string) OCRResult {
	return a.runTranslationOnActiveOCR(targetLang)
}

func decodePNGDataURI(dataURI string) []byte {
	idx := strings.Index(dataURI, ",")
	if idx < 0 {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(dataURI[idx+1:])
	if err != nil {
		return nil
	}
	return b
}

func (a *App) CopyDataURIImage(dataURI string) bool {
	return copyPNGBytesToClipboard(decodePNGDataURI(dataURI))
}

func (a *App) SaveDataURIImage(dataURI string) bool {
	return savePNGBytesWithDialog(decodePNGDataURI(dataURI))
}

func (a *App) GetActiveOCR() *OCRResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.activeOCR == nil {
		return nil
	}
	cp := *a.activeOCR
	return &cp
}

func (a *App) CloseOCRView() {
	a.mu.Lock()
	a.activeOCR = nil
	a.activeOCRPNG = nil
	a.mu.Unlock()
	a.SetWindowMode("dashboard")
}

func (a *App) CopyTextToClipboard(text string) bool {
	if setWindowsClipboardText(text) {
		return true
	}
	if a.ctx != nil {
		return wailsRuntime.ClipboardSetText(a.ctx, text) == nil
	}
	return false
}

func (a *App) CopyOCRImage() bool {
	a.mu.Lock()
	pngBytes := a.activeOCRPNG
	a.mu.Unlock()
	return copyPNGBytesToClipboard(pngBytes)
}

func (a *App) SaveOCRImage() bool {
	a.mu.Lock()
	pngBytes := a.activeOCRPNG
	a.mu.Unlock()
	return savePNGBytesWithDialog(pngBytes)
}

func (a *App) OpenLauncher() {
	if a.isLauncherProcess {
		a.showStandaloneLauncher()
		return
	}
	if a.launcherBridge != nil {
		a.launcherBridge.Open()
	}
}

func (a *App) CloseLauncher() {
	if a.isLauncherProcess {
		a.hideStandaloneLauncher()
		return
	}
}

func (a *App) SearchLauncher(query string) []LauncherItem {
	a.mu.Lock()
	limit := a.launcherConfig.MaxResults
	a.mu.Unlock()
	if limit < 3 || limit > 10 {
		limit = a.ensureStore().Snapshot().Settings.LauncherMaxResults
	}
	if limit < 3 || limit > 10 {
		limit = 7
	}
	return a.ensureLauncher().Search(query, limit)
}

func (a *App) RebuildLauncherIndex() int {
	if a.isLauncherProcess {
		return a.ensureLauncher().RebuildIndex()
	}
	if a.launcherBridge != nil {
		return a.launcherBridge.RebuildIndex()
	}
	return a.ensureLauncher().RebuildIndex()
}

func (a *App) ExecuteLauncherItem(item LauncherItem) error {
	// Hide standalone Launcher window immediately (0ms) so target app comes right into focus
	if a.isLauncherProcess {
		a.hideStandaloneLauncher()
	}

	eng := a.ensureLauncher()
	if item.ID != "" && item.Kind != "calc" && item.Kind != "colorpreview" && item.Kind != "colorvalue" && !strings.HasPrefix(item.ID, "web:fallback:") {
		eng.RecordLaunch(item.ID)
		if a.isLauncherProcess {
			go a.postToParent("/record-launch", map[string]string{"id": item.ID})
		} else {
			a.recordLauncherUsage(item.ID)
		}
	}

	// Built-in WeChat-style Screenshot Tool (auto window detect + drag magnifier + OCR)
	if item.Action == "tool:screenshot" {
		go func() {
			// Wait briefly so the hidden Launcher window is 100% gone before capturing the screen
			time.Sleep(45 * time.Millisecond)
			if a.isLauncherProcess {
				a.postToParent("/trigger-screenshot", map[string]string{})
			} else {
				a.TriggerScreenshot()
			}
		}()
		return nil
	}

	// Built-in Color Eyedropper Tool (screen pixel magnifier + pipette cursor)
	if item.Action == "tool:colorpicker" {
		go func() {
			// Wait briefly so the hidden Launcher window is 100% gone before capturing screen pixels
			time.Sleep(45 * time.Millisecond)
			StartScreenColorPicker()
		}()
		return nil
	}

	// Built-in Areo DeskTop navigation commands
	if strings.HasPrefix(item.Action, "areo:") {
		target := strings.TrimPrefix(item.Action, "areo:")
		if a.isLauncherProcess {
			go a.postToParent("/navigate", map[string]string{"target": target})
		} else {
			a.handleExternalNavigate(target)
		}
		return nil
	}

	// Quick color viewer copy-to-clipboard action
	if strings.HasPrefix(item.Action, "copy:") {
		val := strings.TrimPrefix(item.Action, "copy:")
		if !setWindowsClipboardText(val) && a.ctx != nil {
			_ = wailsRuntime.ClipboardSetText(a.ctx, val)
		}
		return nil
	}

	// Calculator copy-to-clipboard action
	if strings.HasPrefix(item.Action, "calc:") {
		val := strings.TrimPrefix(item.Action, "calc:")
		if a.ctx != nil {
			_ = wailsRuntime.ClipboardSetText(a.ctx, val)
		}
		return nil
	}

	return ShellExecuteOpen(item.Action)
}

func (a *App) SetPillHover(hovered bool) {
	a.mu.Lock()
	if a.windowMode != "pill" {
		a.mu.Unlock()
		return
	}
	if hovered {
		a.pillLastHover = time.Now()
		needExpand := a.pillCollapsed
		dock := a.pillDock
		anchorY := a.pillAnchorY
		if needExpand {
			a.pillCollapsed = false
			a.emitPillStateLocked()
		}
		a.mu.Unlock()
		if needExpand {
			tx, ty, tw, th := a.computePillTargetRect(dock, false, anchorY)
			go AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 190*time.Millisecond)
		}
		return
	}
	a.mu.Unlock()
}

func (a *App) SnapPillTo(dock string) {
	switch dock {
	case "top-center", "top-left", "top-right", "left", "right":
	default:
		dock = "top-center"
	}
	a.mu.Lock()
	a.pillDock = dock
	a.pillCollapsed = false
	a.pillLastHover = time.Now()
	anchorY := a.pillAnchorY
	isPill := a.windowMode == "pill"
	a.emitPillStateLocked()
	a.mu.Unlock()

	if isPill {
		tx, ty, tw, th := a.computePillTargetRect(dock, false, anchorY)
		go AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 220*time.Millisecond)
	}
}

func (a *App) SetWindowMode(mode string) {
	if mode != "dashboard" && mode != "pill" && mode != "popup" {
		mode = "dashboard"
	}

	CancelWindowAnimation()
	wasVisible := IsWindowVisibleByTitle(appWindowTitle)

	a.mu.Lock()
	a.windowMode = mode
	if mode != "popup" {
		a.activePopup = nil
	}
	if mode == "pill" {
		a.pillCollapsed = false
		a.pillLastHover = time.Now()
		a.emitPillStateLocked()
	}
	dock := a.pillDock
	anchorY := a.pillAnchorY
	a.mu.Unlock()

	if a.ctx == nil {
		return
	}

	wailsRuntime.EventsEmit(a.ctx, "areo:mode", mode)

	switch mode {
	case "pill":
		wailsRuntime.WindowSetMinSize(a.ctx, 24, 24)
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, true)
		tx, ty, tw, th := a.computePillTargetRect(dock, false, anchorY)
		if wasVisible {
			wailsRuntime.WindowUnminimise(a.ctx)
			go func() {
				AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 165*time.Millisecond)
				BringWindowToFront(appWindowTitle, true)
			}()
		} else {
			wailsRuntime.WindowShow(a.ctx)
			wailsRuntime.WindowUnminimise(a.ctx)
			go func() {
				time.Sleep(40 * time.Millisecond)
				AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 0)
				BringWindowToFront(appWindowTitle, true)
			}()
		}
	case "popup":
		wailsRuntime.WindowSetMinSize(a.ctx, 24, 24)
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, true)
		tx, ty, tw, th := a.centeredWindowRect(540, 440)
		if wasVisible {
			wailsRuntime.WindowUnminimise(a.ctx)
			go func() {
				AnimateWindowRect(appWindowTitle, tx, ty, tw, th, true, 175*time.Millisecond)
				BringWindowToFront(appWindowTitle, true)
			}()
		} else {
			wailsRuntime.WindowShow(a.ctx)
			wailsRuntime.WindowUnminimise(a.ctx)
			wailsRuntime.WindowSetSize(a.ctx, 540, 440)
			wailsRuntime.WindowCenter(a.ctx)
			go func() {
				time.Sleep(60 * time.Millisecond)
				BringWindowToFront(appWindowTitle, true)
			}()
		}
	default:
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowSetMinSize(a.ctx, 960, 640)
		tx, ty, tw, th := a.centeredWindowRect(1120, 720)
		if wasVisible {
			wailsRuntime.WindowUnminimise(a.ctx)
			go func() {
				AnimateWindowRect(appWindowTitle, tx, ty, tw, th, false, 175*time.Millisecond)
				BringWindowToFront(appWindowTitle, false)
			}()
		} else {
			wailsRuntime.WindowShow(a.ctx)
			wailsRuntime.WindowUnminimise(a.ctx)
			wailsRuntime.WindowSetSize(a.ctx, 1120, 720)
			wailsRuntime.WindowCenter(a.ctx)
			go func() {
				time.Sleep(60 * time.Millisecond)
				BringWindowToFront(appWindowTitle, false)
			}()
		}
	}
}

func (a *App) HideToTray() {
	if a.ctx != nil {
		wailsRuntime.WindowSetAlwaysOnTop(a.ctx, false)
		wailsRuntime.WindowHide(a.ctx)
	}
}

func (a *App) MinimizeWindow() {
	if a.ctx != nil {
		wailsRuntime.WindowMinimise(a.ctx)
	}
}

func (a *App) GetUpdateStatus() UpdateStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.updateStatus.CurrentVersion == "" {
		a.updateStatus.CurrentVersion = appVersion
		a.updateStatus.State = "idle"
	}
	return a.updateStatus
}

func (a *App) setUpdateStatus(st UpdateStatus) {
	a.mu.Lock()
	a.updateStatus = st
	a.mu.Unlock()
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "areo:update-status", st)
	}
}

func (a *App) CheckForUpdate() UpdateStatus {
	a.setUpdateStatus(UpdateStatus{State: "checking", CurrentVersion: appVersion})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, _ := checkLatestGitHubRelease(ctx)
	a.setUpdateStatus(st)
	return st
}

func (a *App) DownloadAndInstallUpdate() error {
	a.mu.Lock()
	if a.updatingNow {
		a.mu.Unlock()
		return nil
	}
	cur := a.updateStatus
	a.updatingNow = true
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.updatingNow = false
			a.mu.Unlock()
		}()

		if cur.State != "available" || cur.AssetURL == "" {
			checked := a.CheckForUpdate()
			if checked.State != "available" {
				return
			}
			cur = checked
		}

		cur.State = "downloading"
		cur.Progress = 0
		cur.Error = ""
		a.setUpdateStatus(cur)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		localPath, verifiedHash, err := downloadAndVerifyAsset(ctx, cur, func(pct int) {
			cur.State = "downloading"
			cur.Progress = pct
			a.setUpdateStatus(cur)
		})
		if err != nil {
			cur.State = "error"
			cur.Error = err.Error()
			a.setUpdateStatus(cur)
			return
		}

		cur.State = "installing"
		cur.Progress = 100
		cur.VerifiedSHA256 = verifiedHash
		a.setUpdateStatus(cur)

		if err := applyVerifiedUpdate(localPath); err != nil {
			cur.State = "error"
			cur.Error = fmt.Sprintf("启动更新失败: %v", err)
			a.setUpdateStatus(cur)
			return
		}

		time.Sleep(400 * time.Millisecond)
		a.QuitApp()
	}()
	return nil
}

func (a *App) QuitApp() {
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()

	if a.launcherBridge != nil {
		a.launcherBridge.Stop()
	}
	if a.tray != nil {
		a.tray.Stop()
	}
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}
