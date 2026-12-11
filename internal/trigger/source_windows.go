//go:build windows

package trigger

import "golang.org/x/sys/windows"

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
)

const vkControl = 0x11

// WindowsSource 不需要任何 hook 或權限：兩個 API 都是唯讀查詢。
type WindowsSource struct{}

func (WindowsSource) Seq() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

func (WindowsSource) ModifierDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(vkControl)
	return uint16(r)&0x8000 != 0
}

// NewPlatformSource 回傳目前平台的實作。
func NewPlatformSource() (Source, error) { return WindowsSource{}, nil }
