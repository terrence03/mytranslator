package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// DefaultGeminiModel 是 Gemini 引擎的預設模型。
const DefaultGeminiModel = "gemini-3.1-flash-lite"

const geminiSystemPrompt = "You are a translation engine. Translate the text given by the user " +
	"into the requested target language. Output ONLY the translation with the original formatting " +
	"preserved. Do not add explanations, notes, or quotation marks."

// Gemini 以 Gemini API 翻譯，使用者自備 API key（generativelanguage.googleapis.com）。
type Gemini struct{}

func (Gemini) ID() string        { return "gemini" }
func (Gemini) Name() string      { return "Gemini API" }
func (Gemini) RequiresKey() bool { return true }

type geminiPart struct {
	Text string `json:"text"`
}

func (Gemini) Translate(ctx context.Context, req Request, c Context) (Response, error) {
	if c.APIKey == "" {
		return Response{}, ErrMissingAPIKey
	}
	model := c.Model
	if model == "" {
		model = DefaultGeminiModel
	}
	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent",
		url.PathEscape(model))

	userText := fmt.Sprintf("Translate into %s:\n\n%s", LangDisplay(req.Target), req.Text)
	// Gemma 系列不支援 system_instruction，改併入 user 訊息
	isGemma := strings.HasPrefix(model, "gemma")
	if isGemma {
		userText = geminiSystemPrompt + "\n\n" + userText
	}
	payload := map[string]any{
		"contents": []map[string]any{{
			"role":  "user",
			"parts": []geminiPart{{Text: userText}},
		}},
		"generationConfig": map[string]any{"temperature": 0.2},
	}
	if !isGemma {
		payload["system_instruction"] = map[string]any{"parts": []geminiPart{{Text: geminiSystemPrompt}}}
	}

	r, err := postJSON(ctx, endpoint, c.APIKey, payload)
	if err != nil {
		return Response{Requests: r.counted}, err
	}
	res, err := geminiResponse(r)
	var ke *KeyError
	if !errors.As(err, &ke) { // key 無效的請求不屬於任何專案，不計入
		res.Requests = r.counted
	}
	return res, err
}

func geminiResponse(r httpResult) (Response, error) {
	switch {
	case r.status == 401 || r.status == 403:
		return Response{}, &KeyError{r.status}
	case r.status == 429:
		if q := parseQuotaError(r.body); q != nil {
			return Response{}, q
		}
		return Response{}, ErrRateLimited
	case r.status < 200 || r.status >= 300:
		detail := apiErrorMessage(r.body)
		// 400 多半是 key 無效，但也可能是請求參數問題，靠訊息內容區分
		if r.status == 400 && strings.Contains(detail, "API key") {
			return Response{}, &KeyError{r.status}
		}
		if detail == "" {
			return Response{}, errBadResponse(fmt.Sprintf("HTTP %d", r.status))
		}
		return Response{}, errBadResponse(fmt.Sprintf("HTTP %d：%s", r.status, detail))
	}
	return parseGemini(r.body)
}

func parseGemini(raw []byte) (Response, error) {
	var body struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		UsageMetadata struct {
			TotalTokenCount uint64 `json:"totalTokenCount"`
		} `json:"usageMetadata"`
		ModelVersion string `json:"modelVersion"`
		Error        struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return Response{}, errBadResponse("unexpected response shape")
	}
	if len(body.Candidates) == 0 {
		detail := body.Error.Message
		if r := body.PromptFeedback.BlockReason; detail == "" && r != "" {
			detail = "Gemini 拒絕處理這段文字（" + r + "）"
		}
		if detail == "" {
			detail = "unexpected response shape"
		}
		return Response{}, errBadResponse(detail)
	}
	// STOP 以外都是提早結束：MAX_TOKENS、SAFETY、RECITATION 等
	reason := body.Candidates[0].FinishReason
	stopped := reason != "" && reason != "STOP" && reason != "FINISH_REASON_UNSPECIFIED"

	// 推理模型（如 gemma-4）會附上 "thought": true 的思考過程，不屬於譯文
	var sb strings.Builder
	for _, p := range body.Candidates[0].Content.Parts {
		if !p.Thought {
			sb.WriteString(p.Text)
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		if stopped {
			return Response{}, errBadResponse("Gemini 沒有產生譯文（" + reason + "）")
		}
		return Response{}, errBadResponse("empty translation")
	}
	return Response{
		Text:      text,
		Tokens:    body.UsageMetadata.TotalTokenCount,
		Model:     body.ModelVersion,
		Truncated: stopped,
	}, nil
}
