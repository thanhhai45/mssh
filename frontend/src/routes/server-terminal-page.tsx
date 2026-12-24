import {useEffect, useState, type CSSProperties} from 'react'
import {useNavigate, useParams, useSearch} from '@tanstack/react-router'
import {Eraser, FolderOpen, Plug, PlugZap, Plus, Search, X} from 'lucide-react'

import {DockerTab} from '@/components/docker/docker-tab'
import {FilesDrawer} from '@/components/files-drawer'
import {LogsTab, type FollowRequest} from '@/components/logs/logs-tab'
import {HostKeyDialog} from '@/components/host-key-dialog'
import {MachineHeader} from '@/components/machine/machine-header'
import {MetricsBar} from '@/components/machine/metrics-bar'
import {ServerTab} from '@/components/machine/server-tab'
import {SubNav} from '@/components/machine/sub-nav'
import {TabPlaceholder} from '@/components/machine/tab-placeholder'
import {PasswordDialog} from '@/components/password-dialog'
import {TerminalFindBar} from '@/components/terminal-find-bar'
import {XtermView} from '@/components/xterm-view'
import {Badge} from '@/components/ui/badge'
import {Button} from '@/components/ui/button'
import {
    api,
    errorMessage,
    hostKeyQuestionOf,
    needsPassword,
    sessionDotClass,
    type HostKeyPrompt,
} from '@/lib/api'
import type {TabId} from '@/lib/ids'
import {accentValue} from '@/lib/colors'
import {useDocker} from '@/lib/docker-store'
import {useLogs} from '@/lib/logs-store'
import {useMetrics} from '@/lib/metrics-store'
import {useSessionStatus} from '@/lib/session-status-store'
import {isShortcut, label} from '@/lib/shortcuts'
import {sessionNotice} from '@/lib/session-notice'
import {useTabs} from '@/lib/tabs-store'
import {useTransfers} from '@/lib/transfers-store'
import {
    attachSession,
    clearTerminal,
    detachSession,
    focusTerminal,
    resetTerminal,
    terminalSize,
} from '@/lib/terminal-session'
import {cn} from '@/lib/utils'
import {useWorkspaces} from '@/lib/workspaces-store'

export function ServerTerminalPage() {
    const {workspaceId, serverId} = useParams({strict: false})
    const {tab = 'terminal'} = useSearch({strict: false})
    const {workspaces, connections, loading} = useWorkspaces()
    const {stateOf, statuses} = useSessionStatus()
    const {tabsFor, activeTabOf, focusTab, openTab, ensureTab, clearStartInput, closeTab, isTabClosed, setConnecting, setSession} = useTabs()
    const navigate = useNavigate()
    const {transfersOf} = useTransfers()

    const [busy, setBusy] = useState(false)
    const [localError, setLocalError] = useState<string | null>(null)
    /** The message the user dismissed, so the same one does not come back. */
    const [dismissed, setDismissed] = useState<string | null>(null)
    const [passwordHint, setPasswordHint] = useState<string | undefined>(undefined)
    const [askingPassword, setAskingPassword] = useState(false)
    const [finding, setFinding] = useState(false)
    const [browsing, setBrowsing] = useState(false)
    const [followRequest, setFollowRequest] = useState<FollowRequest | null>(null)
    /** A server seen for the first time, waiting for the user to trust it. */
    const [hostKey, setHostKey] = useState<{
        token: string
        prompt: HostKeyPrompt
        /** What connect was called with, so trusting can carry on from there. */
        password: string
    } | null>(null)

    const workspace = workspaces.find((candidate) => candidate.id === workspaceId)
    const connection = (connections[workspaceId ?? ''] ?? []).find(
        (candidate) => candidate.id === serverId,
    )

    const tabs = connection ? tabsFor(connection.id) : []
    const activeTabId = connection ? activeTabOf(connection.id) : undefined
    // Falling back to the first tab keeps the page usable for the frame between
    // opening a tab and the active id catching up.
    const activeTab = tabs.find((tab) => tab.id === activeTabId) ?? tabs[0]

    // The header follows whichever tab you are looking at. A machine has no one
    // state any more; a tab does.
    const state = activeTab?.sessionId ? stateOf(activeTab.sessionId) : undefined
    const isConnected = state === 'connected'
    const isConnecting = state === 'connecting' || activeTab?.connecting === true
    const machineConnected = tabs.some((terminalTab) => terminalTab.sessionId && stateOf(terminalTab.sessionId) === 'connected')
    const machineSessionId = tabs.find((terminalTab) => terminalTab.sessionId && stateOf(terminalTab.sessionId) === 'connected')?.sessionId ?? null

    // Visiting a machine gives it a terminal, the way it always has. The tab is
    // a side effect of navigating here, which is why it belongs in an effect.
    const connectionId = connection?.id
    const metrics = useMetrics(connectionId)
    const logs = useLogs(connectionId)
    const docker = useDocker(connectionId)
    const tabCount = tabs.length
    useEffect(() => {
        if (!connectionId || tabCount > 0) return
        ensureTab(connectionId)
    }, [connectionId, tabCount, ensureTab])

    // Find, files, new tab and close tab live here, not in the terminal module,
    // because opening a panel or a tab is React's business — a terminal has no
    // idea either exists. The keys reach this listener untouched: xterm makes
    // nothing for the shell out of ⌘-combinations on macOS or Ctrl+Shift ones
    // elsewhere, and lets them go — which is also why ⌘C and ⌘V still work
    // inside it.
    //
    // Declared after the values it depends on: a dependency array is evaluated
    // during render, so naming a const above its own declaration throws.
    useEffect(() => {
        function handleKeyDown(event: KeyboardEvent) {
            if (isShortcut(event, 'find')) {
                event.preventDefault()
                setFinding(true)
                return
            }
            if (isShortcut(event, 'files')) {
                event.preventDefault()
                setBrowsing((open) => !open)
                return
            }
            if (!connectionId) return

            if (isShortcut(event, 'newTab')) {
                event.preventDefault()
                openTab(connectionId)
                return
            }
            if (isShortcut(event, 'closeTab')) {
                event.preventDefault()
                // The last tab stays. Closing it would only make the effect
                // above open an empty one straight back.
                if (tabCount > 1 && activeTabId) closeTab(activeTabId)
            }
        }

        document.addEventListener('keydown', handleKeyDown)
        return () => document.removeEventListener('keydown', handleKeyDown)
    }, [connectionId, tabCount, activeTabId, openTab, closeTab])

    const waitingShell = tabs.find((terminalTab) => terminalTab.startInput && terminalTab.sessionId && stateOf(terminalTab.sessionId) === 'connected')
    const waitingShellTabId = waitingShell?.id
    const waitingShellSessionId = waitingShell?.sessionId
    const waitingShellInput = waitingShell?.startInput
    useEffect(() => {
        if (!waitingShellTabId || !waitingShellSessionId || !waitingShellInput) return
        clearStartInput(waitingShellTabId)
        api.writeToSession(waitingShellSessionId, waitingShellInput + '\r').catch(() => {})
    }, [waitingShellTabId, waitingShellSessionId, waitingShellInput, clearStartInput])

    async function connect(password: string, targetTabId: TabId | undefined = activeTab?.id) {
        if (!connection || !targetTabId) return

        setBusy(true)
        setConnecting(targetTabId, true)
        setLocalError(null)
        setDismissed(null)
        try {
            // A fresh attempt gets a fresh screen, but the same terminal: the
            // node stays attached, so there is nothing for React to re-mount.
            resetTerminal(targetTabId)

            const size = terminalSize(targetTabId)
            const sessionId = await api.connectSession(
                connection.id, password, size.cols, size.rows)

            if (isTabClosed(targetTabId)) {
                await api.disconnectSession(sessionId).catch(() => {})
                return
            }

            // Two places have to learn about the new session: React, so the
            // header and the sidebar follow it, and the terminal module, so the
            // output events land in this tab.
            setSession(targetTabId, sessionId)
            attachSession(targetTabId, sessionId)

            setAskingPassword(false)
            setPasswordHint(undefined)
        } catch (err) {
            if (isTabClosed(targetTabId)) return
            const question = hostKeyQuestionOf(err)
            if (question) {
                // Not a failure either: a server this machine has never seen.
                // Ask, the way ssh asks yes/no, before anything else — the host
                // key is checked before the password is ever sent.
                try {
                    const prompt = await api.hostKeyQuestion(question)
                    setHostKey({token: question, prompt, password})
                } catch (questionErr) {
                    setLocalError(errorMessage(questionErr))
                }
                return
            }
            if (needsPassword(err)) {
                // Not a failure: Go is telling us to go and ask.
                setPasswordHint(undefined)
                setAskingPassword(true)
                return
            }
            if (askingPassword) {
                // The password we just supplied did not work; stay open and say so.
                setPasswordHint(errorMessage(err))
                return
            }
            setLocalError(errorMessage(err))
        } finally {
            setBusy(false)
            setConnecting(targetTabId, false)
        }
    }

    async function handlePasswordSubmit(password: string, remember: boolean) {
        if (!connection) return

        if (remember) {
            // Save before connecting: if the connection works, the password was
            // right, and if it does not the user can correct it in the form.
            await api.setConnectionPassword(connection.id, password).catch(() => {})
        }
        await connect(password)
    }

    function openShell(name: string, command: string) {
        if (!connection) return
        const tabId = openTab(connection.id, {title: `${name} (shell)`, startInput: command})
        void navigate({to: '.', search: {tab: 'terminal'}})
        void connect('', tabId)
    }

    async function followContainerLogs(name: string) {
        if (!connection) return
        const sources = await api.listLogSources(connection.id).catch(() => [])
        const existing = sources.find((source) => source.kind === 'docker' && source.target === name)
        setFollowRequest(existing ? {sourceId: existing.id} : {container: name})
        void navigate({to: '.', search: {tab: 'logs'}})
    }

    async function disconnect() {
        if (!activeTab?.sessionId) return

        setBusy(true)
        setLocalError(null)
        try {
            await api.disconnectSession(activeTab.sessionId)
            detachSession(activeTab.id)
            setSession(activeTab.id, null)
        } catch (err) {
            setLocalError(errorMessage(err))
        } finally {
            setBusy(false)
        }
    }

    if (loading) {
        return <p className="p-4 text-sm text-muted-foreground">Loading…</p>
    }
    if (!workspace || !connection) {
        return <p className="p-4 text-sm text-muted-foreground">Connection not found.</p>
    }

    // One notice, two sources: the connect call and the status event. They used
    // to be two banners, the second having to exclude the first with !error.
    const statusMessage =
        activeTab?.sessionId && state === 'error'
            ? statuses[activeTab.sessionId]?.message
            : undefined
    const rawNotice = localError ?? statusMessage ?? null
    const notice = rawNotice === null ? null : sessionNotice(rawNotice)
    const showNotice = notice !== null && notice !== dismissed

    // Shown on the Files button, so a transfer still going is visible with the
    // drawer closed.
    const running = activeTab?.sessionId
        ? transfersOf(activeTab.sessionId).filter((transfer) => transfer.state === 'running').length
        : 0

    const accent = accentValue(workspace.color)
    const accentStyle = {'--primary': accent, '--primary-foreground': '#101823', '--primary-hover-mix': '#FFFFFF', '--ring': accent} as CSSProperties

    return (
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto duration-300 animate-in fade-in" style={accentStyle}>
            <MachineHeader
                connection={connection}
                state={state}
                actions={isConnected ? (
                    <Button size="sm" variant="outline" onClick={disconnect} disabled={busy}>
                        <PlugZap/>
                        {busy ? 'Disconnecting…' : 'Disconnect'}
                    </Button>
                ) : (
                    <Button size="sm" onClick={() => connect('')} disabled={busy || isConnecting}>
                        <Plug/>
                        {busy || isConnecting ? 'Connecting…' : 'Connect'}
                    </Button>
                )}
            >
                <SubNav
                    current={tab}
                    badges={{
                        logs: {count: logs.unseenErrors, tone: 'bad'},
                        docker: {count: docker.troubled, tone: 'warn', title: dockerBadgeTitle(docker.troubled, docker.checkedAt)},
                    }}
                />
            </MachineHeader>

            {showNotice && (
                <div className="mx-4 mt-4 flex items-start gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">
                    <p className="min-w-0 flex-1">{notice}</p>
                    <button
                        type="button"
                        onClick={() => {
                            setDismissed(notice)
                            setLocalError(null)
                        }}
                        className="shrink-0 rounded p-0.5 hover:bg-destructive/10"
                        title="Dismiss"
                    >
                        <X className="size-4"/>
                    </button>
                </div>
            )}

            {tab === 'terminal' ? (
                <div className="flex min-h-0 flex-1 flex-col">
                    <div className="flex shrink-0 items-center gap-1 border-b px-4 py-1">
                        <div className="flex min-w-0 items-center gap-1 overflow-x-auto">
                            {tabs.map((terminalTab, index) => {
                                const tabState = terminalTab.sessionId ? stateOf(terminalTab.sessionId) : undefined
                                return (
                                    <button
                                        key={terminalTab.id}
                                        type="button"
                                        onClick={() => focusTab(connection.id, terminalTab.id)}
                                        className={cn(
                                            'group flex h-8 shrink-0 items-center gap-2 rounded-md px-2.5 text-sm',
                                            terminalTab.id === activeTab?.id
                                                ? 'bg-secondary text-secondary-foreground'
                                                : 'text-muted-foreground hover:text-foreground',
                                        )}
                                    >
                                        <span className={cn('size-1.5 rounded-full', sessionDotClass(tabState))}/>
                                        <span>{terminalTab.title ?? `Terminal ${index + 1}`}</span>
                                        {/* The last tab has no close button: closing it would
                                            only make the effect above open an empty one
                                            straight back. A span, not a button — a button
                                            inside a button is invalid HTML. */}
                                        {tabs.length > 1 && (
                                            <span
                                                role="button"
                                                tabIndex={-1}
                                                onClick={(event) => {
                                                    event.stopPropagation()
                                                    closeTab(terminalTab.id)
                                                }}
                                                className="rounded p-0.5 opacity-0 hover:bg-background group-hover:opacity-100"
                                            >
                                                <X className="size-3"/>
                                            </span>
                                        )}
                                    </button>
                                )
                            })}
                            <button
                                type="button"
                                onClick={() => openTab(connection.id)}
                                className="shrink-0 rounded-md p-1.5 text-muted-foreground hover:bg-secondary hover:text-foreground"
                                title={`New terminal (${label('newTab')})`}
                            >
                                <Plus className="size-4"/>
                            </button>
                        </div>

                        <div className="ml-auto flex shrink-0 items-center gap-0.5">
                            <Button size="sm" variant="ghost" onClick={() => setFinding(true)} title={`Find in terminal (${label('find')})`}>
                                <Search/>
                                Find
                            </Button>
                            <Button size="sm" variant="ghost" onClick={() => activeTab && clearTerminal(activeTab.id)} title={`Clear the terminal (${label('clear')})`}>
                                <Eraser/>
                                Clear
                            </Button>
                            <Button size="sm" variant="ghost" onClick={() => setBrowsing(true)} title={`Files (${label('files')})`}>
                                <FolderOpen/>
                                Files
                                {running > 0 && (
                                    <Badge variant="secondary" className="h-5 min-w-5 px-1 tabular-nums">{running}</Badge>
                                )}
                            </Button>
                        </div>
                    </div>

                    {finding && activeTab && (
                        <TerminalFindBar
                            tabId={activeTab.id}
                            onClose={() => {
                                setFinding(false)
                                // Without this the keyboard is left on an input that no
                                // longer exists, and typing goes nowhere.
                                focusTerminal(activeTab.id)
                            }}
                        />
                    )}

                    <div className="m-4 min-h-40 flex-1 overflow-hidden rounded-lg border bg-[var(--terminal-background)] p-3">
                        {/* Only the active tab is mounted. Switching detaches one
                            terminal and attaches another; both stay alive in the module,
                            so each tab keeps its own scrollback. */}
                        {activeTab && <XtermView key={activeTab.id} tabId={activeTab.id}/>}
                    </div>
                </div>
            ) : tab === 'server' ? (
                <ServerTab connectionId={connection.id} connected={machineConnected} kind={connection.kind} metrics={metrics}/>
            ) : tab === 'logs' ? (
                <LogsTab
                    key={connection.id}
                    connectionId={connection.id}
                    connectionName={connection.name}
                    connected={machineConnected}
                    sessionId={machineSessionId}
                    kind={connection.kind}
                    logs={logs}
                    followRequest={followRequest}
                    onFollowHandled={() => setFollowRequest(null)}
                />
            ) : tab === 'docker' ? (
                <DockerTab
                    key={connection.id}
                    connectionId={connection.id}
                    connected={machineConnected}
                    kind={connection.kind}
                    docker={docker}
                    onOpenShell={openShell}
                    onFollowLogs={(name) => void followContainerLogs(name)}
                />
            ) : (
                <TabPlaceholder tab={tab}/>
            )}

            <MetricsBar metrics={metrics} connected={machineConnected} kind={connection.kind}/>

            <FilesDrawer
                open={browsing}
                onOpenChange={setBrowsing}
                onClosed={() => activeTab && focusTerminal(activeTab.id)}
                connectionName={connection.name}
                kind={connection.kind}
                sessionId={isConnected && activeTab?.sessionId ? activeTab.sessionId : null}
            />

            {hostKey && (
                <HostKeyDialog
                    prompt={hostKey.prompt}
                    onTrust={async () => {
                        await api.trustHostKey(hostKey.token)
                        const password = hostKey.password
                        setHostKey(null)
                        await connect(password)
                    }}
                    onCancel={() => setHostKey(null)}
                />
            )}

            {askingPassword && (
                <PasswordDialog
                    connectionName={connection.name}
                    hint={passwordHint}
                    onSubmit={handlePasswordSubmit}
                    onCancel={() => {
                        setAskingPassword(false)
                        setPasswordHint(undefined)
                    }}
                />
            )}
        </div>
    )
}

function dockerBadgeTitle(count: number, checkedAt: number): string {
    const what = `${count} ${count === 1 ? 'container needs' : 'containers need'} a look`
    if (!checkedAt) return what
    const time = new Date(checkedAt).toLocaleTimeString('en-GB', {hour: '2-digit', minute: '2-digit'})
    return `${what}, as of ${time}`
}
