package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"mytranslator/internal/googleusage"
	"mytranslator/internal/secret"
	"mytranslator/internal/settings"
	"mytranslator/internal/usage"
)

const (
	googleCloudID = "google-cloud"
	geminiID      = "gemini"
	// usageAccountID 是服務帳號金鑰在憑證庫中的名稱
	usageAccountID = "google-usage"

	syncInterval = 15 * time.Minute
	// minSyncGap 內重複要求同步時直接沿用上次結果（設定頁每次取得焦點都會呼叫）
	minSyncGap = time.Minute
)

// UsageAccount 是設定頁顯示的服務帳號資訊；未匯入時欄位為空。
type UsageAccount struct {
	ProjectID   string `json:"projectId"`
	ClientEmail string `json:"clientEmail"`
}

// usageSync 定期以服務帳號同步 Google 端的實際用量。
type usageSync struct {
	// mu 讓同步與更換帳號依序進行，查詢期間會一直持有
	mu      sync.Mutex
	results map[string]syncResult // 依引擎 ID

	// accountMu 只保護以下欄位，不可在持有時連網：設定頁要先讀到帳號才顯示
	accountMu sync.Mutex
	client    *googleusage.Client
	loaded    bool
	// 金鑰損毀等載入錯誤
	loadErr error
}

type syncResult struct {
	at  time.Time
	err error
}

// load 從憑證庫取得服務帳號；未匯入或無法讀取時回傳 nil。
func (u *usageSync) load() (*googleusage.Client, error) {
	u.accountMu.Lock()
	defer u.accountMu.Unlock()
	if !u.loaded {
		u.loaded = true
		if raw := secret.Get(usageAccountID); raw != "" {
			u.client, u.loadErr = googleusage.Parse(raw)
		}
	}
	return u.client, u.loadErr
}

func (u *usageSync) setClient(c *googleusage.Client) {
	u.accountMu.Lock()
	defer u.accountMu.Unlock()
	u.client, u.loaded, u.loadErr = c, true, nil
}

func (u *usageSync) account() UsageAccount {
	c, _ := u.load()
	if c == nil {
		return UsageAccount{}
	}
	return UsageAccount{ProjectID: c.Account.ProjectID, ClientEmail: c.Account.ClientEmail}
}

// set 先實際查詢一次，成功才儲存。
func (u *usageSync) set(ctx context.Context, raw string) error {
	c, err := googleusage.Parse(raw)
	if err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := syncTranslate(ctx, c); err != nil {
		return err
	}
	compact, err := c.Compact()
	if err == nil {
		err = secret.Set(usageAccountID, compact)
	}
	if err != nil {
		usage.ClearGoogle(googleCloudID)
		return err
	}
	u.setClient(c)
	u.results = map[string]syncResult{googleCloudID: {at: time.Now()}}
	return nil
}

func (u *usageSync) remove() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := secret.Set(usageAccountID, ""); err != nil {
		return err
	}
	u.setClient(nil)
	u.results = nil
	usage.ClearGoogle(googleCloudID)
	usage.ClearGoogle(geminiID)
	return nil
}

// setGeminiProject 查詢 project 的 Gemini 用量並套用；空字串表示停止同步。
func (u *usageSync) setGeminiProject(ctx context.Context, project string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if project == "" {
		delete(u.results, geminiID)
		usage.ClearGoogle(geminiID)
		return nil
	}
	c, _ := u.load()
	if c == nil {
		return errors.New("請先匯入查用量用的 JSON 檔")
	}
	if err := syncGemini(ctx, c, project); err != nil {
		return err
	}
	u.record(geminiID, nil)
	return nil
}

func (u *usageSync) record(engineID string, err error) {
	if u.results == nil {
		u.results = map[string]syncResult{}
	}
	u.results[engineID] = syncResult{time.Now(), err}
}

// sync 同步一個引擎；未設定時不做事。失敗時保留上次的值繼續累加。
func (u *usageSync) sync(ctx context.Context, engineID string, s settings.Settings) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.syncLocked(ctx, engineID, s, minSyncGap)
}

// resync 不論上次何時同步都重新查詢，成功後本機計數以實際值為準。
func (u *usageSync) resync(ctx context.Context, engineID string, s settings.Settings) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := u.syncLocked(ctx, engineID, s, 0); err != nil {
		return err
	}
	return usage.AdoptGoogle(engineID)
}

// syncLocked 距上次同步不到 gap 時沿用上次結果。呼叫端需持有 mu。
func (u *usageSync) syncLocked(ctx context.Context, engineID string, s settings.Settings, gap time.Duration) error {
	c, err := u.load()
	if c == nil {
		return err
	}
	if engineID == geminiID && s.GeminiProjectID == "" {
		return nil
	}
	if r := u.results[engineID]; time.Since(r.at) < gap {
		return r.err
	}
	switch engineID {
	case googleCloudID:
		err = syncTranslate(ctx, c)
	case geminiID:
		err = syncGemini(ctx, c, s.GeminiProjectID)
	}
	u.record(engineID, err)
	return err
}

// syncedUntil 避開指標尚未到齊的最近幾分鐘，這段由 usage 以本機記錄補上。
func syncedUntil(now time.Time) time.Time {
	return now.Add(-googleusage.Lag).Truncate(time.Minute)
}

func syncTranslate(ctx context.Context, c *googleusage.Client) error {
	now := time.Now()
	until := syncedUntil(now)
	chars, err := c.TranslateChars(ctx, usage.MonthStart(now), until)
	if err != nil {
		return err
	}
	return usage.ApplyGoogle(googleCloudID, chars, until)
}

func syncGemini(ctx context.Context, c *googleusage.Client, project string) error {
	now := time.Now()
	until := syncedUntil(now)
	models, err := c.GeminiRequests(ctx, project, usage.DayStart(now), until)
	if err != nil {
		return err
	}
	tokens, err := c.GeminiTokens(ctx, project, usage.MonthStart(now), until)
	if err != nil {
		return err
	}
	if err := usage.ApplyGoogleRequests(geminiID, models, tokens, until); err != nil {
		return err
	}
	daily, err := c.GeminiDailyLimits(ctx, project, now)
	if err != nil {
		return err
	}
	limits := map[string]usage.ModelLimit{}
	for m, l := range daily {
		limits[m] = usage.ModelLimit{Max: l.Max, At: l.At.UnixMilli()}
	}
	return usage.ApplyGoogleLimits(geminiID, limits)
}

func (u *usageSync) run(current func() settings.Settings) {
	for {
		// 錯誤留在 results，由設定頁顯示
		for _, id := range []string{googleCloudID, geminiID} {
			_ = u.sync(context.Background(), id, current())
		}
		time.Sleep(syncInterval)
	}
}

// ---- 以下為前端可呼叫的方法 ----

// GetUsageAccount 回傳已匯入的服務帳號（不含金鑰）。
func (a *App) GetUsageAccount() UsageAccount { return a.usageSync.account() }

// SetUsageAccount 匯入服務帳號金鑰 JSON，並立即同步一次驗證可用。
func (a *App) SetUsageAccount(ctx context.Context, keyJSON string) error {
	return a.usageSync.set(ctx, keyJSON)
}

// RemoveUsageAccount 移除服務帳號，回到本機估算。
func (a *App) RemoveUsageAccount() error { return a.usageSync.remove() }

// SetGeminiProject 查詢成功才把專案寫入設定；空字串表示停止同步。
func (a *App) SetGeminiProject(ctx context.Context, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if err := a.usageSync.setGeminiProject(ctx, projectID); err != nil {
		return err
	}
	return a.settings.Update(func(s *settings.Settings) { s.GeminiProjectID = projectID })
}

// SyncUsage 與 Google 同步引擎的實際用量；未設定時不做事。
func (a *App) SyncUsage(ctx context.Context, engineID string) error {
	return a.usageSync.sync(ctx, engineID, a.settings.Get())
}

// ResyncUsage 立即重新查詢引擎的實際用量，並讓本機計數以查到的數字為準。
// 查詢失敗時本機計數不變。
func (a *App) ResyncUsage(ctx context.Context, engineID string) error {
	return a.usageSync.resync(ctx, engineID, a.settings.Get())
}
