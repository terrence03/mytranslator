//go:build windows

package platform

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey            = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupApproveKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	// AutostartName 與 Tauri 版（tauri-plugin-autostart）相同，升級後開關狀態沿用
	AutostartName = "MyTranslator"
)

// AutostartEnabled 回報 HKCU Run 是否有本程式的項目。
func AutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(AutostartName)
	return err == nil
}

// UpgradeAutostart 替舊版寫入的項目補上 AutostartArg。只處理指向目前執行檔的項目，
// 也不動工作管理員的停用標記。
func UpgradeAutostart() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if v, _, err := k.GetStringValue(AutostartName); err == nil && v == `"`+exe+`"` {
		_ = k.SetStringValue(AutostartName, autostartCommand(exe))
	}
}

// SetAutostart 寫入或移除 HKCU Run 項目，指向目前執行檔。
func SetAutostart(enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		if err := k.DeleteValue(AutostartName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := k.SetStringValue(AutostartName, autostartCommand(exe)); err != nil {
		return err
	}
	// 使用者若曾在工作管理員停用，清掉停用標記，讓這裡的開關確實生效
	if ak, err := registry.OpenKey(registry.CURRENT_USER, startupApproveKey, registry.SET_VALUE); err == nil {
		_ = ak.DeleteValue(AutostartName)
		ak.Close()
	}
	return nil
}
