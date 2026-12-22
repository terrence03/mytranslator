package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"mytranslator/internal/platform"
)

const roleEnv = "MYTRANSLATOR_UPDATE_TEST"

// 其他平台只有空的 waitProcess
const canWait = runtime.GOOS == "windows"

// TestMain 讓測試執行檔也能扮演更新前後的程式，見 TestReplaceRunningExe。
func TestMain(m *testing.M) {
	if os.Getenv(roleEnv) == "" {
		os.Exit(m.Run())
	}
	if err := actAsApp(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func actAsApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if len(os.Args) == 1 { // 舊版：換掉自己，啟動新版後結束
		if err := replace(exe, exe+newSuffix); err != nil {
			return err
		}
		if err := platform.Relaunch(exe); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond) // 新版應該等到這裡結束
		return os.WriteFile(exe+".exited", nil, 0o644)
	}
	platform.WaitForPrevious(os.Args[1:])
	_, err = os.Stat(exe + ".exited")
	Cleanup(exe)
	return os.WriteFile(exe+".done", fmt.Appendf(nil, "waited=%v", err == nil), 0o644)
}

// 執行中的程式換掉自己並重新啟動。Windows 對執行中的檔案有限制，
// 所以 CI 也在 Windows 上跑這個測試。
func TestReplaceRunningExe(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "App.exe")
	for _, p := range []string{exe, exe + newSuffix} {
		if err := os.WriteFile(p, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), roleEnv+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	var done []byte
	for range 100 {
		if done, _ = os.ReadFile(exe + ".done"); len(done) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(done) == 0 {
		t.Fatal("new version did not start")
	}
	if string(done) != "waited=true" && canWait {
		t.Error("new version did not wait for the old one")
	}
	if _, err := os.Stat(exe + oldSuffix); !os.IsNotExist(err) {
		t.Errorf("old exe left behind: %v", err)
	}
	time.Sleep(200 * time.Millisecond) // 等新版結束，TempDir 才刪得掉
}
