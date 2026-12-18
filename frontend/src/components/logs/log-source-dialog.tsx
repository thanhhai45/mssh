import {useEffect, useState, type FormEvent} from 'react'
import {ArrowUp, File, Folder, FolderOpen, Trash2} from 'lucide-react'

import {DeleteLogSourceDialog} from '@/components/logs/delete-log-source-dialog'
import {LogRow} from '@/components/logs/log-row'
import {Button} from '@/components/ui/button'
import {Checkbox} from '@/components/ui/checkbox'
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
import {
    api,
    errorMessage,
    type LogPreview,
    type LogSource,
    type LogSourceInput,
    type LogSourceKind,
    type RemoteListing,
} from '@/lib/api'
import type {SessionId} from '@/lib/ids'
import {cn} from '@/lib/utils'

type Preset = {label: string; name: string; kind: LogSourceKind; target: string; useSudo: boolean}

const PRESETS: Preset[] = [
    {label: 'nginx access', name: 'nginx · access', kind: 'file', target: '/var/log/nginx/access.log', useSudo: true},
    {label: 'nginx error', name: 'nginx · error', kind: 'file', target: '/var/log/nginx/error.log', useSudo: true},
    {label: 'Rails production.log', name: 'App · production.log', kind: 'file', target: '/var/www/app/shared/log/production.log', useSudo: false},
    {label: 'Passenger', name: 'Passenger', kind: 'file', target: '/var/log/passenger.log', useSudo: true},
    {label: 'syslog', name: 'syslog', kind: 'file', target: '/var/log/syslog', useSudo: false},
    {label: 'systemd unit', name: '', kind: 'systemd', target: '', useSudo: false},
    {label: 'Docker container', name: '', kind: 'docker', target: '', useSudo: false},
]

const KINDS: {kind: LogSourceKind; label: string; field: string; placeholder: string}[] = [
    {kind: 'file', label: 'File', field: 'Path', placeholder: '/var/log/nginx/access.log'},
    {kind: 'systemd', label: 'systemd unit', field: 'Unit', placeholder: 'puma.service'},
    {kind: 'docker', label: 'Docker container', field: 'Container', placeholder: 'api-web-1'},
]

const PREVIEW_DELAY_MS = 400
const BROWSE_START = '/var/log'

function reasonOf(error: unknown): string {
    return errorMessage(error).replace(/^invalid log source: /, '')
}

function folderOf(target: string): string {
    if (!target.startsWith('/')) return BROWSE_START
    const cut = target.lastIndexOf('/')
    return cut <= 0 ? '/' : target.slice(0, cut)
}

function RemoteBrowser({sessionId, start, onPick}: {
    sessionId: SessionId
    start: string
    onPick: (path: string) => void
}) {
    const [wanted, setWanted] = useState(start)
    const [result, setResult] = useState<{path: string; listing: RemoteListing | null; error: string | null} | null>(null)

    useEffect(() => {
        let cancelled = false
        api.listRemoteDirectory(sessionId, wanted)
            .then((listing) => {
                if (!cancelled) setResult({path: wanted, listing, error: null})
            })
            .catch((error) => {
                if (!cancelled) setResult({path: wanted, listing: null, error: errorMessage(error)})
            })
        return () => {
            cancelled = true
        }
    }, [sessionId, wanted])

    const loading = result?.path !== wanted
    const listing = result?.listing ?? null

    return (
        <div className="grid gap-1 rounded-lg border p-2">
            <div className="flex items-center gap-2 px-1">
                <span className="min-w-0 flex-1 truncate font-mono text-sm text-muted-foreground">{listing?.path ?? wanted}</span>
                {listing && listing.parent && listing.parent !== listing.path && (
                    <Button type="button" size="sm" variant="ghost" onClick={() => setWanted(listing.parent)}>
                        <ArrowUp/>
                        Up
                    </Button>
                )}
            </div>
            <div className="max-h-56 overflow-y-auto">
                {loading ? (
                    <p className="px-1 py-1 text-sm text-muted-foreground">Loading…</p>
                ) : result?.error ? (
                    <p className="px-1 py-1 text-sm text-bad">{result.error}</p>
                ) : listing && listing.entries.length === 0 ? (
                    <p className="px-1 py-1 text-sm text-muted-foreground">This folder is empty.</p>
                ) : (
                    listing?.entries.map((entry) => (
                        <button
                            key={entry.path}
                            type="button"
                            onClick={() => (entry.isDir ? setWanted(entry.path) : onPick(entry.path))}
                            className="flex w-full items-center gap-2 rounded px-1 py-1 text-left text-sm hover:bg-secondary"
                        >
                            {entry.isDir ? <Folder className="size-4 shrink-0 text-muted-foreground"/> : <File className="size-4 shrink-0 text-muted-foreground"/>}
                            <span className="truncate font-mono">{entry.name}</span>
                        </button>
                    ))
                )}
            </div>
        </div>
    )
}

function PreviewBox({connected, target, field, loading, preview, highlight}: {
    connected: boolean
    target: string
    field: string
    loading: boolean
    preview: LogPreview | null
    highlight: boolean
}) {
    let body
    if (!connected) {
        body = <p className="px-3 text-sm text-muted-foreground">Connect to this machine to preview the last lines.</p>
    } else if (!target) {
        body = <p className="px-3 text-sm text-muted-foreground">Enter a {field.toLowerCase()} to preview the last lines.</p>
    } else if (loading || !preview) {
        body = <p className="px-3 text-sm text-muted-foreground">Reading…</p>
    } else if (preview.state === 'invalid') {
        body = <p className="px-3 text-sm text-muted-foreground">Fix the {field.toLowerCase()} above to see a preview.</p>
    } else if (preview.state !== 'ready') {
        body = <p className="px-3 text-sm text-bad">{preview.message}</p>
    } else if (preview.lines.length === 0) {
        body = <p className="px-3 text-sm text-muted-foreground">{preview.message || 'Nothing to show yet: the log is empty.'}</p>
    } else {
        body = preview.lines.map((line, index) => <LogRow key={index} line={line} highlight={highlight} wrap={false}/>)
    }
    return (
        <div className="grid gap-2">
            <Label>Preview · last 3 lines</Label>
            <div className="min-h-[4.75rem] overflow-x-auto rounded-lg border bg-[var(--terminal-background)] py-2" aria-live="polite">
                {body}
            </div>
        </div>
    )
}

export function LogSourceDialog({connectionId, connectionName, connected, sessionId, source, container, onClose, onSaved, onDeleted}: {
    connectionId: string
    connectionName: string
    connected: boolean
    sessionId: SessionId | null
    source: LogSource | null
    container?: string
    onClose: () => void
    onSaved: (saved: LogSource, created: boolean) => void
    onDeleted: (id: string) => void
}) {
    const [name, setName] = useState(source?.name ?? container ?? '')
    const [kind, setKind] = useState<LogSourceKind>(source?.kind ?? (container ? 'docker' : 'file'))
    const [target, setTarget] = useState(source?.target ?? container ?? '')
    const [useSudo, setUseSudo] = useState(source?.useSudo ?? false)
    const [highlight, setHighlight] = useState(source?.highlight ?? true)
    const [preset, setPreset] = useState<string | null>(null)
    const [nameTyped, setNameTyped] = useState(Boolean(source))
    const [browsing, setBrowsing] = useState(false)
    const [saving, setSaving] = useState(false)
    const [error, setError] = useState<string | null>(null)
    const [confirmDelete, setConfirmDelete] = useState(false)

    const [command, setCommand] = useState<{key: string; shown: string; error: string | null} | null>(null)
    const [preview, setPreview] = useState<{key: string; preview: LogPreview} | null>(null)

    const trimmed = target.trim()
    const key = `${kind}\n${trimmed}\n${useSudo}`
    const kindInfo = KINDS.find((option) => option.kind === kind) ?? KINDS[0]
    const input: LogSourceInput = {name: name.trim(), kind, target: trimmed, useSudo, highlight}

    useEffect(() => {
        if (!trimmed) return
        let cancelled = false
        const request: LogSourceInput = {name: '', kind, target: trimmed, useSudo, highlight: false}
        api.logSourceCommand(request)
            .then((shown) => {
                if (!cancelled) setCommand({key, shown, error: null})
            })
            .catch((failure) => {
                if (!cancelled) setCommand({key, shown: '', error: reasonOf(failure)})
            })
        return () => {
            cancelled = true
        }
    }, [key, kind, trimmed, useSudo])

    useEffect(() => {
        if (!connected || !trimmed) return
        let cancelled = false
        const request: LogSourceInput = {name: '', kind, target: trimmed, useSudo, highlight: false}
        const timer = window.setTimeout(() => {
            api.previewLogSource(connectionId, request)
                .then((result) => {
                    if (!cancelled) setPreview({key, preview: result})
                })
                .catch((failure) => {
                    if (!cancelled) setPreview({key, preview: {state: 'failed', message: errorMessage(failure), lines: []}})
                })
        }, PREVIEW_DELAY_MS)
        return () => {
            cancelled = true
            window.clearTimeout(timer)
        }
    }, [connected, connectionId, key, kind, trimmed, useSudo])

    const currentCommand = trimmed && command?.key === key ? command : null
    const currentPreview = preview?.key === key ? preview.preview : null
    const invalid = Boolean(currentCommand?.error)
    const canSave = trimmed !== '' && !invalid && !saving

    function changeTarget(next: string) {
        setPreset(null)
        setTarget(next)
        if (!nameTyped) setName('')
    }

    function applyPreset(chosen: Preset) {
        setPreset(chosen.label)
        setNameTyped(false)
        setName(chosen.name)
        setKind(chosen.kind)
        setTarget(chosen.target)
        setUseSudo(chosen.useSudo)
        setHighlight(true)
        setBrowsing(false)
    }

    function chooseKind(next: LogSourceKind) {
        setPreset(null)
        setKind(next)
        if (next !== 'file') setBrowsing(false)
    }

    async function handleSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        if (!canSave) return
        setSaving(true)
        setError(null)
        try {
            const saved = source ? await api.updateLogSource(source.id, input) : await api.createLogSource(connectionId, input)
            onSaved(saved, !source)
        } catch (failure) {
            setError(reasonOf(failure))
            setSaving(false)
        }
    }

    return (
        <>
            <Dialog open onOpenChange={(open) => !open && onClose()}>
                <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
                    <form onSubmit={handleSubmit} className="grid gap-4">
                        <DialogHeader>
                            <DialogTitle>{source ? 'Edit log source' : 'Add log source'}</DialogTitle>
                            <DialogDescription>{connectionName} · streams over this machine’s SSH connection</DialogDescription>
                        </DialogHeader>

                        {!source && (
                            <div className="grid gap-2">
                                <Label>Start from a preset</Label>
                                <div className="flex flex-wrap gap-1.5">
                                    {PRESETS.map((option) => (
                                        <button
                                            key={option.label}
                                            type="button"
                                            aria-pressed={preset === option.label}
                                            onClick={() => applyPreset(option)}
                                            className={cn(
                                                'rounded-full border px-3 py-1 text-sm transition',
                                                preset === option.label
                                                    ? 'border-primary bg-primary/15 text-foreground'
                                                    : 'text-muted-foreground hover:bg-secondary hover:text-foreground',
                                            )}
                                        >
                                            {option.label}
                                        </button>
                                    ))}
                                </div>
                            </div>
                        )}

                        <div className="grid gap-2">
                            <Label htmlFor="log-source-name">Name</Label>
                            <Input
                                id="log-source-name"
                                value={name}
                                onChange={(event) => {
                                    setNameTyped(true)
                                    setName(event.target.value)
                                }}
                                placeholder={trimmed || 'Shown in the list of sources'}
                            />
                        </div>

                        <div className="grid gap-2">
                            <Label>Type</Label>
                            <span role="group" aria-label="Type" className="grid grid-cols-3 rounded-md border p-0.5">
                                {KINDS.map((option) => (
                                    <button
                                        key={option.kind}
                                        type="button"
                                        aria-pressed={kind === option.kind}
                                        onClick={() => chooseKind(option.kind)}
                                        className={cn(
                                            'rounded px-2.5 py-1 text-sm transition',
                                            kind === option.kind ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:text-foreground',
                                        )}
                                    >
                                        {option.label}
                                    </button>
                                ))}
                            </span>
                        </div>

                        <div className="grid gap-2">
                            <Label htmlFor="log-source-target">{kindInfo.field}</Label>
                            <div className="flex gap-2">
                                <Input
                                    id="log-source-target"
                                    value={target}
                                    onChange={(event) => changeTarget(event.target.value)}
                                    placeholder={kindInfo.placeholder}
                                    aria-invalid={invalid}
                                    className="font-mono"
                                    autoComplete="off"
                                    spellCheck={false}
                                    autoFocus={Boolean(source)}
                                />
                                {kind === 'file' && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        aria-expanded={browsing}
                                        disabled={!sessionId}
                                        title={sessionId ? undefined : 'Connect to browse this machine’s files'}
                                        onClick={() => setBrowsing(!browsing)}
                                    >
                                        <FolderOpen/>
                                        Browse…
                                    </Button>
                                )}
                            </div>
                            {currentCommand?.error ? (
                                <p className="text-sm text-bad">{currentCommand.error}</p>
                            ) : currentCommand ? (
                                <p className="truncate text-sm text-muted-foreground" title={currentCommand.shown}>
                                    Runs <code className="font-mono text-foreground">{currentCommand.shown}</code>
                                </p>
                            ) : null}
                            {browsing && sessionId && (
                                <RemoteBrowser
                                    sessionId={sessionId}
                                    start={folderOf(trimmed)}
                                    onPick={(path) => {
                                        changeTarget(path)
                                        setBrowsing(false)
                                    }}
                                />
                            )}
                        </div>

                        <div className="grid gap-3">
                            <Label htmlFor="log-source-sudo" className="flex cursor-pointer items-start gap-2 font-normal">
                                <Checkbox id="log-source-sudo" checked={useSudo} onCheckedChange={(checked) => setUseSudo(checked === true)} className="mt-0.5"/>
                                <span className="grid gap-0.5">
                                    <span>Read with sudo</span>
                                    <span className="text-sm text-muted-foreground">
                                        For logs only root can read, such as /var/log/nginx. Uses sudo -n, so it stops with a clear message if sudo wants a password.
                                    </span>
                                </span>
                            </Label>
                            <Label htmlFor="log-source-highlight" className="flex cursor-pointer items-start gap-2 font-normal">
                                <Checkbox id="log-source-highlight" checked={highlight} onCheckedChange={(checked) => setHighlight(checked === true)} className="mt-0.5"/>
                                <span className="grid gap-0.5">
                                    <span>Highlight errors and warnings</span>
                                    <span className="text-sm text-muted-foreground">
                                        Colours log levels and HTTP status codes. Errors are counted on the Logs tab badge either way.
                                    </span>
                                </span>
                            </Label>
                        </div>

                        <PreviewBox
                            connected={connected}
                            target={trimmed}
                            field={kindInfo.field}
                            loading={connected && trimmed !== '' && currentPreview === null}
                            preview={currentPreview}
                            highlight={highlight}
                        />

                        {error && <p className="text-sm text-bad">{error}</p>}

                        <DialogFooter className="sm:justify-between">
                            {source ? (
                                <Button type="button" variant="ghost" className="text-bad hover:text-bad" onClick={() => setConfirmDelete(true)}>
                                    <Trash2/>
                                    Delete
                                </Button>
                            ) : (
                                <span/>
                            )}
                            <div className="flex gap-2">
                                <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
                                <Button type="submit" disabled={!canSave}>
                                    {saving ? 'Saving…' : source ? 'Save' : 'Add and start following'}
                                </Button>
                            </div>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            {confirmDelete && source && (
                <DeleteLogSourceDialog
                    source={source}
                    connectionName={connectionName}
                    onCancel={() => setConfirmDelete(false)}
                    onDeleted={onDeleted}
                />
            )}
        </>
    )
}
