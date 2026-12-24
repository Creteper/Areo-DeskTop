//go:build windows

package main

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	procGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	procCreateCompatibleDC          = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                    = gdi32.NewProc("DeleteDC")
	procSelectObject                = gdi32.NewProc("SelectObject")
	procCreateDIBSection            = gdi32.NewProc("CreateDIBSection")
	procBitBlt                      = gdi32.NewProc("BitBlt")
	procCreateIconIndirect          = user32.NewProc("CreateIconIndirect")
	procDestroyCursor               = user32.NewProc("DestroyCursor")
	procSetCursor                   = user32.NewProc("SetCursor")
	procSetCursorPos                = user32.NewProc("SetCursorPos")
	procSetCapture                  = user32.NewProc("SetCapture")
	procReleaseCapture              = user32.NewProc("ReleaseCapture")
	procSetLayeredWindowAttributes  = user32.NewProc("SetLayeredWindowAttributes")
	procUpdateLayeredWindow         = user32.NewProc("UpdateLayeredWindow")
	procOpenClipboard               = user32.NewProc("OpenClipboard")
	procEmptyClipboard              = user32.NewProc("EmptyClipboard")
	procSetClipboardData            = user32.NewProc("SetClipboardData")
	procCloseClipboard              = user32.NewProc("CloseClipboard")
	procGlobalAlloc                 = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                  = kernel32.NewProc("GlobalLock")
	procGlobalUnlock                = kernel32.NewProc("GlobalUnlock")
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srccopy    = 0x00CC0020
	captureblt = 0x40000000

	wsPopup          = 0x80000000
	wsVisible        = 0x10000000
	wsExTopmost      = 0x00000008
	wsExTransparent  = 0x00000020
	wsExLayered      = 0x00080000
	wsExNoActivate   = 0x08000000

	lwaAlpha    = 0x00000002
	ulwAlpha    = 0x00000002
	acSrcOver   = 0x00
	acSrcAlpha  = 0x01

	wmClose       = 0x0010
	wmSetCursor   = 0x0020
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmRButtonDown = 0x0204

	vkEscape = 0x1B
	vkTab    = 0x09
	vkReturn = 0x0D
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28

	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)
)

// setThreadPerMonitorDPIAwareV2 switches the current locked OS thread to Per-Monitor DPI Aware v2
// so GetSystemMetrics, BitBlt, CreateWindowExW, GetCursorPos and DwmGetWindowAttribute all operate
// in true 1:1 physical screen pixels regardless of Windows display scaling (125%/150%/200%).
func setThreadPerMonitorDPIAwareV2() func() {
	if procSetThreadDpiAwarenessContext.Find() != nil {
		return func() {}
	}
	prev, _, _ := procSetThreadDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
	if prev == 0 {
		return func() {}
	}
	return func() {
		_, _, _ = procSetThreadDpiAwarenessContext.Call(prev)
	}
}

type winSize struct {
	CX int32
	CY int32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type screenSnapshot struct {
	originX int
	originY int
	width   int
	height  int
	bgra    []byte
}

func (s *screenSnapshot) pixelAt(sx, sy int) (r, g, b byte) {
	px := sx - s.originX
	py := sy - s.originY
	if px < 0 {
		px = 0
	} else if px >= s.width {
		px = s.width - 1
	}
	if py < 0 {
		py = 0
	} else if py >= s.height {
		py = s.height - 1
	}
	off := (py*s.width + px) * 4
	if off < 0 || off+3 >= len(s.bgra) {
		return 0, 0, 0
	}
	return s.bgra[off+2], s.bgra[off+1], s.bgra[off]
}

func captureVirtualScreen() (*screenSnapshot, error) {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)

	originX := int(int32(vx))
	originY := int(int32(vy))
	w := int(int32(vw))
	h := int(int32(vh))
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid virtual screen size %dx%d", w, h)
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = -int32(h) // top-down DIB
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB

	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbm == 0 || bits == nil {
		return nil, fmt.Errorf("CreateDIBSection failed")
	}
	defer procDeleteObject.Call(hbm)

	oldObj, _, _ := procSelectObject.Call(memDC, hbm)
	defer procSelectObject.Call(memDC, oldObj)

	_, _, _ = procBitBlt.Call(
		memDC,
		0, 0, uintptr(w), uintptr(h),
		screenDC,
		uintptr(originX), uintptr(originY),
		srccopy|captureblt,
	)

	total := w * h * 4
	srcSlice := unsafe.Slice((*byte)(bits), total)
	cp := make([]byte, total)
	copy(cp, srcSlice)

	return &screenSnapshot{
		originX: originX,
		originY: originY,
		width:   w,
		height:  h,
		bgra:    cp,
	}, nil
}

// setWindowsClipboardText writes a UTF-16 string cleanly to the Windows Clipboard.
func setWindowsClipboardText(text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	byteLen := len(u16) * 2

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(byteLen))
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return false
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	_, _, _ = procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	_, _, _ = procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	return res != 0
}

// createEyedropperCursor builds a crisp 32x32 ARGB Pipette (吸管) cursor whose exact
// hotspot sits at the bottom-left pipette tip (2, 29) for single-pixel accuracy.
func createEyedropperCursor() uintptr {
	const sz = 32
	pixels := make([]byte, sz*sz*4) // BGRA premultiplied

	setPx := func(x, y int, r, g, b, a byte) {
		if x < 0 || x >= sz || y < 0 || y >= sz {
			return
		}
		off := (y*sz + x) * 4
		pixels[off] = byte(int(b) * int(a) / 255)
		pixels[off+1] = byte(int(g) * int(a) / 255)
		pixels[off+2] = byte(int(r) * int(a) / 255)
		pixels[off+3] = a
	}

	// Draw angled pipette from tip (2, 29) to bulb (26, 5)
	// Unit vector along pipette axis: (+1/sqrt2, -1/sqrt2)
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			dx := float64(x - 2)
			dy := float64(29 - y)
			// Project onto pipette axis (u along shaft, v perpendicular distance)
			u := (dx + dy) * 0.70710678
			v := math.Abs(dx-dy) * 0.70710678

			// Pipette tip precision crosshairs right at (2, 29)
			if x == 2 && y == 29 {
				setPx(x, y, 255, 255, 255, 255)
				continue
			}

			// Glass tip (u: 1.5..6.5, tapered)
			if u >= 1.2 && u < 6.5 {
				halfW := 0.7 + (u-1.2)*0.32
				if v <= halfW {
					setPx(x, y, 255, 255, 255, 255)
				} else if v <= halfW+1.25 {
					setPx(x, y, 18, 18, 22, 255)
				}
				continue
			}

			// Glass tube body (u: 6.5..19.0)
			if u >= 6.5 && u < 19.0 {
				if v <= 1.75 {
					// Clean translucent-white glass tube interior
					setPx(x, y, 245, 248, 255, 245)
				} else if v <= 3.1 {
					// Crisp dark outline + white outer rim
					setPx(x, y, 20, 20, 26, 255)
				} else if v <= 4.0 {
					setPx(x, y, 255, 255, 255, 200)
				}
				continue
			}

			// Collar ring (u: 19.0..22.2)
			if u >= 19.0 && u < 22.2 {
				if v <= 4.7 {
					setPx(x, y, 24, 24, 30, 255)
				} else if v <= 5.6 {
					setPx(x, y, 255, 255, 255, 230)
				}
				continue
			}

			// Rubber bulb (u: 22.2..31.5, rounded capsule)
			if u >= 22.2 && u <= 32.0 {
				bulge := 3.6
				if u > 28.0 {
					t := (u - 28.0) / 4.0
					bulge = 3.6 * math.Sqrt(math.Max(0, 1-t*t))
				}
				if bulge > 0.2 {
					if v <= bulge-0.9 {
						setPx(x, y, 0, 111, 238, 255) // HeroUI signature accent blue bulb!
					} else if v <= bulge+0.5 {
						setPx(x, y, 18, 18, 24, 255)
					} else if v <= bulge+1.4 {
						setPx(x, y, 255, 255, 255, 220)
					}
				}
			}
		}
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screenDC)

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = sz
	bmi.BiHeight = -sz
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB

	var colorBits unsafe.Pointer
	hbmColor, _, _ := procCreateDIBSection.Call(
		screenDC,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&colorBits)),
		0,
		0,
	)
	if hbmColor == 0 || colorBits == nil {
		return 0
	}
	defer procDeleteObject.Call(hbmColor)
	copy(unsafe.Slice((*byte)(colorBits), len(pixels)), pixels)

	var maskBits unsafe.Pointer
	hbmMask, _, _ := procCreateDIBSection.Call(
		screenDC,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&maskBits)),
		0,
		0,
	)
	if hbmMask == 0 || maskBits == nil {
		return 0
	}
	defer procDeleteObject.Call(hbmMask)
	// Mask all 0 (alpha channel of 32-bit hbmColor drives transparency)

	ii := iconInfo{
		FIcon:    0, // 0 = cursor
		XHotspot: 2,
		YHotspot: 29,
		HbmMask:  hbmMask,
		HbmColor: hbmColor,
	}
	hCursor, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hCursor
}

// --- Crisp Built-in 5x7 Pixel Font for 0.01ms Loupe Rendering ---

var miniFont5x7 = map[rune][7]uint8{
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'#': {0x0A, 0x0A, 0x1F, 0x0A, 0x1F, 0x0A, 0x0A},
	',': {0x00, 0x00, 0x00, 0x00, 0x04, 0x04, 0x08},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	':': {0x00, 0x04, 0x04, 0x00, 0x04, 0x04, 0x00},
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
}

func roundedRectAlpha(x, y, rx, ry, rw, rh, rad float64) float64 {
	cx := x + 0.5
	cy := y + 0.5
	if cx < rx || cx > rx+rw || cy < ry || cy > ry+rh {
		return 0
	}
	dx := 0.0
	if cx < rx+rad {
		dx = (rx + rad) - cx
	} else if cx > rx+rw-rad {
		dx = cx - (rx + rw - rad)
	}
	dy := 0.0
	if cy < ry+rad {
		dy = (ry + rad) - cy
	} else if cy > ry+rh-rad {
		dy = cy - (ry + rh - rad)
	}
	if dx == 0 && dy == 0 {
		return 1
	}
	dist := math.Hypot(dx, dy)
	if dist <= rad-0.5 {
		return 1
	}
	if dist >= rad+0.5 {
		return 0
	}
	return (rad + 0.5) - dist
}

func drawBitmapText(buf []byte, w, h, x, y, scale int, text string, r, g, b byte) {
	curX := x
	for _, ch := range strings.ToUpper(text) {
		glyph, ok := miniFont5x7[ch]
		if !ok {
			curX += 4 * scale
			continue
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if (bits & (1 << (4 - col))) == 0 {
					continue
				}
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						px := curX + col*scale + sx
						py := y + row*scale + sy
						if px < 0 || px >= w || py < 0 || py >= h {
							continue
						}
						off := (py*w + px) * 4
						buf[off] = b
						buf[off+1] = g
						buf[off+2] = r
						buf[off+3] = 255
					}
				}
			}
		}
		curX += 6 * scale
	}
}

// --- Active Color Picker Session State ---

const (
	loupeGridCells = 11
	loupeCellSize  = 16
	loupeGridSize  = loupeGridCells * loupeCellSize // 176x176
	loupePad       = 10
	loupeWidth     = loupeGridSize + loupePad*2 // 196
	loupeHeight    = loupePad + loupeGridSize + 64 // 250
)

type colorPickerSession struct {
	snap        *screenSnapshot
	overlayHwnd uintptr
	loupeHwnd   uintptr
	hCursor     uintptr
	loupeDC     uintptr
	loupeBmp    uintptr
	loupeOldBmp uintptr
	loupeBits   []byte
	rgbMode     bool
	copiedText  string
	done        bool
}

var (
	pickerRunning atomic.Bool
	activePicker  *colorPickerSession
	pickerRegOnce sync.Once
)

func (p *colorPickerSession) renderLoupeAt(cx, cy int) {
	if p == nil || p.loupeHwnd == 0 || p.loupeDC == 0 || len(p.loupeBits) == 0 {
		return
	}

	w := loupeWidth
	h := loupeHeight
	buf := p.loupeBits
	clear(buf)

	centerR, centerG, centerB := p.snap.pixelAt(cx, cy)

	// 1. Draw rounded dark HeroUI card background + subtle 1px light edge ring
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			outerA := roundedRectAlpha(float64(x), float64(y), 0, 0, float64(w), float64(h), 16)
			if outerA <= 0 {
				continue
			}
			innerA := roundedRectAlpha(float64(x), float64(y), 1, 1, float64(w-2), float64(h-2), 15)

			// HeroUI dark neutral card (#141418) + crisp 1px edge (#3f3f46)
			r, g, b := 20.0, 20.0, 24.0
			if p.copiedText != "" && y >= loupePad+loupeGridSize+4 {
				// Crisp HeroUI accent blue confirmation bar on copy!
				r, g, b = 0.0, 111.0, 238.0
			}
			borderMix := 1.0 - innerA
			if borderMix > 0 {
				br, bg, bb := 72.0, 72.0, 82.0
				if p.copiedText != "" && y >= loupePad+loupeGridSize+4 {
					br, bg, bb = 96.0, 165.0, 250.0
				}
				r = r*innerA + br*borderMix
				g = g*innerA + bg*borderMix
				b = b*innerA + bb*borderMix
			}

			a := byte(math.Round(outerA * 255))
			off := (y*w + x) * 4
			buf[off] = byte(math.Round(b * outerA))
			buf[off+1] = byte(math.Round(g * outerA))
			buf[off+2] = byte(math.Round(r * outerA))
			buf[off+3] = a
		}
	}

	// 2. Draw 11x11 pixel-level magnified grid with crisp pixel boundaries
	half := loupeGridCells / 2
	gx0 := loupePad
	gy0 := loupePad
	for row := 0; row < loupeGridCells; row++ {
		for col := 0; col < loupeGridCells; col++ {
			pr, pg, pb := p.snap.pixelAt(cx+(col-half), cy+(row-half))
			luma := (int(pr)*299 + int(pg)*587 + int(pb)*114) / 1000
			// Subtle adaptive grid line color
			gr, gg, gb := int(pr)+22, int(pg)+22, int(pb)+22
			if luma > 135 {
				gr, gg, gb = int(pr)-24, int(pg)-24, int(pb)-24
			}
			if gr < 0 {
				gr = 0
			} else if gr > 255 {
				gr = 255
			}
			if gg < 0 {
				gg = 0
			} else if gg > 255 {
				gg = 255
			}
			if gb < 0 {
				gb = 0
			} else if gb > 255 {
				gb = 255
			}

			baseX := gx0 + col*loupeCellSize
			baseY := gy0 + row*loupeCellSize
			for py := 0; py < loupeCellSize; py++ {
				for px := 0; px < loupeCellSize; px++ {
					ix := baseX + px
					iy := baseY + py
					clipA := roundedRectAlpha(float64(ix), float64(iy), float64(gx0), float64(gy0), float64(loupeGridSize), float64(loupeGridSize), 10)
					if clipA <= 0.1 {
						continue
					}
					cr, cg, cb := pr, pg, pb
					if px == 0 || py == 0 {
						cr, cg, cb = byte(gr), byte(gg), byte(gb)
					}
					off := (iy*w + ix) * 4
					if clipA < 0.99 {
						// Blend smoothly with card background on grid corners
						bgB := float64(buf[off])
						bgG := float64(buf[off+1])
						bgR := float64(buf[off+2])
						buf[off] = byte(math.Round(float64(cb)*clipA + bgB*(1-clipA)))
						buf[off+1] = byte(math.Round(float64(cg)*clipA + bgG*(1-clipA)))
						buf[off+2] = byte(math.Round(float64(cr)*clipA + bgR*(1-clipA)))
						buf[off+3] = 255
					} else {
						buf[off] = cb
						buf[off+1] = cg
						buf[off+2] = cr
						buf[off+3] = 255
					}
				}
			}
		}
	}

	// 3. Draw high-contrast center target pixel reticle around cell (5, 5)
	cX0 := gx0 + half*loupeCellSize
	cY0 := gy0 + half*loupeCellSize
	cX1 := cX0 + loupeCellSize - 1
	cY1 := cY0 + loupeCellSize - 1
	drawBox := func(x0, y0, x1, y1 int, r, g, b byte) {
		for x := x0; x <= x1; x++ {
			for _, y := range []int{y0, y1} {
				if x >= 0 && x < w && y >= 0 && y < h {
					off := (y*w + x) * 4
					buf[off], buf[off+1], buf[off+2], buf[off+3] = b, g, r, 255
				}
			}
		}
		for y := y0; y <= y1; y++ {
			for _, x := range []int{x0, x1} {
				if x >= 0 && x < w && y >= 0 && y < h {
					off := (y*w + x) * 4
					buf[off], buf[off+1], buf[off+2], buf[off+3] = b, g, r, 255
				}
			}
		}
	}
	drawBox(cX0-1, cY0-1, cX1+1, cY1+1, 0, 0, 0)
	drawBox(cX0, cY0, cX1, cY1, 255, 255, 255)
	drawBox(cX0+1, cY0+1, cX1-1, cY1-1, 0, 0, 0)

	// 4. Bottom color swatch + live HEX / RGB readout (or COPIED confirmation)
	infoY := loupePad + loupeGridSize + 12
	if p.copiedText != "" {
		// Centered COPIED badge
		drawBitmapText(buf, w, h, 14, infoY+6, 2, "COPIED", 255, 255, 255)
		drawBitmapText(buf, w, h, 14, infoY+28, 1, p.copiedText, 235, 245, 255)
	} else {
		// Swatch square (34x34, r=8)
		swX, swY, swS := 12, infoY+2, 34
		for y := swY; y < swY+swS; y++ {
			for x := swX; x < swX+swS; x++ {
				sa := roundedRectAlpha(float64(x), float64(y), float64(swX), float64(swY), float64(swS), float64(swS), 8)
				if sa <= 0.1 {
					continue
				}
				si := roundedRectAlpha(float64(x), float64(y), float64(swX+1), float64(swY+1), float64(swS-2), float64(swS-2), 7)
				sr, sg, sb := float64(centerR), float64(centerG), float64(centerB)
				if si < 1 {
					sr = sr*si + 255*(1-si)*0.35
					sg = sg*si + 255*(1-si)*0.35
					sb = sb*si + 255*(1-si)*0.35
				}
				off := (y*w + x) * 4
				buf[off] = byte(math.Round(sb))
				buf[off+1] = byte(math.Round(sg))
				buf[off+2] = byte(math.Round(sr))
				buf[off+3] = 255
			}
		}

		hexStr := fmt.Sprintf("#%02X%02X%02X", centerR, centerG, centerB)
		rgbStr := fmt.Sprintf("RGB %d,%d,%d", centerR, centerG, centerB)
		if p.rgbMode {
			drawBitmapText(buf, w, h, 56, infoY+3, 2, fmt.Sprintf("%d,%d,%d", centerR, centerG, centerB), 255, 255, 255)
			drawBitmapText(buf, w, h, 56, infoY+26, 1, "HEX "+hexStr, 161, 161, 170)
		} else {
			drawBitmapText(buf, w, h, 56, infoY+3, 2, hexStr, 255, 255, 255)
			drawBitmapText(buf, w, h, 56, infoY+26, 1, rgbStr, 161, 161, 170)
		}
	}

	// 5. Smart edge-aware position beside cursor
	dstX := cx + 26
	dstY := cy + 26
	if work, ok := GetWorkAreaForCursor(launcherWindowTitle); ok {
		if dstX+w > int(work.Right)-8 {
			dstX = cx - w - 26
		}
		if dstY+h > int(work.Bottom)-8 {
			dstY = cy - h - 26
		}
		if dstX < int(work.Left)+4 {
			dstX = int(work.Left) + 4
		}
		if dstY < int(work.Top)+4 {
			dstY = int(work.Top) + 4
		}
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	dstPt := point{X: int32(dstX), Y: int32(dstY)}
	srcPt := point{X: 0, Y: 0}
	sz := winSize{CX: int32(w), CY: int32(h)}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}

	_, _, _ = procUpdateLayeredWindow.Call(
		p.loupeHwnd,
		screenDC,
		uintptr(unsafe.Pointer(&dstPt)),
		uintptr(unsafe.Pointer(&sz)),
		p.loupeDC,
		uintptr(unsafe.Pointer(&srcPt)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func (p *colorPickerSession) confirmPick() {
	if p == nil || p.done {
		return
	}
	cx, cy, ok := GetCursorPoint()
	if !ok {
		p.cancel()
		return
	}
	r, g, b := p.snap.pixelAt(cx, cy)
	var copied string
	if p.rgbMode {
		copied = fmt.Sprintf("rgb(%d, %d, %d)", r, g, b)
	} else {
		copied = fmt.Sprintf("#%02X%02X%02X", r, g, b)
	}
	setWindowsClipboardText(copied)

	p.done = true
	p.copiedText = copied
	_, _, _ = procReleaseCapture.Call()
	// Hide invisible click-capture overlay immediately so desktop becomes interactive right away
	_, _, _ = procShowWindow.Call(p.overlayHwnd, swHide)
	// Render crisp COPIED badge on loupe briefly before closing
	p.renderLoupeAt(cx, cy)

	go func(ov uintptr) {
		time.Sleep(550 * time.Millisecond)
		if ov != 0 {
			_, _, _ = procPostMessageW.Call(ov, wmClose, 0, 0)
		}
	}(p.overlayHwnd)
}

func (p *colorPickerSession) cancel() {
	if p == nil || p.done {
		return
	}
	p.done = true
	_, _, _ = procReleaseCapture.Call()
	if p.loupeHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(p.loupeHwnd)
		p.loupeHwnd = 0
	}
	if p.overlayHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(p.overlayHwnd)
		p.overlayHwnd = 0
	}
}

func colorPickerWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	p := activePicker
	switch message {
	case wmSetCursor:
		if p != nil && p.hCursor != 0 && !p.done {
			_, _, _ = procSetCursor.Call(p.hCursor)
			return 1
		}
	case wmMouseMove:
		if p != nil && !p.done {
			if p.hCursor != 0 {
				_, _, _ = procSetCursor.Call(p.hCursor)
			}
			if cx, cy, ok := GetCursorPoint(); ok {
				p.renderLoupeAt(cx, cy)
			}
		}
		return 0
	case wmLButtonDown:
		if p != nil && !p.done {
			p.confirmPick()
		}
		return 0
	case wmRButtonDown, wmRButtonUp:
		if p != nil && !p.done {
			p.cancel()
		}
		return 0
	case wmKeyDown:
		if p != nil && !p.done {
			switch uint32(wParam) {
			case vkEscape:
				p.cancel()
			case vkReturn:
				p.confirmPick()
			case vkTab:
				p.rgbMode = !p.rgbMode
				if cx, cy, ok := GetCursorPoint(); ok {
					p.renderLoupeAt(cx, cy)
				}
			case vkLeft, vkRight, vkUp, vkDown:
				if cx, cy, ok := GetCursorPoint(); ok {
					switch uint32(wParam) {
					case vkLeft:
						cx--
					case vkRight:
						cx++
					case vkUp:
						cy--
					case vkDown:
						cy++
					}
					_, _, _ = procSetCursorPos.Call(uintptr(cx), uintptr(cy))
					p.renderLoupeAt(cx, cy)
				}
			}
		}
		return 0
	case wmClose:
		if p != nil {
			if p.loupeHwnd != 0 {
				_, _, _ = procDestroyWindow.Call(p.loupeHwnd)
				p.loupeHwnd = 0
			}
			if p.overlayHwnd != 0 {
				_, _, _ = procDestroyWindow.Call(p.overlayHwnd)
				p.overlayHwnd = 0
			}
		}
		return 0
	case wmDestroy:
		if p != nil && hwnd == p.overlayHwnd {
			_, _, _ = procPostQuitMessage.Call(0)
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// StartScreenColorPicker activates the native Win32 Eyedropper cursor + live 11x11 pixel magnifier.
func StartScreenColorPicker() {
	if !pickerRunning.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer pickerRunning.Store(false)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		restoreDPI := setThreadPerMonitorDPIAwareV2()
		defer restoreDPI()

		snap, err := captureVirtualScreen()
		if err != nil {
			return
		}

		hCursor := createEyedropperCursor()
		if hCursor != 0 {
			defer procDestroyCursor.Call(hCursor)
		}

		hInst, _, _ := procGetModuleHandleW.Call(0)
		overlayClass, _ := syscall.UTF16PtrFromString("AreoColorPickerOverlayClass")
		loupeClass, _ := syscall.UTF16PtrFromString("AreoColorPickerLoupeClass")

		pickerRegOnce.Do(func() {
			wcOv := wndClassExW{
				CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				LpfnWndProc:   syscall.NewCallback(colorPickerWndProc),
				HInstance:     hInst,
				LpszClassName: overlayClass,
			}
			_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcOv)))

			wcLp := wndClassExW{
				CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				LpfnWndProc:   syscall.NewCallback(func(h uintptr, m uint32, w, l uintptr) uintptr {
					ret, _, _ := procDefWindowProcW.Call(h, uintptr(m), w, l)
					return ret
				}),
				HInstance:     hInst,
				LpszClassName: loupeClass,
			}
			_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcLp)))
		})

		// Prepare reusable 32-bit DIB section for 144fps zero-allocation loupe rendering
		screenDC, _, _ := procGetDC.Call(0)
		if screenDC == 0 {
			return
		}
		loupeDC, _, _ := procCreateCompatibleDC.Call(screenDC)
		_, _, _ = procReleaseDC.Call(0, screenDC)
		if loupeDC == 0 {
			return
		}
		defer procDeleteDC.Call(loupeDC)

		var bmi bitmapInfoHeader
		bmi.BiSize = uint32(unsafe.Sizeof(bmi))
		bmi.BiWidth = loupeWidth
		bmi.BiHeight = -loupeHeight
		bmi.BiPlanes = 1
		bmi.BiBitCount = 32
		bmi.BiCompression = biRGB

		var rawBits unsafe.Pointer
		loupeBmp, _, _ := procCreateDIBSection.Call(
			loupeDC,
			uintptr(unsafe.Pointer(&bmi)),
			dibRGBColors,
			uintptr(unsafe.Pointer(&rawBits)),
			0,
			0,
		)
		if loupeBmp == 0 || rawBits == nil {
			return
		}
		defer procDeleteObject.Call(loupeBmp)
		oldBmp, _, _ := procSelectObject.Call(loupeDC, loupeBmp)
		defer procSelectObject.Call(loupeDC, oldBmp)

		// 1. Fullscreen almost-transparent overlay (alpha=1 captures mouse/keys/eyedropper cursor seamlessly)
		ovTitle, _ := syscall.UTF16PtrFromString("Areo Color Picker Overlay")
		overlayHwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow|wsExLayered,
			uintptr(unsafe.Pointer(overlayClass)),
			uintptr(unsafe.Pointer(ovTitle)),
			wsPopup|wsVisible,
			uintptr(snap.originX),
			uintptr(snap.originY),
			uintptr(snap.width),
			uintptr(snap.height),
			0, 0, hInst, 0,
		)
		if overlayHwnd == 0 {
			return
		}
		_, _, _ = procSetLayeredWindowAttributes.Call(overlayHwnd, 0, 1, lwaAlpha)

		// 2. Floating pixel magnifier loupe
		lpTitle, _ := syscall.UTF16PtrFromString("Areo Color Picker Loupe")
		loupeHwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow|wsExLayered|wsExTransparent|wsExNoActivate,
			uintptr(unsafe.Pointer(loupeClass)),
			uintptr(unsafe.Pointer(lpTitle)),
			wsPopup|wsVisible,
			0, 0, loupeWidth, loupeHeight,
			0, 0, hInst, 0,
		)

		session := &colorPickerSession{
			snap:        snap,
			overlayHwnd: overlayHwnd,
			loupeHwnd:   loupeHwnd,
			hCursor:     hCursor,
			loupeDC:     loupeDC,
			loupeBmp:    loupeBmp,
			loupeOldBmp: oldBmp,
			loupeBits:   unsafe.Slice((*byte)(rawBits), loupeWidth*loupeHeight*4),
		}
		activePicker = session
		defer func() {
			activePicker = nil
		}()

		// Focus overlay so Esc / Enter / Tab / Arrow keys work immediately
		_, _, _ = procAllowSetForegroundWindow.Call(^uintptr(0))
		_, _, _ = procSetForegroundWindow.Call(overlayHwnd)
		_, _, _ = procSetCapture.Call(overlayHwnd)
		if hCursor != 0 {
			_, _, _ = procSetCursor.Call(hCursor)
		}

		// Render initial loupe at current cursor position
		if cx, cy, ok := GetCursorPoint(); ok {
			session.renderLoupeAt(cx, cy)
		}

		// Message loop until user clicks or presses Esc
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
