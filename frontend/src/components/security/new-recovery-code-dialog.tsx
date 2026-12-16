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
import {api} from '@/lib/api'
import {passphraseError} from '@/lib/passphrase'

export function NewRecoveryCodeDialog({onClose, onChanged}: {onClose: () => void; onChanged: () => void}) {
    const [passphrase, setPassphrase] = useState('')
    const [code, setCode] = useState<string | null>(null)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function submit(event: FormEvent) {
        event.preventDefault()
        if (!passphrase || busy) return
        setBusy(true)
        setError(null)
        try {
            setCode(await api.newRecoveryCode(passphrase))
            onChanged()
        } catch (err) {
            setError(passphraseError(err))
        } finally {
            setPassphrase('')
            setBusy(false)
        }
    }

    return (
        <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>New recovery code</DialogTitle>
                    <DialogDescription>
                        {code ? 'Your old recovery code no longer works.' : 'The old code stops working as soon as the new one is made.'}
                    </DialogDescription>
                </DialogHeader>
                {code ? (
                    <RecoveryCodeSteps
                        code={code}
                        busy={false}
                        error={null}
                        finishLabel="Done"
                        cancelLabel="Close"
                        onCancel={onClose}
                        onConfirmed={onClose}
                    />
                ) : (
                    <form onSubmit={submit}>
                        <div className="grid gap-2 py-4">
                            <Label htmlFor="recovery-passphrase">Passphrase</Label>
                            <Input
                                id="recovery-passphrase"
                                type="password"
                                autoComplete="off"
                                autoFocus
                                value={passphrase}
                                onChange={(event) => setPassphrase(event.target.value)}
                            />
                            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
                        </div>
                        <DialogFooter>
                            <Button type="button" variant="outline" disabled={busy} onClick={onClose}>Cancel</Button>
                            <Button type="submit" disabled={!passphrase || busy}>{busy ? 'Making…' : 'Make a new code'}</Button>
                        </DialogFooter>
                    </form>
                )}
            </DialogContent>
        </Dialog>
    )
}
