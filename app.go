package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mssh/internal/applock"
	"mssh/internal/docker"
	"mssh/internal/files"
	"mssh/internal/logs"
	"mssh/internal/metrics"
	"mssh/internal/probe"
	"mssh/internal/secrets"
	"mssh/internal/session"
	"mssh/internal/store"
	"mssh/internal/transport"
	"mssh/internal/update"
	"mssh/internal/vault"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the bridge between the frontend and the Go packages that do the real
// work. Methods here stay thin on purpose: logic lives in internal/.
type App struct {
	appContext context.Context
	store      *store.Store
	secrets    secrets.Vault
	sessions   *session.Manager

	// Host keys waiting for the user to say whether to trust them, by a token
	// the frontend holds. The key itself never crosses into JavaScript: the
	// frontend can only answer yes, and Go records exactly what it was shown.
	hostKeysMutex   sync.Mutex
	pendingHostKeys map[string]*transport.UnknownHostKeyError

	// File transfers live here rather than in a page, so they keep going while
	// the user moves around the app.
	transfers *files.Transfers

	metrics *metrics.Collector
	probes  *probe.Prober
	logs    *logs.Follower
	docker  *docker.Watcher
	updates *update.Updater

	vault      *vault.Vault
	lock       *applock.Guard
	slotsMutex sync.Mutex
}

type MachineMetrics struct {
	Latest  *metrics.Update `json:"latest"`
	History []metrics.Point `json:"history"`
}

// NewApp creates a new App application struct
func NewApp(
	dataStore *store.Store,
	passwords secrets.Vault,
	sessions *session.Manager,
	secretsVault *vault.Vault,
) (*App, error) {
	app := &App{
		store:           dataStore,
		secrets:         passwords,
		sessions:        sessions,
		pendingHostKeys: make(map[string]*transport.UnknownHostKeyError),
		vault:           secretsVault,
	}
	guard, err := applock.New(secretsVault, app.emitLock)
	if err != nil {
		return nil, err
	}
	guard.Configure(app.loadLockSettings())
	app.lock = guard
	if err := app.dropUnfinishedLock(); err != nil {
		log.Printf("mssh: app lock: %v", err)
	}
	app.transfers = files.NewTransfers(app.emitTransfer)
	app.metrics = metrics.NewCollector(sessions.RunnerFor, app.emitMetrics, app.keepMinute)
	app.probes = probe.NewProber(sessions.RunnerFor, app.emitProbe)
	app.logs = logs.NewFollower(sessions.RunnerFor, app.emitLogs)
	app.docker = docker.NewWatcher(sessions.RunnerFor, app.emitDocker)
	app.updates = app.newUpdater()
	return app, nil
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (app *App) startup(startupContext context.Context) {
	app.appContext = startupContext
	app.lock.Start()
	app.startUpdates(startupContext)

	// Running the user's login shell costs most of a second. Do it now, in the
	// background, rather than when somebody is waiting for a connection.
	transport.WarmShellEnvironment()

	if _, err := app.store.PruneMetricSamples(time.Now().Add(-metricsKeptFor).UnixMilli()); err != nil {
		log.Printf("metrics: %v", err)
	}
}

// shutdown runs before wails.Run returns, and so before main's deferred
// st.Close: CloseAll can still write "app-quit" for every open session.
func (app *App) shutdown(shutdownContext context.Context) {
	app.lock.Stop()
	app.updates.Stop()
	// Transfers first: removing a partial upload needs its session still open.
	app.metrics.StopAll()
	app.probes.StopAll()
	app.logs.StopAll()
	app.docker.StopAll()
	app.transfers.CancelAll()
	app.sessions.CloseAll()
}

// / ---------- Workspaces ----------
func (app *App) ListWorkspaces() ([]store.Workspace, error) {
	return app.store.ListWorkspaces()
}

func (app *App) GetWorkspace(id string) (store.Workspace, error) {
	return app.store.GetWorkspace(id)
}

func (app *App) CreateWorkspace(input store.WorkspaceInput) (store.Workspace, error) {
	return app.store.CreateWorkspace(input)
}

func (app *App) UpdateWorkspace(id string, input store.WorkspaceInput) (store.Workspace, error) {
	return app.store.UpdateWorkspace(id, input)
}

func (app *App) DeleteWorkspace(id string) error {
	conns, err := app.store.ListConnections(id)
	if err != nil {
		return err
	}

	if err := app.store.DeleteWorkspace(id); err != nil {
		return err
	}

	for _, c := range conns {
		// Every tab of every machine in here is about to point at nothing.
		app.stopTransfersOfConnection(c.ID)
		app.sessions.CloseConnection(c.ID)
		app.probes.Forget(c.ID)
	}
	return nil
}

func (app *App) ReorderWorkspaces(ids []string) error {
	return app.store.ReorderWorkspaces(ids)
}

// ---------- Connections ----------

// ListConnections returns the connections of one workspace in display order.
func (app *App) ListConnections(workspaceID string) ([]store.Connection, error) {
	return app.store.ListConnections(workspaceID)
}

// GetConnection returns one connection by id.
func (app *App) GetConnection(id string) (store.Connection, error) {
	return app.store.GetConnection(id)
}

// CreateConnection adds a connection to a workspace.
func (app *App) CreateConnection(workspaceID string, input store.ConnectionInput) (store.Connection, error) {
	return app.store.CreateConnection(workspaceID, input)
}

// UpdateConnection overwrites the editable fields of a connection.
func (app *App) UpdateConnection(id string, input store.ConnectionInput) (store.Connection, error) {
	updated, err := app.store.UpdateConnection(id, input)
	if err == nil {
		app.probes.Forget(id)
	}
	return updated, err
}

// DeleteConnection removes one connection.
func (app *App) DeleteConnection(id string) error {
	if err := app.store.DeleteConnection(id); err != nil {
		return err
	}
	// Closes a gap that predates multi-tab: the session used to keep running
	// with nothing in the UI able to reach it.
	app.stopTransfersOfConnection(id)
	app.sessions.CloseConnection(id)
	app.probes.Forget(id)
	app.logs.Stop(id)
	app.docker.Forget(id)
	return nil
}

// MoveConnection puts a connection at the end of another workspace.
func (app *App) MoveConnection(id string, toWorkspaceID string) error {
	return app.store.MoveConnection(id, toWorkspaceID)
}

// ResolveAWSForConnection reports the profile and region a session would use,
// after the connection-then-workspace fallback.
func (app *App) ResolveAWSForConnection(connectionID string) (store.ResolvedAWS, error) {
	return app.store.ResolveAWSForConnection(connectionID)
}

// ParseSSHCommand prefills a form from a pasted ssh command line.
func (app *App) ParseSSHCommand(cmd string) (store.ParsedSSHCommand, error) {
	return store.ParseSSHCommand(cmd)
}

// ---------- Passwords ----------

// SetConnectionPassword saves a password in the local database, in a table of
// its own so that it never travels with the connection row to the frontend.
func (app *App) SetConnectionPassword(id string, password string) error {
	if _, err := app.store.GetConnection(id); err != nil {
		return err
	}

	return app.secrets.Set(id, password)
}

// DeleteConnectionPassword forgets a stored password.
func (app *App) DeleteConnectionPassword(id string) error {
	return app.secrets.Delete(id)
}

// HasConnectionPassword reports whether a password is already stored, so the
// UI can show "saved" instead of an empty field.
func (app *App) HasConnectionPassword(id string) bool {
	return app.secrets.Has(id)
}

// ---------- AWS keys kept on a workspace ----------

// storedAWSCredentials returns the workspace's own keys, or nil when it lets
// the AWS CLI find credentials itself.
//
// A workspace set to stored keys that has none is an error for the kinds that
// run aws — falling back to the CLI would connect with whatever the machine
// happens to have configured, which may be another account. A plain ssh
// connection in that workspace needs no keys and is left alone.
func (app *App) storedAWSCredentials(
	connection store.Connection,
	workspace store.Workspace,
) (*transport.AWSCredentials, error) {
	if workspace.AWSCredentialsSource != store.AWSCredentialsStored {
		return nil, nil
	}

	secretAccessKey, err := app.store.GetWorkspaceSecret(workspace.ID, store.SecretAWSSecretAccessKey)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	if secretAccessKey == "" || workspace.AWSAccessKeyID == "" {
		if connection.Kind.UsesAWS() {
			return nil, fmt.Errorf(
				"workspace %q is set to use AWS keys stored in mssh, but none are "+
					"saved - add them in the workspace settings", workspace.Name)
		}
		return nil, nil
	}

	sessionToken, err := app.store.GetWorkspaceSecret(workspace.ID, store.SecretAWSSessionToken)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	return &transport.AWSCredentials{
		AccessKeyID:     workspace.AWSAccessKeyID,
		SecretAccessKey: secretAccessKey,
		SessionToken:    sessionToken,
	}, nil
}

// SetWorkspaceAWSSecret stores a workspace's secret access key, and its session
// token when there is one. An empty token removes any stored before: moving
// from temporary credentials to long-lived ones must not leave a stale token
// behind that the CLI would still send.
//
// Secrets come in through here and never go back out. There is no
// GetWorkspaceAWSSecret, on purpose; the frontend learns only whether one
// exists, from HasWorkspaceAWSSecret.
func (app *App) SetWorkspaceAWSSecret(workspaceID string, secretAccessKey string, sessionToken string) error {
	if _, err := app.store.GetWorkspace(workspaceID); err != nil {
		return err
	}
	if err := app.store.SetWorkspaceSecret(
		workspaceID, store.SecretAWSSecretAccessKey, secretAccessKey); err != nil {
		return err
	}
	if sessionToken == "" {
		return app.store.DeleteWorkspaceSecret(workspaceID, store.SecretAWSSessionToken)
	}
	return app.store.SetWorkspaceSecret(workspaceID, store.SecretAWSSessionToken, sessionToken)
}

// HasWorkspaceAWSSecret reports whether a secret key is saved, so the UI can say
// "saved" rather than show an empty field.
func (app *App) HasWorkspaceAWSSecret(workspaceID string) bool {
	return app.store.HasWorkspaceSecret(workspaceID, store.SecretAWSSecretAccessKey)
}

// ClearWorkspaceAWSSecret forgets the secret key and any session token.
func (app *App) ClearWorkspaceAWSSecret(workspaceID string) error {
	if err := app.store.DeleteWorkspaceSecret(
		workspaceID, store.SecretAWSSecretAccessKey); err != nil {
		return err
	}
	return app.store.DeleteWorkspaceSecret(workspaceID, store.SecretAWSSessionToken)
}

// PreviewAWSFromShell shows what Import would save, without saving it and
// without the secret.
func (app *App) PreviewAWSFromShell() (transport.AWSShellPreview, error) {
	preview, _, err := transport.AWSFromShell()
	return preview, err
}

// ImportAWSFromShell saves the keys found in the login shell to a workspace and
// switches it to stored credentials.
//
// It runs the shell again rather than taking anything from the frontend: the
// secret never crossed into JavaScript, so there is nothing there to take.
func (app *App) ImportAWSFromShell(workspaceID string) error {
	preview, credentials, err := transport.AWSFromShell()
	if err != nil {
		return err
	}
	if credentials == nil {
		return fmt.Errorf("no AWS key pair was found in your login shell")
	}

	workspace, err := app.store.GetWorkspace(workspaceID)
	if err != nil {
		return err
	}

	region := workspace.AWSRegion
	if region == "" {
		// Fill the region only when the workspace has none; never overwrite
		// a choice made by hand.
		region = preview.Region
	}
	// Checked before anything is saved: the store would refuse the switch to
	// stored keys anyway, but only after the secret had already been written.
	if region == "" {
		return fmt.Errorf("%w — your shell exports no AWS_REGION either, so "+
			"set one on the workspace first", store.ErrStoredKeysNeedRegion)
	}

	// The secret first. If switching the workspace over then fails, it is
	// left on the CLI with an unused secret, which is harmless; the other
	// order could leave it set to stored keys with none saved.
	if err := app.SetWorkspaceAWSSecret(
		workspaceID, credentials.SecretAccessKey, credentials.SessionToken); err != nil {
		return err
	}

	_, err = app.store.UpdateWorkspace(workspaceID, store.WorkspaceInput{
		Name:                 workspace.Name,
		Color:                workspace.Color,
		AWSProfile:           workspace.AWSProfile,
		AWSRegion:            region,
		AWSCredentialsSource: store.AWSCredentialsStored,
		AWSAccessKeyID:       credentials.AccessKeyID,
	})
	return err
}

// ---------- Host keys seen for the first time ----------

// hostKeyQuestionMarker opens the error ConnectSession returns for a host it
// has never seen, followed by the token for HostKeyQuestion and TrustHostKey.
// Must match HOST_KEY_QUESTION in frontend/src/lib/api.ts.
const hostKeyQuestionMarker = "mssh:host-key:"

// askAboutHostKey parks an unknown key until the user answers, and returns
// the token that names it. Entries are a few hundred bytes and only appear
// when someone presses Connect, so an unanswered one is simply left behind.
func (app *App) askAboutHostKey(unknown *transport.UnknownHostKeyError) string {
	token := uuid.NewString()
	app.hostKeysMutex.Lock()
	app.pendingHostKeys[token] = unknown
	app.hostKeysMutex.Unlock()
	return token
}

// HostKeyQuestion returns what the trust dialog shows: the host, the key type
// and its SHA256 fingerprint — the same line ssh prints when it asks.
func (app *App) HostKeyQuestion(token string) (transport.HostKeyPrompt, error) {
	app.hostKeysMutex.Lock()
	unknown := app.pendingHostKeys[token]
	app.hostKeysMutex.Unlock()

	if unknown == nil {
		return transport.HostKeyPrompt{}, fmt.Errorf("this host key question has expired; connect again")
	}
	return unknown.Prompt(), nil
}

// TrustHostKey records the key the user was shown in known_hosts — the file
// the ssh command reads too — so the next connection goes straight through.
func (app *App) TrustHostKey(token string) error {
	app.hostKeysMutex.Lock()
	unknown := app.pendingHostKeys[token]
	delete(app.pendingHostKeys, token)
	app.hostKeysMutex.Unlock()

	if unknown == nil {
		return fmt.Errorf("this host key question has expired; connect again")
	}
	return unknown.Remember()
}

/* ---------- Sessions ---------- */
// ConnectSession opens a live connection.
//
// Pass an empty password to use the saved one, if any. If the connection
// authenticates with a password and none can be found, this returns an error
// wrapping transport.ErrPasswordRequired, and the caller is expected to ask the
// user and call again.
func (app *App) ConnectSession(
	connectionID string,
	password string,
	cols uint16,
	rows uint16,
) (string, error) {
	if err := app.requireUnlocked(); err != nil {
		return "", err
	}
	connection, err := app.store.GetConnection(connectionID)
	if err != nil {
		return "", err
	}

	workspace, err := app.store.GetWorkspace(connection.WorkspaceID)
	if err != nil {
		return "", err
	}

	if password == "" && connection.NeedsPassword() {
		if stored, storedErr := app.secrets.Get(connectionID); storedErr == nil {
			password = stored
		}
	}

	resolvedAWS := store.ResolveAWS(connection, workspace)

	credentials, err := app.storedAWSCredentials(connection, workspace)
	if err != nil {
		return "", err
	}

	config := transport.Config{
		Kind:           string(connection.Kind),
		Target:         connection.Target,
		Port:           connection.Port,
		Username:       connection.Username,
		AuthMethod:     string(connection.AuthMethod),
		KeyPath:        connection.KeyPath,
		Password:       password,
		AWSProfile:     resolvedAWS.Profile,
		AWSRegion:      resolvedAWS.Region,
		Extra:          connection.Extra,
		AWSCredentials: credentials,
	}

	// The id is made here rather than inside the manager because it is needed
	// before Open returns: it names the channel the output events arrive on,
	// and those start during the dial
	sessionID := uuid.NewString()

	app.emitSessionStatus(sessionID, connectionID, "connecting", "")

	err = app.sessions.Open(
		app.appContext,
		sessionID,
		connectionID,
		config,
		transport.Size{Cols: cols, Rows: rows},
		func(chunk []byte) {
			runtime.EventsEmit(app.appContext, "session:output:"+sessionID, string(chunk))
		},
		func(exitErr error) {
			// A session that ends with something to say ended badly. The SSM
			// kinds report failures this way: `aws` starts successfully and
			// only then discovers it cannot continue.
			if exitErr != nil {
				app.emitSessionStatus(sessionID, connectionID, "error", exitErr.Error())
				return
			}
			app.emitSessionStatus(sessionID, connectionID, "disconnected", "")
		},
	)
	if err != nil {
		var unknown *transport.UnknownHostKeyError
		if errors.As(err, &unknown) {
			// Not a failure to report but a question to ask, the way ssh asks
			// yes/no. Nothing started, so the session simply never existed.
			app.emitSessionStatus(sessionID, connectionID, "disconnected", "")
			return "", fmt.Errorf("%s%s %w", hostKeyQuestionMarker, app.askAboutHostKey(unknown), err)
		}
		app.emitSessionStatus(sessionID, connectionID, "error", err.Error())
		return "", err
	}

	// Best effort, and after the session is up: a bookkeeping failure must not
	// turn a working connection into a reported error.
	_ = app.store.MarkConnectionUsed(connectionID)

	app.emitSessionStatus(sessionID, connectionID, "connected", "")
	app.metrics.Start(connectionID)
	app.probes.Probe(connectionID)
	app.docker.CheckOnce(connectionID)
	return sessionID, nil
}

func (app *App) WriteToSession(sessionID string, data string) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	return app.sessions.Write(sessionID, []byte(data))
}

func (app *App) ResizeSession(sessionID string, cols uint16, rows uint16) error {
	return app.sessions.Resize(sessionID, transport.Size{Cols: cols, Rows: rows})
}

func (app *App) DisconnectSession(sessionID string) error {
	// Ask before closing. Close forgets the session, and then there is
	// nothing left to ask
	connectionID := app.sessions.ConnectionOf(sessionID)
	// Before Close, so a cancelled upload can still remove its partial file.
	app.transfers.CancelSession(sessionID)
	if err := app.sessions.Close(sessionID); err != nil {
		return err
	}
	app.emitSessionStatus(sessionID, connectionID, "disconnected", "")
	if _, err := app.sessions.RunnerFor(connectionID); err != nil && !errors.Is(err, transport.ErrNoCommands) {
		app.docker.Forget(connectionID)
	}
	return nil
}

// OpenSessionIDs lets the frontend rebuild its tabs after a reload.
func (app *App) OpenSessions() []session.Info {
	return app.sessions.OpenSessions()
}

// emitSessionStatus carries  both ids on purpose. The terminal tab cares
// which session changed; the sidebar, the home page and the breadscrumbs all
// still draw a dot per machine, and they cannot work that out from a session id alone.
func (app *App) emitSessionStatus(
	sessionID string,
	connectionID string,
	state string,
	message string,
) {
	runtime.EventsEmit(app.appContext, "session:status", map[string]string{
		"sessionId":    sessionID,
		"connectionId": connectionID,
		"state":        state,
		"message":      message,
	})
}

// CheckSSMTools reports whether this machine can open SSM sessions at all, so
// the UI can warn before the user configures one.
func (app *App) CheckSSMTools() error {
	return transport.CheckSSMTools()
}

// ---------- Files (SFTP) ----------

// sftpClient returns the SFTP client of an open session. Every file binding
// goes through here.
func (app *App) sftpClient(sessionID string) (*sftp.Client, error) {
	return app.sessions.SFTP(sessionID)
}

// ListRemoteDirectory lists one directory on a session's machine. An empty dir
// is the directory the session logs in to.
func (app *App) ListRemoteDirectory(sessionID string, dir string) (files.Listing, error) {
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return files.Listing{}, err
	}
	return files.List(client, dir)
}

func (app *App) CreateRemoteFile(sessionID string, dir string, name string) (files.Entry, error) {
	if err := app.requireUnlocked(); err != nil {
		return files.Entry{}, err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return files.Entry{}, err
	}
	return files.CreateEmptyFile(client, dir, name)
}

func (app *App) DeleteRemoteFile(sessionID string, remotePath string) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return err
	}
	return files.DeleteFile(client, remotePath)
}

func (app *App) CreateRemoteDirectory(sessionID string, dir string, name string) (files.Entry, error) {
	if err := app.requireUnlocked(); err != nil {
		return files.Entry{}, err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return files.Entry{}, err
	}
	return files.CreateDirectory(client, dir, name)
}

func (app *App) DeleteRemoteDirectory(sessionID string, remotePath string) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return err
	}
	return files.DeleteEmptyDirectory(client, remotePath)
}

func (app *App) RenameRemoteEntry(sessionID string, remotePath string, name string) (files.Entry, error) {
	if err := app.requireUnlocked(); err != nil {
		return files.Entry{}, err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return files.Entry{}, err
	}
	return files.Rename(client, remotePath, name)
}

// DownloadFile asks where to save a remote file, then starts copying it there.
// It returns the transfer at once, or one with an empty id when the user
// cancelled the dialog - not an error. Progress arrives as "transfer:changed".
func (app *App) DownloadFile(sessionID string, remotePath string) (files.Transfer, error) {
	// Before the dialog: a session that cannot transfer should say so before
	// the user has chosen where to put the file.
	if err := app.requireUnlocked(); err != nil {
		return files.Transfer{}, err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return files.Transfer{}, err
	}

	localPath, err := runtime.SaveFileDialog(app.appContext, runtime.SaveDialogOptions{
		Title:            "Download " + path.Base(remotePath),
		DefaultDirectory: downloadsDirectory(),
		DefaultFilename:  path.Base(remotePath),
	})
	if err != nil || localPath == "" {
		return files.Transfer{}, err
	}
	return app.transfers.Download(client, sessionID, remotePath, localPath), nil
}

// UploadFiles asks which local files to send, then starts copying each into
// remoteDir, replacing a file of the same name. It returns the transfers it
// started: none when the user cancelled the dialog.
//
// The files are picked in a native dialog here rather than named by the page:
// the frontend can ask for an upload, but never point at a local path itself.
func (app *App) UploadFiles(sessionID string, remoteDir string) ([]files.Transfer, error) {
	if err := app.requireUnlocked(); err != nil {
		return nil, err
	}
	client, err := app.sftpClient(sessionID)
	if err != nil {
		return nil, err
	}

	localPaths, err := runtime.OpenMultipleFilesDialog(app.appContext, runtime.OpenDialogOptions{
		Title: "Upload to " + remoteDir,
	})
	if err != nil {
		return nil, err
	}
	started := []files.Transfer{}
	for _, localPath := range localPaths {
		started = append(started, app.transfers.Upload(client, sessionID, localPath, remoteDir))
	}
	return started, nil
}

// CancelTransfer stops one transfer. Whatever it had written is removed.
func (app *App) CancelTransfer(id string) {
	app.transfers.Cancel(id)
}

// ListTransfers returns every transfer of this run, newest first, so the
// frontend can rebuild its list after a reload.
func (app *App) ListTransfers() []files.Transfer {
	return app.transfers.List()
}

// emitTransfer sends each change of a transfer to the frontend. One event for
// all of them: the frontend keeps one list, whichever tab started what.
func (app *App) emitTransfer(transfer files.Transfer) {
	runtime.EventsEmit(app.appContext, "transfer:changed", transfer)
}

// stopTransfersOfConnection cancels the transfers of every open session of one
// connection, before CloseConnection takes those sessions away.
func (app *App) stopTransfersOfConnection(connectionID string) {
	for _, open := range app.sessions.OpenSessions() {
		if open.ConnectionID == connectionID {
			app.transfers.CancelSession(open.SessionID)
		}
	}
}

// downloadsDirectory is where the save dialog opens: ~/Downloads, or wherever
// the dialog likes if there is no home directory to find.
func downloadsDirectory() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Downloads")
}

// ---------- Session log ----------

// ListSessionLog returns the session log, newest first, narrowed by filter.
// Zero values in the filter mean "any".
func (app *App) ListSessionLog(filter store.SessionLogFilter) ([]store.SessionLogEntry, error) {
	return app.store.ListSessionLog(filter)
}

// ExportSessionLog asks where to save, then writes the matching part of the
// log there as CSV or JSON. It returns the path written, or "" when the user
// cancelled the dialog — not an error.
//
// The file is written here rather than in JavaScript: the log never has to be
// held by the page, and a new file gets the same owner-only permissions as the
// database it came from.
func (app *App) ExportSessionLog(filter store.SessionLogFilter, format string) (string, error) {
	format = strings.ToLower(format)
	if format != store.ExportCSV && format != store.ExportJSON {
		return "", fmt.Errorf("unknown export format %q", format)
	}

	path, err := runtime.SaveFileDialog(app.appContext, runtime.SaveDialogOptions{
		Title:           "Export session log",
		DefaultFilename: fmt.Sprintf("mssh-sessions-%s.%s", time.Now().Format("2006-01-02"), format),
		Filters: []runtime.FileFilter{
			{DisplayName: strings.ToUpper(format), Pattern: "*." + format},
		},
	})
	if err != nil || path == "" {
		return "", err
	}

	entries, err := app.store.ListSessionLog(filter)
	if err != nil {
		return "", err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("create %s: %w", path, err)
	}
	if err := store.WriteSessionLog(file, format, entries); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return path, nil
}

/*------------------ Settings ----------------------------------*/
// GetSetting
func (app *App) GetAllSettings() (map[string]string, error) {
	return app.store.GetAllSettings()
}

// SetSetting
func (app *App) SetSetting(key string, value string) error {
	return app.store.SetSetting(key, value)
}

// DeleteSetting
func (app *App) DeleteSetting(key string) error {
	return app.store.DeleteSetting(key)
}

func (app *App) MetricsOf(connectionID string) MachineMetrics {
	view := MachineMetrics{History: app.metrics.History(connectionID)}
	if latest, found := app.metrics.Latest(connectionID); found {
		view.Latest = &latest
	}
	if view.History == nil {
		view.History = []metrics.Point{}
	}
	return view
}

const (
	metricsKeptFor      = 7 * 24 * time.Hour
	historyLongest      = 6 * 60
	forecastLooksBackOn = 24 * time.Hour
)

func (app *App) keepMinute(minute metrics.Minute) {
	err := app.store.RecordMetricSample(store.MetricSample{
		ConnectionID:           minute.ConnectionID,
		At:                     minute.At,
		CPU:                    minute.CPU,
		Memory:                 minute.Memory,
		DiskRoot:               minute.DiskRoot,
		DiskRootUsedBytes:      int64(minute.DiskRootUsedBytes),
		DiskRootAvailableBytes: int64(minute.DiskRootAvailableBytes),
		Received:               minute.Received,
		Sent:                   minute.Sent,
	})
	if err == nil {
		err = app.store.PruneMetricSamplesOf(minute.ConnectionID, minute.At-metricsKeptFor.Milliseconds())
	}
	if err != nil {
		log.Printf("metrics: %v", err)
	}
}

func (app *App) MetricsHistory(connectionID string, minutes int) ([]metrics.Point, error) {
	minutes = max(1, min(minutes, historyLongest))
	since := time.Now().Add(-time.Duration(minutes) * time.Minute).UnixMilli()
	samples, err := app.store.MetricSamples(connectionID, since)
	if err != nil {
		return nil, err
	}
	points := make([]metrics.Point, len(samples))
	for index, sample := range samples {
		points[index] = metrics.Point{
			At:       sample.At,
			CPU:      sample.CPU,
			Memory:   sample.Memory,
			DiskRoot: sample.DiskRoot,
			Received: sample.Received,
			Sent:     sample.Sent,
		}
	}
	return points, nil
}

func (app *App) DiskForecast(connectionID string) (*metrics.Forecast, error) {
	samples, err := app.store.MetricSamples(connectionID, time.Now().Add(-forecastLooksBackOn).UnixMilli())
	if err != nil {
		return nil, err
	}
	usage := make([]metrics.DiskUsage, 0, len(samples))
	for _, sample := range samples {
		if sample.DiskRootUsedBytes+sample.DiskRootAvailableBytes == 0 {
			continue
		}
		usage = append(usage, metrics.DiskUsage{
			At:             sample.At,
			UsedBytes:      uint64(sample.DiskRootUsedBytes),
			AvailableBytes: uint64(sample.DiskRootAvailableBytes),
		})
	}
	forecast, found := metrics.ForecastFull(usage)
	if !found {
		return nil, nil
	}
	return &forecast, nil
}

func (app *App) emitMetrics(update metrics.Update) {
	runtime.EventsEmit(app.appContext, "metrics:"+update.ConnectionID, update)
}

func (app *App) ProbeOf(connectionID string) *probe.Report {
	report, found := app.probes.Report(connectionID)
	if !found {
		return nil
	}
	return &report
}

func (app *App) emitProbe(report probe.Report) {
	runtime.EventsEmit(app.appContext, "probe:"+report.ConnectionID, report)
}

func (app *App) TopProcesses(connectionID string) ([]metrics.Process, error) {
	runner, err := app.sessions.RunnerFor(connectionID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(app.appContext, 5*time.Second)
	defer cancel()
	stdout, _, err := runner.Run(ctx, metrics.ProcessesCommand, nil)
	if err != nil {
		return nil, err
	}
	return metrics.ParseProcesses(stdout), nil
}

func (app *App) ListLogSources(connectionID string) ([]store.LogSource, error) {
	return app.store.ListLogSources(connectionID)
}

func (app *App) CreateLogSource(connectionID string, input store.LogSourceInput) (store.LogSource, error) {
	return app.store.CreateLogSource(connectionID, input)
}

func (app *App) UpdateLogSource(id string, input store.LogSourceInput) (store.LogSource, error) {
	updated, err := app.store.UpdateLogSource(id, input)
	if err != nil {
		return store.LogSource{}, err
	}
	followed, found := app.logs.SourceOf(updated.ConnectionID)
	sameCommand := followed.Kind == updated.Kind && followed.Target == updated.Target && followed.UseSudo == updated.UseSudo
	if found && followed.ID == id && !sameCommand {
		app.logs.Follow(updated.ConnectionID, updated)
	}
	return updated, nil
}

func (app *App) DeleteLogSource(id string) error {
	source, err := app.store.GetLogSource(id)
	if err != nil {
		return err
	}
	if err := app.store.DeleteLogSource(id); err != nil {
		return err
	}
	if followed, found := app.logs.SourceOf(source.ConnectionID); found && followed.ID == id {
		app.logs.Stop(source.ConnectionID)
	}
	return nil
}

func (app *App) LogSourceCommand(input store.LogSourceInput) (string, error) {
	normalized, err := input.Normalized()
	if err != nil {
		return "", err
	}
	return logs.Shown(store.LogSource{Kind: normalized.Kind, Target: normalized.Target, UseSudo: normalized.UseSudo}, true)
}

func (app *App) PreviewLogSource(connectionID string, input store.LogSourceInput) logs.Preview {
	return logs.PreviewInput(app.appContext, app.sessions.RunnerFor, connectionID, input)
}

func (app *App) FollowLogSource(connectionID string, sourceID string) (logs.Update, error) {
	source, err := app.store.GetLogSource(sourceID)
	if err != nil {
		return logs.Update{}, err
	}
	if source.ConnectionID != connectionID {
		return logs.Update{}, fmt.Errorf("log source %s belongs to another connection", sourceID)
	}
	app.logs.Follow(connectionID, source)
	snapshot, _ := app.logs.Snapshot(connectionID)
	return snapshot, nil
}

func (app *App) LogsOf(connectionID string) *logs.Update {
	snapshot, found := app.logs.Snapshot(connectionID)
	if !found {
		return nil
	}
	return &snapshot
}

func (app *App) StopLogs(connectionID string) {
	app.logs.Stop(connectionID)
}

func (app *App) ClearLogs(connectionID string) {
	app.logs.Clear(connectionID)
}

func (app *App) emitLogs(update logs.Update) {
	runtime.EventsEmit(app.appContext, "logs:"+update.ConnectionID, update)
}

func (app *App) WatchDocker(connectionID string) {
	app.docker.Watch(connectionID)
}

func (app *App) UnwatchDocker(connectionID string) {
	app.docker.Unwatch(connectionID)
}

func (app *App) DockerOf(connectionID string) *docker.Snapshot {
	snapshot, found := app.docker.Latest(connectionID)
	if !found {
		return nil
	}
	return &snapshot
}

type ContainerView struct {
	Details docker.Details `json:"details"`
	Lines   []logs.Line    `json:"lines"`
}

func (app *App) ContainerDetails(connectionID string, name string) (ContainerView, error) {
	details, err := app.docker.Details(app.appContext, connectionID, name)
	if err != nil {
		return ContainerView{}, err
	}
	lines := make([]logs.Line, 0, len(details.Logs))
	for _, raw := range details.Logs {
		lines = append(lines, logs.Classify(raw))
	}
	details.Logs = nil
	return ContainerView{Details: details, Lines: lines}, nil
}

func (app *App) ContainerAction(connectionID string, name string, action string) error {
	if err := app.requireUnlocked(); err != nil {
		return err
	}
	return app.docker.Act(app.appContext, connectionID, docker.Action(action), name)
}

func (app *App) emitDocker(update docker.Update) {
	runtime.EventsEmit(app.appContext, "docker:"+update.ConnectionID, update)
}
