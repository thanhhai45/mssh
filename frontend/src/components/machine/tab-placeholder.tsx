import {MACHINE_TAB_LABEL, type MachineTab} from '@/lib/machine-tabs'

const ARRIVES_IN: Record<Exclude<MachineTab, 'terminal'>, string> = {
    server: 'CPU, memory, disks, processes and runtimes — phase 3a.',
    logs: 'Live tail of the log sources you save — phase 3b.',
    files: 'Browse, edit and fix files in place — phase 3c. Until then, Files in the terminal toolbar opens the drawer.',
    docker: 'Containers, their stats and logs — phase 3d.',
    setup: 'Install runtimes and services on a fresh server — phase 3e.',
}

export function TabPlaceholder({tab}: {tab: Exclude<MachineTab, 'terminal'>}) {
    return (
        <div className="flex flex-1 items-center justify-center p-6">
            <div className="max-w-sm rounded-xl border border-dashed bg-card p-6 text-center">
                <p className="font-medium text-card-foreground">{MACHINE_TAB_LABEL[tab]}</p>
                <p className="mt-1 text-muted-foreground">{ARRIVES_IN[tab]}</p>
            </div>
        </div>
    )
}
