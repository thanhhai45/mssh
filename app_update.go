package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mssh/internal/files"
	"mssh/internal/update"
)

const (
	updateAutoSetting    = "update.auto"
	updatePendingSetting = "update.pending"
)

//go:embed wails.json
var projectFile []byte

type UpdateBlockers struct {
	Sessions  int `json:"sessions"`
	Transfers int `json:"transfers"`
}

func productVersion() string {
	var project struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(projectFile, &project); err != nil {
		log.Printf("mssh: version: %v", err)
	}
	return project.Info.ProductVersion
}

func (app *App) newUpdater() *update.Updater {
	pending, err := app.store.GetSetting(updatePendingSetting)
	if err != nil {
		pending = ""
	}
	directory, err := os.UserCacheDir()
	if err != nil {
		directory = os.TempDir()
	}
	return update.New(update.Options{
		Current:    productVersion(),
		Target:     update.Detect(),
		Directory:  filepath.Join(directory, "mssh", "update"),
		Emit:       app.emitUpdate,
		Pending:    pending,
		SetPending: app.setPendingUpdate,
	})
}

func (app *App) startUpdates(ctx context.Context) {
	if runtime.Environment(ctx).BuildType == "dev" {
		return
	}
	app.updates.Start(app.UpdateAutomatic())
}

func (app *App) emitUpdate(state update.State) {
	if app.appContext == nil {
		return
	}
	runtime.EventsEmit(app.appContext, "update:changed", state)
}

func (app *App) setPendingUpdate(version string) error {
	if version == "" {
		return app.store.DeleteSetting(updatePendingSetting)
	}
	return app.store.SetSetting(updatePendingSetting, version)
}

func (app *App) UpdateState() update.State {
	return app.updates.State()
}

func (app *App) CheckForUpdate() update.State {
	return app.updates.Check(app.appContext)
}

func (app *App) DownloadUpdate() error {
	return app.updates.Download()
}

func (app *App) UpdateBlockers() UpdateBlockers {
	blockers := UpdateBlockers{Sessions: app.sessions.Count()}
	for _, transfer := range app.transfers.List() {
		if transfer.State == files.TransferRunning {
			blockers.Transfers++
		}
	}
	return blockers
}

func (app *App) InstallUpdate(accepted UpdateBlockers) (bool, error) {
	if err := app.requireUnlocked(); err != nil {
		return false, err
	}
	relaunch, err := app.updates.Install()
	if err != nil {
		return false, err
	}
	if open := app.UpdateBlockers(); open.Sessions > accepted.Sessions || open.Transfers > accepted.Transfers {
		app.updates.Postpone()
		return false, nil
	}
	if err := relaunch(); err != nil {
		return false, err
	}
	runtime.Quit(app.appContext)
	return true, nil
}

func (app *App) beforeClose(context.Context) bool {
	return app.updates.Installing()
}

func (app *App) UpdateAutomatic() bool {
	value, err := app.store.GetSetting(updateAutoSetting)
	return err != nil || value != "0"
}

func (app *App) SetUpdateAutomatic(on bool) error {
	value := "0"
	if on {
		value = "1"
	}
	if err := app.store.SetSetting(updateAutoSetting, value); err != nil {
		return err
	}
	app.updates.SetAutomatic(on)
	return nil
}
