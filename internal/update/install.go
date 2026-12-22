package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"mytranslator/internal/engine"
)

const (
	// 下載中與被換下的執行檔，放在執行檔旁邊才能直接改名
	newSuffix = ".new"
	oldSuffix = ".old"

	downloadTimeout = 15 * time.Minute
	// maxSize 遠大於實際的執行檔，只用來擋下異常的回應
	maxSize = 200 << 20
)

// 測試可覆寫
var downloadPrefix = "https://github.com/" + repo + "/releases/download/"

type asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"` // "sha256:<hex>"，由 GitHub 計算
	URL    string `json:"browser_download_url"`
}

// exeAsset 找出可直接替換執行檔的檔案。安裝版與免安裝版的執行檔相同。
func (r release) exeAsset() (asset, error) {
	want := "MyTranslator-" + r.version() + "-portable.exe"
	for _, a := range r.Assets {
		if a.Name != want {
			continue
		}
		if !strings.HasPrefix(a.URL, downloadPrefix) || !strings.HasPrefix(a.Digest, "sha256:") ||
			a.Size <= 0 || a.Size > maxSize {
			break
		}
		return a, nil
	}
	return asset{}, errors.New("這個版本沒有可自動安裝的檔案，請改為手動下載")
}

// Install 下載最新版、驗證後換掉執行檔 exe，回傳新版本號。執行中的程式不受影響，
// 重新啟動後才是新版。progress 收到 0–100 的下載進度。失敗時 exe 維持原樣。
func Install(ctx context.Context, current, exe string, progress func(percent int)) (string, error) {
	r, err := latest(ctx)
	if err != nil {
		return "", err
	}
	if !IsNewer(r.version(), current) {
		return "", errors.New("已是最新版本")
	}
	a, err := r.exeAsset()
	if err != nil {
		return "", err
	}
	tmp := exe + newSuffix
	if err := download(ctx, a, tmp, progress); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := replace(exe, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("無法替換程式檔案：%w", err)
	}
	return r.version(), nil
}

func download(ctx context.Context, a asset, dst string, progress func(int)) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mytranslator")
	// 共用連線設定，但不受翻譯請求的 20 秒總時限限制
	client := &http.Client{Transport: engine.HTTPClient().Transport}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下載失敗：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下載失敗：HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("無法寫入程式所在的資料夾：%w", err)
	}
	sum := sha256.New()
	p := &progressWriter{total: a.Size, last: -1, report: progress}
	n, err := io.Copy(io.MultiWriter(f, sum, p), io.LimitReader(resp.Body, a.Size+1))
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("下載失敗：%w", err)
	}
	if n != a.Size || !strings.EqualFold("sha256:"+hex.EncodeToString(sum.Sum(nil)), a.Digest) {
		return errors.New("下載的檔案不完整或與 GitHub 提供的 SHA-256 不符，沒有安裝")
	}
	return nil
}

type progressWriter struct {
	done, total int64
	last        int
	report      func(int)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if percent := int(min(p.done*100/p.total, 100)); percent != p.last {
		p.last = percent
		p.report(percent)
	}
	return len(b), nil
}

// replace 以 next 換掉 exe，原本的留作 exe.old。Windows 不能覆寫執行中的程式，
// 但可以改名。
func replace(exe, next string) error {
	old := exe + oldSuffix
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}

// Rollback 還原 Install 換下的執行檔，用於新版無法啟動時。
func Rollback(exe string) error {
	if err := os.Rename(exe, exe+newSuffix); err != nil {
		return err
	}
	if err := os.Rename(exe+oldSuffix, exe); err != nil {
		return errors.Join(err, os.Rename(exe+newSuffix, exe))
	}
	_ = os.Remove(exe + newSuffix)
	return nil
}

// Cleanup 刪除更新留下的檔案，在啟動時呼叫。
func Cleanup(exe string) {
	_ = os.Remove(exe + oldSuffix)
	_ = os.Remove(exe + newSuffix)
}
