import {useState} from 'react'

import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {api, errorMessage, type LogSource} from '@/lib/api'

export function DeleteLogSourceDialog({source, connectionName, onCancel, onDeleted}: {
    source: LogSource
    connectionName: string
    onCancel: () => void
    onDeleted: (id: string) => void
}) {
    const [deleting, setDeleting] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function remove() {
        setDeleting(true)
        setError(null)
        try {
            await api.deleteLogSource(source.id)
            onDeleted(source.id)
        } catch (failure) {
            setError(errorMessage(failure))
            setDeleting(false)
        }
    }

    return (
        <AlertDialog open onOpenChange={(open) => !open && !deleting && onCancel()}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>Delete “{source.name}”?</AlertDialogTitle>
                    <AlertDialogDescription>
                        mssh stops following it and forgets it for {connectionName}. The log on the machine is not touched.
                    </AlertDialogDescription>
                </AlertDialogHeader>
                {error && <p className="text-sm text-bad">{error}</p>}
                <AlertDialogFooter>
                    <AlertDialogCancel disabled={deleting}>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                        disabled={deleting}
                        onClick={(event) => {
                            event.preventDefault()
                            void remove()
                        }}
                    >
                        {deleting ? 'Deleting…' : 'Delete'}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    )
}
