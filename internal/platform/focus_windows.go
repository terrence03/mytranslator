//go:build windows

package platform

import (
	"context"
	"time"
	"unsafe"
)

var (
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
)

const (
	swHide           = 0
	swShowNoActivate = 4
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	vkLButton        = 0x01
	vkRButton        = 0x02
	vkMButton        = 0x04
)

var hwndTopmost = ^uintptr(0) // HWND_TOPMOST = (HWND)-1

// ShowNoActivate 顯示 popup 但不搶焦點：使用者原本的程式保有焦點，
// 避免與 Windows 的前景鎖定機制角力。
func ShowNoActivate(hwnd uintptr) {
	procShowWindow.Call(hwnd, swShowNoActivate)
	procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
}

// HideRaw 只隱藏視窗本身，WebView2 保持可見（Wails 的 Hide() 會連 WebView2 一起隱藏）。
func HideRaw(hwnd uintptr) {
	procShowWindow.Call(hwnd, swHide)
}

func foreground() uintptr {
	fg, _, _ := procGetForegroundWindow.Call()
	return fg
}

func keyDown(vk uintptr) bool {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return uint16(r)&0x8000 != 0
}

func anyMouseDown() bool {
	return keyDown(vkLButton) || keyDown(vkRButton) || keyDown(vkMButton)
}

type winRect struct{ Left, Top, Right, Bottom int32 }

// WindowSize 回傳視窗目前的實體像素大小（使用者調整過的大小會保留）。
func WindowSize(hwnd uintptr) (w, h int, ok bool) {
	var r winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return 0, 0, false
	}
	return int(r.Right - r.Left), int(r.Bottom - r.Top), true
}

func cursorInside(hwnd uintptr) bool {
	var r winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	x, y, ok := CursorPos()
	return ok && int32(x) >= r.Left && int32(x) < r.Right && int32(y) >= r.Top && int32(y) < r.Bottom
}

// WatchDismiss 在 popup 顯示期間輪詢：滑鼠在 popup 外按下，或前景切到
// 「既不是原本的程式也不是 popup」的視窗時呼叫 dismiss。ctx 結束即停止。
func WatchDismiss(ctx context.Context, hwnd uintptr, dismiss func(reason string)) {
	origin := foreground()
	wasDown := anyMouseDown()
	tick := time.NewTicker(30 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		down := anyMouseDown()
		if down && !wasDown && !cursorInside(hwnd) {
			dismiss("點擊 popup 外")
			return
		}
		wasDown = down
		if fg := foreground(); fg != 0 && fg != origin && fg != hwnd {
			// 使用者點進 popup 後 popup 成為前景，之後以它為基準
			if ForegroundIsSelf() {
				origin = fg
				continue
			}
			dismiss("切換到其他視窗")
			return
		}
	}
}
