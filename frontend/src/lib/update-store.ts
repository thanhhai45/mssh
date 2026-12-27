import {useSyncExternalStore} from 'react'

import {api, onUpdateChanged, type UpdateState} from '@/lib/api'

let state: UpdateState | null = null
let dismissed = ''
let started = false
const listeners = new Set<() => void>()

function notify() {
    for (const listener of listeners) listener()
}

function publish(next: UpdateState) {
    state = next
    notify()
}

function start() {
    if (started) return
    started = true
    onUpdateChanged(publish)
    api.updateState()
        .then((first) => {
            if (!state) publish(first)
        })
        .catch(() => {})
}

function subscribe(listener: () => void): () => void {
    start()
    listeners.add(listener)
    return () => listeners.delete(listener)
}

export function useUpdateState(): UpdateState | null {
    return useSyncExternalStore(subscribe, () => state)
}

export function useDismissedUpdate(): string {
    return useSyncExternalStore(subscribe, () => dismissed)
}

export function dismissUpdate(version: string) {
    dismissed = version
    notify()
}

export function hasUpdateNotice(update: UpdateState): boolean {
    return update.latest !== '' && update.phase !== 'checking' && update.phase !== 'disabled'
}
