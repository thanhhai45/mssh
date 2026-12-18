package applock

import (
	"errors"
	"testing"
	"time"

	"mssh/internal/vault"
)

const (
	rightPassphrase = "correct horse battery"
	rightCode       = "ABCD-EFGH"
)

type fakeVault struct {
	locked    bool
	hasDevice bool
	tries     int
}

func (fake *fakeVault) Lock()          { fake.locked = true }
func (fake *fakeVault) IsLocked() bool { return fake.locked }

func (fake *fakeVault) UnlockWithPassphrase(passphrase []byte) error {
	return fake.open(string(passphrase) == rightPassphrase)
}

func (fake *fakeVault) UnlockWithRecoveryCode(code string) error {
	return fake.open(code == rightCode)
}

func (fake *fakeVault) CheckPassphrase(passphrase []byte) error {
	fake.tries++
	if string(passphrase) != rightPassphrase {
		return vault.ErrWrongKey
	}
	return nil
}

func (fake *fakeVault) HasDeviceSlot() (bool, error) { return fake.hasDevice, nil }

func (fake *fakeVault) open(right bool) error {
	fake.tries++
	if !right {
		return vault.ErrWrongKey
	}
	fake.locked = false
	return nil
}

type clock struct{ at time.Time }

func (clock *clock) now() time.Time { return clock.at }

type fixture struct {
	guard   *Guard
	vault   *fakeVault
	clock   *clock
	changes []State
}

func newFixture(t *testing.T, enabled bool) *fixture {
	t.Helper()
	fix := &fixture{
		vault: &fakeVault{hasDevice: !enabled},
		clock: &clock{at: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)},
	}
	guard, err := newGuard(fix.vault, func(state State) {
		fix.changes = append(fix.changes, state)
	}, fix.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	fix.guard = guard
	return fix
}

func (fix *fixture) wait(duration time.Duration) {
	for passed := time.Duration(0); passed < duration; passed += tickInterval {
		fix.clock.at = fix.clock.at.Add(tickInterval)
		fix.guard.tick()
	}
}

func TestDelayDoublesUpToFiveMinutes(t *testing.T) {
	cases := map[int]time.Duration{
		1: 0, 5: 0, 6: time.Second, 7: 2 * time.Second, 8: 4 * time.Second,
		14: 256 * time.Second, 15: maxDelay, 100: maxDelay,
	}
	for failures, want := range cases {
		if got := delayAfter(failures); got != want {
			t.Errorf("delayAfter(%d) = %v, want %v", failures, got, want)
		}
	}
}

func TestWrongTriesMustWait(t *testing.T) {
	fix := newFixture(t, true)
	fix.guard.Lock("manual")

	for try := 1; try <= 5; try++ {
		state, err := fix.guard.Unlock([]byte("wrong"))
		if !errors.Is(err, vault.ErrWrongKey) || state.RetryAfter != 0 {
			t.Fatalf("try %d: state = %+v, err = %v", try, state, err)
		}
	}

	state, err := fix.guard.Unlock([]byte("wrong"))
	if !errors.Is(err, vault.ErrWrongKey) {
		t.Fatalf("try 6: err = %v", err)
	}
	if want := fix.clock.at.Add(time.Second).UnixMilli(); state.RetryAfter != want {
		t.Errorf("try 6: RetryAfter = %d, want %d", state.RetryAfter, want)
	}

	triesBefore := fix.vault.tries
	if _, err := fix.guard.UnlockWithRecovery(rightCode); !errors.Is(err, ErrTooSoon) {
		t.Errorf("before the wait is over: err = %v, want ErrTooSoon", err)
	}
	if fix.vault.tries != triesBefore {
		t.Error("the vault was asked before the wait was over")
	}

	fix.clock.at = fix.clock.at.Add(time.Second)
	state, err = fix.guard.Unlock([]byte(rightPassphrase))
	if err != nil || state.Locked || state.RetryAfter != 0 {
		t.Fatalf("right passphrase: state = %+v, err = %v", state, err)
	}

	fix.guard.Lock("manual")
	if state, _ := fix.guard.Unlock([]byte("wrong")); state.RetryAfter != 0 {
		t.Error("the count of wrong tries did not start again after a right one")
	}
}

func TestCheckSharesTheWrongTryCount(t *testing.T) {
	fix := newFixture(t, true)

	for try := 1; try <= freeAttempts+1; try++ {
		if err := fix.guard.CheckPassphrase([]byte("wrong")); !errors.Is(err, vault.ErrWrongKey) {
			t.Fatalf("try %d: err = %v", try, err)
		}
	}

	triesBefore := fix.vault.tries
	if err := fix.guard.CheckPassphrase([]byte(rightPassphrase)); !errors.Is(err, ErrTooSoon) {
		t.Errorf("check before the wait is over: err = %v, want ErrTooSoon", err)
	}
	fix.guard.Lock("manual")
	if _, err := fix.guard.Unlock([]byte(rightPassphrase)); !errors.Is(err, ErrTooSoon) {
		t.Errorf("unlock before the wait is over: err = %v, want ErrTooSoon", err)
	}
	if fix.vault.tries != triesBefore {
		t.Error("the vault was asked before the wait was over")
	}

	fix.clock.at = fix.clock.at.Add(time.Second)
	if _, err := fix.guard.Unlock([]byte(rightPassphrase)); err != nil {
		t.Fatal(err)
	}
	changes := len(fix.changes)
	if err := fix.guard.CheckPassphrase([]byte(rightPassphrase)); err != nil {
		t.Fatal(err)
	}
	if state := fix.guard.State(); state.Locked || state.RetryAfter != 0 {
		t.Errorf("after a right check: state = %+v", state)
	}
	if len(fix.changes) != changes {
		t.Error("a check sent a change")
	}
}

func TestIdleLocks(t *testing.T) {
	fix := newFixture(t, true)

	fix.wait(14 * time.Minute)
	fix.guard.ReportActivity()
	fix.wait(14 * time.Minute)
	if fix.guard.State().Locked {
		t.Fatal("locked although there was activity 14 minutes ago")
	}

	fix.wait(time.Minute)
	if state := fix.guard.State(); !state.Locked || state.Reason != "idle" {
		t.Fatalf("after 15 idle minutes: state = %+v", state)
	}
}

func TestSleepLocks(t *testing.T) {
	fix := newFixture(t, true)
	fix.wait(time.Minute)
	fix.clock.at = fix.clock.at.Add(10 * time.Minute)
	fix.guard.tick()
	if state := fix.guard.State(); !state.Locked || state.Reason != "sleep" {
		t.Fatalf("after a 10-minute gap between ticks: state = %+v", state)
	}

	fix = newFixture(t, true)
	fix.guard.Configure(Settings{IdleMinutes: 0, OnSleep: false})
	fix.clock.at = fix.clock.at.Add(10 * time.Minute)
	fix.guard.tick()
	if fix.guard.State().Locked {
		t.Error("locked on sleep with OnSleep off")
	}
}

func TestNeverLocksWhenAppLockIsOff(t *testing.T) {
	fix := newFixture(t, false)
	fix.guard.Lock("manual")
	fix.wait(time.Hour)
	fix.clock.at = fix.clock.at.Add(time.Hour)
	fix.guard.tick()
	if fix.vault.locked || len(fix.changes) != 0 {
		t.Errorf("locked = %v, changes = %+v", fix.vault.locked, fix.changes)
	}
}

func TestOnChangeOncePerChange(t *testing.T) {
	fix := newFixture(t, true)

	fix.guard.Lock("manual")
	fix.guard.Lock("manual")
	_, _ = fix.guard.Unlock([]byte("wrong"))
	for try := 1; try <= 2; try++ {
		if _, err := fix.guard.Unlock([]byte(rightPassphrase)); err != nil {
			t.Fatalf("right passphrase, try %d: %v", try, err)
		}
	}
	if len(fix.changes) != 2 || !fix.changes[0].Locked || fix.changes[1].Locked {
		t.Fatalf("lock, unlock: changes = %+v", fix.changes)
	}

	if err := fix.guard.Refresh(); err != nil {
		t.Fatal(err)
	}
	fix.vault.hasDevice = true
	if err := fix.guard.Refresh(); err != nil {
		t.Fatal(err)
	}
	if len(fix.changes) != 3 || fix.changes[2].Enabled {
		t.Fatalf("turning app lock off: changes = %+v", fix.changes)
	}
}

func TestStartAndStop(t *testing.T) {
	fix := newFixture(t, true)
	fix.guard.Start()
	fix.guard.Start()
	fix.guard.Stop()
	fix.guard.Stop()
}
