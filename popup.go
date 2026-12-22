package main

import (
	"context"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"mytranslator/internal/platform"
)

// 預設大小（logical px），與 Tauri 版相同
const (
	popupWidth  = 420
	popupHeight = 300
)

// Popup 是跟隨游標的翻譯彈窗。
//
// 不搶焦點：用 SW_SHOWNOACTIVATE 顯示，使用者原本的程式保有焦點。
// Windows 會阻擋背景程式搶前景，硬搶（AttachThreadInput、模擬按鍵）
// 不可靠且會讓焦點來回跳動。顯示期間暫時註冊 Esc 熱鍵，並在點擊
// popup 外或切換到其他視窗時收起。
//
// 也不用 Wails 的 Show()/Hide()：它們會同時切換 WebView2 的可見性，
// 繞過它們只切換視窗本身，WebView2 才能保持可見（見 newPopupWindow）。
type Popup struct {
	app     *application.App
	win     *application.WebviewWindow
	hotkeys *platform.Hotkeys

	mu          sync.Mutex
	stopDismiss context.CancelFunc
	pinned      bool
}

func newPopupWindow(app *application.App) *application.WebviewWindow {
	return app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "popup",
		Title:     "翻譯",
		Width:     popupWidth,
		Height:    popupHeight,
		MinWidth:  280,
		MinHeight: 160,
		Frameless: true,
		// 不用 Hidden：Wails 的 Hidden/Hide() 會連 WebView2 一起隱藏，之後不經
		// Wails Show()（會搶焦點）顯示就是一片空白。改為先在螢幕外正常顯示讓
		// WebView2 可見，啟動後只用 Win32 切換視窗本身。
		InitialPosition: application.WindowXY,
		X:               -32000,
		Y:               -32000,
		AlwaysOnTop:     true,
		BackgroundType:  application.BackgroundTypeTransparent, // 讓圓角外側透明
		URL:             "/#popup",
		Windows:         application.WindowsWindow{HiddenOnTaskbar: true},
	})
}

func (p *Popup) hwnd() uintptr { return uintptr(p.win.NativeWindow()) }

// hideInitial 在 app 啟動後把螢幕外的 popup 收起來。
func (p *Popup) hideInitial() {
	application.InvokeSync(func() { platform.HideRaw(p.hwnd()) })
}

// Show 在游標旁顯示 popup 並翻譯 text。
func (p *Popup) Show(text string) { p.show("translate-request", text) }

// ShowTooLong 在游標旁顯示 popup，說明文字太長而沒有翻譯。
func (p *Popup) ShowTooLong(length int) { p.show("text-too-long", length) }

// show 把 popup 移到游標旁、顯示，並把事件送給前端。
func (p *Popup) show(event string, data any) {
	hwnd := p.hwnd()
	pinned := p.isPinned()
	application.InvokeSync(func() {
		if pinned {
			return // 已顯示在使用者選的位置
		}
		if cx, cy, ok := platform.CursorPos(); ok {
			if scr := p.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: cx, Y: cy}); scr != nil {
				scale := float64(scr.ScaleFactor)
				// 沿用使用者調整過的大小
				w, h, ok := platform.WindowSize(hwnd)
				if !ok {
					w, h = int(popupWidth*scale), int(popupHeight*scale)
				}
				wa := scr.PhysicalWorkArea
				x, y := placePopup(cx, cy, w, h, rect{wa.X, wa.Y, wa.Width, wa.Height}, scale)
				p.win.SetPhysicalBounds(application.Rect{X: x, Y: y, Width: w, Height: h})
			}
		}
		platform.ShowNoActivate(hwnd)
	})
	p.app.Event.Emit(event, data)

	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.pinned {
		p.watch()
	}
}

// watch 開始攔下 Esc，並在點擊外部或切換視窗時收起。呼叫端需持有 mu。
func (p *Popup) watch() {
	p.unwatch()
	ctx, cancel := context.WithCancel(context.Background())
	p.stopDismiss = cancel
	p.hotkeys.SetEscape(true)
	go platform.WatchDismiss(ctx, p.hwnd(), func(string) {
		if ctx.Err() == nil {
			p.dismiss()
		}
	})
}

// unwatch 停止自動收起，把 Esc 還給其他程式。呼叫端需持有 mu。
func (p *Popup) unwatch() {
	if p.stopDismiss != nil {
		p.stopDismiss()
		p.stopDismiss = nil
	}
	p.hotkeys.SetEscape(false)
}

// SetPinned 釘選後不會自動收起，也不再佔用 Esc；再次觸發翻譯時留在原位。
func (p *Popup) SetPinned(pinned bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pinned == pinned {
		return
	}
	p.pinned = pinned
	if pinned {
		p.unwatch()
	} else {
		p.watch()
	}
}

func (p *Popup) isPinned() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pinned
}

// dismiss 是自動收起（Esc 熱鍵、點擊外部、切換視窗），釘選時不動作。
func (p *Popup) dismiss() {
	if !p.isPinned() {
		p.Hide()
	}
}

// Hide 收起 popup 並取消釘選。
func (p *Popup) Hide() {
	p.mu.Lock()
	p.pinned = false
	p.unwatch()
	p.mu.Unlock()
	application.InvokeSync(func() { platform.HideRaw(p.hwnd()) })
}
