package engine

import "testing"

func TestParseGoogleCloud(t *testing.T) {
	r, err := ParseGoogleCloud([]byte(`{"data":{"translations":[{"translatedText":"你好","detectedSourceLanguage":"en"}]}}`))
	if err != nil || r.Text != "你好" || r.DetectedSource != "en" {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestParseGoogleCloudRejectsEmpty(t *testing.T) {
	for _, raw := range []string{`{"data":{"translations":[]}}`, `{"data":{"translations":[{"translatedText":""}]}}`, `nope`} {
		if _, err := ParseGoogleCloud([]byte(raw)); err == nil {
			t.Fatalf("expected error for %s", raw)
		}
	}
}

func TestMissingKey(t *testing.T) {
	if _, err := GoogleCloudTranslate("", "hi", "zh-TW"); err != ErrMissingAPIKey {
		t.Fatalf("got %v", err)
	}
}
