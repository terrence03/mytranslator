//go:build windows

package secret

import (
	"errors"

	"github.com/danieljoos/wincred"
)

// Get 讀取引擎的 API key；不存在或為空回傳 ""。
func Get(engineID string) string {
	cred, err := wincred.GetGenericCredential(target(engineID))
	if err != nil {
		return ""
	}
	return decodeSecret(cred.CredentialBlob)
}

// Set 儲存 API key；key 為空時刪除。
func Set(engineID, key string) error {
	if key == "" {
		cred, err := wincred.GetGenericCredential(target(engineID))
		if errors.Is(err, wincred.ErrElementNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return cred.Delete()
	}
	cred := wincred.NewGenericCredential(target(engineID))
	cred.UserName = engineID
	cred.CredentialBlob = encodeSecret(key)
	cred.Persist = wincred.PersistEnterprise // 與 keyring crate 相同
	return cred.Write()
}
