//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type WinRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func (r WinRect) Width() int {
	return int(r.Right - r.Left)
}

func (r WinRect) Height() int {
	return int(r.Bottom - r.Top)
}

func getExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func linuxAutostartPath() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return ""
	}
	return filepath.Join(cfgDir, "autostart", "areo-desktop.desktop")
}

func IsAutoStartEnabled() bool {
	p := linuxAutostartPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func SetAutoStart(enabled bool) error {
	p := linuxAutostartPath()
	if p == "" {
		return nil
	}
	if !enabled {
		err := os.Remove(p)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	exe := getExecutablePath()
	entry := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Areo DeskTop
Comment=Windows & Linux Desktop Productivity Suite
Exec="%s" --autostart
Terminal=false
X-GNOME-Autostart-enabled=true
`, exe)
	return os.WriteFile(p, []byte(entry), 0o644)
}

func findAppWindow(_ string) uintptr { return 0 }

func ApplyWindows11RoundedCorners(_ string) {}

func GetWindowRectByTitle(_ string) (WinRect, bool) { return WinRect{}, false }

func IsWindowVisibleByTitle(_ string) bool { return true }

func GetWorkAreaForWindow(_ string) (WinRect, bool) { return WinRect{}, false }

func GetWorkAreaForCursor(_ string) (WinRect, bool) { return WinRect{}, false }

func GetWindowScaleFactor(_ string) float64 { return 1.0 }

func GetCursorPoint() (int, int, bool) { return 0, 0, false }

func IsLeftMouseDown() bool { return false }

func CancelWindowAnimation() {}

func AnimateWindowRect(_ string, _, _, _, _ int, _ bool, _ time.Duration) {}

func BringWindowToFront(_ string, _ bool) {}

func IsAppForeground(_ string) bool { return true }

func HideWindowByTitle(_ string) {}

func PositionWindowHidden(_ string, _, _, _, _ int) {}

func ShowAndFocusWindow(_ string) {}

func EnsureWindowTopmost(_ string) {}

func ApplyToolWindowStyle(_ string) {}

func WatchParentProcessExit(parentPID int, onExit func()) {
	if parentPID <= 0 || onExit == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			if os.Getppid() != parentPID {
				onExit()
				return
			}
		}
	}()
}

func ShellExecuteOpen(target string) error {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return nil
	}
	return exec.Command("xdg-open", trimmed).Start()
}

func ShellExecuteRunAs(target string) error {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return nil
	}
	if _, err := exec.LookPath("pkexec"); err == nil {
		return exec.Command("pkexec", trimmed).Start()
	}
	return ShellExecuteOpen(trimmed)
}

func RevealInExplorer(filePath string) error {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return nil
	}
	dir := trimmed
	if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
		dir = filepath.Dir(trimmed)
	}
	return exec.Command("xdg-open", dir).Start()
}

func ExtractFileIconDataURI(_ string) string { return "" }

func ResolveFileLocationForExplorer(actionPath string) string { return actionPath }

func StartScreenColorPicker() {}

func StartScreenScreenshot() {}

func StartScreenScreenshotWithCallbacks(_ func([]byte, int, int, string), _ func([]byte, int, int) ([]OCRLine, string)) {
}

func RunWindowsOCR(_ []byte, imgW, imgH int) OCRResult {
	return OCRResult{ImageWidth: imgW, ImageHeight: imgH, Error: "当前平台暂不支持本地 OCR"}
}

func copyPNGBytesToClipboard(_ []byte) bool { return false }

func savePNGBytesWithDialog(_ []byte) bool { return false }

func encryptLocalSecret(plain string) string { return plain }

func decryptLocalSecret(stored string) string { return stored }

func setWindowsClipboardText(_ string) bool { return false }

type TrayCallbacks struct {
	OnOpenDashboard     func()
	OnOpenPill          func()
	OnToggleLauncher    func()
	OnTriggerScreenshot func()
	OnPreviewPopup      func()
	OnQuit              func()
}

type TrayManager struct{}

func StartTray(_ TrayCallbacks, _ bool, _ string, _ bool, _ string) *TrayManager {
	return &TrayManager{}
}

func (t *TrayManager) UpdateHotkey(_ bool, _ string) {}

func (t *TrayManager) IsHotkeyRegistered() bool { return false }

func (t *TrayManager) UpdateScreenshotHotkey(_ bool, _ string) {}

func (t *TrayManager) IsScreenshotHotkeyRegistered() bool { return false }

func (t *TrayManager) Stop() {}
