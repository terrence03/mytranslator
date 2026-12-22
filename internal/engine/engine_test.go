package engine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestParseGoogleCloud(t *testing.T) {
	r, err := parseGoogleCloud([]byte(`{"data":{"translations":[{"translatedText":"你好","detectedSourceLanguage":"en"}]}}`))
	if err != nil || r.Text != "你好" || r.DetectedSource != "en" {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestParseGoogleCloudRejectsBadShapes(t *testing.T) {
	for _, raw := range []string{
		`{"data":{"translations":[]}}`,
		`{"data":{"translations":[{"translatedText":""}]}}`,
		`not json`,
	} {
		if _, err := parseGoogleCloud([]byte(raw)); err == nil {
			t.Errorf("expected error for %s", raw)
		}
	}
}

func TestGoogleCloudErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		detail string
		want   string
	}{
		{400, "API key not valid. Please pass a valid API key.", "API key 無效"},
		{401, "", "API key 無效"},
		{403, "", "API key 無效"},
		{403, "Cloud Translation API has not been used in project", "HTTP 403：Cloud Translation API"},
		{500, "", "HTTP 500"},
	}
	for _, c := range cases {
		if got := googleCloudError(c.status, c.detail).Error(); !strings.Contains(got, c.want) {
			t.Errorf("%d %q: got %q, want contains %q", c.status, c.detail, got, c.want)
		}
	}
}

func TestParseGemini(t *testing.T) {
	r, err := parseGemini([]byte(`{
		"candidates":[{"content":{"parts":[{"text":"你好，世界\n"}],"role":"model"},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":40,"candidatesTokenCount":5,"totalTokenCount":45}}`))
	if err != nil || r.Text != "你好，世界" || r.DetectedSource != "" || r.Tokens != 45 {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestParseGeminiSkipsThoughtParts(t *testing.T) {
	r, err := parseGemini([]byte(`{"candidates":[{"content":{"parts":[
		{"text":"Let me think about this translation...","thought":true},
		{"text":"你好"}]}}]}`))
	if err != nil || r.Text != "你好" {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestParseGeminiSurfacesAPIError(t *testing.T) {
	_, err := parseGemini([]byte(`{"error":{"code":404,"message":"model not found"}}`))
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("got %v", err)
	}
}

func TestMissingKey(t *testing.T) {
	for _, e := range []Engine{GoogleCloud{}, Gemini{}} {
		_, err := e.Translate(context.Background(), Request{Text: "hi", Target: "zh-TW"}, Context{})
		if !errors.Is(err, ErrMissingAPIKey) {
			t.Errorf("%s: got %v", e.ID(), err)
		}
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.Get("gemini"); !ok {
		t.Fatal("gemini missing")
	}
	if _, ok := r.Get("google"); ok {
		t.Fatal("removed engine must not exist")
	}
	list := r.List()
	if len(list) != 2 || list[0].ID != "google-cloud" || !list[0].RequiresKey {
		t.Fatalf("got %+v", list)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGeminiCountsRequestsThatUseQuota(t *testing.T) {
	const ok = `{"candidates":[{"content":{"parts":[{"text":"hi"}]}}],"modelVersion":"gemini-x"}`
	orig := client.Transport
	t.Cleanup(func() { client.Transport = orig })
	cases := []struct {
		name     string
		statuses []int
		body     string
		want     uint64
	}{
		{"success", []int{200}, ok, 1},
		{"5xx then success", []int{503, 200}, ok, 2},
		{"5xx twice", []int{503, 503}, "{}", 2},
		{"rate limited", []int{429}, "{}", 0},
		{"bad request", []int{400}, `{"error":{"message":"bad field"}}`, 1},
		{"invalid key", []int{400}, `{"error":{"message":"API key not valid"}}`, 0},
		{"forbidden", []int{403}, "{}", 0},
	}
	for _, c := range cases {
		i := 0
		client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
			st := c.statuses[i]
			i++
			return &http.Response{StatusCode: st, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(c.body))}, nil
		})
		res, _ := Gemini{}.Translate(context.Background(), Request{Text: "x", Target: "en"}, Context{APIKey: "k"})
		if res.Requests != c.want {
			t.Errorf("%s: got %d want %d", c.name, res.Requests, c.want)
		}
		if c.name == "success" && res.Model != "gemini-x" {
			t.Errorf("model %q", res.Model)
		}
	}
}

func TestParseGeminiFinishReason(t *testing.T) {
	for reason, truncated := range map[string]bool{
		"":           false,
		"STOP":       false,
		"MAX_TOKENS": true,
		"SAFETY":     true,
	} {
		r, err := parseGemini([]byte(`{"candidates":[{"finishReason":"` + reason +
			`","content":{"parts":[{"text":"前半"}]}}]}`))
		if err != nil || r.Text != "前半" || r.Truncated != truncated {
			t.Errorf("%q: got %+v, %v", reason, r, err)
		}
	}
	// 完全沒有譯文時是錯誤，並附上原因
	for raw, want := range map[string]string{
		`{"candidates":[{"finishReason":"SAFETY"}]}`:              "SAFETY",
		`{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"}}`: "PROHIBITED_CONTENT",
	} {
		if _, err := parseGemini([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", raw, err)
		}
	}
}
