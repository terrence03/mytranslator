package usage

import (
	"strings"
	"testing"
	"time"

	"mytranslator/internal/settings"
	"mytranslator/internal/store"
)

func utc(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.UTC)
}

func TestPacificPeriodUsesPSTInWinter(t *testing.T) {
	// 2026-12-01 07:59 UTC = 2026-11-30 23:59 PST
	p := PeriodAt(utc(2026, 12, 1, 7, 59))
	if p.Day != "2026-11-30" || p.Month != "2026-11" {
		t.Fatalf("got %+v", p)
	}
	p = PeriodAt(utc(2026, 12, 1, 8, 0))
	if p.Day != "2026-12-01" || p.Month != "2026-12" {
		t.Fatalf("got %+v", p)
	}
}

func TestPacificPeriodUsesPDTInSummer(t *testing.T) {
	// 2026-07-01 06:59 UTC = 2026-06-30 23:59 PDT
	if d := PeriodAt(utc(2026, 7, 1, 6, 59)).Day; d != "2026-06-30" {
		t.Fatal(d)
	}
	if d := PeriodAt(utc(2026, 7, 1, 7, 0)).Day; d != "2026-07-01" {
		t.Fatal(d)
	}
}

func TestDSTBoundaries2026(t *testing.T) {
	// 2026 夏令時間：3/8 10:00 UTC 起，11/1 09:00 UTC 止
	cases := []struct {
		at   time.Time
		want int
	}{
		{utc(2026, 3, 8, 9, 59), -8},
		{utc(2026, 3, 8, 10, 0), -7},
		{utc(2026, 11, 1, 8, 59), -7},
		{utc(2026, 11, 1, 9, 0), -8},
	}
	for _, c := range cases {
		if got := pacificOffsetHours(c.at); got != c.want {
			t.Errorf("%v: got %d want %d", c.at, got, c.want)
		}
	}
}

func TestRollResetsCountersOnNewPeriod(t *testing.T) {
	u := EngineUsage{Month: "2026-11", MonthChars: 100, MonthTokens: 50, Day: "2026-11-30", DayRequests: 7}
	// 同月不同日：只歸零每日請求
	u.roll(Period{Day: "2026-11-29", Month: "2026-11"})
	if u.MonthChars != 100 || u.MonthTokens != 50 || u.DayRequests != 0 {
		t.Fatalf("got %+v", u)
	}
	u.add(Sent{Chars: 10, Tokens: 5, Requests: 1})
	// 跨月：全部歸零
	u.roll(Period{Day: "2026-12-01", Month: "2026-12"})
	if u.MonthChars != 0 || u.MonthTokens != 0 || u.DayRequests != 0 || u.Month != "2026-12" {
		t.Fatalf("got %+v", u)
	}
}

func TestMonthlyCharLimitBlocksRequestThatWouldExceed(t *testing.T) {
	u := EngineUsage{MonthChars: 499_000}
	l := Limit{Kind: MonthlyChars, Max: 500_000}
	if err := Check(u, l, 1_000, "X"); err != nil {
		t.Fatal(err)
	}
	err := Check(u, l, 1_001, "X")
	if err == nil || !strings.Contains(err.Error(), "499,000 / 500,000") {
		t.Fatalf("got %v", err)
	}
}

func TestDailyRequestLimitBlocksAtLimit(t *testing.T) {
	l := Limit{Kind: DailyRequests, Max: 500}
	if err := Check(EngineUsage{DayRequests: 499}, l, 10_000, "X"); err != nil {
		t.Fatal(err)
	}
	if err := Check(EngineUsage{DayRequests: 500}, l, 1, "X"); err == nil {
		t.Fatal("expected block")
	}
}

func TestWarnsFrom80Percent(t *testing.T) {
	l := Limit{Kind: MonthlyChars, Max: 1_000}
	if w := Warning(EngineUsage{MonthChars: 799}, l); w != nil {
		t.Fatal(w)
	}
	if w := Warning(EngineUsage{MonthChars: 800}, l); w == nil || *w != (Alert{Used: 800, Max: 1_000}) {
		t.Fatal(w)
	}
}

func TestZeroLimitMeansUnlimited(t *testing.T) {
	s := settings.Default()
	s.GoogleCloudMonthlyCharLimit = 0
	s.GeminiDailyRequestLimit = 0
	for _, id := range []string{"google-cloud", "gemini"} {
		if _, ok := LimitFor(id, s); ok {
			t.Errorf("%s should be unlimited", id)
		}
	}
	if _, ok := LimitFor("unknown", settings.Default()); ok {
		t.Error("unknown engine should be unlimited")
	}
}

func TestFormatsThousands(t *testing.T) {
	for n, want := range map[uint64]string{0: "0", 999: "999", 1_000: "1,000", 1_234_567: "1,234,567"} {
		if got := fmtNum(n); got != want {
			t.Errorf("%d: got %s", n, got)
		}
	}
}

// setup 把資料目錄與時鐘換成測試用，回傳可調整的目前時間。
func setup(t *testing.T, at time.Time) *time.Time {
	t.Helper()
	dir := t.TempDir()
	origDir, origNow := store.Dir, now
	store.Dir = func() (string, error) { return dir, nil }
	now = func() time.Time { return at }
	recent = map[string][]event{}
	t.Cleanup(func() { store.Dir, now = origDir, origNow })
	return &at
}

// record 記錄用量並把提醒寫成「已用 / 上限」；沒有提醒時為空字串。
func record(engineID string, s settings.Settings, sent Sent) string {
	if a := Record(engineID, s, sent); a != nil {
		return fmtNum(a.Used) + " / " + fmtNum(a.Max)
	}
	return ""
}

func TestRecordGetReset(t *testing.T) {
	setup(t, utc(2026, 12, 10, 12, 0))

	s := settings.Default()
	s.GeminiDailyRequestLimit = 2
	if w := record("gemini", s, Sent{Chars: 10, Tokens: 7, Requests: 1, Model: s.GeminiModel}); w != "" {
		t.Fatalf("unexpected warning %q", w)
	}
	if w := record("gemini", s, Sent{Chars: 5, Tokens: 3, Requests: 1, Model: s.GeminiModel}); w != "2 / 2" {
		t.Fatalf("want warning, got %q", w)
	}
	u := Get("gemini")
	if u.MonthChars != 15 || u.MonthTokens != 10 || u.DayRequests != 2 || u.Day != "2026-12-10" {
		t.Fatalf("got %+v", u)
	}
	if err := CheckLimit("gemini", "Gemini API", s, 1); err == nil {
		t.Fatal("expected daily limit block")
	}
	Reset("gemini")
	if u := Get("gemini"); u.DayRequests != 0 {
		t.Fatalf("got %+v", u)
	}
}

func TestMonthStart(t *testing.T) {
	cases := []struct{ now, want time.Time }{
		{utc(2026, 12, 22, 9, 0), utc(2026, 12, 1, 8, 0)},
		{utc(2026, 12, 1, 7, 59), utc(2026, 11, 1, 7, 0)}, // 太平洋時間仍是 11 月，且 11/1 零時是 PDT
		{utc(2026, 3, 20, 0, 0), utc(2026, 3, 1, 8, 0)},   // 月中才進入夏令時間
		{utc(2026, 7, 4, 0, 0), utc(2026, 7, 1, 7, 0)},
	}
	for _, c := range cases {
		if got := MonthStart(c.now); !got.Equal(c.want) {
			t.Errorf("%v: got %v want %v", c.now, got, c.want)
		}
	}
}

func TestApplyGoogleAddsOnlyUncoveredLocalUsage(t *testing.T) {
	const id = "google-cloud"
	at := setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	s.GoogleCloudMonthlyCharLimit = 40_000
	Record(id, s, Sent{Chars: 100, Tokens: 0, Requests: 1}) // 12:00，Google 已涵蓋
	*at = utc(2026, 12, 10, 12, 8)
	Record(id, s, Sent{Chars: 20, Tokens: 0, Requests: 1}) // 12:08，尚未涵蓋
	*at = utc(2026, 12, 10, 12, 10)
	if err := ApplyGoogle(id, 37_377, utc(2026, 12, 10, 12, 5)); err != nil {
		t.Fatal(err)
	}
	if u := Get(id); u.GoogleMonthChars != 37_397 || u.MonthChars != 120 || u.SyncedAt == 0 {
		t.Fatalf("got %+v", u)
	}
	// 同步後的翻譯同時累加兩個計數，上限依實際值判斷
	if w := record(id, s, Sent{Chars: 3, Tokens: 0, Requests: 1}); !strings.Contains(w, "37,400 / 40,000") {
		t.Fatalf("got %q", w)
	}
	if err := CheckLimit(id, "X", s, 2_601); err == nil {
		t.Fatal("limit should use Google usage")
	}
	// 歸零只影響本機計數
	Reset(id)
	if u := Get(id); u.MonthChars != 0 || u.GoogleMonthChars != 37_400 {
		t.Fatalf("got %+v", u)
	}
	// 跨月後回到本機估算
	*at = utc(2027, 1, 2, 0, 0)
	if u := Get(id); u.GoogleMonthChars != 0 || u.SyncedAt != 0 {
		t.Fatalf("got %+v", u)
	}
}

func TestLimitUsesLargerCountWhenGoogleReportsLess(t *testing.T) {
	const id = "google-cloud"
	setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	s.GoogleCloudMonthlyCharLimit = 1_000
	Record(id, s, Sent{Chars: 990, Tokens: 0, Requests: 1})
	if err := ApplyGoogle(id, 0, utc(2026, 12, 10, 12, 0).Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := CheckLimit(id, "X", s, 11); err == nil {
		t.Fatal("wrong-project account must not disable the limit")
	}
	ClearGoogle(id)
	if u := Get(id); u.SyncedAt != 0 || u.MonthChars != 990 {
		t.Fatalf("got %+v", u)
	}
}

func TestApplyGoogleSkipsPreviousMonth(t *testing.T) {
	setup(t, utc(2026, 12, 1, 8, 2))
	if err := ApplyGoogle("google-cloud", 499_999, utc(2026, 12, 1, 7, 57)); err != nil {
		t.Fatal(err)
	}
	if u := Get("google-cloud"); u.GoogleMonthChars != 0 {
		t.Fatalf("got %+v", u)
	}
}

func TestGeminiLimitIsPerModel(t *testing.T) {
	setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	s.GeminiDailyRequestLimit = 2
	s.GeminiModel = "model-a"
	Record("gemini", s, Sent{Requests: 2, Model: "model-a"})
	if err := CheckLimit("gemini", "G", s, 1); err == nil {
		t.Fatal("model-a should be blocked")
	}
	s.GeminiModel = "model-b"
	if err := CheckLimit("gemini", "G", s, 1); err != nil {
		t.Fatalf("model-b has its own quota: %v", err)
	}
}

func TestApplyGoogleRequests(t *testing.T) {
	at := setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	s.GeminiDailyRequestLimit = 100
	s.GeminiModel = "flash-latest"
	send := Sent{Requests: 1, Model: "flash-latest", ResolvedModel: "flash-9"}
	Record("gemini", s, send) // Google 已涵蓋
	*at = utc(2026, 12, 10, 12, 8)
	Record("gemini", s, send) // 尚未涵蓋
	*at = utc(2026, 12, 10, 12, 10)
	if err := ApplyGoogleRequests("gemini", map[string]uint64{"flash-9": 78, "other": 5}, 999, utc(2026, 12, 10, 12, 5)); err != nil {
		t.Fatal(err)
	}
	// 別名對應到 Google 端的實際模型，同步後繼續累加
	if w := record("gemini", s, send); !strings.Contains(w, "80 / 100") {
		t.Fatalf("got %q", w)
	}
	u := Get("gemini")
	if u.GoogleDayModels["other"] != 5 || u.GoogleMonthTokens != 999 || u.DayModels["flash-9"] != 3 {
		t.Fatalf("got %+v", u)
	}
	*at = utc(2026, 12, 11, 12, 0)
	if u := Get("gemini"); u.GoogleDayModels != nil || u.DaySyncedAt != 0 || u.GoogleMonthTokens != 999 {
		t.Fatalf("got %+v", u)
	}
}

func TestDayStart(t *testing.T) {
	cases := []struct{ now, want time.Time }{
		{utc(2026, 12, 22, 7, 59), utc(2026, 12, 21, 8, 0)},
		{utc(2026, 12, 22, 8, 0), utc(2026, 12, 22, 8, 0)},
		{utc(2026, 3, 8, 20, 0), utc(2026, 3, 8, 8, 0)},   // 當日 2 點進入夏令時間
		{utc(2026, 11, 1, 20, 0), utc(2026, 11, 1, 7, 0)}, // 當日 2 點結束夏令時間
	}
	for _, c := range cases {
		if got := DayStart(c.now); !got.Equal(c.want) {
			t.Errorf("%v: got %v want %v", c.now, got, c.want)
		}
	}
}

func TestLearnedLimitWarnsButNeverBlocks(t *testing.T) {
	setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default() // 沒有自訂上限
	s.GeminiModel = "flash-latest"
	one := Sent{Requests: 1, Model: "flash-latest", ResolvedModel: "flash-9"}
	Record("gemini", s, one)
	LearnLimit("gemini", "flash-latest", "flash-9", 20)
	u := Get("gemini")
	if l := u.ModelLimits["flash-9"]; l.Max != 20 || l.Source != LimitFromError || l.At == 0 {
		t.Fatalf("got %+v", u)
	}
	if u.DayModels["flash-9"] != 20 { // 其他電腦用掉的也算在內
		t.Fatalf("got %+v", u.DayModels)
	}
	if err := CheckLimit("gemini", "G", s, 1); err != nil {
		t.Fatalf("learned limits must not block: %v", err)
	}
	// 失敗的請求不能證明額度已調高
	Record("gemini", s, Sent{Requests: 1, Model: "flash-latest", Failed: true})
	if _, ok := Get("gemini").ModelLimits["flash-9"]; !ok {
		t.Fatal("limit should be kept")
	}
	if w := record("gemini", s, one); w != "" {
		t.Fatalf("stale limit should not warn: %q", w)
	}
	if _, ok := Get("gemini").ModelLimits["flash-9"]; ok {
		t.Fatal("stale limit should be dropped after a success beyond it")
	}
}

func TestLearnedLimitSurvivesNextDayAndWarns(t *testing.T) {
	at := setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	s.GeminiModel = "m"
	LearnLimit("gemini", "m", "", 5)
	*at = utc(2026, 12, 11, 12, 0)
	if w := record("gemini", s, Sent{Requests: 3, Model: "m"}); w != "" {
		t.Fatalf("got %q", w)
	}
	if w := record("gemini", s, Sent{Requests: 1, Model: "m"}); !strings.Contains(w, "4 / 5") {
		t.Fatalf("got %q", w)
	}
}

func TestApplyGoogleLimitsKeepsNewest(t *testing.T) {
	setup(t, utc(2026, 12, 10, 12, 0))
	LearnLimit("gemini", "a", "", 20)
	LearnLimit("gemini", "b", "", 20)
	LearnLimit("gemini", "c", "", 20)
	at := utc(2026, 12, 10, 12, 0).UnixMilli()
	if err := ApplyGoogleLimits("gemini", map[string]ModelLimit{
		"a": {Max: 500, At: at + 1}, // 較新
		"b": {Max: 500, At: at - 1}, // 較舊
		"c": {Max: 0, At: at + 1},   // 已改為沒有每日上限
	}); err != nil {
		t.Fatal(err)
	}
	l := Get("gemini").ModelLimits
	if l["a"].Max != 500 || l["a"].Source != LimitFromGoogle || l["b"].Max != 20 || len(l) != 2 {
		t.Fatalf("got %+v", l)
	}
	ClearGoogle("gemini")
	if l := Get("gemini").ModelLimits; len(l) != 1 || l["b"].Max != 20 {
		t.Fatalf("got %+v", l)
	}
}

func TestAdoptGoogleLowersLocalCounts(t *testing.T) {
	const id = "google-cloud"
	at := setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	Record(id, s, Sent{Chars: 900, Requests: 1})
	// 尚未同步過，不能清掉本機計數
	if err := AdoptGoogle(id); err != nil {
		t.Fatal(err)
	}
	if u := Get(id); u.MonthChars != 900 {
		t.Fatalf("got %+v", u)
	}
	*at = utc(2026, 12, 10, 12, 8)
	Record(id, s, Sent{Chars: 20, Requests: 1}) // Google 尚未涵蓋
	*at = utc(2026, 12, 10, 12, 10)
	if err := ApplyGoogle(id, 100, utc(2026, 12, 10, 12, 5)); err != nil {
		t.Fatal(err)
	}
	if err := AdoptGoogle(id); err != nil {
		t.Fatal(err)
	}
	if u := Get(id); u.MonthChars != 120 || u.chars() != 120 {
		t.Fatalf("got %+v", u)
	}
	// Google 較大時本機計數不變，移除服務帳號後仍是本機估算
	if err := ApplyGoogle(id, 5_000, utc(2026, 12, 10, 12, 9)); err != nil {
		t.Fatal(err)
	}
	if err := AdoptGoogle(id); err != nil {
		t.Fatal(err)
	}
	if u := Get(id); u.MonthChars != 120 || u.chars() != 5_000 {
		t.Fatalf("got %+v", u)
	}
}

func TestAdoptGooglePerModel(t *testing.T) {
	setup(t, utc(2026, 12, 10, 12, 0))
	s := settings.Default()
	Record("gemini", s, Sent{Requests: 9, Model: "a"})
	Record("gemini", s, Sent{Requests: 2, Model: "b"})
	if err := ApplyGoogleRequests("gemini", map[string]uint64{"a": 4, "b": 7}, 0, utc(2026, 12, 10, 12, 1)); err != nil {
		t.Fatal(err)
	}
	if err := AdoptGoogle("gemini"); err != nil {
		t.Fatal(err)
	}
	u := Get("gemini")
	if u.requests("a") != 4 || u.requests("b") != 7 || u.DayModels["b"] != 2 || u.DayRequests != 6 {
		t.Fatalf("got %+v", u)
	}
}
