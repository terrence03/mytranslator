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

// Client 查詢單一服務帳號所屬專案的用量。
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

// TranslateChars 回傳 [start, end) 期間 Cloud Translation 計入的字元數。
// 沒有任何資料時回傳 0。
func (c *Client) TranslateChars(ctx context.Context, start, end time.Time) (uint64, error) {
	start, end = start.UTC().Truncate(time.Minute), end.UTC().Truncate(time.Minute)
	if !end.After(start) {
		return 0, nil
	}
	token, err := c.accessToken(ctx)
	if err != nil {
		return 0, err
	}
	q := url.Values{
		"filter":             {translateCharsFilter},
		"interval.startTime": {start.Format(time.RFC3339)},
		"interval.endTime":   {end.Format(time.RFC3339)},
		// 整段期間合併成一個數字，回應小也只算一條 time series
		"aggregation.alignmentPeriod":    {fmt.Sprintf("%ds", int(end.Sub(start).Seconds()))},
		"aggregation.perSeriesAligner":   {"ALIGN_SUM"},
		"aggregation.crossSeriesReducer": {"REDUCE_SUM"},
	}
	u := monitoringURL + "/v3/projects/" + url.PathEscape(c.Account.ProjectID) + "/timeSeries?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	status, body, err := do(req)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		if status == http.StatusUnauthorized {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
		}
		return 0, monitoringError(status, body)
	}
	return sumPoints(body)
}

func sumPoints(body []byte) (uint64, error) {
	var r struct {
		TimeSeries []struct {
			Points []struct {
				Value struct {
					Int64Value string `json:"int64Value"`
				} `json:"value"`
			} `json:"points"`
		} `json:"timeSeries"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return 0, errors.New("用量查詢回應格式異常")
	}
	var total uint64
	for _, s := range r.TimeSeries {
		for _, p := range s.Points {
			n, err := strconv.ParseUint(p.Value.Int64Value, 10, 64)
			if err != nil {
				return 0, errors.New("用量查詢回應格式異常")
			}
			total += n
		}
	}
	return total, nil
}

func monitoringError(status int, body []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	msg := e.Error.Message
	switch {
	case strings.Contains(msg, "has not been used") || strings.Contains(msg, "is disabled"):
		return errors.New("專案尚未啟用 Cloud Monitoring API，請到 Google Cloud 啟用後等幾分鐘再試")
	case status == http.StatusForbidden && strings.Contains(strings.ToLower(msg), "billing"):
		return errors.New("專案沒有綁定帳單，Google 拒絕查詢用量")
	case status == http.StatusForbidden:
		return errors.New("服務帳號沒有查詢權限，請到 IAM 授予「Monitoring Viewer」角色")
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
