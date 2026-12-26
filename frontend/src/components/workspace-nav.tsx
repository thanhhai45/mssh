import {useState} from 'react'
import {useNavigate, useRouterState} from '@tanstack/react-router'
import {ChevronRight, MoreHorizontal, Pencil, Plus, Server as ServerIcon, Trash2} from 'lucide-react'

import {ConnectionDialog} from '@/components/connection-dialog'
import {ConnectionRows, NewConnectionButton, type ConnectionActions} from '@/components/connection-list'
import {WorkspaceDialog} from '@/components/workspace-dialog'
import {WorkspacePopover} from '@/components/workspace-popover'
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {Collapsible, CollapsibleContent, CollapsibleTrigger} from '@/components/ui/collapsible'
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
    SidebarGroup,
    SidebarGroupLabel,
    SidebarMenu,
    SidebarMenuAction,
    SidebarMenuButton,
    SidebarMenuItem,
    SidebarMenuSub,
    SidebarMenuSubItem,
    useSidebar,
} from '@/components/ui/sidebar'
import {
    errorMessage,
    toConnectionInput,
    type Connection,
    type Workspace,
} from '@/lib/api'
import {accentEdgeClass, swatchClass} from '@/lib/colors'
import {useTabs} from '@/lib/tabs-store'
import {cn} from '@/lib/utils'
import {useWorkspaces} from '@/lib/workspaces-store'

/** What the confirmation dialog is currently asking about. */
type PendingDelete =
    | {type: 'workspace'; workspace: Workspace}
    | {type: 'connection'; connection: Connection}

export function WorkspaceNav() {
    const pathname = useRouterState({select: (s) => s.location.pathname})
    const navigate = useNavigate()
    const {workspaces, connections, createConnection, deleteWorkspace, deleteConnection} = useWorkspaces()
    const {summaryOf} = useTabs()
    const {state: sidebarState, isMobile} = useSidebar()
    const collapsed = sidebarState === 'collapsed' && !isMobile

    // Both dialogs are mounted only while open, so they never hold stale state.
    const [workspaceDialog, setWorkspaceDialog] = useState<Workspace | null | undefined>(undefined)
    const [connectionDialog, setConnectionDialog] = useState<{
        workspace: Workspace
        connection: Connection | null
    } | null>(null)

    const [pending, setPending] = useState<PendingDelete | null>(null)
    const [deleteBusy, setDeleteBusy] = useState(false)
    const [deleteError, setDeleteError] = useState<string | null>(null)
    

    async function duplicateConnection(workspace: Workspace, connection: Connection) {
        try {
            await createConnection(workspace.id, {
                ...toConnectionInput(connection),
                name: `${connection.name} copy`,
            })
        } catch (err) {
            // Nothing is open to show this in, so surface it the blunt way.
            window.alert(errorMessage(err))
        }
    }

    async function handleDelete() {
        if (!pending) return

        setDeleteBusy(true)
        setDeleteError(null)
        try {
            // Read this before deleting: afterwards the route points at nothing.
            const viewedPath =
                pending.type === 'workspace'
                    ? `/workspaces/${pending.workspace.id}`
                    : `/workspaces/${pending.connection.workspaceId}/servers/${pending.connection.id}`
            const wasViewing = pathname.startsWith(viewedPath)

            if (pending.type === 'workspace') {
                await deleteWorkspace(pending.workspace.id)
            } else {
                await deleteConnection(pending.connection.id)
            }

            if (wasViewing) {
                await navigate({to: '/'})
            }
            setPending(null)
        } catch (err) {
            setDeleteError(errorMessage(err))
        } finally {
            setDeleteBusy(false)
        }
    }

    const pendingCount =
        pending?.type === 'workspace' ? (connections[pending.workspace.id] ?? []).length : 0

    return (
        <SidebarGroup>
            <SidebarGroupLabel>Workspaces</SidebarGroupLabel>
            <SidebarMenu>
                {workspaces.map((workspace) => {
                    const groupPath = `/workspaces/${workspace.id}`
                    const isActiveGroup = pathname.startsWith(groupPath)
                    const list = connections[workspace.id] ?? []
                    const connectedCount = list.filter(
                        (connect) => summaryOf(connect.id).state === 'connected'
                    ).length
                    // The stripe is the workspace colour's main job: telling two
                    // of them apart while scanning down the sidebar.
                    const buttonClassName = cn(
                        'border-l-2 transition-colors',
                        isActiveGroup ? accentEdgeClass(workspace.color) : 'border-l-transparent',
                    )
                    const newConnection = () => setConnectionDialog({workspace, connection: null})
                    const actions: ConnectionActions = {
                        onEdit: (connection) => setConnectionDialog({workspace, connection}),
                        onDuplicate: (connection) => void duplicateConnection(workspace, connection),
                        onDelete: (connection) => {
                            setDeleteError(null)
                            setPending({type: 'connection', connection})
                        },
                    }

                    return (
                        <Collapsible
                            key={workspace.id}
                            defaultOpen={isActiveGroup}
                            className="group/collapsible"
                        >
                            <SidebarMenuItem>
                                {collapsed ? (
                                    <WorkspacePopover
                                        workspace={workspace}
                                        connections={list}
                                        connectedCount={connectedCount}
                                        buttonClassName={buttonClassName}
                                        actions={actions}
                                        onNewConnection={newConnection}
                                    >
                                        <ServerIcon/>
                                    </WorkspacePopover>
                                ) : (
                                    <CollapsibleTrigger asChild>
                                        <SidebarMenuButton className={buttonClassName}>
                                            <ServerIcon/>
                                            <span className="flex-1 truncate">{workspace.name}</span>
                                            {list.length > 0 && (
                                                <span className={cn('shrink-0 text-xs tabular-nums', connectedCount > 0 ? 'text-emerald-700 dark:text-emerald-500' : 'text-muted-foreground')}>
                                                    {connectedCount > 0 ? `${connectedCount}/${list.length}` : list.length}
                                                </span>
                                            )}
                                            <span
                                                className={cn(
                                                    'size-2 shrink-0 rounded-full',
                                                    swatchClass(workspace.color),
                                                )}
                                            />
                                            <ChevronRight className="transition-transform group-data-[state=open]/collapsible:rotate-90"/>
                                        </SidebarMenuButton>
                                    </CollapsibleTrigger>
                                )}

                                <DropdownMenu>
                                    <DropdownMenuTrigger asChild>
                                        <SidebarMenuAction showOnHover>
                                            <MoreHorizontal/>
                                            <span className="sr-only">Workspace actions</span>
                                        </SidebarMenuAction>
                                    </DropdownMenuTrigger>
                                    <DropdownMenuContent side="right" align="start" className="w-44">
                                        <DropdownMenuItem
                                            onClick={newConnection}
                                        >
                                            <Plus/>
                                            <span>New connection</span>
                                        </DropdownMenuItem>
                                        <DropdownMenuItem onClick={() => setWorkspaceDialog(workspace)}>
                                            <Pencil/>
                                            <span>Edit workspace</span>
                                        </DropdownMenuItem>
                                        <DropdownMenuSeparator/>
                                        <DropdownMenuItem
                                            variant="destructive"
                                            onClick={() => {
                                                setDeleteError(null)
                                                setPending({type: 'workspace', workspace})
                                            }}
                                        >
                                            <Trash2/>
                                            <span>Delete workspace</span>
                                        </DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>

                                <CollapsibleContent>
                                    <SidebarMenuSub>
                                        <ConnectionRows workspace={workspace} connections={list} actions={actions}/>
                                        <SidebarMenuSubItem>
                                            <NewConnectionButton onClick={newConnection}/>
                                        </SidebarMenuSubItem>
                                    </SidebarMenuSub>
                                </CollapsibleContent>
                            </SidebarMenuItem>
                        </Collapsible>
                    )
                })}

                <SidebarMenuItem>
                    <SidebarMenuButton
                        onClick={() => setWorkspaceDialog(null)}
                        tooltip="New workspace"
                        className="text-muted-foreground"
                    >
                        <Plus/>
                        <span>New workspace</span>
                    </SidebarMenuButton>
                </SidebarMenuItem>
            </SidebarMenu>

            {workspaceDialog !== undefined && (
                <WorkspaceDialog
                    workspace={workspaceDialog}
                    onClose={() => setWorkspaceDialog(undefined)}
                />
            )}

            {connectionDialog && (
                <ConnectionDialog
                    workspace={connectionDialog.workspace}
                    connection={connectionDialog.connection}
                    onClose={() => setConnectionDialog(null)}
                />
            )}

            <AlertDialog
                open={pending !== null}
                onOpenChange={(open) => !open && setPending(null)}
            >
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>
                            {pending?.type === 'workspace'
                                ? `Delete “${pending.workspace.name}”?`
                                : `Delete “${pending?.connection.name}”?`}
                        </AlertDialogTitle>
                        <AlertDialogDescription>
                            {pending?.type === 'workspace'
                                ? pendingCount === 0
                                    ? 'This workspace has no connections. '
                                    : `Its ${pendingCount} connection${pendingCount === 1 ? '' : 's'} will be deleted too, along with any saved passwords. `
                                : 'Any password saved for it will be deleted too. '}
                            This cannot be undone.
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    {deleteError && <p className="text-sm text-destructive">{deleteError}</p>}
                    <AlertDialogFooter>
                        <AlertDialogCancel disabled={deleteBusy}>Cancel</AlertDialogCancel>
                        <AlertDialogAction
                            disabled={deleteBusy}
                            onClick={(event) => {
                                // Keep the dialog open while the delete runs, so an
                                // error has somewhere to appear.
                                event.preventDefault()
                                void handleDelete()
                            }}
                        >
                            {deleteBusy ? 'Deleting…' : 'Delete'}
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </SidebarGroup>
    )
}
