package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>mssh</string>
<key>CFBundleIdentifier</key><string>IDENTIFIER</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>`

func command(t *testing.T, name string, arguments ...string) {
	t.Helper()
	if output, err := exec.Command(name, arguments...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, output)
	}
}

func makeBundle(t *testing.T, bundle string, identifier string, marker string) {
	t.Helper()
	for _, folder := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(bundle, "Contents", folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	program, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{
		"MacOS/mssh":       program,
		"Resources/marker": []byte(marker),
		"Info.plist":       []byte(strings.Replace(infoPlist, "IDENTIFIER", identifier, 1)),
	} {
		if err := os.WriteFile(filepath.Join(bundle, "Contents", name), content, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command(t, "/usr/bin/codesign", "--force", "--sign", "-", bundle)
}

func markerOf(t *testing.T, bundle string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(bundle, "Contents", "Resources", "marker"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func zipOf(t *testing.T, bundle string) string {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "mssh.zip")
	command(t, "/usr/bin/ditto", "-c", "-k", "--keepParent", bundle, archive)
	return archive
}

func stages(t *testing.T, folder string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(folder, stagePrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestInstallApp(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Công cụ của tôi")
	app := filepath.Join(folder, "mssh.app")
	makeBundle(t, app, bundleIdentifier, "old")
	next := filepath.Join(t.TempDir(), "mssh.app")
	makeBundle(t, next, bundleIdentifier, "new")

	target := Target{Kind: KindApp, Path: app}
	relaunch, err := install(target, zipOf(t, next), "")
	if err != nil || relaunch == nil {
		t.Fatalf("install: %v", err)
	}
	if got := markerOf(t, app); got != "new" {
		t.Errorf("installed app is %q", got)
	}
	kept := stages(t, folder)
	if len(kept) != 1 || markerOf(t, filepath.Join(kept[0], "mssh.app")) != "old" {
		t.Errorf("the previous app was not kept: %v", kept)
	}
	cleanUp(target)
	if left := stages(t, folder); len(left) != 0 {
		t.Errorf("cleanUp left %v", left)
	}
	if got := markerOf(t, app); got != "new" {
		t.Errorf("cleanUp touched the app: %q", got)
	}
}

func TestInstallAppRejects(t *testing.T) {
	tampered := filepath.Join(t.TempDir(), "mssh.app")
	makeBundle(t, tampered, bundleIdentifier, "new")
	if err := os.WriteFile(filepath.Join(tampered, "Contents/Resources/marker"), []byte("bad"), 0o755); err != nil {
		t.Fatal(err)
	}
	another := filepath.Join(t.TempDir(), "mssh.app")
	makeBundle(t, another, "com.example.other", "other")
	misnamed := filepath.Join(t.TempDir(), "other.app")
	makeBundle(t, misnamed, bundleIdentifier, "other")
	notZip := filepath.Join(t.TempDir(), "mssh.zip")
	if err := os.WriteFile(notZip, []byte("<html>"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, archive := range map[string]string{
		"tampered": zipOf(t, tampered), "another app": zipOf(t, another),
		"another name": zipOf(t, misnamed), "not a zip": notZip,
	} {
		folder := t.TempDir()
		app := filepath.Join(folder, "mssh.app")
		makeBundle(t, app, bundleIdentifier, "old")
		if _, err := install(Target{Kind: KindApp, Path: app}, archive, ""); err == nil {
			t.Errorf("%s: installed", name)
		}
		if got := markerOf(t, app); got != "old" {
			t.Errorf("%s: app is now %q", name, got)
		}
		if left := stages(t, folder); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}
