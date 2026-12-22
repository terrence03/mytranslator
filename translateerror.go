package main

import (
	"errors"

	"mytranslator/internal/engine"
	"mytranslator/internal/usage"
)

// TranslateError 讓彈窗依錯誤種類顯示對應的說明與按鈕。
// Wails 會把它序列化後放在前端例外的 cause，欄位需與 src/lib/api.ts 一致。
type TranslateError struct {
	// missingKey | invalidKey | network | rateLimited | quota |
	// modelUnavailable | monthlyLimit | dailyLimit | tooLong | other
	Kind string `json:"kind"`
	// monthlyLimit、dailyLimit：已用與上限；tooLong：文字長度與上限；quota：Max 為每日上限，0 表示未知
	Used uint64 `json:"used"`
	Max  uint64 `json:"max"`
	// monthlyLimit：這次需要的字元數
	Need uint64 `json:"need"`
	// modelUnavailable、quota：額度所屬的模型，可能為空
	Model string `json:"model"`

	err error
}

func (e *TranslateError) Error() string { return e.err.Error() }
func (e *TranslateError) Unwrap() error { return e.err }

func translateError(err error) error {
	out := &TranslateError{Kind: "other", err: err}
	var (
		key   *engine.KeyError
		net   *engine.NetworkError
		quota *engine.QuotaError
		limit *usage.LimitError
		long  *TooLongError
	)
	switch {
	case errors.Is(err, engine.ErrMissingAPIKey):
		out.Kind = "missingKey"
	case errors.Is(err, engine.ErrRateLimited):
		out.Kind = "rateLimited"
	case errors.As(err, &long):
		out.Kind, out.Used, out.Max = "tooLong", uint64(long.Len), maxTextLen
	case errors.As(err, &key):
		out.Kind = "invalidKey"
	case errors.As(err, &net):
		out.Kind = "network"
	case errors.As(err, &quota):
		out.Kind, out.Max, out.Model = "quota", quota.DailyRequests, quota.Model
		if quota.Unavailable {
			out.Kind = "modelUnavailable"
		}
	case errors.As(err, &limit):
		out.Kind, out.Used, out.Max, out.Need = "monthlyLimit", limit.Used, limit.Max, limit.Need
		if limit.Kind == usage.DailyRequests {
			out.Kind = "dailyLimit"
		}
	}
	return out
}
