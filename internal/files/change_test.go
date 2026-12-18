package files

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func skipWhenPermissionsAreIgnored(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not use Unix permission bits")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permission bits")
	}
}

func lockDirectory(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestCreateEmptyFileMakesAnEmptyFile(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	entry, err := CreateEmptyFile(client, serverPath(root), "api.conf")
	if err != nil {
		t.Fatalf("CreateEmptyFile: %v", err)
	}
	if entry.Name != "api.conf" || entry.Path != serverPath(root)+"/api.conf" || entry.IsDir || entry.Size != 0 {
		t.Fatalf("entry = %+v", entry)
	}
	info, err := os.Stat(filepath.Join(root, "api.conf"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("size = %d, want 0", info.Size())
	}
}

func TestCreateEmptyFileNeverEmptiesAnExistingFile(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "api.conf")
	client := testServer(t, serverPath(root))

	_, err := CreateEmptyFile(client, serverPath(root), "api.conf")
	if !errors.Is(err, ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
	content, readErr := os.ReadFile(filepath.Join(root, "api.conf"))
	if readErr != nil || string(content) != "api.conf" {
		t.Fatalf("content = %q, %v; the old file was changed", content, readErr)
	}
}

func TestCreateEmptyFileRefusesBadNames(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	for _, name := range []string{"", "   ", ".", "..", "a/b", "../escape", "a\nb", "a\x00b", strings.Repeat("x", 256)} {
		_, err := CreateEmptyFile(client, serverPath(root), name)
		if !errors.Is(err, ErrBadName) {
			t.Errorf("name %q: err = %v, want ErrBadName", name, err)
		}
	}
	left, _ := os.ReadDir(root)
	if len(left) != 0 {
		t.Fatalf("something was created: %v", left)
	}
}

func TestCreateEmptyFileAcceptsTheLongestName(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	if _, err := CreateEmptyFile(client, serverPath(root), strings.Repeat("x", 255)); err != nil {
		t.Fatalf("CreateEmptyFile: %v", err)
	}
}

func TestCreateEmptyFileRefusesARelativeFolder(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	if _, err := CreateEmptyFile(client, "relative", "a"); !errors.Is(err, ErrBadName) {
		t.Fatalf("err = %v, want ErrBadName", err)
	}
}

func TestCreateEmptyFileInAMissingFolder(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	_, err := CreateEmptyFile(client, serverPath(root)+"/gone", "a")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestCreateEmptyFileWithoutPermission(t *testing.T) {
	skipWhenPermissionsAreIgnored(t)
	root := t.TempDir()
	tree(t, root, "locked/")
	lockDirectory(t, filepath.Join(root, "locked"))
	client := testServer(t, serverPath(root))

	_, err := CreateEmptyFile(client, serverPath(root)+"/locked", "a")
	if !errors.Is(err, ErrPermission) {
		t.Fatalf("err = %v, want ErrPermission", err)
	}
	if !strings.HasPrefix(err.Error(), "permission denied: ") {
		t.Fatalf("message = %q", err.Error())
	}
}

func TestDeleteFileRemovesAFile(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "old.log")
	client := testServer(t, serverPath(root))

	if err := DeleteFile(client, serverPath(root)+"/old.log"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "old.log")); !os.IsNotExist(err) {
		t.Fatalf("file is still there: %v", err)
	}
}

func TestDeleteFileRemovesOnlyTheLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	root := t.TempDir()
	tree(t, root, "target.txt")
	if err := os.Symlink("target.txt", filepath.Join(root, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	client := testServer(t, serverPath(root))

	if err := DeleteFile(client, serverPath(root)+"/link"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "link")); !os.IsNotExist(err) {
		t.Fatalf("link is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "target.txt")); err != nil {
		t.Fatalf("the target went too: %v", err)
	}
}

func TestDeleteFileRefusesADirectory(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "empty/")
	client := testServer(t, serverPath(root))

	err := DeleteFile(client, serverPath(root)+"/empty")
	if !errors.Is(err, ErrIsDirectory) {
		t.Fatalf("err = %v, want ErrIsDirectory", err)
	}
	if _, err := os.Stat(filepath.Join(root, "empty")); err != nil {
		t.Fatalf("the directory went: %v", err)
	}
}

func TestDeleteFileThatIsGone(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	err := DeleteFile(client, serverPath(root)+"/gone")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if !strings.HasPrefix(err.Error(), "not found: ") {
		t.Fatalf("message = %q", err.Error())
	}
}

func TestDeleteFileWithoutPermission(t *testing.T) {
	skipWhenPermissionsAreIgnored(t)
	root := t.TempDir()
	tree(t, root, "locked/keep.conf")
	lockDirectory(t, filepath.Join(root, "locked"))
	client := testServer(t, serverPath(root))

	err := DeleteFile(client, serverPath(root)+"/locked/keep.conf")
	if !errors.Is(err, ErrPermission) {
		t.Fatalf("err = %v, want ErrPermission", err)
	}
	if !strings.HasPrefix(err.Error(), "permission denied: ") {
		t.Fatalf("message = %q", err.Error())
	}
	if _, err := os.Stat(filepath.Join(root, "locked", "keep.conf")); err != nil {
		t.Fatalf("the file went: %v", err)
	}
}

func TestDeleteFileRefusesARelativePath(t *testing.T) {
	root := t.TempDir()
	client := testServer(t, serverPath(root))

	if err := DeleteFile(client, "old.log"); !errors.Is(err, ErrBadName) {
		t.Fatalf("err = %v, want ErrBadName", err)
	}
}
