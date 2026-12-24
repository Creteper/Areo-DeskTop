//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode"
	"unsafe"
)

var procGlobalFree = kernel32.NewProc("GlobalFree")

type psOCRResponse struct {
	Language string    `json:"language"`
	Lines    []OCRLine `json:"lines"`
	Error    string    `json:"error"`
}

const windowsOCRScript = `
param([string]$ImgPath)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
$null = [Windows.Globalization.Language, Windows.Globalization, ContentType=WindowsRuntime]

$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and
    $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'
})[0]

function Await-WinRT($WinRtTask, $ResultType) {
    $netTask = $asTaskGeneric.MakeGenericMethod($ResultType).Invoke($null, @($WinRtTask))
    $netTask.Wait(-1) | Out-Null
    return $netTask.Result
}

try {
    $langs = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages
    $ocrEngine = $null
    foreach ($l in $langs) {
        if ($l.LanguageTag -like 'zh-Hans*' -or $l.LanguageTag -like 'zh-CN*') {
            $ocrEngine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($l)
            break
        }
    }
    if ($null -eq $ocrEngine) {
        $ocrEngine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
    }
    if ($null -eq $ocrEngine -and $langs.Count -gt 0) {
        $ocrEngine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($langs[0])
    }
    if ($null -eq $ocrEngine) {
        @{ language = ''; lines = @(); error = '系统未安装 Windows OCR 语言包' } | ConvertTo-Json -Compress -Depth 5
        exit 0
    }

    $storageFile = Await-WinRT ([Windows.Storage.StorageFile]::GetFileFromPathAsync($ImgPath)) ([Windows.Storage.StorageFile])
    $stream = Await-WinRT ($storageFile.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
    $decoder = Await-WinRT ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bitmap = Await-WinRT ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    $result = Await-WinRT ($ocrEngine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])

    $outLines = @()
    foreach ($line in $result.Lines) {
        $words = @()
        $minX = [double]::PositiveInfinity
        $minY = [double]::PositiveInfinity
        $maxX = 0.0
        $maxY = 0.0
        foreach ($w in $line.Words) {
            $r = $w.BoundingRect
            if ($r.X -lt $minX) { $minX = $r.X }
            if ($r.Y -lt $minY) { $minY = $r.Y }
            if (($r.X + $r.Width) -gt $maxX) { $maxX = $r.X + $r.Width }
            if (($r.Y + $r.Height) -gt $maxY) { $maxY = $r.Y + $r.Height }
            $words += [PSCustomObject]@{
                text   = $w.Text
                x      = [math]::Round($r.X, 1)
                y      = [math]::Round($r.Y, 1)
                width  = [math]::Round($r.Width, 1)
                height = [math]::Round($r.Height, 1)
            }
        }
        if ([double]::IsInfinity($minX)) {
            $minX = 0; $minY = 0
        }
        $outLines += [PSCustomObject]@{
            text   = $line.Text
            x      = [math]::Round($minX, 1)
            y      = [math]::Round($minY, 1)
            width  = [math]::Round([math]::Max(0, $maxX - $minX), 1)
            height = [math]::Round([math]::Max(0, $maxY - $minY), 1)
            words  = $words
        }
    }

    $resp = [PSCustomObject]@{
        language = $ocrEngine.RecognizerLanguage.DisplayName
        lines    = $outLines
        error    = ''
    }
    $resp | ConvertTo-Json -Compress -Depth 6
} catch {
    $errResp = [PSCustomObject]@{
        language = ''
        lines    = @()
        error    = $_.Exception.Message
    }
    $errResp | ConvertTo-Json -Compress -Depth 4
}
`

func isCJKOrFullwidth(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF)
}

// smartJoinOCRWords removes artificial spaces that Windows zh-Hans OCR inserts between CJK characters
// while keeping natural spaces between English words and numbers.
func smartJoinOCRWords(words []OCRWord, fallback string) string {
	if len(words) == 0 {
		return strings.TrimSpace(fallback)
	}
	var b strings.Builder
	var prevLast rune
	for i, w := range words {
		txt := strings.TrimSpace(w.Text)
		if txt == "" {
			continue
		}
		runes := []rune(txt)
		first := runes[0]
		if i > 0 && b.Len() > 0 {
			if !isCJKOrFullwidth(prevLast) && !isCJKOrFullwidth(first) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(txt)
		prevLast = runes[len(runes)-1]
	}
	return b.String()
}

// buildLayoutPreservedText orders OCR lines into visual rows (preserving columns & vertical gaps)
// so copying plain text matches the image's visual structure.
func buildLayoutPreservedText(lines []OCRLine) ([]OCRLine, string) {
	if len(lines) == 0 {
		return lines, ""
	}
	sorted := make([]OCRLine, len(lines))
	copy(sorted, lines)
	sort.SliceStable(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].Y-sorted[j].Y) <= 4 {
			return sorted[i].X < sorted[j].X
		}
		return sorted[i].Y < sorted[j].Y
	})

	type visualRow struct {
		lines []OCRLine
		yMid  float64
		avgH  float64
	}
	var rows []visualRow
	for _, ln := range sorted {
		lnMid := ln.Y + ln.Height/2
		placed := false
		for i := range rows {
			tol := math.Max(10, rows[i].avgH*0.55)
			if math.Abs(lnMid-rows[i].yMid) <= tol {
				rows[i].lines = append(rows[i].lines, ln)
				n := float64(len(rows[i].lines))
				rows[i].yMid = (rows[i].yMid*(n-1) + lnMid) / n
				rows[i].avgH = (rows[i].avgH*(n-1) + ln.Height) / n
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, visualRow{
				lines: []OCRLine{ln},
				yMid:  lnMid,
				avgH:  math.Max(12, ln.Height),
			})
		}
	}

	var ordered []OCRLine
	var textRows []string
	var prevBottom float64
	for rIdx, row := range rows {
		sort.SliceStable(row.lines, func(i, j int) bool {
			return row.lines[i].X < row.lines[j].X
		})
		ordered = append(ordered, row.lines...)

		// Insert an extra blank line if there is a significant vertical paragraph gap
		rowTop := row.lines[0].Y
		rowBottom := row.lines[0].Y + row.lines[0].Height
		for _, ln := range row.lines {
			if ln.Y < rowTop {
				rowTop = ln.Y
			}
			if ln.Y+ln.Height > rowBottom {
				rowBottom = ln.Y + ln.Height
			}
		}
		if rIdx > 0 && rowTop-prevBottom > row.avgH*1.15 {
			textRows = append(textRows, "")
		}
		prevBottom = rowBottom

		var parts []string
		for _, ln := range row.lines {
			if ln.Text != "" {
				parts = append(parts, ln.Text)
			}
		}
		textRows = append(textRows, strings.Join(parts, "    "))
	}

	return ordered, strings.Join(textRows, "\n")
}

// preprocessImageForOCR significantly boosts Windows.Media.Ocr accuracy on desktop screenshots:
// 1. Automatically detects dark-mode screenshots (avg luminance < 125) and inverts them to crisp dark-on-white.
// 2. Upscales small/normal UI fonts by 2x-3x via smooth bilinear interpolation (Windows OCR thrives at ~30px glyphs).
// 3. Adds a clean white margin around all 4 edges so tightly cropped edge characters are never dropped.
func preprocessImageForOCR(pngBytes []byte, forceInvert *bool) (outPNG []byte, scale float64, pad int, wasDark bool) {
	srcImg, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return pngBytes, 1.0, 0, false
	}
	b := srcImg.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return pngBytes, 1.0, 0, false
	}

	// Sample average luminance & min/max luminance for adaptive contrast stretch
	var sumLuma float64
	sampleCount := 0
	stepX := sw / 64
	if stepX < 1 {
		stepX = 1
	}
	stepY := sh / 64
	if stepY < 1 {
		stepY = 1
	}
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r16, g16, b16, _ := srcImg.At(x, y).RGBA()
			luma := (0.299*float64(r16>>8) + 0.587*float64(g16>>8) + 0.114*float64(b16>>8))
			sumLuma += luma
			sampleCount++
		}
	}
	avgLuma := 255.0
	if sampleCount > 0 {
		avgLuma = sumLuma / float64(sampleCount)
	}
	invert := avgLuma < 125.0
	if forceInvert != nil {
		invert = *forceInvert
	}

	// Choose upscale factor so small desktop UI fonts reach Windows OCR's sweet spot (~28-40px height)
	maxSide := sw
	if sh > maxSide {
		maxSide = sh
	}
	scale = 2.0
	if maxSide <= 360 {
		scale = 3.0
	} else if maxSide >= 1400 {
		scale = 1.5
	}
	if float64(maxSide)*scale > 2400 {
		scale = 2400.0 / float64(maxSide)
	}
	if scale < 1.0 {
		scale = 1.0
	}

	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	pad = 24
	outW := dw + pad*2
	outH := dh + pad*2

	// Extract source grayscale buffer (inverted for dark-mode screenshots, gently contrast-enhanced)
	srcGray := make([]float64, sw*sh)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			r16, g16, b16, _ := srcImg.At(b.Min.X+x, b.Min.Y+y).RGBA()
			g := 0.299*float64(r16>>8) + 0.587*float64(g16>>8) + 0.114*float64(b16>>8)
			if invert {
				g = 255.0 - g
			}
			// Mild S-curve contrast boost centered at 128 to sharpen anti-aliased UI glyphs
			g = (g-128.0)*1.18 + 128.0
			if g < 0 {
				g = 0
			} else if g > 255 {
				g = 255
			}
			srcGray[y*sw+x] = g
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	// Fill margin with clean white
	white := color.RGBA{255, 255, 255, 255}
	for y := 0; y < outH; y++ {
		for x := 0; x < outW; x++ {
			dst.SetRGBA(x, y, white)
		}
	}

	// Smooth bilinear upscale into padded center
	for y := 0; y < dh; y++ {
		fy := (float64(y)+0.5)/scale - 0.5
		if fy < 0 {
			fy = 0
		} else if fy > float64(sh-1) {
			fy = float64(sh - 1)
		}
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)

		for x := 0; x < dw; x++ {
			fx := (float64(x)+0.5)/scale - 0.5
			if fx < 0 {
				fx = 0
			} else if fx > float64(sw-1) {
				fx = float64(sw - 1)
			}
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)

			v00 := srcGray[y0*sw+x0]
			v10 := srcGray[y0*sw+x1]
			v01 := srcGray[y1*sw+x0]
			v11 := srcGray[y1*sw+x1]
			val := (v00*(1-wx)+v10*wx)*(1-wy) + (v01*(1-wx)+v11*wx)*wy
			c := byte(math.Round(val))
			off := dst.PixOffset(x+pad, y+pad)
			dst.Pix[off] = c
			dst.Pix[off+1] = c
			dst.Pix[off+2] = c
			dst.Pix[off+3] = 255
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return pngBytes, 1.0, 0, invert
	}
	return buf.Bytes(), scale, pad, invert
}

func executeWindowsOCRScript(pngBytes []byte) (psOCRResponse, error) {
	tmpImg, err := os.CreateTemp("", "areo-ocr-*.png")
	if err != nil {
		return psOCRResponse{}, fmt.Errorf("创建临时图片失败: %v", err)
	}
	tmpImgPath := tmpImg.Name()
	_, writeErr := tmpImg.Write(pngBytes)
	_ = tmpImg.Close()
	defer os.Remove(tmpImgPath)
	if writeErr != nil {
		return psOCRResponse{}, fmt.Errorf("写入临时图片失败: %v", writeErr)
	}

	tmpScript, err := os.CreateTemp("", "areo-ocr-*.ps1")
	if err != nil {
		return psOCRResponse{}, fmt.Errorf("创建 OCR 脚本失败: %v", err)
	}
	tmpScriptPath := tmpScript.Name()
	_, _ = tmpScript.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for PowerShell 5.1
	_, _ = tmpScript.WriteString(windowsOCRScript)
	_ = tmpScript.Close()
	defer os.Remove(tmpScriptPath)

	cmd := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-File", tmpScriptPath,
		"-ImgPath", tmpImgPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if runErr := cmd.Run(); runErr != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = runErr.Error()
		}
		return psOCRResponse{}, fmt.Errorf("文字识别失败: %s", errMsg)
	}

	rawOut := strings.TrimSpace(stdout.String())
	if idx := strings.Index(rawOut, "{"); idx > 0 {
		rawOut = rawOut[idx:]
	}

	var parsed psOCRResponse
	if err := json.Unmarshal([]byte(rawOut), &parsed); err != nil {
		return psOCRResponse{}, fmt.Errorf("解析 OCR 结果失败: %v", err)
	}
	return parsed, nil
}

func remapOCRCoords(lines []OCRLine, scale float64, pad int, imgW, imgH int) {
	if scale <= 0 {
		scale = 1
	}
	clamp := func(v, maxV float64) float64 {
		if v < 0 {
			return 0
		}
		if v > maxV {
			return maxV
		}
		return v
	}
	fw, fh := float64(imgW), float64(imgH)
	for i := range lines {
		lines[i].X = math.Round(clamp((lines[i].X-float64(pad))/scale, fw)*10) / 10
		lines[i].Y = math.Round(clamp((lines[i].Y-float64(pad))/scale, fh)*10) / 10
		lines[i].Width = math.Round(clamp(lines[i].Width/scale, fw-lines[i].X)*10) / 10
		lines[i].Height = math.Round(clamp(lines[i].Height/scale, fh-lines[i].Y)*10) / 10
		for j := range lines[i].Words {
			w := &lines[i].Words[j]
			w.X = math.Round(clamp((w.X-float64(pad))/scale, fw)*10) / 10
			w.Y = math.Round(clamp((w.Y-float64(pad))/scale, fh)*10) / 10
			w.Width = math.Round(clamp(w.Width/scale, fw-w.X)*10) / 10
			w.Height = math.Round(clamp(w.Height/scale, fh-w.Y)*10) / 10
		}
	}
}

// RunWindowsOCR recognizes text and pixel bounding boxes from PNG bytes using native Windows.Media.Ocr
// with adaptive dark-mode inversion, 2x-3x upscaling, and margin padding for high desktop UI accuracy.
func RunWindowsOCR(pngBytes []byte, imgW, imgH int) OCRResult {
	res := OCRResult{
		ImageDataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
		ImageWidth:   imgW,
		ImageHeight:  imgH,
		Lines:        []OCRLine{},
	}
	if len(pngBytes) == 0 {
		res.Error = "截图数据为空"
		return res
	}

	procPNG, scale, pad, wasDark := preprocessImageForOCR(pngBytes, nil)
	parsed, err := executeWindowsOCRScript(procPNG)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if parsed.Error != "" {
		res.Error = parsed.Error
		return res
	}

	// If primary pass detected no lines (e.g. mixed light/dark screenshot), retry opposite polarity automatically
	if len(parsed.Lines) == 0 {
		altInvert := !wasDark
		altPNG, altScale, altPad, _ := preprocessImageForOCR(pngBytes, &altInvert)
		if altParsed, altErr := executeWindowsOCRScript(altPNG); altErr == nil && altParsed.Error == "" && len(altParsed.Lines) > 0 {
			parsed = altParsed
			scale = altScale
			pad = altPad
		}
	}

	remapOCRCoords(parsed.Lines, scale, pad, imgW, imgH)
	for i := range parsed.Lines {
		parsed.Lines[i].Text = smartJoinOCRWords(parsed.Lines[i].Words, parsed.Lines[i].Text)
	}
	ordered, fullText := buildLayoutPreservedText(parsed.Lines)
	res.Language = parsed.Language
	res.Lines = ordered
	res.FullText = fullText
	return res
}

// copyPNGBytesToClipboard decodes PNG bytes and writes a CF_DIB bitmap to the Windows clipboard.
func copyPNGBytesToClipboard(pngBytes []byte) bool {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false
	}

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = int32(h) // bottom-up DIB
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB
	bmi.BiSizeImage = uint32(w * h * 4)

	headerSize := int(unsafe.Sizeof(bmi))
	totalSize := headerSize + w*h*4

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(totalSize))
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}

	dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), totalSize)
	hdrBytes := unsafe.Slice((*byte)(unsafe.Pointer(&bmi)), headerSize)
	copy(dst[:headerSize], hdrBytes)

	pix := dst[headerSize:]
	for y := 0; y < h; y++ {
		dstRow := (h - 1 - y) * w * 4
		for x := 0; x < w; x++ {
			r16, g16, b16, a16 := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			off := dstRow + x*4
			pix[off] = byte(b16 >> 8)
			pix[off+1] = byte(g16 >> 8)
			pix[off+2] = byte(r16 >> 8)
			pix[off+3] = byte(a16 >> 8)
		}
	}
	_, _, _ = procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	defer procCloseClipboard.Call()
	_, _, _ = procEmptyClipboard.Call()
	setOk, _, _ := procSetClipboardData.Call(cfDIB, hMem)
	if setOk == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	return true
}

// savePNGBytesWithDialog opens a native Windows Save File dialog and writes pngBytes to disk.
func savePNGBytesWithDialog(pngBytes []byte) bool {
	if len(pngBytes) == 0 {
		return false
	}
	homeDir, _ := os.UserHomeDir()
	initDir := filepath.Join(homeDir, "Pictures")
	if _, err := os.Stat(initDir); err != nil {
		initDir = homeDir
	}
	defaultName := fmt.Sprintf("Areo_OCR_%s.png", filepath.Base(fmt.Sprintf("%d", os.Getpid())))
	fileBuf := make([]uint16, 1024)
	nameU16, _ := syscall.UTF16FromString(defaultName)
	copy(fileBuf, nameU16)

	filter := []uint16{'P', 'N', 'G', ' ', '(', '*', '.', 'p', 'n', 'g', ')', 0, '*', '.', 'p', 'n', 'g', 0, 0}
	titlePtr, _ := syscall.UTF16PtrFromString("保存截图")
	defExtPtr, _ := syscall.UTF16PtrFromString("png")
	initDirPtr, _ := syscall.UTF16PtrFromString(initDir)

	var ofn openFileNameW
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.LpstrFilter = &filter[0]
	ofn.NFilterIndex = 1
	ofn.LpstrFile = &fileBuf[0]
	ofn.NMaxFile = uint32(len(fileBuf))
	ofn.LpstrInitialDir = initDirPtr
	ofn.LpstrTitle = titlePtr
	ofn.LpstrDefExt = defExtPtr
	ofn.Flags = ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir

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
	return os.WriteFile(outPath, pngBytes, 0o644) == nil
}
