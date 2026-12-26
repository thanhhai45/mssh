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
import {api, remoteFileFailure, type RemoteEntry} from '@/lib/api'
import type {SessionId} from '@/lib/ids'

export function DeleteRemoteFileDialog({sessionId, entry, onCancel, onDeleted, onGone}: {
    sessionId: SessionId
    entry: RemoteEntry
    onCancel: () => void
    onDeleted: () => void
    onGone: () => void
}) {
    const isFolder = entry.isDir && !entry.isLink
    const [deleting, setDeleting] = useState(false)
    const [error, setError] = useState<string | null>(null)
    const [blocked, setBlocked] = useState(false)

    async function remove() {
        setDeleting(true)
        setError(null)
        try {
            await (isFolder ? api.deleteRemoteDirectory(sessionId, entry.path) : api.deleteRemoteFile(sessionId, entry.path))
            onDeleted()
        } catch (caught) {
            const failure = remoteFileFailure(caught)
            if (failure.kind === 'notFound') {
                onGone()
                return
            }
            if (failure.kind === 'permission') {
                setError(`You don't have permission to delete ${entry.name}.`)
                setBlocked(true)
            } else if (failure.kind === 'notEmpty') {
                setError(`${entry.name} is not empty. Delete what is inside it first.`)
                setBlocked(true)
            } else if (failure.kind === 'directory') {
                setError(`${entry.name} is now a folder. Refresh, then delete it again.`)
                setBlocked(true)
            } else {
                setError(failure.detail)
            }
            setDeleting(false)
        }
    }

    return (
        <AlertDialog open onOpenChange={(open) => !open && !deleting && onCancel()}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>Delete “{entry.name}”?</AlertDialogTitle>
                    <AlertDialogDescription>
                        {entry.isLink
                            ? `Only the link is removed; the ${entry.isDir ? 'folder' : 'file'} it points to stays. This cannot be undone.`
                            : isFolder
                                ? 'Only an empty folder can be deleted. This cannot be undone.'
                                : 'The file is removed from the server. This cannot be undone.'}
                    </AlertDialogDescription>
                </AlertDialogHeader>
                {error && <p className="text-sm text-bad">{error}</p>}
                <AlertDialogFooter>
                    <AlertDialogCancel disabled={deleting}>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                        variant="destructive"
                        disabled={deleting || blocked}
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
