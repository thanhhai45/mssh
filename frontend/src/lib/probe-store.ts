import {useCallback, useEffect, useState, useSyncExternalStore} from 'react'

import {api, errorMessage, onProbe, type ProbeReport, type TopProcess} from '@/lib/api'

type Entry = {
    report: ProbeReport | null
    listeners: Set<() => void>
    stopListening: () => void
}

const entries = new Map<string, Entry>()

function publish(entry: Entry, report: ProbeReport) {
    entry.report = report
    for (const listener of entry.listeners) listener()
}

function subscribe(connectionId: string, listener: () => void): () => void {
    let entry = entries.get(connectionId)
    if (!entry) {
        const created: Entry = {report: null, listeners: new Set(), stopListening: () => {}}
        entries.set(connectionId, created)
        created.stopListening = onProbe(connectionId, (report) => publish(created, report))
        api.probeOf(connectionId)
            .then((report) => {
                if (report && entries.get(connectionId) === created && !created.report) publish(created, report)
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

export function useProbe(connectionId: string | undefined): ProbeReport | null {
    const subscribeToMachine = useCallback(
        (listener: () => void) => (connectionId ? subscribe(connectionId, listener) : () => {}),
        [connectionId],
    )
    return useSyncExternalStore(subscribeToMachine, () =>
        connectionId ? (entries.get(connectionId)?.report ?? null) : null,
    )
}

const PROCESSES_EVERY_MS = 5000

export type TopProcesses = {
    processes: TopProcess[] | null
    error: string | null
}

export function useTopProcesses(connectionId: string | undefined, enabled: boolean): TopProcesses {
    const [result, setResult] = useState<TopProcesses>({processes: null, error: null})

    useEffect(() => {
        if (!connectionId || !enabled) return
        let cancelled = false
        let waiting = false

        async function load(id: string) {
            if (waiting) return
            waiting = true
            try {
                const processes = await api.topProcesses(id)
                if (!cancelled) setResult({processes, error: null})
            } catch (error) {
                if (!cancelled) setResult((previous) => ({...previous, error: errorMessage(error)}))
            } finally {
                waiting = false
            }
        }

        void load(connectionId)
        const timer = setInterval(() => void load(connectionId), PROCESSES_EVERY_MS)
        return () => {
            cancelled = true
            clearInterval(timer)
            setResult({processes: null, error: null})
        }
    }, [connectionId, enabled])

    return result
}
