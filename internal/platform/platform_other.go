//go:build !windows

package platform

import (
	"context"
	"errors"
	"time"
)

const HotkeyLabel = "Ctrl+Alt+T"

type Hotkeys struct{}

func (h *Hotkeys) Run(ready func(error), onTranslate, onEscape func()) {
	ready(errors.New("hotkey not implemented on this platform"))
}

func (h *Hotkeys) SetEscape(on bool) {}

func CursorPos() (x, y int, ok bool) { return 0, 0, false }

func ForegroundIsSelf() bool { return false }

func ShowNoActivate(hwnd uintptr) {}

func HideRaw(hwnd uintptr) {}

func WatchDismiss(ctx context.Context, hwnd uintptr, dismiss func(reason string)) {}

func AutostartEnabled() bool { return false }

func UpgradeAutostart() {}

func waitProcess(pid uint32, timeout time.Duration) {}

func SetInstalledVersion(exe, version string) {}

func SetAutostart(enabled bool) error {
	return errors.New("autostart not implemented on this platform")
}

func WindowSize(hwnd uintptr) (w, h int, ok bool) { return 0, 0, false }
