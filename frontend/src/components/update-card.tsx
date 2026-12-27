import {Link} from '@tanstack/react-router'
import {CircleArrowUp, X} from 'lucide-react'

import {Button} from '@/components/ui/button'
import {SidebarFooter, SidebarMenu, SidebarMenuButton, SidebarMenuItem} from '@/components/ui/sidebar'
import {UpdateNotice} from '@/components/update-notice'
import {dismissUpdate, hasUpdateNotice, useDismissedUpdate, useUpdateState} from '@/lib/update-store'

export function UpdateCard() {
    const update = useUpdateState()
    const dismissed = useDismissedUpdate()

    if (!update || !hasUpdateNotice(update)) return null
    const dismissible = update.phase === 'available' || update.phase === 'failed'
    if (dismissible && dismissed === update.latest) return null

    return (
        <SidebarFooter>
            <div className="relative rounded-lg border bg-background p-3 group-data-[collapsible=icon]:hidden">
                {dismissible && (
                    <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label="Dismiss"
                        className="absolute top-2 right-2"
                        onClick={() => dismissUpdate(update.latest)}
                    >
                        <X/>
                    </Button>
                )}
                <div className={dismissible ? '[&_[role=status]]:pr-6' : undefined}>
                    <UpdateNotice update={update}/>
                </div>
            </div>
            <SidebarMenu className="hidden group-data-[collapsible=icon]:flex">
                <SidebarMenuItem>
                    <SidebarMenuButton asChild tooltip={`Update to ${update.latest}`}>
                        <Link to="/about">
                            <CircleArrowUp className="text-primary"/>
                            <span>Update to {update.latest}</span>
                        </Link>
                    </SidebarMenuButton>
                </SidebarMenuItem>
            </SidebarMenu>
        </SidebarFooter>
    )
}
