//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestAfterExitWaits(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Công cụ $HOME")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	running := exec.Command("/bin/sleep", "60")
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	opened := filepath.Join(folder, "opened")
	if err := afterExit(running.Process.Pid, "/usr/bin/touch", opened); err != nil {
		t.Fatal(err)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(opened); err == nil {
		t.Error("started before the app had exited")
	}
	_ = running.Process.Kill()
	_ = running.Wait()
	for range 50 {
		if _, err := os.Stat(opened); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("never started after the app exited")
}
