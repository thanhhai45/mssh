import {useState, type PointerEvent} from 'react'

import {cn} from '@/lib/utils'

export type TimeValue = {at: number; value: number}

type TimeSeriesProps = {
    values: TimeValue[]
    windowMs: number
    height: number
    max?: number
    fill?: boolean
    grid?: boolean
    ticks?: number
    label: string
    format: (value: number) => string
    className?: string
}

const VIEW_WIDTH = 640

function clock(at: number): string {
    return new Date(at).toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'})
}

export function TimeSeries({
    values,
    windowMs,
    height,
    max,
    fill = false,
    grid = false,
    ticks = 0,
    label,
    format,
    className,
}: TimeSeriesProps) {
    const [hovered, setHovered] = useState<TimeValue | null>(null)

    const end = values.at(-1)?.at ?? 0
    const start = end - windowMs
    const shown = values.filter((point) => point.at >= start)
    const highest = max ?? Math.max(1, ...shown.map((point) => point.value)) * 1.15

    const x = (at: number) => ((at - start) / windowMs) * VIEW_WIDTH
    const y = (value: number) => height - 2 - (Math.min(value, highest) / highest) * (height - 4)

    const line = shown
        .map((point, index) => `${index === 0 ? 'M' : 'L'}${x(point.at).toFixed(1)} ${y(point.value).toFixed(1)}`)
        .join(' ')
    const first = shown[0]
    const last = shown.at(-1)
    const area = first && last ? `${line} L${x(last.at).toFixed(1)} ${height} L${x(first.at).toFixed(1)} ${height} Z` : ''

    function handlePointerMove(event: PointerEvent<HTMLDivElement>) {
        if (shown.length === 0) return
        const bounds = event.currentTarget.getBoundingClientRect()
        const at = start + ((event.clientX - bounds.left) / bounds.width) * windowMs
        let nearest = shown[0]
        for (const point of shown) {
            if (Math.abs(point.at - at) < Math.abs(nearest.at - at)) nearest = point
        }
        setHovered(nearest)
    }

    return (
        <div className={cn('flex flex-col gap-1.5', className)}>
            <div
                className="relative"
                style={{height}}
                onPointerMove={handlePointerMove}
                onPointerLeave={() => setHovered(null)}
            >
                <svg
                    role="img"
                    aria-label={label}
                    width="100%"
                    height={height}
                    viewBox={`0 0 ${VIEW_WIDTH} ${height}`}
                    preserveAspectRatio="none"
                    className="block overflow-visible"
                >
                    {grid && (
                        <path
                            d={[1, 2, 3].map((step) => `M0 ${(height / 4) * step} H${VIEW_WIDTH}`).join(' ')}
                            className="stroke-muted-foreground/15"
                            strokeWidth={1}
                            vectorEffect="non-scaling-stroke"
                        />
                    )}
                    {fill && area && <path d={area} fill="currentColor" fillOpacity={0.16}/>}
                    {line && (
                        <path
                            d={line}
                            fill="none"
                            stroke="currentColor"
                            strokeWidth={2}
                            strokeLinejoin="round"
                            vectorEffect="non-scaling-stroke"
                        />
                    )}
                    {hovered && (
                        <path
                            d={`M${x(hovered.at).toFixed(1)} 0 V${height}`}
                            className="stroke-muted-foreground/50"
                            strokeWidth={1}
                            vectorEffect="non-scaling-stroke"
                        />
                    )}
                </svg>
                {hovered && (
                    <span
                        className="pointer-events-none absolute top-0 rounded border bg-popover px-1.5 font-mono text-sm text-popover-foreground tabular-nums shadow-sm"
                        style={x(hovered.at) > VIEW_WIDTH / 2
                            ? {right: `${100 - (x(hovered.at) / VIEW_WIDTH) * 100}%`, marginRight: 6}
                            : {left: `${(x(hovered.at) / VIEW_WIDTH) * 100}%`, marginLeft: 6}}
                    >
                        {format(hovered.value)} · {clock(hovered.at)}
                    </span>
                )}
            </div>
            {ticks > 1 && values.length > 0 && (
                <div className="flex justify-between font-mono text-sm text-muted-foreground tabular-nums">
                    {Array.from({length: ticks}, (_, index) => (
                        <span key={index}>{clock(start + (windowMs / (ticks - 1)) * index)}</span>
                    ))}
                </div>
            )}
        </div>
    )
}
