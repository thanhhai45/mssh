export const MACHINE_TABS = ['terminal', 'server', 'logs', 'files', 'docker', 'setup'] as const

export type MachineTab = (typeof MACHINE_TABS)[number]

export const MACHINE_TAB_LABEL: Record<MachineTab, string> = {
    terminal: 'Terminal',
    server: 'Server',
    logs: 'Logs',
    files: 'Files',
    docker: 'Docker',
    setup: 'Setup',
}

const HIDDEN_MACHINE_TABS: readonly MachineTab[] = ['docker', 'setup']

export const VISIBLE_MACHINE_TABS = MACHINE_TABS.filter((tab) => !HIDDEN_MACHINE_TABS.includes(tab))

export function isMachineTab(value: unknown): value is MachineTab {
    return typeof value === 'string' && (VISIBLE_MACHINE_TABS as readonly string[]).includes(value)
}

export type MachineSearch = {
    tab?: MachineTab
}

export function parseMachineSearch(search: Record<string, unknown>): MachineSearch {
    return {tab: isMachineTab(search.tab) ? search.tab : undefined}
}
