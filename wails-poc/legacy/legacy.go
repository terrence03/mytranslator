// Package legacy 讀取 Tauri 版留下的設定與 API key，驗證能否無痛沿用。
package legacy

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// KeyringService 與 Tauri 版 settings.rs 相同
const KeyringService = "com.chienhua.mytranslator"

// Settings 只取 POC 用得到的欄位
type Settings struct {
	TargetLang string `json:"targetLang"`
}

// LoadSettings 讀 tauri-plugin-store 的 %APPDATA%\com.chienhua.mytranslator\settings.json。
// 回傳 found=false 時用預設值。
func LoadSettings() (s Settings, path string, found bool) {
	s = Settings{TargetLang: "zh-TW"}
	dir, err := os.UserConfigDir()
	if err != nil {
		return s, "", false
	}
	path = filepath.Join(dir, KeyringService, "settings.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return s, path, false
	}
	var store struct {
		Settings Settings `json:"settings"`
	}
	if json.Unmarshal(raw, &store) != nil {
		return s, path, false
	}
	if store.Settings.TargetLang != "" {
		s.TargetLang = store.Settings.TargetLang
	}
	return s, path, true
}

// decodeSecret：Rust keyring crate 在 Windows 以 UTF-16LE 存密碼，
// 其他工具可能存 UTF-8。API key 是 ASCII，奇數位元組全為 0 即為 UTF-16LE。
func decodeSecret(b []byte) string {
	if len(b) >= 2 && len(b)%2 == 0 {
		utf16 := true
		for i := 1; i < len(b); i += 2 {
			if b[i] != 0 {
				utf16 = false
				break
			}
		}
		if utf16 {
			out := make([]byte, 0, len(b)/2)
			for i := 0; i < len(b); i += 2 {
				out = append(out, b[i])
			}
			return string(out)
		}
	}
	return string(b)
}
