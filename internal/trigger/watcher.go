package trigger

import (
	"context"
	"time"
)

const (
	// PollInterval 輪詢剪貼簿流水號的間隔。讀一個整數，成本可忽略。
	PollInterval = 25 * time.Millisecond
	// DisabledInterval 停用時檢查是否重新啟用的間隔
	DisabledInterval = 500 * time.Millisecond
	// ModifierGrace 修飾鍵放開後多久內的剪貼簿變化仍算「按著修飾鍵」。
	// 涵蓋「Ctrl+C、放開、再 Ctrl+C」以及程式寫入剪貼簿的延遲。
	ModifierGrace = 250 * time.Millisecond
)

// Source 是平台相關的最小介面：剪貼簿流水號與修飾鍵狀態。
type Source interface {
	Seq() uint32
	ModifierDown() bool
}

// Change 是一次剪貼簿變化的診斷資訊，給設定頁的事件記錄用。
type Change struct {
	At           time.Time `json:"at"`
	Delta        uint32    `json:"delta"`
	ModifierHeld bool      `json:"modifierHeld"`
	Triggered    bool      `json:"triggered"`
}

// Watch 輪詢 src，偵測到雙擊複製時呼叫 onTrigger。阻塞直到 ctx 結束。
// enabled 回傳 false 時暫停輪詢剪貼簿，期間的變化不計。
func Watch(ctx context.Context, src Source, enabled func() bool, onChange func(Change), onTrigger func()) {
	var det Detector
	var lastMod time.Time
	prev := src.Seq()
	tick := time.NewTicker(PollInterval)
	defer tick.Stop()
	paused := false

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !enabled() {
			if !paused {
				paused = true
				tick.Reset(DisabledInterval)
			}
			continue
		}
		if paused {
			paused = false
			tick.Reset(PollInterval)
			det, lastMod, prev = Detector{}, time.Time{}, src.Seq()
		}
		now := time.Now()
		if src.ModifierDown() {
			lastMod = now
		}
		seq := src.Seq()
		if seq == prev {
			continue
		}
		delta := seq - prev
		prev = seq

		held := !lastMod.IsZero() && now.Sub(lastMod) <= ModifierGrace
		// 同一次輪詢內的多次遞增視為一次複製（由 Detector.MinGap 再合併相鄰輪詢）
		fired := det.OnChange(now, held)
		if onChange != nil {
			onChange(Change{At: now, Delta: delta, ModifierHeld: held, Triggered: fired})
		}
		if fired {
			go onTrigger()
		}
	}
}
