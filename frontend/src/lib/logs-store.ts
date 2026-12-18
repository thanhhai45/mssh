import {useCallback, useEffect, useState, useSyncExternalStore} from 'react'

import {api, errorMessage, onLogs, type LogLine, type LogSource, type LogsState, type LogsUpdate} from '@/lib/api'

const RING_SIZE = 1000

export type MachineLogs = {
    sourceId: string | null
    run: number
    state: LogsState | 'idle'
    message: string
    first: number
    lines: LogLine[]
    perSecond: number
    errors: number
    warnings: number
    skipped: number
    unseenErrors: number
}

const IDLE: MachineLogs = {
    sourceId: null,
    run: 0,
    state: 'idle',
    message: '',
    first: 0,
    lines: [],
    perSecond: 0,
    errors: 0,
    warnings: 0,
    skipped: 0,
    unseenErrors: 0,
}

type Entry = {
    value: MachineLogs
    wanted: string | null
    listeners: Set<() => void>
    stopListening: () => void
}

type Seen = {sourceId: string | null; run: number; errors: number}

const entries = new Map<string, Entry>()
const seen = new Map<string, Seen>()

function unseenOf(connectionId: string, value: MachineLogs): number {
    const last = seen.get(connectionId)
    if (!last || last.sourceId !== value.sourceId || last.run !== value.run) return value.errors
    return Math.max(0, value.errors - last.errors)
}

function publish(connectionId: string, entry: Entry, value: MachineLogs) {
    entry.value = {...value, unseenErrors: unseenOf(connectionId, value)}
    for (const listener of entry.listeners) listener()
}

function mergeLines(
    currentFirst: number,
    current: LogLine[],
    incomingFirst: number,
    incoming: LogLine[],
): {first: number; lines: LogLine[]} {
    if (current.length === 0) return trim(incomingFirst, incoming)
    if (incoming.length === 0) return {first: currentFirst, lines: current}

    const currentEnd = currentFirst + current.length
    const incomingEnd = incomingFirst + incoming.length
    if (incomingFirst > currentEnd) return trim(currentFirst, [...current, ...incoming])

    const head = incomingFirst < currentFirst ? incoming.slice(0, currentFirst - incomingFirst) : []
    const tail = incomingEnd > currentEnd ? incoming.slice(Math.max(0, currentEnd - incomingFirst)) : []
    if (head.length === 0 && tail.length === 0) return {first: currentFirst, lines: current}
    return trim(Math.min(currentFirst, incomingFirst), [...head, ...current, ...tail])
}

function trim(first: number, lines: LogLine[]): {first: number; lines: LogLine[]} {
    if (lines.length <= RING_SIZE) return {first, lines}
    const extra = lines.length - RING_SIZE
    return {first: first + extra, lines: lines.slice(extra)}
}

function apply(connectionId: string, entry: Entry, update: LogsUpdate) {
    if (entry.wanted && update.sourceId !== entry.wanted) return
    const current = entry.value
    if (current.sourceId === update.sourceId && update.run < current.run) return
    const sameRun = current.sourceId === update.sourceId && current.run === update.run
    const merged = sameRun
        ? mergeLines(current.first, current.lines, update.first, update.lines)
        : trim(update.first, update.lines)

    publish(connectionId, entry, {
        sourceId: update.sourceId,
        run: update.run,
        state: update.state,
        message: update.message,
        first: merged.first,
        lines: merged.lines,
        perSecond: update.perSecond,
        errors: update.errors,
        warnings: update.warnings,
        skipped: (sameRun ? current.skipped : 0) + update.dropped,
        unseenErrors: 0,
    })
}

function subscribe(connectionId: string, listener: () => void): () => void {
    let entry = entries.get(connectionId)
    if (!entry) {
        const created: Entry = {value: IDLE, wanted: null, listeners: new Set(), stopListening: () => {}}
        entries.set(connectionId, created)
        created.stopListening = onLogs(connectionId, (update) => apply(connectionId, created, update))
        api.logsOf(connectionId)
            .then((snapshot) => {
                if (snapshot && entries.get(connectionId) === created) apply(connectionId, created, snapshot)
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
        entries.delete(connectionId)
    }
}

export function useLogs(connectionId: string | undefined): MachineLogs {
    const subscribeToMachine = useCallback(
        (listener: () => void) => (connectionId ? subscribe(connectionId, listener) : () => {}),
        [connectionId],
    )
    return useSyncExternalStore(subscribeToMachine, () =>
        connectionId ? (entries.get(connectionId)?.value ?? IDLE) : IDLE,
    )
}

export async function followLogs(connectionId: string, sourceId: string): Promise<void> {
    const entry = entries.get(connectionId)
    if (entry) {
        entry.wanted = sourceId
        if (entry.value.sourceId !== sourceId) {
            publish(connectionId, entry, {...IDLE, sourceId, state: 'starting'})
        }
    }
    const snapshot = await api.followLogSource(connectionId, sourceId)
    const current = entries.get(connectionId)
    if (current && current.wanted === sourceId) apply(connectionId, current, snapshot)
}

export async function clearLogs(connectionId: string): Promise<void> {
    const entry = entries.get(connectionId)
    if (entry) {
        const value = entry.value
        seen.set(connectionId, {sourceId: value.sourceId, run: value.run, errors: 0})
        publish(connectionId, entry, {
            ...value,
            first: value.first + value.lines.length,
            lines: [],
            errors: 0,
            warnings: 0,
            skipped: 0,
        })
    }
    await api.clearLogs(connectionId)
}

export function markLogsSeen(connectionId: string) {
    const entry = entries.get(connectionId)
    if (!entry) return
    const value = entry.value
    const last = seen.get(connectionId)
    if (last && last.sourceId === value.sourceId && last.run === value.run && last.errors === value.errors) return
    seen.set(connectionId, {sourceId: value.sourceId, run: value.run, errors: value.errors})
    publish(connectionId, entry, value)
}

export type LogSources = {
    sources: LogSource[] | null
    error: string | null
    reload: () => void
}

export function useLogSources(connectionId: string | undefined): LogSources {
    const [loaded, setLoaded] = useState<{connectionId: string; sources: LogSource[] | null; error: string | null} | null>(null)
    const [version, setVersion] = useState(0)

    useEffect(() => {
        if (!connectionId) return
        let cancelled = false
        api.listLogSources(connectionId)
            .then((sources) => {
                if (!cancelled) setLoaded({connectionId, sources, error: null})
            })
            .catch((error) => {
                if (!cancelled) setLoaded({connectionId, sources: null, error: errorMessage(error)})
            })
        return () => {
            cancelled = true
        }
    }, [connectionId, version])

    const reload = useCallback(() => setVersion((value) => value + 1), [])
    const current = loaded && loaded.connectionId === connectionId ? loaded : null
    return {sources: current?.sources ?? null, error: current?.error ?? null, reload}
}
