import {memo} from 'react'

import type {LogLine} from '@/lib/api'
import {cn} from '@/lib/utils'

export const LogRow = memo(function LogRow({line, highlight, wrap}: {line: LogLine; highlight: boolean; wrap: boolean}) {
    const marked = highlight && line.level !== 'info' && (line.markEnd ?? 0) > 0
    const start = line.markStart ?? 0
    const end = line.markEnd ?? 0
    return (
        <div
            className={cn(
                'px-3 font-mono text-sm leading-5 [contain-intrinsic-block-size:auto_20px] [content-visibility:auto]',
                wrap ? 'break-all whitespace-pre-wrap' : 'w-max min-w-full whitespace-pre',
                highlight && line.level === 'err' && 'bg-bad/10',
            )}
        >
            {marked ? (
                <>
                    {line.text.slice(0, start)}
                    <span className={cn('font-semibold', line.level === 'err' ? 'text-bad' : 'text-warn')}>
                        {line.text.slice(start, end)}
                    </span>
                    {line.text.slice(end)}
                </>
            ) : (
                line.text || ' '
            )}
        </div>
    )
})
