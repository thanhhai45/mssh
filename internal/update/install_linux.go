package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func install(target Target, file string, sum string) (func() error, error) {
	var err error
	switch target.Kind {
	case KindAppImage:
		err = replaceImage(target.Path, file, sum)
	case KindDeb, KindRPM:
		err = installPackage(target.Kind, file)
	default:
		err = fmt.Errorf("cannot install an update for %q", target.Kind)
	}
	if err != nil {
		return nil, err
	}
	return func() error {
		return afterExit(os.Getpid(), target.Path)
	}, nil
}

func replaceImage(image string, file string, sum string) error {
	info, err := os.Stat(image)
	if err != nil {
		return err
	}
	source, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	next, err := os.CreateTemp(filepath.Dir(image), stagePrefix)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(next, hash), source)
	if err == nil && !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), sum) {
		err = errors.New("the downloaded update was changed on disk")
	}
	if err == nil {
		err = next.Chmod(info.Mode().Perm() | 0o100)
	}
	if err == nil {
		err = next.Sync()
	}
	if closeErr := next.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(next.Name(), image)
	}
	if err != nil {
		_ = os.Remove(next.Name())
	}
	return err
}

func installPackage(kind Kind, file string) error {
	arguments, err := packageCommand(kind, file, func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	})
	if err != nil {
		return err
	}
	output, err := exec.Command("pkexec", arguments...).CombinedOutput()
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127) {
		return errors.New("administrator permission was not given")
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	return fmt.Errorf("the package manager failed: %s", lines[len(lines)-1])
}

func packageCommand(kind Kind, file string, exists func(string) bool) ([]string, error) {
	const apt, dnf, zypper = "/usr/bin/apt-get", "/usr/bin/dnf", "/usr/bin/zypper"
	switch {
	case kind == KindDeb && exists(apt):
		return []string{apt, "install", "-y", file}, nil
	case kind == KindRPM && exists(zypper):
		return []string{zypper, "--non-interactive", "install", "--allow-unsigned-rpm", file}, nil
	case kind == KindRPM && exists(dnf):
		return []string{dnf, "install", "-y", file}, nil
	}
	return nil, errors.New("no supported package manager was found")
}
