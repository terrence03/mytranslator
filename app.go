package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"

	"mytranslator/internal/engine"
	"mytranslator/internal/platform"
	"mytranslator/internal/secret"
	"mytranslator/internal/settings"
	"mytranslator/internal/trigger"
	"mytranslator/internal/update"
	"mytranslator/internal/usage"
)

// version 由建置時的 -ldflags "-X main.version=..." 注入（取自 package.json）。
var version = "dev"

// maxTextLen 是單次翻譯的字元上限，避免誤把大量內容送出計費。
const maxTextLen = 5000

// TooLongError 是文字超過 maxTextLen。
type TooLongError struct{ Len int }

func (e *TooLongError) Error() string {
	return fmt.Sprintf("文字太長（%d 字元），一次最多翻譯 %d 字元", e.Len, maxTextLen)
}

// TranslateResponse 欄位與 Tauri 版相同。
type TranslateResponse struct {
	Text           string  `json:"text"`
	DetectedSource *string `json:"detectedSource"`
	Engine         string  `json:"engine"`
	// 接近用量上限時的提醒
	UsageWarning *usage.Alert `json:"usageWarning"`
	// 引擎提早結束，譯文不完整
	Truncated bool `json:"truncated"`
}

// HotkeyStatus 給設定頁顯示觸發機制的狀態與警告。
type HotkeyStatus struct {
	OK            bool    `json:"ok"`
	Message       *string `json:"message"`
	FallbackLabel string  `json:"fallbackLabel"`
	FallbackOK    bool    `json:"fallbackOk"`
}

// App 是綁定給前端呼叫的服務，方法對應 src/lib/api.ts。
type App struct {
	app      *application.App
	settings *settings.Store
	registry *engine.Registry
	popup    *Popup
	// 顯示設定視窗並取得焦點
	showSettings func()
	hotkeys      platform.Hotkeys

	usageSync usageSync

	// 觸發開關（設定頁 / 系統匣共用）
	enabled       atomic.Bool
	updating      atomic.Bool // 正在安裝更新
	onEnabledSync func(bool)  // 設定頁改變開關時，同步系統匣勾選

	statusMu sync.Mutex
	status   HotkeyStatus
}

func NewApp(st *settings.Store) *App {
	a := &App{settings: st, registry: engine.NewRegistry()}
	a.enabled.Store(st.Get().HotkeyEnabled)
	a.status.FallbackLabel = platform.HotkeyLabel
	return a
}

// start 啟動剪貼簿監看與備用快捷鍵，在 app 啟動後呼叫。
func (a *App) start() {
	go a.usageSync.run(a.settings.Get)
	platform.UpgradeAutostart()
	if exe, err := os.Executable(); err == nil {
		update.Cleanup(exe)
	}

	src, err := trigger.NewPlatformSource()
	if err != nil {
		msg := "複製兩次偵測啟動失敗：" + err.Error()
		a.setStatus(func(s *HotkeyStatus) { s.OK, s.Message = false, &msg })
	} else {
		a.setStatus(func(s *HotkeyStatus) { s.OK = true })
		go trigger.Watch(context.Background(), src, a.enabled.Load, nil, func() {
			a.translateClipboard()
		})
	}

	go a.hotkeys.Run(func(err error) {
		a.setStatus(func(s *HotkeyStatus) {
			s.FallbackOK = err == nil
			if err != nil {
				msg := err.Error()
				s.Message = &msg
			}
		})
	}, func() {
		if a.enabled.Load() {
			a.translateClipboard()
		}
	}, func() {
		a.popup.dismiss()
	})
}

func (a *App) setStatus(f func(*HotkeyStatus)) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	f(&a.status)
}

// setEnabled 切換觸發開關並寫入設定，設定頁與系統匣共用。
func (a *App) setEnabled(enabled bool) error {
	return a.settings.Update(func(s *settings.Settings) {
		a.enabled.Store(enabled)
		s.HotkeyEnabled = enabled
	})
}

func (a *App) translateClipboard() {
	// 部分程式延遲提供剪貼簿內容，稍等再讀
	time.Sleep(30 * time.Millisecond)
	text, ok := a.app.Clipboard.Text()
	text = strings.TrimSpace(text)
	if !ok || text == "" {
		return
	}
	if n := utf8.RuneCountInString(text); n > maxTextLen {
		a.popup.ShowTooLong(n)
		return
	}
	a.popup.Show(text)
}

// ---- 以下為前端可呼叫的方法 ----

func (a *App) Translate(ctx context.Context, engineID, text, target string) (TranslateResponse, error) {
	e, ok := a.registry.Get(engineID)
	if !ok {
		return TranslateResponse{}, translateError(fmt.Errorf("未知的翻譯引擎：%s", engineID))
	}
	// 彈窗的原文可以編輯，所以這裡也要檢查
	n := utf8.RuneCountInString(text)
	if n > maxTextLen {
		return TranslateResponse{}, translateError(&TooLongError{n})
	}
	s := a.settings.Get()
	chars := uint64(n)
	if err := usage.CheckLimit(engineID, e.Name(), s, chars); err != nil {
		return TranslateResponse{}, translateError(err)
	}
	res, err := e.Translate(ctx,
		engine.Request{Text: text, Source: "auto", Target: target},
		engine.Context{APIKey: secret.Get(engineID), Model: s.GeminiModel})
	w := a.recordUsage(e, s, chars, res, err)
	if err != nil {
		return TranslateResponse{}, translateError(err)
	}
	out := TranslateResponse{Text: res.Text, Engine: engineID, UsageWarning: w, Truncated: res.Truncated}
	if res.DetectedSource != "" {
		out.DetectedSource = &res.DetectedSource
	}
	return out, nil
}

func (a *App) ListEngines() []engine.Info { return a.registry.List() }

func (a *App) GetSettings() settings.Settings { return a.settings.Get() }

// UpdateSettings 由設定頁呼叫。觸發開關、彈窗字體大小與引導狀態各有專用的方法
// 更新，這裡保留目前的值，免得被設定頁的舊值蓋掉。
func (a *App) UpdateSettings(s settings.Settings) error {
	return a.settings.Update(func(cur *settings.Settings) {
		s.HotkeyEnabled = cur.HotkeyEnabled
		s.PopupFontSize, s.Onboarded = cur.PopupFontSize, cur.Onboarded
		*cur = s
	})
}

// SetHotkeyEnabled 由設定頁切換觸發開關，並同步系統匣的勾選。
func (a *App) SetHotkeyEnabled(enabled bool) error {
	if a.onEnabledSync != nil {
		a.onEnabledSync(enabled)
	}
	return a.setEnabled(enabled)
}

// NeedsOnboarding 回報是否顯示首次啟動引導：沒有完成過，也沒有任何引擎可用。
func (a *App) NeedsOnboarding() bool {
	if a.settings.Get().Onboarded {
		return false
	}
	for _, e := range a.registry.List() {
		if !e.RequiresKey || secret.Get(e.ID) != "" {
			return false
		}
	}
	return true
}

// FinishOnboarding 記住引導已完成或略過，之後不再自動顯示。
func (a *App) FinishOnboarding() error {
	return a.settings.Update(func(s *settings.Settings) { s.Onboarded = true })
}

// PreviewPopup 在游標旁顯示彈窗並翻譯 text，供引導的「直接看效果」使用。
func (a *App) PreviewPopup(text string) { a.popup.Show(text) }

// SetPopupFontSize 儲存彈窗的譯文字體大小（px）。
func (a *App) SetPopupFontSize(px int) error {
	if px < settings.MinPopupFontSize || px > settings.MaxPopupFontSize {
		return fmt.Errorf("字體大小超出範圍：%d", px)
	}
	return a.settings.Update(func(s *settings.Settings) { s.PopupFontSize = px })
}

// SetPopupPinned 釘選彈窗：點擊外部或切換視窗時不收起，也不再攔下 Esc。
func (a *App) SetPopupPinned(pinned bool) { a.popup.SetPinned(pinned) }

func (a *App) PopupPinned() bool { return a.popup.isPinned() }

// OpenEngineSettings 收起彈窗，開啟設定視窗並切到指定引擎。
func (a *App) OpenEngineSettings(engineID string) {
	a.popup.Hide()
	a.showSettings()
	a.app.Event.Emit("open-engine-settings", engineID)
}

func (a *App) SetAPIKey(engineID, key string) error {
	return secret.Set(engineID, strings.TrimSpace(key))
}

func (a *App) HasAPIKey(engineID string) bool { return secret.Get(engineID) != "" }

// ValidateAPIKey 用給定 key 打一次最小的翻譯請求驗證有效性；key 為空時退回已儲存的 key。
// 驗證請求同樣會消耗 Google 端額度，照樣記錄（但不受上限阻擋）。
func (a *App) ValidateAPIKey(ctx context.Context, engineID, key string) error {
	e, ok := a.registry.Get(engineID)
	if !ok {
		return fmt.Errorf("未知的翻譯引擎：%s", engineID)
	}
	s := a.settings.Get()
	if key = strings.TrimSpace(key); key == "" {
		key = secret.Get(engineID)
	}
	req := engine.Request{Text: "hi", Source: "auto", Target: s.TargetLang}
	res, err := e.Translate(ctx, req, engine.Context{APIKey: key, Model: s.GeminiModel})
	a.recordUsage(e, s, uint64(utf8.RuneCountInString(req.Text)), res, err)
	return err
}

// recordUsage 記錄一次翻譯的用量，回傳接近上限的提醒。
// 失敗的請求只在引擎回報仍計入額度時記錄請求數。
func (a *App) recordUsage(e engine.Engine, s settings.Settings, chars uint64, res engine.Response, err error) *usage.Alert {
	var quota *engine.QuotaError
	if errors.As(err, &quota) {
		usage.LearnLimit(e.ID(), s.GeminiModel, quota.Model, quota.DailyRequests)
	}
	sent := usage.Sent{Requests: res.Requests, Failed: err != nil}
	if err == nil {
		sent.Chars, sent.Tokens = chars, res.Tokens
		sent.Requests = max(res.Requests, 1)
	} else if res.Requests == 0 {
		return nil
	}
	if e.ID() == geminiID {
		sent.Model, sent.ResolvedModel = s.GeminiModel, res.Model
	}
	return usage.Record(e.ID(), s, sent)
}

func (a *App) GetUsage(engineID string) usage.EngineUsage { return usage.Get(engineID) }

func (a *App) ResetUsage(engineID string) { usage.Reset(engineID) }

func (a *App) HotkeyStatus() HotkeyStatus {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	return a.status
}

func (a *App) CopyText(text string) error {
	if !a.app.Clipboard.SetText(text) {
		return fmt.Errorf("寫入剪貼簿失敗")
	}
	return nil
}

func (a *App) GetAutostart() bool { return platform.AutostartEnabled() }

func (a *App) SetAutostart(enabled bool) error { return platform.SetAutostart(enabled) }

func (a *App) AppVersion() string { return version }

func (a *App) CheckForUpdate(ctx context.Context) (update.Info, error) {
	return update.Check(ctx, version)
}

// InstallUpdate 下載並換上最新版，然後重新啟動。成功時程式隨即結束。
func (a *App) InstallUpdate(ctx context.Context) error {
	if !a.updating.CompareAndSwap(false, true) {
		return errors.New("更新已在進行中")
	}
	defer a.updating.Store(false)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	v, err := update.Install(ctx, version, exe, func(percent int) {
		a.app.Event.Emit("update-progress", percent)
	})
	if err != nil {
		return err
	}
	if err := platform.Relaunch(exe); err != nil {
		return errors.Join(fmt.Errorf("新版無法啟動，已還原：%w", err), update.Rollback(exe))
	}
	platform.SetInstalledVersion(exe, v)
	a.app.Quit()
	return nil
}

func (a *App) HidePopup() { a.popup.Hide() }
