package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const bundleIdentifier = "com.wails.mssh"

func install(target Target, file string, _ string) (func() error, error) {
	if target.Kind != KindApp {
		return nil, fmt.Errorf("cannot install an update for %q", target.Kind)
	}
	stage, err := os.MkdirTemp(filepath.Dir(target.Path), stagePrefix)
	if err != nil {
		return nil, err
	}
	if err := swapApp(target.Path, file, stage); err != nil {
		_ = os.RemoveAll(stage)
		return nil, err
	}
	return func() error {
		return afterExit(os.Getpid(), "/usr/bin/open", "-n", target.Path)
	}, nil
}

func swapApp(app string, archive string, stage string) error {
	if output, err := exec.Command("/usr/bin/ditto", "-x", "-k", archive, stage).CombinedOutput(); err != nil {
		return fmt.Errorf("unpack the update: %w: %s", err, strings.TrimSpace(string(output)))
	}
	next := filepath.Join(stage, "mssh.app")
	identifier, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw",
		filepath.Join(next, "Contents", "Info.plist")).Output()
	if err != nil || strings.TrimSpace(string(identifier)) != bundleIdentifier {
		return errors.New("the update does not contain mssh")
	}
	if output, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", next).CombinedOutput(); err != nil {
		return fmt.Errorf("the update is damaged: %s", strings.TrimSpace(string(output)))
	}
	if err := unix.RenamexNp(next, app, unix.RENAME_SWAP); err != nil {
		return fmt.Errorf("replace %s: %w", app, err)
	}
	return nil
}
