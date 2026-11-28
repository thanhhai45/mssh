import type {ReactNode} from 'react'

import {Meter} from '@/components/charts/meter'
import {Sparkline} from '@/components/charts/sparkline'
import type {MetricsDisk} from '@/lib/api'
import type {MachineMetrics} from '@/lib/metrics-store'
import {cn} from '@/lib/utils'

const GIB = 1024 ** 3
const SPARKLINE_POINTS = 20
const DASH = '—'

function levelClass(percent: number): string {
    if (percent >= 90) return 'bg-bad'
    if (percent >= 70) return 'bg-warn'
    return 'bg-primary'
}

function rate(bytesPerSecond: number): string {
    if (bytesPerSecond >= 1024 ** 2) return `${(bytesPerSecond / 1024 ** 2).toFixed(1)} MB/s`
    if (bytesPerSecond >= 1024) return `${Math.round(bytesPerSecond / 1024)} KB/s`
    return `${Math.round(bytesPerSecond)} B/s`
}

function uptime(seconds: number): string {
    const days = Math.floor(seconds / 86400)
    const hours = Math.floor((seconds % 86400) / 3600)
    return days > 0 ? `${days}d ${hours}h` : `${hours}h ${Math.floor((seconds % 3600) / 60)}m`
}

function gigabytes(bytes: number): string {
    const value = bytes / GIB
    return value < 10 ? value.toFixed(1) : String(Math.round(value))
}

function usedPercent(disk: MetricsDisk): number {
    const usable = disk.usedBytes + disk.availableBytes
    return usable > 0 ? (disk.usedBytes / usable) * 100 : 0
}

type Status = {text: string; dotClassName: string; title?: string}

function statusOf(metrics: MachineMetrics, connected: boolean, kind: string): Status {
    if (!connected) return {text: 'Not connected', dotClassName: 'bg-muted-foreground/40'}
    if (kind === 'ssm' || metrics.state === 'no-commands') {
        return {text: 'Metrics need SSM-SSH', dotClassName: 'bg-muted-foreground/40', title: metrics.message || undefined}
    }
    switch (metrics.state) {
        case 'live':
            return {text: 'Live · 3 s', dotClassName: 'bg-ok'}
        case 'stale':
            return {text: 'Stale', dotClassName: 'bg-warn', title: metrics.message}
        case 'unsupported':
            return {text: 'Linux only', dotClassName: 'bg-muted-foreground/40', title: metrics.message}
        default:
            return {text: 'Collecting…', dotClassName: 'bg-muted-foreground/40'}
    }
}

function Cell({label, value, valueClassName, children}: {
    label: string
    value: string
    valueClassName?: string
    children?: ReactNode
}) {
    return (
        <div className="flex items-center gap-2.5">
            <div className="flex flex-col">
                <span className="text-xs text-muted-foreground">{label}</span>
                <span className={cn('font-mono text-sm font-medium whitespace-pre tabular-nums', valueClassName)}>
                    {value}
                </span>
            </div>
            {children}
        </div>
    )
}

export function MetricsBar({metrics, connected, kind}: {
    metrics: MachineMetrics
    connected: boolean
    kind: string
}) {
    const showing = connected && (metrics.state === 'live' || metrics.state === 'stale')
    const sample = showing ? metrics.sample : null
    const recent = showing ? metrics.points.slice(-SPARKLINE_POINTS) : []
    const status = statusOf(metrics, connected, kind)

    const cpu = sample?.cpuPercent
    const memoryPercent = sample && sample.memoryTotalBytes > 0
        ? (sample.memoryUsedBytes / sample.memoryTotalBytes) * 100
        : null
    const root = sample?.disks?.find((disk) => disk.mount === '/')
    const rootPercent = root ? usedPercent(root) : null
    const received = sample?.receivedPerSecond
    const sent = sample?.sentPerSecond

    return (
        <div className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-[22px] gap-y-2 border-t bg-surface-sunken px-4 py-1.5">
            <div className={cn('contents', metrics.state === 'stale' && '[&>*]:opacity-60')}>
                <Cell label={sample ? `CPU · ${sample.cores} vCPU` : 'CPU'} value={cpu != null ? `${Math.round(cpu)}%` : DASH}>
                    {recent.length > 1 && <Sparkline values={recent.map((point) => point.cpu)} className="text-primary"/>}
                </Cell>
                <Cell
                    label="Memory"
                    value={sample && memoryPercent != null
                        ? `${gigabytes(sample.memoryUsedBytes)} / ${gigabytes(sample.memoryTotalBytes)} GB`
                        : DASH}
                >
                    {memoryPercent != null && <Meter percent={memoryPercent}/>}
                </Cell>
                <Cell
                    label="Disk /"
                    value={rootPercent != null ? `${Math.round(rootPercent)}%` : DASH}
                    valueClassName={rootPercent != null && rootPercent >= 70 ? 'text-warn' : undefined}
                >
                    {rootPercent != null && <Meter percent={rootPercent} fillClassName={levelClass(rootPercent)}/>}
                </Cell>
                <Cell
                    label="Network"
                    value={received != null && sent != null ? `↓ ${rate(received)}  ↑ ${rate(sent)}` : DASH}
                >
                    {recent.length > 1 && (
                        <Sparkline values={recent.map((point) => point.received + point.sent)} className="text-info"/>
                    )}
                </Cell>
                <Cell label="Load 1 · 5 · 15 min" value={sample ? sample.load.map((value) => value.toFixed(2)).join(' ') : DASH}/>
                <Cell label="Uptime" value={sample ? uptime(sample.uptimeSeconds) : DASH}/>
            </div>

            <span className="ml-auto flex items-center gap-1.5 text-xs text-muted-foreground" title={status.title}>
                <span className={cn('size-1.5 rounded-full', status.dotClassName)}/>
                {status.text}
            </span>
        </div>
    )
}
