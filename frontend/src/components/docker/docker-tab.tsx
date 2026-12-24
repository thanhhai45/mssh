import {useEffect, useMemo, useState} from 'react'
import {Search} from 'lucide-react'

import {Meter} from '@/components/charts/meter'
import {ContainerPanel} from '@/components/docker/container-panel'
import {Notice} from '@/components/machine/notice'
import {ResizableSide} from '@/components/resizable-side'
import {Input} from '@/components/ui/input'
import {api, type DockerContainer, type DockerStats} from '@/lib/api'
import {formatBytes} from '@/lib/bytes'
import {containerDotClass, isTroubled, type MachineDocker} from '@/lib/docker-store'
import {levelClass} from '@/lib/metrics-format'
import {cn} from '@/lib/utils'

const DASH = '—'

function shortPorts(ports: string): string[] {
    const shown: string[] = []
    for (const part of ports.split(',')) {
        const port = part
            .trim()
            .replace(/^0\.0\.0\.0:/, '')
            .replace(/^\[::\]:/, '')
            .replace(/^:::/, '')
            .replace('->', '→')
        if (port && !shown.includes(port)) shown.push(port)
    }
    return shown
}

function clock(milliseconds: number): string {
    return new Date(milliseconds).toLocaleTimeString('en-GB', {hour: '2-digit', minute: '2-digit', second: '2-digit'})
}

function summaryOf(containers: DockerContainer[]): string[] {
    let running = 0
    let restarting = 0
    let paused = 0
    let stopped = 0
    for (const container of containers) {
        if (container.state === 'running') running++
        else if (container.state === 'restarting') restarting++
        else if (container.state === 'paused') paused++
        else stopped++
    }
    const parts = [`${running} running`]
    if (restarting > 0) parts.push(`${restarting} restarting`)
    if (paused > 0) parts.push(`${paused} paused`)
    parts.push(`${stopped} stopped`)
    return parts
}

function ordered(containers: DockerContainer[]): DockerContainer[] {
    return [...containers].sort((left, right) => {
        const leftTroubled = isTroubled(left)
        if (leftTroubled !== isTroubled(right)) return leftTroubled ? -1 : 1
        return left.name.localeCompare(right.name)
    })
}

function matches(container: DockerContainer, wanted: string): boolean {
    if (!wanted) return true
    return [container.name, container.image, container.composeProject].some((text) => text.toLowerCase().includes(wanted))
}

function ContainerRow({container, stats, selected, onSelect}: {
    container: DockerContainer
    stats: DockerStats | undefined
    selected: boolean
    onSelect: (name: string) => void
}) {
    const ports = shortPorts(container.ports)
    return (
        <tr
            tabIndex={0}
            aria-selected={selected}
            onClick={() => onSelect(container.name)}
            onKeyDown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault()
                    onSelect(container.name)
                }
            }}
            className={cn(
                'cursor-pointer border-b outline-none last:border-0 hover:bg-muted/50 focus-visible:bg-muted/50',
                selected && 'bg-secondary hover:bg-secondary',
            )}
        >
            <td className="py-2 pr-3 pl-2">
                <span className="block truncate font-medium" title={container.name}>{container.name}</span>
                {container.composeProject && (
                    <span className="block truncate text-sm text-muted-foreground">{container.composeProject}</span>
                )}
            </td>
            <td className="truncate py-2 pr-3 font-mono text-muted-foreground" title={container.image}>{container.image}</td>
            <td className="py-2 pr-3">
                <span className="flex items-center gap-2" title={container.status}>
                    <span aria-hidden className={cn('size-2 shrink-0 rounded-full', containerDotClass(container))}/>
                    <span className={cn('truncate', isTroubled(container) && 'text-foreground')}>{container.status}</span>
                </span>
            </td>
            <td className="py-2 pr-3 text-right font-mono tabular-nums">
                {stats ? `${stats.cpuPercent.toFixed(1)}%` : DASH}
            </td>
            <td className="py-2 pr-3">
                {stats ? (
                    <span className="flex items-center justify-end gap-2" title={`${stats.memoryPercent.toFixed(1)}% of ${formatBytes(stats.memoryLimit)}`}>
                        <Meter percent={stats.memoryPercent} className="w-12" fillClassName={levelClass(stats.memoryPercent)}/>
                        <span className="w-16 text-right font-mono tabular-nums">{formatBytes(stats.memoryBytes)}</span>
                    </span>
                ) : (
                    <span className="block text-right font-mono">{DASH}</span>
                )}
            </td>
            <td className="truncate py-2 font-mono text-muted-foreground" title={ports.join(', ')}>
                {ports.length > 0 ? ports.join(', ') : DASH}
            </td>
        </tr>
    )
}

export function DockerTab({connectionId, connected, kind, docker, onOpenShell, onFollowLogs}: {
    connectionId: string
    connected: boolean
    kind: string
    docker: MachineDocker
    onOpenShell: (name: string, command: string) => void
    onFollowLogs: (name: string) => void
}) {
    const [query, setQuery] = useState('')
    const [selectedName, setSelectedName] = useState<string | null>(null)
    const watchable = connected && kind !== 'ssm'

    useEffect(() => {
        if (!watchable) return
        api.watchDocker(connectionId).catch(() => {})
        return () => {
            api.unwatchDocker(connectionId).catch(() => {})
        }
    }, [watchable, connectionId])

    const statsByName = useMemo(
        () => new Map(docker.stats.map((stats) => [stats.name, stats])),
        [docker.stats],
    )
    const wanted = query.trim().toLowerCase()
    const shown = useMemo(
        () => ordered(docker.containers).filter((container) => matches(container, wanted)),
        [docker.containers, wanted],
    )

    if (!connected) {
        return <Notice title="Not connected">Connect to see this machine’s containers.</Notice>
    }
    if (kind === 'ssm') {
        return <Notice title="Needs SSM-SSH">This connection runs a program, not SSH, so mssh cannot ask Docker anything. Use the SSM-SSH kind to see containers here.</Notice>
    }
    if (docker.state === 'unavailable') {
        return <Notice title="Docker is not available">{docker.message}</Notice>
    }
    if (docker.state === 'no-commands') {
        return <Notice title="Cannot run commands">{docker.message}</Notice>
    }
    if (docker.state !== 'ready' && docker.state !== 'failed') {
        return <p className="p-4 text-sm text-muted-foreground">Asking Docker…</p>
    }

    const summary = summaryOf(docker.containers)
    const selected = docker.containers.find((container) => container.name === selectedName) ?? null

    return (
        <div className="flex min-h-[28rem] flex-1 flex-col p-4">
            <section className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card text-card-foreground">
                <header className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b px-3 py-2">
                    <p className="min-w-0 flex-1 text-sm">
                        <span className="font-medium">Docker {docker.version}</span>
                        <span className="text-muted-foreground"> · {summary.join(' · ')}</span>
                        {docker.troubled > 0 && (
                            <span className="text-warn"> · {docker.troubled} {docker.troubled === 1 ? 'needs' : 'need'} a look</span>
                        )}
                    </p>
                    <span className="text-sm text-muted-foreground" title={docker.checkedAt ? `As of ${clock(docker.checkedAt)}` : undefined}>
                        {docker.measured ? 'stats every 5 s' : 'reading stats…'}
                    </span>
                    <div className="relative w-56">
                        <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"/>
                        <Input
                            value={query}
                            onChange={(event) => setQuery(event.target.value)}
                            placeholder="Filter containers"
                            aria-label="Filter containers"
                            className={cn('h-8 pl-8', query && 'border-primary')}
                        />
                    </div>
                </header>

                {docker.state === 'failed' && (
                    <p className="border-b bg-warn/10 px-3 py-2 text-sm text-warn">
                        Could not refresh at {clock(docker.checkedAt)}: {docker.message.replace(/\.$/, '')}. Showing the last list.
                    </p>
                )}

                <div className="flex min-h-0 flex-1">
                    <div className="flex min-w-0 flex-1 flex-col">
                        {docker.containers.length === 0 ? (
                            <p className="p-4 text-sm text-muted-foreground">No containers on this machine yet. docker ps -a lists none.</p>
                        ) : shown.length === 0 ? (
                            <p className="p-4 text-sm text-muted-foreground">No container matches “{query.trim()}”.</p>
                        ) : (
                            <div className="min-h-0 flex-1 overflow-auto px-3">
                                <table className="w-full min-w-[60rem] table-fixed text-sm">
                                    <thead className="text-left text-muted-foreground">
                                        <tr className="border-b">
                                            <th className="py-1.5 pr-3 pl-2 font-normal">Name</th>
                                            <th className="w-44 py-1.5 pr-3 font-normal">Image</th>
                                            <th className="w-48 py-1.5 pr-3 font-normal">Status</th>
                                            <th className="w-20 py-1.5 pr-3 text-right font-normal">CPU</th>
                                            <th className="w-36 py-1.5 pr-3 text-right font-normal">Memory</th>
                                            <th className="w-44 py-1.5 font-normal">Ports</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {shown.map((container) => (
                                            <ContainerRow
                                                key={container.id}
                                                container={container}
                                                stats={statsByName.get(container.name)}
                                                selected={container.name === selected?.name}
                                                onSelect={(name) => setSelectedName((current) => (current === name ? null : name))}
                                            />
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        )}
                    </div>
                    {selected && (
                        <ResizableSide
                            storageKey="mssh-container-panel-width"
                            label="Resize container details"
                            initial={384}
                            min={320}
                            keep={320}
                        >
                            <ContainerPanel
                                key={selected.name}
                                connectionId={connectionId}
                                container={selected}
                                stats={statsByName.get(selected.name)}
                                history={docker.history[selected.name] ?? []}
                                onClose={() => setSelectedName(null)}
                                onOpenShell={onOpenShell}
                                onFollowLogs={onFollowLogs}
                            />
                        </ResizableSide>
                    )}
                </div>
            </section>
        </div>
    )
}
