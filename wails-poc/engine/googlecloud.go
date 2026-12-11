// Package engine 移植自 src-tauri/src/engines/google_cloud.rs（POC 只搬 Google Cloud）。
package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const googleCloudEndpoint = "https://translation.googleapis.com/language/translate/v2"

var ErrMissingAPIKey = errors.New("尚未設定 API key，請到設定頁填入")

var client = &http.Client{Timeout: 20 * time.Second}

type Result struct {
	Text           string `json:"text"`
	DetectedSource string `json:"detectedSource"`
}

// GoogleCloudTranslate 呼叫 Cloud Translation API v2。
func GoogleCloudTranslate(apiKey, text, target string) (Result, error) {
	if apiKey == "" {
		return Result{}, ErrMissingAPIKey
	}
	// format=text：不做 HTML 跳脫，否則 ' & < 會變成實體
	body, _ := json.Marshal(map[string]string{"q": text, "target": target, "format": "text"})

	do := func() (*http.Response, error) {
		req, err := http.NewRequest(http.MethodPost, googleCloudEndpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", apiKey)
		return client.Do(req)
	}
	resp, err := do()
	if err == nil && resp.StatusCode >= 500 {
		resp.Body.Close()
		resp, err = do()
	}
	if err != nil {
		return Result{}, fmt.Errorf("網路錯誤：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusTooManyRequests {
		return Result{}, errors.New("請求過於頻繁，請稍後再試")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := apiErrorMessage(raw)
		if resp.StatusCode == 401 || (resp.StatusCode == 400 && strings.Contains(detail, "API key")) {
			return Result{}, fmt.Errorf("API key 無效（HTTP %d）", resp.StatusCode)
		}
		if detail == "" {
			return Result{}, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return Result{}, fmt.Errorf("HTTP %d：%s", resp.StatusCode, detail)
	}
	return ParseGoogleCloud(raw)
}

// ParseGoogleCloud 解析 {"data":{"translations":[{"translatedText":"…","detectedSourceLanguage":"en"}]}}
func ParseGoogleCloud(raw []byte) (Result, error) {
	var body struct {
		Data struct {
			Translations []struct {
				TranslatedText         string `json:"translatedText"`
				DetectedSourceLanguage string `json:"detectedSourceLanguage"`
			} `json:"translations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return Result{}, fmt.Errorf("回應格式錯誤：%w", err)
	}
	if len(body.Data.Translations) == 0 {
		return Result{}, errors.New("回應格式錯誤：unexpected response shape")
	}
	t := body.Data.Translations[0]
	if t.TranslatedText == "" {
		return Result{}, errors.New("回應格式錯誤：empty translation")
	}
	return Result{Text: t.TranslatedText, DetectedSource: t.DetectedSourceLanguage}, nil
}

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
