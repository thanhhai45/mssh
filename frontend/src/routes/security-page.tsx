import {useCallback, useEffect, useState} from 'react'
import {KeyRound, LifeBuoy} from 'lucide-react'

import {ChangePassphraseDialog} from '@/components/security/change-passphrase-dialog'
import {NewRecoveryCodeDialog} from '@/components/security/new-recovery-code-dialog'
import {TurnOffDialog} from '@/components/security/turn-off-dialog'
import {TurnOnDialog} from '@/components/security/turn-on-dialog'
import {Button} from '@/components/ui/button'
import {Checkbox} from '@/components/ui/checkbox'
import {Label} from '@/components/ui/label'
import {RadioGroup, RadioGroupItem} from '@/components/ui/radio-group'
import {api, errorMessage, type SlotInfo} from '@/lib/api'
import {useLockState, useOpenedWithRecovery} from '@/lib/lock-store'
import {relativeTime} from '@/lib/relative-time'

const IDLE_CHOICES = [
    {minutes: 0, label: 'Off'},
    {minutes: 5, label: '5 min'},
    {minutes: 15, label: '15 min'},
    {minutes: 30, label: '30 min'},
    {minutes: 60, label: '1 hour'},
] as const

const SLOT_NAMES: Record<string, {name: string; icon: typeof KeyRound}> = {
    passphrase: {name: 'Passphrase', icon: KeyRound},
    recovery: {name: 'Recovery code', icon: LifeBuoy},
}

type Open = 'turn-on' | 'change' | 'new-code' | 'turn-off' | null

export function SecurityPage() {
    const state = useLockState()
    const [open, setOpen] = useState<Open>(null)
    const close = useCallback(() => setOpen(null), [])

    if (!state) return <p className="text-sm text-muted-foreground">Loading…</p>

    return (
        <div className="flex max-w-3xl flex-col gap-8">
            <div>
                <h1 className="text-2xl font-semibold tracking-tight">Security</h1>
                <p className="text-sm text-muted-foreground">
                    {state.enabled
                        ? 'mssh asks for your passphrase when it starts and after it locks.'
                        : 'Your saved passwords are encrypted, but the key that opens them is kept on this computer. Anyone who can use this computer, or copies the mssh folder, can open them.'}
                </p>
            </div>

            {state.enabled ? (
                <LockOn locked={state.locked} onOpen={setOpen}/>
            ) : (
                <section className="grid justify-items-start gap-3">
                    <p className="text-sm">
                        With app lock on, the key stays out of that folder: mssh needs your passphrase to start,
                        and locks itself when you leave.
                    </p>
                    <Button onClick={() => setOpen('turn-on')}>Turn on app lock</Button>
                </section>
            )}

            {open === 'turn-on' && <TurnOnDialog onClose={close}/>}
            {open === 'turn-off' && <TurnOffDialog onClose={close}/>}
        </div>
    )
}

function LockOn({locked, onOpen}: {locked: boolean; onOpen: (open: Open) => void}) {
    const openedWithRecovery = useOpenedWithRecovery()
    const [slots, setSlots] = useState<SlotInfo[] | null>(null)
    const [dialog, setDialog] = useState<'change' | 'new-code' | null>(null)
    const [error, setError] = useState<string | null>(null)

    const loadSlots = useCallback(() => {
        api.lockSlots()
            .then(setSlots)
            .catch((err) => setError(errorMessage(err)))
    }, [])

    useEffect(() => {
        if (!locked) loadSlots()
    }, [locked, loadSlots])

    return (
        <>
            {openedWithRecovery && (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-500/50 bg-amber-500/10 px-4 py-3">
                    <p className="text-sm">You opened mssh with your recovery code. Set a new passphrase.</p>
                    <Button size="sm" variant="outline" onClick={() => setDialog('change')}>Change passphrase</Button>
                </div>
            )}

            <section className="grid gap-3">
                <Label>Ways to open mssh</Label>
                {error && <p className="text-sm text-destructive">{error}</p>}
                <ul className="grid gap-2">
                    {slots?.map((slot) => {
                        const known = SLOT_NAMES[slot.kind]
                        const Icon = known?.icon ?? KeyRound
                        return (
                            <li key={slot.id} className="flex items-center gap-3 rounded-lg border px-4 py-3">
                                <Icon className="size-4 shrink-0 text-muted-foreground"/>
                                <span className="text-sm font-medium">{known?.name ?? slot.label}</span>
                                <span className="ml-auto text-sm text-muted-foreground">
                                    Added {relativeTime(slot.createdAt)} · last used {relativeTime(slot.lastUsedAt)}
                                </span>
                            </li>
                        )
                    })}
                </ul>
                <div className="flex flex-wrap gap-2">
                    <Button variant="outline" onClick={() => setDialog('change')}>Change passphrase</Button>
                    <Button variant="outline" onClick={() => setDialog('new-code')}>New recovery code</Button>
                </div>
            </section>

            <AutoLock/>

            <section className="grid justify-items-start gap-3">
                <Label>Turn off app lock</Label>
                <p className="text-sm text-muted-foreground">
                    mssh goes back to opening without a passphrase.
                </p>
                <Button variant="destructive" onClick={() => onOpen('turn-off')}>Turn off app lock</Button>
            </section>

            {dialog === 'change' && <ChangePassphraseDialog onClose={() => setDialog(null)} onChanged={loadSlots}/>}
            {dialog === 'new-code' && <NewRecoveryCodeDialog onClose={() => setDialog(null)} onChanged={loadSlots}/>}
        </>
    )
}

function AutoLock() {
    const [idleMinutes, setIdleMinutes] = useState<number | null>(null)
    const [onSleep, setOnSleep] = useState(true)
    const [error, setError] = useState<string | null>(null)

    useEffect(() => {
        let cancelled = false
        api.getAllSettings()
            .then((all) => {
                if (cancelled) return
                const stored = Number(all['lock.idleMinutes'])
                setIdleMinutes(all['lock.idleMinutes'] !== undefined && Number.isInteger(stored) && stored >= 0 ? stored : 15)
                setOnSleep(all['lock.onSleep'] !== '0')
            })
            .catch((err) => {
                if (!cancelled) setError(errorMessage(err))
            })
        return () => {
            cancelled = true
        }
    }, [])

    async function save(minutes: number, sleep: boolean) {
        const before = {minutes: idleMinutes, sleep: onSleep}
        setIdleMinutes(minutes)
        setOnSleep(sleep)
        setError(null)
        try {
            await api.setAutoLock(minutes, sleep)
        } catch (err) {
            setIdleMinutes(before.minutes)
            setOnSleep(before.sleep)
            setError(errorMessage(err))
        }
    }

    if (idleMinutes === null) return null

    return (
        <section className="grid gap-3">
            <Label>Lock automatically</Label>
            <p className="text-sm text-muted-foreground">After this long without a key press or a click.</p>
            <RadioGroup
                value={String(idleMinutes)}
                onValueChange={(value) => void save(Number(value), onSleep)}
                className="grid max-w-xl grid-cols-5 gap-2"
            >
                {IDLE_CHOICES.map(({minutes, label}) => (
                    <Label
                        key={minutes}
                        htmlFor={`idle-${minutes}`}
                        className="flex cursor-pointer justify-center rounded-lg border px-3 py-2 text-sm font-medium has-[[data-state=checked]]:border-primary has-[[data-state=checked]]:bg-accent"
                    >
                        {label}
                        <RadioGroupItem value={String(minutes)} id={`idle-${minutes}`} className="sr-only"/>
                    </Label>
                ))}
            </RadioGroup>
            <div className="flex items-center gap-2">
                <Checkbox
                    id="lock-on-sleep"
                    checked={onSleep}
                    onCheckedChange={(value) => void save(idleMinutes, value === true)}
                />
                <Label htmlFor="lock-on-sleep" className="cursor-pointer font-normal">
                    Lock when the computer sleeps
                </Label>
            </div>
            {error && <p className="text-sm text-destructive">{error}</p>}
        </section>
    )
}
