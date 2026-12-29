//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const stagePrefix = ".mssh-update-"

const waitScript = `pid=$1
shift
tries=0
while kill -0 "$pid" 2>/dev/null; do
	tries=$((tries + 1))
	[ "$tries" -gt 600 ] && exit 1
	sleep 0.2
done
exec "$@"`

func cleanUp(target Target) {
	if target.Kind != KindApp && target.Kind != KindAppImage {
		return
	}
	folder := filepath.Dir(target.Path)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagePrefix) {
			_ = os.RemoveAll(filepath.Join(folder, entry.Name()))
		}
	}
}

func afterExit(pid int, program ...string) error {
	arguments := append([]string{"-c", waitScript, "mssh-update", strconv.Itoa(pid)}, program...)
	waiter := exec.Command("/bin/sh", arguments...)
	waiter.Dir = "/"
	waiter.Env = relaunchEnvironment(os.Environ())
	waiter.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := waiter.Start(); err != nil {
		return err
	}
	return waiter.Process.Release()
}

func relaunchEnvironment(variables []string) []string {
	kept := make([]string, 0, len(variables))
	for _, variable := range variables {
		name, _, _ := strings.Cut(variable, "=")
		switch name {
		case "APPIMAGE", "APPDIR", "ARGV0", "OWD":
		default:
			kept = append(kept, variable)
		}
	}
	return kept
}
