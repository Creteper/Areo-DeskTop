//go:build windows

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")
	ole32 = syscall.NewLazyDLL("ole32.dll")

	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procSHGetFileInfoW              = shell32.NewProc("SHGetFileInfoW")
	procSHGetImageList              = shell32.NewProc("SHGetImageList")
	procPrivateExtractIconsW        = user32.NewProc("PrivateExtractIconsW")
	procExpandEnvironmentStringsW   = kernel32.NewProc("ExpandEnvironmentStringsW")
	procDestroyIcon                 = user32.NewProc("DestroyIcon")
	procGetIconInfo                 = user32.NewProc("GetIconInfo")
	procGetDC                       = user32.NewProc("GetDC")
	procReleaseDC                   = user32.NewProc("ReleaseDC")
	procGetObjectW                  = gdi32.NewProc("GetObjectW")
	procGetDIBits                   = gdi32.NewProc("GetDIBits")
	procDeleteObject                = gdi32.NewProc("DeleteObject")
)

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	stgmRead                = 0x00000000
	slgpRawPath             = 0x4

	// IShellItemImageFactory::GetImage flags
	siigbfResizeToFit  = 0x00000000
	siigbfBiggerSizeOk = 0x00000001
	siigbfIconOnly     = 0x00000004

	shgfiIcon         = 0x000000100
	shgfiLargeIcon    = 0x000000000
	shgfiSysIconIndex = 0x000004000

	shilExtraLarge = 0x2 // 48x48
	ildTransparent = 0x00000001

	biRGB        = 0
	dibRGBColors = 0
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// {bcc18b79-ba16-442f-80c4-8a59c30c463b}
	iidShellItemImageFactory = comGUID{
		0xbcc18b79, 0xba16, 0x442f,
		[8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b},
	}
	// {00021401-0000-0000-C000-000000000046}
	clsidShellLink = comGUID{
		0x00021401, 0x0000, 0x0000,
		[8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	// {000214F9-0000-0000-C000-000000000046}
	iidShellLinkW = comGUID{
		0x000214f9, 0x0000, 0x0000,
		[8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	// {0000010b-0000-0000-C000-000000000046}
	iidPersistFile = comGUID{
		0x0000010b, 0x0000, 0x0000,
		[8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	// {46EB5926-582E-4017-9FDF-E8998DAA0950}
	iidImageList = comGUID{
		0x46eb5926, 0x582e, 0x4017,
		[8]byte{0x9f, 0xdf, 0xe8, 0x99, 0x8d, 0xaa, 0x09, 0x50},
	}
)

type shFileInfoW struct {
	HIcon         uintptr
	IIcon         int32
	DwAttributes  uint32
	SzDisplayName [260]uint16
	SzTypeName    [80]uint16
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type gdiBitmap struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	BmBits       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

// --- Dedicated STA COM Worker Thread (guarantees 100% COM apartment compliance for all Shell APIs) ---

type iconRequest struct {
	actionPath string
	resolveLnk bool
	reply      chan string
}

var (
	iconWorkerOnce sync.Once
	iconWorkerCh   chan iconRequest
)

func startIconWorker() {
	iconWorkerOnce.Do(func() {
		iconWorkerCh = make(chan iconRequest, 64)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)
			for req := range iconWorkerCh {
				if req.resolveLnk {
					req.reply <- resolveFileLocationOnSTAThread(req.actionPath)
				} else {
					req.reply <- extractFileIconOnSTAThread(req.actionPath)
				}
			}
		}()
	})
}

// ResolveFileLocationForExplorer resolves a .lnk shortcut or bare system executable (e.g. notepad.exe)
// to its actual target file path on disk so "打开文件所在文件夹" highlights the real app binary.
func ResolveFileLocationForExplorer(actionPath string) string {
	startIconWorker()
	reply := make(chan string, 1)
	iconWorkerCh <- iconRequest{actionPath: actionPath, resolveLnk: true, reply: reply}
	return <-reply
}

func resolveFileLocationOnSTAThread(actionPath string) string {
	resolved := resolveIconSourcePath(actionPath)
	if resolved == "" {
		return ""
	}
	if strings.EqualFold(filepath.Ext(resolved), ".lnk") {
		targetPath, _, _ := resolveLnkShortcut(resolved)
		if targetPath != "" {
			if realTarget := resolveIconSourcePath(targetPath); realTarget != "" {
				return realTarget
			}
		}
	}
	return resolved
}

// ExtractFileIconDataURI extracts a crisp high-resolution Windows Shell icon (Flow Launcher style)
// for .lnk/.url/.exe/.ico/UWP/MSI shortcuts and folders as a transparent base64 PNG data URI.
func ExtractFileIconDataURI(actionPath string) string {
	startIconWorker()
	reply := make(chan string, 1)
	iconWorkerCh <- iconRequest{actionPath: actionPath, reply: reply}
	return <-reply
}

func expandWindowsEnvVars(s string) string {
	trimmed := strings.Trim(strings.TrimSpace(s), `"`)
	if trimmed == "" || !strings.Contains(trimmed, "%") {
		return trimmed
	}
	src, err := syscall.UTF16PtrFromString(trimmed)
	if err != nil {
		return trimmed
	}
	buf := make([]uint16, 1024)
	n, _, _ := procExpandEnvironmentStringsW.Call(
		uintptr(unsafe.Pointer(src)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if n == 0 || int(n) > len(buf) {
		return trimmed
	}
	return syscall.UTF16ToString(buf)
}

// splitIconPathAndIndex handles strings like `"C:\Path\app.exe",0` or `shell32.dll,-154`.
func splitIconPathAndIndex(raw string, fallbackIdx int) (string, int) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fallbackIdx
	}
	if comma := strings.LastIndexByte(s, ','); comma > 0 {
		idxPart := strings.TrimSpace(s[comma+1:])
		if parsed, err := strconv.Atoi(idxPart); err == nil {
			pathPart := strings.Trim(strings.TrimSpace(s[:comma]), `"`)
			return expandWindowsEnvVars(pathPart), parsed
		}
	}
	return expandWindowsEnvVars(s), fallbackIdx
}

func resolveIconSourcePath(action string) string {
	trimmed := strings.Trim(strings.TrimSpace(action), `"`)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)

	// Map well-known Windows system URIs to their real system executables
	if lower == "ms-settings:" {
		winDir := os.Getenv("SystemRoot")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		candidate := filepath.Join(winDir, "ImmersiveControlPanel", "SystemSettings.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		return ""
	}

	// Skip non-file URIs
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "ms-") ||
		strings.HasPrefix(lower, "areo:") ||
		strings.HasPrefix(lower, "calc:") {
		return ""
	}

	expanded := expandWindowsEnvVars(trimmed)
	if _, err := os.Stat(expanded); err == nil {
		return expanded
	}

	// Defeat 32-bit/64-bit Program Files redirection mismatches inside older .lnk shortcuts
	lowerExp := strings.ToLower(expanded)
	if strings.Contains(lowerExp, `\program files (x86)\`) {
		idx := strings.Index(lowerExp, `\program files (x86)\`)
		alt := expanded[:idx] + `\Program Files\` + expanded[idx+len(`\program files (x86)\`):]
		if _, err := os.Stat(alt); err == nil {
			return alt
		}
	} else if strings.Contains(lowerExp, `\program files\`) {
		idx := strings.Index(lowerExp, `\program files\`)
		alt := expanded[:idx] + `\Program Files (x86)\` + expanded[idx+len(`\program files\`):]
		if _, err := os.Stat(alt); err == nil {
			return alt
		}
	}

	// Resolve bare system binaries/DLLs like calc.exe / taskmgr.exe / shell32.dll / imageres.dll
	if !strings.ContainsAny(expanded, `\/`) {
		ext := strings.ToLower(filepath.Ext(expanded))
		if ext == ".exe" || ext == ".dll" || ext == ".ico" || ext == ".cpl" || ext == ".mun" {
			winDir := os.Getenv("SystemRoot")
			if winDir == "" {
				winDir = `C:\Windows`
			}
			candidates := []string{
				filepath.Join(winDir, "System32", expanded),
				filepath.Join(winDir, expanded),
				filepath.Join(winDir, "System32", "WindowsPowerShell", "v1.0", expanded),
				filepath.Join(winDir, "SysWOW64", expanded),
				filepath.Join(winDir, "SystemResources", expanded+".mun"),
			}
			for _, c := range candidates {
				if _, err := os.Stat(c); err == nil {
					return c
				}
			}
		}
	}
	return ""
}

// comVtableSlot reads the function pointer at `index` from a COM object's vtable.
func comVtableSlot(obj uintptr, index uintptr) uintptr {
	vtable := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtable + index*unsafe.Sizeof(uintptr(0))))
}

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	_, _, _ = syscall.SyscallN(comVtableSlot(obj, 2), obj)
}

// resolveLnkShortcut uses COM IShellLinkW + IPersistFile to read a .lnk's custom IconLocation and target Path.
func resolveLnkShortcut(lnkPath string) (targetPath string, iconPath string, iconIdx int) {
	var shellLink uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidShellLinkW)),
		uintptr(unsafe.Pointer(&shellLink)),
	)
	if int32(hr) < 0 || shellLink == 0 {
		return "", "", 0
	}
	defer comRelease(shellLink)

	// QueryInterface for IPersistFile
	var persistFile uintptr
	hr, _, _ = syscall.SyscallN(
		comVtableSlot(shellLink, 0),
		shellLink,
		uintptr(unsafe.Pointer(&iidPersistFile)),
		uintptr(unsafe.Pointer(&persistFile)),
	)
	if int32(hr) < 0 || persistFile == 0 {
		return "", "", 0
	}
	defer comRelease(persistFile)

	pathUTF16, err := syscall.UTF16PtrFromString(lnkPath)
	if err != nil {
		return "", "", 0
	}

	// IPersistFile::Load (vtable slot 5)
	hr, _, _ = syscall.SyscallN(
		comVtableSlot(persistFile, 5),
		persistFile,
		uintptr(unsafe.Pointer(pathUTF16)),
		stgmRead,
	)
	if int32(hr) < 0 {
		return "", "", 0
	}

	// IShellLinkW::GetIconLocation (vtable slot 16)
	iconBuf := make([]uint16, 520)
	var idx int32
	hr, _, _ = syscall.SyscallN(
		comVtableSlot(shellLink, 16),
		shellLink,
		uintptr(unsafe.Pointer(&iconBuf[0])),
		uintptr(len(iconBuf)),
		uintptr(unsafe.Pointer(&idx)),
	)
	if int32(hr) >= 0 {
		rawIcon := strings.TrimSpace(syscall.UTF16ToString(iconBuf))
		if rawIcon != "" {
			iconPath, iconIdx = splitIconPathAndIndex(rawIcon, int(idx))
		}
	}

	// IShellLinkW::GetPath (vtable slot 3) - try standard first, then SLGP_RAWPATH
	targetBuf := make([]uint16, 520)
	hr, _, _ = syscall.SyscallN(
		comVtableSlot(shellLink, 3),
		shellLink,
		uintptr(unsafe.Pointer(&targetBuf[0])),
		uintptr(len(targetBuf)),
		0,
		0,
	)
	if int32(hr) >= 0 {
		targetPath = expandWindowsEnvVars(syscall.UTF16ToString(targetBuf))
	}
	if targetPath == "" {
		targetBuf = make([]uint16, 520)
		hr, _, _ = syscall.SyscallN(
			comVtableSlot(shellLink, 3),
			shellLink,
			uintptr(unsafe.Pointer(&targetBuf[0])),
			uintptr(len(targetBuf)),
			0,
			slgpRawPath,
		)
		if int32(hr) >= 0 {
			targetPath = expandWindowsEnvVars(syscall.UTF16ToString(targetBuf))
		}
	}

	return targetPath, iconPath, iconIdx
}

// parseURLShortcutIcon reads IconFile= and IconIndex= from Windows .url files (Steam, Chrome PWAs, etc.).
func parseURLShortcutIcon(urlPath string) (iconPath string, iconIdx int) {
	f, err := os.Open(urlPath)
	if err != nil {
		return "", 0
	}
	defer f.Close()

	var rawIconFile string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		switch key {
		case "iconfile":
			rawIconFile = val
		case "iconindex":
			if n, err := strconv.Atoi(val); err == nil {
				iconIdx = n
			}
		}
	}
	if rawIconFile != "" {
		iconPath, iconIdx = splitIconPathAndIndex(rawIconFile, iconIdx)
	}
	return iconPath, iconIdx
}

func readDirectImageDataURI(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	var mime string
	switch ext {
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	default:
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 || len(raw) > 2*1024*1024 {
		return ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// extractViaShellItemImageFactory uses Vista+/Win11 IShellItemImageFactory::GetImage (same API as Flow Launcher
// and Windows Explorer) to obtain a crisp 64x64 32-bit ARGB icon for .lnk, .exe, .ico, UWP, and MSI apps.
func extractViaShellItemImageFactory(path string, size int) string {
	if procSHCreateItemFromParsingName.Find() != nil {
		return ""
	}
	pathUTF16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}

	var factory uintptr
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(pathUTF16)),
		0,
		uintptr(unsafe.Pointer(&iidShellItemImageFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if int32(hr) < 0 || factory == 0 {
		return ""
	}
	defer comRelease(factory)

	// On Windows x64, SIZE{cx, cy} (8 bytes) is passed by value in one 64-bit register
	packedSize := uintptr(uint32(size)) | (uintptr(uint32(size)) << 32)
	flagAttempts := []uintptr{
		siigbfIconOnly | siigbfResizeToFit,
		siigbfIconOnly | siigbfBiggerSizeOk,
		siigbfResizeToFit,
	}
	for _, flags := range flagAttempts {
		var hbm uintptr
		hr, _, _ = syscall.SyscallN(
			comVtableSlot(factory, 3), // GetImage
			factory,
			packedSize,
			flags,
			uintptr(unsafe.Pointer(&hbm)),
		)
		if int32(hr) >= 0 && hbm != 0 {
			uri := hbitmapToPNGDataURI(hbm, 0)
			_, _, _ = procDeleteObject.Call(hbm)
			if uri != "" {
				return uri
			}
		}
	}
	return ""
}

// extractViaPrivateExtractIcons extracts a high-res icon directly from .exe/.dll/.ico PE/ICO resources.
func extractViaPrivateExtractIcons(path string, index int, size int) string {
	if procPrivateExtractIconsW.Find() != nil {
		return ""
	}
	pathUTF16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var hIcon uintptr
	var iconID uint32
	ret, _, _ := procPrivateExtractIconsW.Call(
		uintptr(unsafe.Pointer(pathUTF16)),
		uintptr(int32(index)),
		uintptr(size),
		uintptr(size),
		uintptr(unsafe.Pointer(&hIcon)),
		uintptr(unsafe.Pointer(&iconID)),
		1,
		0,
	)
	if ret == 0 || ret == ^uintptr(0) || hIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(hIcon)
	return hiconToPNGDataURI(hIcon)
}

// extractViaSysImageList extracts the 48x48 SHIL_EXTRALARGE system icon without shortcut overlays.
func extractViaSysImageList(path string) string {
	if procSHGetImageList.Find() != nil {
		return ""
	}
	pathUTF16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var shfi shFileInfoW
	ret, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(pathUTF16)),
		0,
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		shgfiSysIconIndex,
	)
	if ret == 0 {
		return ""
	}

	var imgList uintptr
	hr, _, _ := procSHGetImageList.Call(
		shilExtraLarge,
		uintptr(unsafe.Pointer(&iidImageList)),
		uintptr(unsafe.Pointer(&imgList)),
	)
	if int32(hr) < 0 || imgList == 0 {
		return ""
	}
	defer comRelease(imgList)

	// IImageList::GetIcon (vtable slot 10)
	var hIcon uintptr
	hr, _, _ = syscall.SyscallN(
		comVtableSlot(imgList, 10),
		imgList,
		uintptr(shfi.IIcon),
		ildTransparent,
		uintptr(unsafe.Pointer(&hIcon)),
	)
	if int32(hr) < 0 || hIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(hIcon)
	return hiconToPNGDataURI(hIcon)
}

// extractViaSHGetFileInfo is the final rock-solid fallback on the STA COM thread.
func extractViaSHGetFileInfo(path string) string {
	pathUTF16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var shfi shFileInfoW
	ret, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(pathUTF16)),
		0,
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		shgfiIcon|shgfiLargeIcon,
	)
	if ret == 0 || shfi.HIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(shfi.HIcon)
	return hiconToPNGDataURI(shfi.HIcon)
}

func extractIconFromFileAndIndex(filePath string, iconIdx int) string {
	resolved := resolveIconSourcePath(filePath)
	if resolved == "" {
		return ""
	}
	if uri := readDirectImageDataURI(resolved); uri != "" {
		return uri
	}
	// For PE binaries, DLLs, and .ico files, extract the exact high-res resource directly first
	ext := strings.ToLower(filepath.Ext(resolved))
	if ext == ".exe" || ext == ".dll" || ext == ".ico" || ext == ".cpl" || ext == ".mun" {
		for _, sz := range []int{64, 48, 32} {
			if uri := extractViaPrivateExtractIcons(resolved, iconIdx, sz); uri != "" {
				return uri
			}
		}
	}
	if uri := extractViaShellItemImageFactory(resolved, 64); uri != "" {
		return uri
	}
	if uri := extractViaSysImageList(resolved); uri != "" {
		return uri
	}
	return extractViaSHGetFileInfo(resolved)
}

func extractFileIconOnSTAThread(actionPath string) string {
	path := resolveIconSourcePath(actionPath)
	if path == "" {
		return ""
	}

	ext := strings.ToLower(filepath.Ext(path))

	// 1. Handle .url files (Steam games, Chrome PWAs, web shortcuts) via IconFile/IconIndex
	if ext == ".url" {
		if iconFile, iconIdx := parseURLShortcutIcon(path); iconFile != "" {
			if uri := extractIconFromFileAndIndex(iconFile, iconIdx); uri != "" {
				return uri
			}
		}
	}

	// 2. Handle .lnk shortcuts via COM IShellLinkW (resolves custom IconLocation + target .exe cleanly without shortcut arrow!)
	if ext == ".lnk" {
		targetPath, iconPath, iconIdx := resolveLnkShortcut(path)
		if iconPath != "" {
			if uri := extractIconFromFileAndIndex(iconPath, iconIdx); uri != "" {
				return uri
			}
		}
		if targetPath != "" {
			baseTarget := strings.ToLower(filepath.Base(targetPath))
			// Skip generic script/console wrappers so we fall through to the .lnk's own shell icon
			if baseTarget != "cmd.exe" && baseTarget != "powershell.exe" && baseTarget != "wscript.exe" && baseTarget != "rundll32.exe" && baseTarget != "explorer.exe" {
				if uri := extractIconFromFileAndIndex(targetPath, 0); uri != "" {
					return uri
				}
			}
		}
	}

	// 3. Direct PE/ICO resource extraction for executables & icons
	if ext == ".exe" || ext == ".ico" || ext == ".dll" {
		for _, sz := range []int{64, 48, 32} {
			if uri := extractViaPrivateExtractIcons(path, 0, sz); uri != "" {
				return uri
			}
		}
	}

	// 4. Modern Windows 10/11 Shell API (handles UWP apps, MSI advertised Office shortcuts, folders, .lnk fallback)
	if uri := extractViaShellItemImageFactory(path, 64); uri != "" {
		return uri
	}

	// 5. System ImageList (48x48 SHIL_EXTRALARGE)
	if uri := extractViaSysImageList(path); uri != "" {
		return uri
	}

	// 6. Classic SHGetFileInfo fallback on STA COM thread
	return extractViaSHGetFileInfo(path)
}

func hiconToPNGDataURI(hIcon uintptr) string {
	var ii iconInfo
	ok, _, _ := procGetIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&ii)))
	if ok == 0 {
		return ""
	}
	if ii.HbmMask != 0 {
		defer procDeleteObject.Call(ii.HbmMask)
	}
	if ii.HbmColor == 0 {
		return ""
	}
	defer procDeleteObject.Call(ii.HbmColor)
	return hbitmapToPNGDataURI(ii.HbmColor, ii.HbmMask)
}

func hbitmapToPNGDataURI(hbmColor uintptr, hbmMask uintptr) string {
	var bm gdiBitmap
	if n, _, _ := procGetObjectW.Call(hbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); n == 0 {
		return ""
	}
	w := int(bm.BmWidth)
	h := int(bm.BmHeight)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return ""
	}

	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return ""
	}
	defer procReleaseDC.Call(0, hdc)

	var bmi bitmapInfoHeader
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = int32(w)
	bmi.BiHeight = -int32(h) // top-down DIB
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB

	colorPixels := make([]byte, w*h*4)
	lines, _, _ := procGetDIBits.Call(
		hdc,
		hbmColor,
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&colorPixels[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
	)
	if lines == 0 {
		return ""
	}

	// Detect whether bitmap has real alpha channel and whether RGB is premultiplied
	hasAlpha := false
	isPremultiplied := true
	hasAnyColor := false
	for i := 0; i < len(colorPixels); i += 4 {
		b := colorPixels[i]
		g := colorPixels[i+1]
		r := colorPixels[i+2]
		a := colorPixels[i+3]
		if a != 0 {
			hasAlpha = true
		}
		if r != 0 || g != 0 || b != 0 || a != 0 {
			hasAnyColor = true
		}
		if r > a || g > a || b > a {
			isPremultiplied = false
		}
	}
	if !hasAnyColor {
		return ""
	}

	var maskPixels []byte
	if !hasAlpha && hbmMask != 0 {
		maskPixels = make([]byte, w*h*4)
		_, _, _ = procGetDIBits.Call(
			hdc,
			hbmMask,
			0,
			uintptr(h),
			uintptr(unsafe.Pointer(&maskPixels[0])),
			uintptr(unsafe.Pointer(&bmi)),
			dibRGBColors,
		)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	minX, minY := w, h
	maxX, maxY := -1, -1

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 4
			b := colorPixels[off]
			g := colorPixels[off+1]
			r := colorPixels[off+2]
			a := colorPixels[off+3]

			if !hasAlpha {
				if len(maskPixels) == len(colorPixels) && maskPixels[off] > 127 {
					a = 0
				} else {
					a = 255
				}
			} else if isPremultiplied && a > 0 && a < 255 {
				ri := int(r)*255/int(a)
				gi := int(g)*255/int(a)
				bi := int(b)*255/int(a)
				if ri > 255 {
					ri = 255
				}
				if gi > 255 {
					gi = 255
				}
				if bi > 255 {
					bi = 255
				}
				r, g, b = byte(ri), byte(gi), byte(bi)
			}

			img.Pix[off] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = a

			if a > 8 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}

	if maxX < minX || maxY < minY {
		return ""
	}

	// Fix Windows 11 tiny-icon-in-corner bug: if the visible glyph occupies < 60% of a large canvas,
	// tightly recenter it into a clean square PNG so every app icon fills the slot consistently.
	finalImg := img
	visW := maxX - minX + 1
	visH := maxY - minY + 1
	if w >= 48 && visW < (w*60)/100 && visH < (h*60)/100 {
		side := visW
		if visH > side {
			side = visH
		}
		pad := side / 12
		if pad < 2 {
			pad = 2
		}
		outSide := side + pad*2
		cropped := image.NewNRGBA(image.Rect(0, 0, outSide, outSide))
		dstOffX := (outSide - visW) / 2
		dstOffY := (outSide - visH) / 2
		for y := 0; y < visH; y++ {
			for x := 0; x < visW; x++ {
				srcOff := ((minY+y)*w + (minX + x)) * 4
				dstOff := ((dstOffY+y)*outSide + (dstOffX + x)) * 4
				copy(cropped.Pix[dstOff:dstOff+4], img.Pix[srcOff:srcOff+4])
			}
		}
		finalImg = cropped
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, finalImg); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
