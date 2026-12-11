// Package store 讀寫 %APPDATA%\com.chienhua.mytranslator 下的 JSON 檔。
//
// 格式與 Tauri 版的 tauri-plugin-store 相同（{"<key>": <value>}），
// 從 Tauri 版升級時設定與用量可直接沿用。
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// AppID 與 Tauri 版的 identifier 相同，也用作憑證庫 service 名稱。
const AppID = "com.chienhua.mytranslator"

// Dir 回傳資料目錄；測試可覆寫。
var Dir = func() (string, error) {
	base, err := os.UserConfigDir() // Windows: %APPDATA%
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppID), nil
}

// File 是單一 JSON 檔中的一個頂層 key。
type File struct {
	Name string // 例如 "settings.json"
	Key  string // 例如 "settings"
}

func (f File) path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, f.Name), nil
}

// Load 把 key 的值解到 v。檔案不存在時回傳 (false, nil)，v 不變。
func (f File) Load(v any) (bool, error) {
	p, err := f.path()
	if err != nil {
		return false, err
	}
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, err
	}
	val, ok := doc[f.Key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(val, v)
}

// Save 寫入 key 的值，保留檔案中其他 key。先寫暫存檔再改名，避免寫到一半損毀。
func (f File) Save(v any) error {
	p, err := f.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	doc := map[string]json.RawMessage{}
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &doc) // 損毀的舊檔直接覆蓋
	}
	val, err := json.Marshal(v)
	if err != nil {
		return err
	}
	doc[f.Key] = val
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
