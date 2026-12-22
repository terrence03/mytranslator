package engine

import (
	"errors"
	"strings"
	"testing"
)

func violation(id, value string) string {
	return `{"quotaMetric":"m","quotaId":"` + id + `","quotaDimensions":{"location":"global","model":"flash-9"},"quotaValue":"` + value + `"}`
}

func body429(violations ...string) []byte {
	return []byte(`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","details":[
		{"@type":"type.googleapis.com/google.rpc.Help","links":[]},
		{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[` + strings.Join(violations, ",") + `]},
		{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"4s"}]}}`)
}

func TestParseQuotaError(t *testing.T) {
	minute := violation("GenerateRequestsPerMinutePerProjectPerModel-FreeTier", "15")
	day := violation("GenerateRequestsPerDayPerProjectPerModel-FreeTier", "20")
	tokens := violation("GenerateContentInputTokensPerModelPerDay-FreeTier", "250000")
	cases := []struct {
		name string
		raw  []byte
		want *QuotaError
	}{
		{"per minute only", body429(minute), nil},
		{"no details", []byte(`{"error":{"message":"Resource has been exhausted"}}`), nil},
		{"not json", []byte("oops"), nil},
		{"daily", body429(minute, day), &QuotaError{Model: "flash-9", DailyRequests: 20}},
		{"daily tokens must not be taken as requests", body429(tokens), &QuotaError{Model: "flash-9"}},
		{"both daily", body429(tokens, day), &QuotaError{Model: "flash-9", DailyRequests: 20}},
		{"zero", body429(violation("GenerateRequestsPerDayPerProjectPerModel-FreeTier", "0")), &QuotaError{Model: "flash-9", Unavailable: true}},
	}
	for _, c := range cases {
		got := parseQuotaError(c.raw)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestGemini429(t *testing.T) {
	_, err := geminiResponse(httpResult{status: 429, body: []byte("{}")})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	_, err = geminiResponse(httpResult{status: 429, body: body429(violation("GenerateRequestsPerDayPerProjectPerModel-FreeTier", "20"))})
	var q *QuotaError
	if !errors.As(err, &q) || !strings.Contains(err.Error(), "每日 20 次") {
		t.Fatalf("got %v", err)
	}
}
