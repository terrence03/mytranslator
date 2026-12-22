package settings

import (
	"os"
	"path/filepath"
	"testing"

	"mytranslator/internal/engine"
	"mytranslator/internal/store"
)

func useTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := store.Dir
	store.Dir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { store.Dir = orig })
	return dir
}

func TestLoadDefaultsWhenMissing(t *testing.T) {
	useTempDir(t)
	if got := Load().Get(); got != Default() {
		t.Fatalf("got %+v", got)
	}
}

func TestMissingFieldsKeepDefaults(t *testing.T) {
	dir := useTempDir(t)
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"settings":{"targetLang":"ja"}}`), 0o644)
	got := Load().Get()
	if got.TargetLang != "ja" || !got.HotkeyEnabled || got.GoogleCloudMonthlyCharLimit != 500_000 {
		t.Fatalf("got %+v", got)
	}
}

func TestMigratesLegacyValues(t *testing.T) {
	dir := useTempDir(t)
	os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"settings":{"defaultEngine":"google","geminiModel":"gemini-2.5-flash"}}`), 0o644)
	got := Load().Get()
	if got.DefaultEngine != "google-cloud" || got.GeminiModel != engine.DefaultGeminiModel {
		t.Fatalf("got %+v", got)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"settings":{"geminiModel":"gemma-4-31b-it"}}`), 0o644)
	if got := Load().Get(); got.GeminiModel != engine.DefaultGeminiModel {
		t.Fatalf("got %+v", got)
	}
}

func TestInvalidPopupFontSizeFallsBack(t *testing.T) {
	dir := useTempDir(t)
	for raw, want := range map[string]int{"0": 18, "999": 18, "26": 26} {
		os.WriteFile(filepath.Join(dir, "settings.json"),
			[]byte(`{"settings":{"popupFontSize":`+raw+`}}`), 0o644)
		if got := Load().Get().PopupFontSize; got != want {
			t.Errorf("%s: got %d want %d", raw, got, want)
		}
	}
}

func TestOnboardedOnlyFalseForNewUsers(t *testing.T) {
	dir := useTempDir(t)
	if Load().Get().Onboarded {
		t.Fatal("new user should see onboarding")
	}
	for raw, want := range map[string]bool{
		`{"settings":{"targetLang":"ja"}}`: true, // 舊版設定檔
		`{"settings":{"onboarded":false}}`: false,
		`broken`:                           true,
	} {
		os.WriteFile(filepath.Join(dir, "settings.json"), []byte(raw), 0o644)
		if got := Load().Get().Onboarded; got != want {
			t.Errorf("%s: got %v", raw, got)
		}
	}
}

func TestThemeColor(t *testing.T) {
	dir := useTempDir(t)
	jade := ThemeColor{Preset: "jade"}
	for raw, want := range map[string]ThemeColor{
		`{"settings":{"theme":"dark"}}`:                                            jade, // 舊版設定檔
		`{"settings":{"themeColor":{"preset":"custom","hue":285,"vividness":75}}}`: {"custom", 285, 75},
		`{"settings":{"themeColor":{"preset":"custom","hue":400,"vividness":75}}}`: jade,
		`{"settings":{"themeColor":{"preset":""}}}`:                                jade,
	} {
		os.WriteFile(filepath.Join(dir, "settings.json"), []byte(raw), 0o644)
		if got := Load().Get().ThemeColor; got != want {
			t.Errorf("%s: got %+v", raw, got)
		}
	}
}

func TestUpdatePersists(t *testing.T) {
	useTempDir(t)
	st := Load()
	err := st.Update(func(s *Settings) {
		s.Theme = "dark"
		s.GeminiDailyRequestLimit = 500
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := Load().Get(); got.Theme != "dark" || got.GeminiDailyRequestLimit != 500 {
		t.Fatalf("got %+v", got)
	}
}
