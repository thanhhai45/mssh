import {createRootRoute, createRoute, createRouter} from '@tanstack/react-router'

import {parseMachineSearch} from '@/lib/machine-tabs'
import {AboutPage} from '@/routes/about-page'
import {HistoryPage} from '@/routes/history-page'
import {RootLayout} from '@/routes/root-layout'
import {SecurityPage} from '@/routes/security-page'
import {ServerTerminalPage} from '@/routes/server-terminal-page'
import {ThemesPage} from '@/routes/themes-page'
import {WorkspacesPage} from '@/routes/workspaces-page'

const rootRoute = createRootRoute({
    component: RootLayout,
})

const workspacesRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: WorkspacesPage,
})

const serverTerminalRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/workspaces/$workspaceId/servers/$serverId',
    component: ServerTerminalPage,
    validateSearch: parseMachineSearch,
    remountDeps: ({params}) => params.serverId,
    staticData: {fullBleed: true},
})

const themesRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/themes',
    component: ThemesPage,
})

const historyRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/history',
    component: HistoryPage,
})

const securityRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/security',
    component: SecurityPage,
})

const aboutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/about',
    component: AboutPage,
})

const routeTree = rootRoute.addChildren([workspacesRoute, serverTerminalRoute, themesRoute, historyRoute, securityRoute, aboutRoute])

export const router = createRouter({routeTree})

declare module '@tanstack/react-router' {
    interface Register {
        router: typeof router
    }
    interface StaticDataRouteOption {
        fullBleed?: boolean
    }
}
