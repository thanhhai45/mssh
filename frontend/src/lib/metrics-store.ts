import {useCallback, useSyncExternalStore} from 'react'

import {
    api,
    onMetrics,
    type MachineMetricsView,
    type MetricsPoint,
    type MetricsSample,
    type MetricsState,
    type MetricsUpdate,
} from '@/lib/api'

export type MachineMetrics = {
    state: MetricsState | 'waiting'
    message: string
    sample: MetricsSample | null
    points: MetricsPoint[]
}

const HISTORY_SIZE = 300
const STALE_AFTER_MS = 10_000

const WAITING: MachineMetrics = {state: 'waiting', message: '', sample: null, points: []}

type Entry = {
    value: MachineMetrics
    listeners: Set<() => void>
    stopListening: () => void
    staleTimer?: ReturnType<typeof setTimeout>
}

const entries = new Map<string, Entry>()

function publish(entry: Entry, value: MachineMetrics) {
    entry.value = value
    for (const listener of entry.listeners) listener()
}

function withPoint(points: MetricsPoint[], point: MetricsPoint): MetricsPoint[] {
    const last = points.at(-1)
    if (last && last.at >= point.at) return points
    const next = [...points, point]
    return next.length > HISTORY_SIZE ? next.slice(-HISTORY_SIZE) : next
}

function markStaleLater(entry: Entry) {
    clearTimeout(entry.staleTimer)
    entry.staleTimer = setTimeout(() => {
        if (entry.value.state !== 'live') return
        publish(entry, {...entry.value, state: 'stale', message: 'No new numbers for 10 seconds'})
    }, STALE_AFTER_MS)
}

function apply(entry: Entry, update: MetricsUpdate) {
    const current = entry.value
    if (update.state === 'live' && update.sample) {
        const points = update.point ? withPoint(current.points, update.point) : current.points
        publish(entry, {state: 'live', message: '', sample: update.sample, points})
        markStaleLater(entry)
        return
    }
    clearTimeout(entry.staleTimer)
    if (update.state === 'stale') {
        publish(entry, {...current, state: 'stale', message: update.message})
        return
    }
    publish(entry, {state: update.state, message: update.message, sample: null, points: []})
}

function backfill(entry: Entry, view: MachineMetricsView) {
    const current = entry.value
    const firstHeld = current.points[0]?.at ?? Number.POSITIVE_INFINITY
    const older = view.history.filter((point) => point.at < firstHeld)
    const points = [...older, ...current.points].slice(-HISTORY_SIZE)

    if (current.state === 'waiting' && view.latest) {
        apply(entry, view.latest)
        publish(entry, {...entry.value, points})
        return
    }
    if (older.length > 0) publish(entry, {...current, points})
}

function subscribe(connectionId: string, listener: () => void): () => void {
    let entry = entries.get(connectionId)
    if (!entry) {
        const created: Entry = {value: WAITING, listeners: new Set(), stopListening: () => {}}
        entries.set(connectionId, created)
        created.stopListening = onMetrics(connectionId, (update) => apply(created, update))
        api.metricsOf(connectionId)
            .then((view) => {
                if (entries.get(connectionId) === created) backfill(created, view)
            })
            .catch(() => {})
        entry = created
    }

    const subscribed = entry
    subscribed.listeners.add(listener)
    return () => {
        subscribed.listeners.delete(listener)
        if (subscribed.listeners.size > 0) return
        subscribed.stopListening()
        clearTimeout(subscribed.staleTimer)
        entries.delete(connectionId)
    }
}

export function useMetrics(connectionId: string | undefined): MachineMetrics {
    const subscribeToMachine = useCallback(
        (listener: () => void) => (connectionId ? subscribe(connectionId, listener) : () => {}),
        [connectionId],
    )
    return useSyncExternalStore(subscribeToMachine, () =>
        connectionId ? (entries.get(connectionId)?.value ?? WAITING) : WAITING,
    )
}
