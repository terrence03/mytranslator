// Package update 查詢 GitHub 最新 release，並在使用者要求時下載、換掉執行檔。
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

// 測試可覆寫
var latestURL = "https://api.github.com/repos/" + repo + "/releases/latest"

type release struct {
	TagName string  `json:"tag_name"`
	HTMLURL string  `json:"html_url"`
	Assets  []asset `json:"assets"`
}

func (r release) version() string { return strings.TrimPrefix(r.TagName, "v") }

func latest(ctx context.Context) (release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mytranslator")
	resp, err := engine.HTTPClient().Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return release{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return release{}, err
	}
	if r.TagName == "" {
		return release{}, fmt.Errorf("release 回應缺少 tag_name")
	}
	if r.HTMLURL == "" {
		r.HTMLURL = "https://github.com/" + repo + "/releases/latest"
	}
	return r, nil
}

// Check 查詢是否有新版。
func Check(ctx context.Context, current string) (Info, error) {
	r, err := latest(ctx)
	if err != nil {
		return Info{}, err
	}
	return Info{
		Current:   current,
		Latest:    r.version(),
		HasUpdate: IsNewer(r.version(), current),
		URL:       r.HTMLURL,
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
