// Package googleusage 用服務帳號向 Cloud Monitoring API 查詢 Google 端記錄的實際用量。
//
// API key 不能查用量，所以需要使用者另外匯入服務帳號金鑰（JSON），
// 該帳號只需要「Monitoring Viewer」（roles/monitoring.viewer）角色。
// 用量以專案計算，涵蓋專案內所有 API key 與所有電腦。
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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"mytranslator/internal/engine"
)

// Lag 是查詢時避開的最近一段時間：指標每 60 秒取樣、最多再晚 240 秒才查得到。
const Lag = 5 * time.Minute

const (
	scope = "https://www.googleapis.com/auth/monitoring.read"
	// 同一個服務另有以「請求數」計的配額，必須指定 quota_metric 才不會混進字元數
	translateCharsFilter = `metric.type="serviceruntime.googleapis.com/quota/rate/net_usage"` +
		` AND resource.type="consumer_quota"` +
		` AND resource.labels.service="translate.googleapis.com"` +
		` AND metric.labels.quota_metric="translate.googleapis.com/default"`
)

// 端點固定，不採用金鑰檔裡的 token_uri，避免被竄改的檔案把簽章送到別處。測試可覆寫。
var (
	tokenURL      = "https://oauth2.googleapis.com/token"
	monitoringURL = "https://monitoring.googleapis.com"
)

// Account 是服務帳號金鑰檔中需要的欄位。
type Account struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
}

// Client 以單一服務帳號查詢用量。
type Client struct {
	Account Account
	key     *rsa.PrivateKey

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

// Parse 解析服務帳號金鑰 JSON。
func Parse(raw string) (*Client, error) {
	var a Account
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "\ufeff")), &a); err != nil {
		return nil, errors.New("檔案不是有效的 JSON，請選擇從 Google Cloud 下載的服務帳號金鑰檔")
	}
	if a.Type != "service_account" || a.ProjectID == "" || a.ClientEmail == "" {
		return nil, errors.New("這不是服務帳號金鑰檔（缺少 service_account、project_id 或 client_email）")
	}
	block, _ := pem.Decode([]byte(a.PrivateKey))
	if block == nil {
		return nil, errors.New("金鑰檔中的 private_key 無法讀取")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("金鑰檔中的 private_key 無法讀取")
	}
	key, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("金鑰檔中的 private_key 不是 RSA 金鑰")
	}
	return &Client{Account: a, key: key}, nil
}

// Compact 回傳只含必要欄位的 JSON，用於存進有大小限制的憑證庫。
func (c *Client) Compact() (string, error) {
	b, err := json.Marshal(c.Account)
	return string(b), err
}

// TranslateChars 回傳服務帳號所屬專案在 [start, end) 期間 Cloud Translation 計入的字元數。
// 沒有任何資料時回傳 0。
func (c *Client) TranslateChars(ctx context.Context, start, end time.Time) (uint64, error) {
	m, err := c.sumByModel(ctx, c.Account.ProjectID, translateCharsFilter, start, end)
	return total(m), err
}

// GeminiRequests 回傳 project 在 [start, end) 期間各模型計入額度的請求數。
func (c *Client) GeminiRequests(ctx context.Context, project string, start, end time.Time) (map[string]uint64, error) {
	return c.sumMetrics(ctx, project, start, end,
		"quota/generate_content_free_tier_requests/usage",
		"quota/generate_content_free_plus_tier_request_count/usage",
		"quota/generate_requests_per_model/usage") // 付費層
}

// GeminiTokens 回傳 project 在 [start, end) 期間所有模型的輸入與輸出 token 總數。
func (c *Client) GeminiTokens(ctx context.Context, project string, start, end time.Time) (uint64, error) {
	m, err := c.sumMetrics(ctx, project, start, end,
		"quota/generate_content_free_tier_input_token_count/usage",
		"quota/generate_content_free_plus_tier_input_token_count/usage",
		"quota/generate_content_paid_tier_input_token_count/usage",
		"generate_content_usage_output_token_count")
	return total(m), err
}

// sumMetrics 加總多個 Gemini 指標：每個請求只會記在專案當時所屬層級的指標。
func (c *Client) sumMetrics(ctx context.Context, project string, start, end time.Time, metrics ...string) (map[string]uint64, error) {
	out := map[string]uint64{}
	for _, name := range metrics {
		m, err := c.sumByModel(ctx, project, `metric.type="generativelanguage.googleapis.com/`+name+`"`, start, end)
		if err != nil {
			return nil, err
		}
		for k, n := range m {
			out[k] += n
		}
	}
	return out, nil
}

func total(m map[string]uint64) (sum uint64) {
	for _, n := range m {
		sum += n
	}
	return sum
}

// sumByModel 查詢單一指標在期間內的總和，依 model 標籤分組（沒有該標籤的歸在 ""）。
func (c *Client) sumByModel(ctx context.Context, project, filter string, start, end time.Time) (map[string]uint64, error) {
	start, end = start.UTC().Truncate(time.Minute), end.UTC().Truncate(time.Minute)
	if !end.After(start) {
		return nil, nil
	}
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	// 取原始資料自行加總，不用伺服器端的 aggregation：把整個月合併成單一
	// alignmentPeriod 時，實測會混入 start 之前的用量
	q := url.Values{
		"filter":             {filter},
		"interval.startTime": {start.Format(time.RFC3339)},
		"interval.endTime":   {end.Format(time.RFC3339)},
		"fields":             {"timeSeries(metric/labels,points/value),nextPageToken"},
	}
	sums := seriesSums{}
	for {
		next, err := c.page(ctx, token, project, q, sums)
		if err != nil {
			return nil, err
		}
		if next == "" {
			return sums.byModel(), nil
		}
		q.Set("pageToken", next)
	}
}

// page 讀取一頁結果累加到 sums，回傳下一頁的 token。
func (c *Client) page(ctx context.Context, token, project string, q url.Values, sums seriesSums) (string, error) {
	u := monitoringURL + "/v3/projects/" + url.PathEscape(project) + "/timeSeries?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	status, body, err := do(req)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		if status == http.StatusUnauthorized {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
		}
		return "", monitoringError(project, status, body)
	}
	return sums.add(body)
}

// seriesSums 是各模型、各 limit_name 的總和。
type seriesSums map[string]map[string]uint64

func (t seriesSums) add(body []byte) (nextPage string, err error) {
	var r struct {
		TimeSeries []struct {
			Metric struct {
				Labels struct {
					Model     string `json:"model"`
					LimitName string `json:"limit_name"`
				} `json:"labels"`
			} `json:"metric"`
			Points []struct {
				Value struct {
					Int64Value string `json:"int64Value"`
				} `json:"value"`
			} `json:"points"`
		} `json:"timeSeries"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", errors.New("用量查詢回應格式異常")
	}
	for _, s := range r.TimeSeries {
		l := s.Metric.Labels
		if t[l.Model] == nil {
			t[l.Model] = map[string]uint64{}
		}
		for _, p := range s.Points {
			n, err := strconv.ParseUint(p.Value.Int64Value, 10, 64)
			if err != nil {
				return "", errors.New("用量查詢回應格式異常")
			}
			t[l.Model][l.LimitName] += n
		}
	}
	return r.NextPageToken, nil
}

// byModel 同一筆用量會依各個 limit_name（每分鐘、每日…）重複列出，
// 所以同一模型取各 limit_name 的最大值，不能相加。
func (t seriesSums) byModel() map[string]uint64 {
	out := map[string]uint64{}
	for model, limits := range t {
		for _, n := range limits {
			out[model] = max(out[model], n)
		}
	}
	return out
}

func monitoringError(project string, status int, body []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	msg := e.Error.Message
	switch {
	case strings.Contains(msg, "has not been used") || strings.Contains(msg, "is disabled"):
		return fmt.Errorf("專案 %s 尚未啟用 Cloud Monitoring API，請到 Google Cloud 啟用後等幾分鐘再試", project)
	case status == http.StatusForbidden && strings.Contains(strings.ToLower(msg), "billing"):
		return fmt.Errorf("專案 %s 沒有綁定帳單，Google 拒絕查詢用量", project)
	case status == http.StatusForbidden:
		return fmt.Errorf("服務帳號無權查詢專案 %s（或專案不存在），請到該專案的 IAM 授予「Monitoring Viewer」角色", project)
	case msg != "":
		return fmt.Errorf("用量查詢失敗（HTTP %d）：%s", status, msg)
	}
	return fmt.Errorf("用量查詢失敗（HTTP %d）", status)
}

// accessToken 以服務帳號私鑰簽 JWT 換取 access token，並在到期前重複使用。
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.token != "" && now.Before(c.tokenExp) {
		return c.token, nil
	}
	jwt, err := c.signJWT(now)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {jwt},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := do(req)
	if err != nil {
		return "", err
	}
	var r struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &r)
	if status != http.StatusOK || r.AccessToken == "" {
		if r.Error == "invalid_grant" {
			return "", fmt.Errorf("服務帳號登入失敗：金鑰可能已刪除或停用，或電腦時間不正確（%s）", r.Description)
		}
		return "", fmt.Errorf("服務帳號登入失敗（HTTP %d）", status)
	}
	c.token = r.AccessToken
	c.tokenExp = now.Add(time.Duration(r.ExpiresIn)*time.Second - time.Minute)
	return c.token, nil
}

func (c *Client) signJWT(now time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": c.Account.PrivateKeyID})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": c.Account.ClientEmail, "scope": scope, "aud": tokenURL,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString
	msg := enc(header) + "." + enc(claims)
	sum := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return msg + "." + enc(sig), nil
}

func do(req *http.Request) (int, []byte, error) {
	resp, err := engine.HTTPClient().Do(req)
	if err != nil {
		// url.Error 的訊息帶完整查詢網址，太長且對使用者無用，只留原因
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, fmt.Errorf("無法連線到 Google 查詢用量：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}
