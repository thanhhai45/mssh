import type {MetricsDisk} from '@/lib/api'

const GIB = 1024 ** 3

export function levelClass(percent: number): string {
    if (percent >= 90) return 'bg-bad'
    if (percent >= 70) return 'bg-warn'
    return 'bg-primary'
}

export function levelTextClass(percent: number): string | undefined {
    if (percent >= 90) return 'text-bad'
    if (percent >= 70) return 'text-warn'
    return undefined
}

export function rate(bytesPerSecond: number): string {
    if (bytesPerSecond >= 1024 ** 2) return `${(bytesPerSecond / 1024 ** 2).toFixed(1)} MB/s`
    if (bytesPerSecond >= 1024) return `${Math.round(bytesPerSecond / 1024)} KB/s`
    return `${Math.round(bytesPerSecond)} B/s`
}

export function shortUptime(seconds: number): string {
    const days = Math.floor(seconds / 86400)
    const hours = Math.floor((seconds % 86400) / 3600)
    return days > 0 ? `${days}d ${hours}h` : `${hours}h ${Math.floor((seconds % 3600) / 60)}m`
}

export function longUptime(seconds: number): string {
    const days = Math.floor(seconds / 86400)
    const hours = Math.floor((seconds % 86400) / 3600)
    if (days > 0) return `${days} ${days === 1 ? 'day' : 'days'} ${hours} h`
    return `${hours} h ${Math.floor((seconds % 3600) / 60)} min`
}

export function gigabytes(bytes: number): string {
    const value = bytes / GIB
    return value < 10 ? value.toFixed(1) : String(Math.round(value))
}

export function usedPercent(disk: MetricsDisk): number {
    const usable = disk.usedBytes + disk.availableBytes
    return usable > 0 ? (disk.usedBytes / usable) * 100 : 0
}

export function percent(value: number): string {
    return `${Math.round(value)}%`
}

export function fullIn(days: number): string {
    if (days < 1) return 'Full within a day'
    const rounded = Math.round(days)
    return `Full in about ${rounded} ${rounded === 1 ? 'day' : 'days'}`
}

export function fullInClass(days: number): string {
    if (days <= 7) return 'text-bad'
    if (days <= 30) return 'text-warn'
    return 'text-muted-foreground'
}
