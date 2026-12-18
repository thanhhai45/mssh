import {useSyncExternalStore} from 'react'

import {api, onLockChanged, type LockState} from '@/lib/api'

const ACTIVITY_EVERY_MS = 30_000
const ACTIVITY_EVENTS = ['keydown', 'pointerdown', 'wheel'] as const

let state: LockState | null = null
let started = false
let lastReport = 0
let openedWithRecovery = false
const listeners = new Set<() => void>()

function notify() {
    for (const listener of listeners) listener()
}

function publish(next: LockState) {
    state = next
    notify()
}

function reportActivity() {
    if (!state?.enabled || state.locked) return
    const now = Date.now()
    if (now - lastReport < ACTIVITY_EVERY_MS) return
    lastReport = now
    void api.reportActivity().catch(() => {})
}

function start() {
    if (started) return
    started = true
    onLockChanged(publish)
    api.lockState()
        .then((first) => {
            if (!state) publish(first)
        })
        .catch(() => {})
    for (const name of ACTIVITY_EVENTS) {
        window.addEventListener(name, reportActivity, {capture: true, passive: true})
    }
}

function subscribe(listener: () => void): () => void {
    start()
    listeners.add(listener)
    return () => listeners.delete(listener)
}

export function useLockState(): LockState | null {
    return useSyncExternalStore(subscribe, () => state)
}

export function useOpenedWithRecovery(): boolean {
    return useSyncExternalStore(subscribe, () => openedWithRecovery)
}

export function markOpenedWithRecovery(opened: boolean) {
    openedWithRecovery = opened
    notify()
}

export function lockNow() {
    void api.lockApp().catch(() => {})
}

export async function refreshLockState(): Promise<LockState | null> {
    const latest = await api.lockState().catch(() => null)
    if (latest) publish(latest)
    return latest
}
