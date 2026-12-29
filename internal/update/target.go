package update

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

type Kind string

const (
	KindApp       Kind = "app"
	KindInstaller Kind = "installer"
	KindAppImage  Kind = "appimage"
	KindDeb       Kind = "deb"
	KindRPM       Kind = "rpm"
	KindManual    Kind = "manual"
)

const packagedBinary = "/usr/bin/mssh"

type Target struct {
	Kind   Kind
	Path   string
	Key    string
	Reason string
}

type environment struct {
	goos, goarch, executable string

	getenv   func(string) string
	exists   func(string) bool
	writable func(string) bool
	run      func(name string, arguments ...string) error
	lookPath func(string) (string, error)
}

func Detect() Target {
	executable, err := os.Executable()
	if err != nil {
		return manual("mssh could not find where it is installed.")
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	return detect(environment{
		goos: runtime.GOOS, goarch: runtime.GOARCH, executable: executable,
		getenv: os.Getenv,
		exists: func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		},
		writable: writable,
		run: func(name string, arguments ...string) error {
			return exec.Command(name, arguments...).Run()
		},
		lookPath: exec.LookPath,
	})
}

func manual(reason string) Target {
	return Target{Kind: KindManual, Reason: reason}
}

func detect(env environment) Target {
	switch env.goos {
	case "darwin":
		return detectApp(env)
	case "windows":
		folder := env.executable[:strings.LastIndexAny(env.executable, `\/`)+1]
		if env.exists(folder + "uninstall.exe") {
			return Target{Kind: KindInstaller, Path: env.executable, Key: "windows-" + env.goarch + "-installer"}
		}
		return manual("This copy was not installed with the installer.")
	case "linux":
		return detectLinux(env)
	default:
		return manual("Updates are not available on this system.")
	}
}

func detectApp(env environment) Target {
	bundle, inBundle := strings.CutSuffix(path.Dir(env.executable), "/Contents/MacOS")
	switch {
	case !inBundle || !strings.HasSuffix(bundle, ".app"):
		return manual("This copy is not an app bundle.")
	case strings.Contains(bundle, "/AppTranslocation/"):
		return manual("Move mssh to the Applications folder, then open it again.")
	case !env.writable(path.Dir(bundle)) || !env.writable(bundle):
		return manual("Your account cannot change the folder mssh is in.")
	}
	return Target{Kind: KindApp, Path: bundle, Key: "darwin-universal-app"}
}

func detectLinux(env environment) Target {
	image, mount := env.getenv("APPIMAGE"), env.getenv("APPDIR")
	if image != "" && mount != "" && strings.HasPrefix(env.executable, strings.TrimSuffix(mount, "/")+"/") {
		if !env.writable(path.Dir(image)) {
			return manual("Your account cannot change the folder the AppImage is in.")
		}
		return Target{Kind: KindAppImage, Path: image, Key: "linux-" + env.goarch + "-appimage"}
	}

	if env.executable != packagedBinary {
		return manual("This copy was not installed from a package.")
	}
	var kind Kind
	switch {
	case env.run("dpkg-query", "-S", packagedBinary) == nil:
		kind = KindDeb
	case env.run("rpm", "-qf", packagedBinary) == nil:
		kind = KindRPM
	default:
		return manual("This copy was not installed from a package.")
	}
	if _, err := env.lookPath("pkexec"); err != nil {
		return manual("Updating a package needs pkexec, which is not installed.")
	}
	return Target{Kind: kind, Path: packagedBinary, Key: "linux-" + env.goarch + "-" + string(kind)}
}
