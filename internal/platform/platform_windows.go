//go:build windows

// Package platform 放 Windows 專屬的小段 Win32 呼叫：快捷鍵、游標、不搶焦點的 popup、開機啟動。
package platform

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
)

const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000
	vkEscape    = 0x1B
	wmHotkey    = 0x0312
	wmApp       = 0x8000
	msgEscOn    = wmApp + 1
	msgEscOff   = wmApp + 2

	idTranslate = 1
	idEscape    = 2
)

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	_       uint32
}

// HotkeyLabel 是備用快捷鍵：翻譯目前剪貼簿內容。
const HotkeyLabel = "Ctrl+Alt+T"

// Hotkeys 管理 RegisterHotKey。RegisterHotKey 綁定呼叫執行緒的訊息佇列，
// 所以全部註冊/解除都在同一條鎖定的 OS thread 上做，其他 goroutine 透過
// PostThreadMessage 請它切換 Esc。
type Hotkeys struct {
	mu       sync.Mutex
	threadID uint32
	onEscape func()
}

// Run 註冊 Ctrl+Alt+T 並跑訊息迴圈；結果透過 ready 回報。永不返回。
func (h *Hotkeys) Run(ready func(error), onTranslate, onEscape func()) {
	runtime.LockOSThread()
	h.mu.Lock()
	h.threadID = windows.GetCurrentThreadId()
	h.onEscape = onEscape
	h.mu.Unlock()

	r, _, err := procRegisterHotKey.Call(0, idTranslate, modControl|modAlt|modNoRepeat, 'T')
	if r == 0 {
		ready(fmt.Errorf("%s 註冊失敗（可能已被其他程式占用）：%v", HotkeyLabel, err))
	} else {
		ready(nil)
	}

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch {
		case m.Message == wmHotkey && m.WParam == idTranslate:
			go onTranslate()
		case m.Message == wmHotkey && m.WParam == idEscape:
			go onEscape()
		case m.Message == msgEscOn:
			procRegisterHotKey.Call(0, idEscape, modNoRepeat, vkEscape)
		case m.Message == msgEscOff:
			procUnregisterHotKey.Call(0, idEscape)
		}
	}
}

// SetEscape 在 popup 顯示期間暫時攔下 Esc（popup 沒有焦點也能用 Esc 關閉）。
func (h *Hotkeys) SetEscape(on bool) {
	h.mu.Lock()
	tid := h.threadID
	h.mu.Unlock()
	if tid == 0 {
		return
	}
	m := uintptr(msgEscOff)
	if on {
		m = msgEscOn
	}
	procPostThreadMessageW.Call(uintptr(tid), m, 0, 0)
}

// CursorPos 回傳實體像素座標（app manifest 為 per-monitor-v2 DPI aware）。
func CursorPos() (x, y int, ok bool) {
	var p point
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y), r != 0
}
