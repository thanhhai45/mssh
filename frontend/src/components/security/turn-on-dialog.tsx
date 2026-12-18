import {type FormEvent, useState} from 'react'

import {RecoveryCodeSteps} from '@/components/security/recovery-code-steps'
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
import {api, errorMessage} from '@/lib/api'
import {PASSPHRASE_HINT, passphraseProblem} from '@/lib/passphrase'

export function TurnOnDialog({onClose}: {onClose: () => void}) {
    const [passphrase, setPassphrase] = useState('')
    const [again, setAgain] = useState('')
    const [code, setCode] = useState<string | null>(null)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    const problem = passphraseProblem(passphrase)
    const mismatch = again !== '' && again !== passphrase

    async function start(event: FormEvent) {
        event.preventDefault()
        if (problem || passphrase !== again || busy) return
        setBusy(true)
        setError(null)
        try {
            const made = await api.startAppLock(passphrase)
            setPassphrase('')
            setAgain('')
            setCode(made)
        } catch (err) {
            setError(errorMessage(err))
        } finally {
            setBusy(false)
        }
    }

    async function finish() {
        setBusy(true)
        setError(null)
        try {
            await api.finishAppLock()
            onClose()
        } catch (err) {
            setError(errorMessage(err))
            setBusy(false)
        }
    }

    function cancel() {
        if (busy) return
        if (code) void api.cancelAppLock().catch(() => {})
        onClose()
    }

    return (
        <Dialog open onOpenChange={(open) => !open && cancel()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>Turn on app lock</DialogTitle>
                    <DialogDescription>
                        {code ? 'Step 2 of 2: your recovery code.' : 'Step 1 of 2: choose a passphrase.'}
                    </DialogDescription>
                </DialogHeader>
                {code ? (
                    <RecoveryCodeSteps
                        code={code}
                        busy={busy}
                        error={error}
                        finishLabel="Turn on"
                        cancelLabel="Cancel"
                        onCancel={cancel}
                        onConfirmed={() => void finish()}
                    />
                ) : (
                    <form onSubmit={start}>
                        <div className="grid gap-4 py-4">
                            <div className="grid gap-2">
                                <Label htmlFor="lock-passphrase">Passphrase</Label>
                                <Input
                                    id="lock-passphrase"
                                    type="password"
                                    autoComplete="off"
                                    autoFocus
                                    value={passphrase}
                                    aria-invalid={passphrase !== '' && problem !== null}
                                    onChange={(event) => setPassphrase(event.target.value)}
                                />
                                <p className="text-sm text-muted-foreground">
                                    {passphrase !== '' && problem ? problem : PASSPHRASE_HINT}
                                </p>
                            </div>
                            <div className="grid gap-2">
                                <Label htmlFor="lock-passphrase-again">Type it again</Label>
                                <Input
                                    id="lock-passphrase-again"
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
                            <Button type="button" variant="outline" onClick={cancel}>Cancel</Button>
                            <Button type="submit" disabled={problem !== null || passphrase !== again || busy}>
                                {busy ? 'Saving…' : 'Next'}
                            </Button>
                        </DialogFooter>
                    </form>
                )}
            </DialogContent>
        </Dialog>
    )
}
