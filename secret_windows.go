//go:build windows

package main

import (
	"encoding/base64"
	"strings"
	"syscall"
	"unsafe"
)

var (
	crypt32              = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData = crypt32.NewProc("CryptProtectData")
	procCryptUnprotect   = crypt32.NewProc("CryptUnprotectData")
	procLocalFree        = kernel32.NewProc("LocalFree")
)

const (
	cryptProtectUIForbidden = 0x01
	dpapiSecretPrefix       = "dpapi:"
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

// encryptLocalSecret protects sensitive credentials (such as AI API keys) using Windows DPAPI
// bound to the current Windows user account so state.json never stores plaintext secrets on disk.
func encryptLocalSecret(plain string) string {
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" || strings.HasPrefix(trimmed, dpapiSecretPrefix) {
		return trimmed
	}
	raw := []byte(trimmed)
	inBlob := dataBlob{
		cbData: uint32(len(raw)),
		pbData: &raw[0],
	}
	var outBlob dataBlob
	ok, _, _ := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ok == 0 || outBlob.pbData == nil || outBlob.cbData == 0 {
		return trimmed
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	enc := unsafe.Slice(outBlob.pbData, outBlob.cbData)
	return dpapiSecretPrefix + base64.StdEncoding.EncodeToString(enc)
}

// decryptLocalSecret decrypts a Windows DPAPI protected secret back into memory.
func decryptLocalSecret(stored string) string {
	if !strings.HasPrefix(stored, dpapiSecretPrefix) {
		return stored
	}
	enc, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, dpapiSecretPrefix))
	if err != nil || len(enc) == 0 {
		return ""
	}
	inBlob := dataBlob{
		cbData: uint32(len(enc)),
		pbData: &enc[0],
	}
	var outBlob dataBlob
	ok, _, _ := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ok == 0 || outBlob.pbData == nil || outBlob.cbData == 0 {
		return ""
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	plain := unsafe.Slice(outBlob.pbData, outBlob.cbData)
	return string(plain)
}
