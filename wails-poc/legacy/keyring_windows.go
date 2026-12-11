//go:build windows

package legacy

import "github.com/danieljoos/wincred"

// APIKey 讀 Tauri 版（Rust keyring crate v3）存在 Windows 憑證管理員的 key。
// keyring crate 的預設 target name 是 "{user}.{service}"。
func APIKey(engineID string) (string, error) {
	cred, err := wincred.GetGenericCredential(engineID + "." + KeyringService)
	if err != nil {
		return "", err
	}
	return decodeSecret(cred.CredentialBlob), nil
}
