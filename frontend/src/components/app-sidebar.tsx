import * as React from 'react'
import {Link, useRouterState} from '@tanstack/react-router'
import {History, Info, LockKeyhole, Palette, ShieldCheck} from 'lucide-react'

import {SidebarBrand} from '@/components/sidebar-brand'
import {UpdateCard} from '@/components/update-card'
import {WorkspaceNav} from '@/components/workspace-nav'
import {
    Sidebar,
    SidebarContent,
    SidebarGroup,
    SidebarGroupContent,
    SidebarGroupLabel,
    SidebarHeader,
    SidebarMenu,
    SidebarMenuButton,
    SidebarMenuItem,
    SidebarRail,
} from '@/components/ui/sidebar'
import {lockNow, useLockState} from '@/lib/lock-store'
import {label} from '@/lib/shortcuts'

export function AppSidebar(props: React.ComponentProps<typeof Sidebar>) {
    const pathname = useRouterState({select: (s) => s.location.pathname})
    const lock = useLockState()

    return (
        <Sidebar collapsible="icon" {...props}>
            <SidebarHeader>
                <SidebarBrand/>
            </SidebarHeader>
            <SidebarContent>
                <WorkspaceNav/>
                <SidebarGroup>
                    <SidebarGroupLabel>General</SidebarGroupLabel>
                    <SidebarGroupContent>
                        <SidebarMenu>
                            <SidebarMenuItem>
                                <SidebarMenuButton
                                    asChild
                                    isActive={pathname === '/history'}
                                    tooltip="History"
                                >
                                    <Link to="/history">
                                        <History/>
                                        <span>History</span>
                                    </Link>
                                </SidebarMenuButton>
                            </SidebarMenuItem>
                            <SidebarMenuItem>
                                <SidebarMenuButton
                                    asChild
                                    isActive={pathname === '/themes'}
                                    tooltip="Themes"
                                >
                                    <Link to="/themes">
                                        <Palette/>
                                        <span>Themes</span>
                                    </Link>
                                </SidebarMenuButton>
                            </SidebarMenuItem>
                            <SidebarMenuItem>
                                <SidebarMenuButton
                                    asChild
                                    isActive={pathname === '/security'}
                                    tooltip="Security"
                                >
                                    <Link to="/security">
                                        <ShieldCheck/>
                                        <span>Security</span>
                                    </Link>
                                </SidebarMenuButton>
                            </SidebarMenuItem>
                            <SidebarMenuItem>
                                <SidebarMenuButton
                                    asChild
                                    isActive={pathname === '/about'}
                                    tooltip="About"
                                >
                                    <Link to="/about">
                                        <Info/>
                                        <span>About</span>
                                    </Link>
                                </SidebarMenuButton>
                            </SidebarMenuItem>
                            {lock?.enabled && (
                                <SidebarMenuItem>
                                    <SidebarMenuButton onClick={lockNow} tooltip={`Lock now (${label('lock')})`}>
                                        <LockKeyhole/>
                                        <span>Lock now</span>
                                    </SidebarMenuButton>
                                </SidebarMenuItem>
                            )}
                        </SidebarMenu>
                    </SidebarGroupContent>
                </SidebarGroup>
            </SidebarContent>
            <UpdateCard/>
            <SidebarRail/>
        </Sidebar>
    )
}
