package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const helperSource = `package main

import (
	"os"
	"path/filepath"
	"strings"
)

func main() {
	executable, _ := os.Executable()
	_ = os.WriteFile(executable+".ran", []byte(strings.Join(os.Args[1:], " ")), 0o644)
	if strings.Contains(filepath.Base(executable), "installer") {
		os.Exit(1)
	}
}
`

func waitFor(t *testing.T, path string) string {
	t.Helper()
	for range 300 {
		if content, err := os.ReadFile(path); err == nil {
			return string(content)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s never appeared", path)
	return ""
}

func buildHelpers(t *testing.T) (app string, installer string, sum string) {
	t.Helper()
	previous := elevation
	elevation = ""
	t.Cleanup(func() { elevation = previous })
	source := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(source, []byte(helperSource), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "Công cụ của tôi")
	app = filepath.Join(folder, "mssh.exe")
	installer = filepath.Join(folder, "mssh-installer.exe")
	for _, output := range []string{app, installer} {
		if message, err := exec.Command("go", "build", "-o", output, source).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, message)
		}
	}
	content, err := os.ReadFile(installer)
	if err != nil {
		t.Fatal(err)
	}
	return app, installer, sumOf(string(content))
}

func TestRelaunchReopensAfterFailedInstaller(t *testing.T) {
	app, installer, sum := buildHelpers(t)
	if err := runInstaller(0, app, installer, sum); err != nil {
		t.Fatal(err)
	}
	arguments := waitFor(t, installer+".ran")
	if !strings.HasPrefix(arguments, "/S /D=") || !strings.HasSuffix(arguments, filepath.Dir(app)) {
		t.Errorf("installer arguments = %q", arguments)
	}
	waitFor(t, app+".ran")
}

func TestRelaunchSkipsChangedInstaller(t *testing.T) {
	app, installer, _ := buildHelpers(t)
	if err := runInstaller(0, app, installer, sumOf("another file")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, app+".ran")
	if _, err := os.Stat(installer + ".ran"); err == nil {
		t.Error("ran an installer that was changed after its download")
	}
}

func TestInstallMissingInstaller(t *testing.T) {
	if _, err := install(Target{Kind: KindInstaller, Path: `C:\mssh.exe`}, filepath.Join(t.TempDir(), "x.exe"), ""); err == nil {
		t.Error("accepted a missing installer")
	}
}
