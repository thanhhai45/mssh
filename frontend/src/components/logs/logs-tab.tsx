import {useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode} from 'react'
import {Eraser, Pencil, Plus, RotateCw, Search, Trash2, WrapText} from 'lucide-react'

import {DeleteLogSourceDialog} from '@/components/logs/delete-log-source-dialog'
import {LogRow} from '@/components/logs/log-row'
import {LogSourceDialog} from '@/components/logs/log-source-dialog'
import {Notice} from '@/components/machine/notice'
import {Button} from '@/components/ui/button'
import {Input} from '@/components/ui/input'
import {api, errorMessage, type LogLine, type LogSource, type LogSourceKind} from '@/lib/api'
import {clearLogs, followLogs, markLogsSeen, useLogSources, type MachineLogs} from '@/lib/logs-store'
import type {SessionId} from '@/lib/ids'
import {cn} from '@/lib/utils'

type LevelFilter = 'all' | 'warn' | 'err'

const LEVELS: {value: LevelFilter; label: string}[] = [
    {value: 'all', label: 'All'},
    {value: 'warn', label: 'Warnings'},
    {value: 'err', label: 'Errors'},
]

const GROUPS: {kind: LogSourceKind; title: string}[] = [
    {kind: 'file', title: 'Files'},
    {kind: 'systemd', title: 'systemd'},
    {kind: 'docker', title: 'Docker'},
]

const PAUSE_AFTER_PX = 24

type Numbered = {seq: number; line: LogLine}

type Frozen = {first: number; lines: LogLine[]}

type Matcher = {test: ((text: string) => boolean) | null; broken: boolean}

function matcherOf(query: string): Matcher {
    if (query.length > 2 && query.startsWith('/') && query.endsWith('/')) {
        try {
            const pattern = new RegExp(query.slice(1, -1), 'i')
            return {test: (text) => pattern.test(text), broken: false}
        } catch {
            return {test: null, broken: true}
        }
    }
    const wanted = query.trim().toLowerCase()
    if (!wanted) return {test: null, broken: false}
    return {test: (text) => text.toLowerCase().includes(wanted), broken: false}
}

function levelMatches(filter: LevelFilter, line: LogLine): boolean {
    if (filter === 'all') return true
    if (filter === 'err') return line.level === 'err'
    return line.level !== 'info'
}

function whereOf(source: LogSource): string {
    switch (source.kind) {
        case 'systemd':
            return `journalctl -u ${source.target}`
        case 'docker':
            return `docker logs ${source.target}`
        default:
            return source.target
    }
}

function plural(count: number, one: string, many: string): string {
    return `${count.toLocaleString('en-US')} ${count === 1 ? one : many}`
}

function SourceList({sources, selectedId, logs, following, connectionName, onPick, onAdd, onDelete}: {
    sources: LogSource[]
    selectedId: string | null
    logs: MachineLogs
    following: boolean
    connectionName: string
    onPick: (source: LogSource) => void
    onAdd: () => void
    onDelete: (source: LogSource) => void
}) {
    return (
        <aside className="flex w-64 shrink-0 flex-col gap-3 overflow-y-auto">
            <Button size="sm" variant="outline" onClick={onAdd}>
                <Plus/>
                Add log source
            </Button>
            {GROUPS.map((group) => {
                const items = sources.filter((source) => source.kind === group.kind)
                if (items.length === 0) return null
                return (
                    <section key={group.kind} className="flex flex-col gap-0.5">
                        <h3 className="px-2 text-sm font-semibold text-muted-foreground">{group.title}</h3>
                        {items.map((source) => {
                            const active = source.id === selectedId
                            const live = active && logs.sourceId === source.id && logs.state === 'live'
                            const broken = active && logs.sourceId === source.id &&
                                (logs.state === 'failed' || logs.state === 'needs-password' || logs.state === 'no-commands')
                            return (
                                <div
                                    key={source.id}
                                    className={cn(
                                        'group flex items-start rounded-md',
                                        active ? 'bg-primary/15 text-foreground' : 'text-foreground/85 hover:bg-secondary',
                                    )}
                                >
                                    <button
                                        type="button"
                                        aria-pressed={active}
                                        onClick={() => onPick(source)}
                                        className="flex min-w-0 flex-1 items-start gap-2 px-2 py-1.5 text-left"
                                    >
                                        <span
                                            aria-hidden
                                            className={cn(
                                                'mt-2 size-1.5 shrink-0 rounded-full',
                                                broken ? 'bg-bad' : live ? (following ? 'bg-ok' : 'bg-warn') : 'bg-transparent',
                                            )}
                                        />
                                        <span className="flex min-w-0 flex-col">
                                            <span className="truncate text-sm font-medium">{source.name}</span>
                                            <span className="truncate font-mono text-sm text-muted-foreground">{whereOf(source)}</span>
                                        </span>
                                    </button>
                                    <button
                                        type="button"
                                        aria-label={`Delete ${source.name}`}
                                        title="Delete this log source"
                                        onClick={() => onDelete(source)}
                                        className="m-1 rounded p-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-bad/15 hover:text-bad focus-visible:opacity-100"
                                    >
                                        <Trash2 className="size-4"/>
                                    </button>
                                </div>
                            )
                        })}
                    </section>
                )
            })}
            <p className="mt-auto px-2 text-sm text-muted-foreground">
                Saved for {connectionName}. Each source streams over the session’s own SSH connection.
            </p>
        </aside>
    )
}

function Banner({tone, message, action}: {tone: 'bad' | 'warn'; message: string; action?: ReactNode}) {
    return (
        <div
            className={cn(
                'flex items-center gap-3 border-b px-3 py-2 text-sm',
                tone === 'bad' ? 'bg-bad/10 text-bad' : 'bg-warn/10 text-warn',
            )}
        >
            <p className="min-w-0 flex-1">{message}</p>
            {action}
        </div>
    )
}

type Editing = {source: LogSource | null; container?: string}

export type FollowRequest = {sourceId: string} | {container: string}

export function LogsTab({connectionId, connectionName, connected, sessionId, kind, logs, followRequest, onFollowHandled}: {
    connectionId: string
    connectionName: string
    connected: boolean
    sessionId: SessionId | null
    kind: string
    logs: MachineLogs
    followRequest: FollowRequest | null
    onFollowHandled: () => void
}) {
    const {sources, error: sourcesError, reload} = useLogSources(connectionId)
    const [editing, setEditing] = useState<Editing | null>(
        followRequest && 'container' in followRequest ? {source: null, container: followRequest.container} : null,
    )
    const [deleting, setDeleting] = useState<LogSource | null>(null)
    const [picked, setPicked] = useState<string | null>(
        followRequest && 'sourceId' in followRequest ? followRequest.sourceId : null,
    )
    const [frozen, setFrozen] = useState<Frozen | null>(null)
    const [query, setQuery] = useState('')
    const [level, setLevel] = useState<LevelFilter>('all')
    const [wrap, setWrap] = useState(false)
    const [command, setCommand] = useState('')
    const [followError, setFollowError] = useState<string | null>(null)
    const scroller = useRef<HTMLDivElement>(null)

    const selected = sources?.find((source) => source.id === picked) ??
        sources?.find((source) => source.id === logs.sourceId) ??
        sources?.[0] ??
        null
    const followable = connected && kind !== 'ssm'
    const following = frozen === null

    const selectedSourceId = selected?.id
    const alreadyRunning = logs.sourceId === selectedSourceId && (logs.state === 'live' || logs.state === 'starting')
    const running = useRef(alreadyRunning)
    useEffect(() => {
        running.current = alreadyRunning
    }, [alreadyRunning])
    useEffect(() => {
        if (!followable || !selectedSourceId || running.current) return
        setFollowError(null)
        followLogs(connectionId, selectedSourceId).catch((error) => setFollowError(errorMessage(error)))
    }, [followable, connectionId, selectedSourceId])

    useEffect(() => {
        if (followRequest) onFollowHandled()
    }, [followRequest, onFollowHandled])

    useEffect(() => {
        markLogsSeen(connectionId)
    }, [connectionId, logs.sourceId, logs.errors])

    useEffect(() => {
        if (!selected) return
        let cancelled = false
        api.logSourceCommand(selected)
            .then((shown) => {
                if (!cancelled) setCommand(shown)
            })
            .catch(() => {
                if (!cancelled) setCommand('')
            })
        return () => {
            cancelled = true
        }
    }, [selected])

    const matcher = useMemo(() => matcherOf(query), [query])
    const shown: Frozen = frozen ?? {first: logs.first, lines: logs.lines}
    const visible = useMemo(() => {
        const numbered: Numbered[] = []
        shown.lines.forEach((line, index) => {
            if (!levelMatches(level, line)) return
            if (matcher.test && !matcher.test(line.text)) return
            numbered.push({seq: shown.first + index, line})
        })
        return numbered
    }, [shown.first, shown.lines, level, matcher])

    useLayoutEffect(() => {
        const element = scroller.current
        if (following && element) element.scrollTop = element.scrollHeight
    }, [following, visible, wrap, selectedSourceId])

    const dialog = editing && (
        <LogSourceDialog
            key={editing.source?.id ?? 'new'}
            connectionId={connectionId}
            connectionName={connectionName}
            connected={connected}
            sessionId={sessionId}
            source={editing.source}
            container={editing.container}
            onClose={() => setEditing(null)}
            onSaved={(saved, created) => {
                setEditing(null)
                reload()
                if (created) {
                    setPicked(saved.id)
                    setFrozen(null)
                }
            }}
            onDeleted={(id) => {
                setEditing(null)
                reload()
                if (picked === id) setPicked(null)
            }}
        />
    )

    const confirmDelete = deleting && (
        <DeleteLogSourceDialog
            key={deleting.id}
            source={deleting}
            connectionName={connectionName}
            onCancel={() => setDeleting(null)}
            onDeleted={(id) => {
                setDeleting(null)
                reload()
                if (picked === id) setPicked(null)
            }}
        />
    )

    if (!connected) {
        return <Notice title="Not connected">Connect to follow this machine’s logs.</Notice>
    }
    if (kind === 'ssm') {
        return <Notice title="Needs SSM-SSH">This connection runs a program, not SSH, so mssh cannot read the machine’s logs. Use the SSM-SSH kind to see them here.</Notice>
    }
    if (sourcesError) {
        return <Notice title="Could not load the log sources">{sourcesError}</Notice>
    }
    if (!sources) {
        return <p className="p-4 text-sm text-muted-foreground">Loading…</p>
    }
    if (sources.length === 0 || !selected) {
        return (
            <>
                <Notice title="No log sources yet">
                    <p>Save a log file, a systemd unit or a Docker container for {connectionName}, then follow it here.</p>
                    <Button size="sm" className="mt-3" onClick={() => setEditing({source: null})}>
                        <Plus/>
                        Add log source
                    </Button>
                </Notice>
                {dialog}
            </>
        )
    }

    const filtering = query.trim() !== '' || level !== 'all'
    const shownEnd = shown.first + shown.lines.length
    const newCount = following ? 0 : Math.max(0, logs.first + logs.lines.length - shownEnd)
    const current = logs.sourceId === selected.id
    const state = current ? logs.state : 'starting'

    function pick(source: LogSource) {
        setPicked(source.id)
        setFrozen(null)
    }

    function pause() {
        setFrozen({first: logs.first, lines: logs.lines})
    }

    function handleScroll() {
        const element = scroller.current
        if (!following || !element) return
        if (element.scrollHeight - element.scrollTop - element.clientHeight > PAUSE_AFTER_PX) pause()
    }

    function clear() {
        setFrozen(null)
        clearLogs(connectionId).catch(() => {})
    }

    function followAgain() {
        if (!selected) return
        setFollowError(null)
        followLogs(connectionId, selected.id).catch((error) => setFollowError(errorMessage(error)))
    }

    const emptyText = matcher.broken
        ? 'That regex does not compile.'
        : filtering
            ? 'No lines match this filter yet. New lines that match will appear here.'
            : state === 'starting'
                ? 'Starting…'
                : state === 'live'
                    ? 'Waiting for new lines…'
                    : 'No lines.'

    const rateLabel = !following
        ? 'paused — new lines are kept'
        : logs.perSecond > 0
            ? `≈ ${logs.perSecond.toFixed(1)} lines/s`
            : 'quiet'
    const matchLabel = filtering
        ? `${visible.length.toLocaleString('en-US')} of ${plural(shown.lines.length, 'line', 'lines')} match`
        : `${plural(shown.lines.length, 'line', 'lines')} · keeps last 1,000`

    let banner: ReactNode = null
    if (followError) {
        banner = <Banner tone="bad" message={followError}/>
    } else if (current && (state === 'failed' || state === 'needs-password' || state === 'no-commands')) {
        banner = <Banner tone="bad" message={logs.message} action={state === 'failed' ? (
            <Button size="sm" variant="outline" onClick={followAgain}><RotateCw/>Try again</Button>
        ) : undefined}/>
    } else if (current && state === 'ended') {
        banner = <Banner tone="warn" message={logs.message} action={
            <Button size="sm" variant="outline" onClick={followAgain}><RotateCw/>Follow again</Button>
        }/>
    }

    return (
        <div className="flex min-h-[28rem] flex-1 gap-4 p-4">
            <SourceList
                sources={sources}
                selectedId={selected.id}
                logs={logs}
                following={following}
                connectionName={connectionName}
                onPick={pick}
                onAdd={() => setEditing({source: null})}
                onDelete={setDeleting}
            />

            <section className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card text-card-foreground">
                <header className="flex items-center gap-3 border-b px-3 py-2">
                    <div className="flex min-w-0 flex-1 flex-col">
                        <span className="truncate font-medium">{selected.name}</span>
                        <span className="truncate font-mono text-sm text-muted-foreground">{whereOf(selected)}</span>
                    </div>
                    <Button size="sm" variant="ghost" onClick={() => setEditing({source: selected})}>
                        <Pencil/>
                        Edit
                    </Button>
                    <button
                        type="button"
                        aria-pressed={following}
                        onClick={() => (following ? pause() : setFrozen(null))}
                        className={cn(
                            'flex h-7 items-center gap-1.5 rounded-full border px-3 text-sm font-medium',
                            following ? 'border-ok/40 bg-ok/15 text-ok' : 'border-warn/45 bg-warn/15 text-warn',
                        )}
                    >
                        <span className={cn('size-1.5 rounded-full', following ? 'bg-ok' : 'bg-warn')}/>
                        {following ? 'Following' : 'Paused'}
                    </button>
                </header>

                <div className="flex flex-wrap items-center gap-2 border-b px-3 py-2">
                    <div className="relative min-w-48 flex-1">
                        <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"/>
                        <Input
                            value={query}
                            onChange={(event) => setQuery(event.target.value)}
                            placeholder="Filter lines — text or /regex/"
                            aria-label="Filter lines"
                            aria-invalid={matcher.broken}
                            className={cn('pl-8 font-mono', query && !matcher.broken && 'border-primary')}
                        />
                    </div>
                    <span role="group" aria-label="Level" className="flex rounded-md border p-0.5">
                        {LEVELS.map((option) => (
                            <button
                                key={option.value}
                                type="button"
                                aria-pressed={level === option.value}
                                onClick={() => setLevel(option.value)}
                                className={cn(
                                    'rounded px-2.5 py-0.5 text-sm transition',
                                    level === option.value ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:text-foreground',
                                )}
                            >
                                {option.label}
                            </button>
                        ))}
                    </span>
                    <Button size="sm" variant={wrap ? 'secondary' : 'ghost'} aria-pressed={wrap} onClick={() => setWrap(!wrap)}>
                        <WrapText/>
                        Wrap
                    </Button>
                    <Button size="sm" variant="ghost" onClick={clear}>
                        <Eraser/>
                        Clear
                    </Button>
                </div>

                {banner}

                <div className="relative min-h-0 flex-1">
                    <div
                        ref={scroller}
                        onScroll={handleScroll}
                        className="absolute inset-0 overflow-auto bg-[var(--terminal-background)] py-2"
                        role="log"
                        aria-live="off"
                    >
                        {visible.length === 0 ? (
                            <p className="px-3 text-sm text-muted-foreground">{emptyText}</p>
                        ) : (
                            visible.map(({seq, line}) => (
                                <LogRow key={seq} line={line} highlight={selected.highlight} wrap={wrap}/>
                            ))
                        )}
                    </div>
                    {!following && (
                        <button
                            type="button"
                            onClick={() => setFrozen(null)}
                            className="absolute bottom-3 left-1/2 -translate-x-1/2 rounded-full bg-primary px-3 py-1 text-sm font-medium text-primary-foreground shadow-lg"
                        >
                            {newCount === 1 ? '1 new line' : `${newCount.toLocaleString('en-US')} new lines`} · Jump to latest
                        </button>
                    )}
                </div>

                <footer className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t px-3 py-1.5 text-sm text-muted-foreground">
                    <span className="min-w-0 flex-1 truncate font-mono" title={command}>$ {command}</span>
                    <span>{rateLabel}</span>
                    <span>{matchLabel}</span>
                    {logs.skipped > 0 && current && (
                        <span className="text-warn">{plural(logs.skipped, 'line', 'lines')} skipped</span>
                    )}
                    <span>
                        <span className={cn(current && logs.errors > 0 && 'text-bad')}>{plural(current ? logs.errors : 0, 'error', 'errors')}</span>
                        {' · '}
                        <span className={cn(current && logs.warnings > 0 && 'text-warn')}>{plural(current ? logs.warnings : 0, 'warning', 'warnings')}</span>
                    </span>
                </footer>
            </section>
            {dialog}
            {confirmDelete}
        </div>
    )
}
