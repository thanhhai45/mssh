import {type FormEvent, useState} from 'react'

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
import {Input} from '@/components/ui/input'
import {Label} from '@/components/ui/label'
import {api} from '@/lib/api'
import {passphraseError} from '@/lib/passphrase'

export function TurnOffDialog({onClose}: {onClose: () => void}) {
    const [passphrase, setPassphrase] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function submit(event: FormEvent) {
        event.preventDefault()
        if (!passphrase || busy) return
        setBusy(true)
        setError(null)
        try {
            await api.turnOffAppLock(passphrase)
            onClose()
        } catch (err) {
            setError(passphraseError(err))
            setPassphrase('')
            setBusy(false)
        }
    }

    return (
        <AlertDialog open onOpenChange={(open) => !open && !busy && onClose()}>
            <AlertDialogContent>
                <form onSubmit={submit} className="grid gap-4">
                    <AlertDialogHeader>
                        <AlertDialogTitle>Turn off app lock?</AlertDialogTitle>
                        <AlertDialogDescription>
                            mssh goes back to keeping its key on this computer. Anyone who can use this
                            computer, or copies the mssh folder, can open your saved passwords again.
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <div className="grid gap-2">
                        <Label htmlFor="turn-off-passphrase">Passphrase</Label>
                        <Input
                            id="turn-off-passphrase"
                            type="password"
                            autoComplete="off"
                            autoFocus
                            value={passphrase}
                            onChange={(event) => setPassphrase(event.target.value)}
                        />
                        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
                    </div>
                    <AlertDialogFooter>
                        <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
                        <Button type="submit" variant="destructive" disabled={!passphrase || busy}>
                            {busy ? 'Turning off…' : 'Turn off'}
                        </Button>
                    </AlertDialogFooter>
                </form>
            </AlertDialogContent>
        </AlertDialog>
    )
}
