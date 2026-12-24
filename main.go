package main

import (
	"embed"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Ensure WebView2 allows the reminder chime to play automatically when surfacing from tray
	if os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") == "" {
		_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required")
	}

	startedInBackground := false
	openSettingsOnStart := false
	isLauncherWindow := false
	parentIPC := ""
	parentPID := 0
	launcherHotkey := "Ctrl+Space"

	for _, arg := range os.Args[1:] {
		switch {
		case strings.EqualFold(arg, "--autostart") || strings.EqualFold(arg, "--hidden"):
			startedInBackground = true
		case strings.EqualFold(arg, "--open-settings"):
			openSettingsOnStart = true
		case strings.EqualFold(arg, "--launcher-window"):
			isLauncherWindow = true
		case strings.HasPrefix(arg, "--parent-ipc="):
			parentIPC = strings.TrimPrefix(arg, "--parent-ipc=")
		case strings.HasPrefix(arg, "--parent-pid="):
			if pid, err := strconv.Atoi(strings.TrimPrefix(arg, "--parent-pid=")); err == nil {
				parentPID = pid
			}
		case strings.HasPrefix(arg, "--hotkey="):
			launcherHotkey = strings.TrimPrefix(arg, "--hotkey=")
		}
	}

	if isLauncherWindow {
		launcherApp := NewLauncherApp(parentIPC, parentPID, launcherHotkey)
		userDataDir := ""
		if appData := os.Getenv("APPDATA"); appData != "" {
			userDataDir = filepath.Join(appData, "Areo DeskTop", "webview-launcher")
		}
		err := wails.Run(&options.App{
			Title:            launcherWindowTitle,
			Width:            820,
			Height:           640,
			MinWidth:         820,
			MinHeight:        640,
			MaxWidth:         820,
			MaxHeight:        640,
			DisableResize:    true,
			Frameless:        true,
			AlwaysOnTop:      true,
			StartHidden:      true,
			AssetServer:      &assetserver.Options{Assets: assets},
			BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
			OnStartup:        launcherApp.startup,
			OnBeforeClose:    launcherApp.beforeClose,
			OnShutdown:       launcherApp.shutdown,
			Windows: &windows.Options{
				WebviewIsTransparent:              true,
				WindowIsTranslucent:               true,
				BackdropType:                      windows.None,
				DisableFramelessWindowDecorations: true,
				Theme:                             windows.Dark,
				DisableWindowIcon:                 true,
				WebviewUserDataPath:               userDataDir,
			},
			Linux: &linux.Options{
				WindowIsTranslucent: true,
				WebviewGpuPolicy:    linux.WebviewGpuPolicyAlways,
			},
			Bind: []interface{}{
				launcherApp,
			},
		})
		if err != nil {
			println("Launcher Error:", err.Error())
		}
		return
	}

	app := NewApp(startedInBackground)
	app.openSettingsOnStart = openSettingsOnStart

	err := wails.Run(&options.App{
		Title:         appWindowTitle,
		Width:         1120,
		Height:        720,
		MinWidth:      960,
		MinHeight:     640,
		Frameless:     true,
		StartHidden:   startedInBackground,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.areo.desktop.singleton.v1",
			OnSecondInstanceLaunch: func(secondInstanceData options.SecondInstanceData) {
				app.onSecondInstance(secondInstanceData.Args)
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent:              true,
			WindowIsTranslucent:               true,
			BackdropType:                      windows.None,
			DisableFramelessWindowDecorations: true,
			Theme:                             windows.Dark,
			DisableWindowIcon:                 false,
			OnResume:                          app.onSystemResume,
		},
		Linux: &linux.Options{
			WindowIsTranslucent: true,
			WebviewGpuPolicy:    linux.WebviewGpuPolicyAlways,
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
