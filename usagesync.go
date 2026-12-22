package main

import (
	"context"
	"sync"
	"time"

	"mytranslator/internal/googleusage"
	"mytranslator/internal/secret"
	"mytranslator/internal/usage"
)

const (
	googleCloudID = "google-cloud"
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

// usageSync 定期以服務帳號同步 Google Cloud 翻譯的實際用量。
type usageSync struct {
	mu      sync.Mutex
	client  *googleusage.Client
	loaded  bool
	last    time.Time
	lastErr error
}

// load 從憑證庫取得服務帳號；未匯入回傳 nil。呼叫端需持有 mu。
func (u *usageSync) load() *googleusage.Client {
	if !u.loaded {
		u.loaded = true
		if raw := secret.Get(usageAccountID); raw != "" {
			u.client, u.lastErr = googleusage.Parse(raw)
		}
	}
	return u.client
}

func (u *usageSync) account() UsageAccount {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := u.load()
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
	chars, until, err := query(ctx, c)
	if err != nil {
		return err
	}
	compact, err := c.Compact()
	if err != nil {
		return err
	}
	if err := secret.Set(usageAccountID, compact); err != nil {
		return err
	}
	u.client, u.loaded, u.last = c, true, time.Now()
	u.lastErr = usage.ApplyGoogle(googleCloudID, chars, until)
	return u.lastErr
}

func (u *usageSync) remove() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := secret.Set(usageAccountID, ""); err != nil {
		return err
	}
	u.client, u.loaded, u.last, u.lastErr = nil, true, time.Time{}, nil
	usage.ClearGoogle(googleCloudID)
	return nil
}

// sync 同步一次；未匯入服務帳號時不做事。失敗時保留上次的值繼續累加。
func (u *usageSync) sync(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := u.load()
	if c == nil || time.Since(u.last) < minSyncGap {
		return u.lastErr
	}
	chars, until, err := query(ctx, c)
	if err == nil {
		err = usage.ApplyGoogle(googleCloudID, chars, until)
	}
	u.last, u.lastErr = time.Now(), err
	return err
}

// query 查詢本月初到 until 為止的字元數；until 避開指標尚未到齊的最近幾分鐘。
func query(ctx context.Context, c *googleusage.Client) (chars uint64, until time.Time, err error) {
	now := time.Now()
	until = now.Add(-googleusage.Lag).Truncate(time.Minute)
	chars, err = c.TranslateChars(ctx, usage.MonthStart(now), until)
	return chars, until, err
}

func (u *usageSync) run() {
	for {
		_ = u.sync(context.Background()) // 錯誤留在 lastErr，由設定頁顯示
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

// SyncUsage 與 Google 同步實際用量；未匯入服務帳號時不做事。
func (a *App) SyncUsage(ctx context.Context) error { return a.usageSync.sync(ctx) }
