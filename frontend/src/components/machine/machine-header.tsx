import type {ReactNode} from 'react'

import {KindIcon} from '@/components/kind-icon'
import {describeConnection, kindMeta, sessionDotClass, type Connection, type SessionState} from '@/lib/api'
import {cn} from '@/lib/utils'

type MachineHeaderProps = {
    connection: Connection
    state: SessionState | undefined
    children?: ReactNode
    actions?: ReactNode
}

export function MachineHeader({connection, state, children, actions}: MachineHeaderProps) {
    return (
        <div className="flex shrink-0 flex-col gap-2 border-b px-4 py-3">
            <div className="flex min-w-0 items-center gap-2">
                <span className={cn('size-[7px] shrink-0 rounded-full', sessionDotClass(state))}/>
                <span className="truncate font-medium text-foreground">{connection.name}</span>
                <span className="truncate font-mono text-xs text-muted-foreground">
                    {describeConnection(connection)}
                </span>
                <span className="flex shrink-0 items-center gap-1 text-xs text-muted-foreground">
                    <KindIcon kind={connection.kind} className="size-3.5"/>
                    {kindMeta(connection.kind).label}
                </span>
            </div>
            <div className="flex min-w-0 items-center gap-3">
                <div className="min-w-0 overflow-x-auto">{children}</div>
                <div className="ml-auto flex shrink-0 items-center gap-2">{actions}</div>
            </div>
        </div>
    )
}
