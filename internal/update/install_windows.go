package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

var elevation = "-Verb RunAs"

func install(target Target, file string, sum string) (func() error, error) {
	if target.Kind != KindInstaller {
		return nil, fmt.Errorf("cannot install an update for %q", target.Kind)
	}
	if _, err := os.Stat(file); err != nil {
		return nil, err
	}
	return func() error {
		return runInstaller(os.Getpid(), target.Path, file, sum)
	}, nil
}

func cleanUp(Target) {}

func runInstaller(pid int, executable string, installer string, sum string) error {
	script := `if ($env:MSSH_UPDATE_PID -ne '0') { Wait-Process -Id $env:MSSH_UPDATE_PID -ErrorAction SilentlyContinue }
try {
	$file = [IO.File]::Open($env:MSSH_UPDATE_INSTALLER, 'Open', 'Read', 'Read')
	try {
		$hash = [Security.Cryptography.SHA256]::Create().ComputeHash($file)
		if ([BitConverter]::ToString($hash).Replace('-', '') -ne $env:MSSH_UPDATE_SHA256) { throw 'changed' }
		Start-Process -FilePath $env:MSSH_UPDATE_INSTALLER -ArgumentList "/S /D=$env:MSSH_UPDATE_FOLDER" ` + elevation + ` -Wait -ErrorAction Stop
	} finally { $file.Close() }
} catch {}
Start-Process -FilePath $env:MSSH_UPDATE_EXECUTABLE -WorkingDirectory $env:MSSH_UPDATE_FOLDER`

	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	waiter := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", script)
	waiter.Dir = os.Getenv("SystemRoot")
	waiter.Env = append(os.Environ(),
		"MSSH_UPDATE_PID="+strconv.Itoa(pid),
		"MSSH_UPDATE_INSTALLER="+installer,
		"MSSH_UPDATE_SHA256="+sum,
		"MSSH_UPDATE_EXECUTABLE="+executable,
		"MSSH_UPDATE_FOLDER="+filepath.Dir(executable),
	)
	waiter.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := waiter.Start(); err != nil {
		return err
	}
	return waiter.Process.Release()
}
