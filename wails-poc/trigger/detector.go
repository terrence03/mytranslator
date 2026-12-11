// Package trigger 用「剪貼簿變化」偵測雙擊複製，取代全域鍵盤監聽。
//
// 原理：每次 Ctrl+C 都會讓系統剪貼簿流水號遞增（Windows 的
// GetClipboardSequenceNumber，macOS 的 NSPasteboard.changeCount）。
// 只要 400ms 內出現兩次「按著 Ctrl 時發生的剪貼簿變化」，就視為 Ctrl+C+C。
// 不需要鍵盤 hook，也就不需要 macOS 的輔助使用權限。
package trigger

import "time"

const (
	// DoublePressWindow 兩次複製之間的最大間隔
	DoublePressWindow = 400 * time.Millisecond
	// MinGap 比這更近的兩次變化視為同一次複製（有些程式一次複製會寫入多次剪貼簿）。
	// 人手連按兩次不可能快於約 70ms，所以不會吃掉真正的雙擊。
	MinGap = 60 * time.Millisecond
)

// Detector 是雙擊複製的狀態機，與平台無關，方便單元測試。
type Detector struct {
	lastChange time.Time
	armedAt    time.Time
	armed      bool
}

// OnChange 在每次偵測到剪貼簿變化時呼叫。modifierHeld 表示變化發生時
// 複製修飾鍵（Windows: Ctrl，macOS: Cmd）是否按著或剛放開。
// 回傳 true 表示偵測到雙擊複製，應觸發翻譯。
func (d *Detector) OnChange(now time.Time, modifierHeld bool) bool {
	if !d.lastChange.IsZero() && now.Sub(d.lastChange) < MinGap {
		// 同一次複製的連續寫入，延長這個 burst 但不計數
		d.lastChange = now
		return false
	}
	d.lastChange = now

	if !modifierHeld {
		// 程式自己寫剪貼簿（或右鍵選單複製），打斷序列
		d.armed = false
		return false
	}
	if d.armed && now.Sub(d.armedAt) <= DoublePressWindow {
		d.armed = false
		return true
	}
	d.armed = true
	d.armedAt = now
	return false
}
