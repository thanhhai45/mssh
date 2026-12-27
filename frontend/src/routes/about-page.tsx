import {useEffect, useState} from 'react'

import {Button} from '@/components/ui/button'
import {Checkbox} from '@/components/ui/checkbox'
import {Label} from '@/components/ui/label'
import {UpdateNotice} from '@/components/update-notice'
import {api, errorMessage} from '@/lib/api'
import {hasUpdateNotice, useUpdateState} from '@/lib/update-store'

export function AboutPage() {
    const update = useUpdateState()
    const [automatic, setAutomatic] = useState<boolean | null>(null)
    const [checked, setChecked] = useState(false)
    const [error, setError] = useState<string | null>(null)

    useEffect(() => {
        let cancelled = false
        api.updateAutomatic()
            .then((on) => {
                if (!cancelled) setAutomatic(on)
            })
            .catch((err) => {
                if (!cancelled) setError(errorMessage(err))
            })
        return () => {
            cancelled = true
        }
    }, [])

    if (!update) return <p className="text-sm text-muted-foreground">Loading…</p>

    async function check() {
        setError(null)
        try {
            await api.checkForUpdate()
            setChecked(true)
        } catch (err) {
            setError(errorMessage(err))
        }
    }

    async function saveAutomatic(on: boolean) {
        setAutomatic(on)
        setError(null)
        try {
            await api.setUpdateAutomatic(on)
        } catch (err) {
            setAutomatic(!on)
            setError(errorMessage(err))
        }
    }

    const busy = update.phase === 'checking' || update.phase === 'downloading' || update.phase === 'installing'

    return (
        <div className="flex max-w-3xl flex-col gap-8">
            <div>
                <h1 className="text-2xl font-semibold tracking-tight">About</h1>
                <p className="text-sm text-muted-foreground">mssh {update.current}</p>
            </div>

            <section className="grid justify-items-start gap-3">
                <Label>Updates</Label>
                {update.phase === 'disabled' ? (
                    <p className="text-sm text-muted-foreground">Updates are turned off in this build.</p>
                ) : (
                    <>
                        {hasUpdateNotice(update) && (
                            <div className="w-full max-w-md rounded-lg border p-4">
                                <UpdateNotice update={update}/>
                            </div>
                        )}
                        {update.phase === 'idle' && checked && (
                            <p role="status" className="text-sm text-muted-foreground">You have the latest version.</p>
                        )}
                        {update.phase === 'failed' && !update.latest && (
                            <p role="alert" className="text-sm text-destructive">{update.message}</p>
                        )}
                        {update.phase !== 'ready' && (
                            <Button variant="outline" disabled={busy} onClick={() => void check()}>
                                {update.phase === 'checking' ? 'Checking…' : 'Check for updates'}
                            </Button>
                        )}
                        {automatic !== null && (
                            <div className="flex items-center gap-2">
                                <Checkbox
                                    id="update-automatic"
                                    checked={automatic}
                                    onCheckedChange={(value) => void saveAutomatic(value === true)}
                                />
                                <Label htmlFor="update-automatic" className="cursor-pointer font-normal">
                                    Check for updates automatically
                                </Label>
                            </div>
                        )}
                        <p className="text-sm text-muted-foreground">
                            mssh asks GitHub for the latest version when it starts and once a day. Nothing about you
                            or your connections is sent, and nothing is installed until you choose to.
                        </p>
                    </>
                )}
                {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            </section>
        </div>
    )
}
