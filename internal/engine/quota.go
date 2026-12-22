package engine

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// QuotaError 是 Gemini 回報「每日」額度用完的錯誤（每分鐘的限流用 ErrRateLimited）。
type QuotaError struct {
	// 額度所屬的模型；使用別名時是實際模型。可能為空
	Model string
	// 每日請求數上限；0 表示未知（例如用完的是每日 token 額度）
	DailyRequests uint64
	// Google 回報上限為 0：目前方案不能使用這個模型
	Unavailable bool
}

func (e *QuotaError) Error() string {
	if e.Unavailable {
		return "此模型在目前的方案沒有可用額度（Google 回報上限為 0），請到設定頁改用其他模型"
	}
	limit := ""
	if e.DailyRequests > 0 {
		limit = fmt.Sprintf("（此模型每日 %d 次）", e.DailyRequests)
	}
	return "Gemini 今日額度已用完" + limit + "，太平洋時間零時重置。可改用其他模型或翻譯引擎"
}

// parseQuotaError 從 429 回應讀出每日額度資訊；不是每日額度或沒有附資訊時回傳 nil。
//
//	{"error":{"details":[{"@type":"…QuotaFailure","violations":[{
//	  "quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier",
//	  "quotaDimensions":{"model":"…"},"quotaValue":"20"}]}]}}
func parseQuotaError(raw []byte) *QuotaError {
	var body struct {
		Error struct {
			Details []struct {
				Violations []struct {
					QuotaID         string `json:"quotaId"`
					QuotaValue      string `json:"quotaValue"`
					QuotaDimensions struct {
						Model string `json:"model"`
					} `json:"quotaDimensions"`
				} `json:"violations"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return nil
	}
	var found *QuotaError
	for _, d := range body.Error.Details {
		for _, v := range d.Violations {
			if !strings.Contains(v.QuotaID, "PerDay") {
				continue
			}
			if found == nil {
				found = &QuotaError{Model: v.QuotaDimensions.Model}
			}
			if !strings.Contains(v.QuotaID, "Requests") {
				continue
			}
			n, err := strconv.ParseUint(v.QuotaValue, 10, 64)
			if err != nil {
				continue
			}
			found.Model, found.DailyRequests, found.Unavailable = v.QuotaDimensions.Model, n, n == 0
		}
	}
	return found
}
