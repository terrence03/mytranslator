// Package engine 定義翻譯引擎介面與共用的 HTTP 處理。
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// Request 是一次翻譯請求。Source 為 "auto" 表示自動偵測。
type Request struct {
	Text   string
	Source string
	Target string
}

// Response 是引擎回傳的結果。Tokens、Requests、Model 只供本機用量統計，不傳給前端。
type Response struct {
	Text           string
	DetectedSource string
	Tokens         uint64
	// 計入額度的請求數。Gemini 失敗的請求（429 除外）也會計入，
	// 因此回傳錯誤時也可能大於 0
	Requests uint64
	// 實際處理的模型；使用別名（如 gemini-flash-lite-latest）時與要求的不同
	Model string
	// 引擎提早結束（例如達輸出上限），Text 只有前半段
	Truncated bool
}

// Context 由呼叫端解析好再傳入，引擎本身不碰設定存取。
type Context struct {
	APIKey string
	Model  string
}

// Engine 是可插拔的翻譯引擎。
type Engine interface {
	ID() string
	Name() string
	RequiresKey() bool
	Translate(ctx context.Context, req Request, c Context) (Response, error)
}

// Info 是給前端的引擎清單項目。
type Info struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	RequiresKey bool   `json:"requiresKey"`
}

// Registry 依 ID 查找引擎，順序即設定頁顯示順序。
type Registry struct{ engines []Engine }

func NewRegistry() *Registry {
	return &Registry{engines: []Engine{GoogleCloud{}, Gemini{}}}
}

func (r *Registry) Get(id string) (Engine, bool) {
	for _, e := range r.engines {
		if e.ID() == id {
			return e, true
		}
	}
	return nil, false
}

func (r *Registry) List() []Info {
	out := make([]Info, 0, len(r.engines))
	for _, e := range r.engines {
		out = append(out, Info{ID: e.ID(), Name: e.Name(), RequiresKey: e.RequiresKey()})
	}
	return out
}

// ---- 錯誤 ----

var (
	ErrMissingAPIKey = errors.New("尚未設定 API key，請到設定頁填入")
	ErrRateLimited   = errors.New("請求過於頻繁，請稍後再試或切換引擎")
)

// KeyError 是 API key 無效或無權限。
type KeyError struct{ Status int }

func (e *KeyError) Error() string {
	return fmt.Sprintf("API key 無效或無權限（HTTP %d）", e.Status)
}

// NetworkError 是連不上翻譯服務（含逾時）。
type NetworkError struct{ Err error }

func (e *NetworkError) Error() string { return "網路請求失敗：" + e.Err.Error() }
func (e *NetworkError) Unwrap() error { return e.Err }

func errBadResponse(detail string) error {
	return fmt.Errorf("翻譯服務回應異常：%s", detail)
}

// ---- HTTP ----

var client = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		Proxy:       http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		// 常駐 app 在睡眠喚醒或切換網路後，池裡的 keep-alive 連線常已失效；
		// 縮短存留時間減少拿到死連線
		IdleConnTimeout:     15 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   true,
	},
}

// HTTPClient 給其他套件（如檢查更新）共用。
func HTTPClient() *http.Client { return client }

type httpResult struct {
	status int
	body   []byte
	// 收到回應且不是 429 的次數（含重試）
	counted uint64
}

// postJSON 送出 JSON 請求。傳輸層錯誤（非逾時）重試一次：拿到池中已死的連線
// 會立刻失敗，重試會改建新連線；5xx 也重試一次（Google API 偶發暫時性錯誤）。
// 翻譯請求皆為冪等，重送安全；逾時不重試以免使用者久等。
func postJSON(ctx context.Context, url, apiKey string, payload any) (httpResult, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return httpResult{}, err
	}
	send := func() (httpResult, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return httpResult{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", apiKey)
		resp, err := client.Do(req)
		if err != nil {
			return httpResult{}, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		return httpResult{status: resp.StatusCode, body: raw}, err
	}
	sendRetry := func() (httpResult, error) {
		r, err := send()
		if err != nil && !isTimeout(err) && ctx.Err() == nil {
			r, err = send()
		}
		return r, err
	}

	var counted uint64
	attempt := func() (httpResult, error) {
		r, err := sendRetry()
		if err == nil && r.status != http.StatusTooManyRequests {
			counted++
		}
		return r, err
	}
	r, err := attempt()
	if err == nil && r.status >= 500 {
		r, err = attempt()
	}
	if err != nil {
		return httpResult{counted: counted}, &NetworkError{err}
	}
	r.counted = counted
	return r, nil
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// apiErrorMessage 讀出 Google API 錯誤回應中的 error.message；讀不到回傳空字串。
func apiErrorMessage(raw []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil {
		return e.Error.Message
	}
	return ""
}

// LangDisplay 是給 LLM 引擎的語言顯示名稱；查不到就原樣回傳代碼。
func LangDisplay(code string) string {
	switch code {
	case "zh-TW":
		return "Traditional Chinese (繁體中文)"
	case "zh-CN":
		return "Simplified Chinese (简体中文)"
	case "en":
		return "English"
	case "ja":
		return "Japanese"
	case "ko":
		return "Korean"
	case "fr":
		return "French"
	case "de":
		return "German"
	case "es":
		return "Spanish"
	}
	return code
}
