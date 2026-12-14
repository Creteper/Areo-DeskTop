//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runRegistryPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartName     = "AreoDeskTop"
	legacyAutoStart   = "AreoTODO"
)

func getExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err == nil {
		return resolved
	}
	return exe
}

func IsAutoStartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	val, _, err := key.GetStringValue(autoStartName)
	if err != nil || strings.TrimSpace(val) == "" {
		return false
	}
	return true
}

func SetAutoStart(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runRegistryPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("打开开机自启注册表失败: %w", err)
	}
	defer key.Close()

	// Clean up legacy AreoTODO entry if present
	_ = key.DeleteValue(legacyAutoStart)

	if !enabled {
		err := key.DeleteValue(autoStartName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}

	exePath := getExecutablePath()
	if exePath == "" {
		return fmt.Errorf("无法获取当前可执行文件路径")
	}

	cmd := fmt.Sprintf(`"%s" --autostart`, exePath)
	return key.SetStringValue(autoStartName, cmd)
}
