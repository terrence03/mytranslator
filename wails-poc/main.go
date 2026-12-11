// MyTranslator Wails POC（僅 Windows）：驗證以剪貼簿流水號偵測 Ctrl+C+C、
// 備用快捷鍵、系統匣、跟隨游標的 popup，以及沿用 Tauri 版的設定與 API key。
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"mytranslatorpoc/trigger"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/tray.png
var trayIcon []byte

func init() {
	application.RegisterEvent[Status]("status")
	application.RegisterEvent[trigger.Change]("clipboard-change")
	application.RegisterEvent[TranslateRequest]("translate-request")
}

func main() {
	svc := &Service{}
	var mainWin *application.WebviewWindow

	app := application.New(application.Options{
		Name:        "MyTranslator POC",
		Description: "Wails POC for MyTranslator",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.chienhua.mytranslator.poc",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWin != nil {
					mainWin.Show()
					mainWin.Focus()
				}
			},
		},
	})
	svc.app = app
	svc.init()

	mainWin = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "MyTranslator POC",
		Width:     760,
		Height:    640,
		MinWidth:  560,
		MinHeight: 480,
		URL:       "/",
	})
	// 關閉視窗只隱藏，app 常駐系統匣
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		mainWin.Hide()
		e.Cancel()
	})

	popup := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        "popup",
		Title:       "翻譯",
		Width:       popupWidth,
		Height:      popupHeight,
		Frameless:   true,
		AlwaysOnTop: true,
		// 不用 Hidden：Wails 的 Hidden/Hide() 會連 WebView2 一起隱藏，之後若不經
		// Wails Show()（會搶焦點）顯示就是一片空白。改為先在螢幕外正常顯示讓
		// WebView2 可見，啟動後只用 Win32 切換視窗本身（見 Service.start）。
		InitialPosition: application.WindowXY,
		X:               -32000,
		Y:               -32000,
		URL:             "/#popup",
		// 讓 .card 的圓角外側透明
		BackgroundType: application.BackgroundTypeTransparent,
		Windows:        application.WindowsWindow{HiddenOnTaskbar: true},
	})
	popup.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		go svc.HidePopup()
	})
	svc.popup = popup

	menu := app.NewMenu()
	menu.Add("開啟設定").OnClick(func(*application.Context) {
		mainWin.Show()
		mainWin.Focus()
	})
	toggle := menu.AddCheckbox("啟用複製兩次翻譯", true)
	toggle.OnClick(func(ctx *application.Context) {
		svc.SetEnabled(ctx.ClickedMenuItem().Checked())
	})
	menu.AddSeparator()
	menu.Add("結束").OnClick(func(*application.Context) { app.Quit() })

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("MyTranslator POC")
	tray.SetMenu(menu)
	tray.OnClick(func() { tray.ShowMenu() })

	// 設定頁改開關時同步系統匣勾選
	app.Event.On("status", func(e *application.CustomEvent) {
		if st, ok := e.Data.(Status); ok && toggle.Checked() != st.Enabled {
			toggle.SetChecked(st.Enabled)
		}
	})

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		svc.start()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
