import {useState} from 'react'
import type {LucideIcon} from 'lucide-react'

import {Input} from '@/components/ui/input'
import {remoteFileFailure, type RemoteEntry, type RemoteFileFailure} from '@/lib/api'
import {cn} from '@/lib/utils'

export function NameRow({icon: Icon, label, hint, busyText, initialName = '', selectTo, submit, explain, onDone, onCancel}: {
    icon: LucideIcon
    label: string
    hint: string
    busyText: string
    initialName?: string
    selectTo?: number
    submit: (name: string) => Promise<RemoteEntry>
    explain: (failure: RemoteFileFailure, name: string) => string
    onDone: (entry: RemoteEntry) => void
    onCancel: () => void
}) {
    const [name, setName] = useState(initialName)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState<string | null>(null)

    async function save() {
        const trimmed = name.trim()
        if (initialName && (name === initialName || trimmed === initialName)) {
            onCancel()
            return
        }
        setBusy(true)
        setError(null)
        try {
            onDone(await submit(trimmed))
        } catch (caught) {
            const failure = remoteFileFailure(caught)
            setError(failure.kind === 'badName' ? asSentence(failure.detail) : explain(failure, trimmed))
            setBusy(false)
        }
    }

    return (
        <li className="border-b px-4 py-2" data-keeps-escape>
            <div className="flex items-center gap-2">
                <Icon className="size-4 shrink-0 text-muted-foreground"/>
                <Input
                    autoFocus
                    value={name}
                    readOnly={busy}
                    placeholder={label}
                    aria-label={label}
                    aria-invalid={error !== null}
                    className="h-7 font-mono text-sm"
                    onFocus={(event) => event.target.setSelectionRange(0, selectTo ?? event.target.value.length)}
                    onChange={(event) => {
                        setName(event.target.value)
                        setError(null)
                    }}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                            event.preventDefault()
                            if (!busy) void save()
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
                {error ?? (busy ? busyText : hint)}
            </p>
        </li>
    )
}

function asSentence(text: string): string {
    return text.charAt(0).toUpperCase() + text.slice(1) + '.'
}
