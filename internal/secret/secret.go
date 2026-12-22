// Package secret 把 API key 存在作業系統憑證庫（Windows 憑證管理員），不落明文。
//
// 格式與 Tauri 版使用的 Rust keyring crate v3 相同：target name 為
// "{engineID}.com.chienhua.mytranslator"，密碼以 UTF-16LE 儲存。
// 從 Tauri 版升級時已存的 key 可直接沿用，反之亦然。
package secret

import (
	"unicode/utf16"

	"mytranslator/internal/store"
)

func target(engineID string) string { return engineID + "." + store.AppID }

// encodeUTF16 把字串轉成 UTF-16LE 位元組（keyring crate 的格式）。
func encodeUTF16(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

// maxBlob 是 Windows 憑證管理員單筆內容的上限（CRED_MAX_CREDENTIAL_BLOB_SIZE）。
const maxBlob = 5 * 512

// encodeSecret 預設用 keyring crate 的 UTF-16LE；放不下的內容（服務帳號金鑰，
// Tauri 版沒有）改存 UTF-8。
func encodeSecret(s string) []byte {
	if b := encodeUTF16(s); len(b) <= maxBlob {
		return b
	}
	return []byte(s)
}

// decodeSecret 解讀憑證內容：keyring crate 存 UTF-16LE；其他工具可能存 UTF-8。
// 長度為偶數且能還原成合法 UTF-16 的視為 UTF-16LE。
func decodeSecret(b []byte) string {
	if len(b) >= 2 && len(b)%2 == 0 {
		u := make([]uint16, len(b)/2)
		ascii := true
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			if b[2*i+1] != 0 {
				ascii = false
			}
		}
		// API key 都是 ASCII：高位元組全為 0 才判定為 UTF-16，避免誤判 UTF-8
		if ascii {
			return string(utf16.Decode(u))
		}
	}
	return string(b)
}
