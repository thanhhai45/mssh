import type {ReactNode} from 'react'

import {Meter} from '@/components/charts/meter'
import {Sparkline} from '@/components/charts/sparkline'
import {cn} from '@/lib/utils'

export type MetricsSnapshot = {
    cpuPercent: number
    cpuHistory: number[]
    cores: number
    memoryUsedBytes: number
    memoryTotalBytes: number
    diskRootPercent: number
    networkInBytesPerSecond: number
    networkOutBytesPerSecond: number
    networkHistory: number[]
    load: [number, number, number]
    uptimeSeconds: number
}

const GIB = 1024 ** 3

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

export function MetricsBar({snapshot}: {snapshot?: MetricsSnapshot}) {
    const dash = '—'
    const memoryPercent = snapshot ? (snapshot.memoryUsedBytes / snapshot.memoryTotalBytes) * 100 : 0

    return (
        <div className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-[22px] gap-y-2 border-t bg-surface-sunken px-4 py-1.5">
            <Cell label={snapshot ? `CPU · ${snapshot.cores} vCPU` : 'CPU'} value={snapshot ? `${Math.round(snapshot.cpuPercent)}%` : dash}>
                {snapshot && <Sparkline values={snapshot.cpuHistory} className="text-primary"/>}
            </Cell>
            <Cell
                label="Memory"
                value={snapshot
                    ? `${(snapshot.memoryUsedBytes / GIB).toFixed(1)} / ${Math.round(snapshot.memoryTotalBytes / GIB)} GB`
                    : dash}
            >
                {snapshot && <Meter percent={memoryPercent}/>}
            </Cell>
            <Cell
                label="Disk /"
                value={snapshot ? `${Math.round(snapshot.diskRootPercent)}%` : dash}
                valueClassName={snapshot && snapshot.diskRootPercent >= 70 ? 'text-warn' : undefined}
            >
                {snapshot && <Meter percent={snapshot.diskRootPercent} fillClassName={levelClass(snapshot.diskRootPercent)}/>}
            </Cell>
            <Cell
                label="Network"
                value={snapshot
                    ? `↓ ${rate(snapshot.networkInBytesPerSecond)}  ↑ ${rate(snapshot.networkOutBytesPerSecond)}`
                    : dash}
            >
                {snapshot && <Sparkline values={snapshot.networkHistory} className="text-info"/>}
            </Cell>
            <Cell label="Load 1 · 5 · 15 min" value={snapshot ? snapshot.load.map((value) => value.toFixed(2)).join(' ') : dash}/>
            <Cell label="Uptime" value={snapshot ? uptime(snapshot.uptimeSeconds) : dash}/>

            <span className="ml-auto flex items-center gap-1.5 text-xs text-muted-foreground">
                <span className={cn('size-1.5 rounded-full', snapshot ? 'bg-ok' : 'bg-muted-foreground/40')}/>
                {snapshot ? 'Live · 3 s' : 'Not collected yet'}
            </span>
        </div>
    )
}
