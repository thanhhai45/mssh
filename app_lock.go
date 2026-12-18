package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mssh/internal/applock"
	"mssh/internal/vault"
)

const (
	lockIdleMinutesSetting = "lock.idleMinutes"
	lockOnSleepSetting     = "lock.onSleep"
	maxIdleMinutes         = 24 * 60
)

var (
	ErrAppLocked         = errors.New("mssh is locked")
	ErrAppLockOn         = errors.New("app lock is already on")
	ErrAppLockOff        = errors.New("app lock is off")
	ErrAppLockNotStarted = errors.New("app lock was not started: no passphrase and recovery code yet")
)

func (app *App) emitLock(state applock.State) {
	if app.appContext == nil {
		return
	}
	runtime.EventsEmit(app.appContext, "applock:changed", state)
}

func (app *App) loadLockSettings() applock.Settings {
	settings := applock.DefaultSettings
	if value, err := app.store.GetSetting(lockIdleMinutesSetting); err == nil {
		if minutes, err := strconv.Atoi(value); err == nil && minutes >= 0 && minutes <= maxIdleMinutes {
			settings.IdleMinutes = minutes
		}
	}
	if value, err := app.store.GetSetting(lockOnSleepSetting); err == nil {
		settings.OnSleep = value != "0"
	}
	return settings
}

func (app *App) requireUnlocked() error {
	state := app.lock.State()
	if state.Enabled && state.Locked {
		return ErrAppLocked
	}
	return nil
}

func (app *App) LockState() applock.State {
	return app.lock.State()
}

func (app *App) LockApp() {
	app.lock.Lock("manual")
}

func (app *App) UnlockApp(passphrase string) (applock.State, error) {
	secret := []byte(passphrase)
	defer clear(secret)
	return app.lock.Unlock(secret)
}

func (app *App) UnlockAppWithRecovery(code string) (applock.State, error) {
	return app.lock.UnlockWithRecovery(code)
}

func (app *App) ReportActivity() {
	app.lock.ReportActivity()
}

func (app *App) LockSlots() ([]vault.SlotInfo, error) {
	if err := app.requireUnlocked(); err != nil {
		return nil, err
	}
	return app.vault.ListSlots()
}

func (app *App) StartAppLock(passphrase string) (string, error) {
	if err := app.requireUnlocked(); err != nil {
		return "", err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if app.lock.State().Enabled {
		return "", ErrAppLockOn
	}
	if err := app.removeSlots(vault.KindPassphrase, vault.KindRecovery); err != nil {
		return "", err
	}
	secret := []byte(passphrase)
	defer clear(secret)
	if _, err := app.vault.AddPassphrase("Passphrase", secret); err != nil {
		return "", err
	}
	code, _, err := app.vault.AddRecoveryCode()
	if err != nil {
		return "", err
	}
	return code, nil
}

func (app *App) FinishAppLock() (applock.State, error) {
	if err := app.requireUnlocked(); err != nil {
		return applock.State{}, err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if app.lock.State().Enabled {
		return applock.State{}, ErrAppLockOn
	}
	passphrases, err := app.slotIDs(vault.KindPassphrase)
	if err != nil {
		return applock.State{}, err
	}
	codes, err := app.slotIDs(vault.KindRecovery)
	if err != nil {
		return applock.State{}, err
	}
	if len(passphrases) == 0 || len(codes) == 0 {
		return applock.State{}, ErrAppLockNotStarted
	}
	if err := app.removeSlots(vault.KindDevice); err != nil {
		return applock.State{}, err
	}
	if err := app.lock.Refresh(); err != nil {
		return applock.State{}, err
	}
	log.Printf("mssh: app lock: on")
	return app.lock.State(), nil
}

func (app *App) CancelAppLock() error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if app.lock.State().Enabled {
		return ErrAppLockOn
	}
	return app.removeSlots(vault.KindPassphrase, vault.KindRecovery)
}

func (app *App) ChangePassphrase(current string, next string) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if !app.lock.State().Enabled {
		return ErrAppLockOff
	}
	currentSecret := []byte(current)
	defer clear(currentSecret)
	nextSecret := []byte(next)
	defer clear(nextSecret)

	if err := app.lock.CheckPassphrase(currentSecret); err != nil {
		return err
	}
	old, err := app.slotIDs(vault.KindPassphrase)
	if err != nil {
		return err
	}
	if _, err := app.vault.AddPassphrase("Passphrase", nextSecret); err != nil {
		return err
	}
	return app.removeSlotIDs(old)
}

func (app *App) NewRecoveryCode(passphrase string) (string, error) {
	if err := app.requireUnlocked(); err != nil {
		return "", err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if !app.lock.State().Enabled {
		return "", ErrAppLockOff
	}
	secret := []byte(passphrase)
	defer clear(secret)
	if err := app.lock.CheckPassphrase(secret); err != nil {
		return "", err
	}
	old, err := app.slotIDs(vault.KindRecovery)
	if err != nil {
		return "", err
	}
	code, _, err := app.vault.AddRecoveryCode()
	if err != nil {
		return "", err
	}
	if err := app.removeSlotIDs(old); err != nil {
		return "", err
	}
	return code, nil
}

func (app *App) TurnOffAppLock(passphrase string) (applock.State, error) {
	if err := app.requireUnlocked(); err != nil {
		return applock.State{}, err
	}
	app.slotsMutex.Lock()
	defer app.slotsMutex.Unlock()

	if !app.lock.State().Enabled {
		return applock.State{}, ErrAppLockOff
	}
	secret := []byte(passphrase)
	defer clear(secret)
	if err := app.lock.CheckPassphrase(secret); err != nil {
		return applock.State{}, err
	}
	if _, err := app.vault.AddDeviceSlot(); err != nil {
		return applock.State{}, err
	}
	if err := app.removeSlots(vault.KindPassphrase, vault.KindRecovery); err != nil {
		return applock.State{}, err
	}
	if err := app.lock.Refresh(); err != nil {
		return applock.State{}, err
	}
	log.Printf("mssh: app lock: off")
	return app.lock.State(), nil
}

func (app *App) SetAutoLock(idleMinutes int, onSleep bool) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	if idleMinutes < 0 || idleMinutes > maxIdleMinutes {
		return fmt.Errorf("auto-lock: %d minutes is out of range", idleMinutes)
	}
	onSleepValue := "0"
	if onSleep {
		onSleepValue = "1"
	}
	if err := app.store.SetSetting(lockIdleMinutesSetting, strconv.Itoa(idleMinutes)); err != nil {
		return err
	}
	if err := app.store.SetSetting(lockOnSleepSetting, onSleepValue); err != nil {
		return err
	}
	app.lock.Configure(applock.Settings{IdleMinutes: idleMinutes, OnSleep: onSleep})
	return nil
}

func (app *App) dropUnfinishedLock() error {
	if app.lock.State().Enabled {
		return nil
	}
	ids, err := app.slotIDs(vault.KindPassphrase, vault.KindRecovery)
	if err != nil || len(ids) == 0 {
		return err
	}
	log.Printf("mssh: app lock: removing %d slots left by a turn-on that did not finish", len(ids))
	return app.removeSlotIDs(ids)
}

func (app *App) slotIDs(kinds ...string) ([]string, error) {
	slots, err := app.vault.ListSlots()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, slot := range slots {
		for _, kind := range kinds {
			if slot.Kind == kind {
				ids = append(ids, slot.ID)
			}
		}
	}
	return ids, nil
}

func (app *App) removeSlots(kinds ...string) error {
	ids, err := app.slotIDs(kinds...)
	if err != nil {
		return err
	}
	return app.removeSlotIDs(ids)
}

func (app *App) removeSlotIDs(ids []string) error {
	for _, id := range ids {
		if err := app.vault.RemoveSlot(id); err != nil {
			return err
		}
	}
	return nil
}
