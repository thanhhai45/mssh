import {type FormEvent, useState} from 'react'

import {Button} from '@/components/ui/button'
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog'
import {Input} from '@/components/ui/input'
import {Label} from '@/components/ui/label'
import {api} from '@/lib/api'
import {markOpenedWithRecovery} from '@/lib/lock-store'
import {PASSPHRASE_HINT, passphraseError, passphraseProblem} from '@/lib/passphrase'

export function ChangePassphraseDialog({onClose, onChanged}: {onClose: () => void; onChanged: () => void}) {
    const [current, setCurrent] = useState('')
    const [next, setNext] = useState('')
    const [again, setAgain] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    const problem = passphraseProblem(next)
    const mismatch = again !== '' && again !== next

    async function submit(event: FormEvent) {
        event.preventDefault()
        if (!current || problem || next !== again || busy) return
        setBusy(true)
        setError(null)
        try {
            await api.changePassphrase(current, next)
            markOpenedWithRecovery(false)
            onChanged()
            onClose()
        } catch (err) {
            setError(passphraseError(err))
            setCurrent('')
            setBusy(false)
        }
    }

    return (
        <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
            <DialogContent className="sm:max-w-md">
                <form onSubmit={submit}>
                    <DialogHeader>
                        <DialogTitle>Change passphrase</DialogTitle>
                        <DialogDescription>Your recovery code keeps working.</DialogDescription>
                    </DialogHeader>
                    <div className="grid gap-4 py-4">
                        <div className="grid gap-2">
                            <Label htmlFor="current-passphrase">Current passphrase</Label>
                            <Input
                                id="current-passphrase"
                                type="password"
                                autoComplete="off"
                                autoFocus
                                value={current}
                                onChange={(event) => setCurrent(event.target.value)}
                            />
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="new-passphrase">New passphrase</Label>
                            <Input
                                id="new-passphrase"
                                type="password"
                                autoComplete="off"
                                value={next}
                                aria-invalid={next !== '' && problem !== null}
                                onChange={(event) => setNext(event.target.value)}
                            />
                            <p className="text-sm text-muted-foreground">
                                {next !== '' && problem ? problem : PASSPHRASE_HINT}
                            </p>
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="new-passphrase-again">Type it again</Label>
                            <Input
                                id="new-passphrase-again"
                                type="password"
                                autoComplete="off"
                                value={again}
                                aria-invalid={mismatch}
                                onChange={(event) => setAgain(event.target.value)}
                            />
                            {mismatch && <p className="text-sm text-destructive">The two do not match.</p>}
                        </div>
                        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={busy} onClick={onClose}>Cancel</Button>
                        <Button type="submit" disabled={!current || problem !== null || next !== again || busy}>
                            {busy ? 'Saving…' : 'Change'}
                        </Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    )
}
