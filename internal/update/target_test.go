package update

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	const windowsExe = `C:\Program Files\HaNo\mssh\mssh.exe`
	const mount = "/tmp/.mount_mssh"
	appImage := map[string]string{"APPIMAGE": "/home/an/Apps/mssh-2.0.3-x86_64.AppImage", "APPDIR": mount}

	cases := map[string]struct {
		goos, goarch, executable string
		variables                map[string]string
		present                  []string
		readOnly                 []string
		owner                    string
		noPkexec                 bool
		want                     Target
	}{
		"mac app": {
			goos: "darwin", goarch: "arm64", executable: "/Applications/Công cụ/mssh.app/Contents/MacOS/mssh",
			want: Target{Kind: KindApp, Path: "/Applications/Công cụ/mssh.app", Key: "darwin-universal-app"},
		},
		"mac translocated": {
			goos: "darwin", goarch: "arm64",
			executable: "/private/var/folders/x/AppTranslocation/1-2/d/mssh.app/Contents/MacOS/mssh",
			want:       Target{Kind: KindManual},
		},
		"mac folder read-only": {
			goos: "darwin", goarch: "arm64", executable: "/Applications/mssh.app/Contents/MacOS/mssh",
			readOnly: []string{"/Applications"}, want: Target{Kind: KindManual},
		},
		"mac bundle of another user": {
			goos: "darwin", goarch: "arm64", executable: "/Applications/mssh.app/Contents/MacOS/mssh",
			readOnly: []string{"/Applications/mssh.app"}, want: Target{Kind: KindManual},
		},
		"mac bare binary": {
			goos: "darwin", goarch: "arm64", executable: "/Users/an/mssh", want: Target{Kind: KindManual},
		},
		"windows installed": {
			goos: "windows", goarch: "amd64", executable: windowsExe,
			present: []string{`C:\Program Files\HaNo\mssh\uninstall.exe`},
			want:    Target{Kind: KindInstaller, Path: windowsExe, Key: "windows-amd64-installer"},
		},
		"windows zip": {
			goos: "windows", goarch: "amd64", executable: `D:\tools\mssh.exe`, want: Target{Kind: KindManual},
		},
		"appimage": {
			goos: "linux", goarch: "amd64", executable: mount + "/usr/bin/mssh", variables: appImage,
			want: Target{Kind: KindAppImage, Path: appImage["APPIMAGE"], Key: "linux-amd64-appimage"},
		},
		"appimage folder read-only": {
			goos: "linux", goarch: "amd64", executable: mount + "/usr/bin/mssh", variables: appImage,
			readOnly: []string{"/home/an/Apps"}, want: Target{Kind: KindManual},
		},
		"deb started from another appimage": {
			goos: "linux", goarch: "amd64", executable: "/usr/bin/mssh", variables: appImage, owner: "dpkg-query",
			want: Target{Kind: KindDeb, Path: "/usr/bin/mssh", Key: "linux-amd64-deb"},
		},
		"deb arm64": {
			goos: "linux", goarch: "arm64", executable: "/usr/bin/mssh", owner: "dpkg-query",
			want: Target{Kind: KindDeb, Path: "/usr/bin/mssh", Key: "linux-arm64-deb"},
		},
		"rpm": {
			goos: "linux", goarch: "amd64", executable: "/usr/bin/mssh", owner: "rpm",
			want: Target{Kind: KindRPM, Path: "/usr/bin/mssh", Key: "linux-amd64-rpm"},
		},
		"package without pkexec": {
			goos: "linux", goarch: "amd64", executable: "/usr/bin/mssh", owner: "rpm", noPkexec: true,
			want: Target{Kind: KindManual},
		},
		"copied into usr bin by hand": {
			goos: "linux", goarch: "amd64", executable: "/usr/bin/mssh", want: Target{Kind: KindManual},
		},
		"linux elsewhere": {
			goos: "linux", goarch: "amd64", executable: "/home/an/mssh", owner: "rpm", want: Target{Kind: KindManual},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := detect(environment{
				goos: tc.goos, goarch: tc.goarch, executable: tc.executable,
				getenv:   func(key string) string { return tc.variables[key] },
				exists:   func(path string) bool { return slices.Contains(tc.present, path) },
				writable: func(path string) bool { return !slices.Contains(tc.readOnly, path) },
				run: func(name string, arguments ...string) error {
					if name == tc.owner && arguments[len(arguments)-1] == "/usr/bin/mssh" {
						return nil
					}
					return errors.New("not owned")
				},
				lookPath: func(name string) (string, error) {
					if tc.noPkexec {
						return "", errors.New("not found")
					}
					return "/usr/bin/" + name, nil
				},
			})
			if (got.Kind == KindManual) != (strings.TrimSpace(got.Reason) != "") {
				t.Errorf("kind %q with reason %q", got.Kind, got.Reason)
			}
			got.Reason = ""
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
