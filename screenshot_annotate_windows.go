//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procSetBkColor           = gdi32.NewProc("SetBkColor")
)

const (
	wsChild       = 0x40000000
	wsBorder      = 0x00800000
	esAutoHScroll = 0x0080
	wmSetFont     = 0x0030
	wmCtlColorEd  = 0x0133
)

func (s *screenshotSession) startTextInput(sx, sy int) {
	s.commitTextInput()
	if s.hwnd == 0 {
		return
	}
	lx := sx - s.snap.originX
	ly := sy - s.snap.originY
	maxW := int(s.selRect.Right) - sx - s.dp(6)
	boxW := s.dp(220)
	if boxW > maxW {
		boxW = maxW
	}
	if boxW < s.dp(80) {
		boxW = s.dp(80)
	}
	boxH := s.dp(34)
	if s.sizeLevel == 2 {
		boxH = s.dp(44)
	} else if s.sizeLevel == 0 {
		boxH = s.dp(28)
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	cls, _ := syscall.UTF16PtrFromString("EDIT")
	empty, _ := syscall.UTF16PtrFromString("")
	editHwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(empty)),
		wsChild|wsVisible|wsBorder|esAutoHScroll,
		uintptr(lx),
		uintptr(ly),
		uintptr(boxW),
		uintptr(boxH),
		s.hwnd,
		0,
		hInst,
		0,
	)
	if editHwnd == 0 {
		return
	}
	font := createUIFont(textFontSizeForLevel(s.sizeLevel, s.dpiScale), 600, "Microsoft YaHei UI")
	if font != 0 {
		_, _, _ = procSendMessageW.Call(editHwnd, wmSetFont, font, 1)
	}
	if s.editBrush == 0 {
		// Dark semi-solid edit background matching overlay (#1E1E24)
		s.editBrush, _, _ = procCreateSolidBrush.Call(uintptr(uint32(30) | (uint32(30) << 8) | (uint32(36) << 16)))
	}
	s.editHwnd = editHwnd
	s.editFont = font
	s.editX = sx
	s.editY = sy
	_, _, _ = procSetFocus.Call(editHwnd)
}

func (s *screenshotSession) commitTextInput() {
	if s.editHwnd == 0 {
		return
	}
	n, _, _ := procGetWindowTextLengthW.Call(s.editHwnd)
	if n > 0 {
		buf := make([]uint16, n+2)
		_, _, _ = procGetWindowTextW.Call(s.editHwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		txt := strings.TrimSpace(syscall.UTF16ToString(buf))
		if txt != "" {
			s.annotations = append(s.annotations, ssAnnotation{
				tool:      toolText,
				color:     s.activeColor,
				sizeLevel: s.sizeLevel,
				x0:        s.editX + s.dp(3),
				y0:        s.editY + s.dp(2),
				text:      txt,
			})
		}
	}
	_, _, _ = procDestroyWindow.Call(s.editHwnd)
	s.editHwnd = 0
	if s.editFont != 0 {
		_, _, _ = procDeleteObject.Call(s.editFont)
		s.editFont = 0
	}
	_, _, _ = procSetFocus.Call(s.hwnd)
	s.renderFrame()
}

func (s *screenshotSession) cancelTextInput() {
	if s.editHwnd == 0 {
		return
	}
	_, _, _ = procDestroyWindow.Call(s.editHwnd)
	s.editHwnd = 0
	if s.editFont != 0 {
		_, _, _ = procDeleteObject.Call(s.editFont)
		s.editFont = 0
	}
	_, _, _ = procSetFocus.Call(s.hwnd)
	s.renderFrame()
}

type ssTool int

const (
	toolNone ssTool = iota
	toolRect
	toolEllipse
	toolArrow
	toolPen
	toolText
)

type ssColor struct {
	r, g, b byte
}

var ssPalette = []ssColor{
	{239, 68, 68},  // Red (WeChat default)
	{250, 204, 21}, // Yellow
	{34, 197, 94},  // Green
	{0, 122, 255},  // Blue
	{255, 255, 255},// White
	{24, 24, 27},   // Black
}

type ssPoint struct {
	x, y int
}

type ssAnnotation struct {
	tool      ssTool
	color     ssColor
	sizeLevel int // 0=small, 1=medium, 2=large
	x0, y0    int // screen coordinates
	x1, y1    int // screen coordinates
	points    []ssPoint
	text      string
}

func strokeHalfWidthForLevel(level int, dpiScale float64) float64 {
	base := 1.6
	switch level {
	case 0:
		base = 1.15
	case 2:
		base = 2.8
	}
	return base * dpiScale
}

func textFontSizeForLevel(level int, dpiScale float64) int32 {
	base := 22.0
	switch level {
	case 0:
		base = 16.0
	case 2:
		base = 30.0
	}
	return -int32(math.Round(base * dpiScale))
}

// drawAAFilledCircle draws a smooth anti-aliased solid disk.
func drawAAFilledCircle(buf []byte, w, h int, cx, cy, rad float64, r, g, b byte, alpha float64) {
	minX := int(math.Floor(cx - rad - 1.5))
	maxX := int(math.Ceil(cx + rad + 1.5))
	minY := int(math.Floor(cy - rad - 1.5))
	maxY := int(math.Ceil(cy + rad + 1.5))
	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= w || py < 0 || py >= h {
				continue
			}
			dist := math.Hypot(float64(px)+0.5-cx, float64(py)+0.5-cy)
			cov := clampF(rad+0.5-dist, 0, 1) * alpha
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

// drawAAEllipseStroke draws a smooth anti-aliased hollow ellipse bounded by (x0,y0)-(x1,y1).
func drawAAEllipseStroke(buf []byte, w, h int, clip WinRect, x0, y0, x1, y1, strokeHalf float64, r, g, b byte) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	rx := (x1 - x0) / 2.0
	ry := (y1 - y0) / 2.0
	if rx < 1.5 || ry < 1.5 {
		return
	}
	cx := (x0 + x1) / 2.0
	cy := (y0 + y1) / 2.0

	minX := int(math.Max(float64(clip.Left), math.Floor(x0-strokeHalf-2)))
	maxX := int(math.Min(float64(clip.Right-1), math.Ceil(x1+strokeHalf+2)))
	minY := int(math.Max(float64(clip.Top), math.Floor(y0-strokeHalf-2)))
	maxY := int(math.Min(float64(clip.Bottom-1), math.Ceil(y1+strokeHalf+2)))

	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= w || py < 0 || py >= h {
				continue
			}
			dx := float64(px) + 0.5 - cx
			dy := float64(py) + 0.5 - cy
			// First-order implicit distance approximation for ellipse: |f(x,y)| / |grad f(x,y)|
			nx := dx / rx
			ny := dy / ry
			f := nx*nx + ny*ny - 1.0
			gx := 2.0 * dx / (rx * rx)
			gy := 2.0 * dy / (ry * ry)
			gLen := math.Hypot(gx, gy)
			if gLen < 1e-6 {
				continue
			}
			dist := math.Abs(f) / gLen
			cov := clampF(strokeHalf+0.5-dist, 0, 1)
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

func drawAALineClipped(buf []byte, w, h int, clip WinRect, x0, y0, x1, y1, radius float64, r, g, b byte) {
	minX := int(math.Max(float64(clip.Left), math.Floor(math.Min(x0, x1)-radius-1.5)))
	maxX := int(math.Min(float64(clip.Right-1), math.Ceil(math.Max(x0, x1)+radius+1.5)))
	minY := int(math.Max(float64(clip.Top), math.Floor(math.Min(y0, y1)-radius-1.5)))
	maxY := int(math.Min(float64(clip.Bottom-1), math.Ceil(math.Max(y0, y1)+radius+1.5)))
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
			cov := clampF(radius+0.5-dist, 0, 1)
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

// drawAAFilledTriangle draws a crisp anti-aliased filled triangle (used for WeChat arrowheads).
func drawAAFilledTriangle(buf []byte, w, h int, clip WinRect, ax, ay, bx, by, cx, cy float64, r, g, b byte) {
	minX := int(math.Max(float64(clip.Left), math.Floor(math.Min(ax, math.Min(bx, cx))-1.5)))
	maxX := int(math.Min(float64(clip.Right-1), math.Ceil(math.Max(ax, math.Max(bx, cx))+1.5)))
	minY := int(math.Max(float64(clip.Top), math.Floor(math.Min(ay, math.Min(by, cy))-1.5)))
	maxY := int(math.Min(float64(clip.Bottom-1), math.Ceil(math.Max(ay, math.Max(by, cy))+1.5)))

	edge := func(x1, y1, x2, y2, px, py float64) float64 {
		return (px-x1)*(y2-y1) - (py-y1)*(x2-x1)
	}
	area := edge(ax, ay, bx, by, cx, cy)
	if math.Abs(area) < 1e-3 {
		return
	}
	sign := 1.0
	if area < 0 {
		sign = -1.0
	}
	lAB := math.Hypot(bx-ax, by-ay)
	lBC := math.Hypot(cx-bx, cy-by)
	lCA := math.Hypot(ax-cx, ay-cy)
	if lAB < 1e-3 || lBC < 1e-3 || lCA < 1e-3 {
		return
	}

	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= w || py < 0 || py >= h {
				continue
			}
			fx := float64(px) + 0.5
			fy := float64(py) + 0.5
			d1 := sign * edge(ax, ay, bx, by, fx, fy) / lAB
			d2 := sign * edge(bx, by, cx, cy, fx, fy) / lBC
			d3 := sign * edge(cx, cy, ax, ay, fx, fy) / lCA
			minD := math.Min(d1, math.Min(d2, d3))
			cov := clampF(minD+0.5, 0, 1)
			if cov > 0.01 {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, cov)
			}
		}
	}
}

// renderAnnotationVector draws vector geometry of a single annotation into buf (in local coordinates offset by offX, offY).
func renderAnnotationVector(buf []byte, w, h int, clip WinRect, offX, offY int, ann ssAnnotation, dpiScale float64) {
	sw := strokeHalfWidthForLevel(ann.sizeLevel, dpiScale)
	r, g, b := ann.color.r, ann.color.g, ann.color.b

	switch ann.tool {
	case toolRect:
		x0 := float64(ann.x0 - offX)
		y0 := float64(ann.y0 - offY)
		x1 := float64(ann.x1 - offX)
		y1 := float64(ann.y1 - offY)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		if x1-x0 < 2 || y1-y0 < 2 {
			return
		}
		drawAALineClipped(buf, w, h, clip, x0, y0, x1, y0, sw, r, g, b)
		drawAALineClipped(buf, w, h, clip, x1, y0, x1, y1, sw, r, g, b)
		drawAALineClipped(buf, w, h, clip, x1, y1, x0, y1, sw, r, g, b)
		drawAALineClipped(buf, w, h, clip, x0, y1, x0, y0, sw, r, g, b)

	case toolEllipse:
		drawAAEllipseStroke(buf, w, h, clip,
			float64(ann.x0-offX), float64(ann.y0-offY),
			float64(ann.x1-offX), float64(ann.y1-offY),
			sw, r, g, b)

	case toolArrow:
		x0 := float64(ann.x0 - offX)
		y0 := float64(ann.y0 - offY)
		x1 := float64(ann.x1 - offX)
		y1 := float64(ann.y1 - offY)
		dx := x1 - x0
		dy := y1 - y0
		length := math.Hypot(dx, dy)
		if length < 4 {
			return
		}
		ux, uy := dx/length, dy/length
		px, py := -uy, ux

		headLen := math.Min(length*0.45, math.Max(12*dpiScale, sw*7.5))
		headHalfW := headLen * 0.44
		shaftEndX := x1 - ux*(headLen*0.72)
		shaftEndY := y1 - uy*(headLen*0.72)

		drawAALineClipped(buf, w, h, clip, x0, y0, shaftEndX, shaftEndY, sw, r, g, b)
		baseX := x1 - ux*headLen
		baseY := y1 - uy*headLen
		drawAAFilledTriangle(buf, w, h, clip,
			x1, y1,
			baseX+px*headHalfW, baseY+py*headHalfW,
			baseX-px*headHalfW, baseY-py*headHalfW,
			r, g, b)

	case toolPen:
		if len(ann.points) == 1 {
			p0 := ann.points[0]
			drawAAFilledCircle(buf, w, h, float64(p0.x-offX), float64(p0.y-offY), sw, r, g, b, 1)
			return
		}
		for i := 1; i < len(ann.points); i++ {
			p0 := ann.points[i-1]
			p1 := ann.points[i]
			drawAALineClipped(buf, w, h, clip,
				float64(p0.x-offX), float64(p0.y-offY),
				float64(p1.x-offX), float64(p1.y-offY),
				sw, r, g, b)
		}
	}
}

func renderAnnotationText(hdc uintptr, clip WinRect, offX, offY int, ann ssAnnotation, dpiScale float64) {
	if ann.tool != toolText || ann.text == "" || hdc == 0 {
		return
	}
	font := createUIFont(textFontSizeForLevel(ann.sizeLevel, dpiScale), 600, "Microsoft YaHei UI")
	if font == 0 {
		return
	}
	defer procDeleteObject.Call(font)

	lx := ann.x0 - offX
	ly := ann.y0 - offY
	maxW := int(clip.Right) - lx
	maxH := int(clip.Bottom) - ly
	if maxW < 20 || maxH < 16 {
		return
	}
	// Subtle 1px dark shadow for legibility on light backgrounds (unless text itself is dark)
	if int(ann.color.r)+int(ann.color.g)+int(ann.color.b) > 220 {
		drawGdiText(hdc, font, lx+1, ly+1, maxW, maxH, ann.text, 0, 0, 0, dtLeft|dtSingleLine)
	}
	drawGdiText(hdc, font, lx, ly, maxW, maxH, ann.text, ann.color.r, ann.color.g, ann.color.b, dtLeft|dtSingleLine)
}

// buildAnnotatedCropBGRA creates a cropped BGRA buffer of selRect with all committed annotations baked in.
func (s *screenshotSession) buildAnnotatedCropBGRA() ([]byte, int, int) {
	sel := s.selRect
	w := sel.Width()
	h := sel.Height()
	if s.snap == nil || w <= 0 || h <= 0 {
		return nil, 0, 0
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, 0, 0
	}
	cropDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	_, _, _ = procReleaseDC.Call(0, screenDC)
	if cropDC == 0 {
		return nil, 0, 0
	}
	defer procDeleteDC.Call(cropDC)

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = -int32(h) // top-down
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB

	var rawBits unsafe.Pointer
	cropBmp, _, _ := procCreateDIBSection.Call(cropDC, uintptr(unsafe.Pointer(&bmi)), dibRGBColors, uintptr(unsafe.Pointer(&rawBits)), 0, 0)
	if cropBmp == 0 || rawBits == nil {
		return nil, 0, 0
	}
	defer procDeleteObject.Call(cropBmp)
	oldBmp, _, _ := procSelectObject.Call(cropDC, cropBmp)
	defer procSelectObject.Call(cropDC, oldBmp)

	buf := unsafe.Slice((*byte)(rawBits), w*h*4)
	for y := 0; y < h; y++ {
		srcY := (int(sel.Top) - s.snap.originY) + y
		if srcY < 0 {
			srcY = 0
		} else if srcY >= s.snap.height {
			srcY = s.snap.height - 1
		}
		for x := 0; x < w; x++ {
			srcX := (int(sel.Left) - s.snap.originX) + x
			if srcX < 0 {
				srcX = 0
			} else if srcX >= s.snap.width {
				srcX = s.snap.width - 1
			}
			sOff := (srcY*s.snap.width + srcX) * 4
			dOff := (y*w + x) * 4
			buf[dOff] = s.snap.bgra[sOff]
			buf[dOff+1] = s.snap.bgra[sOff+1]
			buf[dOff+2] = s.snap.bgra[sOff+2]
			buf[dOff+3] = 255
		}
	}

	clip := WinRect{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	offX := int(sel.Left)
	offY := int(sel.Top)
	for _, ann := range s.annotations {
		renderAnnotationVector(buf, w, h, clip, offX, offY, ann, s.dpiScale)
	}
	for _, ann := range s.annotations {
		renderAnnotationText(cropDC, clip, offX, offY, ann, s.dpiScale)
	}
	_, _, _ = procGdiFlush.Call()

	out := make([]byte, len(buf))
	copy(out, buf)
	return out, w, h
}

func (s *screenshotSession) copyAnnotatedToClipboard() bool {
	bgra, w, h := s.buildAnnotatedCropBGRA()
	if len(bgra) == 0 {
		return false
	}
	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = int32(h) // bottom-up DIB for clipboard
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
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), totalBytes)
	copy(dst[:headerSize], unsafe.Slice((*byte)(unsafe.Pointer(&bmi)), headerSize))
	pixDst := dst[headerSize:]
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		srcRow := (h - 1 - y) * rowBytes
		copy(pixDst[y*rowBytes:(y+1)*rowBytes], bgra[srcRow:srcRow+rowBytes])
	}
	_, _, _ = procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	defer procCloseClipboard.Call()
	_, _, _ = procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfDIB, hMem)
	return res != 0
}

func (s *screenshotSession) encodeAnnotatedPNG() ([]byte, int, int) {
	bgra, w, h := s.buildAnnotatedCropBGRA()
	if len(bgra) == 0 {
		return nil, 0, 0
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sOff := (y*w + x) * 4
			dOff := img.PixOffset(x, y)
			img.Pix[dOff] = bgra[sOff+2]
			img.Pix[dOff+1] = bgra[sOff+1]
			img.Pix[dOff+2] = bgra[sOff]
			img.Pix[dOff+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0
	}
	return buf.Bytes(), w, h
}

func (s *screenshotSession) saveAnnotatedPNGDialog() bool {
	pngBytes, _, _ := s.encodeAnnotatedPNG()
	if len(pngBytes) == 0 {
		return false
	}
	defaultName := fmt.Sprintf("Areo-Screenshot-%s.png", time.Now().Format("20060102-150405"))
	fileBuf := make([]uint16, 1024)
	if u16, err := syscall.UTF16FromString(defaultName); err == nil {
		copy(fileBuf, u16)
	}
	filterU16 := syscall.StringToUTF16("PNG 图片 (*.png)\x00*.png\x00所有文件 (*.*)\x00*.*\x00\x00")
	defExtU16, _ := syscall.UTF16PtrFromString("png")
	titleU16, _ := syscall.UTF16PtrFromString("保存截图")

	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		LpstrFilter: &filterU16[0],
		NFilterIndex: 1,
		LpstrFile:   &fileBuf[0],
		NMaxFile:    uint32(len(fileBuf)),
		LpstrTitle:  titleU16,
		Flags:       ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir,
		LpstrDefExt: defExtU16,
	}
	ok, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ok == 0 {
		return false
	}
	outPath := syscall.UTF16ToString(fileBuf)
	if outPath == "" {
		return false
	}
	return os.WriteFile(outPath, pngBytes, 0o644) == nil
}
