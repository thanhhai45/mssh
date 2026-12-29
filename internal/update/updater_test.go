package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRelease struct {
	payload, signature []byte
	content            []byte
	manifests          atomic.Int32
	downloads          atomic.Int32
	breakFirst         bool
	hold               chan struct{}
}

func newRelease(t *testing.T, version string, key string) *fakeRelease {
	t.Helper()
	public, private := newKey(t)
	release := &fakeRelease{content: []byte(strings.Repeat("mssh", 40_000))}
	release.payload = encode(t, Manifest{Version: version, Files: map[string]File{key: fileOf(release.content)}})
	release.signature = signed(private, release.payload)

	server := httptest.NewServer(release)
	previousURL, previousKey := baseURL, publicKey
	baseURL, publicKey = server.URL, public
	t.Cleanup(func() {
		server.Close()
		baseURL, publicKey = previousURL, previousKey
	})
	return release
}

func (release *fakeRelease) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/latest/download/"+ManifestName):
		release.manifests.Add(1)
		_, _ = w.Write(release.payload)
	case strings.HasSuffix(r.URL.Path, "/latest/download/"+SignatureName):
		_, _ = w.Write(release.signature)
	case strings.HasSuffix(r.URL.Path, "/mssh.zip"):
		if release.hold != nil {
			<-release.hold
		}
		if release.downloads.Add(1) == 1 && release.breakFirst {
			_, _ = w.Write(release.content[:100])
			return
		}
		_, _ = w.Write(release.content)
	default:
		http.NotFound(w, r)
	}
}

func newUpdater(t *testing.T, change func(*Options)) *Updater {
	t.Helper()
	options := Options{
		Current:    "2.0.3",
		Target:     Target{Kind: KindApp, Path: filepath.Join(t.TempDir(), "mssh.app"), Key: "test"},
		Directory:  filepath.Join(t.TempDir(), "update"),
		Emit:       func(State) {},
		SetPending: func(string) error { return nil },
	}
	if change != nil {
		change(&options)
	}
	updater := New(options)
	updater.Start(false)
	t.Cleanup(updater.Stop)
	return updater
}

func waitPhase(t *testing.T, updater *Updater, phase string) State {
	t.Helper()
	for range 200 {
		if state := updater.State(); state.Phase == phase {
			return state
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("state = %+v, want %s", updater.State(), phase)
	return State{}
}

func TestCheckFindsUpdate(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	state := newUpdater(t, nil).Check(t.Context())
	want := State{Phase: PhaseAvailable, Current: "2.0.3", Latest: "2.0.4", NotesURL: NotesURL("2.0.4")}
	if state != want {
		t.Errorf("state = %+v, want %+v", state, want)
	}
}

func TestCheckNothingNew(t *testing.T) {
	for _, version := range []string{"2.0.3", "2.0.2"} {
		newRelease(t, version, "test")
		if state := newUpdater(t, nil).Check(t.Context()); state.Phase != PhaseIdle || state.Latest != "" {
			t.Errorf("%s: state = %+v", version, state)
		}
	}
}

func TestCheckQuietWhenAutomatic(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	release.payload = []byte("<html>Sign in to the hotel Wi-Fi</html>")
	updater := newUpdater(t, nil)
	updater.check(t.Context(), false)
	if state := updater.State(); state.Phase != PhaseIdle || state.Message != "" {
		t.Errorf("automatic: state = %+v", state)
	}
	if state := updater.Check(t.Context()); state.Phase != PhaseFailed || state.Message == "" {
		t.Errorf("asked for: state = %+v", state)
	}
	if state := updater.State(); state.Latest != "" {
		t.Errorf("a failed check names version %q", state.Latest)
	}
}

func TestCheckKeepsReady(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	release.hold = make(chan struct{})
	updater := newUpdater(t, nil)
	updater.Check(t.Context())
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	if state := updater.Check(t.Context()); state.Phase != PhaseDownloading {
		t.Errorf("while downloading: %+v", state)
	}
	close(release.hold)
	waitPhase(t, updater, PhaseReady)
	if state := updater.Check(t.Context()); state.Phase != PhaseReady {
		t.Errorf("when ready: %+v", state)
	}
	if got := release.manifests.Load(); got != 1 {
		t.Errorf("asked for the manifest %d times", got)
	}
}

func TestCheckMissingFile(t *testing.T) {
	newRelease(t, "2.0.4", "another-system")
	state := newUpdater(t, nil).Check(t.Context())
	if state.Phase != PhaseAvailable || !state.Manual || state.Message == "" {
		t.Errorf("state = %+v", state)
	}
}

func TestDownloadOnce(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	release.hold = make(chan struct{})
	updater := newUpdater(t, nil)
	updater.Check(t.Context())
	for range 2 {
		if err := updater.Download(); err != nil {
			t.Fatal(err)
		}
	}
	close(release.hold)
	if state := waitPhase(t, updater, PhaseReady); state.Percent != 100 {
		t.Errorf("percent = %d", state.Percent)
	}
	if got := release.downloads.Load(); got != 1 {
		t.Errorf("downloaded %d times", got)
	}
}

func TestDownloadRetry(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	release.breakFirst = true
	updater := newUpdater(t, nil)
	updater.Check(t.Context())
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	state := waitPhase(t, updater, PhaseFailed)
	if state.Message == "" || state.Latest != "2.0.4" {
		t.Errorf("state = %+v", state)
	}
	updater.check(t.Context(), false)
	if state := updater.State(); state.Phase != PhaseFailed {
		t.Errorf("an automatic check hid the failure: %+v", state)
	}
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)
}

func TestDownloadBeforeCheck(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	if err := newUpdater(t, nil).Download(); err == nil {
		t.Error("downloaded with nothing available")
	}
}

func TestInstallOnce(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	var pending []string
	updater := newUpdater(t, func(options *Options) {
		options.SetPending = func(version string) error {
			pending = append(pending, version)
			return nil
		}
	})
	if _, err := updater.Install(); err == nil {
		t.Error("installed with nothing downloaded")
	}
	updater.Check(t.Context())
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)

	installs := 0
	updater.install = func(Target, string, string) (func() error, error) {
		installs++
		return func() error { return nil }, nil
	}
	if relaunch, err := updater.Install(); err != nil || relaunch() != nil {
		t.Fatalf("install: %v", err)
	}
	if _, err := updater.Install(); err == nil {
		t.Error("installed twice")
	}
	if installs != 1 || len(pending) != 1 || pending[0] != "2.0.4" {
		t.Errorf("installs = %d, pending = %v", installs, pending)
	}
}

func TestInstallChangedFile(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	var pending string
	updater := newUpdater(t, func(options *Options) {
		options.SetPending = func(version string) error {
			pending = version
			return nil
		}
	})
	updater.install = func(Target, string, string) (func() error, error) {
		t.Error("installed a file changed after its download")
		return nil, nil
	}
	updater.Check(t.Context())
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)
	changed := append([]byte(nil), release.content...)
	changed[0] ^= 1
	if err := os.WriteFile(filepath.Join(updater.options.Directory, "mssh.zip"), changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := updater.Install(); err == nil {
		t.Error("no error")
	}
	if state := updater.State(); state.Phase != PhaseFailed || pending != "" {
		t.Errorf("state = %+v, pending = %q", state, pending)
	}
}

func TestPendingNotFinished(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	for _, tc := range []struct{ current, phase, message string }{
		{"2.0.3", PhaseFailed, "Update to 2.0.4 did not finish"},
		{"2.0.4", PhaseIdle, ""},
	} {
		cleared := false
		updater := newUpdater(t, func(options *Options) {
			options.Current = tc.current
			options.Pending = "2.0.4"
			options.SetPending = func(version string) error {
				cleared = version == ""
				return nil
			}
		})
		if state := updater.State(); state.Phase != tc.phase || state.Message != tc.message || !cleared {
			t.Errorf("running %s: state = %+v, cleared = %v", tc.current, state, cleared)
		}
	}
}

func TestPendingRetry(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	updater := newUpdater(t, func(options *Options) { options.Pending = "2.0.4" })
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)
}

func TestManualNeverDownloads(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	updater := newUpdater(t, func(options *Options) { options.Target = manual("Move mssh first.") })
	if state := updater.Check(t.Context()); !state.Manual || state.Message != "Move mssh first." {
		t.Errorf("state = %+v", state)
	}
	if err := updater.Download(); err == nil {
		t.Error("downloaded")
	}
	if got := release.downloads.Load(); got != 0 {
		t.Errorf("downloaded %d times", got)
	}
}

func TestDisabledWithoutKey(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	publicKey = ""
	if state := newUpdater(t, nil).Check(t.Context()); state.Phase != PhaseDisabled {
		t.Errorf("state = %+v", state)
	}
	if release.manifests.Load() != 0 {
		t.Error("asked for a manifest it could never verify")
	}
}

func TestAutomaticChecks(t *testing.T) {
	previousDelay, previousTick, previousEvery := firstCheckAfter, tickEvery, checkEvery
	firstCheckAfter, tickEvery, checkEvery = 5*time.Millisecond, 5*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { firstCheckAfter, tickEvery, checkEvery = previousDelay, previousTick, previousEvery })

	release := newRelease(t, "2.0.4", "test")
	updater := newUpdater(t, nil)
	time.Sleep(100 * time.Millisecond)
	if got := release.manifests.Load(); got != 0 {
		t.Errorf("checked %d times while turned off", got)
	}
	updater.SetAutomatic(true)
	waitPhase(t, updater, PhaseAvailable)
	for range 100 {
		if release.manifests.Load() >= 2 {
			updater.Stop()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("never checked again")
	updater.Stop()
}

func readyUpdater(t *testing.T, directory string) *Updater {
	t.Helper()
	updater := newUpdater(t, func(options *Options) { options.Directory = directory })
	updater.Check(t.Context())
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)
	return updater
}

func TestSecondWindowLeavesTheFirstAlone(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	directory := filepath.Join(t.TempDir(), "update")
	first := readyUpdater(t, directory)
	stage := filepath.Join(t.TempDir(), ".mssh-update-1")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	second := newUpdater(t, func(options *Options) {
		options.Directory = directory
		options.Target.Path = filepath.Join(filepath.Dir(stage), "mssh.app")
		options.Pending = "2.0.4"
		options.SetPending = func(string) error {
			t.Error("the second window touched the pending version")
			return nil
		}
	})
	if state := second.State(); state.Phase != PhaseIdle {
		t.Errorf("second window: %+v", state)
	}
	if _, err := os.Stat(stage); err != nil {
		t.Errorf("the second window removed a stage in use: %v", err)
	}
	second.Check(t.Context())
	if err := second.Download(); err == nil {
		t.Error("two windows downloaded at once")
	}
	if state := second.State(); state.Phase != PhaseAvailable {
		t.Errorf("second window after refusing: %+v", state)
	}

	first.install = func(Target, string, string) (func() error, error) {
		return func() error { return nil }, nil
	}
	if _, err := first.Install(); err != nil {
		t.Errorf("first window: %v", err)
	}
}

func TestFailureFreesTheOtherWindow(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	release.breakFirst = true
	directory := filepath.Join(t.TempDir(), "update")
	first := newUpdater(t, func(options *Options) { options.Directory = directory })
	first.Check(t.Context())
	if err := first.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, first, PhaseFailed)
	readyUpdater(t, directory)
}

func TestPostponedInstallRunsOnce(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	updater := readyUpdater(t, filepath.Join(t.TempDir(), "update"))
	installs, relaunches := 0, 0
	updater.install = func(Target, string, string) (func() error, error) {
		installs++
		if !updater.Installing() {
			t.Error("Installing() is false during the install")
		}
		return func() error { relaunches++; return nil }, nil
	}
	if _, err := updater.Install(); err != nil {
		t.Fatal(err)
	}
	if updater.Installing() {
		t.Error("Installing() stays true after the install, so the app could not quit")
	}
	updater.Postpone()
	if state := updater.State(); state.Phase != PhaseReady || state.Latest != "2.0.4" {
		t.Errorf("postponed: %+v", state)
	}
	relaunch, err := updater.Install()
	if err != nil || relaunch() != nil {
		t.Fatalf("second try: %v", err)
	}
	if installs != 1 || relaunches != 1 {
		t.Errorf("installs = %d, relaunches = %d", installs, relaunches)
	}
}

func TestFailedAutomaticCheckIsRetried(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	good := release.payload
	release.payload = []byte("<html>")
	updater := newUpdater(t, nil)
	updater.SetAutomatic(true)
	updater.check(t.Context(), false)
	if !updater.due() {
		t.Error("a failed check used up the day")
	}
	release.payload = good
	updater.check(t.Context(), false)
	if updater.due() {
		t.Error("due again right after a good check")
	}
}

func TestFailedCheckKeepsKnownUpdate(t *testing.T) {
	release := newRelease(t, "2.0.4", "test")
	updater := newUpdater(t, nil)
	updater.Check(t.Context())
	release.payload = []byte("<html>")
	state := updater.Check(t.Context())
	if state.Phase != PhaseAvailable || state.Latest != "2.0.4" || state.Message == "" {
		t.Errorf("state = %+v", state)
	}
	if err := updater.Download(); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, updater, PhaseReady)
}

func TestPendingHintForInstaller(t *testing.T) {
	newRelease(t, "2.0.4", "test")
	updater := newUpdater(t, func(options *Options) {
		options.Target.Kind = KindInstaller
		options.Pending = "2.0.4"
	})
	if message := updater.State().Message; !strings.Contains(message, "other mssh window") {
		t.Errorf("message = %q", message)
	}
}
