// Package settings 管理使用者設定（settings.json）。
package settings

import (
	"strings"
	"sync"

	"mytranslator/internal/engine"
	"mytranslator/internal/store"
)

// Settings 欄位與 JSON 名稱與 Tauri 版相同。
type Settings struct {
	DefaultEngine string `json:"defaultEngine"`
	TargetLang    string `json:"targetLang"`
	HotkeyEnabled bool   `json:"hotkeyEnabled"`
	GeminiModel   string `json:"geminiModel"`
	// "light" | "dark" | "system"
	Theme      string     `json:"theme"`
	ThemeColor ThemeColor `json:"themeColor"`
	// Cloud Translation API 每月字元上限，0 表示不限制
	GoogleCloudMonthlyCharLimit uint64 `json:"googleCloudMonthlyCharLimit"`
	// Gemini API 自訂每日請求上限，0 表示不限制
	GeminiDailyRequestLimit uint64 `json:"geminiDailyRequestLimit"`
	// Gemini API key 所屬的 Google Cloud 專案，用來查詢實際用量；空字串表示不查詢
	GeminiProjectID string `json:"geminiProjectId"`
	// 翻譯彈窗的譯文字體大小（px），由彈窗調整
	PopupFontSize int `json:"popupFontSize"`
	// 已完成或略過首次啟動引導
	Onboarded bool `json:"onboarded"`
}

// ThemeColor 是介面的主題色。預設色的定義在前端（src/lib/theme.ts）。
type ThemeColor struct {
	// 預設色名稱，或 "custom"
	Preset string `json:"preset"`
	// 自訂色的色相（0–359）與鮮豔度（0–100）
	Hue       int `json:"hue"`
	Vividness int `json:"vividness"`
}

const defaultThemeColor = "jade"

// 彈窗字體大小的合理範圍
const (
	MinPopupFontSize     = 12
	MaxPopupFontSize     = 32
	defaultPopupFontSize = 18
)

// Default 回傳預設設定。
func Default() Settings {
	return Settings{
		DefaultEngine: "google-cloud",
		TargetLang:    "zh-TW",
		HotkeyEnabled: true,
		GeminiModel:   engine.DefaultGeminiModel,
		Theme:         "system",
		ThemeColor:    ThemeColor{Preset: defaultThemeColor},
		// Cloud Translation 每月免費額度
		GoogleCloudMonthlyCharLimit: 500_000,
		GeminiDailyRequestLimit:     0,
		PopupFontSize:               defaultPopupFontSize,
	}
}

var file = store.File{Name: "settings.json", Key: "settings"}

// Store 是記憶體中的設定，讀寫都經過它。
type Store struct {
	mu sync.Mutex
	s  Settings
}

// Load 從磁碟讀設定；缺少的欄位用預設值，並套用舊值遷移。
func Load() *Store {
	s := Default()     // 先填預設，JSON 缺的欄位保持預設（等同 serde(default)）
	s.Onboarded = true // 已有設定檔但沒有這個欄位：從舊版升級，不需要引導
	found, err := file.Load(&s)
	if err != nil {
		s = Default()
		s.Onboarded = true
	} else if !found {
		s.Onboarded = false
	}
	migrate(&s)
	return &Store{s: s}
}

// migrate 修正過時的設定值。
func migrate(s *Settings) {
	// gemini-2.5 系列已淘汰；gemma-4-31b-it 是舊預設，推理模型不適合翻譯
	// （思考 token 拖慢回應且服務常過載），一併遷移到目前的預設模型
	if strings.HasPrefix(s.GeminiModel, "gemini-2.5") || s.GeminiModel == "gemma-4-31b-it" || s.GeminiModel == "" {
		s.GeminiModel = engine.DefaultGeminiModel
	}
	// 免費的 Google 網頁端點（"google"）已移除，改用官方 Cloud Translation
	if s.DefaultEngine == "google" || s.DefaultEngine == "" {
		s.DefaultEngine = "google-cloud"
	}
	if s.TargetLang == "" {
		s.TargetLang = "zh-TW"
	}
	if s.Theme == "" {
		s.Theme = "system"
	}
	if c := s.ThemeColor; c.Preset == "" || c.Hue < 0 || c.Hue > 359 || c.Vividness < 0 || c.Vividness > 100 {
		s.ThemeColor = ThemeColor{Preset: defaultThemeColor}
	}
	if s.PopupFontSize < MinPopupFontSize || s.PopupFontSize > MaxPopupFontSize {
		s.PopupFontSize = defaultPopupFontSize
	}
}

// Get 回傳目前設定的副本。
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Update 以 f 修改目前設定並寫入磁碟。讀取到寫回之間不會有其他更新插入，
// 同時修改不同欄位才不會互相蓋掉。
func (st *Store) Update(f func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	f(&st.s)
	return file.Save(st.s)
}
