import type {ReactNode} from 'react'

export function Notice({title, children}: {title: string; children: ReactNode}) {
    return (
        <div className="flex flex-1 items-center justify-center p-6">
            <div className="max-w-sm rounded-xl border border-dashed bg-card p-6 text-center">
                <p className="font-medium text-card-foreground">{title}</p>
                <div className="mt-1 text-muted-foreground">{children}</div>
            </div>
        </div>
    )
}
