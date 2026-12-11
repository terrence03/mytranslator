// Package update 查詢 GitHub 最新 release，只回報是否有新版與下載頁連結，
// 不做自動下載安裝。
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"mytranslator/internal/engine"
)

const repo = "terrence03/mytranslator"

type Info struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	HasUpdate bool   `json:"hasUpdate"`
	URL       string `json:"url"`
}

func Check(ctx context.Context, current string) (Info, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Info{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mytranslator")
	resp, err := engine.HTTPClient().Do(req)
	if err != nil {
		return Info{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Info{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Info{}, err
	}
	if body.TagName == "" {
		return Info{}, fmt.Errorf("release 回應缺少 tag_name")
	}
	if body.HTMLURL == "" {
		body.HTMLURL = url
	}
	latest := strings.TrimPrefix(body.TagName, "v")
	return Info{
		Current:   current,
		Latest:    latest,
		HasUpdate: IsNewer(latest, current),
		URL:       body.HTMLURL,
	}, nil
}

// IsNewer 逐段比較 "1.2.3" 形式的版本號，段數不同時缺的段視為 0。
func IsNewer(a, b string) bool {
	parse := func(s string) []uint64 {
		var out []uint64
		for _, p := range strings.Split(s, ".") {
			n, _ := strconv.ParseUint(p, 10, 64)
			out = append(out, n)
		}
		return out
	}
	x, y := parse(a), parse(b)
	for i := 0; i < max(len(x), len(y)); i++ {
		var xi, yi uint64
		if i < len(x) {
			xi = x[i]
		}
		if i < len(y) {
			yi = y[i]
		}
		if xi != yi {
			return xi > yi
		}
	}
	return false
}
