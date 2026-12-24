//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procEnumWindows           = user32.NewProc("EnumWindows")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procGetSaveFileNameW      = comdlg32.NewProc("GetSaveFileNameW")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procDrawTextW             = user32.NewProc("DrawTextW")
	procSetFocus              = user32.NewProc("SetFocus")
	procSetTimer              = user32.NewProc("SetTimer")
	procKillTimer             = user32.NewProc("KillTimer")
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procGdiFlush              = gdi32.NewProc("GdiFlush")
)

const (
	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14

	csDblClks = 0x0008

	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmTimer         = 0x0113
	wmLButtonUpEx   = 0x0202
	wmLButtonDbl    = 0x0203
	wmTranslateDone = 0x800A
	ssEscTimerID    = 1
	wsClipChildren  = 0x02000000

	idcArrow    = 32512
	idcCross    = 32515
	idcSizeNWSE = 32642
	idcSizeNESW = 32643
	idcSizeWE   = 32644
	idcSizeNS   = 32645
	idcSizeAll  = 32646
	idcHand     = 32649

	cfDIB = 8

	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800

	vkShift   = 0x10
	vkControl = 0x11

	bkTransparent    = 1
	cleartypeQuality = 5
	dtLeft           = 0x00000000
	dtCenter         = 0x00000001
	dtVCenter        = 0x00000004
	dtSingleLine     = 0x00000020
	dtNoPrefix       = 0x00000800
)

func createUIFont(height int32, weight int32, face string) uintptr {
	facePtr, _ := syscall.UTF16PtrFromString(face)
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height),
		0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		1, // DEFAULT_CHARSET
		0, // OUT_DEFAULT_PRECIS
		0, // CLIP_DEFAULT_PRECIS
		cleartypeQuality,
		0, // DEFAULT_PITCH | FF_DONTCARE
		uintptr(unsafe.Pointer(facePtr)),
	)
	return hFont
}

func drawGdiText(hdc, font uintptr, x, y, w, h int, text string, r, g, b byte, flags uintptr) {
	if hdc == 0 || text == "" {
		return
	}
	var oldFont uintptr
	if font != 0 {
		oldFont, _, _ = procSelectObject.Call(hdc, font)
	}
	_, _, _ = procSetBkMode.Call(hdc, bkTransparent)
	colorRef := uintptr(uint32(r) | (uint32(g) << 8) | (uint32(b) << 16))
	_, _, _ = procSetTextColor.Call(hdc, colorRef)
	rc := WinRect{
		Left:   int32(x),
		Top:    int32(y),
		Right:  int32(x + w),
		Bottom: int32(y + h),
	}
	utf16, _ := syscall.UTF16FromString(text)
	if len(utf16) > 1 {
		_, _, _ = procDrawTextW.Call(
			hdc,
			uintptr(unsafe.Pointer(&utf16[0])),
			uintptr(len(utf16)-1),
			uintptr(unsafe.Pointer(&rc)),
			flags|dtNoPrefix,
		)
	}
	if oldFont != 0 {
		_, _, _ = procSelectObject.Call(hdc, oldFont)
	}
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     WinRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type openFileNameW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        unsafe.Pointer
	DwReserved        uint32
	FlagsEx           uint32
}

// --- Window Enumeration (Z-ordered visible desktop windows for WeChat-style auto-framing) ---

func enumerateVisibleWindowRects(bounds WinRect) []WinRect {
	var rects []WinRect
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		iconic, _, _ := procIsIconic.Call(hwnd)
		if iconic != 0 {
			return 1
		}
		// Skip cloaked UWP background windows
		if procDwmGetWindowAttribute.Find() == nil {
			var cloaked uint32
			hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
			if int32(hr) == 0 && cloaked != 0 {
				return 1
			}
		}
		// Skip tool windows (overlays, tooltips, hidden launcher)
		if procGetWindowLongPtrW.Find() == nil {
			exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
			if (exStyle & wsExToolWindow) != 0 {
				return 1
			}
		}

		var r WinRect
		gotRect := false
		if procDwmGetWindowAttribute.Find() == nil {
			hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))
			if int32(hr) == 0 {
				gotRect = true
			}
		}
		if !gotRect {
			ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
			if ok == 0 {
				return 1
			}
		}

		// Clamp to virtual desktop bounds
		if r.Left < bounds.Left {
			r.Left = bounds.Left
		}
		if r.Top < bounds.Top {
			r.Top = bounds.Top
		}
		if r.Right > bounds.Right {
			r.Right = bounds.Right
		}
		if r.Bottom > bounds.Bottom {
			r.Bottom = bounds.Bottom
		}
		if r.Width() < 24 || r.Height() < 24 {
			return 1
		}
		rects = append(rects, r)
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return rects
}

// --- Clipboard Image Copy (CF_DIB 32-bit bottom-up BGRA, universally supported by all Windows apps) ---

func copySnapshotRectToClipboard(snap *screenSnapshot, sel WinRect) bool {
	if snap == nil || sel.Width() <= 0 || sel.Height() <= 0 {
		return false
	}
	w := sel.Width()
	h := sel.Height()

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = int32(h) // positive height = standard bottom-up DIB for CF_DIB
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB
	bmi.BiSizeImage = uint32(w * h * 4)

	headerSize := int(unsafe.Sizeof(bmi))
	totalBytes := headerSize + w*h*4

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(totalBytes))
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return false
	}

	dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), totalBytes)
	hdrBytes := unsafe.Slice((*byte)(unsafe.Pointer(&bmi)), headerSize)
	copy(dst[:headerSize], hdrBytes)

	// Write bottom-up BGRA rows
	pixDst := dst[headerSize:]
	for y := 0; y < h; y++ {
		srcY := (int(sel.Top) - snap.originY) + (h - 1 - y)
		if srcY < 0 {
			srcY = 0
		} else if srcY >= snap.height {
			srcY = snap.height - 1
		}
		for x := 0; x < w; x++ {
			srcX := (int(sel.Left) - snap.originX) + x
			if srcX < 0 {
				srcX = 0
			} else if srcX >= snap.width {
				srcX = snap.width - 1
			}
			sOff := (srcY*snap.width + srcX) * 4
			dOff := (y*w + x) * 4
			pixDst[dOff] = snap.bgra[sOff]
			pixDst[dOff+1] = snap.bgra[sOff+1]
			pixDst[dOff+2] = snap.bgra[sOff+2]
			pixDst[dOff+3] = 255
		}
	}
	_, _, _ = procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	_, _, _ = procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfDIB, hMem)
	return res != 0
}

// encodeSnapshotRectToPNG crops sel from snap and encodes it as lossless PNG bytes.
func encodeSnapshotRectToPNG(snap *screenSnapshot, sel WinRect) ([]byte, int, int) {
	if snap == nil || sel.Width() <= 0 || sel.Height() <= 0 {
		return nil, 0, 0
	}
	w := sel.Width()
	h := sel.Height()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcY := (int(sel.Top) - snap.originY) + y
		if srcY < 0 {
			srcY = 0
		} else if srcY >= snap.height {
			srcY = snap.height - 1
		}
		for x := 0; x < w; x++ {
			srcX := (int(sel.Left) - snap.originX) + x
			if srcX < 0 {
				srcX = 0
			} else if srcX >= snap.width {
				srcX = snap.width - 1
			}
			sOff := (srcY*snap.width + srcX) * 4
			dOff := img.PixOffset(x, y)
			img.Pix[dOff] = snap.bgra[sOff+2]   // R
			img.Pix[dOff+1] = snap.bgra[sOff+1] // G
			img.Pix[dOff+2] = snap.bgra[sOff]   // B
			img.Pix[dOff+3] = 255               // A
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0
	}
	return buf.Bytes(), w, h
}

// saveSnapshotRectToPNG opens a native Windows Save File dialog and writes a lossless PNG.
func saveSnapshotRectToPNG(ownerHwnd uintptr, snap *screenSnapshot, sel WinRect) bool {
	if snap == nil || sel.Width() <= 0 || sel.Height() <= 0 {
		return false
	}
	defaultName := fmt.Sprintf("Areo-Screenshot-%s.png", time.Now().Format("20060102-150405"))
	fileBuf := make([]uint16, 1024)
	if u16, err := syscall.UTF16FromString(defaultName); err == nil {
		copy(fileBuf, u16)
	}

	// Filter string requires double-null termination
	filterU16 := syscall.StringToUTF16("PNG 图片 (*.png)\x00*.png\x00所有文件 (*.*)\x00*.*\x00\x00")
	defExtU16, _ := syscall.UTF16PtrFromString("png")
	titleU16, _ := syscall.UTF16PtrFromString("保存截图 - Areo DeskTop")

	var initDirPtr *uint16
	if home, err := os.UserHomeDir(); err == nil {
		picDir := filepath.Join(home, "Pictures")
		if _, stErr := os.Stat(picDir); stErr == nil {
			initDirPtr, _ = syscall.UTF16PtrFromString(picDir)
		} else {
			initDirPtr, _ = syscall.UTF16PtrFromString(filepath.Join(home, "Desktop"))
		}
	}

	ofn := openFileNameW{
		LStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:       ownerHwnd,
		LpstrFilter:     &filterU16[0],
		NFilterIndex:    1,
		LpstrFile:       &fileBuf[0],
		NMaxFile:        uint32(len(fileBuf)),
		LpstrInitialDir: initDirPtr,
		LpstrTitle:      titleU16,
		Flags:           ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir,
		LpstrDefExt:     defExtU16,
	}

	ok, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ok == 0 {
		return false
	}
	outPath := syscall.UTF16ToString(fileBuf)
	if outPath == "" {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(outPath), ".png") {
		outPath += ".png"
	}

	w := sel.Width()
	h := sel.Height()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcY := (int(sel.Top) - snap.originY) + y
		if srcY < 0 {
			srcY = 0
		} else if srcY >= snap.height {
			srcY = snap.height - 1
		}
		for x := 0; x < w; x++ {
			srcX := (int(sel.Left) - snap.originX) + x
			if srcX < 0 {
				srcX = 0
			} else if srcX >= snap.width {
				srcX = snap.width - 1
			}
			sOff := (srcY*snap.width + srcX) * 4
			dOff := (y*w + x) * 4
			img.Pix[dOff] = snap.bgra[sOff+2]
			img.Pix[dOff+1] = snap.bgra[sOff+1]
			img.Pix[dOff+2] = snap.bgra[sOff]
			img.Pix[dOff+3] = 255
		}
	}

	f, err := os.Create(outPath)
	if err != nil {
		return false
	}
	defer f.Close()
	return png.Encode(f, img) == nil
}

// --- Interactive WeChat-Style Screenshot Session ---

type ssPhase int

const (
	ssPhaseHover     ssPhase = iota // Auto-highlighting desktop window under cursor
	ssPhaseSelecting                // Left button held, dragging selection rectangle
	ssPhaseSelected                 // Selection locked; supports move/resize handles + floating toolbar
	ssPhaseMoving                   // Dragging selection body
	ssPhaseResizing                 // Dragging one of 8 resize handles
	ssPhaseDrawing                  // Drawing annotation inside selection
	ssPhaseEditAnn                  // Moving or 4-corner resizing a selected annotation layer
)

type ssHandle int

const (
	handleNone ssHandle = iota
	handleTL
	handleT
	handleTR
	handleR
	handleBR
	handleB
	handleBL
	handleL
	handleBody
)

type ssToolbarBtn struct {
	id   string
	rect WinRect
}

type screenshotSession struct {
	snap      *screenSnapshot
	dimBGRA   []byte
	winRects  []WinRect
	hwnd      uintptr
	memDC     uintptr
	memBmp    uintptr
	memOldBmp uintptr
	frameBits []byte
	fontDim   uintptr
	fontBtn   uintptr
	fontLoupe uintptr
	dpiScale  float64

	phase          ssPhase
	cursorX        int
	cursorY        int
	dragStartX     int
	dragStartY     int
	draggedFar     bool
	hoverRect      WinRect
	selRect        WinRect
	moveOrigSel    WinRect
	activeHandle   ssHandle
	toolbarRect    WinRect
	toolbarBtns    []ssToolbarBtn
	subBarRect     WinRect
	subBarBtns     []ssToolbarBtn
	hoveredBtnID   string
	closing        bool
	savingDialog   bool
	onOCR          func(pngBytes []byte, w, h int, mode string)
	onTranslate    func(pngBytes []byte, w, h int) ([]OCRLine, string)

	// In-place live AI translation state (rendered directly over selRect, no extra window)
	trMu              sync.Mutex
	translating       bool
	showTranslate     bool
	translateErr      string
	translatedPatches []ssTranslatedPatch

	// WeChat-style annotation tools (rect, ellipse, arrow, pen, text)
	activeTool     ssTool
	activeColor    ssColor
	sizeLevel      int // 0=S, 1=M, 2=L
	annotations    []ssAnnotation
	drawingAnn     *ssAnnotation
	selectedAnnIdx int
	editAnnHandle  ssAnnHandle
	editAnnOrig    ssAnnotation
	editHwnd       uintptr
	editFont       uintptr
	editBrush      uintptr
	editX          int
	editY          int
}

var (
	screenshotRunning atomic.Bool
	activeScreenshot  *screenshotSession
	screenshotRegOnce sync.Once
)

func normWinRect(x1, y1, x2, y2 int, bounds WinRect) WinRect {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if int32(x1) < bounds.Left {
		x1 = int(bounds.Left)
	}
	if int32(y1) < bounds.Top {
		y1 = int(bounds.Top)
	}
	if int32(x2) > bounds.Right {
		x2 = int(bounds.Right)
	}
	if int32(y2) > bounds.Bottom {
		y2 = int(bounds.Bottom)
	}
	return WinRect{Left: int32(x1), Top: int32(y1), Right: int32(x2), Bottom: int32(y2)}
}

func ptInRect(x, y int, r WinRect) bool {
	return int32(x) >= r.Left && int32(x) < r.Right && int32(y) >= r.Top && int32(y) < r.Bottom
}

func (s *screenshotSession) bounds() WinRect {
	return WinRect{
		Left:   int32(s.snap.originX),
		Top:    int32(s.snap.originY),
		Right:  int32(s.snap.originX + s.snap.width),
		Bottom: int32(s.snap.originY + s.snap.height),
	}
}

func (s *screenshotSession) findAutoWindowRect(sx, sy int) WinRect {
	for _, r := range s.winRects {
		if ptInRect(sx, sy, r) {
			return r
		}
	}
	return s.bounds()
}

func (s *screenshotSession) dp(v int) int {
	sc := s.dpiScale
	if sc <= 0 {
		sc = 1.0
	}
	return int(math.Round(float64(v) * sc))
}

func (s *screenshotSession) dpf(v float64) float64 {
	sc := s.dpiScale
	if sc <= 0 {
		sc = 1.0
	}
	return v * sc
}

func (s *screenshotSession) hitTestHandle(sx, sy int) ssHandle {
	r := s.selRect
	pad := float64(s.dp(7))
	nearL := math.Abs(float64(sx-int(r.Left))) <= pad
	nearR := math.Abs(float64(sx-int(r.Right))) <= pad
	nearT := math.Abs(float64(sy-int(r.Top))) <= pad
	nearB := math.Abs(float64(sy-int(r.Bottom))) <= pad
	inX := float64(sx) >= float64(r.Left)-pad && float64(sx) <= float64(r.Right)+pad
	inY := float64(sy) >= float64(r.Top)-pad && float64(sy) <= float64(r.Bottom)+pad

	if nearL && nearT {
		return handleTL
	}
	if nearR && nearT {
		return handleTR
	}
	if nearL && nearB {
		return handleBL
	}
	if nearR && nearB {
		return handleBR
	}
	if nearT && inX {
		return handleT
	}
	if nearB && inX {
		return handleB
	}
	if nearL && inY {
		return handleL
	}
	if nearR && inY {
		return handleR
	}
	if ptInRect(sx, sy, r) {
		return handleBody
	}
	return handleNone
}

func drawAALine(buf []byte, w, h int, x0, y0, x1, y1, radius float64, r, g, b byte, alpha float64) {
	minX := int(math.Floor(math.Min(x0, x1) - radius - 1.5))
	maxX := int(math.Ceil(math.Max(x0, x1) + radius + 1.5))
	minY := int(math.Floor(math.Min(y0, y1) - radius - 1.5))
	maxY := int(math.Ceil(math.Max(y0, y1) + radius + 1.5))
	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy

	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= w || py < 0 || py >= h {
				continue
			}
			cx := float64(px) + 0.5
			cy := float64(py) + 0.5
			t := 0.0
			if lenSq > 1e-6 {
				t = ((cx-x0)*dx + (cy-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			dist := math.Hypot(cx-(x0+t*dx), cy-(y0+t*dy))
			cov := clampF(radius+0.5-dist, 0, 1) * alpha
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

func drawAACircleArc(buf []byte, w, h int, cx, cy, rad, strokeHalf, startDeg, endDeg float64, r, g, b byte, alpha float64) {
	minX := int(math.Floor(cx - rad - strokeHalf - 2))
	maxX := int(math.Ceil(cx + rad + strokeHalf + 2))
	minY := int(math.Floor(cy - rad - strokeHalf - 2))
	maxY := int(math.Ceil(cy + rad + strokeHalf + 2))

	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= w || py < 0 || py >= h {
				continue
			}
			dx := float64(px) + 0.5 - cx
			dy := float64(py) + 0.5 - cy
			dist := math.Hypot(dx, dy)
			ringDist := math.Abs(dist - rad)
			if ringDist > strokeHalf+1.0 {
				continue
			}
			ang := math.Atan2(dy, dx) * 180.0 / math.Pi
			if ang < 0 {
				ang += 360.0
			}
			inArc := false
			if startDeg <= endDeg {
				inArc = ang >= startDeg && ang <= endDeg
			} else {
				inArc = ang >= startDeg || ang <= endDeg
			}
			if !inArc {
				continue
			}
			cov := clampF(strokeHalf+0.5-ringDist, 0, 1) * alpha
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

func (s *screenshotSession) computeToolbarLayout() {
	s.toolbarBtns = nil
	s.subBarBtns = nil
	s.subBarRect = WinRect{}
	if s.phase != ssPhaseSelected && s.phase != ssPhaseDrawing && s.phase != ssPhaseEditAnn {
		s.toolbarRect = WinRect{}
		return
	}
	if s.selRect.Width() < 4 || s.selRect.Height() < 4 {
		s.toolbarRect = WinRect{}
		return
	}

	// Full WeChat-style icon toolbar (DPI-scaled):
	// [□ Rect] [○ Ellipse] [↗ Arrow] [✎ Pen] [T Text] | [文 OCR] [译 Translate] | [↶ Undo] [↓ Save] [✕ Cancel] [✓ 完成]
	barW := s.dp(456)
	barH := s.dp(38)
	gap := s.dp(8)
	edgePad := s.dp(6)

	b := s.bounds()
	bx := int(s.selRect.Right) - barW
	by := int(s.selRect.Bottom) + gap
	placedAbove := false

	if by+barH > int(b.Bottom)-edgePad {
		by = int(s.selRect.Top) - barH - gap
		placedAbove = true
		if by < int(b.Top)+edgePad {
			by = int(s.selRect.Bottom) - barH - gap
			placedAbove = false
		}
	}
	if bx < int(b.Left)+edgePad {
		bx = int(b.Left) + edgePad
	}
	if bx+barW > int(b.Right)-edgePad {
		bx = int(b.Right) - barW - edgePad
	}

	s.toolbarRect = WinRect{
		Left:   int32(bx),
		Top:    int32(by),
		Right:  int32(bx + barW),
		Bottom: int32(by + barH),
	}

	bTop := int32(by + s.dp(4))
	bBot := int32(by + s.dp(34))
	btnW := s.dp(32)
	btnGap := s.dp(4)
	curX := bx + s.dp(6)
	addBtn := func(id string, w int) {
		s.toolbarBtns = append(s.toolbarBtns, ssToolbarBtn{
			id:   id,
			rect: WinRect{Left: int32(curX), Top: bTop, Right: int32(curX + w), Bottom: bBot},
		})
		curX += w + btnGap
	}

	// Drawing tools group
	addBtn("rect", btnW)
	addBtn("ellipse", btnW)
	addBtn("arrow", btnW)
	addBtn("pen", btnW)
	addBtn("text", btnW)
	curX += s.dp(8) // divider 1
	// OCR & AI Translate tools
	addBtn("ocr", btnW)
	addBtn("translate", btnW)
	curX += s.dp(8) // divider 2
	// Utility & finish group
	addBtn("undo", btnW)
	addBtn("save", btnW)
	addBtn("cancel", btnW)
	addBtn("done", s.dp(72))

	// Secondary Color & Stroke-Size Sub-Toolbar when any drawing tool is active
	if s.activeTool != toolNone {
		subW := s.dp(248)
		subH := s.dp(34)
		sx := bx
		sy := by + barH + s.dp(6)
		if placedAbove || sy+subH > int(b.Bottom)-edgePad {
			sy = by - subH - s.dp(6)
		}
		if sx+subW > int(b.Right)-edgePad {
			sx = int(b.Right) - subW - edgePad
		}
		if sx < int(b.Left)+edgePad {
			sx = int(b.Left) + edgePad
		}
		s.subBarRect = WinRect{
			Left:   int32(sx),
			Top:    int32(sy),
			Right:  int32(sx + subW),
			Bottom: int32(sy + subH),
		}
		st := int32(sy + s.dp(4))
		sb := int32(sy + s.dp(30))
		scx := sx + s.dp(8)
		for i := 0; i < 3; i++ {
			id := fmt.Sprintf("size:%d", i)
			s.subBarBtns = append(s.subBarBtns, ssToolbarBtn{
				id:   id,
				rect: WinRect{Left: int32(scx), Top: st, Right: int32(scx + s.dp(24)), Bottom: sb},
			})
			scx += s.dp(26)
		}
		scx += s.dp(10) // divider
		for i := range ssPalette {
			id := fmt.Sprintf("color:%d", i)
			s.subBarBtns = append(s.subBarBtns, ssToolbarBtn{
				id:   id,
				rect: WinRect{Left: int32(scx), Top: st, Right: int32(scx + s.dp(22)), Bottom: sb},
			})
			scx += s.dp(24)
		}
	}
}

func (s *screenshotSession) setCursorForPoint(sx, sy int) {
	var id uintptr = idcCross
	if s.phase == ssPhaseSelected {
		if ptInRect(sx, sy, s.toolbarRect) || (s.subBarRect.Width() > 0 && ptInRect(sx, sy, s.subBarRect)) {
			id = idcHand
		} else {
			// Check selected annotation corner/endpoint handles first
			if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
				ah := s.annotations[s.selectedAnnIdx].hitTestHandle(sx, sy, s.dpiScale)
				switch ah {
				case annHandleTL, annHandleBR:
					id = idcSizeNWSE
				case annHandleTR, annHandleBL:
					id = idcSizeNESW
				case annHandleArrowStart, annHandleArrowEnd:
					id = idcSizeAll
				}
				if ah != annHandleNone {
					hCur, _, _ := procLoadCursorW.Call(0, id)
					if hCur != 0 {
						_, _, _ = procSetCursor.Call(hCur)
					}
					return
				}
			}
			// Check hovering any annotation layer body (shows move cursor!)
			hitLayer := false
			for i := len(s.annotations) - 1; i >= 0; i-- {
				if s.annotations[i].hitTestBody(sx, sy, s.dpiScale, i == s.selectedAnnIdx) {
					id = idcSizeAll
					hitLayer = true
					break
				}
			}
			if !hitLayer {
				if s.activeTool != toolNone && ptInRect(sx, sy, s.selRect) {
					id = idcCross
				} else {
					switch s.hitTestHandle(sx, sy) {
					case handleTL, handleBR:
						id = idcSizeNWSE
					case handleTR, handleBL:
						id = idcSizeNESW
					case handleL, handleR:
						id = idcSizeWE
					case handleT, handleB:
						id = idcSizeNS
					case handleBody:
						id = idcSizeAll
					default:
						id = idcArrow
					}
				}
			}
		}
	} else if s.phase == ssPhaseMoving || (s.phase == ssPhaseEditAnn && s.editAnnHandle == annHandleMove) {
		id = idcSizeAll
	} else if s.phase == ssPhaseEditAnn {
		switch s.editAnnHandle {
		case annHandleTL, annHandleBR:
			id = idcSizeNWSE
		case annHandleTR, annHandleBL:
			id = idcSizeNESW
		default:
			id = idcSizeAll
		}
	}
	hCur, _, _ := procLoadCursorW.Call(0, id)
	if hCur != 0 {
		_, _, _ = procSetCursor.Call(hCur)
	}
}

// --- High-Speed Offscreen Frame Renderer (144fps zero-flicker GDI DIB) ---

func blendPixelBGRA(buf []byte, w, h, x, y int, r, g, b byte, alpha float64) {
	if x < 0 || x >= w || y < 0 || y >= h || alpha <= 0 {
		return
	}
	off := (y*w + x) * 4
	if alpha >= 0.999 {
		buf[off] = b
		buf[off+1] = g
		buf[off+2] = r
		buf[off+3] = 255
		return
	}
	inv := 1.0 - alpha
	buf[off] = byte(math.Round(float64(b)*alpha + float64(buf[off])*inv))
	buf[off+1] = byte(math.Round(float64(g)*alpha + float64(buf[off+1])*inv))
	buf[off+2] = byte(math.Round(float64(r)*alpha + float64(buf[off+2])*inv))
	buf[off+3] = 255
}

func drawRoundedCard(buf []byte, w, h, rx, ry, rw, rh int, rad float64, bgR, bgG, bgB byte, bgAlpha float64, bdR, bdG, bdB byte) {
	x0 := rx
	y0 := ry
	x1 := rx + rw
	y1 := ry + rh
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			outerA := roundedRectAlpha(float64(x), float64(y), float64(rx), float64(ry), float64(rw), float64(rh), rad)
			if outerA <= 0 {
				continue
			}
			innerA := roundedRectAlpha(float64(x), float64(y), float64(rx+1), float64(ry+1), float64(rw-2), float64(rh-2), math.Max(1, rad-1))
			borderMix := 1.0 - innerA
			cr := float64(bgR)*innerA + float64(bdR)*borderMix
			cg := float64(bgG)*innerA + float64(bdG)*borderMix
			cb := float64(bgB)*innerA + float64(bdB)*borderMix
			blendPixelBGRA(buf, w, h, x, y, byte(cr), byte(cg), byte(cb), outerA*bgAlpha)
		}
	}
}

func (s *screenshotSession) drawMagnifier(buf []byte, w, h, localCX, localCY int, activeRect WinRect) {
	const cells = 11
	cellSz := s.dp(11)
	if cellSz < 10 {
		cellSz = 10
	}
	gridSz := cells * cellSz
	pad := s.dp(8)
	mw := gridSz + pad*2
	mh := pad + gridSz + s.dp(44)
	offset := s.dp(22)

	// Smart placement beside cursor (auto-flip left/up near edges)
	mx := localCX + offset
	my := localCY + offset
	if mx+mw > w-8 {
		mx = localCX - mw - offset
	}
	if my+mh > h-8 {
		my = localCY - mh - offset
	}
	if mx < 4 {
		mx = 4
	}
	if my < 4 {
		my = 4
	}

	drawRoundedCard(buf, w, h, mx, my, mw, mh, s.dpf(10), 20, 20, 24, 0.96, 86, 86, 98)

	half := cells / 2
	gx0 := mx + pad
	gy0 := my + pad
	for row := 0; row < cells; row++ {
		for col := 0; col < cells; col++ {
			pr, pg, pb := s.snap.pixelAt(s.cursorX+(col-half), s.cursorY+(row-half))
			luma := (int(pr)*299 + int(pg)*587 + int(pb)*114) / 1000
			gr, gg, gb := int(pr)+18, int(pg)+18, int(pb)+18
			if luma > 135 {
				gr, gg, gb = int(pr)-20, int(pg)-20, int(pb)-20
			}
			gr = int(clampF(float64(gr), 0, 255))
			gg = int(clampF(float64(gg), 0, 255))
			gb = int(clampF(float64(gb), 0, 255))

			bx := gx0 + col*cellSz
			by := gy0 + row*cellSz
			for py := 0; py < cellSz; py++ {
				for px := 0; px < cellSz; px++ {
					ix := bx + px
					iy := by + py
					if ix < 0 || ix >= w || iy < 0 || iy >= h {
						continue
					}
					cr, cg, cb := pr, pg, pb
					if px == 0 || py == 0 {
						cr, cg, cb = byte(gr), byte(gg), byte(gb)
					}
					off := (iy*w + ix) * 4
					buf[off], buf[off+1], buf[off+2], buf[off+3] = cb, cg, cr, 255
				}
			}
		}
	}

	// WeChat-style accent crosshair lines + center pixel box
	midX := gx0 + half*cellSz + cellSz/2
	midY := gy0 + half*cellSz + cellSz/2
	for x := gx0; x < gx0+gridSz; x++ {
		if x < gx0+half*cellSz || x >= gx0+(half+1)*cellSz {
			blendPixelBGRA(buf, w, h, x, midY, 0, 145, 255, 0.78)
		}
	}
	for y := gy0; y < gy0+gridSz; y++ {
		if y < gy0+half*cellSz || y >= gy0+(half+1)*cellSz {
			blendPixelBGRA(buf, w, h, midX, y, 0, 145, 255, 0.78)
		}
	}
	c0x := gx0 + half*cellSz
	c0y := gy0 + half*cellSz
	for x := c0x; x < c0x+cellSz; x++ {
		blendPixelBGRA(buf, w, h, x, c0y, 255, 255, 255, 1)
		blendPixelBGRA(buf, w, h, x, c0y+cellSz-1, 255, 255, 255, 1)
	}
	for y := c0y; y < c0y+cellSz; y++ {
		blendPixelBGRA(buf, w, h, c0x, y, 255, 255, 255, 1)
		blendPixelBGRA(buf, w, h, c0x+cellSz-1, y, 255, 255, 255, 1)
	}

	// Bottom info: crisp ClearType W × H + HEX + RGB (drawn via GDI on s.memDC)
	cr, cg, cb := s.snap.pixelAt(s.cursorX, s.cursorY)
	infoY := gy0 + gridSz + s.dp(5)
	sizeTxt := fmt.Sprintf("%d × %d", activeRect.Width(), activeRect.Height())
	hexTxt := fmt.Sprintf("#%02X%02X%02X", cr, cg, cb)
	rgbTxt := fmt.Sprintf("RGB(%d, %d, %d)", cr, cg, cb)
	drawGdiText(s.memDC, s.fontLoupe, mx+s.dp(8), infoY, mw-s.dp(16), s.dp(17), sizeTxt+"  "+hexTxt, 245, 245, 250, dtLeft|dtVCenter|dtSingleLine)
	drawGdiText(s.memDC, s.fontLoupe, mx+s.dp(8), infoY+s.dp(18), mw-s.dp(16), s.dp(16), rgbTxt, 168, 170, 182, dtLeft|dtVCenter|dtSingleLine)
}

func (s *screenshotSession) renderFrame() {
	if s == nil || s.hwnd == 0 || len(s.frameBits) == 0 {
		return
	}
	w := s.snap.width
	h := s.snap.height
	buf := s.frameBits

	// 1. Copy pre-dimmed desktop background (~0.3ms)
	copy(buf, s.dimBGRA)

	// Determine active bright rectangle
	var active WinRect
	if s.phase == ssPhaseHover {
		active = s.hoverRect
	} else {
		active = s.selRect
	}

	// 2. Restore full-brightness crisp pixels inside active rectangle
	lx0 := int(active.Left) - s.snap.originX
	ly0 := int(active.Top) - s.snap.originY
	lx1 := int(active.Right) - s.snap.originX
	ly1 := int(active.Bottom) - s.snap.originY
	if lx0 < 0 {
		lx0 = 0
	}
	if ly0 < 0 {
		ly0 = 0
	}
	if lx1 > w {
		lx1 = w
	}
	if ly1 > h {
		ly1 = h
	}

	if lx1 > lx0 && ly1 > ly0 {
		rowBytes := (lx1 - lx0) * 4
		for y := ly0; y < ly1; y++ {
			off := (y*w + lx0) * 4
			copy(buf[off:off+rowBytes], s.snap.bgra[off:off+rowBytes])
		}

		// 2a. Render in-place AI translation patches directly over the selection (WeChat style!)
		s.trMu.Lock()
		showTr := s.showTranslate
		patches := s.translatedPatches
		isTranslating := s.translating
		trErr := s.translateErr
		s.trMu.Unlock()
		if showTr && len(patches) > 0 {
			clip := WinRect{Left: int32(lx0), Top: int32(ly0), Right: int32(lx1), Bottom: int32(ly1)}
			renderTranslatedPatches(buf, s.memDC, w, h, clip, lx0, ly0, patches)
		}

		// 2b. Render committed & in-progress annotations clipped to active selection rectangle
		if len(s.annotations) > 0 || s.drawingAnn != nil {
			clip := WinRect{Left: int32(lx0), Top: int32(ly0), Right: int32(lx1), Bottom: int32(ly1)}
			for _, ann := range s.annotations {
				renderAnnotationVector(buf, w, h, clip, s.snap.originX, s.snap.originY, ann, s.dpiScale)
			}
			if s.drawingAnn != nil {
				renderAnnotationVector(buf, w, h, clip, s.snap.originX, s.snap.originY, *s.drawingAnn, s.dpiScale)
			}
			for _, ann := range s.annotations {
				renderAnnotationText(s.memDC, clip, s.snap.originX, s.snap.originY, ann, s.dpiScale)
			}
			_, _, _ = procGdiFlush.Call()
			if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) && s.phase != ssPhaseDrawing {
				renderSelectedAnnotationChrome(buf, w, h, clip, s.snap.originX, s.snap.originY, s.annotations[s.selectedAnnIdx], s.dpiScale)
			}
		}

		// 3. Crisp DPI-scaled accent blue border (#007AFF)
		borderT := s.dp(2)
		if borderT < 2 {
			borderT = 2
		}
		for t := 0; t < borderT; t++ {
			for x := lx0; x < lx1; x++ {
				blendPixelBGRA(buf, w, h, x, ly0+t, 0, 122, 255, 1)
				blendPixelBGRA(buf, w, h, x, ly1-1-t, 0, 122, 255, 1)
			}
			for y := ly0; y < ly1; y++ {
				blendPixelBGRA(buf, w, h, lx0+t, y, 0, 122, 255, 1)
				blendPixelBGRA(buf, w, h, lx1-1-t, y, 0, 122, 255, 1)
			}
		}

		// 4. 8 resize handles when selection is locked / adjusting
		if s.phase != ssPhaseHover {
			mx := (lx0 + lx1) / 2
			my := (ly0 + ly1) / 2
			hr := s.dp(3)
			if hr < 3 {
				hr = 3
			}
			pts := [][2]int{
				{lx0, ly0}, {mx, ly0}, {lx1 - 1, ly0},
				{lx1 - 1, my}, {lx1 - 1, ly1 - 1},
				{mx, ly1 - 1}, {lx0, ly1 - 1}, {lx0, my},
			}
			for _, pt := range pts {
				for dy := -hr; dy <= hr; dy++ {
					for dx := -hr; dx <= hr; dx++ {
						if dx == -hr || dx == hr || dy == -hr || dy == hr {
							blendPixelBGRA(buf, w, h, pt[0]+dx, pt[1]+dy, 0, 111, 238, 1)
						} else {
							blendPixelBGRA(buf, w, h, pt[0]+dx, pt[1]+dy, 255, 255, 255, 1)
						}
					}
				}
			}
		}

		// 5. Top-left dimension pill ("1280 × 720") with DPI-scaled ClearType font
		dimStr := fmt.Sprintf("%d × %d", active.Width(), active.Height())
		pillW := s.dp(len(dimStr)*7 + 20)
		if minPW := s.dp(76); pillW < minPW {
			pillW = minPW
		}
		pillH := s.dp(25)
		px := lx0
		py := ly0 - pillH - s.dp(6)
		if py < s.dp(6) {
			py = ly0 + s.dp(8)
		}
		if px+pillW > w-s.dp(6) {
			px = w - pillW - s.dp(6)
		}
		drawRoundedCard(buf, w, h, px, py, pillW, pillH, s.dpf(7), 20, 20, 24, 0.92, 78, 78, 92)
		drawGdiText(s.memDC, s.fontDim, px, py, pillW, pillH, dimStr, 250, 250, 255, dtCenter|dtVCenter|dtSingleLine)

		// Inline status badge beside dimension pill while translating or if translation failed
		if isTranslating || trErr != "" {
			statusTxt := "翻译中..."
			bgR, bgG, bgB := byte(16), byte(62), byte(42)
			bdR, bdG, bdB := byte(7), byte(193), byte(96)
			if !isTranslating && trErr != "" {
				statusTxt = trErr
				bgR, bgG, bgB = 78, 28, 32
				bdR, bdG, bdB = 220, 72, 82
			}
			stW := s.dp(len([]rune(statusTxt))*12 + 24)
			if maxW := w - (px + pillW + s.dp(14)); stW > maxW && maxW > s.dp(80) {
				stW = maxW
			}
			stX := px + pillW + s.dp(8)
			if stX+stW <= w-s.dp(4) {
				_, _, _ = procGdiFlush.Call()
				drawRoundedCard(buf, w, h, stX, py, stW, pillH, s.dpf(7), bgR, bgG, bgB, 0.94, bdR, bdG, bdB)
				drawGdiText(s.memDC, s.fontLoupe, stX+s.dp(6), py, stW-s.dp(12), pillH, statusTxt, 250, 250, 255, dtCenter|dtVCenter|dtSingleLine)
			}
		}
	}

	// 6. Floating WeChat-style DPI-scaled icon toolbar when selection is locked
	if (s.phase == ssPhaseSelected || s.phase == ssPhaseDrawing || s.phase == ssPhaseEditAnn) && s.toolbarRect.Width() > 0 {
		tx := int(s.toolbarRect.Left) - s.snap.originX
		ty := int(s.toolbarRect.Top) - s.snap.originY
		tw := s.toolbarRect.Width()
		th := s.toolbarRect.Height()
		drawRoundedCard(buf, w, h, tx, ty, tw, th, s.dpf(8), 28, 28, 33, 0.96, 72, 72, 84)

		// Two subtle hairline dividers: [draw tools] | [ocr/translate] | [undo/save/cancel/done]
		divPad := s.dp(9)
		for _, divOff := range []int{s.dp(188), s.dp(268)} {
			divX := tx + divOff
			for dy := ty + divPad; dy < ty+th-divPad; dy++ {
				blendPixelBGRA(buf, w, h, divX, dy, 74, 74, 86, 0.9)
			}
		}

		var hoveredBtn *ssToolbarBtn
		btnRad := s.dpf(6)
		for i := range s.toolbarBtns {
			btn := &s.toolbarBtns[i]
			bx := int(btn.rect.Left) - s.snap.originX
			by := int(btn.rect.Top) - s.snap.originY
			bw := btn.rect.Width()
			bh := btn.rect.Height()
			hovered := s.hoveredBtnID == btn.id
			if hovered {
				hoveredBtn = btn
			}

			isToolActive := (btn.id == "rect" && s.activeTool == toolRect) ||
				(btn.id == "ellipse" && s.activeTool == toolEllipse) ||
				(btn.id == "arrow" && s.activeTool == toolArrow) ||
				(btn.id == "pen" && s.activeTool == toolPen) ||
				(btn.id == "text" && s.activeTool == toolText)

			cx := float64(bx) + float64(bw)/2.0
			cy := float64(by) + float64(bh)/2.0

			switch btn.id {
			case "rect":
				if isToolActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if isToolActive {
					icR, icG, icB = 7, 193, 96
				} else if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.9)
				rx, ry := s.dpf(6.2), s.dpf(5.2)
				drawAALine(buf, w, h, cx-rx, cy-ry, cx+rx, cy-ry, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+rx, cy-ry, cx+rx, cy+ry, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+rx, cy+ry, cx-rx, cy+ry, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-rx, cy+ry, cx-rx, cy-ry, sw, icR, icG, icB, 1)

			case "ellipse":
				if isToolActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if isToolActive {
					icR, icG, icB = 7, 193, 96
				} else if hovered {
					icR, icG, icB = 255, 255, 255
				}
				drawAACircleArc(buf, w, h, cx, cy, s.dpf(6.0), s.dpf(0.9), 0, 360, icR, icG, icB, 1)

			case "arrow":
				if isToolActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if isToolActive {
					icR, icG, icB = 7, 193, 96
				} else if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.95)
				drawAALine(buf, w, h, cx-5.5*s.dpiScale, cy+5.5*s.dpiScale, cx+5.5*s.dpiScale, cy-5.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+0.5*s.dpiScale, cy-5.5*s.dpiScale, cx+5.5*s.dpiScale, cy-5.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+5.5*s.dpiScale, cy-5.5*s.dpiScale, cx+5.5*s.dpiScale, cy-0.5*s.dpiScale, sw, icR, icG, icB, 1)

			case "pen":
				if isToolActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if isToolActive {
					icR, icG, icB = 7, 193, 96
				} else if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.9)
				drawAALine(buf, w, h, cx-5.5*s.dpiScale, cy+5.5*s.dpiScale, cx+3.5*s.dpiScale, cy-3.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-2.0*s.dpiScale, cy+5.8*s.dpiScale, cx+5.8*s.dpiScale, cy-2.0*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+3.5*s.dpiScale, cy-3.5*s.dpiScale, cx+5.8*s.dpiScale, cy-2.0*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-5.5*s.dpiScale, cy+5.5*s.dpiScale, cx-2.0*s.dpiScale, cy+5.8*s.dpiScale, sw, icR, icG, icB, 1)

			case "text":
				if isToolActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if isToolActive {
					icR, icG, icB = 7, 193, 96
				} else if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.95)
				drawAALine(buf, w, h, cx-5.5*s.dpiScale, cy-5.5*s.dpiScale, cx+5.5*s.dpiScale, cy-5.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx, cy-5.5*s.dpiScale, cx, cy+6.0*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-2.5*s.dpiScale, cy+6.0*s.dpiScale, cx+2.5*s.dpiScale, cy+6.0*s.dpiScale, sw, icR, icG, icB, 1)

			case "undo":
				if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.9)
				drawAACircleArc(buf, w, h, cx, cy, s.dpf(5.6), sw, 215, 145, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-3.2*s.dpiScale, cy-5.5*s.dpiScale, cx-6.2*s.dpiScale, cy-2.2*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-6.2*s.dpiScale, cy-2.2*s.dpiScale, cx-2.4*s.dpiScale, cy-1.8*s.dpiScale, sw, icR, icG, icB, 1)

			case "ocr":
				if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if hovered {
					icR, icG, icB = 7, 193, 96
				}
				sw := s.dpf(0.85)
				drawAALine(buf, w, h, cx-s.dpf(6.5), cy-s.dpf(6.5), cx-s.dpf(3.2), cy-s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(6.5), cy-s.dpf(6.5), cx-s.dpf(6.5), cy-s.dpf(3.2), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(3.2), cy-s.dpf(6.5), cx+s.dpf(6.5), cy-s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(6.5), cy-s.dpf(6.5), cx+s.dpf(6.5), cy-s.dpf(3.2), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(6.5), cy+s.dpf(6.5), cx-s.dpf(3.2), cy+s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(6.5), cy+s.dpf(3.2), cx-s.dpf(6.5), cy+s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(3.2), cy+s.dpf(6.5), cx+s.dpf(6.5), cy+s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(6.5), cy+s.dpf(3.2), cx+s.dpf(6.5), cy+s.dpf(6.5), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(3.5), cy-s.dpf(2.2), cx+s.dpf(3.5), cy-s.dpf(2.2), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(3.5), cy+s.dpf(0.4), cx+s.dpf(3.5), cy+s.dpf(0.4), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(3.5), cy+s.dpf(3.0), cx+s.dpf(1.5), cy+s.dpf(3.0), sw, icR, icG, icB, 1)

			case "translate":
				s.trMu.Lock()
				trActive := s.showTranslate && (len(s.translatedPatches) > 0 || s.translating)
				s.trMu.Unlock()
				if trActive {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 62, 42, 0.95, 7, 193, 96)
				} else if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				// WeChat-style Translate icon (A / 文 split badge)
				icR, icG, icB := byte(222), byte(224), byte(232)
				if trActive || hovered {
					icR, icG, icB = 7, 193, 96
				}
				sw := s.dpf(0.85)
				// Top-left "A" glyph
				drawAALine(buf, w, h, cx-5.8*s.dpiScale, cy+0.8*s.dpiScale, cx-3.2*s.dpiScale, cy-5.8*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-3.2*s.dpiScale, cy-5.8*s.dpiScale, cx-0.6*s.dpiScale, cy+0.8*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-4.8*s.dpiScale, cy-1.6*s.dpiScale, cx-1.6*s.dpiScale, cy-1.6*s.dpiScale, sw, icR, icG, icB, 1)
				// Bottom-right "文" strokes
				drawAALine(buf, w, h, cx+0.4*s.dpiScale, cy-0.5*s.dpiScale, cx+6.2*s.dpiScale, cy-0.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+3.3*s.dpiScale, cy-2.6*s.dpiScale, cx+3.3*s.dpiScale, cy-0.5*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+1.0*s.dpiScale, cy+5.8*s.dpiScale, cx+5.0*s.dpiScale, cy-0.2*s.dpiScale, sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+1.6*s.dpiScale, cy+0.4*s.dpiScale, cx+5.8*s.dpiScale, cy+5.8*s.dpiScale, sw, icR, icG, icB, 1)

			case "save":
				if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 52, 52, 62, 0.95, 72, 72, 84)
				}
				icR, icG, icB := byte(222), byte(224), byte(232)
				if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.9)
				drawAALine(buf, w, h, cx, cy-s.dpf(6.2), cx, cy+s.dpf(2.0), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(3.4), cy-s.dpf(1.2), cx, cy+s.dpf(2.4), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(3.4), cy-s.dpf(1.2), cx, cy+s.dpf(2.4), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(6.0), cy+s.dpf(2.5), cx-s.dpf(6.0), cy+s.dpf(5.8), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx-s.dpf(6.0), cy+s.dpf(5.8), cx+s.dpf(6.0), cy+s.dpf(5.8), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(6.0), cy+s.dpf(5.8), cx+s.dpf(6.0), cy+s.dpf(2.5), sw, icR, icG, icB, 1)

			case "cancel":
				if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 86, 36, 42, 0.95, 130, 54, 62)
				}
				icR, icG, icB := byte(232), byte(110), byte(116)
				if hovered {
					icR, icG, icB = 255, 255, 255
				}
				sw := s.dpf(0.95)
				drawAALine(buf, w, h, cx-s.dpf(4.8), cy-s.dpf(4.8), cx+s.dpf(4.8), cy+s.dpf(4.8), sw, icR, icG, icB, 1)
				drawAALine(buf, w, h, cx+s.dpf(4.8), cy-s.dpf(4.8), cx-s.dpf(4.8), cy+s.dpf(4.8), sw, icR, icG, icB, 1)

			case "done":
				if hovered {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 22, 163, 74, 0.95, 42, 198, 102)
				} else {
					drawRoundedCard(buf, w, h, bx, by, bw, bh, btnRad, 38, 42, 46, 0.95, 62, 68, 76)
				}
				ckR, ckG, ckB := byte(7), byte(193), byte(96)
				if hovered {
					ckR, ckG, ckB = 255, 255, 255
				}
				kx := float64(bx) + s.dpf(15.0)
				sw := s.dpf(1.05)
				drawAALine(buf, w, h, kx-s.dpf(4.6), cy+s.dpf(0.2), kx-s.dpf(1.2), cy+s.dpf(3.8), sw, ckR, ckG, ckB, 1)
				drawAALine(buf, w, h, kx-s.dpf(1.2), cy+s.dpf(3.8), kx+s.dpf(5.2), cy-s.dpf(3.6), sw, ckR, ckG, ckB, 1)
				drawGdiText(s.memDC, s.fontBtn, bx+s.dp(24), by, bw-s.dp(28), bh, "完成", 248, 248, 252, dtCenter|dtVCenter|dtSingleLine)
			}
		}

		// 6b. Render Color & Stroke-Size Sub-Toolbar when any drawing tool is active
		if s.subBarRect.Width() > 0 {
			sx := int(s.subBarRect.Left) - s.snap.originX
			sy := int(s.subBarRect.Top) - s.snap.originY
			sw := s.subBarRect.Width()
			sh := s.subBarRect.Height()
			_, _, _ = procGdiFlush.Call()
			drawRoundedCard(buf, w, h, sx, sy, sw, sh, s.dpf(7), 26, 26, 31, 0.96, 72, 72, 84)

			// Divider between 3 size dots and 6 color dots
			sDivX := sx + s.dp(90)
			for dy := sy + s.dp(8); dy < sy+sh-s.dp(8); dy++ {
				blendPixelBGRA(buf, w, h, sDivX, dy, 74, 74, 86, 0.9)
			}

			for i := range s.subBarBtns {
				sb := &s.subBarBtns[i]
				sbx := int(sb.rect.Left) - s.snap.originX
				sby := int(sb.rect.Top) - s.snap.originY
				sbw := sb.rect.Width()
				sbh := sb.rect.Height()
				scx := float64(sbx) + float64(sbw)/2.0
				scy := float64(sby) + float64(sbh)/2.0

				if len(sb.id) == 6 && sb.id[:5] == "size:" {
					lvl := int(sb.id[5] - '0')
					rads := []float64{2.5, 4.0, 5.6}
					active := s.sizeLevel == lvl
					if active {
						drawRoundedCard(buf, w, h, sbx, sby, sbw, sbh, s.dpf(5), 50, 52, 62, 0.95, 86, 88, 102)
					}
					dotR, dotG, dotB := byte(175), byte(178), byte(190)
					if active {
						dotR, dotG, dotB = 7, 193, 96
					}
					drawAAFilledCircle(buf, w, h, scx, scy, s.dpf(rads[lvl]), dotR, dotG, dotB, 1)
				} else if len(sb.id) == 7 && sb.id[:6] == "color:" {
					idx := int(sb.id[6] - '0')
					if idx >= 0 && idx < len(ssPalette) {
						col := ssPalette[idx]
						active := s.activeColor == col
						if active {
							drawAAFilledCircle(buf, w, h, scx, scy, s.dpf(8.2), 255, 255, 255, 1)
							drawAAFilledCircle(buf, w, h, scx, scy, s.dpf(6.6), 26, 26, 31, 1)
						}
						drawAAFilledCircle(buf, w, h, scx, scy, s.dpf(5.5), col.r, col.g, col.b, 1)
					}
				}
			}
		}

		// Sleek WeChat-style hover tooltip (only when sub-bar isn't occupying that space)
		if hoveredBtn != nil && s.subBarRect.Width() == 0 {
			var tip string
			switch hoveredBtn.id {
			case "rect":
				tip = "矩形"
			case "ellipse":
				tip = "椭圆"
			case "arrow":
				tip = "箭头"
			case "pen":
				tip = "画笔"
			case "text":
				tip = "文字"
			case "ocr":
				tip = "提取文字"
			case "translate":
				tip = "AI 翻译"
			case "undo":
				if len(s.annotations) > 0 {
					tip = "撤销 (Ctrl+Z)"
				} else {
					tip = "重新框选"
				}
			case "save":
				tip = "保存 (Ctrl+S)"
			case "cancel":
				tip = "退出 (Esc)"
			case "done":
				tip = "复制完成 (Enter)"
			}
			if tip != "" {
				tipW := s.dp(len([]rune(tip))*11 + 20)
				if minTW := s.dp(64); tipW < minTW {
					tipW = minTW
				}
				tipH := s.dp(24)
				hbCenter := int(hoveredBtn.rect.Left+hoveredBtn.rect.Right)/2 - s.snap.originX
				tipX := hbCenter - tipW/2
				tipY := ty + th + s.dp(6)
				if tipY+tipH > h-s.dp(6) {
					tipY = ty - tipH - s.dp(6)
				}
				if tipX < s.dp(6) {
					tipX = s.dp(6)
				}
				if tipX+tipW > w-s.dp(6) {
					tipX = w - tipW - s.dp(6)
				}
				_, _, _ = procGdiFlush.Call()
				drawRoundedCard(buf, w, h, tipX, tipY, tipW, tipH, s.dpf(6), 18, 18, 22, 0.94, 70, 70, 82)
				drawGdiText(s.memDC, s.fontLoupe, tipX, tipY, tipW, tipH, tip, 236, 238, 246, dtCenter|dtVCenter|dtSingleLine)
			}
		}
	}

	// 7. Live pixel magnifier loupe during hover, drag-select, and edge resize (exact WeChat feel!)
	if s.phase == ssPhaseHover || s.phase == ssPhaseSelecting || s.phase == ssPhaseResizing {
		_, _, _ = procGdiFlush.Call()
		s.drawMagnifier(buf, w, h, s.cursorX-s.snap.originX, s.cursorY-s.snap.originY, active)
	}

	// 8. Blit finished frame to screen immediately (zero flicker)
	winDC, _, _ := procGetDC.Call(s.hwnd)
	if winDC != 0 {
		_, _, _ = procBitBlt.Call(winDC, 0, 0, uintptr(w), uintptr(h), s.memDC, 0, 0, srccopy)
		_, _, _ = procReleaseDC.Call(s.hwnd, winDC)
	}
}

func (s *screenshotSession) triggerInlineTranslate() {
	if s.closing || s.onTranslate == nil {
		return
	}
	s.commitTextInput()
	s.trMu.Lock()
	if s.translating {
		s.trMu.Unlock()
		return
	}
	// If already translated for this selection, toggle overlay visibility directly
	if len(s.translatedPatches) > 0 {
		s.showTranslate = !s.showTranslate
		s.translateErr = ""
		s.trMu.Unlock()
		s.renderFrame()
		return
	}
	s.translating = true
	s.showTranslate = true
	s.translateErr = ""
	s.trMu.Unlock()
	s.renderFrame()

	pngBytes, imgW, imgH := encodeSnapshotRectToPNG(s.snap, s.selRect)
	selCopy := s.selRect
	snapCopy := s.snap
	hwndCopy := s.hwnd
	cb := s.onTranslate

	go func() {
		lines, errMsg := cb(pngBytes, imgW, imgH)
		var patches []ssTranslatedPatch
		if errMsg == "" {
			for _, ln := range lines {
				txt := strings.TrimSpace(ln.TranslatedText)
				if txt == "" {
					continue
				}
				rx := int(math.Round(ln.X))
				ry := int(math.Round(ln.Y))
				rw := int(math.Round(ln.Width))
				rh := int(math.Round(ln.Height))
				bgR, bgG, bgB, fgR, fgG, fgB := sampleSnapPatchColors(snapCopy, selCopy, rx, ry, rw, rh)
				patches = append(patches, ssTranslatedPatch{
					x: rx, y: ry, w: rw, h: rh,
					bgR: bgR, bgG: bgG, bgB: bgB,
					fgR: fgR, fgG: fgG, fgB: fgB,
					text: txt,
				})
			}
			if len(patches) == 0 {
				errMsg = "未检测到可翻译文字"
			}
		}

		s.trMu.Lock()
		s.translating = false
		s.translateErr = errMsg
		s.translatedPatches = patches
		s.showTranslate = len(patches) > 0
		s.trMu.Unlock()

		if hwndCopy != 0 {
			_, _, _ = procPostMessageW.Call(hwndCopy, wmTranslateDone, 0, 0)
		}
	}()
}

func (s *screenshotSession) finishCopy() {
	if s.closing {
		return
	}
	s.commitTextInput()
	s.closing = true
	s.trMu.Lock()
	hasTr := s.showTranslate && len(s.translatedPatches) > 0
	s.trMu.Unlock()
	if len(s.annotations) > 0 || hasTr {
		s.copyAnnotatedToClipboard()
	} else {
		copySnapshotRectToClipboard(s.snap, s.selRect)
	}
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procDestroyWindow.Call(s.hwnd)
}

func (s *screenshotSession) finishOCR(mode string) {
	if s.closing {
		return
	}
	s.commitTextInput()
	var pngBytes []byte
	var imgW, imgH int
	if len(s.annotations) > 0 {
		pngBytes, imgW, imgH = s.encodeAnnotatedPNG()
	} else {
		pngBytes, imgW, imgH = encodeSnapshotRectToPNG(s.snap, s.selRect)
	}
	cb := s.onOCR
	s.closing = true
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procDestroyWindow.Call(s.hwnd)
	if cb != nil && len(pngBytes) > 0 {
		go cb(pngBytes, imgW, imgH, mode)
	}
}

func (s *screenshotSession) finishSave() {
	if s.closing || s.savingDialog {
		return
	}
	s.commitTextInput()
	s.savingDialog = true
	_, _, _ = procReleaseCapture.Call()
	// Hide overlay while Windows Save File dialog is open so user sees their desktop cleanly
	_, _, _ = procShowWindow.Call(s.hwnd, swHide)
	var saved bool
	s.trMu.Lock()
	hasTr := s.showTranslate && len(s.translatedPatches) > 0
	s.trMu.Unlock()
	if len(s.annotations) > 0 || hasTr {
		saved = s.saveAnnotatedPNGDialog()
	} else {
		saved = saveSnapshotRectToPNG(0, s.snap, s.selRect)
	}
	s.savingDialog = false
	if saved {
		s.closing = true
		_, _, _ = procDestroyWindow.Call(s.hwnd)
	} else {
		// User cancelled save dialog -> restore screenshot overlay so they can still copy/retry
		_, _, _ = procShowWindow.Call(s.hwnd, swShow)
		_, _, _ = procSetForegroundWindow.Call(s.hwnd)
		s.renderFrame()
	}
}

func (s *screenshotSession) cancel() {
	if s.closing {
		return
	}
	s.closing = true
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procDestroyWindow.Call(s.hwnd)
}

func screenshotWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	s := activeScreenshot
	switch message {
	case wmCtlColorEd:
		if s != nil && s.editHwnd != 0 && lParam == s.editHwnd {
			c := s.activeColor
			colRef := uintptr(uint32(c.r) | (uint32(c.g) << 8) | (uint32(c.b) << 16))
			_, _, _ = procSetTextColor.Call(wParam, colRef)
			_, _, _ = procSetBkColor.Call(wParam, uintptr(uint32(30)|(uint32(30)<<8)|(uint32(36)<<16)))
			if s.editBrush != 0 {
				return s.editBrush
			}
		}

	case wmTranslateDone:
		if s != nil && !s.closing {
			s.renderFrame()
		}
		return 0

	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if s != nil && hdc != 0 && s.memDC != 0 {
			_, _, _ = procBitBlt.Call(hdc, 0, 0, uintptr(s.snap.width), uintptr(s.snap.height), s.memDC, 0, 0, srccopy)
		}
		_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmSetCursor:
		if s != nil && !s.closing {
			if cx, cy, ok := GetCursorPoint(); ok {
				s.setCursorForPoint(cx, cy)
				return 1
			}
		}
	case wmMouseMove:
		if s == nil || s.closing || s.savingDialog {
			return 0
		}
		cx, cy, ok := GetCursorPoint()
		if !ok {
			return 0
		}
		s.cursorX, s.cursorY = cx, cy
		b := s.bounds()

		switch s.phase {
		case ssPhaseHover:
			s.hoverRect = s.findAutoWindowRect(cx, cy)
		case ssPhaseSelecting:
			if math.Abs(float64(cx-s.dragStartX)) >= 4 || math.Abs(float64(cy-s.dragStartY)) >= 4 {
				s.draggedFar = true
			}
			if s.draggedFar {
				s.selRect = normWinRect(s.dragStartX, s.dragStartY, cx, cy, b)
			} else {
				s.selRect = s.hoverRect
			}
		case ssPhaseSelected:
			s.hoveredBtnID = ""
			for _, btn := range s.toolbarBtns {
				if ptInRect(cx, cy, btn.rect) {
					s.hoveredBtnID = btn.id
					break
				}
			}
		case ssPhaseMoving:
			dx := cx - s.dragStartX
			dy := cy - s.dragStartY
			rw := s.moveOrigSel.Width()
			rh := s.moveOrigSel.Height()
			nl := int(s.moveOrigSel.Left) + dx
			nt := int(s.moveOrigSel.Top) + dy
			if nl < int(b.Left) {
				nl = int(b.Left)
			}
			if nt < int(b.Top) {
				nt = int(b.Top)
			}
			if nl+rw > int(b.Right) {
				nl = int(b.Right) - rw
			}
			if nt+rh > int(b.Bottom) {
				nt = int(b.Bottom) - rh
			}
			s.selRect = WinRect{Left: int32(nl), Top: int32(nt), Right: int32(nl + rw), Bottom: int32(nt + rh)}
			s.computeToolbarLayout()
		case ssPhaseEditAnn:
			if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
				if s.editAnnHandle == annHandleMove {
					dx := cx - s.dragStartX
					dy := cy - s.dragStartY
					s.annotations[s.selectedAnnIdx] = translateAnnotation(s.editAnnOrig, dx, dy)
				} else {
					s.annotations[s.selectedAnnIdx] = resizeAnnotation(s.editAnnOrig, s.editAnnHandle, cx, cy)
				}
			}
		case ssPhaseDrawing:
			if s.drawingAnn != nil {
				if s.drawingAnn.tool == toolPen {
					n := len(s.drawingAnn.points)
					if n == 0 || math.Hypot(float64(cx-s.drawingAnn.points[n-1].x), float64(cy-s.drawingAnn.points[n-1].y)) >= 2.0 {
						s.drawingAnn.points = append(s.drawingAnn.points, ssPoint{x: cx, y: cy})
					}
				} else {
					s.drawingAnn.x1 = cx
					s.drawingAnn.y1 = cy
				}
			}
		case ssPhaseResizing:
			l := int(s.moveOrigSel.Left)
			t := int(s.moveOrigSel.Top)
			r := int(s.moveOrigSel.Right)
			bt := int(s.moveOrigSel.Bottom)
			switch s.activeHandle {
			case handleTL:
				l, t = cx, cy
			case handleT:
				t = cy
			case handleTR:
				r, t = cx, cy
			case handleR:
				r = cx
			case handleBR:
				r, bt = cx, cy
			case handleB:
				bt = cy
			case handleBL:
				l, bt = cx, cy
			case handleL:
				l = cx
			}
			s.selRect = normWinRect(l, t, r, bt, b)
		}
		s.setCursorForPoint(cx, cy)
		s.renderFrame()
		return 0

	case wmLButtonDown:
		if s == nil || s.closing || s.savingDialog {
			return 0
		}
		cx, cy, ok := GetCursorPoint()
		if !ok {
			return 0
		}
		s.cursorX, s.cursorY = cx, cy

		if s.phase == ssPhaseHover {
			s.dragStartX, s.dragStartY = cx, cy
			s.draggedFar = false
			s.selRect = s.hoverRect
			s.phase = ssPhaseSelecting
			_, _, _ = procSetCapture.Call(hwnd)
			s.renderFrame()
			return 0
		}

		if s.phase == ssPhaseSelected {
			// Check color/size sub-toolbar clicks first
			for _, sb := range s.subBarBtns {
				if ptInRect(cx, cy, sb.rect) {
					if len(sb.id) == 6 && sb.id[:5] == "size:" {
						s.sizeLevel = int(sb.id[5] - '0')
						if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
							s.annotations[s.selectedAnnIdx].sizeLevel = s.sizeLevel
							if s.annotations[s.selectedAnnIdx].tool == toolText {
								tw, th := measureAnnotationText(s.memDC, s.annotations[s.selectedAnnIdx].text, s.sizeLevel, s.dpiScale)
								s.annotations[s.selectedAnnIdx].textW = tw
								s.annotations[s.selectedAnnIdx].textH = th
							}
						}
					} else if len(sb.id) == 7 && sb.id[:6] == "color:" {
						idx := int(sb.id[6] - '0')
						if idx >= 0 && idx < len(ssPalette) {
							s.activeColor = ssPalette[idx]
							if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
								s.annotations[s.selectedAnnIdx].color = s.activeColor
							}
						}
					}
					s.renderFrame()
					return 0
				}
			}

			// Check main floating toolbar clicks
			for _, btn := range s.toolbarBtns {
				if ptInRect(cx, cy, btn.rect) {
					s.commitTextInput()
					toggleTool := func(t ssTool) {
						if s.activeTool == t {
							s.activeTool = toolNone
						} else {
							s.activeTool = t
						}
						s.computeToolbarLayout()
						s.renderFrame()
					}
					switch btn.id {
					case "rect":
						toggleTool(toolRect)
					case "ellipse":
						toggleTool(toolEllipse)
					case "arrow":
						toggleTool(toolArrow)
					case "pen":
						toggleTool(toolPen)
					case "text":
						toggleTool(toolText)
					case "undo":
						if len(s.annotations) > 0 {
							s.annotations = s.annotations[:len(s.annotations)-1]
							if s.selectedAnnIdx >= len(s.annotations) {
								s.selectedAnnIdx = -1
							}
							s.renderFrame()
						} else {
							s.activeTool = toolNone
							s.selectedAnnIdx = -1
							s.phase = ssPhaseHover
							s.selRect = WinRect{}
							s.toolbarRect = WinRect{}
							s.toolbarBtns = nil
							s.subBarRect = WinRect{}
							s.subBarBtns = nil
							s.hoveredBtnID = ""
							s.hoverRect = s.findAutoWindowRect(cx, cy)
							s.setCursorForPoint(cx, cy)
							s.renderFrame()
						}
					case "ocr":
						s.finishOCR("ocr")
					case "translate":
						s.triggerInlineTranslate()
					case "done":
						s.finishCopy()
					case "save":
						s.finishSave()
					case "cancel":
						s.cancel()
					}
					return 0
				}
			}

			// If user was typing text, clicking outside commits the text annotation first
			if s.editHwnd != 0 {
				s.commitTextInput()
				return 0
			}

			// 1. Check 4-corner / endpoint handles of currently selected annotation layer
			if s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
				if ah := s.annotations[s.selectedAnnIdx].hitTestHandle(cx, cy, s.dpiScale); ah != annHandleNone {
					s.editAnnHandle = ah
					s.editAnnOrig = cloneAnnotation(s.annotations[s.selectedAnnIdx])
					s.dragStartX, s.dragStartY = cx, cy
					s.phase = ssPhaseEditAnn
					_, _, _ = procSetCapture.Call(hwnd)
					s.renderFrame()
					return 0
				}
			}

			// 2. Check clicking any existing annotation layer body (topmost first) -> select & drag-move!
			for i := len(s.annotations) - 1; i >= 0; i-- {
				if s.annotations[i].hitTestBody(cx, cy, s.dpiScale, i == s.selectedAnnIdx) {
					s.selectedAnnIdx = i
					s.editAnnHandle = annHandleMove
					s.editAnnOrig = cloneAnnotation(s.annotations[i])
					s.dragStartX, s.dragStartY = cx, cy
					s.phase = ssPhaseEditAnn
					_, _, _ = procSetCapture.Call(hwnd)
					s.renderFrame()
					return 0
				}
			}

			// Clicked empty area -> deselect any previously selected annotation layer
			s.selectedAnnIdx = -1

			// 3. If a drawing/text tool is active and click is inside selection, draw/annotate!
			if s.activeTool != toolNone && ptInRect(cx, cy, s.selRect) {
				if s.activeTool == toolText {
					s.startTextInput(cx, cy)
					return 0
				}
				ann := ssAnnotation{
					tool:      s.activeTool,
					color:     s.activeColor,
					sizeLevel: s.sizeLevel,
					x0:        cx,
					y0:        cy,
					x1:        cx,
					y1:        cy,
				}
				if s.activeTool == toolPen {
					ann.points = []ssPoint{{x: cx, y: cy}}
				}
				s.drawingAnn = &ann
				s.phase = ssPhaseDrawing
				_, _, _ = procSetCapture.Call(hwnd)
				s.renderFrame()
				return 0
			}

			// Check resize handles or selection body drag
			h := s.hitTestHandle(cx, cy)
			if h == handleBody {
				s.dragStartX, s.dragStartY = cx, cy
				s.moveOrigSel = s.selRect
				s.phase = ssPhaseMoving
				_, _, _ = procSetCapture.Call(hwnd)
				return 0
			}
			if h != handleNone {
				s.activeHandle = h
				s.moveOrigSel = s.selRect
				s.phase = ssPhaseResizing
				_, _, _ = procSetCapture.Call(hwnd)
				s.renderFrame()
				return 0
			}
		}
		return 0

	case wmLButtonUpEx:
		if s == nil || s.closing {
			return 0
		}
		_, _, _ = procReleaseCapture.Call()
		if s.phase == ssPhaseSelecting {
			if !s.draggedFar {
				// Single click locks onto the auto-highlighted window (WeChat behavior!)
				s.selRect = s.hoverRect
			}
			if s.selRect.Width() >= 4 && s.selRect.Height() >= 4 {
				s.phase = ssPhaseSelected
				s.computeToolbarLayout()
			} else {
				s.phase = ssPhaseHover
			}
			s.renderFrame()
		} else if s.phase == ssPhaseEditAnn {
			s.editAnnHandle = annHandleNone
			s.phase = ssPhaseSelected
			s.renderFrame()
		} else if s.phase == ssPhaseDrawing {
			if s.drawingAnn != nil {
				ann := *s.drawingAnn
				s.drawingAnn = nil
				if ann.tool == toolPen || math.Abs(float64(ann.x1-ann.x0)) >= 3 || math.Abs(float64(ann.y1-ann.y0)) >= 3 {
					s.annotations = append(s.annotations, ann)
					s.selectedAnnIdx = len(s.annotations) - 1
				}
			}
			s.phase = ssPhaseSelected
			s.renderFrame()
		} else if s.phase == ssPhaseMoving || s.phase == ssPhaseResizing {
			s.trMu.Lock()
			s.translatedPatches = nil
			s.showTranslate = false
			s.translateErr = ""
			s.trMu.Unlock()
			s.phase = ssPhaseSelected
			s.activeHandle = handleNone
			s.computeToolbarLayout()
			s.renderFrame()
		}
		return 0

	case wmLButtonDbl:
		// Double-clicking inside locked selection copies immediately (when not annotating)
		if s != nil && !s.closing && s.phase == ssPhaseSelected && s.activeTool == toolNone {
			if cx, cy, ok := GetCursorPoint(); ok && ptInRect(cx, cy, s.selRect) && !ptInRect(cx, cy, s.toolbarRect) {
				s.finishCopy()
			}
		}
		return 0

	case wmRButtonDown:
		if s == nil || s.closing {
			return 0
		}
		if s.phase == ssPhaseSelected || s.phase == ssPhaseSelecting {
			// Right-click while selected resets back to window hover-select (WeChat behavior!)
			_, _, _ = procReleaseCapture.Call()
			s.phase = ssPhaseHover
			s.toolbarRect = WinRect{}
			s.toolbarBtns = nil
			if cx, cy, ok := GetCursorPoint(); ok {
				s.cursorX, s.cursorY = cx, cy
				s.hoverRect = s.findAutoWindowRect(cx, cy)
			}
			s.renderFrame()
		} else {
			s.cancel()
		}
		return 0

	case wmKeyDown:
		if s == nil || s.closing {
			return 0
		}
		ctrlDown := func() bool {
			st, _, _ := procGetAsyncKeyState.Call(vkControl)
			return (st & 0x8000) != 0
		}
		shiftDown := func() bool {
			st, _, _ := procGetAsyncKeyState.Call(vkShift)
			return (st & 0x8000) != 0
		}

		switch uint32(wParam) {
		case vkEscape:
			s.cancel()
		case vkReturn:
			if s.phase == ssPhaseSelected {
				s.finishCopy()
			} else if s.phase == ssPhaseHover && s.hoverRect.Width() > 0 {
				s.selRect = s.hoverRect
				s.finishCopy()
			}
		case 'C':
			if ctrlDown() && s.phase == ssPhaseSelected {
				s.finishCopy()
			}
		case 'O':
			if s.phase == ssPhaseSelected {
				s.finishOCR("ocr")
			}
		case 0x2E, 0x08: // VK_DELETE or VK_BACK deletes selected annotation layer
			if s.phase == ssPhaseSelected && s.editHwnd == 0 && s.selectedAnnIdx >= 0 && s.selectedAnnIdx < len(s.annotations) {
				s.annotations = append(s.annotations[:s.selectedAnnIdx], s.annotations[s.selectedAnnIdx+1:]...)
				s.selectedAnnIdx = -1
				s.renderFrame()
			}
		case 'Z':
			if ctrlDown() && s.phase == ssPhaseSelected && len(s.annotations) > 0 {
				s.annotations = s.annotations[:len(s.annotations)-1]
				if s.selectedAnnIdx >= len(s.annotations) {
					s.selectedAnnIdx = -1
				}
				s.renderFrame()
			}
		case 'S':
			if ctrlDown() && s.phase == ssPhaseSelected {
				s.finishSave()
			}
		case vkLeft, vkRight, vkUp, vkDown:
			if s.phase == ssPhaseSelected {
				step := int32(1)
				if shiftDown() {
					step = 10
				}
				b := s.bounds()
				switch uint32(wParam) {
				case vkLeft:
					if s.selRect.Left-step >= b.Left {
						s.selRect.Left -= step
						s.selRect.Right -= step
					}
				case vkRight:
					if s.selRect.Right+step <= b.Right {
						s.selRect.Left += step
						s.selRect.Right += step
					}
				case vkUp:
					if s.selRect.Top-step >= b.Top {
						s.selRect.Top -= step
						s.selRect.Bottom -= step
					}
				case vkDown:
					if s.selRect.Bottom+step <= b.Bottom {
						s.selRect.Top += step
						s.selRect.Bottom += step
					}
				}
				s.computeToolbarLayout()
				s.renderFrame()
			}
		}
		return 0

	case wmTimer:
		if s != nil && !s.closing && !s.savingDialog && wParam == ssEscTimerID {
			if s.editHwnd != 0 {
				// While typing text in EDIT control, Enter commits text and Esc cancels just the text box
				entSt, _, _ := procGetAsyncKeyState.Call(vkReturn)
				if (entSt & 0x8000) != 0 {
					s.commitTextInput()
					return 0
				}
				escSt, _, _ := procGetAsyncKeyState.Call(vkEscape)
				if (escSt & 0x8000) != 0 {
					s.cancelTextInput()
					return 0
				}
				return 0
			}
			st, _, _ := procGetAsyncKeyState.Call(vkEscape)
			if (st & 0x8000) != 0 {
				s.cancel()
			}
		}
		return 0

	case wmDestroy:
		if s != nil {
			if s.editFont != 0 {
				_, _, _ = procDeleteObject.Call(s.editFont)
				s.editFont = 0
			}
			if s.editBrush != 0 {
				_, _, _ = procDeleteObject.Call(s.editBrush)
				s.editBrush = 0
			}
		}
		_, _, _ = procKillTimer.Call(hwnd, ssEscTimerID)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// StartScreenScreenshot launches the native WeChat-style screenshot overlay.
func StartScreenScreenshot() {
	StartScreenScreenshotWithCallbacks(nil, nil)
}

// StartScreenScreenshotWithCallbacks launches the native WeChat-style screenshot overlay
// with an OCR window callback and an inline in-selection AI translation callback.
func StartScreenScreenshotWithCallbacks(
	onOCR func(pngBytes []byte, w, h int, mode string),
	onTranslate func(pngBytes []byte, w, h int) ([]OCRLine, string),
) {
	if !screenshotRunning.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer screenshotRunning.Store(false)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		restoreDPI := setThreadPerMonitorDPIAwareV2()
		defer restoreDPI()

		// 1. Capture entire virtual desktop & enumerate visible windows BEFORE overlay appears
		snap, err := captureVirtualScreen()
		if err != nil {
			return
		}
		bounds := WinRect{
			Left:   int32(snap.originX),
			Top:    int32(snap.originY),
			Right:  int32(snap.originX + snap.width),
			Bottom: int32(snap.originY + snap.height),
		}
		winRects := enumerateVisibleWindowRects(bounds)

		// Pre-compute dimmed background once for instant 144fps frame redraws
		dimBGRA := make([]byte, len(snap.bgra))
		for i := 0; i < len(snap.bgra); i += 4 {
			dimBGRA[i] = byte(int(snap.bgra[i]) * 128 / 255)
			dimBGRA[i+1] = byte(int(snap.bgra[i+1]) * 128 / 255)
			dimBGRA[i+2] = byte(int(snap.bgra[i+2]) * 128 / 255)
			dimBGRA[i+3] = 255
		}

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("AreoScreenshotOverlayClass")

		screenshotRegOnce.Do(func() {
			wc := wndClassExW{
				CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				Style:         csDblClks,
				LpfnWndProc:   syscall.NewCallback(screenshotWndProc),
				HInstance:     hInst,
				LpszClassName: className,
			}
			_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		})

		// Prepare offscreen 32-bit DIB section matching the virtual desktop
		screenDC, _, _ := procGetDC.Call(0)
		if screenDC == 0 {
			return
		}
		memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
		_, _, _ = procReleaseDC.Call(0, screenDC)
		if memDC == 0 {
			return
		}
		defer procDeleteDC.Call(memDC)

		var bmi bitmapInfoHeader
		bmi.BiSize = uint32(unsafe.Sizeof(bmi))
		bmi.BiWidth = int32(snap.width)
		bmi.BiHeight = -int32(snap.height)
		bmi.BiPlanes = 1
		bmi.BiBitCount = 32
		bmi.BiCompression = biRGB

		var rawBits unsafe.Pointer
		memBmp, _, _ := procCreateDIBSection.Call(
			memDC,
			uintptr(unsafe.Pointer(&bmi)),
			dibRGBColors,
			uintptr(unsafe.Pointer(&rawBits)),
			0,
			0,
		)
		if memBmp == 0 || rawBits == nil {
			return
		}
		defer procDeleteObject.Call(memBmp)
		oldBmp, _, _ := procSelectObject.Call(memDC, memBmp)
		defer procSelectObject.Call(memDC, oldBmp)

		titlePtr, _ := syscall.UTF16PtrFromString("Areo DeskTop Screenshot")
		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(titlePtr)),
			wsPopup|wsVisible|wsClipChildren,
			uintptr(snap.originX),
			uintptr(snap.originY),
			uintptr(snap.width),
			uintptr(snap.height),
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			return
		}

		// Query real monitor DPI scale so toolbar, icons, handles & ClearType fonts match desktop scaling
		dpiScale := 1.0
		if procGetDpiForWindow.Find() == nil {
			if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi >= 96 {
				dpiScale = float64(dpi) / 96.0
			}
		}
		if dpiScale < 1.0 {
			dpiScale = 1.0
		} else if dpiScale > 3.0 {
			dpiScale = 3.0
		}

		// Create crisp DPI-scaled ClearType native Windows UI fonts once for the entire session
		fontDim := createUIFont(-int32(math.Round(13*dpiScale)), 600, "Microsoft YaHei UI")
		fontBtn := createUIFont(-int32(math.Round(14*dpiScale)), 600, "Microsoft YaHei UI")
		fontLoupe := createUIFont(-int32(math.Round(12*dpiScale)), 500, "Microsoft YaHei UI")
		defer func() {
			if fontDim != 0 {
				_, _, _ = procDeleteObject.Call(fontDim)
			}
			if fontBtn != 0 {
				_, _, _ = procDeleteObject.Call(fontBtn)
			}
			if fontLoupe != 0 {
				_, _, _ = procDeleteObject.Call(fontLoupe)
			}
		}()

		cx, cy, ok := GetCursorPoint()
		if !ok {
			cx = snap.originX + snap.width/2
			cy = snap.originY + snap.height/2
		}

		session := &screenshotSession{
			snap:      snap,
			dimBGRA:   dimBGRA,
			winRects:  winRects,
			hwnd:      hwnd,
			memDC:     memDC,
			memBmp:    memBmp,
			memOldBmp: oldBmp,
			frameBits: unsafe.Slice((*byte)(rawBits), snap.width*snap.height*4),
			fontDim:   fontDim,
			fontBtn:   fontBtn,
			fontLoupe: fontLoupe,
			dpiScale:       dpiScale,
			phase:          ssPhaseHover,
			cursorX:        cx,
			cursorY:        cy,
			onOCR:          onOCR,
			onTranslate:    onTranslate,
			activeColor:    ssPalette[0], // WeChat signature red default
			sizeLevel:      1,            // Medium stroke default
			selectedAnnIdx: -1,
		}
		session.hoverRect = session.findAutoWindowRect(cx, cy)
		activeScreenshot = session
		defer func() {
			activeScreenshot = nil
		}()

		// Force keyboard focus onto screenshot overlay (reliable even when triggered via global hotkey)
		fgHwnd, _, _ := procGetForegroundWindow.Call()
		fgTID := uintptr(0)
		if fgHwnd != 0 {
			fgTID, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
		}
		curTID, _, _ := procGetCurrentThreadId.Call()
		attached := false
		if fgTID != 0 && curTID != 0 && fgTID != curTID {
			okAttach, _, _ := procAttachThreadInput.Call(curTID, fgTID, 1)
			attached = okAttach != 0
		}
		_, _, _ = procAllowSetForegroundWindow.Call(^uintptr(0))
		_, _, _ = procBringWindowToTop.Call(hwnd)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
		_, _, _ = procSetActiveWindow.Call(hwnd)
		_, _, _ = procSetFocus.Call(hwnd)
		if attached {
			_, _, _ = procAttachThreadInput.Call(curTID, fgTID, 0)
		}
		// 35ms Esc watchdog guarantees Esc exits instantaneously in any phase (even mid-drag)
		_, _, _ = procSetTimer.Call(hwnd, ssEscTimerID, 35, 0)
		session.setCursorForPoint(cx, cy)
		session.renderFrame()

		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}
