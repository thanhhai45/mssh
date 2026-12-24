import {Link, useRouterState} from '@tanstack/react-router'
import {Copy, MoreHorizontal, Pencil, Plus, Trash2} from 'lucide-react'

import {KindIcon} from '@/components/kind-icon'
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {SidebarMenuSubButton, SidebarMenuSubItem} from '@/components/ui/sidebar'
import {describeConnection, sessionDotClass, type Connection, type Workspace} from '@/lib/api'
import {useTabs} from '@/lib/tabs-store'
import {cn} from '@/lib/utils'

export type ConnectionActions = {
    onEdit: (connection: Connection) => void
    onDuplicate: (connection: Connection) => void
    onDelete: (connection: Connection) => void
}

/**
 * The dot beside a connection, and how many terminals it has open.
 *
 * One machine can have several tabs now, so the dot takes the colour of the
 * most notable state among them — see STATE_PRIORITY in the tabs store.
 */
function ConnectionDot({connectionId}: {connectionId: string}) {
    const {summaryOf} = useTabs()
    const summary = summaryOf(connectionId)

    return (
        <>
            <span
                className={cn(
                    'size-1.5 shrink-0 rounded-full transition-colors duration-200',
                    sessionDotClass(summary.state),
                )}
            />
            {/* Only from two tabs up. Visiting a machine opens one empty tab,
                so a "1" on every row you have ever clicked says nothing. */}
            {summary.count > 1 && (
                <span className="shrink-0 text-sm tabular-nums text-muted-foreground">
                    {summary.count}
                </span>
            )}
        </>
    )
}

export function ConnectionRows({workspace, connections, actions, onOpen}: {
    workspace: Workspace
    connections: Connection[]
    actions: ConnectionActions
    onOpen?: () => void
}) {
    const pathname = useRouterState({select: (s) => s.location.pathname})

    if (connections.length === 0) {
        return (
            <SidebarMenuSubItem>
                <span className="block px-2 py-1.5 text-xs text-muted-foreground">No connections yet</span>
            </SidebarMenuSubItem>
        )
    }

    return connections.map((connection) => {
        const to = `/workspaces/${workspace.id}/servers/${connection.id}`
        return (
            <SidebarMenuSubItem key={connection.id} className="group/conn relative">
                <SidebarMenuSubButton asChild isActive={pathname === to} className="h-auto py-1.5 pr-8">
                    <Link to={to} onClick={onOpen}>
                        <ConnectionDot connectionId={connection.id}/>
                        <KindIcon kind={connection.kind} className="size-3.5 shrink-0 text-muted-foreground"/>
                        <div className="flex min-w-0 flex-col leading-tight">
                            <span className="truncate">{connection.name}</span>
                            <span className="truncate text-xs text-muted-foreground">{describeConnection(connection)}</span>
                        </div>
                    </Link>
                </SidebarMenuSubButton>

                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <button
                            type="button"
                            className="absolute right-1 top-2 flex size-6 items-center justify-center rounded-md text-muted-foreground opacity-0 transition hover:bg-sidebar-accent focus-visible:opacity-100 group-hover/conn:opacity-100"
                        >
                            <MoreHorizontal className="size-3.5"/>
                            <span className="sr-only">Connection actions</span>
                        </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent side="right" align="start" className="w-40">
                        <DropdownMenuItem onClick={() => actions.onEdit(connection)}>
                            <Pencil/>
                            <span>Edit</span>
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => actions.onDuplicate(connection)}>
                            <Copy/>
                            <span>Duplicate</span>
                        </DropdownMenuItem>
                        <DropdownMenuSeparator/>
                        <DropdownMenuItem variant="destructive" onClick={() => actions.onDelete(connection)}>
                            <Trash2/>
                            <span>Delete</span>
                        </DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </SidebarMenuSubItem>
        )
    })
}

export function NewConnectionButton({onClick}: {onClick: () => void}) {
    return (
        <button
            type="button"
            onClick={onClick}
            className="flex h-7 w-full min-w-0 -translate-x-px items-center gap-2 rounded-md px-2 text-xs text-muted-foreground outline-hidden hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring"
        >
            <Plus className="size-3.5 shrink-0"/>
            <span>New connection</span>
        </button>
    )
}
