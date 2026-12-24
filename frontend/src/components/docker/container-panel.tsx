import {useEffect, useState, type ReactNode} from 'react'
import {Play, RefreshCw, RotateCcw, ScrollText, Square, SquareTerminal, X} from 'lucide-react'

import {Sparkline} from '@/components/charts/sparkline'
import {LogRow} from '@/components/logs/log-row'
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {Button} from '@/components/ui/button'
import {
    api,
    errorMessage,
    type ContainerView,
    type DockerAction,
    type DockerContainer,
    type DockerPoint,
    type DockerStats,
} from '@/lib/api'
import {formatBytes} from '@/lib/bytes'
import {containerDotClass, isActive, shellCommand} from '@/lib/docker-store'
import {relativeTime} from '@/lib/relative-time'
import {cn} from '@/lib/utils'

const DASH = '—'

const ACTING_LABEL: Record<DockerAction, string> = {
    start: 'Starting…',
    stop: 'Stopping…',
    restart: 'Restarting…',
}

function when(unixSeconds: number): string {
    if (!unixSeconds) return DASH
    const date = new Date(unixSeconds * 1000).toLocaleString('en-GB', {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
    })
    return `${date} · ${relativeTime(unixSeconds)}`
}

function Fact({label, children}: {label: string; children: ReactNode}) {
    return (
        <>
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 break-words">{children}</dd>
        </>
    )
}

function Trend({label, value, values, active}: {label: string; value: string; values: number[]; active: boolean}) {
    return (
        <div className="grid gap-1 rounded-lg border p-2">
            <div className="flex items-baseline justify-between gap-2 text-sm">
                <span className="text-muted-foreground">{label}</span>
                <span className="font-mono tabular-nums">{value}</span>
            </div>
            {values.length < 2 ? (
                <p className="h-8 text-sm text-muted-foreground">{active ? 'Collecting…' : 'Not running'}</p>
            ) : (
                <Sparkline values={values} width={150} height={32} stretch className="text-primary"/>
            )}
        </div>
    )
}

function ConfirmAction({action, name, onConfirm, onCancel}: {
    action: 'stop' | 'restart'
    name: string
    onConfirm: () => void
    onCancel: () => void
}) {
    const stopping = action === 'stop'
    return (
        <AlertDialog open onOpenChange={(open) => !open && onCancel()}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>{stopping ? 'Stop' : 'Restart'} {name}?</AlertDialogTitle>
                    <AlertDialogDescription>
                        {stopping
                            ? 'Requests to it fail until it starts again.'
                            : 'It stops for a moment, so requests to it can fail for a few seconds.'}
                    </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                    <AlertDialogAction onClick={onConfirm}>{stopping ? 'Stop' : 'Restart'}</AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    )
}

export function ContainerPanel({connectionId, container, stats, history, onClose, onOpenShell, onFollowLogs}: {
    connectionId: string
    container: DockerContainer
    stats: DockerStats | undefined
    history: DockerPoint[]
    onClose: () => void
    onOpenShell: (name: string, command: string) => void
    onFollowLogs: (name: string) => void
}) {
    const [reloads, setReloads] = useState(0)
    const [loaded, setLoaded] = useState<{key: string; view: ContainerView | null; error: string | null} | null>(null)
    const [acting, setActing] = useState<DockerAction | null>(null)
    const [asking, setAsking] = useState<'stop' | 'restart' | null>(null)
    const [actionError, setActionError] = useState<string | null>(null)

    const name = container.name
    const key = `${container.id}\n${container.state}\n${reloads}`

    useEffect(() => {
        let cancelled = false
        api.containerDetails(connectionId, name)
            .then((view) => {
                if (!cancelled) setLoaded({key, view, error: null})
            })
            .catch((failure) => {
                if (!cancelled) setLoaded({key, view: null, error: errorMessage(failure)})
            })
        return () => {
            cancelled = true
        }
    }, [connectionId, name, key])

    async function act(action: DockerAction) {
        setAsking(null)
        setActing(action)
        setActionError(null)
        try {
            await api.containerAction(connectionId, name, action)
            setReloads((count) => count + 1)
        } catch (failure) {
            setActionError(errorMessage(failure))
        } finally {
            setActing(null)
        }
    }

    const loading = loaded?.key !== key
    const view = loaded?.view ?? null
    const details = view?.details ?? null
    const active = isActive(container)
    const shell = shellCommand(name)
    const canShell = container.state === 'running' && shell !== null

    return (
        <aside className="flex min-w-0 flex-1 flex-col overflow-y-auto border-l" aria-label={`Container ${name}`}>
            <header className="flex items-start gap-2 border-b px-3 py-2">
                <div className="min-w-0 flex-1">
                    <p className="truncate font-medium" title={name}>{name}</p>
                    <p className="flex items-center gap-2 text-sm text-muted-foreground">
                        <span aria-hidden className={cn('size-2 shrink-0 rounded-full', containerDotClass(container))}/>
                        <span className="truncate" title={container.status}>{container.status}</span>
                    </p>
                </div>
                <Button size="icon-sm" variant="ghost" onClick={onClose} title="Close details" aria-label="Close details">
                    <X/>
                </Button>
            </header>

            <div className="flex flex-wrap gap-1.5 border-b px-3 py-2">
                {active ? (
                    <>
                        <Button size="sm" variant="outline" disabled={acting !== null} onClick={() => setAsking('stop')}>
                            <Square/>
                            {acting === 'stop' ? ACTING_LABEL.stop : 'Stop'}
                        </Button>
                        <Button size="sm" variant="outline" disabled={acting !== null} onClick={() => setAsking('restart')}>
                            <RotateCcw/>
                            {acting === 'restart' ? ACTING_LABEL.restart : 'Restart'}
                        </Button>
                    </>
                ) : (
                    <Button size="sm" variant="outline" disabled={acting !== null} onClick={() => void act('start')}>
                        <Play/>
                        {acting === 'start' ? ACTING_LABEL.start : 'Start'}
                    </Button>
                )}
                <Button
                    size="sm"
                    variant="outline"
                    disabled={!canShell}
                    title={canShell ? 'Open a shell inside the container in a new terminal tab' : 'Start the container to open a shell'}
                    onClick={() => shell && onOpenShell(name, shell)}
                >
                    <SquareTerminal/>
                    Open shell
                </Button>
                <Button size="sm" variant="outline" onClick={() => onFollowLogs(name)} title="Follow this container’s log in the Logs tab">
                    <ScrollText/>
                    Follow logs
                </Button>
            </div>

            {actionError && (
                <p className="border-b bg-bad/10 px-3 py-2 text-sm text-bad">{actionError}</p>
            )}

            <div className="grid grid-cols-2 gap-2 px-3 pt-3">
                <Trend
                    label="CPU"
                    value={stats ? `${stats.cpuPercent.toFixed(1)}%` : DASH}
                    values={history.map((point) => point.cpuPercent)}
                    active={active}
                />
                <Trend
                    label="Memory"
                    value={stats ? formatBytes(stats.memoryBytes) : DASH}
                    values={history.map((point) => point.memoryBytes)}
                    active={active}
                />
            </div>
            <p className="px-3 pt-1 text-sm text-muted-foreground">Last 5 minutes, while this tab is open.</p>

            {loaded?.error && !details ? (
                <p className="px-3 py-3 text-sm text-bad">{loaded.error}</p>
            ) : !details ? (
                <p className="px-3 py-3 text-sm text-muted-foreground">Reading details…</p>
            ) : (
                <>
                    <dl className="grid grid-cols-[7rem_1fr] gap-x-3 gap-y-1.5 px-3 py-3 text-sm">
                        <Fact label="Image"><span className="font-mono">{details.image}</span></Fact>
                        <Fact label="Created">{when(details.createdAt)}</Fact>
                        {details.state === 'running' ? (
                            <Fact label="Started">{when(details.startedAt)}</Fact>
                        ) : (
                            <Fact label="Exit code">
                                {details.exitCode}
                                {details.oomKilled && <span className="text-bad"> · killed for running out of memory</span>}
                            </Fact>
                        )}
                        <Fact label="Restart policy">{details.restartPolicy || 'no'}</Fact>
                        <Fact label="Restarts">{details.restartCount}</Fact>
                        <Fact label="Networks">{details.networks.length > 0 ? details.networks.join(', ') : DASH}</Fact>
                        <Fact label="Ports">
                            {details.ports.length > 0 ? (
                                <span className="font-mono">{details.ports.join(', ')}</span>
                            ) : DASH}
                        </Fact>
                        <Fact label="Mounts">
                            {details.mounts.length > 0 ? (
                                <ul className="grid gap-1">
                                    {details.mounts.map((mount) => (
                                        <li key={mount.destination} className="font-mono break-all">
                                            {mount.source || mount.type} → {mount.destination}
                                            <span className="text-muted-foreground"> ({mount.readOnly ? 'ro' : 'rw'})</span>
                                        </li>
                                    ))}
                                </ul>
                            ) : DASH}
                        </Fact>
                    </dl>

                    <div className="flex items-center gap-2 px-3">
                        <span className="flex-1 text-sm text-muted-foreground">Last {view?.lines.length ?? 0} log lines</span>
                        <Button
                            size="icon-sm"
                            variant="ghost"
                            disabled={loading}
                            onClick={() => setReloads((count) => count + 1)}
                            title="Read the log again"
                            aria-label="Read the log again"
                        >
                            <RefreshCw className={cn(loading && 'animate-spin')}/>
                        </Button>
                    </div>
                    <div className="mx-3 mb-3 rounded-lg border terminal-surface py-2">
                        {view && view.lines.length > 0 ? (
                            view.lines.map((line, index) => <LogRow key={index} line={line} highlight wrap/>)
                        ) : (
                            <p className="px-3 text-sm text-muted-foreground">The container has written nothing yet.</p>
                        )}
                    </div>
                </>
            )}

            {asking && (
                <ConfirmAction
                    action={asking}
                    name={name}
                    onConfirm={() => void act(asking)}
                    onCancel={() => setAsking(null)}
                />
            )}
        </aside>
    )
}
