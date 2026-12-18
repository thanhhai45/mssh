package main

import (
	"errors"
	"path/filepath"
	"testing"

	"mssh/internal/applock"
	"mssh/internal/session"
	"mssh/internal/store"
	"mssh/internal/vault"
)

const testPassphrase = "correct horse battery staple"

func savePassword(t *testing.T, app *App) string {
	t.Helper()
	workspace, err := app.store.CreateWorkspace(store.WorkspaceInput{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := app.store.CreateConnection(workspace.ID, store.ConnectionInput{
		Name: "web-1", Kind: store.KindSSH, Target: "10.0.0.1", Username: "deploy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.secrets.Set(connection.ID, "hunter2"); err != nil {
		t.Fatal(err)
	}
	return connection.ID
}

func newLockApp(t *testing.T) (*App, *vault.MemoryDeviceKey) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mssh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	device := vault.NewMemoryDeviceKey()
	secretsVault := vault.New(st, device)
	if err := secretsVault.Initialize(); err != nil {
		t.Fatal(err)
	}
	st.UseSealer(secretsVault)

	app, err := NewApp(st, st.ConnectionPasswords(), session.NewManager(st), secretsVault)
	if err != nil {
		t.Fatal(err)
	}
	return app, device
}

func kinds(t *testing.T, app *App) map[string]int {
	t.Helper()
	slots, err := app.vault.ListSlots()
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, slot := range slots {
		count[slot.Kind]++
	}
	return count
}

func turnOn(t *testing.T, app *App) string {
	t.Helper()
	code, err := app.StartAppLock(testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.FinishAppLock(); err != nil {
		t.Fatal(err)
	}
	return code
}

func TestTurnOnLockAndUnlock(t *testing.T) {
	app, device := newLockApp(t)
	connectionID := savePassword(t, app)

	code := turnOn(t, app)
	if got := kinds(t, app); got[vault.KindDevice] != 0 || got[vault.KindPassphrase] != 1 || got[vault.KindRecovery] != 1 {
		t.Fatalf("slots after turning on: %v", got)
	}
	if _, err := device.Load(); !errors.Is(err, vault.ErrNoDeviceKey) {
		t.Errorf("device key still there: %v", err)
	}

	app.LockApp()
	if err := app.WriteToSession("any", "ls\n"); !errors.Is(err, ErrAppLocked) {
		t.Errorf("WriteToSession while locked: %v", err)
	}
	if _, err := app.LockSlots(); !errors.Is(err, ErrAppLocked) {
		t.Errorf("LockSlots while locked: %v", err)
	}

	if _, err := app.UnlockApp("wrong passphrase!"); !errors.Is(err, vault.ErrWrongKey) {
		t.Errorf("wrong passphrase: %v", err)
	}
	state, err := app.UnlockAppWithRecovery(code)
	if err != nil || state.Locked {
		t.Fatalf("recovery code: state = %+v, err = %v", state, err)
	}
	if password, err := app.secrets.Get(connectionID); err != nil || password != "hunter2" {
		t.Errorf("saved password after unlock: %q, %v", password, err)
	}
}

func TestCancelAndLeftovers(t *testing.T) {
	app, _ := newLockApp(t)

	if _, err := app.StartAppLock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	if err := app.CancelAppLock(); err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, app); got[vault.KindDevice] != 1 || len(got) != 1 {
		t.Fatalf("slots after cancel: %v", got)
	}
	if _, err := app.FinishAppLock(); !errors.Is(err, ErrAppLockNotStarted) {
		t.Errorf("finish without start: %v", err)
	}

	if _, err := app.StartAppLock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := app.StartAppLock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, app); got[vault.KindPassphrase] != 1 || got[vault.KindRecovery] != 1 || got[vault.KindDevice] != 1 {
		t.Fatalf("slots after starting twice: %v", got)
	}
	if app.lock.State().Enabled {
		t.Error("app lock on before finish")
	}
}

func TestChangePassphraseNewCodeTurnOff(t *testing.T) {
	app, device := newLockApp(t)
	connectionID := savePassword(t, app)
	oldCode := turnOn(t, app)

	const nextPassphrase = "a different long passphrase"
	if err := app.ChangePassphrase("wrong passphrase!", nextPassphrase); !errors.Is(err, vault.ErrWrongKey) {
		t.Errorf("change with wrong passphrase: %v", err)
	}
	if err := app.ChangePassphrase(testPassphrase, nextPassphrase); err != nil {
		t.Fatal(err)
	}
	newCode, err := app.NewRecoveryCode(nextPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, app); got[vault.KindPassphrase] != 1 || got[vault.KindRecovery] != 1 {
		t.Fatalf("slots after change and new code: %v", got)
	}

	app.LockApp()
	if _, err := app.UnlockApp(testPassphrase); !errors.Is(err, vault.ErrWrongKey) {
		t.Errorf("old passphrase still opens: %v", err)
	}
	if _, err := app.UnlockAppWithRecovery(oldCode); !errors.Is(err, vault.ErrWrongKey) {
		t.Errorf("old recovery code still opens: %v", err)
	}
	if _, err := app.UnlockAppWithRecovery(newCode); err != nil {
		t.Fatal(err)
	}

	state, err := app.TurnOffAppLock(nextPassphrase)
	if err != nil || state.Enabled || state.Locked {
		t.Fatalf("turn off: state = %+v, err = %v", state, err)
	}
	if got := kinds(t, app); got[vault.KindDevice] != 1 || len(got) != 1 {
		t.Fatalf("slots after turning off: %v", got)
	}

	app.vault.Lock()
	if err := app.vault.UnlockWithDevice(); err != nil {
		t.Fatalf("device key after turning off: %v", err)
	}
	if _, err := device.Load(); err != nil {
		t.Fatal(err)
	}
	if password, err := app.secrets.Get(connectionID); err != nil || password != "hunter2" {
		t.Errorf("saved password after turning off: %q, %v", password, err)
	}
}

func TestUnfinishedTurnOnIsDropped(t *testing.T) {
	app, _ := newLockApp(t)
	if _, err := app.StartAppLock(testPassphrase); err != nil {
		t.Fatal(err)
	}

	again, err := NewApp(app.store, app.secrets, app.sessions, app.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, again); got[vault.KindDevice] != 1 || len(got) != 1 {
		t.Fatalf("slots after a restart in the middle of turning on: %v", got)
	}

	turnOn(t, again)
	third, err := NewApp(again.store, again.secrets, again.sessions, again.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, third); got[vault.KindPassphrase] != 1 || got[vault.KindRecovery] != 1 || got[vault.KindDevice] != 0 {
		t.Fatalf("slots after a restart with app lock on: %v", got)
	}
}

func TestSecurityChecksCountWrongTries(t *testing.T) {
	app, _ := newLockApp(t)
	turnOn(t, app)

	for try := 1; try <= 6; try++ {
		if _, err := app.NewRecoveryCode("not the passphrase"); !errors.Is(err, vault.ErrWrongKey) {
			t.Fatalf("try %d: %v", try, err)
		}
	}
	if err := app.ChangePassphrase(testPassphrase, "another long passphrase"); !errors.Is(err, applock.ErrTooSoon) {
		t.Errorf("change passphrase right after six wrong tries: %v", err)
	}
	if _, err := app.TurnOffAppLock(testPassphrase); !errors.Is(err, applock.ErrTooSoon) {
		t.Errorf("turn off right after six wrong tries: %v", err)
	}
	if !app.LockState().Enabled {
		t.Error("app lock turned off while it had to wait")
	}
}

func TestLockAppDoesNothingWhileOff(t *testing.T) {
	app, _ := newLockApp(t)
	app.LockApp()
	if app.vault.IsLocked() {
		t.Error("vault locked although app lock is off")
	}
	if err := app.ChangePassphrase(testPassphrase, "another long passphrase"); !errors.Is(err, ErrAppLockOff) {
		t.Errorf("change passphrase while off: %v", err)
	}
}

func TestAutoLockSettings(t *testing.T) {
	app, _ := newLockApp(t)
	if err := app.SetAutoLock(-1, true); err == nil {
		t.Error("negative minutes accepted")
	}
	if err := app.SetAutoLock(30, false); err != nil {
		t.Fatal(err)
	}
	settings := app.loadLockSettings()
	if settings.IdleMinutes != 30 || settings.OnSleep {
		t.Errorf("settings read back: %+v", settings)
	}
}
