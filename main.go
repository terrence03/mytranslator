// MyTranslator：選取文字後快速按兩次 Ctrl+C，翻譯結果彈出在游標旁。
package main

import (
	"embed"
	"log"
	"os"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"mytranslator/internal/platform"
	"mytranslator/internal/settings"
	"mytranslator/internal/store"
)

//go:embed all:dist
var assets embed.FS

// 系統匣圖示（go run ./build/icongen 產生）；深色工作列用淺色圖形
//
//go:embed build/tray-light.ico
var trayIconLight []byte

//go:embed build/tray-dark.ico
var trayIconDark []byte

func init() {
	application.RegisterEvent[string]("translate-request")
	application.RegisterEvent[string]("open-engine-settings")
	application.RegisterEvent[int]("text-too-long")
	application.RegisterEvent[int]("update-progress")
	application.RegisterEvent[bool]("hotkey-enabled")
}

func main() {
	// 更新後重新啟動：等舊版結束，否則會被當成重複啟動
	platform.WaitForPrevious(os.Args[1:])

	svc := NewApp(settings.Load())
	var mainWin *application.WebviewWindow

	app := application.New(application.Options{
		Name:        "MyTranslator",
		Description: "Desktop translator with Ctrl+C+C popup translation",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: store.AppID,
			// 重複啟動時改為顯示既有的設定視窗
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWin != nil {
					mainWin.Show()
					mainWin.Focus()
				}
			},
		},
	})
	svc.app = app

	mainWin = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "MyTranslator",
		Width:     860,
		Height:    700,
		MinWidth:  560,
		MinHeight: 480,
		URL:       "/",
		// 開機自動啟動時只留在系統匣
		Hidden: slices.Contains(os.Args[1:], platform.AutostartArg),
	})
	// 關閉視窗只隱藏，app 常駐系統匣
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		mainWin.Hide()
		e.Cancel()
	})

	popup := &Popup{app: app, win: newPopupWindow(app), hotkeys: &svc.hotkeys}
	popup.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		go popup.Hide()
	})
	svc.popup = popup
	svc.showSettings = func() {
		mainWin.Show()
		mainWin.Focus()
	}

	setupTray(app, svc, mainWin)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		popup.hideInitial()
		svc.start()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func setupTray(app *application.App, svc *App, mainWin *application.WebviewWindow) {
	menu := app.NewMenu()
	menu.Add("開啟設定").OnClick(func(*application.Context) {
		mainWin.Show()
		mainWin.Focus()
	})
	toggle := menu.AddCheckbox("啟用複製兩次翻譯", svc.enabled.Load())
	toggle.OnClick(func(ctx *application.Context) {
		enabled := ctx.ClickedMenuItem().Checked()
		_ = svc.setEnabled(enabled)
		app.Event.Emit("hotkey-enabled", enabled) // 更新設定頁的開關
	})
	menu.AddSeparator()
	menu.Add("結束").OnClick(func(*application.Context) { app.Quit() })

	// 設定頁改了開關時同步系統匣勾選
	svc.onEnabledSync = func(enabled bool) { toggle.SetChecked(enabled) }

	tray := app.SystemTray.New()
	tray.SetIcon(trayIconLight)
	tray.SetDarkModeIcon(trayIconDark)
	tray.SetTooltip("MyTranslator")
	tray.SetMenu(menu)
	tray.OnClick(func() { tray.ShowMenu() })
}
