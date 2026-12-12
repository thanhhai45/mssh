import {useState} from 'react'
import {FilePlus} from 'lucide-react'

import {Input} from '@/components/ui/input'
import {api, remoteFileFailure, type RemoteEntry, type RemoteFileFailure} from '@/lib/api'
import type {SessionId} from '@/lib/ids'
import {cn} from '@/lib/utils'

export function NewFileRow({sessionId, dir, onCreated, onCancel}: {
    sessionId: SessionId
    dir: string
    onCreated: (entry: RemoteEntry) => void
    onCancel: () => void
}) {
    const [name, setName] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function create() {
        const trimmed = name.trim()
        setBusy(true)
        setError(null)
        try {
            onCreated(await api.createRemoteFile(sessionId, dir, trimmed))
        } catch (failure) {
            setError(createFailureMessage(remoteFileFailure(failure), trimmed, dir))
            setBusy(false)
        }
    }

    return (
        <li className="border-b px-4 py-2" data-keeps-escape>
            <div className="flex items-center gap-2">
                <FilePlus className="size-4 shrink-0 text-muted-foreground"/>
                <Input
                    autoFocus
                    value={name}
                    readOnly={busy}
                    placeholder="File name"
                    aria-label="New file name"
                    aria-invalid={error !== null}
                    className="h-7 font-mono text-sm"
                    onChange={(event) => {
                        setName(event.target.value)
                        setError(null)
                    }}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                            event.preventDefault()
                            if (!busy) void create()
                        } else if (event.key === 'Escape') {
                            event.preventDefault()
                            onCancel()
                        }
                    }}
                    onBlur={() => {
                        if (!busy && document.hasFocus()) onCancel()
                    }}
                />
            </div>
            <p className={cn('mt-1 pl-6 text-sm', error ? 'text-bad' : 'text-muted-foreground')}>
                {error ?? (busy ? 'Creating…' : 'Return to create · Esc to cancel')}
            </p>
        </li>
    )
}

function createFailureMessage(failure: RemoteFileFailure, name: string, dir: string): string {
    switch (failure.kind) {
        case 'permission':
            return `You don't have permission to create files in ${dir}.`
        case 'exists':
            return `${name} already exists.`
        case 'notFound':
            return `${dir} is no longer there. Refresh to see where you are.`
        case 'badName':
            return asSentence(failure.detail)
        default:
            return failure.detail
    }
}

function asSentence(text: string): string {
    return text.charAt(0).toUpperCase() + text.slice(1) + '.'
}
