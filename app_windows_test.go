//go:build windows

package main

import "testing"

func TestWindowsSpecificLauncherFeatures(t *testing.T) {
	// Test preset & custom Win32 hotkey parser
	if mods, vk := parseLauncherHotkey("Alt+Q"); mods != (modAlt|modNoRepeat) || vk != uint32('Q') {
		t.Fatalf("expected Alt+Q -> mods=%x vk=%x, got mods=%x vk=%x", modAlt|modNoRepeat, uint32('Q'), mods, vk)
	}
	if mods, vk := parseLauncherHotkey("Ctrl+Shift+F5"); mods != (modControl|modShift|modNoRepeat) || vk != 0x74 {
		t.Fatalf("expected Ctrl+Shift+F5 -> mods=%x vk=0x74, got mods=%x vk=%x", modControl|modShift|modNoRepeat, mods, vk)
	}
	if mods, vk := parseLauncherHotkey("Alt+A"); mods != (modAlt|modNoRepeat) || vk != uint32('A') {
		t.Fatalf("expected Alt+A -> mods=%x vk=%x, got mods=%x vk=%x", modAlt|modNoRepeat, uint32('A'), mods, vk)
	}
	if mods, vk := parseLauncherHotkey("F1"); mods != modNoRepeat || vk != 0x70 {
		t.Fatalf("expected standalone F1 -> mods=%x vk=0x70, got mods=%x vk=%x", modNoRepeat, mods, vk)
	}

	// Test Windows DPAPI round-trip secret encryption for AI API keys
	const sampleKey = "sk-areo-dpapi-test-123456"
	enc := encryptLocalSecret(sampleKey)
	if enc == sampleKey || len(enc) <= len(dpapiSecretPrefix) {
		t.Fatalf("expected DPAPI encrypted secret to differ from plaintext, got %q", enc)
	}
	if dec := decryptLocalSecret(enc); dec != sampleKey {
		t.Fatalf("expected DPAPI decrypt to recover %q, got %q", sampleKey, dec)
	}

	// Test custom Win32 eyedropper cursor creation
	if hCur := createEyedropperCursor(); hCur == 0 {
		t.Fatalf("expected createEyedropperCursor() to return a valid HCURSOR")
	} else {
		_, _, _ = procDestroyCursor.Call(hCur)
	}

	// Test native Windows icon extraction returns real PNG data URIs for system apps
	for _, sysApp := range []string{"notepad.exe", "calc.exe", "taskmgr.exe", "explorer.exe", "control.exe", "powershell.exe"} {
		iconURI := ExtractFileIconDataURI(sysApp)
		if len(iconURI) < 100 || iconURI[:22] != "data:image/png;base64," {
			t.Fatalf("expected valid base64 PNG icon for %s, got len=%d", sysApp, len(iconURI))
		}
	}
}
