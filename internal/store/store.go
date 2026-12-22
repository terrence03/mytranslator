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

const backupSuffix = ".bak"

// Load 把 key 的值解到 v。檔案不存在時回傳 (false, nil)，v 不變。
// 檔案損毀或無法讀取時改用上一次儲存前的備份。
func (f File) Load(v any) (bool, error) {
	p, err := f.path()
	if err != nil {
		return false, err
	}
	found, err := f.load(p, v)
	if err != nil {
		if ok, bakErr := f.load(p+backupSuffix, v); ok && bakErr == nil {
			return true, nil
		}
	}
	return found, err
}

func (f File) load(p string, v any) (bool, error) {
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

// Save 寫入 key 的值，保留檔案中其他 key。先寫暫存檔再改名，避免寫到一半損毀；
// 原本的內容留作備份。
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
		// 損毀的舊檔直接覆蓋，也不能拿來蓋掉完好的備份
		if json.Unmarshal(raw, &doc) == nil && doc != nil {
			_ = os.WriteFile(p+backupSuffix, raw, 0o644)
		} else {
			doc = map[string]json.RawMessage{}
		}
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
	if err := writeSync(tmp, out); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// writeSync 確定內容寫入磁碟才返回，否則改名後斷電可能留下空檔。
func writeSync(p string, b []byte) error {
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
