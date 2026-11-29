import {useState, type ReactNode} from 'react'

import {TimeSeries, type TimeValue} from '@/components/charts/time-series'
import {Panel, type PanelState} from '@/components/machine/panel'
import type {DiskForecast, MetricsPoint, ProbeReport, ProbeUpdates} from '@/lib/api'
import {formatBytes} from '@/lib/bytes'
import {
    fullIn,
    fullInClass,
    gigabytes,
    levelClass,
    levelTextClass,
    longUptime,
    percent,
    rate,
    usedPercent,
} from '@/lib/metrics-format'
import {useDiskForecast, useMetricsHistory} from '@/lib/metrics-history'
import type {MachineMetrics} from '@/lib/metrics-store'
import {useProbe, useTopProcesses} from '@/lib/probe-store'
import {cn} from '@/lib/utils'

const DASH = '—'

const RANGES = [
    {label: '15m', minutes: 15, spoken: 'the last 15 minutes'},
    {label: '1h', minutes: 60, spoken: 'the last hour'},
    {label: '6h', minutes: 360, spoken: 'the last 6 hours'},
] as const

type Range = (typeof RANGES)[number]

function RangePicker({value, onChange}: {value: Range; onChange: (range: Range) => void}) {
    return (
        <span role="group" aria-label="Time range" className="flex rounded-md border p-0.5">
            {RANGES.map((range) => (
                <button
                    key={range.label}
                    type="button"
                    aria-pressed={range === value}
                    onClick={() => onChange(range)}
                    className={cn(
                        'rounded px-2 font-mono text-sm transition',
                        range === value ? 'bg-muted text-foreground' : 'text-muted-foreground hover:text-foreground',
                    )}
                >
                    {range.label}
                </button>
            ))}
        </span>
    )
}

const RUNTIME_LABEL: Record<string, string> = {
    ruby: 'Ruby',
    node: 'Node.js',
    python: 'Python',
    php: 'PHP',
    go: 'Go',
    java: 'Java',
    nginx: 'nginx',
    docker: 'Docker',
    postgres: 'PostgreSQL client',
    mysql: 'MySQL client',
    redis: 'Redis',
}

function series(points: MetricsPoint[], pick: (point: MetricsPoint) => number): TimeValue[] {
    return points.map((point) => ({at: point.at, value: pick(point)}))
}

function Bar({percent: value, className}: {percent: number; className?: string}) {
    const clamped = Math.min(100, Math.max(0, value))
    return (
        <span aria-hidden className="block h-1.5 overflow-hidden rounded-full bg-muted-foreground/15">
            <span className={cn('block h-full rounded-full bg-primary transition-[width] duration-500', className)} style={{width: `${clamped}%`}}/>
        </span>
    )
}

function Row({label, value, className}: {label: ReactNode; value: ReactNode; className?: string}) {
    return (
        <div className={cn('flex items-center gap-2 text-sm', className)}>
            <span className="flex-1 text-muted-foreground">{label}</span>
            <span className="font-mono tabular-nums">{value}</span>
        </div>
    )
}

function updatesText(updates: ProbeUpdates | null, checking: boolean): string {
    if (checking) return 'Checking…'
    if (!updates) return 'Unknown'
    if (updates.count === 0) return 'Up to date'
    const security = updates.security ? `, ${updates.security} security` : ''
    return `${updates.count} available${security}`
}

function Notice({title, children}: {title: string; children: ReactNode}) {
    return (
        <div className="flex flex-1 items-center justify-center p-6">
            <div className="max-w-sm rounded-xl border border-dashed bg-card p-6 text-center">
                <p className="font-medium text-card-foreground">{title}</p>
                <p className="mt-1 text-muted-foreground">{children}</p>
            </div>
        </div>
    )
}

export function ServerTab({connectionId, connected, kind, metrics}: {
    connectionId: string
    connected: boolean
    kind: string
    metrics: MachineMetrics
}) {
    const readable = connected && metrics.state !== 'unsupported' && metrics.state !== 'no-commands' && kind !== 'ssm'
    const [range, setRange] = useState<Range>(RANGES[0])
    const probe = useProbe(connectionId)
    const top = useTopProcesses(connectionId, readable)
    const history = useMetricsHistory(connectionId, readable && range !== RANGES[0] ? range.minutes : null)
    const forecast = useDiskForecast(connectionId, readable)

    if (!connected) {
        return <Notice title="Not connected">Connect to see CPU, memory, disks, processes and runtimes.</Notice>
    }
    if (kind === 'ssm' || metrics.state === 'no-commands') {
        return <Notice title="Needs SSM-SSH">This connection runs a program, not SSH, so mssh cannot read the machine. Use the SSM-SSH kind to see it here.</Notice>
    }
    if (metrics.state === 'unsupported') {
        return <Notice title="Linux only">mssh reads /proc to describe a machine, and this one is not Linux.</Notice>
    }

    const state: PanelState = metrics.state === 'live' ? 'live' : metrics.state === 'stale' ? 'stale' : 'loading'
    const sample = metrics.sample
    const live = range === RANGES[0]
    const points = live ? metrics.points : (history.points ?? [])
    const windowMs = range.minutes * 60 * 1000
    const historyNote = live
        ? null
        : history.error ?? (history.points?.length === 0 ? 'Nothing kept yet. mssh keeps one point a minute while a machine is open.' : null)
    const machine = probe?.machine ?? null

    return (
        <div className="grid grid-cols-1 gap-3 p-4 md:grid-cols-2 xl:grid-cols-3">
            <CPUPanel
                state={state}
                message={metrics.message}
                metrics={metrics}
                cpuModel={machine?.cpuModel}
                points={points}
                windowMs={windowMs}
                range={range}
                onRange={setRange}
                note={historyNote}
            />
            <MemoryPanel state={state} message={metrics.message} metrics={metrics}/>

            <Panel title="Disks" state={state} message={metrics.message}>
                {(sample?.disks ?? []).map((disk) => {
                    const used = usedPercent(disk)
                    const inodes = disk.inodesTotal > 0 ? `Inodes ${percent((disk.inodesUsed / disk.inodesTotal) * 100)}` : ''
                    return (
                        <div key={disk.mount} className="flex flex-col gap-1.5">
                            <div className="flex items-baseline gap-2 text-sm">
                                <span className="font-mono">{disk.mount}</span>
                                <span className="min-w-0 truncate text-muted-foreground" title={disk.filesystem}>{disk.filesystem}</span>
                                <span className="ml-auto shrink-0 text-muted-foreground">
                                    {gigabytes(disk.usedBytes)} of {gigabytes(disk.usedBytes + disk.availableBytes)} GB
                                </span>
                                <span className={cn('font-mono tabular-nums', levelTextClass(used))}>{percent(used)}</span>
                            </div>
                            <Bar percent={used} className={levelClass(used)}/>
                            {(inodes || (disk.mount === '/' && forecast)) && (
                                <span className="flex gap-3 text-sm text-muted-foreground">
                                    {inodes && <span>{inodes}</span>}
                                    {disk.mount === '/' && forecast && <ForecastText forecast={forecast}/>}
                                </span>
                            )}
                        </div>
                    )
                })}
            </Panel>

            <Panel title="Network" state={state} message={metrics.message}>
                {[
                    {label: 'In', value: sample?.receivedPerSecond, pick: (point: MetricsPoint) => point.received, color: 'text-info'},
                    {label: 'Out', value: sample?.sentPerSecond, pick: (point: MetricsPoint) => point.sent, color: 'text-ok'},
                ].map((direction) => (
                    <div key={direction.label} className="flex flex-col gap-1">
                        <div className="flex items-baseline gap-2">
                            <span className="text-sm text-muted-foreground">{direction.label}</span>
                            <span className="font-mono text-lg font-medium tabular-nums">
                                {direction.value != null ? rate(direction.value) : DASH}
                            </span>
                        </div>
                        <TimeSeries
                            values={series(points, direction.pick)}
                            windowMs={windowMs}
                            height={34}
                            label={`Network ${direction.label.toLowerCase()} over ${range.spoken}`}
                            format={rate}
                            className={direction.color}
                        />
                    </div>
                ))}
                <span className="text-sm text-muted-foreground">All interfaces except loopback, Docker and bridges.</span>
            </Panel>

            <LoadPanel state={state} message={metrics.message} metrics={metrics} probe={probe}/>

            <Panel
                title="Top processes"
                className="md:col-span-2"
                state={top.processes ? 'live' : top.error ? 'error' : 'loading'}
                message={top.error ?? 'Reading processes…'}
                aside="every 5 s"
            >
                {top.processes && top.processes.length === 0 ? (
                    <p className="text-sm text-muted-foreground">
                        This machine's ps cannot sort by CPU (BusyBox). Install procps to see the top processes.
                    </p>
                ) : (
                    <table className="w-full table-fixed text-sm">
                        <thead className="text-left text-muted-foreground">
                            <tr className="border-b">
                                <th className="w-20 py-1.5 font-normal">PID</th>
                                <th className="w-28 py-1.5 font-normal">User</th>
                                <th className="py-1.5 font-normal">Command</th>
                                <th className="w-20 py-1.5 text-right font-normal">CPU</th>
                                <th className="w-24 py-1.5 text-right font-normal">Memory</th>
                            </tr>
                        </thead>
                        <tbody>
                            {top.processes?.map((process) => (
                                <tr key={process.pid} className="border-b last:border-0">
                                    <td className="py-1.5 font-mono text-muted-foreground tabular-nums">{process.pid}</td>
                                    <td className="truncate py-1.5">{process.user}</td>
                                    <td className="truncate py-1.5 font-mono" title={process.command}>{process.command}</td>
                                    <td className="py-1.5 text-right font-mono tabular-nums">{process.cpuPercent.toFixed(1)}%</td>
                                    <td className="py-1.5 text-right font-mono tabular-nums">{formatBytes(process.memoryBytes)}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                )}
            </Panel>

            <Panel
                title="Runtimes"
                aside="checked at connect"
                state={machine ? 'live' : probe?.state === 'failed' ? 'error' : 'loading'}
                message={probe?.state === 'failed' ? probe.message : 'Looking for runtimes…'}
            >
                {machine && machine.runtimes.length === 0 && (
                    <p className="text-sm text-muted-foreground">None of Ruby, Node.js, Python, PHP, Go, Java, nginx, Docker, PostgreSQL, MySQL or Redis found.</p>
                )}
                {machine?.runtimes.map((runtime) => (
                    <div key={runtime.name} className="flex items-center gap-2 text-sm" title={runtime.path}>
                        <span className="flex-1">{RUNTIME_LABEL[runtime.name] ?? runtime.name}</span>
                        <span className="font-mono tabular-nums">{runtime.version}</span>
                        <span className="w-14 text-right text-muted-foreground">{runtime.manager}</span>
                    </div>
                ))}
            </Panel>

            <Panel
                title="System"
                className="md:col-span-full"
                state={machine ? 'live' : probe?.state === 'failed' ? 'error' : 'loading'}
                message={probe?.state === 'failed' ? probe.message : 'Describing the machine…'}
            >
                {machine && (
                    <dl className="grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-6 gap-y-3 text-sm">
                        {[
                            {label: 'OS', value: machine.os || DASH},
                            {label: 'Kernel', value: machine.kernel || DASH},
                            {label: 'Architecture', value: machine.architecture || DASH},
                            {label: 'Hostname', value: machine.hostname || DASH},
                            {label: 'Instance', value: machine.instanceType || DASH},
                            {label: 'Package updates', value: updatesText(probe?.updates ?? null, probe?.checkingUpdates ?? false)},
                        ].map((item) => (
                            <div key={item.label} className="flex min-w-0 flex-col gap-0.5">
                                <dt className="text-muted-foreground">{item.label}</dt>
                                <dd className="truncate" title={item.value}>{item.value}</dd>
                            </div>
                        ))}
                    </dl>
                )}
            </Panel>
        </div>
    )
}

function ForecastText({forecast}: {forecast: DiskForecast}) {
    return (
        <span className={cn('ml-auto', fullInClass(forecast.daysUntilFull))} title="From how much / grew over the last 24 hours">
            {fullIn(forecast.daysUntilFull)}
        </span>
    )
}

type MetricsPanelProps = {state: PanelState; message: string; metrics: MachineMetrics}

type CPUPanelProps = MetricsPanelProps & {
    cpuModel?: string
    points: MetricsPoint[]
    windowMs: number
    range: Range
    onRange: (range: Range) => void
    note: string | null
}

function CPUPanel({state, message, metrics, cpuModel, points: shown, windowMs, range, onRange, note}: CPUPanelProps) {
    const sample = metrics.sample
    const peak = shown.reduce<MetricsPoint | null>((best, point) => (!best || point.cpu > best.cpu ? point : best), null)
    const detail = [
        sample ? `${sample.cores} vCPU` : null,
        cpuModel || null,
        peak ? `peak ${percent(peak.cpu)} at ${new Date(peak.at).toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'})}` : null,
    ].filter(Boolean).join(' · ')

    return (
        <Panel
            title="CPU"
            className="md:col-span-2"
            value={sample?.cpuPercent != null ? percent(sample.cpuPercent) : DASH}
            detail={detail}
            aside={<RangePicker value={range} onChange={onRange}/>}
            state={state}
            message={message}
        >
            <TimeSeries
                values={series(shown, (point) => point.cpu)}
                windowMs={windowMs}
                height={140}
                max={100}
                fill
                grid
                ticks={4}
                label={`CPU usage over ${range.spoken}`}
                format={percent}
                className="text-primary"
            />
            {note && <p className="text-sm text-muted-foreground">{note}</p>}
            {sample?.corePercents && (
                <div className="grid grid-cols-[repeat(auto-fit,minmax(130px,1fr))] gap-x-4 gap-y-2.5">
                    {sample.corePercents.map((core, index) => (
                        <div key={index} className="flex flex-col gap-1">
                            <Row label={`Core ${index}`} value={percent(core)}/>
                            <Bar percent={core}/>
                        </div>
                    ))}
                </div>
            )}
        </Panel>
    )
}

function MemoryPanel({state, message, metrics}: MetricsPanelProps) {
    const sample = metrics.sample
    const total = sample?.memoryTotalBytes ?? 0
    const used = sample?.memoryUsedBytes ?? 0
    const cache = Math.min(sample?.memoryCacheBytes ?? 0, Math.max(0, total - used))
    const free = Math.max(0, total - used - cache)
    const share = (bytes: number) => (total > 0 ? (bytes / total) * 100 : 0)

    return (
        <Panel
            title="Memory"
            value={sample ? `${gigabytes(used)} GB` : DASH}
            detail={sample ? `of ${gigabytes(total)} GB` : undefined}
            state={state}
            message={message}
        >
            <div aria-hidden className="flex h-2.5 overflow-hidden rounded-full bg-muted-foreground/15">
                <span className="bg-primary" style={{width: `${share(used)}%`}}/>
                <span className="bg-info" style={{width: `${share(cache)}%`}}/>
            </div>
            <Row label={<span className="flex items-center gap-2"><span className="size-2 rounded-sm bg-primary"/>Used by apps</span>} value={formatBytes(used)}/>
            <Row label={<span className="flex items-center gap-2"><span className="size-2 rounded-sm bg-info"/>Cache and buffers</span>} value={formatBytes(cache)}/>
            <Row label={<span className="flex items-center gap-2"><span className="size-2 rounded-sm bg-muted-foreground/30"/>Free</span>} value={formatBytes(free)}/>
            <Row
                className="border-t pt-2"
                label="Swap"
                value={sample && sample.swapTotalBytes > 0
                    ? `${formatBytes(sample.swapUsedBytes)} of ${formatBytes(sample.swapTotalBytes)}`
                    : 'None'}
            />
        </Panel>
    )
}

function LoadPanel({state, message, metrics, probe}: MetricsPanelProps & {probe: ProbeReport | null}) {
    const sample = metrics.sample
    const cores = sample?.cores || 1
    const lastReboot = sample ? new Date(Date.parse(sample.at) - sample.uptimeSeconds * 1000) : null
    const reboot = probe?.machine?.rebootRequired

    return (
        <Panel title="Load and uptime" state={state} message={message}>
            {(['1 min', '5 min', '15 min'] as const).map((label, index) => {
                const load = sample?.load[index] ?? 0
                return (
                    <div key={label} className="flex items-center gap-2.5 text-sm">
                        <span className="w-14 text-muted-foreground">{label}</span>
                        <span className="flex-1"><Bar percent={(load / cores) * 100} className={levelClass((load / cores) * 100)}/></span>
                        <span className="w-12 text-right font-mono tabular-nums">{load.toFixed(2)}</span>
                    </div>
                )
            })}
            <p className="text-sm text-muted-foreground">
                Bars are relative to {cores} {cores === 1 ? 'core' : 'cores'}; a full bar means every core is busy.
            </p>
            <div className="flex flex-col gap-2 border-t pt-3">
                <Row label="Up for" value={sample ? longUptime(sample.uptimeSeconds) : DASH}/>
                <Row
                    label="Last reboot"
                    value={lastReboot
                        ? lastReboot.toLocaleString([], {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'})
                        : DASH}
                />
                <Row
                    label="Reboot required"
                    value={<span className={cn(reboot && 'text-warn')}>{reboot == null ? DASH : reboot ? 'Yes' : 'No'}</span>}
                />
            </div>
        </Panel>
    )
}
