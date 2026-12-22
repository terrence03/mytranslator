// Package usage 是本機用量記錄與上限檢查。
//
// API key 查不到 Google 的實際用量，所以在 app 端自行累計作為估算：只涵蓋本機、
// 本 app 送出的請求。使用者匯入服務帳號後，另由 internal/googleusage 查詢實際值，
// 經 ApplyGoogle 併入。
// 週期與 Google 一致，以太平洋時間切日、切月。
package usage

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"mytranslator/internal/settings"
	"mytranslator/internal/store"
)

// warnRatio 用量達上限的這個比例時開始提醒
const warnRatio = 0.8

var file = store.File{Name: "usage.json", Key: "usage"}

// mu 讓讀取—累加—寫回互斥，避免連續快速翻譯時互相覆蓋
var mu sync.Mutex

// EngineUsage 欄位與 JSON 名稱與 Tauri 版相同。
type EngineUsage struct {
	// 目前計數所屬的月份（太平洋時間，"2026-11"）
	Month       string `json:"month"`
	MonthChars  uint64 `json:"monthChars"`
	MonthTokens uint64 `json:"monthTokens"`
	// 目前計數所屬的日期（太平洋時間，"2026-11-25"）
	Day         string `json:"day"`
	DayRequests uint64 `json:"dayRequests"`
	// Google 端的本月字元數：同步到的實際值，加上實際值尚未涵蓋的本機增量
	GoogleMonthChars uint64 `json:"googleMonthChars"`
	// 上次與 Google 同步的時間（Unix 毫秒），0 表示本月尚未同步
	SyncedAt int64 `json:"syncedAt"`

	// 以下供 Gemini 使用：每日請求額度依模型分開計算。
	// 今日各模型的本機請求數
	DayModels map[string]uint64 `json:"dayModels"`
	// 今日各模型在 Google 端的請求數，組成方式同 GoogleMonthChars
	GoogleDayModels map[string]uint64 `json:"googleDayModels"`
	// 上次與 Google 同步今日請求數的時間（Unix 毫秒），0 表示今日尚未同步
	DaySyncedAt int64 `json:"daySyncedAt"`
	// Google 端整個專案的本月 token 數（輸入＋輸出），截至上次同步
	GoogleMonthTokens uint64 `json:"googleMonthTokens"`
	// 模型別名（如 gemini-flash-lite-latest）對應的實際模型，Google 端以後者計數
	ModelAliases map[string]string `json:"modelAliases"`
	// 自動取得的各模型每日請求上限。只用於顯示與提醒，不擋請求：
	// Google 調高額度時，過時的數字才不會誤擋
	ModelLimits map[string]ModelLimit `json:"modelLimits"`
}

// ModelLimit 是從 Google 取得的每日請求上限。
type ModelLimit struct {
	Max uint64 `json:"max"`
	// Google 提供這個數字的時間（Unix 毫秒）
	At int64 `json:"at"`
	// LimitFromError 或 LimitFromGoogle
	Source string `json:"source"`
}

const (
	// LimitFromError：額度用完時的錯誤回應所附
	LimitFromError = "error"
	// LimitFromGoogle：以服務帳號查詢
	LimitFromGoogle = "google"
)

// Sent 是一次翻譯消耗的用量。
type Sent struct {
	Chars, Tokens, Requests uint64
	// 設定的模型名稱，以及回應中的實際模型（可為空）；非 LLM 引擎留空
	Model, ResolvedModel string
	// 請求失敗但仍計入額度
	Failed bool
}

// chars 是用來比對上限的本月字元數。實際值理應不小於本機計數；若較小
// （例如服務帳號屬於別的專案），取較大者以免上限失效。
func (u EngineUsage) chars() uint64 { return max(u.MonthChars, u.GoogleMonthChars) }

// requests 是用來比對上限的今日請求數；model 為空時是所有模型的本機合計。
func (u EngineUsage) requests(model string) uint64 {
	if model == "" {
		return u.DayRequests
	}
	model = u.resolve(model)
	return max(u.DayModels[model], u.GoogleDayModels[model])
}

func (u EngineUsage) resolve(model string) string {
	if m := u.ModelAliases[model]; m != "" {
		return m
	}
	return model
}

// roll 跨月／跨日時把對應的計數歸零。
func (u *EngineUsage) roll(p Period) {
	if u.Month != p.Month {
		u.Month = p.Month
		u.MonthChars = 0
		u.MonthTokens = 0
		u.GoogleMonthChars = 0
		u.SyncedAt = 0
		u.GoogleMonthTokens = 0
	}
	if u.Day != p.Day {
		u.Day = p.Day
		u.DayRequests = 0
		u.DayModels = nil
		u.GoogleDayModels = nil
		u.DaySyncedAt = 0
	}
}

// add 累加一次用量，回傳計數所屬的模型名稱。
func (u *EngineUsage) add(s Sent) string {
	u.MonthChars += s.Chars
	u.MonthTokens += s.Tokens
	if u.SyncedAt > 0 {
		u.GoogleMonthChars += s.Chars
	}
	u.DayRequests += s.Requests
	if s.Model == "" {
		return ""
	}
	u.learnAlias(s.Model, s.ResolvedModel)
	model := u.resolve(s.Model)
	if u.DayModels == nil {
		u.DayModels = map[string]uint64{}
	}
	u.DayModels[model] += s.Requests
	if u.DaySyncedAt > 0 {
		if u.GoogleDayModels == nil {
			u.GoogleDayModels = map[string]uint64{}
		}
		u.GoogleDayModels[model] += s.Requests
	}
	// 超過上限仍成功，代表 Google 已調高額度，丟掉過時的數字
	if l, ok := u.ModelLimits[model]; ok && !s.Failed && u.requests(model) > l.Max {
		delete(u.ModelLimits, model)
	}
	return model
}

// Period 是太平洋時間的日與月。
type Period struct{ Day, Month string }

// PeriodAt 回傳 now 所屬的太平洋時間週期。
func PeriodAt(now time.Time) Period {
	local := now.UTC().Add(time.Duration(pacificOffsetHours(now)) * time.Hour)
	return Period{Day: local.Format("2006-01-02"), Month: local.Format("2006-01")}
}

// pacificOffsetHours 是太平洋時間相對 UTC 的時差（PST −8 / PDT −7）。
// 美國夏令時間：三月第二個週日 02:00 PST（10:00 UTC）起，
// 十一月第一個週日 02:00 PDT（09:00 UTC）止。
// 自行計算而不用 time.LoadLocation，免得 Windows 需要額外的時區資料。
func pacificOffsetHours(now time.Time) int {
	now = now.UTC()
	y := now.Year()
	start := nthSunday(y, time.March, 2).Add(10 * time.Hour)
	end := nthSunday(y, time.November, 1).Add(9 * time.Hour)
	if !now.Before(start) && now.Before(end) {
		return -7
	}
	return -8
}

// DayStart 回傳 now 所屬的太平洋時間當日零時。
func DayStart(now time.Time) time.Time {
	local := now.UTC().Add(time.Duration(pacificOffsetHours(now)) * time.Hour)
	return pacificMidnight(local.Year(), local.Month(), local.Day())
}

// pacificMidnight 零時的時差：換季在凌晨 2 點，所以 UTC 08:00 必與當日零時同一時差
func pacificMidnight(y int, m time.Month, d int) time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return t.Add(-time.Duration(pacificOffsetHours(t.Add(8*time.Hour))) * time.Hour)
}

// MonthStart 回傳 now 所屬的太平洋時間月份的起點。
func MonthStart(now time.Time) time.Time {
	local := now.UTC().Add(time.Duration(pacificOffsetHours(now)) * time.Hour)
	return pacificMidnight(local.Year(), local.Month(), 1)
}

func nthSunday(year int, month time.Month, n int) time.Time {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	offset := (7 - int(first.Weekday())) % 7
	return first.AddDate(0, 0, offset+7*(n-1))
}

// LimitKind 對應 Google 的計費／限流單位。
type LimitKind int

const (
	// MonthlyChars：Cloud Translation 按字元計費，免費額度以月計
	MonthlyChars LimitKind = iota
	// DailyRequests：Gemini 免費層以每個模型的每日請求數（RPD）限流
	DailyRequests
)

type Limit struct {
	Kind LimitKind
	Max  uint64
	// DailyRequests 適用的模型
	Model string
}

// LimitFor 回傳引擎的上限；0 或未知引擎表示不限制。
func LimitFor(engineID string, s settings.Settings) (Limit, bool) {
	var l Limit
	switch engineID {
	case "google-cloud":
		l = Limit{Kind: MonthlyChars, Max: s.GoogleCloudMonthlyCharLimit}
	case "gemini":
		l = Limit{Kind: DailyRequests, Max: s.GeminiDailyRequestLimit, Model: s.GeminiModel}
	default:
		return Limit{}, false
	}
	return l, l.Max > 0
}

// LimitError 是這次請求會超過使用者自訂的上限而被擋下。
type LimitError struct {
	Kind       LimitKind
	EngineName string
	Used, Max  uint64
	// 這次請求的字元數（MonthlyChars）
	Need uint64
}

func (e *LimitError) Error() string {
	if e.Kind == DailyRequests {
		return fmt.Sprintf("%s 已達今日請求上限（%s / %s 次）。"+
			"可到設定頁調整上限，或切換其他引擎。",
			e.EngineName, fmtNum(e.Used), fmtNum(e.Max))
	}
	return fmt.Sprintf("%s 已達本月用量上限（已用 %s / %s 字元，本次需 %s 字元）。"+
		"可到設定頁調整上限，或切換其他引擎。",
		e.EngineName, fmtNum(e.Used), fmtNum(e.Max), fmtNum(e.Need))
}

// Check 在送出前檢查：這次請求會讓用量超過上限就擋下。
func Check(u EngineUsage, l Limit, chars uint64, engineName string) error {
	switch {
	case l.Kind == MonthlyChars && u.chars()+chars > l.Max:
		return &LimitError{l.Kind, engineName, u.chars(), l.Max, chars}
	case l.Kind == DailyRequests && u.requests(l.Model) >= l.Max:
		return &LimitError{l.Kind, engineName, u.requests(l.Model), l.Max, 0}
	}
	return nil
}

// Alert 是接近上限的提醒。
type Alert struct {
	// true：今日請求數；false：本月字元數
	Daily bool   `json:"daily"`
	Used  uint64 `json:"used"`
	Max   uint64 `json:"max"`
}

// Warning 在用量達上限 80% 以上時回傳提醒，否則回傳 nil。
func Warning(u EngineUsage, l Limit) *Alert {
	used := u.chars()
	if l.Kind == DailyRequests {
		used = u.requests(l.Model)
	}
	if float64(used) < warnRatio*float64(l.Max) {
		return nil
	}
	return &Alert{Daily: l.Kind == DailyRequests, Used: used, Max: l.Max}
}

// fmtNum 千分位格式：1234567 → "1,234,567"
func fmtNum(n uint64) string {
	s := strconv.FormatUint(n, 10)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// ---- 讀寫 ----

// now 可在測試覆寫
var now = time.Now

// recent 是最近送出的請求，用來補上 Google 指標延遲期間的用量。只存在記憶體：
// 重新啟動後最多漏算幾分鐘，下次同步即補回。
var recent = map[string][]event{}

type event struct {
	at              time.Time
	chars, requests uint64
	model           string
}

// recentKeep 需大於 googleusage.Lag 加上查詢耗時
const recentKeep = 15 * time.Minute

func loadAll() map[string]EngineUsage {
	all := map[string]EngineUsage{}
	if _, err := file.Load(&all); err != nil || all == nil {
		return map[string]EngineUsage{}
	}
	return all
}

// Get 取得某引擎目前週期的用量（已處理跨日／跨月歸零）。
func Get(engineID string) EngineUsage {
	mu.Lock()
	defer mu.Unlock()
	u := loadAll()[engineID]
	u.roll(PeriodAt(now()))
	return u
}

// CheckLimit 檢查這次請求是否會超過上限。
func CheckLimit(engineID, engineName string, s settings.Settings, chars uint64) error {
	l, ok := LimitFor(engineID, s)
	if !ok {
		return nil
	}
	return Check(Get(engineID), l, chars, engineName)
}

// Record 記錄一次翻譯消耗的用量，回傳接近上限的提醒（若有）。
// 用量是估算用途，寫入失敗不影響翻譯本身。
func Record(engineID string, s settings.Settings, sent Sent) *Alert {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	t := now()
	u.roll(PeriodAt(t))
	model := u.add(sent)
	keep := recent[engineID][:0]
	for _, e := range recent[engineID] {
		if t.Sub(e.at) < recentKeep {
			keep = append(keep, e)
		}
	}
	recent[engineID] = append(keep, event{t, sent.Chars, sent.Requests, model})
	all[engineID] = u
	_ = file.Save(all)
	if l, ok := LimitFor(engineID, s); ok {
		if w := Warning(u, l); w != nil {
			return w
		}
	}
	if l, ok := u.ModelLimits[model]; ok && model != "" {
		return Warning(u, Limit{Kind: DailyRequests, Max: l.Max, Model: model})
	}
	return nil
}

// LearnLimit 記住額度用完時 Google 回報的每日請求上限。configured 是設定的模型，
// actual 是回報中的模型（可為空）。
func LearnLimit(engineID, configured, actual string, limit uint64) {
	if limit == 0 || configured == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	t := now()
	all := loadAll()
	u := all[engineID]
	u.roll(PeriodAt(t))
	u.learnAlias(configured, actual)
	model := u.resolve(configured)
	u.setLimit(model, ModelLimit{Max: limit, At: t.UnixMilli(), Source: LimitFromError})
	// 額度已用完，代表今天至少用了這麼多（可能來自其他電腦）
	if u.DayModels == nil {
		u.DayModels = map[string]uint64{}
	}
	u.DayModels[model] = max(u.DayModels[model], limit)
	all[engineID] = u
	_ = file.Save(all)
}

func (u *EngineUsage) setLimit(model string, l ModelLimit) {
	if u.ModelLimits == nil {
		u.ModelLimits = map[string]ModelLimit{}
	}
	u.ModelLimits[model] = l
}

// learnAlias 只有「-latest」是會指向其他模型的別名；其餘名稱以設定值為準。
func (u *EngineUsage) learnAlias(configured, actual string) {
	if !strings.HasSuffix(configured, "-latest") || actual == "" {
		return
	}
	if u.ModelAliases == nil {
		u.ModelAliases = map[string]string{}
	}
	u.ModelAliases[configured] = actual
}

// ApplyGoogle 併入 Google 端的實際值：chars 是本月初到 until 為止的字元數，
// until 之後的部分用本機記錄補上。until 與現在不同月時略過。
func ApplyGoogle(engineID string, chars uint64, until time.Time) error {
	mu.Lock()
	defer mu.Unlock()
	t := now()
	p := PeriodAt(t)
	if PeriodAt(until).Month != p.Month {
		return nil
	}
	all := loadAll()
	u := all[engineID]
	u.roll(p)
	for _, e := range recent[engineID] {
		if !e.at.Before(until) {
			chars += e.chars
		}
	}
	u.GoogleMonthChars = chars
	u.SyncedAt = t.UnixMilli()
	all[engineID] = u
	return file.Save(all)
}

// ApplyGoogleRequests 併入 Google 端今日各模型的請求數（今日零時到 until 為止，
// 之後的部分用本機記錄補上）與本月 token 數。until 與現在不同日時略過。
func ApplyGoogleRequests(engineID string, models map[string]uint64, monthTokens uint64, until time.Time) error {
	mu.Lock()
	defer mu.Unlock()
	t := now()
	p := PeriodAt(t)
	if PeriodAt(until).Day != p.Day {
		return nil
	}
	all := loadAll()
	u := all[engineID]
	u.roll(p)
	u.GoogleDayModels = map[string]uint64{}
	for m, n := range models {
		u.GoogleDayModels[m] = n
	}
	for _, e := range recent[engineID] {
		if !e.at.Before(until) && e.model != "" {
			u.GoogleDayModels[e.model] += e.requests
		}
	}
	u.GoogleMonthTokens = monthTokens
	u.DaySyncedAt = t.UnixMilli()
	all[engineID] = u
	return file.Save(all)
}

// ApplyGoogleLimits 併入以服務帳號查到的每日上限；Max 為 0 表示該模型沒有每日上限。
// 比已知數字舊的資料會略過。
func ApplyGoogleLimits(engineID string, limits map[string]ModelLimit) error {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	for m, l := range limits {
		if old, ok := u.ModelLimits[m]; ok && old.At > l.At {
			continue
		}
		if l.Max == 0 {
			delete(u.ModelLimits, m)
			continue
		}
		l.Source = LimitFromGoogle
		u.setLimit(m, l)
	}
	all[engineID] = u
	return file.Save(all)
}

// ClearGoogle 移除同步到的實際值，回到只用本機估算。
func ClearGoogle(engineID string) {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	u.GoogleMonthChars = 0
	u.SyncedAt = 0
	u.GoogleDayModels = nil
	u.DaySyncedAt = 0
	u.GoogleMonthTokens = 0
	for m, l := range u.ModelLimits {
		if l.Source == LimitFromGoogle {
			delete(u.ModelLimits, m)
		}
	}
	all[engineID] = u
	_ = file.Save(all)
}

// AdoptGoogle 把高於 Google 實際值的本機計數降為實際值，之後即以實際值為準。
// 實際值已含最近幾分鐘的本機用量，不會漏算；本期尚未同步過的計數不動。
func AdoptGoogle(engineID string) error {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	u.roll(PeriodAt(now()))
	if u.SyncedAt > 0 {
		u.MonthChars = min(u.MonthChars, u.GoogleMonthChars)
	}
	if u.DaySyncedAt > 0 {
		u.DayRequests = 0
		for m, n := range u.DayModels {
			u.DayModels[m] = min(n, u.GoogleDayModels[m])
			u.DayRequests += u.DayModels[m]
		}
	}
	all[engineID] = u
	return file.Save(all)
}

// Reset 把引擎的本機計數歸零；同步到的 Google 實際值保留。
func Reset(engineID string) {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	u.MonthChars, u.MonthTokens, u.DayRequests, u.DayModels = 0, 0, 0, nil
	all[engineID] = u
	_ = file.Save(all)
}
