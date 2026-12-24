//go:build windows

package main

import (
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procFindWindowW              = user32.NewProc("FindWindowW")
	procGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procMonitorFromPoint         = user32.NewProc("MonitorFromPoint")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procSetActiveWindow          = user32.NewProc("SetActiveWindow")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procWaitForSingleObject      = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procSendMessageW             = user32.NewProc("SendMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW            = shell32.NewProc("ShellExecuteW")
	procRegisterHotKey           = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey         = user32.NewProc("UnregisterHotKey")
	procDwmSetWindowAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	swHide    = 0
	swRestore = 9
	swShow    = 5

	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	swpHideWindow   = 0x0080

	gwlExStyle     = ^uintptr(19) // -20 (GWL_EXSTYLE)
	wsExToolWindow = 0x00000080
	wsExAppWindow  = 0x00040000

	processSynchronize = 0x00100000
	waitInfinite       = 0xFFFFFFFF

	monitorDefaultToNearest = 2
	vkLButton               = 0x01

	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1
	wmUpdateHotkey  = wmApp + 2
	wmHotKey        = 0x0312
	wmCommand       = 0x0111
	wmDestroy       = 0x0002
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmNull          = 0x0000

	hotkeyLauncherID   = 2001
	hotkeyScreenshotID = 2002
	modAlt             = 0x0001
	modControl       = 0x0002
	modShift         = 0x0004
	modWin           = 0x0008
	modNoRepeat      = 0x4000
	vkSpace          = 0x20

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	menuOpenDashboard = 1001
	menuOpenPill      = 1002
	menuOpenLauncher  = 1005
	menuScreenshot    = 1006
	menuPreviewPopup  = 1003
	menuQuitApp       = 1004
)

type point struct {
	X int32
	Y int32
}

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

type monitorInfo struct {
	CbSize    uint32
	RcMonitor WinRect
	RcWork    WinRect
	DwFlags   uint32
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

var animGeneration atomic.Uint64

func findAppWindow(title string) uintptr {
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
	return hwnd
}

// ApplyWindows11RoundedCorners is intentionally a no-op when using a fully transparent
// frameless window so CSS controls the large Apple-style rounded corners cleanly.
func ApplyWindows11RoundedCorners(_ string) {}

func GetWindowRectByTitle(title string) (WinRect, bool) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return WinRect{}, false
	}
	var r WinRect
	ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func IsWindowVisibleByTitle(title string) bool {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return false
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	return vis != 0
}

func GetWorkAreaForWindow(title string) (WinRect, bool) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return WinRect{}, false
	}
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, uintptr(monitorDefaultToNearest))
	if hMon == 0 {
		return WinRect{}, false
	}
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	return mi.RcWork, ok != 0
}

// GetWindowScaleFactor returns the DPI scale ratio (e.g. 1.0, 1.25, 1.5, 2.0) for the app window.
func GetWindowScaleFactor(title string) float64 {
	hwnd := findAppWindow(title)
	if hwnd == 0 || procGetDpiForWindow.Find() != nil {
		return 1.0
	}
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi < 96 {
		return 1.0
	}
	return float64(dpi) / 96.0
}

func GetCursorPoint() (int, int, bool) {
	var pt point
	ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return int(pt.X), int(pt.Y), ok != 0
}

func IsLeftMouseDown() bool {
	state, _, _ := procGetAsyncKeyState.Call(uintptr(vkLButton))
	return (state & 0x8000) != 0
}

// CancelWindowAnimation cancels any in-flight smooth window interpolation.
func CancelWindowAnimation() {
	animGeneration.Add(1)
}

// AnimateWindowRect smoothly interpolates the native Win32 window rectangle using
// cubic ease-out at ~60fps for Apple-like morphing transitions and magnetic docking.
func AnimateWindowRect(title string, targetX, targetY, targetW, targetH int, topmost bool, duration time.Duration) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}

	gen := animGeneration.Add(1)
	startRect, ok := GetWindowRectByTitle(title)
	zOrder := hwndNoTopmost
	if topmost {
		zOrder = hwndTopmost
	}

	if !ok || duration <= 0 || !IsWindowVisibleByTitle(title) {
		_, _, _ = procSetWindowPos.Call(
			hwnd,
			zOrder,
			uintptr(targetX),
			uintptr(targetY),
			uintptr(targetW),
			uintptr(targetH),
			swpShowWindow|swpNoActivate,
		)
		return
	}

	sx := float64(startRect.Left)
	sy := float64(startRect.Top)
	sw := float64(startRect.Width())
	sh := float64(startRect.Height())

	tx := float64(targetX)
	ty := float64(targetY)
	tw := float64(targetW)
	th := float64(targetH)

	if math.Abs(sx-tx) < 1 && math.Abs(sy-ty) < 1 && math.Abs(sw-tw) < 1 && math.Abs(sh-th) < 1 {
		_, _, _ = procSetWindowPos.Call(hwnd, zOrder, uintptr(targetX), uintptr(targetY), uintptr(targetW), uintptr(targetH), swpNoActivate)
		return
	}

	startTime := time.Now()
	frameTicker := time.NewTicker(16 * time.Millisecond)
	defer frameTicker.Stop()

	for {
		if animGeneration.Load() != gen {
			return
		}
		elapsed := time.Since(startTime)
		t := float64(elapsed) / float64(duration)
		if t >= 1.0 {
			_, _, _ = procSetWindowPos.Call(
				hwnd,
				zOrder,
				uintptr(targetX),
				uintptr(targetY),
				uintptr(targetW),
				uintptr(targetH),
				swpShowWindow|swpNoActivate,
			)
			return
		}
		// Cubic ease-out: 1 - (1 - t)^3
		ease := 1.0 - math.Pow(1.0-t, 3)
		cx := int(math.Round(sx + (tx-sx)*ease))
		cy := int(math.Round(sy + (ty-sy)*ease))
		cw := int(math.Round(sw + (tw-sw)*ease))
		ch := int(math.Round(sh + (th-sh)*ease))

		_, _, _ = procSetWindowPos.Call(
			hwnd,
			zOrder,
			uintptr(cx),
			uintptr(cy),
			uintptr(cw),
			uintptr(ch),
			swpNoActivate,
		)
		<-frameTicker.C
	}
}

// BringWindowToFront forces the Areo DeskTop window above all other windows for global alerts.
func BringWindowToFront(title string, topmost bool) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}

	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
	}

	_, _, _ = procAllowSetForegroundWindow.Call(^uintptr(0))

	if topmost {
		_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
	} else {
		_, _, _ = procSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
	}

	fgHwnd, _, _ := procGetForegroundWindow.Call()
	curThread, _, _ := procGetCurrentThreadId.Call()
	winThread, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	var fgThread uintptr
	if fgHwnd != 0 {
		fgThread, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
	}

	if fgThread != 0 && fgThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, fgThread, 1)
	}
	if winThread != 0 && winThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, winThread, 1)
	}

	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetActiveWindow.Call(hwnd)

	if winThread != 0 && winThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, winThread, 0)
	}
	if fgThread != 0 && fgThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, fgThread, 0)
	}
}

// ShellExecuteOpen opens any Windows shortcut (.lnk), executable, URL, or system URI cleanly.
func ShellExecuteOpen(target string) error {
	return shellExecuteWithVerb("open", target, "")
}

// ShellExecuteRunAs launches an executable or shortcut with elevated Administrator privileges (UAC).
func ShellExecuteRunAs(target string) error {
	return shellExecuteWithVerb("runas", target, "")
}

// RevealInExplorer opens Windows File Explorer and selects the target file or folder.
func RevealInExplorer(filePath string) error {
	if filePath == "" {
		return nil
	}
	params := `/select,"` + filePath + `"`
	return shellExecuteWithVerb("open", "explorer.exe", params)
}

func shellExecuteWithVerb(verbStr, fileStr, paramsStr string) error {
	verb, err := syscall.UTF16PtrFromString(verbStr)
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(fileStr)
	if err != nil {
		return err
	}
	var paramsPtr uintptr
	if paramsStr != "" {
		p, err := syscall.UTF16PtrFromString(paramsStr)
		if err != nil {
			return err
		}
		paramsPtr = uintptr(unsafe.Pointer(p))
	}
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		paramsPtr,
		0,
		swShow,
	)
	if ret <= 32 {
		return callErr
	}
	return nil
}

// IsAppForeground returns true if the Areo DeskTop window currently owns Windows foreground focus.
func IsAppForeground(title string) bool {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return false
	}
	fg, _, _ := procGetForegroundWindow.Call()
	return fg == hwnd
}

// HideWindowByTitle hides a native Win32 window immediately without disturbing other windows.
func HideWindowByTitle(title string) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(hwnd, swHide)
}

// PositionWindowHidden moves and sizes a hidden window invisibly so it appears in place on reveal.
func PositionWindowHidden(title string, x, y, w, h int) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		hwndTopmost,
		uintptr(x),
		uintptr(y),
		uintptr(w),
		uintptr(h),
		swpNoActivate,
	)
}

// EnsureWindowTopmost re-asserts HWND_TOPMOST without stealing focus so Quick Launcher stays strictly on top.
func EnsureWindowTopmost(title string) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}
	_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

// ShowAndFocusWindow reveals a topmost window in a single atomic Win32 step and grants keyboard focus.
func ShowAndFocusWindow(title string) {
	hwnd := findAppWindow(title)
	if hwnd == 0 {
		return
	}
	_, _, _ = procAllowSetForegroundWindow.Call(^uintptr(0))
	_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)

	fgHwnd, _, _ := procGetForegroundWindow.Call()
	curThread, _, _ := procGetCurrentThreadId.Call()
	winThread, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	var fgThread uintptr
	if fgHwnd != 0 {
		fgThread, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
	}

	if fgThread != 0 && fgThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, fgThread, 1)
	}
	if winThread != 0 && winThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, winThread, 1)
	}

	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetActiveWindow.Call(hwnd)
	_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)

	if winThread != 0 && winThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, winThread, 0)
	}
	if fgThread != 0 && fgThread != curThread {
		_, _, _ = procAttachThreadInput.Call(curThread, fgThread, 0)
	}
}

// ApplyToolWindowStyle marks the standalone Launcher window as WS_EX_TOOLWINDOW so it stays off
// the Windows Taskbar and Alt+Tab switcher, just like Spotlight / Flow Launcher.
func ApplyToolWindowStyle(title string) {
	hwnd := findAppWindow(title)
	if hwnd == 0 || procGetWindowLongPtrW.Find() != nil || procSetWindowLongPtrW.Find() != nil {
		return
	}
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	newStyle := (exStyle | wsExToolWindow) &^ wsExAppWindow
	if newStyle != exStyle {
		_, _, _ = procSetWindowLongPtrW.Call(hwnd, gwlExStyle, newStyle)
		_, _, _ = procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	}
}

// GetWorkAreaForCursor returns the monitor work area containing the mouse cursor so the
// standalone Launcher pops up on whichever display the user is actively working on.
func GetWorkAreaForCursor(fallbackTitle string) (WinRect, bool) {
	cx, cy, ok := GetCursorPoint()
	if ok && procMonitorFromPoint.Find() == nil {
		packedPt := uintptr(uint32(int32(cx))) | (uintptr(uint32(int32(cy))) << 32)
		hMon, _, _ := procMonitorFromPoint.Call(packedPt, uintptr(monitorDefaultToNearest))
		if hMon != 0 {
			var mi monitorInfo
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			if res, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); res != 0 {
				return mi.RcWork, true
			}
		}
	}
	return GetWorkAreaForWindow(fallbackTitle)
}

// WatchParentProcessExit blocks in a background goroutine until parentPID exits, then invokes onExit.
func WatchParentProcessExit(parentPID int, onExit func()) {
	if parentPID <= 0 || onExit == nil {
		return
	}
	go func() {
		hProc, _, _ := procOpenProcess.Call(processSynchronize, 0, uintptr(parentPID))
		if hProc == 0 {
			onExit()
			return
		}
		defer procCloseHandle.Call(hProc)
		_, _, _ = procWaitForSingleObject.Call(hProc, waitInfinite)
		onExit()
	}()
}

type TrayCallbacks struct {
	OnOpenDashboard     func()
	OnOpenPill          func()
	OnToggleLauncher    func()
	OnTriggerScreenshot func()
	OnPreviewPopup      func()
	OnQuit              func()
}

type TrayManager struct {
	hwnd                 uintptr
	callbacks            TrayCallbacks
	hotkeyEnabled        atomic.Bool
	hotkeyRegistered     atomic.Bool
	hotkeyMods           atomic.Uint32
	hotkeyVK             atomic.Uint32
	hotkeySpec           atomic.Value
	screenshotEnabled    atomic.Bool
	screenshotRegistered atomic.Bool
	screenshotMods       atomic.Uint32
	screenshotVK         atomic.Uint32
	screenshotSpec       atomic.Value
}

var activeTrayManager *TrayManager

// parseLauncherHotkey parses both presets ("Ctrl+Space", "Alt+Space", "Ctrl+Shift+Space")
// and custom user hotkeys (e.g. "Alt+Q", "Ctrl+K", "Ctrl+Alt+Space", "Win+Shift+F").
func parseLauncherHotkey(spec string) (uint32, uint32) {
	parts := strings.Split(strings.TrimSpace(spec), "+")
	var mods uint32
	var vk uint32

	for _, raw := range parts {
		token := strings.TrimSpace(raw)
		if token == "" {
			continue
		}
		upper := strings.ToUpper(token)
		switch upper {
		case "CTRL", "CONTROL":
			mods |= modControl
		case "ALT", "OPTION":
			mods |= modAlt
		case "SHIFT":
			mods |= modShift
		case "WIN", "META", "SUPER", "CMD":
			mods |= modWin
		case "SPACE":
			vk = vkSpace
		case "TAB":
			vk = 0x09
		case "ENTER", "RETURN":
			vk = 0x0D
		case "BACKSPACE":
			vk = 0x08
		case "PRINTSCREEN", "PRTSC", "SNAPSHOT":
			vk = 0x2C
		case "`", "BACKQUOTE", "TILDE":
			vk = 0xC0
		case "-":
			vk = 0xBD
		case "=":
			vk = 0xBB
		case "[":
			vk = 0xDB
		case "]":
			vk = 0xDD
		case `\`:
			vk = 0xDC
		case ";":
			vk = 0xBA
		case "'":
			vk = 0xDE
		case ",":
			vk = 0xBC
		case ".":
			vk = 0xBE
		case "/":
			vk = 0xBF
		default:
			if len(upper) == 1 {
				ch := upper[0]
				if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
					vk = uint32(ch)
				}
			} else if strings.HasPrefix(upper, "F") && len(upper) <= 3 {
				num := 0
				valid := true
				for i := 1; i < len(upper); i++ {
					if upper[i] < '0' || upper[i] > '9' {
						valid = false
						break
					}
					num = num*10 + int(upper[i]-'0')
				}
				if valid && num >= 1 && num <= 12 {
					vk = uint32(0x70 + num - 1)
				}
			}
		}
	}

	// Allow standalone F1..F12 and PrintScreen as well as any modifier+key combo
	isStandaloneAllowed := (vk >= 0x70 && vk <= 0x7B) || vk == 0x2C
	if vk == 0 || (mods == 0 && !isStandaloneAllowed) {
		return modControl | modNoRepeat, vkSpace
	}
	return mods | modNoRepeat, vk
}

func (t *TrayManager) applyHotkeyOnThread(hwnd uintptr) {
	_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyLauncherID)
	t.hotkeyRegistered.Store(false)
	if t.hotkeyEnabled.Load() {
		mods := t.hotkeyMods.Load()
		vk := t.hotkeyVK.Load()
		if vk == 0 {
			mods, vk = parseLauncherHotkey("Ctrl+Space")
		}
		ok, _, _ := procRegisterHotKey.Call(hwnd, hotkeyLauncherID, uintptr(mods), uintptr(vk))
		t.hotkeyRegistered.Store(ok != 0)
	}

	_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyScreenshotID)
	t.screenshotRegistered.Store(false)
	if t.screenshotEnabled.Load() {
		mods := t.screenshotMods.Load()
		vk := t.screenshotVK.Load()
		if vk == 0 {
			mods, vk = parseLauncherHotkey("Alt+A")
		}
		ok, _, _ := procRegisterHotKey.Call(hwnd, hotkeyScreenshotID, uintptr(mods), uintptr(vk))
		t.screenshotRegistered.Store(ok != 0)
	}
}

func (t *TrayManager) UpdateHotkey(enabled bool, spec string) {
	if t == nil {
		return
	}
	mods, vk := parseLauncherHotkey(spec)
	t.hotkeyEnabled.Store(enabled)
	t.hotkeyMods.Store(mods)
	t.hotkeyVK.Store(vk)
	if spec != "" {
		t.hotkeySpec.Store(spec)
	}
	if t.hwnd != 0 {
		_, _, _ = procSendMessageW.Call(t.hwnd, wmUpdateHotkey, 0, 0)
	}
}

func (t *TrayManager) UpdateScreenshotHotkey(enabled bool, spec string) {
	if t == nil {
		return
	}
	if spec == "" {
		spec = "Ctrl+Shift+A"
	}
	mods, vk := parseLauncherHotkey(spec)
	t.screenshotEnabled.Store(enabled)
	t.screenshotMods.Store(mods)
	t.screenshotVK.Store(vk)
	t.screenshotSpec.Store(spec)
	if t.hwnd != 0 {
		_, _, _ = procSendMessageW.Call(t.hwnd, wmUpdateHotkey, 0, 0)
	}
}

func (t *TrayManager) IsHotkeyRegistered() bool {
	if t == nil {
		return false
	}
	return t.hotkeyRegistered.Load()
}

func (t *TrayManager) IsScreenshotHotkeyRegistered() bool {
	if t == nil {
		return false
	}
	return t.screenshotRegistered.Load()
}

func StartTray(callbacks TrayCallbacks, hotkeyEnabled bool, hotkeySpec string, screenshotEnabled bool, screenshotSpec string) *TrayManager {
	mods, vk := parseLauncherHotkey(hotkeySpec)
	if screenshotSpec == "" {
		screenshotSpec = "Ctrl+Shift+A"
	}
	ssMods, ssVK := parseLauncherHotkey(screenshotSpec)
	tm := &TrayManager{
		callbacks: callbacks,
	}
	tm.hotkeyEnabled.Store(hotkeyEnabled)
	tm.hotkeyMods.Store(mods)
	tm.hotkeyVK.Store(vk)
	if hotkeySpec == "" {
		hotkeySpec = "Ctrl+Space"
	}
	tm.hotkeySpec.Store(hotkeySpec)
	tm.screenshotEnabled.Store(screenshotEnabled)
	tm.screenshotMods.Store(ssMods)
	tm.screenshotVK.Store(ssVK)
	tm.screenshotSpec.Store(screenshotSpec)
	activeTrayManager = tm

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("AreoDeskTopTrayClass")
		winTitle, _ := syscall.UTF16PtrFromString("Areo DeskTop Tray")

		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   syscall.NewCallback(trayWndProc),
			HInstance:     hInst,
			LpszClassName: className,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(winTitle)),
			0,
			0, 0, 0, 0,
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			return
		}
		tm.hwnd = hwnd

		hIcon, _, _ := procLoadIconW.Call(hInst, uintptr(3))
		if hIcon == 0 {
			hIcon, _, _ = procLoadIconW.Call(0, uintptr(32512))
		}

		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = hwnd
		nid.UID = 1
		nid.UFlags = nifMessage | nifIcon | nifTip
		nid.UCallbackMessage = wmTrayCallback
		nid.HIcon = hIcon

		tipUTF16, _ := syscall.UTF16FromString("Areo DeskTop · 每日专注时段提醒")
		copy(nid.SzTip[:], tipUTF16)

		_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
		tm.applyHotkeyOnThread(hwnd)

		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}

		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyLauncherID)
		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyScreenshotID)
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}()

	return tm
}

func (t *TrayManager) Stop() {
	if t == nil || t.hwnd == 0 {
		return
	}
	_, _, _ = procPostMessageW.Call(t.hwnd, wmDestroy, 0, 0)
}

func showTrayContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	addItem := func(id uintptr, label string) {
		ptr, _ := syscall.UTF16PtrFromString(label)
		_, _, _ = procAppendMenuW.Call(menu, mfString, id, uintptr(unsafe.Pointer(ptr)))
	}

	hotkeyLabel := "Ctrl+Space"
	screenshotLabel := "Alt+A"
	if activeTrayManager != nil {
		if v, ok := activeTrayManager.hotkeySpec.Load().(string); ok && v != "" {
			hotkeyLabel = v
		}
		if v, ok := activeTrayManager.screenshotSpec.Load().(string); ok && v != "" {
			screenshotLabel = v
		}
	}

	addItem(menuOpenDashboard, "打开 Areo DeskTop 主面板")
	addItem(menuOpenLauncher, "快速启动搜索 ("+hotkeyLabel+")")
	addItem(menuScreenshot, "屏幕截图 ("+screenshotLabel+")")
	addItem(menuOpenPill, "迷你专注浮窗")
	addItem(menuPreviewPopup, "预览全局提醒弹窗")
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	addItem(menuQuitApp, "退出 Areo DeskTop")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	_, _, _ = procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

func trayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			if activeTrayManager != nil && activeTrayManager.callbacks.OnOpenDashboard != nil {
				go activeTrayManager.callbacks.OnOpenDashboard()
			}
		case wmRButtonUp:
			showTrayContextMenu(hwnd)
		}
		return 0
	case wmHotKey:
		if activeTrayManager != nil {
			switch uint32(wParam) {
			case hotkeyLauncherID:
				if activeTrayManager.callbacks.OnToggleLauncher != nil {
					go activeTrayManager.callbacks.OnToggleLauncher()
				}
			case hotkeyScreenshotID:
				if activeTrayManager.callbacks.OnTriggerScreenshot != nil {
					go activeTrayManager.callbacks.OnTriggerScreenshot()
				}
			}
		}
		return 0
	case wmUpdateHotkey:
		if activeTrayManager != nil {
			activeTrayManager.applyHotkeyOnThread(hwnd)
		}
		return 0
	case wmCommand:
		cmdID := uint32(wParam & 0xFFFF)
		if activeTrayManager != nil {
			switch cmdID {
			case menuOpenDashboard:
				if activeTrayManager.callbacks.OnOpenDashboard != nil {
					go activeTrayManager.callbacks.OnOpenDashboard()
				}
			case menuOpenLauncher:
				if activeTrayManager.callbacks.OnToggleLauncher != nil {
					go activeTrayManager.callbacks.OnToggleLauncher()
				}
			case menuScreenshot:
				if activeTrayManager.callbacks.OnTriggerScreenshot != nil {
					go activeTrayManager.callbacks.OnTriggerScreenshot()
				}
			case menuOpenPill:
				if activeTrayManager.callbacks.OnOpenPill != nil {
					go activeTrayManager.callbacks.OnOpenPill()
				}
			case menuPreviewPopup:
				if activeTrayManager.callbacks.OnPreviewPopup != nil {
					go activeTrayManager.callbacks.OnPreviewPopup()
				}
			case menuQuitApp:
				if activeTrayManager.callbacks.OnQuit != nil {
					go activeTrayManager.callbacks.OnQuit()
				}
			}
		}
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}
