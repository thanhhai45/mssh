import {cn} from '@/lib/utils'

type SparklineProps = {
    values: number[]
    width?: number
    height?: number
    stretch?: boolean
    className?: string
}

export function Sparkline({values, width = 72, height = 20, stretch = false, className}: SparklineProps) {
    if (values.length < 2) {
        return <svg width={width} height={height} className={className} aria-hidden/>
    }

    const highest = Math.max(...values)
    const lowest = Math.min(...values)
    const range = highest - lowest || 1
    const step = width / (values.length - 1)

    const path = values
        .map((value, index) => {
            const x = index * step
            const y = height - 2 - ((value - lowest) / range) * (height - 4)
            return `${index === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`
        })
        .join(' ')

    return (
        <svg
            width={stretch ? '100%' : width}
            height={height}
            viewBox={`0 0 ${width} ${height}`}
            preserveAspectRatio={stretch ? 'none' : undefined}
            className={cn('shrink-0', className)}
            aria-hidden
        >
            <path d={path} fill="none" stroke="currentColor" strokeWidth={1.5} vectorEffect="non-scaling-stroke" strokeLinejoin="round" strokeLinecap="round"/>
        </svg>
    )
}
