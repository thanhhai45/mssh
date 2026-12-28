import * as App from '../../wailsjs/go/main/App';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import type {applock, docker, files, logs, metrics, probe, session, store, transport, vault} from '../../wailsjs/go/models';
import {asSessionId, type SessionId} from './ids';

/* ---------------- Types ---------------- */

export type Workspace = store.Workspace;
export type WorkspaceInput = store.WorkspaceInput;
export type Connection = store.Connection;
export type ConnectionInput = store.ConnectionInput;
export type ParsedSSHCommand = store.ParsedSSHCommand;
export type ResolvedAWS = store.ResolvedAWS;
export type SessionInfo = Omit<session.Info, 'sessionId'> & {sessionId: SessionId};
export type AWSShellPreview = transport.AWSShellPreview;
export type LockState = applock.State;
export type SlotInfo = vault.SlotInfo;
export type HostKeyPrompt = transport.HostKeyPrompt;
export type SessionLogEntry = store.SessionLogEntry;
export type SessionLogFilter = store.SessionLogFilter;
export type RemoteListing = files.Listing;
export type RemoteEntry = files.Entry;
export type TransferState = 'running' | 'done' | 'failed' | 'cancelled';
export type Transfer = Omit<files.Transfer, 'sessionId' | 'direction' | 'state'> & {
  sessionId: SessionId;
  direction: 'download' | 'upload';
  state: TransferState;
};
export type MetricsState = 'live' | 'stale' | 'unsupported' | 'no-commands' | 'stopped';
export type MetricsPoint = metrics.Point;
export type MetricsDisk = metrics.Disk;
export type MetricsSample = Omit<metrics.Sample, 'at' | 'load' | 'corePercents' | 'disks' | 'convertValues'> & {
  at: string;
  load: [number, number, number];
  corePercents: number[] | null;
  disks: MetricsDisk[] | null;
};
export type MetricsUpdate = {
  connectionId: string;
  state: MetricsState;
  message: string;
  sample: MetricsSample | null;
  point: MetricsPoint | null;
};
export type MachineMetricsView = {latest: MetricsUpdate | null; history: MetricsPoint[]};
export type DiskForecast = metrics.Forecast;
export type TopProcess = metrics.Process;
export type ProbeState = 'probing' | 'ready' | 'unsupported' | 'no-commands' | 'failed';
export type ProbeRuntime = probe.Runtime;
export type ProbeMachine = Omit<probe.Machine, 'runtimes' | 'convertValues'> & {runtimes: ProbeRuntime[]};
export type ProbeUpdates = Omit<probe.Updates, 'security'> & {security: number | null};
export type ProbeReport = {
  connectionId: string;
  state: ProbeState;
  message: string;
  machine: ProbeMachine | null;
  updates: ProbeUpdates | null;
  checkingUpdates: boolean;
  probedAt: string;
};
/** Where a workspace's AWS credentials come from. Must match store.AWSCredentials* in Go. */
export type LogSourceKind = 'file' | 'systemd' | 'docker';
export type LogSource = Omit<store.LogSource, 'kind'> & {kind: LogSourceKind};
export type LogSourceInput = Omit<store.LogSourceInput, 'kind'> & {kind: LogSourceKind};
export type LogLevel = 'err' | 'warn' | 'info';
export type LogLine = Omit<logs.Line, 'level'> & {level: LogLevel};
export type LogsState = 'starting' | 'live' | 'ended' | 'needs-password' | 'no-commands' | 'failed';
export type LogsUpdate = Omit<logs.Update, 'state' | 'lines' | 'convertValues'> & {state: LogsState; lines: LogLine[]};
export type LogPreviewState = 'ready' | 'invalid' | 'needs-password' | 'no-commands' | 'failed';
export type LogPreview = {state: LogPreviewState; message: string; lines: LogLine[]};
export type DockerState = 'ready' | 'unavailable' | 'no-commands' | 'failed' | 'stopped';
export type DockerContainer = docker.Container;
export type DockerStats = docker.Stats;
export type DockerPoint = docker.Point;
export type DockerUpdate = Omit<docker.Update, 'state' | 'containers' | 'stats' | 'convertValues'> & {
  state: DockerState;
  containers: DockerContainer[];
  stats: DockerStats[];
};
export type DockerSnapshot = {latest: DockerUpdate; history: Record<string, DockerPoint[]>};
export type DockerAction = 'start' | 'stop' | 'restart';
export type ContainerDetails = Omit<docker.Details, 'logs' | 'mounts'> & {mounts: docker.Mount[]};
export type ContainerView = {details: ContainerDetails; lines: LogLine[]};
export type AWSCredentialsSource = 'cli' | 'stored';

/** Go sends these as plain strings. These are the sets it actually accepts. */
export type ConnectionKind = 'ssh' | 'ssm' | 'ssm-ssh' | 'ssh-config' | 'ecs-exec';
export type AuthMethod = 'agent' | 'key' | 'password';

export type SessionState = 'connecting' | 'connected' | 'disconnected' | 'error';

export type SessionStatus = {
  sessionId: SessionId;
  connectionId: string;
  state: SessionState;
  message: string;
}

/**
* Must match transport.ErrPasswordRequired on the Go side.
*
* Sentinel errors do not survive the trip to JavaScript: Wails sends only the
* message text. So the wire contract is this string, declared once here rather
* than compared inline in three components.
*/
export const PASSWORD_REQUIRED = 'password required';

/**
 * Must match hostKeyQuestionMarker in app.go. ConnectSession fails with this,
 * followed by a token, when the server is one this machine has never seen:
 * not an error to show, but a question to ask, the way ssh asks yes/no.
 */
export const HOST_KEY_QUESTION = 'mssh:host-key:';
export const WRONG_KEY = 'does not open this vault';
export const TOO_SOON = 'too many wrong tries';

export const CONNECTION_KINDS: ConnectionKind[] = ['ssh', 'ssm', 'ssm-ssh', 'ssh-config', 'ecs-exec'];
export const AUTH_METHODS: AuthMethod[] = ['agent', 'key', 'password'];

export const KIND_META: Record<ConnectionKind, {label: string; hint: string}> = {
  'ssh': {
    label: 'Direct SSH',
    hint: 'Straight to host:port, using your key or ssh-agent',
  },
  'ssm': {
    label: 'AWS SSM',
    hint: 'Through Session Manager. No key, no open port, lands as ssm-user',
  },
  'ssm-ssh': {
    label: 'SSH over SSM',
    hint: 'Your own user, tunnelled through Session Manager',
  },
  'ssh-config': {
    label: 'System SSH',
    hint: 'Use a Host alias from ~/.ssh/config - ssh handles the rest',
  },
  'ecs-exec': {
    label: 'ECS container',
    hint: 'A shell in the newest healthy task of a service, through ECS Exec',
  },
};

export const AUTH_META: Record<AuthMethod, {label: string; hint: string}> = {
  agent: {
    label: 'SSH agent',
    hint: 'Use a key already loaded in ssh-agent',
  },
  key: {
    label: 'Key file',
    hint: 'Point at a private key on disk',
  },
  password: {
    label: 'Password',
    hint: 'Saved in the mssh database on this machine, never sent anywhere'
  },
};

/* ---------------- Kind helpers ---------------- */

export function isConnectionKind(value: string): value is ConnectionKind {
  return (CONNECTION_KINDS as readonly string[]).includes(value);
}

/** Falls back to ssh so a kind the UI does not know about still renders. */
export function kindMeta(kind: string) {
  return isConnectionKind(kind) ? KIND_META[kind] : KIND_META.ssh;
}

/** Mirrors ConnectionKind.UsesSSH in Go: needs a username, port and credentials. */
export function usesSSH(kind: string): boolean {
  return kind === 'ssh' || kind === 'ssm-ssh';
}

/**
 * Whether a session of this kind has an SSH connection to carry files: its
 * own for ssh and ssm-ssh, the one its ssh command shares for ssh-config.
 * ssm drives a program and has none.
 */
export function browsesFiles(kind: string): boolean {
  return kind === 'ssh' || kind === 'ssm-ssh' || kind === 'ssh-config';
}

/** Mirrors ConnectionKind.UsesAWS in Go: needs an AWS profile and region. */
export function usesAWS(kind: string): boolean {
  return kind === 'ssm' || kind === 'ssm-ssh' || kind === 'ecs-exec';
}

/** What an ecs-exec connection keeps in `extra`. Mirrors store.ECSExecExtra. */
export type ECSExecExtra = {
  cluster: string;
  container: string;
  command: string;
};

/** Reads `extra` as ECS settings. Anything unreadable comes back blank. */
export function parseECSExecExtra(extra: string): ECSExecExtra {
  const blank: ECSExecExtra = {cluster: '', container: '', command: ''};
  try {
    const parsed = JSON.parse(extra || '{}');
    return {
      cluster: typeof parsed.cluster === 'string' ? parsed.cluster : '',
      container: typeof parsed.container === 'string' ? parsed.container : '',
      command: typeof parsed.command === 'string' ? parsed.command : '',
    };
  } catch {
    return blank;
  }
}

/** One-line subtitle, the way the sidebar shows it. */
export function describeConnection(c: Connection): string {
  switch (c.kind) {
    case 'ssh-config':
      return `ssh ${c.target}`;
    case 'ssm':
      return c.awsRegion ? `${c.target} · ${c.awsRegion}` : c.target;
    case 'ssm-ssh':
      return `${c.username}@${c.target}`;
    case 'ecs-exec': {
      const ecs = parseECSExecExtra(c.extra);
      return `${ecs.cluster}/${c.target}${ecs.container ? ` · ${ecs.container}` : ''}`;
    }
    default:
      return `${c.username}@${c.target}:${c.port}`;
  }
}

/* ---------------- Form helpers ---------------- */

/** A blank form. Every field is present so the form state never has holes. */
export function emptyConnectionInput(kind: ConnectionKind = 'ssh'): ConnectionInput {
  return {
    name: '',
    kind,
    target: '',
    port: 22,
    username: '',
    authMethod: 'agent',
    keyPath: '',
    awsProfile: '',
    awsRegion: '',
    extra: '',
    color: '',
  };
}

/** Turns a stored connection back into something the form can edit. */
export function toConnectionInput(c: Connection): ConnectionInput {
  return {
    name: c.name,
    kind: c.kind,
    target: c.target,
    port: c.port,
    username: c.username,
    authMethod: c.authMethod,
    keyPath: c.keyPath,
    awsProfile: c.awsProfile,
    awsRegion: c.awsRegion,
    extra: c.extra,
    color: c.color,
  };
}

/** Password validate */
export function needsPassword(err: unknown): boolean {
  return errorMessage(err).includes(PASSWORD_REQUIRED)
}

/** The token of an unknown host key the user should be asked about, or null. */
export function hostKeyQuestionOf(err: unknown): string | null {
  const message = errorMessage(err)
  const start = message.indexOf(HOST_KEY_QUESTION)
  if (start < 0) return null
  return message.slice(start + HOST_KEY_QUESTION.length).split(' ')[0] || null
}

/** Go wants every field; anything left out means "any". */
function fullSessionLogFilter(filter: Partial<SessionLogFilter>): SessionLogFilter {
  return {workspaceId: '', connectionId: '', from: 0, to: 0, limit: 0, ...filter}
}

/* ---------------- Calls ---------------- */

export const api = {
  listWorkspaces: (): Promise<Workspace[]> => App.ListWorkspaces(),
  getWorkspace: (id: string): Promise<Workspace> => App.GetWorkspace(id),
  createWorkspace: (input: WorkspaceInput): Promise<Workspace> => App.CreateWorkspace(input),
  updateWorkspace: (id: string, input: WorkspaceInput): Promise<Workspace> => App.UpdateWorkspace(id, input),
  deleteWorkspace: (id: string): Promise<void> => App.DeleteWorkspace(id),
  reorderWorkspaces: (ids: string[]): Promise<void> => App.ReorderWorkspaces(ids),

  listConnections: (workspaceId: string): Promise<Connection[]> => App.ListConnections(workspaceId),
  getConnection: (id: string): Promise<Connection> => App.GetConnection(id),
  createConnection: (workspaceId: string, input: ConnectionInput): Promise<Connection> => App.CreateConnection(workspaceId, input),
  updateConnection: (id: string, input: ConnectionInput): Promise<Connection> => App.UpdateConnection(id, input),
  deleteConnection: (id: string): Promise<void> => App.DeleteConnection(id),
  moveConnection: (id: string, toWorkspaceId: string): Promise<void> => App.MoveConnection(id, toWorkspaceId),
  parseSSHCommand: (command: string): Promise<ParsedSSHCommand> => App.ParseSSHCommand(command),
  resolveAWS: (connectionId: string): Promise<ResolvedAWS> => App.ResolveAWSForConnection(connectionId),

  /** Secrets go in and never come back: there is deliberately no getter. */
  setWorkspaceAWSSecret: (workspaceId: string, secretAccessKey: string, sessionToken: string): Promise<void> =>
    App.SetWorkspaceAWSSecret(workspaceId, secretAccessKey, sessionToken),
  hasWorkspaceAWSSecret: (workspaceId: string): Promise<boolean> => App.HasWorkspaceAWSSecret(workspaceId),
  clearWorkspaceAWSSecret: (workspaceId: string): Promise<void> => App.ClearWorkspaceAWSSecret(workspaceId),
  previewAWSFromShell: (): Promise<AWSShellPreview> => App.PreviewAWSFromShell(),
  importAWSFromShell: (workspaceId: string): Promise<void> => App.ImportAWSFromShell(workspaceId),

  /** What to show before trusting a host: never the key, only its fingerprint. */
  hostKeyQuestion: (token: string): Promise<HostKeyPrompt> => App.HostKeyQuestion(token),

  /** The session log, newest first. Anything left out of the filter means "any". */
  listSessionLog: (filter: Partial<SessionLogFilter> = {}): Promise<SessionLogEntry[]> =>
    App.ListSessionLog(fullSessionLogFilter(filter)),
  /**
   * Asks where to save, then writes the log there in Go. Resolves to the path
   * written, or '' when the user cancelled.
   */
  exportSessionLog: (filter: Partial<SessionLogFilter>, format: 'csv' | 'json'): Promise<string> =>
    App.ExportSessionLog(fullSessionLogFilter(filter), format),
  trustHostKey: (token: string): Promise<void> => App.TrustHostKey(token),

  setConnectionPassword: (id: string, password: string): Promise<void> => App.SetConnectionPassword(id, password),
  deleteConnectionPassword: (id: string): Promise<void> => App.DeleteConnectionPassword(id),
  hasConnectionPassword: (id: string): Promise<boolean> => App.HasConnectionPassword(id),

  /** Open a new session and retuns its id. */
  connectSession: (connectionId: string, password: string, cols: number, rows: number): Promise<SessionId> => App.ConnectSession(connectionId, password, cols, rows).then(asSessionId),
  writeToSession: (sessionId: SessionId, data: string): Promise<void> => App.WriteToSession(sessionId, data),
  resizeSession: (sessionId: SessionId, cols: number, rows: number): Promise<void> => App.ResizeSession(sessionId, cols, rows),
  disconnectSession: (sessionId: SessionId): Promise<void> => App.DisconnectSession(sessionId),
  openSessions: (): Promise<SessionInfo[]> => App.OpenSessions() as Promise<SessionInfo[]>,
  checkSSMTools: (): Promise<void> => App.CheckSSMTools(),

  /** One directory on a session's machine. '' is where the session logs in. */
  listRemoteDirectory: (sessionId: SessionId, dir: string): Promise<RemoteListing> =>
    App.ListRemoteDirectory(sessionId, dir),
  /**
   * Asks where to save, then starts the download in Go. Resolves to the
   * transfer, or null when the user cancelled the dialog.
   */
  downloadFile: (sessionId: SessionId, remotePath: string): Promise<Transfer | null> =>
    App.DownloadFile(sessionId, remotePath).then((transfer) => (transfer.id ? (transfer as Transfer) : null)),
  /** Asks which files to send, then starts one upload each. [] when cancelled. */
  uploadFiles: (sessionId: SessionId, remoteDir: string): Promise<Transfer[]> =>
    App.UploadFiles(sessionId, remoteDir) as Promise<Transfer[]>,
  cancelTransfer: (id: string): Promise<void> => App.CancelTransfer(id),
  /** Every transfer of this run, newest first: to rebuild the list after a reload. */
  listTransfers: (): Promise<Transfer[]> => App.ListTransfers() as Promise<Transfer[]>,
  createRemoteFile: (sessionId: SessionId, dir: string, name: string): Promise<RemoteEntry> =>
    App.CreateRemoteFile(sessionId, dir, name),
  deleteRemoteFile: (sessionId: SessionId, remotePath: string): Promise<void> =>
    App.DeleteRemoteFile(sessionId, remotePath),
  createRemoteDirectory: (sessionId: SessionId, dir: string, name: string): Promise<RemoteEntry> =>
    App.CreateRemoteDirectory(sessionId, dir, name),
  deleteRemoteDirectory: (sessionId: SessionId, remotePath: string): Promise<void> =>
    App.DeleteRemoteDirectory(sessionId, remotePath),
  renameRemoteEntry: (sessionId: SessionId, remotePath: string, name: string): Promise<RemoteEntry> =>
    App.RenameRemoteEntry(sessionId, remotePath, name),

  metricsOf: (connectionId: string): Promise<MachineMetricsView> =>
    App.MetricsOf(connectionId) as unknown as Promise<MachineMetricsView>,
  probeOf: (connectionId: string): Promise<ProbeReport | null> =>
    App.ProbeOf(connectionId) as unknown as Promise<ProbeReport | null>,
  topProcesses: (connectionId: string): Promise<TopProcess[]> => App.TopProcesses(connectionId),
  metricsHistory: (connectionId: string, minutes: number): Promise<MetricsPoint[]> =>
    App.MetricsHistory(connectionId, minutes),
  diskForecast: (connectionId: string): Promise<DiskForecast | null> =>
    App.DiskForecast(connectionId) as Promise<DiskForecast | null>,

  listLogSources: (connectionId: string): Promise<LogSource[]> =>
    App.ListLogSources(connectionId) as Promise<LogSource[]>,
  createLogSource: (connectionId: string, input: LogSourceInput): Promise<LogSource> =>
    App.CreateLogSource(connectionId, input) as Promise<LogSource>,
  updateLogSource: (id: string, input: LogSourceInput): Promise<LogSource> =>
    App.UpdateLogSource(id, input) as Promise<LogSource>,
  deleteLogSource: (id: string): Promise<void> => App.DeleteLogSource(id),
  logSourceCommand: (input: LogSourceInput): Promise<string> => App.LogSourceCommand(input),
  previewLogSource: (connectionId: string, input: LogSourceInput): Promise<LogPreview> =>
    App.PreviewLogSource(connectionId, input) as unknown as Promise<LogPreview>,
  followLogSource: (connectionId: string, sourceId: string): Promise<LogsUpdate> =>
    App.FollowLogSource(connectionId, sourceId) as unknown as Promise<LogsUpdate>,
  logsOf: (connectionId: string): Promise<LogsUpdate | null> =>
    App.LogsOf(connectionId) as unknown as Promise<LogsUpdate | null>,
  stopLogs: (connectionId: string): Promise<void> => App.StopLogs(connectionId),
  clearLogs: (connectionId: string): Promise<void> => App.ClearLogs(connectionId),

  watchDocker: (connectionId: string): Promise<void> => App.WatchDocker(connectionId),
  unwatchDocker: (connectionId: string): Promise<void> => App.UnwatchDocker(connectionId),
  dockerOf: (connectionId: string): Promise<DockerSnapshot | null> =>
    App.DockerOf(connectionId) as unknown as Promise<DockerSnapshot | null>,
  containerDetails: (connectionId: string, name: string): Promise<ContainerView> =>
    App.ContainerDetails(connectionId, name) as unknown as Promise<ContainerView>,
  containerAction: (connectionId: string, name: string, action: DockerAction): Promise<void> =>
    App.ContainerAction(connectionId, name, action),

  lockState: (): Promise<LockState> => App.LockState(),
  lockApp: (): Promise<void> => App.LockApp(),
  unlockApp: (passphrase: string): Promise<LockState> => App.UnlockApp(passphrase),
  unlockAppWithRecovery: (code: string): Promise<LockState> => App.UnlockAppWithRecovery(code),
  reportActivity: (): Promise<void> => App.ReportActivity(),
  lockSlots: (): Promise<SlotInfo[]> => App.LockSlots(),
  startAppLock: (passphrase: string): Promise<string> => App.StartAppLock(passphrase),
  finishAppLock: (): Promise<LockState> => App.FinishAppLock(),
  cancelAppLock: (): Promise<void> => App.CancelAppLock(),
  changePassphrase: (current: string, next: string): Promise<void> => App.ChangePassphrase(current, next),
  newRecoveryCode: (passphrase: string): Promise<string> => App.NewRecoveryCode(passphrase),
  turnOffAppLock: (passphrase: string): Promise<LockState> => App.TurnOffAppLock(passphrase),
  setAutoLock: (idleMinutes: number, onSleep: boolean): Promise<void> => App.SetAutoLock(idleMinutes, onSleep),

  getAllSettings: ():Promise<Record<string, string>> => App.GetAllSettings(),
  setSetting: (key: string, value: string): Promise<void> => App.SetSetting(key, value),
  deleteSetting: (key: string): Promise<void> => App.DeleteSetting(key)
};

/* ---------------- Events ---------------- */
/** Subscribes to one session's output. Returns the unsubscribe function.
 *
 * Keyed by session, not by connection: a tab that reconnects gets a new id,
 * and output from the old session must not land in it.
*/
export function onSessionOutput(sessionId: SessionId, handler: (chunk: string) => void,): () => void {
  return EventsOn('session:output:'+ sessionId, handler);
}

/** Subscribes to status changes for every session. Returns the unsubscribe function. */
export function onSessionStatus(handler: (status: SessionStatus) => void): () => void {
  return EventsOn('session:status', handler);
}

/**
 * Subscribes to every change of every transfer: started, moved on, finished.
 * Progress comes at most every 100 ms per transfer. Returns the unsubscribe function.
 */
export function onTransferChanged(handler: (transfer: Transfer) => void): () => void {
  return EventsOn('transfer:changed', handler);
}

export function onMetrics(connectionId: string, handler: (update: MetricsUpdate) => void): () => void {
  return EventsOn('metrics:' + connectionId, handler);
}

export function onProbe(connectionId: string, handler: (report: ProbeReport) => void): () => void {
  return EventsOn('probe:' + connectionId, handler);
}

export function onLogs(connectionId: string, handler: (update: LogsUpdate) => void): () => void {
  return EventsOn('logs:' + connectionId, handler);
}

export function onDocker(connectionId: string, handler: (update: DockerUpdate) => void): () => void {
  return EventsOn('docker:' + connectionId, handler);
}

export function onLockChanged(handler: (state: LockState) => void): () => void {
  return EventsOn('applock:changed', handler);
}

export type RemoteFileFailure = {
  kind: 'permission' | 'exists' | 'directory' | 'notEmpty' | 'notFound' | 'badName' | 'other';
  detail: string;
};

const REMOTE_FILE_FAILURES: [string, RemoteFileFailure['kind']][] = [
  ['permission denied: ', 'permission'],
  ['already exists: ', 'exists'],
  ['is a directory: ', 'directory'],
  ['not empty: ', 'notEmpty'],
  ['not found: ', 'notFound'],
  ['bad file name: ', 'badName'],
];

export function remoteFileFailure(err: unknown): RemoteFileFailure {
  const message = errorMessage(err);
  for (const [prefix, kind] of REMOTE_FILE_FAILURES) {
    if (message.startsWith(prefix)) return {kind, detail: message.slice(prefix.length)};
  }
  return {kind: 'other', detail: message};
}

/** Wails rejects with a bare string, not an Error. Normalise it for the UI. */
export function errorMessage(err: unknown): string {
  if (typeof err === 'string') return err;
  if (err instanceof Error) return err.message;
  return String(err);
}

/** Tailwind classes for the status dot of a session. */
export function sessionDotClass(state: SessionState | undefined): string {
  switch (state) {
    case 'connected':
      return 'bg-emerald-500';
    case 'connecting':
      return 'bg-amber-500 animate-pulse';
    case 'error':
      return 'bg-red-500';
    default:
      return 'bg-muted-foreground/30';
  }
}
