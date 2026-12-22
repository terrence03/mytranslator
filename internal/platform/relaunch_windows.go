//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// uninstallKey 與 build/windows/installer.nsi 的 UNINST_KEY 相同
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\MyTranslator`

func waitProcess(pid uint32, timeout time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return // 已經結束
	}
	defer windows.CloseHandle(h)
	_, _ = windows.WaitForSingleObject(h, uint32(timeout.Milliseconds()))
}

// SetInstalledVersion 更新「已安裝的應用程式」顯示的版本；exe 不是安裝版時不動作。
func SetInstalledVersion(exe, version string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	dir, _, err := k.GetStringValue("InstallLocation")
	if err != nil || !strings.EqualFold(filepath.Clean(dir), filepath.Dir(exe)) {
		return
	}
	_ = k.SetStringValue("DisplayVersion", version)
}
