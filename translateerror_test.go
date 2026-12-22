package main

import (
	"encoding/json"
	"errors"
	"testing"

	"mytranslator/internal/engine"
	"mytranslator/internal/usage"
)

func TestTranslateErrorKinds(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{engine.ErrMissingAPIKey, `{"kind":"missingKey","used":0,"max":0,"need":0,"model":""}`},
		{engine.ErrRateLimited, `{"kind":"rateLimited","used":0,"max":0,"need":0,"model":""}`},
		{&engine.KeyError{Status: 401}, `{"kind":"invalidKey","used":0,"max":0,"need":0,"model":""}`},
		{&engine.NetworkError{Err: errors.New("x")}, `{"kind":"network","used":0,"max":0,"need":0,"model":""}`},
		{&engine.QuotaError{Model: "m", DailyRequests: 20}, `{"kind":"quota","used":0,"max":20,"need":0,"model":"m"}`},
		{&engine.QuotaError{Model: "m", Unavailable: true}, `{"kind":"modelUnavailable","used":0,"max":0,"need":0,"model":"m"}`},
		{&usage.LimitError{Kind: usage.MonthlyChars, Used: 9, Max: 10, Need: 2}, `{"kind":"monthlyLimit","used":9,"max":10,"need":2,"model":""}`},
		{&usage.LimitError{Kind: usage.DailyRequests, Used: 10, Max: 10}, `{"kind":"dailyLimit","used":10,"max":10,"need":0,"model":""}`},
		{&TooLongError{Len: 5001}, `{"kind":"tooLong","used":5001,"max":5000,"need":0,"model":""}`},
		{errors.New("x"), `{"kind":"other","used":0,"max":0,"need":0,"model":""}`},
	}
	for _, c := range cases {
		err := translateError(c.err)
		// 與 Wails 預設的錯誤序列化方式相同
		got, _ := json.Marshal(&err)
		if string(got) != c.want {
			t.Errorf("%v: got %s", c.err, got)
		}
		if err.Error() != c.err.Error() {
			t.Errorf("message changed: %q", err.Error())
		}
	}
}
