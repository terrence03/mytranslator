package googleusage

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testKeyJSON(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "demo-project", "private_key_id": "kid1",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "viewer@demo-project.iam.gserviceaccount.com",
		"token_uri":    "https://evil.example/token",
	})
	return string(raw), key
}

func serve(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	oldT, oldM := tokenURL, monitoringURL
	tokenURL, monitoringURL = srv.URL+"/token", srv.URL
	t.Cleanup(func() { srv.Close(); tokenURL, monitoringURL = oldT, oldM })
}

func TestTranslateChars(t *testing.T) {
	raw, key := testKeyJSON(t)
	tokens := 0
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens++
			parts := strings.Split(r.FormValue("assertion"), ".")
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
				t.Errorf("bad signature: %v", err)
			}
			w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
			return
		}
		q := r.URL.Query()
		if r.URL.Path != "/v3/projects/demo-project/timeSeries" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("bad request %s %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if !strings.Contains(q.Get("filter"), `quota_metric="translate.googleapis.com/default"`) ||
			q.Get("interval.startTime") != "2026-12-01T08:00:00Z" ||
			q.Get("interval.endTime") != "2026-12-01T09:00:00Z" {
			t.Errorf("bad query %v", q)
		}
		if q.Get("pageToken") == "" {
			w.Write([]byte(`{"timeSeries":[{"points":[{"value":{"int64Value":"30000"}},{"value":{"int64Value":"7000"}}]}],"nextPageToken":"p2"}`))
			return
		}
		w.Write([]byte(`{"timeSeries":[{"points":[{"value":{"int64Value":"377"}}]}]}`))
	})
	c, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for range 2 {
		n, err := c.TranslateChars(context.Background(), start, start.Add(time.Hour+30*time.Second))
		if err != nil || n != 37_377 {
			t.Fatalf("got %d, %v", n, err)
		}
	}
	if tokens != 1 {
		t.Fatalf("token should be cached, fetched %d times", tokens)
	}
}

func TestGeminiDailyLimits(t *testing.T) {
	raw, _ := testKeyJSON(t)
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
			return
		}
		point := func(at, n string) string {
			return `{"interval":{"endTime":"2026-12-` + at + `T00:00:00Z"},"value":{"int64Value":"` + n + `"}}`
		}
		series := func(model, limit string, points ...string) string {
			return `{"metric":{"labels":{"model":"` + model + `","limit_name":"` + limit + `"}},"points":[` + strings.Join(points, ",") + `]}`
		}
		const unlimited = "9223372036854775807"
		switch f := r.URL.Query().Get("filter"); {
		case strings.Contains(f, "free_tier_requests/limit"):
			w.Write([]byte(`{"timeSeries":[` + strings.Join([]string{
				series("a", "RequestsPerMinute", point("20", "15")),
				series("a", "RequestsPerDay", point("20", "20"), point("18", "250")), // 取最新
				series("a", "RequestsPerDayPerUser", point("20", unlimited)),
				series("upgraded", "RequestsPerDay", point("16", "20")),
			}, ",") + `]}`))
		case strings.Contains(f, "generate_requests_per_model/limit"):
			w.Write([]byte(`{"timeSeries":[` + series("upgraded", "RequestsPerMinute", point("21", "4000")) + `]}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	c, _ := Parse(raw)
	got, err := c.GeminiDailyLimits(context.Background(), "p", time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	if err != nil || len(got) != 2 || got["a"].Max != 20 || got["a"].At.Day() != 20 {
		t.Fatalf("got %+v, %v", got, err)
	}
	// 升級到沒有每日上限的付費層後，不沿用免費層的數字
	if got["upgraded"].Max != 0 || got["upgraded"].At.Day() != 21 {
		t.Fatalf("got %+v", got["upgraded"])
	}
}

func TestGeminiRequestsAcrossTiersWithoutDoubleCounting(t *testing.T) {
	raw, _ := testKeyJSON(t)
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
			return
		}
		if r.URL.Path != "/v3/projects/gemini-project/timeSeries" {
			t.Errorf("wrong project: %s", r.URL.Path)
		}
		series := func(model, limit, n string) string {
			return `{"metric":{"labels":{"model":"` + model + `","limit_name":"` + limit + `"}},"points":[{"value":{"int64Value":"` + n + `"}}]}`
		}
		switch f := r.URL.Query().Get("filter"); {
		case strings.Contains(f, "generate_content_free_tier_requests"):
			// 同一批請求依每分鐘與每日上限各列一次
			w.Write([]byte(`{"timeSeries":[` + series("a", "PerMinute", "4") + "," + series("a", "PerDay", "4") + `]}`))
		case strings.Contains(f, "generate_requests_per_model"):
			w.Write([]byte(`{"timeSeries":[` + series("a", "PerMinute", "1") + "," + series("b", "PerMinute", "6") + `]}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	c, _ := Parse(raw)
	m, err := c.GeminiRequests(context.Background(), "gemini-project", time.Unix(0, 0), time.Unix(3600, 0))
	if err != nil || len(m) != 2 || m["a"] != 5 || m["b"] != 6 {
		t.Fatalf("got %v, %v", m, err)
	}
}

func TestErrorsAreActionable(t *testing.T) {
	cases := []struct {
		status    int
		msg, want string
	}{
		{403, "Permission monitoring.timeSeries.list denied", "Monitoring Viewer"},
		{403, "Cloud Monitoring API has not been used in project 1 before or it is disabled.", "尚未啟用"},
		{403, "This API method requires billing to be enabled.", "帳單"},
		{500, "boom", "boom"},
	}
	for _, c := range cases {
		body, _ := json.Marshal(map[string]any{"error": map[string]string{"message": c.msg}})
		if err := monitoringError("p", c.status, body); !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v", c.msg, err)
		}
	}
}

func TestRevokedKey(t *testing.T) {
	raw, _ := testKeyJSON(t)
	serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`))
	})
	c, _ := Parse(raw)
	_, err := c.TranslateChars(context.Background(), time.Unix(0, 0), time.Unix(3600, 0))
	if err == nil || !strings.Contains(err.Error(), "已刪除或停用") {
		t.Fatalf("got %v", err)
	}
}

func TestParseRejectsOtherFiles(t *testing.T) {
	for _, raw := range []string{"", "AIza", `{"type":"authorized_user"}`,
		`{"type":"service_account","project_id":"p","client_email":"e","private_key":"x"}`} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%q should be rejected", raw)
		}
	}
}

func TestCompactRoundTripFitsCredentialStore(t *testing.T) {
	raw, _ := testKeyJSON(t)
	c, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Compact()
	if err != nil {
		t.Fatal(err)
	}
	// Windows 憑證管理員單筆上限 2560 bytes
	if len(s) > 2300 {
		t.Fatalf("too large: %d", len(s))
	}
	if got, err := Parse(s); err != nil || got.Account != c.Account {
		t.Fatalf("round trip failed: %v", err)
	}
}
