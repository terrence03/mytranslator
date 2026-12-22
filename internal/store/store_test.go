package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := Dir
	Dir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { Dir = orig })
	return dir
}

func TestLoadMissingFile(t *testing.T) {
	useTempDir(t)
	v := map[string]int{"a": 1}
	found, err := File{"x.json", "x"}.Load(&v)
	if found || err != nil || v["a"] != 1 {
		t.Fatalf("found=%v err=%v v=%v", found, err, v)
	}
}

func TestSaveLoadRoundTripKeepsOtherKeys(t *testing.T) {
	dir := useTempDir(t)
	p := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(p, []byte(`{"other":{"keep":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := File{"settings.json", "settings"}
	if err := f.Save(map[string]string{"targetLang": "ja"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if found, err := f.Load(&got); !found || err != nil || got["targetLang"] != "ja" {
		t.Fatalf("found=%v err=%v got=%v", found, err, got)
	}
	var other map[string]bool
	if found, _ := (File{"settings.json", "other"}).Load(&other); !found || !other["keep"] {
		t.Fatal("other key lost")
	}
}

func TestReadsTauriStoreFormat(t *testing.T) {
	dir := useTempDir(t)
	tauri := `{
  "settings": {
    "defaultEngine": "gemini",
    "targetLang": "zh-TW",
    "hotkeyEnabled": false
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tauri), 0o644); err != nil {
		t.Fatal(err)
	}
	var s struct {
		DefaultEngine string `json:"defaultEngine"`
		HotkeyEnabled bool   `json:"hotkeyEnabled"`
	}
	found, err := File{"settings.json", "settings"}.Load(&s)
	if !found || err != nil || s.DefaultEngine != "gemini" || s.HotkeyEnabled {
		t.Fatalf("found=%v err=%v s=%+v", found, err, s)
	}
}

func TestCorruptFileFallsBackToBackup(t *testing.T) {
	dir := useTempDir(t)
	p := filepath.Join(dir, "usage.json")
	f := File{"usage.json", "usage"}
	for _, n := range []int{1, 2} {
		if err := f.Save(n); err != nil {
			t.Fatal(err)
		}
	}
	for _, broken := range []string{"", "{\"usage\":", "null"} {
		if err := os.WriteFile(p, []byte(broken), 0o644); err != nil {
			t.Fatal(err)
		}
		var got int
		if found, err := f.Load(&got); broken != "null" && (!found || err != nil || got != 1) {
			t.Fatalf("%q: found=%v err=%v got=%d", broken, found, err, got)
		}
		// 損毀的內容不能蓋掉備份
		if err := f.Save(3); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(p + backupSuffix); !strings.Contains(string(raw), "1") {
			t.Fatalf("%q: backup overwritten: %s", broken, raw)
		}
	}
}
