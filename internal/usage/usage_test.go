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
	u.add(10, 5)
	// 跨月：全部歸零
	u.roll(Period{Day: "2026-12-01", Month: "2026-12"})
	if u.MonthChars != 0 || u.MonthTokens != 0 || u.DayRequests != 0 || u.Month != "2026-12" {
		t.Fatalf("got %+v", u)
	}
}

func TestMonthlyCharLimitBlocksRequestThatWouldExceed(t *testing.T) {
	u := EngineUsage{MonthChars: 499_000}
	l := Limit{MonthlyChars, 500_000}
	if err := Check(u, l, 1_000, "X"); err != nil {
		t.Fatal(err)
	}
	err := Check(u, l, 1_001, "X")
	if err == nil || !strings.Contains(err.Error(), "499,000 / 500,000") {
		t.Fatalf("got %v", err)
	}
}

func TestDailyRequestLimitBlocksAtLimit(t *testing.T) {
	l := Limit{DailyRequests, 500}
	if err := Check(EngineUsage{DayRequests: 499}, l, 10_000, "X"); err != nil {
		t.Fatal(err)
	}
	if err := Check(EngineUsage{DayRequests: 500}, l, 1, "X"); err == nil {
		t.Fatal("expected block")
	}
}

func TestWarnsFrom80Percent(t *testing.T) {
	l := Limit{MonthlyChars, 1_000}
	if w := Warning(EngineUsage{MonthChars: 799}, l, "X"); w != "" {
		t.Fatal(w)
	}
	if w := Warning(EngineUsage{MonthChars: 800}, l, "X"); w != "X 本月已用 80%（800 / 1,000 字元）" {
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

func TestRecordGetReset(t *testing.T) {
	dir := t.TempDir()
	origDir, origNow := store.Dir, now
	store.Dir = func() (string, error) { return dir, nil }
	now = func() time.Time { return utc(2026, 12, 10, 12, 0) }
	t.Cleanup(func() { store.Dir, now = origDir, origNow })

	s := settings.Default()
	s.GeminiDailyRequestLimit = 2
	if w := Record("gemini", "Gemini AI", s, 10, 7); w != "" {
		t.Fatalf("unexpected warning %q", w)
	}
	if w := Record("gemini", "Gemini AI", s, 5, 3); !strings.Contains(w, "100%") {
		t.Fatalf("want warning, got %q", w)
	}
	u := Get("gemini")
	if u.MonthChars != 15 || u.MonthTokens != 10 || u.DayRequests != 2 || u.Day != "2026-12-10" {
		t.Fatalf("got %+v", u)
	}
	if err := CheckLimit("gemini", "Gemini AI", s, 1); err == nil {
		t.Fatal("expected daily limit block")
	}
	Reset("gemini")
	if u := Get("gemini"); u.DayRequests != 0 {
		t.Fatalf("got %+v", u)
	}
}
