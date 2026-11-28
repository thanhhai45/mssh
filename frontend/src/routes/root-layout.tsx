import {Outlet, useMatches} from '@tanstack/react-router'

import {AppSidebar} from '@/components/app-sidebar'
import {CommandPalette} from '@/components/command-palette'
import {HeaderBreadcrumb} from '@/components/header-breadcrumb'
import {SidebarInset, SidebarProvider, SidebarTrigger} from '@/components/ui/sidebar'
import {label} from '@/lib/shortcuts'
import {cn} from '@/lib/utils'

export function RootLayout() {
    const fullBleed = useMatches({
        select: (matches) => matches.some((match) => match.staticData?.fullBleed),
    })

    return (
        <SidebarProvider>
            <AppSidebar variant="floating"/>
            {/* min-w-0: a flex child will not shrink below its content without it,
                so one wide table would push every page past the window edge. */}
            <SidebarInset className="m-2 h-[calc(100svh-1rem)] min-w-0 overflow-hidden rounded-xl border bg-surface md:ml-0">
                <header className="flex h-12 shrink-0 items-center gap-2 border-b px-4">
                    <SidebarTrigger className="-ml-1"/>
                    <HeaderBreadcrumb/>
                    <kbd className="ml-auto hidden shrink-0 rounded border bg-muted px-1.5 py-0.5 font-sans text-sm text-muted-foreground sm:inline">
                        {label('palette')}
                    </kbd>
                </header>
                <div className={cn('flex min-h-0 flex-1 flex-col', fullBleed ? '' : 'gap-4 overflow-auto p-6')}>
                    <Outlet/>
                </div>
            </SidebarInset>

            {/* Mounted once, at the top: the palette is reachable from every
                page, so it cannot belong to any one of them. */}
            <CommandPalette/>
        </SidebarProvider>
    )
}
