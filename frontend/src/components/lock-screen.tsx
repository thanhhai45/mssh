import {type FormEvent, useEffect, useRef, useState} from 'react'
import {createPortal} from 'react-dom'
import {LockKeyhole} from 'lucide-react'

import {Button} from '@/components/ui/button'
import {Input} from '@/components/ui/input'
import {api, errorMessage, TOO_SOON, WRONG_KEY, type LockState} from '@/lib/api'
import {lockNow, markOpenedWithRecovery, refreshLockState, useLockState} from '@/lib/lock-store'
import {isShortcut} from '@/lib/shortcuts'

const LOCK_SCREEN = 'data-lock-screen'

const REASONS: Record<string, string> = {
    idle: 'Locked after a while without use.',
    sleep: 'Locked when the computer went to sleep.',
    manual: 'Locked.',
}

type Mode = 'passphrase' | 'recovery'

export function LockGate() {
    const state = useLockState()
    const covered = state === null || (state.enabled && state.locked)

    useLockShortcut(state?.enabled === true && !covered)
    useInertBehind(covered)

    if (!covered) return null
    return createPortal(
        <div
            {...{[LOCK_SCREEN]: ''}}
            onKeyDown={(event) => event.stopPropagation()}
            className="pointer-events-auto fixed inset-0 z-[100] flex items-center justify-center bg-background"
        >
            {state && <LockForm state={state}/>}
        </div>,
        document.body,
    )
}

function useLockShortcut(active: boolean) {
    useEffect(() => {
        if (!active) return
        function handleKeyDown(event: KeyboardEvent) {
            if (!isShortcut(event, 'lock')) return
            event.preventDefault()
            lockNow()
        }
        document.addEventListener('keydown', handleKeyDown)
        return () => document.removeEventListener('keydown', handleKeyDown)
    }, [active])
}

function useInertBehind(covered: boolean) {
    useEffect(() => {
        if (!covered) return
        const made = new Set<HTMLElement>()
        function cover() {
            for (const child of Array.from(document.body.children)) {
                if (!(child instanceof HTMLElement)) continue
                if (child.inert || child.hasAttribute(LOCK_SCREEN)) continue
                child.inert = true
                made.add(child)
            }
        }
        cover()
        const observer = new MutationObserver(cover)
        observer.observe(document.body, {childList: true})
        return () => {
            observer.disconnect()
            for (const child of made) child.inert = false
        }
    }, [covered])
}

function useSecondsLeft(until: number): number {
    const [now, setNow] = useState(() => Date.now())
    useEffect(() => {
        if (until <= Date.now()) return
        const timer = setInterval(() => setNow(Date.now()), 250)
        return () => clearInterval(timer)
    }, [until])
    return Math.max(0, Math.ceil((until - now) / 1000))
}

function LockForm({state}: {state: LockState}) {
    const [mode, setMode] = useState<Mode>('passphrase')
    const [value, setValue] = useState('')
    const [error, setError] = useState<string | null>(null)
    const [busy, setBusy] = useState(false)
    const inputRef = useRef<HTMLInputElement>(null)
    const secondsLeft = useSecondsLeft(state.retryAfter)

    async function submit(event: FormEvent) {
        event.preventDefault()
        if (!value || busy || secondsLeft > 0) return
        const typed = value
        setValue('')
        setError(null)
        setBusy(true)
        try {
            if (mode === 'passphrase') await api.unlockApp(typed)
            else await api.unlockAppWithRecovery(typed)
            markOpenedWithRecovery(mode === 'recovery')
        } catch (err) {
            const message = errorMessage(err)
            if (message.includes(WRONG_KEY)) {
                setError(mode === 'passphrase' ? 'That passphrase is not right.' : 'That recovery code is not right.')
            } else if (!message.includes(TOO_SOON)) {
                setError(message)
            }
            await refreshLockState()
        } finally {
            setBusy(false)
            inputRef.current?.focus()
        }
    }

    function switchMode() {
        setMode(mode === 'passphrase' ? 'recovery' : 'passphrase')
        setValue('')
        setError(null)
        inputRef.current?.focus()
    }

    const what = mode === 'passphrase' ? 'Passphrase' : 'Recovery code'

    return (
        <form onSubmit={submit} className="flex w-full max-w-sm flex-col gap-4 p-6">
            <div className="flex flex-col items-center gap-3 text-center">
                <div className="flex size-12 items-center justify-center rounded-full bg-muted">
                    <LockKeyhole className="size-6"/>
                </div>
                <h1 className="text-xl font-semibold">mssh is locked</h1>
                <p className="text-sm text-muted-foreground">
                    {REASONS[state.reason] ?? 'Enter your passphrase to open mssh.'}
                </p>
            </div>
            <Input
                ref={inputRef}
                autoFocus
                type={mode === 'passphrase' ? 'password' : 'text'}
                autoComplete="off"
                aria-label={what}
                aria-invalid={error !== null}
                placeholder={what}
                value={value}
                onChange={(event) => setValue(event.target.value)}
                className="h-10"
            />
            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            {secondsLeft > 0 && (
                <p role="status" className="text-sm text-muted-foreground">
                    Too many wrong tries. Try again in {secondsLeft} s.
                </p>
            )}
            <Button type="submit" size="lg" disabled={busy || !value || secondsLeft > 0}>
                {busy ? 'Unlocking…' : 'Unlock'}
            </Button>
            <Button type="button" variant="link" onClick={switchMode}>
                {mode === 'passphrase' ? 'Use recovery code' : 'Use passphrase'}
            </Button>
        </form>
    )
}
