import {useState} from 'react'
import {Copy} from 'lucide-react'

import {Button} from '@/components/ui/button'
import {Checkbox} from '@/components/ui/checkbox'
import {DialogFooter} from '@/components/ui/dialog'
import {Input} from '@/components/ui/input'
import {Label} from '@/components/ui/label'
import {ClipboardSetText} from '../../../wailsjs/runtime/runtime'

function pickTwo(count: number): [number, number] {
    const first = Math.floor(Math.random() * count)
    let second = Math.floor(Math.random() * (count - 1))
    if (second >= first) second++
    return first < second ? [first, second] : [second, first]
}

export function RecoveryCodeSteps({code, busy, error, finishLabel, cancelLabel, onCancel, onConfirmed}: {
    code: string
    busy: boolean
    error: string | null
    finishLabel: string
    cancelLabel: string
    onCancel: () => void
    onConfirmed: () => void
}) {
    const groups = code.split('-')
    const [step, setStep] = useState<'show' | 'confirm'>('show')
    const [wroteItDown, setWroteItDown] = useState(false)
    const [copied, setCopied] = useState(false)
    const [asked] = useState(() => pickTwo(groups.length))
    const [answers, setAnswers] = useState<[string, string]>(['', ''])

    const right = asked.every((group, index) => answers[index].trim().toUpperCase() === groups[group])

    function copy() {
        void ClipboardSetText(code).then(() => setCopied(true))
    }

    if (step === 'show') {
        return (
            <>
                <div className="grid gap-4 py-4">
                    <p className="flex flex-wrap justify-center rounded-lg border bg-muted px-4 py-3 font-mono text-lg tracking-wider select-all">
                        {groups.map((group, index) => (
                            <span key={index} className="whitespace-nowrap">
                                {group}{index < groups.length - 1 && '-'}
                            </span>
                        ))}
                    </p>
                    <p className="text-sm text-muted-foreground">
                        mssh cannot show this again. Without it and your passphrase, your saved passwords are gone.
                    </p>
                    <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                            <Checkbox
                                id="recovery-wrote"
                                checked={wroteItDown}
                                onCheckedChange={(value) => setWroteItDown(value === true)}
                            />
                            <Label htmlFor="recovery-wrote" className="cursor-pointer font-normal">
                                I wrote it down
                            </Label>
                        </div>
                        <Button type="button" variant="ghost" size="sm" onClick={copy}>
                            <Copy/>
                            {copied ? 'Copied' : 'Copy'}
                        </Button>
                    </div>
                </div>
                <DialogFooter>
                    <Button type="button" variant="outline" onClick={onCancel}>{cancelLabel}</Button>
                    <Button type="button" disabled={!wroteItDown} onClick={() => setStep('confirm')}>Next</Button>
                </DialogFooter>
            </>
        )
    }

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault()
                if (right && !busy) onConfirmed()
            }}
        >
            <div className="grid gap-4 py-4">
                <p className="text-sm text-muted-foreground">
                    Type group {asked[0] + 1} and group {asked[1] + 1} of your recovery code.
                </p>
                <div className="grid grid-cols-2 gap-3">
                    {asked.map((group, index) => (
                        <div key={group} className="grid gap-2">
                            <Label htmlFor={`recovery-group-${group}`}>Group {group + 1}</Label>
                            <Input
                                id={`recovery-group-${group}`}
                                autoFocus={index === 0}
                                autoComplete="off"
                                maxLength={4}
                                className="font-mono uppercase"
                                value={answers[index]}
                                onChange={(event) => {
                                    const next: [string, string] = [...answers]
                                    next[index] = event.target.value
                                    setAnswers(next)
                                }}
                            />
                        </div>
                    ))}
                </div>
                {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            </div>
            <DialogFooter>
                <Button type="button" variant="outline" onClick={() => setStep('show')}>Back</Button>
                <Button type="submit" disabled={!right || busy}>{busy ? 'Saving…' : finishLabel}</Button>
            </DialogFooter>
        </form>
    )
}
