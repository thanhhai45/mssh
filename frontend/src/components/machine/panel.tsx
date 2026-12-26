import type {ReactNode} from 'react'

import {cn} from '@/lib/utils'

export type PanelState = 'loading' | 'live' | 'stale' | 'error'

type PanelProps = {
    title: string
    value?: ReactNode
    detail?: ReactNode
    aside?: ReactNode
    state?: PanelState
    message?: string
    className?: string
    children?: ReactNode
}

export function Panel({title, value, detail, aside, state = 'live', message, className, children}: PanelProps) {
    return (
        <section
            aria-busy={state === 'loading'}
            className={cn('flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-4 text-card-foreground', className)}
        >
            <header className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
                <h2 className="text-sm font-semibold text-muted-foreground">{title}</h2>
                {value != null && <span className="text-[28px] leading-none font-semibold tabular-nums">{value}</span>}
                {detail != null && <span className="min-w-0 text-sm text-muted-foreground">{detail}</span>}
                {state === 'stale' && (
                    <span className="flex items-center gap-1.5 text-sm text-warn" title={message}>
                        <span className="size-1.5 rounded-full bg-warn"/>
                        Stale
                    </span>
                )}
                {aside != null && <span className="ml-auto text-sm text-muted-foreground">{aside}</span>}
            </header>
            {state === 'loading' && <p className="text-sm text-muted-foreground">{message ?? 'Collecting…'}</p>}
            {state === 'error' && <p className="text-sm text-bad">{message}</p>}
            {(state === 'live' || state === 'stale') && (
                <div className={cn('flex min-w-0 flex-col gap-3', state === 'stale' && 'opacity-80')}>{children}</div>
            )}
        </section>
    )
}
