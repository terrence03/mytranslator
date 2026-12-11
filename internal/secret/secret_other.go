//go:build !windows

package secret

import "sync"

// 非 Windows 平台（只用於在 WSL/CI 跑測試）：存在記憶體。
var (
	mu  sync.Mutex
	mem = map[string]string{}
)

func Get(engineID string) string {
	mu.Lock()
	defer mu.Unlock()
	return mem[target(engineID)]
}

func Set(engineID, key string) error {
	mu.Lock()
	defer mu.Unlock()
	if key == "" {
		delete(mem, target(engineID))
	} else {
		mem[target(engineID)] = key
	}
	return nil
}
