//go:build !windows

package legacy

import "errors"

func APIKey(engineID string) (string, error) {
	return "", errors.New("keyring not implemented on this platform")
}
