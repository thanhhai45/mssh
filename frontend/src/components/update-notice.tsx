import {useState} from 'react'

import {
    AlertDialog,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {Button} from '@/components/ui/button'
import {api, errorMessage, openExternal, type UpdateBlockers, type UpdateState} from '@/lib/api'

function count(amount: number, one: string, many: string): string {
    return `${amount} ${amount === 1 ? one : many}`
}

function describeBlockers({sessions, transfers}: UpdateBlockers): string {
    const parts = []
    if (sessions > 0) parts.push(count(sessions, 'session', 'sessions'))
    if (transfers > 0) parts.push(count(transfers, 'file transfer', 'file transfers'))
    return `${parts.join(' and ')} will be closed.`
}

function titleOf(update: UpdateState): string {
    switch (update.phase) {
        case 'downloading':
            return `Downloading ${update.latest}…`
        case 'ready':
            return `${update.latest} is ready`
        case 'installing':
            return `Installing ${update.latest}…`
        case 'failed':
            return 'Update failed'
        default:
            return `mssh ${update.latest} is available`
    }
}

export function UpdateNotice({update}: {update: UpdateState}) {
    const [blockers, setBlockers] = useState<UpdateBlockers | null>(null)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function attempt(action: () => Promise<void>) {
        if (busy) return
        setBusy(true)
        setError(null)
        try {
            await action()
        } catch (err) {
            setError(errorMessage(err))
        } finally {
            setBusy(false)
        }
    }

    async function install(accepted: UpdateBlockers) {
        setBlockers(null)
        const restarting = await api.installUpdate(accepted)
        if (!restarting) setBlockers(await api.updateBlockers())
    }

    async function askToRestart() {
        const open = await api.updateBlockers()
        if (open.sessions + open.transfers > 0) setBlockers(open)
        else await install(open)
    }

    const {phase, manual} = update
    const message = error ?? update.message

    return (
        <div className="grid gap-2 text-sm">
            <div className="flex items-center justify-between gap-2">
                <p className="font-medium" role="status">{titleOf(update)}</p>
                {phase === 'downloading' && (
                    <span className="text-muted-foreground tabular-nums">{update.percent}%</span>
                )}
            </div>
            {phase === 'downloading' && (
                <div className="h-1 overflow-hidden rounded-full bg-muted">
                    <div className="h-full bg-primary" style={{width: `${update.percent}%`}}/>
                </div>
            )}
            {message && (
                <p className={phase === 'failed' ? 'wrap-anywhere text-destructive' : 'wrap-anywhere text-muted-foreground'}>
                    {message}
                </p>
            )}
            {(phase === 'available' || phase === 'failed' || phase === 'ready') && (
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <Button
                        size="sm"
                        variant={manual ? 'default' : 'link'}
                        className={manual ? undefined : 'px-0'}
                        onClick={() => openExternal(update.notesUrl)}
                    >
                        {manual || phase === 'failed' ? 'Download page' : "What's new"}
                    </Button>
                    {phase === 'available' && !manual && (
                        <Button size="sm" disabled={busy} onClick={() => void attempt(api.downloadUpdate)}>Update</Button>
                    )}
                    {phase === 'failed' && (
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => void attempt(api.downloadUpdate)}>
                            Try again
                        </Button>
                    )}
                    {phase === 'ready' && (
                        <Button size="sm" disabled={busy} onClick={() => void attempt(askToRestart)}>Restart</Button>
                    )}
                </div>
            )}

            <AlertDialog open={blockers !== null} onOpenChange={(open) => !open && setBlockers(null)}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Restart to update to {update.latest}?</AlertDialogTitle>
                        <AlertDialogDescription>{blockers && describeBlockers(blockers)}</AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                        <Button disabled={busy} onClick={() => blockers && void attempt(() => install(blockers))}>Restart and update</Button>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </div>
    )
}
