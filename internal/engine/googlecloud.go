package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const googleCloudEndpoint = "https://translation.googleapis.com/language/translate/v2"

// GoogleCloud 是 Cloud Translation API（Basic / v2），使用者自備 API key。
// 每月前 50 萬字元免費；需在綁定帳單的 GCP 專案啟用 Cloud Translation API。
type GoogleCloud struct{}

func (GoogleCloud) ID() string        { return "google-cloud" }
func (GoogleCloud) Name() string      { return "Cloud Translation API" }
func (GoogleCloud) RequiresKey() bool { return true }

func (GoogleCloud) Translate(ctx context.Context, req Request, c Context) (Response, error) {
	if c.APIKey == "" {
		return Response{}, ErrMissingAPIKey
	}
	// format=text：不做 HTML 跳脫，否則 ' & < 等字元會變成 &#39; 之類的實體
	payload := map[string]string{"q": req.Text, "target": req.Target, "format": "text"}
	if req.Source != "" && req.Source != "auto" {
		payload["source"] = req.Source
	}

	r, err := postJSON(ctx, googleCloudEndpoint, c.APIKey, payload)
	if err != nil {
		return Response{}, err
	}
	switch {
	case r.status == 429:
		return Response{}, ErrRateLimited
	case r.status < 200 || r.status >= 300:
		return Response{}, googleCloudError(r.status, apiErrorMessage(r.body))
	}
	return parseGoogleCloud(r.body)
}

func googleCloudError(status int, detail string) error {
	// key 打錯回 400 "API key not valid"；403 多半是專案沒啟用 API 或沒綁帳單，
	// 這時 Google 的訊息會說明要去哪裡開，比籠統的「key 無效」有用
	if status == 401 || (status == 400 && strings.Contains(detail, "API key")) {
		return errInvalidKey(status)
	}
	if detail == "" {
		if status == 403 {
			return errInvalidKey(status)
		}
		return errBadResponse(fmt.Sprintf("HTTP %d", status))
	}
	return errBadResponse(fmt.Sprintf("HTTP %d：%s", status, detail))
}

// parseGoogleCloud 解析 {"data":{"translations":[{"translatedText":"…","detectedSourceLanguage":"en"}]}}
func parseGoogleCloud(raw []byte) (Response, error) {
	var body struct {
		Data struct {
			Translations []struct {
				TranslatedText         string `json:"translatedText"`
				DetectedSourceLanguage string `json:"detectedSourceLanguage"`
			} `json:"translations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || len(body.Data.Translations) == 0 {
		return Response{}, errBadResponse("unexpected response shape")
	}
	t := body.Data.Translations[0]
	if t.TranslatedText == "" {
		return Response{}, errBadResponse("empty translation")
	}
	return Response{Text: t.TranslatedText, DetectedSource: t.DetectedSourceLanguage}, nil
}
