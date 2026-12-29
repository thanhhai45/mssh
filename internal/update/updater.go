package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	PhaseDisabled    = "disabled"
	PhaseIdle        = "idle"
	PhaseChecking    = "checking"
	PhaseAvailable   = "available"
	PhaseDownloading = "downloading"
	PhaseReady       = "ready"
	PhaseInstalling  = "installing"
	PhaseFailed      = "failed"
)

const (
	manifestLimit = 64 * 1024
	manifestWait  = 20 * time.Second
)

var (
	firstCheckAfter = 5 * time.Second
	tickEvery       = time.Hour
	checkEvery      = 24 * time.Hour
)

var errOtherWindow = errors.New("another mssh window is already updating")

var errNothingToInstall = errors.New("there is no update ready to install")

type State struct {
	Phase    string `json:"phase"`
	Current  string `json:"current"`
	Latest   string `json:"latest"`
	Percent  int    `json:"percent"`
	Manual   bool   `json:"manual"`
	Message  string `json:"message"`
	NotesURL string `json:"notesUrl"`
}

type Options struct {
	Current    string
	Target     Target
	Directory  string
	Emit       func(State)
	Pending    string
	SetPending func(version string) error
}

type Updater struct {
	options Options
	client  *http.Client
	install func(target Target, file string, sum string) (func() error, error)

	ctx    context.Context
	cancel context.CancelFunc
	loop   sync.WaitGroup

	mutex     sync.Mutex
	state     State
	manifest  Manifest
	ready     string
	relaunch  func() error
	busy      bool
	lock      *os.File
	automatic bool
	lastCheck time.Time
}

func New(options Options) *Updater {
	ctx, cancel := context.WithCancel(context.Background())
	return &Updater{
		options: options,
		client:  &http.Client{},
		install: install,
		ctx:     ctx,
		cancel:  cancel,
		state:   State{Phase: PhaseDisabled, Current: options.Current},
	}
}

func (updater *Updater) State() State {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	return updater.state
}

func (updater *Updater) publish(next State) {
	next.Current = updater.options.Current
	if next.Latest != "" {
		next.NotesURL = NotesURL(next.Latest)
	}
	updater.state = next
	updater.options.Emit(next)
}

func (updater *Updater) Start(automatic bool) {
	if publicKey == "" {
		return
	}

	updater.mutex.Lock()
	updater.automatic = automatic
	first := State{Phase: PhaseIdle}
	if err := updater.acquire(); err == nil {
		cleanUp(updater.options.Target)
		if err := os.RemoveAll(updater.options.Directory); err != nil {
			log.Printf("mssh: update: %v", err)
		}
		first = updater.firstState()
		updater.release()
	}
	updater.publish(first)
	updater.mutex.Unlock()

	updater.loop.Go(updater.run)
}

func (updater *Updater) acquire() error {
	if updater.lock != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(updater.options.Directory), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(updater.options.Directory+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		return errOtherWindow
	}
	updater.lock = file
	return nil
}

func (updater *Updater) release() {
	if updater.lock != nil {
		_ = updater.lock.Close()
		updater.lock = nil
	}
}

func (updater *Updater) firstState() State {
	pending := updater.options.Pending
	if pending == "" {
		return State{Phase: PhaseIdle}
	}
	if err := updater.options.SetPending(""); err != nil {
		log.Printf("mssh: update: %v", err)
	}
	if newer, err := Newer(pending, updater.options.Current); err != nil || !newer {
		return State{Phase: PhaseIdle}
	}
	message := "Update to " + pending + " did not finish"
	if updater.options.Target.Kind == KindInstaller {
		message += ". Close every other mssh window, then try again"
	}
	return State{Phase: PhaseFailed, Latest: pending, Message: message}
}

func (updater *Updater) Stop() {
	updater.cancel()
	updater.loop.Wait()
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.release()
}

func (updater *Updater) SetAutomatic(on bool) {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.automatic = on
}

func (updater *Updater) run() {
	timer := time.NewTimer(firstCheckAfter)
	defer timer.Stop()
	for {
		select {
		case <-updater.ctx.Done():
			return
		case <-timer.C:
		}
		if updater.due() {
			updater.check(updater.ctx, false)
		}
		timer.Reset(tickEvery)
	}
}

func (updater *Updater) due() bool {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	return updater.automatic && time.Now().Round(0).Sub(updater.lastCheck) >= checkEvery
}

func (updater *Updater) Check(ctx context.Context) State {
	return updater.check(ctx, true)
}

func (updater *Updater) mayCheck(asked bool) bool {
	switch updater.state.Phase {
	case PhaseIdle, PhaseAvailable, PhaseChecking:
		return true
	case PhaseFailed:
		return asked || updater.state.Latest == ""
	default:
		return false
	}
}

func (updater *Updater) check(ctx context.Context, asked bool) State {
	updater.mutex.Lock()
	if !updater.mayCheck(asked) {
		defer updater.mutex.Unlock()
		return updater.state
	}
	known := updater.state
	if asked {
		updater.publish(State{Phase: PhaseChecking})
	}
	updater.mutex.Unlock()

	manifest, err := updater.fetchManifest(ctx)
	newer := false
	if err == nil {
		newer, err = Newer(manifest.Version, updater.options.Current)
	}

	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	if !updater.mayCheck(asked) {
		return updater.state
	}
	if err == nil {
		updater.lastCheck = time.Now().Round(0)
	}
	switch {
	case err != nil:
		log.Printf("mssh: update check: %v", err)
		switch {
		case asked && known.Phase == PhaseAvailable:
			if !known.Manual {
				known.Message = explain(err)
			}
			updater.publish(known)
		case asked:
			updater.publish(State{Phase: PhaseFailed, Message: explain(err)})
		}
	case !newer:
		updater.publish(State{Phase: PhaseIdle})
	default:
		updater.manifest = manifest
		updater.publish(updater.available(manifest))
	}
	return updater.state
}

func (updater *Updater) available(manifest Manifest) State {
	state := State{Phase: PhaseAvailable, Latest: manifest.Version}
	if updater.options.Target.Kind == KindManual {
		state.Manual, state.Message = true, updater.options.Target.Reason
	} else if _, found := manifest.Files[updater.options.Target.Key]; !found {
		state.Manual, state.Message = true, "This release has no automatic update for your system."
	}
	return state
}

func (updater *Updater) fetchManifest(ctx context.Context) (Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, manifestWait)
	defer cancel()
	latest := baseURL + "/latest/download/"
	payload, err := fetch(ctx, updater.client, latest+ManifestName, manifestLimit)
	if err != nil {
		return Manifest{}, err
	}
	signature, err := fetch(ctx, updater.client, latest+SignatureName, manifestLimit)
	if err != nil {
		return Manifest{}, err
	}
	return Verify(payload, signature, publicKey)
}

func (updater *Updater) Download() error {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	state := updater.state
	switch {
	case state.Phase == PhaseDownloading || state.Phase == PhaseReady:
		return nil
	case state.Phase != PhaseAvailable && state.Phase != PhaseFailed, state.Latest == "":
		return errors.New("there is no update to download")
	case state.Manual:
		return errors.New(state.Message)
	}
	if err := updater.acquire(); err != nil {
		return err
	}
	updater.publish(State{Phase: PhaseDownloading, Latest: state.Latest})
	updater.loop.Go(updater.downloadLatest)
	return nil
}

func (updater *Updater) downloadLatest() {
	updater.mutex.Lock()
	manifest := updater.manifest
	latest := updater.state.Latest
	updater.mutex.Unlock()

	if manifest.Version == "" {
		fetched, err := updater.fetchManifest(updater.ctx)
		if err == nil {
			var newer bool
			if newer, err = Newer(fetched.Version, updater.options.Current); err == nil && !newer {
				err = errors.New("there is no newer version to download")
			}
		}
		if err != nil {
			updater.fail(latest, err)
			return
		}
		manifest = fetched
		latest = manifest.Version
		updater.mutex.Lock()
		updater.manifest = manifest
		if state := updater.available(manifest); state.Manual {
			updater.release()
			updater.publish(state)
			updater.mutex.Unlock()
			return
		}
		updater.publish(State{Phase: PhaseDownloading, Latest: latest})
		updater.mutex.Unlock()
	}

	file := manifest.Files[updater.options.Target.Key]
	if err := os.MkdirAll(updater.options.Directory, 0o700); err != nil {
		updater.fail(latest, err)
		return
	}
	percent := 0
	path, err := download(updater.ctx, updater.client, manifest.FileURL(file), file, updater.options.Directory, func(done int64) {
		if now := int(min(done*100/file.Size, 100)); now != percent {
			percent = now
			updater.mutex.Lock()
			updater.publish(State{Phase: PhaseDownloading, Latest: latest, Percent: now})
			updater.mutex.Unlock()
		}
	})
	if err != nil {
		updater.fail(latest, err)
		return
	}
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.ready = path
	updater.publish(State{Phase: PhaseReady, Latest: latest, Percent: 100})
}

func (updater *Updater) fail(latest string, err error) {
	log.Printf("mssh: update: %v", err)
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.manifest = Manifest{}
	updater.relaunch = nil
	updater.release()
	updater.publish(State{Phase: PhaseFailed, Latest: latest, Message: explain(err)})
}

func (updater *Updater) Install() (func() error, error) {
	updater.mutex.Lock()
	if updater.state.Phase != PhaseReady {
		updater.mutex.Unlock()
		return nil, errNothingToInstall
	}
	path, latest, relaunch := updater.ready, updater.manifest.Version, updater.relaunch
	file := updater.manifest.Files[updater.options.Target.Key]
	updater.publish(State{Phase: PhaseInstalling, Latest: latest})
	updater.busy = relaunch == nil
	updater.mutex.Unlock()

	if relaunch != nil {
		return relaunch, nil
	}
	defer func() {
		updater.mutex.Lock()
		defer updater.mutex.Unlock()
		updater.busy = false
	}()

	if err := checkFile(path, file); err != nil {
		updater.fail(latest, err)
		return nil, err
	}
	if err := updater.options.SetPending(latest); err != nil {
		updater.fail(latest, err)
		return nil, err
	}
	start, err := updater.install(updater.options.Target, path, file.SHA256)
	if err != nil {
		if clearErr := updater.options.SetPending(""); clearErr != nil {
			log.Printf("mssh: update: %v", clearErr)
		}
		updater.fail(latest, err)
		return nil, err
	}
	relaunch = func() error {
		err := start()
		if err != nil {
			log.Printf("mssh: update: %v", err)
			err = errors.New("mssh could not restart itself. Quit it and open it again")
			if updater.options.Target.Kind == KindInstaller {
				err = errors.New("the installer could not be started")
			}
			updater.fail(latest, err)
		}
		return err
	}
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.relaunch = relaunch
	return relaunch, nil
}

func (updater *Updater) Postpone() {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	if updater.state.Phase == PhaseInstalling && updater.relaunch != nil {
		updater.publish(State{Phase: PhaseReady, Latest: updater.state.Latest, Percent: 100})
	}
}

func (updater *Updater) Installing() bool {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	return updater.busy
}

func checkFile(path string, file File) error {
	opened, err := os.Open(filepath.Clean(path))
	if err != nil {
		return errors.New("the downloaded update is gone")
	}
	defer func() { _ = opened.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, opened); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), file.SHA256) {
		return errors.New("the downloaded update was changed on disk")
	}
	return nil
}

func explain(err error) string {
	var unreachable *url.Error
	switch {
	case errors.Is(err, ErrBadSignature):
		return "The update information could not be verified"
	case errors.As(err, &unreachable), errors.Is(err, context.DeadlineExceeded):
		return "Could not reach GitHub"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "The connection was lost during the download"
	}
	message := fmt.Sprint(err)
	return strings.ToUpper(message[:1]) + message[1:]
}
