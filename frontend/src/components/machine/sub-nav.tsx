import {Link} from '@tanstack/react-router'

import {MACHINE_TAB_LABEL, VISIBLE_MACHINE_TABS, type MachineTab} from '@/lib/machine-tabs'
import {cn} from '@/lib/utils'

export type TabBadge = {
    count: number
    tone: 'bad' | 'warn'
    title?: string
}

type SubNavProps = {
    current: MachineTab
    badges?: Partial<Record<MachineTab, TabBadge>>
}

export function SubNav({current, badges = {}}: SubNavProps) {
    return (
        <nav className="flex gap-0.5 rounded-lg bg-background p-[3px]" aria-label="Machine views">
            {VISIBLE_MACHINE_TABS.map((tab) => {
                const badge = badges[tab]
                const active = tab === current
                return (
                    <Link
                        key={tab}
                        to="."
                        search={{tab}}
                        aria-current={active ? 'page' : undefined}
                        className={cn(
                            'flex h-7 items-center gap-1.5 rounded-md px-3 text-sm transition-colors',
                            active
                                ? 'bg-secondary font-medium text-secondary-foreground'
                                : 'text-muted-foreground hover:text-foreground',
                        )}
                    >
                        {MACHINE_TAB_LABEL[tab]}
                        {badge && badge.count > 0 && (
                            <span
                                title={badge.title}
                                className={cn(
                                    'flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-xs font-semibold text-background tabular-nums',
                                    badge.tone === 'bad' ? 'bg-bad' : 'bg-warn',
                                )}
                            >
                                {badge.count}
                            </span>
                        )}
                    </Link>
                )
            })}
        </nav>
    )
}
