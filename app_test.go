package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"mytranslator/internal/engine"
	"mytranslator/internal/settings"
	"mytranslator/internal/store"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	dir, old := t.TempDir(), store.Dir
	store.Dir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { store.Dir = old })
	return NewApp(settings.Load())
}

// 設定頁可能還拿著舊值：系統匣停用後，儲存其他設定不能重新啟用。
func TestUpdateSettingsKeepsHotkeyEnabled(t *testing.T) {
	a := newTestApp(t)
	stale := a.GetSettings()
	if err := a.setEnabled(false); err != nil {
		t.Fatal(err)
	}
	stale.Theme = "dark"
	if err := a.UpdateSettings(stale); err != nil {
		t.Fatal(err)
	}
	got := settings.Load().Get()
	if a.enabled.Load() || got.HotkeyEnabled || got.Theme != "dark" {
		t.Fatalf("enabled %v, saved %+v", a.enabled.Load(), got)
	}
}

func TestSetHotkeyEnabledSyncsTray(t *testing.T) {
	a := newTestApp(t)
	tray := true
	a.onEnabledSync = func(v bool) { tray = v }
	if err := a.SetHotkeyEnabled(false); err != nil {
		t.Fatal(err)
	}
	if tray || a.enabled.Load() || settings.Load().Get().HotkeyEnabled {
		t.Fatal("not disabled everywhere")
	}
}

// 設定視窗要先讀到帳號才顯示，不能等進行中的同步。
func TestUsageAccountDoesNotWaitForSync(t *testing.T) {
	u := &usageSync{loaded: true}
	u.mu.Lock() // 同步進行中
	defer u.mu.Unlock()
	done := make(chan struct{})
	go func() { u.account(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("account() blocked by a running sync")
	}
}

// 彈窗的原文可以編輯，太長時不能送出計費。
func TestTranslateRejectsLongText(t *testing.T) {
	a := newTestApp(t)
	_, err := a.Translate(t.Context(), geminiID, strings.Repeat("字", maxTextLen+1), "en")
	var long *TooLongError
	if !errors.As(err, &long) || long.Len != maxTextLen+1 {
		t.Fatalf("got %v", err)
	}
	// 剛好在上限時照常處理（測試環境沒有 key）
	_, err = a.Translate(t.Context(), geminiID, strings.Repeat("字", maxTextLen), "en")
	if !errors.Is(err, engine.ErrMissingAPIKey) {
		t.Fatalf("got %v", err)
	}
}
