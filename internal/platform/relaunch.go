package platform

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// waitArg 讓新程式等指定 PID 的舊程式結束後才啟動。
const waitArg = "--wait-pid="

const waitTimeout = 30 * time.Second

// Relaunch 啟動 exe，它會等目前的程式結束。呼叫端接著要自行結束。
func Relaunch(exe string) error {
	cmd := exec.Command(exe, waitArg+strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// WaitForPrevious 在 args 指定了舊程式時，等它結束（最多 30 秒）。
func WaitForPrevious(args []string) {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, waitArg); ok {
			if pid, err := strconv.ParseUint(v, 10, 32); err == nil {
				waitProcess(uint32(pid), waitTimeout)
			}
		}
	}
}
