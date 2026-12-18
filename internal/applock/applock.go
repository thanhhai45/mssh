package applock

import (
	"errors"
	"sync"
	"time"

	"mssh/internal/vault"
)

const (
	tickInterval = 15 * time.Second
	sleepSlack   = 60 * time.Second
	freeAttempts = 5
	maxDelay     = 5 * time.Minute
)

var ErrTooSoon = errors.New("applock: too many wrong tries, wait before the next one")

type Vault interface {
	Lock()
	IsLocked() bool
	UnlockWithPassphrase(passphrase []byte) error
	UnlockWithRecoveryCode(code string) error
	CheckPassphrase(passphrase []byte) error
	HasDeviceSlot() (bool, error)
}

type State struct {
	Enabled    bool   `json:"enabled"`
	Locked     bool   `json:"locked"`
	Reason     string `json:"reason"`
	RetryAfter int64  `json:"retryAfter"`
}

type Settings struct {
	IdleMinutes int
	OnSleep     bool
}

var DefaultSettings = Settings{IdleMinutes: 15, OnSleep: true}

type Guard struct {
	mutex    sync.Mutex
	vault    Vault
	onChange func(State)
	now      func() time.Time

	enabled      bool
	reason       string
	settings     Settings
	failures     int
	retryAfter   time.Time
	lastActivity time.Time
	lastTick     time.Time

	stop chan struct{}
	done chan struct{}
}

func New(vault Vault, onChange func(State)) (*Guard, error) {
	return newGuard(vault, onChange, time.Now)
}

func newGuard(vault Vault, onChange func(State), now func() time.Time) (*Guard, error) {
	hasDevice, err := vault.HasDeviceSlot()
	if err != nil {
		return nil, err
	}
	at := now().Round(0)
	return &Guard{
		vault:        vault,
		onChange:     onChange,
		now:          now,
		enabled:      !hasDevice,
		settings:     DefaultSettings,
		lastActivity: at,
		lastTick:     at,
	}, nil
}

func (guard *Guard) State() State {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	return guard.stateLocked()
}

func (guard *Guard) Lock(reason string) {
	guard.mutex.Lock()
	state, changed := guard.lockLocked(reason)
	guard.mutex.Unlock()
	if changed {
		guard.notify(state)
	}
}

func (guard *Guard) Unlock(passphrase []byte) (State, error) {
	return guard.attempt(func() error {
		return guard.vault.UnlockWithPassphrase(passphrase)
	})
}

func (guard *Guard) UnlockWithRecovery(code string) (State, error) {
	return guard.attempt(func() error {
		return guard.vault.UnlockWithRecoveryCode(code)
	})
}

func (guard *Guard) CheckPassphrase(passphrase []byte) error {
	_, err := guard.attempt(func() error {
		return guard.vault.CheckPassphrase(passphrase)
	})
	return err
}

func (guard *Guard) ReportActivity() {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	guard.lastActivity = guard.now().Round(0)
}

func (guard *Guard) Configure(settings Settings) {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	guard.settings = settings
}

func (guard *Guard) attempt(try func() error) (State, error) {
	guard.mutex.Lock()
	state, changed, err := guard.attemptLocked(try)
	guard.mutex.Unlock()
	if changed {
		guard.notify(state)
	}
	return state, err
}

func (guard *Guard) attemptLocked(try func() error) (State, bool, error) {
	if guard.now().Before(guard.retryAfter) {
		return guard.stateLocked(), false, ErrTooSoon
	}

	wasLocked := guard.vault.IsLocked()
	err := try()
	switch {
	case err == nil:
		guard.failures = 0
		guard.retryAfter = time.Time{}
		guard.reason = ""
		guard.lastActivity = guard.now().Round(0)
	case errors.Is(err, vault.ErrWrongKey):
		guard.failures++
		guard.retryAfter = guard.now().Add(delayAfter(guard.failures))
	}
	return guard.stateLocked(), err == nil && wasLocked, err
}

func delayAfter(failures int) time.Duration {
	if failures <= freeAttempts {
		return 0
	}
	shift := failures - freeAttempts - 1
	if shift >= 9 {
		return maxDelay
	}
	return time.Second << shift
}

func (guard *Guard) Refresh() error {
	hasDevice, err := guard.vault.HasDeviceSlot()
	if err != nil {
		return err
	}
	guard.mutex.Lock()
	changed := guard.enabled == hasDevice
	guard.enabled = !hasDevice
	guard.lastActivity = guard.now().Round(0)
	state := guard.stateLocked()
	guard.mutex.Unlock()
	if changed {
		guard.notify(state)
	}
	return nil
}

func (guard *Guard) Start() {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	if guard.stop != nil {
		return
	}
	guard.stop = make(chan struct{})
	guard.done = make(chan struct{})
	at := guard.now().Round(0)
	guard.lastTick = at
	guard.lastActivity = at
	go guard.run(guard.stop, guard.done)
}

func (guard *Guard) Stop() {
	guard.mutex.Lock()
	stop, done := guard.stop, guard.done
	guard.stop, guard.done = nil, nil
	guard.mutex.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done
}

func (guard *Guard) run(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			guard.tick()
		}
	}
}

func (guard *Guard) tick() {
	guard.mutex.Lock()
	now := guard.now().Round(0)
	slept := now.Sub(guard.lastTick) > tickInterval+sleepSlack
	idle := guard.settings.IdleMinutes > 0 &&
		now.Sub(guard.lastActivity) >= time.Duration(guard.settings.IdleMinutes)*time.Minute
	guard.lastTick = now

	var state State
	changed := false
	if slept && guard.settings.OnSleep {
		state, changed = guard.lockLocked("sleep")
	} else if idle {
		state, changed = guard.lockLocked("idle")
	}
	guard.mutex.Unlock()
	if changed {
		guard.notify(state)
	}
}

func (guard *Guard) lockLocked(reason string) (State, bool) {
	if !guard.enabled || guard.vault.IsLocked() {
		return guard.stateLocked(), false
	}
	guard.vault.Lock()
	guard.reason = reason
	return guard.stateLocked(), true
}

func (guard *Guard) stateLocked() State {
	state := State{
		Enabled: guard.enabled,
		Locked:  guard.vault.IsLocked(),
		Reason:  guard.reason,
	}
	if guard.now().Before(guard.retryAfter) {
		state.RetryAfter = guard.retryAfter.UnixMilli()
	}
	return state
}

func (guard *Guard) notify(state State) {
	if guard.onChange != nil {
		guard.onChange(state)
	}
}
