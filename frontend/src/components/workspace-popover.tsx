import {useState, type ReactNode} from 'react'

import {ConnectionRows, NewConnectionButton, type ConnectionActions} from '@/components/connection-list'
import {Popover, PopoverContent, PopoverTrigger} from '@/components/ui/popover'
import {SidebarMenuButton} from '@/components/ui/sidebar'
import type {Connection, Workspace} from '@/lib/api'
import {swatchClass} from '@/lib/colors'
import {cn} from '@/lib/utils'

export function WorkspacePopover({workspace, connections, connectedCount, buttonClassName, actions, onNewConnection, children}: {
    workspace: Workspace
    connections: Connection[]
    connectedCount: number
    buttonClassName: string
    actions: ConnectionActions
    onNewConnection: () => void
    children: ReactNode
}) {
    const [open, setOpen] = useState(false)

    function closeThen<Args extends unknown[]>(action: (...args: Args) => void) {
        return (...args: Args) => {
            setOpen(false)
            action(...args)
        }
    }

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <SidebarMenuButton
                    aria-label={workspace.name}
                    tooltip={{children: workspace.name, hidden: open}}
                    className={cn(buttonClassName, open && 'bg-sidebar-accent')}
                >
                    {children}
                </SidebarMenuButton>
            </PopoverTrigger>
            <PopoverContent
                side="right"
                sideOffset={12}
                collisionPadding={8}
                aria-label={`Connections in ${workspace.name}`}
                className="flex max-h-[60vh] flex-col"
                onOpenAutoFocus={(event) => {
                    const current = (event.currentTarget as HTMLElement).querySelector<HTMLElement>('a[data-active=true]')
                    if (!current) return
                    event.preventDefault()
                    current.focus()
                }}
            >
                <header className="flex shrink-0 items-center gap-2 border-b px-3 py-2 text-sm">
                    <span aria-hidden className={cn('size-2 shrink-0 rounded-full', swatchClass(workspace.color))}/>
                    <span className="min-w-0 flex-1 truncate font-medium">{workspace.name}</span>
                    {connections.length > 0 && (
                        <span className="shrink-0 tabular-nums text-muted-foreground">
                            {connectedCount > 0 ? `${connectedCount}/${connections.length}` : connections.length}
                        </span>
                    )}
                </header>
                <ul className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto p-1.5">
                    <ConnectionRows
                        workspace={workspace}
                        connections={connections}
                        onOpen={() => setOpen(false)}
                        actions={{
                            onEdit: closeThen(actions.onEdit),
                            onDuplicate: actions.onDuplicate,
                            onDelete: closeThen(actions.onDelete),
                        }}
                    />
                </ul>
                <div className="shrink-0 border-t p-1.5">
                    <NewConnectionButton onClick={closeThen(onNewConnection)}/>
                </div>
            </PopoverContent>
        </Popover>
    )
}
