package update

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInstallAppImage(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Công cụ của tôi")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(folder, "mssh-2.0.3-x86_64.AppImage")
	next := filepath.Join(t.TempDir(), "download")
	if err := os.WriteFile(image, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := install(Target{Kind: KindAppImage, Path: image}, next, sumOf("new")); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(image)
	if err != nil || string(content) != "new" {
		t.Errorf("content = %q, %v", content, err)
	}
	if info, err := os.Stat(image); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
	if entries, _ := os.ReadDir(folder); len(entries) != 1 {
		t.Errorf("left %v", entries)
	}
}

func TestInstallAppImageFails(t *testing.T) {
	image := filepath.Join(t.TempDir(), "mssh.AppImage")
	if err := os.WriteFile(image, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := install(Target{Kind: KindAppImage, Path: image}, filepath.Join(t.TempDir(), "missing"), sumOf("new")); err == nil {
		t.Error("installed a missing file")
	}
	if content, _ := os.ReadFile(image); string(content) != "old" {
		t.Errorf("content = %q", content)
	}
	if entries, _ := os.ReadDir(filepath.Dir(image)); len(entries) != 1 {
		t.Errorf("left %v", entries)
	}
}

func TestInstallAppImageChanged(t *testing.T) {
	image := filepath.Join(t.TempDir(), "mssh.AppImage")
	next := filepath.Join(t.TempDir(), "download")
	for path, content := range map[string]string{image: "old", next: "ne"} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := install(Target{Kind: KindAppImage, Path: image}, next, sumOf("new")); err == nil {
		t.Error("installed a truncated file")
	}
	if content, _ := os.ReadFile(image); string(content) != "old" {
		t.Errorf("content = %q", content)
	}
}

func TestPackageCommand(t *testing.T) {
	const file = "/home/an/.cache/mssh/update/package"
	cases := []struct {
		name    string
		kind    Kind
		present []string
		want    []string
	}{
		{"apt", KindDeb, []string{"/usr/bin/apt-get"}, []string{"/usr/bin/apt-get", "install", "-y", file}},
		{"dnf", KindRPM, []string{"/usr/bin/dnf"}, []string{"/usr/bin/dnf", "install", "-y", file}},
		{"zypper", KindRPM, []string{"/usr/bin/zypper", "/usr/bin/dnf"},
			[]string{"/usr/bin/zypper", "--non-interactive", "install", "--allow-unsigned-rpm", file}},
		{"deb without apt", KindDeb, []string{"/usr/bin/dnf"}, nil},
		{"rpm without either", KindRPM, []string{"/usr/bin/apt-get"}, nil},
	}
	for _, tc := range cases {
		got, err := packageCommand(tc.kind, file, func(path string) bool { return slices.Contains(tc.present, path) })
		if !slices.Equal(got, tc.want) || (err == nil) != (tc.want != nil) {
			t.Errorf("%s: %v, %v", tc.name, got, err)
		}
	}
}
