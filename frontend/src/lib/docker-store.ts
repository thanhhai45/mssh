import {useCallback, useSyncExternalStore} from 'react'

import {
    api,
    onDocker,
    type DockerContainer,
    type DockerPoint,
    type DockerSnapshot,
    type DockerState,
    type DockerStats,
    type DockerUpdate,
} from '@/lib/api'

const HISTORY_SIZE = 60

export type MachineDocker = {
    state: DockerState | 'waiting'
    message: string
    version: string
    containers: DockerContainer[]
    stats: DockerStats[]
    measured: boolean
    troubled: number
    checkedAt: number
    history: Record<string, DockerPoint[]>
}

const WAITING: MachineDocker = {
    state: 'waiting',
    message: '',
    version: '',
    containers: [],
    stats: [],
    measured: false,
    troubled: 0,
    checkedAt: 0,
    history: {},
}

type Entry = {
    value: MachineDocker
    listeners: Set<() => void>
    stopListening: () => void
}

const entries = new Map<string, Entry>()

function publish(entry: Entry, value: MachineDocker) {
    entry.value = value
    for (const listener of entry.listeners) listener()
}

const ACTIVE_STATES = new Set(['running', 'restarting', 'paused'])

export function isActive(container: DockerContainer): boolean {
    return ACTIVE_STATES.has(container.state)
}

function withStats(history: Record<string, DockerPoint[]>, update: DockerUpdate): Record<string, DockerPoint[]> {
    const active = new Set(update.containers.filter(isActive).map((container) => container.name))
    const next: Record<string, DockerPoint[]> = {}
    for (const [name, points] of Object.entries(history)) {
        if (active.has(name)) next[name] = points
    }
    if (!update.measured) return next
    for (const measured of update.stats) {
        if (!active.has(measured.name)) continue
        const points = next[measured.name] ?? []
        const last = points.at(-1)
        if (last && last.at >= update.checkedAt) continue
        const point = {at: update.checkedAt, cpuPercent: measured.cpuPercent, memoryBytes: measured.memoryBytes}
        next[measured.name] = [...points, point].slice(-HISTORY_SIZE)
    }
    return next
}

function apply(entry: Entry, update: DockerUpdate) {
    const current = entry.value
    if (update.checkedAt > 0 && update.checkedAt < current.checkedAt) return
    const keepsHistory = update.state === 'ready' || update.state === 'failed'
    publish(entry, {
        state: update.state,
        message: update.message,
        version: update.version,
        containers: update.containers ?? [],
        stats: update.stats ?? [],
        measured: update.measured,
        troubled: update.troubled,
        checkedAt: update.checkedAt,
        history: keepsHistory ? withStats(current.history, update) : {},
    })
}

function backfill(entry: Entry, snapshot: DockerSnapshot) {
    const current = entry.value
    if (current.state === 'waiting') {
        apply(entry, snapshot.latest)
        publish(entry, {...entry.value, history: snapshot.history ?? {}})
        return
    }
    const history = {...current.history}
    for (const [name, points] of Object.entries(snapshot.history ?? {})) {
        const firstHeld = history[name]?.[0]?.at ?? Number.POSITIVE_INFINITY
        const older = points.filter((point) => point.at < firstHeld)
        if (older.length > 0) history[name] = [...older, ...(history[name] ?? [])].slice(-HISTORY_SIZE)
    }
    publish(entry, {...current, history})
}

function subscribe(connectionId: string, listener: () => void): () => void {
    let entry = entries.get(connectionId)
    if (!entry) {
        const created: Entry = {value: WAITING, listeners: new Set(), stopListening: () => {}}
        entries.set(connectionId, created)
        created.stopListening = onDocker(connectionId, (update) => apply(created, update))
        api.dockerOf(connectionId)
            .then((snapshot) => {
                if (snapshot && entries.get(connectionId) === created) backfill(created, snapshot)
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

export function useDocker(connectionId: string | undefined): MachineDocker {
    const subscribeToMachine = useCallback(
        (listener: () => void) => (connectionId ? subscribe(connectionId, listener) : () => {}),
        [connectionId],
    )
    return useSyncExternalStore(subscribeToMachine, () =>
        connectionId ? (entries.get(connectionId)?.value ?? WAITING) : WAITING,
    )
}

const STOPPED_ON_PURPOSE = new Set([0, 130, 137, 143])

export function isTroubled(container: DockerContainer): boolean {
    if (container.state === 'restarting' || container.state === 'dead') return true
    if (container.state === 'exited' && !STOPPED_ON_PURPOSE.has(container.exitCode)) return true
    return container.health === 'unhealthy'
}

export function containerDotClass(container: DockerContainer): string {
    if (isTroubled(container)) {
        return container.state === 'exited' || container.state === 'dead' ? 'bg-bad' : 'bg-warn'
    }
    if (container.state === 'running') return 'bg-ok'
    return 'bg-muted-foreground/40'
}

const SAFE_NAME = /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/

export function shellCommand(name: string): string | null {
    if (!SAFE_NAME.test(name)) return null
    return `docker exec -it ${name} sh -c 'command -v bash >/dev/null && exec bash || exec sh'`
}
