package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// serve 模擬 GitHub：最新版為 9.0.0，body 是下載到的內容。
func serve(t *testing.T, body string, edit func(*asset)) {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	oldURL, oldPrefix := latestURL, downloadPrefix
	latestURL, downloadPrefix = srv.URL+"/latest", srv.URL+"/dl/"
	t.Cleanup(func() { latestURL, downloadPrefix = oldURL, oldPrefix; srv.Close() })

	a := asset{
		Name:   "MyTranslator-9.0.0-portable.exe",
		Size:   int64(len("new version")),
		Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("new version"))),
		URL:    downloadPrefix + "app.exe",
	}
	if edit != nil {
		edit(&a)
	}
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(release{TagName: "v9.0.0", Assets: []asset{a}})
	})
	mux.HandleFunc("/dl/app.exe", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) })
}

func tempExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "MyTranslator.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func content(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstall(t *testing.T) {
	serve(t, "new version", nil)
	exe := tempExe(t)
	last := -1
	v, err := Install(context.Background(), "1.0.0", exe, func(p int) { last = p })
	if err != nil || v != "9.0.0" || last != 100 {
		t.Fatalf("v=%q err=%v progress=%d", v, err, last)
	}
	if content(t, exe) != "new version" || content(t, exe+oldSuffix) != "old version" {
		t.Fatal("exe not replaced")
	}
	if err := Rollback(exe); err != nil || content(t, exe) != "old version" {
		t.Fatalf("rollback: %v", err)
	}
	Cleanup(exe)
	if files, _ := os.ReadDir(filepath.Dir(exe)); len(files) != 1 {
		t.Fatalf("leftovers: %v", files)
	}
}

// 任何不符的情況都不能動到原本的執行檔。
func TestInstallRejects(t *testing.T) {
	cases := map[string]struct {
		current, body string
		edit          func(*asset)
	}{
		"內容被竄改":  {"1.0.0", "bad version", nil},
		"下載不完整":  {"1.0.0", "new", nil},
		"內容過長":   {"1.0.0", "new version plus more", nil},
		"沒有雜湊":   {"1.0.0", "new version", func(a *asset) { a.Digest = "" }},
		"下載位置不符": {"1.0.0", "new version", func(a *asset) { a.URL = "https://example.com/app.exe" }},
		"沒有對應檔案": {"1.0.0", "new version", func(a *asset) { a.Name = "other.exe" }},
		"不是新版":   {"9.0.0", "new version", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			serve(t, c.body, c.edit)
			exe := tempExe(t)
			if _, err := Install(context.Background(), c.current, exe, func(int) {}); err == nil {
				t.Fatal("want error")
			}
			if content(t, exe) != "old version" {
				t.Fatal("exe changed")
			}
			if files, _ := os.ReadDir(filepath.Dir(exe)); len(files) != 1 {
				t.Fatalf("leftovers: %v", files)
			}
		})
	}
}
