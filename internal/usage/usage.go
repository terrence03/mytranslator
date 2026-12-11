// Package usage 是本機用量記錄與上限檢查。
//
// Google 的實際用量只能透過 Cloud Monitoring / Billing API（需 OAuth）查詢，
// 所以在 app 端自行累計作為估算：只涵蓋本機、本 app 送出的請求。
// 週期與 Google 一致，以太平洋時間切日、切月。
package usage

import (
	"fmt"
	"strconv"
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
}

// roll 跨月／跨日時把對應的計數歸零。
func (u *EngineUsage) roll(p Period) {
	if u.Month != p.Month {
		u.Month = p.Month
		u.MonthChars = 0
		u.MonthTokens = 0
	}
	if u.Day != p.Day {
		u.Day = p.Day
		u.DayRequests = 0
	}
}

func (u *EngineUsage) add(chars, tokens uint64) {
	u.MonthChars += chars
	u.MonthTokens += tokens
	u.DayRequests++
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
	// DailyRequests：Gemini 免費層以每日請求數（RPD）限流
	DailyRequests
)

type Limit struct {
	Kind LimitKind
	Max  uint64
}

// LimitFor 回傳引擎的上限；0 或未知引擎表示不限制。
func LimitFor(engineID string, s settings.Settings) (Limit, bool) {
	var l Limit
	switch engineID {
	case "google-cloud":
		l = Limit{MonthlyChars, s.GoogleCloudMonthlyCharLimit}
	case "gemini":
		l = Limit{DailyRequests, s.GeminiDailyRequestLimit}
	default:
		return Limit{}, false
	}
	return l, l.Max > 0
}

// Check 在送出前檢查：這次請求會讓用量超過上限就擋下。
func Check(u EngineUsage, l Limit, chars uint64, engineName string) error {
	switch {
	case l.Kind == MonthlyChars && u.MonthChars+chars > l.Max:
		return fmt.Errorf("%s 已達本月用量上限（已用 %s / %s 字元，本次需 %s 字元）。"+
			"可到設定頁調整上限，或切換其他引擎。",
			engineName, fmtNum(u.MonthChars), fmtNum(l.Max), fmtNum(chars))
	case l.Kind == DailyRequests && u.DayRequests >= l.Max:
		return fmt.Errorf("%s 已達今日請求上限（%s / %s 次）。"+
			"可到設定頁調整上限，或切換其他引擎。",
			engineName, fmtNum(u.DayRequests), fmtNum(l.Max))
	}
	return nil
}

// Warning 在用量達上限 80% 以上時回傳提醒文字，否則回傳空字串。
func Warning(u EngineUsage, l Limit, engineName string) string {
	used, unit, period := u.MonthChars, "字元", "本月"
	if l.Kind == DailyRequests {
		used, unit, period = u.DayRequests, "次", "今日"
	}
	ratio := float64(used) / float64(l.Max)
	if ratio < warnRatio {
		return ""
	}
	pct := ratio * 100
	if pct > 100 {
		pct = 100
	}
	return fmt.Sprintf("%s %s已用 %.0f%%（%s / %s %s）",
		engineName, period, pct, fmtNum(used), fmtNum(l.Max), unit)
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

// Record 記錄一次成功的請求，回傳接近上限的提醒（若有）。
// 用量是估算用途，寫入失敗不影響翻譯本身。
func Record(engineID, engineName string, s settings.Settings, chars, tokens uint64) string {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	u := all[engineID]
	u.roll(PeriodAt(now()))
	u.add(chars, tokens)
	all[engineID] = u
	_ = file.Save(all)
	if l, ok := LimitFor(engineID, s); ok {
		return Warning(u, l, engineName)
	}
	return ""
}

// Reset 把引擎的本機計數歸零。
func Reset(engineID string) {
	mu.Lock()
	defer mu.Unlock()
	all := loadAll()
	delete(all, engineID)
	_ = file.Save(all)
}
