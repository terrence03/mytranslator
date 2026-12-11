package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"mytranslatorpoc/engine"
	"mytranslatorpoc/legacy"
	"mytranslatorpoc/platform"
	"mytranslatorpoc/trigger"
)

const (
	popupWidth  = 420 // logical px
	popupHeight = 300
	// 超過此長度不觸發翻譯，避免誤觸大檔複製
	maxTextLen = 5000
	maxChanges = 50
)

// Status 給設定頁顯示 POC 各項驗證結果。
type Status struct {
	Enabled             bool   `json:"enabled"`
	TriggerOK           bool   `json:"triggerOk"`
	TriggerMsg          string `json:"triggerMsg"`
	HotkeyOK            bool   `json:"hotkeyOk"`
	HotkeyMsg           string `json:"hotkeyMsg"`
	HotkeyLabel         string `json:"hotkeyLabel"`
	LegacySettingsPath  string `json:"legacySettingsPath"`
	LegacySettingsFound bool   `json:"legacySettingsFound"`
	TargetLang          string `json:"targetLang"`
	GoogleCloudKey      string `json:"googleCloudKey"`
	Triggers            int    `json:"triggers"`
	// popup 不搶焦點：原本的程式應保有前景
	KeptOriginFocus int    `json:"keptOriginFocus"`
	StoleFocus      int    `json:"stoleFocus"`
	LastDismiss     string `json:"lastDismiss"`
}

// Service 綁定給前端呼叫的方法。
type Service struct {
	app     *application.App
	popup   *application.WebviewWindow
	enabled atomic.Bool
	hotkeys platform.Hotkeys

	popupMu     sync.Mutex
	stopDismiss context.CancelFunc

	mu      sync.Mutex
	status  Status
	changes []trigger.Change
}

func (s *Service) init() {
	s.enabled.Store(true)
	settings, path, found := legacy.LoadSettings()
	s.status = Status{
		Enabled:             true,
		HotkeyLabel:         platform.HotkeyLabel,
		LegacySettingsPath:  path,
		LegacySettingsFound: found,
		TargetLang:          settings.TargetLang,
		GoogleCloudKey:      describeKey(legacy.APIKey("google-cloud")),
	}
}

func describeKey(key string, err error) string {
	if err != nil {
		return "未找到：" + err.Error()
	}
	if len(key) <= 8 {
		return "已找到（長度 " + fmt.Sprint(len(key)) + "）"
	}
	return fmt.Sprintf("已找到 %s…%s（長度 %d）", key[:4], key[len(key)-4:], len(key))
}

// start 啟動剪貼簿監看與備用快捷鍵，在 app 啟動後呼叫。
func (s *Service) start() {
	application.InvokeSync(func() { platform.HideRaw(uintptr(s.popup.NativeWindow())) })

	src, err := trigger.NewPlatformSource()
	s.update(func(st *Status) {
		st.TriggerOK = err == nil
		if err != nil {
			st.TriggerMsg = err.Error()
		} else {
			st.TriggerMsg = fmt.Sprintf("每 %v 輪詢剪貼簿流水號", trigger.PollInterval)
		}
	})
	if err == nil {
		go trigger.Watch(context.Background(), src, s.enabled.Load, s.recordChange, func() {
			s.translateClipboard("Ctrl+C+C")
		})
	}

	go s.hotkeys.Run(func(err error) {
		s.update(func(st *Status) {
			st.HotkeyOK = err == nil
			if err != nil {
				st.HotkeyMsg = err.Error()
			} else {
				st.HotkeyMsg = "已註冊，按下時翻譯目前剪貼簿內容"
			}
		})
	}, func() {
		if s.enabled.Load() {
			s.translateClipboard(platform.HotkeyLabel)
		}
	}, func() {
		s.hidePopup("Esc")
	})
}

func (s *Service) update(f func(*Status)) {
	s.mu.Lock()
	f(&s.status)
	st := s.status
	s.mu.Unlock()
	s.app.Event.Emit("status", st)
}

func (s *Service) recordChange(c trigger.Change) {
	s.mu.Lock()
	s.changes = append(s.changes, c)
	if len(s.changes) > maxChanges {
		s.changes = s.changes[len(s.changes)-maxChanges:]
	}
	s.mu.Unlock()
	s.app.Event.Emit("clipboard-change", c)
}

func (s *Service) translateClipboard(source string) {
	// 部分程式延遲提供剪貼簿內容，稍等再讀
	time.Sleep(30 * time.Millisecond)
	text, ok := s.app.Clipboard.Text()
	text = strings.TrimSpace(text)
	if !ok || text == "" || len([]rune(text)) > maxTextLen {
		return
	}
	s.update(func(st *Status) { st.Triggers++ })
	s.showPopup(text, source)
}

func (s *Service) showPopup(text, source string) {
	hwnd := uintptr(s.popup.NativeWindow())
	application.InvokeSync(func() {
		if cx, cy, ok := platform.CursorPos(); ok {
			if scr := s.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: cx, Y: cy}); scr != nil {
				scale := float64(scr.ScaleFactor)
				w, h := int(popupWidth*scale), int(popupHeight*scale)
				wa := scr.PhysicalWorkArea
				x, y := placePopup(cx, cy, w, h, rect{wa.X, wa.Y, wa.Width, wa.Height}, scale)
				s.popup.SetPhysicalBounds(application.Rect{X: x, Y: y, Width: w, Height: h})
			}
		}
		// 不用 Wails 的 Show()/Focus()：會嘗試搶前景，被 Windows 擋下或搶回後焦點錯亂
		platform.ShowNoActivate(hwnd)
	})
	s.app.Event.Emit("translate-request", TranslateRequest{Text: text, Source: source})

	// popup 顯示期間：Esc 熱鍵 + 點外面/切換視窗即收起
	ctx, cancel := context.WithCancel(context.Background())
	s.popupMu.Lock()
	if s.stopDismiss != nil {
		s.stopDismiss()
	}
	s.stopDismiss = cancel
	s.popupMu.Unlock()
	s.hotkeys.SetEscape(true)
	go platform.WatchDismiss(ctx, hwnd, s.hidePopup)

	go func() {
		time.Sleep(150 * time.Millisecond)
		stole := platform.ForegroundIsSelf()
		s.update(func(st *Status) {
			if stole {
				st.StoleFocus++
			} else {
				st.KeptOriginFocus++
			}
		})
	}()
}

func (s *Service) hidePopup(reason string) {
	s.popupMu.Lock()
	if s.stopDismiss != nil {
		s.stopDismiss()
		s.stopDismiss = nil
	}
	s.popupMu.Unlock()
	s.hotkeys.SetEscape(false)
	application.InvokeSync(func() { platform.HideRaw(uintptr(s.popup.NativeWindow())) })
	s.update(func(st *Status) { st.LastDismiss = reason })
}

// TranslateRequest 是送給 popup 的事件內容。
type TranslateRequest struct {
	Text   string `json:"text"`
	Source string `json:"source"`
}

// ---- 以下為前端可呼叫的方法 ----

func (s *Service) GetStatus() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) GetChanges() []trigger.Change {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]trigger.Change(nil), s.changes...)
}

func (s *Service) SetEnabled(enabled bool) {
	s.enabled.Store(enabled)
	s.update(func(st *Status) { st.Enabled = enabled })
}

func (s *Service) Translate(text string) (engine.Result, error) {
	key, err := legacy.APIKey("google-cloud")
	if err != nil {
		return engine.Result{}, engine.ErrMissingAPIKey
	}
	return engine.GoogleCloudTranslate(key, text, s.GetStatus().TargetLang)
}

func (s *Service) HidePopup() {
	s.hidePopup("關閉按鈕")
}

func (s *Service) CopyText(text string) bool {
	return s.app.Clipboard.SetText(text)
}

// TestPopup 不經觸發直接開 popup，用來單獨檢查視窗與翻譯。
func (s *Service) TestPopup(text string) {
	s.showPopup(text, "測試按鈕")
}
