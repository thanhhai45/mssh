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
        <div className="flex min-h-12 shrink-0 flex-wrap items-center gap-3 border-b py-2 pr-2.5 pl-4">
            <div className="flex min-w-0 items-center gap-2">
                <span className={cn('size-[7px] shrink-0 rounded-full', sessionDotClass(state))}/>
                <span className="truncate font-medium text-foreground">{connection.name}</span>
                <span className="truncate font-mono text-xs text-muted-foreground">
                    {describeConnection(connection)}
                </span>
                <span className="hidden shrink-0 items-center gap-1 text-xs text-muted-foreground lg:flex">
                    <KindIcon kind={connection.kind} className="size-3.5"/>
                    {kindMeta(connection.kind).label}
                </span>
            </div>
            {children}
            <div className="ml-auto flex items-center gap-2">{actions}</div>
        </div>
    )
}
