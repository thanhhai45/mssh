package files

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pkg/sftp"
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

func content(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

func TestCreateDirectory(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "taken", "full/keep")
	client := testServer(t, serverPath(root))

	entry, err := CreateDirectory(client, serverPath(root), "releases")
	if err != nil {
		t.Fatalf("CreateDirectory: %v", err)
	}
	if entry.Name != "releases" || entry.Path != serverPath(root)+"/releases" || !entry.IsDir {
		t.Fatalf("entry = %+v", entry)
	}
	if info, err := os.Stat(filepath.Join(root, "releases")); err != nil || !info.IsDir() {
		t.Fatalf("not a directory: %v", err)
	}

	for _, name := range []string{"taken", "full"} {
		if _, err := CreateDirectory(client, serverPath(root), name); !errors.Is(err, ErrExists) {
			t.Errorf("%s: err = %v, want ErrExists", name, err)
		}
	}
	if _, err := CreateDirectory(client, serverPath(root), "a/b"); !errors.Is(err, ErrBadName) {
		t.Errorf("err = %v, want ErrBadName", err)
	}
	if _, err := CreateDirectory(client, serverPath(root)+"/gone", "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDeleteEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "empty/", "full/keep.conf", "hidden/.env", "file")
	client := testServer(t, serverPath(root))

	if err := DeleteEmptyDirectory(client, serverPath(root)+"/empty"); err != nil {
		t.Fatalf("DeleteEmptyDirectory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "empty")); !os.IsNotExist(err) {
		t.Fatalf("directory is still there: %v", err)
	}

	for _, name := range []string{"full", "hidden"} {
		err := DeleteEmptyDirectory(client, serverPath(root)+"/"+name)
		if !errors.Is(err, ErrNotEmpty) || !strings.HasPrefix(err.Error(), "not empty: ") {
			t.Errorf("%s: err = %v, want ErrNotEmpty", name, err)
		}
	}
	content(t, filepath.Join(root, "full", "keep.conf"))
	content(t, filepath.Join(root, "hidden", ".env"))

	if err := DeleteEmptyDirectory(client, serverPath(root)+"/file"); err == nil {
		t.Error("a file was accepted as a folder")
	}
	content(t, filepath.Join(root, "file"))
	if err := DeleteEmptyDirectory(client, serverPath(root)+"/gone"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDeleteEmptyDirectoryRefusesALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	root := t.TempDir()
	tree(t, root, "real/")
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	client := testServer(t, serverPath(root))

	if err := DeleteEmptyDirectory(client, serverPath(root)+"/link"); err == nil {
		t.Fatal("a link was accepted as a folder")
	}
	if err := DeleteFile(client, serverPath(root)+"/link"); err != nil {
		t.Fatalf("DeleteFile on a link to a folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "real")); err != nil {
		t.Fatalf("the folder behind the link went: %v", err)
	}
}

func TestRename(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "old.conf", "dir/inside")
	client := testServer(t, serverPath(root))

	entry, err := Rename(client, serverPath(root)+"/old.conf", "new.conf")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if entry.Name != "new.conf" || entry.Path != serverPath(root)+"/new.conf" {
		t.Fatalf("entry = %+v", entry)
	}
	if got := content(t, filepath.Join(root, "new.conf")); got != "old.conf" {
		t.Fatalf("content = %q", got)
	}
	if entry, err = Rename(client, serverPath(root)+"/dir", "folder"); err != nil || !entry.IsDir {
		t.Fatalf("rename a folder: %+v, %v", entry, err)
	}
	content(t, filepath.Join(root, "folder", "inside"))
	if _, err := Rename(client, serverPath(root)+"/new.conf", "new.conf"); err != nil {
		t.Fatalf("the same name: %v", err)
	}
}

func TestRenameNeverReplaces(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "a.conf", "b.conf", "empty/")
	client := testServer(t, serverPath(root))

	for _, name := range []string{"b.conf", "empty"} {
		if _, err := Rename(client, serverPath(root)+"/a.conf", name); !errors.Is(err, ErrExists) {
			t.Errorf("%s: err = %v, want ErrExists", name, err)
		}
	}
	if content(t, filepath.Join(root, "a.conf")) != "a.conf" || content(t, filepath.Join(root, "b.conf")) != "b.conf" {
		t.Error("a file changed")
	}
}

func TestRenameRefusals(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "a.conf")
	client := testServer(t, serverPath(root))

	for _, name := range []string{"", "..", "sub/a.conf", "a\nb"} {
		if _, err := Rename(client, serverPath(root)+"/a.conf", name); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: err = %v, want ErrBadName", name, err)
		}
	}
	for _, target := range []string{"a.conf", "/"} {
		if _, err := Rename(client, target, "b.conf"); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: err = %v, want ErrBadName", target, err)
		}
	}
	if _, err := Rename(client, serverPath(root)+"/gone", "b.conf"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDirectoryChangesWithoutPermission(t *testing.T) {
	skipWhenPermissionsAreIgnored(t)
	root := t.TempDir()
	tree(t, root, "locked/keep.conf", "locked/empty/")
	lockDirectory(t, filepath.Join(root, "locked"))
	client := testServer(t, serverPath(root))
	locked := serverPath(root) + "/locked"

	if _, err := CreateDirectory(client, locked, "new"); !errors.Is(err, ErrPermission) {
		t.Errorf("create: err = %v, want ErrPermission", err)
	}
	if err := DeleteEmptyDirectory(client, locked+"/empty"); !errors.Is(err, ErrPermission) {
		t.Errorf("delete: err = %v, want ErrPermission", err)
	}
	if _, err := Rename(client, locked+"/keep.conf", "other"); err == nil {
		t.Error("rename: no error")
	}
	content(t, filepath.Join(root, "locked", "keep.conf"))
}

func openSSHServer(t *testing.T) *sftp.Client {
	t.Helper()
	for _, name := range []string{"/usr/libexec/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server"} {
		if _, err := os.Stat(name); err != nil {
			continue
		}
		command := exec.Command(name)
		stdin, err := command.StdinPipe()
		if err != nil {
			t.Fatalf("stdin: %v", err)
		}
		stdout, err := command.StdoutPipe()
		if err != nil {
			t.Fatalf("stdout: %v", err)
		}
		if err := command.Start(); err != nil {
			t.Fatalf("start %s: %v", name, err)
		}
		client, err := sftp.NewClientPipe(stdout, stdin)
		if err != nil {
			t.Fatalf("NewClientPipe: %v", err)
		}
		t.Cleanup(func() {
			_ = client.Close()
			_ = command.Wait()
		})
		return client
	}
	t.Skip("no OpenSSH sftp-server on this machine")
	return nil
}

func TestChangesAgainstOpenSSH(t *testing.T) {
	client := openSSHServer(t)
	root := t.TempDir()
	tree(t, root, "a.conf", "b.conf", "full/.env", "dir/inside", "empty/")

	if _, err := CreateDirectory(client, root, "empty"); !errors.Is(err, ErrExists) {
		t.Errorf("create over a folder: err = %v, want ErrExists", err)
	}
	if _, err := CreateDirectory(client, root, "new"); err != nil {
		t.Errorf("create: %v", err)
	}
	if err := DeleteEmptyDirectory(client, root+"/full"); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("delete a full folder: err = %v, want ErrNotEmpty", err)
	}
	content(t, filepath.Join(root, "full", ".env"))
	if err := DeleteEmptyDirectory(client, root+"/new"); err != nil {
		t.Errorf("delete: %v", err)
	}
	for _, name := range []string{"b.conf", "empty"} {
		if _, err := Rename(client, root+"/a.conf", name); !errors.Is(err, ErrExists) {
			t.Errorf("rename to %s: err = %v, want ErrExists", name, err)
		}
	}
	if content(t, filepath.Join(root, "b.conf")) != "b.conf" {
		t.Error("b.conf was replaced")
	}
	if entry, err := Rename(client, root+"/dir", "folder"); err != nil || !entry.IsDir {
		t.Errorf("rename a folder: %+v, %v", entry, err)
	}
	content(t, filepath.Join(root, "folder", "inside"))
	if err := client.Rename(root+"/a.conf", root+"/b.conf"); err == nil {
		t.Error("the server itself replaces on rename")
	}

	skipWhenPermissionsAreIgnored(t)
	tree(t, root, "locked/keep.conf", "locked/empty/")
	lockDirectory(t, filepath.Join(root, "locked"))
	if _, err := CreateDirectory(client, root+"/locked", "new"); !errors.Is(err, ErrPermission) {
		t.Errorf("create: err = %v, want ErrPermission", err)
	}
	if err := DeleteEmptyDirectory(client, root+"/locked/empty"); !errors.Is(err, ErrPermission) {
		t.Errorf("delete: err = %v, want ErrPermission", err)
	}
	if _, err := Rename(client, root+"/locked/keep.conf", "other"); !errors.Is(err, ErrPermission) {
		t.Errorf("rename: err = %v, want ErrPermission", err)
	}
}
