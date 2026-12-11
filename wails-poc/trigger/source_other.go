//go:build !windows

package trigger

import "errors"

// NewPlatformSource 在非 Windows 平台尚未實作（POC 只做 Windows；
// 這個檔案讓 go test / go vet 能在 WSL 上跑）。
func NewPlatformSource() (Source, error) {
	return nil, errors.New("clipboard trigger not implemented on this platform")
}
