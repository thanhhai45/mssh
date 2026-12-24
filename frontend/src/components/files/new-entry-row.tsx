import {FilePlus, FolderPlus} from 'lucide-react'

import {NameRow} from '@/components/files/name-row'
import {api, type RemoteEntry} from '@/lib/api'
import type {SessionId} from '@/lib/ids'

export type NewEntryKind = 'file' | 'folder'

export function NewEntryRow({sessionId, dir, kind, onCreated, onCancel}: {
    sessionId: SessionId
    dir: string
    kind: NewEntryKind
    onCreated: (entry: RemoteEntry) => void
    onCancel: () => void
}) {
    const isFile = kind === 'file'
    return (
        <NameRow
            icon={isFile ? FilePlus : FolderPlus}
            label={isFile ? 'File name' : 'Folder name'}
            hint="Return to create · Esc to cancel"
            busyText="Creating…"
            submit={(name) => (isFile ? api.createRemoteFile(sessionId, dir, name) : api.createRemoteDirectory(sessionId, dir, name))}
            explain={(failure, name) => {
                switch (failure.kind) {
                    case 'permission':
                        return `You don't have permission to create ${isFile ? 'files' : 'folders'} in ${dir}.`
                    case 'exists':
                        return `${name} already exists.`
                    case 'notFound':
                        return `${dir} is no longer there. Refresh to see where you are.`
                    default:
                        return failure.detail
                }
            }}
            onDone={onCreated}
            onCancel={onCancel}
        />
    )
}
