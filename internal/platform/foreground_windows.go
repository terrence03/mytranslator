//go:build windows

package platform

import (
	"os"
	"unsafe"
)

var procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")

// ForegroundIsSelf 回報目前前景視窗是否屬於本程式。
func ForegroundIsSelf() bool {
	hwnd := foreground()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return int(pid) == os.Getpid()
}
