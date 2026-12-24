//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type ssTranslatedPatch struct {
	x, y, w, h    int // coordinates relative to selRect.Left, selRect.Top
	bgR, bgG, bgB byte
	fgR, fgG, fgB byte
	text          string
}

func sampleSnapPatchColors(snap *screenSnapshot, sel WinRect, rx, ry, rw, rh int) (bgR, bgG, bgB, fgR, fgG, fgB byte) {
	type rgb struct {
		r, g, b byte
		luma    int
	}
	var samples []rgb
	addPt := func(sx, sy int) {
		r, g, b := snap.pixelAt(sx, sy)
		luma := (int(r)*299 + int(g)*587 + int(b)*114) / 1000
		samples = append(samples, rgb{r, g, b, luma})
	}
	x0 := int(sel.Left) + rx - 2
	y0 := int(sel.Top) + ry - 2
	x1 := int(sel.Left) + rx + rw + 2
	y1 := int(sel.Top) + ry + rh + 2
	for i := 0; i <= 6; i++ {
		sx := x0 + (x1-x0)*i/6
		addPt(sx, y0)
		addPt(sx, y1)
	}
	addPt(x0, (y0+y1)/2)
	addPt(x1, (y0+y1)/2)

	if len(samples) == 0 {
		return 24, 24, 28, 248, 250, 252
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].luma < samples[j].luma })
	mid := samples[len(samples)/2]
	if mid.luma > 140 {
		return mid.r, mid.g, mid.b, 17, 17, 21
	}
	return mid.r, mid.g, mid.b, 248, 250, 252
}

// renderTranslatedPatches draws seamless background-matched translation patches directly onto buf + hdc.
func renderTranslatedPatches(buf []byte, hdc uintptr, w, h int, clip WinRect, baseX, baseY int, patches []ssTranslatedPatch) {
	if len(patches) == 0 {
		return
	}
	// 1. Fill seamless local background patches into DIB buffer first
	for _, p := range patches {
		px0 := baseX + p.x - 3
		py0 := baseY + p.y - 2
		px1 := baseX + p.x + p.w + 3
		py1 := baseY + p.y + p.h + 2
		if px0 < int(clip.Left) {
			px0 = int(clip.Left)
		}
		if py0 < int(clip.Top) {
			py0 = int(clip.Top)
		}
		if px1 > int(clip.Right) {
			px1 = int(clip.Right)
		}
		if py1 > int(clip.Bottom) {
			py1 = int(clip.Bottom)
		}
		for y := py0; y < py1; y++ {
			for x := px0; x < px1; x++ {
				if x >= 0 && x < w && y >= 0 && y < h {
					off := (y*w + x) * 4
					buf[off] = p.bgB
					buf[off+1] = p.bgG
					buf[off+2] = p.bgR
					buf[off+3] = 255
				}
			}
		}
	}

	// 2. Render crisp ClearType translated text auto-fitted inside each patch
	if hdc == 0 {
		return
	}
	for _, p := range patches {
		if p.text == "" {
			continue
		}
		px := baseX + p.x - 2
		py := baseY + p.y - 2
		pw := p.w + 4
		ph := p.h + 4
		if px+pw > int(clip.Right) {
			pw = int(clip.Right) - px
		}
		if pw < 16 || ph < 10 {
			continue
		}
		// Auto-fit font size so translated string fits cleanly inside the original box width
		fontPx := int(math.Round(float64(p.h) * 0.86))
		if fontPx < 11 {
			fontPx = 11
		}
		if fontPx > 42 {
			fontPx = 42
		}
		var chosenFont uintptr
		for tryPx := fontPx; tryPx >= 10; tryPx -= 2 {
			f := createUIFont(-int32(tryPx), 600, "Microsoft YaHei UI")
			if f == 0 {
				break
			}
			oldF, _, _ := procSelectObject.Call(hdc, f)
			var rc WinRect
			u16, _ := syscall.UTF16FromString(p.text)
			if len(u16) > 1 {
				_, _, _ = procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)), dtCalcRect|dtSingleLine|dtNoPrefix)
			}
			_, _, _ = procSelectObject.Call(hdc, oldF)
			if rc.Width() <= pw+4 || tryPx <= 11 {
				chosenFont = f
				break
			}
			_, _, _ = procDeleteObject.Call(f)
		}
		if chosenFont != 0 {
			drawGdiText(hdc, chosenFont, px, py, pw, ph, p.text, p.fgR, p.fgG, p.fgB, dtLeft|dtVCenter|dtSingleLine)
			_, _, _ = procDeleteObject.Call(chosenFont)
		}
	}
	_, _, _ = procGdiFlush.Call()
}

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
			tw, th := measureAnnotationText(s.memDC, txt, s.sizeLevel, s.dpiScale)
			s.annotations = append(s.annotations, ssAnnotation{
				tool:      toolText,
				color:     s.activeColor,
				sizeLevel: s.sizeLevel,
				x0:        s.editX + s.dp(3),
				y0:        s.editY + s.dp(2),
				text:      txt,
				textW:     tw,
				textH:     th,
			})
			s.selectedAnnIdx = len(s.annotations) - 1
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
	textW     int // measured physical pixel width for text hit-testing & dashed box
	textH     int // measured physical pixel height
}

type ssAnnHandle int

const (
	annHandleNone ssAnnHandle = iota
	annHandleMove
	annHandleTL
	annHandleTR
	annHandleBL
	annHandleBR
	annHandleArrowStart
	annHandleArrowEnd
)

const dtCalcRect = 0x00000400

func measureAnnotationText(hdc uintptr, text string, sizeLevel int, dpiScale float64) (int, int) {
	if hdc == 0 || text == "" {
		return int(math.Round(40 * dpiScale)), int(math.Round(24 * dpiScale))
	}
	font := createUIFont(textFontSizeForLevel(sizeLevel, dpiScale), 600, "Microsoft YaHei UI")
	if font == 0 {
		return int(math.Round(40 * dpiScale)), int(math.Round(24 * dpiScale))
	}
	defer procDeleteObject.Call(font)
	oldFont, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, oldFont)

	var rc WinRect
	utf16, _ := syscall.UTF16FromString(text)
	if len(utf16) > 1 {
		_, _, _ = procDrawTextW.Call(
			hdc,
			uintptr(unsafe.Pointer(&utf16[0])),
			uintptr(len(utf16)-1),
			uintptr(unsafe.Pointer(&rc)),
			dtCalcRect|dtSingleLine|dtNoPrefix,
		)
	}
	w := rc.Width()
	h := rc.Height()
	if w < 12 {
		w = int(math.Round(24 * dpiScale))
	}
	if h < 12 {
		h = int(math.Round(24 * dpiScale))
	}
	return w, h
}

func (a ssAnnotation) bounds() WinRect {
	switch a.tool {
	case toolText:
		w := a.textW
		h := a.textH
		if w <= 0 {
			w = 60
		}
		if h <= 0 {
			h = 28
		}
		return WinRect{Left: int32(a.x0), Top: int32(a.y0), Right: int32(a.x0 + w), Bottom: int32(a.y0 + h)}
	case toolPen:
		if len(a.points) == 0 {
			return WinRect{}
		}
		minX, maxX := a.points[0].x, a.points[0].x
		minY, maxY := a.points[0].y, a.points[0].y
		for _, p := range a.points[1:] {
			if p.x < minX {
				minX = p.x
			}
			if p.x > maxX {
				maxX = p.x
			}
			if p.y < minY {
				minY = p.y
			}
			if p.y > maxY {
				maxY = p.y
			}
		}
		return WinRect{Left: int32(minX), Top: int32(minY), Right: int32(maxX), Bottom: int32(maxY)}
	default:
		x0, x1 := a.x0, a.x1
		y0, y1 := a.y0, a.y1
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		return WinRect{Left: int32(x0), Top: int32(y0), Right: int32(x1), Bottom: int32(y1)}
	}
}

func distPointToSegment(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	if l2 < 1e-6 {
		return math.Hypot(px-x0, py-y0)
	}
	t := clampF(((px-x0)*dx+(py-y0)*dy)/l2, 0, 1)
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

func (a ssAnnotation) hitTestHandle(sx, sy int, dpiScale float64) ssAnnHandle {
	rad := 9.0 * dpiScale
	if a.tool == toolArrow {
		if math.Hypot(float64(sx-a.x0), float64(sy-a.y0)) <= rad {
			return annHandleArrowStart
		}
		if math.Hypot(float64(sx-a.x1), float64(sy-a.y1)) <= rad {
			return annHandleArrowEnd
		}
		return annHandleNone
	}
	if a.tool == toolText {
		// Text layers are dragged to move; no corner resize handles
		return annHandleNone
	}
	b := a.bounds()
	pad := int32(math.Round(4 * dpiScale))
	l, t, r, bt := b.Left-pad, b.Top-pad, b.Right+pad, b.Bottom+pad
	if math.Hypot(float64(sx-int(l)), float64(sy-int(t))) <= rad {
		return annHandleTL
	}
	if math.Hypot(float64(sx-int(r)), float64(sy-int(t))) <= rad {
		return annHandleTR
	}
	if math.Hypot(float64(sx-int(l)), float64(sy-int(bt))) <= rad {
		return annHandleBL
	}
	if math.Hypot(float64(sx-int(r)), float64(sy-int(bt))) <= rad {
		return annHandleBR
	}
	return annHandleNone
}

func (a ssAnnotation) hitTestBody(sx, sy int, dpiScale float64, isSelected bool) bool {
	tol := 9.0 * dpiScale
	fx, fy := float64(sx), float64(sy)
	switch a.tool {
	case toolText:
		b := a.bounds()
		pad := int32(math.Round(6 * dpiScale))
		return sx >= int(b.Left-pad) && sx <= int(b.Right+pad) && sy >= int(b.Top-pad) && sy <= int(b.Bottom+pad)
	case toolRect:
		b := a.bounds()
		l, t, r, bt := float64(b.Left), float64(b.Top), float64(b.Right), float64(b.Bottom)
		if isSelected && fx >= l && fx <= r && fy >= t && fy <= bt {
			return true
		}
		return distPointToSegment(fx, fy, l, t, r, t) <= tol ||
			distPointToSegment(fx, fy, r, t, r, bt) <= tol ||
			distPointToSegment(fx, fy, r, bt, l, bt) <= tol ||
			distPointToSegment(fx, fy, l, bt, l, t) <= tol
	case toolEllipse:
		b := a.bounds()
		rx := float64(b.Width()) / 2.0
		ry := float64(b.Height()) / 2.0
		if rx < 2 || ry < 2 {
			return false
		}
		cx := float64(b.Left) + rx
		cy := float64(b.Top) + ry
		nx := (fx - cx) / rx
		ny := (fy - cy) / ry
		d := math.Hypot(nx, ny)
		if isSelected && d <= 1.05 {
			return true
		}
		// Approximate pixel distance from ellipse perimeter
		approxDist := math.Abs(d-1.0) * math.Min(rx, ry)
		return approxDist <= tol
	case toolArrow:
		return distPointToSegment(fx, fy, float64(a.x0), float64(a.y0), float64(a.x1), float64(a.y1)) <= tol
	case toolPen:
		if isSelected {
			b := a.bounds()
			pad := int32(math.Round(4 * dpiScale))
			if sx >= int(b.Left-pad) && sx <= int(b.Right+pad) && sy >= int(b.Top-pad) && sy <= int(b.Bottom+pad) {
				return true
			}
		}
		if len(a.points) == 1 {
			return math.Hypot(fx-float64(a.points[0].x), fy-float64(a.points[0].y)) <= tol
		}
		for i := 1; i < len(a.points); i++ {
			if distPointToSegment(fx, fy,
				float64(a.points[i-1].x), float64(a.points[i-1].y),
				float64(a.points[i].x), float64(a.points[i].y)) <= tol {
				return true
			}
		}
		return false
	}
	return false
}

// drawDashedLine renders a crisp WeChat-style dashed selection border line.
func drawDashedLine(buf []byte, w, h int, clip WinRect, x0, y0, x1, y1 int, dashLen, gapLen int, r, g, b byte) {
	dx := float64(x1 - x0)
	dy := float64(y1 - y0)
	total := math.Hypot(dx, dy)
	if total < 1 {
		return
	}
	ux, uy := dx/total, dy/total
	period := dashLen + gapLen
	for i := 0; i <= int(total); i++ {
		if i%period < dashLen {
			px := int(math.Round(float64(x0) + ux*float64(i)))
			py := int(math.Round(float64(y0) + uy*float64(i)))
			if px >= int(clip.Left) && px < int(clip.Right) && py >= int(clip.Top) && py < int(clip.Bottom) {
				blendPixelBGRA(buf, w, h, px, py, r, g, b, 0.9)
			}
		}
	}
}

// renderSelectedAnnotationChrome draws the WeChat-style dashed frame + circular corner/endpoint handles.
func renderSelectedAnnotationChrome(buf []byte, w, h int, clip WinRect, offX, offY int, ann ssAnnotation, dpiScale float64) {
	dash := int(math.Round(5 * dpiScale))
	gap := int(math.Round(3 * dpiScale))
	if dash < 3 {
		dash = 3
	}
	if gap < 2 {
		gap = 2
	}
	outerR := 4.8 * dpiScale
	innerR := 3.4 * dpiScale

	drawHandle := func(hx, hy float64) {
		drawAAFilledCircle(buf, w, h, hx, hy, outerR, 90, 92, 102, 1)
		drawAAFilledCircle(buf, w, h, hx, hy, innerR, 255, 255, 255, 1)
	}

	if ann.tool == toolArrow {
		drawHandle(float64(ann.x0-offX), float64(ann.y0-offY))
		drawHandle(float64(ann.x1-offX), float64(ann.y1-offY))
		return
	}

	b := ann.bounds()
	pad := int(math.Round(5 * dpiScale))
	l := int(b.Left) - offX - pad
	t := int(b.Top) - offY - pad
	r := int(b.Right) - offX + pad
	bt := int(b.Bottom) - offY + pad

	drawDashedLine(buf, w, h, clip, l, t, r, t, dash, gap, 220, 224, 232)
	drawDashedLine(buf, w, h, clip, r, t, r, bt, dash, gap, 220, 224, 232)
	drawDashedLine(buf, w, h, clip, r, bt, l, bt, dash, gap, 220, 224, 232)
	drawDashedLine(buf, w, h, clip, l, bt, l, t, dash, gap, 220, 224, 232)

	// 4 crisp circular corner handles for shapes & pen strokes (and subtle frame for text)
	if ann.tool != toolText {
		drawHandle(float64(l), float64(t))
		drawHandle(float64(r), float64(t))
		drawHandle(float64(l), float64(bt))
		drawHandle(float64(r), float64(bt))
	} else {
		// Subtle small corner dots on text dashed box (matches WeChat visual cue!)
		drawHandle(float64(l), float64(t))
		drawHandle(float64(r), float64(t))
		drawHandle(float64(l), float64(bt))
		drawHandle(float64(r), float64(bt))
	}
}

func cloneAnnotation(a ssAnnotation) ssAnnotation {
	cp := a
	if len(a.points) > 0 {
		cp.points = make([]ssPoint, len(a.points))
		copy(cp.points, a.points)
	}
	return cp
}

func translateAnnotation(orig ssAnnotation, dx, dy int) ssAnnotation {
	out := cloneAnnotation(orig)
	out.x0 += dx
	out.y0 += dy
	out.x1 += dx
	out.y1 += dy
	for i := range out.points {
		out.points[i].x += dx
		out.points[i].y += dy
	}
	return out
}

func resizeAnnotation(orig ssAnnotation, handle ssAnnHandle, cx, cy int) ssAnnotation {
	out := cloneAnnotation(orig)
	if orig.tool == toolArrow {
		if handle == annHandleArrowStart {
			out.x0, out.y0 = cx, cy
		} else if handle == annHandleArrowEnd {
			out.x1, out.y1 = cx, cy
		}
		return out
	}

	b := orig.bounds()
	l, t, r, bt := int(b.Left), int(b.Top), int(b.Right), int(b.Bottom)
	switch handle {
	case annHandleTL:
		l, t = cx, cy
	case annHandleTR:
		r, t = cx, cy
	case annHandleBL:
		l, bt = cx, cy
	case annHandleBR:
		r, bt = cx, cy
	}
	if l > r {
		l, r = r, l
	}
	if t > bt {
		t, bt = bt, t
	}
	if r-l < 8 {
		r = l + 8
	}
	if bt-t < 8 {
		bt = t + 8
	}

	if orig.tool == toolPen && len(orig.points) > 0 {
		ow := math.Max(1, float64(b.Width()))
		oh := math.Max(1, float64(b.Height()))
		nw := float64(r - l)
		nh := float64(bt - t)
		for i, p := range orig.points {
			rx := float64(p.x-int(b.Left)) / ow
			ry := float64(p.y-int(b.Top)) / oh
			out.points[i].x = l + int(math.Round(rx*nw))
			out.points[i].y = t + int(math.Round(ry*nh))
		}
		return out
	}

	out.x0, out.y0, out.x1, out.y1 = l, t, r, bt
	return out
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
	if s.showTranslate && len(s.translatedPatches) > 0 {
		renderTranslatedPatches(buf, cropDC, w, h, clip, 0, 0, s.translatedPatches)
	}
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
