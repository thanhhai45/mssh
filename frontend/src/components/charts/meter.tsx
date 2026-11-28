import {cn} from '@/lib/utils'

type MeterProps = {
    percent: number
    className?: string
    fillClassName?: string
}

export function Meter({percent, className, fillClassName = 'bg-primary'}: MeterProps) {
    const clamped = Math.min(100, Math.max(0, percent))
    return (
        <span
            role="meter"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(clamped)}
            className={cn('block h-[5px] w-16 overflow-hidden rounded-full bg-muted-foreground/20', className)}
        >
            <span className={cn('block h-full rounded-full transition-[width] duration-500', fillClassName)} style={{width: `${clamped}%`}}/>
        </span>
    )
}
