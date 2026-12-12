package files

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"
)

var (
	ErrPermission  = errors.New("permission denied")
	ErrExists      = errors.New("already exists")
	ErrIsDirectory = errors.New("is a directory")
	ErrNotFound    = errors.New("not found")
	ErrBadName     = errors.New("bad file name")
)

const maxNameBytes = 255

func CreateEmptyFile(client *sftp.Client, dir string, name string) (Entry, error) {
	if err := checkName(name); err != nil {
		return Entry{}, err
	}
	if !path.IsAbs(dir) {
		return Entry{}, fmt.Errorf("%w: the folder must be an absolute path", ErrBadName)
	}
	dir = path.Clean(dir)
	target := path.Join(dir, name)

	file, err := client.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return Entry{}, createFailure(client, dir, target, err)
	}
	if err := file.Close(); err != nil {
		return Entry{}, fmt.Errorf("create %s: %w", target, err)
	}

	info, err := client.Lstat(target)
	if err != nil {
		return Entry{}, fmt.Errorf("create %s: %w", target, classify(err))
	}
	return entryFor(client, dir, info), nil
}

func DeleteFile(client *sftp.Client, target string) error {
	if !path.IsAbs(target) {
		return fmt.Errorf("%w: the path must be absolute", ErrBadName)
	}
	target = path.Clean(target)

	info, err := client.Lstat(target)
	if err != nil {
		return labelled(classify(err), target)
	}
	if info.IsDir() {
		return fmt.Errorf("%w: %s", ErrIsDirectory, target)
	}
	if err := client.Remove(target); err != nil {
		return labelled(classify(err), target)
	}
	return nil
}

func checkName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("%w: type a name", ErrBadName)
	case name == "." || name == "..":
		return fmt.Errorf("%w: %s is not a file name", ErrBadName, name)
	case strings.Contains(name, "/"):
		return fmt.Errorf("%w: a name cannot contain /", ErrBadName)
	case strings.ContainsAny(name, "\x00\r\n"):
		return fmt.Errorf("%w: a name cannot contain a line break", ErrBadName)
	case len(name) > maxNameBytes:
		return fmt.Errorf("%w: a name can be at most %d bytes", ErrBadName, maxNameBytes)
	}
	return nil
}

func createFailure(client *sftp.Client, dir string, target string, err error) error {
	err = classify(err)
	if errors.Is(err, ErrPermission) {
		return fmt.Errorf("%w: %s", ErrPermission, dir)
	}
	if _, statErr := client.Lstat(target); statErr == nil {
		return fmt.Errorf("%w: %s", ErrExists, target)
	}
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: %s", ErrNotFound, dir)
	}
	return fmt.Errorf("create %s: %w", target, err)
}

func labelled(err error, target string) error {
	for _, known := range []error{ErrPermission, ErrNotFound} {
		if errors.Is(err, known) {
			return fmt.Errorf("%w: %s", known, target)
		}
	}
	return fmt.Errorf("delete %s: %w", target, err)
}

func classify(err error) error {
	var status *sftp.StatusError
	switch {
	case errors.Is(err, os.ErrPermission):
		return ErrPermission
	case errors.Is(err, os.ErrExist):
		return ErrExists
	case errors.Is(err, os.ErrNotExist):
		return ErrNotFound
	case errors.As(err, &status) && status.FxCode() == sftp.ErrSSHFxPermissionDenied:
		return ErrPermission
	case errors.As(err, &status) && status.FxCode() == sftp.ErrSSHFxNoSuchFile:
		return ErrNotFound
	}
	return err
}
