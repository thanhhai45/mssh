import {Pencil} from 'lucide-react'

import {NameRow} from '@/components/files/name-row'
import {api, type RemoteEntry} from '@/lib/api'
import type {SessionId} from '@/lib/ids'

function stemLength(entry: RemoteEntry): number {
    const dot = entry.name.lastIndexOf('.')
    return entry.isDir || dot <= 0 ? entry.name.length : dot
}

export function RenameRow({sessionId, entry, onRenamed, onCancel}: {
    sessionId: SessionId
    entry: RemoteEntry
    onRenamed: (entry: RemoteEntry) => void
    onCancel: () => void
}) {
    return (
        <NameRow
            icon={Pencil}
            label={`New name for ${entry.name}`}
            hint="Return to rename · Esc to cancel"
            busyText="Renaming…"
            initialName={entry.name}
            selectTo={stemLength(entry)}
            submit={(name) => api.renameRemoteEntry(sessionId, entry.path, name)}
            explain={(failure, name) => {
                switch (failure.kind) {
                    case 'permission':
                        return `You don't have permission to rename ${entry.name}.`
                    case 'exists':
                        return `${name} already exists.`
                    case 'notFound':
                        return `${entry.name} is no longer there. Refresh to see what is.`
                    default:
                        return failure.detail
                }
            }}
            onDone={onRenamed}
            onCancel={onCancel}
        />
    )
}
